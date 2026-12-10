import 'dart:math' as math;
import 'dart:ui' as ui;

import 'package:flutter/foundation.dart';
import 'package:flutter/rendering.dart';
import 'package:flutter/widgets.dart';

import 'page_curl_engine.dart';

/// A range in the chapter's actual layout, rather than a fixed-height crop.
@immutable
class NovelPageSlice {
  const NovelPageSlice(this.start, this.end);

  final double start;
  final double end;
  double get height => end - start;

  @override
  bool operator ==(Object other) =>
      other is NovelPageSlice && start == other.start && end == other.end;

  @override
  int get hashCode => Object.hash(start, end);
}

@immutable
class NovelHtmlPageMetrics {
  const NovelHtmlPageMetrics(this.viewport, this.pages);

  final Size viewport;
  final List<NovelPageSlice> pages;

  @override
  bool operator ==(Object other) =>
      other is NovelHtmlPageMetrics &&
      viewport == other.viewport &&
      listEquals(pages, other.pages);

  @override
  int get hashCode => Object.hash(viewport, Object.hashAll(pages));
}

/// Optional live 3D curl state passed into [NovelHtmlPages] so a single
/// laid-out chapter can paint front, revealed-under, and curled-back pages
/// in one 120fps Skia/Impeller pass with zero duplicate layout.
class NovelCurlPaintState {
  final PageCurlGeometry geometry;
  final int frontPage;
  final int? underPage;
  final int? backPage;
  final int? staticOppositePage;
  final bool isDark;
  final Color paperColor;
  final Color backPaperColor;

  const NovelCurlPaintState({
    required this.geometry,
    required this.frontPage,
    this.underPage,
    this.backPage,
    this.staticOppositePage,
    required this.isDark,
    required this.paperColor,
    required this.backPaperColor,
  });
}

/// Lay out the chapter once and paint either the current page's complete lines,
/// an open-book double-page spread, or a live 3D Bezier page curl.
/// Layout changes, including asynchronously loaded images, rebuild the ranges.
class NovelHtmlPages extends SingleChildRenderObjectWidget {
  const NovelHtmlPages({
    super.key,
    required this.page,
    required this.onMetrics,
    this.doublePage = false,
    this.horizontalPadding = 0,
    this.topPadding = 0,
    this.bottomPadding = 0,
    this.paperColor = const Color(0xFF18181B),
    this.isDark = true,
    this.curlState,
    required super.child,
  });

  final int page;
  final ValueChanged<NovelHtmlPageMetrics> onMetrics;
  final bool doublePage;
  final double horizontalPadding;
  final double topPadding;
  final double bottomPadding;
  final Color paperColor;
  final bool isDark;
  final NovelCurlPaintState? curlState;

  @override
  RenderNovelHtmlPages createRenderObject(BuildContext context) =>
      RenderNovelHtmlPages(
        page: page,
        onMetrics: onMetrics,
        doublePage: doublePage,
        horizontalPadding: horizontalPadding,
        topPadding: topPadding,
        bottomPadding: bottomPadding,
        paperColor: paperColor,
        isDark: isDark,
        curlState: curlState,
      );

  @override
  void updateRenderObject(
      BuildContext context, RenderNovelHtmlPages renderObject) {
    renderObject
      ..page = page
      ..onMetrics = onMetrics
      ..doublePage = doublePage
      ..horizontalPadding = horizontalPadding
      ..topPadding = topPadding
      ..bottomPadding = bottomPadding
      ..paperColor = paperColor
      ..isDark = isDark
      ..curlState = curlState;
  }
}

/// Keep a title, illustration or chapter navigation row on one page.
class NovelPageAtomic extends SingleChildRenderObjectWidget {
  const NovelPageAtomic({super.key, required super.child});

  @override
  RenderObject createRenderObject(BuildContext context) =>
      _RenderNovelPageAtomic();
}

class _RenderNovelPageAtomic extends RenderProxyBox {
  Size measuredSize = Size.zero;

  @override
  void performLayout() {
    super.performLayout();
    measuredSize = size;
  }
}

class RenderNovelHtmlPages extends RenderProxyBox {
  RenderNovelHtmlPages({
    required int page,
    required ValueChanged<NovelHtmlPageMetrics> onMetrics,
    bool doublePage = false,
    double horizontalPadding = 0,
    double topPadding = 0,
    double bottomPadding = 0,
    Color paperColor = const Color(0xFF18181B),
    bool isDark = true,
    NovelCurlPaintState? curlState,
  })  : _page = page,
        _onMetrics = onMetrics,
        _doublePage = doublePage,
        _horizontalPadding = horizontalPadding,
        _topPadding = topPadding,
        _bottomPadding = bottomPadding,
        _paperColor = paperColor,
        _isDark = isDark,
        _curlState = curlState;

