import 'dart:async';
import 'dart:convert';
import 'dart:io';
import 'dart:math' as math;

import 'package:crypto/crypto.dart';
import 'package:dio/dio.dart';
import 'package:flutter/foundation.dart';

import '../../../data/services/cache_service.dart';
import '../../../data/services/offline_library_service.dart';
import '../audiobook_models.dart';
import '../audiobook_server_api.dart';
import '../engine/audiobook_engine.dart';
import '../engine/server_neural_engine.dart';

// ============================================================
// 离线音频包（Track B）：<offline_cache>/<comicId>/audio/<chapterIndex>/
//   manifest.json —— 与服务端章节清单同构，segments[].file 指向本目录中的音频
//   分段文件名包含音频 URL 的哈希，用于安全续传。
// manifest.json 最后写入且带 complete=true，中断的章节不会被当成可用。
// ============================================================

const _manifestName = 'manifest.json';

/// 音色配置指纹：记录下载时的 provider/格式/多角色/角色音色。服务端换了音色后旧离线包仍可播放；
/// 目前只写入 manifest，供以后提示「音色已变化，可重新下载」。
String offlineAudioVoiceSignature(AudioBookTtsInfo tts) {
  final digest = sha256.convert(utf8.encode(jsonEncode({
    'provider': tts.provider,
    'format': tts.format,
    'multiVoice': tts.multiVoice,
    'casting': tts.casting?.toJson(),
  })));
  return digest.toString().substring(0, 16);
}

class OfflineAudioPackStore {
  OfflineAudioPackStore({CacheService? cache}) : _cacheOverride = cache;

  static final instance = OfflineAudioPackStore();

  final CacheService? _cacheOverride;
  CacheService get _cache => _cacheOverride ?? cacheService;

  /// 最近读过的章节清单（引擎探测与载入会连续读同一章）。
  final Map<String, AudioBookChapterScript> _recent = {};

  Future<Directory> chapterDirectory(String comicId, int chapterIndex) async {
    final book = await _cache.audioDirectory(comicId);
    return Directory('${book.path}/$chapterIndex');
  }

  /// 读取完整的离线章节；不完整、损坏或缺文件时返回 null。
  Future<AudioBookChapterScript?> loadChapter(
      String comicId, int chapterIndex) async {
    if (kIsWeb) return null;
    final key = '$comicId::$chapterIndex';
    try {
      final dir = await chapterDirectory(comicId, chapterIndex);
      final file = File('${dir.path}/$_manifestName');
      if (!await file.exists()) {
        _recent.remove(key);
        return null;
      }
      final cached = _recent[key];
      if (cached != null) return cached;
      final decoded = jsonDecode(await file.readAsString());
      if (decoded is! Map) return null;
      final script = AudioBookChapterScript.fromJson(
          decoded.map((key, value) => MapEntry('$key', value)));
      if (!script.complete ||
          script.isEmpty ||
          script.segments.any((segment) => segment.file.isEmpty)) {
        return null;
      }
      if (_recent.length >= 4) _recent.remove(_recent.keys.first);
      _recent[key] = script;
      return script;
    } catch (error) {
      debugPrint('[OfflineAudio] invalid manifest $key: $error');
      return null;
    }
  }

  Future<bool> hasChapter(String comicId, int chapterIndex) async =>
      await loadChapter(comicId, chapterIndex) != null;

  /// 已完成的章节序号（升序）与占用字节。
  Future<({List<int> chapters, int bytes})> summary(String comicId) async {
    if (kIsWeb) return (chapters: const <int>[], bytes: 0);
    final chapters = <int>[];
    var bytes = 0;
    try {
      final book = await _cache.audioDirectory(comicId);
      if (!await book.exists()) return (chapters: chapters, bytes: 0);
      await for (final entity in book.list()) {
        if (entity is! Directory) continue;
        final index = int.tryParse(entity.uri.pathSegments
            .lastWhere((segment) => segment.isNotEmpty, orElse: () => ''));
        await for (final file in entity.list()) {
          if (file is File) bytes += await file.length();
        }
        if (index != null && await hasChapter(comicId, index)) {
          chapters.add(index);
        }
      }
    } catch (error) {
      debugPrint('[OfflineAudio] summary failed: $error');
    }
    chapters.sort();
    return (chapters: chapters, bytes: bytes);
  }

