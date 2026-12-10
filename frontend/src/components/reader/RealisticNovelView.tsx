"use client";

/**
 * RealisticNovelView — Super-realistic 3D Bezier page-curl renderer for Novels
 * (both plain-text TXT and rich EPUB HTML chapters).
 *
 * Uses a hybrid architecture for maximum fidelity & speed:
 * - Native CSS multi-column pagination (zero sliced lines, crisp Retina typography, full EPUB image/style support)
 * - Exact 11-point De Casteljau Bezier clip-paths + rigid-body reflection matrix via direct rAF DOM mutation (zero React re-renders during drag/flip)
 * - Synchronized HiDPI Canvas2D optical lighting overlay (curved cast drop shadow, front contact shadow, 3D cylindrical specular highlight, book spine gutter & page-edge stack)
 * - Supports BOTH Single-Page curl (mobile & single mode) AND Double-Page Open-Book spread (desktop)
 * - Optional procedural Web Audio paper-turn sound
 */

import React, { useCallback, useEffect, useLayoutEffect, useRef, useState } from "react";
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
  type CornerVertical,
  type CurlLayoutMode,
  type FlipEdge,
  type PageCurlGeometry,
  type Vec2,
} from "@/lib/reader/pageCurlEngine";
import { playPaperTurnSound } from "@/lib/reader/paperSound";
import type { ThemeColors } from "./text-reader-themes";

const MAX_DPR = 2;
const TAP_SLOP_PX = 8;
const AUTO_FLIP_DURATION = 400;
const COLUMN_GAP = 48;

type FlipPhase =
  | "idle"
  | "dragging"
  | "animating-commit"
  | "animating-cancel"
  | "animating-auto";

export interface RealisticNovelViewProps {
  chapterTitle: string;
  chapterIndex: number;
  totalChapters: number;
  pageIndex: number;
  onPageIndexChange: (page: number) => void;
  onTotalPagesChange: (total: number) => void;
  onNextChapter: () => void;
  onPrevChapter: () => void;
  onTapCenter: () => void;
  readerTheme: string;
  theme: ThemeColors;
  paddingLevel: string;
  typographyStyle: React.CSSProperties;
  doublePageSpread: boolean;
  soundEnabled: boolean;
  /** Render the chapter body (title + paragraphs or EPUB HTML) */
  renderChapterBody: () => React.ReactNode;
  /** Change key that triggers re-pagination when chapter/typography changes */
  layoutKey: string;
}

function getNovelPaperPalette(readerTheme: string) {
  switch (readerTheme) {
    case "day":
      return {
        isDark: false,
        deskBg: "#e9dfc8",
        paperBg: "#fffbeb",
        backPaperBg: "#f5ebd2",
        textHex: "#27272a",
        mutedHex: "#71717a",
      };
    case "green":
      return {
        isDark: false,
        deskBg: "#b3dcba",
        paperBg: "#C7EDCC",
        backPaperBg: "#b8e0be",
        textHex: "#27272a",
        mutedHex: "#52525b",
      };
    case "gray":
      return {
        isDark: false,
        deskBg: "#cfcfcf",
        paperBg: "#E0E0E0",
        backPaperBg: "#d3d3d3",
        textHex: "#27272a",
        mutedHex: "#52525b",
      };
    case "white":
      return {
        isDark: false,
        deskBg: "#ececec",
        paperBg: "#ffffff",
        backPaperBg: "#f4f4f5",
        textHex: "#18181b",
        mutedHex: "#71717a",
      };
    case "night":
    default:
      return {
        isDark: true,
        deskBg: "#0d0d10",
        paperBg: "#18181b",
        backPaperBg: "#222228",
        textHex: "#d4d4d8",
        mutedHex: "#71717a",
      };
  }
}

interface PageLeafSlotProps {
  pageNum: number | null;
  totalPages: number;
  chapterTitle: string;
  colW: number;
  contentH: number;
  padX: number;
  padTop: number;
  padBottom: number;
  paperBg: string;
  mutedHex: string;
  typographyStyle: React.CSSProperties;
  renderChapterBody: () => React.ReactNode;
  mirrorX?: boolean;
  bodyOpacity?: number;
}

