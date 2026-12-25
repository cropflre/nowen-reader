import 'dart:math' as math;
import 'dart:ui';

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';

import '../app/nowen_tokens.dart';
import '../l10n/app_localizations.dart';

/// ─── NOWEN 三层氛围背景（移动端性能友好：静态多层渐变，无耗电超大模糊球） ───
class NowenBackdrop extends StatelessWidget {
  final Widget child;
  final bool showTopAura;
  final bool showBottomAura;

  const NowenBackdrop({
    super.key,
    required this.child,
    this.showTopAura = true,
    this.showBottomAura = true,
  });

  @override
  Widget build(BuildContext context) {
    final t = NowenTokens.of(context);
    return DecoratedBox(
      decoration: BoxDecoration(color: t.bgPrimary),
      child: Stack(
        fit: StackFit.expand,
        children: [
          if (showTopAura)
            Positioned.fill(
              child: IgnorePointer(
                child: DecoratedBox(
                  decoration: BoxDecoration(
                    gradient: RadialGradient(
                      center: const Alignment(-0.55, -0.92),
                      radius: 0.95,
                      colors: [
                        t.atmospherePrimary,
                        t.atmosphereSecondary
                            .withValues(alpha: t.isDark ? 0.10 : 0.12),
                        Colors.transparent,
                      ],
                      stops: const [0.0, 0.42, 1.0],
                    ),
                  ),
                ),
              ),
            ),
          if (showBottomAura)
            Positioned.fill(
              child: IgnorePointer(
                child: DecoratedBox(
                  decoration: BoxDecoration(
                    gradient: RadialGradient(
                      center: const Alignment(0.85, 0.92),
                      radius: 0.72,
                      colors: [
                        t.atmosphereSecondary
                            .withValues(alpha: t.isDark ? 0.18 : 0.22),
                        Colors.transparent,
                      ],
                      stops: const [0.0, 1.0],
                    ),
                  ),
                ),
              ),
            ),
          child,
        ],
      ),
    );
  }
}

/// ─── 灵动 Q 弹按压反馈 ───
/// 按下微缩、松手带轻盈弹簧回弹，同时自动尊重 reduced-motion 设置。
class NowenBouncyTap extends StatefulWidget {
  final Widget child;
  final VoidCallback? onTap;
  final VoidCallback? onLongPress;
  final double scaleDown;
  final bool haptic;

  const NowenBouncyTap({
    super.key,
    required this.child,
    this.onTap,
    this.onLongPress,
    this.scaleDown = 0.95,
    this.haptic = true,
  });

  @override
  State<NowenBouncyTap> createState() => _NowenBouncyTapState();
}

class _NowenBouncyTapState extends State<NowenBouncyTap>
    with SingleTickerProviderStateMixin {
  late final AnimationController _ctrl;
  late Animation<double> _scale;

  @override
  void initState() {
    super.initState();
    _ctrl = AnimationController(
      vsync: this,
      duration: const Duration(milliseconds: 110),
      reverseDuration: const Duration(milliseconds: 340),
    );
    _scale = Tween<double>(begin: 1.0, end: widget.scaleDown).animate(
      CurvedAnimation(
        parent: _ctrl,
        curve: Curves.easeOutCubic,
        reverseCurve: NowenMotion.playful,
      ),
    );
  }

  @override
  void didUpdateWidget(covariant NowenBouncyTap oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (oldWidget.scaleDown != widget.scaleDown) {
      _scale = Tween<double>(begin: 1.0, end: widget.scaleDown).animate(
        CurvedAnimation(
          parent: _ctrl,
          curve: Curves.easeOutCubic,
          reverseCurve: NowenMotion.playful,
        ),
      );
    }
  }

  @override
  void dispose() {
    _ctrl.dispose();
    super.dispose();
  }

  bool get _enabled => widget.onTap != null || widget.onLongPress != null;

  @override
  Widget build(BuildContext context) {
    final reduceMotion = MediaQuery.disableAnimationsOf(context);
    return GestureDetector(
      behavior: HitTestBehavior.opaque,
      onTapDown: _enabled && !reduceMotion ? (_) => _ctrl.forward() : null,
      onTapUp: _enabled && !reduceMotion ? (_) => _ctrl.reverse() : null,
      onTapCancel: _enabled && !reduceMotion ? () => _ctrl.reverse() : null,
      onTap: widget.onTap == null
          ? null
          : () {
              if (widget.haptic) HapticFeedback.lightImpact();
              widget.onTap?.call();
            },
      onLongPress: widget.onLongPress,
      child: reduceMotion
          ? widget.child
          : AnimatedBuilder(
              animation: _scale,
              builder: (context, child) => Transform.scale(
                scale: _scale.value,
                child: child,
              ),
              child: widget.child,
            ),
    );
  }
}

