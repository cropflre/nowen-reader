import 'package:dio/dio.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import 'api_client.dart';
import '../models/comic.dart';

class ComicSeriesChapter {
  final String comicId;
  final Set<String> _editionIds;

  const ComicSeriesChapter({
    required this.comicId,
    Set<String> editionIds = const {},
  }) : _editionIds = editionIds;

  bool matchesComic(String id) => comicId == id || _editionIds.contains(id);
}

/// AI 生成的章节前情提要
class ChapterRecap {
  final String summary;
  final String keyCharacters;
  final String lastCliffhanger;

  const ChapterRecap({
    required this.summary,
    this.keyCharacters = '',
    this.lastCliffhanger = '',
  });

  bool get isEmpty =>
      summary.isEmpty && keyCharacters.isEmpty && lastCliffhanger.isEmpty;

  factory ChapterRecap.fromJson(Map<String, dynamic> json) {
    return ChapterRecap(
      summary: (json['summary']?.toString() ?? '').trim(),
      keyCharacters: (json['keyCharacters']?.toString() ?? '').trim(),
      lastCliffhanger: (json['lastCliffhanger']?.toString() ?? '').trim(),
    );
  }
}

/// 漫画 API
class ComicApi {
  final Dio _dio;
  ComicApi(this._dio);

  /// 获取漫画列表
  Future<Map<String, dynamic>> listComics({
    int page = 1,
    int limit = 20,
    String sort = 'addedAt',
    String order = 'desc',
    String? search,
    String? tag,
    String? category,
    String? type,
    String? readingStatus,
    bool? favoritesOnly,
    bool seriesView = false,
    String? libraryId,
    String? directoryPath,
    String? cursor,
  }) async {
    final params = <String, dynamic>{
      'pageSize': limit,
      'sortBy': sort,
      'sortOrder': order,
    };
    if (cursor != null && cursor.isNotEmpty) {
      params['cursor'] = cursor;
    } else {
      params['page'] = page;
    }
    if (search != null && search.isNotEmpty) params['search'] = search;
    if (tag != null && tag.isNotEmpty) params['tags'] = tag;
    if (category != null && category.isNotEmpty) params['category'] = category;
    if (type != null && type.isNotEmpty) params['contentType'] = type;
    if (readingStatus != null && readingStatus.isNotEmpty) {
      params['readingStatus'] = readingStatus;
    }
    if (favoritesOnly == true) params['favorites'] = 'true';
    if (seriesView) params['seriesView'] = 'true';
    if (libraryId != null && libraryId.isNotEmpty) {
      params['libraryIds'] = libraryId;
      if (directoryPath != null && directoryPath.isNotEmpty) {
        params['directoryPath'] = directoryPath;
      }
    }

    final res = await _dio.get('/comics', queryParameters: params);
    return res.data;
  }

  /// 获取单本漫画详情
  Future<Map<String, dynamic>> getComic(String id) async {
    final res = await _dio.get('/comics/$id');
    return res.data;
  }

  /// 原地重新解析单本磁盘文件（同步最新页数/章节与文件大小）
  Future<ComicFileRefreshResult> refreshComicFile(String comicId) async {
    final res = await _dio.post(
      '/comics/$comicId/refresh-file',
      options: Options(receiveTimeout: const Duration(minutes: 2)),
    );
    final data = res.data is Map
        ? Map<String, dynamic>.from(res.data as Map)
        : <String, dynamic>{};
    return ComicFileRefreshResult.fromJson(data);
  }

  /// 获取漫画页面列表
  Future<Map<String, dynamic>> getPages(String comicId) async {
    final res = await _dio.get('/comics/$comicId/pages');
    return res.data;
  }

  Future<void> warmupPages(String comicId, String sessionId,
      {required int startPage, required int count}) async {
    await _dio.post('/comics/$comicId/warmup', data: {
      'sessionId': sessionId,
      'startPage': startPage,
      'count': count,
    });
  }

