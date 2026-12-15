package mdb

import (
	"bytes"
	_ "embed"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	"uuid"

	"github.com/google/jsonschema-go/jsonschema"
	"golang.org/x/text/language"
)

//go:embed manifest.schema.json
var embeddedManifestSchemaJSON []byte

var (
	schemaOnce     sync.Once
	resolvedSchema *jsonschema.Resolved
	schemaInitErr  error

	semverRegex = regexp.MustCompile(`^(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)(?:-((?:0|[1-9]\d*|\d*[a-zA-Z-][0-9a-zA-Z-]*)(?:\.(?:0|[1-9]\d*|\d*[a-zA-Z-][0-9a-zA-Z-]*))*))?(?:\+([0-9a-zA-Z-]+(?:\.[0-9a-zA-Z-]+)*))?$`)
	dateRegex   = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
)

func getManifestSchema() (*jsonschema.Resolved, error) {
	schemaOnce.Do(func() {
		var s jsonschema.Schema
		if err := json.Unmarshal(embeddedManifestSchemaJSON, &s); err != nil {
			schemaInitErr = err
			return
		}
		resolvedSchema, schemaInitErr = s.Resolve(nil)
	})
	return resolvedSchema, schemaInitErr
}

// ParseAndValidateManifest parses restricted YAML bytes into a validated Manifest.
func ParseAndValidateManifest(data []byte, limits Limits) (Manifest, error) {
	limits = limits.withDefaults()
	raw, err := ParseRestrictedYAML(data)
	if err != nil {
		return Manifest{}, err
	}
	return ValidateManifestMap(raw, limits)
}

// ValidateManifestMap validates a JSON-compatible manifest map against manifest.schema.json
// and MDB 1.0 semantic rules, returning a typed Manifest.
func ValidateManifestMap(raw map[string]any, limits Limits) (Manifest, error) {
	limits = limits.withDefaults()
	if raw == nil {
		return Manifest{}, newError(ErrValidation, "manifest.yaml", "manifest must not be null", nil)
	}

	// Check format and major version before generic schema error so unsupported major versions
	// produce ErrUnsupportedVersion.
	if fmtVal, ok := raw["format"]; ok {
		if fmtStr, isStr := fmtVal.(string); isStr && fmtStr != "MDB" {
			return Manifest{}, newError(ErrValidation, "manifest.yaml", fmt.Sprintf("unsupported format %q, expected \"MDB\"", fmtStr), nil)
		}
	}
	if verVal, ok := raw["version"]; ok {
		if verStr, isStr := verVal.(string); isStr {
			if err := validateVersion(verStr); err != nil {
				return Manifest{}, err
			}
		}
	}

	schema, err := getManifestSchema()
	if err != nil {
		return Manifest{}, newError(ErrValidation, "manifest.yaml", "internal schema initialization failed", err)
	}
	if err := schema.Validate(raw); err != nil {
		return Manifest{}, newError(ErrValidation, "manifest.yaml", "manifest failed JSON Schema validation", err)
	}

	m, err := decodeManifestFromMap(raw)
	if err != nil {
		return Manifest{}, err
	}
	if err := ValidateManifest(m, limits); err != nil {
		return Manifest{}, err
	}
	return m, nil
}

