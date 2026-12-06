import 'package:flutter/material.dart';

/// NOWEN UI 调色板预设（严格对应 NOWEN Design System 双模式语义色板）
enum NowenPaletteId {
  // Deep Space — 暗色系
  nebula,
  aurora,
  ocean,
  forest,
  midnight,
  // Solar Clarity — 亮色系
  daylight,
  peach,
  mint,
  lavender,
  sakura,
}

extension NowenPaletteMeta on NowenPaletteId {
  bool get isDark => switch (this) {
        NowenPaletteId.nebula ||
        NowenPaletteId.aurora ||
        NowenPaletteId.ocean ||
        NowenPaletteId.forest ||
        NowenPaletteId.midnight =>
          true,
        _ => false,
      };

  String get displayName => switch (this) {
        NowenPaletteId.nebula => '星云夜空',
        NowenPaletteId.aurora => '极光幻影',
        NowenPaletteId.ocean => '深海迷境',
        NowenPaletteId.forest => '暗夜森林',
        NowenPaletteId.midnight => '午夜爵士',
        NowenPaletteId.daylight => '晴空白昼',
        NowenPaletteId.peach => '蜜桃甜心',
        NowenPaletteId.mint => '薄荷清新',
        NowenPaletteId.lavender => '薰衣草梦',
        NowenPaletteId.sakura => '樱花粉黛',
      };

  String get subtitle => switch (this) {
        NowenPaletteId.nebula => 'Nebula',
        NowenPaletteId.aurora => 'Aurora',
        NowenPaletteId.ocean => 'Ocean',
        NowenPaletteId.forest => 'Forest',
        NowenPaletteId.midnight => 'Midnight',
        NowenPaletteId.daylight => 'Daylight',
        NowenPaletteId.peach => 'Peach',
        NowenPaletteId.mint => 'Mint',
        NowenPaletteId.lavender => 'Lavender',
        NowenPaletteId.sakura => 'Sakura',
      };

  NowenTokens get tokens => NowenTokens.fromPalette(this);
}

/// NOWEN 语义设计 Token — 通过 ThemeExtension 注入，杜绝散落硬编码色值。
@immutable
class NowenTokens extends ThemeExtension<NowenTokens> {
  final NowenPaletteId paletteId;
  final bool isDark;

  // Brand
  final Color primary;
  final Color primaryLight;
  final Color primaryDark;

  // Accent
  final Color accent;
  final Color accentLight;

  // Background
  final Color bgPrimary;
  final Color bgSecondary;
  final Color bgTertiary;
  final Color atmospherePrimary;
  final Color atmosphereSecondary;

  // Text
  final Color textPrimary;
  final Color textSecondary;
  final Color textMuted;

  // Border
  final Color border;
  final Color borderLight;

  // Glass
  final Color glass;
  final Color glassBorder;
  final Color glassHover;

  // Elevation & Energy
  final Color shadow;
  final Color glow;
  final Color glowSecondary;

  // Semantic State Colors
  final Color success;
  final Color warning;
  final Color danger;
  final Color info;

  const NowenTokens({
    required this.paletteId,
    required this.isDark,
    required this.primary,
    required this.primaryLight,
    required this.primaryDark,
    required this.accent,
    required this.accentLight,
    required this.bgPrimary,
    required this.bgSecondary,
    required this.bgTertiary,
    required this.atmospherePrimary,
    required this.atmosphereSecondary,
    required this.textPrimary,
    required this.textSecondary,
    required this.textMuted,
    required this.border,
    required this.borderLight,
    required this.glass,
    required this.glassBorder,
    required this.glassHover,
    required this.shadow,
    required this.glow,
    required this.glowSecondary,
    required this.success,
    required this.warning,
    required this.danger,
    required this.info,
  });

  /// 安全获取当前上下文的 NowenTokens；在未挂载 AppTheme 的测试环境自动回退。
  static NowenTokens of(BuildContext context) {
    final ext = Theme.of(context).extension<NowenTokens>();
    if (ext != null) return ext;
    return Theme.of(context).brightness == Brightness.dark ? nebula : daylight;
  }

