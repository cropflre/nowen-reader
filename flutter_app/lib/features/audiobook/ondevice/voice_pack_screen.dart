import 'dart:async';
import 'dart:io';

import 'package:file_picker/file_picker.dart';
import 'package:flutter/material.dart';
import 'package:just_audio/just_audio.dart';

import '../../../l10n/app_localizations.dart';
import 'voice_pack_catalog.dart';
import 'voice_pack_manager.dart';

/// 离线语音包管理：下载（SHA256 校验）、暂停/继续、删除、设为当前、试听、手动导入。
class VoicePackScreen extends StatefulWidget {
  const VoicePackScreen({super.key});

  @override
  State<VoicePackScreen> createState() => _VoicePackScreenState();
}

/// 列表筛选：按包内是否有男声 / 女声。
enum _VoiceFilter {
  all('vp_filter_all'),
  male('vp_filter_male'),
  female('vp_filter_female');

  const _VoiceFilter(this.l10nKey);
  final String l10nKey;

  bool matches(VoicePackEntry entry) => switch (this) {
        _VoiceFilter.all => true,
        _VoiceFilter.male => entry.spec.maleVoices > 0,
        _VoiceFilter.female => entry.spec.femaleVoices > 0,
      };
}

class _VoicePackScreenState extends State<VoicePackScreen> {
  final _manager = VoicePackManager.instance;
  AudioPlayer? _player;
  String? _previewing;
  _VoiceFilter _filter = _VoiceFilter.all;

  @override
  void initState() {
    super.initState();
    unawaited(_manager.ensureLoaded());
  }

  @override
  void dispose() {
    unawaited(_player?.dispose());
    super.dispose();
  }

  void _toast(String message) {
    if (!mounted) return;
    ScaffoldMessenger.of(context)
      ..hideCurrentSnackBar()
      ..showSnackBar(SnackBar(content: Text(message)));
  }

  static String _size(int bytes) {
    if (bytes <= 0) return '';
    if (bytes < 1024 * 1024) return '${(bytes / 1024).toStringAsFixed(0)} KB';
    return '${(bytes / 1024 / 1024).toStringAsFixed(1)} MB';
  }

  Future<void> _download(VoicePackEntry entry) async {
    await _manager.download(entry.spec.id);
    if (!mounted) return;
    final l10n = AppLocalizations.of(context);
    final updated = _manager.entries
        .where((item) => item.spec.id == entry.spec.id)
        .firstOrNull;
    if (updated?.error != null) {
      _toast(updated!.error!);
    } else if (updated?.installed?.isReady ?? false) {
      _toast(l10n.format('vp_installed_toast', {
        'name': entry.spec.localizedName(langCode: l10n.apiLangCode),
      }));
    }
  }

  Future<void> _delete(VoicePackEntry entry) async {
    final l10n = AppLocalizations.of(context);
    final confirmed = await showDialog<bool>(
      context: context,
      builder: (dialogContext) => AlertDialog(
        title: Text(l10n.translate('vp_delete_title')),
        content: Text(
          l10n.format('vp_delete_confirm', {
            'name': entry.spec.localizedName(langCode: l10n.apiLangCode),
          }),
        ),
        actions: [
          TextButton(
            onPressed: () => Navigator.pop(dialogContext, false),
            child: Text(l10n.cancel),
          ),
          FilledButton(
            onPressed: () => Navigator.pop(dialogContext, true),
            child: Text(l10n.delete),
          ),
        ],
      ),
    );
    if (confirmed == true) await _manager.delete(entry.spec.id);
  }

  Future<void> _preview(VoicePackEntry entry, {int? speaker}) async {
    if (_previewing != null) return;
    setState(() => _previewing = entry.spec.id);
    String? path;
    try {
      path = await _manager.synthesizePreview(entry.spec.id, speaker: speaker);
      final player = _player ??= AudioPlayer();
      await player.setFilePath(path);
      await player.play();
    } catch (error) {
      if (mounted) {
        _toast(AppLocalizations.of(context)
            .format('vp_preview_failed', {'error': error}));
      }
    } finally {
      if (mounted) setState(() => _previewing = null);
      if (path != null) {
        unawaited(File(path).delete().then((_) {}, onError: (_) {}));
      }
    }
  }

