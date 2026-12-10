import 'dart:async';
import 'dart:convert';
import 'dart:math';

import 'package:dio/dio.dart';
import 'package:flutter/material.dart';
import 'package:flutter/rendering.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:shared_preferences/shared_preferences.dart';
import '../../utils/tts_service.dart';
import '../audiobook/audiobook_listening_session.dart';
import '../audiobook/engine/audiobook_engine.dart';

import '../../data/api/comic_api.dart';
import '../../data/api/api_client.dart';
import '../../data/providers/ai_provider.dart';
import '../../data/providers/auth_provider.dart';
import '../../data/providers/comic_provider.dart';
import '../../data/services/cache_service.dart';
import '../../data/services/novel_reading_position.dart';
import '../../data/services/reading_activity_tracker.dart';
import '../../data/services/reader_chapter_loader.dart';
import '../../l10n/app_localizations.dart';
import 'novel_chapter_recap.dart';
import 'novel_listening.dart';
import 'novel_settings.dart';
import 'novel_panels.dart';
import 'novel_tap_zone_settings.dart';
import 'novel_content.dart';
import 'novel_html_content.dart';
import 'novel_html_pages.dart';
import 'novel_realistic_curl_stage.dart';

/// 按段落分割纯文本章节，HTML 章节返回空列表以避免无谓分割开销。
List<String> splitNovelTextParagraphs(String content, String? mimeType) {
  if (content.isEmpty || isNovelHtml(content, mimeType)) {
    return const [];
  }
  return content
      .split('\n')
      .map((line) => line.trim())
      .where((line) => line.isNotEmpty)
      .toList(growable: false);
}

/// 搜索/听书纯文本缓存：按需延迟填充，最多保留 [maxEntries] 章并淘汰最早写入的键。
@visibleForTesting
class BoundedChapterTextCache {
  BoundedChapterTextCache({this.maxEntries = 32}) : assert(maxEntries > 0);

  final int maxEntries;
  final Map<int, String> _entries = <int, String>{};

  int get length => _entries.length;
  bool containsKey(int chapterIndex) => _entries.containsKey(chapterIndex);
  String? operator [](int chapterIndex) => _entries[chapterIndex];
  Iterable<int> get keys => _entries.keys;

  void put(int chapterIndex, String plainText) {
    _entries.remove(chapterIndex);
    _entries[chapterIndex] = plainText;
    while (_entries.length > maxEntries) {
      _entries.remove(_entries.keys.first);
    }
  }

  void clear() => _entries.clear();
}

/// 小说阅读器
class NovelReaderScreen extends ConsumerStatefulWidget {
  final String comicId;
  final int? initialChapter;

  const NovelReaderScreen({
    super.key,
    required this.comicId,
    this.initialChapter,
  });

  @override
  ConsumerState<NovelReaderScreen> createState() => _NovelReaderScreenState();
}

