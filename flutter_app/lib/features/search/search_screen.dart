import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';

import '../../app/nowen_tokens.dart';
import '../../data/api/api_client.dart';
import '../../data/api/comic_api.dart';
import '../../data/models/comic.dart';
import '../../data/providers/auth_provider.dart';
import '../../data/providers/comic_provider.dart';
import '../../l10n/app_localizations.dart';
import '../../widgets/animations.dart';
import '../../widgets/authenticated_image.dart';
import '../../widgets/comic_list_tile.dart';
import '../../widgets/nowen_ui.dart';
import '../shell/app_shell.dart';

/// 搜索发现页 — NOWEN 邀请式搜索胶囊 + 稳定哈希彩色标签云
class SearchScreen extends ConsumerStatefulWidget {
  const SearchScreen({super.key});

  @override
  ConsumerState<SearchScreen> createState() => _SearchScreenState();
}

class _SearchScreenState extends ConsumerState<SearchScreen> {
  final _searchCtrl = TextEditingController();
  final _focusNode = FocusNode();
  List<Comic> _results = [];
  bool _searching = false;
  bool _hasSearched = false;
  String? _selectedTag;
  String? _selectedCategory;

  List<Tag> _tags = [];
  List<Category> _categories = [];

  @override
  void initState() {
    super.initState();
    _loadFilters();
  }

  @override
  void dispose() {
    _searchCtrl.dispose();
    _focusNode.dispose();
    super.dispose();
  }

  Future<void> _loadFilters() async {
    final tagsAsync = ref.read(tagsProvider.future);
    final catsAsync = ref.read(categoriesProvider.future);
    try {
      final tags = await tagsAsync;
      final cats = await catsAsync;
      if (mounted) {
        setState(() {
          _tags = tags;
          _categories = cats;
        });
      }
    } catch (_) {}
  }

  Future<void> _search() async {
    final query = _searchCtrl.text.trim();
    if (query.isEmpty && _selectedTag == null && _selectedCategory == null) {
      return;
    }

    _focusNode.unfocus();
    setState(() {
      _searching = true;
      _hasSearched = true;
    });
    try {
      final api = ref.read(comicApiProvider);
      final data = await api.listComics(
        search: query.isNotEmpty ? query : null,
        tag: _selectedTag,
        category: _selectedCategory,
      );
      final list = (data['comics'] as List<dynamic>?)
              ?.map((e) => Comic.fromJson(e))
              .toList() ??
          [];
      if (mounted) {
        setState(() {
          _results = list;
          _searching = false;
        });
      }
    } catch (_) {
      if (mounted) setState(() => _searching = false);
    }
  }

  void _clearAllFilters() {
    HapticFeedback.lightImpact();
    _searchCtrl.clear();
    setState(() {
      _selectedTag = null;
      _selectedCategory = null;
      _results = [];
      _hasSearched = false;
    });
  }