  Future<void> endWarmup(String comicId, String sessionId) async {
    await _dio.post('/comics/$comicId/warmup-done', data: {
      'sessionId': sessionId,
    });
  }

  /// 获取小说章节内容
  Future<Map<String, dynamic>> getChapterContent(String comicId, int chapterIndex) async {
    final res = await _dio.get('/comics/$comicId/chapter/$chapterIndex');
    return res.data;
  }

  /// 全书关键词搜索（服务端单接口检索）
  Future<Map<String, dynamic>> searchNovel(
    String comicId,
    String query, {
    int limit = 100,
    CancelToken? cancelToken,
  }) async {
    final res = await _dio.get(
      '/comics/$comicId/search',
      queryParameters: {
        'q': query,
        'limit': limit,
      },
      cancelToken: cancelToken,
    );
    return Map<String, dynamic>.from(res.data as Map);
  }

  /// 切换收藏
  Future<Map<String, dynamic>> toggleFavorite(String comicId) async {
    final res = await _dio.put('/comics/$comicId/favorite');
    return res.data;
  }

  /// 更新评分
  Future<void> updateRating(String comicId, int? rating) async {
    await _dio.put('/comics/$comicId/rating', data: {'rating': rating});
  }

  /// 保存阅读进度
  Future<void> updateProgress(String comicId, int page,
      {double? positionRatio}) async {
    await _dio.put('/comics/$comicId/progress', data: {
      'page': page,
      if (positionRatio != null)
        'positionRatio': positionRatio.clamp(0.0, 1.0),
    });
  }

  /// 设置阅读状态
  Future<void> setReadingStatus(String comicId, String status) async {
    await _dio.put('/comics/$comicId/reading-status',
        data: {'status': status});
  }

  /// 获取标签列表
  Future<List<dynamic>> getTags() async {
    final res = await _dio.get('/tags');
    return res.data['tags'] ?? [];
  }

  /// 获取分类列表
  Future<List<dynamic>> getCategories() async {
    final res = await _dio.get('/categories');
    return res.data['categories'] ?? [];
  }

  /// 获取当前用户可访问的书库列表（旧版服务端无此接口时回退为空列表）
  Future<List<dynamic>> getAccessibleLibraries() async {
    try {
      final res = await _dio.get('/libraries/accessible');
      final data = res.data;
      if (data is Map && data['libraries'] is List) {
        return data['libraries'] as List<dynamic>;
      }
      return const [];
    } on DioException catch (e) {
      if (e.response?.statusCode == 404) {
        return const [];
      }
      rethrow;
    }
  }

  /// 获取书库物理目录派生的目录分类节点（仅展开至 d-1 层，独立于人工 Category）
  Future<Map<String, dynamic>> getLibraryDirectories(
    String libraryId, {
    String parent = '',
    int page = 1,
    int pageSize = 100,
  }) async {
    final params = <String, dynamic>{
      'page': page,
      'pageSize': pageSize,
    };
    if (parent.isNotEmpty) {
      params['parent'] = parent;
    }
    try {
      final res = await _dio.get(
        '/libraries/${Uri.encodeComponent(libraryId)}/directories',
        queryParameters: params,
      );
      if (res.data is Map<String, dynamic>) {
        return res.data as Map<String, dynamic>;
      }
      if (res.data is Map) {
        return Map<String, dynamic>.from(res.data as Map);
      }
      return {
        'libraryId': libraryId,
        'directories': const [],
        'breadcrumbs': const [],
      };
    } on DioException catch (e) {
      if (e.response?.statusCode == 404) {
        return {
          'libraryId': libraryId,
          'directories': const [],
          'breadcrumbs': const [],
        };
      }
      rethrow;
    }
  }

  /// 获取阅读统计
  Future<Map<String, dynamic>> getStats() async {
    final res = await _dio.get('/stats');
    return res.data;
  }

