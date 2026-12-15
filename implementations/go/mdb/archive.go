package mdb

import (
	"context"
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"
	"sync/atomic"

	"github.com/carmel/mdbook/implementations/go/mdb/internal/zipguard"
	"github.com/klauspost/compress/zip"
	"github.com/klauspost/compress/zstd"
)

type mdbArchive struct {
	zr          *zip.Reader
	closer      io.Closer
	entries     map[string]*zip.File
	entryNames  []string
	dirEntries  map[string]struct{}
	cfg         readerConfig
	bytesRead   atomic.Int64
}

func openArchive(r io.ReaderAt, size int64, closer io.Closer, cfg readerConfig) (*mdbArchive, error) {
	if err := zipguard.CheckCentralDirectorySecurity(r, size); err != nil {
		return nil, newError(ErrMalformedPackage, "", "ZIP structure check failed", err)
	}

	zr, err := zip.NewReader(r, size)
	if err != nil {
		return nil, newError(ErrMalformedPackage, "", "failed to open ZIP central directory", err)
	}

	maxWin := uint64(64 << 20)
	if uint64(cfg.limits.MaxEntryBytes) > maxWin {
		maxWin = uint64(cfg.limits.MaxEntryBytes)
	}
	zr.RegisterDecompressor(zstd.ZipMethodWinZip, zstd.ZipDecompressor(zstd.WithDecoderMaxWindow(maxWin)))

	if len(zr.File) > cfg.limits.MaxEntries {
		return nil, newError(ErrResourceLimit, "", fmt.Sprintf("ZIP entry count %d exceeds limit %d", len(zr.File), cfg.limits.MaxEntries), nil)
	}

	entries := make(map[string]*zip.File, len(zr.File))
	dirEntries := make(map[string]struct{})
	seenNormalized := make(map[string]struct{}, len(zr.File))
	var entryNames []string
	var totalDeclared uint64

	for _, f := range zr.File {
		if err := zipguard.ValidateEntryName(f.Name, true); err != nil {
			return nil, newError(ErrPathViolation, f.Name, "invalid ZIP entry name", err)
		}

		// Reject duplicate entry names or file/directory collisions on the same path.
		normalized := strings.TrimSuffix(f.Name, "/")
		if _, dup := seenNormalized[normalized]; dup {
			return nil, newError(ErrMalformedPackage, f.Name, "duplicate ZIP entry name", nil)
		}
		seenNormalized[normalized] = struct{}{}

		if f.Name == "manifest.json" || strings.EqualFold(f.Name, "manifest.json") {
			return nil, newError(ErrMalformedPackage, f.Name, "manifest.json is not supported; MDB 1.0 requires manifest.yaml", nil)
		}
		if f.Name != "manifest.yaml" && strings.EqualFold(f.Name, "manifest.yaml") {
			return nil, newError(ErrMalformedPackage, f.Name, "manifest filename must be exact lowercase manifest.yaml", nil)
		}
		if f.Name == "manifest.yml" || strings.EqualFold(f.Name, "manifest.yml") {
			return nil, newError(ErrMalformedPackage, f.Name, "multiple or non-canonical manifest filenames are not supported", nil)
		}

		if err := zipguard.CheckEntrySecurity(&f.FileHeader); err != nil {
			return nil, newError(ErrMalformedPackage, f.Name, "unsafe ZIP entry", err)
		}

		if strings.HasSuffix(f.Name, "/") {
			dirEntries[f.Name] = struct{}{}
			continue
		}

		if !isAllowedCompressionMethod(f.Method, cfg.allowDeflate) {
			return nil, newError(ErrUnsupportedCompression, f.Name, fmt.Sprintf("ZIP compression method %d is not supported", f.Method), nil)
		}

		if f.UncompressedSize64 > uint64(cfg.limits.MaxEntryBytes) {
			return nil, newError(ErrResourceLimit, f.Name, fmt.Sprintf("declared entry size %d exceeds limit %d", f.UncompressedSize64, cfg.limits.MaxEntryBytes), nil)
		}

		if err := zipguard.CheckCompressionRatio(f.CompressedSize64, f.UncompressedSize64, cfg.limits.MaxCompressionRatio, cfg.limits.RatioGraceBytes); err != nil {
			return nil, newError(ErrResourceLimit, f.Name, err.Error(), nil)
		}

		totalDeclared += f.UncompressedSize64
		if totalDeclared > uint64(cfg.limits.MaxTotalBytes) {
			return nil, newError(ErrResourceLimit, f.Name, fmt.Sprintf("total declared archive size %d exceeds limit %d", totalDeclared, cfg.limits.MaxTotalBytes), nil)
		}

		entries[f.Name] = f
		entryNames = append(entryNames, f.Name)
	}

	sort.Strings(entryNames)

	return &mdbArchive{
		zr:         zr,
		closer:     closer,
		entries:    entries,
		entryNames: entryNames,
		dirEntries: dirEntries,
		cfg:        cfg,
	}, nil
}

