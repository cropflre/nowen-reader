import 'dart:math' as math;

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:shared_preferences/shared_preferences.dart';
import '../../app/nowen_tokens.dart';
import '../../data/api/api_client.dart';
import '../../data/api/comic_api.dart';
import '../../widgets/authenticated_image.dart';
import '../../widgets/continue_reading.dart';
import '../../widgets/home_recommendations.dart';
import '../../widgets/comic_list_tile.dart';
import '../../widgets/delete_confirm_dialog.dart';
import '../../widgets/nowen_ui.dart';
import '../shell/app_shell.dart';
import '../../data/models/comic.dart';
import '../../data/providers/auth_provider.dart';
import '../../data/providers/comic_provider.dart';
import '../../data/providers/server_branding_provider.dart';
import '../../l10n/app_localizations.dart';
import '../../widgets/animations.dart';
import '../../widgets/server_logo.dart';

/// 首页 — 极简优雅的书库浏览，支持合集优先展示
class HomeScreen extends ConsumerStatefulWidget {
  const HomeScreen({super.key});

  @override
  ConsumerState<HomeScreen> createState() => _HomeScreenState();
}

class _HomeScreenState extends ConsumerState<HomeScreen> {
  static const _seriesViewPreferenceKey = 'home_series_view';
  static const _legacyGroupByFolderPreferenceKey = 'home_group_by_folder';

  final _scrollController = ScrollController();
  bool _seriesView = true;
  bool _shelfModeReady = false;
  String? _directoryPageContext;
  int _directoryPage = 1;
  bool _batchMode = false;
  final Set<String> _selectedIds = <String>{};

  @override
  void initState() {
    super.initState();
    final shelf = ref.read(comicListProvider);
    _seriesView = shelf.params.seriesView;
    _shelfModeReady = shelf.hasLoaded;
    _scrollController.addListener(_onScroll);
    _initializeShelfMode();
  }

  Future<void> _initializeShelfMode() async {
    final prefs = await SharedPreferences.getInstance();
    final saved = prefs.getBool(_seriesViewPreferenceKey) ??
        prefs.getBool(_legacyGroupByFolderPreferenceKey) ??
        true;
    if (!mounted) return;

    setState(() {
      _seriesView = saved;
      _shelfModeReady = true;
    });

    final shelf = ref.read(comicListProvider);
    // Returning from a reader reuses the account-scoped pages and filters.
    if (shelf.hasLoaded && shelf.params.seriesView == saved) return;
    final current = shelf.params;
    final nextSort =
        saved && current.sort == 'pageCount' ? 'title' : current.sort;
    final nextOrder =
        saved && current.sort == 'pageCount' ? 'asc' : current.order;
    await ref.read(comicListProvider.notifier).loadComics(
          params: current.copyWith(
            page: 1,
            sort: nextSort,
            order: nextOrder,
            seriesView: saved,
            clearSearch: true,
            clearTag: true,
            clearCategory: true,
          ),
        );
  }

  Future<void> _setSeriesView(bool enabled) async {
    if (_seriesView == enabled) return;
    HapticFeedback.lightImpact();

    setState(() => _seriesView = enabled);
    final prefs = await SharedPreferences.getInstance();
    await prefs.setBool(_seriesViewPreferenceKey, enabled);

    final current = ref.read(comicListProvider).params;
    final nextSort =
        enabled && current.sort == 'pageCount' ? 'title' : current.sort;
    final nextOrder =
        enabled && current.sort == 'pageCount' ? 'asc' : current.order;
    await ref.read(comicListProvider.notifier).updateParams(
          current.copyWith(
            page: 1,
            sort: nextSort,
            order: nextOrder,
            seriesView: enabled,
          ),
        );
  }

  @override
  void dispose() {
    _scrollController.dispose();
    super.dispose();
  }

  void _onScroll() {
    if (_scrollController.position.pixels >=
        _scrollController.position.maxScrollExtent - 300) {
      ref.read(comicListProvider.notifier).loadMore();
    }
  }

  void _toggleSelect(String id) {
    setState(() {
      if (_selectedIds.contains(id)) {
        _selectedIds.remove(id);
      } else {
        _selectedIds.add(id);
      }
    });
  }

  void _selectAll(List<Comic> comics) {
    setState(() {
      final allIds = comics.map((c) => c.id).toSet();
      if (allIds.isNotEmpty && _selectedIds.length == allIds.length) {
        _selectedIds.clear();
      } else {
        _selectedIds
          ..clear()
          ..addAll(allIds);
      }
    });
  }

  void _invertSelection(List<Comic> comics) {
    setState(() {
      final next = <String>{};
      for (final c in comics) {
        if (!_selectedIds.contains(c.id)) next.add(c.id);
      }
      _selectedIds
        ..clear()
        ..addAll(next);
    });
  }

  void _exitBatchMode() {
    setState(() {
      _batchMode = false;
      _selectedIds.clear();
    });
  }

