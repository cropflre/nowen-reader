/**
 * pageCurlEngine.ts — Physically-accurate 3D cylindrical/conical Bezier page-curl
 * geometry, spine-hinge constraint solver, reflection transform, and gesture physics.
 *
 * Supports:
 * - Single-page mode (bound on left spine for LTR, right spine for RTL)
 * - Double-page open-book spread mode (bound on center spine x = width / 2)
 * - Any corner (top/bottom) and smooth horizontal middle-edge drag
 * - Exact De Casteljau split of quadratic Bezier curl lips (zero seam / zero overlap)
 * - Rigid-body reflection matrix across the fold axis for back-of-leaf rendering
 * - Physically calibrated optical shadow & cylindrical highlight parameters
 */

export interface Vec2 {
  x: number;
  y: number;
}

export type FlipEdge = "right" | "left";
export type CornerVertical = "top" | "bottom";
export type CurlLayoutMode = "single" | "double";

export interface PageCurlInput {
  /** Total book canvas/container width */
  bookWidth: number;
  /** Total book canvas/container height */
  bookHeight: number;
  /** Pointer / virtual-finger position in book coordinates */
  pointer: Vec2;
  /** Which leaf/edge is being lifted ("right" = right edge moving left, "left" = left edge moving right) */
  flipEdge: FlipEdge;
  /** Vertical anchor corner ("bottom" or "top") */
  cornerY: CornerVertical;
  /** Single page vs double-page open book spread */
  layoutMode: CurlLayoutMode;
}

/** 2D affine matrix matching CanvasRenderingContext2D.transform(a, b, c, d, e, f) and CSS matrix(a, b, c, d, e, f) */
export interface AffineMatrix2D {
  a: number;
  b: number;
  c: number;
  d: number;
  e: number;
  f: number;
}

/** A quadratic Bezier segment from current point to `to` with control point `ctrl` */
export interface QuadSeg {
  ctrl: Vec2;
  to: Vec2;
}

export interface PageCurlGeometry {
  /** Normalized flip progress 0..1 */
  progress: number;
  /** True when the curl is negligible (< 0.5px movement) */
  isFlat: boolean;
  layoutMode: CurlLayoutMode;
  flipEdge: FlipEdge;
  cornerY: CornerVertical;
  /** Book dimensions */
  bookWidth: number;
  bookHeight: number;
  /** X coordinate of the binding spine (0 or W in single mode, W/2 in double mode) */
  spineX: number;
  /** Width of the turning leaf (W in single mode, W/2 in double mode) */
  leafWidth: number;
  /** Constrained finger tip position (reflected corner f) in book coordinates */
  tip: Vec2;
  /** Original corner position f in book coordinates */
  corner: Vec2;
  /** Whether the fold exits the opposite horizontal edge (Case 2) vs the vertical outer edge (Case 1) */
  exitsOppositeEdge: boolean;

  /** Fold axis endpoints (bottom/active edge e -> other exit h or t) in book coordinates */
  foldStart: Vec2;
  foldEnd: Vec2;
  /** Cylinder ridge (visual crest) endpoints d -> i in book coordinates */
  ridgeStart: Vec2;
  ridgeEnd: Vec2;
  /** Unit normal pointing from ridge toward the revealed page (away from spine) */
  ridgeNormalToRevealed: Vec2;
  /** Effective curl cylinder radius in pixels */
  curlRadius: number;

  /**
   * Region A: Unfolded portion of the turning leaf (book coordinates).
   * Always closed polygon + Bezier segments cleanly meeting Region C along ridge.
   */
  regionAPath: PathCommand[];
  /**
   * Region B: Curled back underside of the turning leaf (book coordinates).
   * Overlays onto Region A (and opposite page in double-page mode).
   */
  regionBPath: PathCommand[];
  /**
   * Region C: Revealed portion underneath the turning leaf (book coordinates).
   */
  regionCPath: PathCommand[];

  /** Reflection matrix mapping points on the turning leaf across the fold axis onto Region B */
  reflectionMatrix: AffineMatrix2D;

  /** Precomputed SVG path strings (for CSS clip-path: path(...) in DOM / Novel mode) */
  regionASvgPath: string;
  regionBSvgPath: string;
  regionCSvgPath: string;

  /** Dynamic optical lighting & shadow intensities (0..1) */
  underShadowWidth: number;
  underShadowAlpha: number;
  frontContactShadowWidth: number;
  frontContactShadowAlpha: number;
  backHighlightAlpha: number;
  backCoreShadowAlpha: number;
}

export type PathCommand =
  | { type: "M"; x: number; y: number }
  | { type: "L"; x: number; y: number }
  | { type: "Q"; cx: number; cy: number; x: number; y: number }
  | { type: "Z" };

export function clamp(value: number, min: number, max: number): number {
  return Math.min(max, Math.max(min, value));
}

export function lerp(a: number, b: number, t: number): number {
  return a + (b - a) * t;
}

export function easeOutCubic(t: number): number {
  const k = 1 - clamp(t, 0, 1);
  return 1 - k * k * k;
}

export function easeInOutCubic(t: number): number {
  const x = clamp(t, 0, 1);
  return x < 0.5 ? 4 * x * x * x : 1 - Math.pow(-2 * x + 2, 3) / 2;
}

export function easeOutQuint(t: number): number {
  const k = 1 - clamp(t, 0, 1);
  return 1 - k * k * k * k * k;
}

function dist(a: Vec2, b: Vec2): number {
  return Math.hypot(a.x - b.x, a.y - b.y);
}

