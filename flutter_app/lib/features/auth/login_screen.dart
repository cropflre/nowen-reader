import 'dart:math' as math;

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';

import '../../app/nowen_tokens.dart';
import '../../data/models/server_branding.dart';
import '../../data/providers/auth_provider.dart';
import '../../data/providers/server_branding_provider.dart';
import '../../l10n/app_localizations.dart';
import '../../widgets/animations.dart';
import '../../widgets/nowen_ui.dart';
import '../../widgets/server_logo.dart';

enum _ActiveField { none, username, nickname, password }

bool _allowLoginAmbientMotion(BuildContext context) {
  if (MediaQuery.disableAnimationsOf(context)) return false;
  final bindingName = WidgetsBinding.instance.runtimeType.toString();
  if (bindingName.contains('Test')) return false;
  return true;
}

/// 登录 & 注册页面 — NOWEN 灵动俏皮风格
class LoginScreen extends ConsumerStatefulWidget {
  const LoginScreen({super.key});

  @override
  ConsumerState<LoginScreen> createState() => _LoginScreenState();
}

class _LoginScreenState extends ConsumerState<LoginScreen>
    with TickerProviderStateMixin {
  final _usernameCtrl = TextEditingController();
  final _passwordCtrl = TextEditingController();
  final _nicknameCtrl = TextEditingController();

  final _usernameFocus = FocusNode();
  final _nicknameFocus = FocusNode();
  final _passwordFocus = FocusNode();

  bool _isRegister = false;
  bool _obscurePassword = true;
  _ActiveField _activeField = _ActiveField.none;
  int _boopIndex = -1;
  String? _lastError;

  late final AnimationController _ambientCtrl;
  late final AnimationController _logoPopCtrl;
  late final AnimationController _shakeCtrl;

  @override
  void initState() {
    super.initState();
    _ambientCtrl = AnimationController(
      vsync: this,
      duration: const Duration(milliseconds: 5200),
    );
    _logoPopCtrl = AnimationController(
      vsync: this,
      duration: const Duration(milliseconds: 560),
    );
    _shakeCtrl = AnimationController(
      vsync: this,
      duration: const Duration(milliseconds: 420),
    );

    _usernameFocus.addListener(_handleFocusChange);
    _nicknameFocus.addListener(_handleFocusChange);
    _passwordFocus.addListener(_handleFocusChange);

    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (!mounted) return;
      final state = ref.read(authProvider);
      if (state.needsSetup) {
        setState(() => _isRegister = true);
      }
    });
  }

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    final runAmbient = _allowLoginAmbientMotion(context);
    if (runAmbient && !_ambientCtrl.isAnimating) {
      _ambientCtrl.repeat();
    } else if (!runAmbient && _ambientCtrl.isAnimating) {
      _ambientCtrl.stop();
    }
  }

  void _handleFocusChange() {
    final next = _passwordFocus.hasFocus
        ? _ActiveField.password
        : _nicknameFocus.hasFocus
            ? _ActiveField.nickname
            : _usernameFocus.hasFocus
                ? _ActiveField.username
                : _ActiveField.none;
    if (next != _activeField && mounted) {
      setState(() {
        _activeField = next;
        if (next != _ActiveField.none) {
          _boopIndex = -1;
        }
      });
    }
  }

  void _boopLogo() {
    HapticFeedback.lightImpact();
    setState(() {
      _boopIndex = (_boopIndex + 1) % 3;
    });
    if (!MediaQuery.disableAnimationsOf(context)) {
      _logoPopCtrl.forward(from: 0);
    }
  }

  void _triggerShake() {
    if (!MediaQuery.disableAnimationsOf(context)) {
      _shakeCtrl.forward(from: 0);
    }
  }

  @override
  void dispose() {
    _ambientCtrl.dispose();
    _logoPopCtrl.dispose();
    _shakeCtrl.dispose();
    _usernameFocus.removeListener(_handleFocusChange);
    _nicknameFocus.removeListener(_handleFocusChange);
    _passwordFocus.removeListener(_handleFocusChange);
    _usernameFocus.dispose();
    _nicknameFocus.dispose();
    _passwordFocus.dispose();
    _usernameCtrl.dispose();
    _passwordCtrl.dispose();
    _nicknameCtrl.dispose();
    super.dispose();
  }

  Future<void> _submit() async {
    final username = _usernameCtrl.text.trim();
    final password = _passwordCtrl.text.trim();
    final nickname = _nicknameCtrl.text.trim();

    if (username.isEmpty || password.isEmpty) {
      HapticFeedback.selectionClick();
      _triggerShake();
      return;
    }

    HapticFeedback.lightImpact();
    setState(() => _boopIndex = -1);
    ref.read(authProvider.notifier).clearError();

    bool ok;
    if (_isRegister) {
      ok = await ref
          .read(authProvider.notifier)
          .register(username, password, nickname);
    } else {
      ok = await ref.read(authProvider.notifier).login(username, password);
    }

    if (ok && mounted) {
      context.go('/');
    } else if (mounted) {
      _triggerShake();
    }
  }

  _LoginMood _resolveMood(
    AppLocalizations l10n,
    NowenTokens t,
    AuthState authState,
  ) {
    if (authState.isLoading) {
      return _LoginMood(
        icon: Icons.rocket_launch_rounded,
        text: l10n.translate('login_mood_submitting'),
        color: t.primary,
      );
    }
    if (authState.error != null) {
      return _LoginMood(
        icon: Icons.sentiment_dissatisfied_rounded,
        text: l10n.translate('login_mood_error'),
        color: t.danger,
      );
    }
    if (_boopIndex >= 0) {
      const keys = [
        'login_mood_boop_1',
        'login_mood_boop_2',
        'login_mood_boop_3',
      ];
      const icons = [
        Icons.bookmark_added_rounded,
        Icons.auto_stories_rounded,
        Icons.auto_awesome_rounded,
      ];
      return _LoginMood(
        icon: icons[_boopIndex % icons.length],
        text: l10n.translate(keys[_boopIndex % keys.length]),
        color: t.accent,
      );
    }
    if (_activeField == _ActiveField.password) {
      return _obscurePassword
          ? _LoginMood(
              icon: Icons.shield_moon_rounded,
              text: l10n.translate('login_mood_password_hidden'),
              color: t.primary,
            )
          : _LoginMood(
              icon: Icons.visibility_rounded,
              text: l10n.translate('login_mood_password_visible'),
              color: t.warning,
            );
    }
    if (_activeField == _ActiveField.username ||
        _activeField == _ActiveField.nickname) {
      return _LoginMood(
        icon: Icons.waving_hand_rounded,
        text: l10n.translate('login_mood_username'),
        color: t.accent,
      );
    }
    if (authState.needsSetup) {
      return _LoginMood(
        icon: Icons.celebration_rounded,
        text: l10n.translate('login_mood_setup'),
        color: t.primary,
      );
    }
    if (_isRegister) {
      return _LoginMood(
        icon: Icons.auto_awesome_rounded,
        text: l10n.translate('login_mood_register'),
        color: t.accent,
      );
    }
    return _LoginMood(
      icon: Icons.auto_stories_rounded,
      text: l10n.translate('login_mood_idle'),
      color: t.primary,
    );
  }

  @override
  Widget build(BuildContext context) {
    final authState = ref.watch(authProvider);
    final t = NowenTokens.of(context);
    final l10n = AppLocalizations.of(context);
    final ambientActive = _allowLoginAmbientMotion(context);

    if (authState.error != null && authState.error != _lastError) {
      _lastError = authState.error;
      WidgetsBinding.instance.addPostFrameCallback((_) {
        if (mounted) _triggerShake();
      });
    } else if (authState.error == null) {
      _lastError = null;
    }

    final mood = _resolveMood(l10n, t, authState);

    return Scaffold(
      backgroundColor: t.bgPrimary,
      body: NowenBackdrop(
        showTopAura: true,
        showBottomAura: true,
        child: Stack(
          fit: StackFit.expand,
          children: [
            _PlayfulBackdropCharms(
              controller: _ambientCtrl,
              animate: ambientActive,
            ),
            SafeArea(
              child: Center(
                child: SingleChildScrollView(
                  padding: const EdgeInsets.symmetric(
                    horizontal: 24,
                    vertical: 24,
                  ),
                  child: ConstrainedBox(
                    constraints: const BoxConstraints(maxWidth: 420),
                    child: Column(
                      mainAxisSize: MainAxisSize.min,
                      children: [
                        const SizedBox(height: 12),
                        _buildLogoSection(t, l10n, authState, mood,
                            ambientActive: ambientActive),
                        const SizedBox(height: 28),
                        AnimatedBuilder(
                          animation: _shakeCtrl,
                          builder: (context, child) {
                            final progress = _shakeCtrl.value;
                            final decay = 1.0 - progress;
                            final dx =
                                math.sin(progress * math.pi * 6) * 8.0 * decay;
                            return Transform.translate(
                              offset: Offset(dx, 0),
                              child: child,
                            );
                          },
                          child: _buildFormCard(t, l10n, authState),
                        ),
                        if (authState.error != null) ...[
                          const SizedBox(height: 12),
                          _buildErrorBanner(t, authState.error!),
                        ],
                        const SizedBox(height: 20),
                        _buildSubmitButton(t, l10n, authState),
                        const SizedBox(height: 16),
                        if (!authState.needsSetup) _buildToggleLink(t, l10n),
                        const SizedBox(height: 10),
                        _buildServerLink(t, l10n),
                        const SizedBox(height: 20),
                      ],
                    ),
                  ),
                ),
              ),
            ),
          ],
        ),
      ),
    );
  }

  Widget _buildLogoSection(
    NowenTokens t,
    AppLocalizations l10n,
    AuthState authState,
    _LoginMood mood, {
    required bool ambientActive,
  }) {
    final branding = ref.watch(currentServerBrandingProvider);
    final displayName = branding.name == ServerBranding.defaultName
        ? l10n.appTitle
        : branding.name;

    final targetTilt = _activeField == _ActiveField.password
        ? (_obscurePassword ? -0.05 : 0.05)
        : (_isRegister ? 0.03 : 0.0);

    return SlideAndFade(
      duration: const Duration(milliseconds: 520),
      child: Column(
        children: [
          AnimatedSwitcher(
            duration: const Duration(milliseconds: 260),
            switchInCurve: NowenMotion.playful,
            switchOutCurve: Curves.easeOut,
            transitionBuilder: (child, anim) => FadeTransition(
              opacity: anim,
              child: ScaleTransition(
                scale: Tween<double>(begin: 0.90, end: 1.0).animate(anim),
                child: child,
              ),
            ),
            child: Container(
              key: ValueKey('${mood.text}-${mood.color.toARGB32()}'),
              padding: const EdgeInsets.symmetric(horizontal: 13, vertical: 6),
              decoration: BoxDecoration(
                color: t.glass,
                borderRadius: BorderRadius.circular(NowenRadius.pill),
                border: Border.all(
                  color: mood.color.withValues(alpha: t.isDark ? 0.36 : 0.24),
                ),
                boxShadow: [
                  BoxShadow(
                    color: mood.color.withValues(alpha: t.isDark ? 0.20 : 0.10),
                    blurRadius: 16,
                    offset: const Offset(0, 4),
                  ),
                ],
              ),
              child: Row(
                mainAxisSize: MainAxisSize.min,
                children: [
                  NowenBreathingDot(color: mood.color, size: 6),
                  const SizedBox(width: 6),
                  Icon(mood.icon, size: 14, color: mood.color),
                  const SizedBox(width: 6),
                  Flexible(
                    child: Text(
                      mood.text,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: TextStyle(
                        fontSize: 12,
                        fontWeight: FontWeight.w600,
                        color: t.textPrimary,
                      ),
                    ),
                  ),
                ],
              ),
            ),
          ),
          const SizedBox(height: 18),
          NowenBouncyTap(
            onTap: _boopLogo,
            scaleDown: 0.90,
            child: AnimatedBuilder(
              animation: Listenable.merge([_ambientCtrl, _logoPopCtrl]),
              builder: (context, child) {
                final floatY = ambientActive
                    ? math.sin(_ambientCtrl.value * math.pi * 2) * 4.5
                    : 0.0;
                final pop = _logoPopCtrl.value;
                final popScale = 1.0 + math.sin(pop * math.pi) * 0.11;
                final popWiggle =
                    math.sin(pop * math.pi * 3) * 0.12 * (1.0 - pop);
                return Transform.translate(
                  offset: Offset(0, floatY),
                  child: Transform.scale(
                    scale: popScale,
                    child: Transform.rotate(
                      angle: popWiggle,
                      child: child,
                    ),
                  ),
                );
              },
              child: AnimatedRotation(
                turns: targetTilt / (math.pi * 2),
                duration: const Duration(milliseconds: 340),
                curve: NowenMotion.playful,
                child: Stack(
                  clipBehavior: Clip.none,
                  alignment: Alignment.center,
                  children: [
                    Container(
                      width: 96,
                      height: 96,
                      decoration: BoxDecoration(
                        shape: BoxShape.circle,
                        gradient: RadialGradient(
                          colors: [
                            t.primary.withValues(alpha: t.isDark ? 0.34 : 0.20),
                            t.accent.withValues(alpha: t.isDark ? 0.14 : 0.08),
                            Colors.transparent,
                          ],
                        ),
                      ),
                    ),
                    Container(
                      width: 84,
                      height: 84,
                      padding: const EdgeInsets.all(3),
                      decoration: BoxDecoration(
                        gradient: t.energyGradient,
                        borderRadius: BorderRadius.circular(25),
                        boxShadow: [
                          BoxShadow(
                            color: t.primary
                                .withValues(alpha: t.isDark ? 0.36 : 0.24),
                            blurRadius: 26,
                            offset: const Offset(0, 10),
                          ),
                          BoxShadow(
                            color: t.accent
                                .withValues(alpha: t.isDark ? 0.18 : 0.12),
                            blurRadius: 14,
                            offset: const Offset(0, 2),
                          ),
                        ],
                      ),
                      child: Container(
                        decoration: BoxDecoration(
                          color: t.bgSecondary,
                          borderRadius: BorderRadius.circular(22),
                        ),
                        clipBehavior: Clip.antiAlias,
                        child: ServerLogo(branding: branding, size: 78),
                      ),
                    ),
                    Positioned(
                      right: -4,
                      top: -4,
                      child: Container(
                        width: 26,
                        height: 26,
                        decoration: BoxDecoration(
                          gradient: t.energyGradient,
                          shape: BoxShape.circle,
                          border: Border.all(
                            color: t.bgPrimary,
                            width: 2.5,
                          ),
                          boxShadow: [
                            BoxShadow(
                              color: t.primary.withValues(alpha: 0.35),
                              blurRadius: 8,
                              offset: const Offset(0, 2),
                            ),
                          ],
                        ),
                        child: Icon(
                          _activeField == _ActiveField.password &&
                                  _obscurePassword
                              ? Icons.lock_rounded
                              : Icons.auto_awesome_rounded,
                          size: 13,
                          color: Colors.white,
                        ),
                      ),
                    ),
                  ],
                ),
              ),
            ),
          ),
          const SizedBox(height: 18),
          Text(
            displayName,
            maxLines: 2,
            overflow: TextOverflow.ellipsis,
            textAlign: TextAlign.center,
            style: TextStyle(
              fontSize: 24,
              fontWeight: FontWeight.w800,
              letterSpacing: -0.4,
              color: t.textPrimary,
            ),
          ),
          const SizedBox(height: 6),
          Text(
            authState.needsSetup
                ? l10n.translate('login_create_admin')
                : (_isRegister
                    ? l10n.translate('login_create_account')
                    : l10n.translate('login_welcome_back')),
            maxLines: 2,
            overflow: TextOverflow.ellipsis,
            textAlign: TextAlign.center,
            style: TextStyle(
              fontSize: 17,
              fontWeight: FontWeight.w700,
              color: t.primary,
            ),
          ),
          const SizedBox(height: 6),
          Text(
            authState.needsSetup
                ? l10n.translate('login_first_setup_desc')
                : (_isRegister
                    ? l10n.translate('login_register_desc')
                    : l10n.translate('login_signin_desc')),
            textAlign: TextAlign.center,
            style: TextStyle(
              fontSize: 13.5,
              color: t.textSecondary,
              height: 1.4,
            ),
          ),
        ],
      ),
    );
  }

  Widget _buildFormCard(
    NowenTokens t,
    AppLocalizations l10n,
    AuthState authState,
  ) {
    return SlideAndFade(
      delay: const Duration(milliseconds: 120),
      duration: const Duration(milliseconds: 480),
      child: NowenGlassCard(
        radius: NowenRadius.shell,
        blur: true,
        padding: const EdgeInsets.all(20),
        child: Column(
          children: [
            if (!authState.needsSetup) ...[
              NowenSegmentedCapsule(
                selectedIndex: _isRegister ? 1 : 0,
                items: [
                  NowenSegmentItem(
                    icon: Icons.login_rounded,
                    label: l10n.translate('login'),
                  ),
                  NowenSegmentItem(
                    icon: Icons.person_add_rounded,
                    label: l10n.translate('register'),
                  ),
                ],
                onChanged: (index) {
                  setState(() {
                    _isRegister = index == 1;
                    _boopIndex = -1;
                  });
                  ref.read(authProvider.notifier).clearError();
                },
              ),
              const SizedBox(height: 18),
            ],
            _PlayfulLoginTextField(
              controller: _usernameCtrl,
              focusNode: _usernameFocus,
              label: l10n.translate('username'),
              hint: l10n.translate('login_username_hint'),
              icon: Icons.person_rounded,
              textInputAction: TextInputAction.next,
            ),
            AnimatedSize(
              duration: const Duration(milliseconds: 320),
              curve: NowenMotion.playful,
              child: _isRegister
                  ? Padding(
                      padding: const EdgeInsets.only(top: 14),
                      child: _PlayfulLoginTextField(
                        controller: _nicknameCtrl,
                        focusNode: _nicknameFocus,
                        label: l10n.translate('login_nickname_optional'),
                        hint: l10n.translate('login_nickname_hint'),
                        icon: Icons.badge_rounded,
                        textInputAction: TextInputAction.next,
                      ),
                    )
                  : const SizedBox.shrink(),
            ),
            const SizedBox(height: 14),
            _PlayfulLoginTextField(
              controller: _passwordCtrl,
              focusNode: _passwordFocus,
              label: l10n.translate('password'),
              hint: l10n.translate('login_password_hint'),
              icon: Icons.lock_rounded,
              obscureText: _obscurePassword,
              onSubmitted: (_) => _submit(),
              suffixIcon: NowenBouncyTap(
                scaleDown: 0.86,
                onTap: () =>
                    setState(() => _obscurePassword = !_obscurePassword),
                child: Padding(
                  padding: const EdgeInsets.symmetric(horizontal: 12),
                  child: AnimatedSwitcher(
                    duration: const Duration(milliseconds: 200),
                    transitionBuilder: (child, anim) => ScaleTransition(
                      scale: anim,
                      child: child,
                    ),
                    child: Icon(
                      _obscurePassword
                          ? Icons.visibility_off_rounded
                          : Icons.visibility_rounded,
                      key: ValueKey(_obscurePassword),
                      size: 20,
                      color: _obscurePassword ? t.textMuted : t.primary,
                    ),
                  ),
                ),
              ),
            ),
          ],
        ),
      ),
    );
  }

  Widget _buildErrorBanner(NowenTokens t, String error) {
    return SlideAndFade(
      duration: const Duration(milliseconds: 280),
      beginOffset: const Offset(0, -0.08),
      child: Container(
        width: double.infinity,
        padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 12),
        decoration: BoxDecoration(
          color: t.danger.withValues(alpha: t.isDark ? 0.16 : 0.10),
          borderRadius: BorderRadius.circular(NowenRadius.card),
          border: Border.all(
            color: t.danger.withValues(alpha: t.isDark ? 0.34 : 0.24),
          ),
        ),
        child: Row(
          children: [
            Container(
              width: 30,
              height: 30,
              decoration: BoxDecoration(
                color: t.danger.withValues(alpha: 0.16),
                borderRadius: BorderRadius.circular(10),
              ),
              child:
                  Icon(Icons.warning_amber_rounded, size: 17, color: t.danger),
            ),
            const SizedBox(width: 12),
            Expanded(
              child: Text(
                error,
                style: TextStyle(
                  color: t.danger,
                  fontSize: 13,
                  fontWeight: FontWeight.w500,
                  height: 1.4,
                ),
              ),
            ),
          ],
        ),
      ),
    );
  }

  Widget _buildSubmitButton(
    NowenTokens t,
    AppLocalizations l10n,
    AuthState authState,
  ) {
    return SlideAndFade(
      delay: const Duration(milliseconds: 220),
      duration: const Duration(milliseconds: 480),
      child: NowenBouncyTap(
        onTap: authState.isLoading ? null : _submit,
        scaleDown: 0.96,
        child: AnimatedContainer(
          duration: NowenMotion.fast,
          width: double.infinity,
          height: 54,
          decoration: BoxDecoration(
            gradient: authState.isLoading
                ? LinearGradient(
                    begin: Alignment.topLeft,
                    end: Alignment.bottomRight,
                    colors: [
                      t.primary.withValues(alpha: 0.55),
                      t.accent.withValues(alpha: 0.55),
                    ],
                  )
                : t.energyGradient,
            borderRadius: BorderRadius.circular(NowenRadius.card),
            boxShadow: authState.isLoading ? [] : t.floatingShadows,
          ),
          child: Center(
            child: AnimatedSwitcher(
              duration: NowenMotion.fast,
              child: authState.isLoading
                  ? Row(
                      key: const ValueKey('loading'),
                      mainAxisSize: MainAxisSize.min,
                      children: [
                        SizedBox(
                          width: 19,
                          height: 19,
                          child: CircularProgressIndicator(
                            strokeWidth: 2.5,
                            color: Colors.white.withValues(alpha: 0.95),
                          ),
                        ),
                        const SizedBox(width: 10),
                        Flexible(
                          child: Text(
                            l10n.translate('login_please_wait'),
                            maxLines: 1,
                            overflow: TextOverflow.ellipsis,
                            style: TextStyle(
                              color: Colors.white.withValues(alpha: 0.95),
                              fontSize: 16,
                              fontWeight: FontWeight.w700,
                            ),
                          ),
                        ),
                      ],
                    )
                  : Row(
                      key: ValueKey(_isRegister ? 'register' : 'login'),
                      mainAxisSize: MainAxisSize.min,
                      children: [
                        Icon(
                          _isRegister
                              ? Icons.person_add_rounded
                              : Icons.login_rounded,
                          color: Colors.white,
                          size: 20,
                        ),
                        const SizedBox(width: 9),
                        Flexible(
                          child: Text(
                            _isRegister
                                ? l10n.translate('register')
                                : l10n.translate('login'),
                            maxLines: 1,
                            overflow: TextOverflow.ellipsis,
                            style: const TextStyle(
                              color: Colors.white,
                              fontSize: 16,
                              fontWeight: FontWeight.w700,
                              letterSpacing: 0.3,
                            ),
                          ),
                        ),
                      ],
                    ),
            ),
          ),
        ),
      ),
    );
  }

  Widget _buildToggleLink(NowenTokens t, AppLocalizations l10n) {
    return SlideAndFade(
      delay: const Duration(milliseconds: 300),
      duration: const Duration(milliseconds: 400),
      child: NowenBouncyTap(
        scaleDown: 0.96,
        haptic: false,
        onTap: () {
          HapticFeedback.selectionClick();
          setState(() {
            _isRegister = !_isRegister;
            _boopIndex = -1;
          });
          ref.read(authProvider.notifier).clearError();
        },
        child: Padding(
          padding: const EdgeInsets.symmetric(vertical: 6, horizontal: 8),
          child: Text.rich(
            TextSpan(
              text: _isRegister
                  ? l10n.translate('login_have_account')
                  : l10n.translate('login_no_account'),
              style: TextStyle(
                color: t.textSecondary,
                fontSize: 13.5,
              ),
              children: [
                TextSpan(
                  text: _isRegister
                      ? l10n.translate('login_go_signin')
                      : l10n.translate('login_go_register'),
                  style: TextStyle(
                    color: t.primary,
                    fontWeight: FontWeight.w700,
                  ),
                ),
              ],
            ),
            textAlign: TextAlign.center,
          ),
        ),
      ),
    );
  }

  Widget _buildServerLink(NowenTokens t, AppLocalizations l10n) {
    return SlideAndFade(
      delay: const Duration(milliseconds: 340),
      duration: const Duration(milliseconds: 400),
      child: NowenBouncyTap(
        scaleDown: 0.94,
        onTap: () => context.go('/server'),
        child: Container(
          padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 8),
          decoration: BoxDecoration(
            color: t.glass,
            borderRadius: BorderRadius.circular(NowenRadius.pill),
            border: Border.all(color: t.glassBorder),
          ),
          child: Row(
            mainAxisSize: MainAxisSize.min,
            children: [
              Icon(
                Icons.swap_horiz_rounded,
                size: 16,
                color: t.textSecondary,
              ),
              const SizedBox(width: 6),
              Flexible(
                child: Text(
                  l10n.translate('login_switch_server'),
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(
                    color: t.textSecondary,
                    fontSize: 12.5,
                    fontWeight: FontWeight.w600,
                  ),
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }
}

class _LoginMood {
  final IconData icon;
  final String text;
  final Color color;

  const _LoginMood({
    required this.icon,
    required this.text,
    required this.color,
  });
}

/// ─── 轻盈漂浮阅读装饰贴纸 ───
class _PlayfulBackdropCharms extends StatelessWidget {
  final AnimationController controller;
  final bool animate;

  const _PlayfulBackdropCharms({
    required this.controller,
    required this.animate,
  });

  @override
  Widget build(BuildContext context) {
    final t = NowenTokens.of(context);
    final items = [
      _CharmSpec(
        alignment: const Alignment(-0.86, -0.78),
        icon: Icons.menu_book_rounded,
        color: t.primary,
        size: 40,
        baseAngle: -0.18,
        phase: 0.0,
      ),
      _CharmSpec(
        alignment: const Alignment(0.86, -0.62),
        icon: Icons.auto_awesome_rounded,
        color: t.accent,
        size: 34,
        baseAngle: 0.22,
        phase: 2.1,
      ),
      _CharmSpec(
        alignment: const Alignment(-0.82, 0.72),
        icon: Icons.bookmark_rounded,
        color: t.accentLight,
        size: 32,
        baseAngle: 0.16,
        phase: 4.2,
      ),
      _CharmSpec(
        alignment: const Alignment(0.84, 0.76),
        icon: Icons.local_library_rounded,
        color: t.primaryLight,
        size: 38,
        baseAngle: -0.14,
        phase: 1.2,
      ),
    ];

    return IgnorePointer(
      child: Stack(
        fit: StackFit.expand,
        children: [
          for (final item in items)
            Align(
              alignment: item.alignment,
              child: animate
                  ? AnimatedBuilder(
                      animation: controller,
                      builder: (context, child) {
                        final wave =
                            controller.value * math.pi * 2 + item.phase;
                        final dy = math.sin(wave) * 7.0;
                        final rot = item.baseAngle + math.cos(wave) * 0.06;
                        return Transform.translate(
                          offset: Offset(0, dy),
                          child: Transform.rotate(angle: rot, child: child),
                        );
                      },
                      child: _buildCharm(t, item),
                    )
                  : Transform.rotate(
                      angle: item.baseAngle,
                      child: _buildCharm(t, item),
                    ),
            ),
        ],
      ),
    );
  }

  Widget _buildCharm(NowenTokens t, _CharmSpec item) {
    return Container(
      width: item.size,
      height: item.size,
      decoration: BoxDecoration(
        color: item.color.withValues(alpha: t.isDark ? 0.12 : 0.10),
        borderRadius: BorderRadius.circular(item.size * 0.34),
        border: Border.all(
          color: item.color.withValues(alpha: t.isDark ? 0.22 : 0.18),
        ),
      ),
      child: Icon(
        item.icon,
        size: item.size * 0.48,
        color: item.color.withValues(alpha: t.isDark ? 0.65 : 0.58),
      ),
    );
  }
}

class _CharmSpec {
  final Alignment alignment;
  final IconData icon;
  final Color color;
  final double size;
  final double baseAngle;
  final double phase;

  const _CharmSpec({
    required this.alignment,
    required this.icon,
    required this.color,
    required this.size,
    required this.baseAngle,
    required this.phase,
  });
}

/// ─── 灵动聚光登录输入框 ───
class _PlayfulLoginTextField extends StatefulWidget {
  final TextEditingController controller;
  final FocusNode focusNode;
  final String label;
  final String hint;
  final IconData icon;
  final bool obscureText;
  final TextInputAction? textInputAction;
  final ValueChanged<String>? onSubmitted;
  final Widget? suffixIcon;

  const _PlayfulLoginTextField({
    required this.controller,
    required this.focusNode,
    required this.label,
    required this.hint,
    required this.icon,
    this.obscureText = false,
    this.textInputAction,
    this.onSubmitted,
    this.suffixIcon,
  });

  @override
  State<_PlayfulLoginTextField> createState() => _PlayfulLoginTextFieldState();
}

class _PlayfulLoginTextFieldState extends State<_PlayfulLoginTextField> {
  bool _focused = false;

  @override
  void initState() {
    super.initState();
    _focused = widget.focusNode.hasFocus;
    widget.focusNode.addListener(_onFocusChanged);
  }

  @override
  void didUpdateWidget(covariant _PlayfulLoginTextField oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (oldWidget.focusNode != widget.focusNode) {
      oldWidget.focusNode.removeListener(_onFocusChanged);
      _focused = widget.focusNode.hasFocus;
      widget.focusNode.addListener(_onFocusChanged);
    }
  }

  void _onFocusChanged() {
    if (mounted && _focused != widget.focusNode.hasFocus) {
      setState(() => _focused = widget.focusNode.hasFocus);
    }
  }

  @override
  void dispose() {
    widget.focusNode.removeListener(_onFocusChanged);
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final t = NowenTokens.of(context);

    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Padding(
          padding: const EdgeInsets.only(left: 4, bottom: 6),
          child: AnimatedDefaultTextStyle(
            duration: NowenMotion.fast,
            style: TextStyle(
              fontSize: 12,
              fontWeight: FontWeight.w700,
              color: _focused ? t.primary : t.textSecondary,
              letterSpacing: 0.2,
            ),
            child: Text(widget.label),
          ),
        ),
        AnimatedContainer(
          duration: NowenMotion.fast,
          curve: NowenMotion.standard,
          decoration: BoxDecoration(
            color: _focused
                ? (t.isDark
                    ? Colors.white.withValues(alpha: 0.08)
                    : Colors.white)
                : (t.isDark
                    ? Colors.white.withValues(alpha: 0.045)
                    : t.bgSecondary.withValues(alpha: 0.72)),
            borderRadius: BorderRadius.circular(14),
            border: Border.all(
              color: _focused
                  ? t.primary.withValues(alpha: 0.75)
                  : t.glassBorder,
              width: _focused ? 1.5 : 1.0,
            ),
            boxShadow: _focused
                ? [
                    BoxShadow(
                      color:
                          t.primary.withValues(alpha: t.isDark ? 0.22 : 0.14),
                      blurRadius: 14,
                      offset: const Offset(0, 4),
                    ),
                  ]
                : null,
          ),
          child: Row(
            children: [
              const SizedBox(width: 10),
              AnimatedScale(
                scale: _focused ? 1.08 : 1.0,
                duration: const Duration(milliseconds: 220),
                curve: NowenMotion.playful,
                child: AnimatedContainer(
                  duration: NowenMotion.fast,
                  width: 30,
                  height: 30,
                  decoration: BoxDecoration(
                    color: _focused
                        ? t.primary.withValues(alpha: t.isDark ? 0.24 : 0.14)
                        : t.textMuted.withValues(alpha: 0.10),
                    borderRadius: BorderRadius.circular(9),
                  ),
                  child: Icon(
                    widget.icon,
                    size: 16,
                    color: _focused ? t.primary : t.textMuted,
                  ),
                ),
              ),
              Expanded(
                child: TextField(
                  controller: widget.controller,
                  focusNode: widget.focusNode,
                  obscureText: widget.obscureText,
                  textInputAction: widget.textInputAction,
                  onSubmitted: widget.onSubmitted,
                  style: TextStyle(
                    fontSize: 15,
                    fontWeight: FontWeight.w500,
                    color: t.textPrimary,
                  ),
                  decoration: InputDecoration(
                    hintText: widget.hint,
                    hintStyle: TextStyle(
                      color: t.textMuted,
                      fontWeight: FontWeight.w400,
                    ),
                    border: InputBorder.none,
                    enabledBorder: InputBorder.none,
                    focusedBorder: InputBorder.none,
                    contentPadding: const EdgeInsets.symmetric(
                      horizontal: 10,
                      vertical: 14,
                    ),
                    isDense: true,
                  ),
                ),
              ),
              if (widget.suffixIcon != null) widget.suffixIcon!,
            ],
          ),
        ),
      ],
    );
  }
}
