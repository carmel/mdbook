import 'dart:convert';
import 'dart:typed_data';

import 'checksum_verifier.dart';
import 'manifest_parser.dart';
import 'manifest_validator.dart';
import 'mdb_archive.dart';
import 'mdb_asset.dart';
import 'mdb_exception.dart';
import 'mdb_manifest.dart';
import 'path_validator.dart';
import 'read_limits.dart';

/// Pure Dart MDB 1.0 package reader and validator.
class MdbReader {
  final MdbArchive _archive;
  final MdbManifest _manifest;
  final MdbReadLimits _limits;
  bool _closed = false;

  MdbReader._({
    required MdbArchive archive,
    required MdbManifest manifest,
    required MdbReadLimits limits,
  })  : _archive = archive,
        _manifest = manifest,
        _limits = limits;

  /// Opens an MDB package from a local file path.
  static Future<MdbReader> open(
    String path, {
    MdbReadLimits limits = const MdbReadLimits(),
    bool allowDeflate = true,
    bool verifyCrc = true,
    bool verifyChecksums = false,
  }) async {
    final archive = MdbArchive.openFile(
      path,
      limits: limits,
      allowDeflate: allowDeflate,
      verifyCrc: verifyCrc,
    );
    return _initialize(archive, limits, verifyChecksums: verifyChecksums);
  }

  /// Opens an MDB package from an in-memory [Uint8List] (intended for small packages and tests).
  static Future<MdbReader> fromBytes(
    Uint8List bytes, {
    MdbReadLimits limits = const MdbReadLimits(),
    bool allowDeflate = true,
    bool verifyCrc = true,
    bool verifyChecksums = false,
  }) async {
    final archive = MdbArchive.fromBytes(
      bytes,
      limits: limits,
      allowDeflate: allowDeflate,
      verifyCrc: verifyCrc,
    );
    return _initialize(archive, limits, verifyChecksums: verifyChecksums);
  }

  static MdbReader _initialize(
    MdbArchive archive,
    MdbReadLimits limits, {
    required bool verifyChecksums,
  }) {
    try {
      if (!archive.hasFile('manifest.yaml')) {
        throw const MdbMalformedPackageException(
          'Required manifest.yaml is missing',
          path: 'manifest.yaml',
        );
      }

      final manifestBytes = archive.readEntryBytes(
        'manifest.yaml',
        maxBytes: limits.maxManifestBytes,
      );
      final rawMap = ManifestParser.parseBytes(manifestBytes);
      final manifest = ManifestValidator.validate(rawMap, limits: limits);

      if (!archive.hasFile(manifest.book.summary)) {
        throw MdbNotFoundException(
          'Required summary.md is missing',
          path: manifest.book.summary,
        );
      }
      final cover = manifest.book.cover;
      if (cover != null && !archive.hasFile(cover)) {
        throw MdbNotFoundException(
          'Declared cover asset is missing',
          path: cover,
        );
      }
      for (final ch in manifest.content.chapters) {
        if (!archive.hasFile(ch.file)) {
          throw MdbNotFoundException(
            'Declared chapter "${ch.id}" file is missing',
            path: ch.file,
          );
        }
      }

      final reader = MdbReader._(
        archive: archive,
        manifest: manifest,
        limits: limits,
      );

      if (verifyChecksums && archive.hasFile(checksumFileName)) {
        reader._verifyChecksums();
      }

      return reader;
    } catch (_) {
      archive.close();
      rethrow;
    }
  }

  /// Immutable parsed manifest of the opened MDB package.
  MdbManifest get manifest => _manifest;

  /// Sorted list of regular file entry paths inside the archive.
  List<String> get entries {
    _ensureOpen();
    return _archive.entryNames;
  }

  /// Returns metadata for an entry, or `null` if it does not exist.
  MdbAssetInfo? assetInfo(String packagePath) {
    _ensureOpen();
    PathValidator.validatePackagePath(packagePath);
    return _archive.assetInfo(packagePath);
  }

  /// Reads and decodes `summary.md` as UTF-8 text.
  Future<String> readSummary() async {
    _ensureOpen();
    return _readUtf8Entry(_manifest.book.summary);
  }