  int _page;
  ValueChanged<NovelHtmlPageMetrics> _onMetrics;
  bool _doublePage;
  double _horizontalPadding;
  double _topPadding;
  double _bottomPadding;
  Color _paperColor;
  bool _isDark;
  NovelCurlPaintState? _curlState;
  NovelHtmlPageMetrics? _metrics;

  NovelHtmlPageMetrics? get metrics => _metrics;

  NovelPageSlice _sliceFor(int index) {
    final pages = _metrics?.pages;
    if (pages == null || pages.isEmpty) return const NovelPageSlice(0, 0);
    return pages[index.clamp(0, pages.length - 1)];
  }

  NovelPageSlice get visibleSlice => _sliceFor(_page);

  double get _leafWidth => _doublePage ? size.width * 0.5 : size.width;
  double get _contentWidth => math.max(1.0, _leafWidth - _horizontalPadding * 2);
  double get _contentHeight =>
      math.max(1.0, size.height - _topPadding - _bottomPadding);

  set page(int value) {
    if (_page == value) return;
    _page = value;
    markNeedsPaint();
    markNeedsSemanticsUpdate();
  }

  set onMetrics(ValueChanged<NovelHtmlPageMetrics> value) => _onMetrics = value;

  set doublePage(bool value) {
    if (_doublePage == value) return;
    _doublePage = value;
    markNeedsLayout();
  }

  set horizontalPadding(double value) {
    if (_horizontalPadding == value) return;
    _horizontalPadding = value;
    markNeedsLayout();
  }

  set topPadding(double value) {
    if (_topPadding == value) return;
    _topPadding = value;
    markNeedsLayout();
  }

  set bottomPadding(double value) {
    if (_bottomPadding == value) return;
    _bottomPadding = value;
    markNeedsLayout();
  }

  set paperColor(Color value) {
    if (_paperColor == value) return;
    _paperColor = value;
    markNeedsPaint();
  }

  set isDark(bool value) {
    if (_isDark == value) return;
    _isDark = value;
    markNeedsPaint();
  }

  set curlState(NovelCurlPaintState? value) {
    if (identical(_curlState, value)) return;
    _curlState = value;
    markNeedsPaint();
  }