  Future<void> _chooseSpeaker(VoicePackEntry entry) async {
    final names = entry.spec.speakerNames;
    if (names.isEmpty) return;
    final l10n = AppLocalizations.of(context);
    final current = _manager.narratorSpeaker(entry.spec.id) ??
        entry.spec.speakers.narrator.first;
    final maleLabel = l10n.translate('vp_filter_male');
    final femaleLabel = l10n.translate('vp_filter_female');
    final otherLabel = l10n.translate('vp_filter_other');
    final groups = <String, List<MapEntry<int, String>>>{
      maleLabel: [],
      femaleLabel: [],
      otherLabel: [],
    };
    for (final speaker in names.entries) {
      final group = switch (entry.spec.speakerGender(speaker.key)) {
        'male' => maleLabel,
        'female' => femaleLabel,
        _ => otherLabel,
      };
      groups[group]!.add(MapEntry(
        speaker.key,
        entry.spec.localizedSpeakerName(
          speaker.key,
          langCode: l10n.apiLangCode,
        ),
      ));
    }
    final chosen = await showModalBottomSheet<int>(
      context: context,
      showDragHandle: true,
      useSafeArea: true,
      isScrollControlled: true,
      builder: (sheetContext) => DraggableScrollableSheet(
        expand: false,
        initialChildSize: 0.6,
        maxChildSize: 0.95,
        builder: (_, controller) => ListView(
          controller: controller,
          children: [
            ListTile(
              title: Text(l10n.translate('vp_narrator_voice')),
              subtitle: Text(l10n.translate('vp_narrator_voice_desc')),
            ),
            for (final group in groups.entries)
              if (group.value.isNotEmpty) ...[
                Padding(
                  padding: const EdgeInsets.fromLTRB(16, 12, 16, 4),
                  child: Text(
                    '${group.key} (${group.value.length})',
                    style: Theme.of(sheetContext)
                        .textTheme
                        .titleSmall
                        ?.copyWith(
                            color: Theme.of(sheetContext).colorScheme.primary),
                  ),
                ),
                for (final speaker in group.value)
                  ListTile(
                    dense: true,
                    selected: speaker.key == current,
                    leading: Icon(speaker.key == current
                        ? Icons.radio_button_checked
                        : Icons.radio_button_unchecked),
                    title: Text(speaker.value),
                    onTap: () => Navigator.pop(sheetContext, speaker.key),
                  ),
              ],
          ],
        ),
      ),
    );
    if (chosen == null) return;
    await _manager.setNarratorSpeaker(entry.spec.id, chosen);
    if (mounted) await _preview(entry, speaker: chosen);
  }

  Future<void> _import() async {
    final result = await FilePicker.platform.pickFiles(type: FileType.any);
    final path = result?.files.single.path;
    if (path == null) return;
    try {
      final pack = await _manager.importFile(path);
      if (!mounted) return;
      final l10n = AppLocalizations.of(context);
      _toast(l10n.format(
        pack.verified ? 'vp_imported_verified' : 'vp_imported_unverified',
        {'name': pack.spec.localizedName(langCode: l10n.apiLangCode)},
      ));
    } on VoicePackException catch (error) {
      _toast(error.message);
    } catch (error) {
      if (mounted) {
        _toast(AppLocalizations.of(context)
            .format('vp_import_failed', {'error': error}));
      }
    }
  }