/// ─── NOWEN 玻璃卡片原语 ───
class NowenGlassCard extends StatelessWidget {
  final Widget child;
  final EdgeInsetsGeometry? padding;
  final double radius;
  final VoidCallback? onTap;
  final VoidCallback? onLongPress;
  final Gradient? gradient;
  final Color? color;
  final Color? borderColor;
  final bool blur;
  final bool elevated;

  const NowenGlassCard({
    super.key,
    required this.child,
    this.padding,
    this.radius = NowenRadius.card,
    this.onTap,
    this.onLongPress,
    this.gradient,
    this.color,
    this.borderColor,
    this.blur = false,
    this.elevated = true,
  });

  @override
  Widget build(BuildContext context) {
    final t = NowenTokens.of(context);
    final br = BorderRadius.circular(radius);

    Widget surface = Container(
      decoration: BoxDecoration(
        color: gradient == null ? (color ?? t.glass) : null,
        gradient: gradient,
        borderRadius: br,
        border: Border.all(
          color: borderColor ?? t.glassBorder,
          width: 1,
        ),
        boxShadow: elevated ? t.cardShadows : null,
      ),
      child: ClipRRect(
        borderRadius: br,
        child: Material(
          color: Colors.transparent,
          child: Padding(
            padding: padding ?? EdgeInsets.zero,
            child: child,
          ),
        ),
      ),
    );

    if (blur) {
      surface = ClipRRect(
        borderRadius: br,
        child: BackdropFilter(
          filter: ImageFilter.blur(sigmaX: 16, sigmaY: 16),
          child: surface,
        ),
      );
    }

    if (onTap != null || onLongPress != null) {
      return NowenBouncyTap(
        onTap: onTap,
        onLongPress: onLongPress,
        scaleDown: 0.97,
        child: surface,
      );
    }
    return surface;
  }
}

bool _allowAmbientLoop(BuildContext context) {
  if (MediaQuery.disableAnimationsOf(context)) return false;
  final bindingName = WidgetsBinding.instance.runtimeType.toString();
  if (bindingName.contains('Test')) return false;
  return true;
}

/// ─── 轻呼吸能量状态点（2.8 秒柔和呼吸，低对比不刺眼） ───
class NowenBreathingDot extends StatefulWidget {
  final Color? color;
  final double size;
  final bool animate;

  const NowenBreathingDot({
    super.key,
    this.color,
    this.size = 8,
    this.animate = true,
  });

  @override
  State<NowenBreathingDot> createState() => _NowenBreathingDotState();
}

class _NowenBreathingDotState extends State<NowenBreathingDot>
    with SingleTickerProviderStateMixin {
  late final AnimationController _ctrl;

  @override
  void initState() {
    super.initState();
    _ctrl = AnimationController(
      vsync: this,
      duration: NowenMotion.breathing,
    );
  }

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    _syncLoop();
  }

  @override
  void didUpdateWidget(covariant NowenBreathingDot oldWidget) {
    super.didUpdateWidget(oldWidget);
    _syncLoop();
  }

  void _syncLoop() {
    final shouldRun = widget.animate && _allowAmbientLoop(context);
    if (shouldRun && !_ctrl.isAnimating) {
      _ctrl.repeat(reverse: true);
    } else if (!shouldRun && _ctrl.isAnimating) {
      _ctrl.stop();
    }
  }

  @override
  void dispose() {
    _ctrl.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final t = NowenTokens.of(context);
    final dotColor = widget.color ?? t.accent;

    if (!widget.animate || !_allowAmbientLoop(context)) {
      return Container(
        width: widget.size,
        height: widget.size,
        decoration: BoxDecoration(
          color: dotColor,
          shape: BoxShape.circle,
        ),
      );
    }

    return AnimatedBuilder(
      animation: _ctrl,
      builder: (context, _) {
        final v = Curves.easeInOut.transform(_ctrl.value);
        return SizedBox(
          width: widget.size * 2.1,
          height: widget.size * 2.1,
          child: Stack(
            alignment: Alignment.center,
            children: [
              Transform.scale(
                scale: 1.0 + v * 0.9,
                child: Container(
                  width: widget.size,
                  height: widget.size,
                  decoration: BoxDecoration(
                    color: dotColor.withValues(alpha: (1 - v) * 0.42),
                    shape: BoxShape.circle,
                  ),
                ),
              ),
              Container(
                width: widget.size,
                height: widget.size,
                decoration: BoxDecoration(
                  color: dotColor,
                  shape: BoxShape.circle,
                  boxShadow: t.isDark
                      ? [
                          BoxShadow(
                            color: dotColor.withValues(alpha: 0.65),
                            blurRadius: 6,
                          ),
                        ]
                      : null,
                ),
              ),
            ],
          ),
        );
      },
    );
  }
}

