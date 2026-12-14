int _asInt(dynamic value, [int fallback = 0]) {
  if (value is int) return value;
  if (value is num) return value.toInt();
  return int.tryParse(value?.toString() ?? '') ?? fallback;
}

double? _asDouble(dynamic value) {
  if (value is num) return value.toDouble();
  return double.tryParse(value?.toString() ?? '');
}

const String seriesShelfIdPrefix = 'series-';

String _extractFormatFromFilename(String filename) {
  final cleaned = filename.replaceAll('\\', '/').trim();
  if (cleaned.isEmpty) return '';
  if (cleaned.endsWith('/')) return 'FOLDER';
  final dot = cleaned.lastIndexOf('.');
  if (dot < 0 || dot == cleaned.length - 1) return '';
  return cleaned.substring(dot + 1).toUpperCase();
}

/// 单个格式版本对应的书库相对目录与（管理员可见的）物理路径
class ComicFileLocation {
  final String libraryId;
  final String libraryName;
  final String filename;
  final String relativePath;
  final String relativeDir;
  final String baseName;
  final String format;
  final String editionLabel;
  final bool canDownload;
  final bool canManage;
  final String rootPath;
  final String realDirPath;
  final String absolutePath;
  final bool? existsOnDisk;

  const ComicFileLocation({
    this.libraryId = '',
    this.libraryName = '',
    this.filename = '',
    this.relativePath = '',
    this.relativeDir = '',
    this.baseName = '',
    this.format = '',
    this.editionLabel = '',
    this.canDownload = false,
    this.canManage = false,
    this.rootPath = '',
    this.realDirPath = '',
    this.absolutePath = '',
    this.existsOnDisk,
  });

  factory ComicFileLocation.fromJson(Map<String, dynamic> json) {
    return ComicFileLocation(
      libraryId: json['libraryId']?.toString() ?? '',
      libraryName: json['libraryName']?.toString() ?? '',
      filename: json['filename']?.toString() ?? '',
      relativePath: json['relativePath']?.toString() ?? '',
      relativeDir: json['relativeDir']?.toString() ?? '',
      baseName: json['baseName']?.toString() ?? '',
      format: (json['format']?.toString() ?? '').toUpperCase(),
      editionLabel: json['editionLabel']?.toString() ?? '',
      canDownload: json['canDownload'] == true,
      canManage: json['canManage'] == true,
      rootPath: json['rootPath']?.toString() ?? '',
      realDirPath: json['realDirPath']?.toString() ?? '',
      absolutePath: json['absolutePath']?.toString() ?? '',
      existsOnDisk:
          json['existsOnDisk'] is bool ? json['existsOnDisk'] as bool : null,
    );
  }
}

/// 同一本书下的单个格式/版本条目
class ComicEditionInfo {
  final String comicId;
  final String title;
  final String format;
  final String editionLabel;
  final bool isCurrent;
  final bool isFormatPrimary;
  final bool isPreferred;
  final String detectionSource;
  final int fileSize;
  final int pageCount;
  final int lastReadPage;
  final String? lastReadAt;
  final String readingStatus;
  final int totalReadTime;
  final String readerUrl;
  final String downloadUrl;
  final ComicFileLocation? fileLocation;

  const ComicEditionInfo({
    required this.comicId,
    this.title = '',
    this.format = '',
    this.editionLabel = '',
    this.isCurrent = false,
    this.isFormatPrimary = false,
    this.isPreferred = false,
    this.detectionSource = '',
    this.fileSize = 0,
    this.pageCount = 0,
    this.lastReadPage = 0,
    this.lastReadAt,
    this.readingStatus = '',
    this.totalReadTime = 0,
    this.readerUrl = '',
    this.downloadUrl = '',
    this.fileLocation,
  });

  factory ComicEditionInfo.fromJson(Map<String, dynamic> json) {
    final locRaw = json['fileLocation'];
    return ComicEditionInfo(
      comicId: json['comicId']?.toString() ?? '',
      title: json['title']?.toString() ?? '',
      format: (json['format']?.toString() ?? '').toUpperCase(),
      editionLabel: json['editionLabel']?.toString() ?? '',
      isCurrent: json['isCurrent'] == true,
      isFormatPrimary: json['isFormatPrimary'] == true,
      isPreferred: json['isPreferred'] == true,
      detectionSource: json['detectionSource']?.toString() ?? '',
      fileSize: _asInt(json['fileSize']),
      pageCount: _asInt(json['pageCount']),
      lastReadPage: _asInt(json['lastReadPage']),
      lastReadAt: json['lastReadAt']?.toString(),
      readingStatus: json['readingStatus']?.toString() ?? '',
      totalReadTime: _asInt(json['totalReadTime']),
      readerUrl: json['readerUrl']?.toString() ?? '',
      downloadUrl: json['downloadUrl']?.toString() ?? '',
      fileLocation: locRaw is Map
          ? ComicFileLocation.fromJson(Map<String, dynamic>.from(locRaw))
          : null,
    );
  }

