import 'dart:async';

import 'package:dio/dio.dart';
import 'package:flutter/foundation.dart' show kIsWeb;
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import '../../data/api/api_client.dart';
import '../../widgets/authenticated_image.dart';
import '../../widgets/home_recommendations.dart';
import '../../data/api/comic_api.dart';
import '../../data/models/comic.dart';
import '../../data/providers/auth_provider.dart';
import '../../data/providers/comic_provider.dart';
import '../../data/providers/cache_provider.dart';
import '../../data/services/cache_service.dart';
import '../../data/services/offline_library_service.dart';
import '../../l10n/app_localizations.dart';
import '../audiobook/offline/offline_audio_ui.dart';
import '../reader/novel_reader_screen.dart';
import '../../widgets/animations.dart';
import '../../widgets/delete_confirm_dialog.dart';

/// 漫画详情页 — 沉浸式优雅设计
class ComicDetailScreen extends ConsumerStatefulWidget {
  final String comicId;
  const ComicDetailScreen({super.key, required this.comicId});

  @override
  ConsumerState<ComicDetailScreen> createState() => _ComicDetailScreenState();
}

class _ComicDetailScreenState extends ConsumerState<ComicDetailScreen> {
  Comic? _comic;
  bool _loading = true;
  bool _refreshingFile = false;
  List<RecommendedComic> _similarComics = const [];

  @override
  void initState() {
    super.initState();
    _loadDetail();
  }

  Future<void> _loadDetail() async {
    setState(() => _loading = true);
    try {
      final api = ref.read(comicApiProvider);
      final data = await api.getComic(widget.comicId);
      if (!mounted) return;
      setState(() {
        _comic = Comic.fromJson(data);
        _loading = false;
      });
      unawaited(_loadSimilarComics());
    } catch (_) {
      if (mounted) setState(() => _loading = false);
    }
  }

  Future<void> _loadSimilarComics() async {
    try {
      final list = await ref
          .read(comicApiProvider)
          .getSimilarComics(widget.comicId, limit: 10);
      if (!mounted) return;
      setState(() => _similarComics = list);
    } catch (_) {
      // 离线或旧服务端无此接口时静默隐藏
    }
  }

