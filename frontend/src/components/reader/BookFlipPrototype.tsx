"use client";

/**
 * BookFlipPrototype — Interactive playground for the super-realistic 3D Bezier page-curl engine.
 */

import { useState } from "react";
import RealisticBookView from "@/components/reader/RealisticBookView";

export interface BookFlipPrototypeProps {
  pages: string[];
  direction?: "ltr" | "rtl";
}

export default function BookFlipPrototype({
  pages,
  direction: initialDirection = "ltr",
}: BookFlipPrototypeProps) {
  const [currentPage, setCurrentPage] = useState(0);
  const [mode, setMode] = useState<"single" | "double">("double");
  const [direction, setDirection] = useState<"ltr" | "rtl">(initialDirection);
  const [coverAlone, setCoverAlone] = useState(true);
  const [soundEnabled, setSoundEnabled] = useState(true);
  const [theme, setTheme] = useState<"night" | "day">("day");

  return (
    <div className="flex w-full flex-col gap-4 p-4">
      <div className="flex flex-wrap items-center justify-between gap-3 rounded-2xl border border-white/10 bg-zinc-900/60 px-4 py-3">
        <div className="text-sm font-medium text-white/90">
          Super-Realistic 3D Page Curl Sandbox
        </div>
        <div className="flex flex-wrap items-center gap-2 text-xs text-white/80">
          <span className="rounded-full bg-white/10 px-2.5 py-1 font-mono">
            {currentPage + 1} / {pages.length}
          </span>
          <button
            className="rounded-lg bg-white/10 px-2.5 py-1 hover:bg-white/20"
            onClick={() => setMode((m) => (m === "single" ? "double" : "single"))}
          >
            {mode === "double" ? "双页摊开" : "单页卷曲"}
          </button>
          <button
            className="rounded-lg bg-white/10 px-2.5 py-1 hover:bg-white/20"
            onClick={() => setDirection((d) => (d === "ltr" ? "rtl" : "ltr"))}
          >
            {direction.toUpperCase()}
          </button>
          <button
            className="rounded-lg bg-white/10 px-2.5 py-1 hover:bg-white/20"
            onClick={() => setCoverAlone((v) => !v)}
          >
            封面单独: {coverAlone ? "开" : "关"}
          </button>
          <button
            className="rounded-lg bg-white/10 px-2.5 py-1 hover:bg-white/20"
            onClick={() => setSoundEnabled((v) => !v)}
          >
            音效: {soundEnabled ? "开" : "关"}
          </button>
          <button
            className="rounded-lg bg-white/10 px-2.5 py-1 hover:bg-white/20"
            onClick={() => setTheme((t) => (t === "day" ? "night" : "day"))}
          >
            {theme === "day" ? "纸质日间" : "暗夜"}
          </button>
        </div>
      </div>

      <div className="relative mx-auto h-[78vh] w-full max-w-6xl overflow-hidden rounded-2xl border border-white/10 bg-zinc-950/90">
        <RealisticBookView
          pages={pages}
          currentPage={currentPage}
          totalPages={pages.length}
          direction={direction}
          readerTheme={theme}
          mode={mode}
          doubleCoverAlone={coverAlone}
          doublePageNoGap={true}
          soundEnabled={soundEnabled}
          onPageChange={setCurrentPage}
        />
      </div>
    </div>
  );
}
