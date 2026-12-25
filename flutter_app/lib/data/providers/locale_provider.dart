import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:shared_preferences/shared_preferences.dart';

/// 应用内语言偏好：跟随系统 / 简体中文 / 繁體中文 / 日本語 / English
enum AppLanguageMode {
  system,
  zh,
  zhTw,
  ja,
  en,
}

extension AppLanguageModeLocale on AppLanguageMode {
  Locale? get locale => switch (this) {
        AppLanguageMode.system => null,
        AppLanguageMode.zh => const Locale('zh'),
        AppLanguageMode.zhTw =>
          const Locale.fromSubtags(languageCode: 'zh', scriptCode: 'Hant'),
        AppLanguageMode.ja => const Locale('ja'),
        AppLanguageMode.en => const Locale('en'),
      };
}

class AppLocaleNotifier extends StateNotifier<AppLanguageMode> {
  static const _prefKey = 'nowen_app_language_v1';

  AppLocaleNotifier() : super(AppLanguageMode.system) {
    _load();
  }

  Future<void> _load() async {
    try {
      final prefs = await SharedPreferences.getInstance();
      final raw = prefs.getString(_prefKey);
      if (raw == null || raw.isEmpty) return;
      state = AppLanguageMode.values.firstWhere(
        (m) => m.name == raw,
        orElse: () => AppLanguageMode.system,
      );
    } catch (_) {}
  }

  Future<void> setLanguage(AppLanguageMode mode) async {
    if (state == mode) return;
    state = mode;
    try {
      final prefs = await SharedPreferences.getInstance();
      await prefs.setString(_prefKey, mode.name);
    } catch (_) {}
  }
}

final appLocaleProvider =
    StateNotifierProvider<AppLocaleNotifier, AppLanguageMode>(
  (ref) => AppLocaleNotifier(),
);
