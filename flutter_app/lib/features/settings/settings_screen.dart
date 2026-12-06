import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';

import '../../app/nowen_tokens.dart';
import '../../data/api/comic_api.dart';
import '../../data/providers/app_version_provider.dart';
import '../../data/providers/auth_provider.dart';
import '../../data/providers/cache_provider.dart';
import '../../data/providers/server_branding_provider.dart';
import '../../data/providers/server_route_provider.dart';
import '../../data/providers/theme_provider.dart';
import '../../data/services/cache_service.dart';
import '../../l10n/app_localizations.dart';
import '../../widgets/animations.dart';
import '../../widgets/nowen_ui.dart';
import '../../widgets/server_logo.dart';
import '../metadata/metadata_screen.dart';
import '../shell/app_shell.dart';

/// 设置与个人中心 — NOWEN 灵动主题切换中心 + 呼吸服务器状态卡
class SettingsScreen extends ConsumerWidget {
  const SettingsScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final t = NowenTokens.of(context);
    final authState = ref.watch(authProvider);
    final user = authState.user;
    final l10n = AppLocalizations.of(context);
    final isAdmin = user?.isAdmin ?? false;
    final routes = ref.watch(serverRouteProvider);
    final branding = ref.watch(currentServerBrandingProvider);
    final themeSettings = ref.watch(nowenThemeProvider);

    final latency = routes.latencies[routes.activeUrl];
    final routeLabel =
        routes.activeUrl == routes.config.backupUrl ? '备用线路' : '主线路';
    final latencyLabel = routes.measuring
        ? '测速中…'
        : latency != null
            ? '${latency.ceil().clamp(1, 999999)} ms'
            : routes.latencies.containsKey(routes.activeUrl)
                ? '不可达'
                : '未检测';
    final latencyDotColor = routes.measuring
        ? t.info
        : latency != null
            ? (latency < 200 ? t.success : t.warning)
            : routes.latencies.containsKey(routes.activeUrl)
                ? t.danger
                : t.textMuted;

    final serverSubtitle = routes.activeUrl.isEmpty
        ? '地址、线路与服务器列表'
        : '$routeLabel · $latencyLabel';

    final palettes =
        t.isDark ? NowenTokens.darkPalettes : NowenTokens.lightPalettes;
    final activePalette =
        t.isDark ? themeSettings.darkPalette : themeSettings.lightPalette;

