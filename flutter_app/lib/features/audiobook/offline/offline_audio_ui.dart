import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../data/api/api_client.dart';
import '../../../data/providers/auth_provider.dart';
import '../../../data/providers/cache_provider.dart';
import '../../../data/providers/server_route_provider.dart';
import '../../../data/services/cache_service.dart';
import '../../../data/services/offline_library_service.dart';
import '../audiobook_preferences.dart';
import '../engine/server_neural_engine.dart';
import 'offline_audio_pack.dart';

/// 离线下载方式的选择结果：[plan] 为 null 表示「仅文本」。
typedef OfflineDownloadChoice = ({OfflineAudioPlan? plan});

/// 离线下载方式：仅文本（默认）/ 文本 + 音频（后续 10 章 / 后续 30 章 / 全书）。
/// [audioOnly] 为真时用于给已缓存的书补充音频（不显示「仅文本」）。
Future<OfflineDownloadChoice?> showOfflineDownloadSheet(
  BuildContext context, {
  required ApiClient apiClient,
  required int totalChapters,
  int fromChapter = 0,
  bool audioOnly = false,
}) {
  return showModalBottomSheet<OfflineDownloadChoice>(
    context: context,
    showDragHandle: true,
    useSafeArea: true,
    isScrollControlled: true,
    builder: (sheetContext) => _OfflineDownloadSheet(
      apiClient: apiClient,
      totalChapters: totalChapters,
      fromChapter: fromChapter,
      audioOnly: audioOnly,
    ),
  );
}

class _OfflineDownloadSheet extends StatefulWidget {
  const _OfflineDownloadSheet({
    required this.apiClient,
    required this.totalChapters,
    required this.fromChapter,
    required this.audioOnly,
  });

  final ApiClient apiClient;
  final int totalChapters;
  final int fromChapter;
  final bool audioOnly;

  @override
  State<_OfflineDownloadSheet> createState() => _OfflineDownloadSheetState();
}

class _OfflineDownloadSheetState extends State<_OfflineDownloadSheet> {
  late String _mode;
  ServerTtsStatus? _status;

  @override
  void initState() {
    super.initState();
    _mode = widget.audioOnly ? OfflineAudioPlan.modeNext10 : 'text';
    unawaited(ServerNeuralEngine.fetchStatus(widget.apiClient.dio).then((status) {
      if (mounted) setState(() => _status = status);
    }));
  }

  bool get _audioAvailable => _status?.canUse ?? false;

  String _audioHint() {
    final status = _status;
    if (status == null) return '正在检测服务器语音合成…';
    if (!status.reachable) return '无法连接服务器';
    if (!status.enabled) return '服务器未开启语音合成，暂不能下载音频';
    if (!status.canUse) return '当前账号无权使用服务器语音合成';
    return '音频由服务器神经语音生成，约 3–5 MB/章，可在离线书架单独清理';
  }

  int _count(String mode) => switch (mode) {
        OfflineAudioPlan.modeNext10 => 10,
        OfflineAudioPlan.modeNext30 => 30,
        _ => widget.totalChapters,
      };