  String readerRoute(String comicType) {
    final lowerName = (fileLocation?.filename ?? '').toLowerCase();
    final isPdf = format == 'PDF' || lowerName.endsWith('.pdf');
    if (isPdf) return '/pdf/$comicId?page=$lastReadPage';
    if (comicType == 'novel') return '/novel/$comicId';
    return '/reader/$comicId?page=$lastReadPage';
  }
}

/// 漫画/小说数据模型
class Comic {
  final String id;
  final String filename;
  final String title;
  final String titleSortKey;
  final String author;
  final String publisher;
  final String description;
  final String genre;
  final String language;
  final int? year;
  final int pageCount;
  final int fileSize;
  final String addedAt;
  final String updatedAt;
  final int sortOrder;
  final int lastReadPage;
  final double lastReadPositionRatio;
  final int totalReadTime;
  final String readingStatus; // '' | want | reading | finished | shelved
  final String? lastReadAt;
  final String metadataSource;
  final String? coverImageUrl;
  final double coverAspectRatio;
  final double? rating;
  final bool isFavorite;
  final String comicType; // comic | novel
  final String libraryId;
  final double? externalRating;
  final double externalRatingMax;
  final String externalRatingSource;
  final String externalRatingUpdatedAt;
  final bool canManage;
  final bool canDownload;
  final int comicCount;
  final String relativePath;
  final String format;
  final String editionLabel;
  final String editionGroupId;
  final List<String> formats;
  final int editionCount;
  final String preferredComicId;
  final ComicFileLocation? fileLocation;
  final List<ComicEditionInfo> editions;
  final List<Tag> tags;
  final List<Category> categories;

  /// 用于卡片角标展示的格式文案（多格式时展示如 EPUB +2）
  String get formatBadge {
    if (isSeriesShelfItem) return '';
    final primary = format.isNotEmpty
        ? format.toUpperCase()
        : _extractFormatFromFilename(filename);
    if (formats.length > 1) {
      return '${formats.first} +${formats.length - 1}';
    }
    if (editionCount > 1) {
      final lead = formats.isNotEmpty ? formats.first : primary;
      return '$lead · $editionCount版';
    }
    return primary;
  }

  /// 服务端 seriesView=true 返回的目录作品是虚拟书架项，不是真实漫画。
  bool get isSeriesShelfItem =>
      id.startsWith(seriesShelfIdPrefix) && filename == '__series__.cbz';

  /// 从虚拟书架 ID 中取得真实 ComicSeries ID。
  String? get seriesId => isSeriesShelfItem
      ? id.substring(seriesShelfIdPrefix.length)
      : null;

  /// 系列卡片展示的章节/卷数量。
  int get seriesItemCount =>
      comicCount > 0 ? comicCount : (pageCount > 0 ? pageCount : 0);

  /// 阅读进度百分比 (0-100)，与 Web 的持久化进度规则一致。
  /// 目录作品虚拟项的 lastReadPage 表示已完成条目数，而非 0-based 页码，
  /// 因此单章节作品未读完时不会误判为 100%。
  int get progress {
    if (isSeriesShelfItem) {
      if (isFinished) return 100;
      final total = seriesItemCount;
      if (total <= 0 || lastReadPage <= 0) return 0;
      final percent = ((lastReadPage / total) * 100).round();
      if (percent < 0) return 0;
      if (percent > 100) return 100;
      return percent;
    }
    if (pageCount <= 0 || !hasReadingProgress) return 0;
    final percent = ((displayPage / pageCount) * 100).round();
    if (percent < 1) return 1;
    if (percent > 100) return 100;
    return percent;
  }

  /// 用于显示的 1-based 页码，始终不超过总页数。
  int get displayPage {
    final current = lastReadPage + 1;
    if (current < 0) return 0;
    if (pageCount > 0 && current > pageCount) return pageCount;
    return current;
  }

  /// 数据库默认的 lastReadPage=0 与真正读到第一页存在歧义，因此结合
  /// 时间戳、旧数据页码和阅读状态共同判断。
  bool get hasReadingProgress =>
      (lastReadAt != null && lastReadAt!.trim().isNotEmpty) ||
      lastReadPage > 0 ||
      readingStatus == 'reading' ||
      readingStatus == 'finished';

  bool get isFinished {
    if (isSeriesShelfItem) {
      final total = seriesItemCount;
      return readingStatus == 'finished' ||
          (total > 0 && lastReadPage >= total);
    }
    return readingStatus == 'finished' ||
        (hasReadingProgress &&
            pageCount > 0 &&
            lastReadPage >= pageCount - 1);
  }

