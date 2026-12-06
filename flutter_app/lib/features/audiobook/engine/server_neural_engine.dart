import 'dart:async';
import 'dart:io';

import 'package:dio/dio.dart';
import 'package:flutter/foundation.dart';
import 'package:path_provider/path_provider.dart';

import '../audiobook_models.dart';
import '../audiobook_text.dart';
import 'audiobook_engine.dart';

/// /api/tts/status 的结果（canUse 为假或请求失败时不走在线神经语音）。
class ServerTtsStatus {
  const ServerTtsStatus({
    required this.reachable,
    this.enabled = false,
    this.canUse = false,
    this.provider = '',
    this.format = '',
  });

  const ServerTtsStatus.unreachable() : this(reachable: false);

  final bool reachable;
  final bool enabled;
  final bool canUse;
  final String provider;
  final String format;
}

/// 把 Dio 错误归类为引擎错误：连不上服务器视为离线，可降级到端侧/系统引擎。
AudioBookEngineException audioBookErrorFromDio(DioException error) {
  final status = error.response?.statusCode;
  final data = error.response?.data;
  final code = data is Map ? '${data['code'] ?? ''}' : '';
  if (status == null) {
    return AudioBookEngineException('offline',
        message: error.message ?? error.type.name);
  }
  if (status == 409 || code == 'manifest_stale') {
    return const AudioBookEngineException('manifest_stale');
  }
  if (status == 401 || status == 403) {
    return AudioBookEngineException('forbidden', message: code);
  }
  if (status == 503) {
    return AudioBookEngineException(
        code == 'tts_retry' ? 'retry' : 'unavailable',
        message: code);
  }
  return AudioBookEngineException('failed', message: '$status $code'.trim());
}

/// 在线服务端神经语音：拉章节清单，逐段下载音频到本地流缓存后交给播放器（边播边存）。
class ServerNeuralEngine extends AudioBookEngine {
  ServerNeuralEngine({
    required Dio dio,
    required String serverUrl,
    this.preferAiScript = false,
    this.multiVoice = true,
    Future<Directory> Function()? cacheRoot,
    this.maxCacheBytes = 200 * 1024 * 1024,
  })  : _dio = dio,
        _serverUrl = serverUrl.replaceFirst(RegExp(r'/+$'), ''),
        _cacheRoot = cacheRoot ?? _defaultCacheRoot;

  final Dio _dio;
  final String _serverUrl;

  /// 使用 AI 多角色剧本（source=ai，可能消耗 Token；无权限时服务端自动回退规则分段）。
  final bool preferAiScript;
  final bool multiVoice;
  final Future<Directory> Function() _cacheRoot;
  final int maxCacheBytes;

  final Map<String, Future<String>> _downloads = {};
  CancelToken _cancel = CancelToken();
  bool _trimmed = false;

  static Future<Directory> _defaultCacheRoot() async {
    final base = await getTemporaryDirectory();
    return Directory('${base.path}/audiobook_stream');
  }

  @override
  AudioBookEngineKind get kind => AudioBookEngineKind.serverNeural;

  static Future<ServerTtsStatus> fetchStatus(Dio dio,
      {Duration timeout = const Duration(seconds: 5)}) async {
    try {
      final response = await dio.get<dynamic>(
        '/tts/status',
        options: Options(
          sendTimeout: timeout,
          receiveTimeout: timeout,
          responseType: ResponseType.json,
        ),
      );
      final data = response.data;
      if (data is! Map) return const ServerTtsStatus(reachable: true);
      return ServerTtsStatus(
        reachable: true,
        enabled: data['enabled'] == true,
        canUse: data['canUse'] == true,
        provider: '${data['provider'] ?? ''}',
        format: '${data['format'] ?? ''}',
      );
    } on DioException catch (error) {
      // 有 HTTP 响应说明网络可达（例如未登录、无权限）。
      return ServerTtsStatus(reachable: error.response != null);
    } catch (_) {
      return const ServerTtsStatus.unreachable();
    }
  }

