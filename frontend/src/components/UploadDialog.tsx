"use client";

import { useState, useEffect, useCallback, useMemo, useRef } from "react";
import {
  Upload,
  X,
  FileArchive,
  FileText,
  File,
  CheckCircle,
  XCircle,
  Loader2,
  CloudUpload,
  Trash2,
} from "lucide-react";
import { uploadComics, type UploadFileResult } from "@/api/comics";
import { fetchAccessibleLibraries, scanManagedLibrary, type Library } from "@/api/libraries";
import ModalDialog from "@/components/ModalDialog";
import { useLocale } from "@/lib/i18n";

// ============================================================
// Types
// ============================================================

interface QueueItem {
  id: string;
  file: File;
  status: "waiting" | "uploading" | "success" | "failed";
  error?: string;
  errorType?: "validation" | "upload";
}

interface UploadDialogProps {
  open: boolean;
  onClose: () => void;
  contentType?: "comic" | "novel";
  defaultLibraryId?: string;
  onUploaded?: () => void;
}

// ============================================================
// Helpers
// ============================================================

function formatFileSize(bytes: number): string {
  if (bytes >= 1024 * 1024 * 1024) return (bytes / (1024 * 1024 * 1024)).toFixed(1) + " GB";
  if (bytes >= 1024 * 1024) return (bytes / (1024 * 1024)).toFixed(1) + " MB";
  if (bytes >= 1024) return (bytes / 1024).toFixed(1) + " KB";
  return bytes + " B";
}

type LibraryType = Library["type"];

const EXTENSIONS_BY_LIBRARY_TYPE: Record<LibraryType, string[]> = {
  comic: [".zip", ".cbz", ".cbr", ".rar", ".7z", ".cb7", ".pdf", ".azw3"],
  novel: [".txt", ".epub", ".mobi", ".azw3", ".html", ".htm", ".pdf"],
  mixed: [".zip", ".cbz", ".cbr", ".rar", ".7z", ".cb7", ".pdf", ".azw3", ".txt", ".epub", ".mobi", ".html", ".htm"],
};

const UPLOAD_COPY: Record<LibraryType, { title: string; hint: string; label: string; switchHint: string }> = {
  comic: {
    title: "上传漫画",
    hint: "支持 zip、cbz、cbr、rar、7z、pdf 等格式",
    label: "漫画书库",
    switchHint: "请切换到小说书库或混合书库。",
  },
  novel: {
    title: "上传小说",
    hint: "支持 txt、epub、mobi、html、pdf 等格式",
    label: "小说书库",
    switchHint: "请切换到漫画书库或混合书库。",
  },
  mixed: {
    title: "上传文件",
    hint: "支持漫画和小说格式",
    label: "混合书库",
    switchHint: "请选择受支持的漫画或小说格式。",
  },
};

function fileExtension(name: string): string {
  const ext = name.includes(".") ? name.slice(name.lastIndexOf(".")).toLowerCase() : "";
  return ext;
}

function getInvalidFileMessage(file: File, libraryType: LibraryType): string | undefined {
  const ext = fileExtension(file.name);
  if (EXTENSIONS_BY_LIBRARY_TYPE[libraryType].includes(ext)) return undefined;
  const shownExt = ext || "无扩展名文件";
  const copy = UPLOAD_COPY[libraryType];
  return `当前选择的是${copy.label}，不支持 ${shownExt}，${copy.switchHint}`;
}

function fileIcon(name: string) {
  const ext = name.split(".").pop()?.toLowerCase() ?? "";
  if (["zip", "cbz", "cbr", "rar", "7z", "cb7"].includes(ext)) return <FileArchive className="h-4 w-4 text-amber-500" />;
  if (["pdf", "epub", "mobi", "azw3", "txt", "html", "htm"].includes(ext)) return <FileText className="h-4 w-4 text-blue-500" />;
  return <File className="h-4 w-4 text-muted" />;
}

let nextId = 0;
function makeId() {
  return `q-${++nextId}-${Date.now()}`;
}

// ============================================================
// Component
// ============================================================