  Future<void> _confirmBatchDelete(List<Comic> comics) async {
    if (_selectedIds.isEmpty) return;
    final selectedItems =
        comics.where((c) => _selectedIds.contains(c.id)).toList();
    var seriesCount = 0;
    var multiFormatCount = 0;
    var estimatedFiles = 0;
    for (final c in selectedItems) {
      if (c.isSeriesShelfItem) {
        seriesCount++;
        estimatedFiles += c.comicCount > 0 ? c.comicCount : 1;
      } else {
        if (c.editionCount > 1) multiFormatCount++;
        estimatedFiles += c.editionCount > 1 ? c.editionCount : 1;
      }
    }
    final l10n = AppLocalizations.of(context);
    final parts = <String>[
      l10n.format('batch_delete_selected', {'count': selectedItems.length}),
    ];
    if (seriesCount > 0) {
      parts.add(
        l10n.format('batch_delete_series_part', {'count': seriesCount}),
      );
    }
    if (multiFormatCount > 0) {
      parts.add(
        l10n.format(
          'batch_delete_multi_format_part',
          {'count': multiFormatCount},
        ),
      );
    }
    final sep = l10n.isEnglish
        ? ', '
        : l10n.isJapanese
            ? '、'
            : '，';
    final desc = l10n.format('batch_delete_desc', {
      'parts': parts.join(sep),
      'files': estimatedFiles,
    });
    final res = await showDeleteConfirmDialog(
      context,
      title: l10n.format('batch_delete_title', {'count': selectedItems.length}),
      description: desc,
      showEditionOption: multiFormatCount > 0,
    );
    if (res == null || !res.confirmed || !mounted) return;
    try {
      await ref.read(comicApiProvider).batchDeleteComics(
            _selectedIds.toList(),
            deleteFiles: res.deleteFiles,
            deleteEditions: res.deleteEditions,
          );
      _exitBatchMode();
      await ref.read(comicListProvider.notifier).loadComics();
      if (!mounted) return;
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(
          content: Text(
            l10n.format('batch_deleted_toast', {'count': selectedItems.length}),
          ),
        ),
      );
    } catch (err) {
      if (!mounted) return;
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(
          content: Text(
            l10n.format('batch_delete_failed_error', {
              'error': extractDeleteErrorMessage(err, l10n: l10n),
            }),
          ),
        ),
      );
    }
  }

  @override
  Widget build(BuildContext context) {
    final state = ref.watch(comicListProvider);
    final authState = ref.watch(authProvider);
    final isAdmin = authState.user?.isAdmin == true;
    final viewMode = ref.watch(viewModeProvider);
    final librariesAsync = ref.watch(accessibleLibrariesProvider);
    final libraries = librariesAsync.valueOrNull ?? const <AccessibleLibrary>[];
    final cs = Theme.of(context).colorScheme;

    final branding = ref.watch(currentServerBrandingProvider);

    final selectedLibId = state.params.libraryId;
    AccessibleLibrary? activeLibrary;
    if (selectedLibId != null && selectedLibId.isNotEmpty) {
      for (final lib in libraries) {
        if (lib.id == selectedLibId) {
          activeLibrary = lib;
          break;
        }
      }
    } else if (libraries.length == 1) {
      activeLibrary = libraries.first;
    }

    final currentDir = state.params.directoryPath ?? '';
    final supportsDirNav =
        activeLibrary != null && activeLibrary.supportsDirectoryCategories;
    final directoryContext =
        '${ref.watch(comicListScopeProvider)}\u0000${activeLibrary?.id}\u0000$currentDir';
    final directoryPage =
        _directoryPageContext == directoryContext ? _directoryPage : 1;
    final dirAsync = supportsDirNav
        ? ref.watch(
            libraryDirectoriesProvider(
              LibraryDirectoryQueryKey(
                libraryId: activeLibrary.id,
                parent: currentDir,
                page: directoryPage,
              ),
            ),
          )
        : null;

    final t = NowenTokens.of(context);
    final l10n = AppLocalizations.of(context);
    final timeInfo = nowenTimeGreeting(l10n);
    final filterActive =
        state.params.type != null || (state.params.favoritesOnly == true);

    return Scaffold(
      backgroundColor: Colors.transparent,
      body: NowenBackdrop(
        child: RefreshIndicator(
          onRefresh: () async {
            final brandingRefresh =
                ref.read(serverBrandingProvider.notifier).refresh(force: true);
            ref.read(readingProgressRevisionProvider.notifier).state++;
            ref.read(recommendationsRevisionProvider.notifier).state++;
            ref.invalidate(accessibleLibrariesProvider);
            ref.invalidate(libraryDirectoriesProvider);
            await ref.read(comicListProvider.notifier).loadComics();
            await brandingRefresh;
          },
          color: t.primary,
          backgroundColor: t.bgSecondary,
          child: CustomScrollView(
            key: const PageStorageKey('home-shelf'),
            controller: _scrollController,
            slivers: [
              // ─── NOWEN 灵动玻璃顶栏 ───
              SliverAppBar(
                floating: true,
                snap: true,
                backgroundColor: Colors.transparent,
                toolbarHeight:
                    64 + (MediaQuery.textScalerOf(context).scale(16) - 16) * 3,
                titleSpacing: 14,
                title: _batchMode
                    ? Row(
                        children: [
                          Container(
                            padding: const EdgeInsets.symmetric(
                                horizontal: 10, vertical: 5),
                            decoration: BoxDecoration(
                              gradient: t.energyGradient,
                              borderRadius:
                                  BorderRadius.circular(NowenRadius.pill),
                            ),
                            child: Text(
                              l10n.format(
                                'selected_count',
                                {'count': _selectedIds.length},
                              ),
                              style: const TextStyle(
                                color: Colors.white,
                                fontSize: 13,
                                fontWeight: FontWeight.w700,
                              ),
                            ),
                          ),
                        ],
                      )
                    : Row(
                        children: [
                          Container(
                            padding: const EdgeInsets.all(2),
                            decoration: BoxDecoration(
                              borderRadius: BorderRadius.circular(12),
                              border: Border.all(
                                color: t.primary.withValues(alpha: 0.28),
                              ),
                              boxShadow: [
                                BoxShadow(
                                  color: t.glow.withValues(alpha: 0.22),
                                  blurRadius: 10,
                                  offset: const Offset(0, 2),
                                ),
                              ],
                            ),
                            child: ServerLogo(branding: branding, size: 30),
                          ),
                          const SizedBox(width: 8),
                          Expanded(
                            child: Column(
                              mainAxisSize: MainAxisSize.min,
                              crossAxisAlignment: CrossAxisAlignment.start,
                              children: [
                                Text(
                                  branding.name,
                                  maxLines: 1,
                                  overflow: TextOverflow.ellipsis,
                                  style: TextStyle(
                                    fontSize: 16,
                                    fontWeight: FontWeight.w800,
                                    color: t.textPrimary,
                                    letterSpacing: -0.3,
                                  ),
                                ),
                                const SizedBox(height: 1),
                                Row(
                                  children: [
                                    Icon(
                                      activeLibrary != null
                                          ? Icons.folder_special_rounded
                                          : timeInfo.icon,
                                      size: 11,
                                      color: t.primary,
                                    ),
                                    const SizedBox(width: 4),
                                    Expanded(
                                      child: Text(
                                        activeLibrary?.name ??
                                            timeInfo.greeting,
                                        maxLines: 1,
                                        overflow: TextOverflow.ellipsis,
                                        style: TextStyle(
                                          fontSize: 11,
                                          fontWeight: FontWeight.w500,
                                          color: t.textSecondary,
                                        ),
                                      ),
                                    ),
                                  ],
                                ),
                              ],
                            ),
                          ),
                        ],
                      ),
                actions: _batchMode && isAdmin
                    ? [
                        _ActionIcon(
                          icon: Icons.done_all_rounded,
                          tooltip: l10n.translate('select_all_page'),
                          onTap: () => _selectAll(state.comics),
                        ),
                        _ActionIcon(
                          icon: Icons.flip_rounded,
                          tooltip: l10n.translate('invert_selection'),
                          onTap: () => _invertSelection(state.comics),
                        ),
                        IconButton(
                          tooltip: l10n.translate('delete_selected'),
                          icon: Icon(Icons.delete_outline_rounded,
                              color: _selectedIds.isNotEmpty ? cs.error : null),
                          onPressed: _selectedIds.isEmpty
                              ? null
                              : () => _confirmBatchDelete(state.comics),
                        ),
                        _ActionIcon(
                          icon: Icons.close_rounded,
                          tooltip: l10n.translate('exit_batch_mode'),
                          onTap: _exitBatchMode,
                        ),
                        const SizedBox(width: 10),
                      ]
                    : [
                        if (isAdmin)
                          _ActionIcon(
                            icon: Icons.checklist_rounded,
                            tooltip: l10n.translate('batch_delete_manage'),
                            onTap: () => setState(() => _batchMode = true),
                          ),
                        _ActionIcon(
                          icon: Icons.casino_outlined,
                          tooltip: l10n.translate('home_random_pick'),
                          onTap: () => _showRandomPickSheet(
                            context,
                            state,
                            authState.serverUrl,
                          ),
                        ),
                        _ActionIcon(
                          icon: Icons.collections_bookmark_outlined,
                          tooltip: l10n.translate('collections'),
                          onTap: () => context.push('/collections'),
                        ),
                        _ActionIcon(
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
                        PopupMenuButton<String>(
                          tooltip: l10n.translate('sort'),
                          position: PopupMenuPosition.under,
                          onSelected: (sort) {
                            final current = state.params;
                            String order = 'desc';
                            if (sort == 'title') order = 'asc';
                            ref.read(comicListProvider.notifier).updateParams(
                                  current.copyWith(
                                      sort: sort, order: order, page: 1),
                                );
                          },
                          itemBuilder: (_) => [
                            _buildSortItem('addedAt', l10n.sortAddedAt,
                                Icons.schedule_rounded, state.params.sort),
                            _buildSortItem('title', l10n.sortTitle,
                                Icons.sort_by_alpha_rounded, state.params.sort),
                            _buildSortItem('lastReadAt', l10n.sortLastRead,
                                Icons.auto_stories_outlined, state.params.sort),
                            _buildSortItem('rating', l10n.sortRating,
                                Icons.star_outline_rounded, state.params.sort),
                            if (!_seriesView)
                              _buildSortItem(
                                  'pageCount',
                                  l10n.sortPageCount,
                                  Icons.description_outlined,
                                  state.params.sort),
                          ],
                          child: Container(
                            width: 34,
                            height: 34,
                            margin: const EdgeInsets.symmetric(horizontal: 2),
                            decoration: BoxDecoration(
                              color: t.glass,
                              borderRadius: BorderRadius.circular(11),
                              border: Border.all(color: t.glassBorder),
                            ),
                            child: Icon(Icons.swap_vert_rounded,
                                size: 18, color: t.textPrimary),
                          ),
                        ),
                        PopupMenuButton<String>(
                          tooltip: l10n.translate('filter'),
                          position: PopupMenuPosition.under,
                          onSelected: (filter) {
                            final current = state.params;
                            if (filter == 'all') {
                              ref.read(comicListProvider.notifier).updateParams(
                                    current.copyWith(
                                      clearType: true,
                                      favoritesOnly: false,
                                      page: 1,
                                    ),
                                  );
                            } else if (filter == 'favorites') {
                              ref.read(comicListProvider.notifier).updateParams(
                                    current.copyWith(
                                        favoritesOnly: true, page: 1),
                                  );
                            } else {
                              ref.read(comicListProvider.notifier).updateParams(
                                    current.copyWith(
                                        type: filter,
                                        favoritesOnly: false,
                                        page: 1),
                                  );
                            }
                          },
                          itemBuilder: (_) => [
                            _buildFilterItem('all', l10n.filterAll,
                                Icons.apps_rounded, state.params),
                            _buildFilterItem('comic', l10n.filterComic,
                                Icons.photo_library_outlined, state.params),
                            _buildFilterItem('novel', l10n.filterNovel,
                                Icons.menu_book_outlined, state.params),
                            _buildFilterItem('favorites', l10n.filterFavorites,
                                Icons.favorite_rounded, state.params),
                          ],
                          child: Container(
                            width: 34,
                            height: 34,
                            margin: const EdgeInsets.symmetric(horizontal: 2),
                            decoration: BoxDecoration(
                              color: filterActive
                                  ? t.primary
                                      .withValues(alpha: t.isDark ? 0.25 : 0.14)
                                  : t.glass,
                              borderRadius: BorderRadius.circular(11),
                              border: Border.all(
                                color: filterActive
                                    ? t.primary.withValues(alpha: 0.45)
                                    : t.glassBorder,
                              ),
                            ),
                            child: Icon(
                              Icons.tune_rounded,
                              size: 18,
                              color: filterActive ? t.primary : t.textPrimary,
                            ),
                          ),
                        ),
                        const SizedBox(width: 10),
                      ],
              ),

              // ─── 继续阅读 ───
              const SliverToBoxAdapter(
                child: ContinueReading(),
              ),

              // ─── 猜你喜欢（个性化推荐） ───
              if (!_batchMode &&
                  (state.params.search == null ||
                      state.params.search!.isEmpty) &&
                  (state.params.directoryPath == null ||
                      state.params.directoryPath!.isEmpty) &&
                  state.params.favoritesOnly != true)
                SliverToBoxAdapter(
                  child: HomeRecommendations(contentType: state.params.type),
                ),

              // ─── 书架模式：作品 / 文件（弹性滑动胶囊） ───
              SliverToBoxAdapter(
                child: Padding(
                  padding: const EdgeInsets.fromLTRB(16, 10, 16, 0),
                  child: _buildShelfModeToggle(cs),
                ),
              ),

              // ─── 多书库切换栏 ───
              if (libraries.length > 1)
                SliverToBoxAdapter(
                  child: Padding(
                    padding: const EdgeInsets.fromLTRB(16, 10, 16, 0),
                    child: _buildLibrarySelector(
                        cs, libraries, selectedLibId, state.params),
                  ),
                ),

              // ─── 物理目录分类导航（独立于人工 Category） ───
              if (supportsDirNav && dirAsync != null)
                SliverToBoxAdapter(
                  child: _buildDirectoryNavigation(
                    cs: cs,
                    serverUrl: authState.serverUrl,
                    library: activeLibrary,
                    currentDir: currentDir,
                    params: state.params,
                    dirAsync: dirAsync,
                    directoryContext: directoryContext,
                    directoryPage: directoryPage,
                  ),
                ),

              // ─── 内容区域 ───
              if (!_shelfModeReady || (state.comics.isEmpty && state.isLoading))
                const SliverFillRemaining(
                  hasScrollBody: false,
                  child: Center(
                    child: _LoadingIndicator(),
                  ),
                )
              else if (state.comics.isEmpty)
                SliverFillRemaining(
                  hasScrollBody: false,
                  child: _EmptyState(),
                )
              else
                _buildContent(context, state, authState, viewMode),

              // 为悬浮底部 Dock 预留空间
              const SliverToBoxAdapter(
                child: SizedBox(height: AppShell.dockClearance),
              ),
            ],
          ),
        ),
      ),
    );
  }

  /// 书架展示模式：采用 NOWEN 弹性滑动胶囊切换「作品 / 文件」
  Widget _buildShelfModeToggle(ColorScheme cs) {
    final l10n = AppLocalizations.of(context);
    return NowenSegmentedCapsule(
      items: [
        NowenSegmentItem(
          icon: Icons.auto_stories_rounded,
          label: l10n.translate('shelf_mode_series'),
        ),
        NowenSegmentItem(
          icon: Icons.view_module_rounded,
          label: l10n.translate('shelf_mode_files'),
        ),
      ],
      selectedIndex: _seriesView ? 0 : 1,
      onChanged: (index) => _setSeriesView(index == 0),
    );
  }

  /// 系列模式下服务端已经把目录作品折叠为虚拟书架项；单册模式返回原始作品。
  Widget _buildContent(
    BuildContext context,
    ComicListState state,
    AuthState authState,
    ViewMode viewMode,
  ) {
    return viewMode == ViewMode.grid
        ? _buildGrid(context, state, authState)
        : _buildList(context, state, authState);
  }

  void _openShelfItem(BuildContext context, Comic comic) {
    final seriesId = comic.seriesId;
    if (seriesId != null) {
      context.push('/series/${Uri.encodeComponent(seriesId)}');
      return;
    }
    context.push('/comic/${comic.id}');
  }

  void _showRandomPickSheet(
    BuildContext context,
    ComicListState state,
    String serverUrl,
  ) {
    HapticFeedback.lightImpact();
    showModalBottomSheet<void>(
      context: context,
      isScrollControlled: true,
      backgroundColor: Colors.transparent,
      builder: (sheetCtx) => _RandomPickSheet(
        params: state.params,
        initialTotal: state.totalCount,
        serverUrl: serverUrl,
        onOpen: (comic) {
          Navigator.of(sheetCtx).pop();
          _openShelfItem(context, comic);
        },
      ),
    );
  }

  Widget _buildLibrarySelector(
    ColorScheme cs,
    List<AccessibleLibrary> libraries,
    String? selectedLibId,
    ComicListParams params,
  ) {
    final l10n = AppLocalizations.of(context);
    return SizedBox(
      height: 34,
      child: ListView(
        scrollDirection: Axis.horizontal,
        children: [
          Padding(
            padding: const EdgeInsets.only(right: 8),
            child: ChoiceChip(
              label: Text(l10n.translate('all_libraries')),
              selected: selectedLibId == null || selectedLibId.isEmpty,
              visualDensity: VisualDensity.compact,
              onSelected: (_) {
                HapticFeedback.selectionClick();
                ref.read(comicListProvider.notifier).updateParams(
                      params.copyWith(
                        clearLibraryId: true,
                        clearDirectoryPath: true,
                        page: 1,
                      ),
                    );
              },
            ),
          ),
          for (final lib in libraries)
            Padding(
              padding: const EdgeInsets.only(right: 8),
              child: ChoiceChip(
                label: Text('${lib.name} (${lib.logicalCount})'),
                selected: selectedLibId == lib.id,
                visualDensity: VisualDensity.compact,
                onSelected: (_) {
                  HapticFeedback.selectionClick();
                  ref.read(comicListProvider.notifier).updateParams(
                        params.copyWith(
                          libraryId: lib.id,
                          clearDirectoryPath: true,
                          page: 1,
                        ),
                      );
                },
              ),
            ),
        ],
      ),
    );
  }

  void _navigateToDirectory(
    AccessibleLibrary library,
    String nextPath,
    ComicListParams currentParams,
    bool isExplicitSingleLibrary,
  ) {
    HapticFeedback.selectionClick();
    if (nextPath.isEmpty) {
      ref.read(comicListProvider.notifier).updateParams(
            currentParams.copyWith(
              libraryId: isExplicitSingleLibrary ? library.id : null,
              clearLibraryId: !isExplicitSingleLibrary,
              clearDirectoryPath: true,
              page: 1,
            ),
          );
      return;
    }
    ref.read(comicListProvider.notifier).updateParams(
          currentParams.copyWith(
            libraryId: library.id,
            directoryPath: nextPath,
            page: 1,
          ),
        );
  }

  void _setDirectoryPage(String directoryContext, int page) {
    setState(() {
      _directoryPageContext = directoryContext;
      _directoryPage = page;
    });
  }

  Widget _buildDirectoryNavigation({
    required ColorScheme cs,
    required String serverUrl,
    required AccessibleLibrary library,
    required String currentDir,
    required ComicListParams params,
    required AsyncValue<LibraryDirectoryListResponse> dirAsync,
    required String directoryContext,
    required int directoryPage,
  }) {
    final isExplicitSingleLibrary =
        params.libraryId != null && params.libraryId!.isNotEmpty;
    final dirData = dirAsync.valueOrNull;
    final nodes = dirData?.directories ?? const <LibraryDirectoryNode>[];

    List<LibraryDirectoryBreadcrumb> breadcrumbs;
    if (currentDir.isEmpty) {
      breadcrumbs = const [];
    } else if (dirData != null &&
        dirData.parent == currentDir &&
        dirData.breadcrumbs.isNotEmpty) {
      breadcrumbs = dirData.breadcrumbs;
    } else {
      final parts =
          currentDir.split('/').where((seg) => seg.isNotEmpty).toList();
      breadcrumbs = [
        for (var i = 0; i < parts.length; i++)
          LibraryDirectoryBreadcrumb(
            name: parts[i],
            path: parts.sublist(0, i + 1).join('/'),
          ),
      ];
    }

    if (nodes.isEmpty &&
        currentDir.isEmpty &&
        !dirAsync.isLoading &&
        directoryPage <= 1) {
      return const SizedBox.shrink();
    }

    final cleanServerUrl = serverUrl.endsWith('/')
        ? serverUrl.substring(0, serverUrl.length - 1)
        : serverUrl;
    final l10n = AppLocalizations.of(context);

    return Padding(
      padding: const EdgeInsets.fromLTRB(16, 10, 16, 2),
      child: Container(
        padding: const EdgeInsets.fromLTRB(12, 10, 12, 10),
        decoration: BoxDecoration(
          color: cs.surfaceContainerLow,
          borderRadius: BorderRadius.circular(12),
          border: Border.all(color: cs.outlineVariant.withOpacity(0.3)),
        ),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            SingleChildScrollView(
              scrollDirection: Axis.horizontal,
              child: Row(
                children: [
                  Container(
                    padding:
                        const EdgeInsets.symmetric(horizontal: 7, vertical: 3),
                    decoration: BoxDecoration(
                      color: cs.primaryContainer.withOpacity(0.5),
                      borderRadius: BorderRadius.circular(6),
                    ),
                    child: Row(
                      mainAxisSize: MainAxisSize.min,
                      children: [
                        Icon(
                          Icons.account_tree_outlined,
                          size: 13,
                          color: cs.primary,
                        ),
                        const SizedBox(width: 4),
                        Text(
                          l10n.translate('dir_categories'),
                          style: TextStyle(
                            fontSize: 11,
                            fontWeight: FontWeight.w600,
                            color: cs.primary,
                          ),
                        ),
                      ],
                    ),
                  ),
                  const SizedBox(width: 8),
                  InkWell(
                    borderRadius: BorderRadius.circular(6),
                    onTap: () => _navigateToDirectory(
                      library,
                      '',
                      params,
                      isExplicitSingleLibrary,
                    ),
                    child: Container(
                      padding: const EdgeInsets.symmetric(
                        horizontal: 8,
                        vertical: 4,
                      ),
                      decoration: BoxDecoration(
                        color: currentDir.isEmpty
                            ? cs.primary
                            : Colors.transparent,
                        borderRadius: BorderRadius.circular(6),
                      ),
                      child: Text(
                        l10n.translate('dir_all_works'),
                        style: TextStyle(
                          fontSize: 12,
                          fontWeight: FontWeight.w600,
                          color: currentDir.isEmpty
                              ? cs.onPrimary
                              : cs.onSurfaceVariant,
                        ),
                      ),
                    ),
                  ),
                  for (var i = 0; i < breadcrumbs.length; i++) ...[
                    Padding(
                      padding: const EdgeInsets.symmetric(horizontal: 2),
                      child: Icon(
                        Icons.chevron_right_rounded,
                        size: 16,
                        color: cs.onSurfaceVariant.withOpacity(0.6),
                      ),
                    ),
                    InkWell(
                      borderRadius: BorderRadius.circular(6),
                      onTap: () => _navigateToDirectory(
                        library,
                        breadcrumbs[i].path,
                        params,
                        isExplicitSingleLibrary,
                      ),
                      child: Container(
                        padding: const EdgeInsets.symmetric(
                          horizontal: 8,
                          vertical: 4,
                        ),
                        decoration: BoxDecoration(
                          color: i == breadcrumbs.length - 1
                              ? cs.primaryContainer.withOpacity(0.6)
                              : Colors.transparent,
                          borderRadius: BorderRadius.circular(6),
                        ),
                        child: Text(
                          breadcrumbs[i].name,
                          style: TextStyle(
                            fontSize: 12,
                            fontWeight: i == breadcrumbs.length - 1
                                ? FontWeight.w700
                                : FontWeight.w500,
                            color: i == breadcrumbs.length - 1
                                ? cs.primary
                                : cs.onSurfaceVariant,
                          ),
                        ),
                      ),
                    ),
                  ],
                  if (currentDir.isNotEmpty) ...[
                    const SizedBox(width: 8),
                    OutlinedButton.icon(
                      onPressed: () {
                        final parentPath = breadcrumbs.length > 1
                            ? breadcrumbs[breadcrumbs.length - 2].path
                            : '';
                        _navigateToDirectory(
                          library,
                          parentPath,
                          params,
                          isExplicitSingleLibrary,
                        );
                      },
                      icon: const Icon(Icons.arrow_upward_rounded, size: 13),
                      label: Text(
                        l10n.translate('dir_back_parent'),
                        style: const TextStyle(fontSize: 11),
                      ),
                      style: OutlinedButton.styleFrom(
                        visualDensity: VisualDensity.compact,
                        padding: const EdgeInsets.symmetric(
                          horizontal: 8,
                          vertical: 2,
                        ),
                      ),
                    ),
                  ],
                ],
              ),
            ),
            if (nodes.isNotEmpty) ...[
              const SizedBox(height: 8),
              SizedBox(
                height: 56,
                child: ListView.separated(
                  scrollDirection: Axis.horizontal,
                  itemCount: nodes.length,
                  separatorBuilder: (_, __) => const SizedBox(width: 8),
                  itemBuilder: (context, index) {
                    final node = nodes[index];
                    final rawCover = node.coverUrl.trim();
                    final coverUrl = rawCover.isEmpty
                        ? ''
                        : (rawCover.startsWith('http://') ||
                                rawCover.startsWith('https://')
                            ? rawCover
                            : '$cleanServerUrl${rawCover.startsWith('/') ? rawCover : '/$rawCover'}');
                    return InkWell(
                      borderRadius: BorderRadius.circular(10),
                      onTap: () => _navigateToDirectory(
                        library,
                        node.path,
                        params,
                        isExplicitSingleLibrary,
                      ),
                      child: Container(
                        width: 156,
                        padding: const EdgeInsets.all(6),
                        decoration: BoxDecoration(
                          color: cs.surface,
                          borderRadius: BorderRadius.circular(10),
                          border: Border.all(
                            color: cs.outlineVariant.withOpacity(0.35),
                          ),
                        ),
                        child: Row(
                          children: [
                            ClipRRect(
                              borderRadius: BorderRadius.circular(6),
                              child: SizedBox(
                                width: 34,
                                height: 42,
                                child: coverUrl.isNotEmpty
                                    ? AuthenticatedImage(
                                        imageUrl: coverUrl,
                                        fit: BoxFit.cover,
                                        placeholder: Container(
                                          color: cs.surfaceContainerHighest,
                                          child: Icon(
                                            Icons.folder_outlined,
                                            size: 16,
                                            color: cs.primary,
                                          ),
                                        ),
                                        errorWidget: Container(
                                          color: cs.surfaceContainerHighest,
                                          child: Icon(
                                            Icons.folder_outlined,
                                            size: 16,
                                            color: cs.primary,
                                          ),
                                        ),
                                      )
                                    : Container(
                                        color: cs.surfaceContainerHighest,
                                        child: Icon(
                                          Icons.folder_outlined,
                                          size: 18,
                                          color: cs.primary,
                                        ),
                                      ),
                              ),
                            ),
                            const SizedBox(width: 8),
                            Expanded(
                              child: Column(
                                mainAxisAlignment: MainAxisAlignment.center,
                                crossAxisAlignment: CrossAxisAlignment.start,
                                children: [
                                  Text(
                                    node.name,
                                    maxLines: 1,
                                    overflow: TextOverflow.ellipsis,
                                    style: const TextStyle(
                                      fontSize: 12,
                                      fontWeight: FontWeight.w600,
                                    ),
                                  ),
                                  const SizedBox(height: 2),
                                  Text(
                                    l10n.format(
                                      'dir_work_count',
                                      {'count': node.workCount},
                                    ),
                                    maxLines: 1,
                                    overflow: TextOverflow.ellipsis,
                                    style: TextStyle(
                                      fontSize: 11,
                                      color: cs.onSurfaceVariant,
                                    ),
                                  ),
                                ],
                              ),
                            ),
                            if (node.hasChildren)
                              Icon(
                                Icons.chevron_right_rounded,
                                size: 16,
                                color: cs.onSurfaceVariant.withOpacity(0.7),
                              ),
                          ],
                        ),
                      ),
                    );
                  },
                ),
              ),
            ],
            if ((dirData?.totalPages ?? 1) > 1 || directoryPage > 1) ...[
              const SizedBox(height: 8),
              Row(
                mainAxisAlignment: MainAxisAlignment.end,
                children: [
                  TextButton(
                    onPressed: dirAsync.isLoading || directoryPage <= 1
                        ? null
                        : () => _setDirectoryPage(
                            directoryContext, directoryPage - 1),
                    child: Text(l10n.translate('prev_page')),
                  ),
                  Text(
                      '$directoryPage / ${dirData == null || dirData.totalPages < directoryPage ? directoryPage : dirData.totalPages}'),
                  TextButton(
                    onPressed: dirAsync.isLoading ||
                            dirData == null ||
                            directoryPage >= dirData.totalPages
                        ? null
                        : () => _setDirectoryPage(
                            directoryContext, directoryPage + 1),
                    child: Text(l10n.translate('next_page')),
                  ),
                ],
              ),
            ],
          ],
        ),
      ),
    );
  }

  PopupMenuItem<String> _buildSortItem(
      String value, String label, IconData icon, String? currentSort) {
    final isSelected = currentSort == value;
    final cs = Theme.of(context).colorScheme;
    return PopupMenuItem(
      value: value,
      child: Row(
        children: [
          Icon(icon,
              size: 20, color: isSelected ? cs.primary : cs.onSurfaceVariant),
          const SizedBox(width: 12),
          Text(
            label,
            style: TextStyle(
              fontWeight: isSelected ? FontWeight.w600 : FontWeight.w400,
              color: isSelected ? cs.primary : null,
            ),
          ),
          if (isSelected) ...[
            const Spacer(),
            Icon(Icons.check_rounded, size: 18, color: cs.primary),
          ],
        ],
      ),
    );
  }

  PopupMenuItem<String> _buildFilterItem(
      String value, String label, IconData icon, ComicListParams params) {
    final isSelected = (value == 'all' &&
            params.type == null &&
            params.favoritesOnly != true) ||
        (value == 'favorites' && params.favoritesOnly == true) ||
        (value != 'all' && value != 'favorites' && params.type == value);
    final cs = Theme.of(context).colorScheme;
    return PopupMenuItem(
      value: value,
      child: Row(
        children: [
          Icon(
            icon,
            size: 20,
            color: isSelected
                ? (value == 'favorites' ? Colors.redAccent : cs.primary)
                : cs.onSurfaceVariant,
          ),
          const SizedBox(width: 12),
          Text(
            label,
            style: TextStyle(
              fontWeight: isSelected ? FontWeight.w600 : FontWeight.w400,
              color: isSelected ? cs.primary : null,
            ),
          ),
          if (isSelected) ...[
            const Spacer(),
            Icon(Icons.check_rounded, size: 18, color: cs.primary),
          ],
        ],
      ),
    );
  }

  Widget _buildGrid(
      BuildContext context, ComicListState state, AuthState authState) {
    final serverUrl = authState.serverUrl;
    final isAdmin = authState.user?.isAdmin == true;
    final cs = Theme.of(context).colorScheme;
    final width = MediaQuery.of(context).size.width;
    // 移动端 3 列舒适比例，平板自适应 4~6 列
    final crossAxisCount = width > 900
        ? 6
        : width > 640
            ? 4
            : 3;

    return SliverPadding(
      padding: const EdgeInsets.fromLTRB(16, 12, 16, 16),
      sliver: SliverGrid(
        gridDelegate: SliverGridDelegateWithFixedCrossAxisCount(
          crossAxisCount: crossAxisCount,
          childAspectRatio: 0.66,
          crossAxisSpacing: 12,
          mainAxisSpacing: 16,
        ),
        delegate: SliverChildBuilderDelegate(
          (context, index) {
            if (index >= state.comics.length) {
              return const Center(
                child: Padding(
                  padding: EdgeInsets.all(16),
                  child: _LoadingIndicator(),
                ),
              );
            }
            final item = state.comics[index];
            final isSelected = _selectedIds.contains(item.id);
            return StaggeredFadeSlide(
              index: index,
              child: GestureDetector(
                onLongPress: isAdmin
                    ? () {
                        HapticFeedback.mediumImpact();
                        setState(() {
                          _batchMode = true;
                          _selectedIds.add(item.id);
                        });
                      }
                    : null,
                child: Stack(
                  children: [
                    _ComicCard(
                      comic: item,
                      serverUrl: serverUrl,
                      onTap: () => _batchMode
                          ? _toggleSelect(item.id)
                          : _openShelfItem(context, item),
                      onFavoriteToggle: item.isSeriesShelfItem || _batchMode
                          ? null
                          : () => ref
                              .read(comicListProvider.notifier)
                              .toggleFavorite(item.id),
                    ),
                    if (_batchMode)
                      Positioned(
                        top: 6,
                        left: 6,
                        child: IgnorePointer(
                          child: Container(
                            width: 22,
                            height: 22,
                            decoration: BoxDecoration(
                              color: isSelected ? cs.primary : Colors.black54,
                              shape: BoxShape.circle,
                              border:
                                  Border.all(color: Colors.white, width: 1.5),
                            ),
                            child: Icon(
                              Icons.check_rounded,
                              size: 14,
                              color: isSelected
                                  ? Colors.white
                                  : Colors.transparent,
                            ),
                          ),
                        ),
                      ),
                  ],
                ),
              ),
            );
          },
          childCount: state.comics.length + (state.hasMore ? 1 : 0),
        ),
      ),
    );
  }

  Widget _buildList(
      BuildContext context, ComicListState state, AuthState authState) {
    final serverUrl = authState.serverUrl;
    final isAdmin = authState.user?.isAdmin == true;

    return SliverPadding(
      padding: const EdgeInsets.symmetric(vertical: 4),
      sliver: SliverList(
        delegate: SliverChildBuilderDelegate(
          (context, index) {
            if (index >= state.comics.length) {
              return const Center(
                child: Padding(
                  padding: EdgeInsets.all(16),
                  child: _LoadingIndicator(),
                ),
              );
            }
            final item = state.comics[index];
            final isSelected = _selectedIds.contains(item.id);
            return GestureDetector(
              onLongPress: isAdmin
                  ? () {
                      HapticFeedback.mediumImpact();
                      setState(() {
                        _batchMode = true;
                        _selectedIds.add(item.id);
                      });
                    }
                  : null,
              child: Row(
                children: [
                  if (_batchMode)
                    Checkbox(
                      value: isSelected,
                      onChanged: (_) => _toggleSelect(item.id),
                    ),
                  Expanded(
                    child: ComicListTile(
                      comic: item,
                      serverUrl: serverUrl,
                      onTap: () => _batchMode
                          ? _toggleSelect(item.id)
                          : _openShelfItem(context, item),
                      onFavoriteToggle: item.isSeriesShelfItem || _batchMode
                          ? null
                          : () => ref
                              .read(comicListProvider.notifier)
                              .toggleFavorite(item.id),
                    ),
                  ),
                ],
              ),
            );
          },
          childCount: state.comics.length + (state.hasMore ? 1 : 0),
        ),
      ),
    );
  }
}

