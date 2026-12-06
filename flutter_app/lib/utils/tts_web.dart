import 'dart:async';
// ignore: avoid_web_libraries_in_flutter
import 'dart:html' as html;

import 'package:flutter/services.dart';

class PlatformTts {
  Completer<bool>? _playback;
  html.SpeechSynthesisUtterance? _utterance;
  StreamSubscription<html.Event>? _end;
  StreamSubscription<html.Event>? _error;

  bool get isSupported => html.window.speechSynthesis != null;
  bool get supportsVoiceSelection => false;

  // speechSynthesis cannot export audio; listening falls back to speaking.
  bool get supportsFileExport => false;

  Future<String?> synthesizeToFile(String text,
          {required String language, String? voice}) async =>
      null;

  Future<void> cancelExports() async {}

  Future<bool> speak(String text,
      {required double rate, required String language, String? voice}) {
    _cancel();
    final synth = html.window.speechSynthesis!;
    final playback = _playback = Completer<bool>();
    final utterance = _utterance = html.SpeechSynthesisUtterance(text)
      ..lang = language
      ..rate = rate;
    final voices = synth.getVoices();
    final preferred =
        voices.where((voice) => voice.lang == language).firstOrNull ??
            voices
                .where((voice) =>
                    voice.lang?.split('-').first == language.split('-').first)
                .firstOrNull;
    if (preferred != null) utterance.voice = preferred;
    _end = utterance.onEnd.listen((_) {
      if (_utterance == utterance) _finish()?.complete(true);
    });
    _error = utterance.onError.listen((_) {
      if (_utterance == utterance) {
        _finish()?.completeError(PlatformException(code: 'playback_failed'));
      }
    });
    synth.speak(utterance);
    return playback.future;
  }

  Completer<bool>? _finish() {
    final playback = _playback;
    _playback = null;
    _utterance = null;
    _end?.cancel();
    _error?.cancel();
    _end = _error = null;
    return playback;
  }

  void _cancel() {
    final playback = _finish();
    if (playback == null) return;
    html.window.speechSynthesis?.cancel();
    playback.complete(false);
  }

  Future<void> stop() async => _cancel();

  Future<List<Map<String, String>>> getVoices() async => [];
}