  /// 主渐变（能量按钮、Hero 卡片、激活胶囊）
  LinearGradient get energyGradient => LinearGradient(
        begin: Alignment.topLeft,
        end: Alignment.bottomRight,
        colors: [primary, accent],
      );

  /// 柔和渐变（装饰徽章、轻柔高亮背景）
  LinearGradient get softEnergyGradient => LinearGradient(
        begin: Alignment.topLeft,
        end: Alignment.bottomRight,
        colors: [
          primary.withValues(alpha: isDark ? 0.22 : 0.14),
          accent.withValues(alpha: isDark ? 0.16 : 0.10),
        ],
      );

  /// 卡片柔和投影（Solar Clarity 强调柔和多层弥散阴影；Deep Space 强调微光边界）
  List<BoxShadow> get cardShadows => isDark
      ? [
          BoxShadow(
            color: Colors.black.withValues(alpha: 0.28),
            blurRadius: 16,
            offset: const Offset(0, 6),
          ),
        ]
      : [
          BoxShadow(
            color: shadow.withValues(alpha: 0.05),
            blurRadius: 4,
            offset: const Offset(0, 1),
          ),
          BoxShadow(
            color: primary.withValues(alpha: 0.055),
            blurRadius: 24,
            offset: const Offset(0, 10),
          ),
        ];

  /// 悬浮 Dock 与高亮主按钮阴影
  List<BoxShadow> get floatingShadows => isDark
      ? [
          BoxShadow(
            color: Colors.black.withValues(alpha: 0.50),
            blurRadius: 28,
            offset: const Offset(0, 12),
          ),
          BoxShadow(
            color: glow.withValues(alpha: 0.18),
            blurRadius: 24,
            spreadRadius: -4,
          ),
        ]
      : [
          BoxShadow(
            color: shadow.withValues(alpha: 0.08),
            blurRadius: 28,
            offset: const Offset(0, 12),
          ),
          BoxShadow(
            color: primary.withValues(alpha: 0.10),
            blurRadius: 20,
            offset: const Offset(0, 6),
          ),
        ];

  // ─── Deep Space 暗色预设 ───

  static const nebula = NowenTokens(
    paletteId: NowenPaletteId.nebula,
    isDark: true,
    primary: Color(0xFF667EEA),
    primaryLight: Color(0xFF818CF8),
    primaryDark: Color(0xFF4F46E5),
    accent: Color(0xFF06B6D4),
    accentLight: Color(0xFF22D3EE),
    bgPrimary: Color(0xFF0A0A0E),
    bgSecondary: Color(0xFF111118),
    bgTertiary: Color(0xFF191926),
    atmospherePrimary: Color(0x30667EEA),
    atmosphereSecondary: Color(0x2206B6D4),
    textPrimary: Color(0xF2FFFFFF),
    textSecondary: Color(0xB8FFFFFF),
    textMuted: Color(0x78FFFFFF),
    border: Color(0x1CFFFFFF),
    borderLight: Color(0x0EFFFFFF),
    glass: Color(0xA6171724),
    glassBorder: Color(0x1EFFFFFF),
    glassHover: Color(0x14FFFFFF),
    shadow: Color(0xFF000000),
    glow: Color(0x80667EEA),
    glowSecondary: Color(0x6606B6D4),
    success: Color(0xFF22C55E),
    warning: Color(0xFFF59E0B),
    danger: Color(0xFFEF4444),
    info: Color(0xFF06B6D4),
  );

