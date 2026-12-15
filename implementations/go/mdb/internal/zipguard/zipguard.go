package zipguard

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"strings"
	"unicode/utf8"

	"github.com/klauspost/compress/zip"
)

const (
	unixTypeMask = 0xf000
	unixTypeFIFO = 0x1000
	unixTypeChr  = 0x2000
	unixTypeDir  = 0x4000
	unixTypeBlk  = 0x6000
	unixTypeReg  = 0x8000
	unixTypeLnk  = 0xa000
	unixTypeSock = 0xc000
)

// ValidateEntryName enforces OS-independent POSIX path rules on a ZIP entry name.
func ValidateEntryName(name string, allowDirTrailingSlash bool) error {
	if name == "" {
		return errors.New("entry name must not be empty")
	}
	if !utf8.ValidString(name) {
		return errors.New("entry name is not valid UTF-8")
	}
	if strings.ContainsRune(name, '\x00') {
		return errors.New("entry name contains NUL byte")
	}
	if strings.ContainsRune(name, '\\') {
		return errors.New("entry name must not contain backslash")
	}
	if strings.HasPrefix(name, "/") {
		return errors.New("entry name must not be an absolute path")
	}
	if len(name) >= 2 && isASCIIAlpha(name[0]) && name[1] == ':' {
		return errors.New("entry name must not contain a drive prefix")
	}

	trimmed := name
	if strings.HasSuffix(name, "/") {
		if !allowDirTrailingSlash {
			return errors.New("file entry name must not end with '/'")
		}
		trimmed = strings.TrimSuffix(name, "/")
		if trimmed == "" {
			return errors.New("entry name must not be '/'")
		}
	}

	segments := strings.Split(trimmed, "/")
	for _, seg := range segments {
		if seg == "" {
			return errors.New("entry name contains empty path segment")
		}
		if seg == "." || seg == ".." {
			return fmt.Errorf("entry name contains forbidden segment %q", seg)
		}
	}
	return nil
}

func isASCIIAlpha(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
}

// CheckEntrySecurity validates encryption flags, symlinks, and non-regular file modes.
func CheckEntrySecurity(fh *zip.FileHeader) error {
	if fh.Flags&0x01 != 0 || fh.Flags&0x40 != 0 || fh.Method == 99 {
		return errors.New("encrypted ZIP entries are not supported")
	}

	isDirName := strings.HasSuffix(fh.Name, "/")
	unixMode := fh.ExternalAttrs >> 16
	fileType := unixMode & unixTypeMask

	if fileType == unixTypeLnk {
		return errors.New("symbolic link entries are forbidden")
	}

	if isDirName {
		if fileType != 0 && fileType != unixTypeDir {
			return fmt.Errorf("invalid file mode 0x%x for directory entry", fileType)
		}
		if fh.UncompressedSize64 != 0 {
			return errors.New("directory entry must have zero uncompressed size")
		}
		return nil
	}

	if fileType != 0 && fileType != unixTypeReg {
		return fmt.Errorf("non-regular file mode 0x%x is forbidden", fileType)
	}

	// Check DOS directory / volume label attributes when Unix mode is absent.
	if fileType == 0 && (fh.ExternalAttrs&0x18) != 0 {
		return errors.New("directory or volume label attribute on file entry is forbidden")
	}
	return nil
}

// CheckCompressionRatio checks whether uncompressed/compressed exceeds maxRatio after graceBytes.
func CheckCompressionRatio(compressed, uncompressed uint64, maxRatio float64, graceBytes int64) error {
	if maxRatio <= 0 || int64(uncompressed) <= graceBytes {
		return nil
	}
	if compressed == 0 {
		return fmt.Errorf("suspicious compression ratio: %d bytes uncompressed from 0 compressed bytes", uncompressed)
	}
	ratio := float64(uncompressed) / float64(compressed)
	if ratio > maxRatio {
		return fmt.Errorf("compression ratio %.1f exceeds limit %.1f", ratio, maxRatio)
	}
	return nil
}

// CheckCentralDirectorySecurity inspects EOCD fields in r to reject multi-volume ZIP files.
func CheckCentralDirectorySecurity(r io.ReaderAt, size int64) error {
	if size < 22 {
		return errors.New("ZIP file too small for End of Central Directory")
	}
	tailSize := int64(65535 + 22)
	if tailSize > size {
		tailSize = size
	}
	buf := make([]byte, tailSize)
	if _, err := r.ReadAt(buf, size-tailSize); err != nil && !errors.Is(err, io.EOF) {
		return fmt.Errorf("failed reading ZIP tail: %w", err)
	}
	sig := []byte{0x50, 0x4b, 0x05, 0x06}
	for i := len(buf) - 22; i >= 0; i-- {
		if bytes.Equal(buf[i:i+4], sig) {
			commentLen := int(binary.LittleEndian.Uint16(buf[i+20 : i+22]))
			if i+22+commentLen != len(buf) {
				continue
			}
			thisDisk := binary.LittleEndian.Uint16(buf[i+4 : i+6])
			cdDisk := binary.LittleEndian.Uint16(buf[i+6 : i+8])
			if thisDisk != 0 || cdDisk != 0 {
				return errors.New("multi-volume ZIP files are not supported")
			}
			return nil
		}
	}
	return nil
}

// BoundedReadCloser wraps an io.ReadCloser with context cancellation, max byte limit, and
// streaming compression ratio enforcement to guard against forged ZIP headers and ZIP bombs.
type BoundedReadCloser struct {
	rc             io.ReadCloser
	ctx            context.Context
	maxBytes       int64
	compressedSize uint64
	maxRatio       float64
	graceBytes     int64
	readBytes      int64
	newLimitErr    func(msg string) error
}

// NewBoundedReadCloser constructs a BoundedReadCloser.
func NewBoundedReadCloser(
	rc io.ReadCloser,
	ctx context.Context,
	maxBytes int64,
	compressedSize uint64,
	maxRatio float64,
	graceBytes int64,
	newLimitErr func(msg string) error,
) *BoundedReadCloser {
	if ctx == nil {
		ctx = context.Background()
	}
	return &BoundedReadCloser{
		rc:             rc,
		ctx:            ctx,
		maxBytes:       maxBytes,
		compressedSize: compressedSize,
		maxRatio:       maxRatio,
		graceBytes:     graceBytes,
		newLimitErr:    newLimitErr,
	}
}

func (b *BoundedReadCloser) Read(p []byte) (int, error) {
	if err := b.ctx.Err(); err != nil {
		return 0, err
	}
	if len(p) == 0 {
		return 0, nil
	}
	remaining := b.maxBytes - b.readBytes
	if remaining <= 0 {
		// Probe 1 byte to check if stream actually exceeds maxBytes.
		var probe [1]byte
		n, err := b.rc.Read(probe[:])
		if n > 0 {
			return 0, b.newLimitErr(fmt.Sprintf("entry uncompressed size exceeds limit of %d bytes", b.maxBytes))
		}
		if err != nil {
			return 0, err
		}
		return 0, io.EOF
	}
	if int64(len(p)) > remaining {
		p = p[:remaining]
	}
	n, err := b.rc.Read(p)
	if n > 0 {
		b.readBytes += int64(n)
		if ratioErr := CheckCompressionRatio(b.compressedSize, uint64(b.readBytes), b.maxRatio, b.graceBytes); ratioErr != nil {
			return n, b.newLimitErr(ratioErr.Error())
		}
	}
	return n, err
}

func (b *BoundedReadCloser) Close() error {
	return b.rc.Close()
}