  @override
  Widget build(BuildContext context) {
    final t = NowenTokens.of(context);
    final l10n = AppLocalizations.of(context);
    final serverUrl = ref.watch(authProvider).serverUrl;
    final viewMode = ref.watch(viewModeProvider);
    final hasAnyFilter = _searchCtrl.text.trim().isNotEmpty ||
        _selectedTag != null ||
        _selectedCategory != null;

    return Scaffold(
      backgroundColor: Colors.transparent,
      body: NowenBackdrop(
        child: SafeArea(
          bottom: false,
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              // ─── 顶部标题与视图切换 ───
              Padding(
                padding: const EdgeInsets.fromLTRB(18, 10, 14, 8),
                child: Row(
                  children: [
                    Expanded(
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Text(
                            l10n.translate('search_page_title'),
                            style: TextStyle(
                              fontSize: 22,
                              fontWeight: FontWeight.w800,
                              color: t.textPrimary,
                              letterSpacing: -0.4,
                            ),
                          ),
                          const SizedBox(height: 2),
                          Text(
                            l10n.translate('search_page_subtitle'),
                            style: TextStyle(
                              fontSize: 12,
                              color: t.textSecondary,
                            ),
                          ),
                        ],
                      ),
                    ),
                    if (hasAnyFilter)
                      NowenIconPillButton(
                        icon: Icons.restart_alt_rounded,
                        tooltip: l10n.translate('search_reset'),
                        onTap: _clearAllFilters,
                      ),
                    NowenIconPillButton(
                      icon: viewMode == ViewMode.grid
                          ? Icons.view_agenda_outlined
                          : Icons.grid_view_rounded,
                      tooltip: viewMode == ViewMode.grid
                          ? l10n.translate('view_list')
                          : l10n.translate('view_grid'),
                      onTap: () {
                        HapticFeedback.lightImpact();
                        ref.read(viewModeProvider.notifier).state =
                            viewMode == ViewMode.grid
                                ? ViewMode.list
                                : ViewMode.grid;
                      },
                    ),
                  ],
                ),
              ),

              // ─── NOWEN 邀请式玻璃搜索胶囊 ───
              Padding(
                padding: const EdgeInsets.fromLTRB(16, 4, 16, 12),
                child: Container(
                  decoration: BoxDecoration(
                    color: t.glass,
                    borderRadius: BorderRadius.circular(NowenRadius.card),
                    border: Border.all(
                      color: _focusNode.hasFocus
                          ? t.primary.withValues(alpha: 0.65)
                          : t.glassBorder,
                      width: _focusNode.hasFocus ? 1.5 : 1,
                    ),
                    boxShadow: _focusNode.hasFocus
                        ? [
                            BoxShadow(
                              color: t.glow.withValues(alpha: 0.28),
                              blurRadius: 18,
                              offset: const Offset(0, 6),
                            ),
                          ]
                        : t.cardShadows,
                  ),
                  padding: const EdgeInsets.fromLTRB(14, 4, 6, 4),
                  child: Row(
                    children: [
                      Icon(
                        Icons.search_rounded,
                        size: 20,
                        color: _focusNode.hasFocus ? t.primary : t.textMuted,
                      ),
                      const SizedBox(width: 10),
                      Expanded(
                        child: TextField(
                          controller: _searchCtrl,
                          focusNode: _focusNode,
                          style: TextStyle(
                            color: t.textPrimary,
                            fontSize: 14.5,
                            fontWeight: FontWeight.w500,
                          ),
                          decoration: InputDecoration(
                            hintText: l10n.translate('search_hint'),
                            hintStyle: TextStyle(color: t.textMuted),
                            border: InputBorder.none,
                            enabledBorder: InputBorder.none,
                            focusedBorder: InputBorder.none,
                            filled: false,
                            contentPadding:
                                const EdgeInsets.symmetric(vertical: 12),
                          ),
                          textInputAction: TextInputAction.search,
                          onSubmitted: (_) => _search(),
                          onChanged: (_) => setState(() {}),
                        ),
                      ),
                      if (_searchCtrl.text.isNotEmpty)
                        GestureDetector(
                          onTap: () {
                            _searchCtrl.clear();
                            setState(() {});
                          },
                          child: Padding(
                            padding: const EdgeInsets.all(6),
                            child: Icon(
                              Icons.close_rounded,
                              size: 18,
                              color: t.textMuted,
                            ),
                          ),
                        ),
                      NowenBouncyTap(
                        onTap: _searching ? null : _search,
                        scaleDown: 0.92,
                        child: Container(
                          height: 36,
                          padding: const EdgeInsets.symmetric(horizontal: 14),
                          decoration: BoxDecoration(
                            gradient: t.energyGradient,
                            borderRadius:
                                BorderRadius.circular(NowenRadius.control),
                            boxShadow: [
                              BoxShadow(
                                color: t.primary.withValues(alpha: 0.32),
                                blurRadius: 10,
                                offset: const Offset(0, 3),
                              ),
                            ],
                          ),
                          child: Center(
                            child: _searching
                                ? const SizedBox(
                                    width: 16,
                                    height: 16,
                                    child: CircularProgressIndicator(
                                      strokeWidth: 2,
                                      color: Colors.white,
                                    ),
                                  )
                                : Text(
                                    l10n.search,
                                    style: const TextStyle(
                                      color: Colors.white,
                                      fontSize: 13,
                                      fontWeight: FontWeight.w700,
                                    ),
                                  ),
                          ),
                        ),
                      ),
                    ],
                  ),
                ),
              ),

              // ─── 俏皮彩色标签胶囊行 ───
              if (_tags.isNotEmpty)
                SizedBox(
                  height: 36,
                  child: ListView.separated(
                    scrollDirection: Axis.horizontal,
                    padding: const EdgeInsets.symmetric(horizontal: 16),
                    itemCount: _tags.length,
                    separatorBuilder: (_, __) => const SizedBox(width: 8),
                    itemBuilder: (_, i) {
                      final tag = _tags[i];
                      final selected = _selectedTag == tag.name;
                      return NowenTagPill(
                        label: tag.name,
                        icon: Icons.tag_rounded,
                        selected: selected,
                        onTap: () {
                          setState(
                              () => _selectedTag = selected ? null : tag.name);
                          _search();
                        },
                      );
                    },
                  ),
                ),

              // ─── 分类胶囊行 ───
              if (_categories.isNotEmpty)
                Padding(
                  padding: const EdgeInsets.only(top: 8),
                  child: SizedBox(
                    height: 36,
                    child: ListView.separated(
                      scrollDirection: Axis.horizontal,
                      padding: const EdgeInsets.symmetric(horizontal: 16),
                      itemCount: _categories.length,
                      separatorBuilder: (_, __) => const SizedBox(width: 8),
                      itemBuilder: (_, i) {
                        final cat = _categories[i];
                        final selected = _selectedCategory == cat.slug;
                        return NowenTagPill(
                          label: cat.name,
                          icon: Icons.category_rounded,
                          selected: selected,
                          onTap: () {
                            setState(() =>
                                _selectedCategory = selected ? null : cat.slug);
                            _search();
                          },
                        );
                      },
                    ),
                  ),
                ),

              const SizedBox(height: 12),

              // ─── 搜索结果区 ───
              Expanded(
                child: _results.isEmpty
                    ? Center(
                        child: Padding(
                          padding: const EdgeInsets.fromLTRB(
                              24, 0, 24, AppShell.dockClearance),
                          child: NowenGlassCard(
                            radius: NowenRadius.shell,
                            padding: const EdgeInsets.symmetric(
                                horizontal: 28, vertical: 30),
                            child: Column(
                              mainAxisSize: MainAxisSize.min,
                              children: [
                                NowenFloatingIcon(
                                  icon: _hasSearched
                                      ? Icons.search_off_rounded
                                      : Icons.travel_explore_rounded,
                                  color: _hasSearched ? t.warning : t.primary,
                                  boxSize: 72,
                                  iconSize: 32,
                                ),
                                const SizedBox(height: 18),
                                Text(
                                  _hasSearched
                                      ? l10n
                                          .translate('search_no_results_title')
                                      : l10n.translate('search_prompt_title'),
                                  style: TextStyle(
                                    color: t.textPrimary,
                                    fontSize: 16,
                                    fontWeight: FontWeight.w700,
                                  ),
                                ),
                                const SizedBox(height: 6),
                                Text(
                                  _hasSearched
                                      ? l10n.translate('search_no_results_desc')
                                      : l10n.translate('search_prompt_desc'),
                                  textAlign: TextAlign.center,
                                  style: TextStyle(
                                    color: t.textSecondary,
                                    fontSize: 12.5,
                                  ),
                                ),
                              ],
                            ),
                          ),
                        ),
                      )
                    : Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Padding(
                            padding: const EdgeInsets.fromLTRB(18, 2, 18, 10),
                            child: NowenSectionHeader(
                              title: l10n.translate('search_results'),
                              icon: Icons.auto_awesome_rounded,
                              badge: '${_results.length}',
                            ),
                          ),
                          Expanded(
                            child: viewMode == ViewMode.list
                                ? ListView.builder(
                                    padding: const EdgeInsets.only(
                                      bottom: AppShell.dockClearance,
                                    ),
                                    itemCount: _results.length,
                                    itemBuilder: (context, index) {
                                      final comic = _results[index];
                                      return StaggeredFadeSlide(
                                        index: index.clamp(0, 10),
                                        child: ComicListTile(
                                          comic: comic,
                                          serverUrl: serverUrl,
                                          onTap: () => context
                                              .push('/comic/${comic.id}'),
                                        ),
                                      );
                                    },
                                  )
                                : _buildSearchGrid(context, serverUrl),
                          ),
                        ],
                      ),
              ),
            ],
          ),
        ),
      ),
    );
  }

  Widget _buildSearchGrid(BuildContext context, String serverUrl) {
    final width = MediaQuery.of(context).size.width;
    final crossAxisCount = width > 900
        ? 6
        : width > 640
            ? 4
            : 3;

    return GridView.builder(
      padding: const EdgeInsets.fromLTRB(16, 0, 16, AppShell.dockClearance),
      gridDelegate: SliverGridDelegateWithFixedCrossAxisCount(
        crossAxisCount: crossAxisCount,
        childAspectRatio: 0.64,
        crossAxisSpacing: 12,
        mainAxisSpacing: 14,
      ),
      itemCount: _results.length,
      itemBuilder: (context, index) {
        final comic = _results[index];
        return _SearchGridCard(
          comic: comic,
          serverUrl: serverUrl,
          onTap: () => context.push('/comic/${comic.id}'),
        );
      },
    );
  }
}

