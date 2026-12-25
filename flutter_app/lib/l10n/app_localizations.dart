import 'package:flutter/material.dart';

import 'strings_ja.dart';
import 'strings_zh_tw.dart';

/// 应用国际化支持
/// 基于轻量级自定义方案，不依赖额外的 l10n 包
class AppLocalizations {
  final Locale locale;

  AppLocalizations(this.locale);

  static const Locale zhHantLocale =
      Locale.fromSubtags(languageCode: 'zh', scriptCode: 'Hant');

  static AppLocalizations of(BuildContext context) {
    return Localizations.of<AppLocalizations>(context, AppLocalizations) ??
        AppLocalizations(const Locale('zh'));
  }

  static const LocalizationsDelegate<AppLocalizations> delegate =
      _AppLocalizationsDelegate();

  static const List<Locale> supportedLocales = [
    Locale('zh'), // 简体中文
    zhHantLocale, // 繁體中文
    Locale('ja'), // 日本語
    Locale('en'), // English
  ];

  static bool isTraditionalChineseLocale(Locale locale) {
    if (locale.languageCode != 'zh') return false;
    if (locale.scriptCode?.toLowerCase() == 'hant') return true;
    final country = locale.countryCode?.toUpperCase();
    return country == 'TW' || country == 'HK' || country == 'MO';
  }

  /// 系统语言解析：自动将 zh_TW / zh_HK / zh_MO / zh_Hant 映射到繁体中文，ja 映射到日语，en 映射到英语
  static Locale resolveLocale(
    Locale? deviceLocale,
    Iterable<Locale> supported,
  ) {
    if (deviceLocale == null) return const Locale('zh');
    if (deviceLocale.languageCode == 'ja') return const Locale('ja');
    if (deviceLocale.languageCode == 'en') return const Locale('en');
    if (deviceLocale.languageCode == 'zh') {
      return isTraditionalChineseLocale(deviceLocale)
          ? zhHantLocale
          : const Locale('zh');
    }
    return const Locale('zh');
  }

  bool get isEnglish => locale.languageCode == 'en';
  bool get isJapanese => locale.languageCode == 'ja';
  bool get isTraditionalChinese => isTraditionalChineseLocale(locale);
  bool get isSimplifiedChinese =>
      !isEnglish && !isJapanese && !isTraditionalChinese;

  /// 传给后端 AI / 翻译 / 刮削 API 的标准语言代码
  String get apiLangCode {
    if (isTraditionalChinese) return 'zh-TW';
    if (isJapanese) return 'ja';
    if (isEnglish) return 'en';
    return 'zh-CN';
  }

  /// 测试与完整性检查可访问全部 key。
  static Map<String, String> get zhStrings => _zhStrings;
  static Map<String, String> get zhTwStrings => zhTwStringsMap;
  static Map<String, String> get jaStrings => jaStringsMap;
  static Map<String, String> get enStrings => _enStrings;

  /// 获取当前语言的翻译表
  Map<String, String> get _localizedStrings {
    if (isEnglish) return _enStrings;
    if (isJapanese) return jaStringsMap;
    if (isTraditionalChinese) return zhTwStringsMap;
    return _zhStrings;
  }

  /// 获取翻译文本，找不到时返回 key
  String translate(String key) {
    return _localizedStrings[key] ?? key;
  }

  /// 获取带占位符替换的翻译文本，如 `{name}`、`{count}`
  String format(String key, Map<String, Object?> params) {
    var text = translate(key);
    for (final entry in params.entries) {
      text = text.replaceAll('{${entry.key}}', '${entry.value ?? ''}');
    }
    return text;
  }

  /// 相对时间格式化
  String formatRelativeTime(DateTime dt) {
    final diff = DateTime.now().difference(dt);
    if (diff.inMinutes < 1) return translate('time_just_now');
    if (diff.inMinutes < 60) {
      return format('time_minutes_ago', {'n': diff.inMinutes});
    }
    if (diff.inHours < 24) {
      return format('time_hours_ago', {'n': diff.inHours});
    }
    if (diff.inDays < 7) {
      return format('time_days_ago', {'n': diff.inDays});
    }
    return '${dt.month}/${dt.day}';
  }

  // ============================================================
  // 通用
  // ============================================================
  String get appTitle => translate('app_title');
  String get cancel => translate('cancel');
  String get confirm => translate('confirm');
  String get save => translate('save');
  String get delete => translate('delete');
  String get edit => translate('edit');
  String get create => translate('create');
  String get refresh => translate('refresh');
  String get search => translate('search');
  String get close => translate('close');
  String get loading => translate('loading');
  String get noData => translate('no_data');
  String get error => translate('error');
  String get retry => translate('retry');
  String get selectAll => translate('select_all');
  String get batchDelete => translate('batch_delete');

  // ============================================================
  // 导航
  // ============================================================
  String get navHome => translate('nav_home');
  String get navSearch => translate('nav_search');
  String get navStats => translate('nav_stats');
  String get navSettings => translate('nav_settings');

  // ============================================================
  // 首页
  // ============================================================
  String get sortAddedAt => translate('sort_added_at');
  String get sortTitle => translate('sort_title');
  String get sortLastRead => translate('sort_last_read');
  String get sortRating => translate('sort_rating');
  String get sortPageCount => translate('sort_page_count');
  String get filterAll => translate('filter_all');
  String get filterComic => translate('filter_comic');
  String get filterNovel => translate('filter_novel');
  String get filterFavorites => translate('filter_favorites');
  String get noContent => translate('no_content');

  // ============================================================
  // 设置
  // ============================================================
  String get settings => translate('settings');
  String get account => translate('account');
  String get admin => translate('admin');
  String get user => translate('user');
  String get serverAddress => translate('server_address');
  String get serverInfo => translate('server_info');
  String get about => translate('about');
  String get version => translate('version');
  String get dataManagement => translate('data_management');
  String get batchScrapeMetadata => translate('batch_scrape_metadata');
  String get batchScrapeDesc => translate('batch_scrape_desc');
  String get logout => translate('logout');
  String get logoutConfirm => translate('logout_confirm');
  String get switchServer => translate('switch_server');
  String get tagManager => translate('tag_manager');
  String get favorites => translate('favorites');

  // ============================================================
  // 标签管理
  // ============================================================
  String get tagManagerTitle => translate('tag_manager_title');
  String get tags => translate('tags');
  String get categories => translate('categories');
  String get searchTags => translate('search_tags');
  String get searchCategories => translate('search_categories');
  String get noTags => translate('no_tags');
  String get noCategories => translate('no_categories');
  String get noMatchingTags => translate('no_matching_tags');
  String get noMatchingCategories => translate('no_matching_categories');
  String get renameTag => translate('rename_tag');
  String get changeColor => translate('change_color');
  String get selectColor => translate('select_color');
  String get tagName => translate('tag_name');
  String get enterNewName => translate('enter_new_name');
  String get mergeTags => translate('merge_tags');
  String get mergeTagsDesc => translate('merge_tags_desc');
  String get createCategory => translate('create_category');
  String get categoryName => translate('category_name');
  String get editCategory => translate('edit_category');
  String get confirmDelete => translate('confirm_delete');
  String get deleteIrreversible => translate('delete_irreversible');

  // ============================================================
  // 收藏
  // ============================================================
  String get myFavorites => translate('my_favorites');
  String get noFavorites => translate('no_favorites');
  String get browsAndAdd => translate('brows_and_add');
  String get removedFromFavorites => translate('removed_from_favorites');

  // ============================================================
  // 认证
  // ============================================================
  String get login => translate('login');
  String get register => translate('register');
  String get username => translate('username');
  String get password => translate('password');
  String get nickname => translate('nickname');
  String get loginFailed => translate('login_failed');
  String get registerFailed => translate('register_failed');
  String get serverConfig => translate('server_config');
  String get cannotConnectServer => translate('cannot_connect_server');

  // ============================================================
  // 阅读器
  // ============================================================
  String get novel => translate('novel');
  String get viewChapterRecap => translate('view_chapter_recap');
  String get chapterRecapTitle => translate('chapter_recap_title');
  String get generatingChapterRecap => translate('generating_chapter_recap');
  String get noChapterRecap => translate('no_chapter_recap');
  String get chapterRecapFailed => translate('chapter_recap_failed');
  String get regenerate => translate('regenerate');
  String get collapse => translate('collapse');
}

class _AppLocalizationsDelegate
    extends LocalizationsDelegate<AppLocalizations> {
  const _AppLocalizationsDelegate();

  @override
  bool isSupported(Locale locale) {
    return ['zh', 'ja', 'en'].contains(locale.languageCode);
  }

  @override
  Future<AppLocalizations> load(Locale locale) async {
    return AppLocalizations(locale);
  }

  @override
  bool shouldReload(_AppLocalizationsDelegate old) => false;
}

