import 'dart:convert';
import 'dart:io';

import 'package:crypto/crypto.dart';
import 'package:mdb_reader/mdb_reader.dart';
import 'package:test/test.dart';

String _fixturePath(String name) => '../../tests/fixtures/$name';

String _sha256Utf8(String s) => sha256.convert(utf8.encode(s)).toString();

void main() {
  group('Go-to-Dart MDB 1.0 interoperability', () {
    test('reads valid_book.mdb (Method 93, Stored, non-ASCII, checksums) and matches expected hashes', () async {
      final expectedJson = jsonDecode(
        File(_fixturePath('valid_book.expected.json')).readAsStringSync(),
      ) as Map<String, Object?>;
      final expectedChapters =
          expectedJson['chapters_sha256'] as Map<String, Object?>;
      final expectedAssets =
          expectedJson['assets_sha256'] as Map<String, Object?>;

      final reader = await MdbReader.open(
        _fixturePath('valid_book.mdb'),
        verifyChecksums: true,
      );
      try {
        expect(reader.manifest.format, 'MDB');
        expect(reader.manifest.version, '1.0.0');
        expect(reader.manifest.book.title, 'MDB 跨语言测试书');
        expect(reader.manifest.book.author, ['作者甲', 'Author Two']);
        expect(reader.manifest.book.cover, 'assets/cover.jpg');
        expect(
          reader.manifest.extensions['org.example.interop'],
          {'generator': 'mdb-go', 'revision': 1},
        );

        // Verify compression methods written by Go.
        expect(reader.assetInfo('manifest.yaml')?.compressionMethod, 93);
        expect(reader.assetInfo('summary.md')?.compressionMethod, 93);
        expect(reader.assetInfo('chapters/0002.md')?.compressionMethod, 93);
        expect(reader.assetInfo('chapters/第三章.md')?.compressionMethod, 93);
        expect(reader.assetInfo('assets/cover.jpg')?.compressionMethod, 0);
        expect(reader.assetInfo('assets/插图.png')?.compressionMethod, 0);
        expect(reader.assetInfo('assets/diagram.svg')?.compressionMethod, 93);

        // Verify summary hash.
        final summary = await reader.readSummary();
        expect(_sha256Utf8(summary), expectedJson['summary_sha256']);

        // Verify reading order is strictly defined by `index`, not ZIP filename/order.
        final chByIndex1 = await reader.readChapterByIndex(1);
        final chById1 = await reader.readChapter('ch-001');
        expect(chByIndex1, chById1);
        expect(_sha256Utf8(chByIndex1), expectedChapters['ch-001']);

        final chByIndex2 = await reader.readChapterByIndex(2);
        expect(_sha256Utf8(chByIndex2), expectedChapters['ch-002']);

        // Non-ASCII chapter filename.
        final chByIndex3 = await reader.readChapterByIndex(3);
        expect(_sha256Utf8(chByIndex3), expectedChapters['ch-003']);

        // Verify asset hashes (both Stored and Method 93).
        for (final entry in expectedAssets.entries) {
          final bytes = await reader.readAsset(entry.key);
          expect(sha256.convert(bytes).toString(), entry.value);
        }

        // Strict validation including image pixel checks and checksums.sha256.
        await reader.validate(strict: true);
      } finally {
        reader.close();
      }
    });

    test('reads minimal_book.mdb with strict validation', () async {
      final reader = await MdbReader.open(_fixturePath('minimal_book.mdb'));
      try {
        expect(reader.manifest.book.title, 'Minimal Book');
        expect(reader.manifest.orderedChapters.length, 1);
        expect(await reader.readChapterByIndex(1), '# Only Chapter\n');
        await reader.validate(strict: true);
      } finally {
        reader.close();
      }
    });

    test('rejects all shared invalid fixtures with expected exception types', () async {
      await expectLater(
        MdbReader.open(_fixturePath('invalid_manifest_json.mdb')),
        throwsA(isA<MdbMalformedPackageException>()),
      );
      await expectLater(
        MdbReader.open(_fixturePath('invalid_duplicate_entry.mdb')),
        throwsA(isA<MdbMalformedPackageException>()),
      );
      await expectLater(
        MdbReader.open(_fixturePath('invalid_path_traversal.mdb')),
        throwsA(isA<MdbPathViolationException>()),
      );
      await expectLater(
        MdbReader.open(_fixturePath('invalid_duplicate_yaml_key.mdb')),
        throwsA(isA<MdbInvalidYamlException>()),
      );
      await expectLater(
        MdbReader.open(_fixturePath('invalid_unsupported_version.mdb')),
        throwsA(isA<MdbUnsupportedVersionException>()),
      );

      final corruptReader = await MdbReader.open(
        _fixturePath('invalid_corrupt_zstd.mdb'),
      );
      try {
        await expectLater(
          corruptReader.readSummary(),
          throwsA(isA<MdbMalformedPackageException>()),
        );
      } finally {
        corruptReader.close();
      }
    });
  });
}
