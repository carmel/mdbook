/// Categorized exception hierarchy for MDB package reading and validation errors.
sealed class MdbException implements Exception {
  final String message;
  final String? path;
  final Object? cause;

  const MdbException(this.message, {this.path, this.cause});

  @override
  String toString() {
    final p = path;
    final c = cause;
    if (p != null && c != null) {
      return '$runtimeType ($p): $message ($c)';
    }
    if (p != null) {
      return '$runtimeType ($p): $message';
    }
    if (c != null) {
      return '$runtimeType: $message ($c)';
    }
    return '$runtimeType: $message';
  }
}

final class MdbMalformedPackageException extends MdbException {
  const MdbMalformedPackageException(super.message, {super.path, super.cause});
}

final class MdbUnsupportedVersionException extends MdbException {
  const MdbUnsupportedVersionException(super.message, {super.path, super.cause});
}

final class MdbValidationException extends MdbException {
  const MdbValidationException(super.message, {super.path, super.cause});
}

final class MdbResourceLimitException extends MdbException {
  const MdbResourceLimitException(super.message, {super.path, super.cause});
}

final class MdbUnsupportedCompressionException extends MdbException {
  const MdbUnsupportedCompressionException(
    super.message, {
    super.path,
    super.cause,
  });
}

final class MdbNotFoundException extends MdbException {
  const MdbNotFoundException(super.message, {super.path, super.cause});
}

final class MdbChecksumMismatchException extends MdbException {
  const MdbChecksumMismatchException(super.message, {super.path, super.cause});
}

final class MdbPathViolationException extends MdbException {
  const MdbPathViolationException(super.message, {super.path, super.cause});
}

final class MdbInvalidYamlException extends MdbException {
  const MdbInvalidYamlException(super.message, {super.path, super.cause});
}

final class MdbClosedException extends MdbException {
  const MdbClosedException([
    super.message = 'MdbReader has been closed',
  ]);
}
