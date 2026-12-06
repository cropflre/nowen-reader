import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nowen_reader/features/reader/novel_listening.dart';
import 'package:nowen_reader/features/reader/novel_panels.dart';
import 'package:nowen_reader/features/reader/novel_settings.dart';
import 'package:nowen_reader/utils/tts_service.dart';

class _TestTts extends TtsService {
  final requests = <(String, double, String?)>[];
  final completions = <Completer<bool>>[];

  @override
  Future<bool> speak(
    String text, {
    required double rate,
    required String language,
    String? voice,
  }) {
    requests.add((text, rate, voice));
    final completion = Completer<bool>();
    completions.add(completion);
    return completion.future;
  }

  @override
  Future<void> stop() async {}
}

void main() {
  test('speech segmentation keeps paragraph pauses and preserves long text',
      () {
    const lines = '“刚才有人来过吗？”\n\n   No. She left at 1.25 p.m.\n';
    expect(
      splitNovelSpeech(lines),
      ['“刚才有人来过吗？”', 'No. She left at 1.25 p.m.'],
    );

    final longLine = '${'甲' * 139}𠀀${'乙' * 300}';
    final parts = splitNovelSpeech(longLine);
    expect(parts.join(), longLine);
    expect(parts.first, '甲' * 139);
    expect(parts.every((part) => part.length <= 140), isTrue);
    expect(novelSpeechLanguage(longLine), 'zh-CN');
    expect(novelSpeechLanguage('English chapter.'), 'en-US');
  });

  testWidgets('pause, seek, and rate changes ignore stale speech callbacks',
      (tester) async {
    final speech = _TestTts();
    final saved = <int>[];
    var finished = 0;
    final listening = NovelListeningController(
      tts: speech,
      onChapterFinished: () => finished++,
      onSegmentChanged: saved.add,
      onError: (error) => fail(error.toString()),
    );
    addTearDown(listening.dispose);
    listening.startChapter(['First', 'Second', 'Last'],
        language: 'en-US', resumeAt: 1);
    // Segments are prepared asynchronously before they are spoken.
    await tester.pump();
    listening.togglePause();
    speech.completions.single.complete(true);
    await tester.pump();
    expect(listening.segment, 1);
    listening.seek(2);
    listening.setRate(1.25);
    listening.setVoice('offline voice');
    await tester.pump();
    expect(speech.requests, [('Second', 1.0, null)]);

    listening.togglePause();
    await tester.pump();
    listening.setRate(1.5);
    await tester.pump();
    speech.completions[1]
        .completeError(StateError('Superseded speech request'));
    await tester.pump();
    expect(listening.isPaused, isFalse);
    expect(speech.requests, [
      ('Second', 1.0, null),
      ('Last', 1.25, 'offline voice'),
      ('Last', 1.5, 'offline voice'),
    ]);

    speech.completions.last.complete(true);
    await tester.pump();
    expect(listening.isWaitingForChapter, isTrue);
    expect(finished, 1);
    expect(saved, [1, 2]);
  });

  testWidgets('a narrow player can seek, pause, and stop', (tester) async {
    await tester.binding.setSurfaceSize(const Size(320, 600));
    addTearDown(() => tester.binding.setSurfaceSize(null));
    final speech = _TestTts();
    final listening = NovelListeningController(
      tts: speech,
      onChapterFinished: () {},
      onSegmentChanged: (_) {},
      onError: (error) => fail(error.toString()),
    );
    addTearDown(listening.dispose);
    listening.startChapter(['第一段', '第二段', '第三段'], language: 'zh-CN');
    await tester.pump();
    await tester.pumpWidget(MaterialApp(
      home: Scaffold(
        body: ListenableBuilder(
          listenable: listening,
          builder: (context, _) => listening.isActive
              ? TTSControlPanel(
                  settings: const NovelSettings(),
                  chapterTitle: '第一章',
                  listening: listening,
                  rates: const [0.5, 1.0, 1.5, 2.0],
                  onRateChanged: listening.setRate,
                  onChooseVoice: () {},
                  onClose: () {},
                )
              : const SizedBox(),
        ),
      ),
    ));
    await tester.tap(find.byTooltip('下一段'));
    await tester.pump();
    expect(find.text('第二段'), findsOneWidget);
    await tester.tap(find.byTooltip('暂停朗读'));
    await tester.pump();
    expect(listening.isPaused, isTrue);
    await tester.tap(find.byTooltip('停止朗读'));
    await tester.pump();
    expect(find.byType(TTSControlPanel), findsNothing);
    expect(tester.takeException(), isNull);
  });
}
