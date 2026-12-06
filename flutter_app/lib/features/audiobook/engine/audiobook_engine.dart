import 'dart:async';

import '../audiobook_models.dart';

// ============================================================
// 听书引擎契约与路由选择（纯函数，便于测试）
// 固定优先级：离线音频包 > 在线服务端神经语音 > 端侧神经语音 > 系统 TTS
// ============================================================

enum AudioBookEngineKind { offlinePack, serverNeural, onDeviceNeural, system }

enum AudioBookEnginePreference {
  auto,
  offlinePack,
  serverNeural,
  onDeviceNeural,
  system;

  AudioBookEngineKind? get kind => switch (this) {
        AudioBookEnginePreference.auto => null,
        AudioBookEnginePreference.offlinePack => AudioBookEngineKind.offlinePack,
        AudioBookEnginePreference.serverNeural =>
          AudioBookEngineKind.serverNeural,
        AudioBookEnginePreference.onDeviceNeural =>
          AudioBookEngineKind.onDeviceNeural,
        AudioBookEnginePreference.system => AudioBookEngineKind.system,
      };

  static AudioBookEnginePreference parse(String? value) =>
      AudioBookEnginePreference.values
          .where((item) => item.name == value)
          .firstOrNull ??
      AudioBookEnginePreference.auto;
}

const audioBookEnginePriority = <AudioBookEngineKind>[
  AudioBookEngineKind.offlinePack,
  AudioBookEngineKind.serverNeural,
  AudioBookEngineKind.onDeviceNeural,
  AudioBookEngineKind.system,
];

class AudioBookEngineCapabilities {
  const AudioBookEngineCapabilities({
    this.hasOfflineAudioPack = false,
    this.isOnline = false,
    this.serverTtsUsable = false,
    this.onDeviceModelReady = false,
    this.chapterTextAvailable = false,
    this.systemTtsSupported = false,
    this.onDeviceSupported = true,
  });

  /// 本章离线音频包完整。
  final bool hasOfflineAudioPack;
  final bool isOnline;

  /// /api/tts/status 的 canUse。
  final bool serverTtsUsable;

  /// 语音包已安装并校验通过。
  final bool onDeviceModelReady;

  /// 内存中或离线缓存中有本章文本。
  final bool chapterTextAvailable;
  final bool systemTtsSupported;

  /// 本平台能否运行端侧模型（决定是否提示下载语音包）。
  final bool onDeviceSupported;

  @override
  String toString() =>
      'caps(pack=$hasOfflineAudioPack online=$isOnline server=$serverTtsUsable '
      'onDevice=$onDeviceModelReady text=$chapterTextAvailable system=$systemTtsSupported)';
}

class AudioBookRouteDecision {
  const AudioBookRouteDecision({
    required this.engine,
    required this.fallbacks,
    required this.preferenceHonored,
    required this.suggestVoicePackDownload,
  });

  /// null 表示没有可用引擎。
  final AudioBookEngineKind? engine;

  /// 播放中途失败时按序切换。
  final List<AudioBookEngineKind> fallbacks;
  final bool preferenceHonored;

  /// 兜底到系统 TTS 且未装语音包时，温和提示下载离线语音包。
  final bool suggestVoicePackDownload;
}

bool isAudioBookEngineAvailable(
  AudioBookEngineKind kind,
  AudioBookEngineCapabilities caps,
) =>
    switch (kind) {
      AudioBookEngineKind.offlinePack => caps.hasOfflineAudioPack,
      AudioBookEngineKind.serverNeural =>
        caps.isOnline && caps.serverTtsUsable,
      AudioBookEngineKind.onDeviceNeural =>
        caps.onDeviceModelReady && caps.chapterTextAvailable,
      AudioBookEngineKind.system =>
        caps.systemTtsSupported && caps.chapterTextAvailable,
    };

/// 选择引擎：锁定偏好时偏好可用就用它，否则按固定优先级降级（preferenceHonored = false）。
AudioBookRouteDecision selectAudioBookEngine(
  AudioBookEngineCapabilities caps, {
  AudioBookEnginePreference preference = AudioBookEnginePreference.auto,
}) {
  final available = [
    for (final kind in audioBookEnginePriority)
      if (isAudioBookEngineAvailable(kind, caps)) kind,
  ];
  final preferred = preference.kind;
  final honored = preferred == null || available.contains(preferred);
  final engine = preferred != null && available.contains(preferred)
      ? preferred
      : available.firstOrNull;
  return AudioBookRouteDecision(
    engine: engine,
    fallbacks: [
      for (final kind in available)
        if (kind != engine) kind,
    ],
    preferenceHonored: honored,
    suggestVoicePackDownload: engine == AudioBookEngineKind.system &&
        caps.onDeviceSupported &&
        !caps.onDeviceModelReady &&
        preference != AudioBookEnginePreference.system,
  );
}

// ============================================================
// 引擎接口
// ============================================================

/// 每个引擎为一个分段产出「文件路径 / URL / 直接朗读」三者之一，交给统一播放器。
sealed class SegmentAudio {
  const SegmentAudio();
}

final class FileSegmentAudio extends SegmentAudio {
  const FileSegmentAudio(this.path, {this.temporary = false});

  final String path;

  /// 临时文件（系统 TTS 导出、端侧合成），播放结束后删除。
  final bool temporary;
}

final class UrlSegmentAudio extends SegmentAudio {
  const UrlSegmentAudio(this.uri, {this.headers = const {}, this.cacheFile});

  final Uri uri;
  final Map<String, String> headers;
  final String? cacheFile;
}

/// 系统 TTS 无法导出文件时直接朗读（不经统一播放器）。
final class SpeakSegmentAudio extends SegmentAudio {
  const SpeakSegmentAudio(this.text, {required this.language});

  final String text;
  final String language;
}

class AudioBookCancelledException implements Exception {
  const AudioBookCancelledException();

  @override
  String toString() => 'AudioBookCancelledException';
}

/// 引擎错误。[recoverable] 为真时控制器会切换到下一个兜底引擎继续播放。
class AudioBookEngineException implements Exception {
  const AudioBookEngineException(
    this.code, {
    this.message = '',
    this.recoverable = true,
  });

  /// offline | unavailable | manifest_stale | forbidden | failed | voice_unavailable | engine_unavailable
  final String code;
  final String message;
  final bool recoverable;

  @override
  String toString() =>
      'AudioBookEngineException($code${message.isEmpty ? '' : ': $message'})';
}

class AudioBookCancelToken {
  bool _cancelled = false;
  final _completer = Completer<void>();

  bool get isCancelled => _cancelled;
  Future<void> get whenCancelled => _completer.future;

  void cancel() {
    if (_cancelled) return;
    _cancelled = true;
    _completer.complete();
  }

  void throwIfCancelled() {
    if (_cancelled) throw const AudioBookCancelledException();
  }
}

abstract class AudioBookEngine {
  AudioBookEngineKind get kind;

  /// 载入章节剧本（分段、停顿、角色）。
  Future<AudioBookChapterScript> loadScript(AudioBookChapterRef chapter);

  /// 准备一个分段的音频。[script] 可能来自其他引擎（中途降级时复用同一剧本）。
  Future<SegmentAudio> prepareSegment(
    AudioBookChapterScript script,
    int index, {
    required AudioBookCancelToken cancel,
  });

  /// 放弃尚未完成的准备工作（切句、停止时调用）。
  Future<void> cancelPending() async {}

  Future<void> dispose() async {}
}
