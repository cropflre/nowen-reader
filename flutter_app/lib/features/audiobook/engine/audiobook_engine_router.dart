import 'package:flutter/foundation.dart';

import '../audiobook_models.dart';
import 'audiobook_engine.dart';

typedef AudioBookCapabilityProbe = Future<AudioBookEngineCapabilities> Function(
    AudioBookChapterRef chapter);

class AudioBookRoute {
  const AudioBookRoute({required this.decision, required this.capabilities});

  final AudioBookRouteDecision decision;
  final AudioBookEngineCapabilities capabilities;

  /// 首选引擎在前，兜底引擎按序在后。
  List<AudioBookEngineKind> get chain => [
        if (decision.engine != null) decision.engine!,
        ...decision.fallbacks,
      ];
}

/// 听书引擎路由器：探测本章各引擎的可用性，按「离线包 > 在线 > 端侧 > 系统」选择。
class AudioBookEngineRouter {
  AudioBookEngineRouter({
    required Map<AudioBookEngineKind, AudioBookEngine> engines,
    required this.probe,
  }) : _engines = Map.unmodifiable(engines);

  final Map<AudioBookEngineKind, AudioBookEngine> _engines;
  final AudioBookCapabilityProbe probe;

  AudioBookEngine? engineFor(AudioBookEngineKind kind) => _engines[kind];

  Future<AudioBookRoute> route(
    AudioBookChapterRef chapter, {
    AudioBookEnginePreference preference = AudioBookEnginePreference.auto,
  }) async {
    AudioBookEngineCapabilities capabilities;
    try {
      capabilities = await probe(chapter);
    } catch (error) {
      debugPrint('[Audiobook] capability probe failed: $error');
      capabilities = AudioBookEngineCapabilities(
        chapterTextAvailable: chapter.hasText,
        systemTtsSupported: true,
      );
    }
    return AudioBookRoute(
      decision: selectAudioBookEngine(capabilities, preference: preference),
      capabilities: capabilities,
    );
  }

  Future<void> dispose() async {
    for (final engine in _engines.values) {
      await engine.dispose();
    }
  }
}