  @override
  void performLayout() {
    size = constraints.biggest;
    final chapter = child;
    if (chapter == null || size.isEmpty) return;
    final contentW = _contentWidth;
    final contentH = _contentHeight;
    chapter.layout(BoxConstraints.tightFor(width: contentW),
        parentUsesSize: true);

    final spans = <NovelPageSlice>[];
    void collect(RenderObject node) {
      if (node is _RenderNovelPageAtomic &&
          node.measuredSize.height <= contentH) {
        final rect = MatrixUtils.transformRect(
            node.getTransformTo(chapter), Offset.zero & node.measuredSize);
        spans.add(NovelPageSlice(rect.top, rect.bottom));
        return;
      }
      if (node is RenderParagraph) {
        final boxes = node.getBoxesForSelection(
          TextSelection(
              baseOffset: 0, extentOffset: node.text.toPlainText().length),
          boxHeightStyle: ui.BoxHeightStyle.tight,
          boxWidthStyle: ui.BoxWidthStyle.max,
        );
        final transform = node.getTransformTo(chapter);
        for (final box in boxes) {
          final rect = MatrixUtils.transformRect(transform, box.toRect());
          if (rect.height > 0) {
            spans.add(NovelPageSlice(rect.top, rect.bottom));
          }
        }
      }
      node.visitChildren(collect);
    }

    collect(chapter);
    final next = NovelHtmlPageMetrics(
      Size(contentW, contentH),
      paginateNovelLayout(chapter.size.height, contentH, spans),
    );
    if (_metrics == next) return;
    _metrics = next;
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (attached && identical(_metrics, next)) _onMetrics(next);
    });
    markNeedsSemanticsUpdate();
  }

  Rect get _pageClip => Rect.fromLTWH(
      _horizontalPadding,
      _topPadding,
      _contentWidth,
      math.min(_contentHeight, visibleSlice.height));

  final LayerHandle<ClipRectLayer> _clipRectLayer =
      LayerHandle<ClipRectLayer>();

  void _paintLeafSlice(
    PaintingContext context,
    Offset origin,
    int? pageIndex,
    double leafLeftX,
    Color bgColor, {
    bool mirrorHorizontally = false,
    double paperVeilOpacity = 0.0,
  }) {
    final canvas = context.canvas;
    final leafW = _leafWidth;
    final leafRect = Rect.fromLTWH(leafLeftX, 0, leafW, size.height);

    canvas.save();
    canvas.clipRect(leafRect);
    canvas.drawRect(leafRect, Paint()..color = bgColor);

    final total = _metrics?.pages.length ?? 0;
    if (pageIndex != null && pageIndex >= 0 && pageIndex < total && child != null) {
      final slice = _sliceFor(pageIndex);
      if (mirrorHorizontally) {
        canvas.translate(leafLeftX * 2 + leafW, 0);
        canvas.scale(-1.0, 1.0);
      }

      final clipH = math.min(_contentHeight, slice.height);
      final textRect = Rect.fromLTWH(
        leafLeftX + _horizontalPadding,
        _topPadding,
        _contentWidth,
        clipH,
      );
      canvas.clipRect(textRect);

      canvas.translate(
        leafLeftX + _horizontalPadding - origin.dx,
        _topPadding - slice.start - origin.dy,
      );
      context.paintChild(child!, origin);
    }

    canvas.restore();

    // Paper veil for authentic ink bleed-through on back of single-page sheet (zero saveLayer overhead)
    if (paperVeilOpacity > 0.001) {
      canvas.drawRect(
        leafRect,
        Paint()..color = bgColor.withValues(alpha: paperVeilOpacity),
      );
    }
  }

  @override
  void paint(PaintingContext context, Offset offset) {
    if (child == null) {
      _clipRectLayer.layer = null;
      return;
    }

    final curl = _curlState;

    // ── Live 3D Bezier Curl Paint Pass ──
    if (curl != null && !curl.geometry.isFlat) {
      _clipRectLayer.layer = null;
      final geom = curl.geometry;
      final canvas = context.canvas;
      final leafW = _leafWidth;

      canvas.save();
      canvas.translate(offset.dx, offset.dy);

      if (_doublePage) {
        final turningRight = geom.flipEdge == FlipEdge.right;
        final turningLeftX = turningRight ? leafW : 0.0;
        final oppositeLeftX = turningRight ? 0.0 : leafW;

        // 1) Static opposite leaf
        _paintLeafSlice(
          context,
          offset,
          curl.staticOppositePage,
          oppositeLeftX,
          curl.paperColor,
        );

        // 2) Region C: Revealed page underneath turning leaf + curved drop shadow
        canvas.save();
        canvas.clipPath(geom.regionCPath);
        _paintLeafSlice(
          context,
          offset,
          curl.underPage,
          turningLeftX,
          curl.paperColor,
        );
        paintCurlUnderShadow(canvas, geom, isDark: curl.isDark);
        canvas.restore();

        // 3) Region A: Unfolded front of turning leaf
        canvas.save();
        canvas.clipPath(geom.regionAPath);
        _paintLeafSlice(
          context,
          offset,
          curl.frontPage,
          turningLeftX,
          curl.paperColor,
        );
        canvas.restore();

        // 4) Contact shadow cast by Region B onto Region A + opposite leaf
        paintCurlFrontShadow(canvas, geom, isDark: curl.isDark);

        // 5) Region B: Real upright reverse page rolling across the spine + 3D cylindrical lighting
        canvas.save();
        canvas.clipPath(geom.regionBPath);
        canvas.drawRect(Offset.zero & size, Paint()..color = curl.backPaperColor);
        canvas.save();
        canvas.transform(geom.reflectionMatrix.storage);
        _paintLeafSlice(
          context,
          offset,
          curl.backPage,
          turningLeftX,
          curl.backPaperColor,
          mirrorHorizontally: true,
        );
        canvas.restore();
        paintCurlBackShading(canvas, geom, isDark: curl.isDark);
        canvas.restore();

        // 6) Book spine gutter & outer page-edge stack
        paintBookSpineAndEdges(canvas, size, isDark: curl.isDark);
      } else {
        // ── Single-Page 3D Curl Paint Pass ──
        // 1) Region C: Revealed page underneath + curved drop shadow
        canvas.save();
        canvas.clipPath(geom.regionCPath);
        _paintLeafSlice(context, offset, curl.underPage, 0.0, curl.paperColor);
        paintCurlUnderShadow(canvas, geom, isDark: curl.isDark);
        canvas.restore();

        // 2) Region A: Unfolded front page
        canvas.save();
        canvas.clipPath(geom.regionAPath);
        _paintLeafSlice(context, offset, curl.frontPage, 0.0, curl.paperColor);
        canvas.restore();

        // 3) Contact shadow cast by Region B onto Region A
        paintCurlFrontShadow(canvas, geom, isDark: curl.isDark);

        // 4) Region B: Curled paper underside with translucent mirrored bleed-through + 3D lighting
        canvas.save();
        canvas.clipPath(geom.regionBPath);
        canvas.drawRect(Offset.zero & size, Paint()..color = curl.backPaperColor);
        canvas.save();
        canvas.transform(geom.reflectionMatrix.storage);
        _paintLeafSlice(
          context,
          offset,
          curl.frontPage,
          0.0,
          curl.backPaperColor,
          paperVeilOpacity: curl.isDark ? 0.84 : 0.78,
        );
        canvas.restore();
        paintCurlBackShading(canvas, geom, isDark: curl.isDark);
        canvas.restore();
      }

      canvas.restore();
      return;
    }

    // ── Resting Double-Page Open Book Paint Pass ──
    if (_doublePage) {
      _clipRectLayer.layer = null;
      final canvas = context.canvas;
      final base = _page - (_page % 2);
      canvas.save();
      canvas.translate(offset.dx, offset.dy);
      _paintLeafSlice(context, offset, base, 0.0, _paperColor);
      _paintLeafSlice(context, offset, base + 1, _leafWidth, _paperColor);
      paintBookSpineAndEdges(canvas, size, isDark: _isDark);
      canvas.restore();
      return;
    }

    // ── Resting Single-Page Paint Pass (same direct-canvas path as curl when child is not a RepaintBoundary) ──
    if (!needsCompositing) {
      _clipRectLayer.layer = null;
      final canvas = context.canvas;
      canvas.save();
      canvas.translate(offset.dx, offset.dy);
      _paintLeafSlice(context, offset, _page, 0.0, _paperColor);
      canvas.restore();
      return;
    }

    _clipRectLayer.layer = context.pushClipRect(
      needsCompositing,
      offset,
      _pageClip,
      (context, offset) {
        context.paintChild(
          child!,
          offset +
              Offset(_horizontalPadding, _topPadding - visibleSlice.start),
        );
      },
      oldLayer: _clipRectLayer.layer,
    );
  }

  @override
  void dispose() {
    _clipRectLayer.layer = null;
    super.dispose();
  }

  @override
  bool hitTestSelf(Offset position) => true;

  @override
  bool hitTestChildren(BoxHitTestResult result, {required Offset position}) {
    if (child == null || _doublePage || !_pageClip.contains(position)) {
      return false;
    }
    return result.addWithPaintOffset(
      offset: Offset(_horizontalPadding, _topPadding - visibleSlice.start),
      position: position,
      hitTest: (result, transformed) =>
          child!.hitTest(result, position: transformed),
    );
  }

  @override
  void applyPaintTransform(RenderBox child, Matrix4 transform) {
    transform.multiply(Matrix4.translationValues(
        _horizontalPadding, _topPadding - visibleSlice.start, 0));
  }

  @override
  Rect? describeApproximatePaintClip(RenderObject child) => _pageClip;

  @override
  Rect? describeSemanticsClip(RenderObject? child) => _pageClip;
}

