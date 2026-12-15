import 'mdb_chapter.dart';
import 'mdb_exception.dart';
import 'mdb_manifest.dart';
import 'path_validator.dart';
import 'read_limits.dart';

/// Validates a JSON-compatible manifest map against the MDB 1.0 schema and
/// semantic rules, producing an immutable [MdbManifest].
abstract final class ManifestValidator {
  static final RegExp _semverRegex = RegExp(
    r'^(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)(?:-((?:0|[1-9]\d*|\d*[a-zA-Z-][0-9a-zA-Z-]*)(?:\.(?:0|[1-9]\d*|\d*[a-zA-Z-][0-9a-zA-Z-]*))*))?(?:\+([0-9a-zA-Z-]+(?:\.[0-9a-zA-Z-]+)*))?$',
  );
  static final RegExp _uuidRegex = RegExp(
    r'^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$',
  );
  static final RegExp _dateRegex = RegExp(r'^\d{4}-\d{2}-\d{2}$');

  // RFC 5646 / BCP 47 language tag syntax (excludes single-char primary subtags,
  // underscores, and invalid segments).
  static final RegExp _bcp47Regex = RegExp(
    r'^(?:[a-zA-Z]{2,3}(?:-[a-zA-Z]{3}){0,3}|[a-zA-Z]{5,8})(?:-[a-zA-Z]{4})?(?:-(?:[a-zA-Z]{2}|[0-9]{3}))?(?:-(?:[a-zA-Z0-9]{5,8}|[0-9][a-zA-Z0-9]{3}))*(?:-[0-9a-wy-zA-WY-Z](?:-[a-zA-Z0-9]{2,8})+)*(?:-[xX](?:-[a-zA-Z0-9]{1,8})+)?$|^x(?:-[a-zA-Z0-9]{1,8})+$',
  );

  static const Set<String> _knownTopKeys = {
    'format',
    'version',
    'book',
    'content',
  };

  static const Set<String> _knownBookKeys = {
    'id',
    'title',
    'author',
    'language',
    'cover',
    'summary',
    'subtitle',
    'translator',
    'editor',
    'publisher',
    'category',
    'tags',
    'description',
    'published_at',
    'updated_at',
    'license',
    'rights',
  };

  static const Set<String> _knownContentKeys = {
    'type',
    'encoding',
    'markdown',
    'chapters',
  };

  static const Set<String> _knownChapterKeys = {
    'id',
    'index',
    'title',
    'file',
  };

  static MdbManifest validate(
    Map<String, Object?> raw, {
    MdbReadLimits limits = const MdbReadLimits(),
  }) {
    final format = _requireString(raw, 'format', context: 'manifest');
    if (format != 'MDB') {
      throw MdbValidationException(
        'format must be "MDB", got "$format"',
        path: 'manifest.yaml',
      );
    }

    final version = _requireString(raw, 'version', context: 'manifest');
    _validateVersion(version);

    final bookRaw = _requireMap(raw, 'book', context: 'manifest');
    final book = _validateBook(bookRaw);

    final contentRaw = _requireMap(raw, 'content', context: 'manifest');
    final content = _validateContent(contentRaw, limits);

    final extensions = _extractExtensions(raw, _knownTopKeys);

    return MdbManifest(
      format: format,
      version: version,
      book: book,
      content: content,
      extensions: extensions,
    );
  }

  static void _validateVersion(String version) {
    final match = _semverRegex.firstMatch(version);
    if (match == null) {
      throw MdbValidationException(
        'version "$version" is not valid SemVer',
        path: 'manifest.yaml',
      );
    }
    final major = int.tryParse(match.group(1) ?? '');
    if (major != 1) {
      throw MdbUnsupportedVersionException(
        'Unsupported MDB major version "$version" (expected 1.x)',
        path: 'manifest.yaml',
      );
    }
  }

