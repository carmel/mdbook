package mdb

import "github.com/klauspost/compress/zstd"

// CompressionMethod represents a ZIP compression method identifier supported by MDB.
type CompressionMethod uint16

const (
	// CompressionStore writes uncompressed ZIP entries (Method 0).
	CompressionStore CompressionMethod = 0
	// CompressionDeflate writes Deflate-compressed ZIP entries (Method 8, optional compat only).
	CompressionDeflate CompressionMethod = 8
	// CompressionZstd writes Zstandard-compressed ZIP entries (Method 93, MDB 1.0 default).
	CompressionZstd CompressionMethod = zstd.ZipMethodWinZip
)

type readerConfig struct {
	limits          Limits
	allowDeflate    bool
	verifyCRC       bool
	verifyChecksums bool
}

func defaultReaderConfig() readerConfig {
	return readerConfig{
		limits:          DefaultLimits(),
		allowDeflate:    true,
		verifyCRC:       true,
		verifyChecksums: false,
	}
}

// ReaderOption configures an MDB Reader.
type ReaderOption func(*readerConfig)

// WithLimits overrides resource and ZIP-bomb limits for reading.
func WithLimits(l Limits) ReaderOption {
	return func(c *readerConfig) {
		c.limits = l.withDefaults()
	}
}

// WithAllowDeflate controls whether optional ZIP Deflate (Method 8) entries are accepted.
// Stored (0) and Zstandard (93) are always accepted.
func WithAllowDeflate(allow bool) ReaderOption {
	return func(c *readerConfig) {
		c.allowDeflate = allow
	}
}

// WithVerifyCRC controls whether ZIP entry CRC-32 checksums are verified on read.
func WithVerifyCRC(verify bool) ReaderOption {
	return func(c *readerConfig) {
		c.verifyCRC = verify
	}
}

// WithVerifyChecksums controls whether Open verifies checksums.sha256 automatically when present.
func WithVerifyChecksums(verify bool) ReaderOption {
	return func(c *readerConfig) {
		c.verifyChecksums = verify
	}
}

type writerConfig struct {
	defaultMethod   CompressionMethod
	zstdLevel       zstd.EncoderLevel
	includeChecksum bool
}

func defaultWriterConfig() writerConfig {
	return writerConfig{
		defaultMethod:   CompressionZstd,
		zstdLevel:       zstd.SpeedDefault,
		includeChecksum: false,
	}
}

// WriterOption configures an MDB Writer.
type WriterOption func(*writerConfig)

// WithCompressionMethod sets the default compression method for text entries (default CompressionZstd).
func WithCompressionMethod(method CompressionMethod) WriterOption {
	return func(c *writerConfig) {
		c.defaultMethod = method
	}
}

// WithZstdLevel sets the Zstandard encoder level used for Method 93 entries.
func WithZstdLevel(level zstd.EncoderLevel) WriterOption {
	return func(c *writerConfig) {
		c.zstdLevel = level
	}
}

// WithChecksums enables writing checksums.sha256 for all package entries.
func WithChecksums(enable bool) WriterOption {
	return func(c *writerConfig) {
		c.includeChecksum = enable
	}
}
