import 'dart:async';
import 'dart:collection';
import 'dart:io';
import 'dart:isolate';

import 'package:sherpa_onnx/sherpa_onnx.dart' as sherpa;

import 'ondevice_tts_worker.dart';

bool get onDeviceTtsPlatformSupported => true;

OnDeviceTtsWorker createOnDeviceTtsWorker() => NativeOnDeviceTtsWorker();

class _Job {
  _Job(this.id, this.message, this.isCancelled);

  final int id;
  final Map<String, Object> message;
  final bool Function()? isCancelled;
  final completer = Completer<OnDeviceSynthesis>();

  void fail(Object error) {
    if (!completer.isCompleted) completer.completeError(error);
  }
}

/// 一个后台 Isolate 及其端口。关闭请求在模型加载完成前到达时，
/// 等 Isolate 报告就绪后再让它释放原生内存并退出（不强杀，避免泄漏模型内存）。
class _WorkerHandle {
  _WorkerHandle(this.config) {
    _ready.future.ignore();
  }

  final OnDeviceModelConfig config;
  final ReceivePort _port = ReceivePort();
  final Completer<SendPort> _ready = Completer<SendPort>();
  SendPort? commands;
  bool _closing = false;
  void Function(Map<Object?, Object?> message)? onResult;
  void Function(OnDeviceTtsException error)? onDied;

  Future<void> spawn() async {
    _port.listen(_handle);
    await Isolate.spawn<List<Object?>>(
      _onDeviceTtsMain,
      [_port.sendPort, config.toMessage()],
      debugName: 'audiobook-tts',
      onError: _port.sendPort,
      onExit: _port.sendPort,
    );
    commands = await _ready.future.timeout(const Duration(minutes: 2));
  }

  void _handle(Object? message) {
    if (message is Map) {
      switch (message['type']) {
        case 'ready':
          final port = message['port'] as SendPort;
          if (_closing) port.send(const {'type': 'close'});
          if (!_ready.isCompleted) _ready.complete(port);
        case 'error':
          if (!_ready.isCompleted) {
            _ready.completeError(OnDeviceTtsException(
                '${message['message']}',
                fatal: true));
          }
        default:
          onResult?.call(message);
      }
      return;
    }
    final OnDeviceTtsException error;
    if (message is List) {
      // 未捕获的异常。
      error = OnDeviceTtsException(
          message.isEmpty ? 'worker crashed' : '${message.first}',
          fatal: true);
    } else {
      // onExit。
      _port.close();
      commands = null;
      error = const OnDeviceTtsException('worker exited', fatal: true);
    }
    if (!_ready.isCompleted) _ready.completeError(error);
    onDied?.call(error);
  }

  void close() {
    if (_closing) return;
    _closing = true;
    onResult = null;
    onDied = null;
    commands?.send(const {'type': 'close'});
  }
}

/// sherpa-onnx 在后台 Isolate 中推理；主 Isolate 保存队列，每次只发送一句，
/// 这样排队中的句子可以随时取消（例如用户跳句、暂停后改了语速）。
class NativeOnDeviceTtsWorker implements OnDeviceTtsWorker {
  _WorkerHandle? _handle;
  Future<void>? _starting;
  String? _signature;
  final Queue<_Job> _queue = Queue<_Job>();
  _Job? _active;
  int _nextId = 0;

  @override
  bool get isRunning => _handle?.commands != null;

  @override
  String? get packId => _handle?.config.packId;

  @override
  Future<void> start(OnDeviceModelConfig config) {
    final starting = _starting;
    if (starting != null && _signature == config.signature) return starting;
    _signature = config.signature;
    return _starting = _spawn(config);
  }

  Future<void> _spawn(OnDeviceModelConfig config) async {
    _closeHandle();
    final handle = _handle = _WorkerHandle(config)
      ..onResult = _onResult
      ..onDied = _onDied;
    try {
      await handle.spawn();
    } catch (error) {
      if (identical(_handle, handle)) _handle = null;
      handle.close();
      // 保留失败的 Future：同一配置不再反复加载坏模型，直到语音包被重装。
      throw error is OnDeviceTtsException
          ? error
          : OnDeviceTtsException('$error', fatal: true);
    }
  }

  void _onResult(Map<Object?, Object?> message) {
    final job = _active;
    if (job == null || job.id != message['id']) return;
    _active = null;
    if (message['type'] == 'done') {
      job.completer.complete(OnDeviceSynthesis(
        path: '${message['path']}',
        sampleRate: (message['sampleRate'] as int?) ?? 0,
        sampleCount: (message['samples'] as int?) ?? 0,
      ));
    } else {
      job.fail(OnDeviceTtsException('${message['message']}'));
    }
    _pump();
  }

  void _onDied(OnDeviceTtsException error) {
    _handle = null;
    _starting = null;
    _signature = null;
    _failAll(error);
  }

