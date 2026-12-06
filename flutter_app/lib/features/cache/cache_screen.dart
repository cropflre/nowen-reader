import 'dart:async';

import 'package:flutter/foundation.dart' show kIsWeb;
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';

import '../../data/api/comic_api.dart';
import '../../data/providers/auth_provider.dart';
import '../../data/providers/server_route_provider.dart';
import '../../data/providers/server_branding_provider.dart';
import '../../widgets/server_logo.dart';
import '../../data/providers/cache_provider.dart';
import '../../data/services/cache_service.dart';
import '../../data/services/offline_library_service.dart';
import '../../l10n/app_localizations.dart';
import '../audiobook/offline/offline_audio_ui.dart';

class CacheScreen extends ConsumerStatefulWidget {
  const CacheScreen({super.key});

  @override
  ConsumerState<CacheScreen> createState() => _CacheScreenState();
}

class _CacheScreenState extends ConsumerState<CacheScreen> {
  Timer? _reconnectTimer;
  bool _checkingConnection = false;

  @override
  void initState() {
    super.initState();
    cacheService.init().then((_) {
      if (!mounted) return;
      ref.read(cacheEntriesProvider.notifier).refresh();
    });

    _reconnectTimer = Timer.periodic(
      const Duration(seconds: 30),
      (_) => _retryConnection(silent: true),
    );
  }

  @override
  void dispose() {
    _reconnectTimer?.cancel();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    final auth = ref.watch(authProvider);
    final branding = ref.watch(currentServerBrandingProvider);
    final entries = ref.watch(cacheEntriesProvider);
    final totalSize = ref.watch(totalCacheSizeProvider);
    final completed = entries.where((entry) => entry.isComplete).length;
    final downloading = entries
        .where((entry) => entry.status == CacheStatus.downloading)
        .length;

    return Scaffold(
      appBar: AppBar(
        title: Row(children: [
          ServerLogo(branding: branding, size: 30),
          const SizedBox(width: 8),
          Expanded(
              child: Text(
                  l10n.format(
                      'cache_title_with_brand', {'brand': branding.name}),
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis)),
        ]),
        actions: [
          IconButton(
            tooltip: l10n.translate('srv_settings_title'),
            onPressed: () => context.go('/server'),
            icon: const Icon(Icons.dns_rounded),
          ),
          if (entries.isNotEmpty)
            IconButton(
              tooltip: l10n.translate('cache_clear_all'),
              onPressed: _confirmClearAll,
              icon: const Icon(Icons.delete_sweep_rounded),
            ),
        ],
      ),
      body: Column(
        children: [
          if (auth.isOffline) _buildOfflineBanner(auth),
          _buildSummary(
            completed: completed,
            downloading: downloading,
            totalSize: totalSize,
          ),
          const _CacheSettingsCard(),
          Expanded(
            child: entries.isEmpty
                ? _buildEmptyState(auth.isOffline)
                : RefreshIndicator(
                    onRefresh: () async {
                      await cacheService.init();
                      ref.read(cacheEntriesProvider.notifier).refresh();
                      if (auth.isOffline) {
                        await _retryConnection(silent: true);
                      }
                    },
                    child: ListView.builder(
                      physics: const AlwaysScrollableScrollPhysics(),
                      padding: const EdgeInsets.fromLTRB(16, 8, 16, 24),
                      itemCount: entries.length,
                      itemBuilder: (context, index) {
                        final entry = entries[index];
                        return _CacheEntryCard(
                          entry: entry,
                          offline: auth.isOffline,
                          onOpen: entry.isNovel && entry.cachedPages > 0
                              ? () => _openNovel(entry)
                              : null,
                          onDelete: () => _deleteEntry(entry.comicId),
                          onPause: () => _pauseEntry(entry.comicId),
                          onResume: () => _resumeEntry(entry.comicId),
                          audio: entry.isNovel && !kIsWeb
                              ? OfflineAudioStatusRow(
                                  entry: entry,
                                  offline: auth.isOffline,
                                  onDownload: () => unawaited(
                                      downloadOfflineAudioFor(
                                          context, ref, entry)),
                                  onResume: () => unawaited(
                                      resumeOfflineAudioFor(
                                          context, ref, entry)),
                                  onDeleteAudio: () => unawaited(
                                      deleteOfflineAudioFor(
                                          context, ref, entry)),
                                )
                              : null,
                        );
                      },
                    ),
                  ),
          ),
        ],
      ),
    );
  }

