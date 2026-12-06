import 'package:dio/dio.dart';
import 'package:flutter/material.dart';

import '../l10n/app_localizations.dart';

class DeleteConfirmResult {
  final bool confirmed;
  final bool deleteFiles;
  final bool deleteEditions;

  const DeleteConfirmResult({
    required this.confirmed,
    required this.deleteFiles,
    required this.deleteEditions,
  });
}

String extractDeleteErrorMessage(Object error, {AppLocalizations? l10n}) {
  if (error is DioException) {
    final data = error.response?.data;
    if (data is Map && data['error'] != null) {
      return data['error'].toString();
    }
    if (error.response?.statusCode == 403) {
      return l10n?.translate('delete_err_forbidden') ?? '权限不足：仅全局管理员可执行删除操作';
    }
    return error.message ?? l10n?.translate('delete_err_failed') ?? '请求失败';
  }
  return error.toString();
}

Future<DeleteConfirmResult?> showDeleteConfirmDialog(
  BuildContext context, {
  required String title,
  required String description,
  bool showEditionOption = false,
  int editionCount = 0,
  bool initialDeleteEditions = true,
}) {
  bool deleteFiles = false;
  bool deleteEditions = initialDeleteEditions;

  return showDialog<DeleteConfirmResult>(
    context: context,
    builder: (ctx) {
      return StatefulBuilder(
        builder: (ctx, setState) {
          final cs = Theme.of(ctx).colorScheme;
          final l10n = AppLocalizations.of(ctx);
          return AlertDialog(
            title: Text(title),
            content: SingleChildScrollView(
              child: Column(
                mainAxisSize: MainAxisSize.min,
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(
                    description,
                    style: TextStyle(fontSize: 13, color: cs.onSurfaceVariant),
                  ),
                  const SizedBox(height: 14),
                  RadioListTile<bool>(
                    value: false,
                    groupValue: deleteFiles,
                    contentPadding: EdgeInsets.zero,
                    dense: true,
                    title: Text(l10n.translate('delete_record_only'),
                        style: const TextStyle(
                            fontSize: 14, fontWeight: FontWeight.w600)),
                    subtitle: Text(l10n.translate('delete_record_only_desc'),
                        style: const TextStyle(fontSize: 12)),
                    onChanged: (v) {
                      if (v != null) setState(() => deleteFiles = v);
                    },
                  ),
                  RadioListTile<bool>(
                    value: true,
                    groupValue: deleteFiles,
                    contentPadding: EdgeInsets.zero,
                    dense: true,
                    activeColor: cs.error,
                    title: Text(
                      l10n.translate('delete_with_files'),
                      style: TextStyle(
                          fontSize: 14,
                          fontWeight: FontWeight.w600,
                          color: cs.error),
                    ),
                    subtitle: Text(l10n.translate('delete_with_files_desc'),
                        style: const TextStyle(fontSize: 12)),
                    onChanged: (v) {
                      if (v != null) setState(() => deleteFiles = v);
                    },
                  ),
                  if (showEditionOption) ...[
                    const SizedBox(height: 6),
                    CheckboxListTile(
                      value: deleteEditions,
                      contentPadding: EdgeInsets.zero,
                      dense: true,
                      controlAffinity: ListTileControlAffinity.leading,
                      title: Text(
                        editionCount > 1
                            ? l10n.format('delete_editions_count',
                                {'count': editionCount})
                            : l10n.translate('delete_editions_multi'),
                        style: const TextStyle(fontSize: 12.5),
                      ),
                      onChanged: (v) =>
                          setState(() => deleteEditions = v ?? true),
                    ),
                  ],
                ],
              ),
            ),
            actions: [
              TextButton(
                onPressed: () => Navigator.of(ctx).pop(null),
                child: Text(l10n.cancel),
              ),
              FilledButton(
                style: FilledButton.styleFrom(
                  backgroundColor: deleteFiles ? cs.error : cs.primary,
                ),
                onPressed: () => Navigator.of(ctx).pop(
                  DeleteConfirmResult(
                    confirmed: true,
                    deleteFiles: deleteFiles,
                    deleteEditions: deleteEditions,
                  ),
                ),
                child: Text(deleteFiles
                    ? l10n.translate('delete_confirm_files')
                    : l10n.translate('delete_confirm_remove')),
              ),
            ],
          );
        },
      );
    },
  );
}
