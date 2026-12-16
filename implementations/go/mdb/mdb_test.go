package mdb_test

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/carmel/mdbook/implementations/go/mdb"
	kzip "github.com/klauspost/compress/zip"
	"github.com/klauspost/compress/zstd"
)

func sampleMinimalManifest() mdb.Manifest {
	return mdb.Manifest{
		Format:  "MDB",
		Version: "1.0.0",
		Book: mdb.BookMetadata{
			ID:       "550e8400-e29b-41d4-a716-446655440000",
			Title:    "示例书籍",
			Author:   []string{"作者姓名"},
			Language: "zh-CN",
			Summary:  "summary.md",
		},
		Content: mdb.ContentMetadata{
			Type:     "markdown",
			Encoding: "UTF-8",
			Markdown: "GFM",
			Chapters: []mdb.Chapter{
				{
					Index: 1,
					Title: "第一章",
					File:  "chapters/0001.md",
				},
			},
		},
	}
}

func makeMinimalPNG(width, height uint32) []byte {
	var buf bytes.Buffer
	buf.Write([]byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a})
	var ihdr [13]byte
	binary.BigEndian.PutUint32(ihdr[0:4], width)
	binary.BigEndian.PutUint32(ihdr[4:8], height)
	ihdr[8] = 8 // bit depth
	ihdr[9] = 2 // color type RGB
	_ = binary.Write(&buf, binary.BigEndian, uint32(13))
	buf.WriteString("IHDR")
	buf.Write(ihdr[:])
	_ = binary.Write(&buf, binary.BigEndian, uint32(0)) // dummy CRC
	return buf.Bytes()
}

func makeMinimalJPEG(width, height uint16) []byte {
	var buf bytes.Buffer
	buf.Write([]byte{0xff, 0xd8}) // SOI
	buf.Write([]byte{0xff, 0xc0}) // SOF0
	_ = binary.Write(&buf, binary.BigEndian, uint16(11))
	buf.WriteByte(8) // precision
	_ = binary.Write(&buf, binary.BigEndian, height)
	_ = binary.Write(&buf, binary.BigEndian, width)
	buf.WriteByte(1) // components
	buf.Write([]byte{1, 0x11, 0})
	buf.Write([]byte{0xff, 0xd9}) // EOI
	return buf.Bytes()
}

func buildTestBookBytes(t *testing.T, opts ...mdb.WriterOption) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := mdb.NewWriter(&buf, opts...)

	m := sampleMinimalManifest()
	m.Book.Cover = "assets/cover.jpg"
	m.Book.Subtitle = "副标题"
	m.Book.Translator = []string{"译者甲"}
	m.Book.Editor = []string{"编辑乙"}
	m.Book.Publisher = "开源出版社"
	m.Book.Category = []string{"技术"}
	m.Book.Tags = []string{"Markdown", "Go"}
	m.Book.Description = "MDB 1.0 测试书籍"
	m.Book.PublishedAt = "2026-01-15"
	m.Book.UpdatedAt = "2026-02-20"
	m.Book.License = "Apache-2.0"
	m.Book.Rights = "Copyright 2026"
	m.Extensions = map[string]any{
		"org.example.custom": map[string]any{"series": "MDB"},
	}
	m.Content.Type = "markdown"
	m.Content.Chapters = []mdb.Chapter{
		{Index: 2, Title: "第二章", File: "chapters/0002.md"},
		{Index: 1, Title: "第一章", File: "chapters/0001.md"},
	}

	if err := w.SetManifest(m); err != nil {
		t.Fatalf("SetManifest: %v", err)
	}
	if err := w.SetSummary(strings.NewReader("# 简介\n\n这是一本测试书。")); err != nil {
		t.Fatalf("SetSummary: %v", err)
	}
	if err := w.AddChapter(m.Content.Chapters[0], strings.NewReader("# 第二章\n\n内容二。")); err != nil {
		t.Fatalf("AddChapter 2: %v", err)
	}
	if err := w.AddChapter(m.Content.Chapters[1], strings.NewReader("# 第一章\n\n内容一。\n\n![封面](../assets/cover.jpg)")); err != nil {
		t.Fatalf("AddChapter 1: %v", err)
	}
	if err := w.AddAsset("assets/cover.jpg", bytes.NewReader(makeMinimalJPEG(640, 480))); err != nil {
		t.Fatalf("AddAsset cover: %v", err)
	}
	if err := w.AddAsset("assets/diagram.svg", strings.NewReader(`<svg xmlns="http://www.w3.org/2000/svg"></svg>`)); err != nil {
		t.Fatalf("AddAsset svg: %v", err)
	}

	if err := w.Build(context.Background()); err != nil {
		t.Fatalf("Build: %v", err)
	}
	return buf.Bytes()
}

