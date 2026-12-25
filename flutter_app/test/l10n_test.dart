import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nowen_reader/data/providers/locale_provider.dart';
import 'package:nowen_reader/features/audiobook/ondevice/voice_pack_catalog.dart';
import 'package:nowen_reader/l10n/app_localizations.dart';
import 'package:shared_preferences/shared_preferences.dart';

Set<String> _extractPlaceholders(String value) {
  return RegExp(r'\{[a-zA-Z0-9_]+\}')
      .allMatches(value)
      .map((m) => m.group(0)!)
      .toSet();
}

void main() {
  test('zh, zh-TW, ja, and en localization tables have identical non-empty keys and placeholders', () {
    final tables = <String, Map<String, String>>{
      'zh': AppLocalizations.zhStrings,
      'zh-TW': AppLocalizations.zhTwStrings,
      'ja': AppLocalizations.jaStrings,
      'en': AppLocalizations.enStrings,
    };

    final baseKeys = AppLocalizations.zhStrings.keys.toSet();

    for (final entry in tables.entries) {
      final code = entry.key;
      final map = entry.value;
      final keys = map.keys.toSet();

      expect(
        baseKeys.difference(keys),
        isEmpty,
        reason: 'Keys present in zh but missing in $code',
      );
      expect(
        keys.difference(baseKeys),
        isEmpty,
        reason: 'Keys present in $code but missing in zh',
      );

      for (final item in map.entries) {
        expect(item.value.trim(), isNotEmpty, reason: 'Empty $code: ${item.key}');
        final expectedPh = _extractPlaceholders(AppLocalizations.zhStrings[item.key]!);
        final actualPh = _extractPlaceholders(item.value);
        expect(
          actualPh,
          expectedPh,
          reason: 'Placeholder mismatch in $code at ${item.key}',
        );
      }
    }
  });

  test('zh-TW table does not leak common simplified-only characters', () {
    final simplifiedOnly = RegExp(
      r'[体页书签阅读设历统计数据标类删图简载错误扫隐语网络宽选项个为门开关国说话请让点击显时间长电脑机动画视频听声转换导进这们发实现际处业务应该将对与给从仅无单双条边栏钮链确认编辑储备览试验权账录离线云缩滤镜压档]',
    );
    const allowlist = {'language_zh'};
    for (final entry in AppLocalizations.zhTwStrings.entries) {
      if (allowlist.contains(entry.key)) continue;
      final m = simplifiedOnly.firstMatch(entry.value);
      expect(
        m,
        isNull,
        reason: 'zh-TW key ${entry.key} contains simplified char "${m?.group(0)}": ${entry.value}',
      );
    }
  });

  test('AppLocalizations resolves zh, zh-TW, ja, en and formats placeholders', () {
    final zh = AppLocalizations(const Locale('zh'));
    final zhTw = AppLocalizations(AppLocalizations.zhHantLocale);
    final zhHk = AppLocalizations(const Locale('zh', 'HK'));
    final ja = AppLocalizations(const Locale('ja'));
    final en = AppLocalizations(const Locale('en'));

    expect(zh.appTitle, '弄文阅读');
    expect(zhTw.appTitle, '弄文閱讀');
    expect(zhHk.appTitle, '弄文閱讀');
    expect(ja.appTitle, 'NowenReader');
    expect(en.appTitle, 'NowenReader');

    expect(zh.apiLangCode, 'zh-CN');
    expect(zhTw.apiLangCode, 'zh-TW');
    expect(zhHk.apiLangCode, 'zh-TW');
    expect(ja.apiLangCode, 'ja');
    expect(en.apiLangCode, 'en');

    expect(
      AppLocalizations.resolveLocale(const Locale('zh', 'TW'), AppLocalizations.supportedLocales),
      AppLocalizations.zhHantLocale,
    );
    expect(
      AppLocalizations.resolveLocale(const Locale('zh', 'HK'), AppLocalizations.supportedLocales),
      AppLocalizations.zhHantLocale,
    );
    expect(
      AppLocalizations.resolveLocale(const Locale('ja', 'JP'), AppLocalizations.supportedLocales),
      const Locale('ja'),
    );
    expect(
      AppLocalizations.resolveLocale(const Locale('en', 'US'), AppLocalizations.supportedLocales),
      const Locale('en'),
    );
    expect(
      AppLocalizations.resolveLocale(const Locale('zh', 'CN'), AppLocalizations.supportedLocales),
      const Locale('zh'),
    );

    expect(
      zh.format('audiobook_server_ready_provider', {'provider': 'edge'}),
      '服务器神经语音可用（edge）',
    );
    expect(
      zhTw.format('audiobook_server_ready_provider', {'provider': 'edge'}),
      '伺服器神經語音可用（edge）',
    );
    expect(
      ja.format('audiobook_server_ready_provider', {'provider': 'edge'}),
      'サーバー神経音声が利用可能です（edge）',
    );
    expect(
      en.format('audiobook_server_ready_provider', {'provider': 'edge'}),
      'Server neural TTS ready (edge)',
    );
    expect(
      en.format('audiobook_active_pack', {'name': 'MeloTTS'}),
      'Active: MeloTTS',
    );
  });

  test('AppLocaleNotifier persists and restores all language modes', () async {
    SharedPreferences.setMockInitialValues({});
    final notifier = AppLocaleNotifier();
    expect(notifier.state, AppLanguageMode.system);
    expect(notifier.state.locale, isNull);

    for (final mode in [
      AppLanguageMode.zh,
      AppLanguageMode.zhTw,
      AppLanguageMode.ja,
      AppLanguageMode.en,
      AppLanguageMode.system,
    ]) {
      await notifier.setLanguage(mode);
      expect(notifier.state, mode);

      final restored = AppLocaleNotifier();
      await Future<void>.delayed(const Duration(milliseconds: 20));
      expect(restored.state, mode);
    }
  });

  test('builtin voice packs provide localized names, tags, and speaker labels', () {
    final cjk = RegExp(r'[\u4e00-\u9fff]');
    for (final pack in builtinVoicePacks) {
      expect(
        cjk.hasMatch(pack.localizedName(isEnglish: true)),
        isFalse,
        reason: 'English voice pack name still contains CJK: ${pack.id}',
      );
      expect(
        cjk.hasMatch(pack.localizedDescription(isEnglish: true)),
        isFalse,
        reason: 'English voice pack desc still contains CJK: ${pack.id}',
      );
      for (final tag in pack.localizedTags(isEnglish: true)) {
        expect(cjk.hasMatch(tag), isFalse, reason: 'CJK tag: $tag');
      }
      for (final id in pack.speakerNames.keys) {
        final label = pack.localizedSpeakerName(id, isEnglish: true);
        expect(cjk.hasMatch(label), isFalse, reason: 'CJK speaker: $label');
      }
      // Verify zh-TW and ja return non-empty localized values
      expect(pack.localizedName(langCode: 'zh-TW'), isNotEmpty);
      expect(pack.localizedName(langCode: 'ja'), isNotEmpty);
      expect(pack.localizedDescription(langCode: 'zh-TW'), isNotEmpty);
      expect(pack.localizedDescription(langCode: 'ja'), isNotEmpty);
    }
  });
}
