import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';

import '../../data/api/api_client.dart';
import '../../data/providers/auth_provider.dart';
import '../../data/providers/server_route_provider.dart';
import '../../data/providers/server_branding_provider.dart';
import '../../l10n/app_localizations.dart';
import '../../widgets/server_logo.dart';

/// 服务器配置页面 —— 首次启动或切换服务器时显示。
class ServerConfigScreen extends ConsumerStatefulWidget {
  const ServerConfigScreen({super.key});

  @override
  ConsumerState<ServerConfigScreen> createState() => _ServerConfigScreenState();
}

class _ServerConfigScreenState extends ConsumerState<ServerConfigScreen> {
  final _urlCtrl = TextEditingController(text: 'http://');
  final _backupCtrl = TextEditingController();
  ServerRouteMode _mode = ServerRouteMode.automatic;
  final _formKey = GlobalKey<FormState>();
  bool _busy = false;
  String? _errorMsg;
  List<ServerRecord> _history = [];

  @override
  void initState() {
    super.initState();
    _loadSavedServers();
  }

  @override
  void dispose() {
    _urlCtrl.dispose();
    _backupCtrl.dispose();
    super.dispose();
  }

  Future<void> _loadSavedServers() async {
    final results = await Future.wait<dynamic>([
      loadServerUrl(),
      loadServerHistory(),
    ]);
    if (!mounted) return;

    final savedUrl = results[0] as String;
    final history = results[1] as List<ServerRecord>;
    await ref
        .read(serverBrandingProvider.notifier)
        .loadCached(history.map((record) => record.url));
    if (!mounted) return;
    final primary = savedUrl.isNotEmpty
        ? savedUrl
        : history.isNotEmpty
            ? history.first.url
            : '';
    final config = await loadServerRouteConfig(primary);
    if (!mounted) return;
    setState(() {
      _history = history;
      _backupCtrl.text = config.backupUrl;
      _mode = config.mode;
      if (savedUrl.isNotEmpty) {
        _urlCtrl.text = savedUrl;
      } else if (history.isNotEmpty && _urlCtrl.text == 'http://') {
        _urlCtrl.text = history.first.url;
      }
    });
  }

  String _normalizeUrl(String raw) {
    return normalizeServerUrl(raw);
  }

  String? _validateUrl(String? value) {
    return validateServerUrl(value ?? '');
  }