func TestEmbeddedSchemaMatchesRoot(t *testing.T) {
	embedded, err := os.ReadFile("manifest.schema.json")
	if err != nil {
		t.Fatalf("read embedded schema: %v", err)
	}
	rootSchema, err := os.ReadFile(filepath.Join("..", "..", "..", "manifest.schema.json"))
	if err != nil {
		t.Fatalf("read root schema: %v", err)
	}
	if !bytes.Equal(bytes.TrimSpace(embedded), bytes.TrimSpace(rootSchema)) {
		t.Fatalf("embedded manifest.schema.json diverges from repository root manifest.schema.json")
	}
}

func TestWriteReadRoundTripAndCompression(t *testing.T) {
	raw := buildTestBookBytes(t, mdb.WithChecksums(true))

	// Verify ZIP compression methods directly: Method 93 for text, Stored (0) for jpg.
	zr, err := kzip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatalf("kzip.NewReader: %v", err)
	}
	methods := make(map[string]uint16)
	for _, f := range zr.File {
		methods[f.Name] = f.Method
	}
	if methods["manifest.yaml"] != zstd.ZipMethodWinZip {
		t.Fatalf("manifest.yaml method = %d, want %d", methods["manifest.yaml"], zstd.ZipMethodWinZip)
	}
	if methods["chapters/0001.md"] != zstd.ZipMethodWinZip {
		t.Fatalf("chapters/0001.md method = %d, want %d", methods["chapters/0001.md"], zstd.ZipMethodWinZip)
	}
	if methods["assets/cover.jpg"] != uint16(mdb.CompressionStore) {
		t.Fatalf("assets/cover.jpg method = %d, want Stored (0)", methods["assets/cover.jpg"])
	}
	if methods["assets/diagram.svg"] != zstd.ZipMethodWinZip {
		t.Fatalf("assets/diagram.svg method = %d, want %d", methods["assets/diagram.svg"], zstd.ZipMethodWinZip)
	}

	r, err := mdb.OpenReaderAt(bytes.NewReader(raw), int64(len(raw)), mdb.WithVerifyChecksums(true))
	if err != nil {
		t.Fatalf("OpenReaderAt: %v", err)
	}
	defer func() { _ = r.Close() }()

	ctx := context.Background()
	m := r.Manifest()
	if m.Book.Title != "示例书籍" || m.Book.Subtitle != "副标题" {
		t.Fatalf("unexpected metadata: %+v", m.Book)
	}
	if m.Extensions["org.example.custom"] == nil {
		t.Fatalf("expected extension org.example.custom to be preserved")
	}

	// Mutating returned manifest must not affect Reader internal state.
	m.Book.Title = "HACKED"
	m.Content.Chapters[0].Title = "HACKED"
	if r.Manifest().Book.Title != "示例书籍" {
		t.Fatalf("Manifest() exposed mutable internal state")
	}

	summary, err := r.Summary(ctx)
	if err != nil {
		t.Fatalf("Summary: %v", err)
	}
	if !strings.Contains(string(summary), "测试书") {
		t.Fatalf("unexpected summary: %q", summary)
	}

	ch1, err := r.ChapterByIndex(ctx, 1)
	if err != nil {
		t.Fatalf("ChapterByIndex(1): %v", err)
	}
	if !strings.Contains(string(ch1), "第一章") {
		t.Fatalf("unexpected ch1: %q", ch1)
	}

	ch2, err := r.ChapterByIndex(ctx, 2)
	if err != nil {
		t.Fatalf("ChapterByIndex(2): %v", err)
	}
	if !strings.Contains(string(ch2), "第二章") {
		t.Fatalf("unexpected ch2: %q", ch2)
	}

	cover, err := r.ReadAsset(ctx, "assets/cover.jpg")
	if err != nil {
		t.Fatalf("ReadAsset: %v", err)
	}
	w, h, format, err := mdb.InspectImageDimensions(cover)
	if err != nil || w != 640 || h != 480 || format != "jpeg" {
		t.Fatalf("InspectImageDimensions = (%d, %d, %q, %v)", w, h, format, err)
	}

	if diags := r.Validate(ctx, mdb.ValidationStrict); mdb.HasErrors(diags) {
		t.Fatalf("unexpected validation diagnostics: %+v", diags)
	}
}