// ValidateManifest performs all MDB 1.0 semantic checks on a Manifest struct.
func ValidateManifest(m Manifest, limits Limits) error {
	limits = limits.withDefaults()

	if m.Format != "MDB" {
		return newError(ErrValidation, "manifest.yaml", fmt.Sprintf("format must be \"MDB\", got %q", m.Format), nil)
	}
	if err := validateVersion(m.Version); err != nil {
		return err
	}
	if err := validateUUID(m.Book.ID); err != nil {
		return newError(ErrValidation, "manifest.yaml", "invalid book.id UUID", err)
	}
	if strings.TrimSpace(m.Book.Title) == "" {
		return newError(ErrValidation, "manifest.yaml", "book.title must be non-empty", nil)
	}
	if m.Book.Author == nil {
		return newError(ErrValidation, "manifest.yaml", "book.author must be an array of strings", nil)
	}
	if err := validateBCP47(m.Book.Language); err != nil {
		return newError(ErrValidation, "manifest.yaml", "invalid book.language BCP 47 tag", err)
	}
	if m.Book.Cover != "" && m.Book.Cover != "assets/cover.jpg" {
		return newError(ErrValidation, "manifest.yaml", fmt.Sprintf("book.cover must be \"assets/cover.jpg\", got %q", m.Book.Cover), nil)
	}
	if m.Book.Summary != "summary.md" {
		return newError(ErrValidation, "manifest.yaml", fmt.Sprintf("book.summary must be \"summary.md\", got %q", m.Book.Summary), nil)
	}
	if m.Book.PublishedAt != "" {
		if err := validateDate(m.Book.PublishedAt); err != nil {
			return newError(ErrValidation, "manifest.yaml", "invalid book.published_at", err)
		}
	}
	if m.Book.UpdatedAt != "" {
		if err := validateDate(m.Book.UpdatedAt); err != nil {
			return newError(ErrValidation, "manifest.yaml", "invalid book.updated_at", err)
		}
	}

	if m.Content.Encoding != "UTF-8" {
		return newError(ErrValidation, "manifest.yaml", fmt.Sprintf("content.encoding must be \"UTF-8\", got %q", m.Content.Encoding), nil)
	}
	if m.Content.Markdown != "GFM" {
		return newError(ErrValidation, "manifest.yaml", fmt.Sprintf("content.markdown must be \"GFM\", got %q", m.Content.Markdown), nil)
	}

	n := len(m.Content.Chapters)
	if n == 0 {
		return newError(ErrValidation, "manifest.yaml", "content.chapters must contain at least one chapter", nil)
	}
	if n > limits.MaxChapters {
		return newError(ErrResourceLimit, "manifest.yaml", fmt.Sprintf("chapter count %d exceeds limit %d", n, limits.MaxChapters), nil)
	}

	seenIDs := make(map[string]struct{}, n)
	seenFiles := make(map[string]struct{}, n)
	seenIndices := make([]bool, n+1)

	for i, ch := range m.Content.Chapters {
		if strings.TrimSpace(ch.ID) == "" {
			return newError(ErrValidation, "manifest.yaml", fmt.Sprintf("chapters[%d].id must be non-empty", i), nil)
		}
		if _, dup := seenIDs[ch.ID]; dup {
			return newError(ErrValidation, "manifest.yaml", fmt.Sprintf("duplicate chapter id %q", ch.ID), nil)
		}
		seenIDs[ch.ID] = struct{}{}

		if strings.TrimSpace(ch.Title) == "" {
			return newError(ErrValidation, "manifest.yaml", fmt.Sprintf("chapters[%d].title must be non-empty", i), nil)
		}
		if err := ValidateChapterPath(ch.File); err != nil {
			return err
		}
		if _, dup := seenFiles[ch.File]; dup {
			return newError(ErrValidation, "manifest.yaml", fmt.Sprintf("duplicate chapter file %q", ch.File), nil)
		}
		seenFiles[ch.File] = struct{}{}

		if ch.Index < 1 || ch.Index > n {
			return newError(ErrValidation, "manifest.yaml", fmt.Sprintf("chapter %q index %d out of contiguous range 1..%d", ch.ID, ch.Index, n), nil)
		}
		if seenIndices[ch.Index] {
			return newError(ErrValidation, "manifest.yaml", fmt.Sprintf("duplicate chapter index %d", ch.Index), nil)
		}
		seenIndices[ch.Index] = true
	}

	return nil
}

func validateVersion(v string) error {
	matches := semverRegex.FindStringSubmatch(v)
	if matches == nil {
		return newError(ErrValidation, "manifest.yaml", fmt.Sprintf("version %q is not valid SemVer", v), nil)
	}
	major, err := strconv.Atoi(matches[1])
	if err != nil || major != 1 {
		return newError(ErrUnsupportedVersion, "manifest.yaml", fmt.Sprintf("unsupported MDB major version %q (expected 1.x)", v), nil)
	}
	return nil
}

func validateUUID(s string) error {
	if len(s) != 36 {
		return fmt.Errorf("UUID %q must be canonical 36-character dashed form", s)
	}
	_, err := uuid.Parse(s)
	return err
}

func validateBCP47(tag string) error {
	if len(tag) < 2 || strings.ContainsRune(tag, '_') || strings.TrimSpace(tag) != tag {
		return fmt.Errorf("invalid BCP 47 language tag %q", tag)
	}
	parsed, err := language.Parse(tag)
	if err != nil {
		return err
	}
	if parsed == language.Und && !strings.EqualFold(tag, "und") {
		return fmt.Errorf("invalid BCP 47 language tag %q", tag)
	}
	return nil
}

