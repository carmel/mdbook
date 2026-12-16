# MDB — Markdown Book Format

**MDB (Markdown Book)** is an open, portable ebook format built around Markdown, YAML, and ZIP.

It provides a simple and extensible way to package books, documents, chapters, and media assets into a single `.mdb` file.

## Key Features

- **Markdown-based** — Content uses CommonMark and GitHub Flavored Markdown (GFM).
- **Human-readable manifest** — YAML 1.2 manifest with a simple and predictable structure.
- **Portable package** — Standard ZIP container with Zstandard compression (ZIP Method 93).
- **Cross-platform** — Designed for independent implementations in different programming languages.
- **Extensible** — Supports optional metadata and namespaced extensions.
- **AI-friendly** — Text-based content and metadata are easy to generate, inspect, and process.

## MDB 1.0

| Component         | Specification         |
| ----------------- | --------------------- |
| File Extension    | `.mdb`                |
| Container         | ZIP                   |
| Compression       | Zstandard (Method 93) |
| Manifest          | YAML 1.2              |
| Manifest File     | `manifest.yaml`       |
| Content           | CommonMark + GFM      |
| Encoding          | UTF-8                 |
| Chapter Structure | Flat                  |

## Repository Structure

- `implementations/go/` — Go reference implementation.
- `implementations/dart/` — Dart reader implementation.
- `tests/` — Shared fixtures and interoperability tests.

## Implementations

| Language | Package    | Status         |
| -------- | ---------- | -------------- |
| Go       | MDB Core   | In development |
| Dart     | MDB Reader | In development |

## Documentation

- [MDB 1.0 Specification](SPECIFICATION.md)
- [中文规范说明](SPECIFICATION.zh-CN.md)
- [Go Core Design](GO_CORE_DESIGN.md)
- [Dart Core Design](DART_CORE_DESIGN.md)

## building and testing

```sh
cd implementations/go/cmd/mdb
go build -trimpath -ldflags="-w -s -extldflags '-static'" -buildmode=pie -o mdb
go test ./...
cd implementations/dart
dart pub get
dart test
```

## CLI Tools

```sh
# 查看书籍信息
mdb info example.mdb

# 校验书籍
mdb validate example.mdb

# 解包
mdb unpack example.mdb

# 从目录创建书籍
mdb pack ./book

# 解包 EPUB
mdb unpack_epub example.epub

# 查看章节目录
mdb toc example.mdb
```

## Contributing

Contributions are welcome. Please read [CONTRIBUTING](CONTRIBUTING.md) before submitting issues or pull requests.

欢迎贡献。在提交 issue 或 pull request 之前，请先阅读 [CONTRIBUTING](CONTRIBUTING.zh-CN.md)。

## License

Licensed under the Apache License, Version 2.0. See [LICENSE](LICENSE).

---
