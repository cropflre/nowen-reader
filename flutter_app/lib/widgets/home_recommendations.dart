import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';

import '../app/nowen_tokens.dart';
import '../data/api/comic_api.dart';
import '../data/models/comic.dart';
import '../data/providers/auth_provider.dart';
import '../data/providers/comic_provider.dart';
import '../l10n/app_localizations.dart';
import 'authenticated_image.dart';
import 'nowen_ui.dart';

/// 将推荐/相似作品原因映射为本地化短语（优先展示 AI 推荐理由）。
String localizedRecommendReason(AppLocalizations l10n, RecommendedComic item) {
  final ai = item.aiReason?.trim();
  if (ai != null && ai.isNotEmpty) return ai;
  if (item.reasons.isEmpty) {
    return item.author.isNotEmpty
        ? item.author
        : l10n.translate('rec_reason_recommended');
  }
  final key = item.reasons.first;
  switch (key) {
    case 'similar_tags':
      return l10n.translate('rec_reason_similar_tags');
    case 'similar_genre':
      return l10n.translate('rec_reason_similar_genre');
    case 'same_author':
      return l10n.translate('rec_reason_same_author');
    case 'same_category':
      return l10n.translate('rec_reason_same_category');
    case 'tag_match':
      return l10n.translate('rec_reason_tag_match');
    case 'genre_match':
      return l10n.translate('rec_reason_genre_match');
    case 'highly_rated':
      return l10n.translate('rec_reason_highly_rated');
    case 'unread':
      return l10n.translate('rec_reason_unread');
    case 'recommended':
      return l10n.translate('rec_reason_recommended');
    default:
      return key;
  }
}

/// 首页「猜你喜欢」横向推荐区块（兼容旧服务端和离线降级）。
class HomeRecommendations extends ConsumerStatefulWidget {
  final String? contentType;

  const HomeRecommendations({super.key, this.contentType});

  @override
  ConsumerState<HomeRecommendations> createState() =>
      _HomeRecommendationsState();
}

class _HomeRecommendationsState extends ConsumerState<HomeRecommendations> {
  List<RecommendedComic> _items = const [];
  bool _initialLoading = true;
  bool _shuffling = false;
  int _requestId = 0;

  @override
  void initState() {
    super.initState();
    _fetch(shuffle: false);
  }

  @override
  void didUpdateWidget(HomeRecommendations oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (oldWidget.contentType != widget.contentType) {
      _fetch(shuffle: false);
    }
  }

  Future<void> _fetch({required bool shuffle}) async {
    final reqId = ++_requestId;
    if (shuffle && mounted) {
      setState(() => _shuffling = true);
    }
    try {
      final api = ref.read(comicApiProvider);
      final list = await api.listRecommendations(
        limit: 12,
        excludeRead: false,
        contentType: widget.contentType,
        shuffle: shuffle,
      );
      if (!mounted || reqId != _requestId) return;
      setState(() {
        _items = list;
        _initialLoading = false;
        _shuffling = false;
      });
    } catch (_) {
      if (!mounted || reqId != _requestId) return;
      setState(() {
        _initialLoading = false;
        _shuffling = false;
      });
    }
  }

  @override
  Widget build(BuildContext context) {
    ref.listen(comicListScopeProvider, (_, __) => _fetch(shuffle: false));
    ref.listen(
      recommendationsRevisionProvider,
      (_, __) => _fetch(shuffle: false),
    );

    if (_initialLoading || _items.isEmpty) return const SizedBox.shrink();

    final t = NowenTokens.of(context);
    final l10n = AppLocalizations.of(context);
    final serverUrl = ref.watch(authProvider).serverUrl;

    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Padding(
          padding: const EdgeInsets.fromLTRB(16, 12, 16, 0),
          child: NowenSectionHeader(
            title: l10n.translate('home_recommendations'),
            icon: Icons.auto_awesome_rounded,
            trailing: NowenBouncyTap(
              onTap: _shuffling
                  ? null
                  : () {
                      HapticFeedback.selectionClick();
                      _fetch(shuffle: true);
                    },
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
                    if (_shuffling)
                      SizedBox(
                        width: 12,
                        height: 12,
                        child: CircularProgressIndicator(
                          strokeWidth: 1.8,
                          color: t.primary,
                        ),
                      )
                    else
                      Icon(
                        Icons.shuffle_rounded,
                        size: 13,
                        color: t.primary,
                      ),
                    const SizedBox(width: 5),
                    Text(
                      l10n.translate('home_recommendations_shuffle'),
                      style: TextStyle(
                        fontSize: 11.5,
                        fontWeight: FontWeight.w600,
                        color: t.textPrimary,
                      ),
                    ),
                  ],
                ),
              ),
            ),
          ),
        ),
        Padding(
          padding: const EdgeInsets.only(top: 12),
          child: SizedBox(
            height: 204,
            child: ListView.separated(
              scrollDirection: Axis.horizontal,
              padding: const EdgeInsets.symmetric(horizontal: 16),
              itemCount: _items.length,
              separatorBuilder: (_, __) => const SizedBox(width: 12),
              itemBuilder: (context, index) {
                final item = _items[index];
                final reason = localizedRecommendReason(l10n, item);
                final coverUrl = item.resolvedCoverUrl(serverUrl);
                return NowenBouncyTap(
                  onTap: () {
                    HapticFeedback.lightImpact();
                    context.push('/comic/${item.id}');
                  },
                  scaleDown: 0.94,
                  child: SizedBox(
                    width: 120,
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Expanded(
                          child: Container(
                            decoration: BoxDecoration(
                              borderRadius:
                                  BorderRadius.circular(NowenRadius.card),
                              border: Border.all(color: t.glassBorder),
                              boxShadow: t.cardShadows,
                            ),
                            child: ClipRRect(
                              borderRadius:
                                  BorderRadius.circular(NowenRadius.card),
                              child: Stack(
                                fit: StackFit.expand,
                                children: [
                                  AuthenticatedImage(
                                    imageUrl: coverUrl,
                                    comicId: item.id,
                                    isThumbnail: true,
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
                                  if (item.aiReason != null &&
                                      item.aiReason!.isNotEmpty)
                                    Positioned(
                                      top: 7,
                                      right: 7,
                                      child: Container(
                                        padding: const EdgeInsets.all(4),
                                        decoration: BoxDecoration(
                                          gradient: t.energyGradient,
                                          borderRadius: BorderRadius.circular(
                                              NowenRadius.pill),
                                        ),
                                        child: const Icon(
                                          Icons.auto_awesome_rounded,
                                          size: 11,
                                          color: Colors.white,
                                        ),
                                      ),
                                    ),
                                ],
                              ),
                            ),
                          ),
                        ),
                        const SizedBox(height: 6),
                        Text(
                          item.title,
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
                          reason,
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: TextStyle(
                            fontSize: 10.5,
                            color: t.textSecondary,
                          ),
                        ),
                      ],
                    ),
                  ),
                );
              },
            ),
          ),
        ),
        Padding(
          padding: const EdgeInsets.fromLTRB(16, 12, 16, 4),
          child: Divider(height: 1, color: t.borderLight),
        ),
      ],
    );
  }
}