function mid(a: Vec2, b: Vec2): Vec2 {
  return { x: (a.x + b.x) * 0.5, y: (a.y + b.y) * 0.5 };
}

function unitVec(from: Vec2, to: Vec2): Vec2 {
  const dx = to.x - from.x;
  const dy = to.y - from.y;
  const len = Math.hypot(dx, dy);
  if (len < 1e-6) return { x: 0, y: -1 };
  return { x: dx / len, y: dy / len };
}

/** Reflect a point p across the infinite line passing through `origin` with unit direction `dir` */
function reflectPoint(p: Vec2, origin: Vec2, dir: Vec2): Vec2 {
  const c2 = dir.x * dir.x - dir.y * dir.y;
  const s2 = 2 * dir.x * dir.y;
  const dx = p.x - origin.x;
  const dy = p.y - origin.y;
  return {
    x: origin.x + c2 * dx + s2 * dy,
    y: origin.y + s2 * dx - c2 * dy,
  };
}

/** Build the 2D reflection matrix across the line passing through `origin` with unit direction `dir` */
function buildReflectionMatrix(origin: Vec2, dir: Vec2): AffineMatrix2D {
  const c2 = dir.x * dir.x - dir.y * dir.y;
  const s2 = 2 * dir.x * dir.y;
  const tx = origin.x - (c2 * origin.x + s2 * origin.y);
  const ty = origin.y - (s2 * origin.x - c2 * origin.y);
  return { a: c2, b: s2, c: s2, d: -c2, e: tx, f: ty };
}

/** Convert PathCommand array to a compact SVG path string */
export function commandsToSvgPath(commands: PathCommand[]): string {
  const parts: string[] = [];
  for (const cmd of commands) {
    if (cmd.type === "M") {
      parts.push(`M ${cmd.x.toFixed(2)} ${cmd.y.toFixed(2)}`);
    } else if (cmd.type === "L") {
      parts.push(`L ${cmd.x.toFixed(2)} ${cmd.y.toFixed(2)}`);
    } else if (cmd.type === "Q") {
      parts.push(
        `Q ${cmd.cx.toFixed(2)} ${cmd.cy.toFixed(2)} ${cmd.x.toFixed(2)} ${cmd.y.toFixed(2)}`,
      );
    } else {
      parts.push("Z");
    }
  }
  return parts.join(" ");
}

/** Replay PathCommand array onto a Canvas2D context or Path2D */
export function tracePathCommands(
  target: CanvasRenderingContext2D | Path2D,
  commands: PathCommand[],
): void {
  if ("beginPath" in target) {
    target.beginPath();
  }
  for (const cmd of commands) {
    if (cmd.type === "M") {
      target.moveTo(cmd.x, cmd.y);
    } else if (cmd.type === "L") {
      target.lineTo(cmd.x, cmd.y);
    } else if (cmd.type === "Q") {
      target.quadraticCurveTo(cmd.cx, cmd.cy, cmd.x, cmd.y);
    } else {
      target.closePath();
    }
  }
}

/**
 * Constrain a canonical pointer `p` inside the intersection of the two spine-hinge
 * circles so the inextensible paper sheet can never detach or tear from the spine.
 *
 * Canonical leaf: `[0, L] × [0, H]`, spine at `x = 0`, active corner `f = (L, H)`.
 * Constraint 1: `dist(p, (0, H)) <= L`
 * Constraint 2: `dist(p, (0, 0)) <= sqrt(L² + H²)`
 */
export function constrainCanonicalTip(raw: Vec2, L: number, H: number): Vec2 {
  const r1 = Math.max(1, L);
  const r2 = Math.hypot(L, H);

  // Keep y slightly above bottom edge (never below H) so bottom corner lifts upward cleanly
  let x = clamp(raw.x, -L, L - 0.5);
  let y = clamp(raw.y, -H * 0.35, H - 0.5);

  // Enforce gentle vertical envelope near x -> +-L so ex never snaps violently to 0
  const maxSafeLift = Math.min(
    H * 0.48,
    Math.sqrt(Math.max(0, r1 * r1 - x * x)) * 0.78,
  );
  if (H - y > maxSafeLift && maxSafeLift >= 0.5) {
    y = H - maxSafeLift;
  }

  // Iterative projection onto the convex intersection of the two closed disks (converges in <= 3 iterations)
  for (let iter = 0; iter < 4; iter++) {
    // Disk 1: center (0, H), radius L
    const dx1 = x;
    const dy1 = y - H;
    const d1 = Math.hypot(dx1, dy1);
    if (d1 > r1) {
      const scale = (r1 - 0.01) / d1;
      x = dx1 * scale;
      y = H + dy1 * scale;
    }

    // Disk 2: center (0, 0), radius sqrt(L² + H²)
    const d2 = Math.hypot(x, y);
    if (d2 > r2) {
      const scale = (r2 - 0.01) / d2;
      x *= scale;
      y *= scale;
    }

    // Re-clamp y <= H - 0.5 after projection
    if (y > H - 0.5) {
      y = H - 0.5;
    }
  }

  // Final safety clamp on x
  x = clamp(x, -L + 0.01, L - 0.5);
  return { x, y };
}

/**
 * Compute full 3D Bezier page-curl geometry in book coordinates.
 */