  static const aurora = NowenTokens(
    paletteId: NowenPaletteId.aurora,
    isDark: true,
    primary: Color(0xFFA855F7),
    primaryLight: Color(0xFFC084FC),
    primaryDark: Color(0xFF9333EA),
    accent: Color(0xFFF472B6),
    accentLight: Color(0xFFF9A8D4),
    bgPrimary: Color(0xFF09090D),
    bgSecondary: Color(0xFF12101A),
    bgTertiary: Color(0xFF1B1726),
    atmospherePrimary: Color(0x30A855F7),
    atmosphereSecondary: Color(0x24F472B6),
    textPrimary: Color(0xF2FFFFFF),
    textSecondary: Color(0xB8FFFFFF),
    textMuted: Color(0x78FFFFFF),
    border: Color(0x1CFFFFFF),
    borderLight: Color(0x0EFFFFFF),
    glass: Color(0xA6191525),
    glassBorder: Color(0x22F472B6),
    glassHover: Color(0x14FFFFFF),
    shadow: Color(0xFF000000),
    glow: Color(0x80A855F7),
    glowSecondary: Color(0x66F472B6),
    success: Color(0xFF22C55E),
    warning: Color(0xFFF59E0B),
    danger: Color(0xFFEF4444),
    info: Color(0xFF38BDF8),
  );

  static const ocean = NowenTokens(
    paletteId: NowenPaletteId.ocean,
    isDark: true,
    primary: Color(0xFF0EA5E9),
    primaryLight: Color(0xFF38BDF8),
    primaryDark: Color(0xFF0284C7),
    accent: Color(0xFF2DD4BF),
    accentLight: Color(0xFF5EEAD4),
    bgPrimary: Color(0xFF040915),
    bgSecondary: Color(0xFF0A1222),
    bgTertiary: Color(0xFF111C31),
    atmospherePrimary: Color(0x300EA5E9),
    atmosphereSecondary: Color(0x222DD4BF),
    textPrimary: Color(0xF2FFFFFF),
    textSecondary: Color(0xB8FFFFFF),
    textMuted: Color(0x78FFFFFF),
    border: Color(0x1EFFFFFF),
    borderLight: Color(0x0EFFFFFF),
    glass: Color(0xA60E1A2E),
    glassBorder: Color(0x2238BDF8),
    glassHover: Color(0x14FFFFFF),
    shadow: Color(0xFF000000),
    glow: Color(0x800EA5E9),
    glowSecondary: Color(0x662DD4BF),
    success: Color(0xFF22C55E),
    warning: Color(0xFFF59E0B),
    danger: Color(0xFFEF4444),
    info: Color(0xFF0EA5E9),
  );

  static const forest = NowenTokens(
    paletteId: NowenPaletteId.forest,
    isDark: true,
    primary: Color(0xFF22C55E),
    primaryLight: Color(0xFF4ADE80),
    primaryDark: Color(0xFF16A34A),
    accent: Color(0xFFA3E635),
    accentLight: Color(0xFFBEF264),
    bgPrimary: Color(0xFF050B08),
    bgSecondary: Color(0xFF0B1410),
    bgTertiary: Color(0xFF122019),
    atmospherePrimary: Color(0x2C22C55E),
    atmosphereSecondary: Color(0x1EA3E635),
    textPrimary: Color(0xF2FFFFFF),
    textSecondary: Color(0xB8FFFFFF),
    textMuted: Color(0x78FFFFFF),
    border: Color(0x1CFFFFFF),
    borderLight: Color(0x0EFFFFFF),
    glass: Color(0xA6111D16),
    glassBorder: Color(0x224ADE80),
    glassHover: Color(0x14FFFFFF),
    shadow: Color(0xFF000000),
    glow: Color(0x8022C55E),
    glowSecondary: Color(0x66A3E635),
    success: Color(0xFF22C55E),
    warning: Color(0xFFF59E0B),
    danger: Color(0xFFEF4444),
    info: Color(0xFF2DD4BF),
  );