  Future<void> _editMirror() async {
    final l10n = AppLocalizations.of(context);
    final controller = TextEditingController(text: _manager.mirror);
    final value = await showDialog<String>(
      context: context,
      builder: (dialogContext) => AlertDialog(
        title: Text(l10n.translate('vp_mirror_tooltip')),
        content: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Text(l10n.translate('vp_mirror_desc')),
            const SizedBox(height: 12),
            TextField(
              controller: controller,
              keyboardType: TextInputType.url,
              decoration: const InputDecoration(
                hintText: 'https://example.com/',
                border: OutlineInputBorder(),
              ),
            ),
          ],
        ),
        actions: [
          TextButton(
            onPressed: () => Navigator.pop(dialogContext),
            child: Text(l10n.cancel),
          ),
          FilledButton(
            onPressed: () => Navigator.pop(dialogContext, controller.text),
            child: Text(l10n.save),
          ),
        ],
      ),
    );
    controller.dispose();
    if (value == null) return;
    try {
      await _manager.setMirror(value);
    } on VoicePackException catch (error) {
      _toast(error.message);
    }
  }

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    if (!_manager.supported) {
      return Scaffold(
        appBar: AppBar(title: Text(l10n.translate('audiobook_voice_packs'))),
        body: Center(
          child: Padding(
            padding: const EdgeInsets.all(24),
            child: Text(l10n.translate('vp_unsupported')),
          ),
        ),
      );
    }
    return ListenableBuilder(
      listenable: _manager,
      builder: (context, _) {
        final entries = _manager.entries.where(_filter.matches).toList();
        final active = _manager.activePack;
        final importing = _manager.isImporting();
        return Scaffold(
          appBar: AppBar(
            title: Text(l10n.translate('audiobook_voice_packs')),
            actions: [
              IconButton(
                tooltip: l10n.translate('vp_import_tooltip'),
                onPressed: importing ? null : _import,
                icon: importing
                    ? const SizedBox(
                        width: 20,
                        height: 20,
                        child: CircularProgressIndicator(strokeWidth: 2),
                      )
                    : const Icon(Icons.file_open_outlined),
              ),
              IconButton(
                tooltip: l10n.translate('vp_mirror_tooltip'),
                onPressed: _editMirror,
                icon: const Icon(Icons.speed_outlined),
              ),
            ],
          ),
          body: ListView(
            padding: const EdgeInsets.fromLTRB(12, 8, 12, 24),
            children: [
              Padding(
                padding: const EdgeInsets.fromLTRB(4, 4, 4, 12),
                child: Text(
                  l10n.translate('vp_intro'),
                  style: Theme.of(context).textTheme.bodySmall,
                ),
              ),
              Padding(
                padding: const EdgeInsets.fromLTRB(4, 0, 4, 8),
                child: Wrap(
                  spacing: 8,
                  children: [
                    for (final filter in _VoiceFilter.values)
                      ChoiceChip(
                        label: Text(l10n.translate(filter.l10nKey)),
                        selected: _filter == filter,
                        onSelected: (_) => setState(() => _filter = filter),
                      ),
                  ],
                ),
              ),
              if (entries.isEmpty)
                Padding(
                  padding: const EdgeInsets.all(24),
                  child: Center(child: Text(l10n.translate('vp_empty'))),
                ),
              for (final entry in entries)
                _VoicePackCard(
                  entry: entry,
                  active: active?.spec.id == entry.spec.id,
                  previewing: _previewing == entry.spec.id,
                  sizeLabel: _size,
                  onDownload: () => unawaited(_download(entry)),
                  onCancel: () => _manager.cancel(entry.spec.id),
                  onDelete: () => unawaited(_delete(entry)),
                  onActivate: () =>
                      unawaited(_manager.setActive(entry.spec.id)),
                  onPreview: () => unawaited(_preview(entry)),
                  onChooseSpeaker: entry.spec.speakerNames.isEmpty
                      ? null
                      : () => unawaited(_chooseSpeaker(entry)),
                ),
            ],
          ),
        );
      },
    );
  }
}

class _VoicePackCard extends StatelessWidget {
  const _VoicePackCard({
    required this.entry,
    required this.active,
    required this.previewing,
    required this.sizeLabel,
    required this.onDownload,
    required this.onCancel,
    required this.onDelete,
    required this.onActivate,
    required this.onPreview,
    this.onChooseSpeaker,
  });

  final VoicePackEntry entry;
  final bool active;
  final bool previewing;
  final String Function(int bytes) sizeLabel;
  final VoidCallback onDownload;
  final VoidCallback onCancel;
  final VoidCallback onDelete;
  final VoidCallback onActivate;
  final VoidCallback onPreview;
  final VoidCallback? onChooseSpeaker;

