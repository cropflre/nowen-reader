import 'dart:math' as math;
import 'dart:ui' as ui;

import 'package:flutter/material.dart';

enum FlipEdge { right, left }

enum CornerVertical { top, bottom }

enum CurlLayoutMode { single, double }

/// Complete geometric and optical description of a single frame of a 3D
/// cylindrical/conical Bezier page curl.
class PageCurlGeometry {
  final double progress;
  final bool isFlat;
  final CurlLayoutMode layoutMode;
  final FlipEdge flipEdge;
  final CornerVertical cornerY;
  final double bookWidth;
  final double bookHeight;
  final double spineX;
  final double leafWidth;
  final Offset tip;
  final Offset corner;
  final bool exitsOppositeEdge;
  final Offset foldStart;
  final Offset foldEnd;
  final Offset ridgeStart;
  final Offset ridgeEnd;
  final Offset ridgeNormalToRevealed;
  final double curlRadius;

  /// Region A: Unfolded portion of the turning leaf
  final Path regionAPath;

  /// Region B: Curled back underside of the turning leaf
  final Path regionBPath;

  /// Region C: Revealed portion underneath the turning leaf
  final Path regionCPath;

  /// Exact rigid-body 2D reflection matrix across the fold axis
  final Matrix4 reflectionMatrix;

  final double underShadowWidth;
  final double underShadowAlpha;
  final double frontContactShadowWidth;
  final double frontContactShadowAlpha;
  final double backHighlightAlpha;
  final double backCoreShadowAlpha;

  const PageCurlGeometry({
    required this.progress,
    required this.isFlat,
    required this.layoutMode,
    required this.flipEdge,
    required this.cornerY,
    required this.bookWidth,
    required this.bookHeight,
    required this.spineX,
    required this.leafWidth,
    required this.tip,
    required this.corner,
    required this.exitsOppositeEdge,
    required this.foldStart,
    required this.foldEnd,
    required this.ridgeStart,
    required this.ridgeEnd,
    required this.ridgeNormalToRevealed,
    required this.curlRadius,
    required this.regionAPath,
    required this.regionBPath,
    required this.regionCPath,
    required this.reflectionMatrix,
    required this.underShadowWidth,
    required this.underShadowAlpha,
    required this.frontContactShadowWidth,
    required this.frontContactShadowAlpha,
    required this.backHighlightAlpha,
    required this.backCoreShadowAlpha,
  });
}

double curlEaseOutCubic(double t) {
  final k = 1.0 - t.clamp(0.0, 1.0);
  return 1.0 - k * k * k;
}

double curlEaseInOutCubic(double t) {
  final x = t.clamp(0.0, 1.0);
  return x < 0.5 ? 4.0 * x * x * x : 1.0 - math.pow(-2.0 * x + 2.0, 3) / 2.0;
}

Offset _mid(Offset a, Offset b) =>
    Offset((a.dx + b.dx) * 0.5, (a.dy + b.dy) * 0.5);

Offset _unitVec(Offset from, Offset to) {
  final dx = to.dx - from.dx;
  final dy = to.dy - from.dy;
  final len = math.sqrt(dx * dx + dy * dy);
  if (len < 1e-6) return const Offset(0, -1);
  return Offset(dx / len, dy / len);
}

Offset _reflectPoint(Offset p, Offset origin, Offset dir) {
  final c2 = dir.dx * dir.dx - dir.dy * dir.dy;
  final s2 = 2.0 * dir.dx * dir.dy;
  final dx = p.dx - origin.dx;
  final dy = p.dy - origin.dy;
  return Offset(
    origin.dx + c2 * dx + s2 * dy,
    origin.dy + s2 * dx - c2 * dy,
  );
}

Matrix4 _buildReflectionMatrix(Offset origin, Offset dir) {
  final c2 = dir.dx * dir.dx - dir.dy * dir.dy;
  final s2 = 2.0 * dir.dx * dir.dy;
  final tx = origin.dx - (c2 * origin.dx + s2 * origin.dy);
  final ty = origin.dy - (s2 * origin.dx - c2 * origin.dy);
  // Column-major 4x4 matrix
  return Matrix4(
    c2, s2, 0, 0,
    s2, -c2, 0, 0,
    0, 0, 1, 0,
    tx, ty, 0, 1,
  );
}

