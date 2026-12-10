import 'dart:math' as math;

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';

import 'package:nowen_reader/features/reader/novel_settings.dart';
import 'package:nowen_reader/features/reader/page_curl_engine.dart';
import 'package:nowen_reader/features/reader/paper_turn_sound.dart';
import 'package:nowen_reader/features/reader/realistic_page_curl_view.dart';
import 'package:nowen_reader/widgets/reader_settings_panel.dart';

void main() {
  group('page_curl_engine geometry & physics', () {
    test('spine-hinge two-circle constraint prevents tearing', () {
      const leafW = 400.0;
      const h = 600.0;
      final r2 = math.sqrt(leafW * leafW + h * h);

      for (final raw in const [
        Offset(-999, 600),
        Offset(200, -500),
        Offset(-400, 1200),
        Offset(399, 599),
        Offset(0, 300),
      ]) {
        final p = constrainCanonicalTip(raw, leafW, h);
        expect(
          (p - const Offset(0, h)).distance,
          lessThanOrEqualTo(leafW + 1e-2),
        );
        expect(p.distance, lessThanOrEqualTo(r2 + 1e-2));
        expect(p.dy, lessThanOrEqualTo(h));
      }
    });

    test('reflection matrix maps original corner f accurately onto tip a', () {
      for (final layout in CurlLayoutMode.values) {
        for (final edge in FlipEdge.values) {
          for (final cornerY in CornerVertical.values) {
            const w = 900.0;
            const h = 640.0;
            for (final t in const [0.05, 0.22, 0.48, 0.75, 0.96]) {
              final ptr = computeAutoFlipPointer(
                t: t,
                bookWidth: w,
                bookHeight: h,
                flipEdge: edge,
                cornerY: cornerY,
                layoutMode: layout,
              );
              final geom = computePageCurl(
                bookWidth: w,
                bookHeight: h,
                pointer: ptr,
                flipEdge: edge,
                cornerY: cornerY,
                layoutMode: layout,
              );
              expect(geom.isFlat, isFalse);

              final reflected = MatrixUtils.transformPoint(
                geom.reflectionMatrix,
                geom.corner,
              );
              final err = (reflected - geom.tip).distance;
              expect(
                err,
                lessThan(1.5),
                reason: '$layout/$edge/$cornerY t=$t err=$err',
              );
            }
          }
        }
      }
    });

    test('handles both vertical edge exit (Case 1) and top edge exit (Case 2)', () {
      final case1 = computePageCurl(
        bookWidth: 800,
        bookHeight: 1000,
        pointer: const Offset(680, 840),
        flipEdge: FlipEdge.right,
        cornerY: CornerVertical.bottom,
        layoutMode: CurlLayoutMode.single,
      );
      expect(case1.exitsOppositeEdge, isFalse);

      final case2 = computePageCurl(
        bookWidth: 800,
        bookHeight: 1000,
        pointer: const Offset(200, 995),
        flipEdge: FlipEdge.right,
        cornerY: CornerVertical.bottom,
        layoutMode: CurlLayoutMode.single,
      );
      expect(case2.exitsOppositeEdge, isTrue);
      expect(case2.progress, greaterThan(0.35));
    });

    test('commit threshold and flick velocity physics', () {
      expect(
        shouldCommitFlip(
          progress: 0.35,
          velocityX: 0,
          flipEdge: FlipEdge.right,
        ),
        isTrue,
      );
      expect(
        shouldCommitFlip(
          progress: 0.10,
          velocityX: -650,
          flipEdge: FlipEdge.right,
        ),
        isTrue,
      );
      expect(
        shouldCommitFlip(
          progress: 0.10,
          velocityX: 0,
          flipEdge: FlipEdge.right,
        ),
        isFalse,
      );
      expect(
        computeSettleDurationMs(
          remainingDistancePx: 200,
          leafWidth: 400,
          velocityPxPerSec: 1200,
        ),
        lessThan(
          computeSettleDurationMs(
            remainingDistancePx: 600,
            leafWidth: 400,
            velocityPxPerSec: 0,
          ),
        ),
      );
    });
  });

  group('paper_turn_sound synthesizer', () {
    test('synthesizes valid non-silent PCM16 WAV headers for novel and comic', () {
      for (final stock in PaperStockType.values) {
        final wav = PaperTurnSoundService.synthesizeWavForTest(stock);
        expect(wav.length, greaterThan(4000));
        expect(String.fromCharCodes(wav.sublist(0, 4)), 'RIFF');
        expect(String.fromCharCodes(wav.sublist(8, 12)), 'WAVE');
        expect(String.fromCharCodes(wav.sublist(36, 40)), 'data');
        // Ensure audio payload contains non-zero samples
        final hasSignal = wav.sublist(44).any((b) => b != 0);
        expect(hasSignal, isTrue);
      }
    });
  });

  group('settings serialization for realistic flip', () {
    test('NovelSettings merges cloud realistic pageMode', () {
      const base = NovelSettings();
      final merged = base.mergeCloudJson({'pageMode': 'realistic'});
      expect(merged.pageMode, NovelPageMode.realistic);
      expect(merged.isPagedMode, isTrue);
      expect(merged.toCloudJson()['pageMode'], 'realistic');
    });

    test('ReaderSettings merges cloud pageFlipEffect & pageFlipSound', () {
      const base = ReaderSettings();
      final merged = base.mergeCloudJson({
        'pageFlipEffect': 'realistic',
        'pageFlipSound': false,
      });
      expect(merged.realisticFlip, isTrue);
      expect(merged.pageFlipSound, isFalse);
      final json = merged.toGlobalCloudJson();
      expect(json['pageFlipEffect'], 'realistic');
      expect(json['pageFlipSound'], isFalse);
    });
  });

  group('RealisticPageCurlView widget', () {
    testWidgets('flips forward on right tap and opens overlay on center tap',
        (tester) async {
      int page = 0;
      int centerTaps = 0;

      await tester.pumpWidget(
        MaterialApp(
          home: Scaffold(
            body: StatefulBuilder(
              builder: (context, setState) => RealisticPageCurlView(
                itemCount: 5,
                currentIndex: page,
                soundEnabled: false,
                onTapCenter: () => centerTaps++,
                onIndexChanged: (next) => setState(() => page = next),
                singlePageBuilder: (_, idx) => Center(child: Text('Page $idx')),
              ),
            ),
          ),
        ),
      );

      expect(find.text('Page 0'), findsOneWidget);

      // Tap center
      await tester.tapAt(const Offset(400, 300));
      await tester.pumpAndSettle();
      expect(centerTaps, 1);

      // Tap right edge to flip to Page 1
      await tester.tapAt(const Offset(740, 500));
      await tester.pump(const Duration(milliseconds: 120));
      await tester.pumpAndSettle();
      expect(page, 1);
      expect(find.text('Page 1'), findsOneWidget);
    });

    testWidgets('renders double-page open-book spread and flips smoothly',
        (tester) async {
      int spread = 0;
      final ctrl = RealisticPageCurlController();

      await tester.pumpWidget(
        MaterialApp(
          home: Scaffold(
            body: StatefulBuilder(
              builder: (context, setState) => RealisticPageCurlView(
                controller: ctrl,
                itemCount: 3,
                currentIndex: spread,
                layoutMode: CurlLayoutMode.double,
                soundEnabled: false,
                onIndexChanged: (next) => setState(() => spread = next),
                doubleLeafBuilder: (_, sIdx, isRight) => Center(
                  child: Text('S$sIdx-${isRight ? "R" : "L"}'),
                ),
              ),
            ),
          ),
        ),
      );

      expect(find.text('S0-L'), findsOneWidget);
      expect(find.text('S0-R'), findsOneWidget);

      ctrl.flipNext();
      await tester.pump(const Duration(milliseconds: 150));
      await tester.pumpAndSettle();

      expect(spread, 1);
      expect(find.text('S1-L'), findsOneWidget);
      expect(find.text('S1-R'), findsOneWidget);
    });
  });
}
