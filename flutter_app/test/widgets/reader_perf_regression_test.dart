import 'dart:async';
import 'dart:convert';
import 'dart:io';

import 'package:cookie_jar/cookie_jar.dart';
import 'package:dio/dio.dart';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:flutter_widget_from_html_core/flutter_widget_from_html_core.dart';
import 'package:nowen_reader/data/api/api_client.dart';
import 'package:nowen_reader/data/api/comic_api.dart';
import 'package:nowen_reader/data/services/cache_service.dart';
import 'package:nowen_reader/features/reader/comic_reader_screen.dart';
import 'package:nowen_reader/features/reader/novel_content.dart';
import 'package:nowen_reader/features/reader/novel_html_content.dart';
import 'package:nowen_reader/features/reader/novel_html_pages.dart';
import 'package:nowen_reader/features/reader/novel_reader_screen.dart';
import 'package:nowen_reader/widgets/reader_settings_panel.dart';
import 'package:shared_preferences/shared_preferences.dart';

const _pngBase64 =
    'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+aP9sAAAAASUVORK5CYII=';

class _PerfComicApi extends ComicApi {
  _PerfComicApi({this.totalPages = 8}) : super(Dio());

  final int totalPages;

  @override
  Future<Map<String, dynamic>> getPages(String comicId) async => {
        'totalPages': totalPages,
      };

  @override
  Future<void> warmupPages(
    String comicId,
    String sessionId, {
    required int startPage,
    required int count,
  }) async {}

  @override
  Future<void> endWarmup(String comicId, String sessionId) async {}

  @override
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
  }) async {}
}

class _PerfNovelApi extends ComicApi {
  _PerfNovelApi({required this.html}) : super(Dio());

  final bool html;

  @override
  Future<Map<String, dynamic>> getPages(String comicId) async => {
        'title': '性能测试小说',
        'pages': List.generate(4, (i) => {'title': '第${i + 1}章'}),
      };

  @override
  Future<Map<String, dynamic>> getComic(String id) async => {
        'lastReadPage': 0,
      };

  @override
  Future<Map<String, dynamic>> getChapterContent(String id, int index) async =>
      {
        'title': '第${index + 1}章',
        'mimeType': html ? 'text/html' : 'text/plain',
        'content': html
            ? List.generate(12, (i) => '<p>第${index + 1}章第$i段HTML正文。</p>')
                .join('\n')
            : List.generate(12, (i) => '  第${index + 1}章第$i段纯文本正文。  ')
                .join('\n\n'),
      };

  @override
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
  }) async {}
}