/// ─── 轻盈漂浮小图标容器（用于俏皮空状态与装饰） ───
class NowenFloatingIcon extends StatefulWidget {
  final IconData icon;
  final Color? color;
  final double boxSize;
  final double iconSize;

  const NowenFloatingIcon({
    super.key,
    required this.icon,
    this.color,
    this.boxSize = 76,
    this.iconSize = 34,
  });

  @override
  State<NowenFloatingIcon> createState() => _NowenFloatingIconState();
}

class _NowenFloatingIconState extends State<NowenFloatingIcon>
    with SingleTickerProviderStateMixin {
  late final AnimationController _ctrl;

  @override
  void initState() {
    super.initState();
    _ctrl = AnimationController(
      vsync: this,
      duration: const Duration(milliseconds: 2600),
    );
  }

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    final shouldRun = _allowAmbientLoop(context);
    if (shouldRun && !_ctrl.isAnimating) {
      _ctrl.repeat();
    } else if (!shouldRun && _ctrl.isAnimating) {
      _ctrl.stop();
    }
  }

  @override
  void dispose() {
    _ctrl.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final t = NowenTokens.of(context);
    final accent = widget.color ?? t.primary;
    final animate = _allowAmbientLoop(context);

    final badge = Container(
      width: widget.boxSize,
      height: widget.boxSize,
      decoration: BoxDecoration(
        gradient: LinearGradient(
          begin: Alignment.topLeft,
          end: Alignment.bottomRight,
          colors: [
            accent.withValues(alpha: t.isDark ? 0.24 : 0.16),
            t.accent.withValues(alpha: t.isDark ? 0.16 : 0.10),
          ],
        ),
        borderRadius: BorderRadius.circular(NowenRadius.shell),
        border: Border.all(
          color: accent.withValues(alpha: t.isDark ? 0.35 : 0.22),
        ),
        boxShadow: [
          BoxShadow(
            color: accent.withValues(alpha: t.isDark ? 0.22 : 0.14),
            blurRadius: 22,
            offset: const Offset(0, 8),
          ),
        ],
      ),
      child: Icon(widget.icon, size: widget.iconSize, color: accent),
    );

    if (!animate) return badge;

    return AnimatedBuilder(
      animation: _ctrl,
      builder: (context, child) {
        final dy = math.sin(_ctrl.value * math.pi * 2) * 5.0;
        final rot = math.sin(_ctrl.value * math.pi * 2) * 0.03;
        return Transform.translate(
          offset: Offset(0, dy),
          child: Transform.rotate(angle: rot, child: child),
        );
      },
      child: badge,
    );
  }
}

/// ─── NOWEN 分区标题（彩色圆润图标井 + 轻呼吸光点 + 计数胶囊 + 右侧控件） ───
class NowenSectionHeader extends StatelessWidget {
  final String title;
  final IconData icon;
  final Color? iconColor;
  final String? badge;
  final bool showBreathingDot;
  final Widget? trailing;
  final VoidCallback? onTap;

  const NowenSectionHeader({
    super.key,
    required this.title,
    required this.icon,
    this.iconColor,
    this.badge,
    this.showBreathingDot = false,
    this.trailing,
    this.onTap,
  });

