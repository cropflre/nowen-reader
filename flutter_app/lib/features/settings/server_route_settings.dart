import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';

import '../../data/providers/server_route_provider.dart';
import '../../l10n/app_localizations.dart';

class ServerRouteSettings extends ConsumerWidget {
  const ServerRouteSettings({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final routes = ref.watch(serverRouteProvider);
    final config = routes.config;
    final colors = Theme.of(context).colorScheme;
    final l10n = AppLocalizations.of(context);
    return Card(
      margin: const EdgeInsets.only(top: 12),
      child: Padding(
        padding: const EdgeInsets.all(16),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            Row(children: [
              Expanded(
                  child: Text(l10n.translate('route_title'),
                      style: const TextStyle(fontWeight: FontWeight.w600))),
              TextButton(
                  onPressed: () => context.push('/server'),
                  child: Text(l10n.translate('route_edit_urls'))),
            ]),
            DropdownButtonFormField<ServerRouteMode>(
              // Keep compatibility with the minimum Flutter 3.32 SDK.
              // ignore: deprecated_member_use
              value: config.mode,
              decoration:
                  InputDecoration(labelText: l10n.translate('srv_route_mode')),
              items: [
                DropdownMenuItem(
                    value: ServerRouteMode.automatic,
                    child: Text(l10n.translate('srv_mode_auto'))),
                DropdownMenuItem(
                    value: ServerRouteMode.primary,
                    child: Text(l10n.translate('srv_mode_primary'))),
                if (config.backupUrl.isNotEmpty)
                  DropdownMenuItem(
                      value: ServerRouteMode.backup,
                      child: Text(l10n.translate('srv_mode_backup'))),
              ],
              onChanged: routes.measuring
                  ? null
                  : (mode) async {
                      if (mode == null || mode == config.mode) return;
                      final notifier = ref.read(serverRouteProvider.notifier);
                      await notifier.configure(ServerRouteConfig(
                          primaryUrl: config.primaryUrl,
                          backupUrl: config.backupUrl,
                          mode: mode));
                      await notifier.refresh();
                    },
            ),
            const SizedBox(height: 12),
            for (final url in config.urls)
              Padding(
                padding: const EdgeInsets.symmetric(vertical: 8),
                child: Row(children: [
                  Expanded(
                      child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Row(children: [
                        if (url == routes.activeUrl) ...[
                          Icon(Icons.check_circle_rounded,
                              size: 18,
                              color: Theme.of(context).brightness ==
                                      Brightness.dark
                                  ? Colors.green.shade400
                                  : Colors.green.shade700,
                              semanticLabel:
                                  l10n.translate('route_active_semantic')),
                          const SizedBox(width: 6),
                        ],
                        Flexible(
                          child: Text(
                              '${url == config.primaryUrl ? l10n.translate('route_primary') : l10n.translate('route_backup')}'
                              '${url == routes.activeUrl ? l10n.translate('route_active_suffix') : ''}',
                              style: TextStyle(
                                  color: url == routes.activeUrl
                                      ? colors.primary
                                      : colors.onSurface)),
                        ),
                      ]),
                      Text(url,
                          style: TextStyle(
                              fontSize: 12, color: colors.onSurfaceVariant)),
                    ],
                  )),
                  const SizedBox(width: 12),
                  Text(routes.measuring
                      ? l10n.translate('route_measuring')
                      : !routes.latencies.containsKey(url)
                          ? l10n.translate('route_unchecked')
                          : routes.latencies[url] == null
                              ? l10n.translate('route_unreachable')
                              : '${routes.latencies[url]!.ceil().clamp(1, 999999)} ms'),
                ]),
              ),
            if (config.backupUrl.isNotEmpty) ...[
              const Divider(),
              Text(_verificationText(l10n, routes.verification),
                  style: TextStyle(
                      fontSize: 13,
                      color: routes.verification ==
                              ServerRouteVerification.mismatch
                          ? colors.error
                          : colors.onSurfaceVariant)),
              TextButton(
                onPressed: routes.measuring
                    ? null
                    : () => ref
                        .read(serverRouteProvider.notifier)
                        .refresh(verify: true),
                child: Text(l10n.translate('route_reverify')),
              ),
            ],
            if (routes.measuredAt != null)
              Text(
                  l10n.format('route_last_measured', {
                    'time': TimeOfDay.fromDateTime(routes.measuredAt!)
                        .format(context),
                  }),
                  style:
                      TextStyle(fontSize: 12, color: colors.onSurfaceVariant)),
            Align(
              alignment: Alignment.centerRight,
              child: TextButton.icon(
                onPressed: routes.measuring
                    ? null
                    : () => ref.read(serverRouteProvider.notifier).refresh(),
                icon: routes.measuring
                    ? const SizedBox(
                        width: 16,
                        height: 16,
                        child: CircularProgressIndicator(strokeWidth: 2))
                    : const Icon(Icons.refresh_rounded),
                label: Text(l10n.translate('route_retest')),
              ),
            ),
            Text(l10n.translate('route_footer_note'),
                style: TextStyle(fontSize: 12, color: colors.onSurfaceVariant)),
          ],
        ),
      ),
    );
  }

  String _verificationText(
          AppLocalizations l10n, ServerRouteVerification verification) =>
      switch (verification) {
        ServerRouteVerification.verified => l10n.translate('route_v_verified'),
        ServerRouteVerification.mismatch => l10n.translate('route_v_mismatch'),
        ServerRouteVerification.authenticationRequired =>
          l10n.translate('route_v_auth_required'),
        ServerRouteVerification.authenticationFailed =>
          l10n.translate('route_v_auth_failed'),
        ServerRouteVerification.deferred => l10n.translate('route_v_deferred'),
        ServerRouteVerification.unavailable =>
          l10n.translate('route_v_unavailable'),
        _ => l10n.translate('route_v_pending'),
      };
}