  Comic({
    required this.id,
    required this.filename,
    required this.title,
    this.titleSortKey = '',
    this.author = '',
    this.publisher = '',
    this.description = '',
    this.genre = '',
    this.language = '',
    this.year,
    this.pageCount = 0,
    this.fileSize = 0,
    this.addedAt = '',
    this.updatedAt = '',
    this.sortOrder = 0,
    this.lastReadPage = 0,
    this.lastReadPositionRatio = 0.0,
    this.totalReadTime = 0,
    this.readingStatus = '',
    this.lastReadAt,
    this.metadataSource = '',
    this.coverImageUrl,
    this.coverAspectRatio = 0,
    this.rating,
    this.isFavorite = false,
    this.comicType = 'comic',
    this.libraryId = '',
    this.externalRating,
    this.externalRatingMax = 0,
    this.externalRatingSource = '',
    this.externalRatingUpdatedAt = '',
    this.canManage = false,
    this.canDownload = false,
    this.comicCount = 0,
    this.relativePath = '',
    this.format = '',
    this.editionLabel = '',
    this.editionGroupId = '',
    this.formats = const [],
    this.editionCount = 0,
    this.preferredComicId = '',
    this.fileLocation,
    this.editions = const [],
    this.tags = const [],
    this.categories = const [],
  });

  factory Comic.fromJson(Map<String, dynamic> json) {
    final rawPageCount = _asInt(json['pageCount']);
    final locRaw = json['fileLocation'];
    return Comic(
      id: json['id']?.toString() ?? '',
      filename: json['filename']?.toString() ?? '',
      title: json['title']?.toString() ?? '',
      titleSortKey: json['titleSortKey']?.toString() ?? '',
      author: json['author']?.toString() ?? '',
      publisher: json['publisher']?.toString() ?? '',
      description: json['description']?.toString() ?? '',
      genre: json['genre']?.toString() ?? '',
      language: json['language']?.toString() ?? '',
      year: json['year'] == null ? null : _asInt(json['year']),
      pageCount: rawPageCount < 0 ? 0 : rawPageCount,
      fileSize: _asInt(json['fileSize']),
      addedAt: json['addedAt']?.toString() ?? '',
      updatedAt: json['updatedAt']?.toString() ?? '',
      sortOrder: _asInt(json['sortOrder']),
      lastReadPage: _asInt(json['lastReadPage']),
      lastReadPositionRatio:
          (_asDouble(json['lastReadPositionRatio']) ?? 0.0).clamp(0.0, 1.0),
      totalReadTime: _asInt(json['totalReadTime']),
      readingStatus: json['readingStatus']?.toString() ?? '',
      lastReadAt: json['lastReadAt']?.toString(),
      metadataSource: json['metadataSource']?.toString() ?? '',
      coverImageUrl:
          (json['coverUrl'] ?? json['coverImageUrl'])?.toString(),
      coverAspectRatio: _asDouble(json['coverAspectRatio']) ?? 0,
      rating: _asDouble(json['rating']),
      isFavorite: json['isFavorite'] == true,
      comicType:
          (json['type'] ?? json['comicType'])?.toString() ?? 'comic',
      libraryId: json['libraryId']?.toString() ?? '',
      externalRating: _asDouble(json['externalRating']),
      externalRatingMax: _asDouble(json['externalRatingMax']) ?? 0,
      externalRatingSource:
          json['externalRatingSource']?.toString() ?? '',
      externalRatingUpdatedAt:
          json['externalRatingUpdatedAt']?.toString() ?? '',
      canManage: json['canManage'] == true,
      canDownload: json['canDownload'] == true,
      comicCount: _asInt(json['comicCount']),
      relativePath: json['relativePath']?.toString() ?? '',
      format: (json['format']?.toString() ?? '').toUpperCase(),
      editionLabel: json['editionLabel']?.toString() ?? '',
      editionGroupId: json['editionGroupId']?.toString() ?? '',
      formats: (json['formats'] as List?)
              ?.map((e) => e.toString().toUpperCase())
              .where((e) => e.isNotEmpty)
              .toList() ??
          const [],
      editionCount: _asInt(json['editionCount']),
      preferredComicId: json['preferredComicId']?.toString() ?? '',
      fileLocation: locRaw is Map
          ? ComicFileLocation.fromJson(Map<String, dynamic>.from(locRaw))
          : null,
      editions: (json['editions'] as List?)
              ?.whereType<Map>()
              .map((item) =>
                  ComicEditionInfo.fromJson(Map<String, dynamic>.from(item)))
              .toList() ??
          const [],
      tags: (json['tags'] as List?)
              ?.whereType<Map>()
              .map((item) => Tag.fromJson(Map<String, dynamic>.from(item)))
              .toList() ??
          const [],
      categories: (json['categories'] as List?)
              ?.whereType<Map>()
              .map((item) =>
                  Category.fromJson(Map<String, dynamic>.from(item)))
              .toList() ??
          const [],
    );
  }

  /// 封面缩略图 URL（相对于服务器）
  String thumbnailUrl(String serverUrl) =>
      '$serverUrl/api/comics/$id/thumbnail';

  /// 是否为 PDF 文件。文件格式优先于所在书库的内容类型。
  bool get isPdf => filename.toLowerCase().endsWith('.pdf');

  /// PDF 使用独立阅读器，不能因为位于小说库就当作章节小说打开。
  bool get isNovel => comicType == 'novel' && !isPdf;

  /// 是否为图片文件夹漫画（filename 以 "/" 结尾）
  bool get isImageFolder => filename.endsWith('/');

