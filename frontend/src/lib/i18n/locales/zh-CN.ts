const zhCN = {
  // Common
  common: {
    confirm: "确定",
    cancel: "取消",
    save: "保存",
    delete: "删除",
    back: "返回",
    all: "全部",
    loading: "加载中...",
    noData: "暂无数据",
    close: "关闭",
    more: "更多",
    collapse: "收起",
    noSearchResults: "未找到匹配结果",
    tryDifferentKeywords: "试试其他关键词",
    forbidden: "无权访问",
    forbiddenDesc: "你没有权限访问这个书库内容",
    backToShelf: "返回书架",
    noPermissionAction: "无权操作此内容",
  },

  // Navbar
  navbar: {
    searchPlaceholder: "搜索标题、作者或文件名…",
    bookSearchPlaceholder: "搜索标题或文件名…",
    selectAll: "全选",
    batch: "批量",
    exitBatch: "退出批量",
    upload: "上传",
    uploading: "上传中...",
    stats: "阅读统计",
    aiSearchPlaceholder: "用自然语言搜索，如「关于巨人的漫画」...",
    aiSearchTitle: "AI 语义搜索结果",
    aiSearchNoResults: "未找到匹配结果，试试换个描述方式",
    scanLibrary: "扫描文库",
    backToDashboard: "返回仪表盘",
  },
  home: {
    mockDataNotice: "当前显示 Mock 数据。将",
    mockDataNotice2: "漫画文件放入",
    mockDataNotice3: "目录，或点击上传按钮添加漫画。",
    favorites: "收藏",
    allStatuses: "全部状态",
    statusWant: "想读",
    statusReading: "在读",
    statusFinished: "已读完",
    scanFailed: "扫描失败，请检查书库路径和访问权限后重试。",
    allFiles: "全部文件",
    fileUnit: "个文件",
    groupedFiles: "已合并显示 {count} 个文件",
    pageNumber: "第 {page} 页",
    grouping: "书库显示方式",
    byFile: "按文件",
    byWork: "按作品",
    randomBook: "随机一本",
    sortByTitle: "按标题",
    sortByAdded: "按添加时间",
    sortByLastRead: "按阅读时间",
    sortByRating: "按评分",
    sortByCustom: "自定义排序",
    ascending: "升序",
    descending: "降序",
    emptyLibrary: "书库为空",
    emptyNovelLibrary: "小说库为空",
    noMatchingComics: "没有找到匹配的漫画",
    noMatchingNovels: "没有找到匹配的小说",
    emptyLibraryHint: "点击上传按钮或将 .zip/.cbz 文件放入 comics/ 目录",
    emptyNovelLibraryHint: "点击上传按钮或将 .epub/.mobi/.txt 文件放入 comics/ 目录",
    noMatchingHint: "试试更换关键词或清除筛选；按标签筛选请用标签筛选条",
    noFavorites: "暂无收藏",
    noFavoritesHint: "在漫画详情页点击收藏按钮，即可在这里查看",
    uploadFailed: "上传失败，请重试",
    uploadSuccess: "上传成功",
    firstPage: "第一页",
    prevPage: "上一页",
    nextPage: "下一页",
    lastPage: "最后一页",
    goToPage: "跳转",
    pageInputPlaceholder: "页码",
  },

  // Stats Bar
  statsBar: {
    total: "共",
    unit: "本",
    filtered: "筛选出",
    recentUpdate: "最近更新",
  },

  // Tag Filter
  tagFilter: {
    label: "标签筛选",
    translate: "翻译标签",
    translating: "翻译中...",
    empty: "暂无标签，可在标签与分类管理页面添加",
    searchPlaceholder: "搜索全部标签…",
    clearSearch: "清除标签搜索",
    noMatches: "没有匹配的标签",
  },


  // Category Filter
  categoryFilter: {
    label: "分类",
    uncategorized: "未分类",
  },

  // Batch Toolbar
  batch: {
    selected: "已选择",
    items: "项",
    favorite: "收藏",
    unfavorite: "取消收藏",
    tags: "标签",
    category: "分类",
    tagInputPlaceholder: "输入标签 (逗号分隔多个)，回车确认...",
    aiSuggestTags: "AI 标签",
    aiSuggestTagsRunning: "AI 标签分析中...",
    aiSuggestTagsDone: "AI 标签完成",
    aiSuggestCategory: "AI 分类",
    aiSuggestCategoryRunning: "AI 分类中...",
    aiSuggestCategoryDone: "AI 分类完成",
    confirmDelete: "确认删除",
    confirmDeleteMsg: "确定要删除选中的 {count} 本漫画吗？此操作不可撤销。",
  },

  // Comic Card
  comicCard: {
    detail: "详情",
    series: "作品",
    itemUnit: "项",
    gridView: "网格视图",
    listView: "列表视图",
    select: "选择作品",
  },

  // Directory Classification Navigation
  directoryNav: {
    label: "目录分类",
    allWorks: "全部作品",
    workCountUnit: "部作品",
    subDirectories: "含下级目录",
    upOneLevel: "返回上级",
    selectSingleLibraryHint: "选择单个开启多层深度的漫画书库后可按目录分类浏览",
    emptySubDirectories: "当前目录层级无下级分类目录",
  },

  // Context Menu (右键菜单)
  contextMenu: {
    read: "阅读",
    detail: "查看详情",
    favorite: "收藏",
    unfavorite: "取消收藏",
    favoriteFailed: "操作失败，请重试",
    addToGroup: "加入合集",
    delete: "删除",
    confirmDelete: "确认删除？",
    openGroup: "打开合集",
    renameGroup: "重命名",
    deleteGroup: "删除合集",
    renameSuccess: "已重命名",
  },

  // Comic Detail Page
  comicDetail: {
    comicNotFound: "漫画不存在",
    backToShelf: "返回书库",
    continueReading: "继续阅读 (第 {page} 页)",
    startReading: "开始阅读",
    refreshChapters: "刷新章节",
    refreshPages: "刷新页数",
    refreshingFile: "正在刷新...",
    deleteComic: "删除漫画",
    rating: "评分",
    readingStatus: "阅读状态",
    statusWant: "想读",
    statusReading: "在读",
    statusFinished: "已读完",
    statusClear: "清除状态",
    pages: "页数",
    fileSize: "文件大小",
    addedAt: "添加时间",
    readTime: "阅读时长",
    readProgress: "阅读进度",
    lastRead: "上次阅读",
    tagsLabel: "标签",
    noTags: "暂无标签",
    addTagPlaceholder: "添加标签...",
    clickToEdit: "(点击编辑)",
    confirmDelete: "确认删除",
    confirmDeleteMsg: "确定要删除「{title}」吗？请选择删除方式：",
    deleteRecordOnly: "仅移除记录",
    deleteRecordOnlyDesc: "从书库移除，保留磁盘文件",
    deleteWithFiles: "同时删除文件",
    deleteWithFilesDesc: "从书库移除并删除磁盘上的文件，不可恢复",
    changeCover: "更换封面",
    uploadCover: "上传本地图片",
    coverFromDirectory: "从当前目录添加",
    coverFromDirectoryTitle: "从当前目录选择封面",
    noDirectoryImages: "当前目录未找到图片文件",
    directoryImageMatched: "同名",
    directoryImageSearchPlaceholder: "按文件名筛选...",
    coverUpdateSuccess: "封面已更新",
    coverUpdateFailed: "封面更新失败",
    coverFromUrl: "输入图片URL",
    coverFromPlatform: "从漫画平台获取",
    resetCover: "恢复默认封面",
    coverFromArchive: "从内页选择",
    coverPickerLimitMsg: "仅显示前 50 页",
    editTitle: "编辑标题",
    editMetadata: "编辑元数据",
    saveMetadata: "保存",
    cancelEdit: "取消",
    metadataSaved: "元数据已保存",
    metadataSaveFailed: "保存失败",
    noMetadata: "暂无元数据",
    aiSummary: "AI 生成简介",
    aiSummaryGenerating: "正在生成简介...",
    aiSummarySuccess: "简介已生成并保存",
    aiSuggestTags: "AI 建议标签",
    aiSuggestTagsLoading: "正在分析...",
    aiParseFilename: "AI 解析文件名",
    aiParseFilenameLoading: "正在解析...",
    aiParseApply: "应用解析结果",
    aiApplied: "已应用",
    aiNotConfigured: "请先在设置中配置 AI",
    aiAddSelected: "添加选中标签",
    aiAddAll: "全部添加",
    clearAllTags: "清除所有标签",
    clearAllTagsConfirm: "确定要清除所有标签吗？",
    clearAllCategories: "清除所有分类",
    clearAllCategoriesConfirm: "确定要清除所有分类吗？",
    tagsCleared: "标签已清除",
    categoriesCleared: "分类已清除",
    aiAnalyzeCover: "AI 分析封面",
    aiAnalyzeCoverLoading: "正在分析封面...",
    aiAnalyzeCoverResult: "封面分析结果",
    aiCoverStyle: "画风",
    aiCoverMood: "氛围",
    aiCoverTheme: "主题",
    aiCoverAgeRating: "年龄分级",
    aiCoverColorTone: "色调",
    aiCoverCharacters: "角色",
    aiCoverConfidence: "置信度",
    aiVisionNotSupported: "当前 AI 服务商不支持图像分析",
    aiCompleteMetadata: "AI 补全",
    aiCompleteMetadataLoading: "补全中...",
    aiSuggestCategory: "AI 分类",
    aiSuggestCategoryLoading: "分析中...",
    cancel: "取消",
    confirm: "确认",
    deleteSuccess: "已删除",
    deleteError: "删除失败：{{error}}",
    favorite: "收藏",
    externalRating: "外部评分",
  },

  // Stats Page
  stats: {
    title: "阅读统计",
    totalReadTime: "总阅读时长",
    readingSessions: "阅读次数",
    comicsRead: "已读漫画",
    dailyChart: "近 30 天阅读时长",
    recentRecords: "最近阅读记录",
    noRecords: "暂无阅读记录",
    cannotLoadStats: "无法加载统计数据",
    page: "第",
    pageArrow: "→",
    pageSuffix: "页",
  },

  // Reader Page
  reader: {
    unknownComic: "未知漫画",
    comicNotFound: "漫画不存在",
    backToShelf: "返回书库",
    favorited: "已收藏",
    addFavorite: "添加收藏",
    rating: "评分",
    tagsLabel: "标签",
    noTags: "暂无标签",
    addTagPlaceholder: "添加标签...",
    clearAllTags: "清除全部",
    clearAllTagsConfirm: "确定要清除所有标签吗？",
    tagsCleared: "标签已清除",
    readingInfo: "阅读信息",
    currentPage: "当前页",
    readProgress: "阅读进度",
    lastRead: "上次阅读",
    shortcuts: "快捷键",
    turnPage: "翻页",
    fullscreen: "全屏",
    infoPanel: "信息面板",
    goBack: "返回",
    mobileAutoSingle: "移动端已自动切换为单页阅读",
    thumbnailNav: "缩略图导航",
    immersiveMode: "沉浸模式",
    reachedLastPage: "已到达最后一页",
    loading: "正在加载...",
    viewDetail: "查看详情",
    openComicDetail: "打开漫画详情",
    loadError: "加载失败",
    retry: "重试",
    toc: "目录",
    typesetting: "排版",
    // 小说阅读器
    prevChapter: "上一章",
    nextChapter: "下一章",
    chapterN: "第 {n} 章",
    settingsTitle: "排版设置",
    bgTheme: "背景主题",
    fontSize: "字体大小",
    lineSpacing: "行间距",
    letterSpacing: "字间距",
    margin: "页边距",
    marginCompact: "紧凑",
    marginStandard: "标准",
    marginWide: "宽松",
    pageMode: "翻页方式",
    pageModeScroll: "上下滚动",
    pageModeSwipe: "左右翻页",
    pageModeRealistic: "仿真翻页",
    autoScrollSpeed: "自动翻页速度",
    speedSlow: "慢速",
    speedMedium: "中速",
    speedFast: "快速",
    autoScrollHint: "快捷键 G 开启/关闭自动翻页",
    font: "字体",
    fontSystem: "系统默认",
    fontSerif: "宋体/衬线",
    fontSans: "黑体/无衬线",
    fontKai: "楷体",
    fontMono: "等宽字体",
    themeNight: "深色",
    themeDay: "米黄",
    themeGreen: "豆沙绿",
    themeGray: "浅灰",
    themeWhite: "纯白",
    tocLabel: "目录",
    bookmarkLabel: "书签",
    noBookmarks: "暂无书签",
    addBookmarkHint: "点击标题栏的书签图标添加",
    addBookmark: "添加书签",
    editBookmark: "编辑书签",
    removeBookmark: "删除书签",
    bookmarkName: "名称",
    bookmarkNamePlaceholder: "例如：战斗场面",
    bookmarkNote: "备注",
    bookmarkNotePlaceholder: "记录此处的重要内容",
    bookmarkProgress: "章内 {n}%",
    copy: "复制",
    highlight: "划线",
    note: "笔记",
    addNote: "添加笔记",
    writeThoughts: "写下你的想法...",
    save: "保存",
    cancel: "取消",
    ttsPause: "继续",
    ttsResume: "暂停",
    ttsStop: "停止",
    ttsSpeed: "语速",
    ttsPaused: "已暂停",
    ttsReading: "朗读中...",
    aiTts: "AI 优化朗读",
    aiTtsPreparing: "AI 处理中...",
    aiTtsRecap: "前情提要",
    aiTtsPrev: "上一句",
    aiTtsNext: "下一句",
    aiTtsFallback: "AI 优化失败，已回退原始朗读",
    aiTtsCached: "缓存",
    sleepTimer: "睡眠定时",
    sleepTimerCancel: "取消定时",
    sleepTimer15: "15 分钟",
    sleepTimer30: "30 分钟",
    sleepTimer60: "60 分钟",
    sleepTimerChapterEnd: "本章结束停止",
    resumeListening: "继续听书？",
    resumeBtn: "继续",
    autoScrolling: "自动翻页中",
    searchPlaceholder: "搜索全书内容...",
    search: "搜索",
    searchCancel: "取消",
    searchingAll: "正在搜索全书内容...",
    searchChapterCount: "共 {n} 章，点击「取消」可中断",
    noSearchResults: "未找到匹配结果",
    searchFoundMatches: "找到 {count} 处匹配，分布在 {chapters} 个章节",
    searchTruncated: "仅展示前 {limit} 个匹配章节，请输入更精确的关键词",
    searchMatches: "{n} 处",
    searchHint: "输入关键词搜索全书内容",
    searchShortcut: "快捷键: S",
    copied: "已复制",
    exportHighlightsMarkdown: "导出 Markdown",
  },

  // Reader Toolbar
  readerToolbar: {
    single: "单页",
    double: "双页",
    webtoon: "长条",
    text: "文本",
    rtl: "右→左",
    ltr: "左→右",
    ttb: "上→下",
    dayMode: "日间",
    nightMode: "夜间",
    settings: "设置",
    autoPage: "自动翻页",
    autoPageStop: "停止翻页",
    bookmark: "书签",
    bookmarked: "已书签",
    more: "更多",
    moreInfo: "详情",
    fullscreen: "全屏",
    exitFullscreen: "退出全屏",
    realisticFlip: "超级仿真翻页",
    exitRealisticFlip: "关闭仿真翻页",
    realisticFlipDisabledNovel: "请在小说排版设置中选择仿真翻页",
    realisticFlipDisabledPdf: "PDF 暂不支持真实翻页",
    realisticFlipDisabledWebtoon: "长条模式暂不支持真实翻页",
    realisticFlipDisabledInsufficientPages: "页数不足",
    realisticFlipDisabledSmallScreen: "小屏设备暂不支持",
    realisticFlipDisabledReducedMotion: "系统已开启减少动态效果",
    gestureHint: "双击放大，双指缩放，放大后可拖拽移动",
  },

  // 书签面板
  readerBookmarks: {
    title: "书签列表",
    empty: "暂无书签",
    page: "第",
    remove: "删除书签",
  },

  // 阅读器选项面板
  readerOptions: {
    title: "阅读器选项",
    autoSaveHint: "选项自动保存",
    groupDisplay: "显示",
    groupAdvanced: "高级",
    groupBehavior: "行为",
    fitMode: "适应显示",
    fitContainer: "容器",
    fitWidth: "宽度",
    fitHeight: "高度",
    containerWidth: "容器宽度(像素或百分比)",
    containerWidthPlaceholder: "默认值为1200像素,或双页模式下为90%。",
    apply: "应用",
    pageRendering: "页面渲染",
    singlePage: "单页",
    doublePage: "双页",
    doubleCoverAlone: "封面单独显示",
    doubleCoverAloneDesc: "双页模式下首页单独显示（错页1页），用于对齐日漫见开页",
    doublePageNoGap: "双页贴合（去除中间缝）",
    doublePageNoGapDesc: "两页在屏幕中央贴合拼接，跨页大图观感更佳；关闭后两页各自居中、左右对称留白",
    readingDirection: "阅读方向",
    ltr: "从左到右",
    rtl: "从右到左",
    ttb: "从上到下",
    preloadCount: "预加载图片数量",
    header: "页码指示器",
    headerVisible: "可见",
    headerHidden: "隐藏",
    defaultOverlay: "默认显示档案覆盖层",
    defaultOverlayDesc: "每次打开新的阅读器页面时,这将显示带有缩略图的覆盖层。",
    enable: "启用",
    disable: "禁用",
    progressTracking: "进度跟踪",
    progressTrackingDesc: "禁用进度跟踪的话,每次打开阅读器时从第一页重新开始阅读。",

    autoPageInterval: "自动翻页间隔(秒)",
    autoPageIntervalDesc: "设为0则禁用，设置后可在工具栏启停",
    showTranslate: "页面翻译",
    showTranslateDesc: "显示页面翻译按钮，支持 AI 实时翻译漫画内容",
    showAIChat: "AI 助手",
    showAIChatDesc: "显示 AI 助手按钮，可以智能问答漫画内容",
    groupImageFilters: "图片滤镜",
    imageBrightness: "亮度",
    imageContrast: "对比度",
    imageGrayscale: "灰度",
    imageFilterReset: "重置滤镜",
    imageFilterPreset: "滤镜预设",
    presetDefault: "默认",
    presetNightOwl: "夜间护眼",
    presetMangaEnhance: "老漫画增强",
    presetBWEnhance: "黑白增强",
    presetCustom: "自定义",
    scopeLabel: "配置作用域",
    scopeGlobal: "全局默认",
    scopeSeries: "本系列",
    scopeComic: "仅本作",
    scopeHintGlobal: "修改将作为所有漫画的默认设置同步到云端",
    scopeHintSeries: "仅覆盖本系列的布局（单双页、方向、封面、无缝、适配），其余仍使用全局设置",
    scopeHintComic: "仅覆盖本作的布局（单双页、方向、封面、无缝、适配），其余仍使用全局设置",
    resetOverride: "恢复全局默认",
    overrideActive: "已覆盖",
  },

  // Duration formatting
  duration: {
    seconds: "{n}秒",
    minutes: "{m}分{s}秒",
    hours: "{h}小时{m}分",
    shortSeconds: "{n}s",
    shortMinutes: "{n}m",
    shortHours: "{n}h",
  },

  // Auth
  auth: {
    defaultSiteName: "弄文阅读",
    userMenu: "用户菜单",
    setupTitle: "创建管理员账户",
    setupDesc: "设置第一个管理员账户以开始使用",
    loginTitle: "登录",
    registerTitle: "创建账户",
    username: "用户名",
    password: "密码",
    nickname: "昵称 (可选)",
    login: "登录",
    register: "注册",
    logout: "退出登录",
    settings: "设置",
    createAccount: "创建账户",
    hasAccount: "已有账户？去登录",
    noAccount: "没有账户？去注册",
    registrationInviteOnly: "请联系管理员获取账号",
    registrationClosed: "注册已关闭",
    adminPasswordRecovery: "管理员忘记密码？",
    showPassword: "显示密码",
    hidePassword: "隐藏密码",
    loginSubtitle: "登录以继续你的阅读之旅",
    registerSubtitle: "注册一个新账户，开启专属书房",
    moodIdle: "今天想读点什么？",
    moodRegister: "开启你的阅读新篇章",
    moodSetup: "准备点亮第一座书房",
    moodUsername: "很高兴见到你",
    moodPasswordHidden: "悄悄输入密码中…",
    moodPasswordVisible: "偷看一眼密码",
    moodSubmitting: "正在推开书房大门…",
    moodError: "唔，再试一次吧",
    moodBoop1: "滴！书签已就位",
    moodBoop2: "翻开下一页吧",
    moodBoop3: "弄文陪你一起读",
    logoBoopHint: "点一点 Logo 试试",
  },

  // Metadata
  metadata: {
    searchPlaceholder: "搜索元数据...",
    search: "搜索",
    scanArchive: "从压缩包提取 ComicInfo.xml",
    scanNovel: "刮削小说元数据（EPUB 本地 + 在线搜索）",
    noResults: "未找到结果",
    apply: "应用",
    applied: "已应用",
    appliedFromArchive: "已从 ComicInfo.xml 应用元数据",
    appliedFromNovelScan: "小说元数据应用成功",
    noEpubMetadata: "未找到 EPUB 元数据或在线搜索结果",
    noComicInfo: "未找到 ComicInfo.xml",
    author: "作者",
    publisher: "出版社",
    year: "年份",
    description: "简介",
    genre: "类型",
    language: "语言",
    metadataSource: "数据来源",
    scrapeMetadata: "刮削元数据",
    selectSources: "选择数据源",
    sources: {
      anilist: "AniList (动漫列表)",
      anilist_novel: "AniList (轻小说)",
      bangumi: "Bangumi (番组计划)",
      bangumi_novel: "Bangumi (小说)",
      mangadex: "MangaDex (漫画索引)",
      mangaupdates: "MangaUpdates (漫画更新)",
      kitsu: "Kitsu (狐狸)",
      googlebooks: "Google Books (谷歌图书)",
      comicinfo: "ComicInfo (本地)",
      epub_opf: "EPUB OPF (本地)",
    },
    translateMetadata: "翻译元数据",
    translatingMetadata: "翻译中...",
    editMetadata: "编辑",
    editingMetadata: "编辑元数据",
    skipCover: "不替换书籍封面",
  },

  // Recommendations
  recommend: {
    title: "为你推荐",
    refresh: "刷新",
    seeMore: "查看更多",
    similar: "相似漫画",
    tagMatch: "标签匹配",
    genreMatch: "类型匹配",
    sameAuthor: "同一作者",
    highlyRated: "高评分",
    unread: "未读",
    similarTags: "相似标签",
    similarGenre: "相似类型",
    sameCategory: "同一分类",
    semanticMatch: "AI 语义匹配",
    aiReasonLoading: "正在生成 AI 推荐理由...",
    aiReasonGenerate: "AI 推荐理由",
    loadFailed: "推荐加载失败",
    noRecommendations: "暂无推荐",
  },

  // Navigation
  navigation: {
    home: "首页",
    library: "书库",
    favorites: "收藏",
    collections: "合集",
    recommendations: "推荐",
    history: "阅读历史",
    stats: "阅读统计",
    management: "管理工具",
    settings: "设置",
    desktopNav: "桌面导航",
    primaryNav: "主导航",
    mobileNav: "移动导航",
    lightMode: "浅色模式",
    darkMode: "深色模式",
    scanningLibrary: "正在扫描书库",
    scanLibrary: "扫描书库",
    switchLanguage: "切换语言",
    language: "语言",
  },

  // Settings
  settings: {
    title: "设置",
    ai: "AI",
    about: "关于",
    groupGeneral: "通用",
    groupData: "数据",
    aboutDesc: "版本与项目信息",
    aboutSlogan: "高性能自托管漫画 & 小说管理平台",
    aboutTechStack: "技术栈",
    groupPersonal: "个人",
    groupSite: "站点",
    groupLibraryAccess: "书库与权限",
    groupAutomation: "自动化",
    groupSystem: "系统",
    tabAccount: "我的账户",
    tabAccountDesc: "密码、昵称",
    tabReader: "阅读与显示",
    tabReaderDesc: "模式、方向、隐私、语言",
    tabTts: "听书语音",
    tabTtsDesc: "神经语音、多角色、试听",
    tabTtsDescAdmin: "神经语音、多角色、试听与服务配置",
    tabSite: "站点配置",
    tabSiteDesc: "名称、识别、元数据",
    tabLibraries: "书库管理",
    tabLibrariesDesc: "目录、权限、公开策略",
    tabUsers: "用户管理",
    tabUsersDesc: "账号、角色、注册策略",
    tabUserGroups: "权限组",
    tabUserGroupsDesc: "批量管理用户书库权限",
    tabAi: "AI 服务",
    tabAiDesc: "模型、连接与用量",
    tabScanRules: "扫描自动化",
    tabScanRulesDesc: "识别、归类与目录整理",
    tabDiagnostics: "系统诊断",
    tabDiagnosticsDesc: "环境检查、权限、工具",
    searchPlaceholder: "搜索设置项...",
    searchResults: "搜索结果",
    searchResultCount: "找到 {count} 个相关设置",
    noSearchResults: "未找到匹配的设置项",
    backToSettings: "返回设置",
    readerPrefsTitle: "阅读与显示",
    readerPrefsDesc: "这些个人偏好会保存到当前浏览器，并在修改后立即生效。",
    comicMode: "漫画默认阅读模式",
    comicModeDesc: "仅对漫画生效：选择单页、双页或长条滚动模式。",
    novelMode: "小说默认阅读模式",
    novelModeDesc: "仅对网页端小说生效，默认上下滚动（长条滚动），与手机 App 翻页方式互不覆盖。",
    novelScroll: "上下滚动（长条滚动，推荐）",
    novelSwipe: "左右翻页",
    novelRealistic: "仿真翻页",
    comicDirection: "漫画默认阅读方向",
    comicDirectionDesc: "仅对漫画生效：控制漫画翻页的主要阅读流向。",
    comicZoom: "漫画默认缩放模式",
    comicZoomDesc: "仅对漫画生效：决定打开漫画阅读器时的默认页面适配方式。",
    zoomFitWidth: "适应宽度",
    zoomFitHeight: "适应高度",
    zoomOriginal: "原始大小",
    pageFlipEffect: "超级仿真翻页",
    pageFlipEffectDesc: "支持单页卷曲与双页实体书摊开，移动端和桌面端均可实时跟手拖拽翻页（长条、PDF 与减少动态效果模式下自动回退）。",
    flipOff: "关闭",
    flipRealistic: "超级仿真翻页",
    pageFlipSound: "翻页纸张音效",
    pageFlipSoundDesc: "仿真翻页时播放实时合成的纸张摩擦与落页音效。",
    autoProgress: "自动保存阅读进度",
    autoProgressDesc: "跟踪并自动记录最后阅读位置，下次打开继续阅读。",
    displayLanguage: "界面语言",
    displayLanguageDesc: "只影响当前浏览器中的界面文字。",
    privacyMode: "隐私模式",
    privacyModeDesc: "在书库中模糊成人内容封面。",
    blurNsfw: "模糊成人封面",
    blurNsfwDesc: "匹配 R18 或 NSFW 标签的封面会被模糊。",
    resetDefaults: "恢复默认阅读器设置",
    confirmResetDefaults: "确认恢复默认设置",
    aboutUptime: "运行时间",
    aboutCurrentVersion: "当前版本",
    aboutChangelog: "更新日志",
    aboutChangelogDesc: "查看本版新功能与历次修复",
    aboutViewChangelog: "查看更新",
    aboutFeedback: "意见与 Bug 反馈",
    aboutFeedbackDesc: "遇到问题或有功能建议，欢迎通过邮件联系我们。",
    aboutSendEmail: "发送邮件",
    aboutQqGroup: "加入 QQ 群反馈",
    aboutQqGroupDesc: "扫码加入 nowen 开发群，也可搜索群号加入。",
    aboutQqGroupLabel: "QQ群：",
    aboutSponsor: "支持作者",
    aboutSponsorDesc: "如果这个项目对你有帮助，欢迎请作者喝杯咖啡 ☕",
    aboutShowSponsor: "展开赞赏码",
    aboutHideSponsor: "收起赞赏码",
    aboutWechatSponsor: "微信赞赏",
    aboutAlipaySponsor: "支付宝赞赏",
    aboutCommunityName: "Nowen 开源实验室",
    aboutCommunityDesc: "扫码关注公众号，获取 Nowen 最新动态。",
    aboutI18nLanguages: "简体中文 / 繁體中文 / 日本語 / English",
    aboutWebsite: "Nowen 官网",
    aboutOfficialX: "官方 X",
    aboutContributors: "贡献者",
    aboutContributorsDesc: "感谢每一位参与项目共建的开发者",
    aboutContributorsViewAll: "全部贡献者",
  },

  download: {
    navTitle: "客户端下载",
    navDesc: "移动端、桌面端与 Docker 部署",
    title: "客户端下载",
    subtitle: "获取各平台原生客户端安装包，支持 GitHub 官方直连与加速源切换。",
    latestVersion: "最新版本",
    viewOnGithub: "在 GitHub 查看完整 Release",
    refresh: "刷新",
    mirrorLabel: "下载源",
    githubDirect: "GitHub 官方",
    proxyTip: "所有安装包均来自 GitHub 官方 Releases；国内访问较慢时，可切换加速下载源或复制链接下载。",
    btnDownload: "下载",
    btnAccelerated: "加速下载",
    originalLink: "原始链接",
    copyLink: "复制链接",
    copy: "复制",
    copied: "已复制",
    copyFailed: "请手动复制链接",
    currentDeviceBadge: "当前设备",
    recommendedBadge: "推荐",
    filterAll: "全部平台",
    unavailable: "无法获取最新版本信息",
    openGithubManually: "前往 GitHub Releases 手动选择",
    noAssets: "本次发布没有可用的客户端安装包，请前往 GitHub Releases 查看。",
    dockerTitle: "Docker 一键部署",
    dockerDesc: "在自己的服务器或 NAS 上快速启动一个实例。启动后访问 http://<host>:6680 完成首次配置。",
    dockerCnTip: "提示：国内拉取 Docker Hub 较慢时，可配置容器镜像加速或改用 docker-compose.prod.yml 部署。",
    platform: {
      android: "Android",
      ios: "iOS",
      windows: "Windows",
      macos: "macOS",
      linux: "Linux",
      nas: "NAS 应用包",
      other: "其他",
    },
    asset: {
      "android-arm64": "Android APK (arm64-v8a · 主流设备)",
      "android-armv7": "Android APK (armeabi-v7a · 32位旧设备)",
      "android-x86_64": "Android APK (x86_64 · 模拟器/平板)",
      android: "Android 通用安装包 (.apk)",
      "android-aab": "Android App Bundle (.aab)",
      ios: "iOS 安装包",
      "win-setup": "Windows 安装版",
      "win-portable": "Windows 便携版",
      "mac-arm64": "Apple Silicon (arm64)",
      "mac-x64": "Intel (x64)",
      mac: "macOS 安装包",
      "linux-app": "AppImage",
      "linux-deb": "Debian / Ubuntu (.deb)",
      "linux-rpm": "RHEL / Fedora (.rpm)",
      "linux-tar": "Linux 压缩包 (tar.gz)",
      fpk: "飞牛 NAS (.fpk)",
      upk: "绿联 NAS (.upk)",
      other: "其他安装包",
    },
  },

  ecosystem: {
    title: "弄文生态",
    navDescription: "笔记、影视、书签与小程序",
    introduction: "自托管笔记、家庭影库和个人导航，也可以在微信里打开弄文小程序。",
    website: "项目主页",
    repository: "GitHub 仓库",
    note: {
      name: "弄文笔记",
      description: "自托管笔记和知识库，支持 Markdown、附件管理与多设备同步。",
    },
    video: {
      name: "弄文影视",
      description: "自托管家庭媒体中心，支持影视元数据识别、硬件转码和在线播放。",
    },
    bookmarks: {
      name: "弄文书签",
      description: "把常用网站和书签集中在一个导航页，并实时查看设备状态。",
    },
    miniProgram: {
      title: "微信小程序",
      instructions: "用微信扫一扫，或在微信搜一搜输入名称。",
      qrLabel: "NOWEN弄文小程序码",
      zoom: "放大小程序码",
      copy: "复制名称",
      copied: "名称已复制",
      copyFailed: "请手动选择并复制名称。",
    },
  },

  // Error Logs
  errorLogs: {
    tab: "日志",
    title: "错误日志",
    autoRefresh: "自动刷新（每5秒）",
    refresh: "刷新",
    clear: "清空日志",
    confirmClear: "确定要清空所有错误日志吗？",
    statistics: "统计概览",
    statusDistribution: "状态码分布",
    topPaths: "高频错误路径",
    filtering: "过滤中",
    loading: "加载中...",
    noLogs: "暂无错误日志",
    noLogsHint: "当接口返回 4xx/5xx 错误时会自动记录",
    pageInfo: "第 {page} / {total} 页",
    prevPage: "上一页",
    nextPage: "下一页",
    export: "导出日志",
    exportJSON: "导出 JSON",
    exportCSV: "导出 CSV",
    exporting: "导出中...",
  },

  // Site Settings
  siteSettings: {
    tab: "站点",
    title: "站点设置",
    siteName: "站点名称",
    siteNameDesc: "显示在浏览器标题栏中的名称",
    siteIcon: "站点图标",
    siteIconDesc: "上传自定义站点图标，支持 PNG、JPG、WebP 格式，最大 2MB",
    iconTypeError: "不支持的文件格式，请上传 PNG、JPG 或 WebP 格式的图标",
    iconSizeError: "图标文件大小不能超过 2MB",
    uploadIcon: "上传图标",
    uploading: "上传中...",
    resetIcon: "恢复默认",
    iconSaved: "图标保存成功",
    comicsDir: "漫画库目录",
    comicsDirDesc: "存放漫画压缩包的路径，修改后需重启服务生效",
    comicsDirsMergedDesc: "所有目录都会被扫描。第一个为主目录（用于上传），修改后需重启生效",
    primaryDir: "主目录",
    extraDirs: "额外漫画目录（Docker / NAS）",
    extraDirsDesc: "挂载多个目录用于 Docker 或 NAS，所有目录都会被扫描",
    extraDirPlaceholder: "/mnt/nas/comics 或 /data/manga",
    novelsDir: "电子书目录",
    novelsDirDesc: "独立的电子书文件存放路径，与漫画目录分离管理。支持 EPUB/MOBI/AZW3/TXT 等格式，修改后需重启生效",
    extraNovelDirPlaceholder: "/mnt/nas/ebooks 或 /data/novels",
    browseDir: "浏览目录",
    selectDir: "选择此目录",
    parentDir: "上级目录",
    emptyDir: "此目录下没有子目录",
    browseDirTitle: "选择文件夹",
    currentPath: "当前路径",
    browseError: "无法读取目录",
    permissionFixTitle: "💡 如何获取权限：",
    thumbnailSize: "缩略图尺寸",
    width: "宽度",
    height: "高度",
    thumbnailDesc: "封面缩略图尺寸（像素），修改后需清除缩略图缓存",
    thumbManage: "缩略图管理",
    thumbTotal: "总数",
    thumbExisting: "已缓存",
    thumbMissing: "缺失",
    thumbGenerateMissing: "生成缺失的缩略图",
    thumbRegenerateAll: "重新生成所有缩略图",
    thumbGenerated: "已生成 {count} 个缩略图",
    thumbRegenerated: "已重新生成 {count} 个缩略图",
    cacheManage: "缓存管理",
    clearThumbnails: "清除缩略图缓存",
    clearSearch: "重置搜索缓存",
    cacheDesc: "清除缓存数据以释放磁盘空间或修复显示问题",
    cleanupInvalid: "清理无效漫画",
    cleanupInvalidDesc: "删除数据库中源文件已不存在的漫画记录，修复 404/500 错误",
    cleanupInvalidBtn: "扫描并清理",
    cleanupRunning: "正在扫描...",
    cleanupDone: "清理完成：已移除 {count} 条无效记录",
    batchMetadata: "批量获取元数据",
    batchMetadataDesc: "自动从在线源（AniList、Bangumi 等）获取所有漫画的元数据",
    batchMissing: "仅获取缺失的元数据",
    batchAll: "重新获取所有元数据",
    batchComplete: "批量元数据获取完成",
    batchSuccess: "成功",
    batchFailed: "失败",
    batchSkipped: "跳过",
    batchTranslateMetadata: "批量翻译元数据",
    batchTranslateMetadataDesc: "将所有漫画的元数据（标题、简介、类型、合集名）翻译为当前语言",
    startBatchTranslate: "开始翻译",
    batchTranslateComplete: "批量翻译完成",
    pageSize: "每页数量",
    pageSizeDesc: "首页每页显示的漫画数量",
    language: "语言",
    langAuto: "自动检测",
    theme: "主题",
    themeDark: "深色",
    themeLight: "浅色",
    themeSystem: "跟随系统",
    defaultReadingMode: "默认阅读模式",
    defaultReadingModeDesc: "进入漫画阅读器时默认使用的翻页模式",
    modeSingle: "单页模式",
    modeDouble: "双页模式",
    modeWebtoon: "长条滚动",
    saved: "已保存",
    restartHint: "部分设置需要重启后生效",
    scraperEnabled: "启用内容刮削",
    scraperEnabledDesc: "开启后允许系统从在线数据源（AniList、Bangumi 等）自动获取封面、简介、标签等元数据。关闭时所有自动内容获取和更新操作将被禁止。",
    ebookTypeAutoDetect: "电子书类型识别策略",
    ebookTypeAutoDetectDesc: "EPUB/MOBI/AZW3 文件可能既是图文教材也可能是漫画。该选项决定系统如何判断它们是漫画还是小说。",
    ebookDetectComicsOnly: "仅漫画目录里的电子书做内容识别（推荐）",
    ebookDetectComicsOnlyDesc: "放在小说目录里的文件一律视为小说，避免图文教材被误判为漫画。",
    ebookDetectOff: "完全按目录区分",
    ebookDetectOffDesc: "严格按文件所在目录决定类型，不做任何内容分析。最快也最可控。",
    ebookDetectAll: "对所有电子书都做内容识别（旧版行为）",
    ebookDetectAllDesc: "无论文件位于哪个目录，只要图片占比高就归类为漫画。可能将图文教材误判为漫画。",
  },

  // AI
  ai: {
    title: "AI 功能",
    cloudAI: "云端 AI",
    provider: "服务商",
    compatible: "兼容 API",
    model: "模型",
    testConnection: "测试连接",
    testing: "测试中...",
    connectionSuccess: "连接成功",
    connectionFailed: "连接失败",
    saving: "保存中...",
    saveSettings: "保存设置",
    internationalProviders: "国际服务商",
    chinaProviders: "国内服务商",
    customProvider: "自定义",
    visionSupported: "支持视觉分析（封面识别）",
    textOnly: "仅支持文本（无封面分析）",
    presetModels: "预设模型",
    fetchModels: "拉取模型",
    manualInput: "手动填写",
    manualModelPlaceholder: "输入模型名称，如 gpt-4o",
    modelsFetched: "已拉取 {count} 个模型",
    noModelsFound: "未找到可用模型",
    // Phase 0 新增
    maxTokens: "最大输出 Token",
    maxTokensHint: "AI 单次回复的最大 token 数（默认 2000）",
    maxRetries: "失败重试次数",
    maxRetriesHint: "API 调用失败时自动重试的次数（0-5）",
    advancedSettings: "高级设置",
    usage: "使用量统计",
    totalCalls: "总调用次数",
    successCalls: "成功",
    failedCalls: "失败",
    totalTokens: "总 Token 消耗",
    promptTokens: "输入 Token",
    outputTokens: "输出 Token",
    avgDuration: "平均耗时",
    resetUsage: "重置统计",
    resetUsageConfirm: "确定要重置 AI 使用量统计吗？",
    noUsageData: "暂无使用记录",
    scenario: "场景",
    recentCalls: "最近调用",
    duration: "耗时",
    // 本地模型
    localAI: "本地模型 (llama.cpp)",
    localRunning: "运行中",
    localStopped: "已停止",
    llamaServerPath: "llama-server 路径",
    modelPath: "模型文件",
    startLocal: "启动",
    stopLocal: "停止",
    testLocal: "测试",
    localAdvanced: "高级设置",
    localPort: "端口",
    contextSize: "上下文大小",
    threads: "CPU 线程",
    gpuLayers: "GPU 层数",
  },

  // Duplicates
  duplicates: {
    title: "重复检测",
    detect: "检测重复",
    detecting: "检测中...",
    noDuplicates: "没有发现重复的漫画",
    foundGroups: "发现 {count} 组重复",
    sameFile: "文件内容完全相同",
    sameSize: "文件大小和页数相同",
    sameName: "标题相似",
    partialHash: "部分哈希匹配",
    fuzzyName: "模糊标题匹配",
    fileSize: "大小",
    pageCount: "页数",
    addedAt: "添加时间",
    keepThis: "保留",
    deleteThis: "删除",
    close: "关闭",
    confirmDelete: "确认删除",
    confirmDeleteMsg: "确定要删除「{title}」吗？此操作将同时删除磁盘上的文件，不可撤销。",
    keepSelected: "保留选中项",
    deleteAllDuplicates: "一键删除重复",
    deletingAll: "批量删除中...",
    confirmDeleteAll: "确认批量删除",
    confirmDeleteAllMsg: "将删除 {count} 个重复文件（每组保留选中的一个），此操作不可撤销。",
    deletedCount: "已删除 {count} 个文件",
    selectToKeep: "点击选择要保留的项",
    confidence: "置信度",
    details: "详情",
    compareCover: "封面对比",
    filterAll: "所有类型",
  },

  // 继续阅读
  continueReading: {
    title: "继续阅读",
    justNow: "刚刚",
    minutesAgo: "分钟前",
    hoursAgo: "小时前",
    daysAgo: "天前",
    chapter: "第",
    chapterUnit: "章",
    pageUnit: "页",
    collapse: "收起",
    expand: "展开",
  },

  // Dashboard 首页
  dashboard: {
    title: "首页",
    readingOverview: "阅读概览",
    continueReading: "继续阅读",
    continueSubtitle: "继续上次的阅读",
    recentlyAdded: "最近添加",
    continueAction: "继续阅读",
    previousBook: "上一本",
    nextBook: "下一本",
    selectBook: "选择封面",
    allLibrary: "全部书库",
    viewAll: "查看全部",
    libraryOverview: "书库概览",
    totalItems: "总内容",
    unread: "未读",
    browseLibrary: "浏览全部书库",
    randomPick: "随机盲盒",
    shuffle: "换一个",
    pages: "页",
    emptyRecentlyAdded: "暂无最近添加的内容",
    uploadFile: "上传文件",
    enterLibrary: "进入全部书库",
    server: "服务器",
    running: "运行中",
    cores: "核心",
    memory: "内存",
    goroutines: "协程",
    platform: "平台",
    database: "数据库",
    version: "版本",
  },

  // 移动端导航
  mobileNav: {
    library: "书库",
    stats: "统计",
  },

  // 增强统计
  statsEnhanced: {
    streak: "连续阅读",
    days: "天",
    longest: "最长",
    today: "今日",
    thisWeek: "本周",
    speed: "速度",
    pagesPerHour: "页/时",
    tabOverview: "概览",
    tabDaily: "每日",
    tabMonthly: "月度",
    tabGenre: "类型",
    dailyChart: "近 90 天阅读时长",
    monthlyTrend: "月度趋势",
    genrePreference: "类型偏好",
    sessionsUnit: "次",
    comicsUnit: "本",
    aiInsight: "AI 阅读洞察",
    aiInsightGenerating: "正在生成洞察报告...",
    aiInsightError: "生成失败",
    aiInsightEmpty: "暂无足够数据生成洞察",
  },

  // 内容类型 Tab
  contentTab: {
    all: "全部",
    comic: "漫画",
    novel: "小说",
  },

  // 数据导出
  dataExport: {
    title: "导出",
    jsonFull: "JSON 完整备份",
    csvComics: "CSV 漫画库",
    csvSessions: "CSV 阅读记录",
    uploadFiles: "上传文件",
    scanDirs: "扫描目录",
    clearFilters: "清除筛选条件",
  },

  // 阅读目标
  readingGoal: {
    title: "阅读目标",
    daily: "每日目标",
    weekly: "每周目标",
    minutes: "分钟",
    books: "本",
    setGoal: "设定目标",
    achieved: "目标已达成！",
    editGoal: "编辑",
    deleteGoal: "删除",
  },

  // 漫画合集
  comicGroup: {
    title: "漫画合集管理",
    groups: "合集",
    createGroup: "创建合集",
    editGroup: "编辑合集",
    deleteGroup: "删除合集",
    groupName: "合集名称",
    groupNamePlaceholder: "输入合集名称...",
    addToGroup: "加入合集",
    removeFromGroup: "从合集移除",
    volumes: "卷",
    totalPages: "总页数",
    totalReadTime: "总阅读时长",
autoDetect: "智能合集",
    autoDetecting: "正在检测...",
    autoDetectDesc: "自动识别可合并的同合集漫画",
    foundSuggestions: "发现 {count} 个可合并的合集",
    noSuggestions: "未发现可合并的合集",
    createAll: "全部创建",
    createSelected: "创建选中",
    created: "已创建 {count} 个合集",
    confirmDelete: "确认删除合集",
    confirmDeleteMsg: "确定要删除合集「{name}」吗？合集内的漫画不会被删除。",
    emptyGroup: "此合集还没有漫画",
    mergeSelected: "合并为合集",
    viewGroup: "查看合集",
    backToLibrary: "返回书库",
    continueReading: "继续阅读",
    volumeIndex: "第 {index} 卷",
    dragToReorder: "拖拽排序",
    noGroups: "还没有合集",
    noGroupsHint: "可以选中多本漫画后合并为合集，或使用智能合集自动发现同合集漫画",
    aiEnhanceDetect: "智能 + AI 检测",
    aiDetecting: "AI 深度分析中...",
    searchComicHint: "输入关键词搜索漫画",
    searchGroupHint: "搜索合集...",
    noMatchGroup: "无匹配合集",
    deleteSuccess: "合集已删除",
    // 合集元数据
    seriesInfo: "合集信息",
    author: "作者",
    publisher: "出版商",
    year: "年份",
    language: "语言",
    genre: "类型",
    status: "状态",
    description: "简介",
    tags: "标签",
    editMetadata: "编辑元数据",
    inheritMetadata: "从首卷继承",
    inheritMetadataDesc: "从合集第一本漫画继承元数据",
    inheritSuccess: "元数据继承成功",
    inheritToVolumes: "继承到所有卷",
    inheritToVolumesDesc: "将首卷的元数据继承到合集中所有卷",
    inheritToVolumesSuccess: "元数据已继承到所有卷",
    inheritPreviewTitle: "继承预览",
    inheritSource: "数据来源（首卷）",
    groupLevelChanges: "合集级别变更",
    volumeLevelChanges: "卷级别变更",
    affectedVolumes: "{count} 卷将受影响",
    noChangesNeeded: "所有字段已填充，无需继承",
    inheritNote: "注意：仅填充为空的字段，不会覆盖已有数据。继承后可在各卷详情页手动调整。",
    confirmInherit: "确认继承",
    autoInheritMetadata: "自动继承首卷元数据",
    autoInheritMetadataDesc: "创建合集后自动将首卷的作者、出版商等信息继承到合集",
    saveSuccess: "元数据保存成功",
    statusOngoing: "连载中",
    statusCompleted: "已完结",
    statusHiatus: "休刊中",
    // 标签管理
    syncTagsToVolumes: "同步到所有卷",
    syncTagsSuccess: "标签同步成功",
    addTagPlaceholder: "添加标签（多个用逗号分隔）",
    tagAutoSyncHint: "添加/删除标签时自动同步到合集内所有卷",
    tagFromSeries: "合集",
    tagExcluded: "已排除",
    scrapeMetadata: "刮削元数据",
    scrapeMetadataDesc: "从在线数据库搜索并获取合集信息，支持 AI 智能识别",
    scrapeApplySuccess: "元数据应用成功",
    // AI 标签建议
    aiSuggestTags: "AI 标签",
    aiSuggestTagsLoading: "AI 分析中...",
    aiSuggestTagsTitle: "AI 建议标签",
    aiAddSelected: "添加选中",
    aiAddAll: "全部添加",
    aiSuggestTagsSuccess: "已添加 {count} 个 AI 建议标签",
    aiSuggestTagsEmpty: "AI 未生成新标签建议",
    aiNotConfigured: "请先在设置中配置 AI",
  },

  // 合集管理页面
  collections: {
    title: "合集管理",
    navTitle: "合集",
    loading: "加载中...",
    refresh: "刷新",
    filterAll: "全部",
    filterComic: "漫画",
    filterNovel: "小说",
    sortByName: "按名称",
    sortByCount: "按作品数",
    sortByUpdated: "按更新时间",
    sortByCreated: "按创建时间",
    works: "部作品",
    emptyTitle: "还没有合集",
    emptyHint: "使用智能合集自动发现同合集作品，或手动创建合集来整理你的书库",
    emptySearchHint: "尝试其他关键词或清除搜索",
    createTitle: "新建合集",
    viewDetail: "查看详情",
    // 批量操作
    batchMode: "批量管理",
    batchModeExit: "退出批量",
    selectAll: "全选",
    deselectAll: "取消全选",
    selectedCount: "已选 {count} 个",
    batchDelete: "批量删除",
    batchMerge: "合并",
    batchExport: "导出",
    batchDeleteConfirm: "确认批量删除",
    batchDeleteMsg: "确定要删除选中的 {count} 个合集吗？合集内的作品不会被删除。",
    batchDeleteSuccess: "成功删除 {count} 个合集",
    mergeTitle: "合并合集",
    mergeHint: "将选中的 {count} 个合集合并为一个新合集",
    mergeNameLabel: "合并后的名称",
    mergeNamePlaceholder: "输入新合集名称...",
    mergeSuccess: "合集已合并",
    mergeNeedTwo: "至少需要选择两个合集才能合并",
    exportSuccess: "导出成功",
    exportFailed: "导出失败",
    totalWorks: "共 {count} 部作品",
    // 分页
    firstPage: "首页",
    prevPage: "上一页",
    nextPage: "下一页",
    lastPage: "末页",
    goToPage: "跳转",
    pageInputPlaceholder: "页码",
    totalCollections: "共 {count} 个合集",
  },

  // 合集导航
  series: {
    nextVolume: "下一卷",
    prevVolume: "上一卷",
    volumes: "卷",
  },

  // 元数据刮削页面
  scraper: {
    title: "元数据刮削",
    subtitle: "自动获取封面、简介、标签等信息",
    statsTotal: "总计",
    statsWithMeta: "已获取",
    statsMissing: "缺失",
    completionRate: "元数据完成度",
    operationTitle: "刮削操作",
    modeLabel: "刮削模式",
    modeStandard: "标准刮削",
    modeStandardDesc: "从 AniList、Bangumi 等在线源搜索并匹配元数据",
    modeAI: "AI 智能刮削",
    modeAIDesc: "AI 内容识别 → 在线搜索 → AI 补全，多级回退",
    scopeLabel: "刮削范围",
    scopeMissing: "仅缺失",
    scopeAll: "全部重刮",
    startBtn: "开始刮削",
    stopBtn: "停止刮削",
    refreshStats: "刷新统计",
    progressTitle: "刮削进度",
    progressDone: "刮削完成",
    progressRemaining: "剩余",
    stepRecognize: "AI 识别漫画内容...",
    stepParse: "AI 解析文件名...",
    stepSearch: "在线搜索元数据...",
    stepApply: "应用元数据...",
    stepAIComplete: "AI 智能补全...",
    stepProcessing: "处理中...",
    resultSuccess: "成功",
    resultFailed: "失败",
    resultTotal: "总数",
    resultListTitle: "处理结果",
    emptyTitle: "开始为你的书库获取元数据",
    emptyDesc: "选择刮削模式和范围后，点击「开始刮削」自动从在线数据源获取封面、简介、标签等信息。AI 模式可智能识别漫画内容提高匹配率。",
    navEntry: "元数据刮削",
    navDisabledBadge: "未启用",
    navDisabledTip: "内容刮削功能当前已关闭，点击前往设置页开启",
    updateTitleLabel: "同时更新书名",
    updateTitleDesc: "开启后会用元数据源中的标题替换当前书名（如文件名等）",
    skipCoverLabel: "不替换书籍封面",
    skipCoverDesc: "开启后刮削时不会替换现有封面（适用于资源封面与刮削源不一致的情况）",
    skipCover: "不替换书籍封面",
    tabScrape: "刮削",
    tabLibrary: "书库管理",
    libSearchPlaceholder: "搜索书名、文件名...",
    libFilterLabel: "筛选",
    libFilterAll: "全部",
    libFilterMissing: "缺失元数据",
    libFilterWith: "已有元数据",
    libTypeAll: "全部类型",
    libTypeComic: "漫画",
    libTypeNovel: "小说",
    libSelectAll: "全选当页",
    libDeselectAll: "取消全选",
    libSelected: "已选",
    libItems: "项",
    libScrapeSelected: "刮削选中",
    libClearMeta: "清除元数据",
    libCancel: "取消",
    libEmpty: "没有找到匹配的内容",
    libNoMeta: "缺失",
    libTotalItems: "共",
    detailTitle: "书籍详情",
    detailNoMeta: "缺失元数据",
    detailSearchTitle: "精准刮削",
    detailSearchDesc: "搜索在线数据源，选择最匹配的结果应用到此书",
    modeStandardShort: "在线源搜索匹配",
    modeAIShort: "AI识别+搜索+补全",
    aiNotConfiguredHint: "请先在设置中配置AI服务",
    aiNotConfiguredShort: "需配置AI",
    rightPanelHint: "点击左侧书籍查看详情",
    rightPanelDesc: "选择一本书查看元数据详情并进行精准刮削，或使用上方批量操作对全库/选中项统一刮削",
    paginationPerPage: "每页",
    paginationUnit: "条",
    paginationFirst: "首页",
    paginationLast: "末页",
    paginationGoto: "跳至",
    paginationPage: "页",
    editTitleHint: "点击编辑书名",
    saveTitle: "保存",
    cancelEdit: "取消",
    deleteTag: "删除标签",
    batchEditBtn: "批量命名",
    batchEditTitle: "批量编辑名称",
    batchEditList: "名称编辑",
    batchEditChanged: "项已修改",
    batchEditUndo: "还原全部",
    batchEditOldName: "原名",
    batchEditSaving: "保存中...",
    batchEditSaveBtn: "保存",
    batchEditSaved: "保存完成",
    aiRenameTitle: "AI 智能命名",
    aiRenameDesc: "输入命名需求，AI会为所有选中书籍生成合适的名称",
    aiRenamePlaceholder: "例如：提取纯净书名、去除方括号标记、格式统一为「作者 - 书名」...",
    aiRenameBtn: "AI 生成名称",
    aiRenameLoading: "AI 生成中...",
    applyAllTitle: "一键应用相同名称",
    applyAllPlaceholder: "输入统一名称...",
    applyBtn: "应用",
    sortBy: "排序",
    sortByTitle: "名称",
    sortByFileSize: "大小",
    sortByUpdatedAt: "更新时间",
    sortByMetaStatus: "刮削状态",
    // AI 聊天面板
    aiChatTitle: "AI 刮削助手",
    aiChatSubtitle: "智能对话 · 指令控制",
    aiChatPlaceholder: "输入问题或指令，如「刮削所有缺失元数据的书」...",
    aiChatSend: "发送",
    aiChatClear: "清空对话",
    aiChatClose: "关闭",
    aiChatEmpty: "你好！我是你的刮削助手 🤖",
    aiChatEmptyDesc: "你可以问我关于元数据刮削的问题，或者直接用自然语言下指令。试试看吧！",
    aiChatQuickScrapeAll: "刮削缺失项",
    aiChatQuickSetAI: "切换AI模式",
    aiChatQuickStats: "查看统计",
    aiChatQuickHelp: "使用帮助",
    aiChatQuickSelectAll: "全选当页",
    aiChatQuickFilter: "筛选缺失",
    aiChatCmdSuccess: "✅ 指令执行成功",
    aiChatCmdFailed: "❌ 指令执行失败",
    aiChatStopped: "已中断",
    aiChatBtnLabel: "AI 助手",
    // 引导教程系统
    guideWelcomeTitle: "欢迎使用元数据刮削",
    guideWelcomeDesc: "这个功能可以帮你自动从在线数据源获取漫画/小说的封面、简介、标签等信息。让我带你快速了解如何使用！",
    guideFilterTitle: "筛选与搜索",
    guideFilterDesc: "在这里可以按状态（缺失/已有）、类型（漫画/小说）筛选书籍，还可以通过关键词搜索。排序功能帮你快速定位目标。",
    guideFilterAction: "试试点击「缺失」按钮筛选出需要刮削的书籍",
    guideListTitle: "书籍列表",
    guideListDesc: "左侧列表展示了你书库中的所有书籍。绿色✓表示已有元数据，黄色⚠表示缺失。点击任意书籍可查看详情。",
    guideListAction: "点击一本书查看其元数据详情",
    guideSelectTitle: "批量操作",
    guideSelectDesc: "勾选书籍后可以进行批量操作：批量刮削、批量命名（支持AI智能命名）、清除元数据等。全选/取消全选可快速切换。",
    guideSelectAction: "试试全选当前页的书籍",
    guideScrapeTitle: "刮削控制面板",
    guideScrapeDesc: "在右侧面板可以设置刮削模式（标准/AI智能）和范围（仅缺失/全部）。AI模式会先通过封面和内页智能识别漫画内容，再搜索匹配，最后AI补全缺失信息。",
    guideScrapeAction: "选择刮削模式后点击「开始刮削」",
    guideAIChatTitle: "AI 刮削助手",
    guideAIChatDesc: "点击这个按钮打开AI助手，你可以用自然语言控制刮削操作，比如说「帮我刮削所有缺失元数据的书」、「切换到AI模式」等。",
    guideAIChatAction: "试试打开AI助手并输入指令",
    guideNext: "下一步",
    guidePrev: "上一步",
    guideSkip: "跳过教程",
    guideFinish: "完成",
    guideStepOf: "步骤 {current}/{total}",
    guideRestartBtn: "重新引导",
    // 帮助面板
    helpTitle: "帮助中心",
    helpSearchPlaceholder: "搜索帮助文档...",
    helpNoResults: "没有找到匹配的帮助内容",
    helpFaqTitle: "常见问题",
    helpTipsTitle: "使用技巧",
    helpTroubleshootTitle: "故障排除",
    helpFaq1Q: "什么是元数据刮削？",
    helpFaq1A: "元数据刮削是从在线数据源（如AniList、Bangumi等）自动获取漫画/小说的封面、简介、作者、标签等信息的过程。这样你的书库看起来更整洁专业。",
    helpFaq2Q: "标准模式和AI模式有什么区别？",
    helpFaq2A: "标准模式直接用书名搜索在线数据源匹配；AI模式会先通过封面和内页图片智能识别漫画内容（不依赖文件名），再搜索匹配，最后用AI补全缺失字段，匹配率更高。",
    helpFaq3Q: "刮削失败怎么办？",
    helpFaq3A: "可以尝试：1）修改书名使其更接近正式名称；2）使用精准刮削手动搜索；3）切换到AI模式重试；4）检查网络连接是否正常。",
    helpFaq4Q: "可以只刮削部分书籍吗？",
    helpFaq4A: "可以！勾选想刮削的书籍，然后点击「刮削选中」。也可以在筛选栏中选择「缺失」只显示需要刮削的书，再点全选后批量刮削。",
    helpFaq5Q: "如何编辑错误的元数据？",
    helpFaq5A: "点击书籍进入详情面板，可以编辑书名和删除标签。使用「精准刮削」搜索正确的元数据重新应用。也可以用批量命名修改多本书的名称。",
    helpTip1: "💡 使用AI模式刮削时，先确保在设置中配置了AI服务",
    helpTip2: "💡 AI 智能刮削通过分析封面和内页识别漫画，无需依赖文件名，识别率更高",
    helpTip3: "💡 通过AI助手可以用自然语言控制操作，比如「刮削所有缺失的」",
    helpTip4: "💡 点击书籍封面可查看详情并进行精准刮削",
    helpTip5: "💡 排序功能可以按刮削状态排序，快速找到缺失元数据的书",
    helpTrouble1Q: "刮削一直显示失败",
    helpTrouble1A: "请检查：1）网络连接是否正常；2）AniList/Bangumi等在线源是否可访问；3）书名是否包含过多特殊字符。尝试简化书名后重试。",
    helpTrouble2Q: "AI模式不可用",
    helpTrouble2A: "需要先在「设置 → AI」中配置云端AI服务（如OpenAI、通义千问等）并测试连接成功后才能使用AI相关功能。",
    helpTrouble3Q: "刮削结果不准确",
    helpTrouble3A: "1）使用精准刮削手动搜索正确条目；2）修改书名更接近正式名称；3）试试不同的在线数据源；4）使用AI模式自动清洗书名再搜索。",

    // 合集管理
    collectionTitle: "合集管理",
    collectionDesc: "管理漫画合集与元数据关联",
    collectionEmpty: "暂无合集",
    collectionEmptyHint: "可通过智能检测自动发现合集，或手动创建合集",
    collectionCreate: "创建合集",
    collectionCreatePlaceholder: "输入合集名称...",
    collectionAutoDetect: "智能检测",
    collectionAutoDetectDesc: "自动识别可合并的合集漫画",
    collectionAutoEmpty: "未发现可合并的合集",
    collectionAutoApplyAll: "全部创建",
    collectionAutoApplySelected: "创建选中",
    collectionSuggestions: "检测到的合集",
    collectionItemCount: "{count} 本",
    collectionEdit: "编辑",
    collectionDelete: "删除",
    collectionDeleteConfirm: "确定要删除合集「{name}」吗？（不会删除漫画文件本身）",
    collectionAddSelected: "加入合集",
    collectionAddToGroup: "添加到合集",
    collectionAddToNew: "创建新合集并添加",
    collectionRemoveItem: "从合集移除",
    collectionReorder: "排序",
    collectionBack: "返回列表",
    collectionScrapeAll: "刮削整个合集",
    collectionMoveUp: "上移",
    collectionMoveDown: "下移",
    collectionNoName: "请输入合集名称",
    collectionCreated: "合集已创建",
    collectionUpdated: "合集已更新",
    collectionDeleted: "合集已删除",
    collectionItemAdded: "已添加到合集",
    collectionItemRemoved: "已从合集移除",
  },
  dataQa: {
    // Header
    title: "数据巡检",
    refresh: "刷新",
    // Summary cards
    totalIssues: "问题总数",
    p1Label: "P1",
    p2Label: "P2",
    p3Label: "P3",
    autoFixable: "可自动修复",
    // Filters
    filters: "筛选",
    issueType: "问题类型",
    severity: "严重性",
    autoFixableFilter: "可自动修复",
    entityType: "实体类型",
    searchPlaceholder: "搜索问题...",
    all: "全部",
    onlyAutoFixable: "仅可自动修复",
    notAutoFixable: "不可自动修复",
    // Actions
    dryRunPreview: "Dry-run 预览",
    executeFix: "执行修复",
    pageCountRescan: "页数重扫",
    // Confirm dialog
    confirmFix: "确认修复",
    confirmFixMessage: "此操作将修改数据库。受影响的记录将被更新或删除。此操作是幂等且安全的，但请确保您有备份。",
    cancel: "取消",
    confirmExecute: "确认执行",
    // Issue list
    scanning: "扫描中...",
    noIssues: "未发现问题",
    autoFixBadge: "自动修复",
    currentLabel: "当前值：",
    expectedLabel: "预期值：",
    idLabel: "ID：",
    // Result panels
    previewResult: "预览结果",
    skipped: "已跳过：",
    fixResult: "修复结果",
    executed: "已执行",
    errors: "错误",
    rescanTitle: "页数重扫",
    comicsQueued: "本漫画已加入后台扫描队列",
    // Issue type display names
    pageCountZero: "页数为零",
    pageCountNegative: "页数为负",
    sessionOrphan: "孤儿会话",
    sessionZeroDuration: "零时长会话",
    totalTimeZero: "总阅读时长为零",
    ucsTotalTimeZero: "用户状态阅读时长为零",
    orphanTag: "孤儿标签关联",
    orphanCategory: "孤儿分类关联",
    // Settings panel
    settingsTitle: "数据巡检",
    settingsDesc: "用于检查 pageCount、阅读时长、孤儿标签、孤儿分类、异常 session 等问题。",
    settingsHint: "如果需要执行真实扫描、预览修复计划或执行安全修复，请前往独立的 Data QA 管理页。",
    capabilitiesTitle: "能力总览",
    capReadOnly: "只读扫描：检查 pageCount、阅读时长、孤儿标签 / 分类、异常 session",
    capDryRun: "dry-run 预览：先查看修复计划，不直接修改数据",
    capSafeFix: "安全修复：仅在 confirm:true 时执行低风险修复",
    capHighRisk: "高风险问题仅 skipped / 半自动策略，避免误伤数据",
    openDataQaPage: "打开 Data QA 管理页",
    openDataQaHint: "独立页面中包含 summary、issues、fix-preview、真实修复和 pagecount-rescan。",
    // Error states
    failedToLoad: "加载失败",
    retry: "重试",
  },
  tagManager: {
    title: "标签与分类管理",
    tagsTab: "标签",
    categoriesTab: "分类",
    searchPlaceholder: "搜索标签或分类...",
    noTags: "暂无标签",
    noCategories: "暂无分类",
    rename: "重命名",
    edit: "编辑",
    merge: "合并",
    mergeTitle: "合并标签",
    mergeDesc: "将选中的标签合并为一个。所有漫画将使用目标标签名称。",
    mergeTargetLabel: "目标标签名称",
    selected: "已选择",
    tags: "个标签",
    confirmDeleteTag: "确认删除标签",
    confirmDeleteCategory: "确认删除分类",
    // 分页
    total: "共",
    items: "项",
    perPage: "每页",
    // 排序
    sortByName: "名称",
    sortByCount: "使用量",
    // 批量操作
    batchDelete: "批量删除",
    batchColor: "批量改色",
    selectAllPage: "全选当页",
    deselectAll: "取消全选",
    clearSelection: "取消选择",
    showing: "当前",
    // 创建标签
    createTag: "新建标签",
    newTagPlaceholder: "输入新标签名称...",
    create: "创建",
    createSuccess: "标签已创建",
    // 搜索
    noSearchResults: "未找到匹配结果",
    // 刷新
    refreshed: "已刷新",
    refresh: "刷新",
    // 批量删除反馈
    batchDeleteWarning: "此操作将从所有漫画中移除这些标签，不可撤销。",
    confirmBatchDeleteTags: "确认删除选中的",
    batchDeleteDone: "已删除",
    batchDeletePartial: "删除完成",
    success: "成功",
    failed: "失败",
    // 批量颜色
    colorChanged: "已更新",
    tagsColor: "个标签颜色",
    // 分类
    categoriesUnit: "个分类",
    confirmBatchDeleteCats: "确认删除选中的",
    batchDeleteCatsWarning: "此操作将从所有漫画中移除这些分类。",
  },
} satisfies Translations;

