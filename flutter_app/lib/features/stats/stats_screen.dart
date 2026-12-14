import 'package:dio/dio.dart';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';

import '../../app/nowen_tokens.dart';
import '../../data/api/comic_api.dart';
import '../../data/models/comic.dart';
import '../../data/providers/ai_provider.dart';
import '../../data/providers/comic_provider.dart';
import '../../l10n/app_localizations.dart';
import '../../widgets/animations.dart';
import '../../widgets/nowen_ui.dart';
import '../shell/app_shell.dart';

/// 阅读统计页面 — NOWEN Bento 数据看板与灵动能量可视化
class StatsScreen extends ConsumerWidget {
  const StatsScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final t = NowenTokens.of(context);
    final l10n = AppLocalizations.of(context);
    final statsAsync = ref.watch(statsProvider);

    return Scaffold(
      backgroundColor: Colors.transparent,
      body: NowenBackdrop(
        child: SafeArea(
          bottom: false,
          child: statsAsync.when(
            loading: () => Center(
              child: Container(
                width: 44,
                height: 44,
                padding: const EdgeInsets.all(10),
                decoration: BoxDecoration(
                  color: t.glass,
                  borderRadius: BorderRadius.circular(14),
                  border: Border.all(color: t.glassBorder),
                ),
                child: CircularProgressIndicator(
                  strokeWidth: 2.5,
                  color: t.primary,
                ),
              ),
            ),
            error: (e, _) => Center(
              child: Padding(
                padding: const EdgeInsets.all(24),
                child: NowenGlassCard(
                  radius: NowenRadius.shell,
                  padding:
                      const EdgeInsets.symmetric(horizontal: 28, vertical: 30),
                  child: Column(
                    mainAxisSize: MainAxisSize.min,
                    children: [
                      NowenFloatingIcon(
                        icon: Icons.cloud_off_rounded,
                        color: t.danger,
                        boxSize: 68,
                        iconSize: 30,
                      ),
                      const SizedBox(height: 16),
                      Text(
                        l10n.translate('stats_load_failed'),
                        style: TextStyle(
                          color: t.textPrimary,
                          fontSize: 15,
                          fontWeight: FontWeight.w700,
                        ),
                      ),
                      const SizedBox(height: 14),
                      NowenBouncyTap(
                        onTap: () => ref.invalidate(statsProvider),
                        child: Container(
                          padding: const EdgeInsets.symmetric(
                              horizontal: 18, vertical: 9),
                          decoration: BoxDecoration(
                            gradient: t.energyGradient,
                            borderRadius:
                                BorderRadius.circular(NowenRadius.pill),
                          ),
                          child: Text(
                            l10n.translate('stats_reload'),
                            style: const TextStyle(
                              color: Colors.white,
                              fontSize: 13,
                              fontWeight: FontWeight.w700,
                            ),
                          ),
                        ),
                      ),
                    ],
                  ),
                ),
              ),
            ),
            data: (stats) => RefreshIndicator(
              color: t.primary,
              backgroundColor: t.bgSecondary,
              onRefresh: () async {
                ref.invalidate(readingGoalsProvider);
                await ref.refresh(statsProvider.future);
              },
              child: ListView(
                padding: const EdgeInsets.fromLTRB(
                    16, 10, 16, AppShell.dockClearance),
                children: [
                  // ─── 顶部大标题 ───
                  Padding(
                    padding: const EdgeInsets.fromLTRB(2, 0, 2, 16),
                    child: Row(
                      children: [
                        Expanded(
                          child: Column(
                            crossAxisAlignment: CrossAxisAlignment.start,
                            children: [
                              Text(
                                l10n.translate('stats_title'),
                                style: TextStyle(
                                  fontSize: 22,
                                  fontWeight: FontWeight.w800,
                                  color: t.textPrimary,
                                  letterSpacing: -0.4,
                                ),
                              ),
                              const SizedBox(height: 2),
                              Text(
                                l10n.translate('stats_subtitle'),
                                style: TextStyle(
                                  fontSize: 12,
                                  color: t.textSecondary,
                                ),
                              ),
                            ],
                          ),
                        ),
                        Container(
                          padding: const EdgeInsets.symmetric(
                              horizontal: 10, vertical: 5),
                          decoration: BoxDecoration(
                            gradient: t.softEnergyGradient,
                            borderRadius:
                                BorderRadius.circular(NowenRadius.pill),
                            border: Border.all(
                              color: t.primary.withValues(alpha: 0.25),
                            ),
                          ),
                          child: Row(
                            mainAxisSize: MainAxisSize.min,
                            children: [
                              NowenBreathingDot(color: t.accent, size: 6),
                              const SizedBox(width: 6),
                              Text(
                                _readerTitle(l10n, stats.totalReadTime),
                                style: TextStyle(
                                  fontSize: 11.5,
                                  fontWeight: FontWeight.w700,
                                  color: t.primary,
                                ),
                              ),
                            ],
                          ),
                        ),
                      ],
                    ),
                  ),

                  // ─── Bento 总览网格 ───
                  _buildBentoOverview(context, l10n, stats),
                  const SizedBox(height: 24),

                  // ─── 阅读目标 & AI 目标推荐 ───
                  const _ReadingGoalsSection(),

                  // ─── 每日阅读趋势 ───
                  NowenSectionHeader(
                    title: l10n.translate('stats_daily'),
                    icon: Icons.bar_chart_rounded,
                    showBreathingDot: true,
                  ),
                  const SizedBox(height: 12),
                  _buildDailyChart(context, l10n, stats),
                  const SizedBox(height: 24),

                  // ─── 最近阅读记录 ───
                  NowenSectionHeader(
                    title: l10n.translate('stats_recent'),
                    icon: Icons.history_rounded,
                    badge: stats.safeRecentSessions.isNotEmpty
                        ? '${stats.safeRecentSessions.take(10).length}'
                        : null,
                  ),
                  const SizedBox(height: 12),
                  _buildRecentSessions(context, l10n, stats),
                ],
              ),
            ),
          ),
        ),
      ),
    );
  }

  Widget _buildBentoOverview(
    BuildContext context,
    AppLocalizations l10n,
    ReadingStats stats,
  ) {
    final t = NowenTokens.of(context);

    return Column(
      children: [
        // 顶部宽幅 Hero 卡片：总阅读时长
        Container(
          width: double.infinity,
          padding: const EdgeInsets.all(20),
          decoration: BoxDecoration(
            gradient: t.energyGradient,
            borderRadius: BorderRadius.circular(NowenRadius.shell),
            boxShadow: [
              BoxShadow(
                color: t.primary.withValues(alpha: t.isDark ? 0.36 : 0.28),
                blurRadius: 22,
                offset: const Offset(0, 10),
              ),
            ],
          ),
          child: Stack(
            clipBehavior: Clip.none,
            children: [
              // 俏皮装饰光环
              Positioned(
                right: -18,
                top: -22,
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
                right: 36,
                bottom: -30,
                child: Container(
                  width: 62,
                  height: 62,
                  decoration: BoxDecoration(
                    shape: BoxShape.circle,
                    color: Colors.white.withValues(alpha: 0.10),
                  ),
                ),
              ),
              Row(
                children: [
                  Container(
                    width: 52,
                    height: 52,
                    decoration: BoxDecoration(
                      color: Colors.white.withValues(alpha: 0.20),
                      borderRadius: BorderRadius.circular(16),
                      border: Border.all(
                        color: Colors.white.withValues(alpha: 0.28),
                      ),
                    ),
                    child: const Icon(
                      Icons.timer_rounded,
                      color: Colors.white,
                      size: 26,
                    ),
                  ),
                  const SizedBox(width: 16),
                  Expanded(
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Text(
                          l10n.translate('stats_total_time'),
                          style: TextStyle(
                            color: Colors.white.withValues(alpha: 0.85),
                            fontSize: 12.5,
                            fontWeight: FontWeight.w600,
                          ),
                        ),
                        const SizedBox(height: 4),
                        AnimatedCount(
                          value: stats.totalReadTime,
                          formatter: (_) =>
                              _formatDuration(stats.totalReadTime),
                          style: const TextStyle(
                            color: Colors.white,
                            fontSize: 28,
                            fontWeight: FontWeight.w800,
                            letterSpacing: -0.8,
                            fontFeatures: [FontFeature.tabularFigures()],
                          ),
                        ),
                      ],
                    ),
                  ),
                ],
              ),
            ],
          ),
        ),
        const SizedBox(height: 12),
        // 下方双列 Bento 玻璃卡
        Row(
          children: [
            Expanded(
              child: _BentoMetricCard(
                icon: Icons.auto_stories_rounded,
                accentColor: t.accent,
                label: l10n.translate('stats_sessions'),
                value: '${stats.totalSessions}',
                unit: l10n.translate('stats_unit_times'),
              ),
            ),
            const SizedBox(width: 12),
            Expanded(
              child: _BentoMetricCard(
                icon: Icons.menu_book_rounded,
                accentColor: t.primary,
                label: l10n.translate('stats_comics_read'),
                value: '${stats.totalComicsRead}',
                unit: l10n.translate('stats_unit_books'),
              ),
            ),
          ],
        ),
      ],
    );
  }

  Widget _buildDailyChart(
    BuildContext context,
    AppLocalizations l10n,
    ReadingStats stats,
  ) {
    final t = NowenTokens.of(context);

    if (stats.safeDailyStats.isEmpty) {
      return _EmptyHint(
        icon: Icons.bar_chart_rounded,
        text: l10n.translate('stats_daily_empty'),
      );
    }

    final recent = stats.safeDailyStats.take(14).toList().reversed.toList();
    final allDurationZero = recent.every((d) => d.duration == 0);
    final maxVal = allDurationZero
        ? recent.fold<int>(0, (max, d) => d.sessions > max ? d.sessions : max)
        : recent.fold<int>(0, (max, d) => d.duration > max ? d.duration : max);

    return NowenGlassCard(
      radius: NowenRadius.shell,
      padding: const EdgeInsets.fromLTRB(16, 20, 16, 16),
      child: SizedBox(
        height: 152,
        child: Row(
          crossAxisAlignment: CrossAxisAlignment.end,
          children: [
            for (int i = 0; i < recent.length; i++)
              Builder(builder: (context) {
                final d = recent[i];
                final currentVal = allDurationZero ? d.sessions : d.duration;
                final ratio = maxVal > 0 ? currentVal / maxVal : 0.0;
                final isPeak = maxVal > 0 && currentVal == maxVal;
                final tooltipMsg = allDurationZero
                    ? l10n.format('stats_daily_tooltip_sessions', {
                        'date': d.date,
                        'count': d.sessions,
                      })
                    : '${d.date}\n${_formatDuration(d.duration)}';
                return Expanded(
                  child: Padding(
                    padding: const EdgeInsets.symmetric(horizontal: 2.5),
                    child: Tooltip(
                      message: tooltipMsg,
                      child: Column(
                        mainAxisAlignment: MainAxisAlignment.end,
                        children: [
                          if (isPeak)
                            Container(
                              width: 5,
                              height: 5,
                              margin: const EdgeInsets.only(bottom: 4),
                              decoration: BoxDecoration(
                                color: t.accent,
                                shape: BoxShape.circle,
                              ),
                            ),
                          Flexible(
                            child: AnimatedBar(
                              heightFactor: ratio.clamp(0.08, 1.0),
                              duration: Duration(milliseconds: 520 + (i * 35)),
                              child: Center(
                                child: ConstrainedBox(
                                  constraints:
                                      const BoxConstraints(maxWidth: 26),
                                  child: Container(
                                    decoration: BoxDecoration(
                                      gradient: LinearGradient(
                                        begin: Alignment.bottomCenter,
                                        end: Alignment.topCenter,
                                        colors: isPeak
                                            ? [t.primary, t.accent]
                                            : [
                                                t.primary
                                                    .withValues(alpha: 0.85),
                                                t.primaryLight
                                                    .withValues(alpha: 0.45),
                                              ],
                                      ),
                                      borderRadius: const BorderRadius.vertical(
                                        top: Radius.circular(8),
                                        bottom: Radius.circular(4),
                                      ),
                                    ),
                                  ),
                                ),
                              ),
                            ),
                          ),
                          const SizedBox(height: 8),
                          Text(
                            d.date.length >= 2
                                ? d.date.substring(d.date.length - 2)
                                : d.date,
                            style: TextStyle(
                              fontSize: 9.5,
                              color: isPeak ? t.primary : t.textMuted,
                              fontWeight:
                                  isPeak ? FontWeight.w800 : FontWeight.w500,
                              fontFeatures: const [
                                FontFeature.tabularFigures()
                              ],
                            ),
                          ),
                        ],
                      ),
                    ),
                  ),
                );
              }),
          ],
        ),
      ),
    );
  }

  Widget _buildRecentSessions(
    BuildContext context,
    AppLocalizations l10n,
    ReadingStats stats,
  ) {
    if (stats.safeRecentSessions.isEmpty) {
      return _EmptyHint(
        icon: Icons.history_rounded,
        text: l10n.translate('stats_recent_empty'),
      );
    }

    final sessions = stats.safeRecentSessions.take(10).toList();
    return Column(
      children: [
        for (int i = 0; i < sessions.length; i++)
          Padding(
            padding: const EdgeInsets.only(bottom: 10),
            child: _RecentSessionTile(session: sessions[i]),
          ),
      ],
    );
  }

  static String _readerTitle(AppLocalizations l10n, int seconds) {
    if (seconds < 600) return l10n.translate('stats_rank_1');
    if (seconds < 3600) return l10n.translate('stats_rank_2');
    if (seconds < 18000) return l10n.translate('stats_rank_3');
    if (seconds < 72000) return l10n.translate('stats_rank_4');
    return l10n.translate('stats_rank_5');
  }

  static String _formatDuration(int seconds) {
    if (seconds < 60) return '${seconds}s';
    if (seconds < 3600) return '${seconds ~/ 60}m';
    final h = seconds ~/ 3600;
    final m = (seconds % 3600) ~/ 60;
    return '${h}h ${m}m';
  }
}

