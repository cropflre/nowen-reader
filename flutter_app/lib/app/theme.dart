import 'package:flutter/cupertino.dart';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';

import 'nowen_tokens.dart';

class AppTheme {
  AppTheme._();

  // ─── 圆角规范（对应 NOWEN 形状系统） ───
  static const double radiusXs = NowenRadius.badge;
  static const double radiusSm = NowenRadius.control;
  static const double radiusMd = NowenRadius.card;
  static const double radiusLg = NowenRadius.shell;
  static const double radiusXl = 28;

  /// 默认亮色与暗色主题（向后兼容）
  static ThemeData get lightTheme => buildTheme(NowenTokens.daylight);
  static ThemeData get darkTheme => buildTheme(NowenTokens.nebula);

  /// 根据 NOWEN 语义 Token 生成完整 Material 3 主题
  static ThemeData buildTheme(NowenTokens tokens) {
    final brightness = tokens.isDark ? Brightness.dark : Brightness.light;
    final baseScheme = ColorScheme.fromSeed(
      seedColor: tokens.primary,
      brightness: brightness,
      secondary: tokens.accent,
    );

    final colorScheme = baseScheme.copyWith(
      primary: tokens.primary,
      secondary: tokens.accent,
      surface: tokens.bgSecondary,
      surfaceContainerLowest: tokens.bgPrimary,
      surfaceContainerLow: tokens.bgSecondary,
      surfaceContainer: tokens.bgSecondary,
      surfaceContainerHigh: tokens.bgTertiary,
      surfaceContainerHighest: tokens.bgTertiary,
      onSurface: tokens.textPrimary,
      onSurfaceVariant: tokens.textSecondary,
      outline: tokens.border,
      outlineVariant: tokens.borderLight,
      error: tokens.danger,
    );

    return ThemeData(
      useMaterial3: true,
      brightness: brightness,
      colorScheme: colorScheme,
      scaffoldBackgroundColor: tokens.bgPrimary,
      extensions: <ThemeExtension<dynamic>>[tokens],
      textTheme: _buildTextTheme(tokens),

      // AppBar：透明呼吸感，由页面氛围背景与玻璃容器提供层次
      appBarTheme: AppBarTheme(
        centerTitle: false,
        elevation: 0,
        scrolledUnderElevation: 0,
        backgroundColor: Colors.transparent,
        surfaceTintColor: Colors.transparent,
        systemOverlayStyle: tokens.isDark
            ? SystemUiOverlayStyle.light
            : SystemUiOverlayStyle.dark,
        titleTextStyle: TextStyle(
          fontSize: 20,
          fontWeight: FontWeight.w700,
          color: tokens.textPrimary,
          letterSpacing: -0.4,
        ),
        iconTheme: IconThemeData(
          color: tokens.textPrimary,
          size: 22,
        ),
      ),

      // 卡片
      cardTheme: CardThemeData(
        elevation: 0,
        color: tokens.glass,
        surfaceTintColor: Colors.transparent,
        shape: RoundedRectangleBorder(
          borderRadius: BorderRadius.circular(NowenRadius.card),
          side: BorderSide(color: tokens.glassBorder, width: 1),
        ),
        clipBehavior: Clip.antiAlias,
        margin: EdgeInsets.zero,
      ),

      // 输入框（12px 圆角 + 静默边框 + 聚焦能量环）
      inputDecorationTheme: InputDecorationTheme(
        filled: true,
        fillColor: tokens.glass,
        border: OutlineInputBorder(
          borderRadius: BorderRadius.circular(NowenRadius.control),
          borderSide: BorderSide(color: tokens.glassBorder),
        ),
        enabledBorder: OutlineInputBorder(
          borderRadius: BorderRadius.circular(NowenRadius.control),
          borderSide: BorderSide(color: tokens.glassBorder),
        ),
        focusedBorder: OutlineInputBorder(
          borderRadius: BorderRadius.circular(NowenRadius.control),
          borderSide: BorderSide(color: tokens.primary, width: 1.6),
        ),
        contentPadding:
            const EdgeInsets.symmetric(horizontal: 16, vertical: 13),
        hintStyle: TextStyle(
          color: tokens.textMuted,
          fontSize: 14,
          fontWeight: FontWeight.w400,
        ),
      ),

      // 填充按钮
      filledButtonTheme: FilledButtonThemeData(
        style: FilledButton.styleFrom(
          minimumSize: const Size(double.infinity, 50),
          backgroundColor: tokens.primary,
          foregroundColor: Colors.white,
          shape: RoundedRectangleBorder(
            borderRadius: BorderRadius.circular(NowenRadius.card),
          ),
          textStyle: const TextStyle(
            fontSize: 15,
            fontWeight: FontWeight.w600,
            letterSpacing: 0.2,
          ),
          elevation: 0,
        ),
      ),

      // 轮廓按钮
      outlinedButtonTheme: OutlinedButtonThemeData(
        style: OutlinedButton.styleFrom(
          minimumSize: const Size(double.infinity, 48),
          foregroundColor: tokens.textPrimary,
          shape: RoundedRectangleBorder(
            borderRadius: BorderRadius.circular(NowenRadius.card),
          ),
          side: BorderSide(color: tokens.border),
          textStyle: const TextStyle(
            fontSize: 14,
            fontWeight: FontWeight.w600,
          ),
        ),
      ),

      // Chip
      chipTheme: ChipThemeData(
        backgroundColor: tokens.bgTertiary,
        selectedColor:
            tokens.primary.withValues(alpha: tokens.isDark ? 0.24 : 0.14),
        labelStyle: TextStyle(
          fontSize: 12,
          fontWeight: FontWeight.w600,
          color: tokens.textSecondary,
        ),
        secondaryLabelStyle: TextStyle(
          fontSize: 12,
          fontWeight: FontWeight.w700,
          color: tokens.primary,
        ),
        shape: RoundedRectangleBorder(
          borderRadius: BorderRadius.circular(NowenRadius.pill),
          side: BorderSide(color: tokens.borderLight),
        ),
        side: BorderSide(color: tokens.borderLight),
        elevation: 0,
        pressElevation: 0,
      ),

      // 对话框
      dialogTheme: DialogThemeData(
        backgroundColor: tokens.bgSecondary,
        surfaceTintColor: Colors.transparent,
        shape: RoundedRectangleBorder(
          borderRadius: BorderRadius.circular(NowenRadius.shell),
          side: BorderSide(color: tokens.glassBorder),
        ),
        elevation: 12,
      ),

      // 底部弹出面板
      bottomSheetTheme: BottomSheetThemeData(
        backgroundColor: tokens.bgSecondary,
        surfaceTintColor: Colors.transparent,
        shape: const RoundedRectangleBorder(
          borderRadius: BorderRadius.vertical(
            top: Radius.circular(NowenRadius.shell),
          ),
        ),
        showDragHandle: true,
        dragHandleColor: tokens.border,
      ),

      // 分割线
      dividerTheme: DividerThemeData(
        color: tokens.borderLight,
        thickness: 0.8,
        space: 0.8,
      ),

      // 列表项
      listTileTheme: ListTileThemeData(
        contentPadding: const EdgeInsets.symmetric(horizontal: 18, vertical: 2),
        shape: RoundedRectangleBorder(
          borderRadius: BorderRadius.circular(NowenRadius.control),
        ),
        visualDensity: const VisualDensity(vertical: -0.5),
      ),

      // 弹出菜单
      popupMenuTheme: PopupMenuThemeData(
        color: tokens.bgSecondary,
        surfaceTintColor: Colors.transparent,
        shape: RoundedRectangleBorder(
          borderRadius: BorderRadius.circular(NowenRadius.card),
          side: BorderSide(color: tokens.glassBorder),
        ),
        elevation: 10,
      ),

      // SnackBar
      snackBarTheme: SnackBarThemeData(
        behavior: SnackBarBehavior.floating,
        backgroundColor:
            tokens.isDark ? tokens.bgTertiary : const Color(0xFF1E2235),
        contentTextStyle: const TextStyle(
          color: Colors.white,
          fontSize: 13,
          fontWeight: FontWeight.w500,
        ),
        shape: RoundedRectangleBorder(
          borderRadius: BorderRadius.circular(NowenRadius.card),
          side: BorderSide(color: tokens.glassBorder),
        ),
      ),

      // 页面过渡动画
      pageTransitionsTheme: const PageTransitionsTheme(
        builders: {
          TargetPlatform.android: CupertinoPageTransitionsBuilder(),
          TargetPlatform.iOS: CupertinoPageTransitionsBuilder(),
          TargetPlatform.windows: CupertinoPageTransitionsBuilder(),
          TargetPlatform.macOS: CupertinoPageTransitionsBuilder(),
          TargetPlatform.linux: CupertinoPageTransitionsBuilder(),
        },
      ),
    );
  }

