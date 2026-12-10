import 'dart:math' as math;
import 'dart:ui' as ui;

import 'package:flutter/material.dart';

import 'novel_html_pages.dart';
import 'novel_settings.dart';
import 'page_curl_engine.dart';
import 'paper_turn_sound.dart';

/// Controller allowing [NovelReaderScreen] to trigger animated 3D curls
/// from tap zones, keyboard arrows, or auto-page timers.
class NovelRealisticCurlController {
  _NovelRealisticCurlStageState? _state;

  void _attach(_NovelRealisticCurlStageState state) => _state = state;
  void _detach(_NovelRealisticCurlStageState state) {
    if (_state == state) _state = null;
  }

  void flipNext({CornerVertical corner = CornerVertical.bottom}) {
    _state?._triggerAutoFlip(isNext: true, cornerY: corner);
  }

  void flipPrevious({CornerVertical corner = CornerVertical.bottom}) {
    _state?._triggerAutoFlip(isNext: false, cornerY: corner);
  }
}

/// Interactive 3D realistic page-curl stage for Flutter's Novel Reader.
///
/// Drives [NovelHtmlPages] in a single GPU paint pass (zero duplicate chapter
/// layout), supporting both single-page curl and wide-screen double-page open-book
/// spreads with real-time finger tracking, flick physics, and paper audio.
class NovelRealisticCurlStage extends StatefulWidget {
  final int page;
  final int totalPages;
  final int chapterLoadGeneration;
  final NovelSettings settings;
  final NovelRealisticCurlController? controller;
  final ValueChanged<NovelHtmlPageMetrics> onMetrics;
  final ValueChanged<int> onPageChanged;
  final VoidCallback onNextChapter;
  final VoidCallback onPrevChapter;
  final Widget child;

  const NovelRealisticCurlStage({
    super.key,
    required this.page,
    required this.totalPages,
    required this.chapterLoadGeneration,
    required this.settings,
    required this.onMetrics,
    required this.onPageChanged,
    required this.onNextChapter,
    required this.onPrevChapter,
    required this.child,
    this.controller,
  });

  @override
  State<NovelRealisticCurlStage> createState() =>
      _NovelRealisticCurlStageState();
}

enum _NovelCurlPhase { idle, dragging, autoFlip, settleCommit, settleCancel }