  /// 获取增强统计
  Future<Map<String, dynamic>> getEnhancedStats() async {
    final res = await _dio.get('/stats/enhanced');
    return res.data;
  }

  /// 开始阅读会话
  Future<int?> startSession(String comicId, int startPage) async {
    try {
      final res = await _dio.post('/stats/session', data: {
        'comicId': comicId,
        'startPage': startPage,
      });
      return res.data['sessionId'];
    } catch (_) {
      return null;
    }
  }

  /// 结束阅读会话
  Future<void> endSession(int sessionId, int endPage, int duration) async {
    try {
      await _dio.put('/stats/session', data: {
        'sessionId': sessionId,
        'endPage': endPage,
        'duration': duration,
      });
    } catch (_) {
      // 静默失败
    }
  }

  /// 统一记录阅读进度与活跃时长
  Future<void> recordReadingActivity({
    required String comicId,
    required String clientSessionId,
    required int page,
    required int totalPages,
    double? positionRatio,
    required int activeSeconds,
    required int sequence,
    bool finalize = false,
    bool trackProgress = true,
  }) async {
    await _dio.post('/reading/$comicId/activity', data: {
      'clientSessionId': clientSessionId,
      'page': page,
      'totalPages': totalPages,
      if (positionRatio != null)
        'positionRatio': positionRatio.clamp(0.0, 1.0),
      'activeSeconds': activeSeconds,
      'sequence': sequence,
      'finalize': finalize,
      'trackProgress': trackProgress,
    });
  }

  /// 获取分组列表（支持按内容类型过滤）
  Future<List<dynamic>> getGroups({String? contentType}) async {
    final params = <String, dynamic>{};
    if (contentType != null && contentType.isNotEmpty) {
      params['contentType'] = contentType;
    }
    final res = await _dio.get('/groups', queryParameters: params);
    return res.data['groups'] ?? [];
  }

  /// 获取目录作品详情
  Future<Map<String, dynamic>> getSeriesDetail(String seriesId) async {
    final res = await _dio.get('/series/${Uri.encodeComponent(seriesId)}');
    return Map<String, dynamic>.from(res.data as Map);
  }

  /// Resolve series membership using endpoints also available on server 1.2.4.
  /// A matching directory only identifies candidates; the series must list the comic.
  Future<List<ComicSeriesChapter>> getComicSeriesReadingOrder({
    required String comicId,
    required String libraryId,
    required String relativePath,
  }) async {
    final path = _normalizeSeriesPath(relativePath);
    if (libraryId.isEmpty || !path.contains('/')) return const [];

    final response = await _dio.get<Map<String, dynamic>>(
      '/series',
      queryParameters: {'libraryIds': libraryId},
    );
    final candidates = <({String id, String root})>[];
    for (final series in _seriesMaps(response.data?['series'])) {
      final id = series['id']?.toString() ?? '';
      final root = _normalizeSeriesPath(
        series['rootRelativePath']?.toString() ?? '',
      );
      if (id.isNotEmpty &&
          series['libraryId'] == libraryId &&
          root.isNotEmpty &&
          path.startsWith('$root/')) {
        candidates.add((id: id, root: root));
      }
    }
    candidates.sort((a, b) => b.root.length.compareTo(a.root.length));

    for (final candidate in candidates) {
      final Map<String, dynamic> detail;
      try {
        detail = await getSeriesDetail(candidate.id);
      } on DioException catch (error) {
        if (error.response?.statusCode == 404) continue;
        rethrow;
      }
      final ordered = _seriesReadingOrder(detail);
      if (ordered.any((chapter) => chapter.matchesComic(comicId))) {
        return ordered;
      }
    }
    return const [];
  }