    return Scaffold(
      backgroundColor: Colors.transparent,
      body: NowenBackdrop(
        child: SafeArea(
          bottom: false,
          child: ListView(
            padding:
                const EdgeInsets.fromLTRB(16, 10, 16, AppShell.dockClearance),
            children: [
              // ─── 顶部标题 ───
              Padding(
                padding: const EdgeInsets.fromLTRB(2, 0, 2, 14),
                child: Row(
                  children: [
                    Text(
                      l10n.settings,
                      style: TextStyle(
                        fontSize: 22,
                        fontWeight: FontWeight.w800,
                        color: t.textPrimary,
                        letterSpacing: -0.4,
                      ),
                    ),
                    const Spacer(),
                    Container(
                      padding: const EdgeInsets.symmetric(
                          horizontal: 10, vertical: 5),
                      decoration: BoxDecoration(
                        color: t.glass,
                        borderRadius: BorderRadius.circular(NowenRadius.pill),
                        border: Border.all(color: t.glassBorder),
                      ),
                      child: Row(
                        mainAxisSize: MainAxisSize.min,
                        children: [
                          NowenBreathingDot(color: latencyDotColor, size: 6),
                          const SizedBox(width: 6),
                          Text(
                            latencyLabel,
                            style: TextStyle(
                              fontSize: 11,
                              fontWeight: FontWeight.w700,
                              color: t.textSecondary,
                              fontFeatures: const [
                                FontFeature.tabularFigures()
                              ],
                            ),
                          ),
                        ],
                      ),
                    ),
                  ],
                ),
              ),

              // ─── 灵动个人名片 Hero 卡 ───
              if (user != null)
                SlideAndFade(
                  delay: const Duration(milliseconds: 60),
                  child: Container(
                    padding: const EdgeInsets.all(20),
                    decoration: BoxDecoration(
                      gradient: t.energyGradient,
                      borderRadius: BorderRadius.circular(NowenRadius.shell),
                      boxShadow: [
                        BoxShadow(
                          color: t.primary
                              .withValues(alpha: t.isDark ? 0.36 : 0.26),
                          blurRadius: 22,
                          offset: const Offset(0, 10),
                        ),
                      ],
                    ),
                    child: Stack(
                      clipBehavior: Clip.none,
                      children: [
                        Positioned(
                          right: -18,
                          top: -24,
                          child: Container(
                            width: 96,
                            height: 96,
                            decoration: BoxDecoration(
                              shape: BoxShape.circle,
                              color: Colors.white.withValues(alpha: 0.14),
                            ),
                          ),
                        ),
                        Positioned(
                          right: 40,
                          bottom: -34,
                          child: Container(
                            width: 64,
                            height: 64,
                            decoration: BoxDecoration(
                              shape: BoxShape.circle,
                              color: Colors.white.withValues(alpha: 0.10),
                            ),
                          ),
                        ),
                        Row(
                          children: [
                            Container(
                              width: 56,
                              height: 56,
                              decoration: BoxDecoration(
                                color: Colors.white.withValues(alpha: 0.22),
                                borderRadius: BorderRadius.circular(18),
                                border: Border.all(
                                  color: Colors.white.withValues(alpha: 0.32),
                                  width: 1.2,
                                ),
                              ),
                              child: Center(
                                child: Text(
                                  user.nickname.isNotEmpty
                                      ? user.nickname[0].toUpperCase()
                                      : user.username[0].toUpperCase(),
                                  style: const TextStyle(
                                    color: Colors.white,
                                    fontSize: 24,
                                    fontWeight: FontWeight.w800,
                                  ),
                                ),
                              ),
                            ),
                            const SizedBox(width: 16),
                            Expanded(
                              child: Column(
                                crossAxisAlignment: CrossAxisAlignment.start,
                                children: [
                                  Text(
                                    user.nickname.isNotEmpty
                                        ? user.nickname
                                        : user.username,
                                    maxLines: 1,
                                    overflow: TextOverflow.ellipsis,
                                    style: const TextStyle(
                                      color: Colors.white,
                                      fontSize: 19,
                                      fontWeight: FontWeight.w800,
                                      letterSpacing: -0.3,
                                    ),
                                  ),
                                  const SizedBox(height: 6),
                                  Wrap(
                                    spacing: 6,
                                    runSpacing: 4,
                                    children: [
                                      _HeroBadge(text: '@${user.username}'),
                                      _HeroBadge(
                                        text: user.isAdmin
                                            ? l10n.admin
                                            : l10n.user,
                                      ),
                                    ],
                                  ),
                                ],
                              ),
                            ),
                          ],
                        ),
                      ],
                    ),
                  ),
                ),

              const SizedBox(height: 18),

              // ─── NOWEN 外观与俏皮色板切换卡 ───
              SlideAndFade(
                delay: const Duration(milliseconds: 110),
                child: NowenGlassCard(
                  radius: NowenRadius.card,
                  padding: const EdgeInsets.all(16),
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      NowenSectionHeader(
                        title: '外观与主题',
                        icon: Icons.palette_rounded,
                        badge: activePalette.displayName,
                      ),
                      const SizedBox(height: 14),
                      NowenSegmentedCapsule(
                        items: const [
                          NowenSegmentItem(
                            icon: Icons.brightness_auto_rounded,
                            label: '跟随系统',
                          ),
                          NowenSegmentItem(
                            icon: Icons.wb_sunny_rounded,
                            label: '白昼',
                          ),
                          NowenSegmentItem(
                            icon: Icons.nights_stay_rounded,
                            label: '深空',
                          ),
                        ],
                        selectedIndex: switch (themeSettings.themeMode) {
                          ThemeMode.system => 0,
                          ThemeMode.light => 1,
                          ThemeMode.dark => 2,
                        },
                        onChanged: (idx) {
                          final mode = switch (idx) {
                            1 => ThemeMode.light,
                            2 => ThemeMode.dark,
                            _ => ThemeMode.system,
                          };
                          ref
                              .read(nowenThemeProvider.notifier)
                              .setThemeMode(mode);
                        },
                      ),
                      const SizedBox(height: 14),
                      Row(
                        mainAxisAlignment: MainAxisAlignment.spaceBetween,
                        children: [
                          for (final palette in palettes)
                            _PaletteSwatchButton(
                              palette: palette,
                              selected: palette == activePalette,
                              onTap: () {
                                HapticFeedback.selectionClick();
                                ref
                                    .read(nowenThemeProvider.notifier)
                                    .setPalette(palette);
                              },
                            ),
                        ],
                      ),
                    ],
                  ),
                ),
              ),

              const SizedBox(height: 18),

              // ─── 服务器 ───
              SlideAndFade(
                delay: const Duration(milliseconds: 160),
                child: _SettingsGroup(
                  children: [
                    _SettingsTile(
                      icon: Icons.dns_outlined,
                      iconColor: t.primary,
                      leading: ServerLogo(branding: branding, size: 36),
                      title: branding.name,
                      subtitle: routes.activeUrl.isEmpty
                          ? serverSubtitle
                          : '${routes.activeUrl} · $serverSubtitle',
                      onTap: () => context.push('/settings/server'),
                    ),
                  ],
                ),
              ),

              const SizedBox(height: 22),

              // ─── 数据管理 ───
              _SectionHeader(title: l10n.dataManagement),
              const SizedBox(height: 8),
              _SettingsGroup(
                children: [
                  _SettingsTile(
                    icon: Icons.favorite_rounded,
                    iconColor: const Color(0xFFFF6B6B),
                    title: l10n.favorites,
                    subtitle: '查看和管理收藏的书籍',
                    onTap: () => context.push('/favorites'),
                  ),
                  _SettingsTile(
                    icon: Icons.collections_bookmark_rounded,
                    iconColor: t.accent,
                    title: '合集管理',
                    subtitle: '管理系列分组与合集',
                    onTap: () => context.push('/collections'),
                  ),
                  const _OfflineCacheTile(),
                  _SettingsTile(
                    icon: Icons.headphones_rounded,
                    iconColor: const Color(0xFFF97316),
                    title: l10n.translate('audiobook_settings'),
                    subtitle: l10n.translate('audiobook_settings_desc'),
                    onTap: () => context.push('/settings/audiobook'),
                  ),
                  if (isAdmin)
                    _SettingsTile(
                      icon: Icons.label_rounded,
                      iconColor: const Color(0xFFF59E0B),
                      title: l10n.tagManager,
                      subtitle: '管理标签和分类',
                      onTap: () => context.push('/tag-manager'),
                    ),
                ],
              ),

              // ─── 管理员工具 ───
              if (isAdmin) ...[
                const SizedBox(height: 22),
                const _SectionHeader(title: '管理工具'),
                const SizedBox(height: 8),
                _SettingsGroup(
                  children: [
                    _ScanLibraryTile(ref: ref),
                    _SettingsTile(
                      icon: Icons.auto_fix_high_rounded,
                      iconColor: const Color(0xFFA855F7),
                      title: l10n.batchScrapeMetadata,
                      subtitle: l10n.batchScrapeDesc,
                      onTap: () {
                        showDialog(
                          context: context,
                          builder: (_) => const BatchMetadataDialog(),
                        );
                      },
                    ),
                    _SettingsTile(
                      icon: Icons.cloud_upload_rounded,
                      iconColor: const Color(0xFF3B82F6),
                      title: '上传文件',
                      subtitle: '上传漫画/小说到书库',
                      onTap: () => context.push('/upload'),
                    ),
                    _SettingsTile(
                      icon: Icons.auto_awesome_rounded,
                      iconColor: const Color(0xFF8B5CF6),
                      title: '扫描规则',
                      subtitle: 'AI 智能识别 + 虚拟归类',
                      onTap: () => context.push('/scan-rules'),
                    ),
                    _SettingsTile(
                      icon: Icons.account_tree_rounded,
                      iconColor: const Color(0xFF14B8A6),
                      title: '文件夹统计',
                      subtitle: '查看文件夹层级结构与统计',
                      onTap: () => context.push('/folder-tree-stats'),
                    ),
                    _SettingsTile(
                      icon: Icons.settings_applications_rounded,
                      iconColor: const Color(0xFF6366F1),
                      title: '站点设置',
                      subtitle: '电子书类型识别策略等',
                      onTap: () => context.push('/site-settings'),
                    ),
                  ],
                ),
              ],

              const SizedBox(height: 22),

              // ─── 关于 ───
              _SectionHeader(title: l10n.about),
              const SizedBox(height: 8),
              _SettingsGroup(
                children: [
                  _SettingsTile(
                    icon: Icons.info_outline_rounded,
                    iconColor: t.textSecondary,
                    title: l10n.version,
                    subtitle: ref.watch(appVersionProvider).when(
                          data: (version) => version,
                          loading: () => '…',
                          error: (_, __) => '暂时无法读取版本',
                        ),
                    showArrow: false,
                  ),
                  _SettingsTile(
                    icon: Icons.auto_stories_rounded,
                    iconColor: t.primary,
                    title: 'NowenReader',
                    subtitle: '漫画/小说阅读器',
                    showArrow: false,
                  ),
                ],
              ),

              const SizedBox(height: 22),

              // ─── 退出登录 ───
              _SettingsGroup(
                children: [
                  _SettingsTile(
                    icon: Icons.logout_rounded,
                    iconColor: t.danger,
                    title: l10n.logout,
                    titleColor: t.danger,
                    onTap: () async {
                      final confirm = await showDialog<bool>(
                        context: context,
                        builder: (ctx) => AlertDialog(
                          title: Text(l10n.logout),
                          content: Text(l10n.logoutConfirm),
                          actions: [
                            TextButton(
                              onPressed: () => Navigator.pop(ctx, false),
                              child: Text(l10n.cancel),
                            ),
                            FilledButton(
                              onPressed: () => Navigator.pop(ctx, true),
                              style: FilledButton.styleFrom(
                                backgroundColor: t.danger,
                              ),
                              child: Text(l10n.logout),
                            ),
                          ],
                        ),
                      );
                      if (confirm == true) {
                        await ref.read(authProvider.notifier).logout();
                        if (context.mounted) context.go('/login');
                      }
                    },
                  ),
                ],
              ),

              const SizedBox(height: 16),
            ],
          ),
        ),
      ),
    );
  }
}

