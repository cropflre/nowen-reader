import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';

import '../../data/api/api_client.dart';
import '../../data/providers/auth_provider.dart';
import '../../l10n/app_localizations.dart';
import 'audiobook_preferences.dart';
import 'audiobook_server_api.dart';
import 'audiobook_server_settings_screen.dart';
import 'engine/audiobook_engine.dart';
import 'ondevice/voice_pack_manager.dart';
import 'player/audiobook_output.dart';
import 'server_speech_preview_button.dart';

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
  int _statusRequest = 0;
  List<ServerTtsVoice> _voices = const [];
  final _voicePacks = VoicePackManager.instance;

  @override
  void initState() {
    super.initState();
    unawaited(_load());
    unawaited(_voicePacks.ensureLoaded());
  }

  ApiClient get _client => ref.read(apiClientProvider);
  AudiobookServerApi get _api => AudiobookServerApi(_client.dio);
  String get _serverUrl => _client.libraryServerUrl.isEmpty
      ? _client.baseUrl
      : _client.libraryServerUrl;

  Future<void> _load() async {
    final preferences = await AudioBookPreferences.load(serverUrl: _serverUrl);
    if (!mounted) return;
    setState(() => _preferences = preferences);
    await _refreshStatus();
  }

  Future<void> _refreshStatus() async {
    final request = ++_statusRequest;
    final api = _api;
    setState(() {
      _status = null;
      _voices = const [];
    });
    final status = await api.status();
    if (!mounted || request != _statusRequest) return;
    setState(() => _status = status);
    if (!status.canUse) return;
    try {
      final voices = await api.voices(provider: status.provider);
      if (mounted && request == _statusRequest) {
        setState(() => _voices = voices);
      }
    } catch (_) {
      // The default narrator remains usable when the voice list is unavailable.
    }
  }

  Future<void> _update(Future<void> Function() save) async {
    final serverUrl = _serverUrl;
    await save();
    final preferences = await AudioBookPreferences.load(serverUrl: serverUrl);
    if (mounted && serverUrl == _serverUrl) {
      setState(() => _preferences = preferences);
    }
  }

  String _voiceLabel(AppLocalizations l10n, ServerTtsVoice voice) => [
        voice.name,
        if (voice.gender == 'male')
          l10n.translate('audiobook_server_male')
        else if (voice.gender == 'female')
          l10n.translate('audiobook_server_female'),
        if (voice.description.isNotEmpty) voice.description,
      ].join(' · ');

  String _selectedVoiceLabel(AppLocalizations l10n, String voice) {
    if (voice.isEmpty) {
      final narrator = _status?.narrator ?? '';
      final label = l10n.translate('audiobook_server_default_voice');
      return narrator.isEmpty ? label : '$label · $narrator';
    }
    for (final candidate in _voices) {
      if (candidate.id == voice) return _voiceLabel(l10n, candidate);
    }
    return voice;
  }

  Future<void> _chooseNarrator(String current, String provider) async {
    final l10n = AppLocalizations.of(context);
    final choices = ['', ..._voices.map((voice) => voice.id)];
    if (!choices.contains(current)) choices.add(current);
    final value = await showModalBottomSheet<String>(
      context: context,
      showDragHandle: true,
      useSafeArea: true,
      builder: (context) => ListView.builder(
        itemCount: choices.length,
        itemBuilder: (context, index) {
          final voice = choices[index];
          return ListTile(
            selected: current == voice,
            title: Text(_selectedVoiceLabel(l10n, voice)),
            trailing: current == voice ? const Icon(Icons.check) : null,
            onTap: () => Navigator.pop(context, voice),
          );
        },
      ),
    );
    if (!mounted || value == null || _status?.provider != provider) return;
    final serverUrl = _serverUrl;
    await _update(
        () => AudioBookPreferences.setServerVoice(serverUrl, provider, value));
  }

  Future<void> _openServerSettings() async {
    final api = _api;
    await Navigator.of(context).push<void>(MaterialPageRoute(
      builder: (context) => AudiobookServerSettingsScreen(api: api),
    ));
    if (mounted) await _refreshStatus();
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
    final isAdmin =
        ref.watch(authProvider.select((state) => state.user?.isAdmin == true));
    final status = _status;
    final narrator = preferences?.narratorFor(status?.provider) ?? '';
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
                  trailing: IconButton(
                    tooltip: l10n.refresh,
                    onPressed: status == null
                        ? null
                        : () => unawaited(_refreshStatus()),
                    icon: const Icon(Icons.refresh_rounded),
                  ),
                ),
                if (status?.canUse == true) ...[
                  ListTile(
                    leading: const Icon(Icons.record_voice_over_outlined),
                    title: Text(l10n.translate('audiobook_server_narrator')),
                    subtitle: Text(_selectedVoiceLabel(l10n, narrator)),
                    trailing: const Icon(Icons.chevron_right_rounded),
                    onTap: () =>
                        unawaited(_chooseNarrator(narrator, status!.provider)),
                  ),
                  if (audioBookPlayerSupported)
                    Padding(
                      padding: const EdgeInsets.symmetric(horizontal: 16),
                      child: Align(
                        alignment: AlignmentDirectional.centerStart,
                        child: ServerSpeechPreviewButton(
                          key: ValueKey((status?.provider, narrator)),
                          load: (cancel) => _api.synthesize(
                            l10n.translate('audiobook_server_preview_sample'),
                            voice: narrator,
                            cancel: cancel,
                          ),
                        ),
                      ),
                    ),
                ],
                if (isAdmin)
                  ListTile(
                    leading: const Icon(Icons.settings_outlined),
                    title: Text(l10n.translate('audiobook_server_manage')),
                    trailing: const Icon(Icons.chevron_right_rounded),
                    onTap: () => unawaited(_openServerSettings()),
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
                  subtitle: Text(l10n.translate(preferences.aiScript
                      ? 'audiobook_multi_voice_desc'
                      : 'audiobook_server_single_voice_hint')),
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
                                    langCode: l10n.apiLangCode,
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
