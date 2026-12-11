import 'dart:convert';
import 'dart:typed_data';

import 'package:dio/dio.dart';

import 'audiobook_models.dart';

class ServerTtsStatus {
  const ServerTtsStatus({
    required this.reachable,
    this.enabled = false,
    this.canUse = false,
    this.provider = '',
    this.format = '',
    this.narrator = '',
  });

  const ServerTtsStatus.unreachable() : this(reachable: false);

  final bool reachable;
  final bool enabled;
  final bool canUse;
  final String provider;
  final String format;
  final String narrator;
}

class ServerTtsVoice {
  const ServerTtsVoice({
    required this.id,
    required this.name,
    required this.gender,
    required this.description,
  });

  final String id;
  final String name;
  final String gender;
  final String description;
}

typedef ServerTtsAudio = ({Uint8List bytes, String mimeType});

/// OpenAI-compatible PCM is signed 16-bit little-endian mono at 24 kHz.
ServerTtsAudio playableServerAudio(Uint8List bytes, String mimeType) {
  if (mimeType != 'audio/pcm') return (bytes: bytes, mimeType: mimeType);
  if (bytes.isEmpty || bytes.length.isOdd) {
    throw const FormatException('Invalid PCM audio');
  }
  final wav = Uint8List(44 + bytes.length);
  final header = ByteData.sublistView(wav);
  wav.setAll(0, 'RIFF'.codeUnits);
  header.setUint32(4, 36 + bytes.length, Endian.little);
  wav.setAll(8, 'WAVEfmt '.codeUnits);
  header.setUint32(16, 16, Endian.little);
  header.setUint16(20, 1, Endian.little);
  header.setUint16(22, 1, Endian.little);
  header.setUint32(24, 24000, Endian.little);
  header.setUint32(28, 48000, Endian.little);
  header.setUint16(32, 2, Endian.little);
  header.setUint16(34, 16, Endian.little);
  wav.setAll(36, 'data'.codeUnits);
  header.setUint32(40, bytes.length, Endian.little);
  wav.setAll(44, bytes);
  return (bytes: wav, mimeType: 'audio/wav');
}

/// Uses the authenticated reader Dio client, including the server's base path.
class AudiobookServerApi {
  const AudiobookServerApi(this._dio);

  final Dio _dio;

  Future<ServerTtsStatus> status(
      {Duration timeout = const Duration(seconds: 5)}) async {
    try {
      final response = await _dio.get<Map<String, dynamic>>(
        '/tts/status',
        options: Options(sendTimeout: timeout, receiveTimeout: timeout),
      );
      final data = response.data ?? const {};
      final casting = data['casting'];
      return ServerTtsStatus(
        reachable: true,
        enabled: data['enabled'] == true,
        canUse: data['canUse'] == true,
        provider: data['provider']?.toString() ?? '',
        format: data['format']?.toString() ?? '',
        narrator: casting is Map ? casting['narrator']?.toString() ?? '' : '',
      );
    } on DioException catch (error) {
      return ServerTtsStatus(reachable: error.response != null);
    } catch (_) {
      return const ServerTtsStatus.unreachable();
    }
  }

  Future<Map<String, dynamic>> _get(
    String path, {
    Map<String, dynamic>? query,
  }) async =>
      (await _dio.get<Map<String, dynamic>>(path, queryParameters: query))
          .data ??
      const {};

  Future<List<ServerTtsVoice>> voices({required String provider}) async {
    final data = await _get('/tts/voices',
        query: {if (provider.isNotEmpty) 'provider': provider});
    final voices = data['voices'];
    if (voices is! List) return const [];
    final byId = <String, ServerTtsVoice>{};
    for (final item in voices.whereType<Map>()) {
      final id = item['id']?.toString() ?? '';
      if (id.isEmpty) continue;
      final name = item['name']?.toString() ?? '';
      byId[id] = ServerTtsVoice(
        id: id,
        name: name.isEmpty ? id : name,
        gender: item['gender']?.toString() ?? '',
        description: item['description']?.toString() ?? '',
      );
    }
    return byId.values.toList(growable: false);
  }

  Future<AudioBookChapterScript> chapter(
    String comicId,
    int chapterIndex, {
    required String source,
    required bool multiVoice,
    String voice = '',
    CancelToken? cancel,
  }) async {
    final response = await _dio.get<Map<String, dynamic>>(
      '/comics/${Uri.encodeComponent(comicId)}/chapter/$chapterIndex/audiobook/manifest',
      queryParameters: {
        'source': source,
        if (voice.isNotEmpty) 'voice': voice,
        if (!multiVoice) 'multiVoice': '0',
      },
      cancelToken: cancel,
    );
    return AudioBookChapterScript.fromJson(response.data ?? const {});
  }

  Future<ServerTtsAudio> synthesize(
    String text, {
    String voice = '',
    CancelToken? cancel,
  }) async {
    final result = await _dio.post<List<int>>(
      '/tts/synthesize',
      data: {
        'text': text,
        if (voice.isNotEmpty) 'voice': voice,
      },
      options: Options(responseType: ResponseType.bytes),
      cancelToken: cancel,
    );
    final bytes = result.data;
    final mime = result.headers.value(Headers.contentTypeHeader);
    if (bytes == null ||
        bytes.isEmpty ||
        mime == null ||
        !mime.startsWith('audio/')) {
      throw const FormatException('Invalid server audio response');
    }
    return playableServerAudio(
        Uint8List.fromList(bytes), mime.split(';').first);
  }

  Future<Map<String, dynamic>> config() => _get('/tts/config');

  Future<Map<String, dynamic>> saveConfig(Map<String, dynamic> changes) async {
    final result =
        await _dio.put<Map<String, dynamic>>('/tts/config', data: changes);
    final config = result.data?['config'];
    if (config is! Map<String, dynamic>) {
      throw const FormatException('Invalid speech settings response');
    }
    return config;
  }

  Future<ServerTtsAudio> testConfig(
    Map<String, dynamic> changes,
    String text, {
    CancelToken? cancel,
  }) async {
    final result = await _dio.post<Map<String, dynamic>>(
      '/tts/test',
      data: {'config': changes, 'text': text},
      cancelToken: cancel,
    );
    final audio = result.data?['audio'];
    final uri = audio is String ? Uri.tryParse(audio)?.data : null;
    if (uri == null || !uri.mimeType.startsWith('audio/')) {
      throw const FormatException('Invalid server test audio');
    }
    final bytes = uri.contentAsBytes();
    if (bytes.isEmpty) throw const FormatException('Empty server test audio');
    return playableServerAudio(bytes, uri.mimeType);
  }

  Future<Map<String, dynamic>> cacheStats() => _get('/tts/cache');

  Future<void> clearCache() async {
    await _dio.delete<void>('/tts/cache');
  }

  Future<Map<String, dynamic>?> recommendedCasting(String provider) async {
    final data = await _get('/tts/voices', query: {'provider': provider});
    final casting = data['defaultCasting'];
    return casting is Map<String, dynamic> ? casting : null;
  }
}

String? serverTtsErrorMessage(Object error) {
  if (error is! DioException) return null;
  final payload = error.response?.data;
  if (payload is Map && payload['error'] is String) {
    return payload['error'] as String;
  }
  if (payload is List<int>) {
    try {
      // Preview endpoints request bytes, including on HTTP errors.
      final data = jsonDecode(utf8.decode(payload));
      if (data is Map && data['error'] is String) {
        return data['error'] as String;
      }
    } catch (_) {
      return null;
    }
  }
  return null;
}