  Widget _buildOfflineBanner(AuthState auth) {
    final colors = Theme.of(context).colorScheme;
    final l10n = AppLocalizations.of(context);
    return Container(
      width: double.infinity,
      padding: const EdgeInsets.fromLTRB(16, 10, 12, 10),
      color: colors.errorContainer,
      child: Row(
        children: [
          Icon(
            Icons.cloud_off_rounded,
            color: colors.onErrorContainer,
          ),
          const SizedBox(width: 10),
          Expanded(
            child: Text(
              '${l10n.translate('cache_offline_banner')}'
              '${auth.serverUrl.isEmpty ? '' : '\n${auth.serverUrl}'}',
              style: TextStyle(color: colors.onErrorContainer),
            ),
          ),
          TextButton(
            onPressed: _checkingConnection
                ? null
                : () => _retryConnection(silent: false),
            child: Text(_checkingConnection
                ? l10n.translate('cache_checking')
                : l10n.translate('cache_reconnect')),
          ),
        ],
      ),
    );
  }

  Widget _buildSummary({
    required int completed,
    required int downloading,
    required String totalSize,
  }) {
    final colors = Theme.of(context).colorScheme;
    final l10n = AppLocalizations.of(context);
    return Container(
      margin: const EdgeInsets.fromLTRB(16, 16, 16, 8),
      padding: const EdgeInsets.all(18),
      decoration: BoxDecoration(
        color: colors.primaryContainer,
        borderRadius: BorderRadius.circular(18),
      ),
      child: Row(
        children: [
          _SummaryItem(
            icon: Icons.download_done_rounded,
            label: l10n.translate('cache_summary_ready'),
            value: l10n.format('cache_books_count', {'count': completed}),
          ),
          const _SummaryDivider(),
          _SummaryItem(
            icon: Icons.downloading_rounded,
            label: l10n.translate('cache_summary_downloading'),
            value: l10n.format('cache_books_count', {'count': downloading}),
          ),
          const _SummaryDivider(),
          _SummaryItem(
            icon: Icons.storage_rounded,
            label: l10n.translate('cache_summary_storage'),
            value: totalSize,
          ),
        ],
      ),
    );
  }

  Widget _buildEmptyState(bool offline) {
    final colors = Theme.of(context).colorScheme;
    final l10n = AppLocalizations.of(context);
    return ListView(
      physics: const AlwaysScrollableScrollPhysics(),
      children: [
        SizedBox(height: MediaQuery.of(context).size.height * 0.16),
        Icon(
          offline ? Icons.cloud_off_rounded : Icons.cloud_download_outlined,
          size: 72,
          color: colors.onSurfaceVariant.withOpacity(0.25),
        ),
        const SizedBox(height: 16),
        Text(
          l10n.translate('cache_empty_title'),
          textAlign: TextAlign.center,
          style: Theme.of(context).textTheme.titleMedium,
        ),
        const SizedBox(height: 8),
        Text(
          offline
              ? l10n.translate('cache_empty_offline_hint')
              : l10n.translate('cache_empty_online_hint'),
          textAlign: TextAlign.center,
          style: TextStyle(color: colors.onSurfaceVariant),
        ),
        if (offline) ...[
          const SizedBox(height: 20),
          Center(
            child: OutlinedButton.icon(
              onPressed: () => context.go('/server'),
              icon: const Icon(Icons.settings_ethernet_rounded),
              label: Text(l10n.translate('cache_check_server')),
            ),
          ),
        ],
      ],
    );
  }