  /// 返回与真实文件格式匹配的阅读入口。
  String readerRoute({int? position}) {
    final current = position ?? lastReadPage;
    if (isPdf) return '/pdf/$id?page=$current';
    if (isNovel) {
      return position == null ? '/novel/$id' : '/novel/$id?chapter=$position';
    }
    return '/reader/$id?page=$current';
  }

  /// 复制并修改部分字段
  Comic copyWith({
    String? id,
    String? filename,
    String? title,
    String? titleSortKey,
    String? author,
    String? publisher,
    String? description,
    String? genre,
    String? language,
    int? year,
    int? pageCount,
    int? fileSize,
    String? addedAt,
    String? updatedAt,
    int? sortOrder,
    int? lastReadPage,
    double? lastReadPositionRatio,
    int? totalReadTime,
    String? readingStatus,
    String? lastReadAt,
    String? metadataSource,
    String? coverImageUrl,
    double? coverAspectRatio,
    double? rating,
    bool? isFavorite,
    String? comicType,
    String? libraryId,
    double? externalRating,
    double? externalRatingMax,
    String? externalRatingSource,
    String? externalRatingUpdatedAt,
    bool? canManage,
    bool? canDownload,
    int? comicCount,
    String? relativePath,
    String? format,
    String? editionLabel,
    String? editionGroupId,
    List<String>? formats,
    int? editionCount,
    String? preferredComicId,
    ComicFileLocation? fileLocation,
    List<ComicEditionInfo>? editions,
    List<Tag>? tags,
    List<Category>? categories,
  }) {
    return Comic(
      id: id ?? this.id,
      filename: filename ?? this.filename,
      title: title ?? this.title,
      titleSortKey: titleSortKey ?? this.titleSortKey,
      author: author ?? this.author,
      publisher: publisher ?? this.publisher,
      description: description ?? this.description,
      genre: genre ?? this.genre,
      language: language ?? this.language,
      year: year ?? this.year,
      pageCount: pageCount ?? this.pageCount,
      fileSize: fileSize ?? this.fileSize,
      addedAt: addedAt ?? this.addedAt,
      updatedAt: updatedAt ?? this.updatedAt,
      sortOrder: sortOrder ?? this.sortOrder,
      lastReadPage: lastReadPage ?? this.lastReadPage,
      lastReadPositionRatio:
          lastReadPositionRatio ?? this.lastReadPositionRatio,
      totalReadTime: totalReadTime ?? this.totalReadTime,
      readingStatus: readingStatus ?? this.readingStatus,
      lastReadAt: lastReadAt ?? this.lastReadAt,
      metadataSource: metadataSource ?? this.metadataSource,
      coverImageUrl: coverImageUrl ?? this.coverImageUrl,
      coverAspectRatio: coverAspectRatio ?? this.coverAspectRatio,
      rating: rating ?? this.rating,
      isFavorite: isFavorite ?? this.isFavorite,
      comicType: comicType ?? this.comicType,
      libraryId: libraryId ?? this.libraryId,
      externalRating: externalRating ?? this.externalRating,
      externalRatingMax: externalRatingMax ?? this.externalRatingMax,
      externalRatingSource:
          externalRatingSource ?? this.externalRatingSource,
      externalRatingUpdatedAt:
          externalRatingUpdatedAt ?? this.externalRatingUpdatedAt,
      canManage: canManage ?? this.canManage,
      canDownload: canDownload ?? this.canDownload,
      comicCount: comicCount ?? this.comicCount,
      relativePath: relativePath ?? this.relativePath,
      format: format ?? this.format,
      editionLabel: editionLabel ?? this.editionLabel,
      editionGroupId: editionGroupId ?? this.editionGroupId,
      formats: formats ?? this.formats,
      editionCount: editionCount ?? this.editionCount,
      preferredComicId: preferredComicId ?? this.preferredComicId,
      fileLocation: fileLocation ?? this.fileLocation,
      editions: editions ?? this.editions,
      tags: tags ?? this.tags,
      categories: categories ?? this.categories,
    );
  }
}

/// 标签
class Tag {
  final int id;
  final String name;
  final String color;

  const Tag({required this.id, required this.name, this.color = ''});

  factory Tag.fromJson(Map<String, dynamic> json) {
    return Tag(
      id: _asInt(json['id']),
      name: json['name']?.toString() ?? '',
      color: json['color']?.toString() ?? '',
    );
  }
}

/// 分类
class Category {
  final int id;
  final String name;
  final String slug;
  final String icon;
  final int sortOrder;
  final int comicCount;

  const Category({
    required this.id,
    required this.name,
    this.slug = '',
    this.icon = '',
    this.sortOrder = 0,
    this.comicCount = 0,
  });

  factory Category.fromJson(Map<String, dynamic> json) {
    return Category(
      id: _asInt(json['id']),
      name: json['name']?.toString() ?? '',
      slug: (json['slug'] ?? json['name'])?.toString() ?? '',
      icon: json['icon']?.toString() ?? '',
      sortOrder: _asInt(json['sortOrder']),
      comicCount: _asInt(json['comicCount']),
    );
  }
}

