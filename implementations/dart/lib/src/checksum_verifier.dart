import 'dart:convert';
import 'dart:typed_data';

import 'package:crypto/crypto.dart';

import 'mdb_exception.dart';
import 'path_validator.dart';

const String checksumFileName = 'checksums.sha256';

class ChecksumEntry {
  final String digest;
  final String path;

  const ChecksumEntry({required this.digest, required this.path});
}

/// Parses and verifies `checksums.sha256` entries (`<64-hex>  <path>`).
abstract final class ChecksumVerifier {
  static final RegExp _hex64 = RegExp(r'^[0-9a-fA-F]{64}$');

  static List<ChecksumEntry> parse(Uint8List bytes) {
    final String text;
    try {
      text = utf8.decode(bytes, allowMalformed: false);
    } on FormatException catch (e) {
      throw MdbChecksumMismatchException(
        'checksums.sha256 is not valid UTF-8',
        path: checksumFileName,
        cause: e,
      );
    }

    final lines = text.split('\n');
    final entries = <ChecksumEntry>[];
    final seen = <String>{};

    for (var i = 0; i < lines.length; i++) {
      var line = lines[i];
      if (line.endsWith('\r')) {
        line = line.substring(0, line.length - 1);
      }
      if (line.trim().isEmpty) continue;

      if (line.length < 67 ||
          line[64] != ' ' ||
          (line[65] != ' ' && line[65] != '*')) {
        throw MdbChecksumMismatchException(
          'Malformed checksum line ${i + 1}',
          path: checksumFileName,
        );
      }

      final digest = line.substring(0, 64).toLowerCase();
      if (!_hex64.hasMatch(digest)) {
        throw MdbChecksumMismatchException(
          'Invalid SHA-256 hex digest on line ${i + 1}',
          path: checksumFileName,
        );
      }

      final path = line.substring(66);
      PathValidator.validatePackagePath(path);
      if (path == checksumFileName) {
        // checksums.sha256 does not verify itself.
        continue;
      }
      if (!seen.add(path)) {
        throw MdbChecksumMismatchException(
          'Duplicate checksum entry for "$path"',
          path: checksumFileName,
        );
      }
      entries.add(ChecksumEntry(digest: digest, path: path));
    }
    return entries;
  }

  static String sha256Hex(Uint8List bytes) => sha256.convert(bytes).toString();
}
