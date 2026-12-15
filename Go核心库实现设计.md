# Go 核心库实现设计

## 1. 职责

Go Core 负责 MDB 包的读取、写入、Manifest
解析与校验、资源访问及完整性检查。不负责 Markdown 渲染或阅读器 UI。

## 2. 建议依赖

-   ZIP：优先选择明确支持 ZIP Method 93 的实现；Go 标准库 `archive/zip`
    本身不能完整读写 Zstandard Method 93。
-   Zstandard：使用经过维护且兼容 ZIP Method 93 的实现。
-   YAML：`gopkg.in/yaml.v3`，通过 Node 层检查重复键、Tag、Anchor/Alias
    和文档数量。
-   Markdown（如需渲染）：`github.com/yuin/goldmark` 及 GFM 扩展。
-   语言标签：`golang.org/x/text/language`。
-   JSON Schema：将 YAML 转为 JSON-compatible 数据后，使用 Draft 2020-12
    验证器。

依赖选型必须以实际 Method 93 互操作测试为准，不应仅凭"支持
Zstandard"判断兼容。

## 3. 包结构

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

## 4. 核心 API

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

## 5. 读取流程

1.  打开 ZIP 中央目录并检查条目数量、名称、重复项及压缩方法。
2.  要求根目录存在且仅存在一个 `manifest.yaml`；拒绝 `manifest.json`。
3.  读取 Manifest 时限制解压大小；解析 YAML Node 并执行受限语法检查。
4.  转换为 JSON-compatible 数据，执行 Schema 校验及 MDB 语义校验。
5.  验证章节文件存在、路径唯一、章节 ID 唯一、`index` 从 1 连续递增。
6.  按需读取章节和资源；对每次读取执行大小限制及上下文取消检查。

## 6. 写入流程

1.  校验 Manifest 和所有包内路径。
2.  确认章节数组与待写入章节文件一一对应。
3.  写入 `manifest.yaml`、`summary.md`、章节及资源。
4.  文本默认使用 Method 93；已压缩媒体可 Stored。
5.  可选生成 SHA-256 清单。
6.  完成前检查错误并确保 ZIP 中央目录正确写入。

## 7. 关键实现要求

-   ZIP Method 93 必须与 Dart `archive` 解码结果互通。
-   读取时使用有界流，避免无上限 `ReadAll`。
-   路径校验应基于 ZIP entry 名称的 POSIX 语义，不依赖宿主操作系统。
-   禁止重复 entry、符号链接及路径穿越。
-   `Reader.Close` 必须释放底层文件或资源。
-   `Manifest()` 返回值不应暴露可被调用方修改的内部状态；可返回深拷贝。
-   错误应可分类，例如格式错误、版本不支持、校验失败、资源超限和压缩算法不支持。

## 8. 测试

至少覆盖有效样例、最小包、多个章节、非 ASCII 文本、Method
93、Stored、损坏 ZIP、重复条目、重复 YAML 键、非法
Tag、章节索引不连续、路径穿越、超大条目、上下文取消及 Go 写入 / Dart
读取互操作。
