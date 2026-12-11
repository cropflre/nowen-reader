import 'dart:async';
import 'dart:math' as math;

import 'package:dio/dio.dart';
import 'package:flutter/foundation.dart';
import 'package:shared_preferences/shared_preferences.dart';

import '../../utils/tts_service.dart';
import '../reader/novel_listening.dart';
import 'audiobook_models.dart';
import 'audiobook_preferences.dart';
import 'audiobook_server_api.dart';
import 'audiobook_text.dart';
import 'engine/audiobook_engine.dart';
import 'engine/audiobook_engine_router.dart';
import 'engine/ondevice_neural_engine.dart';
import 'engine/server_neural_engine.dart';
import 'offline/offline_audio_pack.dart';
import 'ondevice/voice_pack_manager.dart';
import 'player/audiobook_audio_handler.dart';
import 'player/audiobook_output.dart';

/// 阅读页与听书系统之间的胶水层（在线阅读页、离线阅读页共用）：
/// 组装四级引擎路由、探测能力、断点续听、锁屏/通知栏信息、语速与音色偏好。
class AudioBookListeningSession {
  AudioBookListeningSession({
    required TtsService tts,
    required this.comicId,
    required this.serverUrl,
    required VoidCallback onChapterFinished,
    required ValueChanged<Object> onError,
    this.userId = '',
    this.bookTitle = '',
    Dio? dio,
    String apiServerUrl = '',
    this.legacyPositionKey,
    this.artUri,
    this.artHeaders,
    ValueChanged<int>? onSegmentChanged,
    this.onVoicePackHint,
    this.onEngineFallback,
    this.engineLabeler,
    VoicePackManager? voicePacks,
    OfflineAudioPackStore? offlineAudio,
  })  : _tts = tts,
        _dio = dio,
        _apiServerUrl = apiServerUrl.replaceFirst(RegExp(r'/+$'), ''),
        _voicePacks = voicePacks ?? VoicePackManager.instance,
        _offlineAudio = offlineAudio ?? OfflineAudioPackStore.instance,
        _onSegmentChanged = onSegmentChanged {
    controller = NovelListeningController(
      tts: tts,
      output: audioBookPlayerSupported ? JustAudioOutput(tts: tts) : null,
      onChapterFinished: onChapterFinished,
      onSegmentChanged: _segmentChanged,
      onError: onError,
      onRoute: _onRoute,
      onEngineFallback: _onFallback,
    );
    controller.addListener(_publish);
  }

  static const rateKey = 'novel_listening_rate';
  static const voiceKey = 'novel_listening_voice';

  final TtsService _tts;
  final String comicId;

  /// 书库身份（用于断点键），与阅读进度使用同一个服务器标识。
  final String serverUrl;
  final String userId;
  String bookTitle;
  final Dio? _dio;
  final String _apiServerUrl;

  /// 旧版「朗读位置」键，首次使用时迁移到新的断点格式。
  final String? legacyPositionKey;
  Uri? artUri;
  Map<String, String>? artHeaders;
  final ValueChanged<int>? _onSegmentChanged;

  /// 兜底到系统 TTS 且未装语音包时调用（30 天内最多一次）。
  final VoidCallback? onVoicePackHint;
  final AudioBookFallbackCallback? onEngineFallback;

  /// 引擎名称（锁屏/通知栏副标题）；由界面按当前语言提供。
  String Function(AudioBookEngineKind kind)? engineLabeler;
  final VoicePackManager _voicePacks;
  final OfflineAudioPackStore _offlineAudio;
  final AudioBookResumeStore _resumeStore = const AudioBookResumeStore();

  late final NovelListeningController controller;
  AudioBookPreferences _preferences = const AudioBookPreferences();
  Object? _routerSignature;
  SharedPreferences? _prefs;
  ServerTtsStatus? _status;
  DateTime _statusAt = DateTime.fromMillisecondsSinceEpoch(0);
  bool _attached = false;
  bool _disposed = false;

  ({Object script, int segment, Object paragraphs})? _locateKey;
  ({int paragraph, int start, int end})? _located;