  static const midnight = NowenTokens(
    paletteId: NowenPaletteId.midnight,
    isDark: true,
    primary: Color(0xFF6366F1),
    primaryLight: Color(0xFF818CF8),
    primaryDark: Color(0xFF4F46E5),
    accent: Color(0xFFD4A574),
    accentLight: Color(0xFFE5C19B),
    bgPrimary: Color(0xFF070713),
    bgSecondary: Color(0xFF101020),
    bgTertiary: Color(0xFF18182E),
    atmospherePrimary: Color(0x306366F1),
    atmosphereSecondary: Color(0x22D4A574),
    textPrimary: Color(0xF2FFFFFF),
    textSecondary: Color(0xB8FFFFFF),
    textMuted: Color(0x78FFFFFF),
    border: Color(0x1CFFFFFF),
    borderLight: Color(0x0EFFFFFF),
    glass: Color(0xA616162B),
    glassBorder: Color(0x22818CF8),
    glassHover: Color(0x14FFFFFF),
    shadow: Color(0xFF000000),
    glow: Color(0x806366F1),
    glowSecondary: Color(0x66D4A574),
    success: Color(0xFF22C55E),
    warning: Color(0xFFF59E0B),
    danger: Color(0xFFEF4444),
    info: Color(0xFF38BDF8),
  );

  // ─── Solar Clarity 亮色预设 ───

  static const daylight = NowenTokens(
    paletteId: NowenPaletteId.daylight,
    isDark: false,
    primary: Color(0xFF4F46E5),
    primaryLight: Color(0xFF818CF8),
    primaryDark: Color(0xFF3730A3),
    accent: Color(0xFF06B6D4),
    accentLight: Color(0xFF22D3EE),
    bgPrimary: Color(0xFFF7F8FC),
    bgSecondary: Color(0xFFFFFFFF),
    bgTertiary: Color(0xFFEEEFF7),
    atmospherePrimary: Color(0x2C818CF8),
    atmosphereSecondary: Color(0x2222D3EE),
    textPrimary: Color(0xFF151828),
    textSecondary: Color(0xFF4B5168),
    textMuted: Color(0xFF8D93A8),
    border: Color(0x14151828),
    borderLight: Color(0x0A151828),
    glass: Color(0xDEFFFFFF),
    glassBorder: Color(0x164F46E5),
    glassHover: Color(0xF5FFFFFF),
    shadow: Color(0xFF151828),
    glow: Color(0x2B4F46E5),
    glowSecondary: Color(0x2406B6D4),
    success: Color(0xFF16A34A),
    warning: Color(0xFFEA580C),
    danger: Color(0xFFDC2626),
    info: Color(0xFF0891B2),
  );

  static const peach = NowenTokens(
    paletteId: NowenPaletteId.peach,
    isDark: false,
    primary: Color(0xFFF97066),
    primaryLight: Color(0xFFFCA5A5),
    primaryDark: Color(0xFFE11D48),
    accent: Color(0xFFFB923C),
    accentLight: Color(0xFFFDBA74),
    bgPrimary: Color(0xFFFFF8F5),
    bgSecondary: Color(0xFFFFFFFF),
    bgTertiary: Color(0xFFFEECE6),
    atmospherePrimary: Color(0x2DF97066),
    atmosphereSecondary: Color(0x28FDBA74),
    textPrimary: Color(0xFF281917),
    textSecondary: Color(0xFF6B4F4B),
    textMuted: Color(0xFFA88B86),
    border: Color(0x14281917),
    borderLight: Color(0x0A281917),
    glass: Color(0xE0FFFFFF),
    glassBorder: Color(0x1AF97066),
    glassHover: Color(0xF7FFFFFF),
    shadow: Color(0xFF5A2A22),
    glow: Color(0x2BF97066),
    glowSecondary: Color(0x26FB923C),
    success: Color(0xFF16A34A),
    warning: Color(0xFFEA580C),
    danger: Color(0xFFDC2626),
    info: Color(0xFF0891B2),
  );