  /// Reads and decodes a chapter by its manifest `id` as UTF-8 text.
  Future<String> readChapter(String chapterId) async {
    _ensureOpen();
    final ch = _manifest.chapterById(chapterId);
    if (ch == null) {
      throw MdbNotFoundException(
        'Chapter ID not found in manifest',
        path: chapterId,
      );
    }
    return _readUtf8Entry(ch.file);
  }

  /// Reads and decodes a chapter by its 1-based reading `index` as UTF-8 text.
  Future<String> readChapterByIndex(int index) async {
    _ensureOpen();
    final ch = _manifest.chapterByIndex(index);
    if (ch == null) {
      throw MdbNotFoundException(
        'Chapter index not found in manifest',
        path: 'index:$index',
      );
    }
    return _readUtf8Entry(ch.file);
  }

  /// Reads raw bytes for any package-relative resource path within limits.
  Future<Uint8List> readAsset(String packagePath) async {
    _ensureOpen();
    PathValidator.validatePackagePath(packagePath);
    return _archive.readEntryBytes(packagePath);
  }

  /// Performs deep validation of summary, all chapters, image pixel limits,
  /// and optional `checksums.sha256`.
  Future<void> validate({bool strict = false}) async {
    _ensureOpen();

    if (strict) {
      for (final name in _archive.entryNames) {
        if (_archive.compressionMethodOf(name) == 8) {
          throw MdbUnsupportedCompressionException(
            'Deflate compression is disallowed in strict MDB 1.0 validation mode',
            path: name,
          );
        }
      }
    }

    _readUtf8Entry(_manifest.book.summary);

    for (final ch in _manifest.content.chapters) {
      _readUtf8Entry(ch.file);
    }

    for (final name in _archive.entryNames) {
      if (!_isImagePath(name)) continue;
      final bytes = _archive.readEntryBytes(
        name,
        maxBytes: _limits.maxImageBytes,
      );
      final dims = inspectImageDimensions(bytes);
      if (dims != null) {
        if (dims.width <= 0 ||
            dims.height <= 0 ||
            dims.pixelCount > _limits.maxImagePixels) {
          throw MdbResourceLimitException(
            'Image dimensions ${dims.width}x${dims.height} (${dims.pixelCount} pixels) exceed limit ${_limits.maxImagePixels}',
            path: name,
          );
        }
      }
    }

    if (_archive.hasFile(checksumFileName)) {
      _verifyChecksums();
    }
  }

  void _verifyChecksums() {
    final checksumBytes = _archive.readEntryBytes(
      checksumFileName,
      maxBytes: _limits.maxChecksumsBytes,
    );
    final entries = ChecksumVerifier.parse(checksumBytes);
    for (final entry in entries) {
      if (!_archive.hasFile(entry.path)) {
        throw MdbChecksumMismatchException(
          'File listed in checksums.sha256 is missing',
          path: entry.path,
        );
      }
      final content = _archive.readEntryBytes(entry.path);
      final actual = ChecksumVerifier.sha256Hex(content);
      if (actual != entry.digest) {
        throw MdbChecksumMismatchException(
          'Expected SHA-256 ${entry.digest}, got $actual',
          path: entry.path,
        );
      }
    }
  }

  String _readUtf8Entry(String path) {
    final bytes = _archive.readEntryBytes(path);
    try {
      return utf8.decode(bytes, allowMalformed: false);
    } on FormatException catch (e) {
      throw MdbMalformedPackageException(
        'Text entry is not valid UTF-8',
        path: path,
        cause: e,
      );
    }
  }

  static bool _isImagePath(String path) {
    final lower = path.toLowerCase();
    return lower.endsWith('.jpg') ||
        lower.endsWith('.jpeg') ||
        lower.endsWith('.png') ||
        lower.endsWith('.gif') ||
        lower.endsWith('.webp');
  }

  void _ensureOpen() {
    if (_closed) {
      throw const MdbClosedException();
    }
  }

  /// Releases underlying file handles and resources.
  void close() {
    if (_closed) return;
    _closed = true;
    _archive.close();
  }
}