  /// 本平台能否听书（系统 TTS 或统一播放器至少有一个）。
  bool get available => _tts.isSupported || audioBookPlayerSupported;

  AudioBookPreferences get preferences => _preferences;

  /// 当前引擎是否支持选择系统音色。
  bool get canChooseSystemVoice =>
      _tts.supportsVoiceSelection &&
      controller.engineKind == AudioBookEngineKind.system;

  // ─── 偏好 ───

  Future<void> loadPreferences() async {
    try {
      final prefs = _prefs = await SharedPreferences.getInstance();
      if (_disposed) return;
      final rate = prefs.getDouble(rateKey);
      // 旧版允许 0.5×，新版最低 0.75×（播放器变速不变调）。
      if (rate != null) controller.setRate(clampAudioBookRate(rate));
      if (_tts.supportsVoiceSelection) {
        controller.setVoice(prefs.getString(voiceKey));
      }
    } catch (_) {
      // 本机存储不可用时使用默认设置。
    }
    _preferences = await AudioBookPreferences.load(serverUrl: serverUrl);
  }

  void setRate(double rate) {
    final clamped = clampAudioBookRate(rate);
    controller.setRate(clamped);
    unawaited(
        _prefs?.setDouble(rateKey, clamped).catchError((Object _) => false));
  }

  void setVoice(String? voice) {
    controller.setVoice(voice);
    final prefs = _prefs;
    if (prefs == null) return;
    final save = voice == null || voice.isEmpty
        ? prefs.remove(voiceKey)
        : prefs.setString(voiceKey, voice);
    unawaited(save.catchError((Object _) => false));
  }

  // ─── 引擎 ───

  AudioBookEngineRouter _buildRouter(AudioBookPreferences preferences) {
    final engines = <AudioBookEngineKind, AudioBookEngine>{};
    if (audioBookPlayerSupported) {
      engines[AudioBookEngineKind.offlinePack] =
          OfflinePackEngine(store: _offlineAudio);
      final dio = _dio;
      if (dio != null && _apiServerUrl.isNotEmpty) {
        engines[AudioBookEngineKind.serverNeural] = ServerNeuralEngine(
          dio: dio,
          serverUrl: _apiServerUrl,
          preferAiScript: preferences.aiScript,
          multiVoice: preferences.multiVoice,
          narratorVoice: () => preferences.narratorFor(_status?.provider),
        );
      }
      if (_voicePacks.supported) {
        engines[AudioBookEngineKind.onDeviceNeural] = OnDeviceNeuralEngine(
          manager: _voicePacks,
          multiVoice: preferences.multiVoice,
        );
      }
    }
    return AudioBookEngineRouter(engines: engines, probe: _probe);
  }

  void _ensureRouter() {
    final signature = (
      _preferences.aiScript,
      _preferences.multiVoice,
      _preferences.serverVoice,
    );
    if (controller.router != null && signature == _routerSignature) return;
    _routerSignature = signature;
    controller.replaceRouter(_buildRouter(_preferences));
  }

  Future<ServerTtsStatus> _serverStatus() async {
    final dio = _dio;
    if (dio == null || _apiServerUrl.isEmpty) {
      return const ServerTtsStatus.unreachable();
    }
    final cached = _status;
    final age = DateTime.now().difference(_statusAt);
    final ttl = cached != null && cached.canUse
        ? const Duration(minutes: 2)
        : const Duration(seconds: 20);
    if (cached != null && age < ttl) return cached;
    // 飞行模式/弱网下最多等 3 秒，不拖慢开始播放。
    final status = await AudiobookServerApi(dio)
        .status(timeout: const Duration(seconds: 3))
        .timeout(const Duration(seconds: 3),
            onTimeout: () => const ServerTtsStatus.unreachable());
    _status = status;
    _statusAt = DateTime.now();
    return status;
  }

