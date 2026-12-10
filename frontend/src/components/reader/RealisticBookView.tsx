"use client";

/**
 * RealisticBookView — Super-realistic 3D cylindrical/conical Bezier page-curl
 * comic reader view.
 *
 * Capabilities:
 * - True 11-point De Casteljau Bezier paper curl with spine-hinge constraints
 * - Rigid-body fold reflection matrix (back of page mirrors organically in single mode,
 *   and reveals the actual reverse physical page un-mirrored in double-page spread mode!)
 * - Single-page mode AND Double-page open-book spread mode (respecting coverAlone, noGap, LTR/RTL)
 * - Aspect-ratio preserving book sheet layout (never stretches comic artwork)
 * - Multi-layer dynamic lighting: curved cast drop shadow, front contact shadow,
 *   3D cylindrical specular sheen & core shadow, center spine gutter, page-edge stack
 * - Velocity-aware gesture physics (corner & middle-edge drag, flick-to-turn, tap auto-curl,
 *   hover corner-peek micro-lift on desktop, animated keyboard navigation)
 * - Optional procedural Web Audio paper-turn sound effect
 */

import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import {
  clamp,
  computeAutoFlipPointer,
  computePageCurl,
  computeProgressiveSingleDragX,
  computeSettleDuration,
  drawCurlLightingOverlay,
  easeOutCubic,
  lerp,
  selectVerticalCorner,
  shapeDragPointer,
  shouldCommitFlip,
  tracePathCommands,
  type CornerVertical,
  type CurlLayoutMode,
  type FlipEdge,
  type Vec2,
} from "@/lib/reader/pageCurlEngine";
import { playPaperTurnSound } from "@/lib/reader/paperSound";

const MAX_DPR = 2;
const TAP_SLOP_PX = 8;
const AUTO_FLIP_DURATION = 420;

type FlipPhase =
  | "idle"
  | "dragging"
  | "animating-commit"
  | "animating-cancel"
  | "animating-auto";

export interface RealisticBookViewProps {
  pages: string[];
  currentPage: number;
  totalPages: number;
  direction: "ltr" | "rtl";
  readerTheme: string;
  mode?: "single" | "double";
  doubleCoverAlone?: boolean;
  doublePageNoGap?: boolean;
  fitMode?: string;
  containerWidth?: string;
  imageFilter?: string;
  soundEnabled?: boolean;
  onPageChange: (page: number) => void;
  onTapCenter?: () => void;
  onBoundaryReached?: (dir: "next" | "prev") => void;
  disabled?: boolean;
}

interface BookSpread {
  /** First page index in this spread (used for progress/external page sync) */
  anchorPage: number;
  /** Left leaf page index (null = blank inside cover) */
  leftIndex: number | null;
  /** Right leaf page index (null = blank inside cover) */
  rightIndex: number | null;
}

interface BookRect {
  x: number;
  y: number;
  w: number;
  h: number;
}

function buildSpreads(
  totalPages: number,
  direction: "ltr" | "rtl",
  coverAlone: boolean,
): BookSpread[] {
  if (totalPages <= 0) return [];
  const groups: number[][] = [];
  if (coverAlone) {
    groups.push([0]);
    for (let i = 1; i < totalPages; i += 2) {
      if (i + 1 < totalPages) groups.push([i, i + 1]);
      else groups.push([i]);
    }
  } else {
    for (let i = 0; i < totalPages; i += 2) {
      if (i + 1 < totalPages) groups.push([i, i + 1]);
      else groups.push([i]);
    }
  }

  return groups.map((g, idx) => {
    if (g.length === 1) {
      const single = g[0];
      const isCover = coverAlone && idx === 0;
      if (isCover) {
        // Cover sits on the outer front leaf (right in LTR, left in RTL)
        return direction === "ltr"
          ? { anchorPage: single, leftIndex: null, rightIndex: single }
          : { anchorPage: single, leftIndex: single, rightIndex: null };
      }
      // Last odd page sits on the first-read leaf (left in LTR, right in RTL)
      return direction === "ltr"
        ? { anchorPage: single, leftIndex: single, rightIndex: null }
        : { anchorPage: single, leftIndex: null, rightIndex: single };
    }
    return direction === "ltr"
      ? { anchorPage: g[0], leftIndex: g[0], rightIndex: g[1] }
      : { anchorPage: g[0], leftIndex: g[1], rightIndex: g[0] };
  });
}

function findSpreadIndexForPage(spreads: BookSpread[], page: number): number {
  if (spreads.length === 0) return 0;
  for (let i = 0; i < spreads.length; i++) {
    const s = spreads[i];
    if (s.leftIndex === page || s.rightIndex === page || s.anchorPage === page) {
      return i;
    }
  }
  return clamp(Math.floor(page / 2), 0, spreads.length - 1);
}

function getPaperPalette(readerTheme: string) {
  switch (readerTheme) {
    case "day":
      return {
        isDark: false,
        paperBg: "#faf3e3",
        backPaperBg: "#f2e7cf",
        coverBg: "#e3d6bc",
        placeholderText: "rgba(60,48,30,0.28)",
      };
    case "green":
      return {
        isDark: false,
        paperBg: "#c7edcc",
        backPaperBg: "#b8dfc0",
        coverBg: "#a3cba9",
        placeholderText: "rgba(30,60,35,0.28)",
      };
    case "gray":
      return {
        isDark: false,
        paperBg: "#e2e2e2",
        backPaperBg: "#d4d4d4",
        coverBg: "#c2c2c2",
        placeholderText: "rgba(40,40,40,0.28)",
      };
    case "white":
      return {
        isDark: false,
        paperBg: "#ffffff",
        backPaperBg: "#f2f2f2",
        coverBg: "#e5e5e5",
        placeholderText: "rgba(40,40,40,0.25)",
      };
    case "night":
    default:
      return {
        isDark: true,
        paperBg: "#121216",
        backPaperBg: "#1b1b22",
        coverBg: "#0d0d11",
        placeholderText: "rgba(255,255,255,0.14)",
      };
  }
}