/// Constrain a canonical pointer inside the intersection of the two spine-hinge
/// disks so the inextensible paper sheet can never tear from the book spine.
Offset constrainCanonicalTip(Offset raw, double leafW, double height) {
  final r1 = math.max(1.0, leafW);
  final r2 = math.sqrt(leafW * leafW + height * height);

  double x = raw.dx.clamp(-leafW, leafW - 0.5).toDouble();
  double y = raw.dy.clamp(-height * 0.35, height - 0.5).toDouble();

  // Enforce gentle vertical envelope near x -> +-leafW so ex never snaps violently to 0
  final maxSafeLift = math.min(
    height * 0.48,
    math.sqrt(math.max(0.0, r1 * r1 - x * x)) * 0.78,
  );
  if (height - y > maxSafeLift && maxSafeLift >= 0.5) {
    y = height - maxSafeLift;
  }

  for (int iter = 0; iter < 4; iter++) {
    final dx1 = x;
    final dy1 = y - height;
    final d1 = math.sqrt(dx1 * dx1 + dy1 * dy1);
    if (d1 > r1) {
      final s = (r1 - 0.01) / d1;
      x = dx1 * s;
      y = height + dy1 * s;
    }

    final d2 = math.sqrt(x * x + y * y);
    if (d2 > r2) {
      final s = (r2 - 0.01) / d2;
      x *= s;
      y *= s;
    }

    if (y > height - 0.5) {
      y = height - 0.5;
    }
  }

  x = x.clamp(-leafW + 0.01, leafW - 0.5).toDouble();
  return Offset(x, y);
}

