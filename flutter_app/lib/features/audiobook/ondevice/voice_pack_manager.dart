import 'dart:async';
import 'dart:convert';
import 'dart:io';
import 'dart:math' as math;

import 'package:archive/archive_io.dart';
import 'package:crypto/crypto.dart';
import 'package:dio/dio.dart';
import 'package:flutter/foundation.dart';
import 'package:path_provider/path_provider.dart';
import 'package:shared_preferences/shared_preferences.dart';

import '../audiobook_casting.dart';
import 'ondevice_tts_worker.dart';
import 'voice_pack_catalog.dart';

// ============================================================
// 端侧语音包：下载（断点续传）→ SHA256 校验 → 解包 → 安装 / 导入 / 删除 / 试听。
// 校验与解包都在后台 Isolate 中进行，下载的压缩包安装完成后即删除。
// ============================================================

enum VoicePackPhase {
  idle,
  downloading,
  verifying,
  extracting,
  failed,
}

class VoicePackException implements Exception {
  const VoicePackException(this.message);

  final String message;

  @override
  String toString() => message;
}

/// 已安装的语音包。
class InstalledVoicePack {
  const InstalledVoicePack({
    required this.spec,
    required this.directory,
    required this.verified,
    required this.installedAt,
    required this.bytes,
    required this.config,
    required this.missing,
  });

  final VoicePackSpec spec;
  final String directory;

  /// 文件与官方发布的 SHA256 一致（手动导入的未知包为 false）。
  final bool verified;
  final DateTime installedAt;
  final int bytes;

  /// 模型文件齐全时可直接交给推理 Isolate；否则为 null。
  final OnDeviceModelConfig? config;

  /// 缺少的文件（例如 Matcha 的声码器）。
  final List<String> missing;

  bool get isReady => config != null;
}

/// 界面展示用的语音包条目（目录内置 + 手动导入）。
class VoicePackEntry {
  const VoicePackEntry({
    required this.spec,
    required this.builtin,
    this.installed,
    this.phase = VoicePackPhase.idle,
    this.received = 0,
    this.total = 0,
    this.error,
  });

  final VoicePackSpec spec;
  final bool builtin;
  final InstalledVoicePack? installed;
  final VoicePackPhase phase;
  final int received;
  final int total;
  final String? error;

  bool get busy =>
      phase == VoicePackPhase.downloading ||
      phase == VoicePackPhase.verifying ||
      phase == VoicePackPhase.extracting;

  double? get progress => total > 0 ? (received / total).clamp(0.0, 1.0) : null;
}

class _Task {
  _Task(this.total);

  final CancelToken cancel = CancelToken();
  VoicePackPhase phase = VoicePackPhase.downloading;
  int received = 0;
  int total;
}

// compute() 入口必须是顶层函数。
Future<String> _sha256OfFile(String path) async {
  final digest = await sha256.bind(File(path).openRead()).first;
  return digest.toString();
}

Future<void> _extractArchive(List<String> args) => extractFileToDisk(
      args[0],
      args[1],
      throwOnError: true,
      maxSize: 4 * 1024 * 1024 * 1024,
    );

class VoicePackManager extends ChangeNotifier {
  VoicePackManager({Future<Directory> Function()? root, Dio? dio})
      : _rootProvider = root,
        _dioOverride = dio;

  static final instance = VoicePackManager();

  static const _activeKey = 'audiobook_voice_pack_active_v1';
  static const _speakerPrefix = 'audiobook_voice_pack_speaker_v1::';
  static const _mirrorKey = 'audiobook_voice_pack_mirror_v1';
  static const _metaFile = 'pack.json';

  final Future<Directory> Function()? _rootProvider;
  final Dio? _dioOverride;
  Dio? _dio;

  Directory? _root;
  Future<void>? _loading;
  final Map<String, InstalledVoicePack> _installed = {};
  final Map<String, _Task> _tasks = {};
  final Map<String, String> _errors = {};
  final Map<String, int> _speakers = {};
  String? _activeId;
  String _mirror = '';
  DateTime _lastNotify = DateTime.fromMillisecondsSinceEpoch(0);