/// 认证用户
class AuthUser {
  final String id;
  final String username;
  final String nickname;
  final String role;
  final bool aiEnabled;

  const AuthUser({
    required this.id,
    required this.username,
    this.nickname = '',
    required this.role,
    this.aiEnabled = false,
  });

  factory AuthUser.fromJson(Map<String, dynamic> json) {
    return AuthUser(
      id: json['id']?.toString() ?? '',
      username: json['username']?.toString() ?? '',
      nickname: json['nickname']?.toString() ?? '',
      role: json['role']?.toString() ?? 'user',
      aiEnabled: json['aiEnabled'] == true,
    );
  }

  bool get isAdmin => role == 'admin';
  bool get canUseAI => isAdmin || aiEnabled;
}

/// 系列（分组）
class ComicGroup {
  final int id;
  final String name;
  final String coverUrl;
  final int sortOrder;
  final String author;
  final String description;
  final String tags;
  final int? year;
  final String publisher;
  final String language;
  final String genre;
  final String status;
  final String createdAt;
  final String updatedAt;
  final int comicCount;
  final String contentType;

  const ComicGroup({
    required this.id,
    required this.name,
    this.coverUrl = '',
    this.sortOrder = 0,
    this.author = '',
    this.description = '',
    this.tags = '',
    this.year,
    this.publisher = '',
    this.language = '',
    this.genre = '',
    this.status = '',
    this.createdAt = '',
    this.updatedAt = '',
    this.comicCount = 0,
    this.contentType = '',
  });

  factory ComicGroup.fromJson(Map<String, dynamic> json) {
    return ComicGroup(
      id: _asInt(json['id']),
      name: json['name']?.toString() ?? '',
      coverUrl: json['coverUrl']?.toString() ?? '',
      sortOrder: _asInt(json['sortOrder']),
      author: json['author']?.toString() ?? '',
      description: json['description']?.toString() ?? '',
      tags: json['tags']?.toString() ?? '',
      year: json['year'] == null ? null : _asInt(json['year']),
      publisher: json['publisher']?.toString() ?? '',
      language: json['language']?.toString() ?? '',
      genre: json['genre']?.toString() ?? '',
      status: json['status']?.toString() ?? '',
      createdAt: json['createdAt']?.toString() ?? '',
      updatedAt: json['updatedAt']?.toString() ?? '',
      comicCount: _asInt(json['comicCount']),
      contentType: json['contentType']?.toString() ?? '',
    );
  }
}

/// 阅读统计
class ReadingStats {
  final int totalReadTime;
  final int totalSessions;
  final int totalBooksRead;
  final int totalPagesRead;
  final int totalComicsRead;
  final List<DailyStats> dailyStats;
  final List<RecentSession> recentSessions;

  const ReadingStats({
    this.totalReadTime = 0,
    this.totalSessions = 0,
    this.totalBooksRead = 0,
    this.totalPagesRead = 0,
    this.totalComicsRead = 0,
    this.dailyStats = const [],
    this.recentSessions = const [],
  });

  List<DailyStats> get safeDailyStats => dailyStats;
  List<RecentSession> get safeRecentSessions => recentSessions;

  factory ReadingStats.fromJson(Map<String, dynamic> json) {
    return ReadingStats(
      totalReadTime: _asInt(json['totalReadTime']),
      totalSessions: _asInt(json['totalSessions']),
      totalBooksRead: _asInt(json['totalBooksRead']),
      totalPagesRead: _asInt(json['totalPagesRead']),
      totalComicsRead:
          _asInt(json['totalComicsRead'], _asInt(json['totalBooksRead'])),
      dailyStats: (json['dailyStats'] as List?)
              ?.whereType<Map>()
              .map((item) =>
                  DailyStats.fromJson(Map<String, dynamic>.from(item)))
              .toList() ??
          const [],
      recentSessions: (json['recentSessions'] as List?)
              ?.whereType<Map>()
              .map((item) =>
                  RecentSession.fromJson(Map<String, dynamic>.from(item)))
              .toList() ??
          const [],
    );
  }
}

/// 每日统计
class DailyStats {
  final String date;
  final int readTime;
  final int duration;
  final int sessions;
  final int pagesRead;

  const DailyStats({
    required this.date,
    this.readTime = 0,
    this.duration = 0,
    this.sessions = 0,
    this.pagesRead = 0,
  });

  factory DailyStats.fromJson(Map<String, dynamic> json) {
    final readTime = _asInt(json['readTime']);
    return DailyStats(
      date: json['date']?.toString() ?? '',
      readTime: readTime,
      duration: _asInt(json['duration'], readTime),
      sessions: _asInt(json['sessions']),
      pagesRead: _asInt(json['pagesRead']),
    );
  }
}

/// 最近阅读会话
class RecentSession {
  final int id;
  final String comicId;
  final String comicTitle;
  final int startPage;
  final int endPage;
  final int duration;
  final String startedAt;

