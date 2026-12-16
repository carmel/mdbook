package mdb

import (
	"context"
	"fmt"
	"io"
	"sort"
	"unicode/utf8"

	"github.com/klauspost/compress/zip"
	"github.com/klauspost/compress/zstd"
)

type stagedChapter struct {
	chapter Chapter
	data    []byte
}

// Writer constructs valid MDB 1.0 ZIP archives using Method 93 (Zstandard) by default for text
// and Stored for pre-compressed media.
type Writer struct {
	dst         io.Writer
	cfg         writerConfig
	manifest    *Manifest
	summary     []byte
	hasSummary  bool
	chapters    map[string]stagedChapter
	chapterList []Chapter
	assets      map[string][]byte
	built       bool
}

// NewWriter creates a new MDB package Writer targeting w.
func NewWriter(w io.Writer, opts ...WriterOption) *Writer {
	cfg := defaultWriterConfig()
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	return &Writer{
		dst:      w,
		cfg:      cfg,
		chapters: make(map[string]stagedChapter),
		assets:   make(map[string][]byte),
	}
}

// SetManifest sets and validates the base Manifest for the package.
func (w *Writer) SetManifest(m Manifest) error {
	clone := m.Clone()
	if clone.Format == "" {
		clone.Format = "MDB"
	}
	if clone.Version == "" {
		clone.Version = "1.0.0"
	}
	if clone.Book.Summary == "" {
		clone.Book.Summary = "summary.md"
	}
	if clone.Content.Type == "" {
		clone.Content.Type = "markdown"
	}
	if clone.Content.Encoding == "" {
		clone.Content.Encoding = "UTF-8"
	}
	if clone.Content.Markdown == "" {
		clone.Content.Markdown = "GFM"
	}
	w.manifest = &clone
	return nil
}

// SetSummary sets the UTF-8 Markdown content of summary.md.
func (w *Writer) SetSummary(src io.Reader) error {
	if src == nil {
		return newError(ErrValidation, "summary.md", "nil summary reader", nil)
	}
	data, err := io.ReadAll(src)
	if err != nil {
		return newError(ErrMalformedPackage, "summary.md", "failed reading summary", err)
	}
	if !utf8.Valid(data) {
		return newError(ErrValidation, "summary.md", "summary.md must be valid UTF-8", nil)
	}
	w.summary = data
	w.hasSummary = true
	return nil
}

// AddChapter adds a chapter and its UTF-8 Markdown content to the package.
func (w *Writer) AddChapter(chapter Chapter, src io.Reader) error {
	if src == nil {
		return newError(ErrValidation, chapter.File, "nil chapter reader", nil)
	}
	if err := ValidateChapterPath(chapter.File); err != nil {
		return err
	}
	if _, dup := w.chapters[chapter.File]; dup {
		return newError(ErrValidation, chapter.File, "duplicate chapter file path", nil)
	}
	for _, existing := range w.chapters {
		if existing.chapter.Index == chapter.Index {
			return newError(ErrValidation, chapter.File, fmt.Sprintf("duplicate chapter index %d", chapter.Index), nil)
		}
	}
	data, err := io.ReadAll(src)
	if err != nil {
		return newError(ErrMalformedPackage, chapter.File, "failed reading chapter content", err)
	}
	if !utf8.Valid(data) {
		return newError(ErrValidation, chapter.File, "chapter content must be valid UTF-8", nil)
	}

	chClone := chapter.Clone()
	w.chapters[chapter.File] = stagedChapter{chapter: chClone, data: data}
	w.chapterList = append(w.chapterList, chClone)
	return nil
}

// AddAsset adds an arbitrary package-relative asset (for example assets/cover.jpg).
func (w *Writer) AddAsset(name string, src io.Reader) error {
	if src == nil {
		return newError(ErrValidation, name, "nil asset reader", nil)
	}
	if err := ValidateAssetPath(name); err != nil {
		return err
	}
	if _, dup := w.assets[name]; dup {
		return newError(ErrValidation, name, "duplicate asset path", nil)
	}
	if _, dup := w.chapters[name]; dup {
		return newError(ErrValidation, name, "asset path conflicts with chapter path", nil)
	}
	data, err := io.ReadAll(src)
	if err != nil {
		return newError(ErrMalformedPackage, name, "failed reading asset content", err)
	}
	w.assets[name] = data
	return nil
}