class _BentoMetricCard extends StatelessWidget {
  final IconData icon;
  final Color accentColor;
  final String label;
  final String value;
  final String unit;

  const _BentoMetricCard({
    required this.icon,
    required this.accentColor,
    required this.label,
    required this.value,
    required this.unit,
  });

  @override
  Widget build(BuildContext context) {
    final t = NowenTokens.of(context);

    return NowenGlassCard(
      radius: NowenRadius.card,
      padding: const EdgeInsets.all(16),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Container(
            width: 38,
            height: 38,
            decoration: BoxDecoration(
              color: accentColor.withValues(alpha: t.isDark ? 0.20 : 0.12),
              borderRadius: BorderRadius.circular(12),
              border: Border.all(
                color: accentColor.withValues(alpha: t.isDark ? 0.34 : 0.22),
              ),
            ),
            child: Icon(icon, size: 19, color: accentColor),
          ),
          const SizedBox(height: 14),
          Row(
            crossAxisAlignment: CrossAxisAlignment.baseline,
            textBaseline: TextBaseline.alphabetic,
            children: [
              AnimatedCount(
                value: int.tryParse(value) ?? 0,
                formatter: (_) => value,
                style: TextStyle(
                  fontSize: 24,
                  fontWeight: FontWeight.w800,
                  color: t.textPrimary,
                  letterSpacing: -0.6,
                  fontFeatures: const [FontFeature.tabularFigures()],
                ),
              ),
              const SizedBox(width: 4),
              Text(
                unit,
                style: TextStyle(
                  fontSize: 12,
                  fontWeight: FontWeight.w600,
                  color: t.textMuted,
                ),
              ),
            ],
          ),
          const SizedBox(height: 2),
          Text(
            label,
            style: TextStyle(
              fontSize: 12,
              fontWeight: FontWeight.w500,
              color: t.textSecondary,
            ),
          ),
        ],
      ),
    );
  }
}

