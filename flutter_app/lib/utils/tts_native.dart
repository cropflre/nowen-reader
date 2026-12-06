import 'package:flutter/foundation.dart';
import 'package:flutter/services.dart';

class PlatformTts {
  static const _channel = MethodChannel('com.nowen.reader/tts');

  bool get isSupported => defaultTargetPlatform == TargetPlatform.android;
  bool get supportsVoiceSelection => isSupported;

  Future<bool> speak(String text,
          {required double rate,
          required String language,
          String? voice}) async =>
      await _channel.invokeMethod<bool>('speak', {
        'text': text,
        'rate': rate,
        'language': language,
        'voice': voice,
      }) ??
      false;

  Future<void> stop() => _channel.invokeMethod<void>('stop');

  bool get supportsFileExport => isSupported;

  Future<String?> synthesizeToFile(String text,
      {required String language, String? voice}) async {
    if (!supportsFileExport) return null;
    return _channel.invokeMethod<String>('synthesizeToFile', {
      'text': text,
      'language': language,
      'voice': voice,
    });
  }

  Future<void> cancelExports() async {
    if (!supportsFileExport) return;
    await _channel.invokeMethod<void>('cancelExports');
  }

  Future<List<Map<String, String>>> getVoices() async => [
        for (final voice
            in await _channel.invokeListMethod<Map>('voices') ?? [])
          Map<String, String>.from(voice),
      ];
}
