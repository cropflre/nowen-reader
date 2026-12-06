import 'dart:async';

import 'package:flutter/foundation.dart';
import 'package:just_audio/just_audio.dart';

import '../../../utils/tts_service.dart';
import '../engine/audiobook_engine.dart';

/// 本平台能否使用统一播放器（just_audio）。不能时只有系统 TTS 直接朗读可用。
bool get audioBookPlayerSupported =>
    !kIsWeb &&
    (defaultTargetPlatform == TargetPlatform.android ||
        defaultTargetPlatform == TargetPlatform.iOS ||
        defaultTargetPlatform == TargetPlatform.macOS);

/// 统一的分段播放输出：所有引擎产出的文件/URL 都由同一个播放器播放，
/// 系统 TTS 无法导出时退回直接朗读。
abstract class AudioBookOutput {
  /// 播放到结束返回 true；被 [stop] 或新的 [play] 打断返回 false。
  Future<bool> play(SegmentAudio audio, {required double speed, String? voice});

  /// 当前音频能否原地暂停/继续（文件、URL 可以；直接朗读不行）。
  bool get canPauseInPlace;

  /// 当前是直接朗读：语速、音色变化需要重读本句。
  bool get speaking;

  Future<void> pause();
  Future<void> resume();
  Future<void> stop({bool release = false});
  Future<void> setSpeed(double speed);
  Future<void> setVolume(double volume);
  Future<void> dispose();
}

/// 只会直接朗读的输出（无统一播放器的平台、测试）。
class SpeakOnlyOutput implements AudioBookOutput {
  SpeakOnlyOutput(this._tts);

  final TtsService _tts;

  @override
  bool get canPauseInPlace => false;

  @override
  bool get speaking => true;

  @override
  Future<bool> play(SegmentAudio audio,
      {required double speed, String? voice}) {
    if (audio is! SpeakSegmentAudio) {
      throw UnsupportedError('This output can only speak text');
    }
    return _tts.speak(audio.text,
        rate: speed, language: audio.language, voice: voice);
  }

  @override
  Future<void> pause() => _tts.stop().catchError((Object _) {});

  @override
  Future<void> resume() async {}

  @override
  Future<void> stop({bool release = false}) =>
      _tts.stop().catchError((Object _) {});

  @override
  Future<void> setSpeed(double speed) async {}

  @override
  Future<void> setVolume(double volume) async {}

  @override
  Future<void> dispose() async {}
}

/// just_audio 播放器：变速不变调（Android ExoPlayer / iOS AVPlayer 均保持音高），
/// 音频会话与焦点由 audio_session 管理，中断由 [AudiobookPlayerService] 统一处理。
class JustAudioOutput implements AudioBookOutput {
  JustAudioOutput({required TtsService tts, AudioPlayer Function()? factory})
      : _tts = tts,
        _factory = factory;

  final TtsService _tts;
  final AudioPlayer Function()? _factory;

  AudioPlayer? _player;
  StreamSubscription<PlayerState>? _states;
  StreamSubscription<PlaybackEvent>? _events;
  Completer<bool>? _current;
  int _token = 0;
  int _activeToken = -1;
  bool _speaking = false;
  bool _holding = false;

  AudioPlayer get _audio => _player ??= _create();

  AudioPlayer _create() {
    final player = _factory?.call() ??
        AudioPlayer(
          // 中断（来电、导航）由 AudiobookPlayerService 统一处理并同步到界面。
          handleInterruptions: false,
          handleAudioSessionActivation: true,
        );
    _states = player.playerStateStream.listen((state) {
      if (state.processingState == ProcessingState.completed &&
          _activeToken == _token) {
        _finish(true);
      }
    });
    _events = player.playbackEventStream.listen(
      (_) {},
      onError: (Object error, StackTrace stack) {
        final current = _current;
        if (current != null && !current.isCompleted) {
          current.completeError(error, stack);
        }
      },
    );
    return player;
  }

  void _finish(bool completed) {
    final current = _current;
    _current = null;
    if (current != null && !current.isCompleted) current.complete(completed);
  }

  @override
  bool get canPauseInPlace =>
      !_speaking && _current != null && !_current!.isCompleted;

  @override
  bool get speaking => _speaking;

  @override
  Future<bool> play(SegmentAudio audio,
      {required double speed, String? voice}) async {
    final token = ++_token;
    _finish(false);
    _holding = false;
    if (audio is SpeakSegmentAudio) {
      if (_player?.playing ?? false) await _player!.pause();
      _speaking = true;
      try {
        return await _tts.speak(audio.text,
            rate: speed, language: audio.language, voice: voice);
      } finally {
        if (token == _token) _speaking = false;
      }
    }
    _speaking = false;
    final source = switch (audio) {
      FileSegmentAudio(:final path) => AudioSource.file(path),
      UrlSegmentAudio(:final uri, :final headers) =>
        AudioSource.uri(uri, headers: headers),
      SpeakSegmentAudio() => throw StateError('unreachable'),
    };
    final completer = _current = Completer<bool>();
    final player = _audio;
    try {
      await player.setAudioSource(source);
    } on PlayerInterruptedException {
      return false;
    }
    if (token != _token) return false;
    _activeToken = token;
    if (player.speed != speed) await player.setSpeed(speed);
    if (token != _token) return false;
    if (!_holding) unawaited(player.play().catchError((Object _) {}));
    return completer.future;
  }

  @override
  Future<void> pause() async {
    if (_speaking) {
      await _tts.stop().catchError((Object _) {});
      return;
    }
    _holding = true;
    await _player?.pause();
  }

  @override
  Future<void> resume() async {
    _holding = false;
    final player = _player;
    if (player == null || _current == null) return;
    unawaited(player.play().catchError((Object _) {}));
  }

  @override
  Future<void> stop({bool release = false}) async {
    _token++;
    _activeToken = -1;
    _finish(false);
    if (_speaking) {
      _speaking = false;
      await _tts.stop().catchError((Object _) {});
    }
    final player = _player;
    if (player == null) return;
    try {
      if (release) {
        await player.stop();
      } else {
        await player.pause();
      }
    } catch (error) {
      debugPrint('[Audiobook] stop failed: $error');
    }
  }

  @override
  Future<void> setSpeed(double speed) async {
    final player = _player;
    if (player != null && player.speed != speed) await player.setSpeed(speed);
  }

  @override
  Future<void> setVolume(double volume) async {
    await _player?.setVolume(volume);
  }

  @override
  Future<void> dispose() async {
    _token++;
    _finish(false);
    await _states?.cancel();
    await _events?.cancel();
    final player = _player;
    _player = null;
    await player?.dispose();
  }
}