  void _openNovel(CacheEntry entry) {
    context.push(
      '/offline/novel/${Uri.encodeComponent(entry.comicId)}',
    );
  }

  Future<void> _retryConnection({required bool silent}) async {
    if (_checkingConnection || !mounted) return;
    final auth = ref.read(authProvider);
    if (!auth.isOffline || auth.serverUrl.isEmpty) return;

    setState(() => _checkingConnection = true);
    await ref.read(authProvider.notifier).checkAuth();
    if (!mounted) return;
    setState(() => _checkingConnection = false);

    final latest = ref.read(authProvider);
    if (latest.connectionStatus == ServerConnectionStatus.online) {
      if (latest.user != null) {
        await _syncOfflineProgress(latest.serverUrl);
        if (mounted) context.go('/');
      } else {
        context.go('/login');
      }
      return;
    }

    if (!silent) {
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(
          content: Text(
              AppLocalizations.of(context).translate('cache_still_offline')),
        ),
      );
    }
  }

  Future<void> _syncOfflineProgress(String serverUrl) async {
    final api = ref.read(comicApiProvider);
    final entries = ref.read(cacheEntriesProvider);
    final routeState = ref.read(serverRouteProvider);
    final routes = routeState.verification == ServerRouteVerification.verified
        ? routeState.config
        : ServerRouteConfig(primaryUrl: serverUrl);
    final normalizedServer = routes.canonicalUrl(serverUrl);

    for (final entry in entries.where((item) => item.isNovel)) {
      final manifest = await offlineLibraryService.getManifest(entry.comicId);
      final manifestServer =
          (manifest?.serverUrl ?? '').replaceAll(RegExp(r'/+$'), '');
      if (manifestServer.isNotEmpty &&
          routes.canonicalUrl(manifestServer) != normalizedServer) {
        continue;
      }

      final progress = await offlineLibraryService.loadProgress(
        entry.comicId,
        manifest?.serverUrl ?? serverUrl,
      );
      if (progress <= 0) continue;

      try {
        await api.updateProgress(entry.comicId, progress);
      } catch (_) {
        // 单本同步失败不阻断其余缓存和联网恢复。
      }
    }
  }

  Future<void> _deleteEntry(String comicId) async {
    final l10n = AppLocalizations.of(context);
    final confirmed = await showDialog<bool>(
      context: context,
      builder: (dialogContext) => AlertDialog(
        title: Text(l10n.translate('cache_delete_title')),
        content: Text(l10n.translate('cache_delete_confirm')),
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

    if (confirmed == true) {
      await ref.read(cacheEntriesProvider.notifier).deleteCache(comicId);
    }
  }

  Future<void> _pauseEntry(String comicId) async {
    await ref.read(cacheEntriesProvider.notifier).pauseDownload(comicId);
  }

  Future<void> _resumeEntry(String comicId) async {
    final auth = ref.read(authProvider);
    if (auth.isOffline) {
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(
          content: Text(AppLocalizations.of(context)
              .translate('cache_resume_need_server')),
        ),
      );
      return;
    }

    await ref.read(cacheEntriesProvider.notifier).resumeDownload(
          comicId: comicId,
          serverUrl: auth.serverUrl,
        );
  }

  Future<void> _confirmClearAll() async {
    final l10n = AppLocalizations.of(context);
    final confirmed = await showDialog<bool>(
      context: context,
      builder: (dialogContext) => AlertDialog(
        title: Text(l10n.translate('cache_clear_all')),
        content: Text(l10n.translate('cache_clear_all_confirm')),
        actions: [
          TextButton(
            onPressed: () => Navigator.pop(dialogContext, false),
            child: Text(l10n.cancel),
          ),
          FilledButton(
            onPressed: () => Navigator.pop(dialogContext, true),
            child: Text(l10n.translate('cache_clear_action')),
          ),
        ],
      ),
    );

    if (confirmed == true) {
      await ref.read(cacheEntriesProvider.notifier).clearAll();
    }
  }
}

class _CacheSettingsCard extends StatefulWidget {
  const _CacheSettingsCard();

