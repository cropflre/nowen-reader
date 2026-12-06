import 'tts_native.dart' if (dart.library.html) 'tts_web.dart' as platform;

class TtsVoice {
  final String id;
  final String language;
  final String label;

  const TtsVoice(this.id, this.language, this.label);
}

class TtsService {
  final _platform = platform.PlatformTts();

  bool get isSupported => _platform.isSupported;
  bool get supportsVoiceSelection => _platform.supportsVoiceSelection;

  /// Returns true after all the audio plays, or false if it is interrupted.
  Future<bool> speak(String text,
          {required double rate, required String language, String? voice}) =>
      _platform.speak(text, rate: rate, language: language, voice: voice);

  Future<void> stop() => _platform.stop();

  /// Whether [synthesizeToFile] can export speech for the unified player.
  bool get supportsFileExport => _platform.supportsFileExport;

  /// Synthesizes [text] at normal speed into a local audio file and returns
  /// its path, or null when the platform cannot export speech. Playback speed
  /// is applied by the player, which keeps the pitch unchanged.
  Future<String?> synthesizeToFile(String text,
          {required String language, String? voice}) =>
      _platform.synthesizeToFile(text, language: language, voice: voice);

  /// Abandons pending [synthesizeToFile] requests.
  Future<void> cancelExports() => _platform.cancelExports();

  Future<List<TtsVoice>> getVoices() async => [
        for (final voice in await _platform.getVoices())
          TtsVoice(voice['id']!, voice['language']!, voice['label']!),
      ];
}