/// Compute full 3D Bezier page-curl geometry in book coordinates.
PageCurlGeometry computePageCurl({
  required double bookWidth,
  required double bookHeight,
  required Offset pointer,
  required FlipEdge flipEdge,
  required CornerVertical cornerY,
  required CurlLayoutMode layoutMode,
}) {
  final w = math.max(2.0, bookWidth);
  final h = math.max(2.0, bookHeight);

  final isDouble = layoutMode == CurlLayoutMode.double;
  final leafW = isDouble ? w * 0.5 : w;
  final spineX = isDouble ? w * 0.5 : (flipEdge == FlipEdge.right ? 0.0 : w);

  final mirrorX = flipEdge == FlipEdge.left;
  final mirrorY = cornerY == CornerVertical.top;

  Offset toCanonical(Offset p) => Offset(
        mirrorX ? spineX - p.dx : p.dx - spineX,
        mirrorY ? h - p.dy : p.dy,
      );

  Offset toBook(Offset p) => Offset(
        mirrorX ? spineX - p.dx : spineX + p.dx,
        mirrorY ? h - p.dy : p.dy,
      );

  final rawCanon = toCanonical(pointer);
  final fCanon = Offset(leafW, h);
  final fTopCanon = Offset(leafW, 0);

  final rawProgress = ((leafW - rawCanon.dx) / (2.0 * leafW)).clamp(0.0, 1.0);
  if (rawProgress < 0.0005 && (rawCanon - fCanon).distance < 1.2) {
    final p0 = toBook(Offset.zero);
    final p1 = toBook(Offset(leafW, 0));
    final p2 = toBook(Offset(leafW, h));
    final p3 = toBook(Offset(0, h));
    final flatA = Path()
      ..moveTo(p0.dx, p0.dy)
      ..lineTo(p1.dx, p1.dy)
      ..lineTo(p2.dx, p2.dy)
      ..lineTo(p3.dx, p3.dy)
      ..close();
    final cornerBook = toBook(fCanon);
    return PageCurlGeometry(
      progress: 0,
      isFlat: true,
      layoutMode: layoutMode,
      flipEdge: flipEdge,
      cornerY: cornerY,
      bookWidth: w,
      bookHeight: h,
      spineX: spineX,
      leafWidth: leafW,
      tip: cornerBook,
      corner: cornerBook,
      exitsOppositeEdge: false,
      foldStart: cornerBook,
      foldEnd: cornerBook,
      ridgeStart: cornerBook,
      ridgeEnd: cornerBook,
      ridgeNormalToRevealed: Offset(mirrorX ? -1 : 1, 0),
      curlRadius: 0,
      regionAPath: flatA,
      regionBPath: Path(),
      regionCPath: Path(),
      reflectionMatrix: Matrix4.identity(),
      underShadowWidth: 0,
      underShadowAlpha: 0,
      frontContactShadowWidth: 0,
      frontContactShadowAlpha: 0,
      backHighlightAlpha: 0,
      backCoreShadowAlpha: 0,
    );
  }

  final aCanon = constrainCanonicalTip(rawCanon, leafW, h);
  final progress = ((leafW - aCanon.dx) / (2.0 * leafW)).clamp(0.0, 1.0);

  final dx = leafW - aCanon.dx;
  final dy = h - aCanon.dy;

  final ex = ((leafW * leafW - aCanon.dx * aCanon.dx - dy * dy) / (2.0 * dx))
      .clamp(0.0, leafW - 0.25)
      .toDouble();
  final eCanon = Offset(ex, h);

  final hy = (h * h - aCanon.dy * aCanon.dy - dx * dx) / (2.0 * dy);
  final exitsOppositeEdge = hy < 0;

  final distEA = (aCanon - eCanon).distance;
  final mB = math.min(
    math.min((leafW - ex) * 0.34, ex * 0.88),
    math.min(leafW * 0.2, distEA * 0.78),
  );
  final cCanon = Offset(math.max(0.0, ex - mB), h);
  final dirEA = _unitVec(eCanon, aCanon);
  final bCanon = Offset(eCanon.dx + dirEA.dx * mB, eCanon.dy + dirEA.dy * mB);
  final ceMid = _mid(cCanon, eCanon);
  final ebMid = _mid(eCanon, bCanon);
  final dCanon = _mid(ceMid, ebMid);

  late Offset foldEndCanon;
  late Offset ridgeStartCanon;
  late Offset ridgeEndCanon;
  late double curlRadius;
  final regionAPath = Path();
  final regionBPath = Path();
  final regionCPath = Path();

  void moveToBook(Path path, Offset canonPt) {
    final p = toBook(canonPt);
    path.moveTo(p.dx, p.dy);
  }

  void lineToBook(Path path, Offset canonPt) {
    final p = toBook(canonPt);
    path.lineTo(p.dx, p.dy);
  }

  void quadToBook(Path path, Offset ctrlCanon, Offset toCanon) {
    final c = toBook(ctrlCanon);
    final t = toBook(toCanon);
    path.quadraticBezierTo(c.dx, c.dy, t.dx, t.dy);
  }

  if (!exitsOppositeEdge) {
    final clampedHy = hy.clamp(0.0, h - 0.25).toDouble();
    final hCanon = Offset(leafW, clampedHy);
    foldEndCanon = hCanon;

    final distHA = (aCanon - hCanon).distance;
    final mR = math.min(
      math.min((h - clampedHy) * 0.34, clampedHy * 0.88),
      math.min(h * 0.2, distHA * 0.78),
    );
    final jCanon = Offset(leafW, math.max(0.0, clampedHy - mR));
    final dirHA = _unitVec(hCanon, aCanon);
    final kCanon = Offset(hCanon.dx + dirHA.dx * mR, hCanon.dy + dirHA.dy * mR);
    final jhMid = _mid(jCanon, hCanon);
    final hkMid = _mid(hCanon, kCanon);
    final iCanon = _mid(jhMid, hkMid);

    ridgeStartCanon = dCanon;
    ridgeEndCanon = iCanon;
    curlRadius = math.max(mB, mR) * 0.65;

    // Region C
    moveToBook(regionCPath, cCanon);
    quadToBook(regionCPath, ceMid, dCanon);
    lineToBook(regionCPath, iCanon);
    quadToBook(regionCPath, jhMid, jCanon);
    lineToBook(regionCPath, fCanon);
    regionCPath.close();

    // Region A
    moveToBook(regionAPath, Offset.zero);
    lineToBook(regionAPath, Offset(leafW, 0));
    lineToBook(regionAPath, jCanon);
    quadToBook(regionAPath, jhMid, iCanon);
    lineToBook(regionAPath, dCanon);
    quadToBook(regionAPath, ceMid, cCanon);
    lineToBook(regionAPath, Offset(0, h));
    regionAPath.close();

    // Region B
    moveToBook(regionBPath, dCanon);
    quadToBook(regionBPath, ebMid, bCanon);
    lineToBook(regionBPath, aCanon);
    lineToBook(regionBPath, kCanon);
    quadToBook(regionBPath, hkMid, iCanon);
    regionBPath.close();
  } else {
    final tx = ((leafW * leafW +
                h * h -
                aCanon.dx * aCanon.dx -
                aCanon.dy * aCanon.dy) /
            (2.0 * dx))
        .clamp(0.0, leafW - 0.05)
        .toDouble();
    final tCanon = Offset(tx, 0);
    foldEndCanon = tCanon;

    final foldDirCanon = _unitVec(eCanon, tCanon);
    final aTopCanon = _reflectPoint(fTopCanon, eCanon, foldDirCanon);
    final distTA = (aTopCanon - tCanon).distance;

    final mT = math.min(
      math.min((leafW - tx) * 0.34, tx * 0.88),
      math.min(leafW * 0.2, distTA * 0.78),
    );
    final jTopCanon = Offset(math.max(0.0, tx - mT), 0);
    final dirTA = _unitVec(tCanon, aTopCanon);
    final kTopCanon =
        Offset(tCanon.dx + dirTA.dx * mT, tCanon.dy + dirTA.dy * mT);
    final jtMid = _mid(jTopCanon, tCanon);
    final tkMid = _mid(tCanon, kTopCanon);
    final iTopCanon = _mid(jtMid, tkMid);

    ridgeStartCanon = dCanon;
    ridgeEndCanon = iTopCanon;
    curlRadius = math.max(mB, mT) * 0.65;

    // Region C
    moveToBook(regionCPath, cCanon);
    quadToBook(regionCPath, ceMid, dCanon);
    lineToBook(regionCPath, iTopCanon);
    quadToBook(regionCPath, jtMid, jTopCanon);
    lineToBook(regionCPath, Offset(leafW, 0));
    lineToBook(regionCPath, fCanon);
    regionCPath.close();

    // Region A
    moveToBook(regionAPath, Offset.zero);
    lineToBook(regionAPath, jTopCanon);
    quadToBook(regionAPath, jtMid, iTopCanon);
    lineToBook(regionAPath, dCanon);
    quadToBook(regionAPath, ceMid, cCanon);
    lineToBook(regionAPath, Offset(0, h));
    regionAPath.close();

    // Region B
    moveToBook(regionBPath, dCanon);
    quadToBook(regionBPath, ebMid, bCanon);
    lineToBook(regionBPath, aCanon);
    lineToBook(regionBPath, aTopCanon);
    lineToBook(regionBPath, kTopCanon);
    quadToBook(regionBPath, tkMid, iTopCanon);
    regionBPath.close();
  }

  final foldStartBook = toBook(eCanon);
  final foldEndBook = toBook(foldEndCanon);
  final ridgeStartBook = toBook(ridgeStartCanon);
  final ridgeEndBook = toBook(ridgeEndCanon);
  final tipBook = toBook(aCanon);
  final cornerBook = toBook(fCanon);

  final foldAxisBookDir = _unitVec(foldStartBook, foldEndBook);
  final reflectionMatrix =
      _buildReflectionMatrix(foldStartBook, foldAxisBookDir);

  final ridgeDir = _unitVec(ridgeStartBook, ridgeEndBook);
  double nx = -ridgeDir.dy;
  double ny = ridgeDir.dx;
  final toCornerX = cornerBook.dx - ridgeStartBook.dx;
  final toCornerY = cornerBook.dy - ridgeStartBook.dy;
  if (nx * toCornerX + ny * toCornerY < 0) {
    nx = -nx;
    ny = -ny;
  }

  final liftEnvelope = math.sin(progress * math.pi);
  final edgeFade =
      (progress * 6.0).clamp(0.0, 1.0) * ((1.0 - progress) * 7.0).clamp(0.0, 1.0);

  final underShadowWidth = math.max(
    14.0,
    math.min(leafW * 0.30, curlRadius * 2.1 + leafW * 0.08 * liftEnvelope),
  );
  final underShadowAlpha = (0.32 + 0.14 * liftEnvelope) *
      (progress * 5.0).clamp(0.0, 1.0) *
      ((1.0 - progress) * 8.0).clamp(0.0, 1.0);

  final frontContactShadowWidth =
      math.max(10.0, math.min(leafW * 0.14, curlRadius * 1.15 + 12.0));
  final frontContactShadowAlpha = (0.14 + 0.10 * liftEnvelope) * edgeFade;

  final backHighlightAlpha = (0.26 + 0.12 * liftEnvelope) * edgeFade;
  final backCoreShadowAlpha = (0.22 + 0.12 * liftEnvelope) * edgeFade;

  return PageCurlGeometry(
    progress: progress,
    isFlat: false,
    layoutMode: layoutMode,
    flipEdge: flipEdge,
    cornerY: cornerY,
    bookWidth: w,
    bookHeight: h,
    spineX: spineX,
    leafWidth: leafW,
    tip: tipBook,
    corner: cornerBook,
    exitsOppositeEdge: exitsOppositeEdge,
    foldStart: foldStartBook,
    foldEnd: foldEndBook,
    ridgeStart: ridgeStartBook,
    ridgeEnd: ridgeEndBook,
    ridgeNormalToRevealed: Offset(nx, ny),
    curlRadius: curlRadius,
    regionAPath: regionAPath,
    regionBPath: regionBPath,
    regionCPath: regionCPath,
    reflectionMatrix: reflectionMatrix,
    underShadowWidth: underShadowWidth,
    underShadowAlpha: underShadowAlpha,
    frontContactShadowWidth: frontContactShadowWidth,
    frontContactShadowAlpha: frontContactShadowAlpha,
    backHighlightAlpha: backHighlightAlpha,
    backCoreShadowAlpha: backCoreShadowAlpha,
  );
}