const PageLeafSlot = React.memo(function PageLeafSlot({
  pageNum,
  totalPages,
  chapterTitle,
  colW,
  contentH,
  padX,
  padTop,
  padBottom,
  paperBg,
  mutedHex,
  typographyStyle,
  renderChapterBody,
  mirrorX = false,
  bodyOpacity = 1,
}: PageLeafSlotProps) {
  const isBlank = pageNum === null || pageNum < 0 || pageNum >= totalPages;
  const stride = colW + COLUMN_GAP;

  return (
    <div
      className="relative h-full w-full overflow-hidden select-none"
      style={{
        backgroundColor: paperBg,
        transform: mirrorX ? "scaleX(-1)" : undefined,
      }}
    >
      {!isBlank && (
        <div
          className="relative h-full w-full"
          style={{
            opacity: bodyOpacity,
            paddingLeft: `${padX}px`,
            paddingRight: `${padX}px`,
            paddingTop: `${padTop}px`,
            paddingBottom: `${padBottom}px`,
          }}
        >
          {/* Subtle running header */}
          <div
            className="pointer-events-none absolute left-0 right-0 top-2.5 flex items-center justify-between truncate text-[11px]"
            style={{
              paddingLeft: `${padX}px`,
              paddingRight: `${padX}px`,
              color: mutedHex,
              opacity: 0.65,
            }}
          >
            <span className="truncate">{chapterTitle}</span>
          </div>

          {/* Clipped multi-column viewport */}
          <div
            className="relative overflow-hidden"
            style={{ width: `${colW}px`, height: `${contentH}px` }}
          >
            <div
              style={{
                ...typographyStyle,
                height: `${contentH}px`,
                columnWidth: `${colW}px`,
                columnGap: `${COLUMN_GAP}px`,
                columnFill: "auto",
                width: `${colW}px`,
                transform: `translate3d(-${pageNum * stride}px, 0, 0)`,
                willChange: "transform",
              }}
            >
              {renderChapterBody()}
            </div>
          </div>

          {/* Subtle running page number footer */}
          <div
            className="pointer-events-none absolute bottom-2 left-0 right-0 flex items-center justify-center text-[11px] tabular-nums"
            style={{ color: mutedHex, opacity: 0.6 }}
          >
            {pageNum + 1} / {totalPages}
          </div>
        </div>
      )}
    </div>
  );
});

