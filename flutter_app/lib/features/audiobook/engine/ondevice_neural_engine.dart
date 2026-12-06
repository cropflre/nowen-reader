import 'dart:async';
import 'dart:io';

import 'package:flutter/foundation.dart';
import 'package:path_provider/path_provider.dart';

import '../audiobook_models.dart';
import '../ondevice/ondevice_tts_worker.dart';
import '../ondevice/voice_pack_manager.dart';
import 'audiobook_engine.dart';
import 'system_tts_engine.dart';

/// 端侧神经语音（sherpa-onnx）：只有章节文本、没有网络也能用。
/// 推理在后台 Isolate 中逐句进行，控制器会提前准备当前句之后的 2~3 句。
class OnDeviceNeuralEngine extends AudioBookEngine {
  OnDeviceNeuralEngine({
    VoicePackManager? manager,
    this.multiVoice = true,
    Future<Directory> Function()? outputRoot,
  })  : _manager = manager ?? VoicePackManager.instance,
        _outputRoot = outputRoot ?? _defaultOutputRoot;

  final VoicePackManager _manager;
  final bool multiVoice;
  final Future<Directory> Function() _outputRoot;

  InstalledVoicePack? _pack;
  OnDeviceTtsWorker? _worker;
  Future<OnDeviceTtsWorker>? _acquiring;
  final Set<AudioBookCancelToken> _pending = {};
  int _sequence = 0;

  static Future<Directory> _defaultOutputRoot() async {
    final base = await getTemporaryDirectory();
    return Directory('${base.path}/audiobook_ondevice');
  }

  @override
  AudioBookEngineKind get kind => AudioBookEngineKind.onDeviceNeural;

  Future<OnDeviceTtsWorker> _ensureWorker() async {
    await _manager.ensureLoaded();
    final pack = _manager.activePack;
    if (pack == null) {
      throw const AudioBookEngineException('unavailable',
          message: 'no voice pack');
    }
    final worker = _worker;
    if (worker != null &&
        _pack?.spec.id == pack.spec.id &&
        worker.isRunning) {
      return worker;
    }
    final acquiring = _acquiring;
    if (acquiring != null) return acquiring;
    final future = _acquiring = () async {
      if (_worker != null) {
        _manager.releaseWorker();
        _worker = null;
      }
      try {
        final acquired = await _manager.acquireWorker(pack);
        _pack = pack;
        _worker = acquired;
        return acquired;
      } on OnDeviceTtsException catch (error) {
        // 模型无法加载：交给下一个兜底引擎。
        throw AudioBookEngineException('engine_unavailable',
            message: error.message);
      }
    }();
    try {
      return await future;
    } finally {
      _acquiring = null;
    }
  }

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
    // 载入剧本时就开始加载模型，第一句不必再等。
    await _ensureWorker();
    final pack = _pack;
    if (pack != null && !_supportsLanguage(pack, script.language)) {
      throw AudioBookEngineException('unavailable',
          message: 'language ${script.language} not supported by ${pack.spec.id}');
    }
    return script;
  }

  static bool _supportsLanguage(InstalledVoicePack pack, String language) {
    final languages = pack.spec.languages;
    if (languages.isEmpty) return true;
    final code = language.split('-').first.toLowerCase();
    return languages.contains(code);
  }

  @override
  Future<SegmentAudio> prepareSegment(
    AudioBookChapterScript script,
    int index, {
    required AudioBookCancelToken cancel,
  }) async {
    final worker = await _ensureWorker();
    cancel.throwIfCancelled();
    final pack = _pack!;
    final segment = script.segments[index];
    final speaker = multiVoice
        ? pack.spec.speakers.speakerFor(segment,
            narratorOverride: _manager.narratorSpeaker(pack.spec.id))
        : (_manager.narratorSpeaker(pack.spec.id) ??
            pack.spec.speakers.narrator.first);
    final root = await _outputRoot();
    final path =
        '${root.path}/${DateTime.now().microsecondsSinceEpoch}_${++_sequence}.wav';
    _pending.add(cancel);
    try {
      final result = await worker.synthesize(
        text: segment.text,
        speaker: speaker,
        outputPath: path,
        isCancelled: () => cancel.isCancelled,
      );
      if (cancel.isCancelled) {
        unawaited(_delete(result.path));
        throw const AudioBookCancelledException();
      }
      return FileSegmentAudio(result.path, temporary: true);
    } on OnDeviceTtsException catch (error) {
      if (error.cancelled || cancel.isCancelled) {
        throw const AudioBookCancelledException();
      }
      throw AudioBookEngineException(
        error.fatal ? 'engine_unavailable' : 'failed',
        message: error.message,
      );
    } finally {
      _pending.remove(cancel);
    }
  }

  static Future<void> _delete(String path) async {
    try {
      await File(path).delete();
    } catch (_) {}
  }

  @override
  Future<void> cancelPending() async {
    for (final token in _pending.toList()) {
      token.cancel();
    }
    _worker?.cancelQueued();
  }

  @override
  Future<void> dispose() async {
    await cancelPending();
    if (_worker != null) {
      _worker = null;
      _manager.releaseWorker();
    }
    // 清理上次异常退出遗留的临时音频。
    try {
      final root = await _outputRoot();
      if (await root.exists()) {
        final cutoff = DateTime.now().subtract(const Duration(minutes: 10));
        await for (final entity in root.list()) {
          if (entity is File && (await entity.lastModified()).isBefore(cutoff)) {
            await entity.delete();
          }
        }
      }
    } catch (error) {
      debugPrint('[Audiobook] on-device cleanup failed: $error');
    }
  }
}