  const RecentSession({
    this.id = 0,
    required this.comicId,
    this.comicTitle = '',
    this.startPage = 0,
    this.endPage = 0,
    this.duration = 0,
    this.startedAt = '',
  });

  factory RecentSession.fromJson(Map<String, dynamic> json) {
    return RecentSession(
      id: _asInt(json['id']),
      comicId: json['comicId']?.toString() ?? '',
      comicTitle:
          (json['comicTitle'] ?? json['title'])?.toString() ?? '',
      startPage: _asInt(json['startPage']),
      endPage: _asInt(json['endPage']),
      duration: _asInt(json['duration']),
      startedAt:
          (json['startedAt'] ?? json['createdAt'])?.toString() ?? '',
    );
  }
}

/// 漫画列表响应
class ComicListResponse {
  final List<Comic> comics;
  final int total;
  final int page;
  final int pageSize;
  final int totalPages;
  final String? nextCursor;
  final bool? hasMore;

  const ComicListResponse({
    required this.comics,
    required this.total,
    required this.page,
    required this.pageSize,
    required this.totalPages,
    this.nextCursor,
    this.hasMore,
  });

  factory ComicListResponse.fromJson(Map<String, dynamic> json) {
    final rawCursor = json['nextCursor']?.toString().trim();
    return ComicListResponse(
      comics: (json['comics'] as List?)
              ?.whereType<Map>()
              .map((item) => Comic.fromJson(Map<String, dynamic>.from(item)))
              .toList() ??
          const [],
      total: _asInt(json['total']),
      page: _asInt(json['page'], 1),
      pageSize: _asInt(json['pageSize'], 20),
      totalPages: _asInt(json['totalPages'], 1),
      nextCursor: (rawCursor != null && rawCursor.isNotEmpty) ? rawCursor : null,
      hasMore: json['hasMore'] is bool ? json['hasMore'] as bool : null,
    );
  }
}

/// 当前用户可访问书库信息（兼容旧服务端缺失 seriesDepth / shelfCount 字段）
class AccessibleLibrary {
  final String id;
  final String name;
  final String type; // comic | novel | mixed
  final int seriesDepth;
  final int comicCount;
  final int? shelfCount;
  final bool canManage;

  const AccessibleLibrary({
    required this.id,
    required this.name,
    this.type = 'comic',
    this.seriesDepth = 1,
    this.comicCount = 0,
    this.shelfCount,
    this.canManage = false,
  });

  int get logicalCount => shelfCount ?? comicCount;

  bool get supportsDirectoryCategories =>
      type == 'comic' && seriesDepth > 1;

  factory AccessibleLibrary.fromJson(Map<String, dynamic> json) {
    final rawDepth = _asInt(json['seriesDepth'], 1);
    final normalizedDepth = rawDepth < 1 ? 1 : (rawDepth > 8 ? 8 : rawDepth);
    return AccessibleLibrary(
      id: json['id']?.toString() ?? '',
      name: json['name']?.toString() ?? '',
      type: json['type']?.toString() ?? 'comic',
      seriesDepth: normalizedDepth,
      comicCount: _asInt(json['comicCount']),
      shelfCount: json['shelfCount'] == null ? null : _asInt(json['shelfCount']),
      canManage: json['canManage'] == true,
    );
  }
}

/// 目录分类面包屑节点
class LibraryDirectoryBreadcrumb {
  final String name;
  final String path;

  const LibraryDirectoryBreadcrumb({
    required this.name,
    required this.path,
  });

  factory LibraryDirectoryBreadcrumb.fromJson(Map<String, dynamic> json) {
    return LibraryDirectoryBreadcrumb(
      name: json['name']?.toString() ?? '',
      path: json['path']?.toString() ?? '',
    );
  }
}

/// 书库目录分类节点（由物理目录前缀派生，独立于人工 Category）
class LibraryDirectoryNode {
  final String name;
  final String path;
  final int depth;
  final int workCount;
  final bool hasChildren;
  final String coverUrl;

  const LibraryDirectoryNode({
    required this.name,
    required this.path,
    required this.depth,
    required this.workCount,
    this.hasChildren = false,
    this.coverUrl = '',
  });

  factory LibraryDirectoryNode.fromJson(Map<String, dynamic> json) {
    return LibraryDirectoryNode(
      name: json['name']?.toString() ?? '',
      path: json['path']?.toString() ?? '',
      depth: _asInt(json['depth'], 1),
      workCount: _asInt(json['workCount']),
      hasChildren: json['hasChildren'] == true,
      coverUrl: json['coverUrl']?.toString() ?? '',
    );
  }
}

/// 书库目录分类查询响应
class LibraryDirectoryListResponse {
  final String libraryId;
  final int seriesDepth;
  final int maxDirectoryDepth;
  final String parent;
  final List<LibraryDirectoryBreadcrumb> breadcrumbs;
  final List<LibraryDirectoryNode> directories;
  final int total;
  final int page;
  final int pageSize;
  final int totalPages;

