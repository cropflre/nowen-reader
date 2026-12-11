import 'dart:async';
import 'dart:convert';

import 'package:flutter/material.dart';

import '../../l10n/app_localizations.dart';
import 'audiobook_server_api.dart';
import 'player/audiobook_output.dart';
import 'server_speech_preview_button.dart';

/// Administrator controls for the same speech configuration used by the Web app.
class AudiobookServerSettingsScreen extends StatefulWidget {
  const AudiobookServerSettingsScreen({super.key, required this.api});

  final AudiobookServerApi api;

  @override
  State<AudiobookServerSettingsScreen> createState() =>
      _AudiobookServerSettingsScreenState();
}

class _AudiobookServerSettingsScreenState
    extends State<AudiobookServerSettingsScreen> {
  GlobalKey<FormState> _form = GlobalKey<FormState>();
  Map<String, dynamic>? _config;
  final _changes = <String, dynamic>{};
  Map<String, dynamic>? _cache;
  Object? _loadError;
  bool _busy = false;
  int _fieldsRevision = 0;

  AppLocalizations get _l10n => AppLocalizations.of(context);

  @override
  void initState() {
    super.initState();
    unawaited(_load());
  }

  Future<void> _load() async {
    setState(() => _loadError = null);
    try {
      final config = await widget.api.config();
      if (!mounted) return;
      setState(() => _config = config);
      unawaited(_refreshCache());
    } catch (error) {
      if (mounted) setState(() => _loadError = error);
    }
  }

  Future<void> _refreshCache() async {
    try {
      final stats = await widget.api.cacheStats();
      if (mounted) setState(() => _cache = stats);
    } catch (_) {
      if (mounted) setState(() => _cache = null);
    }
  }

  Object? _read(Map<String, dynamic>? data, List<String> path) {
    Object? value = data;
    for (final key in path) {
      value = value is Map ? value[key] : null;
    }
    return value;
  }

  Object? _get(List<String> path) =>
      _read(_changes, path) ?? _read(_config, path);

  void _write(List<String> path, Object value) {
    var map = _changes;
    for (final key in path.take(path.length - 1)) {
      map = map.putIfAbsent(key, () => <String, dynamic>{})
          as Map<String, dynamic>;
    }
    map[path.last] = value;
  }

  void _change(List<String> path, Object value) =>
      setState(() => _write(path, value));

  Map<String, dynamic> _payload() =>
      jsonDecode(jsonEncode(_changes)) as Map<String, dynamic>;

  void _notify(String text) {
    ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text(text)));
  }

  String _error(Object error) =>
      serverTtsErrorMessage(error) ?? _l10n.translate('audiobook_server_error');

  Future<void> _save() async {
    if (!(_form.currentState?.validate() ?? false)) return;
    setState(() => _busy = true);
    try {
      final config = await widget.api.saveConfig(_payload());
      if (!mounted) return;
      setState(() {
        _config = config;
        _changes.clear();
        _form = GlobalKey<FormState>();
      });
      _notify(_l10n.translate('audiobook_server_saved'));
      unawaited(_refreshCache());
    } catch (error) {
      if (mounted) _notify(_error(error));
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  Future<void> _clearCache() async {
    final l10n = _l10n;
    final confirm = await showDialog<bool>(
      context: context,
      builder: (context) => AlertDialog(
        title: Text(l10n.translate('audiobook_server_clear_cache')),
        content: Text(l10n.translate('audiobook_server_clear_cache_confirm')),
        actions: [
          TextButton(
            onPressed: () => Navigator.pop(context, false),
            child: Text(l10n.cancel),
          ),
          FilledButton(
            onPressed: () => Navigator.pop(context, true),
            child: Text(l10n.confirm),
          ),
        ],
      ),
    );
    if (!mounted || confirm != true) return;
    setState(() => _busy = true);
    try {
      await widget.api.clearCache();
      if (mounted) await _refreshCache();
    } catch (error) {
      if (mounted) _notify(_error(error));
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  Future<void> _restoreCasting(String provider) async {
    setState(() => _busy = true);
    try {
      final defaults = await widget.api.recommendedCasting(provider);
      if (!mounted) return;
      if (defaults == null) {
        _notify(_l10n.translate('audiobook_server_no_recommended'));
        return;
      }
      setState(() {
        _write([provider, 'casting'], Map<String, dynamic>.of(defaults));
        _fieldsRevision++;
      });
    } catch (error) {
      if (mounted) _notify(_error(error));
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  void _applyPreset(Map preset) {
    setState(() {
      _write(['openai', 'preset'], preset['id']);
      if (preset['id'] != 'custom') {
        for (final key in [
          'baseUrl',
          'model',
          'voices',
          'emotionField',
          'casting'
        ]) {
          final value = preset[key];
          if (value != null) {
            _write(['openai', key],
                value is Map ? Map<String, dynamic>.from(value) : value);
          }
        }
      }
      _fieldsRevision++;
    });
  }

  Widget _title(String key) => Padding(
        padding: const EdgeInsets.only(top: 18, bottom: 8),
        child: Text(_l10n.translate(key),
            style: Theme.of(context).textTheme.titleSmall),
      );

  Widget _choice(
    String label,
    List<String> path,
    Map<String, String> choices, {
    void Function(String)? onChanged,
  }) {
    final value = _get(path)?.toString() ?? '';
    return Padding(
      padding: const EdgeInsets.only(bottom: 12),
      child: DropdownButtonFormField<String>(
        key: ValueKey((path.join('.'), _fieldsRevision)),
        initialValue: choices.containsKey(value) ? value : null,
        isExpanded: true,
        decoration: InputDecoration(labelText: label),
        items: [
          for (final entry in choices.entries)
            DropdownMenuItem(
                value: entry.key,
                child: Text(entry.value, overflow: TextOverflow.ellipsis)),
        ],
        onChanged: _busy
            ? null
            : (value) {
                if (value == null) return;
                if (onChanged != null) {
                  onChanged(value);
                } else {
                  _change(path, value);
                }
              },
      ),
    );
  }

  Widget _field(
    String label,
    List<String> path, {
    bool isSecret = false,
    bool list = false,
    num? min,
    num? max,
    bool decimal = false,
  }) {
    final value = _get(path);
    num? parseNumber(String input) =>
        decimal ? double.tryParse(input) : int.tryParse(input);
    return Padding(
      padding: const EdgeInsets.only(bottom: 12),
      child: TextFormField(
        key: ValueKey((path.join('.'), _fieldsRevision)),
        enabled: !_busy,
        initialValue: isSecret
            ? _read(_changes, path)?.toString() ?? ''
            : value is List
                ? value.join(', ')
                : value?.toString() ?? '',
        obscureText: isSecret,
        autocorrect: false,
        keyboardType: min == null
            ? null
            : TextInputType.numberWithOptions(
                signed: min < 0, decimal: decimal),
        decoration: InputDecoration(
          labelText: label,
          helperText: isSecret
              ? _l10n.translate('audiobook_server_key_hint')
              : list
                  ? _l10n.translate('audiobook_server_voice_list_hint')
                  : null,
        ),
        validator: min == null
            ? null
            : (text) {
                final number = parseNumber(text?.trim() ?? '');
                return number == null ||
                        !number.isFinite ||
                        number < min ||
                        number > max!
                    ? _l10n.format('audiobook_server_numeric_range',
                        {'min': min, 'max': max})
                    : null;
              },
        onChanged: (text) {
          final trimmed = text.trim();
          final Object? next = min != null
              ? parseNumber(trimmed)
              : list
                  ? trimmed
                      .split(RegExp(r'[,，\n]'))
                      .map((item) => item.trim())
                      .where((item) => item.isNotEmpty)
                      .toList()
                  : trimmed;
          if (next != null) _change(path, next);
        },
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    final l10n = _l10n;
    final config = _config;
    final provider = _get(['provider']) == 'openai' ? 'openai' : 'edge';
    final presets = {
      if (config?['presets'] case final List list)
        for (final item in list.whereType<Map>())
          if (item['id'] is String) item['id'] as String: item,
    };
    return Scaffold(
      appBar: AppBar(title: Text(l10n.translate('audiobook_server_manage'))),
      body: config == null
          ? Center(
              child: _loadError == null
                  ? const CircularProgressIndicator()
                  : Column(
                      mainAxisSize: MainAxisSize.min,
                      children: [
                        Padding(
                          padding: const EdgeInsets.all(16),
                          child: Text(_error(_loadError!)),
                        ),
                        TextButton(
                            onPressed: () => unawaited(_load()),
                            child: Text(l10n.retry)),
                      ],
                    ),
            )
          : Form(
              key: _form,
              child: SingleChildScrollView(
                padding: const EdgeInsets.fromLTRB(16, 8, 16, 24),
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  children: [
                    SwitchListTile(
                      contentPadding: EdgeInsets.zero,
                      title: Text(l10n.translate('audiobook_server_enabled')),
                      value: _get(['enabled']) == true,
                      onChanged:
                          _busy ? null : (value) => _change(['enabled'], value),
                    ),
                    SwitchListTile(
                      contentPadding: EdgeInsets.zero,
                      title:
                          Text(l10n.translate('audiobook_server_restricted')),
                      value: _get(['restrictToAIUsers']) == true,
                      onChanged: _busy
                          ? null
                          : (value) => _change(['restrictToAIUsers'], value),
                    ),
                    _choice(l10n.translate('audiobook_server_provider'), [
                      'provider'
                    ], {
                      'edge': 'Microsoft Edge',
                      'openai': l10n.translate('audiobook_server_openai')
                    }),
                    if (provider == 'edge') ...[
                      _field(l10n.translate('audiobook_server_pitch'),
                          ['edge', 'pitch'],
                          min: -50, max: 50),
                      _field(l10n.translate('audiobook_server_volume'),
                          ['edge', 'volume'],
                          min: -50, max: 50),
                    ] else ...[
                      if (presets.isNotEmpty)
                        _choice(
                          l10n.translate('audiobook_server_preset'),
                          ['openai', 'preset'],
                          presets.map((id, preset) =>
                              MapEntry(id, preset['name']?.toString() ?? id)),
                          onChanged: (id) => _applyPreset(presets[id]!),
                        ),
                      _field('Base URL', ['openai', 'baseUrl']),
                      _field('API Key', ['openai', 'apiKey'], isSecret: true),
                      if (config['hasApiKey'] == true)
                        CheckboxListTile(
                          contentPadding: EdgeInsets.zero,
                          title: Text(
                              l10n.translate('audiobook_server_clear_key')),
                          value: _get(['clearApiKey']) == true,
                          onChanged: _busy
                              ? null
                              : (value) =>
                                  _change(['clearApiKey'], value == true),
                        ),
                      _field(l10n.translate('audiobook_server_model'),
                          ['openai', 'model']),
                      _choice(l10n.translate('audiobook_server_format'), [
                        'openai',
                        'format'
                      ], {
                        for (final format in [
                          'mp3',
                          'opus',
                          'aac',
                          'flac',
                          'wav',
                          'pcm'
                        ])
                          format: format,
                      }),
                      _field(l10n.translate('audiobook_server_voice_list'),
                          ['openai', 'voices'],
                          list: true),
                      _choice(l10n.translate('audiobook_server_emotion'), [
                        'openai',
                        'emotionField'
                      ], {
                        '': l10n.translate('audiobook_server_no_emotion'),
                        'instructions': 'instructions',
                        'emotion': 'emotion',
                      }),
                    ],
                    _title('audiobook_server_casting'),
                    OutlinedButton(
                      onPressed: _busy
                          ? null
                          : () => unawaited(_restoreCasting(provider)),
                      child:
                          Text(l10n.translate('audiobook_server_recommended')),
                    ),
                    for (final role in [
                      'narrator',
                      'male',
                      'female',
                      'thought',
                      'system'
                    ])
                      _field(
                        l10n.translate('audiobook_server_$role'),
                        [provider, 'casting', role],
                        list: role == 'male' || role == 'female',
                      ),
                    _title('audiobook_server_limits'),
                    _field(l10n.translate('audiobook_server_rate'),
                        ['defaultRate'],
                        min: .5, max: 3, decimal: true),
                    _field(l10n.translate('audiobook_server_cache_size'),
                        ['cacheMaxMB'],
                        min: 16, max: 1048576),
                    _field(l10n.translate('audiobook_server_concurrency'),
                        ['maxConcurrency'],
                        min: 1, max: 16),
                    _field(l10n.translate('audiobook_server_timeout'),
                        ['timeoutSec'],
                        min: 5, max: 300),
                    Wrap(
                      spacing: 8,
                      runSpacing: 8,
                      children: [
                        FilledButton(
                          onPressed: _busy || _changes.isEmpty
                              ? null
                              : () => unawaited(_save()),
                          child: Text(l10n.save),
                        ),
                        if (audioBookPlayerSupported)
                          ServerSpeechPreviewButton(
                            label: l10n.translate('audiobook_server_test'),
                            load: _busy
                                ? null
                                : (cancel) async {
                                    if (!(_form.currentState?.validate() ??
                                        false)) {
                                      throw const FormatException(
                                          'invalid settings');
                                    }
                                    return widget.api.testConfig(
                                      _payload(),
                                      l10n.translate(
                                          'audiobook_server_preview_sample'),
                                      cancel: cancel,
                                    );
                                  },
                          ),
                      ],
                    ),
                    _title('audiobook_server_cache'),
                    if (_cache case final stats?)
                      Text(l10n.format('audiobook_server_cache_stats', {
                        'count': stats['entries'] ?? 0,
                        'used': _toMB(stats['bytes']),
                        'limit': _toMB(stats['maxBytes']),
                      })),
                    OutlinedButton(
                      onPressed: _busy ? null : () => unawaited(_clearCache()),
                      child:
                          Text(l10n.translate('audiobook_server_clear_cache')),
                    ),
                  ],
                ),
              ),
            ),
    );
  }

  String _toMB(Object? bytes) =>
      ((bytes is num ? bytes : 0) / (1024 * 1024)).toStringAsFixed(1);
}
