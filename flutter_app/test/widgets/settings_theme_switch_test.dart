import 'dart:io';

import 'package:cookie_jar/cookie_jar.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nowen_reader/app/nowen_tokens.dart';
import 'package:nowen_reader/app/theme.dart';
import 'package:nowen_reader/data/api/api_client.dart';
import 'package:nowen_reader/data/providers/theme_provider.dart';
import 'package:nowen_reader/features/settings/settings_screen.dart';
import 'package:shared_preferences/shared_preferences.dart';

void main() {
  late Directory cookies;

  setUpAll(() async {
    cookies = await Directory.systemTemp.createTemp('nowen-settings-theme-');
    persistCookieJar = PersistCookieJar(storage: FileStorage(cookies.path));
  });

  tearDownAll(() => cookies.delete(recursive: true));

  testWidgets('switching theme palettes and modes never triggers assertions',
      (tester) async {
    SharedPreferences.setMockInitialValues({});

    await tester.pumpWidget(
      ProviderScope(
        child: Consumer(
          builder: (context, ref, _) {
            final settings = ref.watch(nowenThemeProvider);
            return MaterialApp(
              theme: AppTheme.buildTheme(settings.lightPalette.tokens),
              darkTheme: AppTheme.buildTheme(settings.darkPalette.tokens),
              themeMode: settings.themeMode,
              home: const SettingsScreen(),
            );
          },
        ),
      ),
    );
    await tester.pumpAndSettle();

    // 切到白昼并依次切换全部浅色色板，逐帧推进动画，验证不会触发 BoxShadow 负模糊半径断言。
    await tester.tap(find.text('白昼'));
    for (var i = 0; i < 12; i++) {
      await tester.pump(const Duration(milliseconds: 30));
    }

    for (final label in ['蜜桃', '薄荷', '薰衣', '樱花', '晴空']) {
      await tester.tap(find.text(label));
      for (var i = 0; i < 12; i++) {
        await tester.pump(const Duration(milliseconds: 30));
      }
      expect(tester.takeException(), isNull);
    }

    // 切到深空并依次切换暗色色板。
    await tester.tap(find.text('深空'));
    for (var i = 0; i < 12; i++) {
      await tester.pump(const Duration(milliseconds: 30));
    }
    for (final label in ['极光', '深海', '暗夜', '午夜', '星云']) {
      await tester.tap(find.text(label));
      for (var i = 0; i < 12; i++) {
        await tester.pump(const Duration(milliseconds: 30));
      }
      expect(tester.takeException(), isNull);
    }
  });
}
