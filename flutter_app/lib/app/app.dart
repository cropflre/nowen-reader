import 'package:flutter/material.dart';
import 'package:flutter_localizations/flutter_localizations.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../l10n/app_localizations.dart';
import '../data/models/server_branding.dart';
import '../data/providers/locale_provider.dart';
import '../data/providers/server_route_provider.dart';
import '../data/providers/server_branding_provider.dart';
import '../data/providers/theme_provider.dart';
import 'nowen_tokens.dart';
import 'router.dart';
import 'theme.dart';

class NowenReaderApp extends ConsumerStatefulWidget {
  const NowenReaderApp({super.key});

  @override
  ConsumerState<NowenReaderApp> createState() => _NowenReaderAppState();
}

class _NowenReaderAppState extends ConsumerState<NowenReaderApp>
    with WidgetsBindingObserver {
  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addObserver(this);
  }

  @override
  void didChangeAppLifecycleState(AppLifecycleState state) {
    ref
        .read(serverRouteProvider.notifier)
        .setForeground(state == AppLifecycleState.resumed);
    if (state == AppLifecycleState.resumed) {
      ref.read(serverBrandingProvider.notifier).refresh();
    }
  }

  @override
  void dispose() {
    WidgetsBinding.instance.removeObserver(this);
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final router = ref.watch(routerProvider);
    final branding = ref.watch(currentServerBrandingProvider);
    final themeSettings = ref.watch(nowenThemeProvider);
    final languageMode = ref.watch(appLocaleProvider);

    return MaterialApp.router(
      onGenerateTitle: (context) => branding.name == ServerBranding.defaultName
          ? AppLocalizations.of(context).appTitle
          : branding.name,
      debugShowCheckedModeBanner: false,
      locale: languageMode.locale,
      theme: AppTheme.buildTheme(themeSettings.lightPalette.tokens),
      darkTheme: AppTheme.buildTheme(themeSettings.darkPalette.tokens),
      themeMode: themeSettings.themeMode,
      themeAnimationDuration: const Duration(milliseconds: 380),
      themeAnimationCurve: NowenMotion.standard,
      routerConfig: router,
      // 国际化支持
      localizationsDelegates: const [
        AppLocalizations.delegate,
        GlobalMaterialLocalizations.delegate,
        GlobalWidgetsLocalizations.delegate,
        GlobalCupertinoLocalizations.delegate,
      ],
      supportedLocales: AppLocalizations.supportedLocales,
      localeResolutionCallback: AppLocalizations.resolveLocale,
    );
  }
}