  Future<void> _refreshComicFile(Comic comic) async {
    if (_refreshingFile) return;
    HapticFeedback.lightImpact();
    setState(() => _refreshingFile = true);
    final l10n = AppLocalizations.of(context);
    final unit = comic.isNovel
        ? l10n.translate('detail_unit_chapters')
        : l10n.translate('detail_unit_pages');
    try {
      final result =
          await ref.read(comicApiProvider).refreshComicFile(comic.id);
      if (!mounted) return;
      if (result.changed) {
        final serverUrl = ref.read(authProvider).serverUrl;
        readerImageLoader
            .invalidateUrl(getImageUrl(serverUrl, comic.id, thumbnail: true));
        ref.read(readingProgressRevisionProvider.notifier).state++;
      }
      await _loadDetail();
      if (!mounted) return;
      final message = result.changed
          ? l10n.format('detail_refresh_file_updated', {
              'prev': result.prevPageCount,
              'next': result.pageCount,
              'unit': unit,
            })
          : l10n.format('detail_refresh_file_up_to_date', {
              'count': result.pageCount,
              'unit': unit,
            });
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(
          content: Text(message),
          behavior: SnackBarBehavior.floating,
        ),
      );
    } on DioException catch (e) {
      if (!mounted) return;
      final msg = e.response?.statusCode == 404
          ? l10n.translate('detail_refresh_file_unsupported')
          : l10n.translate('detail_refresh_file_failed');
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(
          content: Text(msg),
          behavior: SnackBarBehavior.floating,
        ),
      );
    } catch (_) {
      if (!mounted) return;
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(
          content: Text(l10n.translate('detail_refresh_file_failed')),
          behavior: SnackBarBehavior.floating,
        ),
      );
    } finally {
      if (mounted) setState(() => _refreshingFile = false);
    }
  }

  Future<void> _toggleFavorite() async {
    if (_comic == null) return;
    HapticFeedback.lightImpact();
    try {
      final api = ref.read(comicApiProvider);
      final data = await api.toggleFavorite(widget.comicId);
      setState(() {
        _comic = _comic!.copyWith(isFavorite: data['isFavorite'] ?? false);
      });
    } catch (_) {}
  }

  Future<void> _updateRating(int rating) async {
    if (_comic == null) return;
    HapticFeedback.selectionClick();
    try {
      final api = ref.read(comicApiProvider);
      await api.updateRating(widget.comicId, rating);
      setState(() {
        _comic = _comic!.copyWith(rating: rating.toDouble());
      });
    } catch (_) {}
  }

  Future<void> _setReadingStatus(String status) async {
    if (_comic == null) return;
    HapticFeedback.selectionClick();
    try {
      final api = ref.read(comicApiProvider);
      await api.setReadingStatus(widget.comicId, status);
      setState(() {
        _comic = _comic!.copyWith(readingStatus: status);
      });
    } catch (_) {}
  }

  Future<void> _deleteComic(Comic comic) async {
    final res = await showDeleteConfirmDialog(
      context,
      title: '删除作品',
      description: comic.editions.length > 1
          ? '《${comic.title}》包含 ${comic.editions.length} 个格式版本，请选择删除方式。'
          : '即将删除《${comic.title}》，请选择删除方式。',
      showEditionOption: comic.editions.length > 1,
      editionCount: comic.editions.length,
    );
    if (res == null || !res.confirmed || !mounted) return;
    final includeEditions = comic.editions.length > 1 ? res.deleteEditions : false;
    try {
      await ref.read(comicApiProvider).deleteComic(
            comic.id,
            deleteFiles: res.deleteFiles,
            deleteEditions: includeEditions,
          );
      await ref.read(comicListProvider.notifier).loadComics();
      if (!mounted) return;
      if (!includeEditions && comic.editions.length > 1) {
        final remaining =
            comic.editions.where((e) => e.comicId != comic.id).toList();
        if (remaining.isNotEmpty) {
          ScaffoldMessenger.of(context).showSnackBar(
            const SnackBar(content: Text('已删除当前格式版本')),
          );
          context.pushReplacement('/comic/${remaining.first.comicId}');
          return;
        }
      }
      ScaffoldMessenger.of(context).showSnackBar(
        const SnackBar(content: Text('已删除作品')),
      );
      if (context.canPop()) context.pop();
    } catch (err) {
      if (!mounted) return;
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(content: Text('删除失败: ${extractDeleteErrorMessage(err)}')),
      );
    }
  }

  Future<void> _deleteSingleEdition(Comic comic, ComicEditionInfo ed) async {
    final res = await showDeleteConfirmDialog(
      context,
      title: '删除单个格式版本',
      description: '仅删除 ${ed.format.isNotEmpty ? ed.format : "当前"} 格式版本，保留《${comic.title}》的其他格式。',
    );
    if (res == null || !res.confirmed || !mounted) return;
    try {
      await ref.read(comicApiProvider).deleteComic(
            ed.comicId,
            deleteFiles: res.deleteFiles,
            deleteEditions: false,
          );
      await ref.read(comicListProvider.notifier).loadComics();
      if (!mounted) return;
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(content: Text('已删除 ${ed.format} 版本')),
      );
      if (ed.comicId == comic.id) {
        final remaining =
            comic.editions.where((item) => item.comicId != ed.comicId).toList();
        if (remaining.isNotEmpty) {
          context.pushReplacement('/comic/${remaining.first.comicId}');
        } else if (context.canPop()) {
          context.pop();
        }
      } else {
        await _loadDetail();
      }
    } catch (err) {
      if (!mounted) return;
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(content: Text('删除失败: ${extractDeleteErrorMessage(err)}')),
      );
    }
  }

  @override
  Widget build(BuildContext context) {
    ref.listen(readingProgressRevisionProvider, (_, __) => _loadDetail());
    final authState = ref.watch(authProvider);
    final serverUrl = authState.serverUrl;
    final isAdmin = authState.user?.isAdmin == true;
    final cs = Theme.of(context).colorScheme;
    final l10n = AppLocalizations.of(context);

    if (_loading) {
      return Scaffold(
        appBar: AppBar(),
        body: const Center(
          child: SizedBox(
            width: 28,
            height: 28,
            child: CircularProgressIndicator(strokeWidth: 2.5),
          ),
        ),
      );
    }

    final comic = _comic;
    if (comic == null) {
      return Scaffold(
        appBar: AppBar(),
        body: Center(
          child: Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              Icon(Icons.error_outline_rounded,
                  size: 48, color: cs.error.withOpacity(0.5)),
              const SizedBox(height: 16),
              Text('加载失败', style: TextStyle(color: cs.onSurfaceVariant)),
            ],
          ),
        ),
      );
    }

    final thumbUrl = getImageUrl(serverUrl, comic.id, thumbnail: true);

    return Scaffold(
      body: CustomScrollView(
        slivers: [
          // ─── 沉浸式封面 AppBar ───
          SliverAppBar(
            expandedHeight: 320,
            pinned: true,
            stretch: true,
            backgroundColor: cs.surface,
            leading: Padding(
              padding: const EdgeInsets.all(8),
              child: Container(
                decoration: BoxDecoration(
                  color: Colors.black.withOpacity(0.3),
                  borderRadius: BorderRadius.circular(12),
                ),
                child: IconButton(
                  icon: const Icon(Icons.arrow_back_rounded, color: Colors.white, size: 20),
                  onPressed: () => Navigator.of(context).pop(),
                ),
              ),
            ),
            actions: [
              if (isAdmin)
                Padding(
                  padding: const EdgeInsets.only(top: 8, bottom: 8, right: 4),
                  child: Container(
                    decoration: BoxDecoration(
                      color: Colors.black.withOpacity(0.3),
                      borderRadius: BorderRadius.circular(12),
                    ),
                    child: IconButton(
                      tooltip: '删除作品',
                      icon: const Icon(Icons.delete_outline_rounded,
                          color: Colors.redAccent, size: 20),
                      onPressed: () => _deleteComic(comic),
                    ),
                  ),
                ),
              Padding(
                padding: const EdgeInsets.all(8),
                child: Container(
                  decoration: BoxDecoration(
                    color: Colors.black.withOpacity(0.3),
                    borderRadius: BorderRadius.circular(12),
                  ),
                  child: IconButton(
                    icon: HeartBounce(
                      trigger: comic.isFavorite,
                      child: Icon(
                        comic.isFavorite
                            ? Icons.favorite_rounded
                            : Icons.favorite_border_rounded,
                        color: comic.isFavorite
                            ? const Color(0xFFFF6B6B)
                            : Colors.white,
                        size: 20,
                      ),
                    ),
                    onPressed: _toggleFavorite,
                  ),
                ),
              ),
            ],
            flexibleSpace: FlexibleSpaceBar(
              background: Stack(
                fit: StackFit.expand,
                children: [
                  // 封面图片
                  AuthenticatedImage(
                    imageUrl: thumbUrl,
                    fit: BoxFit.cover,
                    errorWidget: Container(color: cs.surfaceContainerHighest),
                  ),
                  // 渐变遮罩
                  Container(
                    decoration: BoxDecoration(
                      gradient: LinearGradient(
                        begin: Alignment.topCenter,
                        end: Alignment.bottomCenter,
                        stops: const [0.0, 0.4, 1.0],
                        colors: [
                          Colors.black.withOpacity(0.3),
                          Colors.transparent,
                          Colors.black.withOpacity(0.85),
                        ],
                      ),
                    ),
                  ),
                  // 底部信息
                  Positioned(
                    bottom: 20,
                    left: 20,
                    right: 20,
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        // 类型标签
                        if (comic.isNovel)
                          Container(
                            margin: const EdgeInsets.only(bottom: 8),
                            padding: const EdgeInsets.symmetric(
                                horizontal: 10, vertical: 4),
                            decoration: BoxDecoration(
                              color: Colors.white.withOpacity(0.2),
                              borderRadius: BorderRadius.circular(8),
                            ),
                            child: const Text(
                              '小说',
                              style: TextStyle(
                                color: Colors.white,
                                fontSize: 11,
                                fontWeight: FontWeight.w600,
                              ),
                            ),
                          ),
                        Text(
                          comic.title,
                          style: const TextStyle(
                            color: Colors.white,
                            fontSize: 24,
                            fontWeight: FontWeight.w800,
                            letterSpacing: -0.5,
                            height: 1.2,
                          ),
                          maxLines: 2,
                          overflow: TextOverflow.ellipsis,
                        ),
                        if (comic.author != null && comic.author!.isNotEmpty)
                          Padding(
                            padding: const EdgeInsets.only(top: 6),
                            child: Text(
                              comic.author!,
                              style: TextStyle(
                                color: Colors.white.withOpacity(0.7),
                                fontSize: 14,
                                fontWeight: FontWeight.w400,
                              ),
                            ),
                          ),
                      ],
                    ),
                  ),
                ],
              ),
            ),
          ),

          // ─── 内容区域 ───
          SliverPadding(
            padding: const EdgeInsets.fromLTRB(20, 20, 20, 32),
            sliver: SliverList(
              delegate: SliverChildListDelegate([
                // 开始阅读按钮
                SlideAndFade(
                  delay: const Duration(milliseconds: 100),
                  child: Container(
                    height: 52,
                    decoration: BoxDecoration(
                      gradient: LinearGradient(
                        colors: [cs.primary, cs.primary.withOpacity(0.8)],
                      ),
                      borderRadius: BorderRadius.circular(14),
                      boxShadow: [
                        BoxShadow(
                          color: cs.primary.withOpacity(0.25),
                          blurRadius: 12,
                          offset: const Offset(0, 4),
                        ),
                      ],
                    ),
                    child: Material(
                      color: Colors.transparent,
                      borderRadius: BorderRadius.circular(14),
                      child: InkWell(
                        borderRadius: BorderRadius.circular(14),
                        onTap: () {
                          HapticFeedback.lightImpact();
                          if (comic.isNovel) {
                            Navigator.of(context).push(
                              MaterialPageRoute(
                                builder: (_) => NovelReaderScreen(
                                  comicId: comic.id,
                                ),
                              ),
                            );
                          } else if (comic.isPdf) {
                            context.push('/pdf/${comic.id}?page=${comic.lastReadPage}');
                          } else {
                            context.push('/reader/${comic.id}?page=${comic.lastReadPage}');
                          }
                        },
                        child: Row(
                          mainAxisAlignment: MainAxisAlignment.center,
                          children: [
                            Icon(
                              comic.isNovel
                                  ? Icons.menu_book_rounded
                                  : Icons.play_arrow_rounded,
                              color: Colors.white,
                              size: 22,
                            ),
                            const SizedBox(width: 10),
                            Text(
                              comic.hasReadingProgress
                                  ? '继续阅读 (${comic.displayPage}/${comic.pageCount}${comic.isNovel ? "章" : "页"})'
                                  : '开始阅读',
                              style: const TextStyle(
                                color: Colors.white,
                                fontSize: 16,
                                fontWeight: FontWeight.w600,
                              ),
                            ),
                          ],
                        ),
                      ),
                    ),
                  ),
                ),
                const SizedBox(height: 24),

                // ─── 元数据信息 ───
                SlideAndFade(
                  delay: const Duration(milliseconds: 200),
                  child: _buildInfoCards(context, comic),
                ),
                const SizedBox(height: 20),

                // ─── 评分 ───
                SlideAndFade(
                  delay: const Duration(milliseconds: 300),
                  child: Container(
                    padding: const EdgeInsets.all(16),
                    decoration: BoxDecoration(
                      color: Theme.of(context).cardTheme.color,
                      borderRadius: BorderRadius.circular(14),
                    ),
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Text(
                          '评分',
                          style: TextStyle(
                            fontSize: 13,
                            fontWeight: FontWeight.w600,
                            color: cs.onSurfaceVariant.withOpacity(0.6),
                          ),
                        ),
                        const SizedBox(height: 10),
                        Row(
                          mainAxisAlignment: MainAxisAlignment.center,
                          children: List.generate(5, (i) {
                          final filled = i < (comic.rating ?? 0);
                          return GestureDetector(
                            onTap: () => _updateRating(i + 1),
                            child: Padding(
                              padding: const EdgeInsets.symmetric(horizontal: 6),
                              child: TweenAnimationBuilder<double>(
                                tween: Tween(begin: 0.0, end: 1.0),
                                duration: Duration(milliseconds: 300 + i * 80),
                                curve: Curves.elasticOut,
                                builder: (context, val, child) => Transform.scale(
                                  scale: val,
                                  child: child,
                                ),
                                child: Icon(
                                  filled ? Icons.star_rounded : Icons.star_outline_rounded,
                                  color: filled ? Colors.amber.shade600 : cs.onSurfaceVariant.withOpacity(0.2),
                                  size: 32,
                                ),
                              ),
                            ),
                          );
                        }),
                        ),
                      ],
                    ),
                  ),
                ),
                const SizedBox(height: 12),

                // ─── 阅读状态 ───
                SlideAndFade(
                  delay: const Duration(milliseconds: 400),
                  child: Container(
                    padding: const EdgeInsets.all(16),
                    decoration: BoxDecoration(
                      color: Theme.of(context).cardTheme.color,
                      borderRadius: BorderRadius.circular(14),
                    ),
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Text(
                          '阅读状态',
                          style: TextStyle(
                            fontSize: 13,
                            fontWeight: FontWeight.w600,
                            color: cs.onSurfaceVariant.withOpacity(0.6),
                          ),
                        ),
                        const SizedBox(height: 10),
                        Row(
                          children: [
                            _StatusPill('想读', 'want', comic.readingStatus, _setReadingStatus, cs),
                            const SizedBox(width: 8),
                            _StatusPill('在读', 'reading', comic.readingStatus, _setReadingStatus, cs),
                            const SizedBox(width: 8),
                            _StatusPill('读完', 'finished', comic.readingStatus, _setReadingStatus, cs),
                            const SizedBox(width: 8),
                            _StatusPill('搁置', 'shelved', comic.readingStatus, _setReadingStatus, cs),
                          ],
                        ),
                      ],
                    ),
                  ),
                ),
                const SizedBox(height: 12),

                // ─── 格式版本与文件目录 ───
                if (comic.editions.isNotEmpty || comic.fileLocation != null) ...[
                  SlideAndFade(
                    delay: const Duration(milliseconds: 480),
                    child: _buildEditionsAndLocationCard(context, comic, cs),
                  ),
                  const SizedBox(height: 12),
                ],

                // ─── 元数据刮削入口 ───
                SlideAndFade(
                  delay: const Duration(milliseconds: 500),
                  child: Container(
                    decoration: BoxDecoration(
                      color: Theme.of(context).cardTheme.color,
                      borderRadius: BorderRadius.circular(14),
                    ),
                    child: Material(
                      color: Colors.transparent,
                      borderRadius: BorderRadius.circular(14),
                      child: InkWell(
                        borderRadius: BorderRadius.circular(14),
                        onTap: () {
                          context.push('/metadata/${comic.id}').then((_) {
                            _loadDetail();
                          });
                        },
                        child: Padding(
                          padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 14),
                          child: Row(
                            children: [
                              Container(
                                width: 34,
                                height: 34,
                                decoration: BoxDecoration(
                                  color: Colors.purple.withOpacity(0.1),
                                  borderRadius: BorderRadius.circular(9),
                                ),
                                child: const Icon(Icons.auto_fix_high_rounded,
                                    size: 18, color: Colors.purple),
                              ),
                              const SizedBox(width: 14),
                              Expanded(
                                child: Text(
                                  comic.metadataSource != null && comic.metadataSource!.isNotEmpty
                                      ? '重新刮削元数据'
                                      : '刮削元数据',
                                  style: TextStyle(
                                    fontSize: 15,
                                    fontWeight: FontWeight.w500,
                                    color: cs.onSurface,
                                  ),
                                ),
                              ),
                              Icon(Icons.chevron_right_rounded,
                                  size: 20, color: cs.onSurfaceVariant.withOpacity(0.3)),
                            ],
                          ),
                        ),
                      ),
                    ),
                  ),
                ),
                const SizedBox(height: 8),

                // ─── AI 标题推断 ───
                SlideAndFade(
                  delay: const Duration(milliseconds: 550),
                  child: _AIInferTitleTile(
                    comicId: comic.id,
                    onTitleUpdated: () => _loadDetail(),
                  ),
                ),
                const SizedBox(height: 8),

                // ─── 原地刷新磁盘文件（管理员/书库管理员可见） ───
                if ((comic.canManage || isAdmin) && !comic.isSeriesShelfItem) ...[
                  SlideAndFade(
                    delay: const Duration(milliseconds: 575),
                    child: Container(
                      decoration: BoxDecoration(
                        color: Theme.of(context).cardTheme.color,
                        borderRadius: BorderRadius.circular(14),
                      ),
                      child: Material(
                        color: Colors.transparent,
                        borderRadius: BorderRadius.circular(14),
                        child: InkWell(
                          borderRadius: BorderRadius.circular(14),
                          onTap: _refreshingFile
                              ? null
                              : () => _refreshComicFile(comic),
                          child: Padding(
                            padding: const EdgeInsets.symmetric(
                                horizontal: 16, vertical: 14),
                            child: Row(
                              children: [
                                Container(
                                  width: 34,
                                  height: 34,
                                  decoration: BoxDecoration(
                                    color: Colors.teal.withValues(alpha: 0.12),
                                    borderRadius: BorderRadius.circular(9),
                                  ),
                                  child: _refreshingFile
                                      ? const Padding(
                                          padding: EdgeInsets.all(8),
                                          child: CircularProgressIndicator(
                                            strokeWidth: 2,
                                            color: Colors.teal,
                                          ),
                                        )
                                      : const Icon(
                                          Icons.sync_rounded,
                                          size: 18,
                                          color: Colors.teal,
                                        ),
                                ),
                                const SizedBox(width: 14),
                                Expanded(
                                  child: Column(
                                    crossAxisAlignment:
                                        CrossAxisAlignment.start,
                                    children: [
                                      Text(
                                        comic.isNovel
                                            ? l10n.translate(
                                                'detail_refresh_chapters')
                                            : l10n.translate(
                                                'detail_refresh_pages'),
                                        style: TextStyle(
                                          fontSize: 15,
                                          fontWeight: FontWeight.w500,
                                          color: cs.onSurface,
                                        ),
                                      ),
                                      Text(
                                        l10n.translate(
                                            'detail_refresh_file_desc'),
                                        style: TextStyle(
                                          fontSize: 11,
                                          color: cs.onSurfaceVariant
                                              .withValues(alpha: 0.6),
                                        ),
                                      ),
                                    ],
                                  ),
                                ),
                                Icon(
                                  Icons.chevron_right_rounded,
                                  size: 20,
                                  color: cs.onSurfaceVariant
                                      .withValues(alpha: 0.3),
                                ),
                              ],
                            ),
                          ),
                        ),
                      ),
                    ),
                  ),
                  const SizedBox(height: 8),
                ],

                // ─── 离线缓存 ───
                SlideAndFade(
                  delay: const Duration(milliseconds: 600),
                  child: _CacheBookTile(comic: comic),
                ),

                // ─── 标签 ───
                if (comic.tags.isNotEmpty) ...[
                  const SizedBox(height: 20),
                  Text(
                    '标签',
                    style: TextStyle(
                      fontSize: 13,
                      fontWeight: FontWeight.w600,
                      color: cs.onSurfaceVariant.withOpacity(0.6),
                    ),
                  ),
                  const SizedBox(height: 10),
                  Wrap(
                    spacing: 8,
                    runSpacing: 8,
                    children: comic.tags.map((t) {
                      return Container(
                        padding: const EdgeInsets.symmetric(
                            horizontal: 12, vertical: 6),
                        decoration: BoxDecoration(
                          color: cs.primaryContainer.withOpacity(0.3),
                          borderRadius: BorderRadius.circular(8),
                        ),
                        child: Text(
                          t.name,
                          style: TextStyle(
                            fontSize: 12,
                            fontWeight: FontWeight.w500,
                            color: cs.primary,
                          ),
                        ),
                      );
                    }).toList(),
                  ),
                ],

                // ─── 简介 ───
                if (comic.description != null && comic.description!.isNotEmpty) ...[
                  const SizedBox(height: 20),
                  Text(
                    '简介',
                    style: TextStyle(
                      fontSize: 13,
                      fontWeight: FontWeight.w600,
                      color: cs.onSurfaceVariant.withOpacity(0.6),
                    ),
                  ),
                  const SizedBox(height: 10),
                  Text(
                    comic.description!,
                    style: TextStyle(
                      color: cs.onSurfaceVariant.withOpacity(0.7),
                      fontSize: 14,
                      height: 1.6,
                    ),
                  ),
                ],

                // ─── 相似作品 ───
                if (_similarComics.isNotEmpty) ...[
                  const SizedBox(height: 24),
                  Text(
                    l10n.translate('detail_similar_works'),
                    style: TextStyle(
                      fontSize: 13,
                      fontWeight: FontWeight.w600,
                      color: cs.onSurfaceVariant.withValues(alpha: 0.65),
                    ),
                  ),
                  const SizedBox(height: 12),
                  SizedBox(
                    height: 204,
                    child: ListView.separated(
                      scrollDirection: Axis.horizontal,
                      itemCount: _similarComics.length,
                      separatorBuilder: (_, __) => const SizedBox(width: 12),
                      itemBuilder: (context, index) {
                        final item = _similarComics[index];
                        final reason = localizedRecommendReason(l10n, item);
                        return GestureDetector(
                          onTap: () {
                            HapticFeedback.lightImpact();
                            context.push('/comic/${item.id}');
                          },
                          child: SizedBox(
                            width: 112,
                            child: Column(
                              crossAxisAlignment: CrossAxisAlignment.start,
                              children: [
                                Expanded(
                                  child: ClipRRect(
                                    borderRadius: BorderRadius.circular(12),
                                    child: Container(
                                      color: cs.surfaceContainerHighest,
                                      child: AuthenticatedImage(
                                        imageUrl:
                                            item.resolvedCoverUrl(serverUrl),
                                        comicId: item.id,
                                        isThumbnail: true,
                                        fit: BoxFit.cover,
                                        errorWidget: Center(
                                          child: Icon(
                                            Icons.menu_book_rounded,
                                            size: 24,
                                            color: cs.onSurfaceVariant
                                                .withValues(alpha: 0.4),
                                          ),
                                        ),
                                      ),
                                    ),
                                  ),
                                ),
                                const SizedBox(height: 6),
                                Text(
                                  item.title,
                                  maxLines: 2,
                                  overflow: TextOverflow.ellipsis,
                                  style: TextStyle(
                                    fontSize: 12,
                                    fontWeight: FontWeight.w600,
                                    color: cs.onSurface,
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
                                    color: cs.onSurfaceVariant
                                        .withValues(alpha: 0.65),
                                  ),
                                ),
                              ],
                            ),
                          ),
                        );
                      },
                    ),
                  ),
                ],
              ]),
            ),
          ),
        ],
      ),
    );
  }

  /// 格式版本与文件目录信息卡片
  Widget _buildEditionsAndLocationCard(
      BuildContext context, Comic comic, ColorScheme cs) {
    final editions = comic.editions.isNotEmpty
        ? comic.editions
        : [
            ComicEditionInfo(
              comicId: comic.id,
              title: comic.title,
              format: comic.formatBadge,
              editionLabel: comic.editionLabel,
              isCurrent: true,
              isPreferred: true,
              fileSize: comic.fileSize,
              pageCount: comic.pageCount,
              lastReadPage: comic.lastReadPage,
              lastReadAt: comic.lastReadAt,
              readingStatus: comic.readingStatus,
              totalReadTime: comic.totalReadTime,
              fileLocation: comic.fileLocation,
            ),
          ];

    return Container(
      padding: const EdgeInsets.all(16),
      decoration: BoxDecoration(
        color: Theme.of(context).cardTheme.color,
        borderRadius: BorderRadius.circular(14),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              Icon(Icons.layers_outlined, size: 17, color: cs.primary),
              const SizedBox(width: 8),
              Text(
                editions.length > 1 ? '格式版本与文件目录 (${editions.length})' : '文件目录位置',
                style: TextStyle(
                  fontSize: 13,
                  fontWeight: FontWeight.w600,
                  color: cs.onSurfaceVariant.withOpacity(0.85),
                ),
              ),
            ],
          ),
          const SizedBox(height: 12),
          for (var i = 0; i < editions.length; i++) ...[
            if (i > 0) const SizedBox(height: 10),
            _buildEditionTile(context, comic, editions[i], editions.length > 1, cs),
          ],
        ],
      ),
    );
  }

  Widget _buildEditionTile(
    BuildContext context,
    Comic comic,
    ComicEditionInfo ed,
    bool multiEdition,
    ColorScheme cs,
  ) {
    final loc = ed.fileLocation;
    final sizeMB = ed.fileSize > 0
        ? '${(ed.fileSize / 1024 / 1024).toStringAsFixed(1)} MB'
        : '';
    return Container(
      padding: const EdgeInsets.all(12),
      decoration: BoxDecoration(
        color: ed.isCurrent && multiEdition
            ? cs.primaryContainer.withOpacity(0.22)
            : cs.surfaceContainerHighest.withOpacity(0.35),
        borderRadius: BorderRadius.circular(10),
        border: Border.all(
          color: ed.isCurrent && multiEdition
              ? cs.primary.withOpacity(0.4)
              : cs.outlineVariant.withOpacity(0.25),
        ),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              Container(
                padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 3),
                decoration: BoxDecoration(
                  color: cs.primary.withOpacity(0.14),
                  borderRadius: BorderRadius.circular(6),
                ),
                child: Text(
                  ed.format.isNotEmpty ? ed.format : 'BOOK',
                  style: TextStyle(
                    fontSize: 11,
                    fontWeight: FontWeight.w700,
                    color: cs.primary,
                  ),
                ),
              ),
              if (ed.editionLabel.isNotEmpty) ...[
                const SizedBox(width: 6),
                Text(
                  ed.editionLabel,
                  style: TextStyle(fontSize: 11, color: cs.onSurfaceVariant),
                ),
              ],
              if (multiEdition && ed.isPreferred) ...[
                const SizedBox(width: 6),
                Container(
                  padding: const EdgeInsets.symmetric(horizontal: 6, vertical: 2),
                  decoration: BoxDecoration(
                    color: Colors.teal.withOpacity(0.15),
                    borderRadius: BorderRadius.circular(5),
                  ),
                  child: Text(
                    ed.lastReadAt != null && ed.lastReadAt!.isNotEmpty
                        ? '最近阅读'
                        : '推荐',
                    style: const TextStyle(
                        fontSize: 10,
                        fontWeight: FontWeight.w600,
                        color: Colors.teal),
                  ),
                ),
              ],
              const Spacer(),
              if (sizeMB.isNotEmpty)
                Text(
                  sizeMB,
                  style: TextStyle(
                      fontSize: 11,
                      color: cs.onSurfaceVariant.withOpacity(0.8)),
                ),
              const SizedBox(width: 8),
              FilledButton.tonal(
                style: FilledButton.styleFrom(
                  padding:
                      const EdgeInsets.symmetric(horizontal: 10, vertical: 4),
                  minimumSize: const Size(0, 28),
                ),
                onPressed: () =>
                    context.push(ed.readerRoute(comic.comicType)),
                child: const Text('阅读', style: TextStyle(fontSize: 12)),
              ),
              if (multiEdition && ref.watch(authProvider).user?.isAdmin == true) ...[
                const SizedBox(width: 4),
                IconButton(
                  tooltip: '仅删除此格式版本',
                  visualDensity: VisualDensity.compact,
                  padding: EdgeInsets.zero,
                  constraints: const BoxConstraints(minWidth: 32, minHeight: 32),
                  icon: Icon(Icons.delete_outline_rounded,
                      size: 18, color: cs.error),
                  onPressed: () => _deleteSingleEdition(comic, ed),
                ),
              ],
            ],
          ),
          if (loc != null) ...[
            const SizedBox(height: 8),
            Text(
              '${loc.libraryName.isNotEmpty ? loc.libraryName : loc.libraryId}'
              '${loc.relativeDir.isNotEmpty ? ' / ${loc.relativeDir}' : ' / '}'
              '${loc.baseName.isNotEmpty ? ' · ${loc.baseName}' : ''}',
              style: TextStyle(
                fontSize: 11,
                color: cs.onSurfaceVariant.withOpacity(0.85),
              ),
            ),
            if (loc.realDirPath.isNotEmpty) ...[
              const SizedBox(height: 4),
              Row(
                children: [
                  Expanded(
                    child: Text(
                      '物理目录: ${loc.realDirPath}',
                      maxLines: 2,
                      overflow: TextOverflow.ellipsis,
                      style: TextStyle(
                        fontSize: 11,
                        fontFamily: 'monospace',
                        color: cs.onSurfaceVariant.withOpacity(0.75),
                      ),
                    ),
                  ),
                  IconButton(
                    tooltip: '复制物理目录',
                    icon: const Icon(Icons.copy_rounded, size: 16),
                    visualDensity: VisualDensity.compact,
                    onPressed: () {
                      Clipboard.setData(ClipboardData(text: loc.realDirPath));
                      ScaffoldMessenger.of(context).showSnackBar(
                        const SnackBar(
                          content: Text('已复制物理目录路径'),
                          duration: Duration(seconds: 2),
                        ),
                      );
                    },
                  ),
                ],
              ),
            ],
          ],
        ],
      ),
    );
  }

  /// 元数据信息卡片
  Widget _buildInfoCards(BuildContext context, Comic comic) {
    final cs = Theme.of(context).colorScheme;
    final items = <_InfoItem>[];

    if (comic.pageCount > 0) {
      items.add(_InfoItem(
        Icons.description_outlined,
        comic.isNovel ? '章节' : '页数',
        '${comic.pageCount}',
      ));
    }
    if (comic.fileSize > 0) {
      final mb = (comic.fileSize / 1024 / 1024).toStringAsFixed(1);
      items.add(_InfoItem(Icons.folder_outlined, '大小', '${mb}MB'));
    }
    if (comic.publisher != null && comic.publisher!.isNotEmpty) {
      items.add(_InfoItem(Icons.business_outlined, '出版社', comic.publisher!));
    }
    if (comic.year != null) {
      items.add(_InfoItem(Icons.calendar_today_outlined, '年份', '${comic.year}'));
    }
    if (comic.language != null && comic.language!.isNotEmpty) {
      items.add(_InfoItem(Icons.language_rounded, '语言', comic.language!));
    }
    if (comic.totalReadTime > 0) {
      final hours = comic.totalReadTime ~/ 3600;
      final mins = (comic.totalReadTime % 3600) ~/ 60;
      items.add(_InfoItem(
        Icons.timer_outlined,
        '阅读时间',
        hours > 0 ? '${hours}h ${mins}m' : '${mins}m',
      ));
    }

    if (items.isEmpty) return const SizedBox.shrink();

    return Container(
      padding: const EdgeInsets.all(16),
      decoration: BoxDecoration(
        color: Theme.of(context).cardTheme.color,
        borderRadius: BorderRadius.circular(14),
      ),
      child: Wrap(
        spacing: 20,
        runSpacing: 14,
        children: items.map((item) {
          return SizedBox(
            width: (MediaQuery.of(context).size.width - 80) / 3,
            child: Row(
              mainAxisSize: MainAxisSize.min,
              children: [
                Icon(item.icon, size: 16, color: cs.primary.withOpacity(0.6)),
                const SizedBox(width: 8),
                Flexible(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(
                        item.label,
                        style: TextStyle(
                          fontSize: 10,
                          color: cs.onSurfaceVariant.withOpacity(0.5),
                          fontWeight: FontWeight.w500,
                        ),
                      ),
                      Text(
                        item.value,
                        style: TextStyle(
                          fontSize: 13,
                          fontWeight: FontWeight.w600,
                          color: cs.onSurface,
                        ),
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                      ),
                    ],
                  ),
                ),
              ],
            ),
          );
        }).toList(),
      ),
    );
  }
}