  OnDeviceTtsWorker? _worker;
  int _workerUsers = 0;
  Timer? _workerIdle;

  bool get supported => !kIsWeb && onDeviceTtsPlatformSupported;

  Dio get _http => _dio ??= _dioOverride ??
      Dio(BaseOptions(
        connectTimeout: const Duration(seconds: 20),
        receiveTimeout: const Duration(seconds: 60),
      ));

  /// 可选的下载加速前缀（例如 GitHub 代理）；SHA256 校验保证文件未被篡改。
  String get mirror => _mirror;

  String? get activeId => _activeId;

  Future<Directory> _rootDir() async {
    final cached = _root;
    if (cached != null) return cached;
    final base = await (_rootProvider ?? getApplicationSupportDirectory)();
    final dir = _rootProvider == null
        ? Directory('${base.path}/voice_packs')
        : base;
    await dir.create(recursive: true);
    return _root = dir;
  }

  Future<void> ensureLoaded() => _loading ??= _load();

  Future<void> _load() async {
    if (!supported) return;
    try {
      final prefs = await SharedPreferences.getInstance();
      _activeId = prefs.getString(_activeKey);
      _mirror = prefs.getString(_mirrorKey) ?? '';
      for (final key in prefs.getKeys()) {
        if (!key.startsWith(_speakerPrefix)) continue;
        final value = prefs.getInt(key);
        if (value != null) _speakers[key.substring(_speakerPrefix.length)] = value;
      }
    } catch (_) {}
    try {
      final root = await _rootDir();
      await for (final entity in root.list()) {
        if (entity is! Directory) continue;
        final name = entity.uri.pathSegments
            .lastWhere((segment) => segment.isNotEmpty, orElse: () => '');
        if (name.startsWith('.')) {
          // 上次中断的解包目录。
          if (name == '.staging') {
            unawaited(entity.delete(recursive: true).catchError((_) => entity));
          }
          continue;
        }
        final pack = await _readInstalled(entity);
        if (pack != null) _installed[pack.spec.id] = pack;
      }
    } catch (error) {
      debugPrint('[VoicePack] load failed: $error');
    }
    notifyListeners();
  }

  Future<InstalledVoicePack?> _readInstalled(Directory dir) async {
    try {
      final meta = File('${dir.path}/$_metaFile');
      if (!await meta.exists()) return null;
      final json = jsonDecode(await meta.readAsString());
      if (json is! Map) return null;
      final map = json.map((key, value) => MapEntry('$key', value));
      final rawSpec = map['spec'];
      if (rawSpec is! Map) return null;
      var spec = VoicePackSpec.fromJson(
          rawSpec.map((key, value) => MapEntry('$key', value)));
      // 内置包以当前目录为准（说话人表、名称可能随版本更新）。
      spec = builtinVoicePack(spec.id) ?? spec;
      return _describe(
        spec,
        dir.path,
        verified: map['verified'] == true,
        installedAt:
            DateTime.tryParse('${map['installedAt'] ?? ''}') ?? DateTime.now(),
        bytes: (map['bytes'] as num?)?.toInt() ?? 0,
      );
    } catch (error) {
      debugPrint('[VoicePack] invalid pack at ${dir.path}: $error');
      return null;
    }
  }

  // ─── 查询 ───

  List<VoicePackEntry> get entries {
    final result = <VoicePackEntry>[];
    VoicePackEntry entry(VoicePackSpec spec, bool builtin) {
      final task = _tasks[spec.id];
      return VoicePackEntry(
        spec: spec,
        builtin: builtin,
        installed: _installed[spec.id],
        phase: task?.phase ??
            (_errors.containsKey(spec.id)
                ? VoicePackPhase.failed
                : VoicePackPhase.idle),
        received: task?.received ?? 0,
        total: task?.total ?? spec.totalBytes,
        error: _errors[spec.id],
      );
    }

    for (final spec in builtinVoicePacks) {
      result.add(entry(spec, true));
    }
    for (final pack in _installed.values) {
      if (builtinVoicePack(pack.spec.id) == null) {
        result.add(entry(pack.spec, false));
      }
    }
    return result;
  }