func validateDate(s string) error {
	if !dateRegex.MatchString(s) {
		return fmt.Errorf("date %q must match YYYY-MM-DD", s)
	}
	if _, err := time.Parse("2006-01-02", s); err != nil {
		return fmt.Errorf("invalid calendar date %q: %w", s, err)
	}
	return nil
}

func decodeManifestFromMap(raw map[string]any) (Manifest, error) {
	m := Manifest{}
	m.Format, _ = raw["format"].(string)
	m.Version, _ = raw["version"].(string)

	for k, v := range raw {
		switch k {
		case "format", "version", "book", "content":
		default:
			if m.Extensions == nil {
				m.Extensions = make(map[string]any)
			}
			m.Extensions[k] = cloneAnyValue(v)
		}
	}

	bookMap, _ := raw["book"].(map[string]any)
	m.Book = decodeBookMetadata(bookMap)

	contentMap, _ := raw["content"].(map[string]any)
	cm, err := decodeContentMetadata(contentMap)
	if err != nil {
		return Manifest{}, err
	}
	m.Content = cm
	return m, nil
}

func decodeBookMetadata(raw map[string]any) BookMetadata {
	var b BookMetadata
	b.ID, _ = raw["id"].(string)
	b.Title, _ = raw["title"].(string)
	b.Author = toStringSlice(raw["author"])
	b.Language, _ = raw["language"].(string)
	b.Cover, _ = raw["cover"].(string)
	b.Summary, _ = raw["summary"].(string)
	b.Subtitle, _ = raw["subtitle"].(string)
	b.Translator = toStringSlice(raw["translator"])
	b.Editor = toStringSlice(raw["editor"])
	b.Publisher, _ = raw["publisher"].(string)
	b.Category = toStringSlice(raw["category"])
	b.Tags = toStringSlice(raw["tags"])
	b.Description, _ = raw["description"].(string)
	b.PublishedAt, _ = raw["published_at"].(string)
	b.UpdatedAt, _ = raw["updated_at"].(string)
	b.License, _ = raw["license"].(string)
	b.Rights, _ = raw["rights"].(string)

	for k, v := range raw {
		switch k {
		case "id", "title", "author", "language", "cover", "summary",
			"subtitle", "translator", "editor", "publisher", "category",
			"tags", "description", "published_at", "updated_at", "license", "rights":
		default:
			if b.Extensions == nil {
				b.Extensions = make(map[string]any)
			}
			b.Extensions[k] = cloneAnyValue(v)
		}
	}
	return b
}

func decodeContentMetadata(raw map[string]any) (ContentMetadata, error) {
	var c ContentMetadata
	c.Encoding, _ = raw["encoding"].(string)
	c.Markdown, _ = raw["markdown"].(string)

	chSlice, _ := raw["chapters"].([]any)
	c.Chapters = make([]Chapter, 0, len(chSlice))
	for i, item := range chSlice {
		cm, ok := item.(map[string]any)
		if !ok {
			return ContentMetadata{}, newError(ErrValidation, "manifest.yaml", fmt.Sprintf("chapters[%d] must be an object", i), nil)
		}
		idx, ok := toExactInt(cm["index"])
		if !ok {
			return ContentMetadata{}, newError(ErrValidation, "manifest.yaml", fmt.Sprintf("chapters[%d].index must be an integer", i), nil)
		}
		ch := Chapter{
			ID:    asString(cm["id"]),
			Index: idx,
			Title: asString(cm["title"]),
			File:  asString(cm["file"]),
		}
		for k, v := range cm {
			switch k {
			case "id", "index", "title", "file":
			default:
				if ch.Extensions == nil {
					ch.Extensions = make(map[string]any)
				}
				ch.Extensions[k] = cloneAnyValue(v)
			}
		}
		c.Chapters = append(c.Chapters, ch)
	}

	for k, v := range raw {
		switch k {
		case "type", "encoding", "markdown", "chapters":
		default:
			if c.Extensions == nil {
				c.Extensions = make(map[string]any)
			}
			c.Extensions[k] = cloneAnyValue(v)
		}
	}
	return c, nil
}