class _InfoItem {
  final IconData icon;
  final String label;
  final String value;
  _InfoItem(this.icon, this.label, this.value);
}

/// 阅读状态胶囊
class _StatusPill extends StatelessWidget {
  final String label;
  final String value;
  final String? current;
  final Function(String) onTap;
  final ColorScheme cs;

  const _StatusPill(this.label, this.value, this.current, this.onTap, this.cs);

  @override
  Widget build(BuildContext context) {
    final isSelected = current == value;
    return Expanded(
      child: GestureDetector(
        onTap: () => onTap(isSelected ? '' : value),
        child: AnimatedContainer(
          duration: const Duration(milliseconds: 200),
          padding: const EdgeInsets.symmetric(vertical: 10),
          decoration: BoxDecoration(
            color: isSelected
                ? cs.primary.withOpacity(0.12)
                : cs.surfaceContainerHighest.withOpacity(0.5),
            borderRadius: BorderRadius.circular(10),
            border: isSelected
                ? Border.all(color: cs.primary.withOpacity(0.3), width: 1)
                : null,
          ),
          child: Center(
            child: Text(
              label,
              style: TextStyle(
                fontSize: 13,
                fontWeight: isSelected ? FontWeight.w600 : FontWeight.w400,
                color: isSelected ? cs.primary : cs.onSurfaceVariant.withOpacity(0.6),
              ),
            ),
          ),
        ),
      ),
    );
  }
}