  Future<AudioBookEngineCapabilities> _probe(
      AudioBookChapterRef chapter) async {
    final player = audioBookPlayerSupported;
    final onDeviceSupported = player && _voicePacks.supported;
    final results = await Future.wait<Object>([
      player
          ? _offlineAudio.hasChapter(chapter.comicId, chapter.chapterIndex)
          : Future.value(false),
      player
          ? _serverStatus()
          : Future.value(const ServerTtsStatus.unreachable()),
      onDeviceSupported
          ? _voicePacks.ensureLoaded().then((_) => true)
          : Future.value(false),
    ]);
    final status = results[1] as ServerTtsStatus;
    return AudioBookEngineCapabilities(
      hasOfflineAudioPack: results[0] as bool,
      isOnline: status.reachable,
      serverTtsUsable: status.canUse,
      onDeviceModelReady: onDeviceSupported && _voicePacks.hasReadyPack,
      chapterTextAvailable: chapter.hasText,
      systemTtsSupported: _tts.isSupported,
      onDeviceSupported: onDeviceSupported,
    );
  }

  void _onRoute(AudioBookRoute route) {
    debugPrint(
        '[Audiobook] route ${route.chain.map((k) => k.name).join(' > ')} '
        '${route.capabilities}');
    if (!route.decision.suggestVoicePackDownload || onVoicePackHint == null) {
      return;
    }
    unawaited(AudioBookPreferences.takeVoicePackHint().then((show) {
      if (show && !_disposed) onVoicePackHint?.call();
    }));
  }

  void _onFallback(
      AudioBookEngineKind from, AudioBookEngineKind to, Object error) {
    if (from == AudioBookEngineKind.serverNeural &&
        error is AudioBookEngineException &&
        error.code == 'offline') {
      // 网络断了：下一章不再等服务器。
      _status = const ServerTtsStatus.unreachable();
      _statusAt = DateTime.now();
    }
    onEngineFallback?.call(from, to, error);
  }

  // ─── 开始 / 断点 ───

  /// 本章有离线音频包（文本为空时也能听）。
  Future<bool> hasOfflineAudio(int chapterIndex) async =>
      audioBookPlayerSupported &&
      await _offlineAudio.hasChapter(comicId, chapterIndex);

  /// 开始听一章。[restore] 为真时从保存的断点继续（同一章）；
  /// [paragraph] 给出时从该段落开始（「从这里听」）。
  Future<bool> start({
    required int chapterIndex,
    required String chapterTitle,
    required String text,
    bool restore = false,
    int? paragraph,
    List<String> paragraphs = const [],
  }) async {
    if (_disposed) return false;
    _preferences = await AudioBookPreferences.load(serverUrl: serverUrl);
    if (_disposed) return false;
    _ensureRouter();
    final chapter = AudioBookChapterRef(
      comicId: comicId,
      chapterIndex: chapterIndex,
      title: chapterTitle,
      text: text,
      bookTitle: bookTitle,
      artUri: artUri,
      serverUrl: serverUrl,
    );
    AudioBookResumePoint? resume;
    if (restore && paragraph == null) {
      final saved = await loadResume();
      if (saved != null && saved.chapterIndex == chapterIndex) resume = saved;
    }
    if (_disposed) return false;
    await _attach();
    return controller.startAudiobookChapter(
      chapter,
      resume: resume,
      preference: _preferences.enginePreference,
      startAt: paragraph == null
          ? null
          : (script) => segmentForParagraph(script, paragraph, paragraphs),
    );
  }

  Future<AudioBookResumePoint?> loadResume() async {
    final saved = await _resumeStore.load(serverUrl, comicId, userId: userId);
    if (saved != null) return saved;
    return _migrateLegacyPosition();
  }

  /// 旧格式：`<chapterIndex>:<sha256(text)>:<segment>`。
  Future<AudioBookResumePoint?> _migrateLegacyPosition() async {
    final key = legacyPositionKey;
    if (key == null) return null;
    try {
      final prefs = _prefs ??= await SharedPreferences.getInstance();
      final raw = prefs.getString(key);
      if (raw == null) return null;
      final parts = raw.split(':');
      final chapter = int.tryParse(parts.first);
      final segment = int.tryParse(parts.last);
      await prefs.remove(key);
      if (parts.length < 3 || chapter == null || segment == null) return null;
      final point = AudioBookResumePoint(
        chapterIndex: chapter,
        segmentIndex: segment,
        updatedAt: DateTime.now(),
      );
      await _resumeStore.save(serverUrl, comicId, point, userId: userId);
      return point;
    } catch (_) {
      return null;
    }
  }

