import { useEffect, useRef, useState } from "react";
import { getDocument, GlobalWorkerOptions, type PDFDocumentProxy, type RenderTask } from "pdfjs-dist";
import pdfWorker from "pdfjs-dist/build/pdf.worker.min.mjs?url";
import type { ReaderPage } from "./book-reader";

GlobalWorkerOptions.workerSrc = pdfWorker;

export async function openPdf(data: Uint8Array, signal: AbortSignal) {
  const task = getDocument({ data, useWasm: false, isEvalSupported: false });
  const abort = () => { void task.destroy(); };
  signal.addEventListener("abort", abort, { once: true });
  try {
    const pdf = await task.promise;
    return {
      pages: Array.from({ length: Math.min(pdf.numPages, 10000) }, (_, index): ReaderPage => ({ pdf, number: index + 1 })),
      dispose: () => {
        signal.removeEventListener("abort", abort);
        void task.destroy();
      },
    };
  } catch (error) {
    signal.removeEventListener("abort", abort);
    if (!signal.aborted) void task.destroy();
    throw error;
  }
}

export function PdfPage({ document, number }: { document: PDFDocumentProxy; number: number }) {
  const canvas = useRef<HTMLCanvasElement>(null);
  const [error, setError] = useState("");
  useEffect(() => {
    let task: RenderTask | undefined;
    let disposed = false;
    const target = canvas.current;
    setError("");
    void document.getPage(number).then(async (page) => {
      if (disposed || !target) return;
      const initial = page.getViewport({ scale: 1 });
      const width = Math.max(300, Math.min(target.parentElement?.clientWidth || 800, 1050));
      const scale = Math.min(width / initial.width * Math.min(window.devicePixelRatio, 2), 2.5);
      const viewport = page.getViewport({ scale });
      target.width = Math.ceil(viewport.width);
      target.height = Math.ceil(viewport.height);
      task = page.render({ canvas: target, viewport });
      await task.promise;
    }).catch(() => {
      if (!disposed) setError("无法渲染此 PDF 页面");
    });
    return () => { disposed = true; task?.cancel(); };
  }, [document, number]);

  return <>{error && <p className="error reading-notice" role="alert">{error}</p>}<canvas ref={canvas} className="pdf-page" aria-label={`第 ${number} 页`} /></>;
}