export function computePageCurl(input: PageCurlInput): PageCurlGeometry {
  const W = Math.max(2, input.bookWidth);
  const H = Math.max(2, input.bookHeight);
  const { flipEdge, cornerY, layoutMode } = input;

  const isDouble = layoutMode === "double";
  const L = isDouble ? W * 0.5 : W;
  const spineX = isDouble ? W * 0.5 : flipEdge === "right" ? 0 : W;

  const mirrorX = flipEdge === "left";
  const mirrorY = cornerY === "top";

  // Coordinate converters between book space and canonical leaf space ([0, L] × [0, H], spine at x=0, corner at (L, H))
  const toCanonical = (p: Vec2): Vec2 => ({
    x: mirrorX ? spineX - p.x : p.x - spineX,
    y: mirrorY ? H - p.y : p.y,
  });

  const toBook = (p: Vec2): Vec2 => ({
    x: mirrorX ? spineX - p.x : spineX + p.x,
    y: mirrorY ? H - p.y : p.y,
  });

  const mapCommands = (cmds: PathCommand[]): PathCommand[] =>
    cmds.map((cmd) => {
      if (cmd.type === "M" || cmd.type === "L") {
        const pt = toBook({ x: cmd.x, y: cmd.y });
        return { type: cmd.type, x: pt.x, y: pt.y };
      }
      if (cmd.type === "Q") {
        const cPt = toBook({ x: cmd.cx, y: cmd.cy });
        const pt = toBook({ x: cmd.x, y: cmd.y });
        return { type: "Q", cx: cPt.x, cy: cPt.y, x: pt.x, y: pt.y };
      }
      return cmd;
    });

  const rawCanon = toCanonical(input.pointer);
  const fCanon: Vec2 = { x: L, y: H };
  const fTopCanon: Vec2 = { x: L, y: 0 };

  // Progress 0..1 as tip x travels from +L (resting) across spine 0 to -L (fully turned)
  const rawProgress = clamp((L - rawCanon.x) / (2 * L), 0, 1);

  // If barely moved (< 1.2px from resting corner), return flat resting geometry
  if (rawProgress < 0.0005 && dist(rawCanon, fCanon) < 1.2) {
    const flatA: PathCommand[] = mapCommands([
      { type: "M", x: 0, y: 0 },
      { type: "L", x: L, y: 0 },
      { type: "L", x: L, y: H },
      { type: "L", x: 0, y: H },
      { type: "Z" },
    ]);
    const empty: PathCommand[] = [];
    const cornerBook = toBook(fCanon);
    return {
      progress: 0,
      isFlat: true,
      layoutMode,
      flipEdge,
      cornerY,
      bookWidth: W,
      bookHeight: H,
      spineX,
      leafWidth: L,
      tip: cornerBook,
      corner: cornerBook,
      exitsOppositeEdge: false,
      foldStart: cornerBook,
      foldEnd: cornerBook,
      ridgeStart: cornerBook,
      ridgeEnd: cornerBook,
      ridgeNormalToRevealed: { x: mirrorX ? -1 : 1, y: 0 },
      curlRadius: 0,
      regionAPath: flatA,
      regionBPath: empty,
      regionCPath: empty,
      reflectionMatrix: { a: 1, b: 0, c: 0, d: 1, e: 0, f: 0 },
      regionASvgPath: commandsToSvgPath(flatA),
      regionBSvgPath: "",
      regionCSvgPath: "",
      underShadowWidth: 0,
      underShadowAlpha: 0,
      frontContactShadowWidth: 0,
      frontContactShadowAlpha: 0,
      backHighlightAlpha: 0,
      backCoreShadowAlpha: 0,
    };
  }

  const aCanon = constrainCanonicalTip(rawCanon, L, H);
  const progress = clamp((L - aCanon.x) / (2 * L), 0, 1);

  const dx = L - aCanon.x; // Always >= 0.5
  const dy = H - aCanon.y; // Always >= 0.5

  // Perpendicular bisector of segment a-f hits bottom edge y = H at ex:
  const ex = clamp(
    (L * L - aCanon.x * aCanon.x - dy * dy) / (2 * dx),
    0,
    L - 0.25,
  );
  const eCanon: Vec2 = { x: ex, y: H };

  // Perpendicular bisector hits right edge x = L at hy:
  const hy = (H * H - aCanon.y * aCanon.y - dx * dx) / (2 * dy);
  const exitsOppositeEdge = hy < 0;

  let regionACanon: PathCommand[];
  let regionBCanon: PathCommand[];
  let regionCCanon: PathCommand[];
  let foldEndCanon: Vec2;
  let ridgeStartCanon: Vec2;
  let ridgeEndCanon: Vec2;
  let curlRadius: number;

  // Bottom curl lip width (shrinks gracefully to 0 near spine x=0 and near start x=L)
  const distEA = dist(eCanon, aCanon);
  const mB = Math.min(
    (L - ex) * 0.34,
    ex * 0.88,
    L * 0.2,
    distEA * 0.78,
  );
  const cCanon: Vec2 = { x: Math.max(0, ex - mB), y: H };
  const dirEA = unitVec(eCanon, aCanon);
  const bCanon: Vec2 = {
    x: eCanon.x + dirEA.x * mB,
    y: eCanon.y + dirEA.y * mB,
  };
  const ceMid = mid(cCanon, eCanon);
  const ebMid = mid(eCanon, bCanon);
  const dCanon = mid(ceMid, ebMid);

  if (!exitsOppositeEdge) {
    // ── Case 1: Fold exits through the outer vertical edge x = L at h = (L, hy) ──
    const clampedHy = clamp(hy, 0, H - 0.25);
    const hCanon: Vec2 = { x: L, y: clampedHy };
    foldEndCanon = hCanon;

    const distHA = dist(hCanon, aCanon);
    const mR = Math.min(
      (H - clampedHy) * 0.34,
      clampedHy * 0.88,
      H * 0.2,
      distHA * 0.78,
    );
    const jCanon: Vec2 = { x: L, y: Math.max(0, clampedHy - mR) };
    const dirHA = unitVec(hCanon, aCanon);
    const kCanon: Vec2 = {
      x: hCanon.x + dirHA.x * mR,
      y: hCanon.y + dirHA.y * mR,
    };
    const jhMid = mid(jCanon, hCanon);
    const hkMid = mid(hCanon, kCanon);
    const iCanon = mid(jhMid, hkMid);

    ridgeStartCanon = dCanon;
    ridgeEndCanon = iCanon;
    curlRadius = Math.max(mB, mR) * 0.65;

    // Region C (Revealed next page under corner): c --Q(ceMid)--> d -> i --Q(jhMid)--> j -> f -> c
    regionCCanon = [
      { type: "M", x: cCanon.x, y: cCanon.y },
      { type: "Q", cx: ceMid.x, cy: ceMid.y, x: dCanon.x, y: dCanon.y },
      { type: "L", x: iCanon.x, y: iCanon.y },
      { type: "Q", cx: jhMid.x, cy: jhMid.y, x: jCanon.x, y: jCanon.y },
      { type: "L", x: L, y: H },
      { type: "Z" },
    ];

    // Region A (Unfolded front leaf): (0,0) -> (L,0) -> j --Q(jhMid)--> i -> d --Q(ceMid)--> c -> (0,H) -> Z
    regionACanon = [
      { type: "M", x: 0, y: 0 },
      { type: "L", x: L, y: 0 },
      { type: "L", x: jCanon.x, y: jCanon.y },
      { type: "Q", cx: jhMid.x, cy: jhMid.y, x: iCanon.x, y: iCanon.y },
      { type: "L", x: dCanon.x, y: dCanon.y },
      { type: "Q", cx: ceMid.x, cy: ceMid.y, x: cCanon.x, y: cCanon.y },
      { type: "L", x: 0, y: H },
      { type: "Z" },
    ];

    // Region B (Curled underside): d --Q(ebMid)--> b -> a -> k --Q(hkMid)--> i -> d
    regionBCanon = [
      { type: "M", x: dCanon.x, y: dCanon.y },
      { type: "Q", cx: ebMid.x, cy: ebMid.y, x: bCanon.x, y: bCanon.y },
      { type: "L", x: aCanon.x, y: aCanon.y },
      { type: "L", x: kCanon.x, y: kCanon.y },
      { type: "Q", cx: hkMid.x, cy: hkMid.y, x: iCanon.x, y: iCanon.y },
      { type: "Z" },
    ];
  } else {
    // ── Case 2: Fold exits through the opposite horizontal edge y = 0 at t = (tx, 0) ──
    const tx = clamp(
      (L * L + H * H - aCanon.x * aCanon.x - aCanon.y * aCanon.y) / (2 * dx),
      0,
      L - 0.05,
    );
    const tCanon: Vec2 = { x: tx, y: 0 };
    foldEndCanon = tCanon;

    const foldDirCanon = unitVec(eCanon, tCanon);
    const aTopCanon = reflectPoint(fTopCanon, eCanon, foldDirCanon);
    const distTA = dist(tCanon, aTopCanon);

    const mT = Math.min(
      (L - tx) * 0.34,
      tx * 0.88,
      L * 0.2,
      distTA * 0.78,
    );
    const jTopCanon: Vec2 = { x: Math.max(0, tx - mT), y: 0 };
    const dirTA = unitVec(tCanon, aTopCanon);
    const kTopCanon: Vec2 = {
      x: tCanon.x + dirTA.x * mT,
      y: tCanon.y + dirTA.y * mT,
    };
    const jtMid = mid(jTopCanon, tCanon);
    const tkMid = mid(tCanon, kTopCanon);
    const iTopCanon = mid(jtMid, tkMid);

    ridgeStartCanon = dCanon;
    ridgeEndCanon = iTopCanon;
    curlRadius = Math.max(mB, mT) * 0.65;

    // Region C (Revealed next page): c --Q(ceMid)--> d -> iTop --Q(jtMid)--> jTop -> (L,0) -> (L,H) -> c
    regionCCanon = [
      { type: "M", x: cCanon.x, y: cCanon.y },
      { type: "Q", cx: ceMid.x, cy: ceMid.y, x: dCanon.x, y: dCanon.y },
      { type: "L", x: iTopCanon.x, y: iTopCanon.y },
      { type: "Q", cx: jtMid.x, cy: jtMid.y, x: jTopCanon.x, y: jTopCanon.y },
      { type: "L", x: L, y: 0 },
      { type: "L", x: L, y: H },
      { type: "Z" },
    ];

    // Region A (Unfolded front leaf): (0,0) -> jTop --Q(jtMid)--> iTop -> d --Q(ceMid)--> c -> (0,H) -> Z
    regionACanon = [
      { type: "M", x: 0, y: 0 },
      { type: "L", x: jTopCanon.x, y: jTopCanon.y },
      { type: "Q", cx: jtMid.x, cy: jtMid.y, x: iTopCanon.x, y: iTopCanon.y },
      { type: "L", x: dCanon.x, y: dCanon.y },
      { type: "Q", cx: ceMid.x, cy: ceMid.y, x: cCanon.x, y: cCanon.y },
      { type: "L", x: 0, y: H },
      { type: "Z" },
    ];

    // Region B (Curled underside): d --Q(ebMid)--> b -> a -> aTop -> kTop --Q(tkMid)--> iTop -> d
    regionBCanon = [
      { type: "M", x: dCanon.x, y: dCanon.y },
      { type: "Q", cx: ebMid.x, cy: ebMid.y, x: bCanon.x, y: bCanon.y },
      { type: "L", x: aCanon.x, y: aCanon.y },
      { type: "L", x: aTopCanon.x, y: aTopCanon.y },
      { type: "L", x: kTopCanon.x, y: kTopCanon.y },
      { type: "Q", cx: tkMid.x, cy: tkMid.y, x: iTopCanon.x, y: iTopCanon.y },
      { type: "Z" },
    ];
  }

  // Transform fold axis, ridge, and reflection matrix into book coordinates
  const foldStartBook = toBook(eCanon);
  const foldEndBook = toBook(foldEndCanon);
  const ridgeStartBook = toBook(ridgeStartCanon);
  const ridgeEndBook = toBook(ridgeEndCanon);
  const tipBook = toBook(aCanon);
  const cornerBook = toBook(fCanon);

  const foldAxisBookDir = unitVec(foldStartBook, foldEndBook);
  const reflectionMatrix = buildReflectionMatrix(foldStartBook, foldAxisBookDir);

  // Compute unit normal to ridge pointing toward cornerBook (the revealed page side)
  const ridgeDir = unitVec(ridgeStartBook, ridgeEndBook);
  let nx = -ridgeDir.y;
  let ny = ridgeDir.x;
  const toCornerX = cornerBook.x - ridgeStartBook.x;
  const toCornerY = cornerBook.y - ridgeStartBook.y;
  if (nx * toCornerX + ny * toCornerY < 0) {
    nx = -nx;
    ny = -ny;
  }

  // Optical shadow & highlight curves driven by physical lift envelope sin(pi * progress)
  const liftEnvelope = Math.sin(clamp(progress, 0, 1) * Math.PI);
  const edgeFade = clamp(progress * 6, 0, 1) * clamp((1 - progress) * 7, 0, 1);

  const underShadowWidth = Math.max(
    14,
    Math.min(L * 0.32, curlRadius * 2.1 + L * 0.08 * liftEnvelope),
  );
  const underShadowAlpha = (0.34 + 0.16 * liftEnvelope) * clamp(progress * 5, 0, 1) * clamp((1 - progress) * 8, 0, 1);

  const frontContactShadowWidth = Math.max(10, Math.min(L * 0.14, curlRadius * 1.15 + 12));
  const frontContactShadowAlpha = (0.16 + 0.12 * liftEnvelope) * edgeFade;

  const backHighlightAlpha = (0.28 + 0.14 * liftEnvelope) * edgeFade;
  const backCoreShadowAlpha = (0.24 + 0.14 * liftEnvelope) * edgeFade;

  const regionAPath = mapCommands(regionACanon);
  const regionBPath = mapCommands(regionBCanon);
  const regionCPath = mapCommands(regionCCanon);

  return {
    progress,
    isFlat: false,
    layoutMode,
    flipEdge,
    cornerY,
    bookWidth: W,
    bookHeight: H,
    spineX,
    leafWidth: L,
    tip: tipBook,
    corner: cornerBook,
    exitsOppositeEdge,
    foldStart: foldStartBook,
    foldEnd: foldEndBook,
    ridgeStart: ridgeStartBook,
    ridgeEnd: ridgeEndBook,
    ridgeNormalToRevealed: { x: nx, y: ny },
    curlRadius,
    regionAPath,
    regionBPath,
    regionCPath,
    reflectionMatrix,
    regionASvgPath: commandsToSvgPath(regionAPath),
    regionBSvgPath: commandsToSvgPath(regionBPath),
    regionCSvgPath: commandsToSvgPath(regionCPath),
    underShadowWidth,
    underShadowAlpha,
    frontContactShadowWidth,
    frontContactShadowAlpha,
    backHighlightAlpha,
    backCoreShadowAlpha,
  };
}

