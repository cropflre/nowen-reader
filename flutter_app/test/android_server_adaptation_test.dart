import 'dart:convert';
import 'dart:typed_data';

import 'package:dio/dio.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nowen_reader/data/api/comic_api.dart';
import 'package:nowen_reader/data/providers/comic_provider.dart';
import 'package:nowen_reader/data/services/reader_image_loader.dart';

class _FnAdapter implements HttpClientAdapter {
  final Future<ResponseBody> Function(RequestOptions options) handler;
  _FnAdapter(this.handler);

  @override
  Future<ResponseBody> fetch(
    RequestOptions options,
    Stream<Uint8List>? requestStream,
    Future<void>? cancelFuture,
  ) =>
      handler(options);

  @override
  void close({bool force = false}) {}
}

ResponseBody _jsonResponse(Object body, {int statusCode = 200}) {
  return ResponseBody.fromString(
    jsonEncode(body),
    statusCode,
    headers: {
      Headers.contentTypeHeader: ['application/json'],
    },
  );
}

class _CursorListApi extends ComicApi {
  _CursorListApi(this.handler) : super(Dio());

  final Future<Map<String, dynamic>> Function({
    required int page,
    required int limit,
    String? cursor,
  }) handler;

  final calls = <({int page, int limit, String? cursor})>[];

  @override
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
  }) {
    calls.add((page: page, limit: limit, cursor: cursor));
    return handler(page: page, limit: limit, cursor: cursor);
  }
}

Map<String, dynamic> _comicJson(String id) => {
      'id': id,
      'filename': '$id.cbz',
      'title': 'Title $id',
      'pageCount': 12,
    };