  @override
  Future<OnDeviceSynthesis> synthesize({
    required String text,
    required int speaker,
    required String outputPath,
    double speed = 1.0,
    bool Function()? isCancelled,
  }) {
    if (!isRunning) {
      return Future.error(const OnDeviceTtsException('worker not running'));
    }
    final job = _Job(
      ++_nextId,
      {
        'type': 'synthesize',
        'id': _nextId,
        'text': text,
        'sid': speaker,
        'speed': speed,
        'path': outputPath,
      },
      isCancelled,
    );
    _queue.add(job);
    _pump();
    return job.completer.future;
  }

  void _pump() {
    if (_active != null) return;
    final commands = _handle?.commands;
    if (commands == null) return;
    while (_queue.isNotEmpty) {
      final job = _queue.removeFirst();
      if (job.isCancelled?.call() ?? false) {
        job.fail(const OnDeviceTtsException.cancelled());
        continue;
      }
      _active = job;
      commands.send(job.message);
      return;
    }
  }

  @override
  void cancelQueued() {
    while (_queue.isNotEmpty) {
      _queue.removeFirst().fail(const OnDeviceTtsException.cancelled());
    }
  }

  void _failAll(Object error) {
    final active = _active;
    _active = null;
    active?.fail(error);
    while (_queue.isNotEmpty) {
      _queue.removeFirst().fail(error);
    }
  }

  void _closeHandle() {
    _failAll(const OnDeviceTtsException.cancelled());
    _handle?.close();
    _handle = null;
  }

  @override
  Future<void> dispose() async {
    _closeHandle();
    _starting = null;
    _signature = null;
  }
}

// ============================================================
// 后台 Isolate
// ============================================================

@pragma('vm:entry-point')
void _onDeviceTtsMain(List<Object?> args) {
  final main = args[0] as SendPort;
  final config = (args[1] as Map).cast<String, Object?>();
  sherpa.OfflineTts? tts;
  try {
    // 每个 Isolate 都要单独初始化 FFI 绑定。
    sherpa.initBindings();
    tts = sherpa.OfflineTts(_buildConfig(config));
  } catch (error) {
    main.send({'type': 'error', 'message': '$error'});
    return;
  }
  final commands = ReceivePort();
  main.send({
    'type': 'ready',
    'port': commands.sendPort,
    'sampleRate': tts.sampleRate,
  });
  commands.listen((message) {
    if (message is! Map) return;
    if (message['type'] == 'close') {
      tts?.free();
      tts = null;
      commands.close();
      return;
    }
    if (message['type'] != 'synthesize') return;
    final id = message['id'];
    try {
      final engine = tts;
      if (engine == null) throw StateError('closed');
      final audio = engine.generate(
        text: message['text'] as String,
        sid: message['sid'] as int,
        speed: (message['speed'] as num).toDouble(),
      );
      if (audio.samples.isEmpty || audio.sampleRate <= 0) {
        throw StateError('empty audio');
      }
      final path = message['path'] as String;
      File(path).parent.createSync(recursive: true);
      final ok = sherpa.writeWave(
        filename: path,
        samples: audio.samples,
        sampleRate: audio.sampleRate,
      );
      if (!ok) throw StateError('cannot write wave');
      main.send({
        'type': 'done',
        'id': id,
        'path': path,
        'sampleRate': audio.sampleRate,
        'samples': audio.samples.length,
      });
    } catch (error) {
      main.send({'type': 'failed', 'id': id, 'message': '$error'});
    }
  });
}

sherpa.OfflineTtsConfig _buildConfig(Map<String, Object?> config) {
  String value(String key) => (config[key] as String?) ?? '';
  final threads = (config['numThreads'] as int?) ?? 2;
  final model = switch (value('type')) {
    'kokoro' => sherpa.OfflineTtsModelConfig(
        kokoro: sherpa.OfflineTtsKokoroModelConfig(
          model: value('model'),
          voices: value('voices'),
          tokens: value('tokens'),
          lexicon: value('lexicon'),
        ),
        numThreads: threads,
      ),
    'matcha' => sherpa.OfflineTtsModelConfig(
        matcha: sherpa.OfflineTtsMatchaModelConfig(
          acousticModel: value('model'),
          vocoder: value('vocoder'),
          tokens: value('tokens'),
          lexicon: value('lexicon'),
        ),
        numThreads: threads,
      ),
    _ => sherpa.OfflineTtsModelConfig(
        vits: sherpa.OfflineTtsVitsModelConfig(
          model: value('model'),
          tokens: value('tokens'),
          lexicon: value('lexicon'),
        ),
        numThreads: threads,
      ),
  };
  return sherpa.OfflineTtsConfig(
    model: model,
    ruleFsts: value('ruleFsts'),
    maxNumSentences: 1,
  );
}
