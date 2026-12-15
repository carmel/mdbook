import 'dart:typed_data';

import 'package:archive/archive.dart';

import 'mdb_asset.dart';
import 'mdb_exception.dart';
import 'path_validator.dart';
import 'read_limits.dart';

const int _zipMethodStore = 0;
const int _zipMethodDeflate = 8;
const int _zipMethodZstd = 93;
const int _zipMethodAes = 99;

const int _unixTypeMask = 0xF000;
const int _unixTypeDir = 0x4000;
const int _unixTypeReg = 0x8000;
const int _unixTypeLnk = 0xA000;

/// Safe, bounded ZIP reader supporting Stored (0), Zstandard (93), and optional Deflate (8).
///
/// Note on memory: `MdbReader.open` uses [InputFileStream] so central directory inspection
/// and entry selection are lazy and only the requested entry is decompressed into memory
/// within [MdbReadLimits]. `MdbReader.fromBytes` operates on an in-memory [Uint8List].
class MdbArchive {
  final InputStream _input;
  final Map<String, ZipFileHeader> _entries;
  final List<String> entryNames;
  final MdbReadLimits limits;
  final bool allowDeflate;
  final bool verifyCrc;

  int _totalBytesRead = 0;
  bool _closed = false;

  MdbArchive._({
    required InputStream input,
    required Map<String, ZipFileHeader> entries,
    required this.entryNames,
    required this.limits,
    required this.allowDeflate,
    required this.verifyCrc,
  })  : _input = input,
        _entries = entries;

  static MdbArchive openFile(
    String path, {
    required MdbReadLimits limits,
    required bool allowDeflate,
    required bool verifyCrc,
  }) {
    final InputFileStream input;
    try {
      input = InputFileStream(path);
    } catch (e) {
      throw MdbMalformedPackageException(
        'Failed to open MDB file',
        path: path,
        cause: e,
      );
    }
    try {
      return _openStream(
        input,
        limits: limits,
        allowDeflate: allowDeflate,
        verifyCrc: verifyCrc,
      );
    } catch (_) {
      input.closeSync();
      rethrow;
    }
  }

  static MdbArchive fromBytes(
    Uint8List bytes, {
    required MdbReadLimits limits,
    required bool allowDeflate,
    required bool verifyCrc,
  }) {
    return _openStream(
      InputMemoryStream(bytes),
      limits: limits,
      allowDeflate: allowDeflate,
      verifyCrc: verifyCrc,
    );
  }

  static MdbArchive _openStream(
    InputStream input, {
    required MdbReadLimits limits,
    required bool allowDeflate,
    required bool verifyCrc,
  }) {
    final dir = ZipDirectory();
    try {
      dir.read(input, verify: true);
    } on ArchiveException catch (e) {
      throw MdbMalformedPackageException(
        'Invalid or corrupted ZIP archive',
        cause: e,
      );
    } catch (e) {
      throw MdbMalformedPackageException(
        'Failed to parse ZIP central directory',
        cause: e,
      );
    }

    if (dir.filePosition < 0) {
      throw const MdbMalformedPackageException(
        'ZIP End of Central Directory not found',
      );
    }
    if (dir.numberOfThisDisk != 0 ||
        dir.diskWithTheStartOfTheCentralDirectory != 0) {
      throw const MdbMalformedPackageException(
        'Multi-volume ZIP files are not supported',
      );
    }
    if (dir.fileHeaders.length > limits.maxEntries) {
      throw MdbResourceLimitException(
        'ZIP entry count ${dir.fileHeaders.length} exceeds limit ${limits.maxEntries}',
      );
    }

    final entries = <String, ZipFileHeader>{};
    final seenNormalized = <String>{};
    final names = <String>[];
    var totalDeclared = 0;

    for (final zfh in dir.fileHeaders) {
      final name = zfh.filename;
      PathValidator.validateEntryName(name, allowDirTrailingSlash: true);

      final normalized =
          name.endsWith('/') ? name.substring(0, name.length - 1) : name;
      if (!seenNormalized.add(normalized)) {
        throw MdbMalformedPackageException(
          'Duplicate ZIP entry name',
          path: name,
        );
      }

      if (name.toLowerCase() == 'manifest.json') {
        throw MdbMalformedPackageException(
          'manifest.json is not supported; MDB 1.0 requires manifest.yaml',
          path: name,
        );
      }
      if (name != 'manifest.yaml' && name.toLowerCase() == 'manifest.yaml') {
        throw MdbMalformedPackageException(
          'Manifest filename must be exact lowercase manifest.yaml',
          path: name,
        );
      }
      if (name.toLowerCase() == 'manifest.yml') {
        throw MdbMalformedPackageException(
          'Non-canonical manifest filename is not supported',
          path: name,
        );
      }

      _checkHeaderSecurity(zfh);

      if (name.endsWith('/')) {
        continue;
      }

      _checkCompressionMethod(zfh.compressionMethod, name, allowDeflate);

      if (zfh.uncompressedSize < 0 || zfh.compressedSize < 0) {
        throw MdbMalformedPackageException(
          'Negative entry size in central directory',
          path: name,
        );
      }
      if (zfh.uncompressedSize > limits.maxEntryBytes) {
        throw MdbResourceLimitException(
          'Declared entry size ${zfh.uncompressedSize} exceeds limit ${limits.maxEntryBytes}',
          path: name,
        );
      }
      _checkCompressionRatio(
        compressed: zfh.compressedSize,
        uncompressed: zfh.uncompressedSize,
        maxRatio: limits.maxCompressionRatio,
        graceBytes: limits.ratioGraceBytes,
        path: name,
      );

      totalDeclared += zfh.uncompressedSize;
      if (totalDeclared > limits.maxTotalBytes) {
        throw MdbResourceLimitException(
          'Total declared archive size $totalDeclared exceeds limit ${limits.maxTotalBytes}',
          path: name,
        );
      }

      entries[name] = zfh;
      names.add(name);
    }

    names.sort();

    return MdbArchive._(
      input: input,
      entries: entries,
      entryNames: List<String>.unmodifiable(names),
      limits: limits,
      allowDeflate: allowDeflate,
      verifyCrc: verifyCrc,
    );
  }

