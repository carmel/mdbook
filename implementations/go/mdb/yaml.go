package mdb

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"math"
	"sort"
	"unicode/utf8"

	"gopkg.in/yaml.v3"
)

// ParseRestrictedYAML parses manifest.yaml bytes using MDB 1.0's restricted YAML 1.2 profile
// and returns a JSON-compatible object model (map[string]any).
func ParseRestrictedYAML(data []byte) (map[string]any, error) {
	if !utf8.Valid(data) {
		return nil, newError(ErrInvalidYAML, "manifest.yaml", "manifest is not valid UTF-8", nil)
	}

	dec := yaml.NewDecoder(bytes.NewReader(data))
	var doc yaml.Node
	if err := dec.Decode(&doc); err != nil {
		if errors.Is(err, io.EOF) {
			return nil, newError(ErrInvalidYAML, "manifest.yaml", "manifest YAML is empty", err)
		}
		return nil, newError(ErrInvalidYAML, "manifest.yaml", "YAML parse error", err)
	}

	// Reject multiple YAML documents.
	var extra yaml.Node
	if err := dec.Decode(&extra); err != io.EOF {
		if err == nil {
			return nil, newError(ErrInvalidYAML, "manifest.yaml", "multiple YAML documents are forbidden", nil)
		}
		return nil, newError(ErrInvalidYAML, "manifest.yaml", "unexpected trailing YAML content", err)
	}

	val, err := yamlNodeToJSON(&doc)
	if err != nil {
		return nil, err
	}

	root, ok := val.(map[string]any)
	if !ok {
		return nil, newError(ErrInvalidYAML, "manifest.yaml", "manifest root must be a YAML mapping", nil)
	}
	return root, nil
}