/// 搜索结果网格卡片 — NOWEN 灵动圆角封面卡
class _SearchGridCard extends StatelessWidget {
  final Comic comic;
  final String serverUrl;
  final VoidCallback onTap;

  const _SearchGridCard({
    required this.comic,
    required this.serverUrl,
    required this.onTap,
  });

  @override
  Widget build(BuildContext context) {
    final t = NowenTokens.of(context);
    final l10n = AppLocalizations.of(context);
    final thumbUrl = getImageUrl(serverUrl, comic.id, thumbnail: true);

    return NowenBouncyTap(
      onTap: onTap,
      scaleDown: 0.94,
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
                        child: Icon(Icons.auto_stories_outlined,
                            color: t.textMuted),
                      ),
                      errorWidget: Container(
                        color: t.bgTertiary,
                        child:
                            Icon(Icons.menu_book_rounded, color: t.textMuted),
                      ),
                    ),
                    if (comic.isNovel)
                      Positioned(
                        top: 6,
                        left: 6,
                        child: Container(
                          padding: const EdgeInsets.symmetric(
                              horizontal: 7, vertical: 3),
                          decoration: BoxDecoration(
                            gradient: t.energyGradient,
                            borderRadius:
                                BorderRadius.circular(NowenRadius.pill),
                          ),
                          child: Text(
                            l10n.translate('badge_novel'),
                            style: const TextStyle(
                              color: Colors.white,
                              fontSize: 9.5,
                              fontWeight: FontWeight.w700,
                            ),
                          ),
                        ),
                      ),
                    if (comic.progress > 0)
                      Positioned(
                        bottom: 0,
                        left: 0,
                        right: 0,
                        child: Container(
                          height: 3.5,
                          color: Colors.black38,
                          child: FractionallySizedBox(
                            alignment: Alignment.centerLeft,
                            widthFactor: (comic.progress / 100).clamp(0.0, 1.0),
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
          Padding(
            padding: const EdgeInsets.fromLTRB(3, 6, 3, 0),
            child: Text(
              comic.title,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: TextStyle(
                fontSize: 12,
                fontWeight: FontWeight.w600,
                color: t.textPrimary,
              ),
            ),
          ),
        ],
      ),
    );
  }
}