export default function RealisticNovelView({
  chapterTitle,
  chapterIndex,
  totalChapters,
  pageIndex,
  onPageIndexChange,
  onTotalPagesChange,
  onNextChapter,
  onPrevChapter,
  onTapCenter,
  readerTheme,
  paddingLevel,
  typographyStyle,
  doublePageSpread,
  soundEnabled,
  renderChapterBody,
  layoutKey,
}: RealisticNovelViewProps) {
  const outerRef = useRef<HTMLDivElement | null>(null);
  const bookRef = useRef<HTMLDivElement | null>(null);
  const measureFlowRef = useRef<HTMLDivElement | null>(null);
  const lightingCanvasRef = useRef<HTMLCanvasElement | null>(null);

  // Direct DOM refs for 60/120fps clip-path & reflection matrix updates
  const layerCRef = useRef<HTMLDivElement | null>(null);
  const layerARef = useRef<HTMLDivElement | null>(null);
  const layerBClipRef = useRef<HTMLDivElement | null>(null);
  const layerBReflectRef = useRef<HTMLDivElement | null>(null);

  const [dims, setDims] = useState({ outerW: 0, outerH: 0, bookW: 0, bookH: 0 });
  const [totalPages, setTotalPages] = useState(1);
  const [internalPage, setInternalPage] = useState(pageIndex);
  const [reducedMotion, setReducedMotion] = useState(false);

  // Active curl rendering snapshot (triggers mounting Region B & C layers only while curling)
  const [activeCurlState, setActiveCurlState] = useState<{
    active: boolean;
    flipDir: "next" | "prev";
    flipEdge: FlipEdge;
    isSingleBackwardUnroll: boolean;
    basePage: number;
  }>({
    active: false,
    flipDir: "next",
    flipEdge: "right",
    isSingleBackwardUnroll: false,
    basePage: pageIndex,
  });

  const palette = getNovelPaperPalette(readerTheme);
  const paletteRef = useRef(palette);
  paletteRef.current = palette;

  const isDouble = doublePageSpread && dims.outerW >= 900;
  const effectiveLayout: CurlLayoutMode = isDouble ? "double" : "single";
  const pageStep = isDouble ? 2 : 1;

  // Leaf inner typography padding
  const padX =
    paddingLevel === "compact"
      ? isDouble
        ? 28
        : 18
      : paddingLevel === "wide"
        ? isDouble
          ? 56
          : 44
        : isDouble
          ? 42
          : 28;
  const padTop = 36;
  const padBottom = 32;

  const leafW = isDouble ? Math.max(120, Math.floor(dims.bookW * 0.5)) : Math.max(120, dims.bookW);
  const colW = Math.max(80, leafW - padX * 2);
  const contentH = Math.max(120, dims.bookH - padTop - padBottom);

  // Keep internalPage synced with parent prop when idle
  const rafIdRef = useRef<number | null>(null);
  const unmountedRef = useRef(false);
  const loopRef = useRef<() => void>(() => {});

  const animRef = useRef({
    phase: "idle" as FlipPhase,
    internalPage: pageIndex,
    flipDir: "next" as "next" | "prev",
    flipEdge: "right" as FlipEdge,
    cornerY: "bottom" as CornerVertical,
    isSingleBackwardUnroll: false,

    pointer: { x: 0, y: 0 } as Vec2,
    startClient: { x: 0, y: 0 } as Vec2,
    startBook: { x: 0, y: 0 } as Vec2,
    lastClientX: 0,
    lastSampleTime: 0,
    velocityX: 0,
    pointerId: -1,
    movedBeyondSlop: false,

    animStartTime: 0,
    animDuration: AUTO_FLIP_DURATION,
    animFrom: { x: 0, y: 0 } as Vec2,
    animTo: { x: 0, y: 0 } as Vec2,
    soundPlayed: false,

    hoverTarget: 0,
    hoverAmount: 0,
    hoverEdge: "right" as FlipEdge,
    hoverCornerY: "bottom" as CornerVertical,
    needsRender: true,
  });

  // Align spread base page (always even in double mode)
  const normalizePage = useCallback(
    (p: number) => {
      const clamped = clamp(p, 0, Math.max(0, totalPages - 1));
      return isDouble ? clamped - (clamped % 2) : clamped;
    },
    [isDouble, totalPages],
  );

  useEffect(() => {
    if (animRef.current.phase === "idle") {
      const norm = normalizePage(pageIndex);
      setInternalPage(norm);
      animRef.current.internalPage = norm;
    }
  }, [pageIndex, normalizePage]);

  useEffect(() => {
    const mq = window.matchMedia("(prefers-reduced-motion: reduce)");
    const handler = () => setReducedMotion(mq.matches);
    handler();
    mq.addEventListener("change", handler);
    return () => mq.removeEventListener("change", handler);
  }, []);

  // Measure outer container & compute physical book sheet dimensions
  useLayoutEffect(() => {
    const el = outerRef.current;
    if (!el) return;
    const update = () => {
      const rect = el.getBoundingClientRect();
      const outerW = Math.max(1, Math.floor(rect.width));
      const outerH = Math.max(1, Math.floor(rect.height));
      const doubleMode = doublePageSpread && outerW >= 900;
      const padOuterX = doubleMode ? Math.min(36, Math.floor(outerW * 0.03)) : 0;
      const padOuterY = doubleMode ? Math.min(20, Math.floor(outerH * 0.02)) : 0;
      const maxBookW = doubleMode ? Math.min(1280, outerW - padOuterX * 2) : Math.min(820, outerW);
      const bookW = Math.max(240, maxBookW);
      const bookH = Math.max(240, outerH - padOuterY * 2);
      setDims({ outerW, outerH, bookW, bookH });
    };
    update();
    const ro = new ResizeObserver(update);
    ro.observe(el);
    return () => ro.disconnect();
  }, [doublePageSpread]);

  // Measure multi-column total page count whenever content / typography / dimensions change
  useEffect(() => {
    if (colW <= 0 || contentH <= 0) return;
    const measure = () => {
      const flow = measureFlowRef.current;
      if (!flow) return;
      const stride = colW + COLUMN_GAP;
      const rawScrollW = flow.scrollWidth;
      const count = Math.max(1, Math.round((rawScrollW + COLUMN_GAP) / stride));
      setTotalPages(count);
      onTotalPagesChange(count);
    };
    measure();
    const t1 = window.setTimeout(measure, 60);
    const t2 = window.setTimeout(measure, 240);
    return () => {
      window.clearTimeout(t1);
      window.clearTimeout(t2);
    };
  }, [colW, contentH, layoutKey, onTotalPagesChange]);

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

  // Apply curl geometry directly to DOM clip-paths, reflection transform, and lighting canvas
  const applyGeometryToDomAndCanvas = useCallback(
    (geom: PageCurlGeometry | null) => {
      const canvas = lightingCanvasRef.current;
      const W = dims.bookW;
      const H = dims.bookH;

      // Update DOM clip-paths & transform
      if (!geom || geom.isFlat) {
        if (layerARef.current) layerARef.current.style.clipPath = "none";
        if (layerCRef.current) layerCRef.current.style.clipPath = "inset(100%)";
        if (layerBClipRef.current) layerBClipRef.current.style.clipPath = "inset(100%)";
      } else {
        if (layerARef.current) {
          layerARef.current.style.clipPath = geom.regionASvgPath
            ? `path("${geom.regionASvgPath}")`
            : "none";
        }
        if (layerCRef.current) {
          layerCRef.current.style.clipPath = geom.regionCSvgPath
            ? `path("${geom.regionCSvgPath}")`
            : "inset(100%)";
        }
        if (layerBClipRef.current) {
          layerBClipRef.current.style.clipPath = geom.regionBSvgPath
            ? `path("${geom.regionBSvgPath}")`
            : "inset(100%)";
        }
        if (layerBReflectRef.current) {
          const m = geom.reflectionMatrix;
          layerBReflectRef.current.style.transform = `matrix(${m.a.toFixed(6)}, ${m.b.toFixed(6)}, ${m.c.toFixed(6)}, ${m.d.toFixed(6)}, ${m.e.toFixed(2)}, ${m.f.toFixed(2)})`;
        }
      }

      // Draw optical shadows & highlights on top canvas
      if (!canvas || W <= 0 || H <= 0) return;
      const dpr = Math.min(window.devicePixelRatio || 1, MAX_DPR);
      const cw = Math.round(W * dpr);
      const ch = Math.round(H * dpr);
      if (canvas.width !== cw || canvas.height !== ch) {
        canvas.width = cw;
        canvas.height = ch;
      }
      const ctx = canvas.getContext("2d");
      if (!ctx) return;

      ctx.save();
      ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
      ctx.clearRect(0, 0, W, H);

      const drawGeom =
        geom ??
        computePageCurl({
          bookWidth: W,
          bookHeight: H,
          pointer: { x: W, y: H },
          flipEdge: "right",
          cornerY: "bottom",
          layoutMode: effectiveLayout,
        });

      drawCurlLightingOverlay(ctx, drawGeom, {
        isDark: paletteRef.current.isDark,
        drawSpineGutter: isDouble,
        drawEdgeStack: isDouble,
      });

      ctx.restore();
    },
    [dims.bookH, dims.bookW, effectiveLayout, isDouble],
  );

  // Redraw static spine gutter whenever layout/theme/dims change
  useEffect(() => {
    if (animRef.current.phase === "idle") {
      applyGeometryToDomAndCanvas(null);
    }
  }, [dims.bookW, dims.bookH, isDouble, readerTheme, applyGeometryToDomAndCanvas]);

  const canTurnInChapter = useCallback(
    (dir: "next" | "prev"): boolean => {
      const base = animRef.current.internalPage;
      if (dir === "next") return base + pageStep < totalPages;
      return base > 0;
    },
    [pageStep, totalPages],
  );

  const commitTurn = useCallback(
    (dir: "next" | "prev") => {
      const base = animRef.current.internalPage;
      if (dir === "next") {
        if (base + pageStep < totalPages) {
          const next = normalizePage(base + pageStep);
          animRef.current.internalPage = next;
          setInternalPage(next);
          onPageIndexChange(next);
        } else if (chapterIndex < totalChapters - 1) {
          onNextChapter();
        }
      } else {
        if (base > 0) {
          const prev = normalizePage(Math.max(0, base - pageStep));
          animRef.current.internalPage = prev;
          setInternalPage(prev);
          onPageIndexChange(prev);
        } else if (chapterIndex > 0) {
          onPrevChapter();
        }
      }
    },
    [
      chapterIndex,
      normalizePage,
      onNextChapter,
      onPageIndexChange,
      onPrevChapter,
      pageStep,
      totalChapters,
      totalPages,
    ],
  );

  const triggerAutoFlip = useCallback(
    (dir: "next" | "prev", cornerY: CornerVertical = "bottom") => {
      const st = animRef.current;

      // Fast-complete previous animation if rapidly flipping
      if (st.phase === "animating-auto" || st.phase === "animating-commit") {
        commitTurn(st.flipDir);
        st.phase = "idle";
      } else if (st.phase !== "idle") {
        return;
      }

      // Cross-chapter boundary
      if (!canTurnInChapter(dir)) {
        if (dir === "next" && chapterIndex < totalChapters - 1) {
          playPaperTurnSound({ enabled: soundEnabled, intensity: 1.0, paperType: "novel" });
          onNextChapter();
        } else if (dir === "prev" && chapterIndex > 0) {
          playPaperTurnSound({ enabled: soundEnabled, intensity: 1.0, paperType: "novel" });
          onPrevChapter();
        }
        return;
      }

      if (reducedMotion) {
        commitTurn(dir);
        return;
      }

      const singleBack = !isDouble && dir === "prev";
      const flipEdge: FlipEdge = singleBack
        ? "right"
        : dir === "next"
          ? "right"
          : "left";

      st.phase = "animating-auto";
      st.flipDir = dir;
      st.flipEdge = flipEdge;
      st.cornerY = cornerY;
      st.isSingleBackwardUnroll = singleBack;
      st.animStartTime = performance.now();
      st.animDuration = AUTO_FLIP_DURATION;
      st.hoverTarget = 0;
      st.hoverAmount = 0;
      st.soundPlayed = true;

      setActiveCurlState({
        active: true,
        flipDir: dir,
        flipEdge,
        isSingleBackwardUnroll: singleBack,
        basePage: st.internalPage,
      });

      playPaperTurnSound({
        enabled: soundEnabled,
        intensity: 1.0,
        paperType: "novel",
      });

      scheduleRender();
    },
    [
      canTurnInChapter,
      chapterIndex,
      commitTurn,
      isDouble,
      onNextChapter,
      onPrevChapter,
      reducedMotion,
      scheduleRender,
      soundEnabled,
      totalChapters,
    ],
  );

  // ── Animation Frame Loop ──
  const runFrame = useCallback(() => {
    const st = animRef.current;
    const W = Math.max(1, dims.bookW);
    const H = Math.max(1, dims.bookH);
    const now = performance.now();

    if (st.phase === "idle" && Math.abs(st.hoverAmount - st.hoverTarget) > 0.005) {
      st.hoverAmount = lerp(st.hoverAmount, st.hoverTarget, 0.22);
      if (Math.abs(st.hoverAmount - st.hoverTarget) <= 0.005) {
        st.hoverAmount = st.hoverTarget;
        if (st.hoverAmount === 0) {
          setActiveCurlState((prev) => (prev.active ? { ...prev, active: false } : prev));
        }
      }
      st.needsRender = true;
    }

    let finishIdle = false;
    if (st.phase === "animating-auto") {
      const rawT = clamp((now - st.animStartTime) / st.animDuration, 0, 1);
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
        commitTurn(st.flipDir);
        st.phase = "idle";
        finishIdle = true;
      }
    } else if (
      st.phase === "animating-commit" ||
      st.phase === "animating-cancel"
    ) {
      const rawT = clamp((now - st.animStartTime) / st.animDuration, 0, 1);
      const eased = easeOutCubic(rawT);
      const arcLift = Math.sin(eased * Math.PI) * H * 0.04;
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
          commitTurn(st.flipDir);
        }
        st.phase = "idle";
        finishIdle = true;
      }
    }

    if (finishIdle) {
      applyGeometryToDomAndCanvas(null);
      setActiveCurlState((prev) => (prev.active ? { ...prev, active: false } : prev));
    } else if (st.phase !== "idle") {
      const geom = computePageCurl({
        bookWidth: W,
        bookHeight: H,
        pointer: st.pointer,
        flipEdge: st.flipEdge,
        cornerY: st.cornerY,
        layoutMode: effectiveLayout,
      });
      applyGeometryToDomAndCanvas(geom);
    } else if (st.hoverAmount > 0.01) {
      const peekDx = Math.min(36, W * 0.06) * st.hoverAmount;
      const peekDy = Math.min(26, H * 0.045) * st.hoverAmount;
      const ptr: Vec2 = {
        x: st.hoverEdge === "right" ? W - peekDx : peekDx,
        y: st.hoverCornerY === "bottom" ? H - peekDy : peekDy,
      };
      const geom = computePageCurl({
        bookWidth: W,
        bookHeight: H,
        pointer: ptr,
        flipEdge: st.hoverEdge,
        cornerY: st.hoverCornerY,
        layoutMode: effectiveLayout,
      });
      applyGeometryToDomAndCanvas(geom);
    } else {
      applyGeometryToDomAndCanvas(null);
    }

    st.needsRender = false;
    const keepRunning =
      st.phase !== "idle" ||
      Math.abs(st.hoverAmount - st.hoverTarget) > 0.005 ||
      st.needsRender;
    if (keepRunning) {
      scheduleRender();
    }
  }, [
    applyGeometryToDomAndCanvas,
    commitTurn,
    dims.bookH,
    dims.bookW,
    effectiveLayout,
    scheduleRender,
  ]);

  loopRef.current = runFrame;

  useEffect(() => {
    unmountedRef.current = false;
    return () => {
      unmountedRef.current = true;
      if (rafIdRef.current !== null) {
        cancelAnimationFrame(rafIdRef.current);
        rafIdRef.current = null;
      }
    };
  }, []);

  // Re-apply latest geometry immediately after activeCurlState mounts the DOM layers
  useLayoutEffect(() => {
    if (activeCurlState.active) {
      scheduleRender();
    }
  }, [activeCurlState.active, scheduleRender]);

  // ── Pointer Handlers ──
  const clientToBook = useCallback((clientX: number, clientY: number): Vec2 => {
    const el = bookRef.current;
    if (!el) return { x: 0, y: 0 };
    const rect = el.getBoundingClientRect();
    return { x: clientX - rect.left, y: clientY - rect.top };
  }, []);

  const onPointerDown = useCallback(
    (e: React.PointerEvent<HTMLDivElement>) => {
      if (e.button !== 0 && e.pointerType === "mouse") return;
      const st = animRef.current;
      if (st.phase !== "idle") return;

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
      st.soundPlayed = false;
      st.cornerY = selectVerticalCorner(bPt.y, Math.max(1, dims.bookH));

      e.currentTarget.setPointerCapture(e.pointerId);
    },
    [clientToBook, dims.bookH],
  );

  const onPointerMove = useCallback(
    (e: React.PointerEvent<HTMLDivElement>) => {
      const st = animRef.current;
      const W = Math.max(1, dims.bookW);
      const H = Math.max(1, dims.bookH);
      const bPt = clientToBook(e.clientX, e.clientY);

      // Desktop corner-peek hover invitation
      if (st.pointerId === -1 && st.phase === "idle") {
        if (e.pointerType === "mouse" && !reducedMotion) {
          const bandX = Math.min(100, W * 0.18);
          const bandY = Math.min(100, H * 0.22);
          const nearRight = bPt.x >= W - bandX && bPt.x <= W + 8;
          const nearLeft = isDouble && bPt.x <= bandX && bPt.x >= -8;
          const nearBottom = bPt.y >= H - bandY && bPt.y <= H + 8;
          const nearTop = bPt.y <= bandY && bPt.y >= -8;

          let nextHover = 0;
          if ((nearRight || nearLeft) && (nearBottom || nearTop)) {
            const edge: FlipEdge = nearRight ? "right" : "left";
            const dir: "next" | "prev" = edge === "right" ? "next" : "prev";
            if (canTurnInChapter(dir)) {
              st.hoverEdge = edge;
              st.hoverCornerY = nearTop ? "top" : "bottom";
              nextHover = 1;
              if (!activeCurlState.active) {
                setActiveCurlState({
                  active: true,
                  flipDir: dir,
                  flipEdge: edge,
                  isSingleBackwardUnroll: false,
                  basePage: st.internalPage,
                });
              }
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

        const dir: "next" | "prev" = dx < 0 ? "next" : "prev";
        if (!canTurnInChapter(dir)) return;

        const singleBack = !isDouble && dir === "prev";
        const flipEdge: FlipEdge = singleBack
          ? "right"
          : dir === "next"
            ? "right"
            : "left";

        st.flipDir = dir;
        st.flipEdge = flipEdge;
        st.isSingleBackwardUnroll = singleBack;
        st.phase = "dragging";

        setActiveCurlState({
          active: true,
          flipDir: dir,
          flipEdge,
          isSingleBackwardUnroll: singleBack,
          basePage: st.internalPage,
        });
      }

      if (st.phase !== "dragging") return;

      let rawX: number;
      if (st.isSingleBackwardUnroll) {
        const prog = clamp(bPt.x / W, 0.005, 0.995);
        rawX = lerp(-W, W, prog);
      } else if (!isDouble) {
        const dragDelta = Math.max(0, st.startClient.x - e.clientX);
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
    [
      activeCurlState.active,
      canTurnInChapter,
      clientToBook,
      dims.bookH,
      dims.bookW,
      isDouble,
      reducedMotion,
      scheduleRender,
    ],
  );

  const finishPointer = useCallback(
    (e: React.PointerEvent<HTMLDivElement>, cancelled: boolean) => {
      const st = animRef.current;
      if (e.pointerId !== st.pointerId) return;
      st.pointerId = -1;

      const W = Math.max(1, dims.bookW);
      const H = Math.max(1, dims.bookH);

      if (!st.movedBeyondSlop && !cancelled) {
        const selection = window.getSelection();
        if (selection && !selection.isCollapsed) return;

        const el = bookRef.current;
        if (el) {
          const rect = el.getBoundingClientRect();
          const relX = (e.clientX - rect.left) / Math.max(1, rect.width);
          if (relX > 0.33 && relX < 0.67) {
            onTapCenter();
            return;
          }
          const dir: "next" | "prev" = relX >= 0.67 ? "next" : "prev";
          const tapCornerY = selectVerticalCorner(e.clientY - rect.top, H);
          triggerAutoFlip(dir, tapCornerY);
        }
        return;
      }

      if (st.phase !== "dragging") {
        // Cross-chapter swipe at first/last page of chapter
        if (!cancelled && st.movedBeyondSlop) {
          const dx = e.clientX - st.startClient.x;
          if (Math.abs(dx) > 48) {
            const dir: "next" | "prev" = dx < 0 ? "next" : "prev";
            if (!canTurnInChapter(dir)) {
              if (dir === "next" && chapterIndex < totalChapters - 1) {
                playPaperTurnSound({ enabled: soundEnabled, intensity: 1.0, paperType: "novel" });
                onNextChapter();
              } else if (dir === "prev" && chapterIndex > 0) {
                playPaperTurnSound({ enabled: soundEnabled, intensity: 1.0, paperType: "novel" });
                onPrevChapter();
              }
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
      const leafWidth = isDouble ? W * 0.5 : W;
      let commit = false;
      let targetX = 0;

      if (st.isSingleBackwardUnroll) {
        const unrollProgress = 1 - geom.progress;
        commit =
          !cancelled &&
          (unrollProgress >= 0.3 || (st.velocityX >= 420 && unrollProgress >= 0.04));
        targetX = commit ? W - 0.5 : -W;
      } else {
        commit =
          !cancelled && shouldCommitFlip(geom.progress, st.velocityX, st.flipEdge);
        if (isDouble) {
          targetX = commit
            ? st.flipEdge === "right"
              ? 0.5
              : W - 0.5
            : st.flipEdge === "right"
              ? W - 0.5
              : 0.5;
        } else {
          targetX = commit ? -W : W - 0.5;
        }
      }

      st.phase = commit ? "animating-commit" : "animating-cancel";
      st.animStartTime = performance.now();
      st.animFrom = { ...st.pointer };
      st.animTo = { x: targetX, y: restY };
      st.animDuration = computeSettleDuration(
        Math.abs(targetX - st.pointer.x),
        leafWidth,
        st.velocityX,
      );

      if (commit && !st.soundPlayed) {
        st.soundPlayed = true;
        const intensity = clamp(0.85 + Math.abs(st.velocityX) / 2200, 0.75, 1.35);
        playPaperTurnSound({
          enabled: soundEnabled,
          intensity,
          paperType: "novel",
        });
      }

      scheduleRender();
    },
    [
      canTurnInChapter,
      chapterIndex,
      dims.bookH,
      dims.bookW,
      effectiveLayout,
      isDouble,
      onNextChapter,
      onPrevChapter,
      onTapCenter,
      scheduleRender,
      soundEnabled,
      totalChapters,
      triggerAutoFlip,
    ],
  );

  const onPointerLeave = useCallback(() => {
    const st = animRef.current;
    if (st.phase === "idle" && st.hoverTarget !== 0) {
      st.hoverTarget = 0;
      scheduleRender();
    }
  }, [scheduleRender]);

  // Keyboard navigation with smooth animated curl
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
        triggerAutoFlip("next", "bottom");
      } else if (e.key === "ArrowLeft") {
        e.preventDefault();
        triggerAutoFlip("prev", "bottom");
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [triggerAutoFlip]);

  // Determine which page numbers belong to each layer during curl
  const base = activeCurlState.active ? activeCurlState.basePage : internalPage;
  const turningRight = activeCurlState.flipEdge === "right";

  // Double-page slots:
  // Forward (right -> left): static left = base, front right = base+1, back = base+2, revealed right = base+3
  // Backward (left -> right): static right = base+1, front left = base, back = base-1, revealed left = base-2
  const doubleStaticLeft = turningRight ? base : base - 2;
  const doubleStaticRight = turningRight ? base + 3 : base + 1;
  const doubleFrontPage = turningRight ? base + 1 : base;
  const doubleBackPage = turningRight ? base + 2 : base - 1;
  const doubleRevealedPage = turningRight ? base + 3 : base - 2;

  // Single-page slots:
  const singleFrontPage = activeCurlState.isSingleBackwardUnroll
    ? Math.max(0, base - 1)
    : base;
  const singleUnderPage = activeCurlState.isSingleBackwardUnroll
    ? base
    : Math.min(totalPages - 1, base + 1);

  const sharedSlotProps = {
    totalPages,
    chapterTitle,
    colW,
    contentH,
    padX,
    padTop,
    padBottom,
    paperBg: palette.paperBg,
    mutedHex: palette.mutedHex,
    typographyStyle,
    renderChapterBody,
  };

  return (
    <div
      ref={outerRef}
      className="relative flex flex-1 items-center justify-center overflow-hidden select-none"
      style={{
        backgroundColor: isDouble ? palette.deskBg : palette.paperBg,
      }}
    >
      {/* Hidden offscreen column measurer for exact totalPages calculation */}
      <div
        aria-hidden="true"
        className="pointer-events-none fixed left-[-99999px] top-0 opacity-0"
        style={{ width: `${colW}px`, height: `${contentH}px`, overflow: "hidden" }}
      >
        <div
          ref={measureFlowRef}
          style={{
            ...typographyStyle,
            height: `${contentH}px`,
            columnWidth: `${colW}px`,
            columnGap: `${COLUMN_GAP}px`,
            columnFill: "auto",
            width: `${colW}px`,
          }}
        >
          {renderChapterBody()}
        </div>
      </div>

      {/* Physical Book Container */}
      <div
        ref={bookRef}
        className="relative overflow-hidden cursor-grab active:cursor-grabbing"
        style={{
          width: `${dims.bookW}px`,
          height: `${dims.bookH}px`,
          touchAction: "none",
          backgroundColor: palette.paperBg,
          borderRadius: isDouble ? "6px" : "0px",
          boxShadow: isDouble
            ? palette.isDark
              ? "0 18px 50px rgba(0,0,0,0.72), 0 0 0 1px rgba(255,255,255,0.06)"
              : "0 16px 46px rgba(0,0,0,0.22), 0 2px 6px rgba(0,0,0,0.12)"
            : "none",
        }}
        onPointerDown={onPointerDown}
        onPointerMove={onPointerMove}
        onPointerUp={(e) => finishPointer(e, false)}
        onPointerCancel={(e) => finishPointer(e, true)}
        onPointerLeave={onPointerLeave}
      >
        {isDouble ? (
          <>
            {/* Resting or active Double-Page Book */}
            {!activeCurlState.active ? (
              <div className="absolute inset-0 flex">
                <div className="h-full w-1/2 overflow-hidden">
                  <PageLeafSlot {...sharedSlotProps} pageNum={internalPage} />
                </div>
                <div className="h-full w-1/2 overflow-hidden">
                  <PageLeafSlot
                    {...sharedSlotProps}
                    pageNum={internalPage + 1 < totalPages ? internalPage + 1 : null}
                  />
                </div>
              </div>
            ) : (
              <>
                {/* 1) Static opposite leaf */}
                <div
                  className={`absolute top-0 bottom-0 w-1/2 overflow-hidden ${
                    turningRight ? "left-0" : "right-0"
                  }`}
                >
                  <PageLeafSlot
                    {...sharedSlotProps}
                    pageNum={turningRight ? doubleStaticLeft : doubleStaticRight}
                  />
                </div>

                {/* 2) Region C: Revealed next/prev page underneath turning leaf */}
                <div
                  ref={layerCRef}
                  className="pointer-events-none absolute inset-0"
                  style={{ clipPath: "inset(100%)" }}
                >
                  <div
                    className={`absolute top-0 bottom-0 w-1/2 overflow-hidden ${
                      turningRight ? "right-0" : "left-0"
                    }`}
                  >
                    <PageLeafSlot
                      {...sharedSlotProps}
                      pageNum={
                        doubleRevealedPage >= 0 && doubleRevealedPage < totalPages
                          ? doubleRevealedPage
                          : null
                      }
                    />
                  </div>
                </div>

                {/* 3) Region A: Unfolded front of turning leaf */}
                <div
                  ref={layerARef}
                  className="pointer-events-none absolute inset-0"
                >
                  <div
                    className={`absolute top-0 bottom-0 w-1/2 overflow-hidden ${
                      turningRight ? "right-0" : "left-0"
                    }`}
                  >
                    <PageLeafSlot
                      {...sharedSlotProps}
                      pageNum={
                        doubleFrontPage >= 0 && doubleFrontPage < totalPages
                          ? doubleFrontPage
                          : null
                      }
                    />
                  </div>
                </div>

                {/* 4) Region B: Curled reverse side — upright readable real next/prev page! */}
                <div
                  ref={layerBClipRef}
                  className="pointer-events-none absolute inset-0"
                  style={{ clipPath: "inset(100%)" }}
                >
                  <div
                    ref={layerBReflectRef}
                    className="absolute inset-0"
                    style={{ transformOrigin: "0 0" }}
                  >
                    <div
                      className={`absolute top-0 bottom-0 w-1/2 overflow-hidden ${
                        turningRight ? "right-0" : "left-0"
                      }`}
                    >
                      <PageLeafSlot
                        {...sharedSlotProps}
                        paperBg={palette.backPaperBg}
                        pageNum={
                          doubleBackPage >= 0 && doubleBackPage < totalPages
                            ? doubleBackPage
                            : null
                        }
                        mirrorX={true}
                      />
                    </div>
                  </div>
                </div>
              </>
            )}
          </>
        ) : (
          <>
            {/* Single-Page Novel Curl */}
            {!activeCurlState.active ? (
              <div className="absolute inset-0">
                <PageLeafSlot {...sharedSlotProps} pageNum={internalPage} />
              </div>
            ) : (
              <>
                {/* 1) Region C: Revealed page underneath */}
                <div
                  ref={layerCRef}
                  className="pointer-events-none absolute inset-0"
                  style={{ clipPath: "inset(100%)" }}
                >
                  <PageLeafSlot {...sharedSlotProps} pageNum={singleUnderPage} />
                </div>

                {/* 2) Region A: Unfolded front page */}
                <div
                  ref={layerARef}
                  className="pointer-events-none absolute inset-0"
                >
                  <PageLeafSlot {...sharedSlotProps} pageNum={singleFrontPage} />
                </div>

                {/* 3) Region B: Curled paper back with warm stock + translucent ink bleed-through */}
                <div
                  ref={layerBClipRef}
                  className="pointer-events-none absolute inset-0"
                  style={{
                    clipPath: "inset(100%)",
                    backgroundColor: palette.backPaperBg,
                  }}
                >
                  <div
                    ref={layerBReflectRef}
                    className="absolute inset-0"
                    style={{ transformOrigin: "0 0" }}
                  >
                    <PageLeafSlot
                      {...sharedSlotProps}
                      paperBg={palette.backPaperBg}
                      pageNum={singleFrontPage}
                      bodyOpacity={palette.isDark ? 0.16 : 0.22}
                    />
                  </div>
                </div>
              </>
            )}
          </>
        )}

        {/* Synchronized 3D Optical Shadows, Specular Highlights & Spine Gutter Overlay */}
        <canvas
          ref={lightingCanvasRef}
          className="pointer-events-none absolute inset-0 h-full w-full"
        />
      </div>
    </div>
  );
}