  static List<ComicSeriesChapter> _seriesReadingOrder(
    Map<String, dynamic> detail,
  ) {
    final items = [
      ..._seriesMaps(detail['unsectioned']),
      for (final section in _seriesMaps(detail['sections']))
        ..._seriesMaps(section['items']),
    ];
    final chapters = <({int sortIndex, ComicSeriesChapter chapter})>[];
    for (final item in items) {
      final comic = item['comic'];
      if (comic is! Map) continue;
      final id = comic['id']?.toString() ?? '';
      if (id.isEmpty) continue;
      final editionIds = _seriesMaps(item['editions'])
          .map((edition) => edition['comicId']?.toString() ?? '')
          .where((editionId) => editionId.isNotEmpty)
          .toSet();
      chapters.add((
        sortIndex: (item['sortIndex'] as num?)?.toInt() ?? 0,
        chapter: ComicSeriesChapter(
          comicId: id,
          editionIds: editionIds,
        ),
      ));
    }
    chapters.sort((a, b) {
      final order = a.sortIndex.compareTo(b.sortIndex);
      return order != 0 ? order : a.chapter.comicId.compareTo(b.chapter.comicId);
    });
    return List.unmodifiable(chapters.map((item) => item.chapter));
  }

  static Iterable<Map> _seriesMaps(Object? value) =>
      value is List ? value.whereType<Map>() : const [];

  static String _normalizeSeriesPath(String path) {
    final parts = <String>[];
    for (final part in path.trim().replaceAll('\\', '/').split('/')) {
      if (part.isEmpty || part == '.') continue;
      if (part == '..') {
        if (parts.isEmpty) return '';
        parts.removeLast();
      } else {
        parts.add(part);
      }
    }
    return parts.join('/');
  }

  /// 删除单本作品（仅全局管理员，支持删除源文件及关联多格式版本）
  Future<Map<String, dynamic>> deleteComic(
    String comicId, {
    bool deleteFiles = false,
    bool deleteEditions = false,
  }) async {
    final res = await _dio.delete(
      '/comics/${Uri.encodeComponent(comicId)}',
      queryParameters: {
        if (deleteFiles) 'deleteFiles': 'true',
        if (deleteEditions) 'deleteEditions': 'true',
      },
    );
    if (res.data is Map) return Map<String, dynamic>.from(res.data as Map);
    return const {'success': true};
  }

  /// 批量删除作品/章节/目录系列（仅全局管理员）
  Future<Map<String, dynamic>> batchDeleteComics(
    List<String> comicIds, {
    bool deleteFiles = false,
    bool deleteEditions = true,
  }) async {
    final res = await _dio.post(
      '/comics/batch',
      data: {
        'action': 'delete',
        'comicIds': comicIds,
        'deleteFiles': deleteFiles,
        'deleteEditions': deleteEditions,
      },
    );
    if (res.data is Map) return Map<String, dynamic>.from(res.data as Map);
    return const {'success': true};
  }

  /// 删除目录系列（仅全局管理员）
  Future<Map<String, dynamic>> deleteSeries(
    String seriesId, {
    bool deleteContent = true,
    bool deleteFiles = false,
    bool deleteEditions = true,
  }) async {
    final res = await _dio.delete(
      '/series/${Uri.encodeComponent(seriesId)}',
      queryParameters: {
        'deleteContent': deleteContent ? 'true' : 'false',
        if (deleteFiles) 'deleteFiles': 'true',
        'deleteEditions': deleteEditions ? 'true' : 'false',
      },
    );
    if (res.data is Map) return Map<String, dynamic>.from(res.data as Map);
    return const {'success': true};
  }

  /// 获取分组详情
  Future<Map<String, dynamic>> getGroupDetail(int groupId, {String? contentType}) async {
    final params = <String, dynamic>{};
    if (contentType != null && contentType.isNotEmpty) {
      params['contentType'] = contentType;
    }
    final res = await _dio.get('/groups/$groupId', queryParameters: params);
    return res.data;
  }

  /// 创建分组
  Future<Map<String, dynamic>> createGroup(String name, {List<String>? comicIds}) async {
    final res = await _dio.post('/groups', data: {
      'name': name,
      'comicIds': comicIds ?? [],
    });
    return res.data;
  }

