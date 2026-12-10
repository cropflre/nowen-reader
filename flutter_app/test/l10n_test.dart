import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nowen_reader/data/providers/locale_provider.dart';
import 'package:nowen_reader/features/audiobook/ondevice/voice_pack_catalog.dart';
import 'package:nowen_reader/l10n/app_localizations.dart';
import 'package:shared_preferences/shared_preferences.dart';

void main() {
  test('zh and en localization tables have identical non-empty keys', () {
    final zhKeys = AppLocalizations.zhStrings.keys.toSet();
    final enKeys = AppLocalizations.enStrings.keys.toSet();

    expect(
      zhKeys.difference(enKeys),
      isEmpty,
      reason: 'Keys present in zh but missing in en',
    );
    expect(
      enKeys.difference(zhKeys),
      isEmpty,
      reason: 'Keys present in en but missing in zh',
    );

    for (final entry in AppLocalizations.zhStrings.entries) {
      expect(entry.value.trim(), isNotEmpty, reason: 'Empty zh: ${entry.key}');
    }
    for (final entry in AppLocalizations.enStrings.entries) {
      expect(entry.value.trim(), isNotEmpty, reason: 'Empty en: ${entry.key}');
    }
  });

  test('AppLocalizations.format substitutes placeholders in zh and en', () {
    final zh = AppLocalizations(const Locale('zh'));
    final en = AppLocalizations(const Locale('en'));

    expect(zh.appTitle, '弄文阅读');
    expect(en.appTitle, 'NowenReader');
    expect(
      zh.format('audiobook_server_ready_provider', {'provider': 'edge'}),
      '服务器神经语音可用（edge）',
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

  test('AppLocaleNotifier persists and restores selected language', () async {
    SharedPreferences.setMockInitialValues({});
    final notifier = AppLocaleNotifier();
    expect(notifier.state, AppLanguageMode.system);
    expect(notifier.state.locale, isNull);

    await notifier.setLanguage(AppLanguageMode.zh);
    expect(notifier.state, AppLanguageMode.zh);
    expect(notifier.state.locale, const Locale('zh'));

    final restored = AppLocaleNotifier();
    await Future<void>.delayed(const Duration(milliseconds: 20));
    expect(restored.state, AppLanguageMode.zh);

    await restored.setLanguage(AppLanguageMode.en);
    expect(restored.state.locale, const Locale('en'));
  });

  test('builtin voice packs provide English names, tags, and speaker labels',
      () {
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
    }
  });
}