/**
 * Compute an organic, natural thumb-turn arc position for automated page flips
 * (tap-to-turn, keyboard arrows, auto-page).
 *
 * Instead of dragging in a stiff straight line, the corner gently lifts upward
 * along a subtle parabolic arc as it sweeps across to the spine and settles smoothly.
 */
export function computeAutoFlipPointer(
  t: number,
  bookWidth: number,
  bookHeight: number,
  flipEdge: FlipEdge,
  cornerY: CornerVertical,
  layoutMode: CurlLayoutMode,
): Vec2 {
  const eased = easeInOutCubic(clamp(t, 0, 1));
  const isDouble = layoutMode === "double";
  const L = isDouble ? bookWidth * 0.5 : bookWidth;
  const spineX = isDouble ? bookWidth * 0.5 : flipEdge === "right" ? 0 : bookWidth;

  // Canonical x travels from L -> -L
  const canonX = lerp(L, -L, eased);
  // Gentle physically bounded thumb lift peaking at ~11% height in mid-turn
  const maxLift = Math.sqrt(Math.max(0, L * L - canonX * canonX)) * 0.52;
  const lift = Math.min(maxLift, Math.sin(eased * Math.PI) * bookHeight * 0.11);
  const canonY = bookHeight - 2 - lift;

  const mirrorX = flipEdge === "left";
  const mirrorY = cornerY === "top";
  return {
    x: mirrorX ? spineX - canonX : spineX + canonX,
    y: mirrorY ? bookHeight - canonY : canonY,
  };
}

