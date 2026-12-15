package mdb

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"strings"
	"sync"
	"unicode/utf8"
)

// Reader provides safe, on-demand read and validation access to an MDB 1.0 package.
type Reader struct {
	mu       sync.RWMutex
	archive  *mdbArchive
	manifest Manifest
	cfg      readerConfig
	closed   bool
}

// Open opens an MDB package from a filesystem path.
func Open(filePath string, opts ...ReaderOption) (*Reader, error) {
	f, err := os.Open(filePath)
	if err != nil {
		return nil, newError(ErrMalformedPackage, filePath, "failed to open MDB file", err)
	}
	info, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return nil, newError(ErrMalformedPackage, filePath, "failed to stat MDB file", err)
	}
	r, err := openFromReaderAt(f, info.Size(), f, opts...)
	if err != nil {
		_ = f.Close()
		return nil, err
	}
	return r, nil
}

// OpenReaderAt opens an MDB package from an io.ReaderAt of known byte size.
func OpenReaderAt(r io.ReaderAt, size int64, opts ...ReaderOption) (*Reader, error) {
	if r == nil {
		return nil, newError(ErrMalformedPackage, "", "nil ReaderAt", nil)
	}
	return openFromReaderAt(r, size, nil, opts...)
}

func openFromReaderAt(ra io.ReaderAt, size int64, closer io.Closer, opts ...ReaderOption) (*Reader, error) {
	cfg := defaultReaderConfig()
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	cfg.limits = cfg.limits.withDefaults()

	arch, err := openArchive(ra, size, closer, cfg)
	if err != nil {
		return nil, err
	}

	if !arch.hasFile("manifest.yaml") {
		return nil, newError(ErrMalformedPackage, "manifest.yaml", "required manifest.yaml is missing", nil)
	}

	ctx := context.Background()
	manifestBytes, err := arch.readEntryBytes(ctx, "manifest.yaml", cfg.limits.MaxManifestBytes)
	if err != nil {
		return nil, err
	}

	m, err := ParseAndValidateManifest(manifestBytes, cfg.limits)
	if err != nil {
		return nil, err
	}

	// Verify required package files exist.
	if !arch.hasFile(m.Book.Summary) {
		return nil, newError(ErrNotFound, m.Book.Summary, "required summary.md is missing", nil)
	}
	if m.Book.Cover != "" && !arch.hasFile(m.Book.Cover) {
		return nil, newError(ErrNotFound, m.Book.Cover, "declared cover asset is missing", nil)
	}
	for _, ch := range m.Content.Chapters {
		if !arch.hasFile(ch.File) {
			return nil, newError(ErrNotFound, ch.File, fmt.Sprintf("declared chapter %q file is missing", ch.ID), nil)
		}
	}

	r := &Reader{
		archive:  arch,
		manifest: m,
		cfg:      cfg,
	}

	if cfg.verifyChecksums && arch.hasFile(checksumFileName) {
		if err := r.verifyChecksums(ctx); err != nil {
			return nil, err
		}
	}

	return r, nil
}

// Manifest returns a deep copy of the parsed manifest.
func (r *Reader) Manifest() Manifest {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.manifest.Clone()
}

// Entries returns a sorted copy of regular file entry paths in the package.
func (r *Reader) Entries() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if r.closed {
		return nil
	}
	out := make([]string, len(r.archive.entryNames))
	copy(out, r.archive.entryNames)
	return out
}

// Summary reads and validates UTF-8 bytes of summary.md.
func (r *Reader) Summary(ctx context.Context) ([]byte, error) {
	return r.readTextEntry(ctx, r.manifest.Book.Summary)
}

// Chapter reads and validates UTF-8 bytes of a chapter by its manifest ID.
func (r *Reader) Chapter(ctx context.Context, id string) ([]byte, error) {
	r.mu.RLock()
	if r.closed {
		r.mu.RUnlock()
		return nil, ErrClosed
	}
	ch, ok := r.manifest.ChapterByID(id)
	r.mu.RUnlock()
	if !ok {
		return nil, newError(ErrNotFound, id, "chapter ID not found in manifest", nil)
	}
	return r.readTextEntry(ctx, ch.File)
}

