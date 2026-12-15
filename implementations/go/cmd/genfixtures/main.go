package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/carmel/mdbook/implementations/go/mdb"
	kzip "github.com/klauspost/compress/zip"
	"github.com/klauspost/compress/zstd"
)

type expectedHashes struct {
	Summary  string            `json:"summary_sha256"`
	Chapters map[string]string `json:"chapters_sha256"`
	Assets   map[string]string `json:"assets_sha256"`
}

func shaHex(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

func makePNG(width, height uint32) []byte {
	var buf bytes.Buffer
	buf.Write([]byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a})
	var ihdr [13]byte
	binary.BigEndian.PutUint32(ihdr[0:4], width)
	binary.BigEndian.PutUint32(ihdr[4:8], height)
	ihdr[8] = 8
	ihdr[9] = 2
	_ = binary.Write(&buf, binary.BigEndian, uint32(13))
	buf.WriteString("IHDR")
	buf.Write(ihdr[:])
	_ = binary.Write(&buf, binary.BigEndian, uint32(0))
	return buf.Bytes()
}

func makeJPEG(width, height uint16) []byte {
	var buf bytes.Buffer
	buf.Write([]byte{0xff, 0xd8, 0xff, 0xc0})
	_ = binary.Write(&buf, binary.BigEndian, uint16(11))
	buf.WriteByte(8)
	_ = binary.Write(&buf, binary.BigEndian, height)
	_ = binary.Write(&buf, binary.BigEndian, width)
	buf.WriteByte(1)
	buf.Write([]byte{1, 0x11, 0, 0xff, 0xd9})
	return buf.Bytes()
}

type rawEntry struct {
	name    string
	content []byte
	method  uint16
}

func writeRawZIP(path string, entries []rawEntry) error {
	var buf bytes.Buffer
	zw := kzip.NewWriter(&buf)
	zw.RegisterCompressor(zstd.ZipMethodWinZip, zstd.ZipCompressor())
	for _, e := range entries {
		fw, err := zw.CreateHeader(&kzip.FileHeader{
			Name:   e.name,
			Method: e.method,
		})
		if err != nil {
			return err
		}
		if _, err := fw.Write(e.content); err != nil {
			return err
		}
	}
	if err := zw.Close(); err != nil {
		return err
	}
	return os.WriteFile(path, buf.Bytes(), 0644)
}