  @override
  State<_CacheSettingsCard> createState() => _CacheSettingsCardState();
}

class _CacheSettingsCardState extends State<_CacheSettingsCard> {
  bool _wifiOnly = false;
  bool _loaded = false;

  @override
  void initState() {
    super.initState();
    _load();
  }

  Future<void> _load() async {
    await cacheService.init();
    if (!mounted) return;
    setState(() {
      _wifiOnly = cacheService.wifiOnly;
      _loaded = true;
    });
  }

  @override
  Widget build(BuildContext context) {
    if (!_loaded) return const SizedBox.shrink();
    final l10n = AppLocalizations.of(context);
    return Card(
      margin: const EdgeInsets.fromLTRB(16, 0, 16, 8),
      child: SwitchListTile(
        value: _wifiOnly,
        secondary: const Icon(Icons.wifi_rounded),
        title: Text(l10n.translate('cache_wifi_only')),
        subtitle: Text(l10n.translate('cache_wifi_only_desc')),
        onChanged: (value) async {
          setState(() => _wifiOnly = value);
          await cacheService.saveSettings(wifiOnly: value);
        },
      ),
    );
  }
}

class _CacheEntryCard extends StatelessWidget {
  final CacheEntry entry;
  final bool offline;
  final VoidCallback? onOpen;
  final VoidCallback onDelete;
  final VoidCallback onPause;
  final VoidCallback onResume;

  /// 小说的离线音频状态行（下载 / 暂停 / 仅清理音频）。
  final Widget? audio;

  const _CacheEntryCard({
    required this.entry,
    required this.offline,
    required this.onOpen,
    required this.onDelete,
    required this.onPause,
    required this.onResume,
    this.audio,
  });

  @override
  Widget build(BuildContext context) {
    final colors = Theme.of(context).colorScheme;
    final downloading = entry.status == CacheStatus.downloading;
    final paused = entry.status == CacheStatus.paused;
    final failed = entry.status == CacheStatus.failed;

    return Card(
      margin: const EdgeInsets.only(bottom: 10),
      clipBehavior: Clip.antiAlias,
      child: InkWell(
        onTap: onOpen,
        child: Padding(
          padding: const EdgeInsets.all(16),
          child: Column(
            children: [
              Row(
                children: [
                  CircleAvatar(
                    backgroundColor: entry.isNovel
                        ? Colors.orange.withOpacity(0.12)
                        : colors.primaryContainer,
                    child: Icon(
                      entry.isNovel
                          ? Icons.menu_book_rounded
                          : Icons.auto_stories_rounded,
                      color: entry.isNovel ? Colors.orange : colors.primary,
                    ),
                  ),
                  const SizedBox(width: 12),
                  Expanded(
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Text(
                          entry.title.isEmpty ? entry.comicId : entry.title,
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: const TextStyle(fontWeight: FontWeight.w600),
                        ),
                        const SizedBox(height: 4),
                        Row(
                          children: [
                            _StatusBadge(status: entry.status),
                            const SizedBox(width: 8),
                            Text(
                              '${entry.cachedPages}/${entry.totalPages} · '
                              '${_formatBytes(entry.totalBytes)}',
                              style: Theme.of(context).textTheme.bodySmall,
                            ),
                          ],
                        ),
                      ],
                    ),
                  ),
                  if (downloading)
                    IconButton(
                      tooltip:
                          AppLocalizations.of(context).translate('cache_pause'),
                      onPressed: onPause,
                      icon: const Icon(Icons.pause_rounded),
                    ),
                  if (paused || failed)
                    IconButton(
                      tooltip: offline
                          ? AppLocalizations.of(context)
                              .translate('oa_resume_online_tooltip')
                          : AppLocalizations.of(context)
                              .translate('cache_continue_download'),
                      onPressed: offline ? null : onResume,
                      icon: const Icon(Icons.play_arrow_rounded),
                    ),
                  IconButton(
                    tooltip: AppLocalizations.of(context).delete,
                    onPressed: onDelete,
                    icon: Icon(
                      Icons.delete_outline_rounded,
                      color: colors.error,
                    ),
                  ),
                ],
              ),
              if (!entry.isComplete || downloading) ...[
                const SizedBox(height: 12),
                LinearProgressIndicator(value: entry.progress),
              ],
              if (audio != null) ...[
                const SizedBox(height: 10),
                audio!,
              ],
              if (entry.isNovel && entry.cachedPages > 0) ...[
                const SizedBox(height: 12),
                SizedBox(
                  width: double.infinity,
                  child: FilledButton.tonalIcon(
                    onPressed: onOpen,
                    icon: const Icon(Icons.menu_book_rounded),
                    label: Text(
                      entry.isComplete
                          ? AppLocalizations.of(context)
                              .translate('cache_read_offline')
                          : AppLocalizations.of(context)
                              .translate('cache_read_cached_chapters'),
                    ),
                  ),
                ),
              ],
              if (failed && entry.errorMessage != null) ...[
                const SizedBox(height: 10),
                Align(
                  alignment: Alignment.centerLeft,
                  child: Text(
                    entry.errorMessage!,
                    maxLines: 2,
                    overflow: TextOverflow.ellipsis,
                    style: TextStyle(color: colors.error, fontSize: 12),
                  ),
                ),
              ],
            ],
          ),
        ),
      ),
    );
  }

  static String _formatBytes(int bytes) {
    if (bytes < 1024) return '${bytes}B';
    if (bytes < 1024 * 1024) {
      return '${(bytes / 1024).toStringAsFixed(1)}KB';
    }
    if (bytes < 1024 * 1024 * 1024) {
      return '${(bytes / 1024 / 1024).toStringAsFixed(1)}MB';
    }
    return '${(bytes / 1024 / 1024 / 1024).toStringAsFixed(2)}GB';
  }
}