func TestOpenFileAndNonASCIIEntries(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "非ASCII书籍.mdb")

	var buf bytes.Buffer
	w := mdb.NewWriter(&buf)
	m := sampleMinimalManifest()
	m.Content.Chapters = []mdb.Chapter{
		{Index: 1, Title: "第一章·序幕", File: "chapters/第一章.md"},
	}
	_ = w.SetManifest(m)
	_ = w.SetSummary(strings.NewReader("摘要内容"))
	_ = w.AddChapter(m.Content.Chapters[0], strings.NewReader("# 序幕\n\n你好世界"))
	_ = w.AddAsset("assets/插图-1.png", bytes.NewReader(makeMinimalPNG(120, 80)))
	if err := w.Build(context.Background()); err != nil {
		t.Fatalf("Build: %v", err)
	}
	if err := os.WriteFile(outPath, buf.Bytes(), 0600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	r, err := mdb.Open(outPath)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer func() { _ = r.Close() }()

	data, err := r.ChapterByIndex(context.Background(), 1)
	if err != nil || string(data) != "# 序幕\n\n你好世界" {
		t.Fatalf("ChapterByIndex: %q, err=%v", data, err)
	}
	img, err := r.ReadAsset(context.Background(), "assets/插图-1.png")
	if err != nil {
		t.Fatalf("ReadAsset non-ASCII: %v", err)
	}
	wImg, hImg, fmtImg, err := mdb.InspectImageDimensions(img)
	if err != nil || wImg != 120 || hImg != 80 || fmtImg != "png" {
		t.Fatalf("PNG dimensions = (%d,%d,%s,%v)", wImg, hImg, fmtImg, err)
	}
}

