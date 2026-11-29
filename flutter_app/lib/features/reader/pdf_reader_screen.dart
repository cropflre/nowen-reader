import 'dart:async';
import 'dart:io';

import 'package:dio/dio.dart';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:path_provider/path_provider.dart';
import 'package:pdfrx/pdfrx.dart';

import '../../data/api/api_client.dart';
import '../../data/api/comic_api.dart';
import '../../data/providers/auth_provider.dart';
import '../../data/providers/comic_provider.dart';
import '../../data/services/cache_service.dart';
import '../../data/services/reading_activity_tracker.dart';

/// PDF 阅读器 — 基于 pdfrx（PDFium），支持全平台
class PdfReaderScreen extends ConsumerStatefulWidget {
  final String comicId;
  final int initialPage;

  const PdfReaderScreen({
    super.key,
    required this.comicId,
    this.initialPage = 0,
  });

  @override
  ConsumerState<PdfReaderScreen> createState() => _PdfReaderScreenState();
}

class _PdfReaderScreenState extends ConsumerState<PdfReaderScreen> {
  bool _loading = true;
  String? _error;
  String? _localPath;
  int _currentPage = 0;
  int _totalPages = 0;
  bool _showOverlay = false;

  late final PdfViewerController _pdfController;

  late final ComicApi _api;
  late final ReadingActivityTracker _activity;
  CancelToken? _downloadCancelToken;

  @override
  void initState() {
    super.initState();
    _currentPage = widget.initialPage;
    _pdfController = PdfViewerController();
    _api = ref.read(comicApiProvider);
    _activity = ReadingActivityTracker(api: _api, comicId: widget.comicId);
    // 全屏沉浸模式
    SystemChrome.setEnabledSystemUIMode(SystemUiMode.immersiveSticky);
    _downloadAndOpen();
  }

  @override
  void dispose() {
    _downloadCancelToken?.cancel('PdfReaderScreen disposed');
    _downloadCancelToken = null;
    SystemChrome.setEnabledSystemUIMode(SystemUiMode.edgeToEdge);
    _activity.dispose();
    super.dispose();
  }

  Future<void> _deleteFileQuietly(File file) async {
    try {
      if (await file.exists()) {
        await file.delete();
      }
    } catch (_) {}
  }

  /// 流式下载 PDF 文件到本地临时目录（原子重命名，避免整本缓冲入内存）
  Future<void> _downloadAndOpen() async {
    _downloadCancelToken?.cancel('Restarting PDF download');
    final cancelToken = CancelToken();
    _downloadCancelToken = cancelToken;

    File? tmpFile;
    try {
      // 检查本地缓存
      final dir = await getTemporaryDirectory();
      final localFile = File('${dir.path}/pdf_cache/${widget.comicId}.pdf');

      if (await localFile.exists()) {
        if (mounted && !cancelToken.isCancelled) {
          setState(() {
            _localPath = localFile.path;
            _loading = false;
          });
        }
        return;
      }

      await localFile.parent.create(recursive: true);
      if (cancelToken.isCancelled || !mounted) return;

      final apiClient = ref.read(apiClientProvider);
      final String pdfUrl;
      if (apiClient.dio.options.baseUrl.isNotEmpty) {
        pdfUrl = '/comics/${widget.comicId}/pdf';
      } else {
        final serverUrl = apiClient.baseUrl.isNotEmpty
            ? apiClient.baseUrl
            : ref.read(authProvider).serverUrl;
        final cleanUrl = serverUrl.endsWith('/')
            ? serverUrl.substring(0, serverUrl.length - 1)
            : serverUrl;
        pdfUrl = '$cleanUrl/api/comics/${widget.comicId}/pdf';
      }

      tmpFile = File('${localFile.path}.tmp');
      await apiClient.dio.download(
        pdfUrl,
        tmpFile.path,
        cancelToken: cancelToken,
        deleteOnError: true,
        options: Options(
          receiveTimeout: const Duration(minutes: 5),
          headers: const {'Accept': 'application/pdf, */*'},
        ),
      );

      if (cancelToken.isCancelled || !mounted) {
        await _deleteFileQuietly(tmpFile);
        return;
      }

      if (await localFile.exists()) {
        await _deleteFileQuietly(tmpFile);
      } else {
        await tmpFile.rename(localFile.path);
      }
      unawaited(cacheService.getPdfCacheBytes());

      if (mounted) {
        setState(() {
          _localPath = localFile.path;
          _loading = false;
        });
      }
    } on DioException catch (e) {
      if (tmpFile != null) {
        await _deleteFileQuietly(tmpFile);
      }
      if (CancelToken.isCancel(e) || cancelToken.isCancelled || !mounted) {
        return;
      }
      setState(() {
        _error = 'PDF 加载失败: $e';
        _loading = false;
      });
    } catch (e) {
      if (tmpFile != null) {
        await _deleteFileQuietly(tmpFile);
      }
      if (cancelToken.isCancelled || !mounted) return;
      setState(() {
        _error = 'PDF 加载失败: $e';
        _loading = false;
      });
    } finally {
      if (identical(_downloadCancelToken, cancelToken)) {
        _downloadCancelToken = null;
      }
    }
  }

