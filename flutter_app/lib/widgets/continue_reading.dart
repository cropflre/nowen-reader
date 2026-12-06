import 'dart:ui';

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';

import '../app/nowen_tokens.dart';
import '../data/api/api_client.dart';
import '../data/api/comic_api.dart';
import '../data/models/comic.dart';
import '../data/providers/auth_provider.dart';
import '../data/providers/comic_provider.dart';
import 'authenticated_image.dart';
import 'nowen_ui.dart';

/// 继续阅读区块 — NOWEN 灵动横向画廊 + 轻呼吸能量指示
class ContinueReading extends ConsumerStatefulWidget {
  const ContinueReading({super.key});

  @override
  ConsumerState<ContinueReading> createState() => _ContinueReadingState();
}

class _ContinueReadingState extends ConsumerState<ContinueReading> {
  List<Comic> _recentComics = [];
  bool _loading = true;
  bool _collapsed = false;

  @override
  void initState() {
    super.initState();
    _fetchRecent();
  }

  Future<void> _fetchRecent() async {
    try {
      final api = ref.read(comicApiProvider);
      final data = await api.listComics(
        page: 1,
        limit: 10,
        sort: 'lastReadAt',
        order: 'desc',
      );
      final list = (data['comics'] as List<dynamic>?)
              ?.map((e) => Comic.fromJson(e))
              .where((c) => c.lastReadAt != null && c.lastReadAt!.isNotEmpty)
              .toList() ??
          [];
      if (mounted) {
        setState(() {
          _recentComics = list;
          _loading = false;
        });
      }
    } catch (_) {
      if (mounted) setState(() => _loading = false);
    }
  }

  Future<void> refresh() => _fetchRecent();

  String _formatTime(String dateStr) {
    try {
      final date = DateTime.parse(dateStr);
      final now = DateTime.now();
      final diff = now.difference(date);
      if (diff.inMinutes < 1) return '刚刚';
      if (diff.inMinutes < 60) return '${diff.inMinutes}分钟前';
      if (diff.inHours < 24) return '${diff.inHours}小时前';
      if (diff.inDays < 7) return '${diff.inDays}天前';
      return '${date.month}/${date.day}';
    } catch (_) {
      return '';
    }
  }

  @override
  Widget build(BuildContext context) {
    ref.listen(readingProgressRevisionProvider, (_, __) => _fetchRecent());
    if (_loading || _recentComics.isEmpty) return const SizedBox.shrink();

    final t = NowenTokens.of(context);
    final serverUrl = ref.watch(authProvider).serverUrl;

    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Padding(
          padding: const EdgeInsets.fromLTRB(16, 12, 16, 0),
          child: NowenSectionHeader(
            title: '继续阅读',
            icon: Icons.auto_stories_rounded,
            badge: '${_recentComics.length}',
            showBreathingDot: true,
            onTap: () {
              HapticFeedback.selectionClick();
              setState(() => _collapsed = !_collapsed);
            },
            trailing: AnimatedRotation(
              turns: _collapsed ? 0.5 : 0,
              duration: const Duration(milliseconds: 260),
              curve: NowenMotion.playful,
              child: Container(
                width: 28,
                height: 28,
                decoration: BoxDecoration(
                  color: t.glass,
                  borderRadius: BorderRadius.circular(10),
                  border: Border.all(color: t.glassBorder),
                ),
                child: Icon(
                  Icons.keyboard_arrow_up_rounded,
                  size: 18,
                  color: t.textSecondary,
                ),
              ),
            ),
          ),
        ),
        AnimatedCrossFade(
          firstChild: Padding(
            padding: const EdgeInsets.only(top: 12),
            child: SizedBox(
              height: 204,
              child: ListView.separated(
                scrollDirection: Axis.horizontal,
                padding: const EdgeInsets.symmetric(horizontal: 16),
                itemCount: _recentComics.length,
                separatorBuilder: (_, __) => const SizedBox(width: 12),
                itemBuilder: (context, index) {
                  final comic = _recentComics[index];
                  return _ContinueReadingCard(
                    comic: comic,
                    serverUrl: serverUrl,
                    timeStr: _formatTime(comic.lastReadAt!),
                    onTap: () {
                      HapticFeedback.lightImpact();
                      context.push(comic.readerRoute());
                    },
                  );
                },
              ),
            ),
          ),
          secondChild: const SizedBox(height: 6),
          crossFadeState:
              _collapsed ? CrossFadeState.showSecond : CrossFadeState.showFirst,
          duration: const Duration(milliseconds: 260),
          sizeCurve: NowenMotion.standard,
        ),
        if (!_collapsed)
          Padding(
            padding: const EdgeInsets.fromLTRB(16, 12, 16, 4),
            child: Divider(height: 1, color: t.borderLight),
          ),
      ],
    );
  }
}

/// 继续阅读卡片 — 玻璃质感封面 + 俏皮进度徽章 + Q 弹按压
class _ContinueReadingCard extends StatelessWidget {
  final Comic comic;
  final String serverUrl;
  final String timeStr;
  final VoidCallback onTap;

  const _ContinueReadingCard({
    required this.comic,
    required this.serverUrl,
    required this.timeStr,
    required this.onTap,
  });