  /// 删除分组
  Future<void> deleteGroup(int groupId) async {
    await _dio.delete('/groups/$groupId');
  }

  /// 更新分组名称
  Future<void> updateGroup(int groupId, String name, {String? coverUrl}) async {
    await _dio.put('/groups/$groupId', data: {
      'name': name,
      'coverUrl': coverUrl ?? '',
    });
  }

  /// 添加漫画到分组
  Future<void> addComicsToGroup(int groupId, List<String> comicIds) async {
    await _dio.post('/groups/$groupId/comics', data: {
      'comicIds': comicIds,
    });
  }

  /// 从分组移除漫画
  Future<void> removeComicFromGroup(int groupId, String comicId) async {
    await _dio.delete('/groups/$groupId/comics/$comicId');
  }

  /// 重新排序分组内漫画
  Future<void> reorderGroupComics(int groupId, List<String> comicIds) async {
    await _dio.put('/groups/$groupId/reorder', data: {
      'comicIds': comicIds,
    });
  }

  /// 获取已分组漫画的 ID 映射（漫画ID -> 所属分组ID列表）
  Future<Map<String, List<int>>> getGroupedComicMap() async {
    final res = await _dio.get('/groups/comic-map');
    final map = res.data['map'] as Map<String, dynamic>? ?? {};
    return map.map((key, value) => MapEntry(
      key,
      (value as List<dynamic>).map((e) => e as int).toList(),
    ));
  }

  /// 自动检测可合并的系列
  Future<List<dynamic>> autoDetectGroups({String? contentType}) async {
    final res = await _dio.post('/groups/auto-detect', data: {
      'contentType': contentType ?? '',
    });
    return res.data['suggestions'] ?? [];
  }

  /// 批量创建分组
  Future<Map<String, dynamic>> batchCreateGroups(List<Map<String, dynamic>> groups, {bool autoInherit = false}) async {
    final res = await _dio.post('/groups/batch-create', data: {
      'groups': groups,
      'autoInherit': autoInherit,
    });
    return res.data;
  }

  /// 批量删除分组
  Future<Map<String, dynamic>> batchDeleteGroups(List<int> groupIds) async {
    final res = await _dio.post('/groups/batch-delete', data: {
      'groupIds': groupIds,
    });
    return res.data;
  }

  /// 合并分组
  Future<Map<String, dynamic>> mergeGroups(List<int> groupIds, String newName) async {
    final res = await _dio.post('/groups/merge', data: {
      'groupIds': groupIds,
      'newName': newName,
    });
    return res.data;
  }

  /// 获取站点设置
  Future<Map<String, dynamic>> getSiteSettings() async {
    final res = await _dio.get('/site-settings');
    return res.data;
  }

  /// 获取推荐（原始 Map，保持向后兼容）
  Future<Map<String, dynamic>> getRecommendations({
    int limit = 12,
    bool excludeRead = false,
    String? contentType,
    bool shuffle = false,
  }) async {
    final params = <String, dynamic>{
      'limit': limit,
      'excludeRead': excludeRead ? 'true' : 'false',
    };
    if (contentType != null && contentType.isNotEmpty) {
      params['contentType'] = contentType;
    }
    if (shuffle) {
      params['shuffle'] = 'true';
    }
    final res = await _dio.get('/recommendations', queryParameters: params);
    return res.data is Map
        ? Map<String, dynamic>.from(res.data as Map)
        : <String, dynamic>{};
  }

  /// 获取个性化推荐作品列表
  Future<List<RecommendedComic>> listRecommendations({
    int limit = 12,
    bool excludeRead = false,
    String? contentType,
    bool shuffle = false,
  }) async {
    final data = await getRecommendations(
      limit: limit,
      excludeRead: excludeRead,
      contentType: contentType,
      shuffle: shuffle,
    );
    final raw = data['recommendations'];
    if (raw is! List) return const [];
    return raw
        .whereType<Map>()
        .map((e) => RecommendedComic.fromJson(Map<String, dynamic>.from(e)))
        .where((e) => e.id.isNotEmpty)
        .toList();
  }

