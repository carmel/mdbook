import 'mdb_exception.dart';

/// Validates ZIP entry names and package-relative resource paths using
/// OS-independent POSIX semantics.
abstract final class PathValidator {
  static final RegExp _chapterPattern = RegExp(r'^chapters/[^/]+\.md$');

  static bool _isAsciiAlpha(int codeUnit) =>
      (codeUnit >= 0x41 && codeUnit <= 0x5A) ||
      (codeUnit >= 0x61 && codeUnit <= 0x7A);

  /// Validates a package-relative path (set [allowDirTrailingSlash] true only for ZIP directory entries).
  static void validateEntryName(
    String name, {
    bool allowDirTrailingSlash = false,
  }) {
    if (name.isEmpty) {
      throw MdbPathViolationException('Entry name must not be empty', path: name);
    }
    if (name.codeUnits.contains(0)) {
      throw MdbPathViolationException(
        'Entry name contains NUL byte',
        path: name,
      );
    }
    if (name.contains('\\')) {
      throw MdbPathViolationException(
        'Entry name must not contain backslash',
        path: name,
      );
    }
    if (name.startsWith('/')) {
      throw MdbPathViolationException(
        'Entry name must not be an absolute path',
        path: name,
      );
    }
    if (name.length >= 2 &&
        _isAsciiAlpha(name.codeUnitAt(0)) &&
        name.codeUnitAt(1) == 0x3A /* ':' */) {
      throw MdbPathViolationException(
        'Entry name must not contain a drive prefix',
        path: name,
      );
    }

    var trimmed = name;
    if (name.endsWith('/')) {
      if (!allowDirTrailingSlash) {
        throw MdbPathViolationException(
          'File entry name must not end with "/"',
          path: name,
        );
      }
      trimmed = name.substring(0, name.length - 1);
      if (trimmed.isEmpty) {
        throw MdbPathViolationException(
          'Entry name must not be "/"',
          path: name,
        );
      }
    }

    final segments = trimmed.split('/');
    for (final seg in segments) {
      if (seg.isEmpty) {
        throw MdbPathViolationException(
          'Entry name contains empty path segment',
          path: name,
        );
      }
      if (seg == '.' || seg == '..') {
        throw MdbPathViolationException(
          'Entry name contains forbidden segment "$seg"',
          path: name,
        );
      }
    }
  }

  /// Validates a flat chapter path matching `^chapters/[^/]+\.md$`.
  static void validateChapterPath(String path) {
    validateEntryName(path);
    if (!_chapterPattern.hasMatch(path)) {
      throw MdbPathViolationException(
        'Chapter file must match ^chapters/[^/]+\\.md\$',
        path: path,
      );
    }
  }

  /// Validates a package-relative file path requested via `readAsset`.
  static void validatePackagePath(String path) {
    validateEntryName(path);
  }
}