/// 顶部操作图标按钮 — NOWEN 玻璃胶囊风格
class _ActionIcon extends StatelessWidget {
  final IconData icon;
  final String tooltip;
  final VoidCallback onTap;

  const _ActionIcon({
    required this.icon,
    required this.tooltip,
    required this.onTap,
  });

  @override
  Widget build(BuildContext context) {
    return NowenIconPillButton(
      icon: icon,
      tooltip: tooltip,
      onTap: onTap,
    );
  }
}

/// 精致的加载指示器
class _LoadingIndicator extends StatelessWidget {
  const _LoadingIndicator();

  @override
  Widget build(BuildContext context) {
    final t = NowenTokens.of(context);
    return Container(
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
    );
  }
}

/// 空状态 — 灵动漂浮图标 + NOWEN 玻璃卡
class _EmptyState extends StatelessWidget {
  @override
  Widget build(BuildContext context) {
    final t = NowenTokens.of(context);
    final l10n = AppLocalizations.of(context);
    return Center(
      child: Padding(
        padding: const EdgeInsets.all(24),
        child: NowenGlassCard(
          radius: NowenRadius.shell,
          padding: const EdgeInsets.symmetric(horizontal: 28, vertical: 32),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              const NowenFloatingIcon(
                icon: Icons.auto_stories_rounded,
                boxSize: 78,
                iconSize: 36,
              ),
              const SizedBox(height: 20),
              Text(
                l10n.translate('shelf_empty_title'),
                style: TextStyle(
                  fontSize: 17,
                  fontWeight: FontWeight.w700,
                  color: t.textPrimary,
                ),
              ),
              const SizedBox(height: 8),
              Text(
                l10n.translate('shelf_empty_subtitle'),
                textAlign: TextAlign.center,
                style: TextStyle(
                  fontSize: 13,
                  color: t.textSecondary,
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }
}

/// 漫画/小说网格卡片 — NOWEN 灵动圆润封面 + Q 弹反馈
class _ComicCard extends StatelessWidget {
  final Comic comic;
  final String serverUrl;
  final VoidCallback onTap;
  final VoidCallback? onFavoriteToggle;

  const _ComicCard({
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

    return NowenBouncyTap(
      onTap: onTap,
      scaleDown: 0.94,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          // 封面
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
                          child: Icon(Icons.auto_stories_outlined,
                              size: 26, color: t.textMuted),
                        ),
                      ),
                      errorWidget: Container(
                        color: t.bgTertiary,
                        child: Center(
                          child: Icon(Icons.menu_book_rounded,
                              size: 26, color: t.textMuted),
                        ),
                      ),
                    ),

                    // 底部轻渐变
                    Positioned(
                      bottom: 0,
                      left: 0,
                      right: 0,
                      height: 44,
                      child: Container(
                        decoration: const BoxDecoration(
                          gradient: LinearGradient(
                            begin: Alignment.bottomCenter,
                            end: Alignment.topCenter,
                            colors: [Color(0x99000000), Colors.transparent],
                          ),
                        ),
                      ),
                    ),

                    // 阅读能量进度条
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

                    // 收藏按钮（Q 弹心跳）
                    if (onFavoriteToggle != null && !comic.isSeriesShelfItem)
                      Positioned(
                        top: 6,
                        right: 6,
                        child: GestureDetector(
                          onTap: () {
                            HapticFeedback.lightImpact();
                            onFavoriteToggle?.call();
                          },
                          child: HeartBounce(
                            trigger: comic.isFavorite,
                            child: Container(
                              width: 26,
                              height: 26,
                              decoration: BoxDecoration(
                                color: comic.isFavorite
                                    ? const Color(0xFFFF6B6B)
                                        .withValues(alpha: 0.90)
                                    : Colors.black.withValues(alpha: 0.36),
                                borderRadius: BorderRadius.circular(9),
                                border: Border.all(
                                  color: Colors.white.withValues(alpha: 0.25),
                                  width: 0.8,
                                ),
                              ),
                              child: Icon(
                                comic.isFavorite
                                    ? Icons.favorite_rounded
                                    : Icons.favorite_border_rounded,
                                color: Colors.white,
                                size: 13,
                              ),
                            ),
                          ),
                        ),
                      ),

                    // 作品 / 类型俏皮胶囊角标
                    if (comic.isSeriesShelfItem)
                      Positioned(
                        top: 6,
                        left: 6,
                        child: Container(
                          padding: const EdgeInsets.symmetric(
                              horizontal: 7, vertical: 3),
                          decoration: BoxDecoration(
                            color: Colors.black.withValues(alpha: 0.56),
                            borderRadius:
                                BorderRadius.circular(NowenRadius.pill),
                            border: Border.all(
                              color: Colors.white.withValues(alpha: 0.22),
                              width: 0.8,
                            ),
                          ),
                          child: Text(
                            l10n.format(
                              'count_items',
                              {'count': comic.seriesItemCount},
                            ),
                            style: const TextStyle(
                              color: Colors.white,
                              fontSize: 9.5,
                              fontWeight: FontWeight.w700,
                            ),
                          ),
                        ),
                      )
                    else if (comic.isNovel)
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
                            boxShadow: [
                              BoxShadow(
                                color: t.primary.withValues(alpha: 0.35),
                                blurRadius: 6,
                              ),
                            ],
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
                  ],
                ),
              ),
            ),
          ),