class _NovelReaderScreenState extends ConsumerState<NovelReaderScreen>
    with SingleTickerProviderStateMixin, WidgetsBindingObserver {
  bool _loading = true;
  bool _chapterLoading = false;
  int _currentChapter = 0;
  int _totalChapters = 0;
  String _title = '';
  String _chapterContent = '';
  String _chapterTitle = '';
  String? _chapterMimeType;
  bool _isHtml = false;
  bool _htmlPreparing = false;
  List<String> _cachedParagraphs = const [];
  double _htmlDragDistance = 0;
  late final AnimationController _htmlPageAnimation;
  Animation<Offset> _htmlPageSlide = const AlwaysStoppedAnimation(Offset.zero);
  bool _showOverlay = false;
  bool _showTOC = false;
  bool _showSettings = false;
  bool _showTapSettings = false;
  bool _showSearch = false;
  double? _chapterSliderValue;
  bool _exiting = false;
  final ScrollController _scrollController = ScrollController();

  // 左右翻页(swipe) / 仿真翻页(realistic)模式状态
  int _swipePage = 0;
  int _swipeTotalPages = 1;
  final NovelRealisticCurlController _curlController =
      NovelRealisticCurlController();

  // 章节目录列表
  List<Map<String, dynamic>> _chapters = [];

  // 初始Tab索引（用于书签按钮直接打开书签Tab）
  int _tocInitialTab = 0;

  // 错误状态
  String? _loadError;

  // 设置
  NovelSettings _settings = const NovelSettings();

  // 书签
  List<NovelBookmark> _bookmarks = [];

  // TTS 听书（引擎路由：离线音频 > 在线神经语音 > 端侧神经语音 > 系统 TTS）
  final TtsService _tts = TtsService();
  late final AudioBookListeningSession _listeningSession;
  late final NovelListeningController _listening;
  bool _showTtsPanel = false;
  bool _loadingVoices = false;
  final Set<String> _announcedFallbacks = {};

  // 听书跟随：当前朗读段落自动滚动到可见区域（用户手动滚动后暂停跟随几秒）。
  final GlobalKey _listeningParagraphKey = GlobalKey();
  String _followedSegment = '';
  DateTime _lastUserScroll = DateTime.fromMillisecondsSinceEpoch(0);

  /// 当前高亮句在显示文本（含首行缩进）中的范围，翻页模式据此翻到所在页。
  ({int start, int end})? _highlightTextRange;
  NovelHtmlPageMetrics? _swipeMetrics;

  static const _listeningRates = audioBookPlaybackRates;

  String get _listeningPositionKey => 'novel_listening_position_${jsonEncode([
            _positionStore.serverUrl.replaceFirst(RegExp(r'/+$'), ''),
            _userId,
            widget.comicId,
          ])}';

  // 自动滚动
  bool _autoScrolling = false;
  Timer? _autoScrollTimer;

  // 底部状态栏时间
  String _currentTime = '';
  Timer? _timeTimer;

  // 阅读会话
  late final ComicApi _api;
  late final ReadingActivityTracker _activity;
  late final ReaderChapterLoader _chapterLoader;
  int _chapterLoadGeneration = 0;
  late final NovelReadingPositionStore _positionStore;
  NovelReadingPosition? _positionToRestore;
  NovelReadingPosition? _lastKnownPosition;
  Timer? _positionSaveTimer;
  Timer? _prefsSaveTimer;
  String _userId = '';

  // 搜索/听书用：按需缓存章节纯文本（上限 32 章）
  final BoundedChapterTextCache _chapterCache = BoundedChapterTextCache();

  // AI 前情提要状态
  bool _showRecap = false;
  bool _recapLoading = false;
  ChapterRecap? _recapData;
  String? _recapError;
  final Map<int, ChapterRecap> _recapCache = {};
  CancelToken? _recapCancelToken;
  int _recapRequestGeneration = 0;

  @override
  void initState() {
    super.initState();
    _currentChapter = widget.initialChapter ?? 0;
    _api = ref.read(comicApiProvider);
    _userId = ref.read(authProvider).user?.id ?? '';
    _positionStore = NovelReadingPositionStore(
      serverUrl: ref.read(apiClientProvider).libraryServerUrl.isNotEmpty
          ? ref.read(apiClientProvider).libraryServerUrl
          : ref.read(apiClientProvider).baseUrl,
      userId: _userId,
      comicId: widget.comicId,
    );
    _htmlPageAnimation = AnimationController(
        vsync: this, duration: const Duration(milliseconds: 240));
    WidgetsBinding.instance.addObserver(this);
    _scrollController.addListener(_onScrollPositionChanged);
    _chapterLoader = ReaderChapterLoader(fetch: (index) async {
      final local = await cacheService.readCachedChapter(widget.comicId, index);
      return local ?? await _api.getChapterContent(widget.comicId, index);
    });
    _activity = ReadingActivityTracker(api: _api, comicId: widget.comicId);
    SystemChrome.setEnabledSystemUIMode(SystemUiMode.immersiveSticky);
    final apiClient = ref.read(apiClientProvider);
    _listeningSession = AudioBookListeningSession(
      tts: _tts,
      comicId: widget.comicId,
      serverUrl: _positionStore.serverUrl,
      userId: _userId,
      dio: apiClient.dio,
      apiServerUrl: apiClient.baseUrl,
      legacyPositionKey: _listeningPositionKey,
      onChapterFinished: () => unawaited(_continueListening()),
      onError: _showListeningError,
      onVoicePackHint: _showVoicePackHint,
      onEngineFallback: _onListeningFallback,
    );
    _listening = _listeningSession.controller..addListener(_onListeningChanged);
    if (_listeningSession.available) unawaited(_loadListeningPreferences());
    _initializeReader();
    _loadBookmarks();
    _startTimeTimer();
    // 注册键盘快捷键
    ServicesBinding.instance.keyboard.addHandler(_handleKeyEvent);
  }

  @override
  void dispose() {
    WidgetsBinding.instance.removeObserver(this);
    _positionSaveTimer?.cancel();
    _prefsSaveTimer?.cancel();
    if (!_exiting) {
      unawaited(_savePosition());
    }
    _htmlPageAnimation.dispose();
    ServicesBinding.instance.keyboard.removeHandler(_handleKeyEvent);
    _recapCancelToken?.cancel();
    _autoScrollTimer?.cancel();
    _timeTimer?.cancel();
    _listening.removeListener(_onListeningChanged);
    _listeningSession.dispose();
    SystemChrome.setEnabledSystemUIMode(SystemUiMode.edgeToEdge);
    _activity.dispose();
    _scrollController.dispose();
    super.dispose();
  }

  Future<void> _initializeReader() async {
    // 分页必须使用已经加载的翻页设置，避免启动时误用滚动模式。
    await _loadSettings();
    if (mounted) await _loadPages();
  }

  void _onScrollPositionChanged() {
    if (_settings.pageMode == NovelPageMode.scroll) _schedulePositionSave();
  }

  void _schedulePositionSave() {
    if (_loading || _chapterLoading || _loadError != null) return;
    // 在滚动视图仍挂载时记录位置，避免返回后的 dispose 把位置覆盖为零。
    _capturePosition();
    _positionSaveTimer?.cancel();
    _positionSaveTimer = Timer(const Duration(milliseconds: 250), () {
      unawaited(_savePosition());
    });
  }

  NovelReadingPosition? _capturePosition() {
    if (_loading ||
        _chapterLoading ||
        _loadError != null ||
        _totalChapters == 0) {
      return null;
    }
    if (_htmlPreparing) return _positionToRestore ?? _lastKnownPosition;
    if (_positionToRestore != null) return _positionToRestore;
    if (_settings.pageMode == NovelPageMode.scroll &&
        (!_scrollController.hasClients ||
            !_scrollController.position.hasContentDimensions)) {
      return _lastKnownPosition;
    }
    return _lastKnownPosition = NovelReadingPosition(
      chapter: _currentChapter,
      page: _swipePage,
      totalPages: _swipeTotalPages,
      swipe: _settings.isPagedMode,
      ratio: _currentBookmarkPositionRatio(),
      updatedAt: DateTime.now(),
    );
  }

  Future<void> _savePosition() async {
    final position = _capturePosition();
    if (position == null) return;
    _activity.updatePosition(
      position.chapter,
      _totalChapters,
      positionRatio: position.ratio,
    );
    try {
      await _positionStore.save(position);
    } catch (_) {
      // 本机存储失败不阻止服务端章节进度同步。
    }
  }

  @override
  void didChangeAppLifecycleState(AppLifecycleState state) {
    if (state != AppLifecycleState.resumed) {
      _positionSaveTimer?.cancel();
      unawaited(_savePosition());
    }
  }

  // ============================================================
  // 键盘快捷键
  // ============================================================

  bool _handleKeyEvent(KeyEvent event) {
    if (event is! KeyDownEvent) return false;
    final key = event.logicalKey;

    // ← / A: 上一页 / 上一章
    if (key == LogicalKeyboardKey.arrowLeft || key == LogicalKeyboardKey.keyA) {
      if (_settings.pageMode == NovelPageMode.realistic) {
        _curlController.flipPrevious();
      } else if (_settings.pageMode == NovelPageMode.swipe) {
        _swipePrevPage();
      } else {
        _prevChapter();
      }
      return true;
    }
    // → / D: 下一页 / 下一章
    if (key == LogicalKeyboardKey.arrowRight ||
        key == LogicalKeyboardKey.keyD) {
      if (_settings.pageMode == NovelPageMode.realistic) {
        _curlController.flipNext();
      } else if (_settings.pageMode == NovelPageMode.swipe) {
        _swipeNextPage();
      } else {
        _nextChapter();
      }
      return true;
    }
    // ↑ / ↓: 滚动
    if (key == LogicalKeyboardKey.arrowUp) {
      if (_scrollController.hasClients) {
        _scrollController.animateTo(
          (_scrollController.offset - 200)
              .clamp(0.0, _scrollController.position.maxScrollExtent),
          duration: const Duration(milliseconds: 200),
          curve: Curves.easeOut,
        );
      }
      return true;
    }
    if (key == LogicalKeyboardKey.arrowDown) {
      if (_scrollController.hasClients) {
        _scrollController.animateTo(
          (_scrollController.offset + 200)
              .clamp(0.0, _scrollController.position.maxScrollExtent),
          duration: const Duration(milliseconds: 200),
          curve: Curves.easeOut,
        );
      }
      return true;
    }
    // Space: 翻页（分页模式下一页，scroll模式滚动一屏）
    if (key == LogicalKeyboardKey.space) {
      if (_settings.pageMode == NovelPageMode.realistic) {
        _curlController.flipNext();
      } else if (_settings.pageMode == NovelPageMode.swipe) {
        _swipeNextPage();
      } else if (_scrollController.hasClients) {
        _scrollController.animateTo(
          (_scrollController.offset + MediaQuery.of(context).size.height * 0.8)
              .clamp(0.0, _scrollController.position.maxScrollExtent),
          duration: const Duration(milliseconds: 300),
          curve: Curves.easeOut,
        );
      }
      return true;
    }
    // Escape: 返回
    if (key == LogicalKeyboardKey.escape) {
      _onWillPop();
      return true;
    }
    return false;
  }

  void _startTimeTimer() {
    _updateTime();
    _timeTimer =
        Timer.periodic(const Duration(seconds: 30), (_) => _updateTime());
  }

  void _updateTime() {
    final now = DateTime.now();
    if (mounted) {
      setState(() {
        _currentTime =
            '${now.hour.toString().padLeft(2, '0')}:${now.minute.toString().padLeft(2, '0')}';
      });
    }
  }

  // ============================================================
  // TTS 听书
  // ============================================================

  Future<void> _loadListeningPreferences() async {
    _listeningSession.engineLabeler = _engineLabel;
    await _listeningSession.loadPreferences();
  }

  String _engineLabel(AudioBookEngineKind kind) {
    final l10n = AppLocalizations.of(context);
    return l10n.translate(switch (kind) {
      AudioBookEngineKind.offlinePack => 'listening_engine_offline_pack',
      AudioBookEngineKind.serverNeural => 'listening_engine_server',
      AudioBookEngineKind.onDeviceNeural => 'listening_engine_on_device',
      AudioBookEngineKind.system => 'listening_engine_system',
    });
  }

  void _onListeningChanged() {
    if (mounted) setState(() {});
  }

  Future<void> _startListening({int? paragraph}) async {
    if (!_listeningSession.available || _chapterLoading || _loadError != null) {
      return;
    }
    if (_listening.isActive && paragraph == null) {
      setState(() => _showTtsPanel = true);
      return;
    }
    final chapter = _currentChapter;
    if (!await _playListeningChapter(restore: true, paragraph: paragraph)) {
      if (mounted && chapter == _currentChapter) {
        _showListeningMessage('listening_empty_chapter');
      }
      return;
    }
    if (!mounted) return;
    _autoScrollTimer?.cancel();
    _followedSegment = '';
    _lastUserScroll = DateTime.fromMillisecondsSinceEpoch(0);
    setState(() {
      _autoScrolling = false;
      _showTtsPanel = true;
    });
  }

  /// 开始听当前章。没有可朗读文字且没有离线音频时返回 false。
  Future<bool> _playListeningChapter(
      {bool restore = false, int? paragraph}) async {
    final chapter = _currentChapter;
    final text =
        _chapterCache[chapter] ?? _stripHtml(_chapterContent, _chapterMimeType);
    final speakable = hasSpeakableText(text);
    if (speakable) {
      _chapterCache.put(chapter, text);
    } else if (!await _listeningSession.hasOfflineAudio(chapter)) {
      return false;
    }
    if (!mounted || chapter != _currentChapter) return false;
    _listeningSession
      ..bookTitle = _title
      ..artUri = Uri.tryParse(
          ref.read(apiClientProvider).thumbnailUrl(widget.comicId));
    unawaited(_listeningSession.start(
      chapterIndex: chapter,
      chapterTitle: _chapterTitle,
      text: speakable ? text : '',
      restore: restore,
      paragraph: paragraph,
      paragraphs: _isHtml ? const [] : _cachedParagraphs,
    ));
    return true;
  }

  Future<void> _continueListening() async {
    for (var next = _currentChapter + 1; next < _totalChapters; next++) {
      final load = _loadChapter(next, fromListening: true);
      final generation = _chapterLoadGeneration;
      await load;
      if (!mounted ||
          !_listening.isWaitingForChapter ||
          generation != _chapterLoadGeneration) {
        return;
      }
      if (_loadError != null) {
        _listening.stop();
        return;
      }
      _followedSegment = '';
      if (await _playListeningChapter()) return;
    }
    unawaited(_listeningSession.clearResume());
    _listening.stop();
  }

  void _setListeningRate(double rate) => _listeningSession.setRate(rate);

  Future<void> _chooseListeningVoice() async {
    if (_loadingVoices) return;
    _loadingVoices = true;
    final List<TtsVoice> voices;
    try {
      voices = await _tts.getVoices();
    } catch (error) {
      _showListeningError(error);
      return;
    } finally {
      _loadingVoices = false;
    }
    if (!mounted || !_listening.isActive) return;
    if (voices.isEmpty) {
      _showListeningMessage('listening_voice_unavailable');
      return;
    }
    final l10n = AppLocalizations.of(context);
    final language = _listening.language.split('-').first;
    final orderedVoices = [
      ...voices.where((voice) => voice.language == language),
      ...voices.where((voice) => voice.language != language),
    ];
    final selection = await showModalBottomSheet<String>(
      context: context,
      showDragHandle: true,
      useSafeArea: true,
      builder: (sheetContext) => ListView(
        children: [
          ListTile(
            title: Text(l10n.translate('listening_voice_auto')),
            selected: _listening.voice == null,
            onTap: () => Navigator.pop(sheetContext, ''),
          ),
          for (final voice in orderedVoices)
            ListTile(
              title: Text(voice.label),
              selected: _listening.voice == voice.id,
              onTap: () => Navigator.pop(sheetContext, voice.id),
            ),
        ],
      ),
    );
    if (!mounted || selection == null || !_listening.isActive) return;
    _listeningSession.setVoice(selection.isEmpty ? null : selection);
  }

  void _showVoicePackHint() {
    if (!mounted) return;
    final l10n = AppLocalizations.of(context);
    ScaffoldMessenger.maybeOf(context)?.showSnackBar(SnackBar(
      content: Text(l10n.translate('listening_voice_pack_hint')),
      duration: const Duration(seconds: 6),
      action: SnackBarAction(
        label: l10n.translate('listening_voice_pack_download'),
        onPressed: () => context.push('/settings/voice-packs'),
      ),
    ));
  }

  void _onListeningFallback(
      AudioBookEngineKind from, AudioBookEngineKind to, Object error) {
    // 同一种切换只提示一次，避免断网时每章都弹出。
    if (!mounted || !_announcedFallbacks.add('${from.name}>${to.name}')) return;
    final text = AppLocalizations.of(context)
        .translate('listening_switched_engine')
        .replaceAll('{engine}', _engineLabel(to));
    ScaffoldMessenger.maybeOf(context)
        ?.showSnackBar(SnackBar(content: Text(text)));
  }

  /// 「从这里听」：长按（翻页模式）弹出的菜单。
  Future<void> _showListenFromHere(int paragraph) async {
    if (!_listeningSession.available || _isHtml) return;
    final l10n = AppLocalizations.of(context);
    final chosen = await showModalBottomSheet<bool>(
      context: context,
      showDragHandle: true,
      useSafeArea: true,
      builder: (sheetContext) => ListTile(
        leading: const Icon(Icons.headphones_rounded),
        title: Text(l10n.translate('listening_from_here')),
        onTap: () => Navigator.pop(sheetContext, true),
      ),
    );
    if (chosen == true && mounted)
      unawaited(_startListening(paragraph: paragraph));
  }

  /// 翻页模式：当前朗读句不在本页时翻到它所在的页。
  void _followSwipeHighlight() {
    final metrics = _swipeMetrics;
    final range = _highlightTextRange;
    final context = _listeningParagraphKey.currentContext;
    if (!mounted ||
        !_settings.isPagedMode ||
        metrics == null ||
        metrics.pages.isEmpty ||
        range == null ||
        context == null) {
      return;
    }
    final root = context.findRenderObject();
    if (root == null || !root.attached) return;
    RenderParagraph? paragraph;
    void visit(RenderObject node) {
      if (paragraph != null) return;
      if (node is RenderParagraph) {
        paragraph = node;
        return;
      }
      node.visitChildren(visit);
    }

    visit(root);
    RenderObject? pages = root.parent;
    while (pages != null && pages is! RenderNovelHtmlPages) {
      pages = pages.parent;
    }
    final column = (pages as RenderNovelHtmlPages?)?.child;
    final text = paragraph;
    if (text == null || column == null) return;
    final length = text.text.toPlainText().length;
    final boxes = text.getBoxesForSelection(TextSelection(
      baseOffset: range.start.clamp(0, length),
      extentOffset: range.end.clamp(0, length),
    ));
    final top = boxes.isEmpty ? 0.0 : boxes.first.top;
    final y = MatrixUtils.transformPoint(
            text.getTransformTo(column), Offset(0, top + 1))
        .dy;
    final page = metrics.pages.indexWhere((slice) => y < slice.end);
    if (page >= 0 && page != _swipePage) _goToSwipePage(page);
  }

  /// 滚动模式：当前朗读段落离开可见区域时平滑滚过去。
  void _followListeningParagraph(int paragraph, int paragraphCount) {
    if (!mounted ||
        _settings.pageMode != NovelPageMode.scroll ||
        !_scrollController.hasClients) {
      return;
    }
    final context = _listeningParagraphKey.currentContext;
    if (context != null) {
      final box = context.findRenderObject() as RenderBox?;
      if (box != null && box.attached) {
        final top = box.localToGlobal(Offset.zero).dy;
        final bottom = top + box.size.height;
        final height = MediaQuery.sizeOf(context).height;
        // 面板占据底部约 260 像素。
        if (top >= 72 && bottom <= height - 260) return;
      }
      unawaited(Scrollable.ensureVisible(
        context,
        alignment: 0.2,
        duration: const Duration(milliseconds: 400),
        curve: Curves.easeInOut,
      ));
      return;
    }
    // 段落尚未构建（离视口太远）：先按比例跳过去，再精确对齐。
    final position = _scrollController.position;
    final ratio = paragraphCount <= 1 ? 0.0 : paragraph / paragraphCount;
    _scrollController.jumpTo((ratio * position.maxScrollExtent)
        .clamp(0.0, position.maxScrollExtent));
    WidgetsBinding.instance.addPostFrameCallback((_) {
      final target = _listeningParagraphKey.currentContext;
      if (mounted && target != null) {
        unawaited(Scrollable.ensureVisible(target, alignment: 0.2));
      }
    });
  }

  void _showListeningError(Object error) {
    final code = switch (error) {
      PlatformException(:final code) => code,
      AudioBookEngineException(:final code) => code,
      _ => '',
    };
    _showListeningMessage(switch (code) {
      'engine_unavailable' => 'listening_engine_unavailable',
      'voice_unavailable' => 'listening_voice_unavailable',
      'audio_focus_unavailable' => 'listening_audio_unavailable',
      _ => 'listening_failed',
    });
  }

  void _showListeningMessage(String key) {
    if (!mounted) return;
    final text = AppLocalizations.of(context).translate(key);
    ScaffoldMessenger.maybeOf(context)
        ?.showSnackBar(SnackBar(content: Text(text)));
  }

  // ============================================================
  // 自动滚动
  // ============================================================

  void _toggleAutoScroll() {
    if (!_autoScrolling) _listening.stop();
    setState(() => _autoScrolling = !_autoScrolling);
    if (_autoScrolling) {
      _startAutoScrollTimer();
    } else {
      _autoScrollTimer?.cancel();
    }
  }

  void _startAutoScrollTimer() {
    _autoScrollTimer?.cancel();
    if (_settings.isPagedMode) {
      // 分页/仿真模式下按速度定时自动翻页：1=慢(14秒), 2=中(9秒), 3=快(5秒)
      final seconds = _settings.autoScrollSpeed == 1
          ? 14
          : _settings.autoScrollSpeed == 2
              ? 9
              : 5;
      _autoScrollTimer = Timer.periodic(Duration(seconds: seconds), (_) {
        if (_chapterLoading || !mounted) return;
        if (_swipePage >= _swipeTotalPages - 1 &&
            _currentChapter >= _totalChapters - 1) {
          _autoScrollTimer?.cancel();
          setState(() => _autoScrolling = false);
          return;
        }
        _nextReadingPage();
      });
      return;
    }
    // 速度映射：1=慢(1px/50ms), 2=中(2px/50ms), 3=快(4px/50ms)
    final speedPx = _settings.autoScrollSpeed == 1
        ? 1.0
        : _settings.autoScrollSpeed == 2
            ? 2.0
            : 4.0;
    _autoScrollTimer = Timer.periodic(const Duration(milliseconds: 50), (_) {
      if (_chapterLoading) return;
      if (!_scrollController.hasClients) return;
      final maxScroll = _scrollController.position.maxScrollExtent;
      if (_scrollController.offset >= maxScroll - 2) {
        // 到底了，自动翻到下一章
        if (_currentChapter < _totalChapters - 1) {
          _loadChapter(_currentChapter + 1);
        } else {
          _autoScrollTimer?.cancel();
          setState(() => _autoScrolling = false);
        }
      } else {
        _scrollController.jumpTo(_scrollController.offset + speedPx);
      }
    });
  }

  // ============================================================
  // 书签
  // ============================================================

  Future<void> _loadBookmarks() async {
    final cached = await BookmarkManager.load(
      widget.comicId,
      userKey: _userId,
    );
    if (mounted && cached.isNotEmpty) {
      setState(() => _bookmarks = cached);
    }
    if (_userId.isEmpty) {
      if (cached.isEmpty) {
        final legacy = await BookmarkManager.loadLegacy(widget.comicId);
        if (mounted && legacy.isNotEmpty) {
          setState(() => _bookmarks = legacy);
        }
      }
      return;
    }

    try {
      final prefs = await SharedPreferences.getInstance();
      final migKey = 'migrated_novel_bookmarks_${_userId}_${widget.comicId}';
      final migrated = prefs.getBool(migKey) == true;
      final legacy = migrated
          ? const <NovelBookmark>[]
          : await BookmarkManager.loadLegacy(widget.comicId);

      final List<Map<String, dynamic>> remote;
      if (!migrated && legacy.isNotEmpty) {
        remote = await _api.importBookmarks(
          widget.comicId,
          legacy.map((b) => b.toServerJson()).toList(),
        );
        await BookmarkManager.clearLegacy(widget.comicId);
      } else {
        remote = await _api.getBookmarks(widget.comicId);
      }
      await prefs.setBool(migKey, true);

      final synced = remote.map(NovelBookmark.fromJson).toList();
      await BookmarkManager.save(widget.comicId, synced, userKey: _userId);
      if (mounted) setState(() => _bookmarks = synced);
    } catch (_) {
      // 离线或服务端异常时保留本地缓存。
    }
  }

  double _currentBookmarkPositionRatio() {
    if (_settings.isPagedMode) {
      return _swipeTotalPages > 1 ? _swipePage / (_swipeTotalPages - 1) : 0;
    }
    if (!_scrollController.hasClients) return 0;
    final maxScroll = _scrollController.position.maxScrollExtent;
    return maxScroll > 0
        ? (_scrollController.offset / maxScroll).clamp(0.0, 1.0).toDouble()
        : 0;
  }

  Future<void> _addBookmark() async {
    final positionRatio = _currentBookmarkPositionRatio();
    NovelBookmark? existing;
    for (final bookmark in _bookmarks) {
      if (bookmark.chapterIndex == _currentChapter &&
          (bookmark.positionRatio - positionRatio).abs() <= 0.001) {
        existing = bookmark;
        break;
      }
    }
    if (existing != null) {
      await _editBookmark(existing);
      return;
    }

    final now = DateTime.now();
    final bookmark = NovelBookmark(
      id: 'bookmark-${now.microsecondsSinceEpoch}',
      chapterIndex: _currentChapter,
      chapterTitle:
          _chapterTitle.isNotEmpty ? _chapterTitle : '第${_currentChapter + 1}章',
      positionRatio: positionRatio,
      timestamp: now.millisecondsSinceEpoch,
      updatedAt: now.millisecondsSinceEpoch,
    );
    final draft = await _showBookmarkEditor(bookmark, isNew: true);
    if (draft == null || !mounted) return;
    final saved = bookmark.copyWith(
      name: draft.name,
      note: draft.note,
      updatedAt: DateTime.now().millisecondsSinceEpoch,
    );
    setState(() => _bookmarks.add(saved));
    await BookmarkManager.save(widget.comicId, _bookmarks, userKey: _userId);
    if (_userId.isNotEmpty) {
      unawaited(
        _api
            .upsertBookmark(widget.comicId, saved.toServerJson())
            .catchError((_) => null),
      );
    }
  }

  Future<void> _editBookmark(NovelBookmark bookmark) async {
    final draft = await _showBookmarkEditor(bookmark, isNew: false);
    if (draft == null || !mounted) return;
    final updated = bookmark.copyWith(
      name: draft.name,
      note: draft.note,
      updatedAt: DateTime.now().millisecondsSinceEpoch,
    );
    setState(() {
      _bookmarks = _bookmarks
          .map((item) => item.id == updated.id ? updated : item)
          .toList();
    });
    await BookmarkManager.save(widget.comicId, _bookmarks, userKey: _userId);
    if (_userId.isNotEmpty) {
      unawaited(
        _api
            .updateBookmark(
              widget.comicId,
              updated.id,
              name: updated.name,
              note: updated.note,
            )
            .catchError((_) =>
                _api.upsertBookmark(widget.comicId, updated.toServerJson()))
            .catchError((_) => null),
      );
    }
  }

  Future<({String name, String note})?> _showBookmarkEditor(
    NovelBookmark bookmark, {
    required bool isNew,
  }) async {
    var name = bookmark.name;
    var note = bookmark.note;
    return showDialog<({String name, String note})>(
      context: context,
      builder: (dialogContext) => AlertDialog(
        title: Row(
          children: [
            const Icon(Icons.bookmark, color: Colors.amber, size: 20),
            const SizedBox(width: 8),
            Text(isNew ? '添加书签' : '编辑书签'),
          ],
        ),
        content: SingleChildScrollView(
          child: SizedBox(
            width: 420,
            child: Column(
              mainAxisSize: MainAxisSize.min,
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  bookmark.chapterTitle,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: Theme.of(dialogContext).textTheme.bodySmall,
                ),
                const SizedBox(height: 16),
                TextFormField(
                  initialValue: name,
                  autofocus: true,
                  maxLength: 80,
                  onChanged: (value) => name = value,
                  decoration: const InputDecoration(
                    labelText: '名称',
                    hintText: '例如：战斗场面',
                    border: OutlineInputBorder(),
                  ),
                ),
                const SizedBox(height: 8),
                TextFormField(
                  initialValue: note,
                  maxLength: 500,
                  maxLines: 4,
                  onChanged: (value) => note = value,
                  decoration: const InputDecoration(
                    labelText: '备注',
                    hintText: '记录此处的重要内容',
                    border: OutlineInputBorder(),
                  ),
                ),
              ],
            ),
          ),
        ),
        actions: [
          TextButton(
            onPressed: () => Navigator.of(dialogContext).pop(),
            child: const Text('取消'),
          ),
          FilledButton(
            onPressed: () => Navigator.of(dialogContext).pop((
              name: name.trim(),
              note: note.trim(),
            )),
            child: const Text('保存'),
          ),
        ],
      ),
    );
  }

  void _removeBookmark(String bookmarkID) {
    setState(() {
      _bookmarks.removeWhere((b) => b.id == bookmarkID);
    });
    BookmarkManager.save(widget.comicId, _bookmarks, userKey: _userId);
    if (_userId.isNotEmpty) {
      unawaited(
        _api.deleteBookmark(widget.comicId, bookmarkID).catchError((_) {}),
      );
    }
  }

  // ============================================================
  // 数据加载
  // ============================================================

  Future<void> _loadSettings() async {
    final local = await NovelSettings.load();
    if (mounted) setState(() => _settings = local);
    if (_userId.isEmpty) return;

    try {
      final res = await _api.getReaderPreferences();
      final rawNovel = res['globalNovel'];
      if (rawNovel is Map && rawNovel.isNotEmpty) {
        final merged =
            local.mergeCloudJson(Map<String, dynamic>.from(rawNovel));
        if (mounted) setState(() => _settings = merged);
        unawaited(merged.save());
        return;
      }
      final prefs = await SharedPreferences.getInstance();
      final migKey = 'migrated_novel_prefs_$_userId';
      if (prefs.getBool(migKey) != true) {
        await _api.saveReaderPreference('global_novel', local.toCloudJson());
        await prefs.setBool(migKey, true);
      }
    } catch (_) {
      // 离线或服务端异常时保留本机阅读设置。
    }
  }

  Future<void> _loadPages() async {
    try {
      // 同时获取页面列表和漫画详情（用于恢复阅读进度）
      final results = await Future.wait([
        _api.getPages(widget.comicId),
        _api.getComic(widget.comicId),
      ]);
      final savedPosition = await _positionStore.load();
      if (!mounted) return;
      final data = results[0];
      final comicData = results[1];
      final pages = (data['pages'] as List<dynamic>?) ?? [];

      // 如果没有通过路由指定初始章节，尝试从服务器恢复阅读进度
      final lastReadPage = (comicData['lastReadPage'] as num?)?.toInt() ?? 0;
      final serverRatio =
          (comicData['lastReadPositionRatio'] as num?)?.toDouble() ?? 0.0;
      final decision = resolveInitialNovelPosition(
        totalChapters: pages.length,
        initialChapter: _currentChapter,
        requestedChapter: widget.initialChapter,
        savedPosition: savedPosition,
        serverLastReadPage: lastReadPage,
        serverPositionRatio: serverRatio,
        serverReadAt: parseServerTimestamp(comicData['lastReadAt']),
        defaultSwipe: _settings.isPagedMode,
      );
      final startChapter = decision.startChapter;
      final initialRatio = decision.initialRatio;
      _positionToRestore = decision.positionToRestore;

      setState(() {
        _title = data['title'] ?? '';
        _totalChapters = pages.length;
        _chapters = pages.map((p) => Map<String, dynamic>.from(p)).toList();
        _currentChapter = startChapter;
        _loading = false;
        _loadError = null;
      });
      _activity.start(
        _currentChapter,
        _totalChapters,
        positionRatio: initialRatio > 0 ? initialRatio : null,
      );
      await _loadChapter(_currentChapter, position: _positionToRestore);
    } catch (e) {
      if (mounted) {
        setState(() {
          _loading = false;
          _loadError = '加载失败：$e';
        });
      }
    }
  }

  Future<void> _loadChapter(
    int index, {
    NovelReadingPosition? position,
    bool fromListening = false,
  }) async {
    if (index < 0 || index >= _totalChapters) return;
    if (!fromListening) _listening.stop();
    _positionSaveTimer?.cancel();
    _recapCancelToken?.cancel();
    _recapCancelToken = null;
    _recapRequestGeneration++;
    _htmlPageAnimation.stop();
    _htmlPageSlide = const AlwaysStoppedAnimation(Offset.zero);
    _positionToRestore = position;
    _lastKnownPosition = position;
    _htmlPreparing = false;
    final generation = ++_chapterLoadGeneration;
    setState(() {
      _chapterLoading = true;
      _currentChapter = index;
      _loadError = null;
      _swipePage = 0;
      _swipeTotalPages = 1;
      _showRecap = false;
      _recapLoading = false;
      _recapError = null;
      _recapData = _recapCache[index];
    });
    try {
      final data = await _chapterLoader.load(index);
      if (!mounted || generation != _chapterLoadGeneration) return;
      final content = (data['content'] as String?) ?? '';
      final chapterTitle = (data['title'] as String?) ?? '第${index + 1}章';
      final chapterMimeType = data['mimeType'] as String?;
      final isHtml = isNovelHtml(content, chapterMimeType);
      final paragraphs = splitNovelTextParagraphs(content, chapterMimeType);
      setState(() {
        _chapterContent = content;
        _chapterTitle = chapterTitle;
        _chapterMimeType = chapterMimeType;
        _isHtml = isHtml;
        _cachedParagraphs = paragraphs;
        _chapterLoading = false;
      });
      // 重置翻页状态并滚动到顶部
      _swipePage = 0;
      if (_scrollController.hasClients) {
        _scrollController.jumpTo(0);
      }
      _activity.updatePosition(
        index,
        _totalChapters,
        positionRatio: position?.ratio,
      );
      if (_settings.pageMode == NovelPageMode.scroll) {
        _restoreScrollPosition();
      }
      _schedulePositionSave();
      unawaited(_prefetchChapters(index));
    } catch (e) {
      if (mounted && generation == _chapterLoadGeneration) {
        _htmlPreparing = false;
        setState(() {
          _chapterContent = '';
          _chapterMimeType = null;
          _isHtml = false;
          _cachedParagraphs = const [];
          _chapterLoading = false;
          _loadError = '章节加载失败：$e';
        });
      }
    }
  }

  Future<void> _prefetchChapters(int index) async {
    // Fetch one at a time, prioritizing the next chapter on slow connections.
    for (final next in [index + 1, index - 1]) {
      if (!mounted || _currentChapter != index) return;
      if (next < 0 || next >= _totalChapters) continue;
      try {
        await _chapterLoader.load(next);
      } catch (_) {
        // Foreground navigation will retry a failed read-ahead request.
      }
    }
  }

  // ============================================================
  // 左右翻页(swipe)分页逻辑
  // ============================================================

  void _swipePrevPage() {
    if (_chapterLoading) return;
    _lastUserScroll = DateTime.now();
    if (_swipePage > 0) {
      _goToSwipePage(_swipePage - 1);
    } else if (_currentChapter > 0) {
      final chapter = _currentChapter - 1;
      // Resolve the last page only after the new chapter has been laid out.
      _loadChapter(chapter,
          position: NovelReadingPosition(
            chapter: chapter,
            page: 0,
            totalPages: 1,
            swipe: true,
            ratio: 1,
            updatedAt: DateTime.now(),
          ));
    }
  }

  void _swipeNextPage() {
    if (_chapterLoading) return;
    _lastUserScroll = DateTime.now();
    if (_swipePage < _swipeTotalPages - 1) {
      _goToSwipePage(_swipePage + 1);
    } else if (_currentChapter < _totalChapters - 1) {
      _loadChapter(_currentChapter + 1);
    }
  }

  void _goToSwipePage(int page, {bool animate = true}) {
    final targetPage = page.clamp(0, max(0, _swipeTotalPages - 1)).toInt();
    final direction = targetPage.compareTo(_swipePage);
    _positionToRestore = null;
    setState(() => _swipePage = targetPage);
    if (animate && direction != 0) {
      setState(() {
        _htmlPageSlide = Tween<Offset>(
          begin: Offset(direction.toDouble(), 0),
          end: Offset.zero,
        )
            .chain(CurveTween(curve: Curves.easeOutCubic))
            .animate(_htmlPageAnimation);
      });
      _htmlPageAnimation.forward(from: 0);
    }
    _schedulePositionSave();
  }

  // 保留同一排版的精确页码；图片加载、旋转等改变页数时按章内比例定位。
  void _onHtmlPageMetrics(NovelHtmlPageMetrics metrics) {
    _swipeMetrics = metrics;
    if (!mounted ||
        _chapterLoading ||
        _htmlPreparing ||
        !_settings.isPagedMode) {
      return;
    }
    final pages = metrics.pages.length;
    final ratio =
        _swipeTotalPages > 1 ? _swipePage / (_swipeTotalPages - 1) : 0.0;
    final page = _positionToRestore?.pageFor(pages) ??
        (ratio * (pages - 1)).round().clamp(0, pages - 1);
    _positionToRestore = null;
    if (_swipeTotalPages != pages || _swipePage != page) {
      setState(() {
        _swipeTotalPages = pages;
        _swipePage = page;
      });
    }
    _schedulePositionSave();
  }

  void _restoreScrollPosition({int attempt = 0}) {
    final generation = _chapterLoadGeneration;
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (!mounted ||
          _chapterLoading ||
          _htmlPreparing ||
          generation != _chapterLoadGeneration) {
        return;
      }
      final position = _positionToRestore;
      if (position == null) {
        _schedulePositionSave();
        return;
      }
      final hasDimensions = _scrollController.hasClients &&
          _scrollController.position.hasContentDimensions;
      final maxExtent =
          hasDimensions ? _scrollController.position.maxScrollExtent : 0.0;
      if ((!hasDimensions || (position.ratio > 0 && maxExtent <= 0)) &&
          attempt < 5) {
        _restoreScrollPosition(attempt: attempt + 1);
        return;
      }
      if (hasDimensions && maxExtent > 0) {
        _scrollController.jumpTo(position.ratio * maxExtent);
      }
      _positionToRestore = null;
      _schedulePositionSave();
    });
  }

  // ============================================================
  // 点击区域翻页
  // ============================================================

  void _handleContentTap(TapUpDetails details) {
    // 旧用户在上下滚动模式下保持原行为：点击任意位置切换菜单。
    if (_settings.pageMode == NovelPageMode.scroll &&
        !_settings.tapZonesInScrollMode) {
      _toggleOverlay();
      return;
    }

    final width = MediaQuery.of(context).size.width;
    if (width <= 0) return;
    final zone = resolveNovelTapZone(details.localPosition.dx / width);
    switch (zone) {
      case NovelTapZone.left:
        _executeTapAction(_settings.leftTapAction);
        break;
      case NovelTapZone.center:
        _executeTapAction(_settings.centerTapAction);
        break;
      case NovelTapZone.right:
        _executeTapAction(_settings.rightTapAction);
        break;
    }
  }

  void _executeTapAction(NovelTapAction action) {
    switch (action) {
      case NovelTapAction.previousPage:
        _previousReadingPage();
        break;
      case NovelTapAction.menu:
        _toggleOverlay();
        break;
      case NovelTapAction.nextPage:
        _nextReadingPage();
        break;
      case NovelTapAction.none:
        break;
    }
  }

  void _previousReadingPage() {
    if (_settings.pageMode == NovelPageMode.realistic) {
      _curlController.flipPrevious();
    } else if (_settings.pageMode == NovelPageMode.swipe) {
      _swipePrevPage();
    } else {
      _scrollReadingPage(forward: false);
    }
  }

  void _nextReadingPage() {
    if (_settings.pageMode == NovelPageMode.realistic) {
      _curlController.flipNext();
    } else if (_settings.pageMode == NovelPageMode.swipe) {
      _swipeNextPage();
    } else {
      _scrollReadingPage(forward: true);
    }
  }

  void _scrollReadingPage({required bool forward}) {
    if (!_scrollController.hasClients) {
      if (forward) {
        _nextChapter();
      } else {
        _prevChapter();
      }
      return;
    }

    final position = _scrollController.position;
    final step = position.viewportDimension * 0.85;
    if (forward) {
      if (position.pixels < position.maxScrollExtent - 2) {
        _scrollController.animateTo(
          min(position.maxScrollExtent, position.pixels + step),
          duration: const Duration(milliseconds: 240),
          curve: Curves.easeOut,
        );
      } else {
        _nextChapter();
      }
      return;
    }

    if (position.pixels > position.minScrollExtent + 2) {
      _scrollController.animateTo(
        max(position.minScrollExtent, position.pixels - step),
        duration: const Duration(milliseconds: 240),
        curve: Curves.easeOut,
      );
      return;
    }

    if (_currentChapter > 0) {
      _loadChapter(_currentChapter - 1).then((_) {
        WidgetsBinding.instance.addPostFrameCallback((_) {
          if (!mounted || !_scrollController.hasClients) return;
          _scrollController.jumpTo(_scrollController.position.maxScrollExtent);
        });
      });
    }
  }

  /// 搜索用：按需懒提取并缓存章节纯文本内容
  Future<String> _getChapterText(int index) async {
    final cached = _chapterCache[index];
    if (cached != null) return cached;
    if (index == _currentChapter && _chapterContent.isNotEmpty) {
      final text = _stripHtml(_chapterContent, _chapterMimeType);
      _chapterCache.put(index, text);
      return text;
    }
    try {
      final data = await _chapterLoader.load(index);
      final content = (data['content'] as String?) ?? '';
      final mimeType = data['mimeType'] as String?;
      final text = _stripHtml(content, mimeType);
      _chapterCache.put(index, text);
      return text;
    } catch (_) {
      return '';
    }
  }

  // ============================================================
  // 导航
  // ============================================================

  Future<void> _handleSystemBack() async {
    if (_showTOC ||
        _showSettings ||
        _showTapSettings ||
        _showSearch ||
        _showTtsPanel ||
        _showRecap ||
        _showOverlay) {
      setState(() {
        _showTOC = false;
        _showSettings = false;
        _showTapSettings = false;
        _showSearch = false;
        _showTtsPanel = false;
        _showRecap = false;
        _showOverlay = false;
      });
      return;
    }
    await _onWillPop();
  }

  Future<void> _onWillPop() async {
    if (_exiting) return;
    _exiting = true;
    _listening.stop();
    _autoScrollTimer?.cancel();
    _positionSaveTimer?.cancel();
    await _savePosition();
    try {
      await _activity.finish().timeout(const Duration(seconds: 2));
    } catch (_) {
      // 网络慢或离线时不阻塞返回
    }
    if (!mounted) return;
    notifyReadingProgress(ref, widget.comicId);
    final navigator = Navigator.of(context);
    if (navigator.canPop()) {
      navigator.pop();
    } else {
      _exiting = false;
    }
  }

  void _toggleOverlay() {
    setState(() {
      _showOverlay = !_showOverlay;
      if (!_showOverlay) {
        _showTOC = false;
        _showSettings = false;
        _showTapSettings = false;
        _showSearch = false;
      }
    });
  }

  void _goToChapter(int index) {
    setState(() {
      _showTOC = false;
      _showSearch = false;
      _showSettings = false;
      _showTapSettings = false;
      _showOverlay = false;
    });
    _loadChapter(index);
  }

  Future<void> _goToBookmark(NovelBookmark bookmark) async {
    setState(() {
      _showTOC = false;
      _showSearch = false;
      _showSettings = false;
      _showTapSettings = false;
      _showOverlay = false;
    });
    await _loadChapter(bookmark.chapterIndex);
    _restoreBookmarkPosition(bookmark.positionRatio);
  }

  void _restoreBookmarkPosition(double rawRatio) {
    final ratio = rawRatio.clamp(0.0, 1.0).toDouble();
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (!mounted) return;
      if (_settings.isPagedMode) {
        WidgetsBinding.instance.addPostFrameCallback((_) {
          if (!mounted) return;
          final target = (ratio * max(0, _swipeTotalPages - 1)).round();
          _goToSwipePage(target, animate: false);
        });
        return;
      }
      if (_scrollController.hasClients) {
        final target = ratio * _scrollController.position.maxScrollExtent;
        _scrollController.jumpTo(target);
      }
    });
  }

  void _prevChapter() {
    if (_currentChapter > 0) _loadChapter(_currentChapter - 1);
  }

  void _nextChapter() {
    if (_currentChapter < _totalChapters - 1) {
      _loadChapter(_currentChapter + 1);
    }
  }

  void _updateSettings(NovelSettings s) {
    final position = NovelReadingPosition(
        chapter: _currentChapter,
        page: _swipePage,
        totalPages: _swipeTotalPages,
        swipe: _settings.isPagedMode,
        ratio: _currentBookmarkPositionRatio(),
        updatedAt: DateTime.now());
    final oldSpeed = _settings.autoScrollSpeed;
    final oldPageMode = _settings.pageMode;
    final oldFontSize = _settings.fontSize;
    final oldLineHeight = _settings.lineHeight;
    final oldPadding = _settings.padding;
    final oldFont = _settings.font;
    final oldDoubleLandscape = _settings.doublePageInLandscape;
    setState(() => _settings = s);
    s.save();
    if (_userId.isNotEmpty) {
      _prefsSaveTimer?.cancel();
      _prefsSaveTimer = Timer(const Duration(milliseconds: 500), () {
        unawaited(
          _api
              .saveReaderPreference('global_novel', s.toCloudJson())
              .catchError((_) {}),
        );
      });
    }
    // 自动滚动速度变更时，动态更新定时器
    if (_autoScrolling && s.autoScrollSpeed != oldSpeed) {
      _startAutoScrollTimer();
    }
    // 翻页模式变更时重新计算页数
    if (s.pageMode != oldPageMode) {
      _positionToRestore = position;
      _swipePage = 0;
      if (s.pageMode == NovelPageMode.scroll) {
        _restoreScrollPosition();
      }
    } else if (s.isPagedMode &&
        (s.fontSize != oldFontSize ||
            s.lineHeight != oldLineHeight ||
            s.padding != oldPadding ||
            s.font != oldFont ||
            s.doublePageInLandscape != oldDoubleLandscape)) {
      // 排版变化后按章内比例恢复，避免丢失正在阅读的位置。
      _positionToRestore = position;
      _swipePage = 0;
    }
  }

  String _stripHtml(String content, [String? mimeType]) =>
      novelPlainText(content, mimeType);

  // ============================================================
  // AI 前情提要
  // ============================================================

  void _expandChapterRecap() {
    if (_recapLoading) {
      setState(() => _showRecap = true);
      return;
    }
    if (_recapData != null) {
      setState(() {
        _showRecap = true;
        _recapError = null;
      });
      return;
    }
    unawaited(_fetchChapterRecap());
  }

  void _collapseChapterRecap() {
    setState(() => _showRecap = false);
  }

  Future<void> _fetchChapterRecap({bool forceRefresh = false}) async {
    if (_currentChapter <= 0) return;
    if (_recapLoading && !forceRefresh) return;

    _recapCancelToken?.cancel();
    final cancelToken = CancelToken();
    _recapCancelToken = cancelToken;
    final chapterIndex = _currentChapter;
    final generation = ++_recapRequestGeneration;
    final locale = AppLocalizations.of(context).locale;
    final targetLang = locale.languageCode == 'en' ? 'en' : 'zh-CN';

    setState(() {
      _showRecap = true;
      _recapLoading = true;
      _recapError = null;
    });

    try {
      final recap = await _api.getChapterRecap(
        widget.comicId,
        chapterIndex: chapterIndex,
        targetLang: targetLang,
        cancelToken: cancelToken,
      );
      if (!mounted ||
          generation != _recapRequestGeneration ||
          chapterIndex != _currentChapter) {
        return;
      }
      if (recap != null) {
        _recapCache[chapterIndex] = recap;
      } else {
        _recapCache.remove(chapterIndex);
      }
      setState(() {
        _recapData = recap;
        _recapLoading = false;
        _recapError = null;
      });
    } on DioException catch (e) {
      if (CancelToken.isCancel(e)) return;
      if (!mounted ||
          generation != _recapRequestGeneration ||
          chapterIndex != _currentChapter) {
        return;
      }
      String? errorMessage;
      final responseData = e.response?.data;
      if (responseData is Map && responseData['error'] != null) {
        errorMessage = responseData['error'].toString().trim();
      }
      setState(() {
        _recapLoading = false;
        _recapError = errorMessage ?? '';
      });
    } catch (_) {
      if (!mounted ||
          generation != _recapRequestGeneration ||
          chapterIndex != _currentChapter) {
        return;
      }
      setState(() {
        _recapLoading = false;
        _recapError = '';
      });
    }
  }

  // ============================================================
  // UI 构建
  // ============================================================

  @override
  Widget build(BuildContext context) {
    // 尽早监听 AI 状态，与章节列表并行拉取，避免正文渲染后再插入按钮引起排版抖动。
    final aiConfigured = ref.watch(aiConfiguredProvider).valueOrNull ?? false;

    if (_loading) {
      return Scaffold(
        backgroundColor: _settings.backgroundColor,
        body: Center(
          child: CircularProgressIndicator(color: _settings.textColor),
        ),
      );
    }

    // 加载失败时显示错误+重试
    if (_loadError != null && _chapters.isEmpty) {
      return Scaffold(
        backgroundColor: _settings.backgroundColor,
        appBar: AppBar(
          backgroundColor: _settings.backgroundColor,
          foregroundColor: _settings.textColor,
          elevation: 0,
          title: Text(_title.isNotEmpty ? _title : '小说阅读器'),
        ),
        body: Center(
          child: Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              Icon(Icons.error_outline,
                  size: 48, color: _settings.secondaryTextColor),
              const SizedBox(height: 16),
              Text(
                _loadError!,
                style: TextStyle(
                    color: _settings.secondaryTextColor, fontSize: 14),
                textAlign: TextAlign.center,
              ),
              const SizedBox(height: 24),
              FilledButton.icon(
                onPressed: () {
                  setState(() {
                    _loading = true;
                    _loadError = null;
                  });
                  _loadPages();
                },
                icon: const Icon(Icons.refresh),
                label: const Text('重试'),
              ),
              const SizedBox(height: 12),
              TextButton(
                onPressed: () => Navigator.of(context).pop(),
                child: Text('返回',
                    style: TextStyle(color: _settings.secondaryTextColor)),
              ),
            ],
          ),
        ),
      );
    }

    return PopScope(
      canPop: false,
      onPopInvokedWithResult: (didPop, _) async {
        if (didPop) return;
        await _handleSystemBack();
      },
      child: Scaffold(
        backgroundColor: _settings.backgroundColor,
        body: Stack(
          children: [
            // 主体内容
            Column(
              children: [
                // 顶部章节标题栏
                _buildHeaderBar(),
                // 文本内容
                Expanded(
                  child: GestureDetector(
                    behavior: HitTestBehavior.translucent,
                    onTapUp: _handleContentTap,
                    child: _buildContentView(aiConfigured: aiConfigured),
                  ),
                ),
                // 底部状态栏
                _buildStatusBar(),
              ],
            ),

            // 顶部工具栏覆盖层
            if (_showOverlay) _buildTopOverlay(),

            // 底部工具栏覆盖层
            if (_showOverlay) _buildBottomOverlay(),

            // 目录/书签面板（左侧抽屉）
            if (_showTOC) ...[
              GestureDetector(
                onTap: () => setState(() => _showTOC = false),
                child: Container(color: Colors.black54),
              ),
              Positioned(
                left: 0,
                top: 0,
                bottom: 0,
                width: MediaQuery.of(context).size.width * 0.78,
                child: TOCBookmarkPanel(
                  settings: _settings,
                  chapters: _chapters,
                  currentChapter: _currentChapter,
                  bookmarks: _bookmarks,
                  onGoToChapter: _goToChapter,
                  onGoToBookmark: _goToBookmark,
                  onClose: () => setState(() => _showTOC = false),
                  onAddBookmark: _addBookmark,
                  onEditBookmark: _editBookmark,
                  onRemoveBookmark: _removeBookmark,
                  initialTabIndex: _tocInitialTab,
                ),
              ),
            ],

            // 搜索面板（右侧抽屉）
            if (_showSearch) ...[
              GestureDetector(
                onTap: () => setState(() => _showSearch = false),
                child: Container(color: Colors.black54),
              ),
              Positioned(
                right: 0,
                top: 0,
                bottom: 0,
                width: MediaQuery.of(context).size.width * 0.88,
                child: SearchPanel(
                  settings: _settings,
                  chapters: _chapters,
                  currentChapter: _currentChapter,
                  comicId: widget.comicId,
                  onGoToChapter: _goToChapter,
                  onClose: () => setState(() => _showSearch = false),
                  getChapterContent: _getChapterText,
                  searchOnServer: (query, {limit = 100, cancelToken}) =>
                      _api.searchNovel(
                    widget.comicId,
                    query,
                    limit: limit,
                    cancelToken: cancelToken,
                  ),
                ),
              ),
            ],

            // 排版设置面板（底部弹出）
            if (_showSettings) ...[
              GestureDetector(
                onTap: () => setState(() => _showSettings = false),
                child: Container(color: Colors.transparent),
              ),
              Positioned(
                bottom: 0,
                left: 0,
                right: 0,
                child: SettingsPanel(
                  settings: _settings,
                  onChanged: _updateSettings,
                  onClose: () => setState(() => _showSettings = false),
                ),
              ),
            ],

            // 点击区域设置面板（底部弹出）
            if (_showTapSettings) ...[
              GestureDetector(
                onTap: () => setState(() => _showTapSettings = false),
                child: Container(color: Colors.transparent),
              ),
              Positioned(
                bottom: 0,
                left: 0,
                right: 0,
                child: NovelTapZoneSettingsPanel(
                  settings: _settings,
                  onChanged: _updateSettings,
                  onClose: () => setState(() => _showTapSettings = false),
                ),
              ),
            ],

            // TTS 控制面板
            if (_showTtsPanel && _listening.isActive)
              Positioned(
                bottom: 60,
                left: 0,
                right: 0,
                child: Center(
                  child: TTSControlPanel(
                    settings: _settings,
                    chapterTitle: _listening.chapter?.title.isNotEmpty == true
                        ? _listening.chapter!.title
                        : _chapterTitle,
                    listening: _listening,
                    rates: _listeningRates,
                    onRateChanged: _setListeningRate,
                    engineLabel: _listening.engineKind == null
                        ? ''
                        : _engineLabel(_listening.engineKind!),
                    // 系统音色只对系统 TTS 生效。
                    onChooseVoice: _listeningSession.canChooseSystemVoice
                        ? _chooseListeningVoice
                        : null,
                    onClose: () => setState(() => _showTtsPanel = false),
                  ),
                ),
              ),

            // TTS 播放中迷你指示器
            if (_listening.isActive && !_showTtsPanel)
              Positioned(
                bottom: 60,
                right: 12,
                child: GestureDetector(
                  onTap: () => setState(() => _showTtsPanel = true),
                  child: Container(
                    padding:
                        const EdgeInsets.symmetric(horizontal: 10, vertical: 6),
                    decoration: BoxDecoration(
                      color:
                          Theme.of(context).colorScheme.primary.withAlpha(220),
                      borderRadius: BorderRadius.circular(20),
                      boxShadow: const [
                        BoxShadow(color: Colors.black26, blurRadius: 8),
                      ],
                    ),
                    child: Row(
                      mainAxisSize: MainAxisSize.min,
                      children: [
                        const Icon(Icons.volume_up,
                            size: 14, color: Colors.white),
                        const SizedBox(width: 4),
                        Text(
                          AppLocalizations.of(context).translate(
                              _listening.isPaused
                                  ? 'listening_paused'
                                  : 'listening_playing'),
                          style: const TextStyle(
                              fontSize: 11, color: Colors.white),
                        ),
                      ],
                    ),
                  ),
                ),
              ),

            // 自动滚动状态指示条
            if (_autoScrolling)
              Positioned(
                top: MediaQuery.of(context).padding.top + 36,
                left: 0,
                right: 0,
                child: Center(
                  child: Container(
                    padding:
                        const EdgeInsets.symmetric(horizontal: 12, vertical: 5),
                    decoration: BoxDecoration(
                      color: _settings.isDark
                          ? Colors.green.withAlpha(25)
                          : Colors.green.withAlpha(30),
                      borderRadius: BorderRadius.circular(20),
                      border: Border.all(color: Colors.green.withAlpha(60)),
                    ),
                    child: Row(
                      mainAxisSize: MainAxisSize.min,
                      children: [
                        Container(
                          width: 6,
                          height: 6,
                          decoration: const BoxDecoration(
                            color: Colors.green,
                            shape: BoxShape.circle,
                          ),
                        ),
                        const SizedBox(width: 6),
                        Text(
                          '自动翻页中 · ${_settings.autoScrollSpeed == 1 ? '慢速' : _settings.autoScrollSpeed == 2 ? '中速' : '快速'}',
                          style: TextStyle(
                            fontSize: 10,
                            color: _settings.isDark
                                ? Colors.green[300]
                                : Colors.green[700],
                          ),
                        ),
                        const SizedBox(width: 6),
                        GestureDetector(
                          onTap: _toggleAutoScroll,
                          child: Icon(Icons.close,
                              size: 14,
                              color: _settings.isDark
                                  ? Colors.green[400]
                                  : Colors.green[600]),
                        ),
                      ],
                    ),
                  ),
                ),
              ),
          ],
        ),
      ),
    );
  }

  /// 顶部章节标题栏（沉浸式）
  Widget _buildHeaderBar() {
    return Container(
      padding: EdgeInsets.fromLTRB(
        12,
        MediaQuery.of(context).padding.top + 4,
        12,
        4,
      ),
      color: _settings.backgroundColor,
      child: Row(
        children: [
          // 常驻返回按钮
          Semantics(
            button: true,
            label: MaterialLocalizations.of(context).backButtonTooltip,
            child: Tooltip(
              message: MaterialLocalizations.of(context).backButtonTooltip,
              child: GestureDetector(
                behavior: HitTestBehavior.opaque,
                onTap: _onWillPop,
                child: Padding(
                  padding: const EdgeInsets.only(right: 10, top: 2, bottom: 2),
                  child: Icon(
                    Icons.arrow_back_ios_new_rounded,
                    size: 15,
                    color: _settings.secondaryTextColor,
                  ),
                ),
              ),
            ),
          ),
          // 目录按钮
          GestureDetector(
            behavior: HitTestBehavior.opaque,
            onTap: () => setState(() {
              _tocInitialTab = 0;
              _showTOC = true;
              _showOverlay = false;
            }),
            child: Padding(
              padding: const EdgeInsets.symmetric(horizontal: 2, vertical: 2),
              child: Icon(Icons.list,
                  size: 16, color: _settings.secondaryTextColor),
            ),
          ),
          const SizedBox(width: 6),
          // 章节标题
          Expanded(
            child: Text(
              _chapterTitle.isNotEmpty
                  ? _chapterTitle
                  : '第${_currentChapter + 1}章',
              style: TextStyle(
                color: _settings.secondaryTextColor,
                fontSize: 11,
              ),
              textAlign: TextAlign.center,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
            ),
          ),
          const SizedBox(width: 4),
          if (_listeningSession.available) ...[
            Semantics(
              button: true,
              child: Tooltip(
                message: AppLocalizations.of(context).translate('listening'),
                child: GestureDetector(
                  behavior: HitTestBehavior.opaque,
                  onTap: _startListening,
                  child: Padding(
                    padding: const EdgeInsets.symmetric(horizontal: 4),
                    child: Icon(
                      _listening.isActive ? Icons.volume_up : Icons.headphones,
                      size: 16,
                      color: _settings.secondaryTextColor,
                    ),
                  ),
                ),
              ),
            ),
            const SizedBox(width: 4),
          ],
          // 搜索按钮
          GestureDetector(
            onTap: () => setState(() {
              _showSearch = true;
              _showOverlay = false;
            }),
            child: Icon(Icons.search,
                size: 16, color: _settings.secondaryTextColor),
          ),
          const SizedBox(width: 8),
          // 书签按钮
          GestureDetector(
            onTap: _addBookmark,
            child: Icon(Icons.bookmark_add_outlined,
                size: 16, color: _settings.secondaryTextColor),
          ),
          const SizedBox(width: 8),
          // 排版设置
          GestureDetector(
            onTap: () => setState(() {
              _showSettings = true;
              _showOverlay = false;
            }),
            child: Icon(Icons.text_fields,
                size: 16, color: _settings.secondaryTextColor),
          ),
        ],
      ),
    );
  }

  /// 底部状态栏（沉浸式微弱显示）
  Widget _buildStatusBar() {
    final progress = _totalChapters > 0
        ? ((_currentChapter + 1) / _totalChapters * 100).round()
        : 0;
    // Opening a panel must not change the page height or its reading position.
    return Visibility(
      visible: !(_showTOC || _showSettings || _showTapSettings || _showSearch),
      maintainSize: true,
      maintainAnimation: true,
      maintainState: true,
      child: Container(
        padding: EdgeInsets.fromLTRB(
          16,
          2,
          16,
          MediaQuery.of(context).padding.bottom + 2,
        ),
        color: _settings.backgroundColor,
        child: Row(
          mainAxisAlignment: MainAxisAlignment.spaceBetween,
          children: [
            Text(
              _chapterTitle.isNotEmpty
                  ? _chapterTitle
                  : '第${_currentChapter + 1}章',
              style: TextStyle(
                  color: _settings.secondaryTextColor.withAlpha(120),
                  fontSize: 10),
            ),
            Row(
              children: [
                Text(
                  '$progress%',
                  style: TextStyle(
                      color: _settings.secondaryTextColor.withAlpha(120),
                      fontSize: 10),
                ),
                const SizedBox(width: 12),
                Text(
                  _currentTime,
                  style: TextStyle(
                      color: _settings.secondaryTextColor.withAlpha(120),
                      fontSize: 10),
                ),
              ],
            ),
          ],
        ),
      ),
    );
  }

  /// 文本内容区域
  Widget _buildContentView({required bool aiConfigured}) {
    if (_chapterLoading) {
      return Center(
        child: CircularProgressIndicator(
          color: _settings.textColor.withAlpha(128),
        ),
      );
    }

    // 章节加载失败时显示重试
    if (_loadError != null && _chapterContent.isEmpty) {
      return Center(
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            Icon(Icons.error_outline,
                size: 40, color: _settings.secondaryTextColor),
            const SizedBox(height: 12),
            Text(
              _loadError!,
              style:
                  TextStyle(color: _settings.secondaryTextColor, fontSize: 13),
              textAlign: TextAlign.center,
            ),
            const SizedBox(height: 16),
            FilledButton.icon(
              onPressed: () {
                setState(() => _loadError = null);
                _loadChapter(_currentChapter);
              },
              icon: const Icon(Icons.refresh, size: 18),
              label: const Text('重试'),
            ),
          ],
        ),
      );
    }

    final paragraphs = _cachedParagraphs;

    // 听书高亮：只在纯文本章节、正在听本章时定位当前句。
    final highlight = !_isHtml &&
            _listening.isActive &&
            !_listening.isLoading &&
            _listening.chapter?.chapterIndex == _currentChapter
        ? _listeningSession.locateCurrent(paragraphs)
        : null;
    if (highlight == null) _highlightTextRange = null;
    final followKey = '$_currentChapter:${_listening.segment}';
    if (highlight != null &&
        followKey != _followedSegment &&
        _listening.isPlaying &&
        DateTime.now().difference(_lastUserScroll) >
            const Duration(seconds: 5)) {
      _followedSegment = followKey;
      final count = paragraphs.length;
      WidgetsBinding.instance.addPostFrameCallback((_) {
        if (_settings.isPagedMode) {
          _followSwipeHighlight();
        } else {
          _followListeningParagraph(highlight.paragraph, count);
        }
      });
    }

    final showChapterRecap = aiConfigured && _currentChapter > 0;

    List<Widget> contentWidgets({double? maxImageHeight}) => <Widget>[
          // 章节标题
          NovelPageAtomic(
              child: Padding(
            padding: EdgeInsets.only(bottom: showChapterRecap ? 16 : 24),
            child: Text(
              _chapterTitle,
              style: TextStyle(
                color: _settings.textColor,
                fontSize: _settings.fontSize + 4,
                fontWeight: FontWeight.bold,
                height: 1.4,
                fontFamily: _settings.fontFamily,
              ),
              textAlign: TextAlign.center,
            ),
          )),
          // AI 前情提要（章节标题下方）
          if (showChapterRecap)
            NovelChapterRecapCard(
              settings: _settings,
              expanded: _showRecap,
              loading: _recapLoading,
              recap: _recapData,
              error: _recapError,
              onExpand: _expandChapterRecap,
              onCollapse: _collapseChapterRecap,
              onRefresh: () =>
                  unawaited(_fetchChapterRecap(forceRefresh: true)),
            ),
          // 章节正文（段落）
          if (_isHtml)
            _buildHtmlContent(maxImageHeight: maxImageHeight)
          else
            for (var i = 0; i < paragraphs.length; i++)
              _buildTextParagraph(i, paragraphs[i], highlight),
          // 上/下一章按钮
          const SizedBox(height: 20),
          Divider(color: _settings.secondaryTextColor.withAlpha(40)),
          const SizedBox(height: 12),
          NovelPageAtomic(
              child: Row(
            mainAxisAlignment: MainAxisAlignment.spaceEvenly,
            children: [
              if (_currentChapter > 0)
                TextButton.icon(
                  onPressed: _prevChapter,
                  icon: Icon(Icons.chevron_left,
                      color: _settings.secondaryTextColor),
                  label: Text('上一章',
                      style: TextStyle(color: _settings.secondaryTextColor)),
                ),
              Text(
                '${_currentChapter + 1} / $_totalChapters',
                style: TextStyle(
                    fontSize: 12, color: _settings.secondaryTextColor),
              ),
              if (_currentChapter < _totalChapters - 1)
                TextButton.icon(
                  onPressed: _nextChapter,
                  icon: Icon(Icons.chevron_right,
                      color: _settings.secondaryTextColor),
                  label: Text('下一章',
                      style: TextStyle(color: _settings.secondaryTextColor)),
                ),
            ],
          )),
          const SizedBox(height: 20),
        ];

    // ====== 超级仿真翻页(realistic)模式 ======
    if (_settings.pageMode == NovelPageMode.realistic) {
      return LayoutBuilder(builder: (context, constraints) {
        final generation = _chapterLoadGeneration;
        final pageHeight = max(1.0, constraints.maxHeight - 18 - 36);
        return NovelRealisticCurlStage(
          key: ValueKey('novel-realistic-curl-$generation'),
          page: _swipePage,
          totalPages: _swipeTotalPages,
          chapterLoadGeneration: generation,
          settings: _settings,
          controller: _curlController,
          onMetrics: (metrics) {
            if (generation == _chapterLoadGeneration) {
              _onHtmlPageMetrics(metrics);
            }
          },
          onPageChanged: (targetPage) =>
              _goToSwipePage(targetPage, animate: false),
          onNextChapter: () {
            if (_currentChapter < _totalChapters - 1) {
              _loadChapter(_currentChapter + 1);
            }
          },
          onPrevChapter: () {
            if (_currentChapter > 0) {
              final chapter = _currentChapter - 1;
              _loadChapter(
                chapter,
                position: NovelReadingPosition(
                  chapter: chapter,
                  page: 0,
                  totalPages: 1,
                  swipe: true,
                  ratio: 1,
                  updatedAt: DateTime.now(),
                ),
              );
            }
          },
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: contentWidgets(maxImageHeight: pageHeight),
          ),
        );
      });
    }

    // ====== 左右翻页(swipe)模式 ======
    if (_settings.pageMode == NovelPageMode.swipe) {
      return LayoutBuilder(builder: (context, constraints) {
        final generation = _chapterLoadGeneration;
        final pageHeight = max(1.0, constraints.maxHeight - 16 - 40);
        final pageView = KeyedSubtree(
          key: ValueKey(_isHtml ? 'novel-html-pages' : 'novel-text-pages'),
          child: NovelHtmlPages(
            key: ValueKey(generation),
            page: _swipePage,
            onMetrics: (metrics) {
              if (generation == _chapterLoadGeneration) {
                _onHtmlPageMetrics(metrics);
              }
            },
            child: RepaintBoundary(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: contentWidgets(maxImageHeight: pageHeight),
              ),
            ),
          ),
        );
        return GestureDetector(
          behavior: HitTestBehavior.opaque,
          onHorizontalDragStart: (_) => _htmlDragDistance = 0,
          onHorizontalDragUpdate: (details) =>
              _htmlDragDistance += details.delta.dx,
          onHorizontalDragEnd: (details) {
            final velocity = details.primaryVelocity ?? 0;
            if (_htmlDragDistance < -40 || velocity < -300) {
              _swipeNextPage();
            } else if (_htmlDragDistance > 40 || velocity > 300) {
              _swipePrevPage();
            }
          },
          child: Padding(
            padding: EdgeInsets.fromLTRB(_settings.horizontalPadding, 16,
                _settings.horizontalPadding, 0),
            child: Column(
              children: [
                Expanded(
                  child: ClipRect(
                    child: SlideTransition(
                      position: _htmlPageSlide,
                      child: pageView,
                    ),
                  ),
                ),
                SizedBox(
                  height: 40,
                  child: _swipeTotalPages > 1
                      ? Center(
                          child: Text('${_swipePage + 1} / $_swipeTotalPages',
                              style: TextStyle(
                                  fontSize: 10,
                                  color: _settings.secondaryTextColor)),
                        )
                      : null,
                ),
              ],
            ),
          ),
        );
      });
    }
    // ====== 上下滚动模式 ======
    return NotificationListener<ScrollStartNotification>(
      onNotification: (notification) {
        // 用户手动滚动时暂停听书跟随。
        if (notification.dragDetails != null) _lastUserScroll = DateTime.now();
        return false;
      },
      child: ListView(
        controller: _scrollController,
        padding: EdgeInsets.fromLTRB(
          _settings.horizontalPadding,
          16,
          _settings.horizontalPadding,
          80,
        ),
        children: contentWidgets(),
      ),
    );
  }

  /// 纯文本段落：听书时高亮当前句；滚动模式在选择菜单中提供「从这里听」，
  /// 翻页模式长按段落弹出「从这里听」。
  Widget _buildTextParagraph(
    int index,
    String text,
    ({int paragraph, int start, int end})? highlight,
  ) {
    const indent = '　　';
    final style = TextStyle(
      color: _settings.textColor,
      fontSize: _settings.fontSize,
      height: _settings.lineHeight,
      fontFamily: _settings.fontFamily,
    );
    final active = highlight != null && highlight.paragraph == index;
    final TextSpan span;
    if (active) {
      final sentence = _listening.currentText.trim();
      var start = sentence.isEmpty ? -1 : text.indexOf(sentence);
      var end = start >= 0 ? start + sentence.length : -1;
      if (start < 0) {
        start = highlight.start.clamp(0, text.length);
        end = highlight.end.clamp(start, text.length);
      }
      final color = Theme.of(context)
          .colorScheme
          .primary
          .withAlpha(_settings.isDark ? 70 : 40);
      _highlightTextRange =
          (start: start + indent.length, end: end + indent.length);
      span = TextSpan(style: style, children: [
        TextSpan(text: '$indent${text.substring(0, start)}'),
        TextSpan(
          text: text.substring(start, end),
          style: TextStyle(backgroundColor: color),
        ),
        TextSpan(text: text.substring(end)),
      ]);
    } else {
      span = TextSpan(text: '$indent$text', style: style);
    }
    final canListen = _listeningSession.available;
    final Widget child;
    if (_settings.isPagedMode) {
      child = GestureDetector(
        onLongPress: canListen ? () => _showListenFromHere(index) : null,
        child: Text.rich(span),
      );
    } else {
      child = SelectableText.rich(
        span,
        contextMenuBuilder: (context, editableTextState) {
          final items = [
            ...editableTextState.contextMenuButtonItems,
            if (canListen)
              ContextMenuButtonItem(
                label: AppLocalizations.of(context)
                    .translate('listening_from_here'),
                onPressed: () {
                  editableTextState.hideToolbar();
                  unawaited(_startListening(paragraph: index));
                },
              ),
          ];
          return AdaptiveTextSelectionToolbar.buttonItems(
            anchors: editableTextState.contextMenuAnchors,
            buttonItems: items,
          );
        },
      );
    }
    return Padding(
      key: active ? _listeningParagraphKey : null,
      padding: const EdgeInsets.only(bottom: 16),
      child: child,
    );
  }

  void _handleHtmlPreparingChanged(bool preparing) {
    final wasPreparing = _htmlPreparing;
    _htmlPreparing = preparing;
    if (wasPreparing &&
        !preparing &&
        mounted &&
        _settings.pageMode == NovelPageMode.scroll &&
        _positionToRestore != null) {
      _restoreScrollPosition();
    }
  }

  Widget _buildHtmlContent({double? maxImageHeight}) {
    final content = NovelHtmlContent(
      content: _chapterContent,
      serverUrl: ref.read(apiClientProvider).baseUrl,
      maxImageHeight: maxImageHeight,
      onPreparingChanged: _handleHtmlPreparingChanged,
      textStyle: TextStyle(
        color: _settings.textColor,
        fontSize: _settings.fontSize,
        height: _settings.lineHeight,
        fontFamily: _settings.fontFamily,
      ),
    );
    return _settings.pageMode == NovelPageMode.swipe
        ? content
        : SelectionArea(child: content);
  }

  /// 顶部工具栏
  Widget _buildTopOverlay() {
    return Positioned(
      top: 0,
      left: 0,
      right: 0,
      child: Container(
        decoration: const BoxDecoration(
          gradient: LinearGradient(
            begin: Alignment.topCenter,
            end: Alignment.bottomCenter,
            colors: [Colors.black87, Colors.transparent],
          ),
        ),
        child: SafeArea(
          bottom: false,
          child: Row(
            children: [
              IconButton(
                icon: const Icon(Icons.arrow_back, color: Colors.white),
                onPressed: _onWillPop,
              ),
              Expanded(
                child: Text(
                  _title,
                  style: const TextStyle(
                      color: Colors.white,
                      fontSize: 16,
                      fontWeight: FontWeight.w500),
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  textAlign: TextAlign.center,
                ),
              ),
              // 信息按钮
              IconButton(
                icon: const Icon(Icons.info_outline,
                    color: Colors.white, size: 20),
                onPressed: () {}, // TODO: 书籍信息
              ),
            ],
          ),
        ),
      ),
    );
  }

  /// 底部工具栏
  Widget _buildBottomOverlay() {
    return Positioned(
      bottom: 0,
      left: 0,
      right: 0,
      child: Container(
        decoration: const BoxDecoration(
          gradient: LinearGradient(
            begin: Alignment.bottomCenter,
            end: Alignment.topCenter,
            colors: [Colors.black87, Colors.transparent],
          ),
        ),
        child: SafeArea(
          top: false,
          child: Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              // 章节进度条
              Padding(
                padding: const EdgeInsets.symmetric(horizontal: 12),
                child: Row(
                  children: [
                    IconButton(
                      icon: const Icon(Icons.chevron_left,
                          color: Colors.white70, size: 22),
                      onPressed: _currentChapter > 0 ? _prevChapter : null,
                    ),
                    Expanded(
                      child: Slider(
                        key: const ValueKey('novel-chapter-slider'),
                        value:
                            _chapterSliderValue ?? _currentChapter.toDouble(),
                        min: 0,
                        max: (_totalChapters - 1)
                            .toDouble()
                            .clamp(0, double.infinity),
                        divisions:
                            _totalChapters > 1 ? _totalChapters - 1 : null,
                        label:
                            '第${(_chapterSliderValue ?? _currentChapter).round() + 1}章',
                        onChangeStart: _totalChapters > 1
                            ? (v) => setState(() => _chapterSliderValue = v)
                            : null,
                        onChanged: _totalChapters > 1
                            ? (v) => setState(() => _chapterSliderValue = v)
                            : null,
                        onChangeEnd: _totalChapters > 1
                            ? (v) {
                                setState(() => _chapterSliderValue = null);
                                final chapter = v.round();
                                if (chapter != _currentChapter) {
                                  _loadChapter(chapter);
                                }
                              }
                            : null,
                      ),
                    ),
                    IconButton(
                      icon: const Icon(Icons.chevron_right,
                          color: Colors.white70, size: 22),
                      onPressed: _currentChapter < _totalChapters - 1
                          ? _nextChapter
                          : null,
                    ),
                    Text(
                      '${(_chapterSliderValue ?? _currentChapter).round() + 1}/$_totalChapters',
                      style: const TextStyle(
                          color: Colors.white70,
                          fontSize: 11,
                          fontFamily: 'monospace'),
                    ),
                  ],
                ),
              ),
              // 功能按钮 + 主题色卡
              Padding(
                padding: const EdgeInsets.fromLTRB(8, 0, 8, 8),
                child: Row(
                  children: [
                    // 功能按钮
                    Expanded(
                      child: SingleChildScrollView(
                        scrollDirection: Axis.horizontal,
                        child: Row(
                          children: [
                            _ToolButton(
                              icon: Icons.list,
                              label: '目录',
                              onTap: () => setState(() {
                                _tocInitialTab = 0;
                                _showTOC = true;
                                _showOverlay = false;
                              }),
                            ),
                            _ToolButton(
                              icon: Icons.text_fields,
                              label: '排版',
                              onTap: () => setState(() {
                                _showSettings = true;
                                _showOverlay = false;
                              }),
                            ),
                            _ToolButton(
                              icon: Icons.touch_app_outlined,
                              label: '点击',
                              onTap: () => setState(() {
                                _showTapSettings = true;
                                _showOverlay = false;
                              }),
                            ),
                            _ToolButton(
                              icon: Icons.bookmark,
                              label: '书签',
                              onTap: () => setState(() {
                                _tocInitialTab = 1;
                                _showTOC = true;
                                _showOverlay = false;
                              }),
                            ),
                            _ToolButton(
                              icon: Icons.search,
                              label: '搜索',
                              onTap: () => setState(() {
                                _showSearch = true;
                                _showOverlay = false;
                              }),
                            ),
                            if (_listeningSession.available)
                              _ToolButton(
                                icon: Icons.volume_up,
                                label: AppLocalizations.of(context)
                                    .translate('listening'),
                                isActive: _listening.isActive,
                                onTap: () {
                                  setState(() => _showOverlay = false);
                                  _startListening();
                                },
                              ),
                            _ToolButton(
                              icon: Icons.timer,
                              label: _autoScrolling ? '停止' : '自动',
                              isActive: _autoScrolling,
                              onTap: () {
                                _toggleAutoScroll();
                                setState(() => _showOverlay = false);
                              },
                            ),
                          ],
                        ),
                      ),
                    ),
                    // 主题色卡
                    const SizedBox(width: 8),
                    ...[
                      (NovelTheme.night, const Color(0xFF18181B)),
                      (NovelTheme.day, const Color(0xFFFFFBEB)),
                      (NovelTheme.green, const Color(0xFFC7EDCC)),
                      (NovelTheme.gray, const Color(0xFFE0E0E0)),
                      (NovelTheme.white, const Color(0xFFFFFFFF)),
                    ].map((t) {
                      final isActive = _settings.theme == t.$1;
                      return GestureDetector(
                        onTap: () =>
                            _updateSettings(_settings.copyWith(theme: t.$1)),
                        child: Container(
                          width: 22,
                          height: 22,
                          margin: const EdgeInsets.only(left: 4),
                          decoration: BoxDecoration(
                            color: t.$2,
                            shape: BoxShape.circle,
                            border: Border.all(
                              color: isActive
                                  ? Theme.of(context).colorScheme.primary
                                  : Colors.white24,
                              width: isActive ? 2 : 1,
                            ),
                            boxShadow: isActive
                                ? [
                                    BoxShadow(
                                      color: Theme.of(context)
                                          .colorScheme
                                          .primary
                                          .withAlpha(60),
                                      blurRadius: 4,
                                    )
                                  ]
                                : null,
                          ),
                        ),
                      );
                    }),
                  ],
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }
}

/// 底部工具按钮
class _ToolButton extends StatelessWidget {
  final IconData icon;
  final String label;
  final VoidCallback? onTap;
  final bool isActive;

  const _ToolButton({
    required this.icon,
    required this.label,
    this.onTap,
    this.isActive = false,
  });

  @override
  Widget build(BuildContext context) {
    final enabled = onTap != null;
    final activeColor =
        isActive ? Theme.of(context).colorScheme.primary : Colors.white;
    return GestureDetector(
      onTap: onTap,
      child: Padding(
        padding: const EdgeInsets.symmetric(horizontal: 8),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            Icon(icon, color: enabled ? activeColor : Colors.white30, size: 22),
            const SizedBox(height: 3),
            Text(
              label,
              style: TextStyle(
                color: enabled
                    ? (isActive ? activeColor : Colors.white70)
                    : Colors.white30,
                fontSize: 10,
              ),
            ),
          ],
        ),
      ),
    );
  }
}
