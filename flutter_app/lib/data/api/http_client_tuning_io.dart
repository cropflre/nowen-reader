import 'dart:io';

import 'package:dio/dio.dart';
import 'package:dio/io.dart';

void tuneDioHttpClient(
  Dio dio, {
  required Duration idleTimeout,
  required Duration connectionTimeout,
  required int maxConnectionsPerHost,
}) {
  dio.httpClientAdapter = IOHttpClientAdapter(
    createHttpClient: () {
      final client = HttpClient();
      client.idleTimeout = idleTimeout;
      client.connectionTimeout = connectionTimeout;
      client.maxConnectionsPerHost = maxConnectionsPerHost;
      return client;
    },
  );
}