class _EmptyHint extends StatelessWidget {
  final IconData icon;
  final String text;
  const _EmptyHint({required this.icon, required this.text});

  @override
  Widget build(BuildContext context) {
    final t = NowenTokens.of(context);
    return NowenGlassCard(
      radius: NowenRadius.card,
      padding: const EdgeInsets.symmetric(horizontal: 20, vertical: 28),
      child: Column(
        children: [
          NowenFloatingIcon(
            icon: icon,
            boxSize: 54,
            iconSize: 24,
          ),
          const SizedBox(height: 12),
          Text(
            text,
            textAlign: TextAlign.center,
            style: TextStyle(
              color: t.textSecondary,
              fontSize: 13,
            ),
          ),
        ],
      ),
    );
  }
}

/// 最近阅读记录条目 — NOWEN 玻璃行卡
class _RecentSessionTile extends StatelessWidget {
  final RecentSession session;

  const _RecentSessionTile({required this.session});

  @override
  Widget build(BuildContext context) {
    final t = NowenTokens.of(context);
    final l10n = AppLocalizations.of(context);
    final style = NowenTagStyle.forLabel(session.comicTitle, isDark: t.isDark);

    String timeStr = '';
    try {
      final dt = DateTime.parse(session.startedAt).toLocal();
      timeStr = l10n.formatRelativeTime(dt);
    } catch (_) {
      timeStr = session.startedAt;
    }

    return NowenGlassCard(
      radius: NowenRadius.card,
      padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 13),
      onTap: () => context.push('/comic/${session.comicId}'),
      child: Row(
        children: [
          Container(
            width: 42,
            height: 42,
            decoration: BoxDecoration(
              color: style.background,
              borderRadius: BorderRadius.circular(12),
              border: Border.all(color: style.border),
            ),
            child: Icon(
              Icons.auto_stories_rounded,
              color: style.foreground,
              size: 19,
            ),
          ),
          const SizedBox(width: 12),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  session.comicTitle,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(
                    fontSize: 14.5,
                    fontWeight: FontWeight.w700,
                    color: t.textPrimary,
                  ),
                ),
                const SizedBox(height: 3),
                Text(
                  l10n.format('stats_page_range', {
                    'start': session.startPage + 1,
                    'end': session.endPage + 1,
                    'duration': _formatDuration(l10n, session.duration),
                  }),
                  style: TextStyle(
                    fontSize: 12,
                    color: t.textSecondary,
                  ),
                ),
              ],
            ),
          ),
          Container(
            padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 4),
            decoration: BoxDecoration(
              color: t.bgTertiary,
              borderRadius: BorderRadius.circular(NowenRadius.pill),
            ),
            child: Text(
              timeStr,
              style: TextStyle(
                fontSize: 10.5,
                color: t.textMuted,
                fontWeight: FontWeight.w600,
              ),
            ),
          ),
        ],
      ),
    );
  }

  static String _formatDuration(AppLocalizations l10n, int seconds) {
    if (seconds <= 0) return l10n.translate('stats_unrecorded');
    if (seconds < 60) return l10n.format('stats_sec', {'n': seconds});
    if (seconds < 3600) {
      return l10n.format('stats_min', {'n': seconds ~/ 60});
    }
    final h = seconds ~/ 3600;
    final m = (seconds % 3600) ~/ 60;
    return l10n.format('stats_hour_min', {'h': h, 'm': m});
  }
}