  Future<void> _confirm() async {
    if (_mode == 'text') {
      Navigator.pop(context, (plan: null));
      return;
    }
    final preferences = await AudioBookPreferences.load();
    if (!mounted) return;
    Navigator.pop(context, (
      plan: OfflineAudioPlan.forMode(
        _mode,
        fromChapter: widget.fromChapter,
        totalChapters: widget.totalChapters,
        multiVoice: preferences.multiVoice,
      ),
    ));
  }

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final remaining = (widget.totalChapters - widget.fromChapter)
        .clamp(0, widget.totalChapters);
    final options = <(String, String, String?)>[
      if (!widget.audioOnly) ('text', '仅文本（默认）', '下载章节文字，离线阅读和系统/端侧语音朗读'),
      (
        OfflineAudioPlan.modeNext10,
        '文本 + 音频：后续 10 章',
        '从第 ${widget.fromChapter + 1} 章起 ${_count(OfflineAudioPlan.modeNext10).clamp(0, remaining)} 章'
      ),
      (
        OfflineAudioPlan.modeNext30,
        '文本 + 音频：后续 30 章',
        '从第 ${widget.fromChapter + 1} 章起 ${_count(OfflineAudioPlan.modeNext30).clamp(0, remaining)} 章'
      ),
      (OfflineAudioPlan.modeAll, '文本 + 音频：全书', '共 ${widget.totalChapters} 章，耗时较长'),
    ];
    return Padding(
      padding: const EdgeInsets.fromLTRB(8, 0, 8, 16),
      child: Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: 16),
            child: Text(widget.audioOnly ? '下载离线音频' : '离线下载',
                style: theme.textTheme.titleMedium),
          ),
          RadioGroup<String>(
            groupValue: _mode,
            onChanged: (value) {
              if (value != null) setState(() => _mode = value);
            },
            child: Column(
              children: [
                for (final (value, title, subtitle) in options)
                  RadioListTile<String>(
                    value: value,
                    enabled: value == 'text' || _audioAvailable,
                    title: Text(title),
                    subtitle: subtitle == null ? null : Text(subtitle),
                  ),
              ],
            ),
          ),
          Padding(
            padding: const EdgeInsets.fromLTRB(16, 0, 16, 12),
            child: Row(
              children: [
                if (_status == null)
                  const Padding(
                    padding: EdgeInsets.only(right: 8),
                    child: SizedBox(
                      width: 12,
                      height: 12,
                      child: CircularProgressIndicator(strokeWidth: 2),
                    ),
                  ),
                Expanded(
                  child: Text(_audioHint(), style: theme.textTheme.bodySmall),
                ),
              ],
            ),
          ),
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: 16),
            child: Row(
              mainAxisAlignment: MainAxisAlignment.end,
              children: [
                TextButton(
                  onPressed: () => Navigator.pop(context),
                  child: const Text('取消'),
                ),
                const SizedBox(width: 8),
                FilledButton(
                  onPressed: _mode != 'text' && !_audioAvailable
                      ? null
                      : () => unawaited(_confirm()),
                  child: const Text('开始下载'),
                ),
              ],
            ),
          ),
        ],
      ),
    );
  }
}

/// 保存音频计划并在后台开始下载。
Future<void> startOfflineAudioDownload({
  required ApiClient apiClient,
  required String comicId,
  required OfflineAudioPlan plan,
}) async {
  await offlineLibraryService.setAudioPlan(comicId, plan);
  unawaited(OfflineAudioPackService.instance.start(
    dio: apiClient.dio,
    serverUrl: apiClient.baseUrl,
    comicId: comicId,
    plan: plan,
  ));
}

/// 继续上次的音频计划（暂停、失败或重启应用后）。
Future<bool> resumeOfflineAudioDownload({
  required ApiClient apiClient,
  required String comicId,
}) async {
  final manifest = await offlineLibraryService.getManifest(comicId);
  final plan = manifest?.audio;
  if (plan == null) return false;
  unawaited(OfflineAudioPackService.instance.start(
    dio: apiClient.dio,
    serverUrl: apiClient.baseUrl,
    comicId: comicId,
    plan: plan,
  ));
  return true;
}

String formatOfflineAudioBytes(int bytes) {
  if (bytes < 1024 * 1024) return '${(bytes / 1024).toStringAsFixed(0)}KB';
  if (bytes < 1024 * 1024 * 1024) {
    return '${(bytes / 1024 / 1024).toStringAsFixed(1)}MB';
  }
  return '${(bytes / 1024 / 1024 / 1024).toStringAsFixed(2)}GB';
}

/// 离线音频状态行：进度、暂停/继续、下载、仅清理音频。
class OfflineAudioStatusRow extends StatelessWidget {
  const OfflineAudioStatusRow({
    super.key,
    required this.entry,
    required this.offline,
    required this.onDownload,
    required this.onResume,
    required this.onDeleteAudio,
  });

