import 'dart:convert';
import 'dart:typed_data';

import 'package:archive/archive.dart';
import 'package:crypto/crypto.dart';
import 'package:mdb_reader/mdb_reader.dart';
import 'package:test/test.dart';

const _minManifest = '''
format: MDB
version: "1.0.0"
book:
  id: "550e8400-e29b-41d4-a716-446655440000"
  title: "Security Test"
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

Uint8List _buildRawZip(
  List<({String name, List<int> data, int method, int flags, int extAttr, int madeBy})> entries,
) {
  final out = OutputMemoryStream();
  final central = <Uint8List>[];

  for (final e in entries) {
    final nameBytes = utf8.encode(e.name);
    final payload = Uint8List.fromList(e.data);
    final crc = getCrc32(payload);
    final offset = out.length;

    // Local file header
    out.writeUint32(0x04034b50);
    out.writeUint16(20); // version needed
    out.writeUint16(e.flags | 0x800); // UTF-8 flag
    out.writeUint16(e.method);
    out.writeUint16(0);
    out.writeUint16(0);
    out.writeUint32(crc);
    out.writeUint32(payload.length);
    out.writeUint32(payload.length);
    out.writeUint16(nameBytes.length);
    out.writeUint16(0);
    out.writeBytes(nameBytes);
    out.writeBytes(payload);

    final cd = OutputMemoryStream();
    cd.writeUint32(0x02014b50);
    cd.writeUint16(e.madeBy);
    cd.writeUint16(20);
    cd.writeUint16(e.flags | 0x800);
    cd.writeUint16(e.method);
    cd.writeUint16(0);
    cd.writeUint16(0);
    cd.writeUint32(crc);
    cd.writeUint32(payload.length);
    cd.writeUint32(payload.length);
    cd.writeUint16(nameBytes.length);
    cd.writeUint16(0);
    cd.writeUint16(0);
    cd.writeUint16(0);
    cd.writeUint16(0);
    cd.writeUint32(e.extAttr);
    cd.writeUint32(offset);
    cd.writeBytes(nameBytes);
    central.add(cd.getBytes());
  }

  final cdOffset = out.length;
  var cdSize = 0;
  for (final rec in central) {
    out.writeBytes(rec);
    cdSize += rec.length;
  }

  // EOCD
  out.writeUint32(0x06054b50);
  out.writeUint16(0);
  out.writeUint16(0);
  out.writeUint16(entries.length);
  out.writeUint16(entries.length);
  out.writeUint32(cdSize);
  out.writeUint32(cdOffset);
  out.writeUint16(0);

  return out.getBytes();
}

Uint8List _makeMinimalPng(int width, int height) {
  final out = OutputMemoryStream(byteOrder: ByteOrder.bigEndian);
  out.writeBytes([0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A]);
  out.writeUint32(13);
  out.writeBytes(ascii.encode('IHDR'));
  out.writeUint32(width);
  out.writeUint32(height);
  out.writeByte(8);
  out.writeByte(2);
  out.writeBytes([0, 0, 0]);
  out.writeUint32(0);
  return out.getBytes();
}

void main() {
  group('Security and ZIP validation', () {
    test('rejects path traversal, backslash, absolute path, drive prefix', () async {
      for (final badPath in [
        '../escape.txt',
        'assets/../../escape.txt',
        r'assets\cover.jpg',
        '/abs/file.txt',
        'C:drive.txt',
        './summary.md',
      ]) {
        final zipBytes = _buildRawZip([
          (name: 'manifest.yaml', data: utf8.encode(_minManifest), method: 0, flags: 0, extAttr: 0, madeBy: 0x0314),
          (name: 'summary.md', data: utf8.encode('sum'), method: 0, flags: 0, extAttr: 0, madeBy: 0x0314),
          (name: 'chapters/0001.md', data: utf8.encode('ch1'), method: 0, flags: 0, extAttr: 0, madeBy: 0x0314),
          (name: badPath, data: utf8.encode('x'), method: 0, flags: 0, extAttr: 0, madeBy: 0x0314),
        ]);
        await expectLater(
          MdbReader.fromBytes(zipBytes),
          throwsA(isA<MdbPathViolationException>()),
          reason: 'Should reject path "$badPath"',
        );
      }
    });

    test('rejects symlinks and special non-regular files', () async {
      final symlinkZip = _buildRawZip([
        (name: 'manifest.yaml', data: utf8.encode(_minManifest), method: 0, flags: 0, extAttr: 0, madeBy: 0x0314),
        (name: 'summary.md', data: utf8.encode('sum'), method: 0, flags: 0, extAttr: 0, madeBy: 0x0314),
        (name: 'chapters/0001.md', data: utf8.encode('ch1'), method: 0, flags: 0, extAttr: 0, madeBy: 0x0314),
        (
          name: 'assets/link',
          data: utf8.encode('/etc/passwd'),
          method: 0,
          flags: 0,
          extAttr: 0xA1FF << 16,
          madeBy: 0x0314
        ),
      ]);
      await expectLater(
        MdbReader.fromBytes(symlinkZip),
        throwsA(isA<MdbMalformedPackageException>()),
      );

      final fifoZip = _buildRawZip([
        (name: 'manifest.yaml', data: utf8.encode(_minManifest), method: 0, flags: 0, extAttr: 0, madeBy: 0x0314),
        (name: 'summary.md', data: utf8.encode('sum'), method: 0, flags: 0, extAttr: 0, madeBy: 0x0314),
        (name: 'chapters/0001.md', data: utf8.encode('ch1'), method: 0, flags: 0, extAttr: 0, madeBy: 0x0314),
        (name: 'assets/pipe', data: const <int>[], method: 0, flags: 0, extAttr: 0x1180 << 16, madeBy: 0x0314),
      ]);
      await expectLater(
        MdbReader.fromBytes(fifoZip),
        throwsA(isA<MdbMalformedPackageException>()),
      );
    });

    test('rejects encrypted entries and unsupported compression methods', () async {
      final encryptedZip = _buildRawZip([
        (name: 'manifest.yaml', data: utf8.encode(_minManifest), method: 0, flags: 0x01, extAttr: 0, madeBy: 0x0314),
        (name: 'summary.md', data: utf8.encode('sum'), method: 0, flags: 0, extAttr: 0, madeBy: 0x0314),
        (name: 'chapters/0001.md', data: utf8.encode('ch1'), method: 0, flags: 0, extAttr: 0, madeBy: 0x0314),
      ]);
      await expectLater(
        MdbReader.fromBytes(encryptedZip),
        throwsA(isA<MdbMalformedPackageException>()),
      );

      final bzipZip = _buildRawZip([
        (name: 'manifest.yaml', data: utf8.encode(_minManifest), method: 12, flags: 0, extAttr: 0, madeBy: 0x0314),
        (name: 'summary.md', data: utf8.encode('sum'), method: 0, flags: 0, extAttr: 0, madeBy: 0x0314),
        (name: 'chapters/0001.md', data: utf8.encode('ch1'), method: 0, flags: 0, extAttr: 0, madeBy: 0x0314),
      ]);
      await expectLater(
        MdbReader.fromBytes(bzipZip),
        throwsA(isA<MdbUnsupportedCompressionException>()),
      );
    });

    test('enforces MdbReadLimits including entry count, manifest size, ratio, and pixel limit', () async {
      final normalZip = _buildRawZip([
        (name: 'manifest.yaml', data: utf8.encode(_minManifest), method: 0, flags: 0, extAttr: 0, madeBy: 0x0314),
        (name: 'summary.md', data: utf8.encode('sum'), method: 0, flags: 0, extAttr: 0, madeBy: 0x0314),
        (name: 'chapters/0001.md', data: utf8.encode('ch1'), method: 0, flags: 0, extAttr: 0, madeBy: 0x0314),
      ]);

      await expectLater(
        MdbReader.fromBytes(normalZip, limits: const MdbReadLimits(maxEntries: 2)),
        throwsA(isA<MdbResourceLimitException>()),
      );
      await expectLater(
        MdbReader.fromBytes(normalZip, limits: const MdbReadLimits(maxManifestBytes: 10)),
        throwsA(isA<MdbResourceLimitException>()),
      );

      // Deflate bomb test
      final bigData = Uint8List.fromList(List<int>.filled(256 * 1024, 65));
      final archive = Archive()
        ..add(ArchiveFile.bytes('manifest.yaml', utf8.encode(_minManifest))..compression = CompressionType.none)
        ..add(ArchiveFile.bytes('summary.md', utf8.encode('sum'))..compression = CompressionType.none)
        ..add(ArchiveFile.bytes('chapters/0001.md', bigData)..compression = CompressionType.deflate);
      final bombBytes = Uint8List.fromList(ZipEncoder().encode(archive));

      await expectLater(
        MdbReader.fromBytes(
          bombBytes,
          limits: const MdbReadLimits(maxCompressionRatio: 10, ratioGraceBytes: 1024),
        ),
        throwsA(isA<MdbResourceLimitException>()),
      );

      // Image pixel bomb check in validate()
      final pixelBombZip = _buildRawZip([
        (name: 'manifest.yaml', data: utf8.encode(_minManifest), method: 0, flags: 0, extAttr: 0, madeBy: 0x0314),
        (name: 'summary.md', data: utf8.encode('sum'), method: 0, flags: 0, extAttr: 0, madeBy: 0x0314),
        (name: 'chapters/0001.md', data: utf8.encode('ch1'), method: 0, flags: 0, extAttr: 0, madeBy: 0x0314),
        (name: 'assets/huge.png', data: _makeMinimalPng(20000, 20000), method: 0, flags: 0, extAttr: 0, madeBy: 0x0314),
      ]);
      final reader = await MdbReader.fromBytes(pixelBombZip);
      await expectLater(
        reader.validate(),
        throwsA(isA<MdbResourceLimitException>()),
      );
      reader.close();
    });

    test('verifies checksums.sha256 and rejects tampered content', () async {
      final sumBytes = utf8.encode('valid summary');
      final ch1Bytes = utf8.encode('valid chapter');
      final manifestBytes = utf8.encode(_minManifest);
      final checksumText = [
        '${sha256.convert(manifestBytes)}  manifest.yaml',
        '${sha256.convert(sumBytes)}  summary.md',
        '${sha256.convert(ch1Bytes)}  chapters/0001.md',
      ].join('\n');

      final validZip = _buildRawZip([
        (name: 'manifest.yaml', data: manifestBytes, method: 0, flags: 0, extAttr: 0, madeBy: 0x0314),
        (name: 'summary.md', data: sumBytes, method: 0, flags: 0, extAttr: 0, madeBy: 0x0314),
        (name: 'chapters/0001.md', data: ch1Bytes, method: 0, flags: 0, extAttr: 0, madeBy: 0x0314),
        (name: 'checksums.sha256', data: utf8.encode(checksumText), method: 0, flags: 0, extAttr: 0, madeBy: 0x0314),
      ]);
      final r = await MdbReader.fromBytes(validZip, verifyChecksums: true);
      await r.validate();
      r.close();

      final tamperedZip = _buildRawZip([
        (name: 'manifest.yaml', data: manifestBytes, method: 0, flags: 0, extAttr: 0, madeBy: 0x0314),
        (name: 'summary.md', data: utf8.encode('tampered!'), method: 0, flags: 0, extAttr: 0, madeBy: 0x0314),
        (name: 'chapters/0001.md', data: ch1Bytes, method: 0, flags: 0, extAttr: 0, madeBy: 0x0314),
        (name: 'checksums.sha256', data: utf8.encode(checksumText), method: 0, flags: 0, extAttr: 0, madeBy: 0x0314),
      ]);
      await expectLater(
        MdbReader.fromBytes(tamperedZip, verifyChecksums: true),
        throwsA(isA<MdbChecksumMismatchException>()),
      );
    });
  });
}
