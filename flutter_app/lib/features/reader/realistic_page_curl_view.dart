import 'dart:math' as math;
import 'dart:ui' as ui;

import 'package:flutter/material.dart';

import 'page_curl_engine.dart';
import 'paper_turn_sound.dart';

/// Controller allowing parent widgets (auto-page timer, keyboard shortcuts,
/// custom tap zones) to trigger smooth animated 3D page curls programmatically.
class RealisticPageCurlController {
  _RealisticPageCurlViewState? _state;

  void _attach(_RealisticPageCurlViewState state) => _state = state;
  void _detach(_RealisticPageCurlViewState state) {
    if (_state == state) _state = null;
  }

  /// Trigger a smooth organic forward page curl.
  void flipNext({CornerVertical corner = CornerVertical.bottom}) {
    _state?._triggerAutoFlip(isNext: true, cornerY: corner);
  }

  /// Trigger a smooth organic backward page curl.
  void flipPrevious({CornerVertical corner = CornerVertical.bottom}) {
    _state?._triggerAutoFlip(isNext: false, cornerY: corner);
  }
}

/// Super-realistic 3D Bezier page-curl container for Flutter.
///
/// Supports:
/// - Single-page curl (with realistic backward unroll from the spine!)
/// - Double-page open-book spread curl (real upright reverse page on the back of
///   the turning leaf, central spine gutter shadow, and outer page-edge stack)
/// - LTR and RTL reading directions
/// - Interactive drag from any corner or middle edge + flick velocity physics
/// - Tap zones (left/center/right) with smooth parabolic auto-flip
/// - Optional procedural paper-turn sound effect
class RealisticPageCurlView extends StatefulWidget {
  final int itemCount;
  final int currentIndex;
  final CurlLayoutMode layoutMode;
  final bool isRtl;
  final bool isDark;
  final Color paperColor;
  final Color backPaperColor;
  final bool soundEnabled;
  final PaperStockType paperType;
  final RealisticPageCurlController? controller;

  /// Called when a page/spread flip commits to a new index.
  final ValueChanged<int> onIndexChanged;

  /// Called when trying to flip past the first or last item (`isNext == true` for end).
  final ValueChanged<bool>? onBoundaryReached;

  /// Called when tapping the center third (typically toggles reader overlay).
  final VoidCallback? onTapCenter;

  /// Optional custom tap zone handler (receives horizontal fraction 0..1).
  /// Return `true` if handled, `false` to fall back to default left/center/right behavior.
  final bool Function(double horizontalFraction, CornerVertical cornerY)?
      onTapZone;

  /// Builder for Single-Page mode (returns the full page widget for `index`).
  final Widget Function(BuildContext context, int index)? singlePageBuilder;

  /// Builder for Double-Page Open-Book mode (returns the left or right leaf widget for `spreadIndex`).
  final Widget Function(BuildContext context, int spreadIndex, bool isRightLeaf)?
      doubleLeafBuilder;

  const RealisticPageCurlView({
    super.key,
    required this.itemCount,
    required this.currentIndex,
    required this.onIndexChanged,
    this.layoutMode = CurlLayoutMode.single,
    this.isRtl = false,
    this.isDark = true,
    this.paperColor = const Color(0xFF141418),
    this.backPaperColor = const Color(0xFF1E1E24),
    this.soundEnabled = true,
    this.paperType = PaperStockType.comic,
    this.controller,
    this.onBoundaryReached,
    this.onTapCenter,
    this.onTapZone,
    this.singlePageBuilder,
    this.doubleLeafBuilder,
  }) : assert(
          (layoutMode == CurlLayoutMode.single && singlePageBuilder != null) ||
              (layoutMode == CurlLayoutMode.double && doubleLeafBuilder != null),
        );

  @override
  State<RealisticPageCurlView> createState() => _RealisticPageCurlViewState();
}

enum _CurlPhase { idle, dragging, autoFlip, settleCommit, settleCancel }