// ============================================================
// 离线缓存按钮组件
// ============================================================

class _CacheBookTile extends ConsumerStatefulWidget {
  final Comic comic;
  const _CacheBookTile({required this.comic});

  @override
  ConsumerState<_CacheBookTile> createState() => _CacheBookTileState();
}

class _CacheBookTileState extends ConsumerState<_CacheBookTile> {
  @override
  Widget build(BuildContext context) {
    final cs = Theme.of(context).colorScheme;
    final cacheEntry = ref.watch(comicCacheEntryProvider(widget.comic.id));
    final status = cacheEntry?.status ?? CacheStatus.notCached;
    final serverUrl = ref.watch(authProvider).serverUrl;

    final isDownloading = status == CacheStatus.downloading;
    final isCached = cacheEntry?.isComplete ?? false;
    final isPaused = status == CacheStatus.paused;
    final isFailed = status == CacheStatus.failed;

    String subtitle;
    IconData icon;
    Color iconColor;

    if (isDownloading) {
      final p = cacheEntry!;
      subtitle = '下载中 ${p.cachedPages}/${p.totalPages}';
      icon = Icons.downloading_rounded;
      iconColor = Colors.blue;
    } else if (isCached) {
      subtitle = '已缓存 · ${_formatBytes(cacheEntry!.totalBytes)}';
      icon = Icons.download_done_rounded;
      iconColor = Colors.green;
    } else if (isPaused) {
      subtitle = '已暂停 · 点击继续';
      icon = Icons.pause_circle_outline_rounded;
      iconColor = Colors.orange;
    } else if (isFailed) {
      subtitle = '下载失败 · 点击重试';
      icon = Icons.error_outline_rounded;
      iconColor = cs.error;
    } else {
      subtitle = '下载到本地，离线也能阅读';
      icon = Icons.download_rounded;
      iconColor = cs.primary;
    }

    return Container(
      decoration: BoxDecoration(
        color: Theme.of(context).cardTheme.color,
        borderRadius: BorderRadius.circular(14),
      ),
      child: Column(
        children: [
          Material(
            color: Colors.transparent,
            borderRadius: BorderRadius.circular(14),
            child: InkWell(
              borderRadius: BorderRadius.circular(14),
              onTap: () => _handleTap(context, status, serverUrl),
              child: Padding(
                padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 14),
                child: Row(
                  children: [
                    Container(
                      width: 34,
                      height: 34,
                      decoration: BoxDecoration(
                        color: iconColor.withOpacity(0.1),
                        borderRadius: BorderRadius.circular(9),
                      ),
                      child: isDownloading
                          ? Padding(
                              padding: const EdgeInsets.all(8),
                              child: CircularProgressIndicator(
                                strokeWidth: 2,
                                value: cacheEntry?.progress,
                              ),
                            )
                          : Icon(icon, size: 18, color: iconColor),
                    ),
                    const SizedBox(width: 14),
                    Expanded(
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Text(
                            '离线缓存',
                            style: TextStyle(
                              fontSize: 15,
                              fontWeight: FontWeight.w500,
                              color: cs.onSurface,
                            ),
                          ),
                          Text(
                            subtitle,
                            style: TextStyle(
                              fontSize: 11,
                              color: cs.onSurfaceVariant.withOpacity(0.6),
                            ),
                          ),
                        ],
                      ),
                    ),
                    // 已缓存时显示删除按钮
                    if (isCached || isPaused)
                      IconButton(
                        icon: Icon(Icons.delete_outline_rounded,
                            size: 18, color: cs.error.withOpacity(0.6)),
                        tooltip: '删除缓存',
                        onPressed: () => _deleteCache(context),
                      )
                    else
                      Icon(Icons.chevron_right_rounded,
                          size: 20, color: cs.onSurfaceVariant.withOpacity(0.3)),
                  ],
                ),
              ),
            ),
          ),
          // 下载进度条
          if (isDownloading && cacheEntry != null)
            Padding(
              padding: const EdgeInsets.fromLTRB(16, 0, 16, 12),
              child: ClipRRect(
                borderRadius: BorderRadius.circular(4),
                child: LinearProgressIndicator(
                  value: cacheEntry.progress,
                  backgroundColor: cs.surfaceContainerHighest,
                  minHeight: 4,
                ),
              ),
            ),
          // 小说的离线音频：下载 / 暂停 / 仅清理音频
          if (widget.comic.isNovel && cacheEntry != null && !kIsWeb)
            Padding(
              padding: const EdgeInsets.fromLTRB(16, 0, 8, 10),
              child: OfflineAudioStatusRow(
                entry: cacheEntry,
                offline: ref.watch(authProvider).isOffline,
                onDownload: () => unawaited(downloadOfflineAudioFor(
                  context,
                  ref,
                  cacheEntry,
                  fromChapter: _readingChapter,
                )),
                onResume: () =>
                    unawaited(resumeOfflineAudioFor(context, ref, cacheEntry)),
                onDeleteAudio: () =>
                    unawaited(deleteOfflineAudioFor(context, ref, cacheEntry)),
              ),
            ),
        ],
      ),
    );
  }

  int get _readingChapter {
    final total = widget.comic.pageCount;
    if (total <= 0) return 0;
    return widget.comic.lastReadPage.clamp(0, total - 1);
  }

  Future<void> _handleTap(
      BuildContext context, CacheStatus status, String serverUrl) async {
    final notifier = ref.read(cacheEntriesProvider.notifier);

    if (status == CacheStatus.downloading) {
      // 暂停
      await notifier.pauseDownload(widget.comic.id);
    } else if (status == CacheStatus.paused || status == CacheStatus.failed) {
      // 恢复/重试
      await notifier.resumeDownload(
          comicId: widget.comic.id, serverUrl: serverUrl);
    } else if (status == CacheStatus.notCached) {
      // 开始缓存
      if (widget.comic.pageCount <= 0) {
        ScaffoldMessenger.of(context).showSnackBar(
          const SnackBar(content: Text('无法获取页数，请先打开书籍')),
        );
        return;
      }
      final apiClient = ref.read(apiClientProvider);
      // 小说：仅文本（默认）/ 文本 + 音频（后续 10 章 / 后续 30 章 / 全书）
      OfflineAudioPlan? audioPlan;
      if (widget.comic.isNovel && !kIsWeb) {
        final choice = await showOfflineDownloadSheet(
          context,
          apiClient: apiClient,
          totalChapters: widget.comic.pageCount,
          fromChapter: _readingChapter,
        );
        if (choice == null) return;
        audioPlan = choice.plan;
      }
      await notifier.startCache(
        comicId: widget.comic.id,
        title: widget.comic.title,
        isNovel: widget.comic.isNovel,
        totalPages: widget.comic.pageCount,
        serverUrl: serverUrl,
        audioPlan: audioPlan,
      );
      if (audioPlan != null) {
        await startOfflineAudioDownload(
          apiClient: apiClient,
          comicId: widget.comic.id,
          plan: audioPlan,
        );
      }
      if (context.mounted) {
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(
            content: Text(audioPlan == null
                ? '开始缓存《${widget.comic.title}》'
                : '开始缓存《${widget.comic.title}》，离线音频在后台下载'),
            duration: const Duration(seconds: 2),
          ),
        );
      }
    }
  }

  Future<void> _deleteCache(BuildContext context) async {
    final confirm = await showDialog<bool>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: const Text('删除缓存'),
        content: Text(widget.comic.isNovel
            ? '确定要删除《${widget.comic.title}》的离线缓存吗？离线音频会一并删除。'
            : '确定要删除《${widget.comic.title}》的离线缓存吗？'),
        actions: [
          TextButton(
            onPressed: () => Navigator.pop(ctx, false),
            child: const Text('取消'),
          ),
          FilledButton(
            onPressed: () => Navigator.pop(ctx, true),
            style: FilledButton.styleFrom(
              backgroundColor: Theme.of(ctx).colorScheme.error,
            ),
            child: const Text('删除'),
          ),
        ],
      ),
    );
    if (confirm == true) {
      await ref.read(cacheEntriesProvider.notifier).deleteCache(widget.comic.id);
    }
  }

  String _formatBytes(int bytes) {
    if (bytes < 1024) return '${bytes}B';
    if (bytes < 1024 * 1024) return '${(bytes / 1024).toStringAsFixed(1)}KB';
    return '${(bytes / 1024 / 1024).toStringAsFixed(1)}MB';
  }
}

