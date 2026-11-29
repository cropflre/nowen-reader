import 'dart:io';

import 'package:cookie_jar/cookie_jar.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:nowen_reader/app/router.dart';
import 'package:nowen_reader/data/api/api_client.dart';
import 'package:nowen_reader/data/providers/auth_provider.dart';
import 'package:nowen_reader/features/shell/app_shell.dart';

class _TabCounterPage extends StatefulWidget {
  final String name;
  const _TabCounterPage({required this.name});

  @override
  State<_TabCounterPage> createState() => _TabCounterPageState();
}

class _TabCounterPageState extends State<_TabCounterPage> {
  int _count = 0;

  @override
  Widget build(BuildContext context) {
    return Center(
      child: Column(
        mainAxisSize: MainAxisSize.min,
        children: [
          Text('${widget.name}-count-$_count'),
          TextButton(
            key: ValueKey('increment-${widget.name}'),
            onPressed: () => setState(() => _count++),
            child: Text('inc-${widget.name}'),
          ),
        ],
      ),
    );
  }
}

void main() {
  late Directory cookies;

  setUpAll(() async {
    TestWidgetsFlutterBinding.ensureInitialized();
    cookies = await Directory.systemTemp.createTemp('nowen-shell-tabs-');
    persistCookieJar = PersistCookieJar(storage: FileStorage(cookies.path));
  });

  tearDownAll(() async => cookies.delete(recursive: true));

  test('routerProvider configures StatefulShellRoute with four tab branches',
      () {
    final container = ProviderContainer(
      overrides: [
        authProvider.overrideWith((ref) => AuthNotifier(ref, autoInit: false)),
      ],
    );
    addTearDown(container.dispose);

    final router = container.read(routerProvider);
    final shellRoutes =
        router.configuration.routes.whereType<StatefulShellRoute>().toList();

    expect(shellRoutes, hasLength(1));
    final branchPaths = shellRoutes.single.branches
        .map((branch) => (branch.routes.first as GoRoute).path)
        .toList();
    expect(branchPaths, ['/', '/search', '/stats', '/settings']);
  });

  testWidgets('AppShell switches branches and preserves tab state',
      (tester) async {
    final router = GoRouter(
      initialLocation: '/',
      routes: [
        StatefulShellRoute.indexedStack(
          builder: (_, __, navigationShell) =>
              AppShell(navigationShell: navigationShell),
          branches: [
            StatefulShellBranch(
              routes: [
                GoRoute(
                  path: '/',
                  pageBuilder: (_, __) => const NoTransitionPage(
                    child: _TabCounterPage(name: 'home'),
                  ),
                ),
              ],
            ),
            StatefulShellBranch(
              routes: [
                GoRoute(
                  path: '/search',
                  pageBuilder: (_, __) => const NoTransitionPage(
                    child: _TabCounterPage(name: 'search'),
                  ),
                ),
              ],
            ),
            StatefulShellBranch(
              routes: [
                GoRoute(
                  path: '/stats',
                  pageBuilder: (_, __) => const NoTransitionPage(
                    child: _TabCounterPage(name: 'stats'),
                  ),
                ),
              ],
            ),
            StatefulShellBranch(
              routes: [
                GoRoute(
                  path: '/settings',
                  pageBuilder: (_, __) => const NoTransitionPage(
                    child: _TabCounterPage(name: 'settings'),
                  ),
                ),
              ],
            ),
          ],
        ),
      ],
    );
    addTearDown(router.dispose);

    await tester.pumpWidget(MaterialApp.router(routerConfig: router));
    await tester.pumpAndSettle();

    NavigationBar navBar() =>
        tester.widget<NavigationBar>(find.byType(NavigationBar));

    expect(navBar().selectedIndex, 0);
    expect(find.text('home-count-0'), findsOneWidget);

    await tester.tap(find.byKey(const ValueKey('increment-home')));
    await tester.pump();
    expect(find.text('home-count-1'), findsOneWidget);

    await tester.tap(find.text('搜索'));
    await tester.pumpAndSettle();
    expect(navBar().selectedIndex, 1);
    expect(find.text('search-count-0'), findsOneWidget);
    expect(find.text('home-count-1', skipOffstage: false), findsOneWidget);

    await tester.tap(find.byKey(const ValueKey('increment-search')));
    await tester.pump();
    expect(find.text('search-count-1'), findsOneWidget);

    await tester.tap(find.text('统计'));
    await tester.pumpAndSettle();
    expect(navBar().selectedIndex, 2);
    expect(find.text('stats-count-0'), findsOneWidget);

    await tester.tap(find.text('设置'));
    await tester.pumpAndSettle();
    expect(navBar().selectedIndex, 3);
    expect(find.text('settings-count-0'), findsOneWidget);

    await tester.tap(find.text('首页'));
    await tester.pumpAndSettle();
    expect(navBar().selectedIndex, 0);
    expect(find.text('home-count-1'), findsOneWidget);

    await tester.tap(find.text('搜索'));
    await tester.pumpAndSettle();
    expect(navBar().selectedIndex, 1);
    expect(find.text('search-count-1'), findsOneWidget);
  });
}
