import 'dart:async';
import 'dart:io';
import 'dart:math' as math;

import 'package:flutter/foundation.dart';

import '../../utils/tts_service.dart';
import '../audiobook/audiobook_models.dart';
import '../audiobook/engine/audiobook_engine.dart';
import '../audiobook/engine/audiobook_engine_router.dart';
import '../audiobook/engine/system_tts_engine.dart';
import '../audiobook/player/audiobook_audio_handler.dart';
import '../audiobook/player/audiobook_output.dart';
import '../audiobook/player/sleep_timer.dart';

export '../audiobook/player/sleep_timer.dart'
    show AudioBookSleepMode, AudioBookSleepTimer;
export '../audiobook/audiobook_text.dart'
    show
        NovelSpeechPiece,
        hasSpeakableText,
        novelSpeechLanguage,
        splitNovelSpeech,
        splitNovelSpeechPieces;

/// 可选倍速：0.75–2.5x，由播放器变速不变调。
const audioBookPlaybackRates = <double>[0.75, 1.0, 1.25, 1.5, 1.75, 2.0, 2.5];

double clampAudioBookRate(double rate) =>
    rate.isFinite ? rate.clamp(0.75, 2.5).toDouble() : 1.0;

typedef AudioBookRouteCallback = void Function(AudioBookRoute route);
typedef AudioBookFallbackCallback = void Function(
    AudioBookEngineKind from, AudioBookEngineKind to, Object error);

