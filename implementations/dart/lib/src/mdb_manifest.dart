import 'mdb_chapter.dart';

/// Book-level metadata declared under `book` in `manifest.yaml`.
class MdbBookMetadata {
  final String id;
  final String title;
  final List<String> author;
  final String language;
  final String? cover;
  final String summary;
  final String? subtitle;
  final List<String> translator;
  final List<String> editor;
  final String? publisher;
  final List<String> category;
  final List<String> tags;
  final String? description;
  final String? publishedAt;
  final String? updatedAt;
  final String? license;
  final String? rights;
  final Map<String, Object?> extensions;

  MdbBookMetadata({
    required this.id,
    required this.title,
    required List<String> author,
    required this.language,
    this.cover,
    required this.summary,
    this.subtitle,
    List<String> translator = const [],
    List<String> editor = const [],
    this.publisher,
    List<String> category = const [],
    List<String> tags = const [],
    this.description,
    this.publishedAt,
    this.updatedAt,
    this.license,
    this.rights,
    Map<String, Object?> extensions = const {},
  })  : author = List<String>.unmodifiable(author),
        translator = List<String>.unmodifiable(translator),
        editor = List<String>.unmodifiable(editor),
        category = List<String>.unmodifiable(category),
        tags = List<String>.unmodifiable(tags),
        extensions = Map<String, Object?>.unmodifiable(
          deepFreezeValue(extensions) as Map<String, Object?>,
        );
}

/// Content metadata declared under `content` in `manifest.yaml`.
class MdbContentMetadata {
  final String type;
  final String encoding;
  final String markdown;
  final List<MdbChapter> chapters;
  final Map<String, Object?> extensions;

  MdbContentMetadata({
    required this.type,
    required this.encoding,
    required this.markdown,
    required List<MdbChapter> chapters,
    Map<String, Object?> extensions = const {},
  })  : chapters = List<MdbChapter>.unmodifiable(chapters),
        extensions = Map<String, Object?>.unmodifiable(
          deepFreezeValue(extensions) as Map<String, Object?>,
        );
}

/// Immutable representation of a validated MDB 1.0 `manifest.yaml`.
class MdbManifest {
  final String format;
  final String version;
  final MdbBookMetadata book;
  final MdbContentMetadata content;
  final Map<String, Object?> extensions;

  MdbManifest({
    required this.format,
    required this.version,
    required this.book,
    required this.content,
    Map<String, Object?> extensions = const {},
  }) : extensions = Map<String, Object?>.unmodifiable(
          deepFreezeValue(extensions) as Map<String, Object?>,
        );

  /// Chapters sorted in ascending reading order (`index` 1..N).
  List<MdbChapter> get orderedChapters {
    final sorted = List<MdbChapter>.from(content.chapters)
      ..sort((a, b) => a.index.compareTo(b.index));
    return List<MdbChapter>.unmodifiable(sorted);
  }

  /// Looks up a chapter by its unique `id`, or returns `null`.
  MdbChapter? chapterById(String id) {
    for (final ch in content.chapters) {
      if (ch.id == id) return ch;
    }
    return null;
  }

  /// Looks up a chapter by its 1-based reading `index`, or returns `null`.
  MdbChapter? chapterByIndex(int index) {
    for (final ch in content.chapters) {
      if (ch.index == index) return ch;
    }
    return null;
  }
}
