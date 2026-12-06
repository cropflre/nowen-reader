import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';

import '../../data/api/api_client.dart';
import '../../l10n/app_localizations.dart';
import 'audiobook_preferences.dart';
import 'engine/audiobook_engine.dart';
import 'engine/server_neural_engine.dart';
import 'ondevice/voice_pack_manager.dart';
import 'player/audiobook_output.dart';

/// 听书设置：引擎偏好（可锁定）、AI 多角色剧本、多角色音色、离线语音包入口。
class AudioBookSettingsScreen extends ConsumerStatefulWidget {
  const AudioBookSettingsScreen({super.key});

  @override
  ConsumerState<AudioBookSettingsScreen> createState() =>
      _AudioBookSettingsScreenState();
}

class _AudioBookSettingsScreenState
    extends ConsumerState<AudioBookSettingsScreen> {
  AudioBookPreferences? _preferences;
  ServerTtsStatus? _status;
  final _voicePacks = VoicePackManager.instance;

  @override
  void initState() {
    super.initState();
    unawaited(_load());
    unawaited(_voicePacks.ensureLoaded());
  }

  Future<void> _load() async {
    final preferences = await AudioBookPreferences.load();
    if (!mounted) return;
    setState(() => _preferences = preferences);
    final status =
        await ServerNeuralEngine.fetchStatus(ref.read(apiClientProvider).dio);
    if (mounted) setState(() => _status = status);
  }

  Future<void> _update(Future<void> Function() save) async {
    await save();
    final preferences = await AudioBookPreferences.load();
    if (mounted) setState(() => _preferences = preferences);
  }

  String _engineTitle(AppLocalizations l10n, AudioBookEnginePreference value) =>
      switch (value) {
        AudioBookEnginePreference.auto =>
          l10n.translate('audiobook_engine_auto'),
        AudioBookEnginePreference.offlinePack =>
          l10n.translate('listening_engine_offline_pack'),
        AudioBookEnginePreference.serverNeural =>
          l10n.translate('listening_engine_server'),
        AudioBookEnginePreference.onDeviceNeural =>
          l10n.translate('listening_engine_on_device'),
        AudioBookEnginePreference.system =>
          l10n.translate('listening_engine_system'),
      };

  String _serverSubtitle(AppLocalizations l10n) {
    final status = _status;
    if (status == null) return l10n.translate('audiobook_server_checking');
    if (!status.reachable) {
      return l10n.translate('audiobook_server_unreachable');
    }
    if (!status.enabled) return l10n.translate('audiobook_server_disabled');
    if (!status.canUse) {
      return l10n.translate('audiobook_server_no_permission');
    }
    if (status.provider.isEmpty) {
      return l10n.translate('audiobook_server_ready');
    }
    return l10n.format(
      'audiobook_server_ready_provider',
      {'provider': status.provider},
    );
  }

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    final preferences = _preferences;
    return Scaffold(
      appBar: AppBar(title: Text(l10n.translate('audiobook_settings'))),
      body: preferences == null
          ? const Center(child: CircularProgressIndicator())
          : ListView(
              padding: const EdgeInsets.symmetric(vertical: 8),
              children: [
                ListTile(
                  leading: const Icon(Icons.dns_outlined),
                  title: Text(l10n.translate('listening_engine_server')),
                  subtitle: Text(_serverSubtitle(l10n)),
                ),
                const Divider(),
                _SectionTitle(l10n.translate('audiobook_engine')),
                Padding(
                  padding: const EdgeInsets.symmetric(horizontal: 16),
                  child: Text(
                    l10n.translate('audiobook_engine_locked'),
                    style: Theme.of(context).textTheme.bodySmall,
                  ),
                ),
                RadioGroup<AudioBookEnginePreference>(
                  groupValue: preferences.enginePreference,
                  onChanged: (value) {
                    if (value == null) return;
                    unawaited(_update(
                        () => AudioBookPreferences.setEnginePreference(value)));
                  },
                  child: Column(
                    children: [
                      for (final value in AudioBookEnginePreference.values)
                        RadioListTile<AudioBookEnginePreference>(
                          value: value,
                          title: Text(_engineTitle(l10n, value)),
                          dense: true,
                        ),
                    ],
                  ),
                ),
                const Divider(),
                SwitchListTile(
                  secondary: const Icon(Icons.theater_comedy_outlined),
                  title: Text(l10n.translate('audiobook_ai_script')),
                  subtitle: Text(l10n.translate('audiobook_ai_script_desc')),
                  value: preferences.aiScript,
                  onChanged: (value) => unawaited(
                      _update(() => AudioBookPreferences.setAiScript(value))),
                ),
                SwitchListTile(
                  secondary: const Icon(Icons.groups_outlined),
                  title: Text(l10n.translate('audiobook_multi_voice')),
                  subtitle: Text(l10n.translate('audiobook_multi_voice_desc')),
                  value: preferences.multiVoice,
                  onChanged: (value) => unawaited(
                      _update(() => AudioBookPreferences.setMultiVoice(value))),
                ),
                const Divider(),
                if (audioBookPlayerSupported && _voicePacks.supported)
                  ListenableBuilder(
                    listenable: _voicePacks,
                    builder: (context, _) {
                      final active = _voicePacks.activePack;
                      return ListTile(
                        leading: const Icon(Icons.record_voice_over_outlined),
                        title: Text(l10n.translate('audiobook_voice_packs')),
                        subtitle: Text(active == null
                            ? l10n.translate('audiobook_voice_packs_desc')
                            : l10n.format(
                                'audiobook_active_pack',
                                {
                                  'name': active.spec.localizedName(
                                    isEnglish: l10n.isEnglish,
                                  ),
                                },
                              )),
                        trailing: const Icon(Icons.chevron_right_rounded),
                        onTap: () => context.push('/settings/voice-packs'),
                      );
                    },
                  ),
              ],
            ),
    );
  }
}

class _SectionTitle extends StatelessWidget {
  const _SectionTitle(this.text);

  final String text;

  @override
  Widget build(BuildContext context) => Padding(
        padding: const EdgeInsets.fromLTRB(16, 8, 16, 4),
        child: Text(
          text,
          style: Theme.of(context)
              .textTheme
              .titleSmall
              ?.copyWith(color: Theme.of(context).colorScheme.primary),
        ),
      );
}
