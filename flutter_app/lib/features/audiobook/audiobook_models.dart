// 听书数据模型：服务端章节清单、本地离线包清单、本地规则剧本共用同一套结构。
// fromJson 一律容错（缺字段取默认值、数字可为字符串），以兼容旧版本与未来扩展。

import 'dart:math' as math;

int _int(Object? value, [int fallback = 0]) {
  if (value is int) return value;
  if (value is num) return value.toInt();
  return int.tryParse('${value ?? ''}'.trim()) ?? fallback;
}

double _double(Object? value, [double fallback = 0]) {
  if (value is num) return value.toDouble();
  return double.tryParse('${value ?? ''}'.trim()) ?? fallback;
}

String _string(Object? value) => value == null ? '' : value.toString();

bool _bool(Object? value) =>
    value == true || value == 1 || value == 'true' || value == '1';

Map<String, dynamic> _map(Object? value) {
  if (value is Map<String, dynamic>) return value;
  if (value is Map) {
    return value.map((key, value) => MapEntry(key.toString(), value));
  }
  return const {};
}

DateTime? _date(Object? value) =>
    value == null ? null : DateTime.tryParse(value.toString());

/// 与 Go 端 VoiceRole* 常量一致。
abstract final class AudioBookVoiceRole {
  static const narrator = 'narrator';
  static const male = 'male';
  static const female = 'female';
  static const thought = 'thought';
  static const system = 'system';

  static const values = [narrator, male, female, thought, system];

  static String normalize(String? value) {
    final role = (value ?? '').trim().toLowerCase();
    return values.contains(role) ? role : narrator;
  }
}

/// 章节中的一句（或一小段）朗读内容。
class AudioBookSegment {
  const AudioBookSegment({
    required this.index,
    required this.text,
    this.type = 'narration',
    this.speaker = '',
    this.gender = '',
    this.emotion = '',
    this.pauseAfterMs = 0,
    this.paragraph = -1,
    this.voiceRole = AudioBookVoiceRole.narrator,
    this.voiceSlot = 0,
    this.castIndex = -1,
    this.voice = '',
    this.audioKey = '',
    this.audioUrl = '',
    this.cached = false,
    this.file = '',
    this.bytes = 0,
  });

  final int index;
  final String type;
  final String speaker;
  final String gender;
  final String emotion;
  final String text;
  final int pauseAfterMs;

  /// 规则分段时为非空段落序号；AI 剧本为 -1。
  final int paragraph;
  final String voiceRole;
  final int voiceSlot;

  /// 说话人在本书角色表中的序号（服务端按首次出场分配，男女分别从 0 起）；
  /// -1 表示没有（旁白、无名角色、旧版清单）。端侧模型据此在自己的音色池中轮转，
  /// 与服务端一样让前几个男角色互不撞声。
  final int castIndex;
  final String voice;
  final String audioKey;

  /// 服务端相对路径（不含 BASE_PATH），客户端拼接为 `serverUrl + audioUrl`。
  final String audioUrl;
  final bool cached;

  /// 离线音频包中的文件名（相对于章节目录）。
  final String file;
  final int bytes;

  factory AudioBookSegment.fromJson(Map<String, dynamic> json,
      {int fallbackIndex = 0}) {
    return AudioBookSegment(
      index: _int(json['index'], fallbackIndex),
      type: _string(json['type']).isEmpty ? 'narration' : _string(json['type']),
      speaker: _string(json['speaker']),
      gender: _string(json['gender']),
      emotion: _string(json['emotion']),
      text: _string(json['text']),
      pauseAfterMs: _int(json['pauseAfterMs']).clamp(0, 10000),
      paragraph: _int(json['paragraph'], -1),
      voiceRole: AudioBookVoiceRole.normalize(_string(json['voiceRole'])),
      voiceSlot: _int(json['voiceSlot']),
      castIndex: math.max(-1, _int(json['castIndex'], -1)),
      voice: _string(json['voice']),
      audioKey: _string(json['audioKey']),
      audioUrl: _string(json['audioUrl']),
      cached: _bool(json['cached']),
      file: _string(json['file']),
      bytes: _int(json['bytes']),
    );
  }

  Map<String, dynamic> toJson() => {
        'index': index,
        'type': type,
        'speaker': speaker,
        if (gender.isNotEmpty) 'gender': gender,
        if (emotion.isNotEmpty) 'emotion': emotion,
        'text': text,
        'pauseAfterMs': pauseAfterMs,
        'paragraph': paragraph,
        'voiceRole': voiceRole,
        'voiceSlot': voiceSlot,
        if (castIndex >= 0) 'castIndex': castIndex,
        if (voice.isNotEmpty) 'voice': voice,
        if (audioKey.isNotEmpty) 'audioKey': audioKey,
        if (audioUrl.isNotEmpty) 'audioUrl': audioUrl,
        'cached': cached,
        if (file.isNotEmpty) 'file': file,
        if (bytes > 0) 'bytes': bytes,
      };

