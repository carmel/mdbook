package mdb

// Limits bounds ZIP inspection, decompression, and image metadata checks to defend against
// malformed packages and ZIP bombs.
type Limits struct {
	// MaxEntries is the maximum number of ZIP central directory entries permitted.
	MaxEntries int
	// MaxManifestBytes is the maximum uncompressed size of manifest.yaml.
	MaxManifestBytes int64
	// MaxChapters is the maximum number of chapters allowed in a manifest.
	MaxChapters int
	// MaxEntryBytes is the maximum uncompressed size of any single ZIP entry.
	MaxEntryBytes int64
	// MaxTotalBytes is the maximum aggregate uncompressed bytes allowed across the package/session.
	MaxTotalBytes int64
	// MaxCompressionRatio is the maximum permitted ratio (uncompressed / compressed) once
	// uncompressed size exceeds RatioGraceBytes.
	MaxCompressionRatio float64
	// RatioGraceBytes is the uncompressed size threshold below which small entries are exempt from
	// compression ratio checks (prevents false positives on small highly-compressible text).
	RatioGraceBytes int64
	// MaxChecksumsBytes is the maximum uncompressed size of checksums.sha256.
	MaxChecksumsBytes int64
	// MaxImageBytes is the maximum file size for image assets during validation.
	MaxImageBytes int64
	// MaxImagePixels is the maximum decoded pixel count (width * height) for image assets.
	MaxImagePixels int64
}

// DefaultLimits returns conservative security defaults suitable for local MDB readers.
func DefaultLimits() Limits {
	return Limits{
		MaxEntries:          10000,
		MaxManifestBytes:    1 << 20,  // 1 MiB
		MaxChapters:         5000,
		MaxEntryBytes:       32 << 20, // 32 MiB
		MaxTotalBytes:       256 << 20, // 256 MiB
		MaxCompressionRatio: 100,
		RatioGraceBytes:     16 << 10, // 16 KiB
		MaxChecksumsBytes:   4 << 20,  // 4 MiB
		MaxImageBytes:       16 << 20, // 16 MiB
		MaxImagePixels:      40_000_000,
	}
}

func (l Limits) withDefaults() Limits {
	d := DefaultLimits()
	if l.MaxEntries <= 0 {
		l.MaxEntries = d.MaxEntries
	}
	if l.MaxManifestBytes <= 0 {
		l.MaxManifestBytes = d.MaxManifestBytes
	}
	if l.MaxChapters <= 0 {
		l.MaxChapters = d.MaxChapters
	}
	if l.MaxEntryBytes <= 0 {
		l.MaxEntryBytes = d.MaxEntryBytes
	}
	if l.MaxTotalBytes <= 0 {
		l.MaxTotalBytes = d.MaxTotalBytes
	}
	if l.MaxCompressionRatio <= 0 {
		l.MaxCompressionRatio = d.MaxCompressionRatio
	}
	if l.RatioGraceBytes < 0 {
		l.RatioGraceBytes = d.RatioGraceBytes
	}
	if l.MaxChecksumsBytes <= 0 {
		l.MaxChecksumsBytes = d.MaxChecksumsBytes
	}
	if l.MaxImageBytes <= 0 {
		l.MaxImageBytes = d.MaxImageBytes
	}
	if l.MaxImagePixels <= 0 {
		l.MaxImagePixels = d.MaxImagePixels
	}
	return l
}