class _StatusBadge extends StatelessWidget {
  final CacheStatus status;

  const _StatusBadge({required this.status});

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    final (label, color) = switch (status) {
      CacheStatus.cached => (
          l10n.translate('cache_status_cached'),
          Colors.green
        ),
      CacheStatus.downloading => (
          l10n.translate('cache_status_downloading'),
          Colors.blue
        ),
      CacheStatus.paused => (
          l10n.translate('cache_status_paused'),
          Colors.orange
        ),
      CacheStatus.failed => (l10n.translate('cache_status_failed'), Colors.red),
      CacheStatus.notCached => (
          l10n.translate('cache_status_not_cached'),
          Colors.grey
        ),
    };

    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 7, vertical: 2),
      decoration: BoxDecoration(
        color: color.withOpacity(0.12),
        borderRadius: BorderRadius.circular(5),
      ),
      child: Text(
        label,
        style: TextStyle(
          color: color,
          fontSize: 10,
          fontWeight: FontWeight.w600,
        ),
      ),
    );
  }
}

class _SummaryItem extends StatelessWidget {
  final IconData icon;
  final String label;
  final String value;

  const _SummaryItem({
    required this.icon,
    required this.label,
    required this.value,
  });

  @override
  Widget build(BuildContext context) {
    final colors = Theme.of(context).colorScheme;
    return Expanded(
      child: Column(
        children: [
          Icon(icon, color: colors.onPrimaryContainer),
          const SizedBox(height: 6),
          Text(
            value,
            style: TextStyle(
              color: colors.onPrimaryContainer,
              fontWeight: FontWeight.w700,
            ),
          ),
          Text(
            label,
            style: TextStyle(
              color: colors.onPrimaryContainer.withOpacity(0.7),
              fontSize: 11,
            ),
          ),
        ],
      ),
    );
  }
}

class _SummaryDivider extends StatelessWidget {
  const _SummaryDivider();

  @override
  Widget build(BuildContext context) {
    return Container(
      width: 1,
      height: 44,
      color: Theme.of(context).colorScheme.onPrimaryContainer.withOpacity(0.18),
    );
  }
}
