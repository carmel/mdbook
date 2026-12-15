import 'dart:typed_data';

/// Metadata for an asset entry inside an MDB package.
class MdbAssetInfo {
  final String path;
  final int uncompressedSize;
  final int compressedSize;
  final int compressionMethod;

  const MdbAssetInfo({
    required this.path,
    required this.uncompressedSize,
    required this.compressedSize,
    required this.compressionMethod,
  });
}

/// Image dimensions extracted from container headers without full pixel decoding.
class MdbImageDimensions {
  final int width;
  final int height;
  final String format;

  const MdbImageDimensions({
    required this.width,
    required this.height,
    required this.format,
  });

  int get pixelCount => width * height;
}

/// Inspects PNG, JPEG, GIF, and WebP headers to obtain dimensions for pixel-bomb checks.
/// Returns `null` if bytes are not one of those recognized image formats.
MdbImageDimensions? inspectImageDimensions(Uint8List data) {
  // PNG
  if (data.length >= 24 &&
      data[0] == 0x89 &&
      data[1] == 0x50 &&
      data[2] == 0x4E &&
      data[3] == 0x47 &&
      data[4] == 0x0D &&
      data[5] == 0x0A &&
      data[6] == 0x1A &&
      data[7] == 0x0A) {
    final bd = ByteData.sublistView(data);
    return MdbImageDimensions(
      width: bd.getUint32(16, Endian.big),
      height: bd.getUint32(20, Endian.big),
      format: 'png',
    );
  }

  // GIF
  if (data.length >= 10 &&
      data[0] == 0x47 &&
      data[1] == 0x49 &&
      data[2] == 0x46 &&
      data[3] == 0x38 &&
      (data[4] == 0x37 || data[4] == 0x39) &&
      data[5] == 0x61) {
    final bd = ByteData.sublistView(data);
    return MdbImageDimensions(
      width: bd.getUint16(6, Endian.little),
      height: bd.getUint16(8, Endian.little),
      format: 'gif',
    );
  }

  // WebP
  if (data.length >= 30 &&
      data[0] == 0x52 &&
      data[1] == 0x49 &&
      data[2] == 0x46 &&
      data[3] == 0x46 &&
      data[8] == 0x57 &&
      data[9] == 0x45 &&
      data[10] == 0x42 &&
      data[11] == 0x50) {
    final chunk = String.fromCharCodes(data.sublist(12, 16));
    if (chunk == 'VP8X') {
      final w = 1 + (data[24] | (data[25] << 8) | (data[26] << 16));
      final h = 1 + (data[27] | (data[28] << 8) | (data[29] << 16));
      return MdbImageDimensions(width: w, height: h, format: 'webp');
    }
    if (chunk == 'VP8L' && data.length >= 25 && data[20] == 0x2F) {
      final bits = data[21] |
          (data[22] << 8) |
          (data[23] << 16) |
          (data[24] << 24);
      final w = (bits & 0x3FFF) + 1;
      final h = ((bits >> 14) & 0x3FFF) + 1;
      return MdbImageDimensions(width: w, height: h, format: 'webp');
    }
    if (chunk == 'VP8 ' &&
        data.length >= 30 &&
        data[23] == 0x9D &&
        data[24] == 0x01 &&
        data[25] == 0x2A) {
      final bd = ByteData.sublistView(data);
      final w = bd.getUint16(26, Endian.little) & 0x3FFF;
      final h = bd.getUint16(28, Endian.little) & 0x3FFF;
      return MdbImageDimensions(width: w, height: h, format: 'webp');
    }
    return null;
  }

  // JPEG
  if (data.length >= 4 && data[0] == 0xFF && data[1] == 0xD8) {
    var pos = 2;
    while (pos + 3 < data.length) {
      if (data[pos] != 0xFF) {
        pos++;
        continue;
      }
      while (pos < data.length && data[pos] == 0xFF) {
        pos++;
      }
      if (pos >= data.length) break;
      final marker = data[pos++];
      if (marker == 0xD9 || marker == 0xDA) break;
      if (marker == 0x01 || (marker >= 0xD0 && marker <= 0xD7)) continue;
      if (pos + 2 > data.length) break;
      final segLen = (data[pos] << 8) | data[pos + 1];
      if (segLen < 2 || pos + segLen > data.length) break;
      if (_isJpegSofMarker(marker) && segLen >= 7) {
        final h = (data[pos + 3] << 8) | data[pos + 4];
        final w = (data[pos + 5] << 8) | data[pos + 6];
        return MdbImageDimensions(width: w, height: h, format: 'jpeg');
      }
      pos += segLen;
    }
  }

  return null;
}

bool _isJpegSofMarker(int m) => switch (m) {
      0xC0 ||
      0xC1 ||
      0xC2 ||
      0xC3 ||
      0xC5 ||
      0xC6 ||
      0xC7 ||
      0xC9 ||
      0xCA ||
      0xCB ||
      0xCD ||
      0xCE ||
      0xCF =>
        true,
      _ => false,
    };
