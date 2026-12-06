import 'ondevice_tts_worker.dart';

bool get onDeviceTtsPlatformSupported => false;

OnDeviceTtsWorker createOnDeviceTtsWorker() => _UnsupportedWorker();

class _UnsupportedWorker implements OnDeviceTtsWorker {
  @override
  bool get isRunning => false;

  @override
  String? get packId => null;

  @override
  Future<void> start(OnDeviceModelConfig config) async {
    throw const OnDeviceTtsException('unsupported platform', fatal: true);
  }

  @override
  Future<OnDeviceSynthesis> synthesize({
    required String text,
    required int speaker,
    required String outputPath,
    double speed = 1.0,
    bool Function()? isCancelled,
  }) async {
    throw const OnDeviceTtsException('unsupported platform', fatal: true);
  }

  @override
  void cancelQueued() {}

  @override
  Future<void> dispose() async {}
}
