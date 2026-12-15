# MDB 1.0 规范说明

**状态：** 1.0 设计基线\
**格式名称：** Markdown Book（MDB）\
**文件扩展名：** `.mdb`

## 1. 目标与原则

MDB 是以 Markdown 为正文、以 ZIP
为容器的可移植电子书格式。设计目标是结构简单、可编辑、跨语言实现，并适合本地阅读器与内容工具处理。

MDB 1.0 使用 ZIP 容器、ZIP Zstandard 压缩方法（Method 93）及唯一的 YAML
Manifest。MDB 不定义 DRM 或加密机制。

## 2. 包结构

```text
book.mdb
├── manifest.yaml       # 必需；唯一标准 Manifest
├── summary.md          # 必需；简介或摘要
├── assets/
│   ├── cover.jpg       # 可选；约定封面路径
│   └── ...             # 图片及其他资源
└── chapters/
    ├── 0001.md
    ├── 0002.md
    └── ...
```

- ZIP 根目录直接包含上述条目，不得再套一层书名目录。
- `manifest.yaml`、`summary.md`、`chapters/`
  为必需项；`assets/cover.jpg` 为可选项。
- 章节文件名建议使用四位数字补零；阅读顺序只由 Manifest 中的 `index`
  决定。
- 资源引用使用包内相对路径。

## 3. Manifest

唯一文件名为 `manifest.yaml`。不支持
`manifest.json`，也不允许同一包中出现多个 Manifest。

示例：

```yaml
format: MDB
version: "1.0.0"

book:
  id: "550e8400-e29b-41d4-a716-446655440000"
  title: "示例书籍"
  author:
    - "作者姓名"
  language: "zh-CN"
  cover: "assets/cover.jpg"
  summary: "summary.md"

content:
  encoding: UTF-8
  markdown: GFM
  chapters:
    - id: chapter-001
      index: 1
      title: "第一章"
      file: "chapters/0001.md"
    - id: chapter-002
      index: 2
      title: "第二章"
      file: "chapters/0002.md"
```

### 3.1 字段规则

- `format`：必需，固定为 `MDB`。
- `version`：必需，SemVer 字符串；MDB 1.0 使用 `1.x` 版本线。
- `book.id`：必需，UUID。
- `book.title`：必需，非空字符串。
- `book.author`：必需，字符串数组，可包含多个作者。
- `book.language`：必需，BCP 47 语言标签。
- `book.cover`：可选；若存在，必须为 `assets/cover.jpg`。
- `book.summary`：必需，固定为 `summary.md`。
- `content.encoding`：必需，固定为 `UTF-8`。
- `content.markdown`：必需，固定为 `GFM`。
- `content.chapters`：必需，至少一个章节。
- 章节对象必须包含唯一的 `id`、从 1 开始连续递增的 `index`、非空
  `title` 和唯一的 `file`。
- 章节数组长度即章节总数；不定义 `chapter_count`。

可选书籍元数据：`subtitle`、`translator`、`editor`、`publisher`、`category`、`tags`、`description`、`published_at`、`updated_at`、`license`、`rights`。人员字段采用字符串数组；日期使用
`YYYY-MM-DD` 字符串。

扩展字段应置于命名空间下，建议使用反向域名；未知可选字段和扩展应忽略。

### 3.2 YAML 约束

采用 YAML 1.2 的受限子集，以保证 Go、Dart 等实现的一致性：

- 允许映射、序列、字符串、数字、布尔值、注释及多行字符串。
- 映射键必须是字符串；禁止重复键。
- 禁止自定义 Tag、Anchor/Alias、多文档及非标准类型。
- 日期、版本号、UUID、语言标签等标识性值应明确写成字符串，避免隐式类型转换。
- 解析后转换为 JSON-compatible 数据模型，再执行结构校验和 MDB
  语义校验。

## 4. 正文与资源

- 正文编码为 UTF-8。
- Markdown 方言为 CommonMark + GFM。
- 阅读器至少支持标题、段落、强调、引用、列表、代码块、链接、图片、分隔线、表格、删除线、任务列表和自动链接。
- 原始 HTML 必须经过安全清理；不得执行脚本、事件处理器或危险 URI
  Scheme。
- 相对资源路径不得通过 `..`、绝对路径或符号链接逃逸出 MDB 包。

## 5. ZIP 与压缩

- 容器为标准 ZIP；Zstandard 使用 ZIP Compression Method 93。
- 写入器默认对 Markdown、YAML 等文本使用
  Zstandard；已压缩图片、音视频等资源可使用 Stored，避免重复压缩。
- 阅读器必须支持 Stored 和 Zstandard Method 93。Deflate
  可作为兼容性扩展支持，但不是 MDB 1.0 的必需压缩方法。
- ZIP 条目名使用 UTF-8、正斜杠 `/`，区分大小写。
- 禁止绝对路径、盘符路径、反斜杠、`.` / `..`
  路径段、重复条目名、符号链接及特殊文件。
- 不支持加密 ZIP 和分卷 ZIP。允许 ZIP64。
- 不得依赖 ZIP 条目物理顺序决定章节顺序。

## 6. 安全与校验

读取器必须在解压前或解压过程中实施资源限制，至少包括：条目数量、单文件解压大小、总解压大小、Manifest
大小、章节数量及压缩比限制。图片解码还应限制像素总量。

读取器必须防止 ZIP Slip、路径穿越、重复条目覆盖和 ZIP
Bomb。不得直接将不可信条目路径拼接后写入文件系统；优先按条目流式读取。

可选文件 `checksums.sha256` 可列出包内文件的
SHA-256。该文件不校验自身；校验和仅用于完整性检测，不构成数字签名或来源认证。

## 7. 兼容性

- 主版本不受支持时，读取器应拒绝打开。
- 未知可选字段和未知扩展应忽略。
- 解析成功不代表内容可信；所有路径、大小、格式及 Markdown
  输出仍须经过安全检查。
- 实现应提供跨语言测试样例，至少覆盖 Go 写入、Dart 读取、Method 93、非
  ASCII 文件名、损坏条目、重复 YAML 键及路径穿越用例。