  void _segmentChanged(int segment) {
    _onSegmentChanged?.call(segment);
    final point = controller.resumePoint;
    if (point != null && point.chapterIndex >= 0) {
      unawaited(_resumeStore.save(serverUrl, comicId, point, userId: userId));
    }
  }

  /// 全书听完：清除断点。
  Future<void> clearResume() =>
      _resumeStore.clear(serverUrl, comicId, userId: userId);

  // ─── 段落定位（高亮、从这里听） ───

  /// 段落 → 分段序号：规则剧本按段落号，AI 剧本按文本定位。
  static int? segmentForParagraph(
      AudioBookChapterScript script, int paragraph, List<String> paragraphs) {
    for (final segment in script.segments) {
      if (segment.paragraph == paragraph) return segment.index;
    }
    if (paragraphs.isEmpty) return null;
    var searchFrom = 0;
    for (final segment in script.segments) {
      if (segment.paragraph >= 0) continue;
      final located =
          locateAudioBookSegment(segment, paragraphs, searchFrom: searchFrom);
      if (located == null) continue;
      if (located.paragraph >= paragraph) return segment.index;
      searchFrom = located.paragraph;
    }
    return null;
  }

  /// 当前分段在阅读器段落中的位置（结果按分段缓存）。
  ({int paragraph, int start, int end})? locateCurrent(
      List<String> paragraphs) {
    final script = controller.script;
    final segment = controller.currentSegment;
    if (script == null || segment == null || paragraphs.isEmpty) return null;
    final key =
        (script: script, segment: controller.segment, paragraphs: paragraphs);
    final previous = _locateKey;
    if (previous != null &&
        identical(previous.script, key.script) &&
        previous.segment == key.segment &&
        identical(previous.paragraphs, key.paragraphs)) {
      return _located;
    }
    final searchFrom = _located?.paragraph ?? 0;
    _locateKey = key;
    return _located = locateAudioBookSegment(segment, paragraphs,
        searchFrom: math.max(0, searchFrom - 1));
  }

  // ─── 锁屏 / 通知栏 ───

  Future<void> _attach() async {
    if (_attached || !audioBookPlayerSupported) return;
    _attached = true;
    await AudiobookPlayerService.instance.attach(controller);
  }

  String engineLabel(AudioBookEngineKind? kind) {
    if (kind == null) return '';
    final custom = engineLabeler;
    if (custom != null) return custom(kind);
    return switch (kind) {
      AudioBookEngineKind.offlinePack => '离线音频',
      AudioBookEngineKind.serverNeural => '在线神经语音',
      AudioBookEngineKind.onDeviceNeural => '离线神经语音',
      AudioBookEngineKind.system => '系统语音',
    };
  }

  void _publish() {
    if (!_attached || _disposed) return;
    if (!controller.isActive) {
      _attached = false;
      AudiobookPlayerService.instance.detach(controller);
      return;
    }
    final chapter = controller.chapter;
    AudiobookPlayerService.instance.publish(
      controller,
      AudioBookNowPlaying(
        id: '$comicId:${chapter?.chapterIndex ?? -1}',
        bookTitle: bookTitle,
        chapterTitle: chapter?.title ?? '',
        playing: controller.isPlaying,
        loading: controller.isLoading || controller.isWaitingForChapter,
        speed: controller.rate,
        segment: controller.segment,
        segmentCount: controller.segmentCount,
        engineLabel: engineLabel(controller.engineKind),
        artUri: artUri,
        artHeaders: artHeaders,
      ),
    );
  }

  void dispose() {
    _disposed = true;
    controller.removeListener(_publish);
    if (_attached) AudiobookPlayerService.instance.detach(controller);
    _attached = false;
    controller.dispose();
  }
}
