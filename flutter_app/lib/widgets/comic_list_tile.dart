import 'package:flutter/material.dart';
import 'package:flutter/services.dart';

import '../app/nowen_tokens.dart';
import '../data/api/api_client.dart';
import '../data/models/comic.dart';
import '../l10n/app_localizations.dart';
import 'animations.dart';
import 'authenticated_image.dart';
import 'nowen_ui.dart';

/// 漫画/小说列表项组件 — NOWEN 灵动玻璃卡片
class ComicListTile extends StatelessWidget {
  final Comic comic;
  final String serverUrl;
  final VoidCallback onTap;
  final VoidCallback? onFavoriteToggle;

  const ComicListTile({
    super.key,
    required this.comic,
    required this.serverUrl,
    required this.onTap,
    this.onFavoriteToggle,
  });

  @override
  Widget build(BuildContext context) {
    final t = NowenTokens.of(context);
    final l10n = AppLocalizations.of(context);
    final rawCover = comic.coverImageUrl?.trim() ?? '';
    final cleanServerUrl = serverUrl.endsWith('/')
        ? serverUrl.substring(0, serverUrl.length - 1)
        : serverUrl;
    final thumbUrl = rawCover.isNotEmpty
        ? (rawCover.startsWith('http://') || rawCover.startsWith('https://')
            ? rawCover
            : '$cleanServerUrl${rawCover.startsWith('/') ? rawCover : '/$rawCover'}')
        : getImageUrl(serverUrl, comic.id, thumbnail: true);

    return Padding(
      padding: const EdgeInsets.fromLTRB(16, 5, 16, 5),
      child: NowenGlassCard(
        radius: NowenRadius.card,
        padding: const EdgeInsets.all(12),
        onTap: onTap,
        child: Row(
          children: [
            // 封面缩略图
            Container(
              decoration: BoxDecoration(
                borderRadius: BorderRadius.circular(NowenRadius.control),
                border: Border.all(color: t.borderLight),
                boxShadow: [
                  BoxShadow(
                    color: t.shadow.withValues(alpha: t.isDark ? 0.30 : 0.08),
                    blurRadius: 10,
                    offset: const Offset(0, 3),
                  ),
                ],
              ),
              child: ClipRRect(
                borderRadius: BorderRadius.circular(NowenRadius.control),
                child: SizedBox(
                  width: 60,
                  height: 84,
                  child: Stack(
                    fit: StackFit.expand,
                    children: [
                      AuthenticatedImage(
                        imageUrl: thumbUrl,
                        fit: BoxFit.cover,
                        placeholder: Container(
                          color: t.bgTertiary,
                          child: Icon(Icons.image_outlined,
                              size: 22, color: t.textMuted),
                        ),
                        errorWidget: Container(
                          color: t.bgTertiary,
                          child: Icon(Icons.broken_image_outlined,
                              size: 22, color: t.textMuted),
                        ),
                      ),
                      if (comic.progress > 0)
                        Positioned(
                          bottom: 0,
                          left: 0,
                          right: 0,
                          child: Container(
                            height: 3,
                            color: Colors.black38,
                            child: FractionallySizedBox(
                              alignment: Alignment.centerLeft,
                              widthFactor:
                                  (comic.progress / 100).clamp(0.0, 1.0),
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
            ),
            const SizedBox(width: 14),
            // 信息区域
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                mainAxisSize: MainAxisSize.min,
                children: [
                  Row(
                    children: [
                      if (comic.isSeriesShelfItem)
                        _TypeBadge(
                          label: l10n.translate('badge_series'),
                          color: t.primary,
                          isDark: t.isDark,
                        )
                      else if (comic.isNovel)
                        _TypeBadge(
                          label: l10n.translate('badge_novel'),
                          color: t.accent,
                          isDark: t.isDark,
                        ),
                      Expanded(
                        child: Text(
                          comic.title,
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: TextStyle(
                            fontSize: 15,
                            fontWeight: FontWeight.w700,
                            color: t.textPrimary,
                            letterSpacing: -0.2,
                          ),
                        ),
                      ),
                    ],
                  ),
                  if (comic.author.isNotEmpty) ...[
                    const SizedBox(height: 3),
                    Text(
                      comic.author,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: TextStyle(
                        color: t.textSecondary,
                        fontSize: 12,
                        fontWeight: FontWeight.w400,
                      ),
                    ),
                  ],
                  const SizedBox(height: 8),
                  Row(
                    children: [
                      if (comic.progress > 0) ...[
                        Container(
                          padding: const EdgeInsets.symmetric(
                              horizontal: 7, vertical: 2.5),
                          decoration: BoxDecoration(
                            gradient: t.softEnergyGradient,
                            borderRadius:
                                BorderRadius.circular(NowenRadius.pill),
                            border: Border.all(
                              color: t.primary.withValues(alpha: 0.25),
                            ),
                          ),
                          child: Text(
                            '${comic.progress}%',
                            style: TextStyle(
                              color: t.primary,
                              fontSize: 10.5,
                              fontWeight: FontWeight.w700,
                              fontFeatures: const [
                                FontFeature.tabularFigures()
                              ],
                            ),
                          ),
                        ),
                        const SizedBox(width: 8),
                      ],
                      if (comic.pageCount > 0)
                        Text(
                          comic.isSeriesShelfItem
                              ? l10n.format('count_items',
                                  {'count': comic.seriesItemCount})
                              : comic.isNovel
                                  ? l10n.format('count_chapters',
                                      {'count': comic.pageCount})
                                  : l10n.format('count_pages',
                                      {'count': comic.pageCount}),
                          style: TextStyle(
                            color: t.textMuted,
                            fontSize: 11.5,
                            fontWeight: FontWeight.w500,
                          ),
                        ),
                      if (comic.rating != null && comic.rating! > 0) ...[
                        const SizedBox(width: 10),
                        Icon(Icons.star_rounded,
                            size: 14, color: Colors.amber.shade500),
                        const SizedBox(width: 2),
                        Text(
                          comic.rating!.toStringAsFixed(1),
                          style: TextStyle(
                            color: t.textSecondary,
                            fontSize: 11.5,
                            fontWeight: FontWeight.w600,
                            fontFeatures: const [FontFeature.tabularFigures()],
                          ),
                        ),
                      ],
                    ],
                  ),
                ],
              ),
            ),
            if (onFavoriteToggle != null && !comic.isSeriesShelfItem)
              NowenBouncyTap(
                onTap: () {
                  HapticFeedback.lightImpact();
                  onFavoriteToggle?.call();
                },
                scaleDown: 0.85,
                child: Padding(
                  padding: const EdgeInsets.all(8),
                  child: HeartBounce(
                    trigger: comic.isFavorite,
                    child: Container(
                      width: 34,
                      height: 34,
                      decoration: BoxDecoration(
                        color: comic.isFavorite
                            ? const Color(0xFFFF6B6B).withValues(alpha: 0.14)
                            : t.bgTertiary,
                        borderRadius: BorderRadius.circular(11),
                      ),
                      child: Icon(
                        comic.isFavorite
                            ? Icons.favorite_rounded
                            : Icons.favorite_border_rounded,
                        color: comic.isFavorite
                            ? const Color(0xFFFF6B6B)
                            : t.textMuted,
                        size: 18,
                      ),
                    ),
                  ),
                ),
              ),
          ],
        ),
      ),
    );
  }
}

class _TypeBadge extends StatelessWidget {
  final String label;
  final Color color;
  final bool isDark;

  const _TypeBadge({
    required this.label,
    required this.color,
    required this.isDark,
  });

  @override
  Widget build(BuildContext context) {
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 7, vertical: 2),
      margin: const EdgeInsets.only(right: 8),
      decoration: BoxDecoration(
        color: color.withValues(alpha: isDark ? 0.22 : 0.12),
        borderRadius: BorderRadius.circular(NowenRadius.badge),
        border: Border.all(
          color: color.withValues(alpha: isDark ? 0.36 : 0.24),
        ),
      ),
      child: Text(
        label,
        style: TextStyle(
          color: isDark ? Color.lerp(color, Colors.white, 0.25) : color,
          fontSize: 10,
          fontWeight: FontWeight.w700,
        ),
      ),
    );
  }
}
