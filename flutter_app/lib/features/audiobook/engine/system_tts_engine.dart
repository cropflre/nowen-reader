import 'dart:async';
import 'dart:io';

import 'package:flutter/services.dart';

import '../../../utils/tts_service.dart';
import '../audiobook_models.dart';
import '../audiobook_text.dart';
import 'audiobook_engine.dart';

/// 本地规则剧本：离线、端侧与系统引擎共用。
AudioBookChapterScript buildLocalAudioBookScript(AudioBookChapterRef chapter) {
  final normalized = normalizeAudioBookText(chapter.text);
  return AudioBookChapterScript(
    comicId: chapter.comicId,
    chapterIndex: chapter.chapterIndex,
    title: chapter.title,
    contentHash: audioBookContentHash(normalized),
    source: 'local',
    language: novelSpeechLanguage(normalized),
    segments: buildRuleAudioBookSegments(normalized),
  );
}

/// 系统 TTS（兜底）：Android 上先导出为音频文件，进入统一播放器（锁屏、变速不变调）；
/// 无法导出的平台（Web）直接朗读。
class SystemTtsEngine extends AudioBookEngine {
  SystemTtsEngine(this._tts, {this.exportToFile = true, this.voice});

  final TtsService _tts;

  /// 为假时只产出 [SpeakSegmentAudio]（旧版行为）。
  final bool exportToFile;

  /// 用户选择的系统音色（null 为自动）。
  String? Function()? voice;

  bool _exportBroken = false;
  final Set<String> _exported = {};

  @override
  AudioBookEngineKind get kind => AudioBookEngineKind.system;

  bool get _canExport =>
      exportToFile && !_exportBroken && _tts.supportsFileExport;

  @override
  Future<AudioBookChapterScript> loadScript(AudioBookChapterRef chapter) async {
    if (!chapter.hasText) {
      throw const AudioBookEngineException('unavailable', message: 'no text');
    }
    final script = buildLocalAudioBookScript(chapter);
    if (script.isEmpty) {
      throw const AudioBookEngineException('unavailable',
          message: 'nothing to read', recoverable: false);
    }
    return script;
  }

  @override
  Future<SegmentAudio> prepareSegment(
    AudioBookChapterScript script,
    int index, {
    required AudioBookCancelToken cancel,
  }) async {
    final text = script.segments[index].text;
    if (!_canExport) {
      return SpeakSegmentAudio(text, language: script.language);
    }
    try {
      final path = await _tts.synthesizeToFile(text,
          language: script.language, voice: voice?.call());
      if (path == null) {
        if (cancel.isCancelled) throw const AudioBookCancelledException();
        // 引擎中断了导出：改为直接朗读，不影响收听。
        return SpeakSegmentAudio(text, language: script.language);
      }
      if (cancel.isCancelled) {
        unawaited(_delete(path));
        throw const AudioBookCancelledException();
      }
      _exported.add(path);
      return FileSegmentAudio(path, temporary: true);
    } on PlatformException catch (error) {
      switch (error.code) {
        case 'voice_unavailable':
        case 'engine_unavailable':
          throw AudioBookEngineException(error.code, recoverable: false);
        case 'invalid_text':
          // 超长或空白文本：直接朗读路径会给出同样的错误码。
          return SpeakSegmentAudio(text, language: script.language);
      }
      _exportBroken = true;
      return SpeakSegmentAudio(text, language: script.language);
    } on MissingPluginException {
      _exportBroken = true;
      return SpeakSegmentAudio(text, language: script.language);
    }
  }

  Future<void> _delete(String path) async {
    _exported.remove(path);
    try {
      await File(path).delete();
    } catch (_) {}
  }

  @override
  Future<void> cancelPending() async {
    if (!_canExport) return;
    try {
      await _tts.cancelExports();
    } catch (_) {}
  }

  @override
  Future<void> dispose() async {
    await cancelPending();
    for (final path in _exported.toList()) {
      await _delete(path);
    }
  }
}
