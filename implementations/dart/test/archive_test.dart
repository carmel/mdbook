import 'dart:convert';
import 'dart:typed_data';

import 'package:archive/archive.dart';
import 'package:mdb_reader/mdb_reader.dart';
import 'package:test/test.dart';

const _minManifest = '''
format: MDB
version: "1.0.0"
book:
  id: "550e8400-e29b-41d4-a716-446655440000"
  title: "Archive Test"
  author:
    - "Tester"
  language: "en"
  summary: "summary.md"
content:
  type: markdown
  encoding: UTF-8
  markdown: GFM
  chapters:
    - index: 1
      title: "First"
      file: "chapters/0001.md"
''';

Uint8List _encodeZip(Map<String, List<int>> files, {int method = 0}) {
  final archive = Archive();
  for (final e in files.entries) {
    final af = ArchiveFile.bytes(e.key, e.value);
    af.compression = method == 0 ? CompressionType.none : CompressionType.deflate;
    archive.add(af);
  }
  return Uint8List.fromList(ZipEncoder().encode(archive));
}

void main() {
  group('MdbArchive and MdbReader basics', () {
    test('reads Stored package, validates, and respects close()', () async {
      final bytes = _encodeZip({
        'manifest.yaml': utf8.encode(_minManifest),
        'summary.md': utf8.encode('# Summary\n\nHello'),
        'chapters/0001.md': utf8.encode('# Chapter 1\n\nBody'),
      }, method: 0);

      final reader = await MdbReader.fromBytes(bytes);
      expect(reader.manifest.book.title, 'Archive Test');
      expect(await reader.readSummary(), '# Summary\n\nHello');
      expect(await reader.readChapterByIndex(1), '# Chapter 1\n\nBody');
      expect(await reader.readChapterByIndex(1), '# Chapter 1\n\nBody');
      await reader.validate(strict: true);

      reader.close();
      expect(() => reader.readSummary(), throwsA(isA<MdbClosedException>()));
    });

    test('handles optional Deflate compatibility vs strict mode', () async {
      final bytes = _encodeZip({
        'manifest.yaml': utf8.encode(_minManifest),
        'summary.md': utf8.encode('Summary'),
        'chapters/0001.md': utf8.encode('Chapter 1'),
      }, method: 8);

      final reader = await MdbReader.fromBytes(bytes, allowDeflate: true);
      expect(await reader.readSummary(), 'Summary');
      await expectLater(
        reader.validate(strict: true),
        throwsA(isA<MdbUnsupportedCompressionException>()),
      );
      reader.close();

      await expectLater(
        MdbReader.fromBytes(bytes, allowDeflate: false),
        throwsA(isA<MdbUnsupportedCompressionException>()),
      );
    });

    test('rejects missing required summary or chapter files', () async {
      final missingSummary = _encodeZip({
        'manifest.yaml': utf8.encode(_minManifest),
        'chapters/0001.md': utf8.encode('Chapter 1'),
      });
      await expectLater(
        MdbReader.fromBytes(missingSummary),
        throwsA(isA<MdbNotFoundException>()),
      );

      final missingChapter = _encodeZip({
        'manifest.yaml': utf8.encode(_minManifest),
        'summary.md': utf8.encode('Summary'),
      });
      await expectLater(
        MdbReader.fromBytes(missingChapter),
        throwsA(isA<MdbNotFoundException>()),
      );
    });

    test('rejects invalid UTF-8 in chapter text', () async {
      final invalidUtf8 = _encodeZip({
        'manifest.yaml': utf8.encode(_minManifest),
        'summary.md': utf8.encode('Summary'),
        'chapters/0001.md': <int>[0xFF, 0xFE, 0xFD],
      });
      final reader = await MdbReader.fromBytes(invalidUtf8);
      await expectLater(
        reader.readChapterByIndex(1),
        throwsA(isA<MdbMalformedPackageException>()),
      );
      reader.close();
    });
  });
}
