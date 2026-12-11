import 'dart:convert';

import 'package:shared_preferences/shared_preferences.dart';

import 'audiobook_models.dart';
import 'engine/audiobook_engine.dart';

/// 听书偏好（本机）。
class AudioBookPreferences {
  const AudioBookPreferences({
    this.enginePreference = AudioBookEnginePreference.auto,
    this.aiScript = false,
    this.multiVoice = true,
    this.serverVoice,
  });

  static const _engineKey = 'audiobook_engine_preference_v1';
  static const _aiScriptKey = 'audiobook_ai_script_v1';
  static const _multiVoiceKey = 'audiobook_multi_voice_v1';
  static const _voicePackHintKey = 'audiobook_voice_pack_hint_v1';

  /// 「自动」或锁定某个引擎（不可用时按优先级降级）。
  final AudioBookEnginePreference enginePreference;

  /// 在线时请求 AI 多角色剧本（可能消耗服务端 Token）。
  final bool aiScript;

  /// 多角色音色（关闭后全部使用旁白音色）。
  final bool multiVoice;

  /// Voice IDs belong to a provider and are saved separately for each server.
  final ({String provider, String id})? serverVoice;

  String narratorFor(String? provider) {
    final voice = serverVoice;
    return voice != null && voice.provider == provider ? voice.id : '';
  }

  static String _voiceKey(String serverUrl) =>
      'audiobook_server_voice_v1::${AudioBookResumeStore.normalizeServer(serverUrl)}';

  static ({String provider, String id})? _readVoice(
      SharedPreferences prefs, String serverUrl) {
    if (serverUrl.isEmpty) return null;
    final raw = prefs.getString(_voiceKey(serverUrl));
    if (raw == null) return null;
    try {
      final data = jsonDecode(raw);
      if (data
          case {'provider': final String provider, 'id': final String id}) {
        return (provider: provider, id: id);
      }
    } on FormatException {
      // A stale voice preference must not reset the rest of the settings.
    }
    return null;
  }

  static Future<void> setServerVoice(
      String serverUrl, String provider, String id) async {
    if (serverUrl.isEmpty || provider.isEmpty) return;
    final prefs = await SharedPreferences.getInstance();
    final key = _voiceKey(serverUrl);
    if (id.isEmpty) {
      await prefs.remove(key);
    } else {
      await prefs.setString(key, jsonEncode({'provider': provider, 'id': id}));
    }
  }

  static Future<AudioBookPreferences> load({String serverUrl = ''}) async {
    try {
      final prefs = await SharedPreferences.getInstance();
      return AudioBookPreferences(
        enginePreference:
            AudioBookEnginePreference.parse(prefs.getString(_engineKey)),
        aiScript: prefs.getBool(_aiScriptKey) ?? false,
        multiVoice: prefs.getBool(_multiVoiceKey) ?? true,
        serverVoice: _readVoice(prefs, serverUrl),
      );
    } catch (_) {
      return const AudioBookPreferences();
    }
  }

  static Future<void> setEnginePreference(
      AudioBookEnginePreference value) async {
    final prefs = await SharedPreferences.getInstance();
    if (value == AudioBookEnginePreference.auto) {
      await prefs.remove(_engineKey);
    } else {
      await prefs.setString(_engineKey, value.name);
    }
  }

  static Future<void> setAiScript(bool value) async {
    final prefs = await SharedPreferences.getInstance();
    await prefs.setBool(_aiScriptKey, value);
  }

  static Future<void> setMultiVoice(bool value) async {
    final prefs = await SharedPreferences.getInstance();
    await prefs.setBool(_multiVoiceKey, value);
  }

  /// 「下载离线真人语音包」提示只出现一次（30 天内不再出现）。
  static Future<bool> takeVoicePackHint() async {
    try {
      final prefs = await SharedPreferences.getInstance();
      final last = prefs.getInt(_voicePackHintKey);
      final now = DateTime.now().millisecondsSinceEpoch;
      if (last != null &&
          now - last < const Duration(days: 30).inMilliseconds) {
        return false;
      }
      await prefs.setInt(_voicePackHintKey, now);
      return true;
    } catch (_) {
      return false;
    }
  }
}

/// 断点续听：`audiobook_resume_v1::<server>[::<userId>]::<comicId>`
/// → `{chapterIndex, segmentIndex, contentHash, textHint, updatedAt}`。
class AudioBookResumeStore {
  const AudioBookResumeStore();

  static String normalizeServer(String serverUrl) =>
      serverUrl.trim().replaceFirst(RegExp(r'/+$'), '');

  static String key(String serverUrl, String comicId, {String userId = ''}) =>
      userId.isEmpty
          ? 'audiobook_resume_v1::${normalizeServer(serverUrl)}::$comicId'
          : 'audiobook_resume_v1::${normalizeServer(serverUrl)}::$userId::$comicId';

  Future<AudioBookResumePoint?> load(String serverUrl, String comicId,
      {String userId = ''}) async {
    try {
      final prefs = await SharedPreferences.getInstance();
      final raw = prefs.getString(key(serverUrl, comicId, userId: userId));
      if (raw == null || raw.isEmpty) return null;
      final decoded = jsonDecode(raw);
      if (decoded is! Map) return null;
      return AudioBookResumePoint.fromJson(
        decoded.map((key, value) => MapEntry(key.toString(), value)),
      );
    } catch (_) {
      return null;
    }
  }

  Future<void> save(
      String serverUrl, String comicId, AudioBookResumePoint point,
      {String userId = ''}) async {
    try {
      final prefs = await SharedPreferences.getInstance();
      await prefs.setString(
          key(serverUrl, comicId, userId: userId), jsonEncode(point.toJson()));
    } catch (_) {
      // 断点写入失败不影响收听。
    }
  }

  Future<void> clear(String serverUrl, String comicId,
      {String userId = ''}) async {
    try {
      final prefs = await SharedPreferences.getInstance();
      await prefs.remove(key(serverUrl, comicId, userId: userId));
    } catch (_) {}
  }
}