/// Organic thumb-turn parabolic trajectory for tap / keyboard / auto-page flips.
Offset computeAutoFlipPointer({
  required double t,
  required double bookWidth,
  required double bookHeight,
  required FlipEdge flipEdge,
  required CornerVertical cornerY,
  required CurlLayoutMode layoutMode,
}) {
  final eased = curlEaseInOutCubic(t.clamp(0.0, 1.0));
  final isDouble = layoutMode == CurlLayoutMode.double;
  final leafW = isDouble ? bookWidth * 0.5 : bookWidth;
  final spineX = isDouble
      ? bookWidth * 0.5
      : (flipEdge == FlipEdge.right ? 0.0 : bookWidth);

  final canonX = ui.lerpDouble(leafW, -leafW, eased)!;
  // Gentle, physically bounded thumb lift peaking at ~11% height in mid-turn
  final maxLift =
      math.sqrt(math.max(0.0, leafW * leafW - canonX * canonX)) * 0.52;
  final lift =
      math.min(maxLift, math.sin(eased * math.pi) * bookHeight * 0.11);
  final canonY = bookHeight - 2.0 - lift;

  final mirrorX = flipEdge == FlipEdge.left;
  final mirrorY = cornerY == CornerVertical.top;
  return Offset(
    mirrorX ? spineX - canonX : spineX + canonX,
    mirrorY ? bookHeight - canonY : canonY,
  );
}