class _HeroBadge extends StatelessWidget {
  final String text;
  const _HeroBadge({required this.text});

  @override
  Widget build(BuildContext context) {
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 9, vertical: 3),
      decoration: BoxDecoration(
        color: Colors.white.withValues(alpha: 0.20),
        borderRadius: BorderRadius.circular(NowenRadius.pill),
      ),
      child: Text(
        text,
        style: const TextStyle(
          color: Colors.white,
          fontSize: 11.5,
          fontWeight: FontWeight.w600,
        ),
      ),
    );
  }
}

class _PaletteSwatchButton extends StatelessWidget {
  final NowenPaletteId palette;
  final bool selected;
  final VoidCallback onTap;

  const _PaletteSwatchButton({
    required this.palette,
    required this.selected,
    required this.onTap,
  });

  @override
  Widget build(BuildContext context) {
    final t = NowenTokens.of(context);
    final pTokens = palette.tokens;

    return NowenBouncyTap(
      onTap: onTap,
      scaleDown: 0.88,
      child: Column(
        children: [
          AnimatedContainer(
            duration: const Duration(milliseconds: 260),
            curve: NowenMotion.playful,
            width: selected ? 44 : 38,
            height: selected ? 44 : 38,
            decoration: BoxDecoration(
              gradient: LinearGradient(
                begin: Alignment.topLeft,
                end: Alignment.bottomRight,
                colors: [pTokens.primary, pTokens.accent],
              ),
              shape: BoxShape.circle,
              border: Border.all(
                color: selected
                    ? Colors.white
                    : pTokens.primary.withValues(alpha: 0.25),
                width: selected ? 2.5 : 1,
              ),
              boxShadow: selected
                  ? [
                      BoxShadow(
                        color: pTokens.primary.withValues(alpha: 0.45),
                        blurRadius: 12,
                        offset: const Offset(0, 4),
                      ),
                    ]
                  : null,
            ),
            child: selected
                ? const Icon(Icons.check_rounded, color: Colors.white, size: 20)
                : null,
          ),
          const SizedBox(height: 6),
          Text(
            palette.displayName.substring(0, 2),
            style: TextStyle(
              fontSize: 11,
              fontWeight: selected ? FontWeight.w700 : FontWeight.w500,
              color: selected ? t.primary : t.textMuted,
            ),
          ),
        ],
      ),
    );
  }
}

