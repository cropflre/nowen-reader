import 'ondevice_tts_worker_stub.dart'
    if (dart.library.io) 'ondevice_tts_worker_native.dart' as impl;

/// 传给后台 Isolate 的模型配置（只含基本类型，可跨 Isolate 发送）。
class OnDeviceModelConfig {
  const OnDeviceModelConfig({
    required this.packId,
    required this.type,
    required this.model,
    required this.tokens,
    this.voices = '',
    this.vocoder = '',
    this.lexicon = '',
    this.ruleFsts = '',
    this.numThreads = 2,
  });

  final String packId;

  /// kokoro | vits | matcha
  final String type;

  /// 绝对路径；matcha 时为声学模型。
  final String model;
  final String tokens;
  final String voices;
  final String vocoder;

  /// 逗号分隔的绝对路径。
  final String lexicon;
  final String ruleFsts;
  final int numThreads;

  String get signature =>
      '$packId|$type|$model|$voices|$vocoder|$lexicon|$ruleFsts|$numThreads';

  Map<String, Object> toMessage() => {
        'packId': packId,
        'type': type,
        'model': model,
        'tokens': tokens,
        'voices': voices,
        'vocoder': vocoder,
        'lexicon': lexicon,
        'ruleFsts': ruleFsts,
        'numThreads': numThreads,
      };
}

class OnDeviceSynthesis {
  const OnDeviceSynthesis({
    required this.path,
    required this.sampleRate,
    required this.sampleCount,
  });

  final String path;
  final int sampleRate;
  final int sampleCount;

  Duration get duration => sampleRate <= 0
      ? Duration.zero
      : Duration(microseconds: sampleCount * 1000000 ~/ sampleRate);
}

class OnDeviceTtsException implements Exception {
  const OnDeviceTtsException(this.message,
      {this.fatal = false, this.cancelled = false});

  const OnDeviceTtsException.cancelled()
      : this('cancelled', cancelled: true);

  final String message;

  /// 模型无法加载或后台 Isolate 退出：本章不再尝试端侧引擎。
  final bool fatal;

  /// 请求在排队时被取消。
  final bool cancelled;

  @override
  String toString() => 'OnDeviceTtsException($message)';
}

/// 端侧神经 TTS 推理：在后台 Isolate 中运行 sherpa-onnx，不阻塞界面。
/// 同一时刻只合成一句，排队中的请求可以取消。
abstract class OnDeviceTtsWorker {
  bool get isRunning;
  String? get packId;

  /// 加载模型（同一配置重复调用不会重新加载）。
  Future<void> start(OnDeviceModelConfig config);

  /// 合成一句并写入 [outputPath]（WAV）。[isCancelled] 在排队期间被轮询。
  Future<OnDeviceSynthesis> synthesize({
    required String text,
    required int speaker,
    required String outputPath,
    double speed = 1.0,
    bool Function()? isCancelled,
  });

  /// 丢弃所有排队中的请求（正在合成的一句完成后结果被忽略）。
  void cancelQueued();

  Future<void> dispose();
}

OnDeviceTtsWorker createOnDeviceTtsWorker() => impl.createOnDeviceTtsWorker();

/// 当前平台能否运行端侧模型（Web 不支持）。
bool get onDeviceTtsPlatformSupported => impl.onDeviceTtsPlatformSupported;