  static const mint = NowenTokens(
    paletteId: NowenPaletteId.mint,
    isDark: false,
    primary: Color(0xFF10B981),
    primaryLight: Color(0xFF34D399),
    primaryDark: Color(0xFF059669),
    accent: Color(0xFF14B8A6),
    accentLight: Color(0xFF2DD4BF),
    bgPrimary: Color(0xFFF4FCF8),
    bgSecondary: Color(0xFFFFFFFF),
    bgTertiary: Color(0xFFE6F7EF),
    atmospherePrimary: Color(0x2910B981),
    atmosphereSecondary: Color(0x242DD4BF),
    textPrimary: Color(0xFF122620),
    textSecondary: Color(0xFF426358),
    textMuted: Color(0xFF819E94),
    border: Color(0x14122620),
    borderLight: Color(0x0A122620),
    glass: Color(0xE0FFFFFF),
    glassBorder: Color(0x1A10B981),
    glassHover: Color(0xF7FFFFFF),
    shadow: Color(0xFF12362B),
    glow: Color(0x2910B981),
    glowSecondary: Color(0x2414B8A6),
    success: Color(0xFF16A34A),
    warning: Color(0xFFEA580C),
    danger: Color(0xFFDC2626),
    info: Color(0xFF0891B2),
  );

  static const lavender = NowenTokens(
    paletteId: NowenPaletteId.lavender,
    isDark: false,
    primary: Color(0xFF8B5CF6),
    primaryLight: Color(0xFFA78BFA),
    primaryDark: Color(0xFF7C3AED),
    accent: Color(0xFFEC4899),
    accentLight: Color(0xFFF472B6),
    bgPrimary: Color(0xFFFAF7FF),
    bgSecondary: Color(0xFFFFFFFF),
    bgTertiary: Color(0xFFF1EBFE),
    atmospherePrimary: Color(0x2B8B5CF6),
    atmosphereSecondary: Color(0x22F472B6),
    textPrimary: Color(0xFF1E1630),
    textSecondary: Color(0xFF5A4E75),
    textMuted: Color(0xFF968AB2),
    border: Color(0x141E1630),
    borderLight: Color(0x0A1E1630),
    glass: Color(0xE0FFFFFF),
    glassBorder: Color(0x1C8B5CF6),
    glassHover: Color(0xF7FFFFFF),
    shadow: Color(0xFF2D1E52),
    glow: Color(0x2B8B5CF6),
    glowSecondary: Color(0x22EC4899),
    success: Color(0xFF16A34A),
    warning: Color(0xFFEA580C),
    danger: Color(0xFFDC2626),
    info: Color(0xFF0891B2),
  );

  static const sakura = NowenTokens(
    paletteId: NowenPaletteId.sakura,
    isDark: false,
    primary: Color(0xFFEC4899),
    primaryLight: Color(0xFFF472B6),
    primaryDark: Color(0xFFDB2777),
    accent: Color(0xFFFB7185),
    accentLight: Color(0xFFFDA4AF),
    bgPrimary: Color(0xFFFDF5F8),
    bgSecondary: Color(0xFFFFFFFF),
    bgTertiary: Color(0xFFFBE7F0),
    atmospherePrimary: Color(0x2BEC4899),
    atmosphereSecondary: Color(0x24FDA4AF),
    textPrimary: Color(0xFF291420),
    textSecondary: Color(0xFF6B475B),
    textMuted: Color(0xFFA88396),
    border: Color(0x14291420),
    borderLight: Color(0x0A291420),
    glass: Color(0xE0FFFFFF),
    glassBorder: Color(0x1AEC4899),
    glassHover: Color(0xF7FFFFFF),
    shadow: Color(0xFF521B39),
    glow: Color(0x2BEC4899),
    glowSecondary: Color(0x24FB7185),
    success: Color(0xFF16A34A),
    warning: Color(0xFFEA580C),
    danger: Color(0xFFDC2626),
    info: Color(0xFF0891B2),
  );