/**
 * Pick which vertical corner ("top" | "bottom") to anchor based on pointer start Y.
 * Middle-edge drags default smoothly to "bottom" with subtle lift bias so the roll feels natural.
 */
export function selectVerticalCorner(startY: number, bookHeight: number): CornerVertical {
  if (bookHeight <= 0) return "bottom";
  return startY < bookHeight * 0.34 ? "top" : "bottom";
}

/**
 * Smooth progressive drag mapping for single-page mode:
 * - Starts 1:1 glued to the user's fingertip (`u -> u`)
 * - Smoothly accelerates toward `-leafW` near the opposite edge (`u + 0.92 * u^2`)
 */
export function computeProgressiveSingleDragX(
  dragDeltaPx: number,
  bookWidth: number,
  flipEdge: FlipEdge,
): number {
  const u = clamp(dragDeltaPx / Math.max(1, bookWidth * 0.92), 0, 1);
  const sweep = clamp(u + 0.92 * u * u, 0, 1.92);
  const canonX = bookWidth * (1 - sweep);
  return flipEdge === "right" ? canonX : bookWidth - canonX;
}

/**
 * Adjust raw pointer Y during a drag so horizontal middle-edge drags smoothly
 * produce a nearly cylindrical roll with zero snap at frame 1, while corner drags
 * follow the fingertip organically within physical spine limits.
 */
