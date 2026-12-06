import 'package:dio/dio.dart';

import 'http_client_tuning_stub.dart'
    if (dart.library.io) 'http_client_tuning_io.dart' as impl;

/// 为原生端 Dio 配置更长的 HTTP Keep-Alive 空闲保持时间与并发连接上限，
/// 避免默认 15 秒空闲超时导致每次 30 秒探活或翻页都重新握手。
void tuneDioHttpClient(
  Dio dio, {
  Duration idleTimeout = const Duration(seconds: 60),
  Duration connectionTimeout = const Duration(seconds: 10),
  int maxConnectionsPerHost = 6,
}) {
  impl.tuneDioHttpClient(
    dio,
    idleTimeout: idleTimeout,
    connectionTimeout: connectionTimeout,
    maxConnectionsPerHost: maxConnectionsPerHost,
  );
}