  const LibraryDirectoryListResponse({
    required this.libraryId,
    this.seriesDepth = 1,
    this.maxDirectoryDepth = 0,
    this.parent = '',
    this.breadcrumbs = const [],
    this.directories = const [],
    this.total = 0,
    this.page = 1,
    this.pageSize = 50,
    this.totalPages = 1,
  });

  factory LibraryDirectoryListResponse.fromJson(Map<String, dynamic> json) {
    final rawDepth = _asInt(json['seriesDepth'], 1);
    final normalizedDepth = rawDepth < 1 ? 1 : (rawDepth > 8 ? 8 : rawDepth);
    return LibraryDirectoryListResponse(
      libraryId: json['libraryId']?.toString() ?? '',
      seriesDepth: normalizedDepth,
      maxDirectoryDepth: _asInt(
        json['maxDirectoryDepth'],
        normalizedDepth > 1 ? normalizedDepth - 1 : 0,
      ),
      parent: json['parent']?.toString() ?? '',
      breadcrumbs: (json['breadcrumbs'] as List?)
              ?.whereType<Map>()
              .map((item) => LibraryDirectoryBreadcrumb.fromJson(
                  Map<String, dynamic>.from(item)))
              .toList() ??
          const [],
      directories: (json['directories'] as List?)
              ?.whereType<Map>()
              .map((item) =>
                  LibraryDirectoryNode.fromJson(Map<String, dynamic>.from(item)))
              .toList() ??
          const [],
      total: _asInt(json['total']),
      page: _asInt(json['page'], 1),
      pageSize: _asInt(json['pageSize'], 50),
      totalPages: _asInt(json['totalPages'], 1),
    );
  }
}

/// 单本磁盘文件原地刷新结果（POST /api/comics/:id/refresh-file）
class ComicFileRefreshResult {
  final bool success;
  final String comicId;
  final int pageCount;
  final int prevPageCount;
  final int fileSize;
  final int prevFileSize;
  final bool changed;

  const ComicFileRefreshResult({
    this.success = true,
    required this.comicId,
    this.pageCount = 0,
    this.prevPageCount = 0,
    this.fileSize = 0,
    this.prevFileSize = 0,
    this.changed = false,
  });

  factory ComicFileRefreshResult.fromJson(Map<String, dynamic> json) {
    return ComicFileRefreshResult(
      success: json['success'] != false,
      comicId: json['comicId']?.toString() ?? '',
      pageCount: _asInt(json['pageCount']),
      prevPageCount: _asInt(json['prevPageCount']),
      fileSize: _asInt(json['fileSize']),
      prevFileSize: _asInt(json['prevFileSize']),
      changed: json['changed'] == true,
    );
  }
}

/// 推荐作品条目（GET /api/recommendations & GET /api/recommendations/similar/:id）
class RecommendedComic {
  final String id;
  final String title;
  final double score;
  final List<String> reasons;
  final String? aiReason;
  final String coverUrl;
  final String author;
  final String genre;
  final String filename;
  final List<Tag> tags;

  const RecommendedComic({
    required this.id,
    required this.title,
    this.score = 0,
    this.reasons = const [],
    this.aiReason,
    this.coverUrl = '',
    this.author = '',
    this.genre = '',
    this.filename = '',
    this.tags = const [],
  });

  bool get isNovel {
    final lower = filename.toLowerCase();
    return lower.endsWith('.txt') ||
        lower.endsWith('.epub') ||
        lower.endsWith('.mobi') ||
        lower.endsWith('.azw3') ||
        lower.endsWith('.html') ||
        lower.endsWith('.htm');
  }

  String resolvedCoverUrl(String serverUrl) {
    final raw = coverUrl.trim();
    if (raw.startsWith('http://') || raw.startsWith('https://')) {
      return raw;
    }
    final clean = serverUrl.endsWith('/')
        ? serverUrl.substring(0, serverUrl.length - 1)
        : serverUrl;
    if (raw.startsWith('/')) {
      return '$clean$raw';
    }
    return '$clean/api/comics/$id/thumbnail';
  }

  factory RecommendedComic.fromJson(Map<String, dynamic> json) {
    final rawAiReason = json['aiReason']?.toString().trim();
    return RecommendedComic(
      id: json['id']?.toString() ?? '',
      title: json['title']?.toString() ?? '',
      score: _asDouble(json['score']) ?? 0,
      reasons: (json['reasons'] as List?)
              ?.map((e) => e.toString().trim())
              .where((e) => e.isNotEmpty)
              .toList() ??
          const [],
      aiReason:
          (rawAiReason != null && rawAiReason.isNotEmpty) ? rawAiReason : null,
      coverUrl: json['coverUrl']?.toString() ?? '',
      author: json['author']?.toString() ?? '',
      genre: json['genre']?.toString() ?? '',
      filename: json['filename']?.toString() ?? '',
      tags: (json['tags'] as List?)
              ?.whereType<Map>()
              .map((item) => Tag.fromJson(Map<String, dynamic>.from(item)))
              .toList() ??
          const [],
    );
  }
}

