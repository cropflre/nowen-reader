import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:shared_preferences/shared_preferences.dart';

import '../../app/nowen_tokens.dart';

/// 移动端外观配置：深浅模式 + 亮/暗 NOWEN 色板偏好
@immutable
class NowenThemeSettings {
  final ThemeMode themeMode;
  final NowenPaletteId lightPalette;
  final NowenPaletteId darkPalette;

  const NowenThemeSettings({
    this.themeMode = ThemeMode.system,
    this.lightPalette = NowenPaletteId.daylight,
    this.darkPalette = NowenPaletteId.nebula,
  });

  NowenThemeSettings copyWith({
    ThemeMode? themeMode,
    NowenPaletteId? lightPalette,
    NowenPaletteId? darkPalette,
  }) {
    return NowenThemeSettings(
      themeMode: themeMode ?? this.themeMode,
      lightPalette: lightPalette ?? this.lightPalette,
      darkPalette: darkPalette ?? this.darkPalette,
    );
  }
}

class NowenThemeNotifier extends StateNotifier<NowenThemeSettings> {
  static const _modeKey = 'nowen_theme_mode_v1';
  static const _lightPaletteKey = 'nowen_light_palette_v1';
  static const _darkPaletteKey = 'nowen_dark_palette_v1';

  NowenThemeNotifier() : super(const NowenThemeSettings()) {
    _load();
  }

  Future<void> _load() async {
    try {
      final prefs = await SharedPreferences.getInstance();
      final modeName = prefs.getString(_modeKey);
      final lightName = prefs.getString(_lightPaletteKey);
      final darkName = prefs.getString(_darkPaletteKey);

      final mode = ThemeMode.values.firstWhere(
        (m) => m.name == modeName,
        orElse: () => ThemeMode.system,
      );
      final light = NowenTokens.lightPalettes.firstWhere(
        (p) => p.name == lightName,
        orElse: () => NowenPaletteId.daylight,
      );
      final dark = NowenTokens.darkPalettes.firstWhere(
        (p) => p.name == darkName,
        orElse: () => NowenPaletteId.nebula,
      );

      state = NowenThemeSettings(
        themeMode: mode,
        lightPalette: light,
        darkPalette: dark,
      );
    } catch (_) {
      // 忽略本地配置读取异常，保持默认主题
    }
  }

  Future<void> setThemeMode(ThemeMode mode) async {
    if (state.themeMode == mode) return;
    state = state.copyWith(themeMode: mode);
    try {
      final prefs = await SharedPreferences.getInstance();
      await prefs.setString(_modeKey, mode.name);
    } catch (_) {}
  }

  Future<void> setPalette(NowenPaletteId palette) async {
    if (palette.isDark) {
      if (state.darkPalette == palette) return;
      state = state.copyWith(darkPalette: palette);
      try {
        final prefs = await SharedPreferences.getInstance();
        await prefs.setString(_darkPaletteKey, palette.name);
      } catch (_) {}
    } else {
      if (state.lightPalette == palette) return;
      state = state.copyWith(lightPalette: palette);
      try {
        final prefs = await SharedPreferences.getInstance();
        await prefs.setString(_lightPaletteKey, palette.name);
      } catch (_) {}
    }
  }
}

final nowenThemeProvider =
    StateNotifierProvider<NowenThemeNotifier, NowenThemeSettings>(
  (ref) => NowenThemeNotifier(),
);