/// 听书播放控制器：按引擎路由载入章节剧本，预取当前句之后的若干句，
/// 交给统一播放器逐句播放；中途某引擎失败时按兜底顺序切换，不中断收听。
class NovelListeningController extends ChangeNotifier
    implements AudioBookRemoteTarget {
  NovelListeningController({
    required TtsService tts,
    required this.onChapterFinished,
    required this.onSegmentChanged,
    required this.onError,
    AudioBookOutput? output,
    AudioBookEngineRouter? router,
    this.onRoute,
    this.onEngineFallback,
    this.prefetchWindow = 3,
  })  : _output = output ?? SpeakOnlyOutput(tts),
        _router = router {
    _systemEngine = SystemTtsEngine(tts, exportToFile: output != null)
      ..voice = () => _voice;
    sleepTimer = AudioBookSleepTimer(
      onExpired: pause,
      onChanged: _notify,
    );
  }

  final VoidCallback onChapterFinished;
  final ValueChanged<int> onSegmentChanged;
  final ValueChanged<Object> onError;
  final AudioBookRouteCallback? onRoute;
  final AudioBookFallbackCallback? onEngineFallback;

  /// 当前句之后预先准备的句数（2~3 句即可做到句间无缝）。
  final int prefetchWindow;

  final AudioBookOutput _output;
  AudioBookEngineRouter? _router;
  late final SystemTtsEngine _systemEngine;
  late final AudioBookSleepTimer sleepTimer;

  AudioBookChapterScript? _script;
  AudioBookChapterRef? _chapter;
  AudioBookRoute? _route;
  List<AudioBookEngine> _chain = const [];
  int _generation = 0;
  int _startToken = 0;
  int _segment = 0;
  bool _loading = false;
  bool _waitingForChapter = false;
  bool _paused = false;
  bool _heldInPlace = false;
  bool _pausedAtChapterEnd = false;
  bool _disposed = false;
  double _rate = 1;
  String? _voice;

  final Map<int, Future<SegmentAudio>> _window = {};
  final Map<int, AudioBookCancelToken> _tokens = {};
  final Map<int, SegmentAudio> _ready = {};

  bool get isActive => _script != null || _loading;
  bool get isLoading => _loading;
  bool get isPaused => _paused;
  bool get isWaitingForChapter => _waitingForChapter;
  bool get isPlaying =>
      isActive && !_paused && !_waitingForChapter && !_loading;
  int get segment => _segment;
  int get segmentCount => _script?.length ?? 0;
  AudioBookChapterScript? get script => _script;
  AudioBookChapterRef? get chapter => _chapter;
  AudioBookRoute? get route => _route;
  double get rate => _rate;
  String? get voice => _voice;
  String get language => _script?.language ?? 'zh-CN';
  AudioBookEngineKind? get engineKind => _chain.firstOrNull?.kind;
  AudioBookEngineRouter? get router => _router;

  /// 更换引擎路由（例如听书偏好变化后）。会打断当前播放，旧路由随即释放。
  void replaceRouter(AudioBookEngineRouter? router) {
    final old = _router;
    if (identical(old, router)) return;
    _interrupt(clearWindow: true);
    _chain = const [];
    _router = router;
    if (old != null) unawaited(old.dispose());
  }

  AudioBookSegment? get currentSegment {
    final script = _script;
    if (script == null || _segment >= script.length) return null;
    return script.segments[_segment];
  }

  String get currentText => currentSegment?.text ?? '';

  /// 当前位置的断点（用于持久化）。
  AudioBookResumePoint? get resumePoint {
    final script = _script;
    final chapter = _chapter;
    final segment = currentSegment;
    if (script == null || chapter == null || segment == null) return null;
    return AudioBookResumePoint(
      chapterIndex: chapter.chapterIndex,
      segmentIndex: _segment,
      contentHash: script.contentHash,
      textHint: AudioBookResumePoint.hintFor(segment),
      updatedAt: DateTime.now(),
    );
  }

  /// 旧接口：直接朗读一组文本（系统 TTS）。
  void startChapter(List<String> segments,
      {required String language, int resumeAt = 0}) {
    if (segments.isEmpty) return;
    _startToken++;
    _chapter = null;
    _route = null;
    _begin(
      AudioBookChapterScript(
        comicId: '',
        chapterIndex: -1,
        language: language,
        segments: [
          for (var i = 0; i < segments.length; i++)
            AudioBookSegment(index: i, text: segments[i]),
        ],
      ),
      [_systemEngine],
      resumeAt,
    );
  }

  /// 通过引擎路由开始听一章：离线包 > 在线 > 端侧 > 系统，失败时依次降级。
  ///
  /// [startAt] 在剧本载入后给出起始分段（例如「从这里听」），优先于 [resume]。
  Future<bool> startAudiobookChapter(
    AudioBookChapterRef chapter, {
    AudioBookResumePoint? resume,
    AudioBookEnginePreference preference = AudioBookEnginePreference.auto,
    int? Function(AudioBookChapterScript script)? startAt,
  }) async {
    final token = ++_startToken;
    _interrupt(clearWindow: true);
    _script = null;
    _chapter = chapter;
    _loading = true;
    _paused = _waitingForChapter = _pausedAtChapterEnd = false;
    _notify();

    final router = _router;
    final route = router == null
        ? null
        : await router.route(chapter, preference: preference);
    if (token != _startToken || _disposed) return false;
    _route = route;
    if (route != null) onRoute?.call(route);
    var candidates = <AudioBookEngine>[
      for (final kind in route?.chain ?? const [AudioBookEngineKind.system])
        if (_engineFor(kind) case final engine?) engine,
    ];

    Object? lastError;
    while (candidates.isNotEmpty) {
      try {
        final script = await candidates.first.loadScript(chapter);
        if (token != _startToken || _disposed) return false;
        if (script.isEmpty) {
          throw const AudioBookEngineException('unavailable',
              message: 'empty script');
        }
        _begin(script, candidates,
            startAt?.call(script) ?? resume?.resolveIn(script) ?? 0);
        return true;
      } catch (error) {
        if (token != _startToken || _disposed) return false;
        debugPrint(
            '[Audiobook] ${candidates.first.kind.name} cannot load script: $error');
        lastError = error;
        if (error is AudioBookEngineException && !error.recoverable) break;
        candidates = candidates.sublist(1);
      }
    }
    _loading = false;
    _notify();
    onError(lastError ??
        const AudioBookEngineException('unavailable', recoverable: false));
    return false;
  }

  AudioBookEngine? _engineFor(AudioBookEngineKind kind) =>
      kind == AudioBookEngineKind.system
          ? _systemEngine
          : _router?.engineFor(kind);

  void _begin(AudioBookChapterScript script, List<AudioBookEngine> chain,
      int resumeAt) {
    _interrupt(clearWindow: true);
    _script = script;
    _chain = chain;
    _loading = false;
    _paused = _waitingForChapter = _pausedAtChapterEnd = false;
    _segment = resumeAt.clamp(0, script.length - 1);
    onSegmentChanged(_segment);
    _notify();
    _play();
  }

  void togglePause() {
    if (!isActive || _waitingForChapter || _loading) return;
    _paused ? resume() : pause();
  }

  void pause() {
    if (!isActive || _paused || _waitingForChapter || _loading) return;
    _paused = true;
    if (_output.canPauseInPlace) {
      // 文件/URL 音频原地暂停，继续时从句中接着播。
      _heldInPlace = true;
      unawaited(_output.pause());
    } else {
      _generation++;
      _heldInPlace = false;
      unawaited(_output.stop());
    }
    _notify();
  }

  void resume() {
    if (!isActive || !_paused || _loading) return;
    _paused = false;
    if (_pausedAtChapterEnd) {
      // 「本章结束」定时关闭后继续：进入下一章。
      _pausedAtChapterEnd = false;
      _waitingForChapter = true;
      _notify();
      onChapterFinished();
      return;
    }
    if (_heldInPlace) {
      _heldInPlace = false;
      unawaited(_output.setSpeed(_rate).then((_) => _output.resume()));
    } else {
      _play();
    }
    _notify();
  }

  void seek(int index) {
    final script = _script;
    if (script == null || _waitingForChapter || _loading) return;
    final next = index.clamp(0, script.length - 1);
    if (_segment == next) return;
    final far = next < _segment || next - _segment > prefetchWindow;
    _segment = next;
    _pausedAtChapterEnd = false;
    _interrupt(clearWindow: far);
    onSegmentChanged(_segment);
    _notify();
    if (!_paused) _play();
  }

  void setRate(double rate) {
    if (_rate == rate) return;
    _rate = rate;
    _notify();
    if (!isPlaying) return;
    if (_output.speaking) {
      // 直接朗读无法中途变速：从本句重读。
      _play();
    } else {
      unawaited(_output.setSpeed(rate));
    }
  }

  void setVoice(String? voice) {
    if (_voice == voice) return;
    _voice = voice;
    _notify();
    if (engineKind != AudioBookEngineKind.system || _script == null) return;
    // 已导出的句子是旧音色，丢弃后从本句重读。
    final playing = isPlaying;
    _interrupt(clearWindow: true);
    if (playing) _play();
  }

  void _play() {
    _heldInPlace = false;
    unawaited(_run(++_generation));
  }

  void _interrupt({bool clearWindow = false}) {
    _generation++;
    _heldInPlace = false;
    unawaited(_output.stop());
    if (clearWindow) _clearWindow();
  }

  Future<void> _run(int generation) async {
    var cancelledRetries = 0;
    while (generation == _generation && !_disposed) {
      final script = _script;
      if (script == null || _chain.isEmpty) return;
      final index = _segment;
      _fillWindow(index);
      final SegmentAudio audio;
      try {
        audio = await _window[index]!;
      } catch (error) {
        if (generation != _generation || _disposed) return;
        if (error is AudioBookCancelledException && cancelledRetries++ < 3) {
          _discard(index);
          continue;
        }
        if (await _recover(error, generation)) continue;
        return;
      }
      if (generation != _generation || _disposed) return;
      cancelledRetries = 0;

      final bool completed;
      try {
        completed = await _output.play(audio, speed: _rate, voice: _voice);
      } catch (error) {
        if (generation != _generation || _disposed) return;
        _discard(index);
        if (audio is SpeakSegmentAudio) {
          _fail(error);
          return;
        }
        if (await _recover(error, generation)) continue;
        return;
      }
      if (generation != _generation || _disposed) return;
      _discard(index);
      if (!completed) {
        // 被系统打断（如直接朗读时失去音频焦点）。
        _paused = true;
        _notify();
        return;
      }
      if (index >= script.length - 1) {
        _finishChapter();
        return;
      }
      _segment = index + 1;
      onSegmentChanged(_segment);
      _notify();
      final pause = script.segments[index].pauseAfterMs;
      if (pause > 0) {
        await Future<void>.delayed(
            Duration(milliseconds: (pause / _rate).round()));
      }
    }
  }

  void _finishChapter() {
    if (sleepTimer.mode == AudioBookSleepMode.endOfChapter) {
      _pausedAtChapterEnd = true;
      _paused = true;
      sleepTimer.cancel();
      _notify();
      return;
    }
    _waitingForChapter = true;
    _notify();
    onChapterFinished();
  }

  /// 处理引擎失败：清单过期就重拉；可恢复的错误切到下一个兜底引擎。
  Future<bool> _recover(Object error, int generation) async {
    final chapter = _chapter;
    final current = currentSegment;
    if (error is AudioBookEngineException &&
        error.code == 'manifest_stale' &&
        chapter != null &&
        _chain.isNotEmpty) {
      try {
        final fresh = await _chain.first.loadScript(chapter);
        if (generation != _generation || _disposed) return false;
        final hint = AudioBookResumePoint(
          chapterIndex: chapter.chapterIndex,
          segmentIndex: _segment,
          textHint: current == null ? '' : AudioBookResumePoint.hintFor(current),
        );
        _clearWindow();
        _script = fresh;
        _segment = hint.resolveIn(fresh);
        onSegmentChanged(_segment);
        _notify();
        return true;
      } catch (reloadError) {
        if (generation != _generation || _disposed) return false;
        debugPrint('[Audiobook] manifest reload failed: $reloadError');
      }
    }
    if (error is AudioBookEngineException && !error.recoverable) {
      _fail(error);
      return false;
    }
    if (_chain.length > 1) {
      final failed = _chain.first;
      _clearWindow();
      _chain = _chain.sublist(1);
      debugPrint(
          '[Audiobook] ${failed.kind.name} failed ($error), switching to ${_chain.first.kind.name}');
      onEngineFallback?.call(failed.kind, _chain.first.kind, error);
      _notify();
      return true;
    }
    _fail(error);
    return false;
  }

  void _fail(Object error) {
    _paused = true;
    _heldInPlace = false;
    _notify();
    onError(error);
  }

  void _fillWindow(int index) {
    final script = _script!;
    final engine = _chain.first;
    final last = math.min(script.length - 1, index + prefetchWindow);
    for (final key in _window.keys.toList()) {
      if (key < index || key > last) _discard(key);
    }
    for (var i = index; i <= last; i++) {
      if (_window.containsKey(i)) continue;
      final token = _tokens[i] = AudioBookCancelToken();
      final future = _prepare(engine, script, i, token);
      future.ignore();
      _window[i] = future;
    }
  }

  Future<SegmentAudio> _prepare(AudioBookEngine engine,
      AudioBookChapterScript script, int index, AudioBookCancelToken token) async {
    final audio = await engine.prepareSegment(script, index, cancel: token);
    if (token.isCancelled) {
      _deleteTemporary(audio);
      throw const AudioBookCancelledException();
    }
    _ready[index] = audio;
    return audio;
  }

  void _discard(int index) {
    _window.remove(index);
    _tokens.remove(index)?.cancel();
    final audio = _ready.remove(index);
    if (audio != null) _deleteTemporary(audio);
  }

  void _clearWindow() {
    for (final key in _window.keys.toList()) {
      _discard(key);
    }
    final engine = _chain.firstOrNull;
    if (engine != null) unawaited(engine.cancelPending());
  }

  static void _deleteTemporary(SegmentAudio audio) {
    if (audio is FileSegmentAudio && audio.temporary) {
      unawaited(File(audio.path).delete().then((_) {}, onError: (_) {}));
    }
  }

  void stop() {
    if (!isActive) return;
    _startToken++;
    _generation++;
    _heldInPlace = false;
    _clearWindow();
    unawaited(_output.stop(release: true));
    _script = null;
    _route = null;
    _loading = _paused = _waitingForChapter = _pausedAtChapterEnd = false;
    sleepTimer.cancel();
    _notify();
  }

  void _notify() {
    if (!_disposed) notifyListeners();
  }

  // ─── 锁屏 / 通知栏 / 耳机线控 ───

  @override
  bool get remoteIsPlaying => isPlaying;

  @override
  Future<void> remotePlay() async {
    if (_paused) resume();
  }

  @override
  Future<void> remotePause() async => pause();

  @override
  Future<void> remoteStop() async => stop();

  @override
  Future<void> remoteNext() async {
    final script = _script;
    if (script == null || _loading || _waitingForChapter) return;
    if (_segment < script.length - 1) {
      seek(_segment + 1);
      return;
    }
    _interrupt(clearWindow: true);
    _paused = false;
    _waitingForChapter = true;
    _notify();
    onChapterFinished();
  }

  @override
  Future<void> remotePrevious() async {
    if (_script == null || _loading || _waitingForChapter) return;
    if (_segment > 0) {
      seek(_segment - 1);
    } else if (!_paused) {
      _interrupt();
      _play();
    }
  }

  @override
  Future<void> remoteSetSpeed(double speed) async =>
      setRate(clampAudioBookRate(speed));

  @override
  Future<void> remoteDuck(bool ducked) => _output.setVolume(ducked ? 0.3 : 1);

  @override
  void dispose() {
    _disposed = true;
    _startToken++;
    _generation++;
    _clearWindow();
    sleepTimer.dispose();
    unawaited(() async {
      await _output.stop(release: true);
      await _output.dispose();
      await _systemEngine.dispose();
      await _router?.dispose();
    }());
    super.dispose();
  }
}
