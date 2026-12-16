# Contributing to MDB

Thank you for your interest in contributing to MDB (Markdown Book).

MDB is an open, portable, Markdown-based ebook format designed for readability, interoperability, and long-term preservation.

We welcome contributions to the specification, reference implementations, tools, documentation, and test fixtures.

## 1. Project Principles

All contributions should follow these principles:

- **Open Standard:** MDB must remain an open and publicly documented format.
- **Interoperability:** Files produced by different implementations must be mutually readable.
- **Simplicity:** Prefer simple, predictable solutions over unnecessary complexity.
- **Portability:** Avoid platform-specific assumptions in the format specification.
- **Backward Compatibility:** Changes must not silently break existing MDB files.
- **Security:** Treat MDB and EPUB files as untrusted input.

The MDB specification is the source of truth. Implementations must follow the specification rather than introducing independent format conventions.

## 2. Repository Structure

The repository is organized as follows:

```text
.
├── README.md
├── README.zh-CN.md
├── CONTRIBUTING.md
├── LICENSE
├── docs/
│   ├── specification/
│   │   └── 1.0/
│   └── design/
├── implementations/
│   ├── go/
│   └── dart/
├── tests/
│   ├── fixtures/
│   └── interoperability/
└── examples/
```

Contributors should place files in the appropriate directories.

- `docs/specification/`: Official MDB specifications.
- `docs/design/`: Implementation designs and technical documentation.
- `implementations/go/`: Go libraries and command-line tools.
- `implementations/dart/`: Dart libraries.
- `tests/fixtures/`: MDB test files and sample inputs.
- `tests/interoperability/`: Cross-implementation compatibility tests.
- `examples/`: Example MDB books and usage demonstrations.

## 3. Types of Contributions

### 3.1 Bug Reports

Before submitting a bug report:

1. Check existing issues for duplicates.
2. Verify that the issue can be reproduced.
3. Provide the relevant version and environment information.
4. Include a minimal reproducible example whenever possible.

For MDB parsing or packaging issues, include a sample file when it is safe and legally permissible to share.

A useful bug report should include:

- Expected behavior.
- Actual behavior.
- Steps to reproduce.
- Relevant error messages.
- Operating system and implementation version.

### 3.2 Feature Requests

Feature requests should explain:

- The problem being addressed.
- The proposed solution.
- Why the feature belongs in MDB.
- Potential compatibility implications.

Features that change the MDB file format must be discussed before implementation.

### 3.3 Code Contributions

Code contributions should:

- Follow the existing architecture and coding conventions.
- Include appropriate tests.
- Handle errors explicitly.
- Avoid unnecessary dependencies.
- Document public APIs.
- Preserve compatibility with existing MDB files.

### 3.4 Documentation

Documentation improvements are welcome, including:

- Specification clarifications.
- API documentation.
- Tutorials and examples.
- Translation improvements.
- Architecture and implementation guides.

Documentation must not contradict the official specification.

## 4. Development Guidelines

### 4.1 Go

Go implementations should follow standard Go conventions.

Requirements:

- Use `gofmt`.
- Run `go vet ./...`.
- Include unit tests for new functionality.
- Return meaningful errors.
- Avoid global mutable state.
- Validate untrusted input.
- Keep public APIs documented.

Recommended commands:

```bash
gofmt -w .
go vet ./...
go test ./...
```

### 4.2 Dart

Dart implementations should follow official Dart style guidelines.

Requirements:

- Use `dart format`.
- Run `dart analyze`.
- Include unit tests.
- Document public APIs.
- Avoid unnecessary Flutter dependencies in pure Dart packages.

Recommended commands:

```bash
dart format .
dart analyze
dart test
```

### 4.3 Dependencies

New dependencies should be introduced only when they provide clear value.

Contributors should:

- Prefer established libraries.
- Avoid duplicating standard-library functionality.
- Consider dependency size and maintenance status.
- Check license compatibility.
- Explain non-obvious dependencies in the pull request.

## 5. MDB Format Compatibility

The MDB specification defines the required behavior of all conforming implementations.

Contributions must respect the following MDB 1.0 decisions:

- File extension: `.mdb`
- Container: ZIP
- Zstandard ZIP compression method: 93
- Manifest: YAML 1.2
- Manifest filename: `manifest.yaml`
- Markdown: CommonMark with GitHub Flavored Markdown extensions
- Text encoding: UTF-8
- Chapter ordering: Explicit `index` values in the manifest
- Chapter count: Derived from the `chapters` array
- Encryption and DRM: Not defined by MDB 1.0

Implementations must not introduce incompatible alternatives to these requirements.

### 5.1 Manifest Changes

Changes to the manifest structure must be evaluated carefully.

Any proposed change should include:

- Updated specification documentation.
- Updated manifest schema.
- Updated Go and Dart implementations, where applicable.
- Updated fixtures.
- Compatibility analysis.

Do not introduce undocumented manifest fields or change the meaning of existing fields.

