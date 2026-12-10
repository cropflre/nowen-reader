import 'dart:async';
import 'dart:io';
import 'dart:math' as math;
import 'dart:typed_data';

import 'package:flutter/foundation.dart';
import 'package:just_audio/just_audio.dart';
import 'package:path_provider/path_provider.dart';

enum PaperStockType { novel, comic }

/// Procedural realistic paper page-turn sound synthesizer for Flutter.
///
/// Generates three subtly varied 16-bit PCM WAV rustle clips in memory (pink-ish
/// fibrous noise filtered through a sweeping resonant bandpass + soft paper-settle
/// thump), caches them in the temporary directory once, and plays them cleanly via
/// `just_audio` without bundling external audio assets.
class PaperTurnSoundService {
  PaperTurnSoundService._();
  static final PaperTurnSoundService instance = PaperTurnSoundService._();

  static const int _sampleRate = 22050;
  static const int _variantCount = 3;

  final Map<PaperStockType, List<String>> _cachedPaths = {};
  Future<void>? _initFuture;
  AudioPlayer? _player;
  int _lastPlayMs = 0;
  int _variantCursor = 0;
  bool _unavailable = false;

  /// Trigger a soft realistic paper-turn sound. Safe to call anywhere; silently
  /// no-ops on web/test environments or if disabled.
  void play({
    required bool enabled,
    PaperStockType paperType = PaperStockType.novel,
    double intensity = 1.0,
  }) {
    if (!enabled || _unavailable || kIsWeb) return;
    final nowMs = DateTime.now().millisecondsSinceEpoch;
    if (nowMs - _lastPlayMs < 95) return;
    _lastPlayMs = nowMs;

    unawaited(_playAsync(paperType, intensity.clamp(0.55, 1.35)));
  }

  Future<void> _ensureInitialized() async {
    if (_unavailable) return;
    if (_cachedPaths.containsKey(PaperStockType.novel) &&
        _cachedPaths.containsKey(PaperStockType.comic)) {
      return;
    }
    _initFuture ??= _generateAndCacheAll();
    await _initFuture;
  }

  Future<void> _generateAndCacheAll() async {
    try {
      final dir = await getTemporaryDirectory();
      final soundDir = Directory('${dir.path}/nowen_paper_sfx_v1');
      if (!soundDir.existsSync()) {
        soundDir.createSync(recursive: true);
      }

      for (final stock in PaperStockType.values) {
        final paths = <String>[];
        for (int v = 0; v < _variantCount; v++) {
          final file = File('${soundDir.path}/${stock.name}_$v.wav');
          if (!file.existsSync() || file.lengthSync() < 1024) {
            final bytes = _synthesizePaperWav(stock, seed: stock.index * 97 + v * 31 + 7);
            await file.writeAsBytes(bytes, flush: true);
          }
          paths.add(file.path);
        }
        _cachedPaths[stock] = paths;
      }

      _player ??= AudioPlayer();
    } catch (_) {
      // Gracefully disable in widget tests or headless environments without path_provider / audio
      _unavailable = true;
    }
  }

  Future<void> _playAsync(PaperStockType stock, double intensity) async {
    try {
      await _ensureInitialized();
      if (_unavailable || _player == null) return;
      final paths = _cachedPaths[stock];
      if (paths == null || paths.isEmpty) return;

      final path = paths[_variantCursor % paths.length];
      _variantCursor++;

      await _player!.stop();
      await _player!.setVolume((0.52 * intensity).clamp(0.25, 0.78));
      await _player!.setFilePath(path);
      unawaited(_player!.play().catchError((_) {}));
    } catch (_) {
      // Never disturb reading UX if audio playback fails
    }
  }

  /// Synthesize a crisp, organic paper-turn WAV file in pure Dart.
  @visibleForTesting
  static Uint8List synthesizeWavForTest(PaperStockType stock, {int seed = 7}) =>
      _synthesizePaperWav(stock, seed: seed);

