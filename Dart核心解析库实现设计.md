# Dart MDB 核心解析库实现设计

## 1. 目标与边界

Dart Core 为 MDB 阅读器提供纯 Dart 包解析能力，适用于 Dart CLI 和
Flutter。负责 ZIP 读取、YAML 解析、Manifest
校验、章节与资源按需访问；不负责 Flutter UI、Markdown
排版及业务书架管理。

建议包名：`mdb_reader`。核心 API 尽量不依赖 Flutter。

## 2. 依赖

``` yaml
dependencies:
  archive: ^4.7.1
  yaml: ^3.1.3
```

版本号应在项目实施时通过 pub.dev 和互操作测试确认。`archive` 的 ZIP
解码必须实际验证 Method 93；不能把一般 Zstandard 流解码能力等同于 ZIP
Method 93 支持。

可选依赖： - JSON Schema 验证器：若选用的 Dart 包完整支持 Draft
2020-12，可用于结构校验；否则在 Dart
中实现等价的字段校验，并以共享测试向量保证 Go/Dart 一致。 - Markdown
渲染器：由上层 Flutter 应用选择，不放入 Core。

## 3. 建议目录

``` text
mdb_reader/
├── lib/
│   ├── mdb_reader.dart
│   └── src/
│       ├── mdb_archive.dart
│       ├── mdb_manifest.dart
│       ├── manifest_parser.dart
│       ├── manifest_validator.dart
│       ├── mdb_chapter.dart
│       ├── mdb_asset.dart
│       ├── path_validator.dart
│       ├── read_limits.dart
│       └── mdb_exception.dart
└── test/
    ├── manifest_test.dart
    ├── archive_test.dart
    ├── security_test.dart
    └── interoperability_test.dart
```

## 4. 公共 API 草案

``` dart
class MdbReader {
  static Future<MdbReader> open(
    String path, {
    MdbReadLimits limits = const MdbReadLimits(),
  });

  static Future<MdbReader> fromBytes(
    Uint8List bytes, {
    MdbReadLimits limits = const MdbReadLimits(),
  });

  MdbManifest get manifest;

  Future<String> readSummary();
  Future<String> readChapter(String chapterId);
  Future<String> readChapterByIndex(int index);
  Future<Uint8List> readAsset(String packagePath);

  Future<void> validate();
  void close();
}
```

API 草案中的 `fromBytes` 适用于小文件或测试；大型 MDB
应优先使用文件入口。若底层 ZIP
库必须将中央目录或条目解码到内存，应明确记录内存成本，不得宣称具备真正的随机流式解压。

## 5. 解析流程

1.  打开 ZIP 并检查条目数量、名称、重复项、文件类型及压缩方法。
2.  检查根目录 `manifest.yaml` 存在；拒绝 `manifest.json` 和多个
    Manifest。
3.  对 Manifest 设置严格的解压大小上限。
4.  使用 `yaml` 解析为 YAML 节点或 Dart 对象；检查重复键及不允许的
    Tag、Anchor/Alias、多文档和非字符串键。若所用解析器不暴露节点信息，必须通过解析前检查或替代解析器实现这些约束，不能静默放宽规范。
5.  将解析结果限制为 JSON-compatible
    类型：`Map<String, Object?>`、`List`、字符串、数字、布尔值和 null。
6.  校验字段、固定值、UUID、BCP 47 语言标签、章节 ID、文件路径及连续
    `index`。
7.  检查 `summary.md` 和所有章节文件存在。
8.  按需读取正文与资源，并在读取过程中执行大小限制。

## 6. ZIP Zstandard 处理

-   必须识别 ZIP Compression Method 93，并验证其真实解码行为。
-   必须支持 Stored。
-   Deflate 可作为可选兼容能力，不作为 MDB 1.0 必需项。
-   不得仅因库能解压普通 ZIP，就认定支持 MDB。
-   对 `archive` 的具体版本应建立固定测试样例：由 Go 端生成 Method 93 的
    MDB，Dart 端读取并比对解压内容哈希。
-   若底层库将整个条目解压到内存，按 `MdbReadLimits`
    限制单条目和总内存；大文件应考虑替换 ZIP
    后端或实现基于文件偏移的条目读取。

## 7. 安全要求

-   禁止绝对路径、盘符、反斜杠、`.` / `..` 路径段及重复 ZIP entry。
-   拒绝符号链接和非普通文件条目。
-   限制 ZIP 条目数、Manifest
    大小、章节数、单条目解压大小、总解压大小及压缩比。
-   图片交给上层解码前，应限制文件大小和解码像素总量。
-   不将 ZIP 条目直接解压到任意文件系统路径；优先以内存或受控缓存读取。
-   Markdown 原始 HTML 的安全清理由渲染层执行，但 Core
    应保留来源和路径边界，不得把资源路径解析到包外。

## 8. Flutter 集成建议

Core 返回 UTF-8 字符串或资源字节。Flutter 层负责 Markdown
渲染、图片缓存、阅读进度、目录导航和
UI。章节加载应采用按需读取；可在应用层增加 LRU
缓存，不应默认把整本书全部解压并常驻内存。

## 9. 测试

Dart 测试应覆盖 YAML 约束、重复键、章节顺序、缺失文件、非法路径、ZIP
Slip、ZIP Bomb 限制、Stored、Method 93、损坏条目、超限读取及 Go → Dart
互操作。测试样例应由 Go 写入器生成，并纳入版本控制。