func isAllowedCompressionMethod(method uint16, allowDeflate bool) bool {
	switch CompressionMethod(method) {
	case CompressionStore, CompressionZstd:
		return true
	case CompressionDeflate:
		return allowDeflate
	default:
		return false
	}
}

func (a *mdbArchive) hasFile(name string) bool {
	_, ok := a.entries[name]
	return ok
}

func (a *mdbArchive) openEntry(ctx context.Context, name string, maxBytes int64) (io.ReadCloser, *zip.File, error) {
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
	}
	f, ok := a.entries[name]
	if !ok {
		return nil, nil, newError(ErrNotFound, name, "entry does not exist in package", nil)
	}
	if maxBytes <= 0 || maxBytes > a.cfg.limits.MaxEntryBytes {
		maxBytes = a.cfg.limits.MaxEntryBytes
	}
	if f.UncompressedSize64 > uint64(maxBytes) {
		return nil, nil, newError(ErrResourceLimit, name, fmt.Sprintf("entry size %d exceeds limit %d", f.UncompressedSize64, maxBytes), nil)
	}

	rc, err := f.Open()
	if err != nil {
		return nil, nil, newError(ErrMalformedPackage, name, "failed to open ZIP entry", err)
	}

	remainingTotal := a.cfg.limits.MaxTotalBytes - a.bytesRead.Load()
	if remainingTotal <= 0 {
		_ = rc.Close()
		return nil, nil, newError(ErrResourceLimit, name, fmt.Sprintf("session total read limit %d exceeded", a.cfg.limits.MaxTotalBytes), nil)
	}
	effectiveMax := maxBytes
	if remainingTotal < effectiveMax {
		effectiveMax = remainingTotal
	}

	bounded := zipguard.NewBoundedReadCloser(
		rc,
		ctx,
		effectiveMax,
		f.CompressedSize64,
		a.cfg.limits.MaxCompressionRatio,
		a.cfg.limits.RatioGraceBytes,
		func(msg string) error {
			return newError(ErrResourceLimit, name, msg, nil)
		},
	)

	return &trackingReadCloser{
		inner:   bounded,
		name:    name,
		archive: a,
		entry:   f,
	}, f, nil
}

func (a *mdbArchive) readEntryBytes(ctx context.Context, name string, maxBytes int64) ([]byte, error) {
	rc, _, err := a.openEntry(ctx, name, maxBytes)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rc.Close() }()

	data, err := io.ReadAll(rc)
	if err != nil {
		return nil, err
	}
	return data, nil
}

func (a *mdbArchive) close() error {
	if a.closer != nil {
		c := a.closer
		a.closer = nil
		return c.Close()
	}
	return nil
}

type trackingReadCloser struct {
	inner     io.ReadCloser
	name      string
	archive   *mdbArchive
	entry     *zip.File
	totalRead int64
}

func (t *trackingReadCloser) Read(p []byte) (int, error) {
	n, err := t.inner.Read(p)
	if n > 0 {
		t.totalRead += int64(n)
		if t.archive.bytesRead.Add(int64(n)) > t.archive.cfg.limits.MaxTotalBytes {
			return n, newError(ErrResourceLimit, t.name, "cumulative uncompressed bytes exceed MaxTotalBytes", nil)
		}
	}
	if err != nil && !errors.Is(err, io.EOF) {
		// Wrap raw zip/zstd decode errors cleanly while preserving context/MDB errors.
		var mdbErr *Error
		if errors.As(err, &mdbErr) || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return n, err
		}
		return n, newError(ErrMalformedPackage, t.name, "entry decompression or CRC check failed", err)
	}
	if errors.Is(err, io.EOF) && uint64(t.totalRead) != t.entry.UncompressedSize64 {
		return n, newError(ErrMalformedPackage, t.name, fmt.Sprintf("decompressed size %d does not match header size %d", t.totalRead, t.entry.UncompressedSize64), nil)
	}
	return n, err
}

func (t *trackingReadCloser) Close() error {
	return t.inner.Close()
}
