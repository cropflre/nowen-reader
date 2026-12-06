import 'dart:async';
import 'dart:io';

import 'package:file_picker/file_picker.dart';
import 'package:flutter/material.dart';
import 'package:just_audio/just_audio.dart';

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
  all('全部'),
  male('男声'),
  female('女声');

  const _VoiceFilter(this.label);
  final String label;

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
    final updated = _manager.entries
        .where((item) => item.spec.id == entry.spec.id)
        .firstOrNull;
    if (updated?.error != null) {
      _toast(updated!.error!);
    } else if (updated?.installed?.isReady ?? false) {
      _toast('「${entry.spec.name}」已安装，可以离线听书了');
    }
  }

  Future<void> _delete(VoicePackEntry entry) async {
    final confirmed = await showDialog<bool>(
      context: context,
      builder: (dialogContext) => AlertDialog(
        title: const Text('删除语音包'),
        content: Text('确定删除「${entry.spec.name}」？删除后离线时将改用系统语音。'),
        actions: [
          TextButton(
            onPressed: () => Navigator.pop(dialogContext, false),
            child: const Text('取消'),
          ),
          FilledButton(
            onPressed: () => Navigator.pop(dialogContext, true),
            child: const Text('删除'),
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
      _toast('试听失败：$error');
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
    final current = _manager.narratorSpeaker(entry.spec.id) ??
        entry.spec.speakers.narrator.first;
    // 按男声 / 女声分组，方便直接挑一个男声做旁白。
    final groups = <String, List<MapEntry<int, String>>>{
      '男声': [],
      '女声': [],
      '其他': [],
    };
    for (final speaker in names.entries) {
      final group = switch (entry.spec.speakerGender(speaker.key)) {
        'male' => '男声',
        'female' => '女声',
        _ => '其他',
      };
      groups[group]!.add(speaker);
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
            const ListTile(
              title: Text('旁白音色'),
              subtitle: Text('对白的男声/女声由多角色设置自动分配'),
            ),
            for (final group in groups.entries)
              if (group.value.isNotEmpty) ...[
                Padding(
                  padding: const EdgeInsets.fromLTRB(16, 12, 16, 4),
                  child: Text(
                    '${group.key}（${group.value.length}）',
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
      _toast(pack.verified
          ? '已导入「${pack.spec.name}」（SHA256 校验通过）'
          : '已导入「${pack.spec.name}」（未校验的自定义语音包）');
    } on VoicePackException catch (error) {
      _toast(error.message);
    } catch (error) {
      _toast('导入失败：$error');
    }
  }

  Future<void> _editMirror() async {
    final controller = TextEditingController(text: _manager.mirror);
    final value = await showDialog<String>(
      context: context,
      builder: (dialogContext) => AlertDialog(
        title: const Text('下载加速'),
        content: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            const Text('可填写 GitHub 下载代理前缀（以 https:// 开头），'
                '下载地址将拼接在其后；也可用 {url} 表示原地址。'
                '文件仍会做 SHA256 校验。留空则直连。'),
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
            child: const Text('取消'),
          ),
          FilledButton(
            onPressed: () => Navigator.pop(dialogContext, controller.text),
            child: const Text('保存'),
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
    if (!_manager.supported) {
      return Scaffold(
        appBar: AppBar(title: const Text('离线语音包')),
        body: const Center(
          child: Padding(
            padding: EdgeInsets.all(24),
            child: Text('当前平台不支持端侧神经语音，请使用 Android / iOS 客户端。'),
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
            title: const Text('离线语音包'),
            actions: [
              IconButton(
                tooltip: '导入本地语音包',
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
                tooltip: '下载加速',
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
                  '语音模型不随安装包分发。下载后保存在本机，飞行模式下也能用神经语音朗读；'
                  '没有离线音频、也连不上服务器时自动使用这里选中的语音包。'
                  '支持导入 sherpa-onnx 的 .tar.bz2 / .zip 语音包。',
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
                        label: Text(filter.label),
                        selected: _filter == filter,
                        onSelected: (_) => setState(() => _filter = filter),
                      ),
                  ],
                ),
              ),
              if (entries.isEmpty)
                const Padding(
                  padding: EdgeInsets.all(24),
                  child: Center(child: Text('没有符合条件的语音包')),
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

  String _status() {
    final installed = entry.installed;
    switch (entry.phase) {
      case VoicePackPhase.downloading:
        final percent = entry.progress == null
            ? ''
            : ' ${(entry.progress! * 100).toStringAsFixed(0)}%';
        return '下载中$percent · ${sizeLabel(entry.received)} / ${sizeLabel(entry.total)}';
      case VoicePackPhase.verifying:
        return '正在校验 SHA256…';
      case VoicePackPhase.extracting:
        return '正在解包安装…';
      case VoicePackPhase.failed:
        return entry.error ?? '安装失败';
      case VoicePackPhase.idle:
        break;
    }
    if (installed == null) return '未安装 · ${sizeLabel(entry.spec.totalBytes)}';
    if (!installed.isReady) return '缺少 ${installed.missing.join('、')}，点击补全';
    final verified = installed.verified ? '已校验' : '未校验';
    return '已安装 · ${sizeLabel(installed.bytes)} · $verified';
  }

  @override
  Widget build(BuildContext context) {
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
                    entry.spec.name,
                    style: Theme.of(context).textTheme.titleMedium,
                  ),
                ),
                if (active && ready)
                  Chip(
                    label: const Text('当前使用'),
                    visualDensity: VisualDensity.compact,
                    backgroundColor: cs.primaryContainer,
                  ),
              ],
            ),
            if (entry.spec.tags.isNotEmpty)
              Padding(
                padding: const EdgeInsets.only(top: 4, bottom: 2),
                child: Wrap(
                  spacing: 6,
                  runSpacing: 4,
                  children: [for (final tag in entry.spec.tags) _Tag(tag)],
                ),
              ),
            if (entry.spec.description.isNotEmpty)
              Padding(
                padding: const EdgeInsets.only(top: 2),
                child: Text(entry.spec.description,
                    style: Theme.of(context).textTheme.bodySmall),
              ),
            const SizedBox(height: 6),
            Text(
              _status(),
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
                    label: const Text('暂停'),
                  )
                else if (!entry.busy && entry.builtin && !ready)
                  TextButton.icon(
                    onPressed: onDownload,
                    icon: const Icon(Icons.download_rounded),
                    label: Text(installed != null
                        ? '补全'
                        : failed
                            ? '重试'
                            : '下载'),
                  ),
                if (ready && !active)
                  TextButton.icon(
                    onPressed: onActivate,
                    icon: const Icon(Icons.check_circle_outline),
                    label: const Text('设为当前'),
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
                    label: const Text('试听'),
                  ),
                if (ready && onChooseSpeaker != null)
                  TextButton.icon(
                    onPressed: previewing ? null : onChooseSpeaker,
                    icon: const Icon(Icons.record_voice_over_outlined),
                    label: const Text('旁白音色'),
                  ),
                if (installed != null && !entry.busy)
                  TextButton.icon(
                    onPressed: onDelete,
                    icon: const Icon(Icons.delete_outline),
                    label: const Text('删除'),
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