  /// 获取相似作品推荐
  Future<List<RecommendedComic>> getSimilarComics(
    String comicId, {
    int limit = 10,
  }) async {
    final res = await _dio.get(
      '/recommendations/similar/$comicId',
      queryParameters: {'limit': limit},
    );
    final data = res.data;
    final raw = data is Map ? data['similar'] : null;
    if (raw is! List) return const [];
    return raw
        .whereType<Map>()
        .map((e) => RecommendedComic.fromJson(Map<String, dynamic>.from(e)))
        .where((e) => e.id.isNotEmpty)
        .toList();
  }

  /// 获取所有阅读目标进度
  Future<List<ReadingGoalProgress>> getGoalProgress() async {
    try {
      final res = await _dio.get('/goals');
      final data = res.data;
      final List<dynamic>? rawList = data is List
          ? data
          : (data is Map && data['goals'] is List
              ? data['goals'] as List
              : null);
      if (rawList == null) return const [];
      return rawList
          .whereType<Map>()
          .map((e) => ReadingGoalProgress.fromJson(Map<String, dynamic>.from(e)))
          .toList();
    } on DioException catch (e) {
      if (e.response?.statusCode == 404) return const [];
      rethrow;
    }
  }

  /// 创建或更新阅读目标
  Future<ReadingGoal> setReadingGoal({
    required String goalType,
    required int targetMins,
    int targetBooks = 0,
  }) async {
    final res = await _dio.post('/goals', data: {
      'goalType': goalType,
      'targetMins': targetMins,
      'targetBooks': targetBooks,
    });
    final data = res.data is Map
        ? Map<String, dynamic>.from(res.data as Map)
        : <String, dynamic>{};
    return ReadingGoal.fromJson(data);
  }

  /// 删除阅读目标
  Future<void> deleteReadingGoal(String goalType) async {
    await _dio.delete('/goals/$goalType');
  }

  /// 触发扫描文库（管理员）
  Future<void> triggerSync() async {
    await _dio.post('/sync');
  }

  // ============================================================
  // 文件上传
  // ============================================================

  /// 上传文件到服务器
  /// [filePath] 本地文件路径
  /// [fileName] 文件名
  /// [category] 可选分类: 'comic' 或 'novel'
  Future<Map<String, dynamic>> uploadFile({
    required String filePath,
    required String fileName,
    String? category,
    void Function(int, int)? onProgress,
  }) async {
    final formData = FormData.fromMap({
      'file': await MultipartFile.fromFile(filePath, filename: fileName),
      if (category != null) 'category': category,
    });
    final res = await _dio.post(
      '/upload',
      data: formData,
      options: Options(headers: {'Content-Type': 'multipart/form-data'}),
      onSendProgress: onProgress,
    );
    return res.data;
  }

  // ============================================================
  // AI 功能
  // ============================================================

  /// 获取服务端 AI 配置状态
  Future<Map<String, dynamic>> getAIStatus() async {
    final res = await _dio.get('/ai/status');
    return res.data is Map
        ? Map<String, dynamic>.from(res.data as Map)
        : <String, dynamic>{};
  }

  /// 检查服务端是否已配置 AI（兼容云端 AI 与本地 AI，接口异常时回退为 false）
  Future<bool> isAIConfigured() async {
    try {
      final data = await getAIStatus();
      final cloud = data['cloudAI'];
      final local = data['localAI'];
      final cloudConfigured = cloud is Map && cloud['configured'] == true;
      final localConfigured = local is Map && local['configured'] == true;
      return cloudConfigured || localConfigured;
    } catch (_) {
      return false;
    }
  }