/**
 * Draw a single comic page into a target leaf rectangle `[dx, dy, dw, dh]`,
 * preserving natural aspect ratio with clean paper backing.
 */
function drawLeafImage(
  ctx: CanvasRenderingContext2D,
  img: HTMLImageElement | null,
  pageIdx: number | null,
  dx: number,
  dy: number,
  dw: number,
  dh: number,
  palette: ReturnType<typeof getPaperPalette>,
  align: "center" | "left" | "right",
  imageFilter: string,
  mirrorHorizontally = false,
) {
  ctx.save();
  ctx.beginPath();
  ctx.rect(dx, dy, dw, dh);
  ctx.clip();

  // Paper backing
  ctx.fillStyle = pageIdx === null ? palette.coverBg : palette.paperBg;
  ctx.fillRect(dx, dy, dw, dh);

  if (pageIdx === null) {
    // Subtle blank inside-cover bookcloth pattern
    ctx.fillStyle = palette.isDark
      ? "rgba(255,255,255,0.02)"
      : "rgba(0,0,0,0.025)";
    ctx.fillRect(dx, dy, dw, dh);
    ctx.restore();
    return;
  }

  if (mirrorHorizontally) {
    ctx.translate(dx * 2 + dw, 0);
    ctx.scale(-1, 1);
  }

  if (img && img.complete && img.naturalWidth > 0 && img.naturalHeight > 0) {
    const imgAspect = img.naturalWidth / img.naturalHeight;
    const boxAspect = dw / Math.max(1, dh);
    let rw = dw;
    let rh = dh;
    if (imgAspect > boxAspect) {
      rw = dw;
      rh = dw / imgAspect;
    } else {
      rh = dh;
      rw = dh * imgAspect;
    }

    let rx = dx + (dw - rw) * 0.5;
    if (align === "right") rx = dx + (dw - rw);
    else if (align === "left") rx = dx;
    const ry = dy + (dh - rh) * 0.5;

    if (imageFilter) {
      ctx.filter = imageFilter;
    }
    ctx.drawImage(img, rx, ry, rw, rh);
    ctx.filter = "none";
  } else {
    // Clean loading placeholder
    ctx.fillStyle = palette.placeholderText;
    ctx.font = `600 ${Math.round(Math.min(dw, dh) * 0.065)}px system-ui, -apple-system, sans-serif`;
    ctx.textAlign = "center";
    ctx.textBaseline = "middle";
    ctx.fillText(`${pageIdx + 1}`, dx + dw * 0.5, dy + dh * 0.5);
  }

  ctx.restore();
}