export function shapeDragPointer(
  raw: Vec2,
  startY: number,
  bookHeight: number,
  cornerY: CornerVertical,
  opts?: {
    bookWidth?: number;
    flipEdge?: FlipEdge;
    layoutMode?: CurlLayoutMode;
  },
): Vec2 {
  const h = Math.max(2, bookHeight);
  const relStartY = startY / h;

  let maxLift = h * 0.4;
  if (opts?.bookWidth && opts.flipEdge && opts.bookWidth > 2) {
    const isDouble = opts.layoutMode === "double";
    const leafW = isDouble ? opts.bookWidth * 0.5 : opts.bookWidth;
    const spineX = isDouble
      ? opts.bookWidth * 0.5
      : opts.flipEdge === "right"
        ? 0
        : opts.bookWidth;
    const canonX = clamp(
      opts.flipEdge === "left" ? spineX - raw.x : raw.x - spineX,
      -leafW,
      leafW,
    );
    maxLift = Math.min(
      h * 0.42,
      Math.sqrt(Math.max(0, leafW * leafW - canonX * canonX)) * 0.62,
    );
  }

  const isMiddleGrab = relStartY >= 0.28 && relStartY <= 0.72;
  let lift: number;
  if (isMiddleGrab) {
    const verticalDelta =
      cornerY === "bottom" ? startY - raw.y : raw.y - startY;
    lift = clamp(maxLift * 0.14 + verticalDelta * 0.42, 1.5, Math.max(1.5, maxLift));
  } else {
    const rawLift = cornerY === "bottom" ? h - raw.y : raw.y;
    lift = clamp(rawLift, 1.5, Math.max(1.5, maxLift));
  }

  const y = cornerY === "bottom" ? h - lift : lift;
  return { x: raw.x, y: clamp(y, 1.5, Math.max(1.5, h - 1.5)) };
}

/**
 * Determine whether a released drag should commit the page turn or spring back.
 */
export function shouldCommitFlip(
  progress: number,
  velocityX: number,
  flipEdge: FlipEdge,
): boolean {
  // Moving toward opposite side: negative vx for right edge, positive vx for left edge
  const directedVel = flipEdge === "right" ? -velocityX : velocityX;
  if (progress >= 0.3) return true;
  if (directedVel >= 420 && progress >= 0.035) return true;
  if (directedVel <= -420 && progress < 0.65) return false;
  return false;
}

/**
 * Compute adaptive completion / cancel animation duration in ms based on remaining distance and flick speed.
 */
export function computeSettleDuration(
  remainingDistancePx: number,
  leafWidth: number,
  velocityPxPerSec: number,
): number {
  const ratio = clamp(remainingDistancePx / Math.max(1, leafWidth * 2), 0, 1);
  const speedBoost = clamp(Math.abs(velocityPxPerSec) / 2400, 0, 0.55);
  const baseMs = 190 + ratio * 230;
  return Math.round(clamp(baseMs * (1 - speedBoost), 150, 420));
}

/**
 * Render the 3D optical shadows, cylindrical paper highlights, book spine gutter,
 * and page-edge stack onto a Canvas2D context.
 *
 * Used by BOTH:
 * - RealisticBookView (Comic Canvas renderer)
 * - RealisticNovelView (Overlay Canvas on top of crisp DOM-clipped pages)
 */