  InstalledVoicePack? installed(String id) => _installed[id];

  /// 当前用于听书的语音包：用户选定的；未选定时取第一个可用的。
  InstalledVoicePack? get activePack {
    final ready = [
      for (final spec in builtinVoicePacks)
        if (_installed[spec.id]?.isReady ?? false) _installed[spec.id]!,
      for (final pack in _installed.values)
        if (pack.isReady && builtinVoicePack(pack.spec.id) == null) pack,
    ];
    final active = _activeId;
    if (active != null) {
      final chosen = ready.where((pack) => pack.spec.id == active).firstOrNull;
      if (chosen != null) return chosen;
    }
    return ready.firstOrNull;
  }

  bool get hasReadyPack => activePack != null;

  int? narratorSpeaker(String id) => _speakers[id];

  // ─── 设置 ───

  Future<void> setActive(String id) async {
    _activeId = id;
    notifyListeners();
    try {
      final prefs = await SharedPreferences.getInstance();
      await prefs.setString(_activeKey, id);
    } catch (_) {}
  }

  Future<void> setNarratorSpeaker(String id, int? speaker) async {
    if (speaker == null) {
      _speakers.remove(id);
    } else {
      _speakers[id] = speaker;
    }
    notifyListeners();
    try {
      final prefs = await SharedPreferences.getInstance();
      if (speaker == null) {
        await prefs.remove('$_speakerPrefix$id');
      } else {
        await prefs.setInt('$_speakerPrefix$id', speaker);
      }
    } catch (_) {}
  }

  Future<void> setMirror(String value) async {
    final trimmed = value.trim();
    if (trimmed.isNotEmpty && !trimmed.startsWith('https://')) {
      throw const VoicePackException('加速地址必须以 https:// 开头');
    }
    _mirror = trimmed;
    notifyListeners();
    final prefs = await SharedPreferences.getInstance();
    if (trimmed.isEmpty) {
      await prefs.remove(_mirrorKey);
    } else {
      await prefs.setString(_mirrorKey, trimmed);
    }
  }

  String _resolveUrl(String url) {
    final mirror = _mirror;
    if (mirror.isEmpty) return url;
    return mirror.contains('{url}')
        ? mirror.replaceAll('{url}', url)
        : '$mirror$url';
  }

  // ─── 下载与安装 ───

  /// 下载内置语音包；已安装但缺少文件（如声码器）时只补全缺少的部分。
  Future<void> download(String id) async {
    await ensureLoaded();
    final spec = builtinVoicePack(id);
    if (spec == null) throw const VoicePackException('未知的语音包');
    if (_tasks.containsKey(id)) return;
    final installed = _installed[id];
    final needed = [
      for (final download in spec.downloads)
        if (installed == null ||
            (download.fileName != null &&
                !File('${installed.directory}/${download.fileName}')
                    .existsSync()))
          download,
    ];
    if (needed.isEmpty) return;
    final task = _tasks[id] =
        _Task(needed.fold(0, (sum, item) => sum + item.sizeBytes));
    _errors.remove(id);
    notifyListeners();
    try {
      final root = await _rootDir();
      final downloads = Directory('${root.path}/.downloads');
      await downloads.create(recursive: true);
      final files = <VoicePackDownload, File>{};
      var done = 0;
      for (final item in needed) {
        final file = File('${downloads.path}/${item.fileName ?? item.archiveName}');
        await _fetch(item, file, task, done);
        done += item.sizeBytes;
        files[item] = file;
      }
      task.phase = VoicePackPhase.verifying;
      task.received = 0;
      _notify(force: true);
      for (final entry in files.entries) {
        await _verify(entry.value, entry.key.sha256);
        if (task.cancel.isCancelled) throw const VoicePackException('已取消');
      }
      task.phase = VoicePackPhase.extracting;
      _notify(force: true);
      if (installed == null) {
        await _install(spec, files, verified: true);
      } else {
        for (final entry in files.entries) {
          await entry.value
              .copy('${installed.directory}/${entry.key.fileName}');
        }
        await _refresh(id);
      }
      for (final file in files.values) {
        unawaited(file.delete().then((_) {}, onError: (_) {}));
      }
    } catch (error) {
      if (error is DioException && CancelToken.isCancel(error)) {
        // 暂停：保留 .part 以便断点续传。
      } else {
        _errors[id] = _describeError(error);
        debugPrint('[VoicePack] install $id failed: $error');
      }
    } finally {
      _tasks.remove(id);
      _notify(force: true);
    }
  }