CornerVertical selectVerticalCorner(double startY, double bookHeight) {
  if (bookHeight <= 0) return CornerVertical.bottom;
  return startY < bookHeight * 0.34 ? CornerVertical.top : CornerVertical.bottom;
}

/// Smooth progressive drag mapping for single-page mode:
/// - Starts 1:1 glued to the user's fingertip (`u -> u`)
/// - Smoothly accelerates toward `-leafW` near the opposite edge (`u + 0.9 * u^2`)
/// so the page follows the finger naturally without running away at the start.
double computeProgressiveSingleDragX({
  required double dragDeltaPx,
  required double bookWidth,
  required FlipEdge flipEdge,
}) {
  final u = (dragDeltaPx / math.max(1.0, bookWidth * 0.92)).clamp(0.0, 1.0);
  final sweep = (u + 0.92 * u * u).clamp(0.0, 1.92);
  final canonX = bookWidth * (1.0 - sweep);
  return flipEdge == FlipEdge.right ? canonX : bookWidth - canonX;
}

/// Shape drag pointer Y so horizontal middle-edge drags smoothly produce a
/// natural cylindrical roll with ZERO snap at frame 1, while corner drags track
/// the fingertip organically.
Offset shapeDragPointer(
  Offset raw,
  double startY,
  double bookHeight,
  CornerVertical cornerY, {
  double? bookWidth,
  FlipEdge? flipEdge,
  CurlLayoutMode layoutMode = CurlLayoutMode.single,
}) {
  final h = math.max(2.0, bookHeight);
  final relStartY = startY / h;

  // Compute safe vertical lift envelope from current X so fold crease never snaps
  double maxLift = h * 0.40;
  if (bookWidth != null && flipEdge != null && bookWidth > 2.0) {
    final isDouble = layoutMode == CurlLayoutMode.double;
    final leafW = isDouble ? bookWidth * 0.5 : bookWidth;
    final spineX = isDouble
        ? bookWidth * 0.5
        : (flipEdge == FlipEdge.right ? 0.0 : bookWidth);
    final canonX =
        (flipEdge == FlipEdge.left ? spineX - raw.dx : raw.dx - spineX)
            .clamp(-leafW, leafW);
    maxLift = math.min(
      h * 0.42,
      math.sqrt(math.max(0.0, leafW * leafW - canonX * canonX)) * 0.62,
    );
  }

  final isMiddleGrab = relStartY >= 0.28 && relStartY <= 0.72;
  late double lift;
  if (isMiddleGrab) {
    // Middle-edge horizontal drag: gentle cylindrical curl that tilts only as finger moves vertically
    final verticalDelta =
        cornerY == CornerVertical.bottom ? (startY - raw.dy) : (raw.dy - startY);
    lift = (maxLift * 0.14 + verticalDelta * 0.42).clamp(1.5, math.max(1.5, maxLift));
  } else {
    // Top or bottom corner grab: lift follows finger naturally within physical spine limit
    final rawLift =
        cornerY == CornerVertical.bottom ? (h - raw.dy) : raw.dy;
    lift = rawLift.clamp(1.5, math.max(1.5, maxLift));
  }

  final y = cornerY == CornerVertical.bottom ? h - lift : lift;
  return Offset(raw.dx, y.clamp(1.5, math.max(1.5, h - 1.5)));
}