export default zhCN;

export interface Translations {
  common: {
    confirm: string;
    cancel: string;
    save: string;
    delete: string;
    back: string;
    all: string;
    loading: string;
    noData: string;
    close: string;
    more: string;
    collapse: string;
    noSearchResults: string;
    tryDifferentKeywords: string;
    forbidden: string;
    forbiddenDesc: string;
    backToShelf: string;
    noPermissionAction: string;
  };
  navbar: {
    searchPlaceholder: string;
    bookSearchPlaceholder: string;
    selectAll: string;
    batch: string;
    exitBatch: string;
    upload: string;
    uploading: string;
    stats: string;
    aiSearchPlaceholder: string;
    aiSearchTitle: string;
    aiSearchNoResults: string;
    scanLibrary: string;
    backToDashboard: string;
  };
  home: {
    mockDataNotice: string;
    mockDataNotice2: string;
    mockDataNotice3: string;
    favorites: string;
    allStatuses: string;
    statusWant: string;
    statusReading: string;
    statusFinished: string;
    scanFailed: string;
    allFiles: string;
    fileUnit: string;
    groupedFiles: string;
    pageNumber: string;
    grouping: string;
    byFile: string;
    byWork: string;
    randomBook: string;
    sortByTitle: string;
    sortByAdded: string;
    sortByLastRead: string;
    sortByRating: string;
    sortByCustom: string;
    ascending: string;
    descending: string;
    emptyLibrary: string;
    emptyNovelLibrary: string;
    noMatchingComics: string;
    noMatchingNovels: string;
    emptyLibraryHint: string;
    emptyNovelLibraryHint: string;
    noMatchingHint: string;
    noFavorites: string;
    noFavoritesHint: string;
    uploadFailed: string;
    uploadSuccess: string;
    firstPage: string;
    prevPage: string;
    nextPage: string;
    lastPage: string;
    goToPage: string;
    pageInputPlaceholder: string;
  };
  statsBar: {
    total: string;
    unit: string;
    filtered: string;
    recentUpdate: string;
  };
  tagFilter: {
    label: string;
    translate: string;
    translating: string;
    empty: string;
    searchPlaceholder: string;
    clearSearch: string;
    noMatches: string;
  };
  categoryFilter: {
    label: string;
    uncategorized: string;
  };
  batch: {
    selected: string;
    items: string;
    favorite: string;
    unfavorite: string;
    tags: string;
    category: string;
    tagInputPlaceholder: string;
    aiSuggestTags?: string;
    aiSuggestTagsRunning?: string;
    aiSuggestTagsDone?: string;
    aiSuggestCategory?: string;
    aiSuggestCategoryRunning?: string;
    aiSuggestCategoryDone?: string;
    confirmDelete: string;
    confirmDeleteMsg: string;
  };
  comicCard: {
    detail: string;
    series: string;
    itemUnit: string;
    gridView: string;
    listView: string;
    select: string;
  };
  directoryNav?: {
    label: string;
    allWorks: string;
    workCountUnit: string;
    subDirectories: string;
    upOneLevel: string;
    selectSingleLibraryHint: string;
    emptySubDirectories: string;
  };
  contextMenu?: {
    read: string;
    detail: string;
    favorite: string;
    unfavorite: string;
    favoriteFailed: string;
    addToGroup: string;
    delete: string;
    confirmDelete: string;
    openGroup: string;
    renameGroup: string;
    deleteGroup: string;
    renameSuccess: string;
  };
  comicDetail: {
    comicNotFound: string;
    backToShelf: string;
    continueReading: string;
    startReading: string;
    refreshChapters?: string;
    refreshPages?: string;
    refreshingFile?: string;
    deleteComic: string;
    rating: string;
    readingStatus: string;
    statusWant: string;
    statusReading: string;
    statusFinished: string;
    statusClear: string;
    pages: string;
    fileSize: string;
    addedAt: string;
    readTime: string;
    readProgress: string;
    lastRead: string;
    tagsLabel: string;
    noTags: string;
    addTagPlaceholder: string;
    clickToEdit: string;
    confirmDelete: string;
    confirmDeleteMsg: string;
    deleteRecordOnly?: string;
    deleteRecordOnlyDesc?: string;
    deleteWithFiles?: string;
    deleteWithFilesDesc?: string;
    changeCover: string;
    uploadCover: string;
    coverFromDirectory?: string;
    coverFromDirectoryTitle?: string;
    noDirectoryImages?: string;
    directoryImageMatched?: string;
    directoryImageSearchPlaceholder?: string;
    coverUpdateSuccess?: string;
    coverUpdateFailed?: string;
    coverFromUrl: string;
    coverFromPlatform: string;
    resetCover: string;
    coverFromArchive?: string;
    coverPickerLimitMsg?: string;
    editTitle: string;
    editMetadata: string;
    saveMetadata: string;
    cancelEdit: string;
    metadataSaved: string;
    metadataSaveFailed: string;
    noMetadata: string;
    aiSummary: string;
    aiSummaryGenerating: string;
    aiSummarySuccess: string;
    aiSuggestTags: string;
    aiSuggestTagsLoading: string;
    aiParseFilename: string;
    aiParseFilenameLoading: string;
    aiParseApply: string;
    aiApplied: string;
    aiNotConfigured: string;
    aiAddSelected: string;
    aiAddAll: string;
    clearAllTags: string;
    clearAllTagsConfirm: string;
    clearAllCategories: string;
    clearAllCategoriesConfirm: string;
    tagsCleared: string;
    categoriesCleared: string;
    aiAnalyzeCover: string;
    aiAnalyzeCoverLoading: string;
    aiAnalyzeCoverResult: string;
    aiCoverStyle: string;
    aiCoverMood: string;
    aiCoverTheme: string;
    aiCoverAgeRating: string;
    aiCoverColorTone: string;
    aiCoverCharacters: string;
    aiCoverConfidence: string;
    aiVisionNotSupported: string;
    aiCompleteMetadata?: string;
    aiCompleteMetadataLoading?: string;
    aiSuggestCategory?: string;
    aiSuggestCategoryLoading?: string;
    cancel?: string;
    confirm?: string;
    deleteSuccess?: string;
    deleteError?: string;
    favorite?: string;
    externalRating: string;
  };
  stats: {
    title: string;
    totalReadTime: string;
    readingSessions: string;
    comicsRead: string;
    dailyChart: string;
    recentRecords: string;
    noRecords: string;
    cannotLoadStats: string;
    page: string;
    pageArrow: string;
    pageSuffix: string;
  };
  reader: {
    unknownComic: string;
    comicNotFound: string;
    backToShelf: string;
    favorited: string;
    addFavorite: string;
    rating: string;
    tagsLabel: string;
    noTags: string;
    addTagPlaceholder: string;
    clearAllTags: string;
    clearAllTagsConfirm: string;
    tagsCleared: string;
    readingInfo: string;
    currentPage: string;
    readProgress: string;
    lastRead: string;
    shortcuts: string;
    turnPage: string;
    fullscreen: string;
    infoPanel: string;
    goBack: string;
    mobileAutoSingle: string;
    thumbnailNav: string;
    immersiveMode: string;
    reachedLastPage: string;
    loading: string;
    loadError: string;
    retry: string;
    toc: string;
    typesetting: string;
    viewDetail: string;
    openComicDetail: string;
    // Novel reader
    prevChapter: string;
    nextChapter: string;
    chapterN: string;
    settingsTitle: string;
    bgTheme: string;
    fontSize: string;
    lineSpacing: string;
    letterSpacing: string;
    margin: string;
    marginCompact: string;
    marginStandard: string;
    marginWide: string;
    pageMode: string;
    pageModeScroll: string;
    pageModeSwipe: string;
    pageModeRealistic: string;
    autoScrollSpeed: string;
    speedSlow: string;
    speedMedium: string;
    speedFast: string;
    autoScrollHint: string;
    font: string;
    fontSystem: string;
    fontSerif: string;
    fontSans: string;
    fontKai: string;
    fontMono: string;
    themeNight: string;
    themeDay: string;
    themeGreen: string;
    themeGray: string;
    themeWhite: string;
    tocLabel: string;
    bookmarkLabel: string;
    noBookmarks: string;
    addBookmarkHint: string;
    addBookmark: string;
    editBookmark: string;
    removeBookmark: string;
    bookmarkName: string;
    bookmarkNamePlaceholder: string;
    bookmarkNote: string;
    bookmarkNotePlaceholder: string;
    bookmarkProgress: string;
    copy: string;
    highlight: string;
    note: string;
    addNote: string;
    writeThoughts: string;
    save: string;
    cancel: string;
    ttsPause: string;
    ttsResume: string;
    ttsStop: string;
    ttsSpeed: string;
    ttsPaused: string;
    ttsReading: string;
    aiTts: string;
    aiTtsPreparing: string;
    aiTtsRecap: string;
    aiTtsPrev: string;
    aiTtsNext: string;
    aiTtsFallback: string;
    aiTtsCached: string;
    sleepTimer: string;
    sleepTimerCancel: string;
    sleepTimer15: string;
    sleepTimer30: string;
    sleepTimer60: string;
    sleepTimerChapterEnd: string;
    resumeListening: string;
    resumeBtn: string;
    autoScrolling: string;
    searchPlaceholder: string;
    search: string;
    searchCancel: string;
    searchingAll: string;
    searchChapterCount: string;
    noSearchResults: string;
    searchFoundMatches: string;
    searchTruncated: string;
    searchMatches: string;
    searchHint: string;
    searchShortcut: string;
    copied: string;
    exportHighlightsMarkdown: string;
  };
  readerToolbar: {
    single: string;
    double: string;
    webtoon: string;
    text: string;
    rtl: string;
    ltr: string;
    ttb: string;
    dayMode: string;
    nightMode: string;
    settings: string;
    autoPage: string;
    autoPageStop: string;
    bookmark: string;
    bookmarked: string;
    more: string;
    moreInfo: string;
    fullscreen: string;
    exitFullscreen: string;
    realisticFlip: string;
    exitRealisticFlip: string;
    realisticFlipDisabledNovel: string;
    realisticFlipDisabledPdf: string;
    realisticFlipDisabledWebtoon: string;
    realisticFlipDisabledInsufficientPages: string;
    realisticFlipDisabledSmallScreen: string;
    realisticFlipDisabledReducedMotion: string;
    gestureHint: string;
  };
  readerBookmarks: {
    title: string;
    empty: string;
    page: string;
    remove: string;
  };
  readerOptions: {
    title: string;
    autoSaveHint: string;
    groupDisplay: string;
    groupAdvanced: string;
    groupBehavior: string;
    fitMode: string;
    fitContainer: string;
    fitWidth: string;
    fitHeight: string;
    containerWidth: string;
    containerWidthPlaceholder: string;
    apply: string;
    pageRendering: string;
    singlePage: string;
    doublePage: string;
    doubleCoverAlone: string;
    doubleCoverAloneDesc: string;
    doublePageNoGap: string;
    doublePageNoGapDesc: string;
    readingDirection: string;
    ltr: string;
    rtl: string;
    preloadCount: string;
    header: string;
    headerVisible: string;
    headerHidden: string;
    defaultOverlay: string;
    defaultOverlayDesc: string;
    enable: string;
    disable: string;
    progressTracking: string;
    progressTrackingDesc: string;
    ttb: string;
    autoPageInterval: string;
    autoPageIntervalDesc: string;
    showTranslate: string;
    showTranslateDesc: string;
    showAIChat: string;
    showAIChatDesc: string;
    groupImageFilters: string;
    imageBrightness: string;
    imageContrast: string;
    imageGrayscale: string;
    imageFilterReset: string;
    imageFilterPreset: string;
    presetDefault: string;
    presetNightOwl: string;
    presetMangaEnhance: string;
    presetBWEnhance: string;
    presetCustom: string;
    scopeLabel: string;
    scopeGlobal: string;
    scopeSeries: string;
    scopeComic: string;
    scopeHintGlobal: string;
    scopeHintSeries: string;
    scopeHintComic: string;
    resetOverride: string;
    overrideActive: string;
  };
  duration: {
    seconds: string;
    minutes: string;
    hours: string;
    shortSeconds: string;
    shortMinutes: string;
    shortHours: string;
  };
  auth: {
    defaultSiteName: string;
    userMenu: string;
    setupTitle: string;
    setupDesc: string;
    loginTitle: string;
    registerTitle: string;
    username: string;
    password: string;
    nickname: string;
    login: string;
    register: string;
    logout: string;
    settings: string;
    createAccount: string;
    hasAccount: string;
    noAccount: string;
    registrationInviteOnly: string;
    registrationClosed: string;
    adminPasswordRecovery: string;
    showPassword: string;
    hidePassword: string;
    loginSubtitle: string;
    registerSubtitle: string;
    moodIdle: string;
    moodRegister: string;
    moodSetup: string;
    moodUsername: string;
    moodPasswordHidden: string;
    moodPasswordVisible: string;
    moodSubmitting: string;
    moodError: string;
    moodBoop1: string;
    moodBoop2: string;
    moodBoop3: string;
    logoBoopHint: string;
  };
  metadata: {
    searchPlaceholder: string;
    search: string;
    scanArchive: string;
    scanNovel: string;
    noResults: string;
    apply: string;
    applied: string;
    appliedFromArchive: string;
    appliedFromNovelScan: string;
    noEpubMetadata: string;
    noComicInfo: string;
    author: string;
    publisher: string;
    year: string;
    description: string;
    genre: string;
    language: string;
    metadataSource: string;
    scrapeMetadata: string;
    selectSources: string;
    sources: {
      anilist: string;
      anilist_novel: string;
      bangumi: string;
      bangumi_novel: string;
      mangadex: string;
      mangaupdates: string;
      kitsu: string;
      googlebooks: string;
      comicinfo: string;
      epub_opf: string;
    };
    translateMetadata: string;
    translatingMetadata: string;
    editMetadata: string;
    editingMetadata: string;
    skipCover: string;
  };
  recommend: {
    title: string;
    refresh: string;
    seeMore: string;
    similar: string;
    tagMatch: string;
    genreMatch: string;
    sameAuthor: string;
    highlyRated: string;
    unread: string;
    similarTags: string;
    similarGenre: string;
    sameCategory: string;
    semanticMatch: string;
    aiReasonLoading: string;
    aiReasonGenerate: string;
    loadFailed: string;
    noRecommendations: string;
  };
  navigation: {
    home: string;
    library: string;
    favorites: string;
    collections: string;
    recommendations: string;
    history: string;
    stats: string;
    management: string;
    settings: string;
    desktopNav: string;
    primaryNav: string;
    mobileNav: string;
    lightMode: string;
    darkMode: string;
    scanningLibrary: string;
    scanLibrary: string;
    switchLanguage: string;
    language: string;
  };
  settings: {
    title: string;
    ai: string;
    about: string;
    groupGeneral: string;
    groupData: string;
    aboutDesc: string;
    aboutSlogan: string;
    aboutTechStack: string;
    groupPersonal: string;
    groupSite: string;
    groupLibraryAccess: string;
    groupAutomation: string;
    groupSystem: string;
    tabAccount: string;
    tabAccountDesc: string;
    tabReader: string;
    tabReaderDesc: string;
    tabTts: string;
    tabTtsDesc: string;
    tabTtsDescAdmin: string;
    tabSite: string;
    tabSiteDesc: string;
    tabLibraries: string;
    tabLibrariesDesc: string;
    tabUsers: string;
    tabUsersDesc: string;
    tabUserGroups: string;
    tabUserGroupsDesc: string;
    tabAi: string;
    tabAiDesc: string;
    tabScanRules: string;
    tabScanRulesDesc: string;
    tabDiagnostics: string;
    tabDiagnosticsDesc: string;
    searchPlaceholder: string;
    searchResults: string;
    searchResultCount: string;
    noSearchResults: string;
    backToSettings: string;
    readerPrefsTitle: string;
    readerPrefsDesc: string;
    comicMode: string;
    comicModeDesc: string;
    novelMode: string;
    novelModeDesc: string;
    novelScroll: string;
    novelSwipe: string;
    novelRealistic: string;
    comicDirection: string;
    comicDirectionDesc: string;
    comicZoom: string;
    comicZoomDesc: string;
    zoomFitWidth: string;
    zoomFitHeight: string;
    zoomOriginal: string;
    pageFlipEffect: string;
    pageFlipEffectDesc: string;
    flipOff: string;
    flipRealistic: string;
    pageFlipSound: string;
    pageFlipSoundDesc: string;
    autoProgress: string;
    autoProgressDesc: string;
    displayLanguage: string;
    displayLanguageDesc: string;
    privacyMode: string;
    privacyModeDesc: string;
    blurNsfw: string;
    blurNsfwDesc: string;
    resetDefaults: string;
    confirmResetDefaults: string;
    aboutUptime: string;
    aboutCurrentVersion: string;
    aboutChangelog: string;
    aboutChangelogDesc: string;
    aboutViewChangelog: string;
    aboutFeedback: string;
    aboutFeedbackDesc: string;
    aboutSendEmail: string;
    aboutQqGroup: string;
    aboutQqGroupDesc: string;
    aboutQqGroupLabel: string;
    aboutSponsor: string;
    aboutSponsorDesc: string;
    aboutShowSponsor: string;
    aboutHideSponsor: string;
    aboutWechatSponsor: string;
    aboutAlipaySponsor: string;
    aboutCommunityName: string;
    aboutCommunityDesc: string;
    aboutI18nLanguages: string;
    aboutWebsite: string;
    aboutOfficialX: string;
    aboutContributors: string;
    aboutContributorsDesc: string;
    aboutContributorsViewAll: string;
  };
  download: {
    navTitle: string;
    navDesc: string;
    title: string;
    subtitle: string;
    latestVersion: string;
    viewOnGithub: string;
    refresh: string;
    mirrorLabel: string;
    githubDirect: string;
    proxyTip: string;
    btnDownload: string;
    btnAccelerated: string;
    originalLink: string;
    copyLink: string;
    copy: string;
    copied: string;
    copyFailed: string;
    currentDeviceBadge: string;
    recommendedBadge: string;
    filterAll: string;
    unavailable: string;
    openGithubManually: string;
    noAssets: string;
    dockerTitle: string;
    dockerDesc: string;
    dockerCnTip: string;
    platform: {
      android: string;
      ios: string;
      windows: string;
      macos: string;
      linux: string;
      nas: string;
      other: string;
    };
    asset: {
      "android-arm64": string;
      "android-armv7": string;
      "android-x86_64": string;
      android: string;
      "android-aab": string;
      ios: string;
      "win-setup": string;
      "win-portable": string;
      "mac-arm64": string;
      "mac-x64": string;
      mac: string;
      "linux-app": string;
      "linux-deb": string;
      "linux-rpm": string;
      "linux-tar": string;
      fpk: string;
      upk: string;
      other: string;
    };
  };
  ecosystem: {
    title: string;
    navDescription: string;
    introduction: string;
    website: string;
    repository: string;
    note: { name: string; description: string };
    video: { name: string; description: string };
    bookmarks: { name: string; description: string };
    miniProgram: {
      title: string;
      instructions: string;
      qrLabel: string;
      zoom: string;
      copy: string;
      copied: string;
      copyFailed: string;
    };
  };
  errorLogs: {
    tab: string;
    title: string;
    autoRefresh: string;
    refresh: string;
    clear: string;
    confirmClear: string;
    statistics: string;
    statusDistribution: string;
    topPaths: string;
    filtering: string;
    loading: string;
    noLogs: string;
    noLogsHint: string;
    pageInfo: string;
    prevPage: string;
    nextPage: string;
    export: string;
    exportJSON: string;
    exportCSV: string;
    exporting: string;
  };
  siteSettings: {
    tab: string;
    title: string;
    siteName: string;
    siteNameDesc: string;
    siteIcon: string;
    siteIconDesc: string;
    iconTypeError: string;
    iconSizeError: string;
    uploadIcon: string;
    uploading: string;
    resetIcon: string;
    iconSaved: string;
    comicsDir: string;
    comicsDirDesc: string;
    comicsDirsMergedDesc: string;
    primaryDir: string;
    extraDirs: string;
    extraDirsDesc: string;
    extraDirPlaceholder: string;
    novelsDir: string;
    novelsDirDesc: string;
    extraNovelDirPlaceholder: string;
    browseDir: string;
    selectDir: string;
    parentDir: string;
    emptyDir: string;
    browseDirTitle: string;
    currentPath: string;
    browseError: string;
    permissionFixTitle: string;
    thumbnailSize: string;
    width: string;
    height: string;
    thumbnailDesc: string;
    thumbManage: string;
    thumbTotal: string;
    thumbExisting: string;
    thumbMissing: string;
    thumbGenerateMissing: string;
    thumbRegenerateAll: string;
    thumbGenerated: string;
    thumbRegenerated: string;
    cacheManage: string;
    clearThumbnails: string;
    clearSearch: string;
    cacheDesc: string;
    cleanupInvalid: string;
    cleanupInvalidDesc: string;
    cleanupInvalidBtn: string;
    cleanupRunning: string;
    cleanupDone: string;
    batchMetadata: string;
    batchMetadataDesc: string;
    batchMissing: string;
    batchAll: string;
    batchComplete: string;
    batchSuccess: string;
    batchFailed: string;
    batchSkipped: string;
    batchTranslateMetadata: string;
    batchTranslateMetadataDesc: string;
    startBatchTranslate: string;
    batchTranslateComplete: string;
    pageSize: string;
    pageSizeDesc: string;
    language: string;
    langAuto: string;
    theme: string;
    themeDark: string;
    themeLight: string;
    themeSystem: string;
    defaultReadingMode: string;
    defaultReadingModeDesc: string;
    modeSingle: string;
    modeDouble: string;
    modeWebtoon: string;
    saved: string;
    restartHint: string;
    scraperEnabled: string;
    scraperEnabledDesc: string;
    ebookTypeAutoDetect: string;
    ebookTypeAutoDetectDesc: string;
    ebookDetectComicsOnly: string;
    ebookDetectComicsOnlyDesc: string;
    ebookDetectOff: string;
    ebookDetectOffDesc: string;
    ebookDetectAll: string;
    ebookDetectAllDesc: string;
  };
  ai: {
    title: string;
    cloudAI: string;
    provider: string;
    compatible: string;
    model: string;
    testConnection: string;
    testing: string;
    connectionSuccess: string;
    connectionFailed: string;
    saving: string;
    saveSettings: string;
    internationalProviders: string;
    chinaProviders: string;
    customProvider: string;
    visionSupported: string;
    textOnly: string;
    presetModels: string;
    fetchModels: string;
    manualInput: string;
    manualModelPlaceholder: string;
    modelsFetched: string;
    noModelsFound: string;
    maxTokens: string;
    maxTokensHint: string;
    maxRetries: string;
    maxRetriesHint: string;
    advancedSettings: string;
    usage: string;
    totalCalls: string;
    successCalls: string;
    failedCalls: string;
    totalTokens: string;
    promptTokens: string;
    outputTokens: string;
    avgDuration: string;
    resetUsage: string;
    resetUsageConfirm: string;
    noUsageData: string;
    scenario: string;
    recentCalls: string;
    duration: string;
    // 本地模型
    localAI: string;
    localRunning: string;
    localStopped: string;
    llamaServerPath: string;
    modelPath: string;
    startLocal: string;
    stopLocal: string;
    testLocal: string;
    localAdvanced: string;
    localPort: string;
    contextSize: string;
    threads: string;
    gpuLayers: string;
  };
  duplicates: {
    title: string;
    detect: string;
    detecting: string;
    noDuplicates: string;
    foundGroups: string;
    sameFile: string;
    sameSize: string;
    sameName: string;
    partialHash: string;
    fuzzyName: string;
    fileSize: string;
    pageCount: string;
    addedAt: string;
    keepThis: string;
    deleteThis: string;
    close: string;
    confirmDelete: string;
    confirmDeleteMsg: string;
    keepSelected: string;
    deleteAllDuplicates: string;
    deletingAll: string;
    confirmDeleteAll: string;
    confirmDeleteAllMsg: string;
    deletedCount: string;
    selectToKeep: string;
    confidence: string;
    details: string;
    compareCover: string;
    filterAll: string;
  };
  continueReading: {
    title: string;
    justNow: string;
    minutesAgo: string;
    hoursAgo: string;
    daysAgo: string;
    chapter: string;
    chapterUnit: string;
    pageUnit: string;
    collapse: string;
    expand: string;
  };
  dashboard: {
    title: string;
    readingOverview: string;
    continueReading: string;
    continueSubtitle: string;
    recentlyAdded: string;
    continueAction: string;
    previousBook: string;
    nextBook: string;
    selectBook: string;
    allLibrary: string;
    viewAll: string;
    libraryOverview: string;
    totalItems: string;
    unread: string;
    browseLibrary: string;
    randomPick: string;
    shuffle: string;
    pages: string;
    emptyRecentlyAdded: string;
    uploadFile: string;
    enterLibrary: string;
    server: string;
    running: string;
    cores: string;
    memory: string;
    goroutines: string;
    platform: string;
    database: string;
    version: string;
  };
  mobileNav: {
    library: string;
    stats: string;
  };
  statsEnhanced: {
    streak: string;
    days: string;
    longest: string;
    today: string;
    thisWeek: string;
    speed: string;
    pagesPerHour: string;
    tabOverview: string;
    tabDaily: string;
    tabMonthly: string;
    tabGenre: string;
    dailyChart: string;
    monthlyTrend: string;
    genrePreference: string;
    sessionsUnit: string;
    comicsUnit: string;
    aiInsight?: string;
    aiInsightGenerating?: string;
    aiInsightError?: string;
    aiInsightEmpty?: string;
  };
  contentTab: {
    all: string;
    comic: string;
    novel: string;
  };
  dataExport: {
    title: string;
    jsonFull: string;
    csvComics: string;
    csvSessions: string;
    uploadFiles: string;
    scanDirs: string;
    clearFilters: string;
  };
  readingGoal: {
    title: string;
    daily: string;
    weekly: string;
    minutes: string;
    books: string;
    setGoal: string;
    achieved: string;
    editGoal: string;
    deleteGoal: string;
  };
  comicGroup: {
    title: string;
    groups: string;
    createGroup: string;
    editGroup: string;
    deleteGroup: string;
    groupName: string;
    groupNamePlaceholder: string;
    addToGroup: string;
    removeFromGroup: string;
    volumes: string;
    totalPages: string;
    totalReadTime: string;
    autoDetect: string;
    autoDetecting: string;
    autoDetectDesc: string;
    foundSuggestions: string;
    noSuggestions: string;
    createAll: string;
    createSelected: string;
    created: string;
    confirmDelete: string;
    confirmDeleteMsg: string;
    emptyGroup: string;
    mergeSelected: string;
    viewGroup: string;
    backToLibrary: string;
    continueReading: string;
    volumeIndex: string;
    dragToReorder: string;
    noGroups: string;
    noGroupsHint: string;
    aiEnhanceDetect?: string;
    aiDetecting?: string;
    searchComicHint: string;
    searchGroupHint: string;
    noMatchGroup: string;
    deleteSuccess?: string;
    // 合集元数据
    seriesInfo?: string;
    author?: string;
    publisher?: string;
    year?: string;
    language?: string;
    genre?: string;
    status?: string;
    description?: string;
    tags?: string;
    editMetadata?: string;
    inheritMetadata?: string;
    inheritMetadataDesc?: string;
    inheritSuccess?: string;
    inheritToVolumes?: string;
    inheritToVolumesDesc?: string;
    inheritToVolumesSuccess?: string;
    inheritPreviewTitle?: string;
    inheritSource?: string;
    groupLevelChanges?: string;
    volumeLevelChanges?: string;
    affectedVolumes?: string;
    noChangesNeeded?: string;
    inheritNote?: string;
    confirmInherit?: string;
    autoInheritMetadata?: string;
    autoInheritMetadataDesc?: string;
    saveSuccess?: string;
    statusOngoing?: string;
    statusCompleted?: string;
    statusHiatus?: string;
    // 标签管理
    syncTagsToVolumes?: string;
    syncTagsSuccess?: string;
    addTagPlaceholder?: string;
    tagAutoSyncHint?: string;
    tagFromSeries?: string;
    tagExcluded?: string;
    // 元数据刮削
    scrapeMetadata?: string;
    scrapeMetadataDesc?: string;
    scrapeApplySuccess?: string;
    // AI 标签建议
    aiSuggestTags?: string;
    aiSuggestTagsLoading?: string;
    aiSuggestTagsTitle?: string;
    aiAddSelected?: string;
    aiAddAll?: string;
    aiSuggestTagsSuccess?: string;
    aiSuggestTagsEmpty?: string;
    aiNotConfigured?: string;
  };
  collections?: {
    title: string;
    navTitle: string;
    loading: string;
    refresh: string;
    filterAll: string;
    filterComic: string;
    filterNovel: string;
    sortByName: string;
    sortByCount: string;
    sortByUpdated: string;
    sortByCreated: string;
    works: string;
    emptyTitle: string;
    emptyHint: string;
    emptySearchHint: string;
    createTitle: string;
    viewDetail: string;
    batchMode: string;
    batchModeExit: string;
    selectAll: string;
    deselectAll: string;
    selectedCount: string;
    batchDelete: string;
    batchMerge: string;
    batchExport: string;
    batchDeleteConfirm: string;
    batchDeleteMsg: string;
    batchDeleteSuccess: string;
    mergeTitle: string;
    mergeHint: string;
    mergeNameLabel: string;
    mergeNamePlaceholder: string;
    mergeSuccess: string;
    mergeNeedTwo: string;
    exportSuccess: string;
    exportFailed: string;
    totalWorks: string;
    // 分页
    firstPage: string;
    prevPage: string;
    nextPage: string;
    lastPage: string;
    goToPage: string;
    pageInputPlaceholder: string;
    totalCollections: string;
  };
  series: {
    nextVolume: string;
    prevVolume: string;
    volumes: string;
  };
  scraper?: {
    title: string;
    subtitle: string;
    statsTotal: string;
    statsWithMeta: string;
    statsMissing: string;
    completionRate: string;
    operationTitle: string;
    modeLabel: string;
    modeStandard: string;
    modeStandardDesc: string;
    modeAI: string;
    modeAIDesc: string;
    scopeLabel: string;
    scopeMissing: string;
    scopeAll: string;
    startBtn: string;
    stopBtn: string;
    refreshStats: string;
    progressTitle: string;
    progressDone: string;
    progressRemaining: string;
    stepRecognize: string;
    stepParse: string;
    stepSearch: string;
    stepApply: string;
    stepAIComplete: string;
    stepProcessing: string;
    resultSuccess: string;
    resultFailed: string;
    resultTotal: string;
    resultListTitle: string;
    emptyTitle: string;
    emptyDesc: string;
    navEntry: string;
    navDisabledBadge?: string;
    navDisabledTip?: string;
    updateTitleLabel: string;
    updateTitleDesc: string;
    skipCoverLabel?: string;
    skipCoverDesc?: string;
    skipCover?: string;
    tabScrape: string;
    tabLibrary: string;
    libSearchPlaceholder: string;
    libFilterLabel: string;
    libFilterAll: string;
    libFilterMissing: string;
    libFilterWith: string;
    libTypeAll: string;
    libTypeComic: string;
    libTypeNovel: string;
    libSelectAll: string;
    libDeselectAll: string;
    libSelected: string;
    libItems: string;
    libScrapeSelected: string;
    libClearMeta: string;
    libCancel: string;
    libEmpty: string;
    libNoMeta: string;
    libTotalItems: string;
    detailTitle: string;
    detailNoMeta: string;
    detailSearchTitle: string;
    detailSearchDesc: string;
    modeStandardShort: string;
    modeAIShort: string;
    aiNotConfiguredHint: string;
    aiNotConfiguredShort: string;
    rightPanelHint: string;
    rightPanelDesc: string;
    paginationPerPage: string;
    paginationUnit: string;
    paginationFirst: string;
    paginationLast: string;
    paginationGoto: string;
    paginationPage: string;
    editTitleHint: string;
    saveTitle: string;
    cancelEdit: string;
    deleteTag: string;
    batchEditBtn: string;
    batchEditTitle: string;
    batchEditList: string;
    batchEditChanged: string;
    batchEditUndo: string;
    batchEditOldName: string;
    batchEditSaving: string;
    batchEditSaveBtn: string;
    batchEditSaved: string;
    aiRenameTitle: string;
    aiRenameDesc: string;
    aiRenamePlaceholder: string;
    aiRenameBtn: string;
    aiRenameLoading: string;
    applyAllTitle: string;
    applyAllPlaceholder: string;
    applyBtn: string;
    sortBy: string;
    sortByTitle: string;
    sortByFileSize: string;
    sortByUpdatedAt: string;
    sortByMetaStatus: string;
    aiChatTitle: string;
    aiChatSubtitle: string;
    aiChatPlaceholder: string;
    aiChatSend: string;
    aiChatClear: string;
    aiChatClose: string;
    aiChatEmpty: string;
    aiChatEmptyDesc: string;
    aiChatQuickScrapeAll: string;
    aiChatQuickSetAI: string;
    aiChatQuickStats: string;
    aiChatQuickHelp: string;
    aiChatQuickSelectAll: string;
    aiChatQuickFilter: string;
    aiChatCmdSuccess: string;
    aiChatCmdFailed: string;
    aiChatStopped: string;
    aiChatBtnLabel: string;
    guideWelcomeTitle: string;
    guideWelcomeDesc: string;
    guideFilterTitle: string;
    guideFilterDesc: string;
    guideFilterAction: string;
    guideListTitle: string;
    guideListDesc: string;
    guideListAction: string;
    guideSelectTitle: string;
    guideSelectDesc: string;
    guideSelectAction: string;
    guideScrapeTitle: string;
    guideScrapeDesc: string;
    guideScrapeAction: string;
    guideAIChatTitle: string;
    guideAIChatDesc: string;
    guideAIChatAction: string;
    guideNext: string;
    guidePrev: string;
    guideSkip: string;
    guideFinish: string;
    guideStepOf: string;
    guideRestartBtn: string;
    helpTitle: string;
    helpSearchPlaceholder: string;
    helpNoResults: string;
    helpFaqTitle: string;
    helpTipsTitle: string;
    helpTroubleshootTitle: string;
    helpFaq1Q: string;
    helpFaq1A: string;
    helpFaq2Q: string;
    helpFaq2A: string;
    helpFaq3Q: string;
    helpFaq3A: string;
    helpFaq4Q: string;
    helpFaq4A: string;
    helpFaq5Q: string;
    helpFaq5A: string;
    helpTip1: string;
    helpTip2: string;
    helpTip3: string;
    helpTip4: string;
    helpTip5: string;
    helpTrouble1Q: string;
    helpTrouble1A: string;
    helpTrouble2Q: string;
    helpTrouble2A: string;
    helpTrouble3Q: string;
    helpTrouble3A: string;
    // 合集管理
    collectionTitle: string;
    collectionDesc: string;
    collectionEmpty: string;
    collectionEmptyHint: string;
    collectionCreate: string;
    collectionCreatePlaceholder: string;
    collectionAutoDetect: string;
    collectionAutoDetectDesc: string;
    collectionAutoEmpty: string;
    collectionAutoApplyAll: string;
    collectionAutoApplySelected: string;
    collectionSuggestions: string;
    collectionItemCount: string;
    collectionEdit: string;
    collectionDelete: string;
    collectionDeleteConfirm: string;
    collectionAddSelected: string;
    collectionAddToGroup: string;
    collectionAddToNew: string;
    collectionRemoveItem: string;
    collectionReorder: string;
    collectionBack: string;
    collectionScrapeAll: string;
    collectionMoveUp: string;
    collectionMoveDown: string;
    collectionNoName: string;
    collectionCreated: string;
    collectionUpdated: string;
    collectionDeleted: string;
    collectionItemAdded: string;
    collectionItemRemoved: string;
  };
  dataQa?: {
    title: string;
    refresh: string;
    totalIssues: string;
    p1Label: string;
    p2Label: string;
    p3Label: string;
    autoFixable: string;
    filters: string;
    issueType: string;
    severity: string;
    autoFixableFilter: string;
    entityType: string;
    searchPlaceholder: string;
    all: string;
    onlyAutoFixable: string;
    notAutoFixable: string;
    dryRunPreview: string;
    executeFix: string;
    pageCountRescan: string;
    confirmFix: string;
    confirmFixMessage: string;
    cancel: string;
    confirmExecute: string;
    scanning: string;
    noIssues: string;
    autoFixBadge: string;
    currentLabel: string;
    expectedLabel: string;
    idLabel: string;
    previewResult: string;
    skipped: string;
    fixResult: string;
    executed: string;
    errors: string;
    rescanTitle: string;
    comicsQueued: string;
    pageCountZero: string;
    pageCountNegative: string;
    sessionOrphan: string;
    sessionZeroDuration: string;
    totalTimeZero: string;
    ucsTotalTimeZero: string;
    orphanTag: string;
    orphanCategory: string;
    settingsTitle: string;
    settingsDesc: string;
    settingsHint: string;
    capabilitiesTitle: string;
    capReadOnly: string;
    capDryRun: string;
    capSafeFix: string;
    capHighRisk: string;
    openDataQaPage: string;
    openDataQaHint: string;
    failedToLoad: string;
    retry: string;
  };
  tagManager?: {
    title: string;
    tagsTab: string;
    categoriesTab: string;
    searchPlaceholder: string;
    noTags: string;
    noCategories: string;
    rename: string;
    edit: string;
    merge: string;
    mergeTitle: string;
    mergeDesc: string;
    mergeTargetLabel: string;
    selected: string;
    tags: string;
    confirmDeleteTag: string;
    confirmDeleteCategory: string;
    // Pagination
    total: string;
    items: string;
    perPage: string;
    // Sorting
    sortByName: string;
    sortByCount: string;
    // Batch operations
    batchDelete: string;
    batchColor: string;
    selectAllPage: string;
    deselectAll: string;
    clearSelection: string;
    showing: string;
    // Create tag
    createTag: string;
    newTagPlaceholder: string;
    create: string;
    createSuccess: string;
    // Search
    noSearchResults: string;
    // Refresh
    refreshed: string;
    refresh: string;
    // Batch delete feedback
    batchDeleteWarning: string;
    confirmBatchDeleteTags: string;
    batchDeleteDone: string;
    batchDeletePartial: string;
    success: string;
    failed: string;
    // Batch color
    colorChanged: string;
    tagsColor: string;
    // Categories
    categoriesUnit: string;
    confirmBatchDeleteCats: string;
    batchDeleteCatsWarning: string;
  };
}