          // 标题
          Padding(
            padding: const EdgeInsets.fromLTRB(3, 7, 3, 0),
            child: Text(
              comic.title,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: TextStyle(
                fontWeight: FontWeight.w600,
                fontSize: 12,
                height: 1.25,
                color: t.textPrimary,
              ),
            ),
          ),
        ],
      ),
    );
  }
}

/// 首页「随机挑书」底部弹窗（对齐 Web 端 `useRandomComic`，按当前筛选范围随机抽 1 本）
class _RandomPickSheet extends ConsumerStatefulWidget {
  final ComicListParams params;
  final int initialTotal;
  final String serverUrl;
  final ValueChanged<Comic> onOpen;

  const _RandomPickSheet({
    required this.params,
    required this.initialTotal,
    required this.serverUrl,
    required this.onOpen,
  });

  @override
  ConsumerState<_RandomPickSheet> createState() => _RandomPickSheetState();
}

class _RandomPickSheetState extends ConsumerState<_RandomPickSheet> {
  final _random = math.Random();
  Comic? _picked;
  int _knownTotal = 0;
  int? _lastPage;
  String? _lastId;
  bool _loading = true;
  bool _empty = false;
  String? _error;

  @override
  void initState() {
    super.initState();
    _knownTotal = widget.initialTotal;
    _pickRandom();
  }