  Future<void> _connect() async {
    if (!(_formKey.currentState?.validate() ?? false)) return;

    HapticFeedback.lightImpact();
    final url = _normalizeUrl(_urlCtrl.text);
    setState(() {
      _busy = true;
      _errorMsg = null;
    });

    try {
      final connected = await ref
          .read(authProvider.notifier)
          .setServerUrl(url, backupUrl: _backupCtrl.text, mode: _mode);
      if (!mounted) return;

      if (connected) {
        if (ref.read(authProvider).user == null) {
          context.go('/login');
        } else if (context.canPop()) {
          context.pop();
        } else {
          context.go('/');
        }
      } else {
        final error = ref.read(authProvider).error;
        final l10n = AppLocalizations.of(context);
        setState(() {
          _errorMsg = error ?? l10n.translate('srv_unreachable_saved');
        });
      }
    } catch (error) {
      if (!mounted) return;
      final l10n = AppLocalizations.of(context);
      setState(() {
        _errorMsg = l10n.format('srv_connect_failed_saved', {'error': error});
      });
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  Future<void> _removeHistory(String url) async {
    await removeServerRecord(url);
    await _loadSavedServers();
  }

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final l10n = AppLocalizations.of(context);
    final auth = ref.watch(authProvider);

    return Scaffold(
      appBar: AppBar(
        title: Text(l10n.translate('srv_settings_title')),
        actions: [
          if (auth.isOffline)
            TextButton.icon(
              onPressed: () => context.go('/cache'),
              icon: const Icon(Icons.cloud_off_rounded),
              label: Text(l10n.translate('srv_offline_shelf')),
            ),
        ],
      ),
      body: SafeArea(
        child: Center(
          child: SingleChildScrollView(
            padding: const EdgeInsets.symmetric(
              horizontal: 24,
              vertical: 32,
            ),
            child: ConstrainedBox(
              constraints: const BoxConstraints(maxWidth: 460),
              child: Form(
                key: _formKey,
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  children: [
                    Icon(
                      Icons.dns_rounded,
                      size: 64,
                      color: theme.colorScheme.primary,
                    ),
                    const SizedBox(height: 16),
                    Text(
                      l10n.translate('srv_connect_heading'),
                      textAlign: TextAlign.center,
                      style: theme.textTheme.headlineSmall?.copyWith(
                        fontWeight: FontWeight.w600,
                      ),
                    ),
                    const SizedBox(height: 8),
                    Text(
                      l10n.translate('srv_connect_desc'),
                      textAlign: TextAlign.center,
                      style: theme.textTheme.bodyMedium?.copyWith(
                        color: theme.colorScheme.onSurfaceVariant,
                      ),
                    ),
                    const SizedBox(height: 32),
                    TextFormField(
                      controller: _urlCtrl,
                      enabled: !_busy,
                      autocorrect: false,
                      keyboardType: TextInputType.url,
                      textInputAction: TextInputAction.go,
                      validator: _validateUrl,
                      onFieldSubmitted: (_) => _connect(),
                      decoration: InputDecoration(
                        labelText: l10n.translate('srv_primary_url'),
                        hintText: 'http://192.168.1.100:3000',
                        prefixIcon: const Icon(Icons.link_rounded),
                        border: const OutlineInputBorder(),
                      ),
                    ),
                    const SizedBox(height: 16),
                    TextFormField(
                      controller: _backupCtrl,
                      enabled: !_busy,
                      autocorrect: false,
                      keyboardType: TextInputType.url,
                      textInputAction: TextInputAction.go,
                      onFieldSubmitted: (_) => _connect(),
                      validator: (value) {
                        final error =
                            validateServerUrl(value ?? '', optional: true);
                        if (error != null) return error;
                        if ((value ?? '').trim().isNotEmpty &&
                            _normalizeUrl(value!) ==
                                _normalizeUrl(_urlCtrl.text)) {
                          return l10n.translate('srv_backup_same_error');
                        }
                        return null;
                      },
                      decoration: InputDecoration(
                        labelText: l10n.translate('srv_backup_url'),
                        hintText: 'https://reader.example.com',
                        prefixIcon: const Icon(Icons.alt_route_rounded),
                        border: const OutlineInputBorder(),
                      ),
                    ),
                    const SizedBox(height: 16),
                    DropdownButtonFormField<ServerRouteMode>(
                      // Flutter 3.32 does not have initialValue yet.
                      // ignore: deprecated_member_use
                      value: _mode,
                      decoration: InputDecoration(
                          labelText: l10n.translate('srv_route_mode'),
                          border: const OutlineInputBorder()),
                      items: [
                        DropdownMenuItem(
                            value: ServerRouteMode.automatic,
                            child: Text(l10n.translate('srv_mode_auto'))),
                        DropdownMenuItem(
                            value: ServerRouteMode.primary,
                            child: Text(l10n.translate('srv_mode_primary'))),
                        DropdownMenuItem(
                            value: ServerRouteMode.backup,
                            child: Text(l10n.translate('srv_mode_backup'))),
                      ],
                      validator: (mode) => mode == ServerRouteMode.backup &&
                              _backupCtrl.text.trim().isEmpty
                          ? l10n.translate('srv_backup_required')
                          : null,
                      onChanged: _busy
                          ? null
                          : (mode) => setState(
                              () => _mode = mode ?? ServerRouteMode.automatic),
                    ),
                    const SizedBox(height: 12),
                    Text(
                      l10n.translate('srv_verify_note'),
                      style: theme.textTheme.bodySmall
                          ?.copyWith(color: theme.colorScheme.onSurfaceVariant),
                    ),
                    if (_errorMsg != null) ...[
                      const SizedBox(height: 12),
                      Container(
                        padding: const EdgeInsets.all(12),
                        decoration: BoxDecoration(
                          color: theme.colorScheme.errorContainer,
                          borderRadius: BorderRadius.circular(10),
                        ),
                        child: Row(
                          crossAxisAlignment: CrossAxisAlignment.start,
                          children: [
                            Icon(
                              Icons.cloud_off_rounded,
                              color: theme.colorScheme.onErrorContainer,
                            ),
                            const SizedBox(width: 10),
                            Expanded(
                              child: Text(
                                _errorMsg!,
                                style: TextStyle(
                                  color: theme.colorScheme.onErrorContainer,
                                ),
                              ),
                            ),
                          ],
                        ),
                      ),
                    ],
                    const SizedBox(height: 20),
                    FilledButton.icon(
                      onPressed: _busy ? null : _connect,
                      icon: _busy
                          ? const SizedBox(
                              width: 18,
                              height: 18,
                              child: CircularProgressIndicator(
                                strokeWidth: 2,
                              ),
                            )
                          : const Icon(Icons.login_rounded),
                      label: Padding(
                        padding: const EdgeInsets.symmetric(vertical: 12),
                        child: Text(_busy
                            ? l10n.translate('srv_connecting')
                            : l10n.translate('srv_connect_button')),
                      ),
                    ),
                    if (auth.isOffline) ...[
                      const SizedBox(height: 12),
                      OutlinedButton.icon(
                        onPressed: () => context.go('/cache'),
                        icon: const Icon(Icons.menu_book_rounded),
                        label: Padding(
                          padding: const EdgeInsets.symmetric(vertical: 12),
                          child:
                              Text(l10n.translate('srv_offline_enter_shelf')),
                        ),
                      ),
                    ],
                    if (_history.isNotEmpty) ...[
                      const SizedBox(height: 32),
                      Text(
                        l10n.translate('srv_recent'),
                        style: theme.textTheme.titleSmall?.copyWith(
                          color: theme.colorScheme.onSurfaceVariant,
                        ),
                      ),
                      const SizedBox(height: 8),
                      ..._history.map((record) {
                        final branding =
                            ref.watch(cachedServerBrandingProvider(record.url));
                        return Card(
                          margin: const EdgeInsets.symmetric(vertical: 4),
                          child: ListTile(
                            leading: ServerLogo(branding: branding),
                            title: Text(
                              branding.name,
                              maxLines: 1,
                              overflow: TextOverflow.ellipsis,
                            ),
                            subtitle: Text(
                              [
                                record.url,
                                if (record.username != null)
                                  l10n.format('srv_user_label', {
                                    'user': record.nickname ?? record.username,
                                  }),
                              ].join('\n'),
                              maxLines: 2,
                              overflow: TextOverflow.ellipsis,
                            ),
                            trailing: IconButton(
                              icon: const Icon(Icons.close_rounded),
                              tooltip: l10n.translate('srv_remove_history'),
                              onPressed: _busy
                                  ? null
                                  : () => _removeHistory(record.url),
                            ),
                            onTap: _busy
                                ? null
                                : () async {
                                    final config =
                                        await loadServerRouteConfig(record.url);
                                    if (!mounted) return;
                                    setState(() {
                                      _urlCtrl.text = record.url;
                                      _backupCtrl.text = config.backupUrl;
                                      _mode = config.mode;
                                      _errorMsg = null;
                                    });
                                  },
                          ),
                        );
                      }),
                    ],
                  ],
                ),
              ),
            ),
          ),
        ),
      ),
    );
  }
}
