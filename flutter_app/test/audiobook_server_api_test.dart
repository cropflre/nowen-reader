import 'dart:convert';
import 'dart:typed_data';

import 'package:cookie_jar/cookie_jar.dart';
import 'package:dio/dio.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nowen_reader/data/api/api_client.dart';
import 'package:nowen_reader/data/services/offline_library_service.dart';
import 'package:nowen_reader/features/audiobook/audiobook_models.dart';
import 'package:nowen_reader/features/audiobook/audiobook_preferences.dart';
import 'package:nowen_reader/features/audiobook/audiobook_server_api.dart';
import 'package:nowen_reader/features/audiobook/engine/server_neural_engine.dart';
import 'package:nowen_reader/features/audiobook/offline/offline_audio_ui.dart';
import 'package:shared_preferences/shared_preferences.dart';

void main() {
  const ref = AudioBookChapterRef(comicId: 'a b', chapterIndex: 2);
  late Dio dio;

  setUp(() {
    dio = Dio(BaseOptions(baseUrl: 'https://nas.local/reader/api'));
  });

  tearDown(() => dio.close(force: true));

  test('online playback passes the selected voice and explicit script mode',
      () async {
    final requests = <RequestOptions>[];
    dio.interceptors.add(InterceptorsWrapper(onRequest: (request, handler) {
      requests.add(request);
      handler.resolve(Response(
        requestOptions: request,
        data: {
          'source': request.queryParameters['source'],
          'tts': {'enabled': true},
          'segments': [
            {'text': 'First line', 'audioUrl': '/api/first.mp3'},
          ],
        },
      ));
    }));

    final regular = ServerNeuralEngine(
      dio: dio,
      serverUrl: 'https://nas.local/reader',
      narratorVoice: () => 'zh-CN-YunjianNeural@deep',
      multiVoice: false,
    );
    final ai = ServerNeuralEngine(
      dio: dio,
      serverUrl: 'https://nas.local/reader',
      preferAiScript: true,
    );
    expect((await regular.loadScript(ref)).source, 'plain');
    expect((await ai.loadScript(ref)).source, 'ai');
    expect(requests.first.uri.toString(),
        startsWith('https://nas.local/reader/api/comics/a%20b/chapter/2/'));
    expect(requests.first.uri.queryParameters, {
      'source': 'plain',
      'multiVoice': '0',
      'voice': 'zh-CN-YunjianNeural@deep',
    });
    expect(requests.last.uri.queryParameters, {'source': 'ai'});
  });

  test('voice preferences are scoped to the server and provider', () async {
    SharedPreferences.setMockInitialValues({});
    const server = 'https://nas.local/reader';
    await AudioBookPreferences.setAiScript(true);
    await AudioBookPreferences.setServerVoice('$server/', 'edge', 'custom');
    final preferences = await AudioBookPreferences.load(serverUrl: server);
    expect(preferences.narratorFor('edge'), 'custom');
    expect(preferences.narratorFor('openai'), isEmpty);
    expect(preferences.aiScript, isTrue);
    expect(
        (await AudioBookPreferences.load(serverUrl: 'https://other.local'))
            .narratorFor('edge'),
        isEmpty);
    await AudioBookPreferences.setServerVoice(server, 'edge', '');
    expect((await AudioBookPreferences.load(serverUrl: server)).serverVoice,
        isNull);
  });

  test('personal and admin previews make PCM playable', () async {
    final pcm = Uint8List.fromList([1, 0, 2, 0]);
    final api = AudiobookServerApi(dio);
    dio.interceptors.add(InterceptorsWrapper(onRequest: (request, handler) {
      if (request.path == '/tts/synthesize') {
        expect(request.data, {'text': 'Sample', 'voice': 'custom'});
        handler.resolve(Response(
          requestOptions: request,
          data: pcm,
          headers: Headers.fromMap({
            'content-type': ['audio/pcm']
          }),
        ));
      } else {
        expect(request.path, '/tts/test');
        expect(request.data, {
          'text': 'Sample',
          'config': {'enabled': false},
        });
        handler.resolve(Response(requestOptions: request, data: {
          'audio': 'data:audio/pcm;base64,${base64Encode(pcm)}',
        }));
      }
    }));
    final preview = await api.synthesize('Sample', voice: 'custom');
    final testAudio = await api.testConfig({'enabled': false}, 'Sample');
    for (final audio in [preview, testAudio]) {
      expect(audio.mimeType, 'audio/wav');
      expect(ascii.decode(audio.bytes.sublist(0, 4)), 'RIFF');
      final header = ByteData.sublistView(audio.bytes);
      expect(header.getUint32(24, Endian.little), 24000);
      expect(header.getUint32(40, Endian.little), pcm.length);
      expect(audio.bytes.sublist(44), pcm);
    }
  });

  test('old offline plans retain cached AI and new ones keep the voice', () {
    final old = OfflineAudioPlan.tryParse({'fromChapter': 0, 'toChapter': 10})!;
    expect(old.reuseAiScript, isTrue);
    expect(old.narratorVoice, isEmpty);
    final plan = OfflineAudioPlan.forMode(
      OfflineAudioPlan.modeAll,
      fromChapter: 0,
      totalChapters: 12,
      reuseAiScript: false,
      narratorProvider: 'edge',
      narratorVoice: 'zh-CN-YunjianNeural@deep',
    );
    final restored = OfflineAudioPlan.tryParse(plan.toJson())!;
    expect(restored.reuseAiScript, isFalse);
    expect(restored.narratorProvider, plan.narratorProvider);
    expect(restored.narratorVoice, plan.narratorVoice);
  });

  testWidgets('offline audio sheet fits full-width buttons and uses the voice',
      (tester) async {
    persistCookieJar = PersistCookieJar();
    final client = ApiClient()..setBaseUrl('https://nas.local/reader');
    addTearDown(() => client.dio.close(force: true));
    client.dio.interceptors.clear();
    client.dio.interceptors
        .add(InterceptorsWrapper(onRequest: (request, handler) {
      handler.resolve(Response(requestOptions: request, data: {
        'enabled': true,
        'canUse': true,
        'provider': 'openai',
      }));
    }));
    SharedPreferences.setMockInitialValues({});
    await AudioBookPreferences.setServerVoice(client.baseUrl, 'openai', 'nova');
    OfflineDownloadChoice? result;
    await tester.pumpWidget(MaterialApp(
      theme: ThemeData(
          filledButtonTheme: FilledButtonThemeData(
        style: FilledButton.styleFrom(
            minimumSize: const Size(double.infinity, 50)),
      )),
      home: Builder(
          builder: (context) => Scaffold(
                body: TextButton(
                  onPressed: () async {
                    result = await showOfflineDownloadSheet(context,
                        apiClient: client, totalChapters: 2);
                  },
                  child: const Text('Open'),
                ),
              )),
    ));
    await tester.tap(find.text('Open'));
    await tester.pumpAndSettle();
    expect(tester.takeException(), isNull);
    await tester.tap(find.text('文本 + 音频：全书'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('开始下载'));
    await tester.pumpAndSettle();
    expect(result?.plan?.narratorVoice, 'nova');
    expect(result?.plan?.reuseAiScript, isFalse);
  });
}