/// 区域标题
class _SectionHeader extends StatelessWidget {
  final String title;
  const _SectionHeader({required this.title});

  @override
  Widget build(BuildContext context) {
    final t = NowenTokens.of(context);
    return Padding(
      padding: const EdgeInsets.only(left: 6),
      child: Text(
        title,
        style: TextStyle(
          fontSize: 12.5,
          fontWeight: FontWeight.w700,
          color: t.textMuted,
          letterSpacing: 0.4,
        ),
      ),
    );
  }
}

/// 设置项分组玻璃容器
class _SettingsGroup extends StatelessWidget {
  final List<Widget> children;
  const _SettingsGroup({required this.children});

  @override
  Widget build(BuildContext context) {
    final t = NowenTokens.of(context);
    return NowenGlassCard(
      radius: NowenRadius.card,
      child: Column(
        children: [
          for (int i = 0; i < children.length; i++) ...[
            children[i],
            if (i < children.length - 1)
              Divider(
                height: 0.8,
                indent: 62,
                endIndent: 16,
                color: t.borderLight,
              ),
          ],
        ],
      ),
    );
  }
}

/// 设置项（彩色图标井 + 清晰层次）
class _SettingsTile extends StatelessWidget {
  final IconData icon;
  final Color iconColor;
  final String title;
  final String? subtitle;
  final Color? titleColor;
  final VoidCallback? onTap;
  final bool showArrow;
  final Widget? leading;

