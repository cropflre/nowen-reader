import 'package:dio/dio.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../api/comic_api.dart';
import 'auth_provider.dart';
import '../models/comic.dart';

/// 阅读器完成进度同步后，通知仍留在导航栈中的首页和详情页刷新。
final readingProgressRevisionProvider = StateProvider<int>((ref) => 0);

/// 首页个性化推荐刷新版本号（下拉刷新时递增）。
final recommendationsRevisionProvider = StateProvider<int>((ref) => 0);

/// 从服务端列表响应提取游标（Go omitempty 省略或空串时返回 null）。
String? parseNextCursor(Map<String, dynamic> data) {
  final raw = data['nextCursor']?.toString().trim();
  if (raw == null || raw.isEmpty) return null;
  return raw;
}

/// 统一计算是否还有下一页：
/// 1) 有非空 nextCursor -> 除非显式 hasMore == false，否则为 true；
/// 2) 本次请求使用了 cursor 且无 nextCursor -> 遵循 Go omitempty 语义（省略即最后一页）；
/// 3) 响应显式包含 hasMore 字段 -> 遵循服务端值；
/// 4) 旧服务端兼容 -> 按 loadedCount < total（无 total 时按 batchLength >= fallbackPageSize）。
bool resolveHasMore({
  required Map<String, dynamic> data,
  required int loadedCount,
  int? total,
  required String? nextCursor,
  required bool usedCursor,
  int batchLength = 0,
  int fallbackPageSize = 20,
}) {
  if (nextCursor != null && nextCursor.isNotEmpty) {
    return data['hasMore'] != false;
  }
  if (usedCursor) {
    return data['hasMore'] == true;
  }
  if (data.containsKey('hasMore')) {
    return data['hasMore'] == true;
  }
  if (total != null) {
    return loadedCount < total;
  }
  return batchLength >= fallbackPageSize;
}

void notifyReadingProgress(WidgetRef ref, String comicId) {
  ref.invalidate(comicDetailProvider(comicId));
  ref.invalidate(statsProvider);
  ref.read(comicListProvider.notifier).refreshVisible();
  ref.read(readingProgressRevisionProvider.notifier).state++;
}

/// 漫画列表参数
class ComicListParams {
  final int page;
  final int limit;
  final String sort;
  final String order;
  final String? search;
  final String? tag;
  final String? category;
  final String? type;
  final String? readingStatus;
  final bool? favoritesOnly;
  final bool seriesView;
  final String? libraryId;
  final String? directoryPath;

  const ComicListParams({
    this.page = 1,
    this.limit = 20,
    this.sort = 'addedAt',
    this.order = 'desc',
    this.search,
    this.tag,
    this.category,
    this.type,
    this.readingStatus,
    this.favoritesOnly,
    this.seriesView = true,
    this.libraryId,
    this.directoryPath,
  });

  ComicListParams copyWith({
    int? page,
    String? sort,
    String? order,
    String? search,
    String? tag,
    String? category,
    String? type,
    String? readingStatus,
    bool? favoritesOnly,
    bool? seriesView,
    String? libraryId,
    String? directoryPath,
    bool clearSearch = false,
    bool clearTag = false,
    bool clearCategory = false,
    bool clearType = false,
    bool clearLibraryId = false,
    bool clearDirectoryPath = false,
  }) {
    final nextLibraryId = clearLibraryId ? null : (libraryId ?? this.libraryId);
    final nextDirectoryPath = (clearLibraryId || clearDirectoryPath)
        ? null
        : (directoryPath ?? this.directoryPath);
    return ComicListParams(
      page: page ?? this.page,
      limit: limit,
      sort: sort ?? this.sort,
      order: order ?? this.order,
      search: clearSearch ? null : (search ?? this.search),
      tag: clearTag ? null : (tag ?? this.tag),
      category: clearCategory ? null : (category ?? this.category),
      type: clearType ? null : (type ?? this.type),
      readingStatus: readingStatus ?? this.readingStatus,
      favoritesOnly: favoritesOnly ?? this.favoritesOnly,
      seriesView: seriesView ?? this.seriesView,
      libraryId: nextLibraryId,
      directoryPath: nextDirectoryPath,
    );
  }
}