void main() {
  group('ComicListNotifier cursor pagination', () {
    test(
        'passes nextCursor, deduplicates overlapping IDs, and stops when Go omitempty omits hasMore/nextCursor',
        () async {
      final api = _CursorListApi(({
        required int page,
        required int limit,
        String? cursor,
      }) async {
        if (cursor == null) {
          return {
            'comics': [_comicJson('c1'), _comicJson('c2')],
            'total': 3,
            'nextCursor': 'cur-page-2',
            'hasMore': true,
          };
        }
        // Final cursor page: Go omitempty omits both nextCursor and hasMore.
        return {
          'comics': [_comicJson('c2'), _comicJson('c3')],
          'total': 3,
        };
      });

      final container = ProviderContainer(
        overrides: [
          comicApiProvider.overrideWithValue(api),
          comicListScopeProvider.overrideWithValue('server:u1:user'),
        ],
      );
      addTearDown(container.dispose);

      final notifier = container.read(comicListProvider.notifier);
      await notifier.loadComics();
      var state = container.read(comicListProvider);
      expect(state.comics.map((c) => c.id), ['c1', 'c2']);
      expect(state.nextCursor, 'cur-page-2');
      expect(state.hasMore, isTrue);

      await notifier.loadMore();
      state = container.read(comicListProvider);
      expect(api.calls.last.cursor, 'cur-page-2');
      expect(state.comics.map((c) => c.id), ['c1', 'c2', 'c3']);
      expect(state.nextCursor, isNull);
      expect(state.hasMore, isFalse);
    });

    test('falls back to page pagination when server rejects cursor with 400',
        () async {
      final api = _CursorListApi(({
        required int page,
        required int limit,
        String? cursor,
      }) async {
        if (cursor == 'expired-cursor') {
          final opts = RequestOptions(path: '/comics');
          throw DioException(
            requestOptions: opts,
            response: Response(requestOptions: opts, statusCode: 400),
          );
        }
        if (page == 1) {
          return {
            'comics': [_comicJson('a1')],
            'total': 2,
            'nextCursor': 'expired-cursor',
            'hasMore': true,
          };
        }
        return {
          'comics': [_comicJson('a2')],
          'total': 2,
        };
      });

      final container = ProviderContainer(
        overrides: [
          comicApiProvider.overrideWithValue(api),
          comicListScopeProvider.overrideWithValue('server:u1:user'),
        ],
      );
      addTearDown(container.dispose);

      final notifier = container.read(comicListProvider.notifier);
      await notifier.loadComics();
      await notifier.loadMore();

      expect(api.calls.length, 3);
      expect(api.calls[1].cursor, 'expired-cursor');
      expect(api.calls[2].cursor, isNull);
      expect(api.calls[2].page, 2);
      final state = container.read(comicListProvider);
      expect(state.comics.map((c) => c.id), ['a1', 'a2']);
      expect(state.hasMore, isFalse);
    });
  });

  group('ReaderImageLoader thumbnail ETag 304 revalidation', () {
    test('skips within fresh window, handles 304 no-redraw, and updates on 200',
        () async {
      var now = DateTime(2026, 12, 14, 12, 0, 0);
      var callCount = 0;
      String? lastIfNoneMatch;
      var nextStatus = 200;
      var nextEtag = '"v1"';
      var nextBytes = [1, 2, 3];

      final dio = Dio()
        ..httpClientAdapter = _FnAdapter((options) async {
          callCount++;
          lastIfNoneMatch = options.headers['If-None-Match']?.toString();
          if (nextStatus == 304) {
            return ResponseBody.fromBytes(
              const [],
              304,
              headers: {
                'etag': [nextEtag],
              },
            );
          }
          return ResponseBody.fromBytes(
            nextBytes,
            200,
            headers: {
              'etag': [nextEtag],
            },
          );
        });

      final loader = ReaderImageLoader(
        dio: dio,
        thumbnailFreshWindow: const Duration(seconds: 300),
        now: () => now,
      );
      addTearDown(dio.close);

      const url = 'https://example.test/api/comics/c1/thumbnail';
      final initial = await loader.load(url);
      expect(initial, [1, 2, 3]);
      expect(callCount, 1);

      // Inside 300s fresh window -> no network request.
      now = now.add(const Duration(seconds: 120));
      expect(await loader.revalidateThumbnailIfStale(url), isNull);
      expect(callCount, 1);

      // Expired window -> sends If-None-Match, receives 304 -> returns null (no redraw).
      now = now.add(const Duration(seconds: 240));
      nextStatus = 304;
      expect(await loader.revalidateThumbnailIfStale(url), isNull);
      expect(callCount, 2);
      expect(lastIfNoneMatch, '"v1"');

      // Fresh window extended by 304 -> still skips immediately after.
      now = now.add(const Duration(seconds: 60));
      expect(await loader.revalidateThumbnailIfStale(url), isNull);
      expect(callCount, 2);

      // Expired again -> server returns 200 with updated bytes & ETag.
      now = now.add(const Duration(seconds: 300));
      nextStatus = 200;
      nextEtag = '"v2"';
      nextBytes = [9, 8, 7, 6];
      final updated = await loader.revalidateThumbnailIfStale(url);
      expect(updated, [9, 8, 7, 6]);
      expect(await loader.load(url), [9, 8, 7, 6]);

      // invalidateUrl forces full re-fetch.
      loader.invalidateUrl(url);
      nextBytes = [4, 5];
      expect(await loader.load(url), [4, 5]);
      expect(callCount, 4);
    });
  });

  group('ComicApi new endpoints & models', () {
    test('refreshComicFile parses POST /comics/:id/refresh-file', () async {
      RequestOptions? captured;
      final dio = Dio(BaseOptions(baseUrl: 'https://example.test/api'))
        ..httpClientAdapter = _FnAdapter((options) async {
          captured = options;
          return _jsonResponse({
            'success': true,
            'comicId': 'book-9',
            'pageCount': 10,
            'prevPageCount': 9,
            'fileSize': 2048,
            'prevFileSize': 1900,
            'changed': true,
          });
        });
      addTearDown(dio.close);

      final res = await ComicApi(dio).refreshComicFile('book-9');
      expect(captured?.method, 'POST');
      expect(captured?.path, '/comics/book-9/refresh-file');
      expect(res.changed, isTrue);
      expect(res.prevPageCount, 9);
      expect(res.pageCount, 10);
    });

    test('translateComicPage parses bubbles, rawText, summary, cached',
        () async {
      RequestOptions? captured;
      final dio = Dio(BaseOptions(baseUrl: 'https://example.test/api'))
        ..httpClientAdapter = _FnAdapter((options) async {
          captured = options;
          return _jsonResponse({
            'success': true,
            'cached': true,
            'translation': {
              'summary': '主角进入城堡。',
              'rawText': '行こう！',
              'bubbles': [
                {
                  'original': '行こう！',
                  'translated': '走吧！',
                  'position': 'top-right',
                  'type': 'dialog',
                  'speaker': '勇者',
                },
              ],
            },
          });
        });
      addTearDown(dio.close);

      final result = await ComicApi(dio).translateComicPage(
        'comic-3',
        pageIndex: 4,
        sourceLang: 'ja',
        targetLang: 'zh',
      );
      expect(captured?.method, 'POST');
      expect(captured?.path, '/comics/comic-3/ai-translate-page');
      expect(captured?.data, {
        'pageIndex': 4,
        'sourceLang': 'ja',
        'targetLang': 'zh',
      });
      expect(result, isNotNull);
      expect(result!.cached, isTrue);
      expect(result.summary, '主角进入城堡。');
      expect(result.bubbles.single.translated, '走吧！');
      expect(result.bubbles.single.speaker, '勇者');
    });

    test('reading goals CRUD & recommendReadingGoal endpoints', () async {
      final calls = <String>[];
      final dio = Dio(BaseOptions(baseUrl: 'https://example.test/api'))
        ..httpClientAdapter = _FnAdapter((options) async {
          calls.add('${options.method} ${options.path}');
          if (options.method == 'GET' && options.path == '/goals') {
            return _jsonResponse([
              {
                'goal': {
                  'id': 1,
                  'goalType': 'daily',
                  'targetMins': 30,
                  'targetBooks': 1,
                },
                'currentMins': 20,
                'currentBooks': 1,
                'progressPct': 67,
                'bookProgressPct': 100,
                'achieved': false,
              },
            ]);
          }
          if (options.method == 'POST' && options.path == '/goals') {
            return _jsonResponse({
              'id': 2,
              'goalType': 'weekly',
              'targetMins': 210,
              'targetBooks': 3,
            });
          }
          if (options.method == 'DELETE' && options.path == '/goals/daily') {
            return _jsonResponse({'success': true});
          }
          if (options.method == 'POST' &&
              options.path == '/ai/recommend-goal') {
            return _jsonResponse({
              'success': true,
              'recommendation': {
                'dailyMins': 35,
                'dailyBooks': 1,
                'weeklyMins': 240,
                'weeklyBooks': 4,
                'reasoning': '保持每天半小时以上阅读习惯。',
                'encouragement': '继续加油！',
              },
            });
          }
          return _jsonResponse({}, statusCode: 404);
        });
      addTearDown(dio.close);

      final api = ComicApi(dio);
      final progress = await api.getGoalProgress();
      expect(progress.single.goal.goalType, 'daily');
      expect(progress.single.progressPct, 67);

      final saved = await api.setReadingGoal(
        goalType: 'weekly',
        targetMins: 210,
        targetBooks: 3,
      );
      expect(saved.targetMins, 210);

      await api.deleteReadingGoal('daily');

      final rec = await api.recommendReadingGoal(targetLang: 'zh');
      expect(rec?.dailyMins, 35);
      expect(rec?.weeklyBooks, 4);
      expect(rec?.encouragement, '继续加油！');
      expect(calls, [
        'GET /goals',
        'POST /goals',
        'DELETE /goals/daily',
        'POST /ai/recommend-goal',
      ]);
    });

    test('listRecommendations & getSimilarComics send query params and parse',
        () async {
      final seen = <RequestOptions>[];
      final dio = Dio(BaseOptions(baseUrl: 'https://example.test/api'))
        ..httpClientAdapter = _FnAdapter((options) async {
          seen.add(options);
          if (options.path == '/recommendations') {
            return _jsonResponse({
              'recommendations': [
                {
                  'id': 'r1',
                  'title': '推荐作品',
                  'score': 0.92,
                  'reasons': ['similar_tags'],
                  'coverUrl': '/api/comics/r1/thumbnail',
                },
              ],
            });
          }
          return _jsonResponse({
            'similar': [
              {
                'id': 's1',
                'title': '相似作品',
                'reasons': ['same_author'],
                'aiReason': '同作者风格相近',
              },
            ],
          });
        });
      addTearDown(dio.close);

      final api = ComicApi(dio);
      final recs = await api.listRecommendations(
        limit: 8,
        excludeRead: true,
        contentType: 'comic',
        shuffle: true,
      );
      expect(recs.single.id, 'r1');
      expect(
        recs.single.resolvedCoverUrl('https://example.test/'),
        'https://example.test/api/comics/r1/thumbnail',
      );
      expect(seen.first.queryParameters['limit'], 8);
      expect(seen.first.queryParameters['excludeRead'], 'true');
      expect(seen.first.queryParameters['contentType'], 'comic');
      expect(seen.first.queryParameters['shuffle'], 'true');

      final similar = await api.getSimilarComics('r1', limit: 6);
      expect(similar.single.id, 's1');
      expect(similar.single.aiReason, '同作者风格相近');
      expect(seen.last.path, '/recommendations/similar/r1');
      expect(seen.last.queryParameters['limit'], 6);
    });
  });
}
