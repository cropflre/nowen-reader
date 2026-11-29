"use client";

import { useCallback, useEffect, useRef } from "react";
import { beaconReadingActivity, recordReadingActivity, type ReadingActivityPayload } from "@/api/reading";

interface ReadingActivityOptions {
  comicId: string;
  enabled: boolean;
  page: number;
  totalPages: number;
  positionRatio?: number;
  trackProgress?: boolean;
}

interface ActiveReadingSession {
  comicId: string;
  clientSessionId: string;
  page: number;
  totalPages: number;
  positionRatio?: number;
  activeSeconds: number;
  sequence: number;
  trackProgress: boolean;
  finalized: boolean;
}

function normalizePositionRatio(ratio?: number): number | undefined {
  if (typeof ratio !== "number" || !Number.isFinite(ratio)) return undefined;
  return Math.max(0, Math.min(1, ratio));
}

function createClientSessionId(): string {
  if (typeof crypto !== "undefined" && typeof crypto.randomUUID === "function") {
    return crypto.randomUUID();
  }
  return `web-${Date.now()}-${Math.random().toString(36).slice(2)}`;
}

function buildPayload(session: ActiveReadingSession, finalize: boolean): ReadingActivityPayload {
  session.sequence += 1;
  return {
    clientSessionId: session.clientSessionId,
    page: session.page,
    totalPages: session.totalPages,
    ...(typeof session.positionRatio === "number"
      ? { positionRatio: session.positionRatio }
      : {}),
    activeSeconds: session.activeSeconds,
    sequence: session.sequence,
    finalize,
    trackProgress: session.trackProgress,
  };
}

export function useReadingActivity({
  comicId,
  enabled,
  page,
  totalPages,
  positionRatio,
  trackProgress = true,
}: ReadingActivityOptions) {
  const hasPages = totalPages > 0;
  const normalizedRatio = normalizePositionRatio(positionRatio);
  const sessionRef = useRef<ActiveReadingSession | null>(null);
  const prevComicIdRef = useRef<string>(comicId);
  const latestRatioRef = useRef<number | undefined>(normalizedRatio);
  const debounceTimerRef = useRef<number | null>(null);
  const lastFlushedPageRef = useRef<number>(-1);
  const lastFlushedTotalPagesRef = useRef<number>(-1);
  const lastFlushedTrackProgressRef = useRef<boolean>(trackProgress);
  const lastFlushedRatioRef = useRef<number | null>(null);

  if (prevComicIdRef.current !== comicId) {
    prevComicIdRef.current = comicId;
    latestRatioRef.current = normalizedRatio;
  } else if (positionRatio !== undefined) {
    latestRatioRef.current = normalizedRatio;
  }

  const session = sessionRef.current;
  if (session?.comicId === comicId) {
    session.page = page;
    session.totalPages = totalPages;
    if (positionRatio !== undefined) {
      session.positionRatio = normalizedRatio;
    }
    session.trackProgress = trackProgress;
  }

  const clearPendingFlush = useCallback(() => {
    if (debounceTimerRef.current !== null) {
      window.clearTimeout(debounceTimerRef.current);
      debounceTimerRef.current = null;
    }
  }, []);

  const flush = useCallback(async (finalize = false) => {
    clearPendingFlush();
    const current = sessionRef.current;
    if (!current || current.finalized) return;
    try {
      await recordReadingActivity(current.comicId, buildPayload(current, finalize));
      lastFlushedPageRef.current = current.page;
      lastFlushedTotalPagesRef.current = current.totalPages;
      lastFlushedTrackProgressRef.current = current.trackProgress;
      lastFlushedRatioRef.current = current.positionRatio ?? null;
      if (finalize) current.finalized = true;
    } catch {
      // A later heartbeat or the unload beacon will retry the cumulative state.
    }
  }, [clearPendingFlush]);

  const scheduleDebouncedFlush = useCallback(() => {
    clearPendingFlush();
    debounceTimerRef.current = window.setTimeout(() => {
      debounceTimerRef.current = null;
      void flush();
    }, 600);
  }, [clearPendingFlush, flush]);

  useEffect(() => {
    if (!enabled || !comicId || !hasPages) return;

    const current: ActiveReadingSession = {
      comicId,
      clientSessionId: createClientSessionId(),
      page,
      totalPages,
      positionRatio: latestRatioRef.current,
      activeSeconds: 0,
      sequence: 0,
      trackProgress,
      finalized: false,
    };
    sessionRef.current = current;
    lastFlushedPageRef.current = current.page;
    lastFlushedTotalPagesRef.current = current.totalPages;
    lastFlushedTrackProgressRef.current = current.trackProgress;
    lastFlushedRatioRef.current = current.positionRatio ?? null;

    void flush();
    const activeTimer = window.setInterval(() => {
      if (document.visibilityState === "visible") current.activeSeconds += 1;
    }, 1000);
    const heartbeatTimer = window.setInterval(() => { void flush(); }, 15_000);
    const handleVisibility = () => {
      if (document.visibilityState === "hidden") void flush();
    };
    const handleBeforeUnload = () => {
      if (current.finalized) return;
      beaconReadingActivity(current.comicId, buildPayload(current, true));
    };

    document.addEventListener("visibilitychange", handleVisibility);
    window.addEventListener("beforeunload", handleBeforeUnload);
    return () => {
      clearPendingFlush();
      window.clearInterval(activeTimer);
      window.clearInterval(heartbeatTimer);
      document.removeEventListener("visibilitychange", handleVisibility);
      window.removeEventListener("beforeunload", handleBeforeUnload);
      if (!current.finalized) {
        const payload = buildPayload(current, true);
        if (!beaconReadingActivity(current.comicId, payload)) {
          void recordReadingActivity(current.comicId, payload);
        }
      }
      if (sessionRef.current === current) sessionRef.current = null;
    };
  }, [comicId, enabled, flush, hasPages, clearPendingFlush]);

  useEffect(() => {
    const current = sessionRef.current;
    if (!enabled || !current || current.finalized) return;
    const ratioChanged =
      typeof normalizedRatio === "number" &&
      (lastFlushedRatioRef.current === null ||
        Math.abs(normalizedRatio - lastFlushedRatioRef.current) >= 0.01);
    const pageChanged =
      page !== lastFlushedPageRef.current ||
      totalPages !== lastFlushedTotalPagesRef.current ||
      trackProgress !== lastFlushedTrackProgressRef.current;
    if (!ratioChanged && !pageChanged) return;
    scheduleDebouncedFlush();
  }, [enabled, scheduleDebouncedFlush, page, totalPages, trackProgress, normalizedRatio]);

  const updatePositionRatio = useCallback(
    (ratio: number | undefined) => {
      const normalized = normalizePositionRatio(ratio);
      latestRatioRef.current = normalized;
      const current = sessionRef.current;
      if (!current || current.finalized) return;
      current.positionRatio = normalized;
      if (
        typeof normalized === "number" &&
        (lastFlushedRatioRef.current === null ||
          Math.abs(normalized - lastFlushedRatioRef.current) >= 0.01)
      ) {
        scheduleDebouncedFlush();
      }
    },
    [scheduleDebouncedFlush]
  );

  const finish = useCallback(() => flush(true), [flush]);
  const flushNow = useCallback(() => flush(false), [flush]);
  return { finish, flush: flushNow, updatePositionRatio };
}