// ChapterByIndex reads and validates UTF-8 bytes of a chapter by its 1-based reading index.
func (r *Reader) ChapterByIndex(ctx context.Context, index int) ([]byte, error) {
	r.mu.RLock()
	if r.closed {
		r.mu.RUnlock()
		return nil, ErrClosed
	}
	ch, ok := r.manifest.ChapterByIndex(index)
	r.mu.RUnlock()
	if !ok {
		return nil, newError(ErrNotFound, fmt.Sprintf("index:%d", index), "chapter index not found in manifest", nil)
	}
	return r.readTextEntry(ctx, ch.File)
}

// OpenAsset opens a bounded stream for a package-relative resource path.
func (r *Reader) OpenAsset(ctx context.Context, name string) (io.ReadCloser, error) {
	if err := ValidatePackagePath(name); err != nil {
		return nil, err
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	if r.closed {
		return nil, ErrClosed
	}
	rc, _, err := r.archive.openEntry(ctx, name, r.cfg.limits.MaxEntryBytes)
	return rc, err
}

// ReadAsset reads a package-relative asset into memory within configured resource limits.
func (r *Reader) ReadAsset(ctx context.Context, name string) ([]byte, error) {
	rc, err := r.OpenAsset(ctx, name)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rc.Close() }()
	return io.ReadAll(rc)
}

func (r *Reader) readTextEntry(ctx context.Context, name string) ([]byte, error) {
	r.mu.RLock()
	if r.closed {
		r.mu.RUnlock()
		return nil, ErrClosed
	}
	arch := r.archive
	maxBytes := r.cfg.limits.MaxEntryBytes
	r.mu.RUnlock()

	data, err := arch.readEntryBytes(ctx, name, maxBytes)
	if err != nil {
		return nil, err
	}
	if !utf8.Valid(data) {
		return nil, newError(ErrMalformedPackage, name, "text entry is not valid UTF-8", nil)
	}
	return data, nil
}

// Validate performs deep verification of manifest, required files, readable UTF-8 text entries,
// image pixel bounds, and optional checksums.sha256.
func (r *Reader) Validate(ctx context.Context, mode ValidationMode) []Diagnostic {
	if ctx == nil {
		ctx = context.Background()
	}
	var diags []Diagnostic

	r.mu.RLock()
	if r.closed {
		r.mu.RUnlock()
		return []Diagnostic{{
			Severity: SeverityError,
			Code:     "READER_CLOSED",
			Message:  ErrClosed.Error(),
			Err:      ErrClosed,
		}}
	}
	arch := r.archive
	m := r.manifest.Clone()
	limits := r.cfg.limits
	r.mu.RUnlock()

	if err := ValidateManifest(m, limits); err != nil {
		diags = append(diags, Diagnostic{
			Severity: SeverityError,
			Code:     "MANIFEST_INVALID",
			Path:     "manifest.yaml",
			Message:  err.Error(),
			Err:      err,
		})
	}

	if mode == ValidationStrict {
		// Check Deflate usage in strict mode.
		for _, name := range arch.entryNames {
			if f := arch.entries[name]; CompressionMethod(f.Method) == CompressionDeflate {
				diags = append(diags, Diagnostic{
					Severity: SeverityError,
					Code:     "STRICT_DEFLATE_DISALLOWED",
					Path:     name,
					Message:  "Deflate compression is not part of mandatory MDB 1.0 methods (Stored or Method 93)",
					Err:      newError(ErrUnsupportedCompression, name, "Deflate disallowed in strict validation mode", nil),
				})
			}
		}
		// Check unique chapter titles in strict mode.
		seenTitles := make(map[string]struct{}, len(m.Content.Chapters))
		for _, ch := range m.Content.Chapters {
			if _, dup := seenTitles[ch.Title]; dup {
				diags = append(diags, Diagnostic{
					Severity: SeverityWarning,
					Code:     "DUPLICATE_CHAPTER_TITLE",
					Path:     ch.File,
					Message:  fmt.Sprintf("duplicate chapter title %q", ch.Title),
				})
			}
			seenTitles[ch.Title] = struct{}{}
		}
	}

	// Verify summary UTF-8 & readability.
	if _, err := r.readTextEntry(ctx, m.Book.Summary); err != nil {
		diags = append(diags, Diagnostic{
			Severity: SeverityError,
			Code:     "SUMMARY_READ_ERROR",
			Path:     m.Book.Summary,
			Message:  err.Error(),
			Err:      err,
		})
	}

	// Verify all declared chapters are readable and valid UTF-8.
	for _, ch := range m.Content.Chapters {
		if ctx.Err() != nil {
			diags = append(diags, Diagnostic{
				Severity: SeverityError,
				Code:     "CONTEXT_CANCELED",
				Path:     ch.File,
				Message:  ctx.Err().Error(),
				Err:      ctx.Err(),
			})
			return diags
		}
		if _, err := r.readTextEntry(ctx, ch.File); err != nil {
			diags = append(diags, Diagnostic{
				Severity: SeverityError,
				Code:     "CHAPTER_READ_ERROR",
				Path:     ch.File,
				Message:  err.Error(),
				Err:      err,
			})
		}
	}

	// Verify cover and image assets against size and pixel limits.
	for _, name := range arch.entryNames {
		if !isImageAssetPath(name) {
			continue
		}
		if ctx.Err() != nil {
			diags = append(diags, Diagnostic{
				Severity: SeverityError,
				Code:     "CONTEXT_CANCELED",
				Path:     name,
				Message:  ctx.Err().Error(),
				Err:      ctx.Err(),
			})
			return diags
		}
		data, err := arch.readEntryBytes(ctx, name, limits.MaxImageBytes)
		if err != nil {
			diags = append(diags, Diagnostic{
				Severity: SeverityError,
				Code:     "IMAGE_LIMIT_OR_READ_ERROR",
				Path:     name,
				Message:  err.Error(),
				Err:      err,
			})
			continue
		}
		w, h, _, err := InspectImageDimensions(data)
		if err == nil {
			pixels := int64(w) * int64(h)
			if w <= 0 || h <= 0 || pixels > limits.MaxImagePixels {
				diags = append(diags, Diagnostic{
					Severity: SeverityError,
					Code:     "IMAGE_PIXELS_EXCEEDED",
					Path:     name,
					Message:  fmt.Sprintf("image dimensions %dx%d (%d pixels) exceed limit %d", w, h, pixels, limits.MaxImagePixels),
					Err:      newError(ErrResourceLimit, name, "image pixel limit exceeded", nil),
				})
			}
		}
	}

	// Verify optional checksums.sha256 if present.
	if arch.hasFile(checksumFileName) {
		if err := r.verifyChecksums(ctx); err != nil {
			diags = append(diags, Diagnostic{
				Severity: SeverityError,
				Code:     "CHECKSUM_MISMATCH",
				Path:     checksumFileName,
				Message:  err.Error(),
				Err:      err,
			})
		}
	}

	return diags
}