// Build validates all package contents and writes the complete MDB ZIP archive.
func (w *Writer) Build(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if w.built {
		return newError(ErrValidation, "", "writer Build has already been called", nil)
	}
	if w.dst == nil {
		return newError(ErrValidation, "", "nil destination writer", nil)
	}
	if w.manifest == nil {
		return newError(ErrValidation, "manifest.yaml", "manifest has not been set", nil)
	}
	if !w.hasSummary {
		return newError(ErrValidation, "summary.md", "summary.md has not been set", nil)
	}

	m := w.manifest.Clone()
	if len(m.Content.Chapters) == 0 {
		// Derive manifest chapters from AddChapter calls sorted by Index.
		chapters := make([]Chapter, len(w.chapterList))
		for i, ch := range w.chapterList {
			chapters[i] = ch.Clone()
		}
		sort.Slice(chapters, func(i, j int) bool {
			return chapters[i].Index < chapters[j].Index
		})
		m.Content.Chapters = chapters
	} else {
		// Verify 1:1 correspondence between declared manifest chapters and added chapter streams.
		if len(m.Content.Chapters) != len(w.chapters) {
			return newError(ErrValidation, "manifest.yaml", fmt.Sprintf("manifest declares %d chapters, but %d were added", len(m.Content.Chapters), len(w.chapters)), nil)
		}
		for _, declared := range m.Content.Chapters {
			staged, ok := w.chapters[declared.File]
			if !ok {
				return newError(ErrValidation, declared.File, fmt.Sprintf("declared chapter at index %d has no content added", declared.Index), nil)
			}
			if staged.chapter.Index != declared.Index || staged.chapter.Title != declared.Title {
				return newError(ErrValidation, declared.File, fmt.Sprintf("added chapter metadata does not match manifest entry at index %d", declared.Index), nil)
			}
		}
	}

	if err := ValidateManifest(m, DefaultLimits()); err != nil {
		return err
	}
	if m.Book.Cover != "" {
		if _, ok := w.assets[m.Book.Cover]; !ok {
			return newError(ErrNotFound, m.Book.Cover, "manifest declares cover but asset was not added", nil)
		}
	}

	manifestBytes, err := encodeManifestYAML(m)
	if err != nil {
		return err
	}
	// Re-verify encoded manifest round-trips cleanly under restricted YAML + schema rules.
	if _, err := ParseAndValidateManifest(manifestBytes, DefaultLimits()); err != nil {
		return err
	}

	files := make(map[string][]byte, 2+len(w.chapters)+len(w.assets))
	files["manifest.yaml"] = manifestBytes
	files[m.Book.Summary] = w.summary
	for p, ch := range w.chapters {
		files[p] = ch.data
	}
	for p, data := range w.assets {
		files[p] = data
	}
	if w.cfg.includeChecksum {
		files[checksumFileName] = FormatChecksums(files)
	}

	zw := zip.NewWriter(w.dst)
	zw.RegisterCompressor(zstd.ZipMethodWinZip, zstd.ZipCompressor(zstd.WithEncoderLevel(w.cfg.zstdLevel)))
	if w.cfg.defaultMethod == CompressionZstd || w.cfg.defaultMethod == CompressionStore || w.cfg.defaultMethod == CompressionDeflate {
		// Allowed writer methods.
	} else {
		return newError(ErrUnsupportedCompression, "", fmt.Sprintf("unsupported writer compression method %d", w.cfg.defaultMethod), nil)
	}

	paths := make([]string, 0, len(files))
	for p := range files {
		paths = append(paths, p)
	}
	sort.Strings(paths)

	for _, p := range paths {
		if err := ctx.Err(); err != nil {
			_ = zw.Close()
			return err
		}
		method := uint16(w.cfg.defaultMethod)
		if isPrecompressedAsset(p) {
			method = uint16(CompressionStore)
		}
		fh := &zip.FileHeader{
			Name:   p,
			Method: method,
		}
		fw, err := zw.CreateHeader(fh)
		if err != nil {
			_ = zw.Close()
			return newError(ErrMalformedPackage, p, "failed creating ZIP entry", err)
		}
		if _, err := fw.Write(files[p]); err != nil {
			_ = zw.Close()
			return newError(ErrMalformedPackage, p, "failed writing ZIP entry", err)
		}
	}

	if err := zw.Close(); err != nil {
		return newError(ErrMalformedPackage, "", "failed finalizing ZIP central directory", err)
	}
	w.built = true
	return nil
}