  @override
  Widget build(BuildContext context) {
    final t = NowenTokens.of(context);
    final progress = comic.pageCount > 0 ? comic.progress : 0;
    final thumbUrl = getImageUrl(serverUrl, comic.id, thumbnail: true);

    return NowenBouncyTap(
      onTap: onTap,
      scaleDown: 0.94,
      child: SizedBox(
        width: 124,
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Expanded(
              child: Container(
                decoration: BoxDecoration(
                  borderRadius: BorderRadius.circular(NowenRadius.card),
                  border: Border.all(color: t.glassBorder),
                  boxShadow: t.cardShadows,
                ),
                child: ClipRRect(
                  borderRadius: BorderRadius.circular(NowenRadius.card),
                  child: Stack(
                    fit: StackFit.expand,
                    children: [
                      AuthenticatedImage(
                        imageUrl: thumbUrl,
                        fit: BoxFit.cover,
                        placeholder: Container(
                          color: t.bgTertiary,
                          child: Center(
                            child: Icon(
                              Icons.auto_stories_outlined,
                              size: 24,
                              color: t.textMuted,
                            ),
                          ),
                        ),
                        errorWidget: Container(
                          color: t.bgTertiary,
                          child: Center(
                            child: Icon(
                              Icons.menu_book_rounded,
                              size: 24,
                              color: t.textMuted,
                            ),
                          ),
                        ),
                      ),
                      // 右上角俏皮进度百分比胶囊
                      Positioned(
                        top: 7,
                        right: 7,
                        child: Container(
                          padding: const EdgeInsets.symmetric(
                              horizontal: 7, vertical: 3),
                          decoration: BoxDecoration(
                            gradient: t.energyGradient,
                            borderRadius:
                                BorderRadius.circular(NowenRadius.pill),
                            boxShadow: [
                              BoxShadow(
                                color: t.primary.withValues(alpha: 0.35),
                                blurRadius: 8,
                                offset: const Offset(0, 2),
                              ),
                            ],
                          ),
                          child: Text(
                            '$progress%',
                            style: const TextStyle(
                              color: Colors.white,
                              fontSize: 9.5,
                              fontWeight: FontWeight.w800,
                              fontFeatures: [FontFeature.tabularFigures()],
                            ),
                          ),
                        ),
                      ),
                      // 居中磨砂播放徽标
                      Center(
                        child: ClipOval(
                          child: BackdropFilter(
                            filter: ImageFilter.blur(sigmaX: 8, sigmaY: 8),
                            child: Container(
                              width: 38,
                              height: 38,
                              decoration: BoxDecoration(
                                color: Colors.black.withValues(alpha: 0.34),
                                shape: BoxShape.circle,
                                border: Border.all(
                                  color: Colors.white.withValues(alpha: 0.35),
                                  width: 1,
                                ),
                              ),
                              child: const Icon(
                                Icons.play_arrow_rounded,
                                color: Colors.white,
                                size: 22,
                              ),
                            ),
                          ),
                        ),
                      ),
                      // 底部渐变 + 能量进度条
                      Positioned(
                        left: 0,
                        right: 0,
                        bottom: 0,
                        child: Container(
                          padding: const EdgeInsets.fromLTRB(8, 22, 8, 8),
                          decoration: const BoxDecoration(
                            gradient: LinearGradient(
                              begin: Alignment.bottomCenter,
                              end: Alignment.topCenter,
                              colors: [Color(0xD8000000), Colors.transparent],
                            ),
                          ),
                          child: Column(
                            crossAxisAlignment: CrossAxisAlignment.start,
                            children: [
                              Text(
                                comic.pageCount > 0
                                    ? '${comic.displayPage}/${comic.pageCount}'
                                    : '${comic.displayPage}',
                                maxLines: 1,
                                overflow: TextOverflow.ellipsis,
                                style: const TextStyle(
                                  color: Colors.white70,
                                  fontSize: 9.5,
                                  fontWeight: FontWeight.w600,
                                  fontFeatures: [FontFeature.tabularFigures()],
                                ),
                              ),
                              const SizedBox(height: 4),
                              ClipRRect(
                                borderRadius:
                                    BorderRadius.circular(NowenRadius.pill),
                                child: Container(
                                  height: 3.5,
                                  color: Colors.white.withValues(alpha: 0.22),
                                  alignment: Alignment.centerLeft,
                                  child: FractionallySizedBox(
                                    widthFactor:
                                        (progress / 100).clamp(0.0, 1.0),
                                    child: Container(
                                      decoration: BoxDecoration(
                                        gradient: t.energyGradient,
                                      ),
                                    ),
                                  ),
                                ),
                              ),
                            ],
                          ),
                        ),
                      ),
                    ],
                  ),
                ),
              ),
            ),
            const SizedBox(height: 8),
            Text(
              comic.title,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: TextStyle(
                fontSize: 12.5,
                fontWeight: FontWeight.w700,
                color: t.textPrimary,
                height: 1.2,
              ),
            ),
            const SizedBox(height: 2),
            Text(
              timeStr,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: TextStyle(
                fontSize: 10.5,
                color: t.textMuted,
                fontWeight: FontWeight.w500,
              ),
            ),
          ],
        ),
      ),
    );
  }
}