  Future<void> writeChapter(
      String comicId, int chapterIndex, AudioBookChapterScript script) async {
    final dir = await chapterDirectory(comicId, chapterIndex);
    await dir.create(recursive: true);
    final temp = File('${dir.path}/$_manifestName.tmp');
    await temp.writeAsString(jsonEncode(script.toJson()), flush: true);
    await temp.rename('${dir.path}/$_manifestName');
    _recent.remove('$comicId::$chapterIndex');
  }

  Future<void> deleteChapter(String comicId, int chapterIndex) async {
    _recent.remove('$comicId::$chapterIndex');
    final dir = await chapterDirectory(comicId, chapterIndex);
    if (await dir.exists()) await dir.delete(recursive: true);
  }

  void forget(String comicId) {
    _recent.removeWhere((key, _) => key.startsWith('$comicId::'));
  }
}

// ============================================================
// 下载
// ============================================================

enum OfflineAudioJobState { running, paused, failed, completed }

class OfflineAudioJob {
  OfflineAudioJob({required this.comicId, required this.plan});

  final String comicId;
  final OfflineAudioPlan plan;
  OfflineAudioJobState state = OfflineAudioJobState.running;
  int chaptersDone = 0;
  int currentChapter = -1;
  int segmentsDone = 0;
  int segmentsTotal = 0;
  String? error;
  final CancelToken cancel = CancelToken();
  final Completer<void> _finished = Completer<void>();

  /// 任务（含收尾统计）结束时完成。
  Future<void> get finished => _finished.future;

  int get chaptersTotal => plan.chapterCount;

  double get progress {
    if (chaptersTotal <= 0) return 0;
    final partial = segmentsTotal > 0 ? segmentsDone / segmentsTotal : 0.0;
    return ((chaptersDone + partial) / chaptersTotal).clamp(0.0, 1.0);
  }
}

class OfflineAudioException implements Exception {
  const OfflineAudioException(this.code, [this.message = '']);

  /// tts_unavailable | forbidden | offline | failed
  final String code;
  final String message;

  @override
  String toString() => message.isEmpty ? code : '$code: $message';
}

/// 「文本 + 音频」离线下载：逐章拉取服务端清单并把每段音频落盘。
/// 已完成的章节与已下载的分段都会被跳过，暂停/重启应用后可继续。
class OfflineAudioPackService extends ChangeNotifier {
  OfflineAudioPackService({OfflineAudioPackStore? store, CacheService? cache})
      : _storeOverride = store,
        _cacheOverride = cache;

  static final instance = OfflineAudioPackService();

  /// 同一章内并发下载的分段数（服务端另有全局 TTS 并发上限）。
  static const segmentConcurrency = 3;

  final OfflineAudioPackStore? _storeOverride;
  final CacheService? _cacheOverride;
  OfflineAudioPackStore get store =>
      _storeOverride ?? OfflineAudioPackStore.instance;
  CacheService get _cache => _cacheOverride ?? cacheService;

  final Map<String, OfflineAudioJob> _jobs = {};
  DateTime _lastNotify = DateTime.fromMillisecondsSinceEpoch(0);

  OfflineAudioJob? job(String comicId) => _jobs[comicId];

  bool isRunning(String comicId) =>
      _jobs[comicId]?.state == OfflineAudioJobState.running;

