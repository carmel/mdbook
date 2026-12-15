/// Security and resource limits enforced while opening and reading MDB packages.
class MdbReadLimits {
  /// Maximum number of ZIP central directory entries permitted.
  final int maxEntries;

  /// Maximum uncompressed byte size of `manifest.yaml`.
  final int maxManifestBytes;

  /// Maximum number of chapters allowed in `content.chapters`.
  final int maxChapters;

  /// Maximum uncompressed byte size of any single ZIP entry.
  final int maxEntryBytes;

  /// Maximum aggregate uncompressed bytes allowed across the package / reading session.
  final int maxTotalBytes;

  /// Maximum compression ratio (uncompressed / compressed) once uncompressed size
  /// exceeds [ratioGraceBytes].
  final double maxCompressionRatio;

  /// Uncompressed threshold below which small entries are exempt from [maxCompressionRatio].
  final int ratioGraceBytes;

  /// Maximum uncompressed byte size of `checksums.sha256`.
  final int maxChecksumsBytes;

  /// Maximum file byte size for image assets.
  final int maxImageBytes;

  /// Maximum decoded pixel count (width * height) for image assets.
  final int maxImagePixels;

  const MdbReadLimits({
    this.maxEntries = 10000,
    this.maxManifestBytes = 1 << 20, // 1 MiB
    this.maxChapters = 5000,
    this.maxEntryBytes = 32 << 20, // 32 MiB
    this.maxTotalBytes = 256 << 20, // 256 MiB
    this.maxCompressionRatio = 100.0,
    this.ratioGraceBytes = 16 << 10, // 16 KiB
    this.maxChecksumsBytes = 4 << 20, // 4 MiB
    this.maxImageBytes = 16 << 20, // 16 MiB
    this.maxImagePixels = 40000000,
  });
}