export function drawCurlLightingOverlay(
  ctx: CanvasRenderingContext2D,
  geom: PageCurlGeometry,
  options: {
    isDark: boolean;
    drawSpineGutter?: boolean;
    drawEdgeStack?: boolean;
    /** Optional opacity scale (default 1) */
    intensity?: number;
  },
): void {
  const { isDark, drawSpineGutter = false, drawEdgeStack = false, intensity = 1 } = options;
  const W = geom.bookWidth;
  const H = geom.bookHeight;

  // 1. Open-book spine gutter shadow & page-edge stack (always visible in double-page mode)
  if (drawSpineGutter && geom.layoutMode === "double") {
    const midX = W * 0.5;
    const gutterW = Math.max(18, Math.min(48, W * 0.045));
    const g = ctx.createLinearGradient(midX - gutterW, 0, midX + gutterW, 0);
    const peak = isDark ? 0.42 : 0.24;
    const midTone = isDark ? 0.18 : 0.1;
    g.addColorStop(0, "rgba(0,0,0,0)");
    g.addColorStop(0.32, `rgba(0,0,0,${(midTone * intensity).toFixed(3)})`);
    g.addColorStop(0.48, `rgba(0,0,0,${(peak * intensity).toFixed(3)})`);
    g.addColorStop(0.5, `rgba(0,0,0,${(peak * 1.15 * intensity).toFixed(3)})`);
    g.addColorStop(0.52, `rgba(0,0,0,${(peak * intensity).toFixed(3)})`);
    g.addColorStop(0.68, `rgba(0,0,0,${(midTone * intensity).toFixed(3)})`);
    g.addColorStop(1, "rgba(0,0,0,0)");
    ctx.fillStyle = g;
    ctx.fillRect(midX - gutterW, 0, gutterW * 2, H);

    // Subtle specular highlight just beside the spine crease (curved page bounce light)
    const hlAlpha = isDark ? 0.045 : 0.14;
    const hlGrad = ctx.createLinearGradient(midX - gutterW * 1.5, 0, midX + gutterW * 1.5, 0);
    hlGrad.addColorStop(0, "rgba(255,255,255,0)");
    hlGrad.addColorStop(0.25, `rgba(255,255,255,${(hlAlpha * intensity).toFixed(3)})`);
    hlGrad.addColorStop(0.42, "rgba(255,255,255,0)");
    hlGrad.addColorStop(0.58, "rgba(255,255,255,0)");
    hlGrad.addColorStop(0.75, `rgba(255,255,255,${(hlAlpha * intensity).toFixed(3)})`);
    hlGrad.addColorStop(1, "rgba(255,255,255,0)");
    ctx.fillStyle = hlGrad;
    ctx.fillRect(midX - gutterW * 1.5, 0, gutterW * 3, H);
  }

  // Subtle book page-edge thickness lines on outer left & right margins
  if (drawEdgeStack && geom.layoutMode === "double") {
    const stackW = Math.max(4, Math.min(9, W * 0.008));
    const leftGrad = ctx.createLinearGradient(0, 0, stackW, 0);
    leftGrad.addColorStop(0, isDark ? "rgba(0,0,0,0.45)" : "rgba(0,0,0,0.16)");
    leftGrad.addColorStop(0.4, isDark ? "rgba(255,255,255,0.06)" : "rgba(255,255,255,0.4)");
    leftGrad.addColorStop(0.7, isDark ? "rgba(0,0,0,0.25)" : "rgba(0,0,0,0.08)");
    leftGrad.addColorStop(1, "rgba(0,0,0,0)");
    ctx.fillStyle = leftGrad;
    ctx.fillRect(0, 0, stackW, H);

    const rightGrad = ctx.createLinearGradient(W, 0, W - stackW, 0);
    rightGrad.addColorStop(0, isDark ? "rgba(0,0,0,0.45)" : "rgba(0,0,0,0.16)");
    rightGrad.addColorStop(0.4, isDark ? "rgba(255,255,255,0.06)" : "rgba(255,255,255,0.4)");
    rightGrad.addColorStop(0.7, isDark ? "rgba(0,0,0,0.25)" : "rgba(0,0,0,0.08)");
    rightGrad.addColorStop(1, "rgba(0,0,0,0)");
    ctx.fillStyle = rightGrad;
    ctx.fillRect(W - stackW, 0, stackW, H);
  }

  if (geom.isFlat) return;

  const { ridgeStart, ridgeEnd, ridgeNormalToRevealed: n } = geom;
  const ridgeMid = mid(ridgeStart, ridgeEnd);

  // 2. Deep curved drop shadow cast onto Region C (revealed page behind the curl)
  if (geom.underShadowAlpha > 0.004) {
    ctx.save();
    tracePathCommands(ctx, geom.regionCPath);
    ctx.clip();

    const sw = geom.underShadowWidth;
    const x0 = ridgeMid.x - n.x * 2;
    const y0 = ridgeMid.y - n.y * 2;
    const x1 = ridgeMid.x + n.x * sw;
    const y1 = ridgeMid.y + n.y * sw;
    const grad = ctx.createLinearGradient(x0, y0, x1, y1);
    const a = geom.underShadowAlpha * intensity * (isDark ? 1.25 : 1);
    grad.addColorStop(0, `rgba(0,0,0,${clamp(a, 0, 0.72).toFixed(3)})`);
    grad.addColorStop(0.22, `rgba(0,0,0,${clamp(a * 0.62, 0, 0.55).toFixed(3)})`);
    grad.addColorStop(0.58, `rgba(0,0,0,${clamp(a * 0.2, 0, 0.28).toFixed(3)})`);
    grad.addColorStop(1, "rgba(0,0,0,0)");
    ctx.fillStyle = grad;
    ctx.fillRect(0, 0, W, H);
    ctx.restore();
  }

  // 3. Soft contact shadow cast onto the unfolded front leaf (Region A) & opposite page
  if (geom.frontContactShadowAlpha > 0.004) {
    ctx.save();
    // Clip outside Region C so this shadow doesn't bleed into the revealed page
    ctx.beginPath();
    ctx.rect(0, 0, W, H);
    ctx.clip();

    // Draw soft shadow directly behind the curled back leaf Region B
    ctx.save();
    const shadowBlur = Math.max(8, Math.min(34, geom.curlRadius * 0.9 + 10));
    const shadowOff = Math.max(3, Math.min(18, geom.curlRadius * 0.35));
    // Exclude Region B and Region C by drawing only under Region B's outer edge onto A
    // We clip to Region A (plus opposite leaf in double mode)
    ctx.beginPath();
    if (geom.layoutMode === "double") {
      // Opposite leaf rect + Region A
      if (geom.flipEdge === "right") {
        ctx.rect(0, 0, geom.spineX, H);
      } else {
        ctx.rect(geom.spineX, 0, W - geom.spineX, H);
      }
      // Also include Region A
      for (const cmd of geom.regionAPath) {
        if (cmd.type === "M") ctx.moveTo(cmd.x, cmd.y);
        else if (cmd.type === "L") ctx.lineTo(cmd.x, cmd.y);
        else if (cmd.type === "Q") ctx.quadraticCurveTo(cmd.cx, cmd.cy, cmd.x, cmd.y);
        else ctx.closePath();
      }
    } else {
      for (const cmd of geom.regionAPath) {
        if (cmd.type === "M") ctx.moveTo(cmd.x, cmd.y);
        else if (cmd.type === "L") ctx.lineTo(cmd.x, cmd.y);
        else if (cmd.type === "Q") ctx.quadraticCurveTo(cmd.cx, cmd.cy, cmd.x, cmd.y);
        else ctx.closePath();
      }
    }
    ctx.clip();

    ctx.shadowColor = `rgba(0,0,0,${clamp(geom.frontContactShadowAlpha * intensity * (isDark ? 1.3 : 1), 0, 0.52).toFixed(3)})`;
    ctx.shadowBlur = shadowBlur;
    ctx.shadowOffsetX = -n.x * shadowOff;
    ctx.shadowOffsetY = -n.y * shadowOff;
    ctx.fillStyle = "rgba(0,0,0,0.01)";
    tracePathCommands(ctx, geom.regionBPath);
    ctx.fill();
    ctx.restore();

    // Subtle concave shading on the front paper curving UP into the ridge
    ctx.save();
    tracePathCommands(ctx, geom.regionAPath);
    ctx.clip();
    const lipW = Math.max(10, geom.curlRadius * 1.25);
    const lipGrad = ctx.createLinearGradient(
      ridgeMid.x,
      ridgeMid.y,
      ridgeMid.x - n.x * lipW,
      ridgeMid.y - n.y * lipW,
    );
    lipGrad.addColorStop(0, `rgba(0,0,0,${(0.14 * intensity).toFixed(3)})`);
    lipGrad.addColorStop(0.35, `rgba(255,255,255,${((isDark ? 0.04 : 0.12) * intensity).toFixed(3)})`);
    lipGrad.addColorStop(1, "rgba(0,0,0,0)");
    ctx.fillStyle = lipGrad;
    ctx.fillRect(0, 0, W, H);
    ctx.restore();

    ctx.restore();
  }

  // 4. 3D cylindrical specular sheen & core shading on Region B (the curled back of the turning leaf)
  if (geom.regionBPath.length > 0) {
    ctx.save();
    tracePathCommands(ctx, geom.regionBPath);
    ctx.clip();

    // Measure projection extent of Region B from ridge toward tip (-n direction)
    const tipDist = Math.max(
      18,
      -(
        (geom.tip.x - ridgeMid.x) * n.x +
        (geom.tip.y - ridgeMid.y) * n.y
      ),
    );
    const gradSpan = Math.max(tipDist, geom.curlRadius * 2.2);
    const x0 = ridgeMid.x;
    const y0 = ridgeMid.y;
    const x1 = ridgeMid.x - n.x * gradSpan;
    const y1 = ridgeMid.y - n.y * gradSpan;

    const cylGrad = ctx.createLinearGradient(x0, y0, x1, y1);
    const hl = geom.backHighlightAlpha * intensity * (isDark ? 0.45 : 1);
    const core = geom.backCoreShadowAlpha * intensity * (isDark ? 1.15 : 1);

    // Classic cylindrical illumination: dark occlusion right at the tuck, bright specular crest, soft falloff
    cylGrad.addColorStop(0, `rgba(0,0,0,${clamp(core * 0.9, 0, 0.45).toFixed(3)})`);
    cylGrad.addColorStop(0.06, `rgba(255,255,255,${clamp(hl, 0, 0.42).toFixed(3)})`);
    cylGrad.addColorStop(0.18, `rgba(255,255,255,${clamp(hl * 0.52, 0, 0.25).toFixed(3)})`);
    cylGrad.addColorStop(0.38, `rgba(0,0,0,${clamp(core * 0.28, 0, 0.22).toFixed(3)})`);
    cylGrad.addColorStop(0.75, `rgba(0,0,0,${clamp(core * 0.08, 0, 0.1).toFixed(3)})`);
    cylGrad.addColorStop(1, `rgba(0,0,0,${clamp(core * 0.16, 0, 0.16).toFixed(3)})`);

    ctx.fillStyle = cylGrad;
    ctx.fillRect(0, 0, W, H);

    // Crisp micro-edge rim along the paper edge of Region B
    ctx.strokeStyle = isDark
      ? `rgba(255,255,255,${(0.08 * intensity).toFixed(3)})`
      : `rgba(0,0,0,${(0.1 * intensity).toFixed(3)})`;
    ctx.lineWidth = 1;
    tracePathCommands(ctx, geom.regionBPath);
    ctx.stroke();

    ctx.restore();
  }
}