  Future<Map<String, dynamic>> _fetchSinglePage(int page) {
    final p = widget.params;
    return ref.read(comicApiProvider).listComics(
          page: page,
          limit: 1,
          sort: p.sort,
          order: p.order,
          search: p.search,
          tag: p.tag,
          category: p.category,
          type: p.type,
          readingStatus: p.readingStatus,
          favoritesOnly: p.favoritesOnly,
          seriesView: p.seriesView,
          libraryId: p.libraryId,
          directoryPath: p.directoryPath,
        );
  }

  Future<void> _pickRandom() async {
    setState(() {
      _loading = true;
      _empty = false;
      _error = null;
    });
    try {
      var total = _knownTotal;
      if (total <= 0) {
        final probe = await _fetchSinglePage(1);
        total = (probe['total'] as num?)?.toInt() ??
            ((probe['comics'] as List?)?.length ?? 0);
        _knownTotal = total;
        if (total <= 0) {
          if (!mounted) return;
          setState(() {
            _picked = null;
            _loading = false;
            _empty = true;
          });
          return;
        }
      }

      Comic? chosen;
      for (var attempt = 0; attempt < 3; attempt++) {
        if (total <= 0) break;
        var candidatePage = _random.nextInt(total) + 1;
        if (total > 1 && candidatePage == _lastPage) {
          candidatePage = (candidatePage % total) + 1;
        }
        final data = await _fetchSinglePage(candidatePage);
        final updatedTotal = (data['total'] as num?)?.toInt() ?? total;
        total = updatedTotal;
        _knownTotal = updatedTotal;
        final list = (data['comics'] as List<dynamic>?)
                ?.whereType<Map>()
                .map((e) => Comic.fromJson(Map<String, dynamic>.from(e)))
                .toList() ??
            const <Comic>[];
        if (list.isEmpty) {
          if (updatedTotal <= 0) break;
          continue;
        }
        final item = list.first;
        _lastPage = candidatePage;
        if (total > 1 && item.id == _lastId && attempt < 2) {
          continue;
        }
        chosen = item;
        break;
      }

      if (!mounted) return;
      if (chosen == null) {
        setState(() {
          _picked = null;
          _loading = false;
          _empty = true;
        });
        return;
      }
      _lastId = chosen.id;
      setState(() {
        _picked = chosen;
        _loading = false;
      });
    } catch (e) {
      if (!mounted) return;
      setState(() {
        _loading = false;
        _error = e.toString();
      });
    }
  }