  /// AI 生成当前章节的前情提要
  Future<ChapterRecap?> getChapterRecap(
    String comicId, {
    required int chapterIndex,
    String targetLang = 'zh-CN',
    CancelToken? cancelToken,
  }) async {
    final res = await _dio.post(
      '/comics/$comicId/ai-chapter-recap',
      data: {
        'chapterIndex': chapterIndex,
        'targetLang': targetLang,
      },
      options: Options(receiveTimeout: const Duration(minutes: 3)),
      cancelToken: cancelToken,
    );
    final data = res.data;
    if (data is Map && data['recap'] is Map) {
      final recap =
          ChapterRecap.fromJson(Map<String, dynamic>.from(data['recap'] as Map));
      return recap.isEmpty ? null : recap;
    }
    return null;
  }

  /// AI 推断标题（单本）
  Future<Map<String, dynamic>> aiInferTitle(String comicId) async {
    final res = await _dio.post('/comics/$comicId/ai-infer-title');
    return res.data;
  }

  /// AI 漫画页面翻译（Vision LLM）
  Future<PageTranslation?> translateComicPage(
    String comicId, {
    required int pageIndex,
    String sourceLang = '',
    String targetLang = 'zh',
    CancelToken? cancelToken,
  }) async {
    final res = await _dio.post(
      '/comics/$comicId/ai-translate-page',
      data: {
        'pageIndex': pageIndex,
        'sourceLang': sourceLang,
        'targetLang': targetLang,
      },
      options: Options(receiveTimeout: const Duration(minutes: 3)),
      cancelToken: cancelToken,
    );
    final data = res.data;
    if (data is Map && data['translation'] is Map) {
      return PageTranslation.fromJson(
        Map<String, dynamic>.from(data['translation'] as Map),
        cached: data['cached'] == true,
      );
    }
    return null;
  }

  /// AI 阅读目标推荐
  Future<AIGoalRecommendation?> recommendReadingGoal({
    String targetLang = 'zh',
    CancelToken? cancelToken,
  }) async {
    final res = await _dio.post(
      '/ai/recommend-goal',
      data: {'targetLang': targetLang},
      options: Options(receiveTimeout: const Duration(minutes: 2)),
      cancelToken: cancelToken,
    );
    final data = res.data;
    if (data is Map && data['recommendation'] is Map) {
      return AIGoalRecommendation.fromJson(
        Map<String, dynamic>.from(data['recommendation'] as Map),
      );
    }
    return null;
  }

  // ============================================================
  // 扫描规则管理
  // ============================================================

  /// 获取扫描规则配置
  Future<Map<String, dynamic>> getScanRules() async {
    final res = await _dio.get('/scan-rules');
    return res.data;
  }

  /// 更新扫描规则配置
  Future<Map<String, dynamic>> updateScanRules(Map<String, dynamic> rules) async {
    final res = await _dio.put('/scan-rules', data: rules);
    return res.data;
  }

  /// 执行扫描规则（预览或正式）
  Future<Map<String, dynamic>> applyScanRules({bool dryRun = false, String? scope}) async {
    final url = dryRun ? '/scan-rules/preview' : '/scan-rules/apply';
    final data = <String, dynamic>{};
    if (scope != null) data['scope'] = scope;
    final res = await _dio.post(url, data: data);
    return res.data;
  }

  /// 获取扫描规则执行进度
  Future<Map<String, dynamic>> getScanRulesProgress() async {
    final res = await _dio.get('/scan-rules/progress');
    return res.data;
  }

  /// 获取扫描规则操作日志
  Future<Map<String, dynamic>> getScanRulesLogs({String? batchId, int limit = 100}) async {
    final params = <String, dynamic>{'limit': limit};
    if (batchId != null) params['batchId'] = batchId;
    final res = await _dio.get('/scan-rules/logs', queryParameters: params);
    return res.data;
  }

  /// 还原标题
  Future<Map<String, dynamic>> restoreTitles({bool dryRun = true, bool onlyDuplicates = true}) async {
    final res = await _dio.post('/scan-rules/restore-titles', data: {
      'dryRun': dryRun,
      'onlyDuplicates': onlyDuplicates,
    });
    return res.data;
  }