  static void _checkHeaderSecurity(ZipFileHeader zfh) {
    final flags = zfh.generalPurposeBitFlag;
    if ((flags & 0x01) != 0 ||
        (flags & 0x40) != 0 ||
        zfh.compressionMethod == _zipMethodAes) {
      throw MdbMalformedPackageException(
        'Encrypted ZIP entries are not supported',
        path: zfh.filename,
      );
    }

    final isDirName = zfh.filename.endsWith('/');
    final unixMode = zfh.externalFileAttributes >> 16;
    final fileType = unixMode & _unixTypeMask;

    if (fileType == _unixTypeLnk) {
      throw MdbMalformedPackageException(
        'Symbolic link entries are forbidden',
        path: zfh.filename,
      );
    }

    if (isDirName) {
      if (fileType != 0 && fileType != _unixTypeDir) {
        throw MdbMalformedPackageException(
          'Invalid file mode 0x${fileType.toRadixString(16)} for directory entry',
          path: zfh.filename,
        );
      }
      if (zfh.uncompressedSize != 0) {
        throw MdbMalformedPackageException(
          'Directory entry must have zero uncompressed size',
          path: zfh.filename,
        );
      }
      return;
    }

    if (fileType != 0 && fileType != _unixTypeReg) {
      throw MdbMalformedPackageException(
        'Non-regular file mode 0x${fileType.toRadixString(16)} is forbidden',
        path: zfh.filename,
      );
    }

    if (fileType == 0 && (zfh.externalFileAttributes & 0x18) != 0) {
      throw MdbMalformedPackageException(
        'Directory or volume label attribute on file entry is forbidden',
        path: zfh.filename,
      );
    }
  }

  static void _checkCompressionMethod(
    int method,
    String path,
    bool allowDeflate,
  ) {
    if (method == _zipMethodStore || method == _zipMethodZstd) {
      return;
    }
    if (method == _zipMethodDeflate && allowDeflate) {
      return;
    }
    throw MdbUnsupportedCompressionException(
      'ZIP compression method $method is not supported',
      path: path,
    );
  }

  static void _checkCompressionRatio({
    required int compressed,
    required int uncompressed,
    required double maxRatio,
    required int graceBytes,
    required String path,
  }) {
    if (maxRatio <= 0 || uncompressed <= graceBytes) {
      return;
    }
    if (compressed <= 0) {
      throw MdbResourceLimitException(
        'Suspicious compression ratio: $uncompressed bytes uncompressed from $compressed compressed bytes',
        path: path,
      );
    }
    final ratio = uncompressed / compressed;
    if (ratio > maxRatio) {
      throw MdbResourceLimitException(
        'Compression ratio ${ratio.toStringAsFixed(1)} exceeds limit $maxRatio',
        path: path,
      );
    }
  }

  bool hasFile(String name) => _entries.containsKey(name);

  MdbAssetInfo? assetInfo(String name) {
    final zfh = _entries[name];
    if (zfh == null) return null;
    return MdbAssetInfo(
      path: name,
      uncompressedSize: zfh.uncompressedSize,
      compressedSize: zfh.compressedSize,
      compressionMethod: zfh.compressionMethod,
    );
  }

  int compressionMethodOf(String name) {
    final zfh = _entries[name];
    if (zfh == null) {
      throw MdbNotFoundException('Entry does not exist in package', path: name);
    }
    return zfh.compressionMethod;
  }

