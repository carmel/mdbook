import 'dart:convert';
import 'dart:typed_data';

import 'package:yaml/yaml.dart';

import 'mdb_exception.dart';

/// Parses `manifest.yaml` bytes under MDB 1.0's restricted YAML 1.2 profile
/// into a JSON-compatible `Map<String, Object?>`.
abstract final class ManifestParser {
  static Map<String, Object?> parseBytes(Uint8List bytes) {
    final String source;
    try {
      source = utf8.decode(bytes, allowMalformed: false);
    } on FormatException catch (e) {
      throw MdbInvalidYamlException(
        'manifest.yaml is not valid UTF-8',
        path: 'manifest.yaml',
        cause: e,
      );
    }
    return parseString(source);
  }

  static Map<String, Object?> parseString(String source) {
    if (source.trim().isEmpty) {
      throw const MdbInvalidYamlException(
        'manifest YAML is empty',
        path: 'manifest.yaml',
      );
    }

    _precheckRestrictedYamlSyntax(source);

    final YamlDocument doc;
    try {
      doc = loadYamlDocument(source);
    } on YamlException catch (e) {
      throw MdbInvalidYamlException(
        'YAML parse error: ${e.message}',
        path: 'manifest.yaml',
        cause: e,
      );
    }

    if (doc.tagDirectives.isNotEmpty) {
      throw const MdbInvalidYamlException(
        'YAML %TAG directives are forbidden',
        path: 'manifest.yaml',
      );
    }

    final rootVal = _nodeToJson(doc.contents);
    if (rootVal is! Map<String, Object?>) {
      throw const MdbInvalidYamlException(
        'manifest root must be a YAML mapping',
        path: 'manifest.yaml',
      );
    }
    return rootVal;
  }

  static Object? _nodeToJson(YamlNode node) {
    if (node is YamlMap) {
      final result = <String, Object?>{};
      for (final entry in node.nodes.entries) {
        final keyNode = entry.key;
        if (keyNode is! YamlScalar || keyNode.value is! String) {
          throw MdbInvalidYamlException(
            'YAML mapping key must be a string (got ${keyNode is YamlScalar ? keyNode.value.runtimeType : keyNode.runtimeType})',
            path: 'manifest.yaml',
          );
        }
        final key = keyNode.value as String;
        if (result.containsKey(key)) {
          throw MdbInvalidYamlException(
            'Duplicate YAML mapping key "$key"',
            path: 'manifest.yaml',
          );
        }
        result[key] = _nodeToJson(entry.value);
      }
      return result;
    }

    if (node is YamlList) {
      return <Object?>[
        for (final child in node.nodes) _nodeToJson(child),
      ];
    }

    if (node is YamlScalar) {
      final val = node.value;
      if (val == null || val is String || val is bool || val is int) {
        return val;
      }
      if (val is double) {
        if (!val.isFinite) {
          throw MdbInvalidYamlException(
            'Non-finite float "$val" is not JSON-compatible',
            path: 'manifest.yaml',
          );
        }
        return val;
      }
      throw MdbInvalidYamlException(
        'Non-JSON YAML scalar type ${val.runtimeType} is forbidden',
        path: 'manifest.yaml',
      );
    }

    throw MdbInvalidYamlException(
      'Unsupported YAML node ${node.runtimeType}',
      path: 'manifest.yaml',
    );
  }

  /// Scans YAML source outside quoted strings, comments, and block scalars to
  /// reject anchors (`&`), aliases (`*`), explicit tags (`!`), and `%TAG` directives
  /// that `package:yaml` does not surface in the resolved `YamlNode` tree.
  static void _precheckRestrictedYamlSyntax(String source) {
    final normalized = source.replaceAll('\r\n', '\n').replaceAll('\r', '\n');
    final lines = normalized.split('\n');

    var inDoubleQuote = false;
    var inSingleQuote = false;
    int? blockScalarIndent;

    for (var lineIndex = 0; lineIndex < lines.length; lineIndex++) {
      final line = lines[lineIndex];

      // Handle multiline block scalar (`|` or `>`).
      if (blockScalarIndent != null) {
        if (line.trim().isEmpty) {
          continue;
        }
        final indent = _leadingSpaces(line);
        if (indent > blockScalarIndent) {
          continue;
        }
        blockScalarIndent = null;
      }

      if (!inDoubleQuote && !inSingleQuote) {
        final trimmedLeft = line.trimLeft();
        if (trimmedLeft.startsWith('%TAG')) {
          throw MdbInvalidYamlException(
            'YAML %TAG directive at line ${lineIndex + 1} is forbidden',
            path: 'manifest.yaml',
          );
        }
      }

      final lineIndent = _leadingSpaces(line);
      var i = 0;
      while (i < line.length) {
        final ch = line[i];

        if (inDoubleQuote) {
          if (ch == '\\') {
            i += 2;
            continue;
          }
          if (ch == '"') {
            inDoubleQuote = false;
          }
          i++;
          continue;
        }

        if (inSingleQuote) {
          if (ch == '\'') {
            if (i + 1 < line.length && line[i + 1] == '\'') {
              i += 2;
              continue;
            }
            inSingleQuote = false;
          }
          i++;
          continue;
        }

        // Comment starts when `#` is at start of line or preceded by whitespace.
        if (ch == '#' && (i == 0 || _isWhitespace(line[i - 1]))) {
          break;
        }

        if (ch == '"') {
          inDoubleQuote = true;
          i++;
          continue;
        }
        if (ch == '\'') {
          inSingleQuote = true;
          i++;
          continue;
        }

        // Check for block scalar indicator (`|` or `>`) after value-start delimiter.
        if ((ch == '|' || ch == '>') && _isTokenStart(line, i)) {
          final rest = line.substring(i + 1).trim();
          if (_isBlockScalarHeader(rest)) {
            blockScalarIndent = lineIndent;
            break;
          }
        }

        // Check for anchor `&`, alias `*`, or explicit tag `!` at token boundary.
        if (_isTokenStart(line, i)) {
          if (ch == '&') {
            throw MdbInvalidYamlException(
              'YAML anchor at line ${lineIndex + 1} is forbidden',
              path: 'manifest.yaml',
            );
          }
          if (ch == '*') {
            throw MdbInvalidYamlException(
              'YAML alias at line ${lineIndex + 1} is forbidden',
              path: 'manifest.yaml',
            );
          }
          if (ch == '!') {
            throw MdbInvalidYamlException(
              'Explicit YAML tag at line ${lineIndex + 1} is forbidden',
              path: 'manifest.yaml',
            );
          }
        }

        i++;
      }
    }
  }

  static int _leadingSpaces(String line) {
    var count = 0;
    while (count < line.length && line[count] == ' ') {
      count++;
    }
    return count;
  }

  static bool _isWhitespace(String ch) => ch == ' ' || ch == '\t';

  static bool _isTokenStart(String line, int index) {
    if (index == 0) return true;
    final prev = line[index - 1];
    return prev == ' ' ||
        prev == '\t' ||
        prev == '[' ||
        prev == '{' ||
        prev == ',' ||
        prev == ':' ||
        prev == '-';
  }

  static bool _isBlockScalarHeader(String rest) {
    if (rest.isEmpty) return true;
    // Strip trailing comment if preceded by space.
    final commentIdx = rest.indexOf(' #');
    final header = (commentIdx >= 0 ? rest.substring(0, commentIdx) : rest).trim();
    if (header.isEmpty) return true;
    return RegExp(r'^[+-]?[1-9]?$|^[1-9][+-]?$').hasMatch(header);
  }
}