  static NowenTokens fromPalette(NowenPaletteId id) => switch (id) {
        NowenPaletteId.nebula => nebula,
        NowenPaletteId.aurora => aurora,
        NowenPaletteId.ocean => ocean,
        NowenPaletteId.forest => forest,
        NowenPaletteId.midnight => midnight,
        NowenPaletteId.daylight => daylight,
        NowenPaletteId.peach => peach,
        NowenPaletteId.mint => mint,
        NowenPaletteId.lavender => lavender,
        NowenPaletteId.sakura => sakura,
      };

  static const List<NowenPaletteId> lightPalettes = [
    NowenPaletteId.daylight,
    NowenPaletteId.peach,
    NowenPaletteId.mint,
    NowenPaletteId.lavender,
    NowenPaletteId.sakura,
  ];

  static const List<NowenPaletteId> darkPalettes = [
    NowenPaletteId.nebula,
    NowenPaletteId.aurora,
    NowenPaletteId.ocean,
    NowenPaletteId.forest,
    NowenPaletteId.midnight,
  ];

  @override
  NowenTokens copyWith({
    NowenPaletteId? paletteId,
    bool? isDark,
    Color? primary,
    Color? primaryLight,
    Color? primaryDark,
    Color? accent,
    Color? accentLight,
    Color? bgPrimary,
    Color? bgSecondary,
    Color? bgTertiary,
    Color? atmospherePrimary,
    Color? atmosphereSecondary,
    Color? textPrimary,
    Color? textSecondary,
    Color? textMuted,
    Color? border,
    Color? borderLight,
    Color? glass,
    Color? glassBorder,
    Color? glassHover,
    Color? shadow,
    Color? glow,
    Color? glowSecondary,
    Color? success,
    Color? warning,
    Color? danger,
    Color? info,
  }) {
    return NowenTokens(
      paletteId: paletteId ?? this.paletteId,
      isDark: isDark ?? this.isDark,
      primary: primary ?? this.primary,
      primaryLight: primaryLight ?? this.primaryLight,
      primaryDark: primaryDark ?? this.primaryDark,
      accent: accent ?? this.accent,
      accentLight: accentLight ?? this.accentLight,
      bgPrimary: bgPrimary ?? this.bgPrimary,
      bgSecondary: bgSecondary ?? this.bgSecondary,
      bgTertiary: bgTertiary ?? this.bgTertiary,
      atmospherePrimary: atmospherePrimary ?? this.atmospherePrimary,
      atmosphereSecondary: atmosphereSecondary ?? this.atmosphereSecondary,
      textPrimary: textPrimary ?? this.textPrimary,
      textSecondary: textSecondary ?? this.textSecondary,
      textMuted: textMuted ?? this.textMuted,
      border: border ?? this.border,
      borderLight: borderLight ?? this.borderLight,
      glass: glass ?? this.glass,
      glassBorder: glassBorder ?? this.glassBorder,
      glassHover: glassHover ?? this.glassHover,
      shadow: shadow ?? this.shadow,
      glow: glow ?? this.glow,
      glowSecondary: glowSecondary ?? this.glowSecondary,
      success: success ?? this.success,
      warning: warning ?? this.warning,
      danger: danger ?? this.danger,
      info: info ?? this.info,
    );
  }