  void cancel(String id) {
    _tasks[id]?.cancel.cancel('user');
  }

  Future<void> _fetch(
      VoicePackDownload item, File target, _Task task, int base) async {
    if (await target.exists() && await target.length() == item.sizeBytes) {
      task.received = base + item.sizeBytes;
      return;
    }
    final part = File('${target.path}.part');
    var offset = await part.exists() ? await part.length() : 0;
    if (item.sizeBytes > 0 && offset > item.sizeBytes) {
      await part.delete();
      offset = 0;
    }
    if (item.sizeBytes > 0 && offset == item.sizeBytes) {
      await part.rename(target.path);
      task.received = base + item.sizeBytes;
      return;
    }
    final response = await _http.get<ResponseBody>(
      _resolveUrl(item.url),
      cancelToken: task.cancel,
      options: Options(
        responseType: ResponseType.stream,
        followRedirects: true,
        headers: offset > 0 ? {'Range': 'bytes=$offset-'} : null,
      ),
    );
    if (offset > 0 && response.statusCode != 206) {
      // 服务器不支持续传：从头下载。
      offset = 0;
    }
    final sink =
        part.openWrite(mode: offset > 0 ? FileMode.append : FileMode.write);
    var received = offset;
    try {
      await for (final chunk in response.data!.stream) {
        sink.add(chunk);
        received += chunk.length;
        task.received = base + received;
        _notify();
      }
      await sink.flush();
    } finally {
      await sink.close();
    }
    if (item.sizeBytes > 0 && received != item.sizeBytes) {
      throw VoicePackException(
          '下载不完整（$received / ${item.sizeBytes} 字节），请重试');
    }
    await part.rename(target.path);
  }

  Future<void> _verify(File file, String expected) async {
    final actual = await compute(_sha256OfFile, file.path);
    if (actual != expected.toLowerCase()) {
      await file.delete();
      throw const VoicePackException('文件校验失败（SHA256 不一致），已删除，请重新下载');
    }
  }