  const _SettingsTile({
    required this.icon,
    required this.iconColor,
    required this.title,
    this.subtitle,
    this.titleColor,
    this.onTap,
    this.showArrow = true,
    this.leading,
  });

  @override
  Widget build(BuildContext context) {
    final t = NowenTokens.of(context);

    return InkWell(
      onTap: onTap,
      splashColor: t.primary.withValues(alpha: 0.08),
      highlightColor: t.glassHover,
      child: Padding(
        padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 13),
        child: Row(
          children: [
            leading ??
                Container(
                  width: 36,
                  height: 36,
                  decoration: BoxDecoration(
                    color: iconColor.withValues(alpha: t.isDark ? 0.20 : 0.12),
                    borderRadius: BorderRadius.circular(11),
                    border: Border.all(
                      color:
                          iconColor.withValues(alpha: t.isDark ? 0.30 : 0.18),
                    ),
                  ),
                  child: Icon(icon, size: 18, color: iconColor),
                ),
            const SizedBox(width: 14),
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(
                    title,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: TextStyle(
                      fontSize: 15,
                      fontWeight: FontWeight.w600,
                      color: titleColor ?? t.textPrimary,
                    ),
                  ),
                  if (subtitle != null) ...[
                    const SizedBox(height: 2),
                    Text(
                      subtitle!,
                      style: TextStyle(
                        fontSize: 12,
                        color: t.textSecondary,
                      ),
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                    ),
                  ],
                ],
              ),
            ),
            if (showArrow && onTap != null)
              Icon(
                Icons.chevron_right_rounded,
                size: 20,
                color: t.textMuted,
              ),
          ],
        ),
      ),
    );
  }
}

class _OfflineCacheTile extends ConsumerWidget {
  const _OfflineCacheTile();

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final entries = ref.watch(cacheEntriesProvider);
    final cachedCount = entries.where((e) => e.isComplete).length;
    final downloadingCount =
        entries.where((e) => e.status == CacheStatus.downloading).length;

    String subtitle;
    if (downloadingCount > 0) {
      subtitle = '下载中 $downloadingCount 本';
    } else if (cachedCount > 0) {
      subtitle = '已缓存 $cachedCount 本 · ${cacheService.totalCacheSizeStr}';
    } else {
      subtitle = '下载书籍到本地，离线也能阅读';
    }

    return _SettingsTile(
      icon: Icons.download_rounded,
      iconColor: const Color(0xFF14B8A6),
      title: '离线缓存',
      subtitle: subtitle,
      onTap: () => context.push('/cache'),
    );
  }
}

class _ScanLibraryTile extends ConsumerStatefulWidget {
  final WidgetRef ref;
  const _ScanLibraryTile({required this.ref});

  @override
  ConsumerState<_ScanLibraryTile> createState() => _ScanLibraryTileState();
}

class _ScanLibraryTileState extends ConsumerState<_ScanLibraryTile> {
  bool _scanning = false;

  Future<void> _triggerScan() async {
    if (_scanning) return;
    setState(() => _scanning = true);
    try {
      final api = ref.read(comicApiProvider);
      await api.triggerSync();
      if (mounted) {
        ScaffoldMessenger.of(context).showSnackBar(
          const SnackBar(content: Text('扫描文库已触发，后台正在同步...')),
        );
      }
    } catch (e) {
      if (mounted) {
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(content: Text('扫描失败: $e')),
        );
      }
    } finally {
      if (mounted) setState(() => _scanning = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    return _SettingsTile(
      icon: _scanning ? Icons.sync_rounded : Icons.refresh_rounded,
      iconColor: const Color(0xFF10B981),
      title: '扫描文库',
      subtitle: '重新扫描漫画和电子书目录',
      onTap: _scanning ? null : _triggerScan,
    );
  }
}