  Future<void> _onWillPop() async {
    await _activity.finish();
    if (mounted) {
      notifyReadingProgress(ref, widget.comicId);
      Navigator.of(context).pop();
    }
  }

  void _toggleOverlay() {
    setState(() => _showOverlay = !_showOverlay);
    if (_showOverlay) {
      SystemChrome.setEnabledSystemUIMode(SystemUiMode.edgeToEdge);
    } else {
      SystemChrome.setEnabledSystemUIMode(SystemUiMode.immersiveSticky);
    }
  }

  @override
  Widget build(BuildContext context) {
    if (_loading) {
      return const Scaffold(
        backgroundColor: Colors.black,
        body: Center(
          child: Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              CircularProgressIndicator(color: Colors.white),
              SizedBox(height: 16),
              Text('正在加载 PDF...', style: TextStyle(color: Colors.white70)),
            ],
          ),
        ),
      );
    }

    if (_error != null) {
      return Scaffold(
        backgroundColor: Colors.black,
        body: Center(
          child: Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              const Icon(Icons.error_outline, color: Colors.red, size: 48),
              const SizedBox(height: 16),
              Padding(
                padding: const EdgeInsets.symmetric(horizontal: 32),
                child: Text(
                  _error!,
                  style: const TextStyle(color: Colors.white70),
                  textAlign: TextAlign.center,
                ),
              ),
              const SizedBox(height: 16),
              ElevatedButton(
                onPressed: () {
                  setState(() {
                    _loading = true;
                    _error = null;
                  });
                  _downloadAndOpen();
                },
                child: const Text('重试'),
              ),
            ],
          ),
        ),
      );
    }

    return PopScope(
      canPop: false,
      onPopInvokedWithResult: (didPop, _) async {
        if (didPop) return;
        await _onWillPop();
      },
      child: Scaffold(
        backgroundColor: Colors.black,
        body: Stack(
          children: [
            // PDF 主体 — 使用 pdfrx
            PdfViewer.file(
              _localPath!,
              controller: _pdfController,
              initialPageNumber: widget.initialPage + 1,
              params: PdfViewerParams(
                maxScale: 8.0,
                backgroundColor: Colors.black,
                onPageChanged: (pageNumber) {
                  if (pageNumber != null) {
                    setState(() => _currentPage = pageNumber - 1);
                    _activity.updatePage(_currentPage, _totalPages);
                  }
                },
                onViewerReady: (document, controller) {
                  setState(() {
                    _totalPages = document.pages.length;
                  });
                  _activity.start(_currentPage, _totalPages);
                },
                onGeneralTap: (context, controller, details) {
                  _toggleOverlay();
                  return true;
                },
              ),
            ),

            // 顶部 & 底部覆盖层
            if (_showOverlay) ...[
              _buildTopOverlay(),
              _buildBottomOverlay(),
            ],
          ],
        ),
      ),
    );
  }

  /// 顶部工具栏
  Widget _buildTopOverlay() {
    return Positioned(
      top: 0,
      left: 0,
      right: 0,
      child: Container(
        decoration: const BoxDecoration(
          gradient: LinearGradient(
            begin: Alignment.topCenter,
            end: Alignment.bottomCenter,
            colors: [Colors.black87, Colors.transparent],
          ),
        ),
        child: SafeArea(
          bottom: false,
          child: Row(
            children: [
              IconButton(
                icon: const Icon(Icons.arrow_back, color: Colors.white),
                onPressed: _onWillPop,
              ),
              Expanded(
                child: Text(
                  '${_currentPage + 1} / $_totalPages',
                  textAlign: TextAlign.center,
                  style: const TextStyle(
                    color: Colors.white,
                    fontSize: 16,
                    fontWeight: FontWeight.w500,
                  ),
                ),
              ),
              const SizedBox(width: 48),
            ],
          ),
        ),
      ),
    );
  }

  /// 底部工具栏
  Widget _buildBottomOverlay() {
    return Positioned(
      bottom: 0,
      left: 0,
      right: 0,
      child: Container(
        decoration: const BoxDecoration(
          gradient: LinearGradient(
            begin: Alignment.bottomCenter,
            end: Alignment.topCenter,
            colors: [Colors.black87, Colors.transparent],
          ),
        ),
        child: SafeArea(
          top: false,
          child: Padding(
            padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 8),
            child: Row(
              children: [
                Text(
                  '${_currentPage + 1}',
                  style: const TextStyle(color: Colors.white70, fontSize: 12),
                ),
                Expanded(
                  child: Slider(
                    value: _currentPage.toDouble(),
                    min: 0,
                    max: (_totalPages - 1).toDouble().clamp(0, double.infinity),
                    onChanged: (value) {
                      final page = value.round();
                      _pdfController.goToPage(pageNumber: page + 1);
                    },
                  ),
                ),
                Text(
                  '$_totalPages',
                  style: const TextStyle(color: Colors.white70, fontSize: 12),
                ),
              ],
            ),
          ),
        ),
      ),
    );
  }
}