// ============================================================
// 简体中文翻译
// ============================================================
const Map<String, String> _zhStrings = {
  // 听书与有声书
  'listening': '听书',
  'listening_playing': '朗读中',
  'listening_paused': '已暂停',
  'listening_previous': '上一段',
  'listening_next': '下一段',
  'listening_pause': '暂停朗读',
  'listening_resume': '继续朗读',
  'listening_stop': '停止朗读',
  'listening_rate': '语速',
  'listening_voice': '音色',
  'listening_voice_auto': '自动选择音色',
  'listening_minimize': '收起听书面板',
  'listening_loading_next': '正在加载下一章…',
  'listening_empty_chapter': '本章没有可朗读的文字',
  'listening_engine_unavailable': '手机未启动语音引擎，请在系统的文字转语音设置中安装或启用引擎',
  'listening_voice_unavailable': '缺少适用的离线语音。请切换音色，或在系统的文字转语音设置中下载对应语言',
  'listening_audio_unavailable': '音频正被其他应用占用，请稍后重试',
  'listening_failed': '朗读失败，请重试',
  'listening_preparing': '正在准备语音…',
  'listening_engine_offline_pack': '离线音频',
  'listening_engine_server': '在线神经语音',
  'listening_engine_on_device': '离线神经语音',
  'listening_engine_system': '系统语音',
  'listening_switched_engine': '已切换到「{engine}」继续播放',
  'listening_sleep_timer': '定时关闭',
  'listening_sleep_minutes': '{minutes} 分钟后',
  'listening_sleep_chapter_end': '播完本章',
  'listening_sleep_off': '取消定时',
  'listening_sleep_remaining': '{time} 后停止',
  'listening_sleep_at_chapter_end': '本章结束后停止',
  'listening_segments': '朗读列表',
  'listening_from_here': '从这里听',
  'listening_voice_pack_hint': '当前使用系统语音。下载离线语音包后，断网也能听到自然的神经语音',
  'listening_voice_pack_download': '去下载',
  'listening_server_unavailable': '服务器语音暂不可用，已使用本机语音',
  'audiobook_settings': '听书',
  'audiobook_settings_desc': '服务端语音、播放引擎与离线语音包',
  'audiobook_engine': '听书引擎',
  'audiobook_engine_auto': '自动（离线音频 > 在线 > 端侧 > 系统）',
  'audiobook_engine_locked': '锁定的引擎不可用时会自动按优先级降级',
  'audiobook_ai_script': 'AI 多角色剧本',
  'audiobook_ai_script_desc': '在线时由 AI 区分旁白与角色（可能消耗服务端 AI 额度）',
  'audiobook_multi_voice': '多角色音色',
  'audiobook_multi_voice_desc': '对白按角色性别使用不同音色；关闭后全部使用旁白音色',
  'audiobook_voice_packs': '离线语音包',
  'audiobook_voice_packs_desc': '下载到本机后，断网也能用神经语音朗读',
  'audiobook_server_checking': '正在检测服务器语音…',
  'audiobook_server_unreachable': '无法连接服务器（离线时自动使用本机语音）',
  'audiobook_server_disabled': '服务器未开启神经语音合成',
  'audiobook_server_no_permission': '当前账号无权使用服务器语音',
  'audiobook_server_ready': '服务器神经语音可用',
  'audiobook_server_ready_provider': '服务器神经语音可用（{provider}）',
  'audiobook_server_narrator': '旁白音色',
  'audiobook_server_default_voice': '跟随服务器设置',
  'audiobook_server_male': '男声',
  'audiobook_server_female': '女声',
  'audiobook_server_thought': '心理活动音色',
  'audiobook_server_system': '系统提示音色',
  'audiobook_server_single_voice_hint': '开启 AI 多角色剧本后可按角色切换音色。',
  'audiobook_server_preview': '试听当前语音',
  'audiobook_server_preview_stop': '停止试听',
  'audiobook_server_preview_sample': '你好，欢迎使用弄文阅读。今天，让我们一起开启一段新的故事。',
  'audiobook_server_preview_error': '语音试听失败，请检查服务端设置或网络。',
  'audiobook_server_manage': '服务端语音设置',
  'audiobook_server_error': '服务端语音操作失败。',
  'audiobook_server_saved': '已保存服务端语音设置。',
  'audiobook_server_enabled': '启用服务端神经语音',
  'audiobook_server_restricted': '仅限开通 AI 权限的用户',
  'audiobook_server_provider': '语音服务',
  'audiobook_server_openai': 'OpenAI 兼容',
  'audiobook_server_pitch': '音高偏移（Hz）',
  'audiobook_server_volume': '音量偏移（%）',
  'audiobook_server_preset': '服务预设',
  'audiobook_server_model': '语音模型',
  'audiobook_server_format': '音频格式',
  'audiobook_server_voice_list': '可选音色 ID',
  'audiobook_server_emotion': '情绪传递方式',
  'audiobook_server_no_emotion': '不传递情绪',
  'audiobook_server_key_hint': '留空保留已保存的密钥',
  'audiobook_server_clear_key': '保存时清除现有密钥',
  'audiobook_server_voice_list_hint': '多个音色 ID 用逗号隔开',
  'audiobook_server_casting': '角色音色',
  'audiobook_server_recommended': '恢复推荐音色',
  'audiobook_server_no_recommended': '当前服务没有推荐音色。',
  'audiobook_server_limits': '合成和缓存',
  'audiobook_server_numeric_range': '请输入 {min} 到 {max} 之间的数字',
  'audiobook_server_rate': '默认语速',
  'audiobook_server_cache_size': '缓存上限（MB）',
  'audiobook_server_concurrency': '并发合成上限',
  'audiobook_server_timeout': '合成超时（秒）',
  'audiobook_server_test': '测试当前配置',
  'audiobook_server_cache': '服务端语音缓存',
  'audiobook_server_cache_stats': '{count} 个片段 · {used} / {limit} MB',
  'audiobook_server_clear_cache': '清除服务器语音缓存',
  'audiobook_server_clear_cache_confirm': '已缓存的语音会在下次播放时重新生成。',
  'audiobook_active_pack': '当前：{name}',

  // 离线语音包页
  'vp_unsupported': '当前平台不支持端侧神经语音，请使用 Android / iOS 客户端。',
  'vp_intro':
      '语音模型不随安装包分发。下载后保存在本机，飞行模式下也能用神经语音朗读；没有离线音频、也连不上服务器时自动使用这里选中的语音包。支持导入 sherpa-onnx 的 .tar.bz2 / .zip 语音包。',
  'vp_filter_all': '全部',
  'vp_filter_male': '男声',
  'vp_filter_female': '女声',
  'vp_filter_other': '其他',
  'vp_empty': '没有符合条件的语音包',
  'vp_import_tooltip': '导入本地语音包',
  'vp_mirror_tooltip': '下载加速',
  'vp_mirror_desc':
      '可填写 GitHub 下载代理前缀（以 https:// 开头），下载地址将拼接在其后；也可用 {url} 表示原地址。文件仍会做 SHA256 校验。留空则直连。',
  'vp_installed_toast': '「{name}」已安装，可以离线听书了',
  'vp_delete_title': '删除语音包',
  'vp_delete_confirm': '确定删除「{name}」？删除后离线时将改用系统语音。',
  'vp_preview_failed': '试听失败：{error}',
  'vp_narrator_voice': '旁白音色',
  'vp_narrator_voice_desc': '对白的男声/女声由多角色设置自动分配',
  'vp_imported_verified': '已导入「{name}」（SHA256 校验通过）',
  'vp_imported_unverified': '已导入「{name}」（未校验的自定义语音包）',
  'vp_import_failed': '导入失败：{error}',
  'vp_status_downloading': '下载中{percent} · {received} / {total}',
  'vp_status_verifying': '正在校验 SHA256…',
  'vp_status_extracting': '正在解包安装…',
  'vp_status_failed': '安装失败',
  'vp_status_not_installed': '未安装 · {size}',
  'vp_status_missing': '缺少 {files}，点击补全',
  'vp_status_installed': '已安装 · {size} · {verified}',
  'vp_verified': '已校验',
  'vp_unverified': '未校验',
  'vp_in_use': '当前使用',
  'vp_pause': '暂停',
  'vp_repair': '补全',
  'vp_download': '下载',
  'vp_set_active': '设为当前',
  'vp_preview': '试听',

  // 通用与时间
  'app_title': '弄文阅读',
  'app_subtitle': '漫画/小说阅读器',
  'cancel': '取消',
  'confirm': '确定',
  'save': '保存',
  'delete': '删除',
  'edit': '编辑',
  'create': '创建',
  'refresh': '刷新',
  'search': '搜索',
  'close': '关闭',
  'loading': '加载中...',
  'no_data': '暂无数据',
  'error': '出错了',
  'retry': '重试',
  'select_all': '全选',
  'select_all_page': '全选本页',
  'invert_selection': '反选',
  'delete_selected': '删除选中',
  'exit_batch_mode': '退出多选',
  'batch_delete': '批量删除',
  'batch_delete_manage': '批量删除管理',
  'selected_count': '已选 {count} 项',
  'deleted_count': '已删除 {count} 项',
  'batch_delete_failed': '批量删除失败: {error}',
  'time_just_now': '刚刚',
  'time_minutes_ago': '{n}分钟前',
  'time_hours_ago': '{n}小时前',
  'time_days_ago': '{n}天前',

  // 问候语
  'greeting_morning': '早安，翻开新的一章 ✨',
  'greeting_noon': '午间小憩，读两页放松一下',
  'greeting_afternoon': '午后好时光，沉浸书海吧',
  'greeting_evening': '晚风正好，挑一本喜欢的看',
  'greeting_night': '深夜静读模式，注意护眼哦',

  // 导航
  'nav_home': '首页',
  'nav_search': '搜索',
  'nav_stats': '统计',
  'nav_settings': '设置',

  // 首页与书架
  'continue_reading': '继续阅读',
  'shelf_mode_series': '作品',
  'shelf_mode_files': '文件',
  'all_libraries': '全部书库',
  'collections': '合集',
  'view_list': '列表视图',
  'view_grid': '网格视图',
  'sort': '排序',
  'filter': '筛选',
  'sort_added_at': '最近添加',
  'sort_title': '标题',
  'sort_last_read': '最近阅读',
  'sort_rating': '评分',
  'sort_page_count': '页数',
  'filter_all': '全部',
  'filter_comic': '漫画',
  'filter_novel': '小说',
  'filter_favorites': '收藏',
  'no_content': '暂无内容',
  'shelf_empty_title': '书库空空如也',
  'shelf_empty_subtitle': '添加一些漫画或小说，开始今天的阅读冒险吧 ✨',
  'dir_categories': '目录分类',
  'dir_all_works': '全部作品',
  'dir_back_parent': '返回上级',
  'dir_work_count': '{count} 部作品',
  'prev_page': '上一页',
  'next_page': '下一页',
  'badge_series': '作品',
  'badge_novel': '小说',
  'count_items': '{count} 项',
  'count_chapters': '{count} 章',
  'count_pages': '{count} 页',

  // 搜索页
  'search_page_title': '发现与搜索',
  'search_page_subtitle': '按书名、作者或彩色标签探索书库',
  'search_hint': '搜索漫画、小说、作者…',
  'search_reset': '重置条件',
  'search_results': '搜索结果',
  'search_no_results_title': '没有找到相关作品',
  'search_no_results_desc': '试试换个关键词，或者点上面的彩色标签逛逛',
  'search_prompt_title': '想读点什么？',
  'search_prompt_desc': '输入书名、作者，或直接点选上方标签快速筛选 ✨',

  // 统计页
  'stats_title': '阅读统计',
  'stats_subtitle': '记录每一段沉浸在字里行间的时光',
  'stats_load_failed': '统计加载失败',
  'stats_reload': '重新加载',
  'stats_total_time': '累计沉浸阅读',
  'stats_sessions': '阅读场次',
  'stats_comics_read': '已读作品',
  'stats_unit_times': '次',
  'stats_unit_books': '本',
  'stats_daily': '每日阅读',
  'stats_daily_empty': '还没有每日阅读数据，先读几页吧 ✨',
  'stats_daily_tooltip_sessions': '{date}\n{count} 次阅读',
  'stats_recent': '最近阅读',
  'stats_recent_empty': '还没有阅读足迹',
  'stats_page_range': '第{start}-{end}页 · {duration}',
  'stats_unrecorded': '未记录',
  'stats_sec': '{n}秒',
  'stats_min': '{n}分钟',
  'stats_hour_min': '{h}小时{m}分钟',
  'stats_rank_1': '初翻扉页',
  'stats_rank_2': '书页拾光',
  'stats_rank_3': '沉浸读者',
  'stats_rank_4': '书海漫游者',
  'stats_rank_5': '深夜藏书家',

  // 设置与主题、语言
  'settings': '设置',
  'appearance_theme': '外观与主题',
  'theme_mode_system': '跟随系统',
  'theme_mode_light': '白昼',
  'theme_mode_dark': '深空',
  'language_setting': '语言',
  'language_system': '跟随系统',
  'language_zh': '简体中文',
  'language_zh_tw': '繁體中文',
  'language_ja': '日本語',
  'language_en': 'English',
  'palette_nebula': '星云夜空',
  'palette_aurora': '极光幻影',
  'palette_ocean': '深海迷境',
  'palette_forest': '暗夜森林',
  'palette_midnight': '午夜爵士',
  'palette_daylight': '晴空白昼',
  'palette_peach': '蜜桃甜心',
  'palette_mint': '薄荷清新',
  'palette_lavender': '薰衣草梦',
  'palette_sakura': '樱花粉黛',
  'palette_short_nebula': '星云',
  'palette_short_aurora': '极光',
  'palette_short_ocean': '深海',
  'palette_short_forest': '暗夜',
  'palette_short_midnight': '午夜',
  'palette_short_daylight': '晴空',
  'palette_short_peach': '蜜桃',
  'palette_short_mint': '薄荷',
  'palette_short_lavender': '薰衣',
  'palette_short_sakura': '樱花',
  'route_primary': '主线路',
  'route_backup': '备用线路',
  'route_measuring': '测速中…',
  'route_unreachable': '不可达',
  'route_unchecked': '未检测',
  'server_settings_subtitle': '地址、线路与服务器列表',
  'account': '账户',
  'admin': '管理员',
  'user': '普通用户',
  'server_address': '服务器地址',
  'server_info': '服务器信息',
  'about': '关于',
  'version': '版本',
  'version_unavailable': '暂时无法读取版本',
  'data_management': '数据管理',
  'admin_tools': '管理工具',
  'favorites': '我的收藏',
  'favorites_desc': '查看和管理收藏的书籍',
  'collections_manage': '合集管理',
  'collections_manage_desc': '管理系列分组与合集',
  'offline_cache': '离线缓存',
  'offline_cache_desc': '下载书籍到本地，离线也能阅读',
  'offline_cache_downloading': '下载中 {count} 本',
  'offline_cache_cached': '已缓存 {count} 本 · {size}',
  'tag_manager': '标签与分类管理',
  'tag_manager_desc': '管理标签和分类',
  'scan_library': '扫描文库',
  'scan_library_desc': '重新扫描漫画和电子书目录',
  'scan_library_triggered': '扫描文库已触发，后台正在同步...',
  'scan_library_failed': '扫描失败: {error}',
  'batch_scrape_metadata': '批量刮削元数据',
  'batch_scrape_desc': '从在线数据源自动获取元数据',
  'upload_files': '上传文件',
  'upload_files_desc': '上传漫画/小说到书库',
  'scan_rules': '扫描规则',
  'scan_rules_desc': 'AI 智能识别 + 虚拟归类',
  'folder_tree_stats': '文件夹统计',
  'folder_tree_stats_desc': '查看文件夹层级结构与统计',
  'site_settings': '站点设置',
  'site_settings_desc': '电子书类型识别策略等',
  'logout': '退出登录',
  'logout_confirm': '确定要退出登录吗？',
  'switch_server': '切换服务器',

  // 标签管理
  'tag_manager_title': '标签与分类管理',
  'tags': '标签',
  'categories': '分类',
  'search_tags': '搜索标签...',
  'search_categories': '搜索分类...',
  'no_tags': '暂无标签',
  'no_categories': '暂无分类',
  'no_matching_tags': '未找到匹配的标签',
  'no_matching_categories': '未找到匹配的分类',
  'rename_tag': '重命名标签',
  'change_color': '修改颜色',
  'select_color': '选择颜色',
  'tag_name': '标签名称',
  'enterNewName': '输入新名称',
  'enter_new_name': '输入新名称',
  'merge_tags': '合并标签',
  'merge_tags_desc': '选择要保留的目标标签（其他标签将合并到该标签）：',
  'create_category': '新建分类',
  'category_name': '分类名称',
  'edit_category': '编辑分类',
  'confirm_delete': '确认删除',
  'delete_irreversible': '此操作不可撤销。',

  // 收藏
  'my_favorites': '我的收藏',
  'no_favorites': '暂无收藏',
  'brows_and_add': '浏览书架并添加收藏',
  'removed_from_favorites': '已取消收藏',

  // 认证
  'login': '登录',
  'register': '注册',
  'username': '用户名',
  'password': '密码',
  'nickname': '昵称',
  'login_failed': '登录失败',
  'register_failed': '注册失败',
  'server_config': '服务器配置',
  'cannot_connect_server': '无法连接到服务器',

  // 阅读器
  'novel': '小说',
  'view_chapter_recap': '查看前情提要',
  'chapter_recap_title': '前情提要',
  'generating_chapter_recap': '生成前情提要中...',
  'no_chapter_recap': '暂无前情提要',
  'chapter_recap_failed': '生成前情提要失败',
  'regenerate': '重新生成',
  'collapse': '收起',

  // 批量删除与删除确认
  'batch_delete_selected': '共选中 {count} 项',
  'batch_delete_series_part': '含 {count} 个目录作品',
  'batch_delete_multi_format_part': '含 {count} 部多格式合并作品',
  'batch_delete_desc': '{parts}，预计涉及 {files} 个文件/章节。请选择删除方式：',
  'batch_delete_title': '批量删除 ({count})',
  'batch_deleted_toast': '已删除 {count} 项',
  'batch_delete_failed_error': '批量删除失败: {error}',
  'delete_err_forbidden': '权限不足：仅全局管理员可执行删除操作',
  'delete_err_failed': '请求失败',
  'delete_record_only': '仅移除记录',
  'delete_record_only_desc': '从书库移除并忽略自动扫描，保留磁盘源文件',
  'delete_with_files': '同时删除磁盘源文件',
  'delete_with_files_desc': '彻底删除源文件并自动清理空子目录（不可恢复）',
  'delete_editions_count': '同时删除关联的全部 {count} 个格式版本',
  'delete_editions_multi': '多格式作品同时删除关联的所有格式版本',
  'delete_confirm_files': '删除源文件',
  'delete_confirm_remove': '确认移除',

  // 离线音频下载
  'oa_checking': '正在检测服务器语音合成…',
  'oa_unreachable': '无法连接服务器',
  'oa_disabled': '服务器未开启语音合成，暂不能下载音频',
  'oa_no_permission': '当前账号无权使用服务器语音合成',
  'oa_hint': '音频由服务器神经语音生成，约 3–5 MB/章，可在离线书架单独清理',
  'oa_text_only': '仅文本（默认）',
  'oa_text_only_desc': '下载章节文字，离线阅读和系统/端侧语音朗读',
  'oa_next_10': '文本 + 音频：后续 10 章',
  'oa_next_30': '文本 + 音频：后续 30 章',
  'oa_from_chapter_count': '从第 {start} 章起 {count} 章',
  'oa_all_book': '文本 + 音频：全书',
  'oa_all_book_desc': '共 {total} 章，耗时较长',
  'oa_download_title': '下载离线音频',
  'oa_offline_download_title': '离线下载',
  'oa_start_download': '开始下载',
  'oa_downloading_progress': '音频下载中 {done}/{total} 章{chapter}',
  'oa_downloading_chapter_seg': ' · 第 {chapter} 章 {done}/{total}',
  'oa_download_failed': '音频下载失败',
  'oa_ready_status': '离线音频 {chapters} 章 · {size}{paused}',
  'oa_paused_suffix': ' · 已暂停',
  'oa_none': '无离线音频',
  'oa_pause_tooltip': '暂停音频下载',
  'oa_resume_online_tooltip': '联网后继续',
  'oa_resume_tooltip': '继续下载音频',
  'oa_delete_only_tooltip': '仅清理音频',
  'oa_clear_title': '清理离线音频',
  'oa_clear_confirm': '只删除《{title}》的离线音频，保留文字缓存和阅读进度。',
  'oa_clear_action': '清理',
  'oa_need_server': '下载音频需要连接服务器',
  'oa_other_server': '这本书缓存自其他服务器，切换到该服务器后再下载音频',

  // 收藏页面
  'fav_load_failed': '加载失败: {error}',
  'fav_load_more_failed': '加载更多失败: {error}',
  'fav_title_count': '我的收藏 ({count})',

  // 登录与注册页面
  'login_create_admin': '创建管理员',
  'login_create_account': '创建账户',
  'login_welcome_back': '欢迎回来',
  'login_first_setup_desc': '首次使用，请创建管理员账户',
  'login_register_desc': '注册一个新账户开始阅读',
  'login_signin_desc': '登录以继续你的阅读之旅',
  'login_username_hint': '请输入用户名',
  'login_nickname_optional': '昵称（可选）',
  'login_nickname_hint': '给自己取个名字',
  'login_password_hint': '请输入密码',
  'login_please_wait': '请稍候…',
  'login_have_account': '已有账户？ ',
  'login_no_account': '没有账户？ ',
  'login_go_signin': '去登录',
  'login_go_register': '去注册',
  'login_switch_server': '切换服务器',
  'login_mood_idle': '今天想读点什么？',
  'login_mood_register': '开启你的阅读新篇章',
  'login_mood_setup': '准备点亮第一座书房',
  'login_mood_username': '很高兴见到你',
  'login_mood_password_hidden': '悄悄输入密码中…',
  'login_mood_password_visible': '偷看一眼密码',
  'login_mood_submitting': '正在推开书房大门…',
  'login_mood_error': '唔，再试一次吧',
  'login_mood_boop_1': '滴！书签已就位',
  'login_mood_boop_2': '翻开下一页吧',
  'login_mood_boop_3': '弄文陪你一起读',

  // 服务器配置与线路设置
  'srv_unreachable_saved': '服务器暂时不可达，地址已保存，可进入离线缓存',
  'srv_connect_failed_saved': '连接失败：{error}\n服务器地址已保留',
  'srv_settings_title': '服务器设置',
  'srv_offline_shelf': '离线书架',
  'srv_connect_heading': '连接到 Nowen Reader',
  'srv_connect_desc': '填写同一服务器的内网和公网地址，自动使用延迟更低的线路。也可以只填写一个地址。配置会保存在本机。',
  'srv_primary_url': '主线路地址',
  'srv_backup_url': '备用线路地址（可选）',
  'srv_backup_same_error': '备用线路不能与主线路相同',
  'srv_route_mode': '线路模式',
  'srv_mode_auto': '自动 · 低延迟优先',
  'srv_mode_primary': '仅使用主线路',
  'srv_mode_backup': '仅使用备用线路',
  'srv_backup_required': '请先填写备用线路地址',
  'srv_verify_note': '首次验证需要两条线路同时可达并登录。验证成功后保留结果；在外网暂时无法访问内网时，仍可使用公网线路。',
  'srv_connecting': '正在连接…',
  'srv_connect_button': '连接服务器',
  'srv_offline_enter_shelf': '服务器不可达，进入离线书架',
  'srv_recent': '最近使用',
  'srv_user_label': '用户：{user}',
  'srv_remove_history': '从历史中移除',
  'route_title': '线路与延迟',
  'route_edit_urls': '编辑地址',
  'route_active_semantic': '当前使用线路',
  'route_active_suffix': ' · 当前使用',
  'route_reverify': '重新验证线路',
  'route_last_measured': '最近检测：{time}',
  'route_retest': '重新测速',
  'route_footer_note':
      '前台每 30 秒检测一次；自动模式优先使用低延迟线路，延迟接近时保持当前连接。手动模式只测速。响应延迟不代表下载速度。',
  'route_v_verified': '已验证：两条线路属于同一服务器',
  'route_v_mismatch': '身份不一致：自动模式仅使用主线路，请检查地址',
  'route_v_auth_required': '请先登录，再验证两条线路',
  'route_v_auth_failed': '线路认证失败，请确认地址并重新登录后验证',
  'route_v_deferred': '等待两条线路同时可达后验证，当前可用线路可继续使用',
  'route_v_unavailable': '验证接口暂时不可用，请检查地址路径和服务器版本',
  'route_v_pending': '两条线路同时可达且登录后，将自动核对服务器身份',

  // 离线缓存书架
  'cache_title_with_brand': '{brand} · 离线书架',
  'cache_clear_all': '清空所有缓存',
  'cache_offline_banner': '当前离线，已缓存小说仍可阅读。',
  'cache_checking': '检测中…',
  'cache_reconnect': '重新连接',
  'cache_summary_ready': '可离线',
  'cache_summary_downloading': '下载中',
  'cache_summary_storage': '占用空间',
  'cache_books_count': '{count} 本',
  'cache_empty_title': '暂无离线缓存',
  'cache_empty_offline_hint': '联网后在书籍详情页点击“缓存离线”',
  'cache_empty_online_hint': '在书籍详情页点击“缓存离线”即可下载',
  'cache_check_server': '检查服务器地址',
  'cache_still_offline': '服务器仍不可达，继续使用离线模式',
  'cache_delete_title': '删除缓存',
  'cache_delete_confirm': '确定删除这本书的离线缓存吗？离线音频会一并删除。',
  'cache_resume_need_server': '恢复下载需要连接服务器',
  'cache_clear_all_confirm': '此操作会删除所有离线书籍（含离线音频）和本地阅读进度，且不可恢复。',
  'cache_clear_action': '清空',
  'cache_wifi_only': '仅 Wi-Fi 下载',
  'cache_wifi_only_desc': '开启后仅在 Wi-Fi 环境下自动缓存',
  'cache_pause': '暂停',
  'cache_continue_download': '继续下载',
  'cache_read_offline': '离线阅读',
  'cache_read_cached_chapters': '阅读已缓存章节',
  'cache_status_cached': '已缓存',
  'cache_status_downloading': '下载中',
  'cache_status_paused': '已暂停',
  'cache_status_failed': '失败',
  'cache_status_not_cached': '未缓存',

  // 服务器管理页
  'srv_list_title': '服务器列表',
  'srv_list_desc': '管理之前登录过的服务器',
  'srv_switch_desc': '连接其他服务器',
  'srv_cannot_connect_url': '无法连接到 {url}',
  'srv_add': '添加',
  'srv_no_history': '暂无服务器记录',
  'srv_current_badge': '当前',

  // 详情页原地刷新磁盘文件 & 相似作品
  'detail_refresh_chapters': '刷新章节',
  'detail_refresh_pages': '刷新页数',
  'detail_refresh_file_desc': '重新解析磁盘文件，同步最新章节/页数与大小',
  'detail_refresh_file_updated': '已同步更新：{prev} → {next} {unit}',
  'detail_refresh_file_up_to_date': '已是最新（{count} {unit}）',
  'detail_refresh_file_unsupported': '当前服务端版本暂不支持单本原地刷新',
  'detail_refresh_file_failed': '刷新文件失败，请稍后重试',
  'detail_unit_chapters': '章',
  'detail_unit_pages': '页',
  'detail_similar_works': '相似作品',

  // 首页推荐 & 随机挑书
  'home_recommendations': '猜你喜欢',
  'home_recommendations_shuffle': '换一批',
  'rec_reason_similar_tags': '标签相似',
  'rec_reason_similar_genre': '题材相近',
  'rec_reason_same_author': '同作者作品',
  'rec_reason_same_category': '同分类作品',
  'rec_reason_tag_match': '符合你的标签偏好',
  'rec_reason_genre_match': '符合你的题材偏好',
  'rec_reason_highly_rated': '高分精选',
  'rec_reason_unread': '尚未阅读',
  'rec_reason_recommended': '为你推荐',
  'home_random_pick': '随机挑书',
  'home_random_subtitle': '从当前书架筛选范围内为你随机抽取一本',
  'home_random_another': '换一本',
  'home_random_open': '打开查看',
  'home_random_picking': '正在为你挑选下一本…',
  'home_random_empty': '当前书架范围暂无可抽取的作品',
  'home_random_failed': '抽取失败，请检查网络连接',
  'home_random_retry': '重试',
  'home_random_series_count': '{count} 册/章',
  'home_random_pages_count': '{count} 页',
  'home_random_chapters_count': '{count} 章',

  // 漫画 AI 页面翻译
  'ai_translate_page': 'AI 页面翻译',
  'ai_translate_loading': '正在识别并翻译第 {page} 页…',
  'ai_translate_cached': '已缓存',
  'ai_translate_refresh': '重新翻译',
  'ai_translate_source_auto': '自动检测',
  'ai_translate_summary': '整页简述',
  'ai_translate_raw_text': '查看识别原文',
  'ai_translate_empty': '当前页面未识别到可翻译的文字',
  'ai_translate_failed': '页面翻译失败，请稍后重试',
  'ai_translate_vision_unsupported': '当前服务端 AI 模型不支持图片视觉识别',
  'ai_translate_retry': '重试',
  'ai_bubble_dialog': '对白',
  'ai_bubble_narration': '旁白',
  'ai_bubble_sfx': '拟声词',
  'ai_bubble_sign': '标识',
  'ai_bubble_thought': '内心独白',

  // 阅读目标 & AI 目标推荐
  'stats_goals': '阅读目标',
  'stats_goal_manage': '设置',
  'stats_goal_empty_hint': '设定每日或每周阅读目标，保持稳定阅读节奏',
  'stats_goal_set_now': '立即设置',
  'stats_goal_daily': '每日阅读目标',
  'stats_goal_weekly': '每周阅读目标',
  'stats_goal_achieved': '已达成',
  'stats_goal_mins_progress': '阅读时长：{current} / {target} 分钟',
  'stats_goal_books_progress': '阅读本数：{current} / {target} 本',
  'stats_goal_target_mins': '目标时长（分钟）',
  'stats_goal_target_books': '目标本数（可选）',
  'stats_goal_target_books_hint': '留空或填 0 表示不限制',
  'stats_goal_save': '保存目标',
  'stats_goal_delete': '删除',
  'stats_goal_saved': '阅读目标已保存',
  'stats_goal_deleted': '阅读目标已删除',
  'stats_goal_invalid': '请至少设置一个大于 0 的时长或本数目标',
  'stats_goal_save_failed': '保存失败，请稍后重试',
  'stats_goal_ai_recommend': 'AI 智能推荐目标',
  'stats_goal_ai_loading': '正在分析你的阅读习惯…',
  'stats_goal_ai_apply': '填入当前表单',
  'stats_goal_ai_apply_both': '一键保存每日与每周',
  'stats_goal_ai_applied': '已应用 AI 推荐的阅读目标',
  'stats_goal_ai_failed': 'AI 推荐暂时不可用，请稍后重试',
  'stats_goal_ai_daily_suggest': '建议每日：{mins} 分钟 · {books} 本',
  'stats_goal_ai_weekly_suggest': '建议每周：{mins} 分钟 · {books} 本',
};

