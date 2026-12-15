# MDB 1.0 Specification

**Status:** MDB 1.0 design baseline\
**Format:** Markdown Book (MDB)\
**Extension:** `.mdb`

## 1. Goals

MDB is a portable ebook package using Markdown content inside a ZIP
container. It is designed to be simple, editable, interoperable, and
suitable for local readers and content tools.

MDB 1.0 uses ZIP with Zstandard compression (ZIP Method 93) and one
canonical YAML manifest. MDB does not define DRM or encryption.

## 2. Package layout

```text
book.mdb
├── manifest.yaml       # required; only canonical manifest
├── summary.md          # required
├── assets/
│   ├── cover.jpg       # optional conventional cover path
│   └── ...
└── chapters/
    ├── 0001.md
    ├── 0002.md
    └── ...
```

- Entries are stored directly at the ZIP root; no extra book-name
  directory is allowed.
- `manifest.yaml`, `summary.md`, and `chapters/` are required.
  `assets/cover.jpg` is optional.
- Zero-padded chapter filenames are recommended. Reading order is
  defined only by each chapter's `index` in the manifest.
- Resource references are package-relative paths.

## 3. Manifest

The only supported manifest filename is `manifest.yaml`. `manifest.json`
and multiple manifests are not supported.

Example:

```yaml
format: MDB
version: "1.0.0"

book:
  id: "550e8400-e29b-41d4-a716-446655440000"
  title: "Example Book"
  author:
    - "A. Author"
  language: "en"
  cover: "assets/cover.jpg"
  summary: "summary.md"

content:
  encoding: UTF-8
  markdown: GFM
  chapters:
    - id: chapter-001
      index: 1
      title: "Chapter One"
      file: "chapters/0001.md"
    - id: chapter-002
      index: 2
      title: "Chapter Two"
      file: "chapters/0002.md"
```

### 3.1 Fields

- `format`: required; exactly `MDB`.
- `version`: required SemVer string; MDB 1.0 uses the `1.x` version
  line.
- `book.id`: required UUID.
- `book.title`: required non-empty string.
- `book.author`: required array of strings.
- `book.language`: required BCP 47 language tag.
- `book.cover`: optional; if present, exactly `assets/cover.jpg`.
- `book.summary`: required; exactly `summary.md`.
- `content.encoding`: required; exactly `UTF-8`.
- `content.markdown`: required; exactly `GFM`.
- `content.chapters`: required; at least one chapter.
- Each chapter requires a unique `id`, a unique non-empty `title`, a
  unique `file`, and an `index` forming the sequence 1..N.
- The number of chapters is the length of `content.chapters`. There is
  no `chapter_count` field.

Optional book metadata: `subtitle`, `translator`, `editor`, `publisher`,
`category`, `tags`, `description`, `published_at`, `updated_at`,
`license`, and `rights`. Person fields are string arrays; dates use
`YYYY-MM-DD` strings.

Extensions should be namespaced, preferably with reverse-domain names.
Unknown optional fields and extensions must be ignored.

### 3.2 YAML profile

Use a restricted YAML 1.2 subset for consistent implementations:

- Allow mappings, sequences, strings, numbers, booleans, comments, and
  block/multiline strings.
- Mapping keys must be strings. Duplicate keys are forbidden.
- Custom tags, anchors/aliases, multiple documents, and non-standard
  types are forbidden.
- Identifiers such as dates, versions, UUIDs, and language tags should
  be quoted strings to avoid implicit type resolution.
- Parse into a JSON-compatible data model before structural and MDB
  semantic validation.

## 4. Content and assets

- Text encoding is UTF-8.
- Markdown dialect is CommonMark + GFM.
- Readers must support headings, paragraphs, emphasis, blockquotes,
  lists, code blocks, links, images, thematic breaks, tables,
  strikethrough, task lists, and autolinks.
- Raw HTML must be sanitized. Scripts, event handlers, and dangerous
  URI schemes must not execute.
- Relative resource paths must never escape the package through `..`,
  absolute paths, or symbolic links.

## 5. ZIP and compression

- The container is standard ZIP. Zstandard uses ZIP Compression Method 93.
- Writers should use Zstandard by default for text entries.
  Already-compressed media may use Stored.
- Readers must support Stored and Zstandard Method 93. Deflate support
  is optional and is not required by MDB 1.0.
- ZIP entry names use UTF-8 and `/`, and are case-sensitive.
- Absolute paths, drive paths, backslashes, `.` or `..` segments,
  duplicate names, symbolic links, and special files are forbidden.
- Encrypted and multi-volume ZIP files are unsupported. ZIP64 is
  allowed.
- Physical ZIP entry order must not determine chapter order.

## 6. Security and validation

Readers must enforce resource limits before or during decompression,
including entry count, per-entry uncompressed size, total uncompressed
size, manifest size, chapter count, and compression ratio. Image
decoding must also limit total pixel count.

Readers must prevent ZIP Slip, path traversal, duplicate-entry
overwrites, and ZIP bombs. Never concatenate an untrusted entry name
into an output path; prefer bounded entry streams.

An optional `checksums.sha256` may list SHA-256 hashes for package
files, excluding itself. Checksums detect accidental changes; they are
not digital signatures or source authentication.

## 7. Compatibility

- Reject unsupported major format versions.
- Ignore unknown optional fields and extensions.
- Successful parsing does not make content trusted; paths, sizes,
  formats, and rendered Markdown still require security checks.
- Implementations should share cross-language fixtures covering Go
  writing, Dart reading, Method 93, non-ASCII names, corrupt entries,
  duplicate YAML keys, and path traversal.