### 5.2 Compression Compatibility

Implementations must support:

- ZIP Stored entries.
- ZIP Zstandard compression using method 93.

Deflate support is optional.

Writers should produce MDB files that conform to the compression requirements of the specification.

### 5.3 Security

All implementations must treat MDB archives as untrusted input.

Contributions should consider:

- ZIP Slip and path traversal.
- Duplicate archive entries.
- Symbolic links.
- ZIP bombs.
- Excessive decompressed sizes.
- Excessive entry counts.
- Invalid YAML structures.
- Unsafe HTML content.
- Invalid or unexpected resource paths.

Security fixes should include regression tests whenever possible.

## 6. Testing Requirements

Testing is essential to ensure interoperability.

### 6.1 Unit Tests

New functionality must include appropriate unit tests.

Tests should cover:

- Valid input.
- Invalid input.
- Boundary conditions.
- Error handling.
- Relevant security cases.

### 6.2 Test Fixtures

When adding or changing format-related behavior, update the shared fixtures when necessary.

Fixtures should cover:

- Minimal valid MDB files.
- MDB files containing multiple chapters.
- MDB files containing images.
- Optional metadata.
- Stored ZIP entries.
- Zstandard-compressed ZIP entries.
- Invalid manifests.
- Invalid archive structures.

### 6.3 Cross-Language Interoperability

Go and Dart implementations must be interoperable.

At minimum, interoperability tests should verify:

1. Go can read MDB files produced by Dart.
2. Dart can read MDB files produced by Go.
3. Both implementations interpret the manifest consistently.
4. Both implementations preserve chapter ordering.
5. Both implementations handle shared fixtures consistently.

A change that breaks interoperability must not be merged without an approved specification change.

## 7. Specification Changes

Specification changes require more review than ordinary implementation changes.

The following rules apply:

- Bug fixes and clarifications must preserve existing behavior.
- Additive changes must not invalidate existing MDB 1.0 files.
- Breaking changes require a new specification version.
- Implementations must not independently redefine specification behavior.

Proposals should include:

1. Problem statement.
2. Proposed specification change.
3. Compatibility impact.
4. Example files or test fixtures.
5. Implementation impact.

Do not silently change the MDB 1.0 specification through an implementation-only pull request.

## 8. Git Workflow

Use the following workflow:

1. Fork the repository.
2. Create a feature branch.
3. Make your changes.
4. Run the relevant tests.
5. Commit your changes.
6. Open a pull request.

Recommended branch naming:

```text
feature/add-mdb-validation
fix/zip-path-validation
docs/update-specification
test/add-interoperability-fixtures
```

### 8.1 Commit Messages

Use clear and concise commit messages.

Recommended format:

```text
<type>: <description>
```

Common types:

- `feat`: New functionality.
- `fix`: Bug fixes.
- `docs`: Documentation changes.
- `test`: Test improvements.
- `refactor`: Code restructuring.
- `build`: Build system or dependency changes.
- `ci`: Continuous integration changes.
- `spec`: Specification changes.

Examples:

```text
feat: add MDB archive validation
fix: handle missing chapter files
docs: clarify YAML manifest requirements
test: add Zstandard interoperability fixtures
spec: define asset path validation
```

## 9. Pull Request Guidelines

Before submitting a pull request:

- [ ] Ensure the code follows project conventions.
- [ ] Add or update tests.
- [ ] Run all relevant tests successfully.
- [ ] Update documentation when necessary.
- [ ] Check compatibility with MDB 1.0.
- [ ] Verify Go and Dart interoperability when applicable.
- [ ] Keep the pull request focused on a single purpose.

A pull request should include:

- A concise description.
- The motivation for the change.
- A summary of implementation details.
- Test results.
- Compatibility considerations.

Pull requests involving specification changes should clearly identify the affected specification sections.

## 10. Versioning and Releases

MDB uses independent versioning for its specification and implementations.

Recommended tag conventions:

```text
spec/v1.0.0
go/v0.1.0
dart/v0.1.0
```

The specification version must not be automatically tied to the version of any implementation.

Implementation releases should document the specification versions they support.

Breaking changes to the file format require an explicit specification version update.

## 11. Code of Conduct

All contributors are expected to participate respectfully and constructively.

We expect:

- Professional communication.
- Respect for different opinions.
- Constructive technical discussions.
- No harassment, discrimination, or personal attacks.

Technical disagreements should be resolved through evidence, clear reasoning, and documented decisions.

## 12. License

By contributing to this project, you agree that your contributions will be licensed under the project's applicable license.

Unless otherwise specified, contributions are subject to the repository's license.

Please ensure that you have the right to submit any code, documentation, or other materials you contribute.

## 13. Getting Help

If you have questions or need clarification:

- Open a GitHub Discussion for general questions.
- Open an Issue for bugs or feature proposals.
- Open a Pull Request for code and documentation contributions.

Thank you for helping make MDB a reliable, open, and interoperable ebook format.

**The MDB Project**