  AudioBookSegment copyWith({
    int? index,
    int? pauseAfterMs,
    String? audioUrl,
    bool? cached,
    String? file,
    int? bytes,
  }) =>
      AudioBookSegment(
        index: index ?? this.index,
        type: type,
        speaker: speaker,
        gender: gender,
        emotion: emotion,
        text: text,
        pauseAfterMs: pauseAfterMs ?? this.pauseAfterMs,
        paragraph: paragraph,
        voiceRole: voiceRole,
        voiceSlot: voiceSlot,
        castIndex: castIndex,
        voice: voice,
        audioKey: audioKey,
        audioUrl: audioUrl ?? this.audioUrl,
        cached: cached ?? this.cached,
        file: file ?? this.file,
        bytes: bytes ?? this.bytes,
      );
}

/// 服务端的多角色音色表（与 /api/tts/status、清单中的 casting 一致）。
class AudioBookCasting {
  const AudioBookCasting({
    this.narrator = '',
    this.male = const [],
    this.female = const [],
    this.thought = '',
    this.system = '',
  });

  final String narrator;
  final List<String> male;
  final List<String> female;
  final String thought;
  final String system;

  factory AudioBookCasting.fromJson(Map<String, dynamic> json) {
    List<String> list(Object? value) => value is List
        ? [
            for (final item in value)
              if (_string(item).trim().isNotEmpty) _string(item).trim()
          ]
        : const [];
    return AudioBookCasting(
      narrator: _string(json['narrator']),
      male: list(json['male']),
      female: list(json['female']),
      thought: _string(json['thought']),
      system: _string(json['system']),
    );
  }

  Map<String, dynamic> toJson() => {
        'narrator': narrator,
        'male': male,
        'female': female,
        'thought': thought,
        'system': system,
      };
}

class AudioBookTtsInfo {
  const AudioBookTtsInfo({
    this.enabled = false,
    this.provider = '',
    this.format = '',
    this.mimeType = '',
    this.rate = 1,
    this.multiVoice = false,
    this.casting,
  });

  final bool enabled;
  final String provider;
  final String format;
  final String mimeType;
  final double rate;
  final bool multiVoice;
  final AudioBookCasting? casting;

  factory AudioBookTtsInfo.fromJson(Map<String, dynamic> json) =>
      AudioBookTtsInfo(
        enabled: _bool(json['enabled']),
        provider: _string(json['provider']),
        format: _string(json['format']),
        mimeType: _string(json['mimeType']),
        rate: _double(json['rate'], 1),
        multiVoice: _bool(json['multiVoice']),
        casting: json['casting'] is Map
            ? AudioBookCasting.fromJson(_map(json['casting']))
            : null,
      );

  Map<String, dynamic> toJson() => {
        'enabled': enabled,
        if (provider.isNotEmpty) 'provider': provider,
        if (format.isNotEmpty) 'format': format,
        if (mimeType.isNotEmpty) 'mimeType': mimeType,
        'rate': rate,
        'multiVoice': multiVoice,
        if (casting != null) 'casting': casting!.toJson(),
      };
}

/// 章节剧本：服务端清单（source = ai | plain）、离线包清单或本地规则剧本（source = local）。
class AudioBookChapterScript {
  const AudioBookChapterScript({
    required this.comicId,
    required this.chapterIndex,
    required this.segments,
    this.version = 1,
    this.title = '',
    this.contentHash = '',
    this.source = 'local',
    this.model = '',
    this.recap = '',
    this.tts = const AudioBookTtsInfo(),
    this.warning = '',
    this.generatedAt,
    this.language = 'zh-CN',
    this.complete = false,
    this.createdAt,
    this.voiceSignature = '',
  });

  final int version;
  final String comicId;
  final int chapterIndex;
  final String title;
  final String contentHash;
  final String source;
  final String model;
  final String recap;
  final AudioBookTtsInfo tts;
  final List<AudioBookSegment> segments;
  final String warning;
  final DateTime? generatedAt;
  final String language;

  /// 离线包字段：全部音频已落盘。
  final bool complete;
  final DateTime? createdAt;

  /// 离线包字段：生成音频时的音色配置指纹（变化后应重新下载）。
  final String voiceSignature;

  bool get isEmpty => segments.isEmpty;
  int get length => segments.length;

  factory AudioBookChapterScript.fromJson(Map<String, dynamic> json) {
    final rawSegments = json['segments'];
    final segments = <AudioBookSegment>[];
    if (rawSegments is List) {
      for (final raw in rawSegments) {
        final map = _map(raw);
        if (map.isEmpty) continue;
        final segment =
            AudioBookSegment.fromJson(map, fallbackIndex: segments.length);
        if (segment.text.trim().isEmpty) continue;
        segments.add(segment.copyWith(index: segments.length));
      }
    }
    return AudioBookChapterScript(
      version: _int(json['version'], 1),
      comicId: _string(json['comicId']),
      chapterIndex: _int(json['chapterIndex']),
      title: _string(json['title']),
      contentHash: _string(json['contentHash']),
      source:
          _string(json['source']).isEmpty ? 'local' : _string(json['source']),
      model: _string(json['model']),
      recap: _string(json['recap']),
      tts: AudioBookTtsInfo.fromJson(_map(json['tts'])),
      segments: segments,
      warning: _string(json['warning']),
      generatedAt: _date(json['generatedAt']),
      language: _string(json['language']).isEmpty
          ? 'zh-CN'
          : _string(json['language']),
      complete: _bool(json['complete']),
      createdAt: _date(json['createdAt']),
      voiceSignature: _string(json['voiceSignature']),
    );
  }