func yamlNodeToJSON(node *yaml.Node) (any, error) {
	if node == nil {
		return nil, nil
	}
	if node.Kind == yaml.DocumentNode {
		if len(node.Content) == 0 {
			return nil, newError(ErrInvalidYAML, "manifest.yaml", "empty YAML document", nil)
		}
		if len(node.Content) > 1 {
			return nil, newError(ErrInvalidYAML, "manifest.yaml", "multiple YAML roots are forbidden", nil)
		}
		return yamlNodeToJSON(node.Content[0])
	}

	if node.Anchor != "" {
		return nil, newError(ErrInvalidYAML, "manifest.yaml", fmt.Sprintf("YAML anchor &%s at line %d is forbidden", node.Anchor, node.Line), nil)
	}
	if node.Kind == yaml.AliasNode {
		return nil, newError(ErrInvalidYAML, "manifest.yaml", fmt.Sprintf("YAML alias *%s at line %d is forbidden", node.Value, node.Line), nil)
	}
	if node.Style&yaml.TaggedStyle != 0 {
		return nil, newError(ErrInvalidYAML, "manifest.yaml", fmt.Sprintf("explicit YAML tag %q at line %d is forbidden", node.Tag, node.Line), nil)
	}

	switch node.Kind {
	case yaml.MappingNode:
		if node.Tag != "" && node.Tag != "!!map" {
			return nil, newError(ErrInvalidYAML, "manifest.yaml", fmt.Sprintf("unsupported YAML mapping tag %q at line %d", node.Tag, node.Line), nil)
		}
		if len(node.Content)%2 != 0 {
			return nil, newError(ErrInvalidYAML, "manifest.yaml", "malformed YAML mapping node", nil)
		}
		out := make(map[string]any, len(node.Content)/2)
		for i := 0; i < len(node.Content); i += 2 {
			keyNode := node.Content[i]
			valNode := node.Content[i+1]

			if keyNode.Anchor != "" {
				return nil, newError(ErrInvalidYAML, "manifest.yaml", fmt.Sprintf("YAML anchor &%s on key at line %d is forbidden", keyNode.Anchor, keyNode.Line), nil)
			}
			if keyNode.Kind == yaml.AliasNode {
				return nil, newError(ErrInvalidYAML, "manifest.yaml", fmt.Sprintf("YAML alias *%s on key at line %d is forbidden", keyNode.Value, keyNode.Line), nil)
			}
			if keyNode.Style&yaml.TaggedStyle != 0 {
				return nil, newError(ErrInvalidYAML, "manifest.yaml", fmt.Sprintf("explicit YAML tag %q on key at line %d is forbidden", keyNode.Tag, keyNode.Line), nil)
			}
			if keyNode.Kind != yaml.ScalarNode || keyNode.Tag != "!!str" {
				return nil, newError(ErrInvalidYAML, "manifest.yaml", fmt.Sprintf("YAML mapping key at line %d must be a string (got tag %q)", keyNode.Line, keyNode.Tag), nil)
			}
			key := keyNode.Value
			if _, exists := out[key]; exists {
				return nil, newError(ErrInvalidYAML, "manifest.yaml", fmt.Sprintf("duplicate YAML mapping key %q at line %d", key, keyNode.Line), nil)
			}
			val, err := yamlNodeToJSON(valNode)
			if err != nil {
				return nil, err
			}
			out[key] = val
		}
		return out, nil

	case yaml.SequenceNode:
		if node.Tag != "" && node.Tag != "!!seq" {
			return nil, newError(ErrInvalidYAML, "manifest.yaml", fmt.Sprintf("unsupported YAML sequence tag %q at line %d", node.Tag, node.Line), nil)
		}
		out := make([]any, len(node.Content))
		for i, child := range node.Content {
			val, err := yamlNodeToJSON(child)
			if err != nil {
				return nil, err
			}
			out[i] = val
		}
		return out, nil

	case yaml.ScalarNode:
		switch node.Tag {
		case "!!str":
			return node.Value, nil
		case "!!null":
			return nil, nil
		case "!!bool":
			var b bool
			if err := node.Decode(&b); err != nil {
				return nil, newError(ErrInvalidYAML, "manifest.yaml", fmt.Sprintf("invalid boolean scalar at line %d", node.Line), err)
			}
			return b, nil
		case "!!int":
			var i int64
			if err := node.Decode(&i); err != nil {
				return nil, newError(ErrInvalidYAML, "manifest.yaml", fmt.Sprintf("invalid or out-of-range integer scalar at line %d", node.Line), err)
			}
			return i, nil
		case "!!float":
			var f float64
			if err := node.Decode(&f); err != nil {
				return nil, newError(ErrInvalidYAML, "manifest.yaml", fmt.Sprintf("invalid float scalar at line %d", node.Line), err)
			}
			if math.IsNaN(f) || math.IsInf(f, 0) {
				return nil, newError(ErrInvalidYAML, "manifest.yaml", fmt.Sprintf("non-finite float scalar %q at line %d is not JSON-compatible", node.Value, node.Line), nil)
			}
			return f, nil
		default:
			return nil, newError(ErrInvalidYAML, "manifest.yaml", fmt.Sprintf("non-JSON YAML scalar tag %q at line %d is forbidden", node.Tag, node.Line), nil)
		}

	default:
		return nil, newError(ErrInvalidYAML, "manifest.yaml", fmt.Sprintf("unsupported YAML node kind %d at line %d", node.Kind, node.Line), nil)
	}
}