/// 漫画列表状态
class ComicListState {
  final List<Comic> comics;
  final int totalCount;
  final bool isLoading;
  final bool hasLoaded;
  final bool hasMore;
  final String? nextCursor;
  final ComicListParams params;
  final String? error;

  const ComicListState({
    this.comics = const [],
    this.totalCount = 0,
    this.isLoading = false,
    this.hasLoaded = false,
    this.hasMore = true,
    this.nextCursor,
    this.params = const ComicListParams(),
    this.error,
  });

  ComicListState copyWith({
    List<Comic>? comics,
    int? totalCount,
    bool? isLoading,
    bool? hasLoaded,
    bool? hasMore,
    String? nextCursor,
    bool clearNextCursor = false,
    ComicListParams? params,
    String? error,
    bool clearError = false,
  }) {
    return ComicListState(
      comics: comics ?? this.comics,
      totalCount: totalCount ?? this.totalCount,
      isLoading: isLoading ?? this.isLoading,
      hasLoaded: hasLoaded ?? this.hasLoaded,
      hasMore: hasMore ?? this.hasMore,
      nextCursor: clearNextCursor ? null : (nextCursor ?? this.nextCursor),
      params: params ?? this.params,
      error: clearError ? null : (error ?? this.error),
    );
  }
}

/// 漫画列表 Notifier
class ComicListNotifier extends StateNotifier<ComicListState> {
  final Ref _ref;
  int _requestVersion = 0;

  ComicListNotifier(this._ref) : super(const ComicListState());