export default function UploadDialog({
  open,
  onClose,
  contentType = "comic",
  defaultLibraryId = "",
  onUploaded,
}: UploadDialogProps) {
  const { locale } = useLocale();
  const [libraries, setLibraries] = useState<Library[]>([]);
  const [selectedLibraryId, setSelectedLibraryId] = useState(defaultLibraryId);
  const [queue, setQueue] = useState<QueueItem[]>([]);
  const [dragActive, setDragActive] = useState(false);
  const [uploading, setUploading] = useState(false);
  const [scanWarning, setScanWarning] = useState("");
  const fileInputRef = useRef<HTMLInputElement>(null);
  const dropRef = useRef<HTMLDivElement>(null);

  // Sync default when opened
  useEffect(() => {
    if (open) {
      setSelectedLibraryId(defaultLibraryId);
      setQueue([]);
      setUploading(false);
      setScanWarning("");
    }
  }, [open, defaultLibraryId]);

  // Load libraries
  useEffect(() => {
    if (open) {
      fetchAccessibleLibraries().then(setLibraries).catch(() => {});
    }
  }, [open]);

  // Upload can target any manageable library; the selected library type controls file validation.
  const uploadableLibs = useMemo(
    () => libraries.filter((lib) => lib.enabled && lib.canManage),
    [libraries]
  );

  const selectedLibrary = useMemo(
    () => libraries.find((lib) => lib.id === selectedLibraryId),
    [libraries, selectedLibraryId]
  );
  const effectiveLibraryType: LibraryType = selectedLibrary?.type ?? contentType;
  const uploadCategory: "comic" | "novel" =
    effectiveLibraryType === "novel" ? "novel" : contentType;
  const uploadCopy = UPLOAD_COPY[effectiveLibraryType];
  const acceptValue = EXTENSIONS_BY_LIBRARY_TYPE[effectiveLibraryType].join(",");

  // Auto-select first library if none is selected
  useEffect(() => {
    if (open && uploadableLibs.length > 0 && (!selectedLibraryId || !uploadableLibs.some((lib) => lib.id === selectedLibraryId))) {
      setSelectedLibraryId(uploadableLibs[0].id);
    }
  }, [open, uploadableLibs, selectedLibraryId]);

  // Re-check locally blocked files when the selected library type changes.
  useEffect(() => {
    setQueue((prev) =>
      prev.map((item) => {
        if (item.status !== "failed" || item.errorType !== "validation") return item;
        const error = getInvalidFileMessage(item.file, effectiveLibraryType);
        return error
          ? { ...item, error }
          : { ...item, status: "waiting" as const, error: undefined, errorType: undefined };
      })
    );
  }, [effectiveLibraryType]);

  // Add files to queue
  const addFiles = useCallback((files: FileList | File[]) => {
    const items: QueueItem[] = Array.from(files).map((file) => {
      const error = getInvalidFileMessage(file, effectiveLibraryType);
      return {
        id: makeId(),
        file,
        status: error ? "failed" as const : "waiting" as const,
        error,
        errorType: error ? "validation" as const : undefined,
      };
    });
    setQueue((prev) => [...prev, ...items]);
  }, [effectiveLibraryType]);

  // Drag handlers
  const handleDragEnter = useCallback((e: React.DragEvent) => {
    e.preventDefault();
    e.stopPropagation();
    setDragActive(true);
  }, []);

  const handleDragLeave = useCallback((e: React.DragEvent) => {
    e.preventDefault();
    e.stopPropagation();
    // Only deactivate if leaving the dropzone entirely
    if (dropRef.current && !dropRef.current.contains(e.relatedTarget as Node)) {
      setDragActive(false);
    }
  }, []);

  const handleDragOver = useCallback((e: React.DragEvent) => {
    e.preventDefault();
    e.stopPropagation();
  }, []);

  const handleDrop = useCallback(
    (e: React.DragEvent) => {
      e.preventDefault();
      e.stopPropagation();
      setDragActive(false);
      if (e.dataTransfer.files.length > 0) {
        addFiles(e.dataTransfer.files);
      }
    },
    [addFiles]
  );

  // Remove from queue
  const removeFromQueue = useCallback((id: string) => {
    setQueue((prev) => prev.filter((item) => item.id !== id));
  }, []);

  // Upload all
  const handleUploadAll = useCallback(async () => {
    const pending = queue.filter((item) => item.status === "waiting");
    if (pending.length === 0) return;

    const uploadable = pending.filter((item) => !getInvalidFileMessage(item.file, effectiveLibraryType));
    const blocked = pending.filter((item) => getInvalidFileMessage(item.file, effectiveLibraryType));

    if (blocked.length > 0) {
      const blockedIds = new Set(blocked.map((item) => item.id));
      setQueue((prev) =>
        prev.map((item) =>
          blockedIds.has(item.id)
            ? { ...item, status: "failed" as const, error: getInvalidFileMessage(item.file, effectiveLibraryType), errorType: "validation" as const }
            : item
        )
      );
    }

    if (uploadable.length === 0) return;

    setUploading(true);
    setScanWarning("");

    // Upload all pending files as a single batch
    const files = uploadable.map((item) => item.file);
    const uploadableIds = new Set(uploadable.map((item) => item.id));
    setQueue((prev) =>
      prev.map((item) => (uploadableIds.has(item.id) ? { ...item, status: "uploading" as const, error: undefined, errorType: undefined } : item))
    );

    try {
      const libId = selectedLibraryId || undefined;
      const result = await uploadComics(files, uploadCategory, libId);
      const resultsById = new Map<string, UploadFileResult>();
      uploadable.forEach((item, index) => {
        resultsById.set(item.id, result.results[index] ?? {
          filename: item.file.name,
          success: false,
          error: result.message,
        });
      });

      setQueue((prev) =>
        prev.map((item) => {
          const fileResult = resultsById.get(item.id);
          if (!fileResult) return item;
          return fileResult.success
            ? { ...item, status: "success" as const, error: undefined, errorType: undefined }
            : { ...item, status: "failed" as const, error: fileResult.error || result.message, errorType: "upload" as const };
        })
      );

      if (result.results.some((item) => item.success) || result.successCount > 0) {
        // Scan only the selected library, then refresh the current view.
        try {
          if (libId) await scanManagedLibrary(libId);
        } catch (scanErr) {
          const detail = scanErr instanceof Error ? scanErr.message : "未知错误";
          setScanWarning(`文件已保存，但目标书库扫描失败：${detail}`);
        }
        onUploaded?.();
      }
    } catch (err) {
      setQueue((prev) =>
        prev.map((item) =>
          item.status === "uploading"
            ? { ...item, status: "failed" as const, error: err instanceof Error ? err.message : "上传失败", errorType: "upload" as const }
            : item
        )
      );
    } finally {
      setUploading(false);
    }
  }, [queue, selectedLibraryId, uploadCategory, effectiveLibraryType, onUploaded]);

  // Clear completed
  const clearCompleted = useCallback(() => {
    setQueue((prev) => prev.filter((item) => item.status === "waiting" || item.status === "uploading"));
  }, []);

  // Count
  const successCount = queue.filter((i) => i.status === "success").length;
  const failedCount = queue.filter((i) => i.status === "failed").length;
  const pendingCount = queue.filter((i) => i.status === "waiting").length;
  const uploadingCount = queue.filter((i) => i.status === "uploading").length;
  const allDone = queue.length > 0 && pendingCount === 0 && uploadingCount === 0;

  if (!open) return null;

  return (
    <ModalDialog
      open={open}
      onClose={onClose}
      dismissible={!uploading}
      ariaLabelledBy="upload-dialog-title"
      className="w-[calc(100vw-2rem)] max-w-lg"
    >
      {/* Dialog */}
      <div className="relative z-10 w-full rounded-2xl border border-border/40 bg-card/95 backdrop-blur-xl shadow-2xl transition-all animate-modal-in">
        {/* Header */}
        <div className="flex items-center justify-between border-b border-border/30 px-5 py-4">
          <div>
            <h2 id="upload-dialog-title" className="text-base font-semibold text-foreground text-balance">
              {uploadCopy.title}
            </h2>
            <p className="text-xs text-muted text-pretty">{uploadCopy.hint}</p>
          </div>
          <button
            type="button"
            onClick={onClose}
            disabled={uploading}
            aria-label={locale === "en" ? "Close" : "关闭"}
            className="rounded-lg p-1.5 text-muted hover:text-foreground hover:bg-card-hover transition-colors disabled:opacity-50"
          >
            <X aria-hidden="true" className="h-5 w-5" />
          </button>
        </div>

        <div className="space-y-4 p-5">
          {/* Target selector */}
          {uploadableLibs.length > 0 && (
            <div>
              <label className="text-xs font-medium text-muted">上传到</label>
              <select
                value={selectedLibraryId}
                onChange={(e) => setSelectedLibraryId(e.target.value)}
                disabled={uploading}
                className="mt-1 w-full rounded-xl border border-border/40 bg-background px-3 py-2 text-sm text-foreground focus:border-accent focus:outline-none disabled:opacity-50"
              >
                {uploadableLibs.map((lib) => (
                  <option key={lib.id} value={lib.id}>
                    {lib.name} ({lib.type})
                  </option>
                ))}
              </select>
            </div>
          )}

          {/* Dropzone */}
          <div
            ref={dropRef}
            onDragEnter={handleDragEnter}
            onDragLeave={handleDragLeave}
            onDragOver={handleDragOver}
            onDrop={handleDrop}
            onClick={() => !uploading && fileInputRef.current?.click()}
            className={`flex cursor-pointer flex-col items-center justify-center rounded-xl border-2 border-dashed p-8 transition-all duration-200 ${
              dragActive
                ? "border-accent bg-accent/5 shadow-lg shadow-accent/10 scale-[1.01]"
                : "border-border/40 hover:border-border/60 hover:bg-card-hover"
            }`}
          >
            <CloudUpload
              className={`mb-3 h-10 w-10 transition-transform duration-200 ${
                dragActive ? "text-accent scale-110" : "text-muted"
              }`}
            />
            <p className="text-sm font-medium text-foreground text-balance">
              拖拽文件到这里上传
            </p>
            <p className="mt-1 text-xs text-muted text-pretty">或点击选择文件（支持多选）</p>
            <input
              ref={fileInputRef}
              type="file"
              multiple
              accept={acceptValue}
              onChange={(e) => {
                if (e.target.files) addFiles(e.target.files);
                e.target.value = "";
              }}
              className="hidden"
            />
          </div>

          {/* Queue */}
          {queue.length > 0 && (
            <div className="space-y-2">
              <div className="flex items-center justify-between">
                <span className="text-xs font-medium text-muted">
                  文件队列 ({queue.length})
                </span>
                {(successCount > 0 || failedCount > 0) && (
                  <button
                    onClick={clearCompleted}
                    disabled={uploading}
                    className="text-xs text-muted hover:text-foreground transition-colors disabled:opacity-50"
                  >
                    清除已完成
                  </button>
                )}
              </div>
              <div className="max-h-48 space-y-1.5 overflow-y-auto">
                {queue.map((item) => (
                  <div
                    key={item.id}
                    className={`flex items-center gap-2.5 rounded-lg px-3 py-2 text-sm transition-colors ${
                      item.status === "success"
                        ? "bg-emerald-500/5 border border-emerald-500/20"
                        : item.status === "failed"
                        ? "bg-red-500/5 border border-red-500/20"
                        : item.status === "uploading"
                        ? "bg-accent/5 border border-accent/20"
                        : "bg-background/50 border border-border/20"
                    }`}
                  >
                    {fileIcon(item.file.name)}
                    <div className="min-w-0 flex-1">
                      <div className="truncate text-sm text-foreground">{item.file.name}</div>
                      <div
                        className={`truncate text-[10px] ${item.status === "failed" && item.error ? "text-red-500" : "text-muted"}`}
                        title={item.status === "failed" ? item.error : undefined}
                      >
                        {item.status === "failed" && item.error ? item.error : formatFileSize(item.file.size)}
                      </div>
                    </div>
                    <div className="flex items-center gap-1.5">
                      {item.status === "waiting" && (
                        <span className="text-[10px] text-muted">等待</span>
                      )}
                      {item.status === "uploading" && (
                        <Loader2 className="h-3.5 w-3.5 animate-spin text-accent" />
                      )}
                      {item.status === "success" && (
                        <CheckCircle className="h-3.5 w-3.5 text-emerald-500" />
                      )}
                      {item.status === "failed" && (
                        <span className="text-[10px] text-red-500" title={item.error}>
                          失败
                        </span>
                      )}
                      {(item.status === "waiting" || item.status === "failed") && (
                        <button
                          onClick={() => removeFromQueue(item.id)}
                          className="rounded p-0.5 text-muted hover:text-red-500 transition-colors"
                        >
                          <Trash2 className="h-3 w-3" />
                        </button>
                      )}
                    </div>
                  </div>
                ))}
              </div>
            </div>
          )}

          {/* Result summary */}
          {allDone && (
            <div className="rounded-lg bg-emerald-500/5 border border-emerald-500/20 px-3 py-2 text-xs text-emerald-600 dark:text-emerald-400">
              上传完成：成功 {successCount} 个{failedCount > 0 ? `，失败 ${failedCount} 个` : ""}
            </div>
          )}
          {scanWarning && (
            <div className="rounded-lg border border-amber-500/20 bg-amber-500/5 px-3 py-2 text-xs text-amber-700 dark:text-amber-300">
              {scanWarning}
            </div>
          )}
        </div>

        {/* Footer */}
        <div className="flex items-center justify-between border-t border-border/30 px-5 py-3">
          <button
            onClick={onClose}
            disabled={uploading}
            className="rounded-xl px-4 py-2 text-sm text-muted hover:text-foreground hover:bg-card-hover transition-colors disabled:opacity-50"
          >
            {allDone ? "关闭" : "取消"}
          </button>
          <button
            onClick={handleUploadAll}
            disabled={uploading || pendingCount === 0 || !selectedLibraryId}
            className="inline-flex items-center gap-2 rounded-xl bg-accent px-4 py-2 text-sm font-medium text-white transition-colors hover:bg-accent-hover disabled:opacity-50"
          >
            {uploading ? (
              <>
                <Loader2 className="h-4 w-4 animate-spin" />
                上传中…
              </>
            ) : (
              <>
                <Upload className="h-4 w-4" />
                {`开始上传 (${pendingCount})`}
              </>
            )}
          </button>
        </div>
      </div>
    </ModalDialog>
  );
}
