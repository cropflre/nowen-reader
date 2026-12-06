import 'dart:convert';
import 'dart:math' as math;

import 'package:crypto/crypto.dart';

import 'audiobook_models.dart';

// ============================================================
// 听书文本规则：与 Go 端 internal/service/audiobook_segment.go 保持一致，
// 这样本地生成的分段、停顿与服务端清单逐段对应（断点、离线包可互通）。
// ============================================================

final _sentenceEnd = RegExp(
  r'''(?:[。！？!?…]+[”’」』）】》"')]*|\.+[”’」』）】》"')]*(?=\s|$))''',
);
final _inlineWhitespace = RegExp(r'[ \t\r 　]+');
final _wordEnd = RegExp(r'[\s，、；：,;:]');
final _lineBreak = RegExp(r'\r\n?|\n');
final _speakable = RegExp(r'[\p{L}\p{Nd}]', unicode: true);

/// 段内句间停顿（毫秒），与服务端 speechPauseInParagraph 相同。
const audioBookPauseInParagraphMs = 150;

/// 段落结束停顿（毫秒），与服务端 speechPauseParagraph 相同。
const audioBookPauseParagraphMs = 450;

const _speechOpenQuotes = '“「『"﹁';
const _speechCloseQuotes = '”」』"﹂';

/// 一句朗读文本及其所在的非空段落序号。
class NovelSpeechPiece {
  const NovelSpeechPiece(this.text, this.paragraph, this.paragraphEnd);

  final String text;

  /// 纯文本中非空段落的序号（从 0 开始），与阅读器的段落列表一致。
  final int paragraph;

  /// 是否是该段的最后一句（决定句后停顿的长短）。
  final bool paragraphEnd;
}

/// 按段落、句子切分；单句不超过 140 字，短句合并到约 65 字。
List<NovelSpeechPiece> splitNovelSpeechPieces(String text) {
  const preferredLength = 65;
  const maxLength = 140;
  final pieces = <NovelSpeechPiece>[];
  var paragraphIndex = -1;
  for (final line in text.split(_lineBreak)) {
    final paragraph = line.replaceAll(_inlineWhitespace, ' ').trim();
    if (paragraph.isEmpty) continue;
    paragraphIndex++;
    final parts = <String>[];
    void emit(String part) {
      final trimmed = part.trim();
      if (trimmed.isNotEmpty) parts.add(trimmed);
    }

    final sentenceEnds = _sentenceEnd.allMatches(paragraph).map((m) => m.end);
    var offset = 0;
    var previousEnd = 0;
    for (final end in [...sentenceEnds, paragraph.length]) {
      if (end - offset > maxLength && previousEnd > offset) {
        emit(paragraph.substring(offset, previousEnd));
        offset = previousEnd;
      }
      previousEnd = end;
      while (end - offset > maxLength) {
        var split = offset + maxLength;
        final wordEnd = paragraph.lastIndexOf(_wordEnd, split - 1);
        if (wordEnd >= offset + preferredLength) split = wordEnd + 1;
        final codeUnit = paragraph.codeUnitAt(split);
        if (codeUnit >= 0xdc00 && codeUnit <= 0xdfff) split--;
        emit(paragraph.substring(offset, split));
        offset = split;
      }
      if (end - offset < preferredLength && end != paragraph.length) continue;
      emit(paragraph.substring(offset, end));
      offset = end;
    }
    for (var i = 0; i < parts.length; i++) {
      pieces.add(NovelSpeechPiece(parts[i], paragraphIndex, i == parts.length - 1));
    }
  }
  return pieces;
}

/// Keeps natural pauses and bounds each request even in unpunctuated chapters.
List<String> splitNovelSpeech(String text) => [
      for (final piece in splitNovelSpeechPieces(text)) piece.text,
    ];

String novelSpeechLanguage(String text) {
  // An EPUB may include English names inside otherwise Chinese paragraphs.
  if (RegExp(r'[぀-ヿ]').hasMatch(text)) return 'ja-JP';
  if (RegExp(r'[가-힯]').hasMatch(text)) return 'ko-KR';
  if (RegExp(r'[㐀-鿿\u{20000}-\u{323af}]', unicode: true)
      .hasMatch(text)) {
    return 'zh-CN';
  }
  return 'en-US';
}