bool shouldCommitFlip({
  required double progress,
  required double velocityX,
  required FlipEdge flipEdge,
}) {
  final directedVel = flipEdge == FlipEdge.right ? -velocityX : velocityX;
  if (progress >= 0.28) return true;
  if (directedVel >= 380.0 && progress >= 0.03) return true;
  if (directedVel <= -420.0 && progress < 0.65) return false;
  return false;
}

int computeSettleDurationMs({
  required double remainingDistancePx,
  required double leafWidth,
  required double velocityPxPerSec,
}) {
  final ratio =
      (remainingDistancePx / math.max(1.0, leafWidth * 2.0)).clamp(0.0, 1.0);
  final speedBoost = (velocityPxPerSec.abs() / 2400.0).clamp(0.0, 0.55);
  final baseMs = 200.0 + ratio * 220.0;
  return (baseMs * (1.0 - speedBoost)).clamp(160.0, 420.0).round();
}

/// Paint book spine gutter + outer page-edge stack (double-page open-book realism).
void paintBookSpineAndEdges(
  Canvas canvas,
  Size size, {
  required bool isDark,
  bool drawSpineGutter = true,
  bool drawEdgeStack = true,
}) {
  final w = size.width;
  final h = size.height;

  if (drawSpineGutter) {
    final midX = w * 0.5;
    final gutterW = (w * 0.045).clamp(16.0, 44.0);
    final peak = isDark ? 0.40 : 0.22;
    final midTone = isDark ? 0.16 : 0.09;
    final gutterRect = Rect.fromLTWH(midX - gutterW, 0, gutterW * 2, h);
    final gutterPaint = Paint()
      ..shader = ui.Gradient.linear(
        Offset(midX - gutterW, 0),
        Offset(midX + gutterW, 0),
        [
          Colors.transparent,
          Colors.black.withValues(alpha: midTone),
          Colors.black.withValues(alpha: peak),
          Colors.black.withValues(alpha: (peak * 1.15).clamp(0.0, 0.62)),
          Colors.black.withValues(alpha: peak),
          Colors.black.withValues(alpha: midTone),
          Colors.transparent,
        ],
        const [0.0, 0.32, 0.48, 0.50, 0.52, 0.68, 1.0],
      );
    canvas.drawRect(gutterRect, gutterPaint);

    final hlAlpha = isDark ? 0.04 : 0.13;
    final hlRect = Rect.fromLTWH(midX - gutterW * 1.5, 0, gutterW * 3, h);
    final hlPaint = Paint()
      ..shader = ui.Gradient.linear(
        Offset(midX - gutterW * 1.5, 0),
        Offset(midX + gutterW * 1.5, 0),
        [
          Colors.transparent,
          Colors.white.withValues(alpha: hlAlpha),
          Colors.transparent,
          Colors.transparent,
          Colors.white.withValues(alpha: hlAlpha),
          Colors.transparent,
        ],
        const [0.0, 0.25, 0.42, 0.58, 0.75, 1.0],
      );
    canvas.drawRect(hlRect, hlPaint);
  }

  if (drawEdgeStack) {
    final stackW = (w * 0.008).clamp(4.0, 9.0);
    final leftPaint = Paint()
      ..shader = ui.Gradient.linear(
        Offset.zero,
        Offset(stackW, 0),
        [
          Colors.black.withValues(alpha: isDark ? 0.42 : 0.15),
          Colors.white.withValues(alpha: isDark ? 0.05 : 0.38),
          Colors.black.withValues(alpha: isDark ? 0.22 : 0.07),
          Colors.transparent,
        ],
        const [0.0, 0.4, 0.7, 1.0],
      );
    canvas.drawRect(Rect.fromLTWH(0, 0, stackW, h), leftPaint);

    final rightPaint = Paint()
      ..shader = ui.Gradient.linear(
        Offset(w, 0),
        Offset(w - stackW, 0),
        [
          Colors.black.withValues(alpha: isDark ? 0.42 : 0.15),
          Colors.white.withValues(alpha: isDark ? 0.05 : 0.38),
          Colors.black.withValues(alpha: isDark ? 0.22 : 0.07),
          Colors.transparent,
        ],
        const [0.0, 0.4, 0.7, 1.0],
      );
    canvas.drawRect(Rect.fromLTWH(w - stackW, 0, stackW, h), rightPaint);
  }
}