  // ============================================================
  // 文件夹层级统计
  // ============================================================

  /// 获取文件夹树形统计
  Future<Map<String, dynamic>> getFolderTreeStats() async {
    final res = await _dio.get('/stats/folder-tree');
    return res.data;
  }

  // ============================================================
  // 站点设置
  // ============================================================

  /// 更新站点设置
  Future<Map<String, dynamic>> updateSiteSettings(Map<String, dynamic> settings) async {
    final res = await _dio.put('/site-settings', data: settings);
    return res.data;
  }

  // ============================================================
  // 书签与阅读器云端偏好同步
  // ============================================================

  /// 获取书签列表
  Future<List<Map<String, dynamic>>> getBookmarks(String comicId) async {
    final res = await _dio.get('/comics/$comicId/bookmarks');
    final list = (res.data?['bookmarks'] as List?) ?? const [];
    return list
        .whereType<Map>()
        .map((e) => Map<String, dynamic>.from(e))
        .toList();
  }

  /// 创建或更新书签
  Future<Map<String, dynamic>?> upsertBookmark(
    String comicId,
    Map<String, dynamic> payload,
  ) async {
    final res = await _dio.post('/comics/$comicId/bookmarks', data: payload);
    final raw = res.data?['bookmark'];
    return raw is Map ? Map<String, dynamic>.from(raw) : null;
  }

  /// 更新书签名称与备注
  Future<Map<String, dynamic>?> updateBookmark(
    String comicId,
    String bookmarkId, {
    required String name,
    required String note,
  }) async {
    final encoded = Uri.encodeComponent(bookmarkId);
    final res = await _dio.put(
      '/comics/$comicId/bookmarks/$encoded',
      data: {'name': name, 'note': note},
    );
    final raw = res.data?['bookmark'];
    return raw is Map ? Map<String, dynamic>.from(raw) : null;
  }

  /// 删除书签
  Future<void> deleteBookmark(String comicId, String bookmarkId) async {
    final encoded = Uri.encodeComponent(bookmarkId);
    await _dio.delete('/comics/$comicId/bookmarks/$encoded');
  }

  /// 批量导入书签（旧版迁移）
  Future<List<Map<String, dynamic>>> importBookmarks(
    String comicId,
    List<Map<String, dynamic>> bookmarks,
  ) async {
    final res = await _dio.post(
      '/comics/$comicId/bookmarks/import',
      data: {'bookmarks': bookmarks},
    );
    final list = (res.data?['bookmarks'] as List?) ?? const [];
    return list
        .whereType<Map>()
        .map((e) => Map<String, dynamic>.from(e))
        .toList();
  }

  /// 获取云端阅读偏好设置
  Future<Map<String, dynamic>> getReaderPreferences({
    String? comicId,
    String? seriesId,
  }) async {
    final params = <String, dynamic>{};
    if (comicId != null && comicId.isNotEmpty) params['comicId'] = comicId;
    if (seriesId != null && seriesId.isNotEmpty) params['seriesId'] = seriesId;
    final res =
        await _dio.get('/user/reader-preferences', queryParameters: params);
    return res.data is Map
        ? Map<String, dynamic>.from(res.data as Map)
        : <String, dynamic>{};
  }

  /// 保存指定作用域的云端阅读偏好
  Future<void> saveReaderPreference(
    String scope,
    Map<String, dynamic> prefs,
  ) async {
    await _dio.put('/user/reader-preferences', data: {
      'scope': scope,
      'prefs': prefs,
    });
  }

  /// 删除指定作用域的云端覆盖配置
  Future<void> deleteReaderPreference(String scope) async {
    await _dio.delete(
      '/user/reader-preferences',
      queryParameters: {'scope': scope},
    );
  }
}

final comicApiProvider = Provider<ComicApi>((ref) {
  return ComicApi(ref.watch(dioProvider));
});