  @override
  Future<AudioBookChapterScript> loadScript(AudioBookChapterRef chapter) async {
    try {
      final response = await _dio.get<dynamic>(
        '/comics/${Uri.encodeComponent(chapter.comicId)}/chapter/${chapter.chapterIndex}/audiobook/manifest',
        queryParameters: {
          'source': preferAiScript ? 'ai' : 'auto',
          if (!multiVoice) 'multiVoice': '0',
        },
        options: Options(responseType: ResponseType.json),
      );
      final data = response.data;
      if (data is! Map) {
        throw const AudioBookEngineException('failed', message: 'bad manifest');
      }
      final script = AudioBookChapterScript.fromJson(
        data.map((key, value) => MapEntry(key.toString(), value)),
      );
      if (script.segments.isEmpty) {
        throw const AudioBookEngineException('failed', message: 'empty');
      }
      if (!script.tts.enabled ||
          script.segments.every((segment) => segment.audioUrl.isEmpty)) {
        // 服务端 TTS 关闭或无权限：剧本仍可交给端侧/系统引擎使用。
        throw AudioBookEngineException('unavailable', message: script.warning);
      }
      final sample = [
        for (final segment in script.segments.take(40)) segment.text
      ].join('\n');
      return script.copyWith(
        language: novelSpeechLanguage(chapter.hasText ? chapter.text : sample),
        title: script.title.isEmpty ? chapter.title : script.title,
      );
    } on DioException catch (error) {
      throw audioBookErrorFromDio(error);
    }
  }

  @override
  Future<SegmentAudio> prepareSegment(
    AudioBookChapterScript script,
    int index, {
    required AudioBookCancelToken cancel,
  }) async {
    final segment = script.segments[index];
    if (segment.audioUrl.isEmpty) {
      throw const AudioBookEngineException('unavailable',
          message: 'segment skipped');
    }
    final key = segment.audioKey.isNotEmpty
        ? segment.audioKey
        : '${script.comicId}_${script.chapterIndex}_$index'.replaceAll(
            RegExp(r'[^A-Za-z0-9_-]'), '_');
    final ext = _extension(script.tts.format);
    final path = await (_downloads[key] ??=
        _download(segment.audioUrl, key, ext).whenComplete(() {
      _downloads.remove(key);
    }));
    cancel.throwIfCancelled();
    return FileSegmentAudio(path);
  }

  static String _extension(String format) => switch (format.toLowerCase()) {
        'opus' => 'ogg',
        'aac' => 'aac',
        'flac' => 'flac',
        'wav' || 'pcm' => 'wav',
        _ => 'mp3',
      };

  Future<String> _download(String audioUrl, String key, String ext) async {
    final root = await _cacheRoot();
    final shard = key.length >= 2 ? key.substring(0, 2) : '00';
    final dir = Directory('${root.path}/$shard');
    final file = File('${dir.path}/$key.$ext');
    if (await file.exists() && await file.length() > 0) {
      unawaited(file.setLastModified(DateTime.now()).catchError((_) {}));
      return file.path;
    }
    await dir.create(recursive: true);
    if (!_trimmed) {
      _trimmed = true;
      unawaited(_trimCache(root));
    }
    final temp = File('${file.path}.part');
    for (var attempt = 0;; attempt++) {
      try {
        await _dio.download(
          '$_serverUrl$audioUrl',
          temp.path,
          cancelToken: _cancel,
          options: Options(
            receiveTimeout: const Duration(seconds: 60),
            headers: const {'Accept': 'audio/*, */*'},
          ),
        );
        break;
      } on DioException catch (error) {
        if (await temp.exists()) await temp.delete();
        if (CancelToken.isCancel(error)) {
          throw const AudioBookCancelledException();
        }
        final mapped = audioBookErrorFromDio(error);
        // 503 tts_retry：音频刚被缓存淘汰，立即重试一次。
        if (mapped.code == 'retry' && attempt == 0) continue;
        throw mapped;
      }
    }
    if (await temp.length() == 0) {
      await temp.delete();
      throw const AudioBookEngineException('failed', message: 'empty audio');
    }
    await temp.rename(file.path);
    return file.path;
  }

  Future<void> _trimCache(Directory root) async {
    try {
      if (!await root.exists()) return;
      final files = <File>[];
      var total = 0;
      await for (final entity in root.list(recursive: true)) {
        if (entity is File && !entity.path.endsWith('.part')) {
          files.add(entity);
          total += await entity.length();
        }
      }
      if (total <= maxCacheBytes) return;
      final stats = <File, DateTime>{
        for (final file in files) file: await file.lastModified(),
      };
      files.sort((a, b) => stats[a]!.compareTo(stats[b]!));
      for (final file in files) {
        if (total <= maxCacheBytes * 0.8) break;
        final size = await file.length();
        await file.delete();
        total -= size;
      }
    } catch (error) {
      debugPrint('[Audiobook] stream cache trim failed: $error');
    }
  }

  @override
  Future<void> cancelPending() async {
    _cancel.cancel('audiobook seek');
    _cancel = CancelToken();
  }

  @override
  Future<void> dispose() => cancelPending();
}