export default function RealisticBookView({
  pages,
  currentPage: externalPage,
  totalPages,
  direction,
  readerTheme,
  mode = "single",
  doubleCoverAlone = false,
  doublePageNoGap = true,
  imageFilter = "",
  soundEnabled = true,
  onPageChange,
  onTapCenter,
  onBoundaryReached,
}: RealisticBookViewProps) {
  const containerRef = useRef<HTMLDivElement | null>(null);
  const canvasRef = useRef<HTMLCanvasElement | null>(null);

  const [internalPage, setInternalPage] = useState(externalPage);
  const [reducedMotion, setReducedMotion] = useState(false);
  const [viewportWidth, setViewportWidth] = useState(
    typeof window !== "undefined" ? window.innerWidth : 1024,
  );

  // Double-page open book when mode === "double" and viewport is wide enough
  const effectiveLayout: CurlLayoutMode =
    mode === "double" && viewportWidth >= 720 ? "double" : "single";

  const spreads = useMemo(
    () => buildSpreads(totalPages, direction, doubleCoverAlone),
    [totalPages, direction, doubleCoverAlone],
  );

  const textureCache = useRef(new Map<string, HTMLImageElement>());
  const rafIdRef = useRef<number | null>(null);
  const unmountedRef = useRef(false);
  const loopRef = useRef<() => void>(() => {});
  const paletteRef = useRef(getPaperPalette(readerTheme));
  paletteRef.current = getPaperPalette(readerTheme);

  const metricsRef = useRef({
    canvasW: 0,
    canvasH: 0,
    cssW: 0,
    cssH: 0,
    dpr: 1,
    bookRect: { x: 0, y: 0, w: 0, h: 0 } as BookRect,
  });

  // Live animation & gesture state (stored in ref for zero-jank 60/120fps rAF)
  const animRef = useRef({
    phase: "idle" as FlipPhase,
    internalPage: externalPage,
    flipDir: "next" as "next" | "prev",
    flipEdge: "right" as FlipEdge,
    cornerY: "bottom" as CornerVertical,
    /** In single-page backward turn, we unroll prev page back from spine */
    isSingleBackwardUnroll: false,

    // Active pointer in book-rect CSS coordinates
    pointer: { x: 0, y: 0 } as Vec2,
    startClient: { x: 0, y: 0 } as Vec2,
    startBook: { x: 0, y: 0 } as Vec2,
    lastClientX: 0,
    lastSampleTime: 0,
    velocityX: 0,
    pointerId: -1,
    movedBeyondSlop: false,

    // Settle / auto animation state
    animStartTime: 0,
    animDuration: AUTO_FLIP_DURATION,
    animFrom: { x: 0, y: 0 } as Vec2,
    animTo: { x: 0, y: 0 } as Vec2,
    soundPlayedForCurrentFlip: false,

    // Subtle desktop hover corner-peek
    hoverPeekActive: false,
    hoverEdge: "right" as FlipEdge,
    hoverCornerY: "bottom" as CornerVertical,
    hoverAmount: 0, // 0..1 smoothly animated
    hoverTarget: 0,

    needsRender: true,
  });

  const scheduleRender = useCallback(() => {
    animRef.current.needsRender = true;
    if (unmountedRef.current || rafIdRef.current !== null) return;
    rafIdRef.current = requestAnimationFrame(() => {
      rafIdRef.current = null;
      if (!unmountedRef.current) {
        loopRef.current();
      }
    });
  }, []);

  // Sync externalPage → internalPage when idle
  useEffect(() => {
    if (animRef.current.phase === "idle") {
      setInternalPage(externalPage);
      animRef.current.internalPage = externalPage;
      scheduleRender();
    }
  }, [externalPage, scheduleRender]);

  useEffect(() => {
    animRef.current.internalPage = internalPage;
    scheduleRender();
  }, [internalPage, scheduleRender]);

  // Reduced motion preference
  useEffect(() => {
    const mq = window.matchMedia("(prefers-reduced-motion: reduce)");
    const handler = () => setReducedMotion(mq.matches);
    handler();
    mq.addEventListener("change", handler);
    return () => mq.removeEventListener("change", handler);
  }, []);

  // Texture cache management
  const evictDistantTextures = useCallback(
    (centerPage: number) => {
      const keep = new Set<string>();
      const lo = Math.max(0, centerPage - 6);
      const hi = Math.min(pages.length - 1, centerPage + 6);
      for (let i = lo; i <= hi; i++) {
        if (pages[i]) keep.add(pages[i]);
      }
      for (const [url, img] of textureCache.current.entries()) {
        if (!keep.has(url)) {
          img.onload = null;
          textureCache.current.delete(url);
        }
      }
    },
    [pages],
  );

  const ensureImage = useCallback(
    (url: string | undefined) => {
      if (!url) return null;
      const cached = textureCache.current.get(url);
      if (cached) return cached;
      const img = new Image();
      img.decoding = "async";
      img.onload = () => {
        scheduleRender();
      };
      img.src = url;
      textureCache.current.set(url, img);
      return img;
    },
    [scheduleRender],
  );

  useEffect(() => {
    evictDistantTextures(internalPage);
    const preloadOffsets = [-3, -2, -1, 0, 1, 2, 3, 4];
    for (const off of preloadOffsets) {
      const idx = internalPage + off;
      if (idx >= 0 && idx < totalPages) {
        const img = ensureImage(pages[idx]);
        img?.decode().catch(() => {});
      }
    }
  }, [internalPage, pages, totalPages, ensureImage, evictDistantTextures]);

  // Compute physical book rect inside canvas (preserving comic aspect ratio)
  const computeBookRect = useCallback(
    (cssW: number, cssH: number): BookRect => {
      const pageIdx = animRef.current.internalPage;
      const sampleImg =
        ensureImage(pages[pageIdx]) ?? ensureImage(pages[0]) ?? null;
      let pageAspect = 0.72; // Classic manga/comic ratio fallback
      if (
        sampleImg &&
        sampleImg.complete &&
        sampleImg.naturalWidth > 0 &&
        sampleImg.naturalHeight > 0
      ) {
        pageAspect = clamp(
          sampleImg.naturalWidth / sampleImg.naturalHeight,
          0.42,
          1.6,
        );
      }

      const padX = effectiveLayout === "double" ? Math.min(28, cssW * 0.03) : Math.min(12, cssW * 0.015);
      const padY = Math.min(16, cssH * 0.02);
      const availW = Math.max(100, cssW - padX * 2);
      const availH = Math.max(120, cssH - padY * 2);

      const targetAspect =
        effectiveLayout === "double" ? pageAspect * 2 : pageAspect;

      let w = availW;
      let h = w / targetAspect;
      if (h > availH) {
        h = availH;
        w = h * targetAspect;
      }

      return {
        x: (cssW - w) * 0.5,
        y: (cssH - h) * 0.5,
        w,
        h,
      };
    },
    [effectiveLayout, ensureImage, pages],
  );

  // Canvas resize
  const resize = useCallback(() => {
    const container = containerRef.current;
    const canvas = canvasRef.current;
    if (!container || !canvas) return;
    const rect = container.getBoundingClientRect();
    const dpr = Math.min(window.devicePixelRatio || 1, MAX_DPR);
    const canvasW = Math.max(1, Math.round(rect.width * dpr));
    const canvasH = Math.max(1, Math.round(rect.height * dpr));

    if (canvas.width !== canvasW || canvas.height !== canvasH) {
      canvas.width = canvasW;
      canvas.height = canvasH;
    }

    metricsRef.current = {
      canvasW,
      canvasH,
      cssW: rect.width,
      cssH: rect.height,
      dpr,
      bookRect: computeBookRect(rect.width, rect.height),
    };
    setViewportWidth(window.innerWidth);
    scheduleRender();
  }, [computeBookRect, scheduleRender]);

  useEffect(() => {
    resize();
    window.addEventListener("resize", resize);
    return () => window.removeEventListener("resize", resize);
  }, [resize]);

  // Helpers to check whether next/prev navigation is available
  const canTurn = useCallback(
    (dir: "next" | "prev"): boolean => {
      const page = animRef.current.internalPage;
      if (effectiveLayout === "double") {
        const idx = findSpreadIndexForPage(spreads, page);
        return dir === "next" ? idx < spreads.length - 1 : idx > 0;
      }
      return dir === "next" ? page < totalPages - 1 : page > 0;
    },
    [effectiveLayout, spreads, totalPages],
  );

  const resolveTargetPage = useCallback(
    (dir: "next" | "prev", fromPage: number): number => {
      if (effectiveLayout === "double") {
        const idx = findSpreadIndexForPage(spreads, fromPage);
        const nextIdx =
          dir === "next"
            ? Math.min(spreads.length - 1, idx + 1)
            : Math.max(0, idx - 1);
        return spreads[nextIdx]?.anchorPage ?? fromPage;
      }
      return dir === "next"
        ? Math.min(totalPages - 1, fromPage + 1)
        : Math.max(0, fromPage - 1);
    },
    [effectiveLayout, spreads, totalPages],
  );

  // Trigger an organic animated auto-flip (tap / keyboard)
  const triggerAutoFlip = useCallback(
    (dir: "next" | "prev", cornerY: CornerVertical = "bottom") => {
      const st = animRef.current;

      // If currently animating a previous flip, finish it immediately so rapid taps feel responsive
      if (st.phase === "animating-commit" || st.phase === "animating-auto") {
        const committed = resolveTargetPage(st.flipDir, st.internalPage);
        st.internalPage = committed;
        setInternalPage(committed);
        onPageChange(committed);
        st.phase = "idle";
      } else if (st.phase !== "idle") {
        return;
      }

      if (!canTurn(dir)) {
        onBoundaryReached?.(dir);
        return;
      }

      if (reducedMotion) {
        const target = resolveTargetPage(dir, st.internalPage);
        st.internalPage = target;
        setInternalPage(target);
        onPageChange(target);
        return;
      }

      const singleBackUnroll = effectiveLayout === "single" && dir === "prev";
      const flipEdge: FlipEdge = singleBackUnroll
        ? direction === "ltr"
          ? "right"
          : "left"
        : dir === "next"
          ? direction === "ltr"
            ? "right"
            : "left"
          : direction === "ltr"
            ? "left"
            : "right";

      st.phase = "animating-auto";
      st.flipDir = dir;
      st.flipEdge = flipEdge;
      st.cornerY = cornerY;
      st.isSingleBackwardUnroll = singleBackUnroll;
      st.animStartTime = performance.now();
      st.animDuration = AUTO_FLIP_DURATION;
      st.hoverAmount = 0;
      st.hoverTarget = 0;
      st.soundPlayedForCurrentFlip = true;

      playPaperTurnSound({
        enabled: soundEnabled,
        intensity: 1.0,
        paperType: "comic",
      });

      scheduleRender();
    },
    [
      canTurn,
      direction,
      effectiveLayout,
      onBoundaryReached,
      onPageChange,
      reducedMotion,
      resolveTargetPage,
      scheduleRender,
      soundEnabled,
    ],
  );

  // ── Render Frame ──
  const renderFrame = useCallback(() => {
    const canvas = canvasRef.current;
    if (!canvas) return;
    const ctx = canvas.getContext("2d");
    if (!ctx) return;

    const { canvasW, canvasH, cssW, cssH, dpr } = metricsRef.current;
    if (!canvasW || !canvasH) return;

    // Refresh bookRect dynamically in case image dimensions just finished loading
    const bookRect = computeBookRect(cssW, cssH);
    metricsRef.current.bookRect = bookRect;

    const st = animRef.current;
    const palette = paletteRef.current;
    const pageIdx = st.internalPage;

    ctx.save();
    ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    ctx.clearRect(0, 0, cssW, cssH);

    // Subtle desk drop shadow beneath the physical book
    ctx.save();
    ctx.shadowColor = palette.isDark
      ? "rgba(0,0,0,0.65)"
      : "rgba(0,0,0,0.22)";
    ctx.shadowBlur = effectiveLayout === "double" ? 36 : 24;
    ctx.shadowOffsetY = 8;
    ctx.fillStyle = palette.paperBg;
    ctx.fillRect(bookRect.x, bookRect.y, bookRect.w, bookRect.h);
    ctx.restore();

    // Translate into book-local space [0, W] x [0, H]
    ctx.translate(bookRect.x, bookRect.y);
    const W = bookRect.w;
    const H = bookRect.h;

    const isCurling = st.phase !== "idle" || st.hoverAmount > 0.01;

    // Resolve active pointer for curl calculation
    let activePointer: Vec2 = st.pointer;
    let activeEdge: FlipEdge = st.flipEdge;
    let activeCornerY: CornerVertical = st.cornerY;
    let activeSingleBack = st.isSingleBackwardUnroll;
    let activeFlipDir: "next" | "prev" = st.flipDir;

    if (st.phase === "idle" && st.hoverAmount > 0.01) {
      // Micro corner-peek lift on desktop hover
      activeEdge = st.hoverEdge;
      activeCornerY = st.hoverCornerY;
      activeSingleBack = false;
      activeFlipDir =
        (direction === "ltr" && activeEdge === "right") ||
        (direction === "rtl" && activeEdge === "left")
          ? "next"
          : "prev";
      const peekDx = Math.min(38, W * 0.065) * st.hoverAmount;
      const peekDy = Math.min(28, H * 0.045) * st.hoverAmount;
      activePointer = {
        x: activeEdge === "right" ? W - peekDx : peekDx,
        y: activeCornerY === "bottom" ? H - peekDy : peekDy,
      };
    }

    if (effectiveLayout === "double") {
      // ═══════════════════════════════════════════════════
      // DOUBLE-PAGE OPEN-BOOK SPREAD RENDERER
      // ═══════════════════════════════════════════════════
      const curSpreadIdx = findSpreadIndexForPage(spreads, pageIdx);
      const curSpread = spreads[curSpreadIdx] ?? {
        anchorPage: 0,
        leftIndex: 0,
        rightIndex: null,
      };
      const halfW = W * 0.5;
      const leftAlign = doublePageNoGap ? "right" : "center";
      const rightAlign = doublePageNoGap ? "left" : "center";

      if (!isCurling) {
        // Resting open book
        drawLeafImage(
          ctx,
          curSpread.leftIndex !== null ? ensureImage(pages[curSpread.leftIndex]) : null,
          curSpread.leftIndex,
          0,
          0,
          halfW,
          H,
          palette,
          leftAlign,
          imageFilter,
        );
        drawLeafImage(
          ctx,
          curSpread.rightIndex !== null ? ensureImage(pages[curSpread.rightIndex]) : null,
          curSpread.rightIndex,
          halfW,
          0,
          halfW,
          H,
          palette,
          rightAlign,
          imageFilter,
        );
        // Spine gutter + page edge stack
        const flatGeom = computePageCurl({
          bookWidth: W,
          bookHeight: H,
          pointer: { x: W, y: H },
          flipEdge: "right",
          cornerY: "bottom",
          layoutMode: "double",
        });
        drawCurlLightingOverlay(ctx, flatGeom, {
          isDark: palette.isDark,
          drawSpineGutter: true,
          drawEdgeStack: true,
        });
      } else {
        const targetSpreadIdx =
          activeFlipDir === "next"
            ? Math.min(spreads.length - 1, curSpreadIdx + 1)
            : Math.max(0, curSpreadIdx - 1);
        const targetSpread = spreads[targetSpreadIdx] ?? curSpread;

        const geom = computePageCurl({
          bookWidth: W,
          bookHeight: H,
          pointer: activePointer,
          flipEdge: activeEdge,
          cornerY: activeCornerY,
          layoutMode: "double",
        });

        const turningRightLeaf = activeEdge === "right";
        const staticIdx = turningRightLeaf
          ? curSpread.leftIndex
          : curSpread.rightIndex;
        const frontIdx = turningRightLeaf
          ? curSpread.rightIndex
          : curSpread.leftIndex;
        // Real reverse side of the physical turning sheet!
        const backIdx = turningRightLeaf
          ? targetSpread.leftIndex
          : targetSpread.rightIndex;
        const revealedIdx = turningRightLeaf
          ? targetSpread.rightIndex
          : targetSpread.leftIndex;

        // 1) Static opposite leaf (full half)
        if (turningRightLeaf) {
          drawLeafImage(
            ctx,
            staticIdx !== null ? ensureImage(pages[staticIdx]) : null,
            staticIdx,
            0,
            0,
            halfW,
            H,
            palette,
            leftAlign,
            imageFilter,
          );
        } else {
          drawLeafImage(
            ctx,
            staticIdx !== null ? ensureImage(pages[staticIdx]) : null,
            staticIdx,
            halfW,
            0,
            halfW,
            H,
            palette,
            rightAlign,
            imageFilter,
          );
        }

        // 2) Revealed page underneath the turning leaf (Region C)
        if (!geom.isFlat && geom.regionCPath.length > 0) {
          ctx.save();
          tracePathCommands(ctx, geom.regionCPath);
          ctx.clip();
          if (turningRightLeaf) {
            drawLeafImage(
              ctx,
              revealedIdx !== null ? ensureImage(pages[revealedIdx]) : null,
              revealedIdx,
              halfW,
              0,
              halfW,
              H,
              palette,
              rightAlign,
              imageFilter,
            );
          } else {
            drawLeafImage(
              ctx,
              revealedIdx !== null ? ensureImage(pages[revealedIdx]) : null,
              revealedIdx,
              0,
              0,
              halfW,
              H,
              palette,
              leftAlign,
              imageFilter,
            );
          }
          ctx.restore();
        }

        // 3) Unfolded front of turning leaf (Region A)
        ctx.save();
        tracePathCommands(ctx, geom.regionAPath);
        ctx.clip();
        if (turningRightLeaf) {
          drawLeafImage(
            ctx,
            frontIdx !== null ? ensureImage(pages[frontIdx]) : null,
            frontIdx,
            halfW,
            0,
            halfW,
            H,
            palette,
            rightAlign,
            imageFilter,
          );
        } else {
          drawLeafImage(
            ctx,
            frontIdx !== null ? ensureImage(pages[frontIdx]) : null,
            frontIdx,
            0,
            0,
            halfW,
            H,
            palette,
            leftAlign,
            imageFilter,
          );
        }
        ctx.restore();

        // 4) Curled reverse side of turning leaf (Region B) — upright readable real back page!
        if (!geom.isFlat && geom.regionBPath.length > 0) {
          ctx.save();
          tracePathCommands(ctx, geom.regionBPath);
          ctx.clip();
          const m = geom.reflectionMatrix;
          ctx.transform(m.a, m.b, m.c, m.d, m.e, m.f);
          // Place backIdx horizontally mirrored on the turning leaf rect so the fold reflection
          // cancels the horizontal mirror and lands it 100% upright on the opposite side!
          if (turningRightLeaf) {
            drawLeafImage(
              ctx,
              backIdx !== null ? ensureImage(pages[backIdx]) : null,
              backIdx,
              halfW,
              0,
              halfW,
              H,
              palette,
              leftAlign === "right" ? "left" : "center",
              imageFilter,
              true,
            );
          } else {
            drawLeafImage(
              ctx,
              backIdx !== null ? ensureImage(pages[backIdx]) : null,
              backIdx,
              0,
              0,
              halfW,
              H,
              palette,
              rightAlign === "left" ? "right" : "center",
              imageFilter,
              true,
            );
          }
          ctx.restore();
        }

        // 5) Optical shadows, 3D cylindrical specular highlights, spine gutter & edge stack
        drawCurlLightingOverlay(ctx, geom, {
          isDark: palette.isDark,
          drawSpineGutter: true,
          drawEdgeStack: true,
        });
      }
    } else {
      // ═══════════════════════════════════════════════════
      // SINGLE-PAGE REALISTIC CURL RENDERER
      // ═══════════════════════════════════════════════════
      if (!isCurling) {
        drawLeafImage(
          ctx,
          ensureImage(pages[pageIdx]),
          pageIdx,
          0,
          0,
          W,
          H,
          palette,
          "center",
          imageFilter,
        );
      } else {
        const geom = computePageCurl({
          bookWidth: W,
          bookHeight: H,
          pointer: activePointer,
          flipEdge: activeEdge,
          cornerY: activeCornerY,
          layoutMode: "single",
        });

        // For backward unroll: front leaf is P_prev unrolling back over P_cur (underPage)
        const frontIdx = activeSingleBack
          ? Math.max(0, pageIdx - 1)
          : pageIdx;
        const underIdx = activeSingleBack
          ? pageIdx
          : activeFlipDir === "next"
            ? Math.min(totalPages - 1, pageIdx + 1)
            : Math.max(0, pageIdx - 1);

        const frontImg = ensureImage(pages[frontIdx]);
        const underImg = ensureImage(pages[underIdx]);

        // 1) Revealed page underneath (Region C)
        if (!geom.isFlat && geom.regionCPath.length > 0) {
          ctx.save();
          tracePathCommands(ctx, geom.regionCPath);
          ctx.clip();
          drawLeafImage(
            ctx,
            underImg,
            underIdx,
            0,
            0,
            W,
            H,
            palette,
            "center",
            imageFilter,
          );
          ctx.restore();
        }

        // 2) Unfolded front page (Region A)
        ctx.save();
        tracePathCommands(ctx, geom.regionAPath);
        ctx.clip();
        drawLeafImage(
          ctx,
          frontImg,
          frontIdx,
          0,
          0,
          W,
          H,
          palette,
          "center",
          imageFilter,
        );
        ctx.restore();

        // 3) Curled underside of front leaf (Region B): warm paper backing + subtle mirrored bleed-through
        if (!geom.isFlat && geom.regionBPath.length > 0) {
          ctx.save();
          tracePathCommands(ctx, geom.regionBPath);
          ctx.clip();

          // Base back-of-paper stock
          ctx.fillStyle = palette.backPaperBg;
          ctx.fillRect(0, 0, W, H);

          // Translucent ink bleed-through mirrored across fold axis
          ctx.save();
          const m = geom.reflectionMatrix;
          ctx.transform(m.a, m.b, m.c, m.d, m.e, m.f);
          ctx.globalAlpha = palette.isDark ? 0.24 : 0.28;
          drawLeafImage(
            ctx,
            frontImg,
            frontIdx,
            0,
            0,
            W,
            H,
            palette,
            "center",
            imageFilter,
          );
          ctx.restore();

          ctx.restore();
        }

        // 4) 3D cylindrical lighting & curved cast shadows
        drawCurlLightingOverlay(ctx, geom, {
          isDark: palette.isDark,
          drawSpineGutter: false,
          drawEdgeStack: false,
        });
      }
    }

    ctx.restore();
  }, [
    computeBookRect,
    direction,
    doublePageNoGap,
    effectiveLayout,
    ensureImage,
    imageFilter,
    pages,
    spreads,
    totalPages,
  ]);

  // ── Animation Loop ──
  const runFrame = useCallback(() => {
    const st = animRef.current;
    const { bookRect } = metricsRef.current;
    const W = Math.max(1, bookRect.w);
    const H = Math.max(1, bookRect.h);
    const now = performance.now();

    // Smoothly approach hover corner-peek target
    if (st.phase === "idle" && Math.abs(st.hoverAmount - st.hoverTarget) > 0.005) {
      st.hoverAmount = lerp(st.hoverAmount, st.hoverTarget, 0.22);
      if (Math.abs(st.hoverAmount - st.hoverTarget) <= 0.005) {
        st.hoverAmount = st.hoverTarget;
      }
      st.needsRender = true;
    }

    if (st.phase === "animating-auto") {
      const rawT = clamp((now - st.animStartTime) / st.animDuration, 0, 1);
      // For single-page backward unroll, play trajectory in reverse (1 -> 0) so prev page unrolls smoothly onto current page
      const trajT = st.isSingleBackwardUnroll ? 1 - rawT : rawT;
      st.pointer = computeAutoFlipPointer(
        trajT,
        W,
        H,
        st.flipEdge,
        st.cornerY,
        effectiveLayout,
      );
      if (rawT >= 1) {
        const target = resolveTargetPage(st.flipDir, st.internalPage);
        st.internalPage = target;
        st.phase = "idle";
        setInternalPage(target);
        onPageChange(target);
      }
    } else if (
      st.phase === "animating-commit" ||
      st.phase === "animating-cancel"
    ) {
      const rawT = clamp((now - st.animStartTime) / st.animDuration, 0, 1);
      const eased = easeOutCubic(rawT);
      // Slight natural parabolic arc during settle so the corner glides gracefully
      const arcLift = Math.sin(eased * Math.PI) * H * 0.045;
      const liftDir = st.cornerY === "bottom" ? -1 : 1;
      st.pointer = {
        x: lerp(st.animFrom.x, st.animTo.x, eased),
        y: clamp(
          lerp(st.animFrom.y, st.animTo.y, eased) + arcLift * liftDir,
          2,
          H - 2,
        ),
      };
      if (rawT >= 1) {
        if (st.phase === "animating-commit") {
          const target = resolveTargetPage(st.flipDir, st.internalPage);
          st.internalPage = target;
          setInternalPage(target);
          onPageChange(target);
        }
        st.phase = "idle";
      }
    }

    st.needsRender = false;
    renderFrame();

    const keepRunning =
      st.phase !== "idle" ||
      Math.abs(st.hoverAmount - st.hoverTarget) > 0.005 ||
      st.needsRender;
    if (keepRunning) {
      scheduleRender();
    }
  }, [
    effectiveLayout,
    onPageChange,
    renderFrame,
    resolveTargetPage,
    scheduleRender,
  ]);

  loopRef.current = runFrame;

  useEffect(() => {
    unmountedRef.current = false;
    scheduleRender();
    return () => {
      unmountedRef.current = true;
      if (rafIdRef.current !== null) {
        cancelAnimationFrame(rafIdRef.current);
        rafIdRef.current = null;
      }
    };
  }, [scheduleRender]);

  useEffect(() => {
    scheduleRender();
  }, [renderFrame, scheduleRender]);

  // ── Pointer Gesture Handlers ──
  const clientToBook = useCallback((clientX: number, clientY: number): Vec2 => {
    const container = containerRef.current;
    const { bookRect } = metricsRef.current;
    if (!container) return { x: 0, y: 0 };
    const rect = container.getBoundingClientRect();
    return {
      x: clientX - rect.left - bookRect.x,
      y: clientY - rect.top - bookRect.y,
    };
  }, []);

  const onPointerDown = useCallback(
    (e: React.PointerEvent<HTMLCanvasElement>) => {
      if (e.button !== 0 && e.pointerType === "mouse") return;
      const st = animRef.current;
      if (st.phase !== "idle") return;

      const { bookRect } = metricsRef.current;
      const W = Math.max(1, bookRect.w);
      const H = Math.max(1, bookRect.h);
      const bPt = clientToBook(e.clientX, e.clientY);

      st.startClient = { x: e.clientX, y: e.clientY };
      st.startBook = bPt;
      st.lastClientX = e.clientX;
      st.lastSampleTime = performance.now();
      st.velocityX = 0;
      st.pointerId = e.pointerId;
      st.movedBeyondSlop = false;
      st.hoverTarget = 0;
      st.hoverAmount = 0;
      st.soundPlayedForCurrentFlip = false;

      // Determine intended flip direction based on which half was touched
      const onRightHalf = bPt.x >= W * 0.5;
      const intendedDir: "next" | "prev" =
        direction === "ltr"
          ? onRightHalf
            ? "next"
            : "prev"
          : onRightHalf
            ? "prev"
            : "next";

      st.flipDir = intendedDir;
      st.cornerY = selectVerticalCorner(bPt.y, H);

      // Capture pointer so drags remain rock-solid outside canvas bounds
      canvasRef.current?.setPointerCapture(e.pointerId);
    },
    [clientToBook, direction],
  );

  const onPointerMove = useCallback(
    (e: React.PointerEvent<HTMLCanvasElement>) => {
      const st = animRef.current;
      const { bookRect } = metricsRef.current;
      const W = Math.max(1, bookRect.w);
      const H = Math.max(1, bookRect.h);
      const bPt = clientToBook(e.clientX, e.clientY);

      // Desktop hover corner-peek when idle and no button pressed
      if (st.pointerId === -1 && st.phase === "idle") {
        if (e.pointerType === "mouse" && !reducedMotion) {
          const cornerBandX = Math.min(110, W * 0.2);
          const cornerBandY = Math.min(110, H * 0.22);
          const nearRight = bPt.x >= W - cornerBandX && bPt.x <= W + 12;
          const nearLeft = bPt.x <= cornerBandX && bPt.x >= -12;
          const nearBottom = bPt.y >= H - cornerBandY && bPt.y <= H + 12;
          const nearTop = bPt.y <= cornerBandY && bPt.y >= -12;

          let nextHover = 0;
          if ((nearRight || nearLeft) && (nearBottom || nearTop)) {
            const hoverEdge: FlipEdge = nearRight ? "right" : "left";
            const hoverDir: "next" | "prev" =
              (direction === "ltr" && hoverEdge === "right") ||
              (direction === "rtl" && hoverEdge === "left")
                ? "next"
                : "prev";
            if (canTurn(hoverDir) && !(effectiveLayout === "single" && hoverDir === "prev")) {
              st.hoverEdge = hoverEdge;
              st.hoverCornerY = nearTop ? "top" : "bottom";
              nextHover = 1;
            }
          }
          if (nextHover !== st.hoverTarget) {
            st.hoverTarget = nextHover;
            scheduleRender();
          }
        }
        return;
      }

      if (e.pointerId !== st.pointerId) return;

      const dx = e.clientX - st.startClient.x;
      const dy = e.clientY - st.startClient.y;

      // Exponentially smoothed horizontal velocity (px/s)
      const now = performance.now();
      const dt = Math.max(4, now - st.lastSampleTime);
      const instVx = ((e.clientX - st.lastClientX) / dt) * 1000;
      st.velocityX = st.velocityX * 0.65 + instVx * 0.35;
      st.lastClientX = e.clientX;
      st.lastSampleTime = now;

      if (!st.movedBeyondSlop) {
        if (Math.hypot(dx, dy) < TAP_SLOP_PX) return;
        st.movedBeyondSlop = true;

        if (reducedMotion) return;

        // Lock flip direction from actual drag direction so dragging left anywhere turns forward in LTR
        const draggingLeft = dx < 0;
        const dragDir: "next" | "prev" =
          direction === "ltr"
            ? draggingLeft
              ? "next"
              : "prev"
            : draggingLeft
              ? "prev"
              : "next";

        if (!canTurn(dragDir)) {
          return;
        }

        const singleBackUnroll =
          effectiveLayout === "single" && dragDir === "prev";
        st.flipDir = dragDir;
        st.isSingleBackwardUnroll = singleBackUnroll;
        st.flipEdge = singleBackUnroll
          ? direction === "ltr"
            ? "right"
            : "left"
          : dragDir === "next"
            ? direction === "ltr"
              ? "right"
              : "left"
            : direction === "ltr"
              ? "left"
              : "right";
        st.phase = "dragging";
      }

      if (st.phase !== "dragging") return;

      let rawX: number;
      if (st.isSingleBackwardUnroll) {
        const rawProgress =
          direction === "ltr"
            ? clamp(bPt.x / W, 0.005, 0.995)
            : clamp((W - bPt.x) / W, 0.005, 0.995);
        rawX =
          direction === "ltr"
            ? lerp(-W, W, rawProgress)
            : lerp(2 * W, 0, rawProgress);
      } else if (effectiveLayout === "single") {
        const dragDelta =
          st.flipEdge === "right"
            ? Math.max(0, st.startClient.x - e.clientX)
            : Math.max(0, e.clientX - st.startClient.x);
        rawX = computeProgressiveSingleDragX(dragDelta, W, st.flipEdge);
      } else {
        rawX = bPt.x;
      }

      st.pointer = shapeDragPointer(
        { x: rawX, y: bPt.y },
        st.startBook.y,
        H,
        st.cornerY,
        {
          bookWidth: W,
          flipEdge: st.flipEdge,
          layoutMode: effectiveLayout,
        },
      );

      scheduleRender();
    },
    [canTurn, clientToBook, direction, effectiveLayout, reducedMotion, scheduleRender],
  );

  const finishPointer = useCallback(
    (e: React.PointerEvent<HTMLCanvasElement>, cancelled: boolean) => {
      const st = animRef.current;
      if (e.pointerId !== st.pointerId) return;
      st.pointerId = -1;

      const { bookRect } = metricsRef.current;
      const W = Math.max(1, bookRect.w);
      const H = Math.max(1, bookRect.h);

      // Pure tap (no drag beyond slop)
      if (!st.movedBeyondSlop && !cancelled) {
        const container = containerRef.current;
        if (container) {
          const rect = container.getBoundingClientRect();
          const relX = (e.clientX - rect.left) / Math.max(1, rect.width);
          if (relX > 0.3 && relX < 0.7) {
            onTapCenter?.();
            return;
          }
          const tapDir: "next" | "prev" =
            direction === "ltr"
              ? relX >= 0.5
                ? "next"
                : "prev"
              : relX < 0.5
                ? "next"
                : "prev";
          const tapCornerY = selectVerticalCorner(
            e.clientY - rect.top - bookRect.y,
            H,
          );
          triggerAutoFlip(tapDir, tapCornerY);
        }
        return;
      }

      if (st.phase !== "dragging") {
        // Dragged at boundary (first/last page) → trigger boundary callback
        if (!cancelled && st.movedBeyondSlop) {
          const dx = e.clientX - st.startClient.x;
          if (Math.abs(dx) > 48) {
            const dragDir: "next" | "prev" =
              direction === "ltr"
                ? dx < 0
                  ? "next"
                  : "prev"
                : dx < 0
                  ? "prev"
                  : "next";
            if (!canTurn(dragDir)) {
              onBoundaryReached?.(dragDir);
            }
          }
        }
        return;
      }

      const geom = computePageCurl({
        bookWidth: W,
        bookHeight: H,
        pointer: st.pointer,
        flipEdge: st.flipEdge,
        cornerY: st.cornerY,
        layoutMode: effectiveLayout,
      });

      const restY = st.cornerY === "bottom" ? H - 2 : 2;
      const leafW = effectiveLayout === "double" ? W * 0.5 : W;

      let commit = false;
      let targetX = 0;

      if (st.isSingleBackwardUnroll) {
        // Unroll progress is (1 - geom.progress): 0 at start, 1 when fully unrolled
        const unrollProgress = 1 - geom.progress;
        const directedVel =
          direction === "ltr" ? st.velocityX : -st.velocityX;
        commit =
          !cancelled &&
          (unrollProgress >= 0.3 || (directedVel >= 420 && unrollProgress >= 0.04));
        targetX = commit
          ? direction === "ltr"
            ? W - 0.5
            : 0.5
          : direction === "ltr"
            ? -W
            : 2 * W;
      } else {
        commit =
          !cancelled && shouldCommitFlip(geom.progress, st.velocityX, st.flipEdge);
        if (effectiveLayout === "double") {
          targetX = commit
            ? st.flipEdge === "right"
              ? 0.5
              : W - 0.5
            : st.flipEdge === "right"
              ? W - 0.5
              : 0.5;
        } else {
          targetX = commit
            ? st.flipEdge === "right"
              ? -W
              : 2 * W
            : st.flipEdge === "right"
              ? W - 0.5
              : 0.5;
        }
      }

      st.phase = commit ? "animating-commit" : "animating-cancel";
      st.animStartTime = performance.now();
      st.animFrom = { ...st.pointer };
      st.animTo = { x: targetX, y: restY };
      st.animDuration = computeSettleDuration(
        Math.abs(targetX - st.pointer.x),
        leafW,
        st.velocityX,
      );

      if (commit && !st.soundPlayedForCurrentFlip) {
        st.soundPlayedForCurrentFlip = true;
        const intensity = clamp(0.85 + Math.abs(st.velocityX) / 2200, 0.75, 1.35);
        playPaperTurnSound({
          enabled: soundEnabled,
          intensity,
          paperType: "comic",
        });
      }

      scheduleRender();
    },
    [
      canTurn,
      direction,
      effectiveLayout,
      onBoundaryReached,
      onTapCenter,
      scheduleRender,
      soundEnabled,
      triggerAutoFlip,
    ],
  );

  const onPointerUp = useCallback(
    (e: React.PointerEvent<HTMLCanvasElement>) => finishPointer(e, false),
    [finishPointer],
  );

  const onPointerCancel = useCallback(
    (e: React.PointerEvent<HTMLCanvasElement>) => finishPointer(e, true),
    [finishPointer],
  );

  const onPointerLeave = useCallback(() => {
    const st = animRef.current;
    if (st.phase === "idle" && st.hoverTarget !== 0) {
      st.hoverTarget = 0;
      scheduleRender();
    }
  }, [scheduleRender]);

  // ── Keyboard navigation with real animated curl ──
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (
        e.target instanceof HTMLInputElement ||
        e.target instanceof HTMLTextAreaElement
      ) {
        return;
      }
      if (e.key === "ArrowRight" || e.key === " ") {
        e.preventDefault();
        triggerAutoFlip(direction === "ltr" ? "next" : "prev", "bottom");
      } else if (e.key === "ArrowLeft") {
        e.preventDefault();
        triggerAutoFlip(direction === "ltr" ? "prev" : "next", "bottom");
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [direction, triggerAutoFlip]);

  return (
    <div
      ref={containerRef}
      className="relative mx-auto flex h-dvh w-full select-none items-center justify-center overflow-hidden"
      style={{ background: "transparent" }}
    >
      <canvas
        ref={canvasRef}
        className="block h-full w-full cursor-grab active:cursor-grabbing"
        style={{ touchAction: "none" }}
        onPointerDown={onPointerDown}
        onPointerMove={onPointerMove}
        onPointerUp={onPointerUp}
        onPointerCancel={onPointerCancel}
        onPointerLeave={onPointerLeave}
      />
    </div>
  );
}