func makeRawZIP(t *testing.T, entries []struct {
	name    string
	content []byte
	method  uint16
	flags   uint16
	extAttr uint32
	creator uint16
}) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := kzip.NewWriter(&buf)
	zw.RegisterCompressor(zstd.ZipMethodWinZip, zstd.ZipCompressor())
	for _, e := range entries {
		fh := &kzip.FileHeader{
			Name:           e.name,
			Method:         e.method,
			Flags:          e.flags,
			ExternalAttrs:  e.extAttr,
			CreatorVersion: e.creator,
		}
		fw, err := zw.CreateHeader(fh)
		if err != nil {
			t.Fatalf("CreateHeader %q: %v", e.name, err)
		}
		if _, err := fw.Write(e.content); err != nil {
			t.Fatalf("Write %q: %v", e.name, err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("zw.Close: %v", err)
	}
	return buf.Bytes()
}

const validManifestYAML = `format: MDB
version: "1.0.0"
book:
  id: "550e8400-e29b-41d4-a716-446655440000"
  title: "Test Book"
  author:
    - "Author"
  language: "en"
  summary: "summary.md"
content:
  type: markdown
  encoding: UTF-8
  markdown: GFM
  chapters:
    - index: 1
      title: "One"
      file: "chapters/0001.md"
`

func TestSecurityAndZIPRejections(t *testing.T) {
	tests := []struct {
		name    string
		build   func(t *testing.T) []byte
		wantErr error
		opts    []mdb.ReaderOption
	}{
		{
			name: "manifest.json rejected",
			build: func(t *testing.T) []byte {
				return makeRawZIP(t, []struct {
					name    string
					content []byte
					method  uint16
					flags   uint16
					extAttr uint32
					creator uint16
				}{
					{name: "manifest.yaml", content: []byte(validManifestYAML), method: 0},
					{name: "manifest.json", content: []byte(`{}`), method: 0},
					{name: "summary.md", content: []byte("sum"), method: 0},
					{name: "chapters/0001.md", content: []byte("ch1"), method: 0},
				})
			},
			wantErr: mdb.ErrMalformedPackage,
		},
		{
			name: "duplicate ZIP entry rejected",
			build: func(t *testing.T) []byte {
				return makeRawZIP(t, []struct {
					name    string
					content []byte
					method  uint16
					flags   uint16
					extAttr uint32
					creator uint16
				}{
					{name: "manifest.yaml", content: []byte(validManifestYAML), method: 0},
					{name: "summary.md", content: []byte("sum1"), method: 0},
					{name: "summary.md", content: []byte("sum2"), method: 0},
					{name: "chapters/0001.md", content: []byte("ch1"), method: 0},
				})
			},
			wantErr: mdb.ErrMalformedPackage,
		},
		{
			name: "traversal path rejected",
			build: func(t *testing.T) []byte {
				return makeRawZIP(t, []struct {
					name    string
					content []byte
					method  uint16
					flags   uint16
					extAttr uint32
					creator uint16
				}{
					{name: "manifest.yaml", content: []byte(validManifestYAML), method: 0},
					{name: "../escape.txt", content: []byte("evil"), method: 0},
					{name: "summary.md", content: []byte("sum"), method: 0},
					{name: "chapters/0001.md", content: []byte("ch1"), method: 0},
				})
			},
			wantErr: mdb.ErrPathViolation,
		},
		{
			name: "backslash path rejected",
			build: func(t *testing.T) []byte {
				return makeRawZIP(t, []struct {
					name    string
					content []byte
					method  uint16
					flags   uint16
					extAttr uint32
					creator uint16
				}{
					{name: "manifest.yaml", content: []byte(validManifestYAML), method: 0},
					{name: `assets\cover.jpg`, content: []byte("img"), method: 0},
					{name: "summary.md", content: []byte("sum"), method: 0},
					{name: "chapters/0001.md", content: []byte("ch1"), method: 0},
				})
			},
			wantErr: mdb.ErrPathViolation,
		},
		{
			name: "drive path rejected",
			build: func(t *testing.T) []byte {
				return makeRawZIP(t, []struct {
					name    string
					content []byte
					method  uint16
					flags   uint16
					extAttr uint32
					creator uint16
				}{
					{name: "manifest.yaml", content: []byte(validManifestYAML), method: 0},
					{name: "C:evil.txt", content: []byte("x"), method: 0},
					{name: "summary.md", content: []byte("sum"), method: 0},
					{name: "chapters/0001.md", content: []byte("ch1"), method: 0},
				})
			},
			wantErr: mdb.ErrPathViolation,
		},
		{
			name: "symlink rejected",
			build: func(t *testing.T) []byte {
				return makeRawZIP(t, []struct {
					name    string
					content []byte
					method  uint16
					flags   uint16
					extAttr uint32
					creator uint16
				}{
					{name: "manifest.yaml", content: []byte(validManifestYAML), method: 0},
					{name: "summary.md", content: []byte("sum"), method: 0},
					{name: "chapters/0001.md", content: []byte("ch1"), method: 0},
					{name: "assets/link", content: []byte("/etc/passwd"), method: 0, extAttr: 0120777 << 16, creator: 3 << 8},
				})
			},
			wantErr: mdb.ErrMalformedPackage,
		},
		{
			name: "encrypted entry rejected",
			build: func(t *testing.T) []byte {
				return makeRawZIP(t, []struct {
					name    string
					content []byte
					method  uint16
					flags   uint16
					extAttr uint32
					creator uint16
				}{
					{name: "manifest.yaml", content: []byte(validManifestYAML), method: 0, flags: 0x01},
					{name: "summary.md", content: []byte("sum"), method: 0},
					{name: "chapters/0001.md", content: []byte("ch1"), method: 0},
				})
			},
			wantErr: mdb.ErrMalformedPackage,
		},
		{
			name: "unsupported compression method rejected",
			build: func(t *testing.T) []byte {
				// Use standard archive/zip with custom dummy method 12 (BZip2).
				var buf bytes.Buffer
				zw := zip.NewWriter(&buf)
				zw.RegisterCompressor(12, func(out io.Writer) (io.WriteCloser, error) {
					return nopWriteCloser{out}, nil
				})
				fw, _ := zw.CreateHeader(&zip.FileHeader{Name: "manifest.yaml", Method: 12})
				_, _ = fw.Write([]byte(validManifestYAML))
				fw2, _ := zw.CreateHeader(&zip.FileHeader{Name: "summary.md", Method: 0})
				_, _ = fw2.Write([]byte("sum"))
				fw3, _ := zw.CreateHeader(&zip.FileHeader{Name: "chapters/0001.md", Method: 0})
				_, _ = fw3.Write([]byte("ch1"))
				_ = zw.Close()
				return buf.Bytes()
			},
			wantErr: mdb.ErrUnsupportedCompression,
		},
		{
			name: "deflate rejected when WithAllowDeflate(false)",
			build: func(t *testing.T) []byte {
				return makeRawZIP(t, []struct {
					name    string
					content []byte
					method  uint16
					flags   uint16
					extAttr uint32
					creator uint16
				}{
					{name: "manifest.yaml", content: []byte(validManifestYAML), method: 8},
					{name: "summary.md", content: []byte("sum"), method: 0},
					{name: "chapters/0001.md", content: []byte("ch1"), method: 0},
				})
			},
			opts:    []mdb.ReaderOption{mdb.WithAllowDeflate(false)},
			wantErr: mdb.ErrUnsupportedCompression,
		},
		{
			name: "corrupt ZIP rejected",
			build: func(t *testing.T) []byte {
				return []byte("not-a-zip-archive-at-all")
			},
			wantErr: mdb.ErrMalformedPackage,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			data := tc.build(t)
			_, err := mdb.OpenReaderAt(bytes.NewReader(data), int64(len(data)), tc.opts...)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("got err=%v, want errors.Is(%v)", err, tc.wantErr)
			}
		})
	}
}