/// 漫画页面翻译单个气泡/文字区域
class TranslatedBubble {
  final String original;
  final String translated;
  final String position;
  final String type;
  final String speaker;

  const TranslatedBubble({
    this.original = '',
    this.translated = '',
    this.position = '',
    this.type = 'dialog',
    this.speaker = '',
  });

  factory TranslatedBubble.fromJson(Map<String, dynamic> json) {
    return TranslatedBubble(
      original: (json['original']?.toString() ?? '').trim(),
      translated: (json['translated']?.toString() ?? '').trim(),
      position: (json['position']?.toString() ?? '').trim(),
      type: (json['type']?.toString() ?? 'dialog').trim(),
      speaker: (json['speaker']?.toString() ?? '').trim(),
    );
  }
}

/// AI 漫画页面翻译结果（POST /api/comics/:id/ai-translate-page）
class PageTranslation {
  final List<TranslatedBubble> bubbles;
  final String rawText;
  final String summary;
  final bool cached;

  const PageTranslation({
    this.bubbles = const [],
    this.rawText = '',
    this.summary = '',
    this.cached = false,
  });

  bool get isEmpty => bubbles.isEmpty && rawText.isEmpty && summary.isEmpty;

  factory PageTranslation.fromJson(
    Map<String, dynamic> json, {
    bool cached = false,
  }) {
    return PageTranslation(
      bubbles: (json['bubbles'] as List?)
              ?.whereType<Map>()
              .map((item) =>
                  TranslatedBubble.fromJson(Map<String, dynamic>.from(item)))
              .toList() ??
          const [],
      rawText: (json['rawText']?.toString() ?? '').trim(),
      summary: (json['summary']?.toString() ?? '').trim(),
      cached: cached || json['cached'] == true,
    );
  }
}

/// 阅读目标定义（GET/POST /api/goals）
class ReadingGoal {
  final int id;
  final String goalType; // 'daily' | 'weekly'
  final int targetMins;
  final int targetBooks;
  final String createdAt;
  final String updatedAt;

  const ReadingGoal({
    this.id = 0,
    required this.goalType,
    this.targetMins = 0,
    this.targetBooks = 0,
    this.createdAt = '',
    this.updatedAt = '',
  });

  factory ReadingGoal.fromJson(Map<String, dynamic> json) {
    return ReadingGoal(
      id: _asInt(json['id']),
      goalType: (json['goalType']?.toString() ?? 'daily').trim(),
      targetMins: _asInt(json['targetMins']),
      targetBooks: _asInt(json['targetBooks']),
      createdAt: json['createdAt']?.toString() ?? '',
      updatedAt: json['updatedAt']?.toString() ?? '',
    );
  }
}

/// 阅读目标进度（GET /api/goals）
class ReadingGoalProgress {
  final ReadingGoal goal;
  final int currentMins;
  final int currentBooks;
  final int progressPct;
  final int bookProgressPct;
  final String periodStart;
  final String periodEnd;
  final bool achieved;

  const ReadingGoalProgress({
    required this.goal,
    this.currentMins = 0,
    this.currentBooks = 0,
    this.progressPct = 0,
    this.bookProgressPct = 0,
    this.periodStart = '',
    this.periodEnd = '',
    this.achieved = false,
  });

  factory ReadingGoalProgress.fromJson(Map<String, dynamic> json) {
    final rawGoal = json['goal'];
    return ReadingGoalProgress(
      goal: rawGoal is Map
          ? ReadingGoal.fromJson(Map<String, dynamic>.from(rawGoal))
          : const ReadingGoal(goalType: 'daily'),
      currentMins: _asInt(json['currentMins']),
      currentBooks: _asInt(json['currentBooks']),
      progressPct: _asInt(json['progressPct']),
      bookProgressPct: _asInt(json['bookProgressPct']),
      periodStart: json['periodStart']?.toString() ?? '',
      periodEnd: json['periodEnd']?.toString() ?? '',
      achieved: json['achieved'] == true,
    );
  }
}

/// AI 阅读目标推荐结果（POST /api/ai/recommend-goal）
class AIGoalRecommendation {
  final int dailyMins;
  final int dailyBooks;
  final int weeklyMins;
  final int weeklyBooks;
  final String reasoning;
  final String encouragement;

  const AIGoalRecommendation({
    this.dailyMins = 0,
    this.dailyBooks = 0,
    this.weeklyMins = 0,
    this.weeklyBooks = 0,
    this.reasoning = '',
    this.encouragement = '',
  });

  factory AIGoalRecommendation.fromJson(Map<String, dynamic> json) {
    return AIGoalRecommendation(
      dailyMins: _asInt(json['dailyMins']),
      dailyBooks: _asInt(json['dailyBooks']),
      weeklyMins: _asInt(json['weeklyMins']),
      weeklyBooks: _asInt(json['weeklyBooks']),
      reasoning: (json['reasoning']?.toString() ?? '').trim(),
      encouragement: (json['encouragement']?.toString() ?? '').trim(),
    );
  }
}
