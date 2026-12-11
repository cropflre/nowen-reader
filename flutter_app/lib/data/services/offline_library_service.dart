import 'dart:convert';

import 'package:shared_preferences/shared_preferences.dart';

/// 离线听书音频的下载计划（随书籍清单保存，旧版本清单中没有该字段）。
class OfflineAudioPlan {
  const OfflineAudioPlan({
    required this.mode,
    required this.fromChapter,
    required this.toChapter,
    required this.requestedAt,
    this.multiVoice = true,
    this.reuseAiScript = true,
    this.narratorVoice = '',
    this.narratorProvider = '',
  });

  static const modeNext10 = 'next10';
  static const modeNext30 = 'next30';
  static const modeAll = 'all';
  static const modes = [modeNext10, modeNext30, modeAll];

  /// next10 | next30 | all
  final String mode;
  final int fromChapter;

  /// 不包含。
  final int toChapter;
  final DateTime requestedAt;
  final bool multiVoice;
  final bool reuseAiScript;
  final String narratorVoice;
  final String narratorProvider;

  int get chapterCount => toChapter > fromChapter ? toChapter - fromChapter : 0;

  bool covers(int chapterIndex) =>
      chapterIndex >= fromChapter && chapterIndex < toChapter;

  factory OfflineAudioPlan.forMode(
    String mode, {
    required int fromChapter,
    required int totalChapters,
    bool multiVoice = true,
    bool reuseAiScript = true,
    String narratorVoice = '',
    String narratorProvider = '',
  }) {
    final start =
        fromChapter.clamp(0, totalChapters > 0 ? totalChapters - 1 : 0);
    final count = switch (mode) {
      modeNext10 => 10,
      modeNext30 => 30,
      _ => totalChapters,
    };
    return OfflineAudioPlan(
      mode: modes.contains(mode) ? mode : modeAll,
      fromChapter: mode == modeAll ? 0 : start,
      toChapter: mode == modeAll
          ? totalChapters
          : (start + count).clamp(0, totalChapters),
      requestedAt: DateTime.now(),
      multiVoice: multiVoice,
      reuseAiScript: reuseAiScript,
      narratorVoice: narratorVoice,
      narratorProvider: narratorProvider,
    );
  }

  Map<String, dynamic> toJson() => {
        'mode': mode,
        'fromChapter': fromChapter,
        'toChapter': toChapter,
        'requestedAt': requestedAt.toIso8601String(),
        'multiVoice': multiVoice,
        'reuseAiScript': reuseAiScript,
        if (narratorVoice.isNotEmpty) 'narratorVoice': narratorVoice,
        if (narratorProvider.isNotEmpty) 'narratorProvider': narratorProvider,
      };

  /// 容错解析：字段缺失或类型不对时返回 null（视为没有音频计划）。
  static OfflineAudioPlan? tryParse(Object? json) {
    if (json is! Map) return null;
    int? number(Object? value) =>
        value is num ? value.toInt() : int.tryParse('${value ?? ''}');
    final from = number(json['fromChapter']);
    final to = number(json['toChapter']);
    if (from == null || to == null || to <= from || from < 0) return null;
    final mode = '${json['mode'] ?? ''}';
    return OfflineAudioPlan(
      mode: modes.contains(mode) ? mode : modeAll,
      fromChapter: from,
      toChapter: to,
      requestedAt: DateTime.tryParse('${json['requestedAt'] ?? ''}') ??
          DateTime.fromMillisecondsSinceEpoch(0),
      multiVoice: json['multiVoice'] != false,
      reuseAiScript: json['reuseAiScript'] != false,
      narratorVoice: json['narratorVoice'] is String
          ? json['narratorVoice'] as String
          : '',
      narratorProvider: json['narratorProvider'] is String
          ? json['narratorProvider'] as String
          : '',
    );
  }
}

class OfflineBookManifest {
  final String comicId;
  final String serverUrl;
  final String title;
  final bool isNovel;
  final int totalChapters;
  final Map<int, String> chapterTitles;
  final DateTime cachedAt;

  /// 「文本 + 音频」时的音频下载计划；仅文本时为 null。
  final OfflineAudioPlan? audio;

  const OfflineBookManifest({
    required this.comicId,
    required this.serverUrl,
    required this.title,
    required this.isNovel,
    required this.totalChapters,
    this.chapterTitles = const {},
    required this.cachedAt,
    this.audio,
  });

  Map<String, dynamic> toJson() => {
        'comicId': comicId,
        'serverUrl': serverUrl,
        'title': title,
        'isNovel': isNovel,
        'totalChapters': totalChapters,
        'chapterTitles': chapterTitles.map(
          (key, value) => MapEntry(key.toString(), value),
        ),
        'cachedAt': cachedAt.toIso8601String(),
        if (audio != null) 'audio': audio!.toJson(),
      };