  static TextTheme _buildTextTheme(NowenTokens tokens) {
    final primary = tokens.textPrimary;
    final secondary = tokens.textSecondary;

    return TextTheme(
      displayLarge: TextStyle(
        fontSize: 32,
        fontWeight: FontWeight.w800,
        color: primary,
        letterSpacing: -1.0,
        height: 1.2,
      ),
      displayMedium: TextStyle(
        fontSize: 28,
        fontWeight: FontWeight.w700,
        color: primary,
        letterSpacing: -0.8,
        height: 1.2,
      ),
      displaySmall: TextStyle(
        fontSize: 24,
        fontWeight: FontWeight.w700,
        color: primary,
        letterSpacing: -0.5,
        height: 1.28,
      ),
      headlineLarge: TextStyle(
        fontSize: 22,
        fontWeight: FontWeight.w700,
        color: primary,
        letterSpacing: -0.4,
        height: 1.3,
      ),
      headlineMedium: TextStyle(
        fontSize: 20,
        fontWeight: FontWeight.w700,
        color: primary,
        letterSpacing: -0.3,
        height: 1.3,
      ),
      headlineSmall: TextStyle(
        fontSize: 18,
        fontWeight: FontWeight.w600,
        color: primary,
        letterSpacing: -0.2,
        height: 1.35,
      ),
      titleLarge: TextStyle(
        fontSize: 17,
        fontWeight: FontWeight.w700,
        color: primary,
        letterSpacing: -0.2,
      ),
      titleMedium: TextStyle(
        fontSize: 15,
        fontWeight: FontWeight.w600,
        color: primary,
      ),
      titleSmall: TextStyle(
        fontSize: 13,
        fontWeight: FontWeight.w600,
        color: primary,
      ),
      bodyLarge: TextStyle(
        fontSize: 15,
        fontWeight: FontWeight.w400,
        color: primary,
        height: 1.5,
      ),
      bodyMedium: TextStyle(
        fontSize: 14,
        fontWeight: FontWeight.w400,
        color: primary,
        height: 1.45,
      ),
      bodySmall: TextStyle(
        fontSize: 12,
        fontWeight: FontWeight.w400,
        color: secondary,
        height: 1.4,
      ),
      labelLarge: TextStyle(
        fontSize: 14,
        fontWeight: FontWeight.w600,
        color: primary,
        letterSpacing: 0.1,
      ),
      labelMedium: TextStyle(
        fontSize: 12,
        fontWeight: FontWeight.w500,
        color: secondary,
      ),
      labelSmall: TextStyle(
        fontSize: 11,
        fontWeight: FontWeight.w500,
        color: secondary,
        letterSpacing: 0.25,
      ),
    );
  }
}
