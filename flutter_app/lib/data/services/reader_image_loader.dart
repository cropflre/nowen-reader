import 'dart:typed_data';

import 'package:dio/dio.dart';

class _ThumbnailMeta {
  String etag;
  DateTime validatedAt;

  _ThumbnailMeta({required this.etag, required this.validatedAt});
}

/// Shares connections, in-flight requests and a bounded byte cache across all
/// reader image widgets, including PhotoView and EPUB illustrations.
///
/// For thumbnail URLs (`/thumbnail`), also stores HTTP `ETag` metadata so stale
/// covers can revalidate conditionally with `If-None-Match` (`304 Not Modified`).
class ReaderImageLoader {
  final Dio dio;
  final int maxBytes;
  final int maxEntries;
  final Duration thumbnailFreshWindow;
  final DateTime Function() _now;
  final _cache = <String, Uint8List>{};
  final _pending = <String, Future<Uint8List>>{};
  final _thumbMeta = <String, _ThumbnailMeta>{};
  final _revalidating = <String, Future<Uint8List?>>{};
  int _cachedBytes = 0;
  int _generation = 0;

  ReaderImageLoader({
    required this.dio,
    this.maxBytes = 64 * 1024 * 1024,
    this.maxEntries = 200,
    this.thumbnailFreshWindow = const Duration(seconds: 300),
    DateTime Function()? now,
  }) : _now = now ?? DateTime.now;

  static bool isThumbnailUrl(String url) => url.contains('/thumbnail');

  Future<Uint8List> load(
    String url, {
    Future<Uint8List?> Function()? readLocal,
  }) {
    final cached = _cache.remove(url);
    if (cached != null) {
      _cache[url] = cached;
      return Future.value(cached);
    }
    final pending = _pending[url];
    if (pending != null) return pending;

    final generation = _generation;
    late final Future<Uint8List> future;
    future = _load(url, readLocal, generation).then((bytes) {
      if (generation == _generation && bytes.length <= maxBytes) {
        _putCache(url, bytes);
      }
      return bytes;
    }).whenComplete(() {
      if (identical(_pending[url], future)) _pending.remove(url);
    });
    _pending[url] = future;
    return future;
  }

  Future<Uint8List> _load(
    String url,
    Future<Uint8List?> Function()? readLocal,
    int generation,
  ) async {
    if (readLocal != null) {
      try {
        final bytes = await readLocal();
        if (bytes != null) return bytes;
      } catch (_) {
        // An unavailable offline cache must not block online reading.
      }
    }
    final response = await dio.get<List<int>>(
      url,
      options: Options(responseType: ResponseType.bytes),
    );
    if (generation == _generation && isThumbnailUrl(url)) {
      final etag = response.headers.value('etag')?.trim();
      if (etag != null && etag.isNotEmpty) {
        _thumbMeta[url] = _ThumbnailMeta(etag: etag, validatedAt: _now());
      }
    }
    return Uint8List.fromList(response.data!);
  }

  /// Revalidates a cached thumbnail once its freshness window (`max-age=300`)
  /// expires using `If-None-Match`.
  ///
  /// Returns updated bytes only on `200 OK`; returns `null` when still fresh,
  /// on `304 Not Modified`, or when offline/error (no flicker or redraw).
  Future<Uint8List?> revalidateThumbnailIfStale(String url) {
    if (!isThumbnailUrl(url) || !_cache.containsKey(url)) {
      return Future.value(null);
    }
    final meta = _thumbMeta[url];
    if (meta == null || meta.etag.isEmpty) {
      return Future.value(null);
    }
    if (_now().difference(meta.validatedAt) < thumbnailFreshWindow) {
      return Future.value(null);
    }
    final inFlight = _revalidating[url];
    if (inFlight != null) return inFlight;

    final generation = _generation;
    late final Future<Uint8List?> future;
    future = _doRevalidate(url, meta, generation).whenComplete(() {
      if (identical(_revalidating[url], future)) _revalidating.remove(url);
    });
    _revalidating[url] = future;
    return future;
  }

  Future<Uint8List?> _doRevalidate(
    String url,
    _ThumbnailMeta meta,
    int generation,
  ) async {
    try {
      final response = await dio.get<List<int>>(
        url,
        options: Options(
          responseType: ResponseType.bytes,
          headers: {'If-None-Match': meta.etag},
          validateStatus: (status) =>
              status != null &&
              ((status >= 200 && status < 300) || status == 304),
        ),
      );
      if (generation != _generation) return null;
      final newEtag = response.headers.value('etag')?.trim();
      if (response.statusCode == 304) {
        if (newEtag != null && newEtag.isNotEmpty) {
          meta.etag = newEtag;
        }
        meta.validatedAt = _now();
        return null;
      }
      final raw = response.data;
      if (raw == null || raw.isEmpty) return null;
      final bytes = Uint8List.fromList(raw);
      if (bytes.length <= maxBytes) {
        _putCache(url, bytes);
      }
      _thumbMeta[url] = _ThumbnailMeta(
        etag: (newEtag != null && newEtag.isNotEmpty) ? newEtag : meta.etag,
        validatedAt: _now(),
      );
      return bytes;
    } catch (_) {
      // Offline or transient failure: keep serving cached thumbnail.
      return null;
    }
  }

  void _putCache(String url, Uint8List bytes) {
    final existing = _cache.remove(url);
    if (existing != null) {
      _cachedBytes -= existing.length;
    }
    while (_cache.isNotEmpty &&
        (_cachedBytes + bytes.length > maxBytes ||
            _cache.length >= maxEntries)) {
      _cachedBytes -= _cache.remove(_cache.keys.first)!.length;
    }
    _cache[url] = bytes;
    _cachedBytes += bytes.length;
  }

  void invalidateUrl(String url) {
    final removed = _cache.remove(url);
    if (removed != null) {
      _cachedBytes -= removed.length;
    }
    _thumbMeta.remove(url);
    _revalidating.remove(url);
  }

  void clear() {
    _generation++;
    _cache.clear();
    _pending.clear();
    _thumbMeta.clear();
    _revalidating.clear();
    _cachedBytes = 0;
  }
}