  final CacheEntry entry;
  final bool offline;
  final VoidCallback onDownload;
  final VoidCallback onResume;
  final VoidCallback onDeleteAudio;

  @override
  Widget build(BuildContext context) {
    final service = OfflineAudioPackService.instance;
    return ListenableBuilder(
      listenable: service,
      builder: (context, _) {
        final theme = Theme.of(context);
        final job = service.job(entry.comicId);
        final running = job?.state == OfflineAudioJobState.running;
        final hasAudio = entry.audioChapters > 0 || entry.audioBytes > 0;
        final String text;
        if (running) {
          final chapter = job!.currentChapter >= 0
              ? ' · 第 ${job.currentChapter + 1} 章 ${job.segmentsDone}/${job.segmentsTotal}'
              : '';
          text = '音频下载中 ${job.chaptersDone}/${job.chaptersTotal} 章$chapter';
        } else if (job?.state == OfflineAudioJobState.failed) {
          text = job!.error ?? '音频下载失败';
        } else if (hasAudio) {
          text = '离线音频 ${entry.audioChapters} 章 · '
              '${formatOfflineAudioBytes(entry.audioBytes)}'
              '${job?.state == OfflineAudioJobState.paused ? ' · 已暂停' : ''}';
        } else {
          text = '无离线音频';
        }
        return Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            Row(
              children: [
                Icon(Icons.headphones_rounded,
                    size: 16, color: theme.colorScheme.onSurfaceVariant),
                const SizedBox(width: 6),
                Expanded(
                  child: Text(
                    text,
                    maxLines: 2,
                    overflow: TextOverflow.ellipsis,
                    style: theme.textTheme.bodySmall?.copyWith(
                      color: job?.state == OfflineAudioJobState.failed
                          ? theme.colorScheme.error
                          : null,
                    ),
                  ),
                ),
                if (running)
                  IconButton(
                    tooltip: '暂停音频下载',
                    visualDensity: VisualDensity.compact,
                    onPressed: () => service.pause(entry.comicId),
                    icon: const Icon(Icons.pause_rounded, size: 20),
                  )
                else ...[
                  if (job?.state == OfflineAudioJobState.paused ||
                      job?.state == OfflineAudioJobState.failed)
                    IconButton(
                      tooltip: offline ? '联网后继续' : '继续下载音频',
                      visualDensity: VisualDensity.compact,
                      onPressed: offline ? null : onResume,
                      icon: const Icon(Icons.play_arrow_rounded, size: 20),
                    ),
                  IconButton(
                    tooltip: '下载离线音频',
                    visualDensity: VisualDensity.compact,
                    onPressed: offline ? null : onDownload,
                    icon: const Icon(Icons.library_music_outlined, size: 20),
                  ),
                  if (hasAudio)
                    IconButton(
                      tooltip: '仅清理音频',
                      visualDensity: VisualDensity.compact,
                      onPressed: onDeleteAudio,
                      icon: Icon(Icons.music_off_outlined,
                          size: 20, color: theme.colorScheme.error),
                    ),
                ],
              ],
            ),
            if (running)
              Padding(
                padding: const EdgeInsets.only(top: 4),
                child: LinearProgressIndicator(value: job!.progress),
              ),
          ],
        );
      },
    );
  }
}

/// 「仅清理音频」确认。
Future<bool> confirmDeleteOfflineAudio(BuildContext context, String title) async {
  final confirmed = await showDialog<bool>(
    context: context,
    builder: (dialogContext) => AlertDialog(
      title: const Text('清理离线音频'),
      content: Text('只删除《$title》的离线音频，保留文字缓存和阅读进度。'),
      actions: [
        TextButton(
          onPressed: () => Navigator.pop(dialogContext, false),
          child: const Text('取消'),
        ),
        FilledButton(
          onPressed: () => Navigator.pop(dialogContext, true),
          child: const Text('清理'),
        ),
      ],
    ),
  );
  return confirmed == true;
}