  /// 开始（或继续）下载离线音频。[dio] 的 baseUrl 为 `<server>/api` 并带登录 Cookie，
  /// [serverUrl] 用于拼接清单中的音频地址（不含 /api）。
  Future<void> start({
    required Dio dio,
    required String serverUrl,
    required String comicId,
    required OfflineAudioPlan plan,
  }) async {
    if (kIsWeb) return;
    if (isRunning(comicId)) return;
    _listenForRemovals();
    final job = _jobs[comicId] = OfflineAudioJob(comicId: comicId, plan: plan);
    _notify(force: true);
    final base = serverUrl.replaceFirst(RegExp(r'/+$'), '');
    try {
      var voice = '';
      if (plan.narratorVoice.isNotEmpty) {
        final status = await AudiobookServerApi(dio).status();
        if (status.provider == plan.narratorProvider) {
          voice = plan.narratorVoice;
        }
      }
      for (var chapter = plan.fromChapter;
          chapter < plan.toChapter;
          chapter++) {
        if (job.cancel.isCancelled) break;
        // 整本缓存被删除：停止，避免在已删除的目录里重新写入文件。
        if (_cache.getEntry(comicId) == null) {
          job.cancel.cancel('cache deleted');
          break;
        }
        job.currentChapter = chapter;
        job.segmentsDone = job.segmentsTotal = 0;
        _notify(force: true);
        if (await store.hasChapter(comicId, chapter)) {
          job.chaptersDone++;
          continue;
        }
        await _downloadChapter(dio, base, job, chapter, voice);
        job.chaptersDone++;
        await _updateStats(comicId);
      }
      job.state = job.cancel.isCancelled
          ? OfflineAudioJobState.paused
          : OfflineAudioJobState.completed;
    } catch (error) {
      if (error is DioException && CancelToken.isCancel(error) ||
          job.cancel.isCancelled) {
        job.state = OfflineAudioJobState.paused;
      } else {
        job.state = OfflineAudioJobState.failed;
        job.error = _describe(error);
        debugPrint('[OfflineAudio] $comicId failed: $error');
      }
    } finally {
      job.currentChapter = -1;
      try {
        await _updateStats(comicId);
      } catch (_) {}
      if (!job._finished.isCompleted) job._finished.complete();
      _notify(force: true);
    }
  }

  void pause(String comicId) {
    _jobs[comicId]?.cancel.cancel('paused');
  }

  bool _listeningRemovals = false;

  void _listenForRemovals() {
    if (_listeningRemovals) return;
    _listeningRemovals = true;
    _cache.addRemovalListener(_onCacheRemoved);
  }

  /// 整本缓存被删除或清空：停止对应任务并丢弃内存里的章节清单。
  void _onCacheRemoved(String? comicId) {
    final ids = comicId == null ? _jobs.keys.toList() : [comicId];
    for (final id in ids) {
      _jobs.remove(id)?.cancel.cancel('cache deleted');
      store.forget(id);
    }
    _notify(force: true);
  }

  /// 仅清理音频（保留文本缓存与阅读进度），并移除音频计划。
  Future<void> deleteAudio(String comicId) async {
    final running = _jobs[comicId];
    pause(comicId);
    if (running != null) {
      // 等正在写入的分段收尾，避免删除后又被重新写出。
      try {
        await running.finished.timeout(const Duration(seconds: 10));
      } catch (_) {}
    }
    _jobs.remove(comicId);
    store.forget(comicId);
    await _cache.deleteAudio(comicId);
    await offlineLibraryService.setAudioPlan(comicId, null);
    _notify(force: true);
  }

  Future<void> _updateStats(String comicId) async {
    final summary = await store.summary(comicId);
    await _cache.updateAudioStats(comicId,
        bytes: summary.bytes, chapters: summary.chapters.length);
  }