// ============================================================
// AI 标题推断按钮组件
// ============================================================

/// AI 标题推断按钮组件
class _AIInferTitleTile extends ConsumerStatefulWidget {
  final String comicId;
  final VoidCallback onTitleUpdated;

  const _AIInferTitleTile({required this.comicId, required this.onTitleUpdated});

  @override
  ConsumerState<_AIInferTitleTile> createState() => _AIInferTitleTileState();
}

class _AIInferTitleTileState extends ConsumerState<_AIInferTitleTile> {
  bool _inferring = false;
  String? _result;
  bool _isError = false;

  Future<void> _inferTitle() async {
    setState(() { _inferring = true; _result = null; _isError = false; });
    try {
      final api = ref.read(comicApiProvider);
      final data = await api.aiInferTitle(widget.comicId);
      final title = data['title'] ?? data['inferredTitle'] ?? '';
      if (title.toString().isNotEmpty) {
        setState(() { _result = '推断标题: $title'; _isError = false; });
        widget.onTitleUpdated();
      } else {
        setState(() { _result = '未能推断出标题'; _isError = true; });
      }
    } catch (e) {
      setState(() { _result = '推断失败: $e'; _isError = true; });
    } finally {
      setState(() => _inferring = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final cs = Theme.of(context).colorScheme;

    return Container(
      decoration: BoxDecoration(
        color: Theme.of(context).cardTheme.color,
        borderRadius: BorderRadius.circular(14),
      ),
      child: Column(
        children: [
          Material(
            color: Colors.transparent,
            borderRadius: BorderRadius.circular(14),
            child: InkWell(
              borderRadius: BorderRadius.circular(14),
              onTap: _inferring ? null : _inferTitle,
              child: Padding(
                padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 14),
                child: Row(
                  children: [
                    Container(
                      width: 34,
                      height: 34,
                      decoration: BoxDecoration(
                        color: Colors.deepPurple.withOpacity(0.1),
                        borderRadius: BorderRadius.circular(9),
                      ),
                      child: _inferring
                          ? const Padding(
                              padding: EdgeInsets.all(8),
                              child: CircularProgressIndicator(strokeWidth: 2),
                            )
                          : const Icon(Icons.auto_awesome_rounded,
                              size: 18, color: Colors.deepPurple),
                    ),
                    const SizedBox(width: 14),
                    Expanded(
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Text(
                            'AI 推断标题',
                            style: TextStyle(
                              fontSize: 15,
                              fontWeight: FontWeight.w500,
                              color: cs.onSurface,
                            ),
                          ),
                          Text(
                            '结合目录与文件名智能推断',
                            style: TextStyle(
                              fontSize: 11,
                              color: cs.onSurfaceVariant.withOpacity(0.6),
                            ),
                          ),
                        ],
                      ),
                    ),
                    Icon(Icons.chevron_right_rounded,
                        size: 20, color: cs.onSurfaceVariant.withOpacity(0.3)),
                  ],
                ),
              ),
            ),
          ),
          if (_result != null)
            Padding(
              padding: const EdgeInsets.fromLTRB(16, 0, 16, 12),
              child: Container(
                width: double.infinity,
                padding: const EdgeInsets.all(10),
                decoration: BoxDecoration(
                  color: _isError
                      ? cs.errorContainer.withOpacity(0.3)
                      : cs.primaryContainer.withOpacity(0.3),
                  borderRadius: BorderRadius.circular(8),
                ),
                child: Text(
                  _result!,
                  style: TextStyle(
                    fontSize: 12,
                    color: _isError ? cs.error : cs.primary,
                  ),
                ),
              ),
            ),
        ],
      ),
    );
  }
}