  Uint8List readEntryBytes(String name, {int? maxBytes}) {
    if (_closed) {
      throw const MdbClosedException();
    }
    final zfh = _entries[name];
    if (zfh == null) {
      throw MdbNotFoundException('Entry does not exist in package', path: name);
    }

    final limit = (maxBytes != null && maxBytes < limits.maxEntryBytes)
        ? maxBytes
        : limits.maxEntryBytes;

    if (zfh.uncompressedSize > limit) {
      throw MdbResourceLimitException(
        'Entry size ${zfh.uncompressedSize} exceeds limit $limit',
        path: name,
      );
    }

    final remainingTotal = limits.maxTotalBytes - _totalBytesRead;
    if (remainingTotal <= 0) {
      throw MdbResourceLimitException(
        'Session total uncompressed limit ${limits.maxTotalBytes} exceeded',
        path: name,
      );
    }
    final effectiveLimit = limit < remainingTotal ? limit : remainingTotal;

    final ZipFile? zf;
    try {
      zf = zfh.file;
    } on ArchiveException catch (e) {
      throw MdbMalformedPackageException(
        'Damaged ZIP local file header',
        path: name,
        cause: e,
      );
    }
    if (zf == null) {
      throw MdbMalformedPackageException(
        'Missing ZIP file payload',
        path: name,
      );
    }

    if ((zf.flags & 0x01) != 0 || (zf.flags & 0x40) != 0) {
      throw MdbMalformedPackageException(
        'Encrypted ZIP entries are not supported',
        path: name,
      );
    }
    if (zf.unsupportedMethod != null) {
      throw MdbUnsupportedCompressionException(
        'ZIP compression method ${zf.unsupportedMethod} is not supported',
        path: name,
      );
    }
    if (zf.uncompressedSize > effectiveLimit) {
      throw MdbResourceLimitException(
        'Entry size ${zf.uncompressedSize} exceeds limit $effectiveLimit',
        path: name,
      );
    }
    _checkCompressionRatio(
      compressed: zf.compressedSize,
      uncompressed: zf.uncompressedSize,
      maxRatio: limits.maxCompressionRatio,
      graceBytes: limits.ratioGraceBytes,
      path: name,
    );

    zf.verify = verifyCrc;
    zf.throwOnError = true;

    final boundedOut = _BoundedOutputStream(
      maxBytes: effectiveLimit,
      compressedSize: zf.compressedSize,
      maxRatio: limits.maxCompressionRatio,
      graceBytes: limits.ratioGraceBytes,
      path: name,
    );

    try {
      zf.decompress(boundedOut);
    } on MdbException {
      rethrow;
    } on ArchiveException catch (e) {
      // Check if _LimitedOutputStream truncated or CRC/decompression failed.
      throw MdbMalformedPackageException(
        'Entry decompression or integrity check failed',
        path: name,
        cause: e,
      );
    } catch (e) {
      throw MdbMalformedPackageException(
        'Unexpected error while decompressing entry',
        path: name,
        cause: e,
      );
    }

    final bytes = boundedOut.getBytes();
    if (bytes.length != zf.uncompressedSize) {
      throw MdbMalformedPackageException(
        'Decompressed size ${bytes.length} does not match header size ${zf.uncompressedSize}',
        path: name,
      );
    }

    _totalBytesRead += bytes.length;
    return bytes;
  }

  void close() {
    if (_closed) return;
    _closed = true;
    _input.closeSync();
  }
}

/// Bounded [OutputStream] enforcing max uncompressed bytes and compression ratio
/// dynamically during decompression to prevent ZIP-bomb OOMs.
class _BoundedOutputStream extends OutputStream {
  final OutputMemoryStream _inner = OutputMemoryStream();
  final int maxBytes;
  final int compressedSize;
  final double maxRatio;
  final int graceBytes;
  final String path;

  _BoundedOutputStream({
    required this.maxBytes,
    required this.compressedSize,
    required this.maxRatio,
    required this.graceBytes,
    required this.path,
  }) : super(byteOrder: ByteOrder.littleEndian);

  @override
  int get length => _inner.length;

  void _checkAdd(int count) {
    final nextLen = _inner.length + count;
    if (nextLen > maxBytes) {
      throw MdbResourceLimitException(
        'Decompressed entry exceeds limit of $maxBytes bytes',
        path: path,
      );
    }
    MdbArchive._checkCompressionRatio(
      compressed: compressedSize,
      uncompressed: nextLen,
      maxRatio: maxRatio,
      graceBytes: graceBytes,
      path: path,
    );
  }

  @override
  void clear() => _inner.clear();

  @override
  void flush() => _inner.flush();

  @override
  void reserve(int total) {
    if (total <= maxBytes) {
      _inner.reserve(total);
    }
  }

  @override
  Uint8List subset(int start, [int? end]) => _inner.subset(start, end);

  @override
  void writeByte(int value) {
    _checkAdd(1);
    _inner.writeByte(value);
  }

  @override
  void writeBytes(List<int> bytes, {int? length}) {
    final count = length ?? bytes.length;
    _checkAdd(count);
    _inner.writeBytes(bytes, length: length);
  }

  @override
  void writeRange(Uint8List bytes, int start, int end) {
    _checkAdd(end - start);
    _inner.writeRange(bytes, start, end);
  }

  @override
  void writeStream(InputStream stream) {
    _checkAdd(stream.length);
    _inner.writeStream(stream);
  }

  @override
  void writeBackReference(int distance, int count) {
    _checkAdd(count);
    _inner.writeBackReference(distance, count);
  }
}