/// 是否含有可发音的字符（字母或数字）；「……」「——」这类纯符号片段不送去合成。
bool hasSpeakableText(String text) => _speakable.hasMatch(text);

/// 整句被引号包裹时视为对白。
String speechPieceType(String text) {
  final runes = text.runes.toList(growable: false);
  if (runes.length >= 2 &&
      _speechOpenQuotes.runes.contains(runes.first) &&
      _speechCloseQuotes.runes.contains(runes.last)) {
    return 'dialogue';
  }
  return 'narration';
}

/// 与服务端 PlainTextFromChapter 对纯文本的规范化一致：统一换行、压缩行内空白、去掉空行。
String normalizeAudioBookText(String text) {
  final lines = <String>[];
  for (final line in text.replaceAll('﻿', '').split(_lineBreak)) {
    final trimmed = line.replaceAll(_inlineWhitespace, ' ').trim();
    if (trimmed.isNotEmpty) lines.add(trimmed);
  }
  return lines.join('\n');
}

/// 与服务端 ContentHash 相同：sha256 前 8 字节的十六进制。
String audioBookContentHash(String normalizedText) {
  final digest = sha256.convert(utf8.encode(normalizedText)).bytes;
  final buffer = StringBuffer();
  for (final byte in digest.take(8)) {
    buffer.write(byte.toRadixString(16).padLeft(2, '0'));
  }
  return buffer.toString();
}

/// 规则分段（无 AI、无网络时的兜底剧本），与服务端 SplitSpeechText 一致：
/// 纯符号片段并入上一段的停顿，整句引号包裹的视为对白。
List<AudioBookSegment> buildRuleAudioBookSegments(String text) {
  final segments = <AudioBookSegment>[];
  for (final piece in splitNovelSpeechPieces(text)) {
    final pause = piece.paragraphEnd
        ? audioBookPauseParagraphMs
        : audioBookPauseInParagraphMs;
    if (!hasSpeakableText(piece.text)) {
      if (segments.isNotEmpty) {
        final last = segments.removeLast();
        segments.add(last.copyWith(
            pauseAfterMs: math.max(last.pauseAfterMs, pause)));
      }
      continue;
    }
    segments.add(AudioBookSegment(
      index: segments.length,
      type: speechPieceType(piece.text),
      text: piece.text,
      pauseAfterMs: pause,
      paragraph: piece.paragraph,
    ));
  }
  return segments;
}

/// 在阅读器段落中定位分段：优先用清单里的段落序号，AI 剧本（-1）按文本搜索。
/// 返回段落序号与段内高亮范围；找不到时返回 null。
({int paragraph, int start, int end})? locateAudioBookSegment(
  AudioBookSegment segment,
  List<String> paragraphs, {
  int searchFrom = 0,
}) {
  if (paragraphs.isEmpty) return null;
  final text = segment.text.trim();
  if (text.isEmpty) return null;

  ({int paragraph, int start, int end})? rangeIn(int index) {
    final paragraph = paragraphs[index].replaceAll(_inlineWhitespace, ' ');
    final start = paragraph.indexOf(text);
    if (start >= 0) {
      return (paragraph: index, start: start, end: start + text.length);
    }
    // 段内空白被规范化过时，至少能定位到段落。
    final probe = text.length > 12 ? text.substring(0, 12) : text;
    final fuzzy = paragraph.indexOf(probe);
    if (fuzzy >= 0) {
      return (
        paragraph: index,
        start: fuzzy,
        end: math.min(paragraph.length, fuzzy + text.length),
      );
    }
    return null;
  }

  final hinted = segment.paragraph;
  if (hinted >= 0 && hinted < paragraphs.length) {
    return rangeIn(hinted) ??
        (paragraph: hinted, start: 0, end: paragraphs[hinted].length);
  }
  final from = searchFrom.clamp(0, paragraphs.length - 1);
  for (var i = from; i < paragraphs.length; i++) {
    final found = rangeIn(i);
    if (found != null) return found;
  }
  for (var i = 0; i < from; i++) {
    final found = rangeIn(i);
    if (found != null) return found;
  }
  return null;
}