type nopWriteCloser struct{ io.Writer }

func (nopWriteCloser) Close() error { return nil }

func TestRestrictedYAMLProfile(t *testing.T) {
	cases := []struct {
		name string
		yaml string
	}{
		{
			name: "duplicate top-level key",
			yaml: validManifestYAML + "\nformat: MDB\n",
		},
		{
			name: "duplicate nested key",
			yaml: strings.Replace(validManifestYAML, `  summary: "summary.md"`, "  summary: \"summary.md\"\n  title: \"Dup\"", 1),
		},
		{
			name: "anchor and alias",
			yaml: strings.Replace(validManifestYAML, `  title: "Test Book"`, `  title: &t "Test Book"`+"\n"+`  subtitle: *t`, 1),
		},
		{
			name: "custom tag",
			yaml: strings.Replace(validManifestYAML, `  title: "Test Book"`, `  title: !custom "Test Book"`, 1),
		},
		{
			name: "explicit standard tag",
			yaml: strings.Replace(validManifestYAML, `  title: "Test Book"`, `  title: !!str "Test Book"`, 1),
		},
		{
			name: "multiple YAML documents",
			yaml: validManifestYAML + "\n---\nformat: MDB\n",
		},
		{
			name: "non-string mapping key",
			yaml: validManifestYAML + "\n123: bad\n",
		},
		{
			name: "unquoted timestamp rejected",
			yaml: strings.Replace(validManifestYAML, `  summary: "summary.md"`, "  summary: \"summary.md\"\n  published_at: 2026-01-01", 1),
		},
		{
			name: "NaN float rejected",
			yaml: validManifestYAML + "\norg.example.num: .nan\n",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := mdb.ParseAndValidateManifest([]byte(tc.yaml), mdb.DefaultLimits())
			if !errors.Is(err, mdb.ErrInvalidYAML) {
				t.Fatalf("got err=%v, want ErrInvalidYAML", err)
			}
		})
	}
}