  /// 加载漫画列表（刷新/首次加载）
  Future<void> loadComics({ComicListParams? params}) async {
    final p = params ?? state.params;
    final version = ++_requestVersion;
    state = state.copyWith(
      isLoading: true,
      params: p.copyWith(page: 1),
      clearError: true,
    );
    try {
      final api = _ref.read(comicApiProvider);
      final data = await api.listComics(
        page: 1,
        limit: p.limit,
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
      if (!mounted || version != _requestVersion) return;
      final list = (data['comics'] as List<dynamic>?)
              ?.map((e) => Comic.fromJson(e))
              .toList() ??
          [];
      final total = (data['total'] as num?)?.toInt() ?? list.length;
      final nextCursor = parseNextCursor(data);
      state = state.copyWith(
        comics: list,
        totalCount: total,
        isLoading: false,
        hasLoaded: true,
        hasMore: resolveHasMore(
          data: data,
          loadedCount: list.length,
          total: total,
          nextCursor: nextCursor,
          usedCursor: false,
          batchLength: list.length,
          fallbackPageSize: p.limit,
        ),
        nextCursor: nextCursor,
        clearNextCursor: nextCursor == null,
        params: p.copyWith(page: 1),
      );
    } catch (e) {
      if (!mounted || version != _requestVersion) return;
      state = state.copyWith(isLoading: false, error: '加载失败: $e');
    }
  }

  /// 阅读返回时保留已加载页和滚动布局，在后台更新当前可见的书架范围。
  /// 失败保留原列表；筛选、翻页或账户变化后丢弃过时响应。
  Future<void> refreshVisible() async {
    if (state.comics.isEmpty || state.isLoading) return;
    final p = state.params;
    final version = ++_requestVersion;
    final visibleLimit = p.page * p.limit;
    try {
      final data = await _ref.read(comicApiProvider).listComics(
            page: 1,
            limit: visibleLimit,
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
      if (!mounted || version != _requestVersion) return;
      final list = (data['comics'] as List<dynamic>?)
              ?.map((e) => Comic.fromJson(e))
              .toList() ??
          [];
      final total = (data['total'] as num?)?.toInt() ?? list.length;
      final pages = (list.length / p.limit).ceil().clamp(1, p.page);
      final nextCursor = parseNextCursor(data);
      state = state.copyWith(
        comics: list,
        totalCount: total,
        hasMore: resolveHasMore(
          data: data,
          loadedCount: list.length,
          total: total,
          nextCursor: nextCursor,
          usedCursor: false,
          batchLength: list.length,
          fallbackPageSize: p.limit,
        ),
        nextCursor: nextCursor,
        clearNextCursor: nextCursor == null,
        params: p.copyWith(page: pages),
      );
    } catch (error) {
      if (!mounted || version != _requestVersion) return;
      if (error is DioException &&
          (error.response?.statusCode == 401 ||
              error.response?.statusCode == 403)) {
        _ref.invalidate(accessibleLibrariesProvider);
        _ref.invalidate(libraryDirectoriesProvider);
        state = ComicListState(
            params: p.copyWith(page: 1),
            hasLoaded: true,
            hasMore: false,
            error: '书库访问权限已变更，请刷新后重试');
      }
      // 暂时的网络错误保留可继续浏览的缓存，用户可下拉重试。
    }
  }

  /// 加载更多（优先使用游标分页，400 失效游标自动降级页码分页）
  Future<void> loadMore() async {
    if (state.isLoading || !state.hasMore) return;
    final p = state.params;
    final version = ++_requestVersion;
    final nextPage = p.page + 1;
    final initialCursor = state.nextCursor;
    var usedCursor = initialCursor != null && initialCursor.isNotEmpty;
    state = state.copyWith(isLoading: true);
    try {
      final api = _ref.read(comicApiProvider);
      Future<Map<String, dynamic>> fetchPage({String? cursor}) =>
          api.listComics(
            page: nextPage,
            limit: p.limit,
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
            cursor: cursor,
          );

      Map<String, dynamic> data;
      try {
        data = await fetchPage(cursor: usedCursor ? initialCursor : null);
      } on DioException catch (e) {
        if (usedCursor && e.response?.statusCode == 400) {
          usedCursor = false;
          data = await fetchPage(cursor: null);
        } else {
          rethrow;
        }
      }
      if (!mounted || version != _requestVersion) return;
      final rawList = (data['comics'] as List<dynamic>?)
              ?.map((e) => Comic.fromJson(e))
              .toList() ??
          [];
      final seenIds = state.comics.map((c) => c.id).toSet();
      final deduped = <Comic>[];
      for (final item in rawList) {
        if (seenIds.add(item.id)) {
          deduped.add(item);
        }
      }
      final merged = [...state.comics, ...deduped];
      final total = (data['total'] as num?)?.toInt() ?? state.totalCount;
      final nextCursor = parseNextCursor(data);
      state = state.copyWith(
        comics: merged,
        isLoading: false,
        totalCount: total,
        hasMore: resolveHasMore(
          data: data,
          loadedCount: merged.length,
          total: total,
          nextCursor: nextCursor,
          usedCursor: usedCursor,
          batchLength: rawList.length,
          fallbackPageSize: p.limit,
        ),
        nextCursor: nextCursor,
        clearNextCursor: nextCursor == null,
        params: p.copyWith(page: nextPage),
      );
    } catch (e) {
      if (!mounted || version != _requestVersion) return;
      state = state.copyWith(isLoading: false, error: '加载更多失败: $e');
    }
  }

  /// 切换收藏
  Future<void> toggleFavorite(String comicId) async {
    try {
      final api = _ref.read(comicApiProvider);
      final data = await api.toggleFavorite(comicId);
      final isFav = data['isFavorite'] ?? false;
      state = state.copyWith(
        comics: state.comics.map((c) {
          if (c.id == comicId) return c.copyWith(isFavorite: isFav);
          return c;
        }).toList(),
      );
    } catch (_) {}
  }

  /// 更新搜索/筛选参数
  Future<void> updateParams(ComicListParams params) async {
    await loadComics(params: params);
  }
}

final comicListScopeProvider = Provider<String>(
  (ref) => ref.watch(
    authProvider.select((s) => '${s.serverUrl}:${s.user?.id}:${s.user?.role}'),
  ),
);

final comicListProvider =
    StateNotifierProvider<ComicListNotifier, ComicListState>((ref) {
  // Lists belong to one server/account/role and must not survive an identity change.
  ref.watch(comicListScopeProvider);
  return ComicListNotifier(ref);
});

/// 单本漫画详情 Provider
final comicDetailProvider = FutureProvider.family<Comic?, String>((
  ref,
  comicId,
) async {
  final api = ref.read(comicApiProvider);
  try {
    final data = await api.getComic(comicId);
    return Comic.fromJson(data);
  } catch (_) {
    return null;
  }
});

/// 标签列表 Provider
final tagsProvider = FutureProvider<List<Tag>>((ref) async {
  final api = ref.read(comicApiProvider);
  final data = await api.getTags();
  return data.map((e) => Tag.fromJson(e)).toList();
});

/// 分类列表 Provider
final categoriesProvider = FutureProvider<List<Category>>((ref) async {
  final api = ref.read(comicApiProvider);
  final data = await api.getCategories();
  return data.map((e) => Category.fromJson(e)).toList();
});

/// 当前用户可访问书库 Provider（随服务器/账号/角色切换自动隔离失效）
final accessibleLibrariesProvider =
    FutureProvider<List<AccessibleLibrary>>((ref) async {
  final scope = ref.watch(comicListScopeProvider);
  ref.watch(readingProgressRevisionProvider);
  // 启动阶段尚未完成认证前跳过提前请求，避免 /libraries/accessible 在冷启动时重复发两次。
  if (scope.startsWith(':') || scope.endsWith(':null:null')) {
    return const [];
  }
  final api = ref.read(comicApiProvider);
  final list = await api.getAccessibleLibraries();
  return list
      .whereType<Map>()
      .map(
        (item) => AccessibleLibrary.fromJson(Map<String, dynamic>.from(item)),
      )
      .toList();
});

/// 书库目录分类查询参数键（值语义相等以支持 Riverpod family 稳定缓存）
class LibraryDirectoryQueryKey {
  final String libraryId;
  final String parent;
  final int page;

  const LibraryDirectoryQueryKey({
    required this.libraryId,
    this.parent = '',
    this.page = 1,
  });

  @override
  bool operator ==(Object other) =>
      identical(this, other) ||
      other is LibraryDirectoryQueryKey &&
          libraryId == other.libraryId &&
          parent == other.parent &&
          page == other.page;

  @override
  int get hashCode => Object.hash(libraryId, parent, page);
}

/// 书库目录分类节点 Provider（阅读返回保留节点缓存，账号或权限变更自动失效）
final libraryDirectoriesProvider = FutureProvider.family<
    LibraryDirectoryListResponse, LibraryDirectoryQueryKey>((ref, key) async {
  ref.watch(comicListScopeProvider);
  if (key.libraryId.isEmpty) {
    return const LibraryDirectoryListResponse(libraryId: '');
  }
  final api = ref.read(comicApiProvider);
  final data = await api.getLibraryDirectories(
    key.libraryId,
    parent: key.parent,
    page: key.page,
  );
  return LibraryDirectoryListResponse.fromJson(data);
});

/// 阅读统计 Provider
final statsProvider = FutureProvider<ReadingStats>((ref) async {
  final api = ref.read(comicApiProvider);
  final data = await api.getStats();
  return ReadingStats.fromJson(data);
});

/// 阅读目标进度 Provider（账号或服务器切换时自动刷新）
final readingGoalsProvider =
    FutureProvider<List<ReadingGoalProgress>>((ref) async {
  ref.watch(comicListScopeProvider);
  final api = ref.read(comicApiProvider);
  return api.getGoalProgress();
});

/// 分组列表 Provider
final groupsProvider = FutureProvider<List<ComicGroup>>((ref) async {
  final api = ref.read(comicApiProvider);
  final data = await api.getGroups();
  return data.map((e) => ComicGroup.fromJson(e)).toList();
});

/// 已分组漫画 ID 映射 Provider（漫画ID -> 所属分组ID列表）
final groupedComicMapProvider = FutureProvider<Map<String, List<int>>>((
  ref,
) async {
  final api = ref.read(comicApiProvider);
  return await api.getGroupedComicMap();
});

/// 按内容类型过滤的分组列表 Provider
final groupsByTypeProvider = FutureProvider.family<List<ComicGroup>, String?>((
  ref,
  contentType,
) async {
  final api = ref.read(comicApiProvider);
  final data = await api.getGroups(contentType: contentType);
  return data.map((e) => ComicGroup.fromJson(e)).toList();
});

/// 视图模式枚举
enum ViewMode { grid, list }

/// 全局视图模式 Provider（网格 / 列表切换）
final viewModeProvider = StateProvider<ViewMode>((ref) => ViewMode.grid);