  /// 解包并安装：先解到临时目录，校验文件齐全后再原子地移到正式目录。
  Future<InstalledVoicePack> _install(
    VoicePackSpec spec,
    Map<VoicePackDownload, File> files, {
    required bool verified,
  }) async {
    final root = await _rootDir();
    final staging = Directory(
        '${root.path}/.staging/${spec.id}-${DateTime.now().microsecondsSinceEpoch}');
    await staging.create(recursive: true);
    try {
      final archives = files.entries.where((entry) => entry.key.isArchive);
      for (final entry in archives) {
        await compute(_extractArchive, [entry.value.path, staging.path]);
      }
      final modelRoot = await _findModelRoot(staging, spec.rootDir);
      for (final entry in files.entries) {
        if (entry.key.isArchive) continue;
        await entry.value
            .copy('${modelRoot.path}/${entry.key.fileName ?? entry.key.archiveName}');
      }
      // 之前单独导入/下载过的声码器。
      for (final item in spec.downloads) {
        final name = item.fileName;
        if (name == null || File('${modelRoot.path}/$name').existsSync()) {
          continue;
        }
        final cached = File('${root.path}/.downloads/$name');
        if (await cached.exists() &&
            await compute(_sha256OfFile, cached.path) == item.sha256) {
          await cached.copy('${modelRoot.path}/$name');
        }
      }
      final probe = _describe(spec, modelRoot.path,
          verified: verified, installedAt: DateTime.now(), bytes: 0);
      if (probe.config == null && probe.missing.any(_isCoreFile)) {
        throw VoicePackException('语音包内容不完整：缺少 ${probe.missing.join('、')}');
      }
      final bytes = await _directorySize(modelRoot);
      final target = Directory('${root.path}/${spec.id}');
      await _releaseWorkerFor(spec.id);
      if (await target.exists()) await target.delete(recursive: true);
      await modelRoot.rename(target.path);
      await File('${target.path}/$_metaFile').writeAsString(jsonEncode({
        'spec': spec.toJson(),
        'verified': verified,
        'installedAt': DateTime.now().toIso8601String(),
        'bytes': bytes,
      }));
      final pack = _describe(spec, target.path,
          verified: verified, installedAt: DateTime.now(), bytes: bytes);
      _installed[spec.id] = pack;
      if (_activeId == null || !(_installed[_activeId]?.isReady ?? false)) {
        if (pack.isReady) await setActive(spec.id);
      }
      return pack;
    } finally {
      if (await staging.exists()) {
        await staging.delete(recursive: true).catchError((_) => staging);
      }
    }
  }

  static bool _isCoreFile(String name) =>
      !name.contains('hifigan') && !name.contains('vocos');

  Future<Directory> _findModelRoot(Directory staging, String rootDir) async {
    if (rootDir.isNotEmpty) {
      final named = Directory('${staging.path}/$rootDir');
      if (await named.exists()) return named;
    }
    if (await File('${staging.path}/tokens.txt').exists()) return staging;
    final children = [
      await for (final entity in staging.list())
        if (entity is Directory) entity,
    ];
    for (final child in children) {
      if (await File('${child.path}/tokens.txt').exists()) return child;
    }
    throw const VoicePackException('压缩包中没有找到 tokens.txt，无法识别为语音包');
  }

  Future<void> _refresh(String id) async {
    final current = _installed[id];
    if (current == null) return;
    final refreshed = await _readInstalled(Directory(current.directory));
    if (refreshed != null) _installed[id] = refreshed;
    await _releaseWorkerFor(id);
  }

  static Future<int> _directorySize(Directory dir) async {
    var total = 0;
    await for (final entity in dir.list(recursive: true, followLinks: false)) {
      if (entity is File) total += await entity.length();
    }
    return total;
  }