  String _status(AppLocalizations l10n) {
    final installed = entry.installed;
    switch (entry.phase) {
      case VoicePackPhase.downloading:
        final percent = entry.progress == null
            ? ''
            : ' ${(entry.progress! * 100).toStringAsFixed(0)}%';
        return l10n.format('vp_status_downloading', {
          'percent': percent,
          'received': sizeLabel(entry.received),
          'total': sizeLabel(entry.total),
        });
      case VoicePackPhase.verifying:
        return l10n.translate('vp_status_verifying');
      case VoicePackPhase.extracting:
        return l10n.translate('vp_status_extracting');
      case VoicePackPhase.failed:
        return entry.error ?? l10n.translate('vp_status_failed');
      case VoicePackPhase.idle:
        break;
    }
    if (installed == null) {
      return l10n.format(
        'vp_status_not_installed',
        {'size': sizeLabel(entry.spec.totalBytes)},
      );
    }
    if (!installed.isReady) {
      return l10n.format(
        'vp_status_missing',
        {'files': installed.missing.join(', ')},
      );
    }
    final verified = l10n.translate(
      installed.verified ? 'vp_verified' : 'vp_unverified',
    );
    return l10n.format('vp_status_installed', {
      'size': sizeLabel(installed.bytes),
      'verified': verified,
    });
  }

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    final cs = Theme.of(context).colorScheme;
    final installed = entry.installed;
    final ready = installed?.isReady ?? false;
    final failed = entry.phase == VoicePackPhase.failed;
    return Card(
      margin: const EdgeInsets.only(bottom: 12),
      child: Padding(
        padding: const EdgeInsets.fromLTRB(16, 12, 8, 8),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(
              children: [
                Expanded(
                  child: Text(
                    entry.spec.localizedName(langCode: l10n.apiLangCode),
                    style: Theme.of(context).textTheme.titleMedium,
                  ),
                ),
                if (active && ready)
                  Chip(
                    label: Text(l10n.translate('vp_in_use')),
                    visualDensity: VisualDensity.compact,
                    backgroundColor: cs.primaryContainer,
                  ),
              ],
            ),
            if (entry.spec.localizedTags(langCode: l10n.apiLangCode).isNotEmpty)
              Padding(
                padding: const EdgeInsets.only(top: 4, bottom: 2),
                child: Wrap(
                  spacing: 6,
                  runSpacing: 4,
                  children: [
                    for (final tag
                        in entry.spec.localizedTags(langCode: l10n.apiLangCode))
                      _Tag(tag),
                  ],
                ),
              ),
            if (entry.spec
                .localizedDescription(langCode: l10n.apiLangCode)
                .isNotEmpty)
              Padding(
                padding: const EdgeInsets.only(top: 2),
                child: Text(
                    entry.spec.localizedDescription(langCode: l10n.apiLangCode),
                    style: Theme.of(context).textTheme.bodySmall),
              ),
            const SizedBox(height: 6),
            Text(
              _status(l10n),
              style: TextStyle(
                fontSize: 12,
                color: failed ? cs.error : cs.onSurfaceVariant,
              ),
            ),
            if (entry.busy)
              Padding(
                padding: const EdgeInsets.only(top: 8, right: 8),
                child: LinearProgressIndicator(
                  value: entry.phase == VoicePackPhase.downloading
                      ? entry.progress
                      : null,
                ),
              ),
            Wrap(
              spacing: 4,
              children: [
                if (entry.phase == VoicePackPhase.downloading)
                  TextButton.icon(
                    onPressed: onCancel,
                    icon: const Icon(Icons.pause_rounded),
                    label: Text(l10n.translate('vp_pause')),
                  )
                else if (!entry.busy && entry.builtin && !ready)
                  TextButton.icon(
                    onPressed: onDownload,
                    icon: const Icon(Icons.download_rounded),
                    label: Text(installed != null
                        ? l10n.translate('vp_repair')
                        : failed
                            ? l10n.retry
                            : l10n.translate('vp_download')),
                  ),
                if (ready && !active)
                  TextButton.icon(
                    onPressed: onActivate,
                    icon: const Icon(Icons.check_circle_outline),
                    label: Text(l10n.translate('vp_set_active')),
                  ),
                if (ready)
                  TextButton.icon(
                    onPressed: previewing ? null : onPreview,
                    icon: previewing
                        ? const SizedBox(
                            width: 16,
                            height: 16,
                            child: CircularProgressIndicator(strokeWidth: 2),
                          )
                        : const Icon(Icons.play_arrow_rounded),
                    label: Text(l10n.translate('vp_preview')),
                  ),
                if (ready && onChooseSpeaker != null)
                  TextButton.icon(
                    onPressed: previewing ? null : onChooseSpeaker,
                    icon: const Icon(Icons.record_voice_over_outlined),
                    label: Text(l10n.translate('vp_narrator_voice')),
                  ),
                if (installed != null && !entry.busy)
                  TextButton.icon(
                    onPressed: onDelete,
                    icon: const Icon(Icons.delete_outline),
                    label: Text(l10n.delete),
                  ),
              ],
            ),
          ],
        ),
      ),
    );
  }
}

class _Tag extends StatelessWidget {
  const _Tag(this.label);

  final String label;

  @override
  Widget build(BuildContext context) {
    final cs = Theme.of(context).colorScheme;
    return DecoratedBox(
      decoration: BoxDecoration(
        color: cs.secondaryContainer,
        borderRadius: BorderRadius.circular(6),
      ),
      child: Padding(
        padding: const EdgeInsets.symmetric(horizontal: 6, vertical: 2),
        child: Text(
          label,
          style: TextStyle(fontSize: 11, color: cs.onSecondaryContainer),
        ),
      ),
    );
  }
}

/// 设置页里展示的语音包名称（供其他界面复用）。
String voicePackDisplayName(String id) => builtinVoicePack(id)?.name ?? id;