  Future<AudioBookChapterScript> _fetchManifest(
      Dio dio, OfflineAudioJob job, int chapter, String voice) async {
    try {
      final script = await AudiobookServerApi(dio).chapter(
        job.comicId,
        chapter,
        // Reuse a cached AI script when requested; bulk downloads never generate one.
        source: job.plan.reuseAiScript ? 'auto' : 'plain',
        multiVoice: job.plan.multiVoice,
        voice: voice,
        cancel: job.cancel,
      );
      if (!script.tts.enabled ||
          script.segments.every((segment) => segment.audioUrl.isEmpty)) {
        throw OfflineAudioException('tts_unavailable', script.warning);
      }
      return script;
    } on DioException catch (error) {
      if (CancelToken.isCancel(error)) rethrow;
      final mapped = audioBookErrorFromDio(error);
      throw OfflineAudioException(
          mapped.code == 'unavailable' ? 'tts_unavailable' : mapped.code,
          mapped.message);
    }
  }

  Future<void> _downloadChapter(Dio dio, String serverUrl, OfflineAudioJob job,
      int chapter, String voice) async {
    for (var attempt = 0;; attempt++) {
      final script = await _fetchManifest(dio, job, chapter, voice);
      final dir = await store.chapterDirectory(job.comicId, chapter);
      await dir.create(recursive: true);
      final format = script.tts.format.toLowerCase();
      final ext = switch (format) {
        'opus' => 'ogg',
        'aac' => 'aac',
        'flac' => 'flac',
        'wav' || 'pcm' => 'wav',
        _ => 'mp3',
      };
      // 没有音频的分段（服务端跳过的）把停顿并入上一段，保持节奏。
      final playable = <AudioBookSegment>[];
      for (final segment in script.segments) {
        if (segment.audioUrl.isNotEmpty) {
          playable.add(segment);
        } else if (playable.isNotEmpty) {
          final last = playable.removeLast();
          playable.add(last.copyWith(
              pauseAfterMs: math.max(last.pauseAfterMs, segment.pauseAfterMs)));
        }
      }
      job.segmentsTotal = playable.length;
      job.segmentsDone = 0;
      final results = List<AudioBookSegment?>.filled(playable.length, null);
      var next = 0;
      var failed = false;
      try {
        Future<void> worker() async {
          while (next < playable.length && !failed) {
            if (job.cancel.isCancelled ||
                _cache.getEntry(job.comicId) == null) {
              throw DioException.requestCancelled(
                requestOptions: RequestOptions(path: ''),
                reason: 'cache deleted',
              );
            }
            final position = next++;
            final segment = playable[position];
            // Resume only audio matching this manifest's content and voice.
            final key = sha256.convert(utf8.encode(segment.audioUrl));
            final name = '${position.toString().padLeft(4, '0')}-$key.$ext';
            final file = File('${dir.path}/$name');
            if (!(await file.exists() && await file.length() > 0)) {
              try {
                await _downloadSegment(
                    dio, '$serverUrl${segment.audioUrl}', file, job.cancel,
                    pcm: format == 'pcm');
              } catch (_) {
                failed = true;
                rethrow;
              }
            }
            results[position] = segment.copyWith(
              index: position,
              file: name,
              bytes: await file.length(),
              cached: true,
            );
            job.segmentsDone++;
            _notify();
          }
        }

        await Future.wait([
          for (var i = 0; i < segmentConcurrency; i++) worker(),
        ]);
      } on OfflineAudioException catch (error) {
        // 清单过期（章节被修改）：清空本章后重新下载一次。
        if (error.code == 'manifest_stale' && attempt == 0) {
          await store.deleteChapter(job.comicId, chapter);
          continue;
        }
        rethrow;
      }
      final segments = <AudioBookSegment>[
        for (final segment in results) segment!,
      ];
      final offline = script.copyWith(
        segments: segments,
        complete: true,
        createdAt: DateTime.now(),
        voiceSignature: offlineAudioVoiceSignature(script.tts),
      );
      await store.writeChapter(job.comicId, chapter, offline);
      return;
    }
  }