  @override
  Widget build(BuildContext context) {
    final t = NowenTokens.of(context);
    final accent = iconColor ?? t.primary;

    final row = Row(
      children: [
        Stack(
          clipBehavior: Clip.none,
          children: [
            Container(
              width: 32,
              height: 32,
              decoration: BoxDecoration(
                color: accent.withValues(alpha: t.isDark ? 0.20 : 0.12),
                borderRadius: BorderRadius.circular(10),
                border: Border.all(
                  color: accent.withValues(alpha: t.isDark ? 0.32 : 0.20),
                ),
              ),
              child: Icon(icon, size: 17, color: accent),
            ),
            if (showBreathingDot)
              Positioned(
                top: -3,
                right: -3,
                child: NowenBreathingDot(color: t.accent, size: 6),
              ),
          ],
        ),
        const SizedBox(width: 10),
        Text(
          title,
          style: TextStyle(
            fontSize: 17,
            fontWeight: FontWeight.w700,
            color: t.textPrimary,
            letterSpacing: -0.2,
          ),
        ),
        if (badge != null && badge!.isNotEmpty) ...[
          const SizedBox(width: 8),
          Container(
            padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 2.5),
            decoration: BoxDecoration(
              gradient: t.softEnergyGradient,
              borderRadius: BorderRadius.circular(NowenRadius.pill),
              border: Border.all(
                color: t.primary.withValues(alpha: t.isDark ? 0.30 : 0.18),
              ),
            ),
            child: Text(
              badge!,
              style: TextStyle(
                fontSize: 11,
                fontWeight: FontWeight.w700,
                color: t.primary,
                fontFeatures: const [FontFeature.tabularFigures()],
              ),
            ),
          ),
        ],
        const Spacer(),
        if (trailing != null) trailing!,
      ],
    );

    if (onTap == null) return row;
    return GestureDetector(
      behavior: HitTestBehavior.opaque,
      onTap: onTap,
      child: row,
    );
  }
}

/// ─── 稳定哈希彩色语义标签胶囊（俏皮圆润 + 弹性点击） ───
class NowenTagPill extends StatelessWidget {
  final String label;
  final bool selected;
  final VoidCallback? onTap;
  final IconData? icon;

  const NowenTagPill({
    super.key,
    required this.label,
    this.selected = false,
    this.onTap,
    this.icon,
  });

  @override
  Widget build(BuildContext context) {
    final t = NowenTokens.of(context);
    final style = NowenTagStyle.forLabel(label, isDark: t.isDark);

    final pill = AnimatedContainer(
      duration: NowenMotion.fast,
      curve: NowenMotion.standard,
      padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 7),
      decoration: BoxDecoration(
        color: selected ? style.foreground : style.background,
        borderRadius: BorderRadius.circular(NowenRadius.pill),
        border: Border.all(
          color: selected ? style.foreground : style.border,
          width: 1,
        ),
        boxShadow: selected
            ? [
                BoxShadow(
                  color: style.foreground.withValues(alpha: 0.28),
                  blurRadius: 10,
                  offset: const Offset(0, 3),
                ),
              ]
            : null,
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          if (icon != null) ...[
            Icon(
              icon,
              size: 13,
              color: selected ? Colors.white : style.foreground,
            ),
            const SizedBox(width: 5),
          ],
          Text(
            label,
            maxLines: 1,
            overflow: TextOverflow.ellipsis,
            style: TextStyle(
              fontSize: 12,
              fontWeight: selected ? FontWeight.w700 : FontWeight.w600,
              color: selected ? Colors.white : style.foreground,
            ),
          ),
        ],
      ),
    );

    if (onTap == null) return pill;
    return NowenBouncyTap(
      onTap: onTap,
      scaleDown: 0.93,
      child: pill,
    );
  }
}

/// ─── 共享布局滑动胶囊分段器（灵动弹性滑块） ───
class NowenSegmentItem {
  final IconData icon;
  final String label;

  const NowenSegmentItem({required this.icon, required this.label});
}

class NowenSegmentedCapsule extends StatelessWidget {
  final List<NowenSegmentItem> items;
  final int selectedIndex;
  final ValueChanged<int> onChanged;

  const NowenSegmentedCapsule({
    super.key,
    required this.items,
    required this.selectedIndex,
    required this.onChanged,
  });