  /// 根据目录内容解析出推理配置；缺文件时 config 为 null 并列出缺少的文件。
  InstalledVoicePack _describe(
    VoicePackSpec spec,
    String dir, {
    required bool verified,
    required DateTime installedAt,
    required int bytes,
  }) {
    final names = <String>[];
    try {
      for (final entity in Directory(dir).listSync()) {
        if (entity is File) names.add(entity.uri.pathSegments.last);
      }
    } catch (_) {}
    names.sort();
    final missing = <String>[];
    String path(String name) => '$dir/$name';
    String? existing(String name) => names.contains(name) ? path(name) : null;

    String? model;
    if (spec.files.model.isNotEmpty) {
      model = existing(spec.files.model);
      if (model == null) missing.add(spec.files.model);
    } else {
      final candidates = names
          .where((name) =>
              name.endsWith('.onnx') && _isCoreFile(name))
          .toList();
      String? pick(String name) =>
          candidates.contains(name) ? path(name) : null;
      model = pick('model.int8.onnx') ??
          pick('model.onnx') ??
          (candidates.isEmpty ? null : path(candidates.first));
      if (model == null) missing.add('*.onnx');
    }
    final tokensName = spec.files.tokens.isEmpty ? 'tokens.txt' : spec.files.tokens;
    final tokens = existing(tokensName);
    if (tokens == null) missing.add(tokensName);

    var voices = '';
    if (spec.type == VoicePackModelType.kokoro) {
      final name = spec.files.voices.isEmpty ? 'voices.bin' : spec.files.voices;
      voices = existing(name) ?? '';
      if (voices.isEmpty) missing.add(name);
    }
    var vocoder = '';
    if (spec.type == VoicePackModelType.matcha) {
      final name = spec.files.vocoder.isNotEmpty
          ? spec.files.vocoder
          : names.firstWhere(
              (name) => name.endsWith('.onnx') && !_isCoreFile(name),
              orElse: () => 'hifigan_v2.onnx');
      vocoder = existing(name) ?? '';
      if (vocoder.isEmpty) missing.add(name);
    }

    List<String> pickAll(List<String> wanted, bool Function(String) auto) =>
        wanted.isNotEmpty
            ? [for (final name in wanted) if (names.contains(name)) path(name)]
            : [for (final name in names) if (auto(name)) path(name)];
    final lexicon = pickAll(spec.files.lexicon,
        (name) => name.startsWith('lexicon') && name.endsWith('.txt'));
    final fsts = pickAll(spec.files.ruleFsts, (name) => name.endsWith('.fst'));

    final ready = missing.isEmpty && model != null && tokens != null;
    final threads = kIsWeb
        ? 1
        : math.min(4, math.max(1, Platform.numberOfProcessors ~/ 2));
    return InstalledVoicePack(
      spec: spec,
      directory: dir,
      verified: verified,
      installedAt: installedAt,
      bytes: bytes,
      missing: missing,
      config: ready
          ? OnDeviceModelConfig(
              packId: spec.id,
              type: spec.type.name,
              model: model,
              tokens: tokens,
              voices: voices,
              vocoder: vocoder,
              lexicon: lexicon.join(','),
              ruleFsts: fsts.join(','),
              numThreads: threads,
            )
          : null,
    );
  }

  // ─── 导入 ───

  /// 手动导入 .tar.bz2 / .zip 语音包，或单独的声码器 .onnx 文件。
  /// 文件名与内置目录一致且 SHA256 吻合时视为已校验，否则作为「未校验」的自定义包安装。
  Future<InstalledVoicePack> importFile(String filePath) async {
    await ensureLoaded();
    final name = filePath.split(RegExp(r'[\\/]')).last;
    final lower = name.toLowerCase();
    final file = File(filePath);
    if (!await file.exists()) throw const VoicePackException('找不到该文件');
    final key = 'import:$name';
    _tasks[key] = _Task(await file.length())..phase = VoicePackPhase.verifying;
    _notify(force: true);
    try {
      final hash = await compute(_sha256OfFile, filePath);
      if (lower.endsWith('.onnx')) return await _importSingleFile(name, file, hash);
      if (!(lower.endsWith('.tar.bz2') ||
          lower.endsWith('.tbz2') ||
          lower.endsWith('.tar.gz') ||
          lower.endsWith('.tgz') ||
          lower.endsWith('.zip'))) {
        throw const VoicePackException('仅支持 .tar.bz2 / .zip 语音包或 .onnx 声码器');
      }
      _tasks[key]!.phase = VoicePackPhase.extracting;
      _notify(force: true);
      final builtin = builtinVoicePackForArchive(name);
      final download = builtin?.downloads
          .where((item) => item.archiveName == name)
          .firstOrNull;
      if (builtin != null && download != null && download.sha256 == hash) {
        return await _install(builtin, {download: file}, verified: true);
      }
      return await _installCustom(name, file, hash);
    } finally {
      _tasks.remove(key);
      _notify(force: true);
    }
  }