// encodeManifestYAML serializes a Manifest into deterministic, restricted-profile YAML 1.2.
func encodeManifestYAML(m Manifest) ([]byte, error) {
	root := make(map[string]any, 4+len(m.Extensions))
	for k, v := range m.Extensions {
		root[k] = v
	}
	root["format"] = m.Format
	root["version"] = m.Version
	root["book"] = bookToMap(m.Book)
	root["content"] = contentToMap(m.Content)

	node, err := anyToYAMLNode(root)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(node); err != nil {
		return nil, err
	}
	if err := enc.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func bookToMap(b BookMetadata) map[string]any {
	m := make(map[string]any)
	for k, v := range b.Extensions {
		m[k] = v
	}
	m["id"] = b.ID
	m["title"] = b.Title
	if b.Author == nil {
		m["author"] = []string{}
	} else {
		m["author"] = b.Author
	}
	m["language"] = b.Language
	if b.Cover != "" {
		m["cover"] = b.Cover
	}
	m["summary"] = b.Summary
	if b.Subtitle != "" {
		m["subtitle"] = b.Subtitle
	}
	if len(b.Translator) > 0 {
		m["translator"] = b.Translator
	}
	if len(b.Editor) > 0 {
		m["editor"] = b.Editor
	}
	if b.Publisher != "" {
		m["publisher"] = b.Publisher
	}
	if len(b.Category) > 0 {
		m["category"] = b.Category
	}
	if len(b.Tags) > 0 {
		m["tags"] = b.Tags
	}
	if b.Description != "" {
		m["description"] = b.Description
	}
	if b.PublishedAt != "" {
		m["published_at"] = b.PublishedAt
	}
	if b.UpdatedAt != "" {
		m["updated_at"] = b.UpdatedAt
	}
	if b.License != "" {
		m["license"] = b.License
	}
	if b.Rights != "" {
		m["rights"] = b.Rights
	}
	return m
}

func contentToMap(c ContentMetadata) map[string]any {
	m := make(map[string]any)
	for k, v := range c.Extensions {
		m[k] = v
	}
	m["type"] = c.Type
	m["encoding"] = c.Encoding
	m["markdown"] = c.Markdown
	chapters := make([]any, len(c.Chapters))
	for i, ch := range c.Chapters {
		cm := make(map[string]any)
		for k, v := range ch.Extensions {
			cm[k] = v
		}
		cm["index"] = ch.Index
		cm["title"] = ch.Title
		cm["file"] = ch.File
		chapters[i] = cm
	}
	m["chapters"] = chapters
	return m
}

// anyToYAMLNode constructs deterministic YAML nodes without anchors or custom tags.
// Identifying strings (version, id, language, dates, etc.) are explicitly quoted.
func anyToYAMLNode(v any) (*yaml.Node, error) {
	switch tv := v.(type) {
	case nil:
		return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!null", Value: "null"}, nil
	case bool:
		val := "false"
		if tv {
			val = "true"
		}
		return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!bool", Value: val}, nil
	case int:
		return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!int", Value: fmt.Sprintf("%d", tv)}, nil
	case int64:
		return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!int", Value: fmt.Sprintf("%d", tv)}, nil
	case float64:
		if math.IsNaN(tv) || math.IsInf(tv, 0) {
			return nil, newError(ErrInvalidYAML, "manifest.yaml", "cannot encode non-finite float to YAML", nil)
		}
		return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!float", Value: fmt.Sprintf("%g", tv)}, nil
	case string:
		return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: tv, Style: yaml.DoubleQuotedStyle}, nil
	case []string:
		seq := &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
		for _, item := range tv {
			child, err := anyToYAMLNode(item)
			if err != nil {
				return nil, err
			}
			seq.Content = append(seq.Content, child)
		}
		return seq, nil
	case []any:
		seq := &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
		for _, item := range tv {
			child, err := anyToYAMLNode(item)
			if err != nil {
				return nil, err
			}
			seq.Content = append(seq.Content, child)
		}
		return seq, nil
	case map[string]any:
		m := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
		keys := make([]string, 0, len(tv))
		for k := range tv {
			keys = append(keys, k)
		}
		sort.Slice(keys, func(i, j int) bool {
			return orderedKeyLess(keys[i], keys[j])
		})
		for _, k := range keys {
			kNode := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: k}
			vNode, err := anyToYAMLNode(tv[k])
			if err != nil {
				return nil, err
			}
			m.Content = append(m.Content, kNode, vNode)
		}
		return m, nil
	default:
		return nil, newError(ErrInvalidYAML, "manifest.yaml", fmt.Sprintf("unsupported value type %T for YAML encoding", v), nil)
	}
}

var preferredKeyOrder = map[string]int{
	"format":       1,
	"version":      2,
	"book":         3,
	"content":      4,
	"id":           10,
	"index":        11,
	"title":        12,
	"subtitle":     13,
	"author":       14,
	"translator":   15,
	"editor":       16,
	"publisher":    17,
	"language":     18,
	"cover":        19,
	"summary":      20,
	"category":     21,
	"tags":         22,
	"description":  23,
	"published_at": 24,
	"updated_at":   25,
	"license":      26,
	"rights":       27,
	"type":         30,
	"encoding":     31,
	"markdown":     32,
	"file":         33,
	"chapters":     34,
}

func orderedKeyLess(a, b string) bool {
	pa, oka := preferredKeyOrder[a]
	pb, okb := preferredKeyOrder[b]
	if oka && okb {
		return pa < pb
	}
	if oka {
		return true
	}
	if okb {
		return false
	}
	return a < b
}
