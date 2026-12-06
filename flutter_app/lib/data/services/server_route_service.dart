import 'dart:async';

import 'package:cookie_jar/cookie_jar.dart';
import 'package:dio/dio.dart';

import '../api/http_client_tuning.dart';

enum ServerRouteMode { automatic, primary, backup }

enum ServerRouteVerification {
  notConfigured,
  unverified,
  verified,
  mismatch,
  authenticationRequired,
  authenticationFailed,
  deferred,
  unavailable,
}

String normalizeServerUrl(String value) =>
    value.trim().replaceFirst(RegExp(r'/+$'), '');

String? validateServerUrl(String value, {bool optional = false}) {
  if (value.trim().isEmpty) return optional ? null : '请输入服务器地址';
  final uri = Uri.tryParse(value.trim());
  if (uri == null || !['http', 'https'].contains(uri.scheme)) {
    return '地址必须以 http:// 或 https:// 开头';
  }
  if (uri.host.isEmpty ||
      uri.userInfo.isNotEmpty ||
      uri.hasQuery ||
      uri.hasFragment) {
    return '地址格式不正确，请勿包含账号、查询参数或片段';
  }
  return null;
}

class ServerRouteConfig {
  final String primaryUrl;
  final String backupUrl;
  final ServerRouteMode mode;

  const ServerRouteConfig({
    required this.primaryUrl,
    this.backupUrl = '',
    this.mode = ServerRouteMode.automatic,
  });

  List<String> get urls => [primaryUrl, if (backupUrl.isNotEmpty) backupUrl];

  String canonicalUrl(String url) {
    final normalized = normalizeServerUrl(url);
    return urls.contains(normalized) ? primaryUrl : normalized;
  }

  Map<String, dynamic> toJson() => {
        'primaryUrl': primaryUrl,
        'backupUrl': backupUrl,
        'mode': mode.name,
      };

  factory ServerRouteConfig.fromJson(Map<String, dynamic> json) {
    final primary = normalizeServerUrl(json['primaryUrl'] as String);
    final backup = normalizeServerUrl(json['backupUrl'] as String? ?? '');
    return ServerRouteConfig(
      primaryUrl: primary,
      backupUrl: backup == primary ? '' : backup,
      mode: ServerRouteMode.values.firstWhere(
        (mode) => mode.name == json['mode'],
        orElse: () => ServerRouteMode.automatic,
      ),
    );
  }
}

/// Null latency means unreachable. Measurements always use real HTTP requests.
class ServerRouteSelection {
  final String? selectedUrl;
  final Map<String, double?> latencies;
  final ServerRouteVerification verification;

  const ServerRouteSelection(
      this.selectedUrl, this.latencies, this.verification);
}

/// Matches NowenReaderLite: concurrent probes, 20 ms / 20% hysteresis and a
/// 30-second cooldown. A failed current route bypasses the cooldown.
Future<ServerRouteSelection> selectServerRoute({
  required ServerRouteConfig config,
  required String currentUrl,
  required ServerRouteVerification verification,
  required Future<double?> Function(String) measure,
  required Future<ServerRouteVerification> Function() verifyPair,
  bool allowsLatencySwitch = true,
  bool forceVerification = false,
}) async {
  final measured = await Future.wait(config.urls.map(measure));
  final latencies = <String, double?>{
    for (var i = 0; i < config.urls.length; i++)
      config.urls[i]:
          measured[i] != null && measured[i]!.isFinite && measured[i]! >= 0
              ? measured[i]
              : null,
  };
  var identity = verification;
  if (config.backupUrl.isNotEmpty &&
      latencies.values.every((ms) => ms != null) &&
      (forceVerification ||
          (identity != ServerRouteVerification.verified &&
              identity != ServerRouteVerification.mismatch))) {
    identity = await verifyPair();
  }
  final reachable = config.urls.where((url) => latencies[url] != null).toList();
  String? selected;
  if (config.mode != ServerRouteMode.automatic) {
    final target = config.mode == ServerRouteMode.primary
        ? config.primaryUrl
        : config.backupUrl;
    selected = latencies[target] != null ? target : null;
  } else if (identity == ServerRouteVerification.mismatch) {
    selected = latencies[config.primaryUrl] != null ? config.primaryUrl : null;
  } else if (reachable.isNotEmpty) {
    final current = reachable.contains(currentUrl) ? currentUrl : null;
    if (identity == ServerRouteVerification.verified) {
      final fastest =
          reachable.reduce((a, b) => latencies[a]! <= latencies[b]! ? a : b);
      if (current == null) {
        selected = fastest;
      } else {
        final improvement = latencies[current]! - latencies[fastest]!;
        selected = allowsLatencySwitch &&
                improvement >= 20 &&
                improvement >= latencies[current]! * 0.2
            ? fastest
            : current;
      }
    } else {
      selected = current ?? reachable.first;
    }
  }
  return ServerRouteSelection(selected, latencies, identity);
}