// ============================================================
// English 翻译
// ============================================================
const Map<String, String> _enStrings = {
  // Listening & Audiobook
  'listening': 'Listen',
  'listening_playing': 'Playing',
  'listening_paused': 'Paused',
  'listening_previous': 'Previous segment',
  'listening_next': 'Next segment',
  'listening_pause': 'Pause',
  'listening_resume': 'Resume',
  'listening_stop': 'Stop',
  'listening_rate': 'Playback speed',
  'listening_voice': 'Voice',
  'listening_voice_auto': 'Select voice automatically',
  'listening_minimize': 'Minimize player',
  'listening_loading_next': 'Loading next chapter…',
  'listening_empty_chapter': 'This chapter has no text to read aloud.',
  'listening_engine_unavailable':
      'Enable or install a speech engine in Android’s text-to-speech settings.',
  'listening_voice_unavailable':
      'Choose another voice or download the matching offline voice in Android’s text-to-speech settings.',
  'listening_audio_unavailable':
      'Audio is in use by another app. Try again shortly.',
  'listening_failed': 'Playback failed. Try again.',
  'listening_preparing': 'Preparing audio…',
  'listening_engine_offline_pack': 'Offline audio',
  'listening_engine_server': 'Neural voice (server)',
  'listening_engine_on_device': 'Neural voice (on device)',
  'listening_engine_system': 'System voice',
  'listening_switched_engine': 'Switched to “{engine}” to keep playing',
  'listening_sleep_timer': 'Sleep timer',
  'listening_sleep_minutes': 'In {minutes} minutes',
  'listening_sleep_chapter_end': 'End of chapter',
  'listening_sleep_off': 'Turn off timer',
  'listening_sleep_remaining': 'Stops in {time}',
  'listening_sleep_at_chapter_end': 'Stops at the end of this chapter',
  'listening_segments': 'Segments',
  'listening_from_here': 'Listen from here',
  'listening_voice_pack_hint':
      'Using the system voice. Download an offline voice pack for natural neural speech without a network.',
  'listening_voice_pack_download': 'Download',
  'listening_server_unavailable':
      'Server voice is unavailable. Using an on-device voice.',
  'audiobook_settings': 'Audiobook',
  'audiobook_settings_desc':
      'Server speech, playback engines and offline voice packs',
  'audiobook_engine': 'Audiobook engine',
  'audiobook_engine_auto':
      'Automatic (offline audio > server > on device > system)',
  'audiobook_engine_locked':
      'A locked engine falls back by priority when it is unavailable',
  'audiobook_ai_script': 'AI multi-role script',
  'audiobook_ai_script_desc':
      'When online, AI separates narration and characters (may use server AI quota)',
  'audiobook_multi_voice': 'Multi-voice casting',
  'audiobook_multi_voice_desc':
      'Dialogue uses voices by character gender; off uses the narrator voice only',
  'audiobook_voice_packs': 'Offline voice packs',
  'audiobook_voice_packs_desc':
      'Download to this device for neural speech without a network',
  'audiobook_server_checking': 'Checking server speech…',
  'audiobook_server_unreachable':
      'Cannot reach server (uses on-device voice while offline)',
  'audiobook_server_disabled': 'Server neural TTS is not enabled',
  'audiobook_server_no_permission': 'Your account cannot use server TTS',
  'audiobook_server_ready': 'Server neural TTS ready',
  'audiobook_server_ready_provider': 'Server neural TTS ready ({provider})',
  'audiobook_server_narrator': 'Narrator voice',
  'audiobook_server_default_voice': 'Use server default',
  'audiobook_server_male': 'Male',
  'audiobook_server_female': 'Female',
  'audiobook_server_thought': 'Inner voice',
  'audiobook_server_system': 'System voice',
  'audiobook_server_single_voice_hint':
      'Enable AI scripts to assign distinct voices to characters.',
  'audiobook_server_preview': 'Preview voice',
  'audiobook_server_preview_stop': 'Stop preview',
  'audiobook_server_preview_sample':
      'Welcome to Nowen Reader. Let’s listen to a new story together.',
  'audiobook_server_preview_error':
      'Could not play the preview. Check speech settings or your connection.',
  'audiobook_server_manage': 'Server speech settings',
  'audiobook_server_error': 'The server speech operation failed.',
  'audiobook_server_saved': 'Server speech settings saved.',
  'audiobook_server_enabled': 'Enable server neural speech',
  'audiobook_server_restricted': 'Require AI access',
  'audiobook_server_provider': 'Speech provider',
  'audiobook_server_openai': 'OpenAI-compatible',
  'audiobook_server_pitch': 'Pitch offset (Hz)',
  'audiobook_server_volume': 'Volume offset (%)',
  'audiobook_server_preset': 'Provider preset',
  'audiobook_server_model': 'Speech model',
  'audiobook_server_format': 'Audio format',
  'audiobook_server_voice_list': 'Available voice IDs',
  'audiobook_server_emotion': 'Emotion field',
  'audiobook_server_no_emotion': 'Off',
  'audiobook_server_key_hint': 'Leave blank to keep the saved key',
  'audiobook_server_clear_key': 'Remove saved key when saving',
  'audiobook_server_voice_list_hint': 'Separate voice IDs with commas',
  'audiobook_server_casting': 'Character voices',
  'audiobook_server_recommended': 'Restore recommended voices',
  'audiobook_server_no_recommended': 'This provider has no recommended voices.',
  'audiobook_server_limits': 'Synthesis and caching',
  'audiobook_server_numeric_range': 'Enter a number between {min} and {max}',
  'audiobook_server_rate': 'Default speaking rate',
  'audiobook_server_cache_size': 'Cache limit (MB)',
  'audiobook_server_concurrency': 'Maximum concurrent requests',
  'audiobook_server_timeout': 'Synthesis timeout (seconds)',
  'audiobook_server_test': 'Test current settings',
  'audiobook_server_cache': 'Server speech cache',
  'audiobook_server_cache_stats': '{count} clips · {used} / {limit} MB',
  'audiobook_server_clear_cache': 'Clear server speech cache',
  'audiobook_server_clear_cache_confirm':
      'Cached audio will be regenerated when it is played again.',
  'audiobook_active_pack': 'Active: {name}',

  // Offline Voice Packs
  'vp_unsupported':
      'On-device neural speech is not supported on this platform. Use the Android or iOS app.',
  'vp_intro':
      'Voice models are not bundled in the app. Downloaded packs stay on device for offline neural speech in airplane mode, and are used automatically when offline audio and the server are unavailable. Supports importing sherpa-onnx .tar.bz2 / .zip packs.',
  'vp_filter_all': 'All',
  'vp_filter_male': 'Male',
  'vp_filter_female': 'Female',
  'vp_filter_other': 'Other',
  'vp_empty': 'No matching voice packs',
  'vp_import_tooltip': 'Import local voice pack',
  'vp_mirror_tooltip': 'Download mirror',
  'vp_mirror_desc':
      'Enter a GitHub proxy prefix starting with https:// (or use {url} as a placeholder). Files are still verified with SHA256. Leave empty for direct download.',
  'vp_installed_toast': '“{name}” installed for offline listening',
  'vp_delete_title': 'Delete voice pack',
  'vp_delete_confirm':
      'Delete “{name}”? Offline listening will fall back to the system voice.',
  'vp_preview_failed': 'Preview failed: {error}',
  'vp_narrator_voice': 'Narrator voice',
  'vp_narrator_voice_desc':
      'Dialogue voices are assigned automatically by character gender',
  'vp_imported_verified': 'Imported “{name}” (SHA256 verified)',
  'vp_imported_unverified': 'Imported “{name}” (unverified custom pack)',
  'vp_import_failed': 'Import failed: {error}',
  'vp_status_downloading': 'Downloading{percent} · {received} / {total}',
  'vp_status_verifying': 'Verifying SHA256…',
  'vp_status_extracting': 'Extracting & installing…',
  'vp_status_failed': 'Installation failed',
  'vp_status_not_installed': 'Not installed · {size}',
  'vp_status_missing': 'Missing {files}, tap to repair',
  'vp_status_installed': 'Installed · {size} · {verified}',
  'vp_verified': 'Verified',
  'vp_unverified': 'Unverified',
  'vp_in_use': 'Active',
  'vp_pause': 'Pause',
  'vp_repair': 'Repair',
  'vp_download': 'Download',
  'vp_set_active': 'Use this',
  'vp_preview': 'Preview',

  // Common & Time
  'app_title': 'NowenReader',
  'app_subtitle': 'Comics & Novels Reader',
  'cancel': 'Cancel',
  'confirm': 'OK',
  'save': 'Save',
  'delete': 'Delete',
  'edit': 'Edit',
  'create': 'Create',
  'refresh': 'Refresh',
  'search': 'Search',
  'close': 'Close',
  'loading': 'Loading...',
  'no_data': 'No data',
  'error': 'Error',
  'retry': 'Retry',
  'select_all': 'Select All',
  'select_all_page': 'Select All on Page',
  'invert_selection': 'Invert Selection',
  'delete_selected': 'Delete Selected',
  'exit_batch_mode': 'Exit Selection',
  'batch_delete': 'Batch Delete',
  'batch_delete_manage': 'Batch Delete',
  'selected_count': '{count} selected',
  'deleted_count': 'Deleted {count} items',
  'batch_delete_failed': 'Batch delete failed: {error}',
  'time_just_now': 'Just now',
  'time_minutes_ago': '{n}m ago',
  'time_hours_ago': '{n}h ago',
  'time_days_ago': '{n}d ago',

  // Greetings
  'greeting_morning': 'Good morning, start a new chapter ✨',
  'greeting_noon': 'Take a midday reading break',
  'greeting_afternoon': 'Quiet afternoon, dive into a story',
  'greeting_evening': 'Cozy evening, pick something to read',
  'greeting_night': 'Night reading, rest well',

  // Navigation
  'nav_home': 'Home',
  'nav_search': 'Search',
  'nav_stats': 'Stats',
  'nav_settings': 'Settings',

  // Home & Shelf
  'continue_reading': 'Continue Reading',
  'shelf_mode_series': 'Series',
  'shelf_mode_files': 'Files',
  'all_libraries': 'All Libraries',
  'collections': 'Collections',
  'view_list': 'List View',
  'view_grid': 'Grid View',
  'sort': 'Sort',
  'filter': 'Filter',
  'sort_added_at': 'Date Added',
  'sort_title': 'Title',
  'sort_last_read': 'Last Read',
  'sort_rating': 'Rating',
  'sort_page_count': 'Pages',
  'filter_all': 'All',
  'filter_comic': 'Comics',
  'filter_novel': 'Novels',
  'filter_favorites': 'Favorites',
  'no_content': 'No content',
  'shelf_empty_title': 'Your shelf is empty',
  'shelf_empty_subtitle': 'Add some comics or novels to start reading ✨',
  'dir_categories': 'Folders',
  'dir_all_works': 'All Works',
  'dir_back_parent': 'Up',
  'dir_work_count': '{count} works',
  'prev_page': 'Prev',
  'next_page': 'Next',
  'badge_series': 'Series',
  'badge_novel': 'Novel',
  'count_items': '{count} items',
  'count_chapters': '{count} ch',
  'count_pages': '{count} p',

  // Search
  'search_page_title': 'Explore & Search',
  'search_page_subtitle': 'Find titles, authors, or filter by colorful tags',
  'search_hint': 'Search comics, novels, authors…',
  'search_reset': 'Reset filters',
  'search_results': 'Results',
  'search_no_results_title': 'No matches found',
  'search_no_results_desc': 'Try another keyword or pick a tag above',
  'search_prompt_title': 'What would you like to read?',
  'search_prompt_desc': 'Type a title or author, or tap tags above to browse ✨',

  // Stats
  'stats_title': 'Reading Stats',
  'stats_subtitle': 'Track every quiet moment spent reading',
  'stats_load_failed': 'Failed to load stats',
  'stats_reload': 'Reload',
  'stats_total_time': 'Total Reading Time',
  'stats_sessions': 'Sessions',
  'stats_comics_read': 'Titles Read',
  'stats_unit_times': 'runs',
  'stats_unit_books': 'books',
  'stats_daily': 'Daily Reading',
  'stats_daily_empty': 'No daily reading stats yet — read a few pages ✨',
  'stats_daily_tooltip_sessions': '{date}\n{count} sessions',
  'stats_recent': 'Recent Activity',
  'stats_recent_empty': 'No reading sessions yet',
  'stats_page_range': 'P.{start}-{end} · {duration}',
  'stats_unrecorded': 'Unrecorded',
  'stats_sec': '{n}s',
  'stats_min': '{n}m',
  'stats_hour_min': '{h}h {m}m',
  'stats_rank_1': 'First Page',
  'stats_rank_2': 'Page Explorer',
  'stats_rank_3': 'Avid Reader',
  'stats_rank_4': 'Book Voyager',
  'stats_rank_5': 'Night Archivist',

  // Settings, Theme & Language
  'settings': 'Settings',
  'appearance_theme': 'Appearance & Theme',
  'theme_mode_system': 'System',
  'theme_mode_light': 'Light',
  'theme_mode_dark': 'Dark',
  'language_setting': 'Language',
  'language_system': 'System',
  'language_zh': '简体中文',
  'language_zh_tw': '繁體中文',
  'language_ja': '日本語',
  'language_en': 'English',
  'palette_nebula': 'Nebula',
  'palette_aurora': 'Aurora',
  'palette_ocean': 'Ocean',
  'palette_forest': 'Forest',
  'palette_midnight': 'Midnight',
  'palette_daylight': 'Daylight',
  'palette_peach': 'Peach',
  'palette_mint': 'Mint',
  'palette_lavender': 'Lavender',
  'palette_sakura': 'Sakura',
  'palette_short_nebula': 'Nebula',
  'palette_short_aurora': 'Aurora',
  'palette_short_ocean': 'Ocean',
  'palette_short_forest': 'Forest',
  'palette_short_midnight': 'Night',
  'palette_short_daylight': 'Sky',
  'palette_short_peach': 'Peach',
  'palette_short_mint': 'Mint',
  'palette_short_lavender': 'Lilac',
  'palette_short_sakura': 'Sakura',
  'route_primary': 'Primary',
  'route_backup': 'Backup',
  'route_measuring': 'Testing…',
  'route_unreachable': 'Offline',
  'route_unchecked': 'Unchecked',
  'server_settings_subtitle': 'Address, routes and server list',
  'account': 'Account',
  'admin': 'Admin',
  'user': 'User',
  'server_address': 'Server Address',
  'server_info': 'Server Info',
  'about': 'About',
  'version': 'Version',
  'version_unavailable': 'Version unavailable',
  'data_management': 'Data Management',
  'admin_tools': 'Admin Tools',
  'favorites': 'My Favorites',
  'favorites_desc': 'View and manage favorite titles',
  'collections_manage': 'Collections',
  'collections_manage_desc': 'Manage series groups and collections',
  'offline_cache': 'Offline Cache',
  'offline_cache_desc': 'Download books locally for offline reading',
  'offline_cache_downloading': 'Downloading {count} books',
  'offline_cache_cached': '{count} cached · {size}',
  'tag_manager': 'Tags & Categories',
  'tag_manager_desc': 'Manage tags and categories',
  'scan_library': 'Scan Library',
  'scan_library_desc': 'Rescan comic and novel folders',
  'scan_library_triggered': 'Library scan triggered in background...',
  'scan_library_failed': 'Scan failed: {error}',
  'batch_scrape_metadata': 'Batch Scrape Metadata',
  'batch_scrape_desc': 'Auto-fetch metadata from online sources',
  'upload_files': 'Upload Files',
  'upload_files_desc': 'Upload comics or novels to library',
  'scan_rules': 'Scan Rules',
  'scan_rules_desc': 'AI matching & virtual organization',
  'folder_tree_stats': 'Folder Tree Stats',
  'folder_tree_stats_desc': 'Inspect folder hierarchy and stats',
  'site_settings': 'Site Settings',
  'site_settings_desc': 'E-book detection strategy and more',
  'logout': 'Log Out',
  'logout_confirm': 'Are you sure you want to log out?',
  'switch_server': 'Switch Server',

  // Tag Manager
  'tag_manager_title': 'Tags & Categories',
  'tags': 'Tags',
  'categories': 'Categories',
  'search_tags': 'Search tags...',
  'search_categories': 'Search categories...',
  'no_tags': 'No tags',
  'no_categories': 'No categories',
  'no_matching_tags': 'No matching tags',
  'no_matching_categories': 'No matching categories',
  'rename_tag': 'Rename Tag',
  'change_color': 'Change Color',
  'select_color': 'Select Color',
  'tag_name': 'Tag Name',
  'enterNewName': 'Enter new name',
  'enter_new_name': 'Enter new name',
  'merge_tags': 'Merge Tags',
  'merge_tags_desc':
      'Select the target tag to keep (others will be merged into it):',
  'create_category': 'New Category',
  'category_name': 'Category Name',
  'edit_category': 'Edit Category',
  'confirm_delete': 'Confirm Delete',
  'delete_irreversible': 'This action cannot be undone.',

  // Favorites
  'my_favorites': 'My Favorites',
  'no_favorites': 'No favorites yet',
  'brows_and_add': 'Browse and add favorites',
  'removed_from_favorites': 'Removed from favorites',

  // Auth
  'login': 'Log In',
  'register': 'Register',
  'username': 'Username',
  'password': 'Password',
  'nickname': 'Nickname',
  'login_failed': 'Login failed',
  'register_failed': 'Registration failed',
  'server_config': 'Server Configuration',
  'cannot_connect_server': 'Cannot connect to server',

  // Reader
  'novel': 'Novel',
  'view_chapter_recap': 'Previously On...',
  'chapter_recap_title': 'Previously On...',
  'generating_chapter_recap': 'Generating recap...',
  'no_chapter_recap': 'No recap available',
  'chapter_recap_failed': 'Failed to generate recap',
  'regenerate': 'Regenerate',
  'collapse': 'Collapse',

  // Batch Delete & Delete Confirm
  'batch_delete_selected': '{count} selected',
  'batch_delete_series_part': 'including {count} series folders',
  'batch_delete_multi_format_part': 'including {count} multi-format works',
  'batch_delete_desc':
      '{parts}, affecting approx. {files} files/chapters. Choose how to delete:',
  'batch_delete_title': 'Batch Delete ({count})',
  'batch_deleted_toast': 'Deleted {count} items',
  'batch_delete_failed_error': 'Batch delete failed: {error}',
  'delete_err_forbidden': 'Permission denied: only global admins can delete',
  'delete_err_failed': 'Request failed',
  'delete_record_only': 'Remove record only',
  'delete_record_only_desc':
      'Remove from library and ignore in auto-scan, keeping source files on disk',
  'delete_with_files': 'Also delete source files',
  'delete_with_files_desc':
      'Permanently delete source files and clean empty folders (irreversible)',
  'delete_editions_count': 'Also delete all {count} linked format editions',
  'delete_editions_multi':
      'Also delete all linked format editions for multi-format works',
  'delete_confirm_files': 'Delete Files',
  'delete_confirm_remove': 'Confirm Remove',

  // Offline Audio Download
  'oa_checking': 'Checking server speech synthesis...',
  'oa_unreachable': 'Cannot connect to server',
  'oa_disabled':
      'Server speech synthesis is disabled; audio cannot be downloaded',
  'oa_no_permission': 'This account cannot use server speech synthesis',
  'oa_hint':
      'Audio is generated by server neural TTS (~3–5 MB/chapter) and can be cleared separately in Offline Shelf',
  'oa_text_only': 'Text only (default)',
  'oa_text_only_desc':
      'Download chapter text for offline reading and system/on-device TTS',
  'oa_next_10': 'Text + Audio: Next 10 chapters',
  'oa_next_30': 'Text + Audio: Next 30 chapters',
  'oa_from_chapter_count': '{count} chapters starting from Ch. {start}',
  'oa_all_book': 'Text + Audio: Full book',
  'oa_all_book_desc': '{total} chapters total, may take a while',
  'oa_download_title': 'Download Offline Audio',
  'oa_offline_download_title': 'Offline Download',
  'oa_start_download': 'Start Download',
  'oa_downloading_progress': 'Downloading audio {done}/{total} ch.{chapter}',
  'oa_downloading_chapter_seg': ' · Ch. {chapter} {done}/{total}',
  'oa_download_failed': 'Audio download failed',
  'oa_ready_status': 'Offline audio {chapters} ch. · {size}{paused}',
  'oa_paused_suffix': ' · Paused',
  'oa_none': 'No offline audio',
  'oa_pause_tooltip': 'Pause audio download',
  'oa_resume_online_tooltip': 'Resume when online',
  'oa_resume_tooltip': 'Resume audio download',
  'oa_delete_only_tooltip': 'Clear audio only',
  'oa_clear_title': 'Clear Offline Audio',
  'oa_clear_confirm':
      'Remove offline audio for "{title}" only, keeping cached text and reading progress.',
  'oa_clear_action': 'Clear',
  'oa_need_server': 'Connect to the server to download audio',
  'oa_other_server':
      'This book was cached from another server. Switch back to that server to download audio.',

  // Favorites Screen
  'fav_load_failed': 'Failed to load: {error}',
  'fav_load_more_failed': 'Failed to load more: {error}',
  'fav_title_count': 'My Favorites ({count})',

  // Login & Register Screen
  'login_create_admin': 'Create Admin',
  'login_create_account': 'Create Account',
  'login_welcome_back': 'Welcome Back',
  'login_first_setup_desc': 'First-time setup: create an administrator account',
  'login_register_desc': 'Create a new account to start reading',
  'login_signin_desc': 'Sign in to continue your reading journey',
  'login_username_hint': 'Enter username',
  'login_nickname_optional': 'Nickname (optional)',
  'login_nickname_hint': 'Choose a display name',
  'login_password_hint': 'Enter password',
  'login_please_wait': 'Please wait...',
  'login_have_account': 'Already have an account? ',
  'login_no_account': "Don't have an account? ",
  'login_go_signin': 'Sign In',
  'login_go_register': 'Register',
  'login_switch_server': 'Switch Server',
  'login_mood_idle': 'Ready for a story?',
  'login_mood_register': 'Start a new chapter',
  'login_mood_setup': 'Lighting up your library',
  'login_mood_username': 'Nice to see you!',
  'login_mood_password_hidden': 'Typing secretly…',
  'login_mood_password_visible': 'Taking a quick peek',
  'login_mood_submitting': 'Opening your shelf…',
  'login_mood_error': 'Oops, let’s try again',
  'login_mood_boop_1': 'Boop! Bookmark ready',
  'login_mood_boop_2': 'Turn to the next page',
  'login_mood_boop_3': 'Happy reading with Nowen',

  // Server Config & Route Settings
  'srv_unreachable_saved':
      'Server is unreachable right now. Address saved; you can open Offline Shelf.',
  'srv_connect_failed_saved':
      'Connection failed: {error}\nServer address has been kept.',
  'srv_settings_title': 'Server Settings',
  'srv_offline_shelf': 'Offline Shelf',
  'srv_connect_heading': 'Connect to Nowen Reader',
  'srv_connect_desc':
      'Enter LAN and WAN addresses for the same server to automatically use the faster route, or enter a single address. Saved locally.',
  'srv_primary_url': 'Primary Route URL',
  'srv_backup_url': 'Backup Route URL (optional)',
  'srv_backup_same_error': 'Backup URL cannot be the same as primary URL',
  'srv_route_mode': 'Route Mode',
  'srv_mode_auto': 'Auto · Lowest Latency',
  'srv_mode_primary': 'Primary Route Only',
  'srv_mode_backup': 'Backup Route Only',
  'srv_backup_required': 'Please enter a backup route URL first',
  'srv_verify_note':
      'Initial verification requires both routes to be reachable and signed in. Once verified, WAN works even when LAN is unreachable.',
  'srv_connecting': 'Connecting...',
  'srv_connect_button': 'Connect Server',
  'srv_offline_enter_shelf': 'Server unreachable, open Offline Shelf',
  'srv_recent': 'Recent Servers',
  'srv_user_label': 'User: {user}',
  'srv_remove_history': 'Remove from history',
  'route_title': 'Routes & Latency',
  'route_edit_urls': 'Edit URLs',
  'route_active_semantic': 'Active route',
  'route_active_suffix': ' · Active',
  'route_reverify': 'Re-verify Routes',
  'route_last_measured': 'Last checked: {time}',
  'route_retest': 'Retest',
  'route_footer_note':
      'Checked every 30s in foreground. Auto mode prefers lower latency and stays put when similar. Manual mode tests only. Latency does not equal download speed.',
  'route_v_verified': 'Verified: both routes belong to the same server',
  'route_v_mismatch':
      'Server mismatch: Auto mode uses primary route only. Check URLs.',
  'route_v_auth_required': 'Please sign in first to verify both routes',
  'route_v_auth_failed':
      'Route authentication failed. Verify URLs and sign in again.',
  'route_v_deferred':
      'Waiting until both routes are reachable to verify; available route works normally',
  'route_v_unavailable':
      'Verification endpoint unavailable; check URL path and server version',
  'route_v_pending':
      'Server identity will be verified once both routes are reachable and signed in',

  // Offline Cache Shelf
  'cache_title_with_brand': '{brand} · Offline Shelf',
  'cache_clear_all': 'Clear All Cache',
  'cache_offline_banner': 'Offline now. Cached novels remain readable.',
  'cache_checking': 'Checking...',
  'cache_reconnect': 'Reconnect',
  'cache_summary_ready': 'Available',
  'cache_summary_downloading': 'Downloading',
  'cache_summary_storage': 'Storage',
  'cache_books_count': '{count}',
  'cache_empty_title': 'No Offline Cache',
  'cache_empty_offline_hint':
      'Go online and tap "Cache Offline" on a book detail page',
  'cache_empty_online_hint': 'Tap "Cache Offline" on a book detail page',
  'cache_check_server': 'Check Server Address',
  'cache_still_offline': 'Server still unreachable; staying in offline mode',
  'cache_delete_title': 'Delete Cache',
  'cache_delete_confirm':
      'Delete offline cache for this book? Offline audio will also be removed.',
  'cache_resume_need_server': 'Connect to server to resume download',
  'cache_clear_all_confirm':
      'This deletes all offline books (including audio) and local reading progress. This cannot be undone.',
  'cache_clear_action': 'Clear',
  'cache_wifi_only': 'Wi-Fi Only',
  'cache_wifi_only_desc': 'Only auto-cache when connected to Wi-Fi',
  'cache_pause': 'Pause',
  'cache_continue_download': 'Resume Download',
  'cache_read_offline': 'Read Offline',
  'cache_read_cached_chapters': 'Read Cached Chapters',
  'cache_status_cached': 'Cached',
  'cache_status_downloading': 'Downloading',
  'cache_status_paused': 'Paused',
  'cache_status_failed': 'Failed',
  'cache_status_not_cached': 'Not Cached',

  // Server Management Screen
  'srv_list_title': 'Server List',
  'srv_list_desc': 'Manage previously signed-in servers',
  'srv_switch_desc': 'Connect to another server',
  'srv_cannot_connect_url': 'Cannot connect to {url}',
  'srv_add': 'Add',
  'srv_no_history': 'No server history',
  'srv_current_badge': 'Current',

  // Detail in-place file refresh & similar works
  'detail_refresh_chapters': 'Refresh Chapters',
  'detail_refresh_pages': 'Refresh Pages',
  'detail_refresh_file_desc':
      'Re-parse the file on disk to sync latest chapter/page count & size',
  'detail_refresh_file_updated': 'Synced: {prev} → {next} {unit}',
  'detail_refresh_file_up_to_date': 'Already up to date ({count} {unit})',
  'detail_refresh_file_unsupported':
      'This server version does not support in-place file refresh yet',
  'detail_refresh_file_failed': 'Failed to refresh file, please try again',
  'detail_unit_chapters': 'chapters',
  'detail_unit_pages': 'pages',
  'detail_similar_works': 'Similar Works',

  // Home recommendations & random book pick
  'home_recommendations': 'Recommended for You',
  'home_recommendations_shuffle': 'Shuffle',
  'rec_reason_similar_tags': 'Similar tags',
  'rec_reason_similar_genre': 'Similar genre',
  'rec_reason_same_author': 'Same author',
  'rec_reason_same_category': 'Same category',
  'rec_reason_tag_match': 'Matches your tags',
  'rec_reason_genre_match': 'Matches your genres',
  'rec_reason_highly_rated': 'Highly rated',
  'rec_reason_unread': 'Unread pick',
  'rec_reason_recommended': 'Recommended',
  'home_random_pick': 'Random Pick',
  'home_random_subtitle': 'Pick a random title from the current shelf scope',
  'home_random_another': 'Another',
  'home_random_open': 'Open',
  'home_random_picking': 'Picking a title for you…',
  'home_random_empty': 'No titles available in the current shelf scope',
  'home_random_failed': 'Could not pick a title; check your connection',
  'home_random_retry': 'Retry',
  'home_random_series_count': '{count} items',
  'home_random_pages_count': '{count} pages',
  'home_random_chapters_count': '{count} chapters',

  // Comic AI page translation
  'ai_translate_page': 'AI Page Translation',
  'ai_translate_loading': 'Recognizing & translating page {page}…',
  'ai_translate_cached': 'Cached',
  'ai_translate_refresh': 'Re-translate',
  'ai_translate_source_auto': 'Auto',
  'ai_translate_summary': 'Page Summary',
  'ai_translate_raw_text': 'Show raw OCR text',
  'ai_translate_empty': 'No translatable text detected on this page',
  'ai_translate_failed': 'Page translation failed, please try again',
  'ai_translate_vision_unsupported':
      'Current server AI model does not support vision analysis',
  'ai_translate_retry': 'Retry',
  'ai_bubble_dialog': 'Dialog',
  'ai_bubble_narration': 'Narration',
  'ai_bubble_sfx': 'SFX',
  'ai_bubble_sign': 'Sign',
  'ai_bubble_thought': 'Thought',

  // Reading goals & AI goal recommendation
  'stats_goals': 'Reading Goals',
  'stats_goal_manage': 'Manage',
  'stats_goal_empty_hint':
      'Set daily or weekly reading goals to keep a steady habit',
  'stats_goal_set_now': 'Set Goal',
  'stats_goal_daily': 'Daily Reading Goal',
  'stats_goal_weekly': 'Weekly Reading Goal',
  'stats_goal_achieved': 'Achieved',
  'stats_goal_mins_progress': 'Time: {current} / {target} min',
  'stats_goal_books_progress': 'Books: {current} / {target}',
  'stats_goal_target_mins': 'Target minutes',
  'stats_goal_target_books': 'Target books (optional)',
  'stats_goal_target_books_hint': 'Leave empty or 0 for no limit',
  'stats_goal_save': 'Save Goal',
  'stats_goal_delete': 'Delete',
  'stats_goal_saved': 'Reading goal saved',
  'stats_goal_deleted': 'Reading goal deleted',
  'stats_goal_invalid': 'Set at least one target above 0',
  'stats_goal_save_failed': 'Failed to save goal, please try again',
  'stats_goal_ai_recommend': 'AI Recommend Goals',
  'stats_goal_ai_loading': 'Analyzing your reading habits…',
  'stats_goal_ai_apply': 'Fill Form',
  'stats_goal_ai_apply_both': 'Save Daily & Weekly',
  'stats_goal_ai_applied': 'Applied AI recommended reading goals',
  'stats_goal_ai_failed': 'AI recommendation unavailable, please try again',
  'stats_goal_ai_daily_suggest': 'Daily: {mins} min · {books} books',
  'stats_goal_ai_weekly_suggest': 'Weekly: {mins} min · {books} books',
};
