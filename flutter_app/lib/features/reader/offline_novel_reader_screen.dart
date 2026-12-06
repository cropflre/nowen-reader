import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter/rendering.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../data/api/api_client.dart';
import '../../data/providers/auth_provider.dart';
import '../../data/services/cache_service.dart';
import '../../data/services/offline_library_service.dart';
import '../../l10n/app_localizations.dart';
import '../../utils/tts_service.dart';
import '../audiobook/audiobook_listening_session.dart';
import '../audiobook/engine/audiobook_engine.dart';
import 'novel_listening.dart';
import 'novel_panels.dart';
import 'novel_settings.dart';

class OfflineNovelReaderScreen extends ConsumerStatefulWidget {
  final String comicId;
  final int? initialChapter;

  const OfflineNovelReaderScreen({
    super.key,
    required this.comicId,
    this.initialChapter,
  });

  @override
  ConsumerState<OfflineNovelReaderScreen> createState() =>
      _OfflineNovelReaderScreenState();
}

class _OfflineNovelReaderScreenState
    extends ConsumerState<OfflineNovelReaderScreen> {
  final ScrollController _scrollController = ScrollController();

  // 听书：离线音频包 > 在线（同一服务器且联网时）> 端侧神经语音 > 系统 TTS。
  final TtsService _tts = TtsService();
  AudioBookListeningSession? _listeningSession;
  bool _showTtsPanel = false;
  final GlobalKey _contentKey = GlobalKey();
  ({int start, int end})? _highlight;
  int _highlightSegment = -1;
  String _selectedText = '';
  DateTime _lastUserScroll = DateTime.fromMillisecondsSinceEpoch(0);
  final Set<String> _announcedFallbacks = {};

  CacheEntry? _entry;
  OfflineBookManifest? _manifest;
  final Map<int, String> _chapterTitles = {};

  bool _loading = true;
  bool _chapterLoading = false;
  String? _error;
  int _currentChapter = 0;
  int _totalChapters = 0;
  String _chapterTitle = '';
  String _chapterContent = '';

  String get _serverUrl => _manifest?.serverUrl ?? '';

  @override
  void initState() {
    super.initState();
    _initialize();
  }

  @override
  void dispose() {
    _listeningSession?.controller.removeListener(_onListeningChanged);
    _listeningSession?.dispose();
    if (_entry != null) {
      unawaited(
        offlineLibraryService.saveProgress(
          widget.comicId,
          _serverUrl,
          _currentChapter,
        ),
      );
    }
    _scrollController.dispose();
    super.dispose();
  }

  Future<void> _initialize() async {
    await cacheService.init();
    final entry = cacheService.getEntry(widget.comicId);
    final manifest =
        await offlineLibraryService.getManifest(widget.comicId);

    if (!mounted) return;
    if (entry == null || !entry.isNovel || entry.cachedPages <= 0) {
      setState(() {
        _loading = false;
        _error = '本机没有可阅读的小说缓存';
      });
      return;
    }

    final total = manifest?.totalChapters ?? entry.totalPages;
    if (total <= 0) {
      setState(() {
        _loading = false;
        _error = '离线缓存缺少章节信息，请联网后重新缓存';
      });
      return;
    }

    _entry = entry;
    _manifest = manifest;
    _totalChapters = total;
    _createListeningSession(manifest, entry);
    _chapterTitles.addAll(manifest?.chapterTitles ?? const {});

    final requestedChapter = widget.initialChapter ??
        await offlineLibraryService.loadProgress(
          widget.comicId,
          manifest?.serverUrl ?? '',
        );
    final startChapter = requestedChapter.clamp(0, total - 1).toInt();

    final available = _findAvailableChapter(startChapter);
    if (available == null) {
      setState(() {
        _loading = false;
        _error = '缓存记录存在，但没有找到可读取的章节文件';
      });
      return;
    }

    setState(() {
      _loading = false;
      _currentChapter = available;
    });

    await _loadChapter(available);
    unawaited(_loadCachedChapterTitles());
  }

  int? _findAvailableChapter(int preferred) {
    if (cacheService.isChapterCached(widget.comicId, preferred)) {
      return preferred;
    }

    for (var distance = 1; distance < _totalChapters; distance++) {
      final next = preferred + distance;
      if (next < _totalChapters &&
          cacheService.isChapterCached(widget.comicId, next)) {
        return next;
      }

      final previous = preferred - distance;
      if (previous >= 0 &&
          cacheService.isChapterCached(widget.comicId, previous)) {
        return previous;
      }
    }
    return null;
  }

  Future<void> _loadCachedChapterTitles() async {
    final discovered = <int, String>{};
    for (var i = 0; i < _totalChapters; i++) {
      if (_chapterTitles.containsKey(i) ||
          !cacheService.isChapterCached(widget.comicId, i)) {
        continue;
      }
      final data = await cacheService.readCachedChapter(widget.comicId, i);
      final title = data?['title']?.toString().trim() ?? '';
      if (title.isNotEmpty) discovered[i] = title;
    }

    if (!mounted || discovered.isEmpty) return;
    setState(() => _chapterTitles.addAll(discovered));

    for (final item in discovered.entries) {
      await offlineLibraryService.updateChapterTitle(
        widget.comicId,
        item.key,
        item.value,
      );
    }
  }

  Future<void> _loadChapter(int index, {bool fromListening = false}) async {
    if (index < 0 || index >= _totalChapters) return;
    if (!fromListening) _listeningSession?.controller.stop();
    _highlight = null;
    _highlightSegment = -1;

    setState(() {
      _chapterLoading = true;
      _error = null;
      _currentChapter = index;
    });

    final data =
        await cacheService.readCachedChapter(widget.comicId, index);
    if (!mounted) return;

    if (data == null) {
      setState(() {
        _chapterLoading = false;
        _chapterContent = '';
        _chapterTitle = _displayChapterTitle(index);
        _error = '该章节未下载，请联网后补充缓存';
      });
      return;
    }

    final title = data['title']?.toString().trim();
    final content = data['content']?.toString() ?? '';

    setState(() {
      _chapterTitle =
          title != null && title.isNotEmpty ? title : _displayChapterTitle(index);
      _chapterContent = _stripHtml(content);
      _chapterLoading = false;
      if (title != null && title.isNotEmpty) {
        _chapterTitles[index] = title;
      }
    });

    if (title != null && title.isNotEmpty) {
      unawaited(
        offlineLibraryService.updateChapterTitle(
          widget.comicId,
          index,
          title,
        ),
      );
    }
    unawaited(
      offlineLibraryService.saveProgress(
        widget.comicId,
        _serverUrl,
        index,
      ),
    );

    if (_scrollController.hasClients) {
      _scrollController.jumpTo(0);
    }
  }

  // ============================================================
  // 听书
  // ============================================================

  void _createListeningSession(OfflineBookManifest? manifest, CacheEntry entry) {
    final server = (manifest?.serverUrl ?? '').replaceFirst(RegExp(r'/+$'), '');
    final apiClient = ref.read(apiClientProvider);
    String normalize(String url) => url.trim().replaceFirst(RegExp(r'/+$'), '');
    // 只在当前登录的是同一台服务器时才尝试在线语音，否则直接走本机引擎。
    final sameServer = server.isNotEmpty &&
        (normalize(apiClient.baseUrl) == server ||
            normalize(apiClient.libraryServerUrl) == server);
    final session = AudioBookListeningSession(
      tts: _tts,
      comicId: widget.comicId,
      serverUrl: server,
      userId: ref.read(authProvider).user?.id ?? '',
      bookTitle: manifest?.title.isNotEmpty == true ? manifest!.title : entry.title,
      dio: sameServer ? apiClient.dio : null,
      apiServerUrl: sameServer ? apiClient.baseUrl : '',
      onChapterFinished: () => unawaited(_continueListening()),
      onError: _onListeningError,
      onEngineFallback: _onListeningFallback,
    );
    if (!session.available) {
      session.dispose();
      return;
    }
    session.engineLabeler = _engineLabel;
    _listeningSession = session;
    session.controller.addListener(_onListeningChanged);
    unawaited(session.loadPreferences());
  }

  NovelListeningController? get _listening => _listeningSession?.controller;

  String _engineLabel(AudioBookEngineKind kind) =>
      AppLocalizations.of(context).translate(switch (kind) {
        AudioBookEngineKind.offlinePack => 'listening_engine_offline_pack',
        AudioBookEngineKind.serverNeural => 'listening_engine_server',
        AudioBookEngineKind.onDeviceNeural => 'listening_engine_on_device',
        AudioBookEngineKind.system => 'listening_engine_system',
      });

  List<String> get _paragraphs => _chapterContent
      .split('\n')
      .map((line) => line.trim())
      .where((line) => line.isNotEmpty)
      .toList(growable: false);

  void _onListeningChanged() {
    if (!mounted) return;
    final listening = _listening;
    if (listening != null &&
        listening.isActive &&
        listening.chapter?.chapterIndex == _currentChapter &&
        listening.segment != _highlightSegment &&
        listening.currentText.isNotEmpty) {
      _highlightSegment = listening.segment;
      _highlight = _locateInContent(listening.currentText, _highlight?.end ?? 0);
      if (listening.isPlaying &&
          DateTime.now().difference(_lastUserScroll) >
              const Duration(seconds: 5)) {
        WidgetsBinding.instance.addPostFrameCallback((_) => _followHighlight());
      }
    } else if (listening == null || !listening.isActive) {
      _highlight = null;
      _highlightSegment = -1;
    }
    setState(() {});
  }

  /// 在正文中定位当前句（优先从上一句之后找）。
  ({int start, int end})? _locateInContent(String sentence, int from) {
    final text = sentence.trim();
    if (text.isEmpty) return null;
    for (final probe in [text, if (text.length > 12) text.substring(0, 12)]) {
      var start = _chapterContent.indexOf(probe, from);
      if (start < 0) start = _chapterContent.indexOf(probe);
      if (start >= 0) {
        final end = (start + text.length).clamp(start, _chapterContent.length);
        return (start: start, end: end);
      }
    }
    return null;
  }

  void _followHighlight() {
    final range = _highlight;
    final context = _contentKey.currentContext;
    if (!mounted || range == null || context == null || !_scrollController.hasClients) {
      return;
    }
    final paragraph = context.findRenderObject();
    if (paragraph is! RenderParagraph || !paragraph.attached) return;
    final caret = paragraph.getOffsetForCaret(
        TextPosition(offset: range.start), Rect.zero);
    final top = paragraph.localToGlobal(caret).dy;
    final height = MediaQuery.sizeOf(context).height;
    if (top >= 120 && top <= height - 320) return;
    final position = _scrollController.position;
    final target = (position.pixels + top - height * 0.25)
        .clamp(0.0, position.maxScrollExtent);
    unawaited(_scrollController.animateTo(target,
        duration: const Duration(milliseconds: 400), curve: Curves.easeInOut));
  }

  Future<void> _startListening({int? paragraph}) async {
    final session = _listeningSession;
    if (session == null || _chapterLoading) return;
    if (session.controller.isActive && paragraph == null) {
      setState(() => _showTtsPanel = true);
      return;
    }
    if (!await _playChapter(restore: true, paragraph: paragraph)) {
      _showMessage(AppLocalizations.of(context).translate('listening_empty_chapter'));
      return;
    }
    if (mounted) setState(() => _showTtsPanel = true);
  }

  Future<bool> _playChapter({bool restore = false, int? paragraph}) async {
    final session = _listeningSession;
    if (session == null) return false;
    final chapter = _currentChapter;
    final speakable = hasSpeakableText(_chapterContent);
    if (!speakable && !await session.hasOfflineAudio(chapter)) return false;
    if (!mounted || chapter != _currentChapter) return false;
    _highlight = null;
    _highlightSegment = -1;
    unawaited(session.start(
      chapterIndex: chapter,
      chapterTitle: _chapterTitle,
      text: speakable ? _chapterContent : '',
      restore: restore,
      paragraph: paragraph,
      paragraphs: _paragraphs,
    ));
    return true;
  }

  Future<void> _continueListening() async {
    final listening = _listening;
    for (var next = _currentChapter + 1; next < _totalChapters; next++) {
      if (!cacheService.isChapterCached(widget.comicId, next) &&
          !await (_listeningSession?.hasOfflineAudio(next) ?? Future.value(false))) {
        continue;
      }
      await _loadChapter(next, fromListening: true);
      if (!mounted || listening == null || !listening.isWaitingForChapter) return;
      if (await _playChapter()) return;
    }
    unawaited(_listeningSession?.clearResume());
    listening?.stop();
  }

  void _listenFromSelection() {
    final selected = _selectedText.trim();
    if (selected.isEmpty) return;
    final probe = selected.length > 24 ? selected.substring(0, 24) : selected;
    final index = _chapterContent.indexOf(probe);
    if (index < 0) return;
    final before = _chapterContent.substring(0, index);
    final paragraph = before
        .split('\n')
        .where((line) => line.trim().isNotEmpty)
        .length;
    // 选区落在某段中间时，该段之前的非空行数即该段序号。
    final lineStart = before.lastIndexOf('\n') + 1;
    final startsParagraph = before.substring(lineStart).trim().isEmpty;
    unawaited(_startListening(
        paragraph: startsParagraph ? paragraph : (paragraph - 1).clamp(0, paragraph)));
  }

  void _onListeningError(Object error) {
    if (!mounted) return;
    final code = error is AudioBookEngineException ? error.code : '';
    _showMessage(AppLocalizations.of(context).translate(switch (code) {
      'engine_unavailable' => 'listening_engine_unavailable',
      'voice_unavailable' => 'listening_voice_unavailable',
      _ => 'listening_failed',
    }));
  }

  void _onListeningFallback(
      AudioBookEngineKind from, AudioBookEngineKind to, Object error) {
    if (!mounted || !_announcedFallbacks.add('${from.name}>${to.name}')) return;
    _showMessage(AppLocalizations.of(context)
        .translate('listening_switched_engine')
        .replaceAll('{engine}', _engineLabel(to)));
  }

  String _displayChapterTitle(int index) {
    return _chapterTitles[index] ?? '第 ${index + 1} 章';
  }

  String _stripHtml(String html) {
    var text = html.replaceAll(
      RegExp(
        r'<style[^>]*>[\s\S]*?</style>',
        caseSensitive: false,
      ),
      '',
    );
    text = text.replaceAll(
      RegExp(
        r'<script[^>]*>[\s\S]*?</script>',
        caseSensitive: false,
      ),
      '',
    );
    text = text.replaceAll(
      RegExp(r'<br\s*/?>', caseSensitive: false),
      '\n',
    );
    text = text.replaceAll(
      RegExp(r'</p>', caseSensitive: false),
      '\n\n',
    );
    text = text.replaceAll(
      RegExp(r'</div>', caseSensitive: false),
      '\n',
    );
    text = text.replaceAll(RegExp(r'<[^>]*>'), '');
    text = text
        .replaceAll('&nbsp;', ' ')
        .replaceAll('&lt;', '<')
        .replaceAll('&gt;', '>')
        .replaceAll('&amp;', '&')
        .replaceAll('&quot;', '"')
        .replaceAll('&#39;', "'");
    text = text.replaceAll(RegExp(r'\n{3,}'), '\n\n');
    return text.trim();
  }

  Future<void> _previousChapter() async {
    for (var i = _currentChapter - 1; i >= 0; i--) {
      if (cacheService.isChapterCached(widget.comicId, i)) {
        await _loadChapter(i);
        return;
      }
    }
    _showMessage('前面没有已缓存章节');
  }

  Future<void> _nextChapter() async {
    for (var i = _currentChapter + 1; i < _totalChapters; i++) {
      if (cacheService.isChapterCached(widget.comicId, i)) {
        await _loadChapter(i);
        return;
      }
    }
    _showMessage('后面没有已缓存章节');
  }

  void _showMessage(String message) {
    ScaffoldMessenger.of(context).showSnackBar(
      SnackBar(content: Text(message)),
    );
  }

  /// 正文：未听书时与原来完全相同（单个 Text）；听书时同一段文字中高亮当前句。
  Widget _buildChapterText(BuildContext context) {
    final style = Theme.of(context).textTheme.bodyLarge?.copyWith(
          height: 1.9,
          letterSpacing: 0.3,
        );
    final range = _highlight;
    final listening = _listening;
    if (range == null ||
        listening == null ||
        !listening.isActive ||
        listening.chapter?.chapterIndex != _currentChapter ||
        range.end > _chapterContent.length) {
      return Text(_chapterContent, key: _contentKey, style: style);
    }
    final color = Theme.of(context).colorScheme.primary.withAlpha(
        Theme.of(context).brightness == Brightness.dark ? 70 : 40);
    return Text.rich(
      TextSpan(style: style, children: [
        TextSpan(text: _chapterContent.substring(0, range.start)),
        TextSpan(
          text: _chapterContent.substring(range.start, range.end),
          style: TextStyle(backgroundColor: color),
        ),
        TextSpan(text: _chapterContent.substring(range.end)),
      ]),
      key: _contentKey,
    );
  }

  @override
  Widget build(BuildContext context) {
    if (_loading) {
      return const Scaffold(
        body: Center(child: CircularProgressIndicator()),
      );
    }

    if (_entry == null || (_error != null && _chapterContent.isEmpty)) {
      return Scaffold(
        appBar: AppBar(title: const Text('离线小说阅读')),
        body: Center(
          child: Padding(
            padding: const EdgeInsets.all(24),
            child: Column(
              mainAxisSize: MainAxisSize.min,
              children: [
                const Icon(Icons.cloud_off_rounded, size: 56),
                const SizedBox(height: 16),
                Text(
                  _error ?? '无法打开离线缓存',
                  textAlign: TextAlign.center,
                ),
                const SizedBox(height: 20),
                FilledButton(
                  onPressed: () => Navigator.of(context).pop(),
                  child: const Text('返回离线书架'),
                ),
              ],
            ),
          ),
        ),
      );
    }

    return Scaffold(
      appBar: AppBar(
        title: Text(
          _manifest?.title.isNotEmpty == true
              ? _manifest!.title
              : _entry!.title,
          maxLines: 1,
          overflow: TextOverflow.ellipsis,
        ),
        actions: [
          if (_listeningSession != null)
            IconButton(
              tooltip: AppLocalizations.of(context).translate('listening'),
              onPressed: _chapterLoading ? null : () => unawaited(_startListening()),
              icon: Icon(_listening?.isActive ?? false
                  ? Icons.volume_up_rounded
                  : Icons.headphones_rounded),
            ),
          const Padding(
            padding: EdgeInsets.only(right: 12),
            child: Chip(
              avatar: Icon(Icons.cloud_off_rounded, size: 16),
              label: Text('离线'),
              visualDensity: VisualDensity.compact,
            ),
          ),
        ],
      ),
      drawer: Drawer(
        child: SafeArea(
          child: Column(
            children: [
              ListTile(
                leading: const Icon(Icons.menu_book_rounded),
                title: Text(
                  _manifest?.title.isNotEmpty == true
                      ? _manifest!.title
                      : _entry!.title,
                  maxLines: 2,
                  overflow: TextOverflow.ellipsis,
                ),
                subtitle: Text(
                  '已缓存 ${_entry!.cachedPages}/$_totalChapters 章',
                ),
              ),
              const Divider(height: 1),
              Expanded(
                child: ListView.builder(
                  itemCount: _totalChapters,
                  itemBuilder: (context, index) {
                    final cached =
                        cacheService.isChapterCached(widget.comicId, index);
                    return ListTile(
                      selected: index == _currentChapter,
                      enabled: cached,
                      leading: Icon(
                        cached
                            ? Icons.download_done_rounded
                            : Icons.cloud_download_outlined,
                        size: 20,
                      ),
                      title: Text(
                        _displayChapterTitle(index),
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                      ),
                      subtitle: cached ? null : const Text('未下载'),
                      onTap: cached
                          ? () {
                              Navigator.of(context).pop();
                              _loadChapter(index);
                            }
                          : null,
                    );
                  },
                ),
              ),
            ],
          ),
        ),
      ),
      body: Column(
        children: [
          if (_error != null)
            MaterialBanner(
              content: Text(_error!),
              leading: const Icon(Icons.info_outline_rounded),
              actions: [
                TextButton(
                  onPressed: () => setState(() => _error = null),
                  child: const Text('知道了'),
                ),
              ],
            ),
          Expanded(
            child: Stack(
              children: [
                Positioned.fill(
                  child: _chapterLoading
                      ? const Center(child: CircularProgressIndicator())
                      : NotificationListener<ScrollStartNotification>(
                          onNotification: (notification) {
                            if (notification.dragDetails != null) {
                              _lastUserScroll = DateTime.now();
                            }
                            return false;
                          },
                          child: SelectionArea(
                            onSelectionChanged: (content) =>
                                _selectedText = content?.plainText ?? '',
                            contextMenuBuilder: (context, selectableRegionState) {
                              return AdaptiveTextSelectionToolbar.buttonItems(
                                anchors: selectableRegionState.contextMenuAnchors,
                                buttonItems: [
                                  ...selectableRegionState.contextMenuButtonItems,
                                  if (_listeningSession != null)
                                    ContextMenuButtonItem(
                                      label: AppLocalizations.of(context)
                                          .translate('listening_from_here'),
                                      onPressed: () {
                                        selectableRegionState.hideToolbar();
                                        _listenFromSelection();
                                      },
                                    ),
                                ],
                              );
                            },
                            child: ListView(
                              controller: _scrollController,
                              padding: const EdgeInsets.fromLTRB(24, 24, 24, 48),
                              children: [
                                Text(
                                  _chapterTitle,
                                  style: Theme.of(context)
                                      .textTheme
                                      .headlineSmall
                                      ?.copyWith(fontWeight: FontWeight.w700),
                                ),
                                const SizedBox(height: 24),
                                _buildChapterText(context),
                                if (_listening?.isActive ?? false)
                                  const SizedBox(height: 240),
                              ],
                            ),
                          ),
                        ),
                ),
                if (_showTtsPanel && (_listening?.isActive ?? false))
                  Positioned(
                    left: 0,
                    right: 0,
                    bottom: 8,
                    child: Center(
                      child: TTSControlPanel(
                        settings: NovelSettings(
                          theme: Theme.of(context).brightness == Brightness.dark
                              ? NovelTheme.night
                              : NovelTheme.white,
                        ),
                        chapterTitle: _listening!.chapter?.title ?? _chapterTitle,
                        listening: _listening!,
                        rates: audioBookPlaybackRates,
                        onRateChanged: (rate) => _listeningSession?.setRate(rate),
                        engineLabel: _listening!.engineKind == null
                            ? ''
                            : _engineLabel(_listening!.engineKind!),
                        onClose: () => setState(() => _showTtsPanel = false),
                      ),
                    ),
                  ),
                if (!_showTtsPanel && (_listening?.isActive ?? false))
                  Positioned(
                    right: 12,
                    bottom: 12,
                    child: FloatingActionButton.small(
                      tooltip: AppLocalizations.of(context).translate(
                          _listening!.isPaused
                              ? 'listening_paused'
                              : 'listening_playing'),
                      onPressed: () => setState(() => _showTtsPanel = true),
                      child: Icon(_listening!.isPaused
                          ? Icons.pause_rounded
                          : Icons.graphic_eq_rounded),
                    ),
                  ),
              ],
            ),
          ),
        ],
      ),
      bottomNavigationBar: SafeArea(
        top: false,
        child: Container(
          padding: const EdgeInsets.fromLTRB(12, 8, 12, 8),
          decoration: BoxDecoration(
            color: Theme.of(context).colorScheme.surface,
            border: Border(
              top: BorderSide(
                color: Theme.of(context).dividerColor.withOpacity(0.4),
              ),
            ),
          ),
          child: Row(
            children: [
              Expanded(
                child: OutlinedButton.icon(
                  onPressed:
                      _chapterLoading ? null : _previousChapter,
                  icon: const Icon(Icons.chevron_left_rounded),
                  label: const Text('上一章'),
                ),
              ),
              Padding(
                padding: const EdgeInsets.symmetric(horizontal: 12),
                child: Text(
                  '${_currentChapter + 1}/$_totalChapters',
                  style: Theme.of(context).textTheme.labelLarge,
                ),
              ),
              Expanded(
                child: FilledButton.icon(
                  onPressed: _chapterLoading ? null : _nextChapter,
                  icon: const Icon(Icons.chevron_right_rounded),
                  label: const Text('下一章'),
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }
}
