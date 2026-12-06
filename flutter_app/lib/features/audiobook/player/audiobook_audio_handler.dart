import 'dart:async';

import 'package:audio_service/audio_service.dart';
import 'package:audio_session/audio_session.dart';
import 'package:flutter/foundation.dart';
import 'package:flutter/services.dart';
import 'package:shared_preferences/shared_preferences.dart';

/// 由播放控制器实现，供锁屏、通知栏、耳机/蓝牙线控与音频中断调用。
abstract class AudioBookRemoteTarget {
  bool get remoteIsPlaying;
  Future<void> remotePlay();
  Future<void> remotePause();
  Future<void> remoteStop();
  Future<void> remoteNext();
  Future<void> remotePrevious();
  Future<void> remoteSetSpeed(double speed);
  Future<void> remoteDuck(bool ducked);
}

/// 锁屏与通知栏上显示的内容。
class AudioBookNowPlaying {
  const AudioBookNowPlaying({
    required this.id,
    required this.bookTitle,
    required this.chapterTitle,
    required this.playing,
    required this.loading,
    required this.speed,
    required this.segment,
    required this.segmentCount,
    this.engineLabel = '',
    this.artUri,
    this.artHeaders,
  });

  final String id;
  final String bookTitle;
  final String chapterTitle;
  final bool playing;
  final bool loading;
  final double speed;
  final int segment;
  final int segmentCount;
  final String engineLabel;
  final Uri? artUri;
  final Map<String, String>? artHeaders;
}

/// audio_service 处理器：上一曲/下一曲对应上一句/下一句；单击线控播放/暂停，双击下一句。
class AudiobookAudioHandler extends BaseAudioHandler {
  AudiobookAudioHandler(this._service);

  final AudiobookPlayerService _service;
  MediaItem? _lastItem;

  AudioBookRemoteTarget? get _target => _service.target;

  void publish(AudioBookNowPlaying state) {
    final item = MediaItem(
      id: state.id,
      title: state.chapterTitle.isEmpty ? state.bookTitle : state.chapterTitle,
      album: state.bookTitle,
      artist: state.engineLabel,
      artUri: state.artUri,
      artHeaders: state.artHeaders,
      displaySubtitle: state.segmentCount > 0
          ? '${state.segment + 1} / ${state.segmentCount}'
          : null,
    );
    final last = _lastItem;
    if (last == null ||
        last.id != item.id ||
        last.title != item.title ||
        last.artist != item.artist ||
        last.displaySubtitle != item.displaySubtitle ||
        last.artUri != item.artUri) {
      _lastItem = item;
      mediaItem.add(item);
    }
    playbackState.add(PlaybackState(
      controls: [
        MediaControl.skipToPrevious,
        state.playing ? MediaControl.pause : MediaControl.play,
        MediaControl.skipToNext,
        MediaControl.stop,
      ],
      systemActions: const {
        MediaAction.playPause,
        MediaAction.skipToPrevious,
        MediaAction.skipToNext,
        MediaAction.setSpeed,
        MediaAction.stop,
      },
      androidCompactActionIndices: const [0, 1, 2],
      processingState: state.loading
          ? AudioProcessingState.loading
          : AudioProcessingState.ready,
      playing: state.playing,
      speed: state.speed,
      queueIndex: state.segment,
    ));
  }

  void clear() {
    _lastItem = null;
    mediaItem.add(null);
    playbackState.add(PlaybackState(
      processingState: AudioProcessingState.idle,
      playing: false,
    ));
  }

  @override
  Future<void> play() async => _target?.remotePlay();

  @override
  Future<void> pause() async => _target?.remotePause();

  @override
  Future<void> stop() async {
    await _target?.remoteStop();
    clear();
  }

  @override
  Future<void> skipToNext() async => _target?.remoteNext();

  @override
  Future<void> skipToPrevious() async => _target?.remotePrevious();

  @override
  Future<void> fastForward() async => _target?.remoteNext();

  @override
  Future<void> rewind() async => _target?.remotePrevious();

  @override
  Future<void> setSpeed(double speed) async => _target?.remoteSetSpeed(speed);