class _NovelRealisticCurlStageState extends State<NovelRealisticCurlStage>
    with SingleTickerProviderStateMixin {
  late final AnimationController _animCtrl;

  _NovelCurlPhase _phase = _NovelCurlPhase.idle;
  bool _isNext = true;
  FlipEdge _flipEdge = FlipEdge.right;
  CornerVertical _cornerY = CornerVertical.bottom;
  bool _isSingleBackUnroll = false;
  int _activeBasePage = 0;

  Size _stageSize = Size.zero;
  bool _isDouble = false;
  Offset _pointer = Offset.zero;
  Offset _startLocal = Offset.zero;
  double _lastDragX = 0;
  int _lastSampleUs = 0;
  double _velocityX = 0;
  bool _dragStarted = false;

  Offset _animFrom = Offset.zero;
  Offset _animTo = Offset.zero;
  bool _soundPlayed = false;

  int get _pageStep => _isDouble ? 2 : 1;

  int _normalizePage(int p) {
    final clamped = p.clamp(0, math.max(0, widget.totalPages - 1)).toInt();
    return _isDouble ? clamped - (clamped % 2) : clamped;
  }

  @override
  void initState() {
    super.initState();
    _activeBasePage = widget.page;
    _animCtrl = AnimationController(
      vsync: this,
      duration: const Duration(milliseconds: 380),
    )
      ..addListener(_onTick)
      ..addStatusListener(_onStatus);
    widget.controller?._attach(this);
  }

  @override
  void didUpdateWidget(covariant NovelRealisticCurlStage oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (oldWidget.controller != widget.controller) {
      oldWidget.controller?._detach(this);
      widget.controller?._attach(this);
    }
    if (oldWidget.chapterLoadGeneration != widget.chapterLoadGeneration) {
      _animCtrl.stop();
      _phase = _NovelCurlPhase.idle;
      _dragStarted = false;
      _activeBasePage = widget.page;
    } else if (_phase == _NovelCurlPhase.idle) {
      _activeBasePage = _normalizePage(widget.page);
    }
  }

  @override
  void dispose() {
    widget.controller?._detach(this);
    _animCtrl.dispose();
    super.dispose();
  }

  bool _canTurnInChapter(bool isNext) {
    if (isNext) {
      return _activeBasePage + _pageStep < widget.totalPages;
    }
    return _activeBasePage > 0;
  }

  void _playSound({double intensity = 1.0}) {
    if (_soundPlayed) return;
    _soundPlayed = true;
    PaperTurnSoundService.instance.play(
      enabled: widget.settings.pageFlipSound,
      paperType: PaperStockType.novel,
      intensity: intensity,
    );
  }

  void _commitPage(bool isNext) {
    if (isNext) {
      if (_activeBasePage + _pageStep < widget.totalPages) {
        final next = _normalizePage(_activeBasePage + _pageStep);
        _activeBasePage = next;
        widget.onPageChanged(next);
      } else {
        widget.onNextChapter();
      }
    } else {
      if (_activeBasePage > 0) {
        final prev = _normalizePage(math.max(0, _activeBasePage - _pageStep));
        _activeBasePage = prev;
        widget.onPageChanged(prev);
      } else {
        widget.onPrevChapter();
      }
    }
  }

  void _triggerAutoFlip({
    required bool isNext,
    CornerVertical cornerY = CornerVertical.bottom,
  }) {
    // Fast-complete existing flip if user taps rapidly
    if (_phase == _NovelCurlPhase.autoFlip ||
        _phase == _NovelCurlPhase.settleCommit) {
      _animCtrl.stop();
      _commitPage(_isNext);
      _phase = _NovelCurlPhase.idle;
    } else if (_phase != _NovelCurlPhase.idle) {
      return;
    }

    if (!_canTurnInChapter(isNext)) {
      _soundPlayed = false;
      _playSound(intensity: 1.0);
      if (isNext) {
        widget.onNextChapter();
      } else {
        widget.onPrevChapter();
      }
      return;
    }

    if (_stageSize.isEmpty ||
        (MediaQuery.maybeDisableAnimationsOf(context) ?? false)) {
      _commitPage(isNext);
      return;
    }

    final singleBackUnroll = !_isDouble && !isNext;
    final flipEdge =
        singleBackUnroll ? FlipEdge.right : (isNext ? FlipEdge.right : FlipEdge.left);
    final layoutMode = _isDouble ? CurlLayoutMode.double : CurlLayoutMode.single;

    setState(() {
      _phase = _NovelCurlPhase.autoFlip;
      _isNext = isNext;
      _flipEdge = flipEdge;
      _cornerY = cornerY;
      _isSingleBackUnroll = singleBackUnroll;
      _soundPlayed = false;
      _pointer = computeAutoFlipPointer(
        t: singleBackUnroll ? 0.99 : 0.01,
        bookWidth: _stageSize.width,
        bookHeight: _stageSize.height,
        flipEdge: flipEdge,
        cornerY: cornerY,
        layoutMode: layoutMode,
      );
    });

    _playSound(intensity: 1.0);
    _animCtrl.duration = const Duration(milliseconds: 390);
    _animCtrl.forward(from: 0);
  }

  void _onTick() {
    if (_stageSize.isEmpty) return;
    final t = _animCtrl.value;
    final w = _stageSize.width;
    final h = _stageSize.height;
    final layoutMode = _isDouble ? CurlLayoutMode.double : CurlLayoutMode.single;

    if (_phase == _NovelCurlPhase.autoFlip) {
      final trajT = _isSingleBackUnroll ? 1.0 - t : t;
      setState(() {
        _pointer = computeAutoFlipPointer(
          t: trajT,
          bookWidth: w,
          bookHeight: h,
          flipEdge: _flipEdge,
          cornerY: _cornerY,
          layoutMode: layoutMode,
        );
      });
    } else if (_phase == _NovelCurlPhase.settleCommit ||
        _phase == _NovelCurlPhase.settleCancel) {
      final eased = curlEaseOutCubic(t);
      final arcLift = math.sin(eased * math.pi) * h * 0.04;
      final liftSign = _cornerY == CornerVertical.bottom ? -1.0 : 1.0;
      setState(() {
        _pointer = Offset(
          ui.lerpDouble(_animFrom.dx, _animTo.dx, eased)!,
          (ui.lerpDouble(_animFrom.dy, _animTo.dy, eased)! + arcLift * liftSign)
              .clamp(2.0, math.max(2.0, h - 2.0)),
        );
      });
    }
  }

  void _onStatus(AnimationStatus status) {
    if (status != AnimationStatus.completed) return;
    final shouldCommit = _phase == _NovelCurlPhase.autoFlip ||
        _phase == _NovelCurlPhase.settleCommit;
    final dirNext = _isNext;

    // Atomically update _activeBasePage AND _phase = idle in the SAME setState
    // so there is NEVER a 1-frame flash back to the previous page!
    int? committedPage;
    bool crossedNextChapter = false;
    bool crossedPrevChapter = false;

    setState(() {
      if (shouldCommit) {
        if (dirNext) {
          if (_activeBasePage + _pageStep < widget.totalPages) {
            committedPage = _normalizePage(_activeBasePage + _pageStep);
            _activeBasePage = committedPage!;
          } else {
            crossedNextChapter = true;
          }
        } else {
          if (_activeBasePage > 0) {
            committedPage =
                _normalizePage(math.max(0, _activeBasePage - _pageStep));
            _activeBasePage = committedPage!;
          } else {
            crossedPrevChapter = true;
          }
        }
      }
      _phase = _NovelCurlPhase.idle;
      _dragStarted = false;
    });

    if (committedPage != null) {
      widget.onPageChanged(committedPage!);
    } else if (crossedNextChapter) {
      widget.onNextChapter();
    } else if (crossedPrevChapter) {
      widget.onPrevChapter();
    }
  }

  void _handleDragStart(DragStartDetails details) {
    if (_phase != _NovelCurlPhase.idle || _stageSize.isEmpty) return;
    _startLocal = details.localPosition;
    _lastDragX = details.localPosition.dx;
    _lastSampleUs = DateTime.now().microsecondsSinceEpoch;
    _velocityX = 0;
    _dragStarted = false;
    _soundPlayed = false;
    _cornerY = selectVerticalCorner(_startLocal.dy, _stageSize.height);
  }

  void _handleDragUpdate(DragUpdateDetails details) {
    if (_stageSize.isEmpty) return;
    if (_phase != _NovelCurlPhase.idle && _phase != _NovelCurlPhase.dragging) {
      return;
    }

    final pos = details.localPosition;
    final nowUs = DateTime.now().microsecondsSinceEpoch;
    final dtSec = math.max(0.004, (nowUs - _lastSampleUs) / 1e6);
    final instVx = (pos.dx - _lastDragX) / dtSec;
    _velocityX = _velocityX * 0.65 + instVx * 0.35;
    _lastDragX = pos.dx;
    _lastSampleUs = nowUs;

    final dx = pos.dx - _startLocal.dx;
    final dy = pos.dy - _startLocal.dy;

    if (!_dragStarted) {
      if (math.sqrt(dx * dx + dy * dy) < 8.0) return;
      _dragStarted = true;
      final isNext = dx < 0;
      if (!_canTurnInChapter(isNext)) return;

      final singleBackUnroll = !_isDouble && !isNext;
      final flipEdge =
          singleBackUnroll ? FlipEdge.right : (isNext ? FlipEdge.right : FlipEdge.left);

      _isNext = isNext;
      _flipEdge = flipEdge;
      _isSingleBackUnroll = singleBackUnroll;
      _phase = _NovelCurlPhase.dragging;
    }

    if (_phase != _NovelCurlPhase.dragging) return;

    final w = _stageSize.width;
    final h = _stageSize.height;
    final layoutMode =
        _isDouble ? CurlLayoutMode.double : CurlLayoutMode.single;

    late double rawX;
    if (_isSingleBackUnroll) {
      final prog = (pos.dx / w).clamp(0.005, 0.995);
      rawX = ui.lerpDouble(-w, w, prog)!;
    } else if (!_isDouble) {
      final dragDelta = math.max(0.0, _startLocal.dx - pos.dx);
      rawX = computeProgressiveSingleDragX(
        dragDeltaPx: dragDelta,
        bookWidth: w,
        flipEdge: _flipEdge,
      );
    } else {
      rawX = pos.dx;
    }

    final mapped = shapeDragPointer(
      Offset(rawX, pos.dy),
      _startLocal.dy,
      h,
      _cornerY,
      bookWidth: w,
      flipEdge: _flipEdge,
      layoutMode: layoutMode,
    );

    setState(() => _pointer = mapped);
  }

  void _handleDragEnd(DragEndDetails details) {
    if (_stageSize.isEmpty) return;
    final w = _stageSize.width;
    final h = _stageSize.height;

    if (_phase != _NovelCurlPhase.dragging) {
      if (_dragStarted) {
        final dx = _lastDragX - _startLocal.dx;
        if (dx.abs() > 44) {
          final isNext = dx < 0;
          if (!_canTurnInChapter(isNext)) {
            _playSound(intensity: 1.0);
            if (isNext) {
              widget.onNextChapter();
            } else {
              widget.onPrevChapter();
            }
          }
        }
      }
      _dragStarted = false;
      return;
    }

    final vx = details.velocity.pixelsPerSecond.dx.abs() > _velocityX.abs()
        ? details.velocity.pixelsPerSecond.dx
        : _velocityX;

    final layoutMode = _isDouble ? CurlLayoutMode.double : CurlLayoutMode.single;
    final geom = computePageCurl(
      bookWidth: w,
      bookHeight: h,
      pointer: _pointer,
      flipEdge: _flipEdge,
      cornerY: _cornerY,
      layoutMode: layoutMode,
    );

    final restY = _cornerY == CornerVertical.bottom ? h - 2.0 : 2.0;
    final leafW = _isDouble ? w * 0.5 : w;

    late bool commit;
    late double targetX;
    if (_isSingleBackUnroll) {
      final unrollProgress = 1.0 - geom.progress;
      commit = unrollProgress >= 0.30 || (vx >= 420.0 && unrollProgress >= 0.04);
      targetX = commit ? w - 0.5 : -w;
    } else {
      commit = shouldCommitFlip(
        progress: geom.progress,
        velocityX: vx,
        flipEdge: _flipEdge,
      );
      if (_isDouble) {
        targetX = commit
            ? (_flipEdge == FlipEdge.right ? 0.5 : w - 0.5)
            : (_flipEdge == FlipEdge.right ? w - 0.5 : 0.5);
      } else {
        targetX = commit ? -w : w - 0.5;
      }
    }

    final durationMs = computeSettleDurationMs(
      remainingDistancePx: (targetX - _pointer.dx).abs(),
      leafWidth: leafW,
      velocityPxPerSec: vx,
    );

    if (commit) {
      final intensity = (0.85 + vx.abs() / 2200.0).clamp(0.75, 1.35);
      _playSound(intensity: intensity);
    }

    setState(() {
      _phase = commit
          ? _NovelCurlPhase.settleCommit
          : _NovelCurlPhase.settleCancel;
      _animFrom = _pointer;
      _animTo = Offset(targetX, restY);
    });
    _animCtrl.duration = Duration(milliseconds: durationMs);
    _animCtrl.forward(from: 0);
  }

  void _handleDragCancel() {
    if (_phase != _NovelCurlPhase.dragging) {
      _dragStarted = false;
      return;
    }
    _handleDragEnd(DragEndDetails());
  }

  @override
  Widget build(BuildContext context) {
    return LayoutBuilder(
      builder: (context, constraints) {
        final w = constraints.maxWidth;
        final h = constraints.maxHeight;
        final isDouble =
            widget.settings.doublePageInLandscape && w >= 720.0;
        _isDouble = isDouble;
        final pageAreaH = math.max(120.0, h - 36.0);
        _stageSize = Size(w, pageAreaH);

        final base = _normalizePage(_activeBasePage);
        NovelCurlPaintState? curlPaintState;

        if (_phase != _NovelCurlPhase.idle && w > 2 && pageAreaH > 2) {
          final layoutMode =
              isDouble ? CurlLayoutMode.double : CurlLayoutMode.single;
          final geom = computePageCurl(
            bookWidth: w,
            bookHeight: pageAreaH,
            pointer: _pointer,
            flipEdge: _flipEdge,
            cornerY: _cornerY,
            layoutMode: layoutMode,
          );

          if (!geom.isFlat) {
            if (isDouble) {
              final turningRight = _flipEdge == FlipEdge.right;
              curlPaintState = NovelCurlPaintState(
                geometry: geom,
                frontPage: turningRight ? base + 1 : base,
                underPage: turningRight ? base + 3 : base - 2,
                backPage: turningRight ? base + 2 : base - 1,
                staticOppositePage: turningRight ? base : base + 1,
                isDark: widget.settings.isDark,
                paperColor: widget.settings.backgroundColor,
                backPaperColor: widget.settings.backPaperColor,
              );
            } else {
              final frontIdx = _isSingleBackUnroll
                  ? math.max(0, base - 1)
                  : base;
              final underIdx = _isSingleBackUnroll
                  ? base
                  : math.min(math.max(0, widget.totalPages - 1), base + 1);
              curlPaintState = NovelCurlPaintState(
                geometry: geom,
                frontPage: frontIdx,
                underPage: underIdx,
                isDark: widget.settings.isDark,
                paperColor: widget.settings.backgroundColor,
                backPaperColor: widget.settings.backPaperColor,
              );
            }
          }
        }

        final pageLabel = isDouble && base + 1 < widget.totalPages
            ? '${base + 1}-${base + 2} / ${widget.totalPages}'
            : '${base + 1} / ${widget.totalPages}';

        return GestureDetector(
          behavior: HitTestBehavior.opaque,
          onHorizontalDragStart: _handleDragStart,
          onHorizontalDragUpdate: _handleDragUpdate,
          onHorizontalDragEnd: _handleDragEnd,
          onHorizontalDragCancel: _handleDragCancel,
          child: Column(
            children: [
              Expanded(
                child: RepaintBoundary(
                  child: ClipRect(
                    child: NovelHtmlPages(
                      key: ValueKey(
                          '${widget.chapterLoadGeneration}:$isDouble'),
                      page: base,
                      doublePage: isDouble,
                      horizontalPadding: widget.settings.horizontalPadding,
                      topPadding: 14,
                      bottomPadding: 4,
                      paperColor: widget.settings.backgroundColor,
                      isDark: widget.settings.isDark,
                      curlState: curlPaintState,
                      onMetrics: widget.onMetrics,
                      child: widget.child,
                    ),
                  ),
                ),
              ),
              SizedBox(
                height: 36,
                child: widget.totalPages > 1
                    ? Center(
                        child: Text(
                          pageLabel,
                          style: TextStyle(
                            fontSize: 10,
                            color: widget.settings.secondaryTextColor,
                          ),
                        ),
                      )
                    : null,
              ),
            ],
          ),
        );
      },
    );
  }
}