  Future<InstalledVoicePack> _importSingleFile(
      String name, File file, String hash) async {
    for (final spec in builtinVoicePacks) {
      for (final item in spec.downloads) {
        if (item.fileName == null || item.sha256 != hash) continue;
        final installed = _installed[spec.id];
        final root = await _rootDir();
        final cache = Directory('${root.path}/.downloads');
        await cache.create(recursive: true);
        await file.copy('${cache.path}/${item.fileName}');
        if (installed != null) {
          await file.copy('${installed.directory}/${item.fileName}');
          await _refresh(spec.id);
          notifyListeners();
          return _installed[spec.id]!;
        }
        throw VoicePackException(
            '已保存 ${item.fileName}，导入「${spec.name}」压缩包后自动启用');
      }
    }
    throw const VoicePackException('无法识别该 .onnx 文件（SHA256 与内置声码器不一致）');
  }

  Future<InstalledVoicePack> _installCustom(
      String name, File archive, String hash) async {
    final root = await _rootDir();
    final probeDir = Directory(
        '${root.path}/.staging/probe-${DateTime.now().microsecondsSinceEpoch}');
    await probeDir.create(recursive: true);
    try {
      await compute(_extractArchive, [archive.path, probeDir.path]);
      final modelRoot = await _findModelRoot(probeDir, '');
      final names = [
        await for (final entity in modelRoot.list())
          if (entity is File) entity.uri.pathSegments.last,
      ];
      final type = names.contains('voices.bin')
          ? VoicePackModelType.kokoro
          : names.any((item) => item.startsWith('model-steps'))
              ? VoicePackModelType.matcha
              : VoicePackModelType.vits;
      final base = name
          .replaceAll(RegExp(r'\.(tar\.bz2|tbz2|tar\.gz|tgz|zip)$',
              caseSensitive: false), '')
          .replaceAll(RegExp(r'[^A-Za-z0-9_.-]'), '_');
      final id = 'custom-$base-${hash.substring(0, 8)}';
      final spec = VoicePackSpec(
        id: id,
        name: base,
        description: '手动导入（未校验）',
        type: type,
        downloads: const [],
        rootDir: '',
        files: const VoicePackFiles(),
        languages: const ['zh'],
        sampleRate: 0,
        speakers: const OnDeviceSpeakerMap(),
      );
      // 直接安装已解包的目录，避免二次解压。
      final target = Directory('${root.path}/$id');
      await _releaseWorkerFor(id);
      if (await target.exists()) await target.delete(recursive: true);
      final probe = _describe(spec, modelRoot.path,
          verified: false, installedAt: DateTime.now(), bytes: 0);
      if (probe.config == null && probe.missing.any(_isCoreFile)) {
        throw VoicePackException('无法识别的语音包：缺少 ${probe.missing.join('、')}');
      }
      final bytes = await _directorySize(modelRoot);
      await modelRoot.rename(target.path);
      await File('${target.path}/$_metaFile').writeAsString(jsonEncode({
        'spec': spec.toJson(),
        'verified': false,
        'installedAt': DateTime.now().toIso8601String(),
        'bytes': bytes,
      }));
      final pack = _describe(spec, target.path,
          verified: false, installedAt: DateTime.now(), bytes: bytes);
      _installed[id] = pack;
      if (activePack == null && pack.isReady) await setActive(id);
      return pack;
    } finally {
      if (await probeDir.exists()) {
        await probeDir.delete(recursive: true).catchError((_) => probeDir);
      }
    }
  }

  // ─── 删除 ───