class _RealisticPageCurlViewState extends State<RealisticPageCurlView>
    with SingleTickerProviderStateMixin {
  late final AnimationController _animCtrl;

  _CurlPhase _phase = _CurlPhase.idle;
  bool _isNext = true;
  FlipEdge _flipEdge = FlipEdge.right;
  CornerVertical _cornerY = CornerVertical.bottom;
  bool _isSingleBackUnroll = false;
  int _activeBaseIndex = 0;

  Size _viewportSize = Size.zero;
  Offset _pointer = Offset.zero;
  Offset _startLocal = Offset.zero;
  double _lastDragX = 0;
  int _lastSampleUs = 0;
  double _velocityX = 0;
  bool _dragStarted = false;

  Offset _animFrom = Offset.zero;
  Offset _animTo = Offset.zero;
  bool _soundPlayed = false;

  @override
  void initState() {
    super.initState();
    _activeBaseIndex = widget.currentIndex;
    _animCtrl = AnimationController(
      vsync: this,
      duration: const Duration(milliseconds: 380),
    )
      ..addListener(_onAnimationTick)
      ..addStatusListener(_onAnimationStatus);
    widget.controller?._attach(this);
  }

  @override
  void didUpdateWidget(covariant RealisticPageCurlView oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (oldWidget.controller != widget.controller) {
      oldWidget.controller?._detach(this);
      widget.controller?._attach(this);
    }
    if (_phase == _CurlPhase.idle) {
      _activeBaseIndex = widget.currentIndex;
    }
  }

  @override
  void dispose() {
    widget.controller?._detach(this);
    _animCtrl.dispose();
    super.dispose();
  }

  bool _canTurn(bool isNext) {
    if (widget.itemCount <= 1) return false;
    return isNext
        ? _activeBaseIndex < widget.itemCount - 1
        : _activeBaseIndex > 0;
  }

  void _playPaperSound({double intensity = 1.0}) {
    if (_soundPlayed) return;
    _soundPlayed = true;
    PaperTurnSoundService.instance.play(
      enabled: widget.soundEnabled,
      paperType: widget.paperType,
      intensity: intensity,
    );
  }

  void _triggerAutoFlip({
    required bool isNext,
    CornerVertical cornerY = CornerVertical.bottom,
  }) {
    if (_viewportSize.isEmpty) {
      if (_canTurn(isNext)) {
        widget.onIndexChanged(_activeBaseIndex + (isNext ? 1 : -1));
      } else {
        widget.onBoundaryReached?.call(isNext);
      }
      return;
    }

    // Fast-complete previous animation if user taps rapidly
    if (_phase == _CurlPhase.autoFlip || _phase == _CurlPhase.settleCommit) {
      _animCtrl.stop();
      final committed = (_activeBaseIndex + (_isNext ? 1 : -1))
          .clamp(0, math.max(0, widget.itemCount - 1))
          .toInt();
      _activeBaseIndex = committed;
      _phase = _CurlPhase.idle;
      widget.onIndexChanged(committed);
    } else if (_phase != _CurlPhase.idle) {
      return;
    }

    if (!_canTurn(isNext)) {
      widget.onBoundaryReached?.call(isNext);
      return;
    }

    // Respect system reduced-motion setting
    if (MediaQuery.maybeDisableAnimationsOf(context) ?? false) {
      final target = _activeBaseIndex + (isNext ? 1 : -1);
      setState(() => _activeBaseIndex = target);
      widget.onIndexChanged(target);
      return;
    }

    final singleBackUnroll =
        widget.layoutMode == CurlLayoutMode.single && !isNext;
    final flipEdge = singleBackUnroll
        ? (widget.isRtl ? FlipEdge.left : FlipEdge.right)
        : (isNext
            ? (widget.isRtl ? FlipEdge.left : FlipEdge.right)
            : (widget.isRtl ? FlipEdge.right : FlipEdge.left));

    setState(() {
      _phase = _CurlPhase.autoFlip;
      _isNext = isNext;
      _flipEdge = flipEdge;
      _cornerY = cornerY;
      _isSingleBackUnroll = singleBackUnroll;
      _soundPlayed = false;
      _pointer = computeAutoFlipPointer(
        t: singleBackUnroll ? 0.99 : 0.01,
        bookWidth: _viewportSize.width,
        bookHeight: _viewportSize.height,
        flipEdge: flipEdge,
        cornerY: cornerY,
        layoutMode: widget.layoutMode,
      );
    });

    _playPaperSound(intensity: 1.0);
    _animCtrl.duration = const Duration(milliseconds: 400);
    _animCtrl.forward(from: 0);
  }

  void _onAnimationTick() {
    if (_viewportSize.isEmpty) return;
    final t = _animCtrl.value;
    final w = _viewportSize.width;
    final h = _viewportSize.height;

    if (_phase == _CurlPhase.autoFlip) {
      final trajT = _isSingleBackUnroll ? 1.0 - t : t;
      setState(() {
        _pointer = computeAutoFlipPointer(
          t: trajT,
          bookWidth: w,
          bookHeight: h,
          flipEdge: _flipEdge,
          cornerY: _cornerY,
          layoutMode: widget.layoutMode,
        );
      });
    } else if (_phase == _CurlPhase.settleCommit ||
        _phase == _CurlPhase.settleCancel) {
      final eased = curlEaseOutCubic(t);
      final arcLift = math.sin(eased * math.pi) * h * 0.045;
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

  void _onAnimationStatus(AnimationStatus status) {
    if (status != AnimationStatus.completed) return;
    final shouldCommit =
        _phase == _CurlPhase.autoFlip || _phase == _CurlPhase.settleCommit;
    final nextIdx = (_activeBaseIndex + (_isNext ? 1 : -1))
        .clamp(0, math.max(0, widget.itemCount - 1))
        .toInt();

    setState(() {
      if (shouldCommit) {
        _activeBaseIndex = nextIdx;
      }
      _phase = _CurlPhase.idle;
      _dragStarted = false;
    });

    if (shouldCommit) {
      widget.onIndexChanged(nextIdx);
    }
  }

  void _handlePanStart(DragStartDetails details) {
    if (_phase != _CurlPhase.idle || _viewportSize.isEmpty) return;
    _startLocal = details.localPosition;
    _lastDragX = details.localPosition.dx;
    _lastSampleUs = DateTime.now().microsecondsSinceEpoch;
    _velocityX = 0;
    _dragStarted = false;
    _soundPlayed = false;
    _cornerY = selectVerticalCorner(_startLocal.dy, _viewportSize.height);
  }

  void _handlePanUpdate(DragUpdateDetails details) {
    if (_viewportSize.isEmpty) return;
    if (_phase != _CurlPhase.idle && _phase != _CurlPhase.dragging) return;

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
      // Ignore predominantly vertical drags so vertical gestures don't hijack
      if (dy.abs() > dx.abs() * 1.45) return;

      _dragStarted = true;
      final draggingLeft = dx < 0;
      final isNext = widget.isRtl ? !draggingLeft : draggingLeft;
      if (!_canTurn(isNext)) {
        return;
      }

      final singleBackUnroll =
          widget.layoutMode == CurlLayoutMode.single && !isNext;
      final flipEdge = singleBackUnroll
          ? (widget.isRtl ? FlipEdge.left : FlipEdge.right)
          : (isNext
              ? (widget.isRtl ? FlipEdge.left : FlipEdge.right)
              : (widget.isRtl ? FlipEdge.right : FlipEdge.left));

      _isNext = isNext;
      _flipEdge = flipEdge;
      _isSingleBackUnroll = singleBackUnroll;
      _phase = _CurlPhase.dragging;
    }

    if (_phase != _CurlPhase.dragging) return;

    final w = _viewportSize.width;
    final h = _viewportSize.height;

    late double rawX;
    if (_isSingleBackUnroll) {
      final prog = widget.isRtl
          ? ((w - pos.dx) / w).clamp(0.005, 0.995)
          : (pos.dx / w).clamp(0.005, 0.995);
      rawX = widget.isRtl
          ? ui.lerpDouble(2.0 * w, 0.0, prog)!
          : ui.lerpDouble(-w, w, prog)!;
    } else if (widget.layoutMode == CurlLayoutMode.single) {
      final dragDelta = _flipEdge == FlipEdge.right
          ? math.max(0.0, _startLocal.dx - pos.dx)
          : math.max(0.0, pos.dx - _startLocal.dx);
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
      layoutMode: widget.layoutMode,
    );

    setState(() => _pointer = mapped);
  }

  void _handlePanEnd(DragEndDetails details) {
    if (_viewportSize.isEmpty) return;
    final w = _viewportSize.width;
    final h = _viewportSize.height;

    if (_phase != _CurlPhase.dragging) {
      // Check boundary swipe
      if (_dragStarted) {
        final dx = _lastDragX - _startLocal.dx;
        if (dx.abs() > 48) {
          final isNext = widget.isRtl ? dx > 0 : dx < 0;
          if (!_canTurn(isNext)) {
            widget.onBoundaryReached?.call(isNext);
          }
        }
      }
      _dragStarted = false;
      return;
    }

    final vx = details.velocity.pixelsPerSecond.dx.abs() > _velocityX.abs()
        ? details.velocity.pixelsPerSecond.dx
        : _velocityX;

    final geom = computePageCurl(
      bookWidth: w,
      bookHeight: h,
      pointer: _pointer,
      flipEdge: _flipEdge,
      cornerY: _cornerY,
      layoutMode: widget.layoutMode,
    );

    final restY = _cornerY == CornerVertical.bottom ? h - 2.0 : 2.0;
    final leafW = widget.layoutMode == CurlLayoutMode.double ? w * 0.5 : w;
    late bool commit;
    late double targetX;

    if (_isSingleBackUnroll) {
      final unrollProgress = 1.0 - geom.progress;
      final directedVel = widget.isRtl ? -vx : vx;
      commit =
          unrollProgress >= 0.30 || (directedVel >= 420.0 && unrollProgress >= 0.04);
      targetX = commit
          ? (widget.isRtl ? 0.5 : w - 0.5)
          : (widget.isRtl ? 2.0 * w : -w);
    } else {
      commit = shouldCommitFlip(
        progress: geom.progress,
        velocityX: vx,
        flipEdge: _flipEdge,
      );
      if (widget.layoutMode == CurlLayoutMode.double) {
        targetX = commit
            ? (_flipEdge == FlipEdge.right ? 0.5 : w - 0.5)
            : (_flipEdge == FlipEdge.right ? w - 0.5 : 0.5);
      } else {
        targetX = commit
            ? (_flipEdge == FlipEdge.right ? -w : 2.0 * w)
            : (_flipEdge == FlipEdge.right ? w - 0.5 : 0.5);
      }
    }

    final durationMs = computeSettleDurationMs(
      remainingDistancePx: (targetX - _pointer.dx).abs(),
      leafWidth: leafW,
      velocityPxPerSec: vx,
    );

    if (commit) {
      final intensity = (0.85 + vx.abs() / 2200.0).clamp(0.75, 1.35);
      _playPaperSound(intensity: intensity);
    }

    setState(() {
      _phase = commit ? _CurlPhase.settleCommit : _CurlPhase.settleCancel;
      _animFrom = _pointer;
      _animTo = Offset(targetX, restY);
    });
    _animCtrl.duration = Duration(milliseconds: durationMs);
    _animCtrl.forward(from: 0);
  }

  void _handlePanCancel() {
    if (_phase != _CurlPhase.dragging) {
      _dragStarted = false;
      return;
    }
    _handlePanEnd(DragEndDetails());
  }

  void _handleTapUp(TapUpDetails details) {
    if (_viewportSize.isEmpty) return;
    final frac = (details.localPosition.dx / _viewportSize.width).clamp(0.0, 1.0);
    final cornerY =
        selectVerticalCorner(details.localPosition.dy, _viewportSize.height);

    if (widget.onTapZone != null && widget.onTapZone!(frac, cornerY)) {
      return;
    }

    if (frac > 0.32 && frac < 0.68) {
      widget.onTapCenter?.call();
      return;
    }

    final tappedRight = frac >= 0.5;
    final isNext = widget.isRtl ? !tappedRight : tappedRight;
    _triggerAutoFlip(isNext: isNext, cornerY: cornerY);
  }

  @override
  Widget build(BuildContext context) {
    return LayoutBuilder(
      builder: (context, constraints) {
        final size = Size(constraints.maxWidth, constraints.maxHeight);
        _viewportSize = size;

        final isDouble = widget.layoutMode == CurlLayoutMode.double;
        final isCurling = _phase != _CurlPhase.idle;

        Widget content;
        if (!isCurling) {
          content = _buildRestingView(context, size, isDouble);
        } else {
          final geom = computePageCurl(
            bookWidth: size.width,
            bookHeight: size.height,
            pointer: _pointer,
            flipEdge: _flipEdge,
            cornerY: _cornerY,
            layoutMode: widget.layoutMode,
          );
          content = isDouble
              ? _buildDoubleCurlingView(context, size, geom)
              : _buildSingleCurlingView(context, size, geom);
        }

        return GestureDetector(
          behavior: HitTestBehavior.opaque,
          onTapUp: _handleTapUp,
          onHorizontalDragStart: _handlePanStart,
          onHorizontalDragUpdate: _handlePanUpdate,
          onHorizontalDragEnd: _handlePanEnd,
          onHorizontalDragCancel: _handlePanCancel,
          child: ClipRect(child: content),
        );
      },
    );
  }

  Widget _buildRestingView(BuildContext context, Size size, bool isDouble) {
    if (!isDouble) {
      return SizedBox.expand(
        child: ColoredBox(
          color: widget.paperColor,
          child: widget.singlePageBuilder!(context, _activeBaseIndex),
        ),
      );
    }

    return Stack(
      fit: StackFit.expand,
      children: [
        ColoredBox(color: widget.paperColor),
        Row(
          children: [
            Expanded(
              child: widget.doubleLeafBuilder!(context, _activeBaseIndex, false),
            ),
            Expanded(
              child: widget.doubleLeafBuilder!(context, _activeBaseIndex, true),
            ),
          ],
        ),
        IgnorePointer(
          child: CustomPaint(
            size: size,
            painter: _SpineGutterPainter(isDark: widget.isDark),
          ),
        ),
      ],
    );
  }

  Widget _buildSingleCurlingView(
    BuildContext context,
    Size size,
    PageCurlGeometry geom,
  ) {
    final frontIdx = _isSingleBackUnroll
        ? math.max(0, _activeBaseIndex - 1)
        : _activeBaseIndex;
    final underIdx = _isSingleBackUnroll
        ? _activeBaseIndex
        : (_isNext
            ? math.min(widget.itemCount - 1, _activeBaseIndex + 1)
            : math.max(0, _activeBaseIndex - 1));

    return Stack(
      fit: StackFit.expand,
      children: [
        // 1) Region C: Revealed page underneath + curved drop shadow
        if (!geom.isFlat)
          ClipPath(
            clipper: _DirectPathClipper(geom.regionCPath),
            child: Stack(
              fit: StackFit.expand,
              children: [
                ColoredBox(color: widget.paperColor),
                RepaintBoundary(
                  child: widget.singlePageBuilder!(context, underIdx),
                ),
                CustomPaint(
                  size: size,
                  painter: _UnderShadowPainter(
                    geom: geom,
                    isDark: widget.isDark,
                  ),
                ),
              ],
            ),
          ),

        // 2) Region A: Unfolded front page
        ClipPath(
          clipper: _DirectPathClipper(geom.regionAPath),
          child: Stack(
            fit: StackFit.expand,
            children: [
              ColoredBox(color: widget.paperColor),
              RepaintBoundary(
                child: widget.singlePageBuilder!(context, frontIdx),
              ),
            ],
          ),
        ),

        // 3) Front contact shadow cast by curled back leaf onto Region A
        if (!geom.isFlat)
          IgnorePointer(
            child: CustomPaint(
              size: size,
              painter: _FrontShadowPainter(geom: geom, isDark: widget.isDark),
            ),
          ),

        // 4) Region B: Curled paper underside with translucent mirrored bleed-through + 3D cylindrical lighting
        if (!geom.isFlat)
          ClipPath(
            clipper: _DirectPathClipper(geom.regionBPath),
            child: Stack(
              fit: StackFit.expand,
              children: [
                ColoredBox(color: widget.backPaperColor),
                Transform(
                  transform: geom.reflectionMatrix,
                  alignment: Alignment.topLeft,
                  child: RepaintBoundary(
                    child: widget.singlePageBuilder!(context, frontIdx),
                  ),
                ),
                // Paper veil gives authentic ink bleed-through without expensive saveLayer
                ColoredBox(
                  color: widget.backPaperColor
                      .withValues(alpha: widget.isDark ? 0.80 : 0.76),
                ),
                CustomPaint(
                  size: size,
                  painter: _BackShadingPainter(
                    geom: geom,
                    isDark: widget.isDark,
                  ),
                ),
              ],
            ),
          ),
      ],
    );
  }

  Widget _buildDoubleCurlingView(
    BuildContext context,
    Size size,
    PageCurlGeometry geom,
  ) {
    final targetSpread = (_activeBaseIndex + (_isNext ? 1 : -1))
        .clamp(0, math.max(0, widget.itemCount - 1))
        .toInt();
    final turningRight = _flipEdge == FlipEdge.right;
    final halfW = size.width * 0.5;

    Widget buildHalfPositioned(
      bool isRightHalf,
      Widget child, {
      bool mirrorHorizontally = false,
    }) {
      Widget inner = child;
      if (mirrorHorizontally) {
        inner = Transform(
          alignment: Alignment.center,
          transform: Matrix4.diagonal3Values(-1.0, 1.0, 1.0),
          child: child,
        );
      }
      return Positioned(
        top: 0,
        bottom: 0,
        left: isRightHalf ? halfW : 0,
        width: halfW,
        child: inner,
      );
    }

    return Stack(
      fit: StackFit.expand,
      children: [
        ColoredBox(color: widget.paperColor),

        // 1) Static opposite leaf
        buildHalfPositioned(
          !turningRight,
          RepaintBoundary(
            child: widget.doubleLeafBuilder!(
              context,
              _activeBaseIndex,
              !turningRight,
            ),
          ),
        ),

        // 2) Region C: Revealed page underneath turning leaf + deep curved drop shadow
        if (!geom.isFlat)
          ClipPath(
            clipper: _DirectPathClipper(geom.regionCPath),
            child: Stack(
              fit: StackFit.expand,
              children: [
                buildHalfPositioned(
                  turningRight,
                  RepaintBoundary(
                    child: widget.doubleLeafBuilder!(
                      context,
                      targetSpread,
                      turningRight,
                    ),
                  ),
                ),
                CustomPaint(
                  size: size,
                  painter: _UnderShadowPainter(
                    geom: geom,
                    isDark: widget.isDark,
                  ),
                ),
              ],
            ),
          ),

        // 3) Region A: Unfolded front of turning leaf
        ClipPath(
          clipper: _DirectPathClipper(geom.regionAPath),
          child: Stack(
            fit: StackFit.expand,
            children: [
              buildHalfPositioned(
                turningRight,
                RepaintBoundary(
                  child: widget.doubleLeafBuilder!(
                    context,
                    _activeBaseIndex,
                    turningRight,
                  ),
                ),
              ),
            ],
          ),
        ),

        // 4) Front contact shadow cast across Region A and opposite leaf
        if (!geom.isFlat)
          IgnorePointer(
            child: CustomPaint(
              size: size,
              painter: _FrontShadowPainter(geom: geom, isDark: widget.isDark),
            ),
          ),

        // 5) Region B: Real reverse side of turning leaf (un-mirrored upright!) + 3D cylindrical lighting
        if (!geom.isFlat)
          ClipPath(
            clipper: _DirectPathClipper(geom.regionBPath),
            child: Stack(
              fit: StackFit.expand,
              children: [
                ColoredBox(color: widget.backPaperColor),
                Transform(
                  transform: geom.reflectionMatrix,
                  alignment: Alignment.topLeft,
                  child: Stack(
                    fit: StackFit.expand,
                    children: [
                      buildHalfPositioned(
                        turningRight,
                        RepaintBoundary(
                          child: widget.doubleLeafBuilder!(
                            context,
                            targetSpread,
                            !turningRight,
                          ),
                        ),
                        mirrorHorizontally: true,
                      ),
                    ],
                  ),
                ),
                CustomPaint(
                  size: size,
                  painter: _BackShadingPainter(
                    geom: geom,
                    isDark: widget.isDark,
                  ),
                ),
              ],
            ),
          ),

        // 6) Book spine gutter & outer page-edge thickness stack
        IgnorePointer(
          child: CustomPaint(
            size: size,
            painter: _SpineGutterPainter(isDark: widget.isDark),
          ),
        ),
      ],
    );
  }
}

class _DirectPathClipper extends CustomClipper<Path> {
  final Path path;
  const _DirectPathClipper(this.path);

  @override
  Path getClip(Size size) => path;

  @override
  bool shouldReclip(covariant _DirectPathClipper oldClipper) => true;
}

class _SpineGutterPainter extends CustomPainter {
  final bool isDark;
  const _SpineGutterPainter({required this.isDark});

  @override
  void paint(Canvas canvas, Size size) {
    paintBookSpineAndEdges(canvas, size, isDark: isDark);
  }

  @override
  bool shouldRepaint(covariant _SpineGutterPainter oldDelegate) =>
      oldDelegate.isDark != isDark;
}

class _UnderShadowPainter extends CustomPainter {
  final PageCurlGeometry geom;
  final bool isDark;
  const _UnderShadowPainter({required this.geom, required this.isDark});

  @override
  void paint(Canvas canvas, Size size) {
    paintCurlUnderShadow(canvas, geom, isDark: isDark);
  }

  @override
  bool shouldRepaint(covariant _UnderShadowPainter oldDelegate) => true;
}

class _FrontShadowPainter extends CustomPainter {
  final PageCurlGeometry geom;
  final bool isDark;
  const _FrontShadowPainter({required this.geom, required this.isDark});

  @override
  void paint(Canvas canvas, Size size) {
    paintCurlFrontShadow(canvas, geom, isDark: isDark);
  }

  @override
  bool shouldRepaint(covariant _FrontShadowPainter oldDelegate) => true;
}

class _BackShadingPainter extends CustomPainter {
  final PageCurlGeometry geom;
  final bool isDark;
  const _BackShadingPainter({required this.geom, required this.isDark});

  @override
  void paint(Canvas canvas, Size size) {
    paintCurlBackShading(canvas, geom, isDark: isDark);
  }

  @override
  bool shouldRepaint(covariant _BackShadingPainter oldDelegate) => true;
}