/// Paint Region C (revealed page) deep curved drop shadow cast by the curled cylinder.
void paintCurlUnderShadow(
  Canvas canvas,
  PageCurlGeometry geom, {
  required bool isDark,
}) {
  if (geom.isFlat || geom.underShadowAlpha <= 0.004) return;
  final ridgeMid = _mid(geom.ridgeStart, geom.ridgeEnd);
  final n = geom.ridgeNormalToRevealed;
  final sw = geom.underShadowWidth;
  final a = (geom.underShadowAlpha * (isDark ? 1.2 : 1.0)).clamp(0.0, 0.68);

  canvas.save();
  canvas.clipPath(geom.regionCPath);
  final paint = Paint()
    ..shader = ui.Gradient.linear(
      Offset(ridgeMid.dx - n.dx * 2, ridgeMid.dy - n.dy * 2),
      Offset(ridgeMid.dx + n.dx * sw, ridgeMid.dy + n.dy * sw),
      [
        Colors.black.withValues(alpha: a),
        Colors.black.withValues(alpha: (a * 0.58).clamp(0.0, 0.50)),
        Colors.black.withValues(alpha: (a * 0.18).clamp(0.0, 0.25)),
        Colors.transparent,
      ],
      const [0.0, 0.22, 0.58, 1.0],
    );
  canvas.drawRect(
    Rect.fromLTWH(0, 0, geom.bookWidth, geom.bookHeight),
    paint,
  );
  canvas.restore();
}