func TestManifestSemanticErrors(t *testing.T) {
	cases := []struct {
		name    string
		yaml    string
		wantErr error
	}{
		{
			name:    "unsupported major version 2.0.0",
			yaml:    strings.Replace(validManifestYAML, `"1.0.0"`, `"2.0.0"`, 1),
			wantErr: mdb.ErrUnsupportedVersion,
		},
		{
			name:    "invalid UUID",
			yaml:    strings.Replace(validManifestYAML, `550e8400-e29b-41d4-a716-446655440000`, `not-a-uuid`, 1),
			wantErr: mdb.ErrValidation,
		},
		{
			name:    "invalid BCP47",
			yaml:    strings.Replace(validManifestYAML, `"en"`, `"zh_CN"`, 1),
			wantErr: mdb.ErrValidation,
		},
		{
			name:    "non-contiguous chapter index",
			yaml:    strings.Replace(validManifestYAML, `index: 1`, `index: 2`, 1),
			wantErr: mdb.ErrValidation,
		},
		{
			name:    "invalid calendar date",
			yaml:    strings.Replace(validManifestYAML, `  summary: "summary.md"`, "  summary: \"summary.md\"\n  published_at: \"2026-02-30\"", 1),
			wantErr: mdb.ErrValidation,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := mdb.ParseAndValidateManifest([]byte(tc.yaml), mdb.DefaultLimits())
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("got err=%v, want %v", err, tc.wantErr)
			}
		})
	}
}

func TestResourceLimitsAndZipBombAndPixelLimit(t *testing.T) {
	// 1. Compression ratio bomb test (256 KiB zeroes compressed with Zstd -> tiny compressed size).
	bombPayload := bytes.Repeat([]byte("A"), 256*1024)
	var buf bytes.Buffer
	w := mdb.NewWriter(&buf)
	m := sampleMinimalManifest()
	_ = w.SetManifest(m)
	_ = w.SetSummary(strings.NewReader("summary"))
	_ = w.AddChapter(m.Content.Chapters[0], bytes.NewReader(bombPayload))
	if err := w.Build(context.Background()); err != nil {
		t.Fatalf("Build bomb fixture: %v", err)
	}
	raw := buf.Bytes()

	// Exceeds MaxCompressionRatio.
	_, err := mdb.OpenReaderAt(bytes.NewReader(raw), int64(len(raw)), mdb.WithLimits(mdb.Limits{
		MaxCompressionRatio: 10,
		RatioGraceBytes:     1024,
	}))
	if !errors.Is(err, mdb.ErrResourceLimit) {
		t.Fatalf("expected ErrResourceLimit for ratio bomb, got %v", err)
	}

	// Exceeds MaxEntryBytes.
	_, err = mdb.OpenReaderAt(bytes.NewReader(raw), int64(len(raw)), mdb.WithLimits(mdb.Limits{
		MaxEntryBytes: 64 * 1024,
	}))
	if !errors.Is(err, mdb.ErrResourceLimit) {
		t.Fatalf("expected ErrResourceLimit for entry size, got %v", err)
	}

	// Exceeds MaxManifestBytes.
	_, err = mdb.OpenReaderAt(bytes.NewReader(raw), int64(len(raw)), mdb.WithLimits(mdb.Limits{
		MaxManifestBytes: 20,
	}))
	if !errors.Is(err, mdb.ErrResourceLimit) {
		t.Fatalf("expected ErrResourceLimit for manifest size, got %v", err)
	}

	// Pixel bomb test in Validate.
	var imgBuf bytes.Buffer
	w2 := mdb.NewWriter(&imgBuf)
	m2 := sampleMinimalManifest()
	_ = w2.SetManifest(m2)
	_ = w2.SetSummary(strings.NewReader("summary"))
	_ = w2.AddChapter(m2.Content.Chapters[0], strings.NewReader("# Ch1"))
	_ = w2.AddAsset("assets/huge.png", bytes.NewReader(makeMinimalPNG(20000, 20000))) // 400M pixels
	if err := w2.Build(context.Background()); err != nil {
		t.Fatalf("Build pixel bomb fixture: %v", err)
	}
	r2, err := mdb.OpenReaderAt(bytes.NewReader(imgBuf.Bytes()), int64(imgBuf.Len()))
	if err != nil {
		t.Fatalf("OpenReaderAt pixel bomb: %v", err)
	}
	defer func() { _ = r2.Close() }()
	diags := r2.Validate(context.Background(), mdb.ValidationStandard)
	if !mdb.HasErrors(diags) || !errors.Is(mdb.FirstError(diags), mdb.ErrResourceLimit) {
		t.Fatalf("expected ErrResourceLimit for huge PNG pixel count, got %+v", diags)
	}
}