  Map<String, dynamic> toJson() => {
        'version': version,
        'comicId': comicId,
        'chapterIndex': chapterIndex,
        'title': title,
        'contentHash': contentHash,
        'source': source,
        if (model.isNotEmpty) 'model': model,
        if (recap.isNotEmpty) 'recap': recap,
        'tts': tts.toJson(),
        'segmentCount': segments.length,
        'segments': [for (final segment in segments) segment.toJson()],
        if (warning.isNotEmpty) 'warning': warning,
        if (generatedAt != null) 'generatedAt': generatedAt!.toIso8601String(),
        'language': language,
        if (complete) 'complete': true,
        if (createdAt != null) 'createdAt': createdAt!.toIso8601String(),
        if (voiceSignature.isNotEmpty) 'voiceSignature': voiceSignature,
      };

  AudioBookChapterScript copyWith({
    List<AudioBookSegment>? segments,
    String? language,
    String? title,
    bool? complete,
    DateTime? createdAt,
    String? voiceSignature,
  }) =>
      AudioBookChapterScript(
        version: version,
        comicId: comicId,
        chapterIndex: chapterIndex,
        title: title ?? this.title,
        contentHash: contentHash,
        source: source,
        model: model,
        recap: recap,
        tts: tts,
        segments: segments ?? this.segments,
        warning: warning,
        generatedAt: generatedAt,
        language: language ?? this.language,
        complete: complete ?? this.complete,
        createdAt: createdAt ?? this.createdAt,
        voiceSignature: voiceSignature ?? this.voiceSignature,
      );
}

/// 一次听书请求所需的章节信息。
class AudioBookChapterRef {
  const AudioBookChapterRef({
    required this.comicId,
    required this.chapterIndex,
    this.title = '',
    this.text = '',
    this.bookTitle = '',
    this.artUri,
    this.serverUrl = '',
  });

  final String comicId;
  final int chapterIndex;
  final String title;

  /// 本章纯文本（可能为空，例如只有离线音频包时）。
  final String text;
  final String bookTitle;
  final Uri? artUri;

  /// 书籍所属服务器（规范化、无结尾斜杠）。
  final String serverUrl;

  bool get hasText => text.trim().isNotEmpty;
}

/// 断点：`audiobook_resume_v1::<server>::<comicId>`。
class AudioBookResumePoint {
  const AudioBookResumePoint({
    required this.chapterIndex,
    required this.segmentIndex,
    this.contentHash = '',
    this.textHint = '',
    this.updatedAt,
  });

  final int chapterIndex;
  final int segmentIndex;
  final String contentHash;

  /// 分段开头的若干字符，引擎切换导致分段编号变化时按文本找回位置。
  final String textHint;
  final DateTime? updatedAt;

  factory AudioBookResumePoint.fromJson(Map<String, dynamic> json) =>
      AudioBookResumePoint(
        chapterIndex: _int(json['chapterIndex']),
        segmentIndex: _int(json['segmentIndex']),
        contentHash: _string(json['contentHash']),
        textHint: _string(json['textHint']),
        updatedAt: _date(json['updatedAt']),
      );

  Map<String, dynamic> toJson() => {
        'chapterIndex': chapterIndex,
        'segmentIndex': segmentIndex,
        'contentHash': contentHash,
        if (textHint.isNotEmpty) 'textHint': textHint,
        'updatedAt': (updatedAt ?? DateTime.now()).toIso8601String(),
      };

  /// 在剧本中找回断点位置：
  /// 1. 原序号处的文本与提示吻合 → 原序号；
  /// 2. 按文本提示查找（离原序号最近的匹配；剧本来源不同导致分段编号变化时）；
  /// 3. 正文未变（哈希一致或未记录）→ 原序号；
  /// 4. 否则回到章首。
  int resolveIn(AudioBookChapterScript script) {
    final segments = script.segments;
    if (segments.isEmpty) return 0;
    final index = segmentIndex.clamp(0, segments.length - 1);
    final sameText = contentHash.isEmpty || contentHash == script.contentHash;
    final hint = textHint.trim();
    if (hint.isEmpty) return sameText ? index : 0;
    if (segments[index].text.trim().startsWith(hint)) return index;
    int? nearest(bool Function(String text) matches) {
      int? best;
      for (var i = 0; i < segments.length; i++) {
        if (!matches(segments[i].text.trim())) continue;
        if (best == null || (i - index).abs() < (best - index).abs()) best = i;
      }
      return best;
    }

    return nearest((text) => text.startsWith(hint)) ??
        nearest((text) => text.contains(hint)) ??
        (sameText ? index : 0);
  }

  static String hintFor(AudioBookSegment segment) {
    final text = segment.text.trim();
    return text.length <= 16 ? text : text.substring(0, 16);
  }
}