// ============================================================
// 详情页与离线书架共用的操作
// ============================================================

/// 这本书的离线清单是否来自当前服务器（音频必须从同一服务器下载）。
Future<bool> offlineBookFromCurrentServer(WidgetRef ref, String comicId) async {
  final serverUrl = ref.read(authProvider).serverUrl;
  if (serverUrl.isEmpty) return false;
  final manifest = await offlineLibraryService.getManifest(comicId);
  final manifestServer =
      (manifest?.serverUrl ?? '').replaceAll(RegExp(r'/+$'), '');
  if (manifestServer.isEmpty) return true;
  final routeState = ref.read(serverRouteProvider);
  final routes = routeState.verification == ServerRouteVerification.verified
      ? routeState.config
      : ServerRouteConfig(primaryUrl: serverUrl);
  return routes.canonicalUrl(manifestServer) == routes.canonicalUrl(serverUrl);
}

void _showSnack(BuildContext context, String message) {
  ScaffoldMessenger.maybeOf(context)
      ?.showSnackBar(SnackBar(content: Text(message)));
}

Future<bool> _canTalkToServer(
    BuildContext context, WidgetRef ref, String comicId) async {
  if (ref.read(authProvider).isOffline) {
    _showSnack(context, '下载音频需要连接服务器');
    return false;
  }
  if (!await offlineBookFromCurrentServer(ref, comicId)) {
    if (context.mounted) {
      _showSnack(context, '这本书缓存自其他服务器，切换到该服务器后再下载音频');
    }
    return false;
  }
  return context.mounted;
}

/// 为已缓存（或正在缓存）的小说补充离线音频。[fromChapter] 为空时从离线进度开始。
Future<void> downloadOfflineAudioFor(
  BuildContext context,
  WidgetRef ref,
  CacheEntry entry, {
  int? fromChapter,
}) async {
  if (entry.totalPages <= 0) return;
  if (!await _canTalkToServer(context, ref, entry.comicId)) return;
  var start = fromChapter;
  if (start == null) {
    final manifest = await offlineLibraryService.getManifest(entry.comicId);
    start = await offlineLibraryService.loadProgress(
      entry.comicId,
      manifest?.serverUrl ?? ref.read(authProvider).serverUrl,
    );
  }
  if (!context.mounted) return;
  final apiClient = ref.read(apiClientProvider);
  final choice = await showOfflineDownloadSheet(
    context,
    apiClient: apiClient,
    totalChapters: entry.totalPages,
    fromChapter: start.clamp(0, entry.totalPages - 1),
    audioOnly: true,
  );
  final plan = choice?.plan;
  if (plan == null) return;
  await startOfflineAudioDownload(
    apiClient: apiClient,
    comicId: entry.comicId,
    plan: plan,
  );
}

/// 继续上次的音频计划；没有计划时改为选择下载范围。
Future<void> resumeOfflineAudioFor(
  BuildContext context,
  WidgetRef ref,
  CacheEntry entry,
) async {
  if (!await _canTalkToServer(context, ref, entry.comicId)) return;
  final resumed = await resumeOfflineAudioDownload(
    apiClient: ref.read(apiClientProvider),
    comicId: entry.comicId,
  );
  if (!resumed && context.mounted) {
    await downloadOfflineAudioFor(context, ref, entry);
  }
}

/// 仅清理音频：保留文字缓存与阅读进度。
Future<void> deleteOfflineAudioFor(
  BuildContext context,
  WidgetRef ref,
  CacheEntry entry,
) async {
  final title = entry.title.isEmpty ? entry.comicId : entry.title;
  if (!await confirmDeleteOfflineAudio(context, title)) return;
  await OfflineAudioPackService.instance.deleteAudio(entry.comicId);
  ref.read(cacheEntriesProvider.notifier).refresh();
}
