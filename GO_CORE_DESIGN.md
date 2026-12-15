# Go Core Library Design

## 1. Scope

The Go Core reads and writes MDB packages, parses and validates the
manifest, exposes chapters and assets, and optionally verifies
checksums. Markdown rendering and reader UI are out of scope.

## 2. Dependencies

-   ZIP: choose an implementation that explicitly supports ZIP
    Method 93. Go's standard `archive/zip` does not provide complete
    Zstandard Method 93 read/write support by itself.
-   Zstandard: use a maintained implementation interoperable with ZIP
    Method 93.
-   YAML: `gopkg.in/yaml.v3`; inspect YAML nodes for duplicate keys,
    tags, anchors/aliases, and document count.
-   Markdown rendering, if needed: `github.com/yuin/goldmark` with GFM
    extensions.
-   BCP 47: `golang.org/x/text/language`.
-   JSON Schema: validate the JSON-compatible model produced from YAML
    using a Draft 2020-12 validator.

Select ZIP dependencies based on actual Method 93 interoperability
tests, not merely generic Zstandard support.

## 3. Package layout

``` text
mdb/
├── manifest.go
├── yaml.go
├── reader.go
├── writer.go
├── validate.go
├── archive.go
├── path.go
├── checksum.go
├── limits.go
├── options.go
├── errors.go
└── internal/
    └── zipguard/
```

## 4. Public API

``` go
type Reader struct { /* unexported */ }
type Writer struct { /* unexported */ }

func Open(path string, opts ...ReaderOption) (*Reader, error)
func OpenReaderAt(r io.ReaderAt, size int64, opts ...ReaderOption) (*Reader, error)

func (r *Reader) Manifest() Manifest
func (r *Reader) Summary(ctx context.Context) ([]byte, error)
func (r *Reader) Chapter(ctx context.Context, id string) ([]byte, error)
func (r *Reader) ChapterByIndex(ctx context.Context, index int) ([]byte, error)
func (r *Reader) OpenAsset(ctx context.Context, name string) (io.ReadCloser, error)
func (r *Reader) Validate(ctx context.Context, mode ValidationMode) []Diagnostic
func (r *Reader) Close() error

func NewWriter(w io.Writer, opts ...WriterOption) *Writer
func (w *Writer) SetManifest(m Manifest) error
func (w *Writer) SetSummary(src io.Reader) error
func (w *Writer) AddChapter(chapter Chapter, src io.Reader) error
func (w *Writer) AddAsset(name string, src io.Reader) error
func (w *Writer) Build(ctx context.Context) error
```

## 5. Read pipeline

1.  Read the ZIP central directory; validate entry count, names,
    duplicates, and compression methods.
2.  Require exactly one root `manifest.yaml`; reject `manifest.json`.
3.  Read the manifest with a strict decompressed-size limit; parse YAML
    nodes and enforce the restricted profile.
4.  Convert to a JSON-compatible model; perform schema and MDB semantic
    validation.
5.  Verify required files, unique chapter IDs and paths, and contiguous
    indices starting at 1.
6.  Read chapters and assets on demand with size limits and context
    cancellation.

## 6. Write pipeline

1.  Validate the manifest and all package paths.
2.  Ensure chapter metadata matches the chapter files being written.
3.  Write the manifest, summary, chapters, and assets.
4.  Use Method 93 by default for text; use Stored for already-compressed
    media where appropriate.
5.  Optionally write a SHA-256 manifest.
6.  Propagate all errors and finalize the ZIP central directory.

## 7. Implementation requirements

-   Verify Method 93 interoperability with the Dart `archive`
    implementation.
-   Use bounded reads; avoid unbounded `ReadAll`.
-   Validate ZIP names using POSIX path semantics, independent of the
    host OS.
-   Reject duplicate entries, symbolic links, and traversal paths.
-   `Reader.Close` must release underlying resources.
-   `Manifest()` should not expose mutable internal state; return a deep
    copy if necessary.
-   Provide typed errors for malformed packages, unsupported versions,
    validation failures, resource limits, and unsupported compression.

## 8. Tests

Cover valid and minimal packages, multiple chapters, non-ASCII text,
Method 93, Stored, corrupt ZIPs, duplicate entries, duplicate YAML keys,
forbidden tags, non-contiguous indices, traversal paths, oversized
entries, cancellation, and Go-writer/Dart-reader interoperability.