class ServerRouteService {
  final CookieJar cookieJar;
  final Dio probeDio;
  final Dio verificationDio;
  final bool _ownsProbeDio;
  final Set<String> _warmedUrls = <String>{};

  ServerRouteService(this.cookieJar, {Dio? probeDio, Dio? verificationDio})
      : _ownsProbeDio = probeDio == null,
        probeDio = probeDio ?? _createDefaultDio(const Duration(seconds: 2)),
        verificationDio =
            verificationDio ?? _createDefaultDio(const Duration(seconds: 6));

  static Dio _createDefaultDio(Duration connectTimeout) {
    final dio = Dio(BaseOptions(
      connectTimeout: connectTimeout,
      persistentConnection: true,
    ));
    tuneDioHttpClient(
      dio,
      idleTimeout: const Duration(seconds: 60),
      connectionTimeout: connectTimeout,
      maxConnectionsPerHost: 4,
    );
    return dio;
  }

  Future<double?> measure(String baseUrl) async {
    if (validateServerUrl(baseUrl) != null) return null;
    // 优先使用轻量无鉴权的 HEAD /api/health，保留 HTTP Keep-Alive 连接复用，
    // 避免并发双请求取消时撕毁底层 TCP Socket 导致每次测速都重新握手。
    Future<({double? latencyMs, bool shouldFallback})> probe(
      String path,
      String method,
    ) async {
      final watch = Stopwatch()..start();
      try {
        final response = await probeDio
            .request<dynamic>(
              '$baseUrl/api$path',
              options: Options(
                method: method,
                sendTimeout: const Duration(seconds: 2),
                receiveTimeout: const Duration(seconds: 2),
                followRedirects: false,
                persistentConnection: true,
                validateStatus: (_) => true,
                headers: {
                  'Accept': 'application/json',
                  'Cache-Control': 'no-cache',
                },
              ),
            )
            .timeout(const Duration(seconds: 2));
        final status = response.statusCode ?? 0;
        if ((status >= 200 && status < 300) ||
            (method == 'GET' && (status == 401 || status == 403))) {
          return (
            latencyMs: watch.elapsedMicroseconds / 1000,
            shouldFallback: false,
          );
        }
        // 老版本服务端可能未暴露 HEAD /api/health，仅在返回 404/405/501 等状态时回退到 /auth/me。
        return (
          latencyMs: null,
          shouldFallback: status == 404 || status == 405 || status == 501
        );
      } catch (_) {
        // 连接超时或网络不可达直接判定不可达，不再额外等待 2 秒。
        return (latencyMs: null, shouldFallback: false);
      }
    }

    final health = await probe('/health', 'HEAD');
    if (health.latencyMs != null) {
      // 首次建连包含冷 TCP/TLS 握手和冷启动抖动；若耗时偏高，在刚建好的 Keep-Alive
      // 连接上立即采样一次稳态往返延迟，避免刚打开 App 就把一次性握手耗时当成链路延迟。
      if (_ownsProbeDio &&
          _warmedUrls.add(baseUrl) &&
          health.latencyMs! > 100) {
        final warm = await probe('/health', 'HEAD');
        if (warm.latencyMs != null) return warm.latencyMs;
      }
      return health.latencyMs;
    }
    if (!health.shouldFallback) return null;
    final auth = await probe('/auth/me', 'GET');
    return auth.latencyMs;
  }