/// Overlapping spans (styled runs, inline images, or columns) must stay
/// together. Adjacent lines remain separate so long paragraphs can span pages.
List<NovelPageSlice> paginateNovelLayout(
    double contentHeight, double pageHeight, List<NovelPageSlice> spans) {
  if (contentHeight <= 0 || pageHeight <= 0) {
    return const [NovelPageSlice(0, 0)];
  }
  final sorted = [...spans]..sort((a, b) => a.start.compareTo(b.start));
  final merged = <NovelPageSlice>[];
  for (final span in sorted) {
    if (merged.isNotEmpty && span.start < merged.last.end - 0.001) {
      final previous = merged.removeLast();
      merged.add(
          NovelPageSlice(previous.start, math.max(previous.end, span.end)));
    } else {
      merged.add(span);
    }
  }

  final pages = <NovelPageSlice>[];
  double start = merged.isEmpty ? 0 : math.min(0.0, merged.first.start);
  final extent =
      merged.isEmpty ? contentHeight : math.max(contentHeight, merged.last.end);
  var spanIndex = 0;
  while (start < extent) {
    var end = math.min(start + pageHeight, extent);
    while (spanIndex < merged.length && merged[spanIndex].end <= end) {
      spanIndex++;
    }
    if (spanIndex < merged.length) {
      final span = merged[spanIndex];
      if (span.start < end && span.start > start) end = span.start;
    }
    pages.add(NovelPageSlice(start, end));
    start = end;
  }
  return List.unmodifiable(pages);
}