  Future<void> _downloadSegment(
      Dio dio, String url, File target, CancelToken cancel,
      {required bool pcm}) async {
    final temp = File('${target.path}.part');
    for (var attempt = 0;; attempt++) {
      try {
        await dio.download(
          url,
          temp.path,
          cancelToken: cancel,
          options: Options(
            receiveTimeout: const Duration(seconds: 90),
            headers: const {'Accept': 'audio/*, */*'},
          ),
        );
        break;
      } on DioException catch (error) {
        if (await temp.exists()) await temp.delete();
        if (CancelToken.isCancel(error)) rethrow;
        final mapped = audioBookErrorFromDio(error);
        if (mapped.code == 'manifest_stale') {
          throw const OfflineAudioException('manifest_stale');
        }
        // 网络抖动、缓存刚被淘汰：重试两次。
        if (attempt < 2 &&
            (mapped.code == 'retry' ||
                mapped.code == 'offline' ||
                mapped.code == 'failed')) {
          await Future<void>.delayed(Duration(seconds: 1 + attempt * 2));
          continue;
        }
        throw OfflineAudioException(mapped.code, mapped.message);
      }
    }
    if (await temp.length() == 0) {
      await temp.delete();
      throw const OfflineAudioException('failed', 'empty audio');
    }
    if (pcm) {
      try {
        final audio =
            playableServerAudio(await temp.readAsBytes(), 'audio/pcm');
        await temp.writeAsBytes(audio.bytes);
      } on FormatException {
        await temp.delete();
        throw const OfflineAudioException('failed', 'invalid PCM');
      }
    }
    await temp.rename(target.path);
  }

  static String _describe(Object error) {
    if (error is OfflineAudioException) {
      return switch (error.code) {
        'tts_unavailable' => '服务器未开启听书语音合成或当前账号无权使用',
        'forbidden' => '没有权限下载音频，请重新登录',
        'offline' => '网络连接失败，已暂停，可稍后继续',
        _ => '音频下载失败（${error.message.isEmpty ? error.code : error.message}）',
      };
    }
    if (error is FileSystemException) {
      return '存储空间不足或无法写入';
    }
    return '$error';
  }

  void _notify({bool force = false}) {
    final now = DateTime.now();
    if (!force && now.difference(_lastNotify).inMilliseconds < 300) return;
    _lastNotify = now;
    notifyListeners();
  }
}

// ============================================================
// 引擎
// ============================================================

/// 离线音频包引擎：优先级最高，飞行模式下也能播放神经语音。
class OfflinePackEngine extends AudioBookEngine {
  OfflinePackEngine({OfflineAudioPackStore? store})
      : _store = store ?? OfflineAudioPackStore.instance;

  final OfflineAudioPackStore _store;
  final Map<String, String> _directories = {};

  @override
  AudioBookEngineKind get kind => AudioBookEngineKind.offlinePack;

  @override
  Future<AudioBookChapterScript> loadScript(AudioBookChapterRef chapter) async {
    final script =
        await _store.loadChapter(chapter.comicId, chapter.chapterIndex);
    if (script == null) {
      throw const AudioBookEngineException('unavailable',
          message: 'no offline audio');
    }
    final dir =
        await _store.chapterDirectory(chapter.comicId, chapter.chapterIndex);
    _directories['${chapter.comicId}::${chapter.chapterIndex}'] = dir.path;
    return script.copyWith(
      title: script.title.isEmpty ? chapter.title : script.title,
    );
  }

  @override
  Future<SegmentAudio> prepareSegment(
    AudioBookChapterScript script,
    int index, {
    required AudioBookCancelToken cancel,
  }) async {
    final dir = _directories['${script.comicId}::${script.chapterIndex}'] ??
        (await _store.chapterDirectory(script.comicId, script.chapterIndex))
            .path;
    final segment = script.segments[index];
    if (segment.file.isEmpty) {
      throw const AudioBookEngineException('unavailable',
          message: 'segment without offline audio');
    }
    final file = File('$dir/${segment.file}');
    if (!await file.exists()) {
      // 文件被系统清理：切换到下一个引擎继续。
      throw AudioBookEngineException('unavailable',
          message: 'missing ${segment.file}');
    }
    return FileSegmentAudio(file.path);
  }
}