  @override
  Widget build(BuildContext context) {
    final t = NowenTokens.of(context);
    final l10n = AppLocalizations.of(context);
    final picked = _picked;

    return SafeArea(
      top: false,
      child: Container(
        margin: const EdgeInsets.fromLTRB(12, 0, 12, 12),
        padding: const EdgeInsets.fromLTRB(20, 14, 20, 20),
        decoration: BoxDecoration(
          color: t.bgSecondary,
          borderRadius: BorderRadius.circular(NowenRadius.shell),
          border: Border.all(color: t.glassBorder),
          boxShadow: t.cardShadows,
        ),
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
                Container(
                  width: 34,
                  height: 34,
                  decoration: BoxDecoration(
                    gradient: t.energyGradient,
                    borderRadius: BorderRadius.circular(10),
                  ),
                  child: const Icon(
                    Icons.casino_rounded,
                    color: Colors.white,
                    size: 18,
                  ),
                ),
                const SizedBox(width: 10),
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(
                        l10n.translate('home_random_pick'),
                        style: TextStyle(
                          fontSize: 16,
                          fontWeight: FontWeight.w800,
                          color: t.textPrimary,
                        ),
                      ),
                      Text(
                        l10n.translate('home_random_subtitle'),
                        style: TextStyle(
                          fontSize: 11.5,
                          color: t.textSecondary,
                        ),
                      ),
                    ],
                  ),
                ),
                IconButton(
                  icon: Icon(Icons.close_rounded, color: t.textSecondary),
                  onPressed: () => Navigator.of(context).pop(),
                ),
              ],
            ),
            const SizedBox(height: 16),
            if (_loading)
              SizedBox(
                height: 152,
                child: Center(
                  child: Column(
                    mainAxisSize: MainAxisSize.min,
                    children: [
                      CircularProgressIndicator(
                        strokeWidth: 2.4,
                        color: t.primary,
                      ),
                      const SizedBox(height: 12),
                      Text(
                        l10n.translate('home_random_picking'),
                        style: TextStyle(
                          fontSize: 13,
                          color: t.textSecondary,
                        ),
                      ),
                    ],
                  ),
                ),
              )
            else if (_empty)
              SizedBox(
                height: 120,
                child: Center(
                  child: Text(
                    l10n.translate('home_random_empty'),
                    style: TextStyle(fontSize: 13.5, color: t.textSecondary),
                  ),
                ),
              )
            else if (_error != null || picked == null)
              SizedBox(
                height: 120,
                child: Center(
                  child: Column(
                    mainAxisSize: MainAxisSize.min,
                    children: [
                      Text(
                        l10n.translate('home_random_failed'),
                        style: TextStyle(fontSize: 13.5, color: t.danger),
                      ),
                      const SizedBox(height: 10),
                      TextButton.icon(
                        onPressed: _pickRandom,
                        icon: const Icon(Icons.refresh_rounded, size: 16),
                        label: Text(l10n.translate('home_random_retry')),
                      ),
                    ],
                  ),
                ),
              )
            else ...[
              Row(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  ClipRRect(
                    borderRadius: BorderRadius.circular(12),
                    child: SizedBox(
                      width: 96,
                      height: 136,
                      child: AuthenticatedImage(
                        imageUrl: _resolvePickedCoverUrl(picked),
                        comicId: picked.id,
                        isThumbnail: true,
                        fit: BoxFit.cover,
                        errorWidget: Container(
                          color: t.bgTertiary,
                          child: Icon(
                            Icons.menu_book_rounded,
                            color: t.textMuted,
                            size: 28,
                          ),
                        ),
                      ),
                    ),
                  ),
                  const SizedBox(width: 14),
                  Expanded(
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Text(
                          picked.title,
                          maxLines: 3,
                          overflow: TextOverflow.ellipsis,
                          style: TextStyle(
                            fontSize: 15.5,
                            fontWeight: FontWeight.w800,
                            color: t.textPrimary,
                            height: 1.25,
                          ),
                        ),
                        if (picked.author.isNotEmpty) ...[
                          const SizedBox(height: 6),
                          Text(
                            picked.author,
                            maxLines: 1,
                            overflow: TextOverflow.ellipsis,
                            style: TextStyle(
                              fontSize: 12.5,
                              color: t.textSecondary,
                            ),
                          ),
                        ],
                        const SizedBox(height: 10),
                        Wrap(
                          spacing: 6,
                          runSpacing: 6,
                          children: [
                            _buildMetaChip(t, _countLabel(l10n, picked)),
                            if (picked.formatBadge.isNotEmpty)
                              _buildMetaChip(t, picked.formatBadge),
                            if (picked.hasReadingProgress)
                              _buildMetaChip(t, '${picked.progress}%'),
                          ],
                        ),
                      ],
                    ),
                  ),
                ],
              ),
              const SizedBox(height: 18),
              Row(
                children: [
                  Expanded(
                    child: OutlinedButton.icon(
                      onPressed: () {
                        HapticFeedback.selectionClick();
                        _pickRandom();
                      },
                      icon: const Icon(Icons.casino_outlined, size: 18),
                      label: Text(l10n.translate('home_random_another')),
                      style: OutlinedButton.styleFrom(
                        padding: const EdgeInsets.symmetric(vertical: 12),
                        shape: RoundedRectangleBorder(
                          borderRadius: BorderRadius.circular(12),
                        ),
                      ),
                    ),
                  ),
                  const SizedBox(width: 12),
                  Expanded(
                    child: FilledButton.icon(
                      onPressed: () {
                        HapticFeedback.lightImpact();
                        widget.onOpen(picked);
                      },
                      icon: const Icon(Icons.auto_stories_rounded, size: 18),
                      label: Text(l10n.translate('home_random_open')),
                      style: FilledButton.styleFrom(
                        padding: const EdgeInsets.symmetric(vertical: 12),
                        shape: RoundedRectangleBorder(
                          borderRadius: BorderRadius.circular(12),
                        ),
                      ),
                    ),
                  ),
                ],
              ),
            ],
          ],
        ),
      ),
    );
  }

  String _resolvePickedCoverUrl(Comic comic) {
    final raw = (comic.coverImageUrl ?? '').trim();
    if (raw.startsWith('http://') || raw.startsWith('https://')) {
      return raw;
    }
    if (raw.startsWith('/')) {
      final clean = widget.serverUrl.endsWith('/')
          ? widget.serverUrl.substring(0, widget.serverUrl.length - 1)
          : widget.serverUrl;
      return '$clean$raw';
    }
    return getImageUrl(widget.serverUrl, comic.id, thumbnail: true);
  }

  String _countLabel(AppLocalizations l10n, Comic comic) {
    if (comic.isSeriesShelfItem) {
      return l10n.format(
        'home_random_series_count',
        {'count': comic.seriesItemCount},
      );
    }
    if (comic.isNovel) {
      return l10n.format(
        'home_random_chapters_count',
        {'count': comic.pageCount},
      );
    }
    return l10n.format(
      'home_random_pages_count',
      {'count': comic.pageCount},
    );
  }

  Widget _buildMetaChip(NowenTokens t, String label) {
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 3),
      decoration: BoxDecoration(
        color: t.glass,
        borderRadius: BorderRadius.circular(NowenRadius.pill),
        border: Border.all(color: t.glassBorder),
      ),
      child: Text(
        label,
        style: TextStyle(
          fontSize: 11,
          fontWeight: FontWeight.w600,
          color: t.textSecondary,
        ),
      ),
    );
  }
}