  factory OfflineBookManifest.fromJson(Map<String, dynamic> json) {
    final rawTitles = json['chapterTitles'];
    final chapterTitles = <int, String>{};
    if (rawTitles is Map) {
      for (final entry in rawTitles.entries) {
        final index = int.tryParse(entry.key.toString());
        if (index != null && entry.value != null) {
          chapterTitles[index] = entry.value.toString();
        }
      }
    }

    return OfflineBookManifest(
      comicId: json['comicId']?.toString() ?? '',
      serverUrl: json['serverUrl']?.toString() ?? '',
      title: json['title']?.toString() ?? '',
      isNovel: json['isNovel'] == true,
      totalChapters: json['totalChapters'] as int? ?? 0,
      chapterTitles: chapterTitles,
      cachedAt: DateTime.tryParse(json['cachedAt']?.toString() ?? '') ??
          DateTime.now(),
      audio: OfflineAudioPlan.tryParse(json['audio']),
    );
  }

  OfflineBookManifest copyWith({
    String? title,
    int? totalChapters,
    Map<int, String>? chapterTitles,
    DateTime? cachedAt,
    OfflineAudioPlan? audio,
    bool clearAudio = false,
  }) {
    return OfflineBookManifest(
      comicId: comicId,
      serverUrl: serverUrl,
      title: title ?? this.title,
      isNovel: isNovel,
      totalChapters: totalChapters ?? this.totalChapters,
      chapterTitles: chapterTitles ?? this.chapterTitles,
      cachedAt: cachedAt ?? this.cachedAt,
      audio: clearAudio ? null : (audio ?? this.audio),
    );
  }
}

class OfflineLibraryService {
  static const _manifestKey = 'offline_book_manifests_v1';
  static const _progressKey = 'offline_reading_progress_v1';

  Future<Map<String, dynamic>> _loadMap(String key) async {
    final prefs = await SharedPreferences.getInstance();
    final raw = prefs.getString(key);
    if (raw == null || raw.isEmpty) return <String, dynamic>{};
    try {
      final decoded = jsonDecode(raw);
      if (decoded is Map<String, dynamic>) return decoded;
      if (decoded is Map) {
        return decoded.map(
          (key, value) => MapEntry(key.toString(), value),
        );
      }
    } catch (_) {}
    return <String, dynamic>{};
  }

  Future<void> _saveMap(String key, Map<String, dynamic> value) async {
    final prefs = await SharedPreferences.getInstance();
    await prefs.setString(key, jsonEncode(value));
  }

  Future<OfflineBookManifest?> getManifest(String comicId) async {
    final manifests = await _loadMap(_manifestKey);
    final raw = manifests[comicId];
    if (raw is Map<String, dynamic>) {
      return OfflineBookManifest.fromJson(raw);
    }
    if (raw is Map) {
      return OfflineBookManifest.fromJson(
        raw.map((key, value) => MapEntry(key.toString(), value)),
      );
    }
    return null;
  }

  Future<void> saveManifest(OfflineBookManifest manifest) async {
    final manifests = await _loadMap(_manifestKey);
    manifests[manifest.comicId] = manifest.toJson();
    await _saveMap(_manifestKey, manifests);
  }

  Future<void> updateChapterTitle(
    String comicId,
    int chapterIndex,
    String title,
  ) async {
    if (title.trim().isEmpty) return;
    final manifest = await getManifest(comicId);
    if (manifest == null) return;

    final titles = Map<int, String>.from(manifest.chapterTitles);
    if (titles[chapterIndex] == title) return;
    titles[chapterIndex] = title;

    await saveManifest(manifest.copyWith(chapterTitles: titles));
  }

  /// 设置或清除离线音频计划（不影响文本缓存与阅读进度）。
  Future<void> setAudioPlan(String comicId, OfflineAudioPlan? plan) async {
    final manifest = await getManifest(comicId);
    if (manifest == null) return;
    await saveManifest(plan == null
        ? manifest.copyWith(clearAudio: true)
        : manifest.copyWith(audio: plan));
  }

  Future<void> deleteManifest(String comicId) async {
    final manifests = await _loadMap(_manifestKey);
    final manifest = await getManifest(comicId);
    manifests.remove(comicId);
    await _saveMap(_manifestKey, manifests);

    if (manifest != null) {
      final progress = await _loadMap(_progressKey);
      progress.remove(_progressId(comicId, manifest.serverUrl));
      await _saveMap(_progressKey, progress);
    }
  }

  Future<void> clear() async {
    final prefs = await SharedPreferences.getInstance();
    await prefs.remove(_manifestKey);
    await prefs.remove(_progressKey);
  }

  String _progressId(String comicId, String serverUrl) {
    final normalized = serverUrl.trim().replaceAll(RegExp(r'/+$'), '');
    return '$normalized::$comicId';
  }

  Future<int> loadProgress(String comicId, String serverUrl) async {
    final progress = await _loadMap(_progressKey);
    final value = progress[_progressId(comicId, serverUrl)];
    if (value is int) return value;
    return int.tryParse(value?.toString() ?? '') ?? 0;
  }

  Future<void> saveProgress(
    String comicId,
    String serverUrl,
    int chapterIndex,
  ) async {
    final progress = await _loadMap(_progressKey);
    progress[_progressId(comicId, serverUrl)] = chapterIndex;
    await _saveMap(_progressKey, progress);
  }
}

final offlineLibraryService = OfflineLibraryService();
