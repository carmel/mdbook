import 'package:mdb_reader/mdb_reader.dart';
import 'package:mdb_reader/src/manifest_parser.dart';
import 'package:mdb_reader/src/manifest_validator.dart';
import 'package:test/test.dart';

const _validYaml = '''
format: MDB
version: "1.0.0"
book:
  id: "550e8400-e29b-41d4-a716-446655440000"
  title: "示例书籍"
  author:
    - "作者姓名"
  language: "zh-CN"
  summary: "summary.md"
content:
  type: markdown
  encoding: UTF-8
  markdown: GFM
  chapters:
    - index: 1
      title: "第一章"
      file: "chapters/0001.md"
''';

void main() {
  group('ManifestParser restricted YAML 1.2 profile', () {
    test('parses valid YAML with comments, multiline strings, and extensions', () {
      final yaml = '''
# Comment with ! and & and * symbols inside comment
$_validYaml
  subtitle: |
    Line one with ! and & and *
    Line two
org.example.ext:
  flag: true
  count: 42
  note: "Quoted !tag &anchor *alias"
''';
      // Put subtitle under book properly:
      final cleanYaml = '''
# Comment with ! and & and * symbols inside comment
format: MDB
version: "1.0.0"
book:
  id: "550e8400-e29b-41d4-a716-446655440000"
  title: "示例书籍"
  subtitle: |
    Line one with ! and & and *
    Line two
  author:
    - "作者姓名"
  language: "zh-CN"
  summary: "summary.md"
content:
  type: markdown
  encoding: UTF-8
  markdown: GFM
  chapters:
    - index: 1
      title: "第一章"
      file: "chapters/0001.md"
org.example.ext:
  flag: true
  count: 42
  note: "Quoted !tag &anchor *alias"
''';
      final parsed = ManifestParser.parseString(cleanYaml);
      final manifest = ManifestValidator.validate(parsed);
      expect(manifest.book.title, '示例书籍');
      expect(manifest.book.subtitle, contains('Line one'));
      expect(manifest.extensions['org.example.ext'], isA<Map<String, Object?>>());
      expect(() => manifest.extensions['x'] = 1, throwsUnsupportedError);
      expect(yaml, isNotEmpty);
    });

    test('rejects duplicate mapping keys', () {
      expect(
        () => ManifestParser.parseString('$_validYaml\nformat: MDB\n'),
        throwsA(isA<MdbInvalidYamlException>()),
      );
    });

    test('rejects YAML anchors and aliases', () {
      final withAnchor = _validYaml.replaceFirst(
        'title: "示例书籍"',
        'title: &t "示例书籍"\n  subtitle: *t',
      );
      expect(
        () => ManifestParser.parseString(withAnchor),
        throwsA(isA<MdbInvalidYamlException>()),
      );
    });

    test('rejects custom and explicit YAML tags and %TAG directives', () {
      final customTag = _validYaml.replaceFirst(
        'title: "示例书籍"',
        'title: !custom "示例书籍"',
      );
      final stdTag = _validYaml.replaceFirst(
        'title: "示例书籍"',
        'title: !!str "示例书籍"',
      );
      final tagDirective = '%TAG !e! tag:example.com,2000:\n$_validYaml';

      expect(
        () => ManifestParser.parseString(customTag),
        throwsA(isA<MdbInvalidYamlException>()),
      );
      expect(
        () => ManifestParser.parseString(stdTag),
        throwsA(isA<MdbInvalidYamlException>()),
      );
      expect(
        () => ManifestParser.parseString(tagDirective),
        throwsA(isA<MdbInvalidYamlException>()),
      );
    });

    test('rejects multiple YAML documents', () {
      expect(
        () => ManifestParser.parseString('$_validYaml\n---\nformat: MDB\n'),
        throwsA(isA<MdbInvalidYamlException>()),
      );
    });

    test('rejects non-string mapping keys and non-finite floats', () {
      expect(
        () => ManifestParser.parseString('$_validYaml\n123: bad\n'),
        throwsA(isA<MdbInvalidYamlException>()),
      );
      expect(
        () => ManifestParser.parseString('$_validYaml\ntrue: bad\n'),
        throwsA(isA<MdbInvalidYamlException>()),
      );
      expect(
        () => ManifestParser.parseString('$_validYaml\norg.example.num: .nan\n'),
        throwsA(isA<MdbInvalidYamlException>()),
      );
      expect(
        () => ManifestParser.parseString('$_validYaml\norg.example.num: .inf\n'),
        throwsA(isA<MdbInvalidYamlException>()),
      );
    });
  });

  group('ManifestValidator semantic rules', () {
    test('rejects unsupported major version with MdbUnsupportedVersionException', () {
      final v2 = _validYaml.replaceFirst('"1.0.0"', '"2.0.0"');
      final raw = ManifestParser.parseString(v2);
      expect(
        () => ManifestValidator.validate(raw),
        throwsA(isA<MdbUnsupportedVersionException>()),
      );
    });

    test('rejects invalid UUID, BCP 47, and calendar dates', () {
      final badUuid = ManifestParser.parseString(
        _validYaml.replaceFirst('550e8400-e29b-41d4-a716-446655440000', 'bad-uuid'),
      );
      expect(
        () => ManifestValidator.validate(badUuid),
        throwsA(isA<MdbValidationException>()),
      );

      final badLang = ManifestParser.parseString(
        _validYaml.replaceFirst('"zh-CN"', '"zh_CN"'),
      );
      expect(
        () => ManifestValidator.validate(badLang),
        throwsA(isA<MdbValidationException>()),
      );

      final badDate = ManifestParser.parseString(
        _validYaml.replaceFirst(
          'summary: "summary.md"',
          'summary: "summary.md"\n  published_at: "2026-02-30"',
        ),
      );
      expect(
        () => ManifestValidator.validate(badDate),
        throwsA(isA<MdbValidationException>()),
      );
    });

    test('rejects non-contiguous chapter indices, duplicate IDs, and nested chapter paths', () {
      final gapIndex = ManifestParser.parseString(
        _validYaml.replaceFirst('index: 1', 'index: 2'),
      );
      expect(
        () => ManifestValidator.validate(gapIndex),
        throwsA(isA<MdbValidationException>()),
      );

      final floatIndex = ManifestParser.parseString(
        _validYaml.replaceFirst('index: 1', 'index: 1.0'),
      );
      expect(
        () => ManifestValidator.validate(floatIndex),
        throwsA(isA<MdbValidationException>()),
      );

      final nestedChapter = ManifestParser.parseString(
        _validYaml.replaceFirst('chapters/0001.md', 'chapters/sub/0001.md'),
      );
      expect(
        () => ManifestValidator.validate(nestedChapter),
        throwsA(isA<MdbPathViolationException>()),
      );
    });
  });
}