  Future<void> delete(String id) async {
    await ensureLoaded();
    cancel(id);
    await _releaseWorkerFor(id);
    final pack = _installed.remove(id);
    _errors.remove(id);
    if (pack != null) {
      final dir = Directory(pack.directory);
      if (await dir.exists()) await dir.delete(recursive: true);
    }
    // 同时清理未完成的下载。
    final spec = builtinVoicePack(id);
    if (spec != null) {
      final root = await _rootDir();
      for (final item in spec.downloads) {
        for (final suffix in ['', '.part']) {
          final file = File(
              '${root.path}/.downloads/${item.fileName ?? item.archiveName}$suffix');
          if (await file.exists()) await file.delete();
        }
      }
    }
    if (_activeId == id) {
      _activeId = null;
      try {
        final prefs = await SharedPreferences.getInstance();
        await prefs.remove(_activeKey);
      } catch (_) {}
    }
    notifyListeners();
  }

  /// 未完成下载占用的字节（.part）。
  Future<int> partialBytes(String id) async {
    final spec = builtinVoicePack(id);
    if (spec == null || kIsWeb) return 0;
    final root = await _rootDir();
    var total = 0;
    for (final item in spec.downloads) {
      final file =
          File('${root.path}/.downloads/${item.fileName ?? item.archiveName}.part');
      if (await file.exists()) total += await file.length();
    }
    return total;
  }

  // ─── 推理 Isolate（引擎与试听共用一个，空闲 2 分钟后释放模型内存） ───

  Future<OnDeviceTtsWorker> acquireWorker(InstalledVoicePack pack) async {
    final config = pack.config;
    if (config == null) {
      throw OnDeviceTtsException('缺少 ${pack.missing.join('、')}', fatal: true);
    }
    _workerIdle?.cancel();
    _workerUsers++;
    final worker = _worker ??= createOnDeviceTtsWorker();
    try {
      await worker.start(config);
      return worker;
    } catch (_) {
      releaseWorker();
      rethrow;
    }
  }

  void releaseWorker() {
    if (_workerUsers > 0) _workerUsers--;
    if (_workerUsers > 0) return;
    _workerIdle?.cancel();
    _workerIdle = Timer(const Duration(minutes: 2), () {
      if (_workerUsers > 0) return;
      final worker = _worker;
      _worker = null;
      unawaited(worker?.dispose());
    });
  }

  Future<void> _releaseWorkerFor(String id) async {
    final worker = _worker;
    if (worker == null || worker.packId != id) return;
    _worker = null;
    await worker.dispose();
  }

  /// 合成一段试听音频（WAV），返回文件路径。
  Future<String> synthesizePreview(String id, {int? speaker}) async {
    final pack = _installed[id];
    if (pack == null) throw const VoicePackException('语音包未安装');
    final worker = await acquireWorker(pack);
    try {
      final dir = await getTemporaryDirectory();
      final sid = speaker ?? narratorSpeaker(id) ?? pack.spec.speakers.narrator.first;
      final text = pack.spec.languages.contains('en')
          ? '你好，这是离线语音试听。夜深了，窗外的雨轻轻敲着玻璃。Have a nice day.'
          : '你好，这是离线语音试听。夜深了，窗外的雨轻轻敲着玻璃。';
      final result = await worker.synthesize(
        text: text,
        speaker: sid,
        outputPath:
            '${dir.path}/voice_pack_preview/${id}_${sid}_${DateTime.now().millisecondsSinceEpoch}.wav',
      );
      return result.path;
    } finally {
      releaseWorker();
    }
  }

  // ─── 杂项 ───

  void _notify({bool force = false}) {
    final now = DateTime.now();
    if (!force && now.difference(_lastNotify).inMilliseconds < 250) return;
    _lastNotify = now;
    notifyListeners();
  }

  static String _describeError(Object error) {
    if (error is VoicePackException) return error.message;
    if (error is DioException) {
      if (error.response != null) {
        return '下载失败（HTTP ${error.response!.statusCode}），可稍后重试或配置下载加速';
      }
      return '网络连接失败，可稍后重试、配置下载加速或手动导入';
    }
    if (error is FileSystemException) {
      return '存储空间不足或无法写入（${error.osError?.message ?? error.message}）';
    }
    return '$error';
  }

  bool isImporting() => _tasks.keys.any((key) => key.startsWith('import:'));
}
