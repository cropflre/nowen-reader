import 'package:flutter_test/flutter_test.dart';
import 'package:nowen_reader/features/audiobook/audiobook_models.dart';
import 'package:nowen_reader/features/audiobook/engine/audiobook_engine.dart';
import 'package:nowen_reader/features/audiobook/engine/audiobook_engine_router.dart';

const _offline = AudioBookEngineKind.offlinePack;
const _server = AudioBookEngineKind.serverNeural;
const _onDevice = AudioBookEngineKind.onDeviceNeural;
const _system = AudioBookEngineKind.system;

/// 所有条件都满足：四个引擎都可用。
const _everything = AudioBookEngineCapabilities(
  hasOfflineAudioPack: true,
  isOnline: true,
  serverTtsUsable: true,
  onDeviceModelReady: true,
  chapterTextAvailable: true,
  systemTtsSupported: true,
);

void main() {
  group('selectAudioBookEngine 固定优先级：离线音频 > 在线服务 > 端侧模型 > 系统兜底', () {
    test('全部可用时选离线音频包，其余按优先级作为中途兜底', () {
      final decision = selectAudioBookEngine(_everything);
      expect(decision.engine, _offline);
      expect(decision.fallbacks, [_server, _onDevice, _system]);
      expect(decision.preferenceHonored, isTrue);
      expect(decision.suggestVoicePackDownload, isFalse);
    });

    test('没有离线包、在线且服务端可用 → 在线神经语音', () {
      final decision = selectAudioBookEngine(const AudioBookEngineCapabilities(
        isOnline: true,
        serverTtsUsable: true,
        onDeviceModelReady: true,
        chapterTextAvailable: true,
        systemTtsSupported: true,
      ));
      expect(decision.engine, _server);
      expect(decision.fallbacks, [_onDevice, _system]);
    });

    test('飞行模式：只缓存了文本且已装语音包 → 端侧神经语音', () {
      final decision = selectAudioBookEngine(const AudioBookEngineCapabilities(
        serverTtsUsable: true, // 上次探测结果；离线时不能用
        onDeviceModelReady: true,
        chapterTextAvailable: true,
        systemTtsSupported: true,
      ));
      expect(decision.engine, _onDevice);
      expect(decision.fallbacks, [_system]);
      expect(decision.suggestVoicePackDownload, isFalse);
    });

    test('飞行模式：未装语音包 → 系统 TTS，并温和提示下载语音包', () {
      final decision = selectAudioBookEngine(const AudioBookEngineCapabilities(
        chapterTextAvailable: true,
        systemTtsSupported: true,
      ));
      expect(decision.engine, _system);
      expect(decision.fallbacks, isEmpty);
      expect(decision.suggestVoicePackDownload, isTrue);
    });

    test('平台不支持端侧模型时不提示下载语音包', () {
      final decision = selectAudioBookEngine(const AudioBookEngineCapabilities(
        chapterTextAvailable: true,
        systemTtsSupported: true,
        onDeviceSupported: false,
      ));
      expect(decision.engine, _system);
      expect(decision.suggestVoicePackDownload, isFalse);
    });

    test('飞行模式下只有离线音频、没有文本也能播放', () {
      final decision = selectAudioBookEngine(const AudioBookEngineCapabilities(
        hasOfflineAudioPack: true,
        onDeviceModelReady: true,
        systemTtsSupported: true,
      ));
      expect(decision.engine, _offline);
      expect(decision.fallbacks, isEmpty, reason: '没有文本时端侧与系统引擎都无法兜底');
    });

    test('服务端可用但离线、且无文本无离线包 → 没有可用引擎', () {
      final decision = selectAudioBookEngine(const AudioBookEngineCapabilities(
        serverTtsUsable: true,
        onDeviceModelReady: true,
        systemTtsSupported: true,
      ));
      expect(decision.engine, isNull);
      expect(decision.fallbacks, isEmpty);
    });

    test('穷举所有能力组合：总是选择优先级最高的可用引擎', () {
      for (var mask = 0; mask < 1 << 7; mask++) {
        bool bit(int i) => mask & (1 << i) != 0;
        final caps = AudioBookEngineCapabilities(
          hasOfflineAudioPack: bit(0),
          isOnline: bit(1),
          serverTtsUsable: bit(2),
          onDeviceModelReady: bit(3),
          chapterTextAvailable: bit(4),
          systemTtsSupported: bit(5),
          onDeviceSupported: bit(6),
        );
        final available = [
          if (caps.hasOfflineAudioPack) _offline,
          if (caps.isOnline && caps.serverTtsUsable) _server,
          if (caps.onDeviceModelReady && caps.chapterTextAvailable) _onDevice,
          if (caps.systemTtsSupported && caps.chapterTextAvailable) _system,
        ];
        final decision = selectAudioBookEngine(caps);
        expect(decision.engine, available.firstOrNull, reason: '$caps');
        expect(decision.fallbacks, available.skip(1).toList(), reason: '$caps');
        expect(
          decision.suggestVoicePackDownload,
          decision.engine == _system &&
              caps.onDeviceSupported &&
              !caps.onDeviceModelReady,
          reason: '$caps',
        );
        for (final kind in AudioBookEngineKind.values) {
          expect(
              isAudioBookEngineAvailable(kind, caps), available.contains(kind),
              reason: '$kind $caps');
        }
      }
    });
  });

  group('锁定引擎偏好', () {
    test('偏好的引擎可用就用它，其余仍按固定优先级兜底', () {
      final decision = selectAudioBookEngine(_everything,
          preference: AudioBookEnginePreference.onDeviceNeural);
      expect(decision.engine, _onDevice);
      expect(decision.fallbacks, [_offline, _server, _system]);
      expect(decision.preferenceHonored, isTrue);
    });

    test('偏好的引擎不可用时按优先级降级，并标记未遵从', () {
      final decision = selectAudioBookEngine(
        const AudioBookEngineCapabilities(
          chapterTextAvailable: true,
          systemTtsSupported: true,
          onDeviceModelReady: true,
        ),
        preference: AudioBookEnginePreference.serverNeural,
      );
      expect(decision.engine, _onDevice);
      expect(decision.preferenceHonored, isFalse);
    });

    test('用户锁定系统朗读时不再提示下载语音包', () {
      final decision = selectAudioBookEngine(
        const AudioBookEngineCapabilities(
          chapterTextAvailable: true,
          systemTtsSupported: true,
        ),
        preference: AudioBookEnginePreference.system,
      );
      expect(decision.engine, _system);
      expect(decision.preferenceHonored, isTrue);
      expect(decision.suggestVoicePackDownload, isFalse);
    });

    test('每个偏好都映射到对应的引擎', () {
      expect(AudioBookEnginePreference.auto.kind, isNull);
      expect(AudioBookEnginePreference.offlinePack.kind, _offline);
      expect(AudioBookEnginePreference.serverNeural.kind, _server);
      expect(AudioBookEnginePreference.onDeviceNeural.kind, _onDevice);
      expect(AudioBookEnginePreference.system.kind, _system);
    });
  });

  group('AudioBookEngineRouter', () {
    const chapter = AudioBookChapterRef(
      comicId: 'book',
      chapterIndex: 2,
      text: '夜色渐深。',
    );

    test('按探测结果路由，chain 为首选 + 兜底', () async {
      final probed = <int>[];
      final router = AudioBookEngineRouter(
        engines: const {},
        probe: (ref) async {
          probed.add(ref.chapterIndex);
          return const AudioBookEngineCapabilities(
            isOnline: true,
            serverTtsUsable: true,
            chapterTextAvailable: true,
            systemTtsSupported: true,
          );
        },
      );
      final route = await router.route(chapter);
      expect(probed, [2]);
      expect(route.decision.engine, _server);
      expect(route.chain, [_server, _system]);
    });

    test('探测失败时退回系统朗读，而不是让听书报错', () async {
      final router = AudioBookEngineRouter(
        engines: const {},
        probe: (_) async => throw StateError('probe failed'),
      );
      final route = await router.route(chapter,
          preference: AudioBookEnginePreference.serverNeural);
      expect(route.decision.engine, _system);
      expect(route.decision.preferenceHonored, isFalse);
      expect(route.capabilities.chapterTextAvailable, isTrue);
    });

    test('探测失败且没有文本时没有可用引擎', () async {
      final router = AudioBookEngineRouter(
        engines: const {},
        probe: (_) async => throw StateError('probe failed'),
      );
      final route = await router.route(const AudioBookChapterRef(
        comicId: 'book',
        chapterIndex: 0,
      ));
      expect(route.decision.engine, isNull);
      expect(route.chain, isEmpty);
    });
  });
}