func (r *Reader) verifyChecksums(ctx context.Context) error {
	data, err := r.archive.readEntryBytes(ctx, checksumFileName, r.cfg.limits.MaxChecksumsBytes)
	if err != nil {
		return err
	}
	if !utf8.Valid(data) {
		return newError(ErrChecksumMismatch, checksumFileName, "checksums.sha256 is not valid UTF-8", nil)
	}
	entries, err := ParseChecksums(data)
	if err != nil {
		return err
	}
	for _, item := range entries {
		if !r.archive.hasFile(item.Path) {
			return newError(ErrChecksumMismatch, item.Path, "file listed in checksums.sha256 is missing", nil)
		}
		content, err := r.archive.readEntryBytes(ctx, item.Path, r.cfg.limits.MaxEntryBytes)
		if err != nil {
			return err
		}
		actual := sha256Hex(content)
		if !strings.EqualFold(actual, item.Digest) {
			return newError(ErrChecksumMismatch, item.Path, fmt.Sprintf("expected SHA-256 %s, got %s", item.Digest, actual), nil)
		}
	}
	return nil
}

func isImageAssetPath(p string) bool {
	switch strings.ToLower(path.Ext(p)) {
	case ".jpg", ".jpeg", ".png", ".gif", ".webp":
		return true
	default:
		return false
	}
}

// Close releases underlying file handles and resources.
func (r *Reader) Close() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return nil
	}
	r.closed = true
	if r.archive != nil {
		return r.archive.close()
	}
	return nil
}

// HasErrors reports whether any diagnostic has Error severity.
func HasErrors(diags []Diagnostic) bool {
	for _, d := range diags {
		if d.Severity == SeverityError {
			return true
		}
	}
	return false
}

// FirstError returns the first error-level diagnostic wrapped error, or nil.
func FirstError(diags []Diagnostic) error {
	for _, d := range diags {
		if d.Severity == SeverityError {
			if d.Err != nil {
				return d.Err
			}
			return errors.New(d.Message)
		}
	}
	return nil
}