  @override
  Future<void> onTaskRemoved() => stop();
}

/// 听书的系统集成：audio_service（前台服务、锁屏、线控）、audio_session（焦点、中断、拔耳机）。
/// 首次听书时才初始化，不影响非听书的阅读体验。
class AudiobookPlayerService {
  AudiobookPlayerService._();

  static final instance = AudiobookPlayerService._();

  static const _permissions = MethodChannel('com.nowen.reader/permissions');
  static const _notificationAskedKey = 'audiobook_notification_asked_v1';

  AudioBookRemoteTarget? _target;
  AudiobookAudioHandler? _handler;
  Future<void>? _initializing;
  bool _resumeAfterInterruption = false;

  AudioBookRemoteTarget? get target => _target;
  AudiobookAudioHandler? get handler => _handler;

  /// 绑定当前播放控制器（同一时刻只有一个阅读器在听书）。
  Future<void> attach(AudioBookRemoteTarget target) async {
    _target = target;
    await (_initializing ??= _initialize());
  }

  void detach(AudioBookRemoteTarget target) {
    if (!identical(_target, target)) return;
    _target = null;
    _resumeAfterInterruption = false;
    _handler?.clear();
  }

  void publish(AudioBookRemoteTarget source, AudioBookNowPlaying state) {
    if (!identical(_target, source)) return;
    _handler?.publish(state);
  }

  Future<void> _initialize() async {
    try {
      final session = await AudioSession.instance;
      await session.configure(const AudioSessionConfiguration.speech());
      session.interruptionEventStream.listen(_onInterruption);
      // 拔耳机、蓝牙断开：暂停。
      session.becomingNoisyEventStream.listen((_) {
        unawaited(_target?.remotePause());
      });
    } catch (error) {
      debugPrint('[Audiobook] audio session unavailable: $error');
    }
    try {
      _handler = await AudioService.init(
        builder: () => AudiobookAudioHandler(this),
        config: const AudioServiceConfig(
          androidNotificationChannelId: 'com.nowen.reader.audiobook',
          androidNotificationChannelName: '听书',
          androidNotificationChannelDescription: '听书播放控制',
          androidNotificationIcon: 'drawable/ic_stat_audiobook',
          androidNotificationOngoing: false,
          androidStopForegroundOnPause: true,
        ),
      );
    } catch (error) {
      // 不支持的平台或测试环境：仍可在前台播放，只是没有锁屏/通知栏控制。
      debugPrint('[Audiobook] audio service unavailable: $error');
    }
    unawaited(_requestNotificationPermissionOnce());
  }

  void _onInterruption(AudioInterruptionEvent event) {
    final target = _target;
    if (target == null) return;
    if (event.begin) {
      switch (event.type) {
        case AudioInterruptionType.duck:
          unawaited(target.remoteDuck(true));
        case AudioInterruptionType.pause:
        case AudioInterruptionType.unknown:
          _resumeAfterInterruption = target.remoteIsPlaying;
          unawaited(target.remotePause());
      }
      return;
    }
    switch (event.type) {
      case AudioInterruptionType.duck:
        unawaited(target.remoteDuck(false));
      case AudioInterruptionType.pause:
        // 来电、导航播报结束后自动恢复。
        if (_resumeAfterInterruption) unawaited(target.remotePlay());
        _resumeAfterInterruption = false;
      case AudioInterruptionType.unknown:
        // 被其他媒体应用长期占用：保持暂停。
        _resumeAfterInterruption = false;
    }
  }

  /// Android 13+ 首次播放时申请通知权限；拒绝后仍能播放，只是不显示通知。
  Future<void> _requestNotificationPermissionOnce() async {
    if (kIsWeb || defaultTargetPlatform != TargetPlatform.android) return;
    try {
      final prefs = await SharedPreferences.getInstance();
      if (prefs.getBool(_notificationAskedKey) == true) return;
      await prefs.setBool(_notificationAskedKey, true);
      await _permissions.invokeMethod<bool>('requestNotifications');
    } catch (error) {
      debugPrint('[Audiobook] notification permission request failed: $error');
    }
  }
}