/// Paint flicker-free GPU gradient contact shadow cast by the curled back leaf
/// onto Region A (and opposite leaf), plus subtle concave lip highlight.
void paintCurlFrontShadow(
  Canvas canvas,
  PageCurlGeometry geom, {
  required bool isDark,
}) {
  if (geom.isFlat || geom.frontContactShadowAlpha <= 0.004) return;
  final ridgeMid = _mid(geom.ridgeStart, geom.ridgeEnd);
  final n = geom.ridgeNormalToRevealed;

  // Measure overhang extent of Region B from ridge toward tip (-n direction)
  final tipDist = math.max(
    18.0,
    -((geom.tip.dx - ridgeMid.dx) * n.dx + (geom.tip.dy - ridgeMid.dy) * n.dy),
  );
  final shadowSpan = tipDist + geom.frontContactShadowWidth;

  canvas.save();
  final clipPath = Path()..addPath(geom.regionAPath, Offset.zero);
  if (geom.layoutMode == CurlLayoutMode.double) {
    if (geom.flipEdge == FlipEdge.right) {
      clipPath.addRect(Rect.fromLTWH(0, 0, geom.spineX, geom.bookHeight));
    } else {
      clipPath.addRect(Rect.fromLTWH(
        geom.spineX,
        0,
        geom.bookWidth - geom.spineX,
        geom.bookHeight,
      ));
    }
  }
  canvas.clipPath(clipPath);

  final a =
      (geom.frontContactShadowAlpha * (isDark ? 1.25 : 1.0)).clamp(0.0, 0.42);
  final tipStop = (tipDist / shadowSpan).clamp(0.15, 0.90);
  final castPaint = Paint()
    ..shader = ui.Gradient.linear(
      ridgeMid,
      Offset(ridgeMid.dx - n.dx * shadowSpan, ridgeMid.dy - n.dy * shadowSpan),
      [
        Colors.black.withValues(alpha: (a * 0.55).clamp(0.0, 0.30)),
        Colors.black.withValues(alpha: a),
        Colors.black.withValues(alpha: (a * 0.42).clamp(0.0, 0.24)),
        Colors.transparent,
      ],
      [0.0, tipStop * 0.92, tipStop, 1.0],
    );
  canvas.drawRect(
    Rect.fromLTWH(0, 0, geom.bookWidth, geom.bookHeight),
    castPaint,
  );
  canvas.restore();

  // Concave front-leaf curl lip shading near ridge
  canvas.save();
  canvas.clipPath(geom.regionAPath);
  final lipW = math.max(10.0, geom.curlRadius * 1.2);
  final lipPaint = Paint()
    ..shader = ui.Gradient.linear(
      ridgeMid,
      Offset(ridgeMid.dx - n.dx * lipW, ridgeMid.dy - n.dy * lipW),
      [
        Colors.black.withValues(alpha: 0.12),
        Colors.white.withValues(alpha: isDark ? 0.035 : 0.11),
        Colors.transparent,
      ],
      const [0.0, 0.35, 1.0],
    );
  canvas.drawRect(
    Rect.fromLTWH(0, 0, geom.bookWidth, geom.bookHeight),
    lipPaint,
  );
  canvas.restore();
}

/// Paint 3D cylindrical specular sheen, core shadow, and crisp paper edge rim on Region B.
void paintCurlBackShading(
  Canvas canvas,
  PageCurlGeometry geom, {
  required bool isDark,
}) {
  if (geom.isFlat) return;
  final ridgeMid = _mid(geom.ridgeStart, geom.ridgeEnd);
  final n = geom.ridgeNormalToRevealed;

  final tipDist = math.max(
    18.0,
    -((geom.tip.dx - ridgeMid.dx) * n.dx + (geom.tip.dy - ridgeMid.dy) * n.dy),
  );
  final gradSpan = math.max(tipDist, geom.curlRadius * 2.2);

  final hl = (geom.backHighlightAlpha * (isDark ? 0.45 : 1.0)).clamp(0.0, 0.40);
  final core =
      (geom.backCoreShadowAlpha * (isDark ? 1.15 : 1.0)).clamp(0.0, 0.42);

  canvas.save();
  canvas.clipPath(geom.regionBPath);
  final cylPaint = Paint()
    ..shader = ui.Gradient.linear(
      ridgeMid,
      Offset(ridgeMid.dx - n.dx * gradSpan, ridgeMid.dy - n.dy * gradSpan),
      [
        Colors.black.withValues(alpha: (core * 0.85).clamp(0.0, 0.42)),
        Colors.white.withValues(alpha: hl),
        Colors.white.withValues(alpha: (hl * 0.50).clamp(0.0, 0.24)),
        Colors.black.withValues(alpha: (core * 0.26).clamp(0.0, 0.20)),
        Colors.black.withValues(alpha: (core * 0.07).clamp(0.0, 0.09)),
        Colors.black.withValues(alpha: (core * 0.15).clamp(0.0, 0.15)),
      ],
      const [0.0, 0.06, 0.18, 0.38, 0.75, 1.0],
    );
  canvas.drawRect(
    Rect.fromLTWH(0, 0, geom.bookWidth, geom.bookHeight),
    cylPaint,
  );

  // Subtle paper rim outline
  final rimPaint = Paint()
    ..style = PaintingStyle.stroke
    ..strokeWidth = 1.0
    ..color = isDark
        ? Colors.white.withValues(alpha: 0.08)
        : Colors.black.withValues(alpha: 0.09);
  canvas.drawPath(geom.regionBPath, rimPaint);
  canvas.restore();
}
