import 'dart:ui';

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:go_router/go_router.dart';

import '../../app/nowen_tokens.dart';
import '../../l10n/app_localizations.dart';

/// 底部导航壳 — NOWEN 悬浮能量玻璃胶囊 Dock（安全区感知 + 灵动弹性滑块）
class AppShell extends StatelessWidget {
  final StatefulNavigationShell navigationShell;
  const AppShell({super.key, required this.navigationShell});

  /// 提供给各 Tab 页面底部的安全留白高度，避免内容被悬浮 Dock 遮挡。
  static const double dockClearance = 104;

  void _onTap(int index) {
    HapticFeedback.selectionClick();
    navigationShell.goBranch(
      index,
      initialLocation: index == navigationShell.currentIndex,
    );
  }

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    final items = <_DockItem>[
      _DockItem(
        icon: Icons.library_books_outlined,
        selectedIcon: Icons.library_books_rounded,
        label: l10n.navHome,
      ),
      _DockItem(
        icon: Icons.search_rounded,
        selectedIcon: Icons.travel_explore_rounded,
        label: l10n.navSearch,
      ),
      _DockItem(
        icon: Icons.insights_outlined,
        selectedIcon: Icons.insights_rounded,
        label: l10n.navStats,
      ),
      _DockItem(
        icon: Icons.person_outline_rounded,
        selectedIcon: Icons.person_rounded,
        label: l10n.navSettings,
      ),
    ];

    return Scaffold(
      extendBody: true,
      body: navigationShell,
      bottomNavigationBar: NowenFloatingDock(
        items: items,
        currentIndex: navigationShell.currentIndex,
        onTap: _onTap,
      ),
    );
  }
}

class _DockItem {
  final IconData icon;
  final IconData selectedIcon;
  final String label;

  const _DockItem({
    required this.icon,
    required this.selectedIcon,
    required this.label,
  });
}

class NowenFloatingDock extends StatelessWidget {
  final List<_DockItem> items;
  final int currentIndex;
  final ValueChanged<int> onTap;

  const NowenFloatingDock({
    super.key,
    required this.items,
    required this.currentIndex,
    required this.onTap,
  });

  @override
  Widget build(BuildContext context) {
    final t = NowenTokens.of(context);
    final reduceMotion = MediaQuery.disableAnimationsOf(context);
    final count = items.length;
    final selected = currentIndex.clamp(0, count - 1);
    final alignX = count <= 1 ? 0.0 : -1.0 + (2.0 * selected / (count - 1));

    return SafeArea(
      top: false,
      minimum: const EdgeInsets.fromLTRB(18, 0, 18, 12),
      child: Center(
        heightFactor: 1,
        child: ConstrainedBox(
          constraints: const BoxConstraints(maxWidth: 440),
          child: Container(
            height: 66,
            decoration: BoxDecoration(
              borderRadius: BorderRadius.circular(28),
              boxShadow: t.floatingShadows,
            ),
            child: ClipRRect(
              borderRadius: BorderRadius.circular(28),
              child: BackdropFilter(
                filter: ImageFilter.blur(sigmaX: 18, sigmaY: 18),
                child: Container(
                  padding: const EdgeInsets.all(6),
                  decoration: BoxDecoration(
                    color: t.isDark
                        ? t.bgSecondary.withValues(alpha: 0.84)
                        : Colors.white.withValues(alpha: 0.88),
                    borderRadius: BorderRadius.circular(28),
                    border: Border.all(
                      color: t.isDark
                          ? t.glassBorder.withValues(alpha: 0.22)
                          : t.glassBorder,
                      width: 1,
                    ),
                  ),
                  child: Stack(
                    children: [
                      // 共享布局弹性高亮胶囊
                      AnimatedAlign(
                        duration: reduceMotion
                            ? Duration.zero
                            : const Duration(milliseconds: 380),
                        curve: NowenMotion.playful,
                        alignment: Alignment(alignX, 0),
                        child: FractionallySizedBox(
                          widthFactor: 1 / count,
                          heightFactor: 1,
                          child: Container(
                            decoration: BoxDecoration(
                              gradient: t.softEnergyGradient,
                              borderRadius: BorderRadius.circular(22),
                              border: Border.all(
                                color: t.primary.withValues(
                                  alpha: t.isDark ? 0.36 : 0.22,
                                ),
                                width: 1,
                              ),
                              boxShadow: t.isDark
                                  ? [
                                      BoxShadow(
                                        color: t.glow.withValues(alpha: 0.22),
                                        blurRadius: 14,
                                        spreadRadius: -2,
                                      ),
                                    ]
                                  : null,
                            ),
                          ),
                        ),
                      ),
                      // Tab 按钮行
                      Row(
                        children: [
                          for (int i = 0; i < count; i++)
                            Expanded(
                              child: _DockTabButton(
                                item: items[i],
                                selected: i == selected,
                                reduceMotion: reduceMotion,
                                onTap: () => onTap(i),
                              ),
                            ),
                        ],
                      ),
                    ],
                  ),
                ),
              ),
            ),
          ),
        ),
      ),
    );
  }
}

class _DockTabButton extends StatelessWidget {
  final _DockItem item;
  final bool selected;
  final bool reduceMotion;
  final VoidCallback onTap;

  const _DockTabButton({
    required this.item,
    required this.selected,
    required this.reduceMotion,
    required this.onTap,
  });

  @override
  Widget build(BuildContext context) {
    final t = NowenTokens.of(context);
    final activeColor = t.isDark ? t.primaryLight : t.primary;
    final inactiveColor = t.textMuted;

    return Semantics(
      button: true,
      selected: selected,
      label: item.label,
      child: GestureDetector(
        behavior: HitTestBehavior.opaque,
        onTap: onTap,
        child: SizedBox(
          height: double.infinity,
          child: Column(
            mainAxisAlignment: MainAxisAlignment.center,
            children: [
              AnimatedSlide(
                duration: reduceMotion
                    ? Duration.zero
                    : const Duration(milliseconds: 280),
                curve: NowenMotion.playful,
                offset: selected ? const Offset(0, -0.06) : Offset.zero,
                child: AnimatedScale(
                  duration: reduceMotion
                      ? Duration.zero
                      : const Duration(milliseconds: 300),
                  curve: NowenMotion.playful,
                  scale: selected ? 1.12 : 1.0,
                  child: Icon(
                    selected ? item.selectedIcon : item.icon,
                    size: 22,
                    color: selected ? activeColor : inactiveColor,
                  ),
                ),
              ),
              const SizedBox(height: 2),
              Row(
                mainAxisSize: MainAxisSize.min,
                children: [
                  AnimatedContainer(
                    duration: reduceMotion
                        ? Duration.zero
                        : const Duration(milliseconds: 220),
                    curve: NowenMotion.standard,
                    width: selected ? 5 : 0,
                    height: selected ? 5 : 0,
                    margin: EdgeInsets.only(right: selected ? 4 : 0),
                    decoration: BoxDecoration(
                      gradient: t.energyGradient,
                      shape: BoxShape.circle,
                    ),
                  ),
                  AnimatedDefaultTextStyle(
                    duration: NowenMotion.fast,
                    style: TextStyle(
                      fontSize: 11,
                      fontWeight: selected ? FontWeight.w700 : FontWeight.w500,
                      color: selected ? activeColor : inactiveColor,
                      letterSpacing: selected ? 0.1 : 0,
                    ),
                    child: Text(
                      item.label,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                    ),
                  ),
                ],
              ),
            ],
          ),
        ),
      ),
    );
  }
}
