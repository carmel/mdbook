/// Represents a single chapter entry in `content.chapters`.
class MdbChapter {
  final String id;
  final int index;
  final String title;
  final String file;
  final Map<String, Object?> extensions;

  MdbChapter({
    required this.id,
    required this.index,
    required this.title,
    required this.file,
    Map<String, Object?> extensions = const {},
  }) : extensions = Map<String, Object?>.unmodifiable(
          deepFreezeValue(extensions) as Map<String, Object?>,
        );
}

Object? deepFreezeValue(Object? value) {
  if (value is Map) {
    return Map<String, Object?>.unmodifiable({
      for (final entry in value.entries)
        entry.key.toString(): deepFreezeValue(entry.value),
    });
  }
  if (value is List) {
    return List<Object?>.unmodifiable([
      for (final item in value) deepFreezeValue(item),
    ]);
  }
  return value;
}