  Future<ServerRouteVerification> verify(ServerRouteConfig config) async {
    if (config.backupUrl.isEmpty) return ServerRouteVerification.notConfigured;
    // Compare both endpoints with the SAME session, as on iOS. A diagnostic
    // request must never trigger global logout or follow a credential redirect.
    List<Cookie> session = [];
    for (final url in config.urls) {
      session = (await cookieJar.loadForRequest(Uri.parse('$url/api/auth/me')))
          .where((cookie) => cookie.name == 'nowen_session')
          .toList();
      if (session.isNotEmpty) break;
    }
    if (session.isEmpty) return ServerRouteVerification.authenticationRequired;
    final header = session.map((c) => '${c.name}=${c.value}').join('; ');
    try {
      final fingerprints = await Future.wait(config.urls.map((url) async {
        final responses = await Future.wait([
          for (final path in ['/auth/me', '/libraries/accessible'])
            verificationDio
                .get<dynamic>('$url/api$path',
                    options: Options(
                      headers: {'Accept': 'application/json', 'Cookie': header},
                      followRedirects: false,
                      receiveTimeout: const Duration(seconds: 6),
                      sendTimeout: const Duration(seconds: 6),
                    ))
                .timeout(const Duration(seconds: 6)),
        ]);
        return serverRouteFingerprint(responses[0].data, responses[1].data);
      }));
      if (fingerprints.any((value) => value == null)) {
        return ServerRouteVerification.authenticationFailed;
      }
      return fingerprints[0] == fingerprints[1]
          ? ServerRouteVerification.verified
          : ServerRouteVerification.mismatch;
    } on TimeoutException {
      return ServerRouteVerification.deferred;
    } on DioException catch (error) {
      if ([401, 403].contains(error.response?.statusCode)) {
        return ServerRouteVerification.authenticationFailed;
      }
      return isRouteConnectionFailure(error)
          ? ServerRouteVerification.deferred
          : ServerRouteVerification.unavailable;
    } catch (_) {
      return ServerRouteVerification.unavailable;
    }
  }

  /// Only the configured, verified pair may share the session cookie.
  Future<void> copySession(String sourceUrl, String destinationUrl) async {
    final source = Uri.parse('$sourceUrl/api/auth/me');
    final destination = Uri.parse('$destinationUrl/api/auth/me');
    final cookies = await cookieJar.loadForRequest(source);
    await cookieJar.saveFromResponse(destination, [
      for (final original in cookies.where((c) => c.name == 'nowen_session'))
        Cookie(original.name, original.value)
          ..path = Uri.parse(destinationUrl).path.isEmpty
              ? '/'
              : '${Uri.parse(destinationUrl).path}/'
          ..httpOnly = original.httpOnly
          ..secure = destination.scheme == 'https'
          ..expires = original.expires,
    ]);
  }

  void dispose() {
    probeDio.close(force: true);
    verificationDio.close(force: true);
  }
}

String? serverRouteFingerprint(dynamic auth, dynamic libraries) {
  if (auth is! Map || libraries is! Map) throw const FormatException();
  final user = auth['user'];
  if (user == null) return null;
  if (user is! Map ||
      user['id'] is! String ||
      (user['id'] as String).isEmpty ||
      libraries['libraries'] is! List) {
    throw const FormatException();
  }
  final signatures = (libraries['libraries'] as List).map((library) {
    if (library is! Map ||
        library['id'] is! String ||
        library['type'] is! String) {
      throw const FormatException();
    }
    return '${library['id']}|${library['type']}';
  }).toList()
    ..sort();
  return '${user['id']}\n${signatures.join('\n')}';
}

bool isRouteConnectionFailure(DioException error) => [
      DioExceptionType.connectionTimeout,
      DioExceptionType.sendTimeout,
      DioExceptionType.receiveTimeout,
      DioExceptionType.connectionError,
    ].contains(error.type);