func main() {
	outDir := filepath.Join("..", "..", "tests", "fixtures")
	if len(os.Args) > 1 {
		outDir = os.Args[1]
	}
	if err := os.MkdirAll(outDir, 0755); err != nil {
		panic(err)
	}

	ctx := context.Background()

	// 1. valid_book.mdb + valid_book.expected.json
	summaryBytes := []byte("# 简介\n\n这是一本用于 **Go / Dart** 跨语言互操作测试的 MDB 1.0 电子书。\n")
	ch1Bytes := []byte("# 第一章\n\n- 任务列表\n- [x] Method 93 Zstandard 压缩\n\n| 列A | 列B |\n| --- | --- |\n| 1 | 2 |\n")
	ch2Bytes := []byte("# 第二章\n\n物理 ZIP 顺序与阅读顺序解耦验证。\n")
	ch3Bytes := []byte("# 第三章·非 ASCII 文件名\n\n![插图](../assets/插图.png)\n")
	coverBytes := makeJPEG(800, 1200)
	pngBytes := makePNG(320, 240)
	svgBytes := []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="100" height="100"></svg>`)

	var validBuf bytes.Buffer
	w := mdb.NewWriter(&validBuf, mdb.WithChecksums(true))
	m := mdb.Manifest{
		Format:  "MDB",
		Version: "1.0.0",
		Book: mdb.BookMetadata{
			ID:          "550e8400-e29b-41d4-a716-446655440000",
			Title:       "MDB 跨语言测试书",
			Subtitle:    "Go 写入 / Dart 读取",
			Author:      []string{"作者甲", "Author Two"},
			Translator:  []string{"译者丙"},
			Language:    "zh-CN",
			Cover:       "assets/cover.jpg",
			Summary:     "summary.md",
			Publisher:   "MDB Working Group",
			Category:    []string{"Technology", "Standards"},
			Tags:        []string{"mdb", "markdown", "zstd"},
			Description: "Interoperability fixture for MDB 1.0.",
			PublishedAt: "2026-01-01",
			UpdatedAt:   "2026-06-01",
			License:     "Apache-2.0",
			Rights:      "Copyright 2026",
		},
		Content: mdb.ContentMetadata{
			Encoding: "UTF-8",
			Markdown: "GFM",
			Chapters: []mdb.Chapter{
				// Deliberately place index 1 on file 0002.md and index 2 on 0001.md
				// so reading order depends strictly on `index`.
				{ID: "ch-001", Index: 1, Title: "第一章", File: "chapters/0002.md"},
				{ID: "ch-002", Index: 2, Title: "第二章", File: "chapters/0001.md"},
				{ID: "ch-003", Index: 3, Title: "第三章（中文路径）", File: "chapters/第三章.md"},
			},
		},
		Extensions: map[string]any{
			"org.example.interop": map[string]any{
				"generator": "mdb-go",
				"revision":  1,
			},
		},
	}
	must(w.SetManifest(m))
	must(w.SetSummary(bytes.NewReader(summaryBytes)))
	must(w.AddChapter(m.Content.Chapters[0], bytes.NewReader(ch1Bytes)))
	must(w.AddChapter(m.Content.Chapters[1], bytes.NewReader(ch2Bytes)))
	must(w.AddChapter(m.Content.Chapters[2], bytes.NewReader(ch3Bytes)))
	must(w.AddAsset("assets/cover.jpg", bytes.NewReader(coverBytes)))
	must(w.AddAsset("assets/插图.png", bytes.NewReader(pngBytes)))
	must(w.AddAsset("assets/diagram.svg", bytes.NewReader(svgBytes)))
	must(w.Build(ctx))
	must(os.WriteFile(filepath.Join(outDir, "valid_book.mdb"), validBuf.Bytes(), 0644))

	expected := expectedHashes{
		Summary: shaHex(summaryBytes),
		Chapters: map[string]string{
			"ch-001": shaHex(ch1Bytes),
			"ch-002": shaHex(ch2Bytes),
			"ch-003": shaHex(ch3Bytes),
		},
		Assets: map[string]string{
			"assets/cover.jpg":   shaHex(coverBytes),
			"assets/插图.png":      shaHex(pngBytes),
			"assets/diagram.svg": shaHex(svgBytes),
		},
	}
	expectedJSON, err := json.MarshalIndent(expected, "", "  ")
	must(err)
	must(os.WriteFile(filepath.Join(outDir, "valid_book.expected.json"), append(expectedJSON, '\n'), 0644))

	// 2. minimal_book.mdb
	var minBuf bytes.Buffer
	mw := mdb.NewWriter(&minBuf)
	mm := mdb.Manifest{
		Format:  "MDB",
		Version: "1.0.0",
		Book: mdb.BookMetadata{
			ID:       "11111111-2222-4333-8444-555555555555",
			Title:    "Minimal Book",
			Author:   []string{"Anon"},
			Language: "en",
			Summary:  "summary.md",
		},
		Content: mdb.ContentMetadata{
			Encoding: "UTF-8",
			Markdown: "GFM",
			Chapters: []mdb.Chapter{
				{ID: "ch-1", Index: 1, Title: "Only Chapter", File: "chapters/0001.md"},
			},
		},
	}
	must(mw.SetManifest(mm))
	must(mw.SetSummary(bytes.NewReader([]byte("Minimal summary.\n"))))
	must(mw.AddChapter(mm.Content.Chapters[0], bytes.NewReader([]byte("# Only Chapter\n"))))
	must(mw.Build(ctx))
	must(os.WriteFile(filepath.Join(outDir, "minimal_book.mdb"), minBuf.Bytes(), 0644))

	baseYAML := `format: MDB
version: "1.0.0"
book:
  id: "550e8400-e29b-41d4-a716-446655440000"
  title: "Fixture"
  author:
    - "Tester"
  language: "en"
  summary: "summary.md"
content:
  encoding: UTF-8
  markdown: GFM
  chapters:
    - id: ch-1
      index: 1
      title: "One"
      file: "chapters/0001.md"
`

	// 3. invalid_manifest_json.mdb
	must(writeRawZIP(filepath.Join(outDir, "invalid_manifest_json.mdb"), []rawEntry{
		{name: "manifest.yaml", content: []byte(baseYAML), method: zstd.ZipMethodWinZip},
		{name: "manifest.json", content: []byte(`{"format":"MDB"}`), method: 0},
		{name: "summary.md", content: []byte("summary"), method: zstd.ZipMethodWinZip},
		{name: "chapters/0001.md", content: []byte("chapter"), method: zstd.ZipMethodWinZip},
	}))

	// 4. invalid_duplicate_entry.mdb
	must(writeRawZIP(filepath.Join(outDir, "invalid_duplicate_entry.mdb"), []rawEntry{
		{name: "manifest.yaml", content: []byte(baseYAML), method: 0},
		{name: "summary.md", content: []byte("first"), method: 0},
		{name: "summary.md", content: []byte("second"), method: 0},
		{name: "chapters/0001.md", content: []byte("chapter"), method: 0},
	}))

	// 5. invalid_path_traversal.mdb
	must(writeRawZIP(filepath.Join(outDir, "invalid_path_traversal.mdb"), []rawEntry{
		{name: "manifest.yaml", content: []byte(baseYAML), method: 0},
		{name: "../evil.txt", content: []byte("evil"), method: 0},
		{name: "summary.md", content: []byte("summary"), method: 0},
		{name: "chapters/0001.md", content: []byte("chapter"), method: 0},
	}))

	// 6. invalid_duplicate_yaml_key.mdb
	dupYAML := baseYAML + "format: MDB\n"
	must(writeRawZIP(filepath.Join(outDir, "invalid_duplicate_yaml_key.mdb"), []rawEntry{
		{name: "manifest.yaml", content: []byte(dupYAML), method: zstd.ZipMethodWinZip},
		{name: "summary.md", content: []byte("summary"), method: zstd.ZipMethodWinZip},
		{name: "chapters/0001.md", content: []byte("chapter"), method: zstd.ZipMethodWinZip},
	}))

	// 7. invalid_unsupported_version.mdb
	v2YAML := string(bytes.Replace([]byte(baseYAML), []byte(`"1.0.0"`), []byte(`"2.0.0"`), 1))
	must(writeRawZIP(filepath.Join(outDir, "invalid_unsupported_version.mdb"), []rawEntry{
		{name: "manifest.yaml", content: []byte(v2YAML), method: zstd.ZipMethodWinZip},
		{name: "summary.md", content: []byte("summary"), method: zstd.ZipMethodWinZip},
		{name: "chapters/0001.md", content: []byte("chapter"), method: zstd.ZipMethodWinZip},
	}))

	// 8. invalid_corrupt_zstd.mdb
	var corruptBuf bytes.Buffer
	zw := kzip.NewWriter(&corruptBuf)
	zw.RegisterCompressor(zstd.ZipMethodWinZip, zstd.ZipCompressor())
	for _, e := range []rawEntry{
		{name: "manifest.yaml", content: []byte(baseYAML), method: 0},
		{name: "summary.md", content: []byte("summary content that will be corrupted in zstd stream"), method: zstd.ZipMethodWinZip},
		{name: "chapters/0001.md", content: []byte("chapter"), method: 0},
	} {
		fw, err := zw.CreateHeader(&kzip.FileHeader{Name: e.name, Method: e.method})
		must(err)
		_, err = fw.Write(e.content)
		must(err)
	}
	must(zw.Close())
	corruptBytes := corruptBuf.Bytes()
	// Locate the local file header for "summary.md" (signature 0x04034b50 + 26 bytes + "summary.md").
	targetHeader := append([]byte{0x50, 0x4b, 0x03, 0x04}, bytes.Repeat([]byte{0}, 26)...)
	_ = targetHeader
	offset := 0
	found := -1
	for {
		i := bytes.Index(corruptBytes[offset:], []byte("summary.md"))
		if i < 0 {
			break
		}
		abs := offset + i
		if abs >= 30 && bytes.Equal(corruptBytes[abs-30:abs-26], []byte{0x50, 0x4b, 0x03, 0x04}) {
			found = abs
			break
		}
		offset = abs + 1
	}
	if found < 0 || found+len("summary.md")+4 >= len(corruptBytes) {
		panic("failed to locate summary.md local header in corrupt fixture")
	}
	corruptBytes[found+len("summary.md")+4] ^= 0xff
	must(os.WriteFile(filepath.Join(outDir, "invalid_corrupt_zstd.mdb"), corruptBytes, 0644))

	fmt.Printf("Generated shared MDB fixtures in %s\n", outDir)
}

func must(err error) {
	if err != nil {
		panic(err)
	}
}