void main() {
  late Directory cookies;

  setUpAll(() async {
    cookies =
        await Directory.systemTemp.createTemp('nowen-reader-perf-cookies-');
    persistCookieJar = PersistCookieJar(storage: FileStorage(cookies.path));
  });

  tearDownAll(() async => cookies.delete(recursive: true));

  setUp(() {
    SharedPreferences.setMockInitialValues({});
  });

  group('ComicReaderScreen double-page PageController lifecycle', () {
    test('computeDoublePageGroups groups pages with and without cover alone',
        () {
      expect(
        computeDoublePageGroups(0, doubleCoverAlone: true),
        isEmpty,
      );
      expect(
        computeDoublePageGroups(6, doubleCoverAlone: true),
        const [
          [0],
          [1, 2],
          [3, 4],
          [5],
        ],
      );
      expect(
        computeDoublePageGroups(6, doubleCoverAlone: false),
        const [
          [0, 1],
          [2, 3],
          [4, 5],
        ],
      );
    });

    testWidgets(
        'reuses PageController across rebuilds, drives slider jumps, and disposes cleanly',
        (tester) async {
      await tester.binding.setSurfaceSize(const Size(900, 500));
      addTearDown(() => tester.binding.setSurfaceSize(null));

      SharedPreferences.setMockInitialValues({
        'reader_mode': ComicReadingMode.doublePage.index,
        'reader_doubleCoverAlone': true,
        'reader_settings_version': ReaderSettings.settingsVersion,
      });

      final pngBytes = base64Decode(_pngBase64);
      for (var page = 0; page < 8; page++) {
        await readerImageLoader.load(
          getImageUrl('', 'double-book', page: page),
          readLocal: () async => pngBytes,
        );
      }
      addTearDown(readerImageLoader.clear);

      final api = _PerfComicApi(totalPages: 8);
      await tester.pumpWidget(ProviderScope(
        overrides: [comicApiProvider.overrideWithValue(api)],
        child: const MaterialApp(
          home: ComicReaderScreen(comicId: 'double-book', initialPage: 0),
        ),
      ));
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 200));

      final pageViewFinder =
          find.byKey(const ValueKey('comic-double-page-view'));
      expect(pageViewFinder, findsOneWidget);

      final initialController =
          tester.widget<PageView>(pageViewFinder).controller!;
      expect(initialController.hasClients, isTrue);

      // Toggle overlay on — controller must be reused.
      await tester.tap(pageViewFinder);
      await tester.pump(const Duration(milliseconds: 400));
      expect(
        tester.widget<PageView>(pageViewFinder).controller,
        same(initialController),
      );
      expect(find.byType(Slider), findsOneWidget);

      // Jump via slider to page 5 -> with doubleCoverAlone=true:
      // groups are [0], [1,2], [3,4], [5,6], [7] => group index 3.
      tester.widget<Slider>(find.byType(Slider)).onChanged!(5);
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 100));
      expect(
        tester.widget<PageView>(pageViewFinder).controller,
        same(initialController),
      );
      expect(initialController.page?.round(), 3);

      // Toggle bookmark to force another rebuild — controller still reused.
      await tester.tap(find.byTooltip('添加书签'));
      await tester.pump();
      expect(
        tester.widget<PageView>(pageViewFinder).controller,
        same(initialController),
      );

      // Dispose screen and verify controller is disposed cleanly.
      await tester.pumpWidget(const SizedBox.shrink());
      await tester.pump();
      expect(initialController.hasClients, isFalse);
      expect(() => initialController.addListener(() {}), throwsFlutterError);
      expect(tester.takeException(), isNull);
    });
  });

  group('CacheService pdf_cache management', () {
    test('tracks pdf_cache size, deletes single comic PDF, and clears all',
        () async {
      final tempDir =
          await Directory.systemTemp.createTemp('nowen-pdf-cache-test-');
      addTearDown(() async {
        if (await tempDir.exists()) {
          await tempDir.delete(recursive: true);
        }
      });

      final pdfDir = Directory('${tempDir.path}/pdf_cache');
      await pdfDir.create(recursive: true);
      final fileA = File('${pdfDir.path}/comic-a.pdf');
      final fileB = File('${pdfDir.path}/comic-b.pdf');
      await fileA.writeAsBytes(List<int>.filled(1024, 1));
      await fileB.writeAsBytes(List<int>.filled(2048, 2));

      final service = CacheService(tempDirectoryProvider: () async => tempDir);
      expect(await service.getPdfCacheBytes(), 3072);
      expect(service.totalCacheBytes, 3072);

      await service.deleteCache('comic-a');
      expect(await fileA.exists(), isFalse);
      expect(await fileB.exists(), isTrue);
      expect(service.totalCacheBytes, 2048);

      await service.clearAllCache();
      expect(await pdfDir.exists(), isFalse);
      expect(service.totalCacheBytes, 0);
    });

    test('gracefully ignores missing temp directory plugin in tests', () async {
      final service = CacheService(
        tempDirectoryProvider: () async =>
            throw MissingPluginException('unmocked'),
      );
      expect(await service.getPdfCacheBytes(), 0);
      await service.clearAllCache();
      expect(service.totalCacheBytes, 0);
    });
  });

  group('NovelReaderScreen paragraph cache, bounded text cache & RepaintBoundary',
      () {
    test('splitNovelTextParagraphs skips HTML and trims TXT paragraphs', () {
      expect(
        splitNovelTextParagraphs('<p>hello</p>\n<p>world</p>', 'text/html'),
        isEmpty,
      );
      expect(
        splitNovelTextParagraphs('  <div>auto-detected</div>', null),
        isEmpty,
      );
      expect(
        splitNovelTextParagraphs('  第一段  \n\n   \n第二段\r\n第三段', 'text/plain'),
        const ['第一段', '第二段', '第三段'],
      );
    });

    test('BoundedChapterTextCache caps entries and evicts oldest key', () {
      final cache = BoundedChapterTextCache(maxEntries: 32);
      for (var i = 0; i < 40; i++) {
        cache.put(i, 'chapter-$i');
      }
      expect(cache.length, 32);
      expect(cache.containsKey(0), isFalse);
      expect(cache.containsKey(7), isFalse);
      expect(cache.containsKey(8), isTrue);
      expect(cache[39], 'chapter-39');

      // Updating an existing key refreshes its position before next eviction.
      cache.put(8, 'chapter-8-updated');
      cache.put(40, 'chapter-40');
      expect(cache.length, 32);
      expect(cache.containsKey(8), isTrue);
      expect(cache[8], 'chapter-8-updated');
      expect(cache.containsKey(9), isFalse);
    });

    for (final html in [false, true]) {
      testWidgets(
          'wraps ${html ? 'HTML' : 'TXT'} swipe content in RepaintBoundary',
          (tester) async {
        SharedPreferences.setMockInitialValues({'novel_pageMode': 1});
        final client = ApiClient()..setBaseUrl('https://reader.example/nowen');
        await tester.pumpWidget(ProviderScope(
          overrides: [
            comicApiProvider.overrideWithValue(_PerfNovelApi(html: html)),
            apiClientProvider.overrideWithValue(client),
          ],
          child: const MaterialApp(
            home: NovelReaderScreen(comicId: 'perf-novel', initialChapter: 0),
          ),
        ));
        await tester.pumpAndSettle();

        final pagesFinder = find.byType(NovelHtmlPages);
        expect(pagesFinder, findsOneWidget);
        expect(
          find.descendant(
            of: pagesFinder,
            matching: find.byType(RepaintBoundary),
          ),
          findsWidgets,
        );

        // Advance past the 30s clock tick to ensure cached paragraphs rebuild cleanly.
        await tester.pump(const Duration(seconds: 31));
        expect(tester.takeException(), isNull);

        await tester.pumpWidget(const SizedBox.shrink());
        await tester.pumpAndSettle();
      });
    }
  });

  group('NovelHtmlContent async preparation for large chapters', () {
    tearDown(() {
      NovelHtmlContent.debugPrepareHtmlAsync = null;
    });

    testWidgets(
        'keeps small chapters synchronous and offloads >16KB chapters with stale cancellation',
        (tester) async {
      var asyncCalls = 0;
      final completers = <Completer<String>>[];
      final preparingEvents = <bool>[];

      NovelHtmlContent.debugPrepareHtmlAsync = (content, serverUrl) {
        asyncCalls++;
        final completer = Completer<String>();
        completers.add(completer);
        return completer.future;
      };

      // Small chapter (<= 16384 chars) renders synchronously without invoking async hook.
      await tester.pumpWidget(MaterialApp(
        home: Scaffold(
          body: NovelHtmlContent(
            content: '<p>短章节立即渲染</p>',
            serverUrl: 'https://reader.example/nowen',
            textStyle: const TextStyle(fontSize: 16),
            onPreparingChanged: preparingEvents.add,
          ),
        ),
      ));
      expect(asyncCalls, 0);
      expect(preparingEvents, [false]);
      expect(find.byType(HtmlWidget), findsOneWidget);
      expect(find.textContaining('短章节立即渲染', findRichText: true), findsOneWidget);

      // Large chapter A (> 16384 chars) uses async preparation.
      final largeA =
          '<p>大章节A标记</p>${'<p>填充正文内容用于超过阈值测试。</p>' * 1000}';
      final largeB =
          '<p>大章节B标记</p>${'<p>第二章填充正文用于验证旧结果取消。</p>' * 1000}';
      expect(largeA.length, greaterThan(NovelHtmlContent.asyncPrepareThreshold));
      expect(largeB.length, greaterThan(NovelHtmlContent.asyncPrepareThreshold));

      await tester.pumpWidget(MaterialApp(
        home: Scaffold(
          body: SingleChildScrollView(
            child: NovelHtmlContent(
              content: largeA,
              serverUrl: 'https://reader.example/nowen',
              textStyle: const TextStyle(fontSize: 16),
              onPreparingChanged: preparingEvents.add,
            ),
          ),
        ),
      ));
      expect(asyncCalls, 1);
      expect(preparingEvents.last, isTrue);
      expect(find.byType(CircularProgressIndicator), findsOneWidget);
      expect(find.byType(HtmlWidget), findsNothing);

      // Update to large chapter B while A is still in-flight.
      await tester.pumpWidget(MaterialApp(
        home: Scaffold(
          body: SingleChildScrollView(
            child: NovelHtmlContent(
              content: largeB,
              serverUrl: 'https://reader.example/nowen',
              textStyle: const TextStyle(fontSize: 16),
              onPreparingChanged: preparingEvents.add,
            ),
          ),
        ),
      ));
      expect(asyncCalls, 2);

      // Complete B first, then complete stale A — B must stay rendered.
      completers[1].complete(
        prepareNovelHtml(largeB, 'https://reader.example/nowen'),
      );
      await tester.pump();
      expect(preparingEvents.last, isFalse);
      expect(find.byType(HtmlWidget), findsOneWidget);
      expect(find.textContaining('大章节B标记', findRichText: true), findsOneWidget);

      completers[0].complete(
        prepareNovelHtml(largeA, 'https://reader.example/nowen'),
      );
      await tester.pump();
      expect(find.textContaining('大章节B标记', findRichText: true), findsOneWidget);
      expect(find.textContaining('大章节A标记', findRichText: true), findsNothing);

      // Dispose while a new async preparation is in-flight — must not throw.
      final largeC =
          '<p>大章节C标记</p>${'<p>销毁前取消验证文本。</p>' * 1400}';
      await tester.pumpWidget(MaterialApp(
        home: Scaffold(
          body: SingleChildScrollView(
            child: NovelHtmlContent(
              content: largeC,
              serverUrl: 'https://reader.example/nowen',
              textStyle: const TextStyle(fontSize: 16),
            ),
          ),
        ),
      ));
      expect(asyncCalls, 3);
      await tester.pumpWidget(const SizedBox.shrink());
      completers[2].complete(
        prepareNovelHtml(largeC, 'https://reader.example/nowen'),
      );
      await tester.pump();
      expect(tester.takeException(), isNull);
    });

    testWidgets('prepares >16KB chapter via real compute() isolate',
        (tester) async {
      final largeHtml =
          '<p>后台隔离区渲染成功</p>${'<p>真实后台线程预处理章节内容段落。</p>' * 1000}';
      expect(
        largeHtml.length,
        greaterThan(NovelHtmlContent.asyncPrepareThreshold),
      );

      await tester.pumpWidget(MaterialApp(
        home: Scaffold(
          body: SingleChildScrollView(
            child: NovelHtmlContent(
              content: largeHtml,
              serverUrl: 'https://reader.example/nowen',
              textStyle: const TextStyle(fontSize: 16),
            ),
          ),
        ),
      ));

      for (var i = 0; i < 100 && find.byType(HtmlWidget).evaluate().isEmpty; i++) {
        await tester.runAsync(
          () => Future<void>.delayed(const Duration(milliseconds: 20)),
        );
        await tester.pump();
      }

      expect(find.byType(HtmlWidget), findsOneWidget);
      expect(
        find.textContaining('后台隔离区渲染成功', findRichText: true),
        findsOneWidget,
      );
      expect(tester.takeException(), isNull);
    });
  });
}