/// 阅读目标进度区块（支持设置每日/每周目标 + AI 智能推荐）
class _ReadingGoalsSection extends ConsumerWidget {
  const _ReadingGoalsSection();

  void _openEditor(
    BuildContext context,
    WidgetRef ref,
    List<ReadingGoalProgress> goals,
    bool aiConfigured, {
    String initialGoalType = 'daily',
    bool autoRecommend = false,
  }) {
    HapticFeedback.lightImpact();
    showModalBottomSheet<void>(
      context: context,
      isScrollControlled: true,
      backgroundColor: Colors.transparent,
      builder: (_) => _GoalEditorSheet(
        existingGoals: goals,
        aiConfigured: aiConfigured,
        initialGoalType: initialGoalType,
        autoRecommend: autoRecommend,
      ),
    );
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final goalsAsync = ref.watch(readingGoalsProvider);
    final aiConfigured = ref.watch(aiConfiguredProvider).valueOrNull ?? false;
    final t = NowenTokens.of(context);
    final l10n = AppLocalizations.of(context);

    return goalsAsync.when(
      loading: () => const SizedBox.shrink(),
      error: (_, __) => const SizedBox.shrink(),
      data: (goals) => Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          NowenSectionHeader(
            title: l10n.translate('stats_goals'),
            icon: Icons.flag_rounded,
            trailing: NowenBouncyTap(
              onTap: () => _openEditor(context, ref, goals, aiConfigured),
              child: Container(
                padding:
                    const EdgeInsets.symmetric(horizontal: 10, vertical: 5),
                decoration: BoxDecoration(
                  color: t.glass,
                  borderRadius: BorderRadius.circular(NowenRadius.pill),
                  border: Border.all(color: t.glassBorder),
                ),
                child: Row(
                  mainAxisSize: MainAxisSize.min,
                  children: [
                    Icon(Icons.tune_rounded, size: 13, color: t.primary),
                    const SizedBox(width: 4),
                    Text(
                      l10n.translate('stats_goal_manage'),
                      style: TextStyle(
                        fontSize: 11.5,
                        fontWeight: FontWeight.w700,
                        color: t.textPrimary,
                      ),
                    ),
                  ],
                ),
              ),
            ),
          ),
          const SizedBox(height: 12),
          if (goals.isEmpty)
            NowenGlassCard(
              radius: NowenRadius.card,
              padding: const EdgeInsets.all(16),
              child: Row(
                children: [
                  Expanded(
                    child: Text(
                      l10n.translate('stats_goal_empty_hint'),
                      style: TextStyle(
                        fontSize: 12.5,
                        color: t.textSecondary,
                        height: 1.4,
                      ),
                    ),
                  ),
                  const SizedBox(width: 10),
                  if (aiConfigured) ...[
                    NowenBouncyTap(
                      onTap: () => _openEditor(
                        context,
                        ref,
                        goals,
                        aiConfigured,
                        autoRecommend: true,
                      ),
                      child: Container(
                        padding: const EdgeInsets.symmetric(
                            horizontal: 11, vertical: 7),
                        decoration: BoxDecoration(
                          gradient: t.energyGradient,
                          borderRadius:
                              BorderRadius.circular(NowenRadius.pill),
                        ),
                        child: Row(
                          mainAxisSize: MainAxisSize.min,
                          children: [
                            const Icon(Icons.auto_awesome_rounded,
                                size: 13, color: Colors.white),
                            const SizedBox(width: 4),
                            Text(
                              l10n.translate('stats_goal_ai_recommend'),
                              style: const TextStyle(
                                color: Colors.white,
                                fontSize: 11.5,
                                fontWeight: FontWeight.w700,
                              ),
                            ),
                          ],
                        ),
                      ),
                    ),
                  ] else
                    TextButton(
                      onPressed: () =>
                          _openEditor(context, ref, goals, aiConfigured),
                      child: Text(l10n.translate('stats_goal_set_now')),
                    ),
                ],
              ),
            )
          else
            Column(
              children: goals.map((gp) {
                final isWeekly = gp.goal.goalType == 'weekly';
                final title = isWeekly
                    ? l10n.translate('stats_goal_weekly')
                    : l10n.translate('stats_goal_daily');
                final minsRatio = gp.goal.targetMins > 0
                    ? (gp.progressPct / 100).clamp(0.0, 1.0)
                    : 0.0;
                final booksRatio = gp.goal.targetBooks > 0
                    ? (gp.bookProgressPct / 100).clamp(0.0, 1.0)
                    : 0.0;

                return Padding(
                  padding: const EdgeInsets.only(bottom: 10),
                  child: GestureDetector(
                    onTap: () => _openEditor(
                      context,
                      ref,
                      goals,
                      aiConfigured,
                      initialGoalType: gp.goal.goalType,
                    ),
                    child: NowenGlassCard(
                      radius: NowenRadius.card,
                      padding: const EdgeInsets.all(14),
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Row(
                            children: [
                              Icon(
                                isWeekly
                                    ? Icons.date_range_rounded
                                    : Icons.today_rounded,
                                size: 16,
                                color: t.primary,
                              ),
                              const SizedBox(width: 6),
                              Expanded(
                                child: Text(
                                  title,
                                  style: TextStyle(
                                    fontSize: 13.5,
                                    fontWeight: FontWeight.w700,
                                    color: t.textPrimary,
                                  ),
                                ),
                              ),
                              if (gp.achieved)
                                Container(
                                  padding: const EdgeInsets.symmetric(
                                      horizontal: 8, vertical: 3),
                                  decoration: BoxDecoration(
                                    color: Colors.green.withValues(alpha: 0.16),
                                    borderRadius: BorderRadius.circular(
                                        NowenRadius.pill),
                                  ),
                                  child: Row(
                                    mainAxisSize: MainAxisSize.min,
                                    children: [
                                      const Icon(
                                        Icons.check_circle_rounded,
                                        size: 12,
                                        color: Colors.green,
                                      ),
                                      const SizedBox(width: 4),
                                      Text(
                                        l10n.translate('stats_goal_achieved'),
                                        style: const TextStyle(
                                          color: Colors.green,
                                          fontSize: 10.5,
                                          fontWeight: FontWeight.w700,
                                        ),
                                      ),
                                    ],
                                  ),
                                ),
                            ],
                          ),
                          if (gp.goal.targetMins > 0) ...[
                            const SizedBox(height: 10),
                            Row(
                              mainAxisAlignment: MainAxisAlignment.spaceBetween,
                              children: [
                                Text(
                                  l10n.format('stats_goal_mins_progress', {
                                    'current': gp.currentMins,
                                    'target': gp.goal.targetMins,
                                  }),
                                  style: TextStyle(
                                    fontSize: 12,
                                    color: t.textSecondary,
                                  ),
                                ),
                                Text(
                                  '${gp.progressPct}%',
                                  style: TextStyle(
                                    fontSize: 12,
                                    fontWeight: FontWeight.w700,
                                    color: t.primary,
                                  ),
                                ),
                              ],
                            ),
                            const SizedBox(height: 6),
                            ClipRRect(
                              borderRadius: BorderRadius.circular(99),
                              child: LinearProgressIndicator(
                                value: minsRatio,
                                minHeight: 6,
                                backgroundColor: t.bgTertiary,
                                color: gp.achieved ? Colors.green : t.primary,
                              ),
                            ),
                          ],
                          if (gp.goal.targetBooks > 0) ...[
                            const SizedBox(height: 10),
                            Row(
                              mainAxisAlignment: MainAxisAlignment.spaceBetween,
                              children: [
                                Text(
                                  l10n.format('stats_goal_books_progress', {
                                    'current': gp.currentBooks,
                                    'target': gp.goal.targetBooks,
                                  }),
                                  style: TextStyle(
                                    fontSize: 12,
                                    color: t.textSecondary,
                                  ),
                                ),
                                Text(
                                  '${gp.bookProgressPct}%',
                                  style: TextStyle(
                                    fontSize: 12,
                                    fontWeight: FontWeight.w700,
                                    color: t.accent,
                                  ),
                                ),
                              ],
                            ),
                            const SizedBox(height: 6),
                            ClipRRect(
                              borderRadius: BorderRadius.circular(99),
                              child: LinearProgressIndicator(
                                value: booksRatio,
                                minHeight: 6,
                                backgroundColor: t.bgTertiary,
                                color: t.accent,
                              ),
                            ),
                          ],
                        ],
                      ),
                    ),
                  ),
                );
              }).toList(),
            ),
          const SizedBox(height: 24),
        ],
      ),
    );
  }
}