  static MdbBookMetadata _validateBook(Map<String, Object?> raw) {
    final id = _requireString(raw, 'id', context: 'book');
    if (!_uuidRegex.hasMatch(id)) {
      throw MdbValidationException(
        'book.id "$id" is not a valid UUID',
        path: 'manifest.yaml',
      );
    }

    final title = _requireNonEmptyString(raw, 'title', context: 'book');
    final author = _requireStringList(raw, 'author', context: 'book');

    final language = _requireString(raw, 'language', context: 'book');
    if (language.length < 2 ||
        language.contains('_') ||
        language.trim() != language ||
        !_bcp47Regex.hasMatch(language)) {
      throw MdbValidationException(
        'book.language "$language" is not a valid BCP 47 tag',
        path: 'manifest.yaml',
      );
    }

    String? cover;
    if (raw.containsKey('cover')) {
      cover = _requireString(raw, 'cover', context: 'book');
      if (cover != 'assets/cover.jpg') {
        throw MdbValidationException(
          'book.cover must be "assets/cover.jpg", got "$cover"',
          path: 'manifest.yaml',
        );
      }
    }

    final summary = _requireString(raw, 'summary', context: 'book');
    if (summary != 'summary.md') {
      throw MdbValidationException(
        'book.summary must be "summary.md", got "$summary"',
        path: 'manifest.yaml',
      );
    }

    final subtitle = _optionalString(raw, 'subtitle', context: 'book');
    final translator = _optionalStringList(raw, 'translator', context: 'book');
    final editor = _optionalStringList(raw, 'editor', context: 'book');
    final publisher = _optionalString(raw, 'publisher', context: 'book');
    final category = _optionalStringList(raw, 'category', context: 'book');
    final tags = _optionalStringList(raw, 'tags', context: 'book');
    final description = _optionalString(raw, 'description', context: 'book');
    final publishedAt = _optionalDate(raw, 'published_at', context: 'book');
    final updatedAt = _optionalDate(raw, 'updated_at', context: 'book');
    final license = _optionalString(raw, 'license', context: 'book');
    final rights = _optionalString(raw, 'rights', context: 'book');

    return MdbBookMetadata(
      id: id,
      title: title,
      author: author,
      language: language,
      cover: cover,
      summary: summary,
      subtitle: subtitle,
      translator: translator,
      editor: editor,
      publisher: publisher,
      category: category,
      tags: tags,
      description: description,
      publishedAt: publishedAt,
      updatedAt: updatedAt,
      license: license,
      rights: rights,
      extensions: _extractExtensions(raw, _knownBookKeys),
    );
  }

  static MdbContentMetadata _validateContent(
    Map<String, Object?> raw,
    MdbReadLimits limits,
  ) {
    final type = _requireString(raw, 'type', context: 'content');
    if (type != 'markdown') {
      throw MdbValidationException(
        'content.type must be "markdown", got "$type"',
        path: 'manifest.yaml',
      );
    }
    final encoding = _requireString(raw, 'encoding', context: 'content');
    if (encoding != 'UTF-8') {
      throw MdbValidationException(
        'content.encoding must be "UTF-8", got "$encoding"',
        path: 'manifest.yaml',
      );
    }
    final markdown = _requireString(raw, 'markdown', context: 'content');
    if (markdown != 'GFM') {
      throw MdbValidationException(
        'content.markdown must be "GFM", got "$markdown"',
        path: 'manifest.yaml',
      );
    }

    if (!raw.containsKey('chapters')) {
      throw const MdbValidationException(
        'content.chapters is required',
        path: 'manifest.yaml',
      );
    }
    final chaptersRaw = raw['chapters'];
    if (chaptersRaw is! List) {
      throw const MdbValidationException(
        'content.chapters must be a list',
        path: 'manifest.yaml',
      );
    }
    if (chaptersRaw.isEmpty) {
      throw const MdbValidationException(
        'content.chapters must contain at least one chapter',
        path: 'manifest.yaml',
      );
    }
    if (chaptersRaw.length > limits.maxChapters) {
      throw MdbResourceLimitException(
        'Chapter count ${chaptersRaw.length} exceeds limit ${limits.maxChapters}',
        path: 'manifest.yaml',
      );
    }

    final n = chaptersRaw.length;
    final seenIds = <String>{};
    final seenFiles = <String>{};
    final seenIndices = List<bool>.filled(n + 1, false);
    final chapters = <MdbChapter>[];

    for (var i = 0; i < n; i++) {
      final item = chaptersRaw[i];
      if (item is! Map<String, Object?>) {
        throw MdbValidationException(
          'content.chapters[$i] must be an object',
          path: 'manifest.yaml',
        );
      }

      final id = _requireNonEmptyString(
        item,
        'id',
        context: 'content.chapters[$i]',
      );
      if (!seenIds.add(id)) {
        throw MdbValidationException(
          'Duplicate chapter id "$id"',
          path: 'manifest.yaml',
        );
      }

      final indexVal = item['index'];
      if (indexVal is! int) {
        throw MdbValidationException(
          'content.chapters[$i].index must be an integer',
          path: 'manifest.yaml',
        );
      }
      if (indexVal < 1 || indexVal > n) {
        throw MdbValidationException(
          'Chapter "$id" index $indexVal out of contiguous range 1..$n',
          path: 'manifest.yaml',
        );
      }
      if (seenIndices[indexVal]) {
        throw MdbValidationException(
          'Duplicate chapter index $indexVal',
          path: 'manifest.yaml',
        );
      }
      seenIndices[indexVal] = true;

      final title = _requireNonEmptyString(
        item,
        'title',
        context: 'content.chapters[$i]',
      );

      final file = _requireString(
        item,
        'file',
        context: 'content.chapters[$i]',
      );
      PathValidator.validateChapterPath(file);
      if (!seenFiles.add(file)) {
        throw MdbValidationException(
          'Duplicate chapter file "$file"',
          path: 'manifest.yaml',
        );
      }

      chapters.add(
        MdbChapter(
          id: id,
          index: indexVal,
          title: title,
          file: file,
          extensions: _extractExtensions(item, _knownChapterKeys),
        ),
      );
    }

    return MdbContentMetadata(
      type: type,
      encoding: encoding,
      markdown: markdown,
      chapters: chapters,
      extensions: _extractExtensions(raw, _knownContentKeys),
    );
  }