  @override
  NowenTokens lerp(ThemeExtension<NowenTokens>? other, double t) {
    if (other is! NowenTokens) return this;
    return NowenTokens(
      paletteId: t < 0.5 ? paletteId : other.paletteId,
      isDark: t < 0.5 ? isDark : other.isDark,
      primary: Color.lerp(primary, other.primary, t) ?? primary,
      primaryLight:
          Color.lerp(primaryLight, other.primaryLight, t) ?? primaryLight,
      primaryDark: Color.lerp(primaryDark, other.primaryDark, t) ?? primaryDark,
      accent: Color.lerp(accent, other.accent, t) ?? accent,
      accentLight: Color.lerp(accentLight, other.accentLight, t) ?? accentLight,
      bgPrimary: Color.lerp(bgPrimary, other.bgPrimary, t) ?? bgPrimary,
      bgSecondary: Color.lerp(bgSecondary, other.bgSecondary, t) ?? bgSecondary,
      bgTertiary: Color.lerp(bgTertiary, other.bgTertiary, t) ?? bgTertiary,
      atmospherePrimary:
          Color.lerp(atmospherePrimary, other.atmospherePrimary, t) ??
              atmospherePrimary,
      atmosphereSecondary:
          Color.lerp(atmosphereSecondary, other.atmosphereSecondary, t) ??
              atmosphereSecondary,
      textPrimary: Color.lerp(textPrimary, other.textPrimary, t) ?? textPrimary,
      textSecondary:
          Color.lerp(textSecondary, other.textSecondary, t) ?? textSecondary,
      textMuted: Color.lerp(textMuted, other.textMuted, t) ?? textMuted,
      border: Color.lerp(border, other.border, t) ?? border,
      borderLight: Color.lerp(borderLight, other.borderLight, t) ?? borderLight,
      glass: Color.lerp(glass, other.glass, t) ?? glass,
      glassBorder: Color.lerp(glassBorder, other.glassBorder, t) ?? glassBorder,
      glassHover: Color.lerp(glassHover, other.glassHover, t) ?? glassHover,
      shadow: Color.lerp(shadow, other.shadow, t) ?? shadow,
      glow: Color.lerp(glow, other.glow, t) ?? glow,
      glowSecondary:
          Color.lerp(glowSecondary, other.glowSecondary, t) ?? glowSecondary,
      success: Color.lerp(success, other.success, t) ?? success,
      warning: Color.lerp(warning, other.warning, t) ?? warning,
      danger: Color.lerp(danger, other.danger, t) ?? danger,
      info: Color.lerp(info, other.info, t) ?? info,
    );
  }
}

/// 稳定哈希语义标签配色（对应 NOWEN Design System Section 9）
class NowenTagStyle {
  final Color background;
  final Color foreground;
  final Color border;

  const NowenTagStyle({
    required this.background,
    required this.foreground,
    required this.border,
  });

  static const _swatches = <Color>[
    Color(0xFF3B82F6), // Blue
    Color(0xFF10B981), // Emerald
    Color(0xFFF59E0B), // Amber
    Color(0xFF8B5CF6), // Violet
    Color(0xFFEC4899), // Pink
    Color(0xFF06B6D4), // Cyan
    Color(0xFFF97316), // Orange
    Color(0xFF84CC16), // Lime
  ];

  static NowenTagStyle forLabel(String label, {required bool isDark}) {
    var hash = 0;
    for (final unit in label.codeUnits) {
      hash = ((hash << 5) - hash + unit) & 0x7FFFFFFF;
    }
    final base = _swatches[hash % _swatches.length];
    return NowenTagStyle(
      background: base.withValues(alpha: isDark ? 0.16 : 0.11),
      foreground: isDark
          ? Color.lerp(base, Colors.white, 0.30)!
          : Color.lerp(base, Colors.black, 0.18)!,
      border: base.withValues(alpha: isDark ? 0.30 : 0.24),
    );
  }
}

/// NOWEN 形状与间距常量
class NowenRadius {
  NowenRadius._();
  static const double badge = 6;
  static const double control = 12;
  static const double card = 16;
  static const double shell = 24;
  static const double pill = 999;
}

/// NOWEN 动效曲线与节奏常量（在克制流畅基础上增加灵动弹性）
class NowenMotion {
  NowenMotion._();

  static const Curve standard = Cubic(0.4, 0.0, 0.2, 1.0);
  static const Curve premium = Cubic(0.22, 1.0, 0.36, 1.0);
  static const Curve playful = Curves.easeOutBack;

  static const Duration fast = Duration(milliseconds: 160);
  static const Duration normal = Duration(milliseconds: 280);
  static const Duration entrance = Duration(milliseconds: 420);
  static const Duration breathing = Duration(milliseconds: 2800);
}