/// 阅读目标编辑器弹窗（支持 AI 智能推荐一键应用）
class _GoalEditorSheet extends ConsumerStatefulWidget {
  final List<ReadingGoalProgress> existingGoals;
  final bool aiConfigured;
  final String initialGoalType;
  final bool autoRecommend;

  const _GoalEditorSheet({
    required this.existingGoals,
    required this.aiConfigured,
    this.initialGoalType = 'daily',
    this.autoRecommend = false,
  });

  @override
  ConsumerState<_GoalEditorSheet> createState() => _GoalEditorSheetState();
}

class _GoalEditorSheetState extends ConsumerState<_GoalEditorSheet> {
  late String _goalType;
  late TextEditingController _minsCtrl;
  late TextEditingController _booksCtrl;
  bool _saving = false;
  bool _recommending = false;
  AIGoalRecommendation? _aiRec;
  String? _aiError;
  CancelToken? _cancelToken;
  bool _autoTriggered = false;

  @override
  void initState() {
    super.initState();
    _goalType = widget.initialGoalType;
    _minsCtrl = TextEditingController();
    _booksCtrl = TextEditingController();
    _syncControllersForType(_goalType);
  }

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    if (widget.autoRecommend && widget.aiConfigured && !_autoTriggered) {
      _autoTriggered = true;
      WidgetsBinding.instance.addPostFrameCallback((_) {
        if (mounted) _fetchAIRecommendation();
      });
    }
  }

  @override
  void dispose() {
    _cancelToken?.cancel();
    _minsCtrl.dispose();
    _booksCtrl.dispose();
    super.dispose();
  }

  ReadingGoal? _existingFor(String type) {
    for (final gp in widget.existingGoals) {
      if (gp.goal.goalType == type) return gp.goal;
    }
    return null;
  }

  void _syncControllersForType(String type) {
    final existing = _existingFor(type);
    if (existing != null) {
      _minsCtrl.text = existing.targetMins > 0 ? '${existing.targetMins}' : '';
      _booksCtrl.text =
          existing.targetBooks > 0 ? '${existing.targetBooks}' : '';
    } else {
      _minsCtrl.text = type == 'weekly' ? '180' : '30';
      _booksCtrl.text = '';
    }
  }

  Future<void> _fetchAIRecommendation() async {
    if (_recommending) return;
    HapticFeedback.selectionClick();
    final l10n = AppLocalizations.of(context);
    _cancelToken?.cancel();
    final token = CancelToken();
    _cancelToken = token;
    setState(() {
      _recommending = true;
      _aiError = null;
    });
    try {
      final rec = await ref.read(comicApiProvider).recommendReadingGoal(
            targetLang: l10n.isEnglish ? 'en' : 'zh',
            cancelToken: token,
          );
      if (!mounted || token.isCancelled) return;
      setState(() {
        _aiRec = rec;
        _recommending = false;
        if (rec == null) {
          _aiError = l10n.translate('stats_goal_ai_failed');
        }
      });
    } catch (_) {
      if (!mounted || token.isCancelled) return;
      setState(() {
        _recommending = false;
        _aiError = l10n.translate('stats_goal_ai_failed');
      });
    }
  }

  void _applyRecommendationToCurrent(AIGoalRecommendation rec) {
    HapticFeedback.selectionClick();
    final mins = _goalType == 'weekly' ? rec.weeklyMins : rec.dailyMins;
    final books = _goalType == 'weekly' ? rec.weeklyBooks : rec.dailyBooks;
    setState(() {
      _minsCtrl.text = mins > 0 ? '$mins' : '';
      _booksCtrl.text = books > 0 ? '$books' : '';
    });
  }

  Future<void> _saveBothFromRecommendation(AIGoalRecommendation rec) async {
    if (_saving) return;
    final l10n = AppLocalizations.of(context);
    setState(() => _saving = true);
    try {
      final api = ref.read(comicApiProvider);
      if (rec.dailyMins > 0 || rec.dailyBooks > 0) {
        await api.setReadingGoal(
          goalType: 'daily',
          targetMins: rec.dailyMins,
          targetBooks: rec.dailyBooks,
        );
      }
      if (rec.weeklyMins > 0 || rec.weeklyBooks > 0) {
        await api.setReadingGoal(
          goalType: 'weekly',
          targetMins: rec.weeklyMins,
          targetBooks: rec.weeklyBooks,
        );
      }
      ref.invalidate(readingGoalsProvider);
      if (!mounted) return;
      Navigator.of(context).pop();
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(
          content: Text(l10n.translate('stats_goal_ai_applied')),
          behavior: SnackBarBehavior.floating,
        ),
      );
    } catch (_) {
      if (!mounted) return;
      setState(() => _saving = false);
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(
          content: Text(l10n.translate('stats_goal_save_failed')),
          behavior: SnackBarBehavior.floating,
        ),
      );
    }
  }

  Future<void> _saveCurrentGoal() async {
    if (_saving) return;
    final l10n = AppLocalizations.of(context);
    final mins = int.tryParse(_minsCtrl.text.trim()) ?? 0;
    final books = int.tryParse(_booksCtrl.text.trim()) ?? 0;
    if (mins <= 0 && books <= 0) {
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(
          content: Text(l10n.translate('stats_goal_invalid')),
          behavior: SnackBarBehavior.floating,
        ),
      );
      return;
    }
    setState(() => _saving = true);
    try {
      await ref.read(comicApiProvider).setReadingGoal(
            goalType: _goalType,
            targetMins: mins,
            targetBooks: books,
          );
      ref.invalidate(readingGoalsProvider);
      if (!mounted) return;
      Navigator.of(context).pop();
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(
          content: Text(l10n.translate('stats_goal_saved')),
          behavior: SnackBarBehavior.floating,
        ),
      );
    } catch (_) {
      if (!mounted) return;
      setState(() => _saving = false);
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(
          content: Text(l10n.translate('stats_goal_save_failed')),
          behavior: SnackBarBehavior.floating,
        ),
      );
    }
  }

  Future<void> _deleteCurrentGoal() async {
    if (_saving) return;
    final l10n = AppLocalizations.of(context);
    setState(() => _saving = true);
    try {
      await ref.read(comicApiProvider).deleteReadingGoal(_goalType);
      ref.invalidate(readingGoalsProvider);
      if (!mounted) return;
      Navigator.of(context).pop();
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(
          content: Text(l10n.translate('stats_goal_deleted')),
          behavior: SnackBarBehavior.floating,
        ),
      );
    } catch (_) {
      if (!mounted) return;
      setState(() => _saving = false);
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(
          content: Text(l10n.translate('stats_goal_save_failed')),
          behavior: SnackBarBehavior.floating,
        ),
      );
    }
  }

  @override
  Widget build(BuildContext context) {
    final t = NowenTokens.of(context);
    final l10n = AppLocalizations.of(context);
    final hasExisting = _existingFor(_goalType) != null;
    final bottomInset = MediaQuery.of(context).viewInsets.bottom;

    return SafeArea(
      top: false,
      child: Padding(
        padding: EdgeInsets.only(bottom: bottomInset),
        child: Container(
          margin: const EdgeInsets.fromLTRB(12, 0, 12, 12),
          padding: const EdgeInsets.fromLTRB(20, 14, 20, 20),
          decoration: BoxDecoration(
            color: t.bgSecondary,
            borderRadius: BorderRadius.circular(NowenRadius.shell),
            border: Border.all(color: t.glassBorder),
          ),
          child: SingleChildScrollView(
            child: Column(
              mainAxisSize: MainAxisSize.min,
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Center(
                  child: Container(
                    width: 36,
                    height: 4,
                    decoration: BoxDecoration(
                      color: t.textMuted.withValues(alpha: 0.35),
                      borderRadius: BorderRadius.circular(99),
                    ),
                  ),
                ),
                const SizedBox(height: 14),
                Row(
                  children: [
                    Icon(Icons.flag_rounded, color: t.primary, size: 20),
                    const SizedBox(width: 8),
                    Expanded(
                      child: Text(
                        l10n.translate('stats_goals'),
                        style: TextStyle(
                          fontSize: 16,
                          fontWeight: FontWeight.w800,
                          color: t.textPrimary,
                        ),
                      ),
                    ),
                    IconButton(
                      icon: Icon(Icons.close_rounded, color: t.textSecondary),
                      onPressed: () => Navigator.of(context).pop(),
                    ),
                  ],
                ),
                const SizedBox(height: 10),
                NowenSegmentedCapsule(
                  items: [
                    NowenSegmentItem(
                      icon: Icons.today_rounded,
                      label: l10n.translate('stats_goal_daily'),
                    ),
                    NowenSegmentItem(
                      icon: Icons.date_range_rounded,
                      label: l10n.translate('stats_goal_weekly'),
                    ),
                  ],
                  selectedIndex: _goalType == 'weekly' ? 1 : 0,
                  onChanged: (idx) {
                    final next = idx == 1 ? 'weekly' : 'daily';
                    if (next == _goalType) return;
                    setState(() {
                      _goalType = next;
                      _syncControllersForType(next);
                    });
                  },
                ),
                const SizedBox(height: 14),
                TextField(
                  controller: _minsCtrl,
                  keyboardType: TextInputType.number,
                  inputFormatters: [FilteringTextInputFormatter.digitsOnly],
                  decoration: InputDecoration(
                    labelText: l10n.translate('stats_goal_target_mins'),
                    border: OutlineInputBorder(
                      borderRadius: BorderRadius.circular(12),
                    ),
                    isDense: true,
                  ),
                ),
                const SizedBox(height: 12),
                TextField(
                  controller: _booksCtrl,
                  keyboardType: TextInputType.number,
                  inputFormatters: [FilteringTextInputFormatter.digitsOnly],
                  decoration: InputDecoration(
                    labelText: l10n.translate('stats_goal_target_books'),
                    hintText: l10n.translate('stats_goal_target_books_hint'),
                    border: OutlineInputBorder(
                      borderRadius: BorderRadius.circular(12),
                    ),
                    isDense: true,
                  ),
                ),
                if (widget.aiConfigured) ...[
                  const SizedBox(height: 14),
                  SizedBox(
                    width: double.infinity,
                    child: OutlinedButton.icon(
                      key: const ValueKey('stats-ai-recommend-goal-button'),
                      onPressed: _recommending ? null : _fetchAIRecommendation,
                      icon: _recommending
                          ? SizedBox(
                              width: 15,
                              height: 15,
                              child: CircularProgressIndicator(
                                strokeWidth: 2,
                                color: t.primary,
                              ),
                            )
                          : Icon(Icons.auto_awesome_rounded,
                              size: 16, color: t.primary),
                      label: Text(
                        _recommending
                            ? l10n.translate('stats_goal_ai_loading')
                            : l10n.translate('stats_goal_ai_recommend'),
                      ),
                      style: OutlinedButton.styleFrom(
                        padding: const EdgeInsets.symmetric(vertical: 11),
                        shape: RoundedRectangleBorder(
                          borderRadius: BorderRadius.circular(12),
                        ),
                      ),
                    ),
                  ),
                  if (_aiError != null) ...[
                    const SizedBox(height: 8),
                    Text(
                      _aiError!,
                      style: TextStyle(fontSize: 12, color: t.danger),
                    ),
                  ],
                  if (_aiRec != null) ...[
                    const SizedBox(height: 10),
                    Container(
                      width: double.infinity,
                      padding: const EdgeInsets.all(12),
                      decoration: BoxDecoration(
                        gradient: t.softEnergyGradient,
                        borderRadius: BorderRadius.circular(12),
                        border: Border.all(
                          color: t.primary.withValues(alpha: 0.25),
                        ),
                      ),
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          if (_aiRec!.reasoning.isNotEmpty)
                            Text(
                              _aiRec!.reasoning,
                              style: TextStyle(
                                fontSize: 12.5,
                                color: t.textPrimary,
                                height: 1.45,
                              ),
                            ),
                          if (_aiRec!.encouragement.isNotEmpty) ...[
                            const SizedBox(height: 6),
                            Text(
                              _aiRec!.encouragement,
                              style: TextStyle(
                                fontSize: 12,
                                fontStyle: FontStyle.italic,
                                color: t.primary,
                              ),
                            ),
                          ],
                          const SizedBox(height: 8),
                          Text(
                            l10n.format('stats_goal_ai_daily_suggest', {
                              'mins': _aiRec!.dailyMins,
                              'books': _aiRec!.dailyBooks,
                            }),
                            style: TextStyle(
                              fontSize: 12,
                              fontWeight: FontWeight.w600,
                              color: t.textSecondary,
                            ),
                          ),
                          const SizedBox(height: 2),
                          Text(
                            l10n.format('stats_goal_ai_weekly_suggest', {
                              'mins': _aiRec!.weeklyMins,
                              'books': _aiRec!.weeklyBooks,
                            }),
                            style: TextStyle(
                              fontSize: 12,
                              fontWeight: FontWeight.w600,
                              color: t.textSecondary,
                            ),
                          ),
                          const SizedBox(height: 10),
                          Wrap(
                            spacing: 8,
                            runSpacing: 8,
                            children: [
                              TextButton(
                                onPressed: () =>
                                    _applyRecommendationToCurrent(_aiRec!),
                                child: Text(
                                    l10n.translate('stats_goal_ai_apply')),
                              ),
                              FilledButton.tonal(
                                onPressed: _saving
                                    ? null
                                    : () =>
                                        _saveBothFromRecommendation(_aiRec!),
                                child: Text(l10n
                                    .translate('stats_goal_ai_apply_both')),
                              ),
                            ],
                          ),
                        ],
                      ),
                    ),
                  ],
                ],
                const SizedBox(height: 16),
                Row(
                  children: [
                    if (hasExisting) ...[
                      OutlinedButton.icon(
                        onPressed: _saving ? null : _deleteCurrentGoal,
                        icon: Icon(Icons.delete_outline_rounded,
                            size: 18, color: t.danger),
                        label: Text(
                          l10n.translate('stats_goal_delete'),
                          style: TextStyle(color: t.danger),
                        ),
                        style: OutlinedButton.styleFrom(
                          padding: const EdgeInsets.symmetric(
                              horizontal: 14, vertical: 12),
                          shape: RoundedRectangleBorder(
                            borderRadius: BorderRadius.circular(12),
                          ),
                        ),
                      ),
                      const SizedBox(width: 10),
                    ],
                    Expanded(
                      child: FilledButton(
                        onPressed: _saving ? null : _saveCurrentGoal,
                        style: FilledButton.styleFrom(
                          padding: const EdgeInsets.symmetric(vertical: 12),
                          shape: RoundedRectangleBorder(
                            borderRadius: BorderRadius.circular(12),
                          ),
                        ),
                        child: Text(l10n.translate('stats_goal_save')),
                      ),
                    ),
                  ],
                ),
              ],
            ),
          ),
        ),
      ),
    );
  }
}