  static String _requireString(
    Map<String, Object?> map,
    String key, {
    required String context,
  }) {
    if (!map.containsKey(key)) {
      throw MdbValidationException(
        'Missing required field "$context.$key"',
        path: 'manifest.yaml',
      );
    }
    final val = map[key];
    if (val is! String) {
      throw MdbValidationException(
        'Field "$context.$key" must be a string',
        path: 'manifest.yaml',
      );
    }
    return val;
  }

  static String _requireNonEmptyString(
    Map<String, Object?> map,
    String key, {
    required String context,
  }) {
    final s = _requireString(map, key, context: context);
    if (s.trim().isEmpty) {
      throw MdbValidationException(
        'Field "$context.$key" must be non-empty',
        path: 'manifest.yaml',
      );
    }
    return s;
  }

  static Map<String, Object?> _requireMap(
    Map<String, Object?> map,
    String key, {
    required String context,
  }) {
    if (!map.containsKey(key)) {
      throw MdbValidationException(
        'Missing required object "$context.$key"',
        path: 'manifest.yaml',
      );
    }
    final val = map[key];
    if (val is! Map<String, Object?>) {
      throw MdbValidationException(
        'Field "$context.$key" must be an object',
        path: 'manifest.yaml',
      );
    }
    return val;
  }

  static List<String> _requireStringList(
    Map<String, Object?> map,
    String key, {
    required String context,
  }) {
    if (!map.containsKey(key)) {
      throw MdbValidationException(
        'Missing required field "$context.$key"',
        path: 'manifest.yaml',
      );
    }
    return _asStringList(map[key], '$context.$key');
  }

  static String? _optionalString(
    Map<String, Object?> map,
    String key, {
    required String context,
  }) {
    if (!map.containsKey(key)) return null;
    final val = map[key];
    if (val is! String) {
      throw MdbValidationException(
        'Optional field "$context.$key" must be a string',
        path: 'manifest.yaml',
      );
    }
    return val;
  }

  static List<String> _optionalStringList(
    Map<String, Object?> map,
    String key, {
    required String context,
  }) {
    if (!map.containsKey(key)) return const [];
    return _asStringList(map[key], '$context.$key');
  }

  static List<String> _asStringList(Object? val, String fieldPath) {
    if (val is! List) {
      throw MdbValidationException(
        'Field "$fieldPath" must be an array of strings',
        path: 'manifest.yaml',
      );
    }
    final out = <String>[];
    for (var i = 0; i < val.length; i++) {
      final item = val[i];
      if (item is! String) {
        throw MdbValidationException(
          'Field "$fieldPath[$i]" must be a string',
          path: 'manifest.yaml',
        );
      }
      out.add(item);
    }
    return out;
  }

  static String? _optionalDate(
    Map<String, Object?> map,
    String key, {
    required String context,
  }) {
    final s = _optionalString(map, key, context: context);
    if (s == null) return null;
    if (!_dateRegex.hasMatch(s)) {
      throw MdbValidationException(
        'Field "$context.$key" must match YYYY-MM-DD, got "$s"',
        path: 'manifest.yaml',
      );
    }
    final parts = s.split('-');
    final year = int.parse(parts[0]);
    final month = int.parse(parts[1]);
    final day = int.parse(parts[2]);
    final dt = DateTime.utc(year, month, day);
    if (dt.year != year || dt.month != month || dt.day != day) {
      throw MdbValidationException(
        'Field "$context.$key" is not a valid calendar date: "$s"',
        path: 'manifest.yaml',
      );
    }
    return s;
  }

  static Map<String, Object?> _extractExtensions(
    Map<String, Object?> raw,
    Set<String> knownKeys,
  ) {
    final ext = <String, Object?>{};
    for (final entry in raw.entries) {
      if (!knownKeys.contains(entry.key)) {
        ext[entry.key] = entry.value;
      }
    }
    return ext;
  }
}