  @override
  Widget build(BuildContext context) {
    final t = NowenTokens.of(context);
    final count = items.length;
    if (count == 0) return const SizedBox.shrink();

    final clamped = selectedIndex.clamp(0, count - 1);
    final alignX = count == 1 ? 0.0 : -1.0 + (2.0 * clamped / (count - 1));

    return Container(
      height: 44,
      padding: const EdgeInsets.all(4),
      decoration: BoxDecoration(
        color: t.glass,
        borderRadius: BorderRadius.circular(NowenRadius.card),
        border: Border.all(color: t.glassBorder),
        boxShadow: t.isDark ? null : t.cardShadows,
      ),
      child: Stack(
        children: [
          AnimatedAlign(
            duration: const Duration(milliseconds: 340),
            curve: NowenMotion.playful,
            alignment: Alignment(alignX, 0),
            child: FractionallySizedBox(
              widthFactor: 1 / count,
              heightFactor: 1,
              child: DecoratedBox(
                decoration: BoxDecoration(
                  gradient: t.energyGradient,
                  borderRadius: BorderRadius.circular(NowenRadius.control),
                  boxShadow: [
                    BoxShadow(
                      color:
                          t.primary.withValues(alpha: t.isDark ? 0.42 : 0.28),
                      blurRadius: 12,
                      offset: const Offset(0, 3),
                    ),
                  ],
                ),
              ),
            ),
          ),
          Row(
            children: [
              for (int i = 0; i < count; i++)
                Expanded(
                  child: GestureDetector(
                    behavior: HitTestBehavior.opaque,
                    onTap: () {
                      if (i != clamped) {
                        HapticFeedback.selectionClick();
                        onChanged(i);
                      }
                    },
                    child: Padding(
                      padding: const EdgeInsets.symmetric(horizontal: 6),
                      child: Center(
                        child: AnimatedDefaultTextStyle(
                          duration: NowenMotion.fast,
                          style: TextStyle(
                            fontSize: 13,
                            fontWeight: i == clamped
                                ? FontWeight.w700
                                : FontWeight.w600,
                            color:
                                i == clamped ? Colors.white : t.textSecondary,
                          ),
                          child: Row(
                            mainAxisAlignment: MainAxisAlignment.center,
                            mainAxisSize: MainAxisSize.min,
                            children: [
                              Icon(
                                items[i].icon,
                                size: 16,
                                color: i == clamped
                                    ? Colors.white
                                    : t.textSecondary,
                              ),
                              const SizedBox(width: 6),
                              Flexible(
                                child: Text(
                                  items[i].label,
                                  maxLines: 1,
                                  overflow: TextOverflow.ellipsis,
                                ),
                              ),
                            ],
                          ),
                        ),
                      ),
                    ),
                  ),
                ),
            ],
          ),
        ],
      ),
    );
  }
}

/// ─── 顶部操作栏圆润玻璃图标按钮（符合 40px 移动端热区规范） ───
class NowenIconPillButton extends StatelessWidget {
  final IconData icon;
  final String tooltip;
  final VoidCallback onTap;
  final bool highlighted;

  const NowenIconPillButton({
    super.key,
    required this.icon,
    required this.tooltip,
    required this.onTap,
    this.highlighted = false,
  });

  @override
  Widget build(BuildContext context) {
    final t = NowenTokens.of(context);
    return Tooltip(
      message: tooltip,
      child: NowenBouncyTap(
        onTap: onTap,
        scaleDown: 0.90,
        child: Container(
          width: 34,
          height: 34,
          margin: const EdgeInsets.symmetric(horizontal: 2),
          decoration: BoxDecoration(
            color: highlighted
                ? t.primary.withValues(alpha: t.isDark ? 0.25 : 0.14)
                : t.glass,
            borderRadius: BorderRadius.circular(11),
            border: Border.all(
              color: highlighted
                  ? t.primary.withValues(alpha: 0.45)
                  : t.glassBorder,
            ),
          ),
          child: Icon(
            icon,
            size: 18,
            color: highlighted ? t.primary : t.textPrimary,
          ),
        ),
      ),
    );
  }
}

/// ─── 灵动时间问候小语（首页趣味陪伴感，支持中英双语） ───
({String greeting, IconData icon}) nowenTimeGreeting(AppLocalizations l10n) {
  final hour = DateTime.now().hour;
  if (hour >= 5 && hour < 11) {
    return (
      greeting: l10n.translate('greeting_morning'),
      icon: Icons.wb_sunny_rounded,
    );
  } else if (hour >= 11 && hour < 14) {
    return (
      greeting: l10n.translate('greeting_noon'),
      icon: Icons.coffee_rounded,
    );
  } else if (hour >= 14 && hour < 18) {
    return (
      greeting: l10n.translate('greeting_afternoon'),
      icon: Icons.auto_stories_rounded,
    );
  } else if (hour >= 18 && hour < 23) {
    return (
      greeting: l10n.translate('greeting_evening'),
      icon: Icons.nights_stay_rounded,
    );
  }
  return (
    greeting: l10n.translate('greeting_night'),
    icon: Icons.bedtime_rounded,
  );
}
