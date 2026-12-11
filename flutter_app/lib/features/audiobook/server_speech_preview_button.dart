import 'dart:async';

import 'package:dio/dio.dart';
import 'package:flutter/material.dart';
import 'package:just_audio/just_audio.dart';

import '../../l10n/app_localizations.dart';
import 'audiobook_server_api.dart';

class ServerSpeechPreviewButton extends StatefulWidget {
  const ServerSpeechPreviewButton({
    super.key,
    required this.load,
    this.label,
  });

  final Future<ServerTtsAudio> Function(CancelToken)? load;
  final String? label;

  @override
  State<ServerSpeechPreviewButton> createState() =>
      _ServerSpeechPreviewButtonState();
}

class _ServerSpeechPreviewButtonState extends State<ServerSpeechPreviewButton> {
  AudioPlayer? _player;
  CancelToken? _request;
  bool _loading = false;

  @override
  void dispose() {
    _request?.cancel();
    unawaited(_player?.dispose());
    super.dispose();
  }

  Future<void> _toggle() async {
    final active = _request;
    if (active != null) {
      if (active.isCancelled) return;
      active.cancel();
      try {
        await _player?.stop();
      } finally {
        if (mounted && _request == active) {
          setState(() {
            _request = null;
            _loading = false;
          });
        }
      }
      return;
    }

    final load = widget.load;
    if (load == null) return;
    final request = CancelToken();
    setState(() {
      _request = request;
      _loading = true;
    });
    try {
      final audio = await load(request);
      if (!mounted || request.isCancelled) return;
      final player = _player ??= AudioPlayer();
      final uri = Uri.dataFromBytes(audio.bytes, mimeType: audio.mimeType);
      await player.setAudioSource(AudioSource.uri(uri));
      if (!mounted || request.isCancelled) return;
      setState(() => _loading = false);
      await player.play();
    } catch (error) {
      if (!mounted || request.isCancelled) return;
      final l10n = AppLocalizations.of(context);
      ScaffoldMessenger.of(context).showSnackBar(SnackBar(
        content: Text(serverTtsErrorMessage(error) ??
            l10n.translate('audiobook_server_preview_error')),
      ));
    } finally {
      if (mounted && _request == request && !request.isCancelled) {
        setState(() {
          _request = null;
          _loading = false;
        });
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    final active = _request != null;
    return OutlinedButton.icon(
      onPressed:
          active || widget.load != null ? () => unawaited(_toggle()) : null,
      icon: _loading
          ? const SizedBox.square(
              dimension: 16,
              child: CircularProgressIndicator(strokeWidth: 2),
            )
          : Icon(active ? Icons.stop_rounded : Icons.play_arrow_rounded),
      label: Text(active
          ? l10n.translate('audiobook_server_preview_stop')
          : widget.label ?? l10n.translate('audiobook_server_preview')),
    );
  }
}