func toStringSlice(v any) []string {
	arr, ok := v.([]any)
	if !ok {
		return nil
	}
	out := make([]string, len(arr))
	for i, item := range arr {
		s, _ := item.(string)
		out[i] = s
	}
	return out
}

func asString(v any) string {
	s, _ := v.(string)
	return s
}

func toExactInt(v any) (int, bool) {
	switch tv := v.(type) {
	case int:
		return tv, true
	case int64:
		return int(tv), true
	case float64:
		if float64(int(tv)) == tv {
			return int(tv), true
		}
		return 0, false
	default:
		return 0, false
	}
}

// InspectImageDimensions extracts width and height from common image headers (PNG, JPEG, GIF, WebP)
// without decoding pixel buffers, allowing pixel-bomb checks prior to rendering.
func InspectImageDimensions(data []byte) (width, height int, format string, err error) {
	if len(data) >= 24 && bytes.Equal(data[:8], []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a}) {
		w := int(binary.BigEndian.Uint32(data[16:20]))
		h := int(binary.BigEndian.Uint32(data[20:24]))
		return w, h, "png", nil
	}
	if len(data) >= 10 && (bytes.HasPrefix(data, []byte("GIF87a")) || bytes.HasPrefix(data, []byte("GIF89a"))) {
		w := int(binary.LittleEndian.Uint16(data[6:8]))
		h := int(binary.LittleEndian.Uint16(data[8:10]))
		return w, h, "gif", nil
	}
	if len(data) >= 30 && bytes.Equal(data[:4], []byte("RIFF")) && bytes.Equal(data[8:12], []byte("WEBP")) {
		chunk := string(data[12:16])
		switch chunk {
		case "VP8X":
			w := 1 + int(data[24]) | int(data[25])<<8 | int(data[26])<<16
			h := 1 + int(data[27]) | int(data[28])<<8 | int(data[29])<<16
			return w, h, "webp", nil
		case "VP8L":
			if len(data) >= 25 && data[20] == 0x2f {
				b0 := uint32(data[21])
				b1 := uint32(data[22])
				b2 := uint32(data[23])
				b3 := uint32(data[24])
				bits := b0 | (b1 << 8) | (b2 << 16) | (b3 << 24)
				w := int(bits&0x3fff) + 1
				h := int((bits>>14)&0x3fff) + 1
				return w, h, "webp", nil
			}
		case "VP8 ":
			if len(data) >= 30 && data[23] == 0x9d && data[24] == 0x01 && data[25] == 0x2a {
				w := int(binary.LittleEndian.Uint16(data[26:28])) & 0x3fff
				h := int(binary.LittleEndian.Uint16(data[28:30])) & 0x3fff
				return w, h, "webp", nil
			}
		}
		return 0, 0, "webp", errors.New("unrecognized WebP header")
	}
	if len(data) >= 4 && data[0] == 0xff && data[1] == 0xd8 {
		return parseJPEGDimensions(data)
	}
	return 0, 0, "", errors.New("unsupported or unrecognized image format")
}

func parseJPEGDimensions(data []byte) (int, int, string, error) {
	pos := 2
	for pos+3 < len(data) {
		if data[pos] != 0xff {
			pos++
			continue
		}
		for pos < len(data) && data[pos] == 0xff {
			pos++
		}
		if pos >= len(data) {
			break
		}
		marker := data[pos]
		pos++
		if marker == 0xd9 || marker == 0xda { // EOI or SOS
			break
		}
		if marker == 0x01 || (marker >= 0xd0 && marker <= 0xd7) {
			continue
		}
		if pos+2 > len(data) {
			break
		}
		segLen := int(binary.BigEndian.Uint16(data[pos : pos+2]))
		if segLen < 2 || pos+segLen > len(data) {
			break
		}
		if isJPEGSofMarker(marker) && segLen >= 7 {
			h := int(binary.BigEndian.Uint16(data[pos+3 : pos+5]))
			w := int(binary.BigEndian.Uint16(data[pos+5 : pos+7]))
			return w, h, "jpeg", nil
		}
		pos += segLen
	}
	return 0, 0, "jpeg", errors.New("JPEG SOF marker not found")
}

func isJPEGSofMarker(m byte) bool {
	switch m {
	case 0xc0, 0xc1, 0xc2, 0xc3, 0xc5, 0xc6, 0xc7, 0xc9, 0xca, 0xcb, 0xcd, 0xce, 0xcf:
		return true
	}
	return false
}
