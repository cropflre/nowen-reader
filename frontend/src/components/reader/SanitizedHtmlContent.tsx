"use client";

import { useLayoutEffect, useRef } from "react";
import { safeSetHTML, trySafeSetHTMLSync } from "@/lib/sanitize-html";

interface SanitizedHtmlContentProps {
  html: string;
  className?: string;
  /** Called once sanitized HTML has been committed to the DOM (sync or async). */
  onRendered?: () => void;
}

/**
 * Renders untrusted EPUB/MOBI HTML safely via the native Sanitizer API
 * with a code-split DOMPurify fallback.
 */
export default function SanitizedHtmlContent({
  html,
  className,
  onRendered,
}: SanitizedHtmlContentProps) {
  const containerRef = useRef<HTMLDivElement>(null);
  const onRenderedRef = useRef(onRendered);
  onRenderedRef.current = onRendered;

  useLayoutEffect(() => {
    const el = containerRef.current;
    if (!el) return;

    if (trySafeSetHTMLSync(el, html)) {
      onRenderedRef.current?.();
      return;
    }

    let cancelled = false;
    void safeSetHTML(el, html)
      .then(() => {
        if (!cancelled && containerRef.current === el) {
          onRenderedRef.current?.();
        }
      })
      .catch(() => {
        if (!cancelled && containerRef.current === el) {
          el.textContent = "";
          onRenderedRef.current?.();
        }
      });

    return () => {
      cancelled = true;
    };
  }, [html]);

  return <div ref={containerRef} className={className} />;
}