func TestCorruptEntryAndTamperedChecksumAndCancellation(t *testing.T) {
	raw := buildTestBookBytes(t, mdb.WithChecksums(true))

	// Corrupt a byte inside chapters/0001.md compressed payload or tamper checksum.
	r, err := mdb.OpenReaderAt(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatalf("OpenReaderAt: %v", err)
	}
	canceledCtx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := r.ChapterByIndex(canceledCtx, 1); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
	_ = r.Close()

	// Tamper checksums.sha256 in a ZIP copy.
	zr, err := kzip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatalf("kzip.NewReader: %v", err)
	}
	zr.RegisterDecompressor(zstd.ZipMethodWinZip, zstd.ZipDecompressor())
	var tampered bytes.Buffer
	zw := kzip.NewWriter(&tampered)
	zw.RegisterCompressor(zstd.ZipMethodWinZip, zstd.ZipCompressor())
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatalf("f.Open %q: %v", f.Name, err)
		}
		var content bytes.Buffer
		_, _ = content.ReadFrom(rc)
		_ = rc.Close()
		data := content.Bytes()
		if f.Name == "summary.md" {
			data = []byte("tampered summary!")
		}
		fw, _ := zw.CreateHeader(&kzip.FileHeader{Name: f.Name, Method: f.Method})
		_, _ = fw.Write(data)
	}
	_ = zw.Close()

	_, err = mdb.OpenReaderAt(bytes.NewReader(tampered.Bytes()), int64(tampered.Len()), mdb.WithVerifyChecksums(true))
	if !errors.Is(err, mdb.ErrChecksumMismatch) {
		t.Fatalf("expected ErrChecksumMismatch, got %v", err)
	}

	// Corrupt CRC/Zstd entry.
	corrupt := bytes.Replace(raw, []byte("测试书"), []byte("XXX"), 1)
	// Replace raw bytes inside the compressed/stored stream if present, or craft broken CRC.
	_ = corrupt
	brokenZip := makeRawZIP(t, []struct {
		name    string
		content []byte
		method  uint16
		flags   uint16
		extAttr uint32
		creator uint16
	}{
		{name: "manifest.yaml", content: []byte(validManifestYAML), method: zstd.ZipMethodWinZip},
		{name: "summary.md", content: []byte("summary text for corruption test"), method: zstd.ZipMethodWinZip},
		{name: "chapters/0001.md", content: []byte("chapter text"), method: 0},
	})
	// Corrupt CRC32 field of summary.md in central directory / local header by flipping a byte inside the zstd payload.
	// Find "summary.md" in local headers and flip a byte right after its header.
	idx := bytes.Index(brokenZip, []byte("summary.md"))
	if idx > 0 && idx+len("summary.md")+5 < len(brokenZip) {
		brokenZip[idx+len("summary.md")+3] ^= 0xff
	}
	rBad, err := mdb.OpenReaderAt(bytes.NewReader(brokenZip), int64(len(brokenZip)))
	if err == nil {
		_, err = rBad.Summary(context.Background())
		_ = rBad.Close()
	}
	if !errors.Is(err, mdb.ErrMalformedPackage) {
		t.Fatalf("expected ErrMalformedPackage for corrupted zstd entry, got %v", err)
	}
	_ = "verified"
}