  static Uint8List _synthesizePaperWav(PaperStockType stock, {required int seed}) {
    final rng = math.Random(seed);
    final durationSec = stock == PaperStockType.comic ? 0.24 : 0.28;
    final sampleCount = (_sampleRate * durationSec).round();
    final samples = Int16List(sampleCount);

    final baseFreq = (stock == PaperStockType.comic ? 1320.0 : 1020.0) *
        (0.94 + rng.nextDouble() * 0.12);
    final q = stock == PaperStockType.comic ? 1.55 : 1.18;

    // Pink noise filter state
    double b0 = 0, b1 = 0, b2 = 0;
    // Biquad bandpass filter state (Direct Form II)
    double z1 = 0, z2 = 0;
    // Soft settle thump phase
    double thumpPhase = 0;

    for (int i = 0; i < sampleCount; i++) {
      final t = i / sampleCount; // 0..1
      final white = rng.nextDouble() * 2.0 - 1.0;

      // Warm pink-noise fiber texture
      b0 = 0.997 * b0 + white * 0.029;
      b1 = 0.985 * b1 + white * 0.032;
      b2 = 0.950 * b2 + white * 0.048;
      final flutter = 0.85 + 0.15 * math.sin(i * 0.021);
      final noise = (b0 + b1 + b2 + white * 0.065) * flutter;

      // Sweeping bandpass center frequency: rise during lift, drop during settle
      final freq = t < 0.42
          ? baseFreq * (0.72 + (2.1 - 0.72) * (t / 0.42))
          : baseFreq * (2.1 - (2.1 - 0.58) * ((t - 0.42) / 0.58));
      final omega = 2.0 * math.pi * (freq.clamp(180.0, 6200.0) / _sampleRate);
      final sinW = math.sin(omega);
      final cosW = math.cos(omega);
      final alpha = sinW / (2.0 * q);
      final a0 = 1.0 + alpha;
      final b0c = alpha / a0;
      final b2c = -alpha / a0;
      final a1c = (-2.0 * cosW) / a0;
      final a2c = (1.0 - alpha) / a0;

      final y = b0c * noise + z1;
      z1 = -a1c * y + z2;
      z2 = b2c * noise - a2c * y;

      // Natural rustle amplitude envelope
      double env;
      if (t < 0.14) {
        env = t / 0.14 * 0.6;
      } else if (t < 0.48) {
        env = 0.6 + 0.4 * ((t - 0.14) / 0.34);
      } else {
        final tail = (t - 0.48) / 0.52;
        env = math.pow(1.0 - tail, 2.2).toDouble();
      }

      double sample = y * env * 2.2;

      // Soft low-frequency paper-settle thump around 72%..96%
      if (t > 0.70 && t < 0.96) {
        final lt = (t - 0.70) / 0.26;
        final thumpFreq = 160.0 * (1.0 - 0.62 * lt);
        thumpPhase += 2.0 * math.pi * thumpFreq / _sampleRate;
        final thumpEnv = math.sin(lt * math.pi) * (1.0 - lt);
        sample += math.sin(thumpPhase) * thumpEnv * 0.12;
      }

      samples[i] = (sample.clamp(-0.98, 0.98) * 32767).round();
    }

    return _encodePcm16Wav(samples, _sampleRate);
  }

  static Uint8List _encodePcm16Wav(Int16List pcm, int sampleRate) {
    final dataSize = pcm.length * 2;
    final byteData = ByteData(44 + dataSize);

    void writeAscii(int offset, String s) {
      for (int i = 0; i < s.length; i++) {
        byteData.setUint8(offset + i, s.codeUnitAt(i));
      }
    }

    writeAscii(0, 'RIFF');
    byteData.setUint32(4, 36 + dataSize, Endian.little);
    writeAscii(8, 'WAVE');
    writeAscii(12, 'fmt ');
    byteData.setUint32(16, 16, Endian.little); // PCM chunk size
    byteData.setUint16(20, 1, Endian.little); // PCM format
    byteData.setUint16(22, 1, Endian.little); // Mono
    byteData.setUint32(24, sampleRate, Endian.little);
    byteData.setUint32(28, sampleRate * 2, Endian.little); // Byte rate
    byteData.setUint16(32, 2, Endian.little); // Block align
    byteData.setUint16(34, 16, Endian.little); // Bits per sample
    writeAscii(36, 'data');
    byteData.setUint32(40, dataSize, Endian.little);

    for (int i = 0; i < pcm.length; i++) {
      byteData.setInt16(44 + i * 2, pcm[i], Endian.little);
    }

    return byteData.buffer.asUint8List();
  }
}
