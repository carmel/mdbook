package mdb

import (
	"slices"
	"sort"
)

// Manifest represents the parsed and validated manifest.yaml of an MDB 1.0 package.
type Manifest struct {
	Format     string          `json:"format" yaml:"format"`
	Version    string          `json:"version" yaml:"version"`
	Book       BookMetadata    `json:"book" yaml:"book"`
	Content    ContentMetadata `json:"content" yaml:"content"`
	Extensions map[string]any  `json:"-" yaml:"-"`
}

// BookMetadata holds core and optional metadata for the book.
type BookMetadata struct {
	ID          string         `json:"id" yaml:"id"`
	Title       string         `json:"title" yaml:"title"`
	Author      []string       `json:"author" yaml:"author"`
	Language    string         `json:"language" yaml:"language"`
	Cover       string         `json:"cover,omitempty" yaml:"cover,omitempty"`
	Summary     string         `json:"summary" yaml:"summary"`
	Subtitle    string         `json:"subtitle,omitempty" yaml:"subtitle,omitempty"`
	Translator  []string       `json:"translator,omitempty" yaml:"translator,omitempty"`
	Editor      []string       `json:"editor,omitempty" yaml:"editor,omitempty"`
	Publisher   string         `json:"publisher,omitempty" yaml:"publisher,omitempty"`
	Category    []string       `json:"category,omitempty" yaml:"category,omitempty"`
	Tags        []string       `json:"tags,omitempty" yaml:"tags,omitempty"`
	Description string         `json:"description,omitempty" yaml:"description,omitempty"`
	PublishedAt string         `json:"published_at,omitempty" yaml:"published_at,omitempty"`
	UpdatedAt   string         `json:"updated_at,omitempty" yaml:"updated_at,omitempty"`
	License     string         `json:"license,omitempty" yaml:"license,omitempty"`
	Rights      string         `json:"rights,omitempty" yaml:"rights,omitempty"`
	Extensions  map[string]any `json:"-" yaml:"-"`
}

// ContentMetadata describes the book content format and ordered chapter list.
type ContentMetadata struct {
	Encoding   string         `json:"encoding" yaml:"encoding"`
	Markdown   string         `json:"markdown" yaml:"markdown"`
	Chapters   []Chapter      `json:"chapters" yaml:"chapters"`
	Extensions map[string]any `json:"-" yaml:"-"`
}

// Chapter describes a single chapter entry in content.chapters.
type Chapter struct {
	ID         string         `json:"id" yaml:"id"`
	Index      int            `json:"index" yaml:"index"`
	Title      string         `json:"title" yaml:"title"`
	File       string         `json:"file" yaml:"file"`
	Extensions map[string]any `json:"-" yaml:"-"`
}

// Clone returns a deep copy of the Manifest so callers cannot mutate Reader internal state.
func (m Manifest) Clone() Manifest {
	out := m
	out.Extensions = cloneAnyMap(m.Extensions)
	out.Book = m.Book.Clone()
	out.Content = m.Content.Clone()
	return out
}

// Clone returns a deep copy of BookMetadata.
func (b BookMetadata) Clone() BookMetadata {
	out := b
	out.Author = slices.Clone(b.Author)
	out.Translator = slices.Clone(b.Translator)
	out.Editor = slices.Clone(b.Editor)
	out.Category = slices.Clone(b.Category)
	out.Tags = slices.Clone(b.Tags)
	out.Extensions = cloneAnyMap(b.Extensions)
	return out
}

// Clone returns a deep copy of ContentMetadata.
func (c ContentMetadata) Clone() ContentMetadata {
	out := c
	if c.Chapters != nil {
		out.Chapters = make([]Chapter, len(c.Chapters))
		for i, ch := range c.Chapters {
			out.Chapters[i] = ch.Clone()
		}
	}
	out.Extensions = cloneAnyMap(c.Extensions)
	return out
}

// Clone returns a deep copy of a Chapter.
func (ch Chapter) Clone() Chapter {
	out := ch
	out.Extensions = cloneAnyMap(ch.Extensions)
	return out
}

// OrderedChapters returns a copy of Chapters sorted by ascending Index.
func (m Manifest) OrderedChapters() []Chapter {
	chapters := make([]Chapter, len(m.Content.Chapters))
	for i, ch := range m.Content.Chapters {
		chapters[i] = ch.Clone()
	}
	sort.Slice(chapters, func(i, j int) bool {
		return chapters[i].Index < chapters[j].Index
	})
	return chapters
}

// ChapterByID looks up a chapter by its unique ID.
func (m Manifest) ChapterByID(id string) (Chapter, bool) {
	for _, ch := range m.Content.Chapters {
		if ch.ID == id {
			return ch.Clone(), true
		}
	}
	return Chapter{}, false
}

// ChapterByIndex looks up a chapter by its 1-based reading index.
func (m Manifest) ChapterByIndex(index int) (Chapter, bool) {
	for _, ch := range m.Content.Chapters {
		if ch.Index == index {
			return ch.Clone(), true
		}
	}
	return Chapter{}, false
}

func cloneAnyMap(src map[string]any) map[string]any {
	if src == nil {
		return nil
	}
	dst := make(map[string]any, len(src))
	for k, v := range src {
		dst[k] = cloneAnyValue(v)
	}
	return dst
}

func cloneAnyValue(v any) any {
	switch tv := v.(type) {
	case map[string]any:
		return cloneAnyMap(tv)
	case []any:
		out := make([]any, len(tv))
		for i, item := range tv {
			out[i] = cloneAnyValue(item)
		}
		return out
	case []string:
		return slices.Clone(tv)
	default:
		return v
	}
}
