"use client";

import { useMemo, useState, useEffect, useCallback } from "react";
import {
  Library,
  Plus,
  Trash2,
  Edit,
  Save,
  X,
  Check,
  AlertTriangle,
  RefreshCw,
  FolderOpen,
  BookOpen,
  Book,
  ToggleLeft,
  ToggleRight,
  ScanLine,
  MoreHorizontal,
  Search,
  Database,
  Activity,
  ShieldAlert,
  Copy,
  Layers,
  Lock,
} from "lucide-react";
import { useAuth } from "@/lib/auth-context";
import {
  fetchLibraries,
  createLibrary,
  updateLibrary,
  deleteLibrary,
  previewLibraryOwnership,
  reconcileLibraryOwnership,
  previewLibrarySeriesLayout,
  scanLibrary,
  LibraryApiError,
  type EditionMergeScope,
  type Library as LibraryType,
  type LibraryOwnershipPreview,
  type SeriesLayoutPreview,
  type SeriesLayoutLockConflict,
} from "@/api/libraries";
import { FolderBrowser } from "@/components/FolderBrowser";

type NormalizedStatus = "scan-on" | "scan-off" | "access-public" | "access-private" | "last-scanned" | "last-unscanned" | "enabled" | "disabled";

const statusConfig: Record<NormalizedStatus, { label: string; className: string }> = {
  "scan-on": { label: "自动扫描", className: "bg-emerald-500/10 text-emerald-600 dark:text-emerald-400 border border-emerald-500/20" },
  "scan-off": { label: "手动扫描", className: "bg-muted/30 text-muted border border-border/50" },
  "access-public": { label: "公开", className: "bg-sky-500/10 text-sky-600 dark:text-sky-400 border border-sky-500/20" },
  "access-private": { label: "私密", className: "bg-muted/30 text-muted border border-border/50" },
  "last-scanned": { label: "已扫描", className: "bg-accent/10 text-accent border border-accent/20" },
  "last-unscanned": { label: "未扫描", className: "bg-amber-500/10 text-amber-600 dark:text-amber-400 border border-amber-500/20" },
  enabled: { label: "启用", className: "bg-emerald-500/10 text-emerald-600 dark:text-emerald-400 border border-emerald-500/20" },
  disabled: { label: "已禁用", className: "bg-rose-500/10 text-rose-600 dark:text-rose-400 border border-rose-500/20" },
};

function StatusChip({ status }: { status: NormalizedStatus }) {
  const config = statusConfig[status];
  return (
    <span className={`inline-flex items-center rounded-full px-2.5 py-0.5 text-xs font-medium ${config.className}`}>
      {config.label}
    </span>
  );
}

function VaultCardShell({ active, disabled, className = "", children }: { active?: boolean; disabled?: boolean; className?: string; children: React.ReactNode }) {
  return (
    <div
      className={`group relative overflow-hidden rounded-[22px] border bg-card/80 shadow-sm transition-all hover:-translate-y-0.5 hover:shadow-lg ${
        active
          ? "border-accent/50 ring-1 ring-accent/20"
          : "border-border/70"
      } ${disabled ? "opacity-70" : ""} ${className}`}
    >
      <div className="pointer-events-none absolute inset-x-10 -top-24 h-44 rounded-full bg-accent/10 blur-3xl opacity-0 transition-opacity duration-300 group-hover:opacity-100" />
      {children}
    </div>
  );
}

function VaultMetric({ icon, label, value }: { icon: React.ReactNode; label: string; value: React.ReactNode }) {
  return (
    <div className="flex items-center gap-3 rounded-2xl border border-transparent bg-card/60 p-4">
      <div className="flex h-10 w-10 items-center justify-center rounded-xl bg-accent/10 text-accent">
        {icon}
      </div>
      <div>
        <div className="text-xs text-muted">{label}</div>
        <div className="text-xl font-semibold tracking-tight text-foreground">{value}</div>
      </div>
    </div>
  );
}

function InlineButton({ variant = "ghost", className = "", ...props }: React.ButtonHTMLAttributes<HTMLButtonElement> & { variant?: "ghost" | "soft" | "primary" | "danger" }) {
  const base = "inline-flex items-center gap-2 rounded-xl px-3 py-2 text-sm transition-colors disabled:opacity-50";
  const map = {
    ghost: "text-muted hover:bg-card-hover hover:text-foreground",
    soft: "bg-accent/10 text-accent hover:bg-accent/20",
    primary: "bg-accent text-white hover:bg-accent-hover",
    danger: "bg-rose-500/10 text-rose-600 dark:text-rose-400 hover:bg-rose-500/20",
  } as const;
  return <button className={`${base} ${map[variant]} ${className}`} {...props} />;
}

function MoreMenu({ children }: { children: React.ReactNode }) {
  return (
    <div className="absolute right-3 top-3 z-20">
      <div className="relative">
        {children}
      </div>
    </div>
  );
}

type LibraryTypeKey = "comic" | "novel" | "mixed" | "default";

const typePalette: Record<LibraryTypeKey, {
  iconWrap: string;
  accentText: string;
  tag: string;
  glow: string;
}> = {
  comic: {
    iconWrap: "bg-gradient-to-br from-indigo-500/10 to-violet-500/10 text-indigo-600 dark:text-indigo-400",
    accentText: "text-indigo-600 dark:text-indigo-400",
    tag: "bg-indigo-500/10 text-indigo-600 dark:text-indigo-400",
    glow: "group-hover:shadow-indigo-500/10",
  },
  novel: {
    iconWrap: "bg-gradient-to-br from-amber-500/10 to-stone-500/10 text-amber-600 dark:text-amber-400",
    accentText: "text-amber-600 dark:text-amber-400",
    tag: "bg-amber-500/10 text-amber-600 dark:text-amber-400",
    glow: "group-hover:shadow-amber-500/10",
  },
  mixed: {
    iconWrap: "bg-gradient-to-br from-muted/10 to-sky-500/10 text-muted",
    accentText: "text-foreground",
    tag: "bg-muted/20 text-muted",
    glow: "group-hover:shadow-muted/10",
  },
  default: {
    iconWrap: "bg-gradient-to-br from-muted/10 to-blue-500/10 text-muted",
    accentText: "text-foreground",
    tag: "bg-muted/20 text-muted",
    glow: "group-hover:shadow-muted/10",
  },
};

function useTypePalette(type: string) {
  const key: LibraryTypeKey = type in typePalette ? (type as LibraryTypeKey) : "default";
  return typePalette[key];
}

const SERIES_DEPTH_OPTIONS = [1, 2, 3, 4, 5, 6, 7, 8] as const;

function getSeriesDepthOptionLabel(depth: number): string {
  if (depth === 1) return "1（默认：作品名 / 章节文件）";
  if (depth === 2) return "2（单层分类：分类目录 / 作品名 / 章节文件）";
  return `${depth}（${depth - 1} 层分类 / 作品名 / 章节文件）`;
}

function getSeriesDepthExample(depth: number, libraryType: "comic" | "novel" | "mixed" = "comic"): { path: string; hint: string } {
  const sampleFile = libraryType === "novel" ? "01.碧血剑.txt" : "第01话.cbz";
  const sampleWork = libraryType === "novel" ? "碧血剑" : "作品名";
  const sampleCat = libraryType === "novel" ? "分类目录（如：武侠）" : "分类目录（如：韩漫）";
  const unit = libraryType === "novel" ? "卷/文件" : "话";
  if (depth <= 1) {
    return {
      path: `<书库根目录> / ${sampleWork} / ${sampleFile}`,
      hint: `同作品目录下至少 2 个可读文件（或章节目录）聚合为一部目录作品；单个文件保持独立条目。`,
    };
  }
  if (depth === 2) {
    return {
      path: `<书库根目录> / ${sampleCat} / ${sampleWork} / ${sampleFile}`,
      hint: `第 1 层作为“目录分类”导航，第 2 层作为作品目录（即使只有 1 ${unit}也生成作品）；浅于第 2 层的文件保持独立可读。`,
    };
  }
  const categories = Array.from({ length: depth - 1 }, (_, idx) => `分类${idx + 1}`).join(" / ");
  return {
    path: `<书库根目录> / ${categories} / ${sampleWork} / ${sampleFile}`,
    hint: `前 ${depth - 1} 层作为“目录分类”逐层导航，第 ${depth} 层作为作品目录（支持单文件作品）；路径层数不足的文件保持独立可读。`,
  };
}

function SeriesDepthSelector({
  libraryType,
  seriesEnabled,
  onSeriesEnabledChange,
  value,
  onChange,
}: {
  libraryType: "comic" | "novel" | "mixed";
  seriesEnabled: boolean;
  onSeriesEnabledChange?: (enabled: boolean) => void;
  value: number;
  onChange: (depth: number) => void;
}) {
  if (libraryType === "mixed") {
    return (
      <div className="md:col-span-2 rounded-xl border border-border/60 bg-card/50 px-3.5 py-3 text-xs text-muted">
        <span className="font-medium text-foreground">作品目录深度：</span>
        混合书库保持默认深度 1，目录作品与目录分类仅对漫画书库或已启用目录作品的小说书库生效。
      </div>
    );
  }

  const isNovel = libraryType === "novel";
  const effectiveEnabled = isNovel ? seriesEnabled : true;
  const example = getSeriesDepthExample(value, libraryType);

  return (
    <div className="md:col-span-2 space-y-2.5">
      {isNovel && (
        <label className="flex cursor-pointer items-start gap-3 rounded-xl border border-border/70 bg-card/60 px-3.5 py-3 transition-colors hover:border-accent/40">
          <input
            type="checkbox"
            className="mt-0.5 h-4 w-4 rounded border-border text-accent focus:ring-accent"
            checked={seriesEnabled}
            onChange={(e) => {
              const checked = e.target.checked;
              onSeriesEnabledChange?.(checked);
              if (!checked) onChange(1);
            }}
          />
          <div className="min-w-0 flex-1">
            <div className="text-sm font-medium text-foreground">
              启用小说目录作品（按文件夹折叠分卷 / 分回小说）
            </div>
            <p className="mt-0.5 text-xs text-muted">
              适合「碧血剑 / 01.碧血剑.txt、02.碧血剑.txt」这类多文件分卷存放的小说库：书架自动折叠为单张目录作品卡片，支持作品页管理、整体刮削与阅读器内切卷。若按作者/分类目录混放不同独立小说，建议保持关闭。
            </p>
          </div>
        </label>
      )}

      {effectiveEnabled && (
        <div className="space-y-2">
          <label className="block text-sm font-medium text-muted">
            作品目录深度（seriesDepth）
          </label>
          <select
            value={value}
            onChange={(e) => onChange(Number(e.target.value))}
            className="w-full rounded-xl border border-border bg-card px-3 py-2.5 text-sm text-foreground shadow-sm focus:border-accent/50 focus:outline-none focus:ring-2 focus:ring-accent/20"
          >
            {SERIES_DEPTH_OPTIONS.map((d) => (
              <option key={d} value={d}>
                {getSeriesDepthOptionLabel(d)}
              </option>
            ))}
          </select>
          <div className="rounded-xl border border-border/60 bg-background/60 px-3.5 py-2.5 text-xs">
            <div className="font-mono text-foreground">{example.path}</div>
            <p className="mt-1 text-muted">{example.hint}</p>
          </div>
        </div>
      )}
    </div>
  );
}

const EDITION_MERGE_SCOPE_OPTIONS: Array<{
  value: EditionMergeScope;
  label: string;
  hint: string;
}> = [
  {
    value: "directory",
    label: "仅同目录合并（推荐 · 默认）",
    hint: "仅合并同一目录下同书名的多种格式文件（如 三体.epub + 三体.mobi）；零误合并，性能最佳。",
  },
  {
    value: "library",
    label: "同书库跨目录合并",
    hint: "合并同一书库（含多根目录）下不同子目录中同书名且作者不冲突的多格式文件（仍保留卷号 1/2/3 区分）。",
  },
  {
    value: "global",
    label: "全局跨书库合并（同内容类型）",
    hint: "与同样开启全局合并的同类型书库（小说与漫画互不混合）在书架合并展示，并严格遵循当前用户的书库访问权限隔离。",
  },
];

function EditionMergeScopeSelector({
  value,
  onChange,
}: {
  value: EditionMergeScope;
  onChange: (next: EditionMergeScope) => void;
}) {
  const active = EDITION_MERGE_SCOPE_OPTIONS.find((opt) => opt.value === value) || EDITION_MERGE_SCOPE_OPTIONS[0];
  return (
    <div className="md:col-span-2 space-y-2">
      <label className="block text-sm font-medium text-muted">
        多格式版本合并策略（editionMergeScope）
      </label>
      <select
        value={value}
        onChange={(e) => onChange(e.target.value as EditionMergeScope)}
        className="w-full rounded-xl border border-border bg-card px-3 py-2.5 text-sm text-foreground shadow-sm focus:border-accent/50 focus:outline-none focus:ring-2 focus:ring-accent/20"
      >
        {EDITION_MERGE_SCOPE_OPTIONS.map((opt) => (
          <option key={opt.value} value={opt.value}>
            {opt.label}
          </option>
        ))}
      </select>
      <div className="rounded-xl border border-border/60 bg-background/60 px-3.5 py-2 text-xs text-muted">
        {active.hint}
      </div>
    </div>
  );
}

function SeriesLayoutPreviewCard({
  preview,
  loading,
  error,
  overrideLockConflicts,
  onRetry,
}: {
  preview: SeriesLayoutPreview | null;
  loading: boolean;
  error: string;
  overrideLockConflicts?: SeriesLayoutLockConflict[];
  onRetry: () => void;
}) {
  if (loading) {
    return (
      <div className="mt-4 flex items-center gap-2 rounded-2xl border border-border/70 bg-background/60 p-4 text-sm text-muted">
        <RefreshCw className="h-4 w-4 animate-spin text-accent" />
        正在计算作品目录深度变更预览...
      </div>
    );
  }
  if (error) {
    return (
      <div className="mt-4 flex flex-wrap items-center justify-between gap-3 rounded-2xl border border-rose-500/25 bg-rose-500/10 p-4 text-sm text-rose-600 dark:text-rose-400">
        <div className="flex items-center gap-2">
          <AlertTriangle className="h-4 w-4 shrink-0" />
          <span>预览加载失败：{error}</span>
        </div>
        <InlineButton variant="ghost" type="button" onClick={onRetry}>
          <RefreshCw className="h-3.5 w-3.5" /> 重试预览
        </InlineButton>
      </div>
    );
  }
  if (!preview) return null;

  const lockConflicts =
    overrideLockConflicts && overrideLockConflicts.length > 0
      ? overrideLockConflicts
      : preview.lockConflicts || [];

  return (
    <div className="mt-4 space-y-3 rounded-2xl border border-accent/25 bg-accent/5 p-4 text-xs">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex items-center gap-2 text-sm font-semibold text-foreground">
          <Layers className="h-4 w-4 text-accent" />
          深度变更预览（{preview.currentSeriesDepth} → {preview.targetSeriesDepth}）
        </div>
        <span className="text-[11px] text-muted">
          扫描文件 {preview.totalComicFiles} · 保存时自动创建可恢复快照
        </span>
      </div>

      <div className="grid grid-cols-2 gap-2.5 sm:grid-cols-4">
        <div className="rounded-xl border border-border/50 bg-card/80 p-2.5">
          <div className="text-muted">聚合作品数</div>
          <div className="mt-0.5 text-sm font-semibold text-foreground">
            {preview.oldSeriesCount} → {preview.newSeriesCount}
          </div>
          <div className="text-[11px] text-muted">
            书架总项 {preview.oldShelfCount} → {preview.newShelfCount}
          </div>
        </div>
        <div className="rounded-xl border border-border/50 bg-card/80 p-2.5">
          <div className="text-muted">单章节作品 / 浅层文件</div>
          <div className="mt-0.5 text-sm font-semibold text-foreground">
            {preview.singleChapterSeriesCount} / {preview.shallowStandaloneCount}
          </div>
          <div className="text-[11px] text-muted">浅层文件保持独立可读</div>
        </div>
        <div className="rounded-xl border border-border/50 bg-card/80 p-2.5">
          <div className="text-muted">身份保留 / 历史恢复</div>
          <div className="mt-0.5 text-sm font-semibold text-foreground">
            {preview.matchedSeriesCount} / {preview.restoredFromHistoryCount}
          </div>
          <div className="text-[11px] text-muted">新建作品 {preview.createdSeriesCount}</div>
        </div>
        <div className="rounded-xl border border-border/50 bg-card/80 p-2.5">
          <div className="text-muted">归档旧系列</div>
          <div className="mt-0.5 text-sm font-semibold text-foreground">
            {preview.archivedSeriesCount}
          </div>
          <div className="text-[11px] text-muted">
            含人工信息 {preview.archivedWithMetadataCount} 项
          </div>
        </div>
      </div>

      {preview.warnings && preview.warnings.length > 0 && (
        <div className="rounded-xl border border-amber-500/25 bg-amber-500/10 px-3 py-2 text-amber-700 dark:text-amber-300">
          {preview.warnings.map((warning, idx) => (
            <div key={idx} className="flex items-start gap-1.5">
              <AlertTriangle className="mt-0.5 h-3.5 w-3.5 shrink-0" />
              <span>{warning}</span>
            </div>
          ))}
        </div>
      )}

      {lockConflicts.length > 0 && (
        <div className="space-y-1.5 rounded-xl border border-rose-500/30 bg-rose-500/10 px-3 py-2.5 text-rose-600 dark:text-rose-400">
          <div className="flex items-center gap-1.5 font-semibold">
            <Lock className="h-3.5 w-3.5 shrink-0" />
            存在 {lockConflicts.length} 个人工结构锁冲突，需先解锁对应作品/分季后再调整深度：
          </div>
          <ul className="space-y-1 pl-5 list-disc">
            {lockConflicts.slice(0, 6).map((conflict, idx) => (
              <li key={`${conflict.seriesId}-${conflict.sectionId || idx}`}>
                <span className="font-medium">{conflict.title}</span>
                {conflict.rootRelativePath ? `（${conflict.rootRelativePath}）` : ""}：{conflict.reason}
              </li>
            ))}
          </ul>
        </div>
      )}

      {(preview.samples.works.length > 0 ||
        preview.samples.archivedSeries.length > 0 ||
        preview.samples.shallowItems.length > 0) && (
        <div className="grid grid-cols-1 gap-2.5 md:grid-cols-3">
          {preview.samples.works.length > 0 && (
            <div className="rounded-xl border border-border/50 bg-card/70 p-2.5">
              <div className="font-medium text-foreground">新作品示例</div>
              <ul className="mt-1 space-y-1 text-muted">
                {preview.samples.works.slice(0, 4).map((w) => (
                  <li key={w.rootRelativePath} className="truncate" title={`${w.title} (${w.rootRelativePath})`}>
                    <span className="text-foreground">{w.title}</span> · {w.itemCount} 项
                    {w.sectionCount > 0 ? ` / ${w.sectionCount} 季` : ""}
                    <span className="ml-1 opacity-75">({w.rootRelativePath})</span>
                  </li>
                ))}
              </ul>
            </div>
          )}
          {preview.samples.archivedSeries.length > 0 && (
            <div className="rounded-xl border border-border/50 bg-card/70 p-2.5">
              <div className="font-medium text-foreground">将归档的旧系列示例</div>
              <ul className="mt-1 space-y-1 text-muted">
                {preview.samples.archivedSeries.slice(0, 4).map((s) => (
                  <li key={s.id} className="truncate" title={`${s.title} (${s.rootRelativePath})`}>
                    <span className="text-foreground">{s.title}</span> · {s.itemCount} 项
                    {s.hasManualMetadata ? " · 含元数据" : ""}
                  </li>
                ))}
              </ul>
            </div>
          )}
          {preview.samples.shallowItems.length > 0 && (
            <div className="rounded-xl border border-border/50 bg-card/70 p-2.5">
              <div className="font-medium text-foreground">保持独立的浅层条目示例</div>
              <ul className="mt-1 space-y-1 text-muted">
                {preview.samples.shallowItems.slice(0, 4).map((item) => (
                  <li key={item.comicId} className="truncate" title={item.relativePath}>
                    {item.relativePath}
                  </li>
                ))}
              </ul>
            </div>
          )}
        </div>
      )}
    </div>
  );
}

export function LibraryManagementPanel() {
  const { user: currentUser } = useAuth();
  const [libraries, setLibraries] = useState<LibraryType[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [success, setSuccess] = useState("");
  const [searchQuery, setSearchQuery] = useState("");

  const [showCreateForm, setShowCreateForm] = useState(false);
  const [newName, setNewName] = useState("");
  const [newType, setNewType] = useState<"comic" | "novel" | "mixed">("comic");
  const [newSeriesEnabled, setNewSeriesEnabled] = useState<boolean>(false);
  const [newSeriesDepth, setNewSeriesDepth] = useState<number>(1);
  const [newEditionMergeScope, setNewEditionMergeScope] = useState<EditionMergeScope>("directory");
  const [newRootPaths, setNewRootPaths] = useState<string[]>([]);
  const [creating, setCreating] = useState(false);

  const [editingId, setEditingId] = useState<string | null>(null);
  const [editName, setEditName] = useState("");
  const [editType, setEditType] = useState<"comic" | "novel" | "mixed">("comic");
  const [editSeriesEnabled, setEditSeriesEnabled] = useState<boolean>(false);
  const [editSeriesDepth, setEditSeriesDepth] = useState<number>(1);
  const [editEditionMergeScope, setEditEditionMergeScope] = useState<EditionMergeScope>("directory");
  const [editRootPaths, setEditRootPaths] = useState<string[]>([]);
  const [editScanEnabled, setEditScanEnabled] = useState(true);
  const [saving, setSaving] = useState(false);
  const [scanningId, setScanningId] = useState<string | null>(null);

  const [layoutPreview, setLayoutPreview] = useState<SeriesLayoutPreview | null>(null);
  const [layoutPreviewLoading, setLayoutPreviewLoading] = useState(false);
  const [layoutPreviewError, setLayoutPreviewError] = useState("");
  const [saveLockConflicts, setSaveLockConflicts] = useState<SeriesLayoutLockConflict[]>([]);
  const [previewNonce, setPreviewNonce] = useState(0);

  const [deletingTarget, setDeletingTarget] = useState<LibraryType | null>(null);
  const [deleting, setDeleting] = useState(false);
  const [openMenuId, setOpenMenuId] = useState<string | null>(null);
  const [ownershipPreview, setOwnershipPreview] = useState<LibraryOwnershipPreview | null>(null);
  const [reconcilingOwnership, setReconcilingOwnership] = useState(false);
  const [rootOwnerSelections, setRootOwnerSelections] = useState<Record<string, string>>({});

  const [browseOpen, setBrowseOpen] = useState(false);
  const [browseTarget, setBrowseTarget] = useState<"create" | "edit">("create");

  const [newDefaultAccess, setNewDefaultAccess] = useState<"public" | "private">("private");
  const [newScanEnabled, setNewScanEnabled] = useState(true);
  const [editDefaultAccess, setEditDefaultAccess] = useState<"public" | "private">("private");
  const [editEnabledState, setEditEnabledState] = useState(true);

  const showMessage = useCallback((msg: string, isError = false) => {
    if (isError) {
      setError(msg);
      setSuccess("");
    } else {
      setSuccess(msg);
      setError("");
    }
    setTimeout(() => {
      setError("");
      setSuccess("");
    }, 4000);
  }, []);

  const fetchLibraryList = useCallback(async () => {
    try {
      setLoading(true);
      const data = await fetchLibraries();
      setLibraries(data);
    } catch {
      showMessage("获取书库列表失败", true);
    } finally {
      setLoading(false);
    }
  }, [showMessage]);

  const fetchOwnershipPreview = useCallback(async () => {
    try {
      setOwnershipPreview(await previewLibraryOwnership());
    } catch {
      setOwnershipPreview(null);
    }
  }, []);

  useEffect(() => {
    fetchLibraryList();
    fetchOwnershipPreview();
  }, [fetchLibraryList, fetchOwnershipPreview]);

  useEffect(() => {
    if (!openMenuId) return;
    const close = () => setOpenMenuId(null);
    window.addEventListener("click", close);
    return () => window.removeEventListener("click", close);
  }, [openMenuId]);

  const editingLib = useMemo(
    () => (editingId ? libraries.find((item) => item.id === editingId) || null : null),
    [editingId, libraries]
  );

  // 自动预览：在编辑支持目录作品的书库（漫画库，或开启了目录作品的小说库）且开关或深度变化时请求预览
  useEffect(() => {
    const nextSupportsSeries = editType === "comic" || (editType === "novel" && editSeriesEnabled);
    if (!editingLib || !nextSupportsSeries || editingLib.type !== editType) {
      setLayoutPreview(null);
      setLayoutPreviewLoading(false);
      setLayoutPreviewError("");
      setSaveLockConflicts([]);
      return;
    }
    const currentEnabled = editingLib.type === "comic" || Boolean(editingLib.seriesEnabled);
    const currentDepth = editingLib.seriesDepth ?? 1;
    if (editSeriesDepth === currentDepth && nextSupportsSeries === currentEnabled) {
      setLayoutPreview(null);
      setLayoutPreviewLoading(false);
      setLayoutPreviewError("");
      setSaveLockConflicts([]);
      return;
    }

    const controller = new AbortController();
    setLayoutPreviewLoading(true);
    setLayoutPreviewError("");
    setSaveLockConflicts([]);

    previewLibrarySeriesLayout(
      editingLib.id,
      editSeriesDepth,
      controller.signal,
      editType === "novel" ? editSeriesEnabled : undefined
    )
      .then((preview) => {
        if (controller.signal.aborted) return;
        setLayoutPreview(preview);
      })
      .catch((err) => {
        if (controller.signal.aborted) return;
        if (err instanceof Error && err.name === "AbortError") return;
        setLayoutPreview(null);
        setLayoutPreviewError(err instanceof Error ? err.message : "预览请求失败");
      })
      .finally(() => {
        if (!controller.signal.aborted) {
          setLayoutPreviewLoading(false);
        }
      });

    return () => controller.abort();
  }, [editingLib, editType, editSeriesEnabled, editSeriesDepth, previewNonce]);

  const filteredLibraries = useMemo(() => {
    if (!searchQuery.trim()) return libraries;
    const q = searchQuery.toLowerCase();
    return libraries.filter(
      (item) =>
        item.name.toLowerCase().includes(q) ||
        item.type.toLowerCase().includes(q) ||
        item.rootPath.toLowerCase().includes(q) ||
        (item.rootPaths && item.rootPaths.some(p => p.toLowerCase().includes(q)))
    );
  }, [libraries, searchQuery]);

  const summary = useMemo(() => {
    return {
      total: libraries.length,
      works: libraries.reduce((sum, item) => sum + (item.shelfCount ?? item.comicCount ?? 0), 0),
      content: libraries.reduce((sum, item) => sum + (item.comicCount ?? 0), 0),
      scanEnabledCount: libraries.filter((item) => item.scanEnabled).length,
      alerts: libraries.filter((item) => !item.enabled || !item.lastScanAt).length,
    };
  }, [libraries]);

  const rootConflictGroups = useMemo(() => {
    const grouped = new Map<string, Map<string, string>>();
    for (const conflict of ownershipPreview?.rootConflicts || []) {
      const options = grouped.get(conflict.path) || new Map<string, string>();
      options.set(conflict.libraryId, conflict.libraryName);
      options.set(conflict.otherLibraryId, conflict.otherLibraryName);
      grouped.set(conflict.path, options);
    }
    return Array.from(grouped, ([path, options]) => ({
      path,
      options: Array.from(options, ([id, name]) => ({ id, name })),
    }));
  }, [ownershipPreview]);

  const handleCreate = async () => {
    const validPaths = newRootPaths.filter(p => p.trim());
    if (!newName.trim() || validPaths.length === 0) {
      showMessage("名称和路径不能为空", true);
      return;
    }

    setCreating(true);
    try {
      const targetSeriesEnabled = newType === "comic" ? true : newType === "novel" ? newSeriesEnabled : false;
      const lib = await createLibrary({
        name: newName.trim(),
        type: newType,
        seriesEnabled: targetSeriesEnabled,
        seriesDepth: targetSeriesEnabled ? newSeriesDepth : 1,
        editionMergeScope: newEditionMergeScope,
        rootPaths: validPaths,
        defaultAccess: newDefaultAccess,
        scanEnabled: newScanEnabled,
      });
      showMessage("书库创建成功");
      setShowCreateForm(false);
      setNewName("");
      setNewSeriesEnabled(false);
      setNewSeriesDepth(1);
      setNewEditionMergeScope("directory");
      setNewRootPaths([]);
      fetchLibraryList();
      fetchOwnershipPreview();
      // 创建后自动扫描
      if (newScanEnabled && lib?.id) {
        setScanningId(lib.id);
        try {
          const result = await scanLibrary(lib.id);
          showMessage(`扫描完成，新增 ${result.added} 个内容，清理 ${result.removed} 个旧记录`);
          fetchLibraryList();
          fetchOwnershipPreview();
        } catch (scanErr) {
          showMessage(scanErr instanceof Error ? `扫描失败: ${scanErr.message}` : "自动扫描失败，请手动重试", true);
        } finally {
          setScanningId(null);
        }
      }
    } catch (err) {
      showMessage(err instanceof Error ? err.message : "创建失败", true);
    } finally {
      setCreating(false);
    }
  };

  const startEdit = (lib: LibraryType) => {
    setOpenMenuId(null);
    setEditingId(lib.id);
    setEditName(lib.name);
    setEditType(lib.type);
    const libSeriesEnabled = lib.type === "comic" ? true : Boolean(lib.seriesEnabled);
    setEditSeriesEnabled(libSeriesEnabled);
    setEditSeriesDepth(libSeriesEnabled ? (lib.seriesDepth ?? 1) : 1);
    setEditEditionMergeScope(lib.editionMergeScope || "directory");
    // 优先使用 rootPaths，如果没有则使用 [rootPath]
    setEditRootPaths(lib.rootPaths && lib.rootPaths.length > 0 ? lib.rootPaths : [lib.rootPath]);
    setEditScanEnabled(lib.scanEnabled);
    setEditDefaultAccess(lib.defaultAccess || "private");
    setEditEnabledState(lib.enabled);
    setLayoutPreview(null);
    setLayoutPreviewError("");
    setSaveLockConflicts([]);
  };

  const cancelEdit = () => {
    setEditingId(null);
    setLayoutPreview(null);
    setLayoutPreviewError("");
    setSaveLockConflicts([]);
  };

  const handleSave = async (id: string) => {
    const validPaths = editRootPaths.filter(p => p.trim());
    if (!editName.trim() || validPaths.length === 0) {
      showMessage("名称和路径不能为空", true);
      return;
    }

    const currentLib = libraries.find((item) => item.id === id);
    const targetSeriesEnabled = editType === "comic" ? true : editType === "novel" ? editSeriesEnabled : false;
    const targetDepth = targetSeriesEnabled ? editSeriesDepth : 1;
    const currentSeriesEnabled = currentLib?.type === "comic" || Boolean(currentLib?.seriesEnabled);
    const currentDepth = currentLib?.seriesDepth ?? 1;
    const isSeriesLayoutChange =
      targetSeriesEnabled &&
      currentLib?.type === editType &&
      (targetDepth !== currentDepth || targetSeriesEnabled !== currentSeriesEnabled);

    if (isSeriesLayoutChange && (layoutPreview?.hasLockConflicts || saveLockConflicts.length > 0)) {
      showMessage("存在人工结构锁冲突，请先解锁对应作品或分季后再保存深度变更", true);
      return;
    }

    setSaving(true);
    try {
      await updateLibrary(id, {
        name: editName.trim(),
        type: editType,
        seriesEnabled: targetSeriesEnabled,
        seriesDepth: targetDepth,
        editionMergeScope: editEditionMergeScope,
        expectedSourceRevision: isSeriesLayoutChange ? layoutPreview?.sourceRevision : undefined,
        rootPaths: validPaths,
        scanEnabled: editScanEnabled,
        defaultAccess: editDefaultAccess,
        enabled: editEnabledState,
      });
      showMessage(isSeriesLayoutChange ? "书库及作品结构已原子更新，旧结构快照已归档" : "书库更新成功");
      setEditingId(null);
      setLayoutPreview(null);
      setSaveLockConflicts([]);
      fetchLibraryList();
      fetchOwnershipPreview();
    } catch (err) {
      if (err instanceof LibraryApiError && err.status === 409) {
        if (err.code === "SOURCE_REVISION_CONFLICT") {
          setPreviewNonce((n) => n + 1);
          showMessage("书库内容在预览后发生了变化，已自动刷新预览，请确认后再次保存", true);
          return;
        }
        if (err.code === "MANUAL_LOCK_CONFLICT") {
          if (err.lockConflicts?.length) {
            setSaveLockConflicts(err.lockConflicts);
          }
          showMessage(err.message || "存在人工结构锁冲突，未修改原书库深度与结构", true);
          return;
        }
      }
      showMessage(err instanceof Error ? err.message : "更新失败", true);
    } finally {
      setSaving(false);
    }
  };

  const toggleEnabled = async (id: string, enabled: boolean) => {
    try {
      await updateLibrary(id, { enabled: !enabled });
      showMessage(enabled ? "书库已禁用" : "书库已启用");
      fetchLibraryList();
      fetchOwnershipPreview();
    } catch (err) {
      showMessage(err instanceof Error ? err.message : "更新失败", true);
    }
  };

  const handleScan = async (id: string) => {
    try {
      setScanningId(id);
      const result = await scanLibrary(id);
      showMessage(`扫描完成，新增 ${result.added} 个内容，清理 ${result.removed} 个旧记录`);
      fetchLibraryList();
      fetchOwnershipPreview();
    } catch (err) {
      showMessage(err instanceof Error ? err.message : "扫描失败", true);
    } finally {
      setScanningId(null);
    }
  };

  const handleDelete = async () => {
    if (!deletingTarget) return;
    try {
      setDeleting(true);
      await deleteLibrary(deletingTarget.id);
      showMessage("书库已从管理中心移除");
      setDeletingTarget(null);
      fetchLibraryList();
      fetchOwnershipPreview();
    } catch (err) {
      showMessage(err instanceof Error ? err.message : "删除失败", true);
    } finally {
      setDeleting(false);
    }
  };

  const handleReconcileOwnership = async () => {
    if (!ownershipPreview) return;
    const conflictPaths = rootConflictGroups.map((conflict) => conflict.path);
    const unresolvedPath = conflictPaths.find((path) => !rootOwnerSelections[path]);
    if (unresolvedPath) {
      showMessage("请先为每个重复根目录选择保留的书库", true);
      return;
    }
    if (!ownershipPreview.canReconcile && conflictPaths.length === 0) return;
    const confirmed = window.confirm(
      conflictPaths.length > 0
        ? `将按所选书库归属合并重复目录中的记录。完成后仍需修改其他书库的重复路径，原始文件不会被删除。是否继续？`
        : `将修复 ${ownershipPreview.issueCount} 个归属问题，并合并 ${ownershipPreview.duplicateRows} 条重复记录。原始文件不会被删除，是否继续？`
    );
    if (!confirmed) return;
    try {
      setReconcilingOwnership(true);
      const result = await reconcileLibraryOwnership(rootOwnerSelections);
      showMessage(
        conflictPaths.length > 0
          ? `记录合并完成，请继续修改重复书库路径；本次处理 ${result.reconciled} 项`
          : `归属修复完成：处理 ${result.reconciled} 项，合并 ${result.mergedRows} 条重复记录`
      );
      await Promise.all([fetchLibraryList(), fetchOwnershipPreview()]);
    } catch (err) {
      showMessage(err instanceof Error ? err.message : "归属修复失败", true);
    } finally {
      setReconcilingOwnership(false);
    }
  };

  const getTypeIcon = (type: string) => {
    switch (type) {
      case "comic":
        return <Book className="h-5 w-5" />;
      case "novel":
        return <BookOpen className="h-5 w-5" />;
      case "mixed":
        return <Library className="h-5 w-5" />;
      default:
        return <Library className="h-5 w-5" />;
    }
  };

  const formatDate = (date: string | null) => {
    if (!date) return "未扫描";
    try { return new Date(date).toLocaleString("zh-CN"); } catch { return date; }
  };

  const getTypeName = (type: string) => {
    switch (type) {
      case "comic":
        return "漫画";
      case "novel":
        return "小说";
      case "mixed":
        return "混合";
      default:
        return type;
    }
  };

  const getStatuses = (lib: LibraryType): NormalizedStatus[] => {
    const statuses: NormalizedStatus[] = [];
    statuses.push(lib.scanEnabled ? "scan-on" : "scan-off");
    statuses.push((lib.defaultAccess || "private") === "public" ? "access-public" : "access-private");
    statuses.push(lib.lastScanAt ? "last-scanned" : "last-unscanned");
    statuses.push(lib.enabled ? "enabled" : "disabled");
    return statuses;
  };

  if (!currentUser || currentUser.role !== "admin") {
    return (
      <div className="flex items-center justify-center h-64">
        <p className="text-muted">需要管理员权限</p>
      </div>
    );
  }

  return (
    <div className="space-y-6">
      <VaultCardShell>
        <div className="relative rounded-[20px] bg-gradient-to-br from-accent/5 to-accent/10 p-5 sm:p-7">
          <div className="flex flex-col gap-4 sm:flex-row sm:items-end sm:justify-between">
            <div>
              <div className="flex items-center gap-2 text-xs font-medium text-accent">
                <Library className="h-4 w-4" />
                Library Vault
              </div>
              <h2 className="mt-2 text-2xl font-bold text-foreground">书库管理</h2>
              <p className="mt-1 max-w-xl text-sm text-muted">
                管理你的私人藏书空间、扫描规则与访问权限，保持书库整洁有序。
              </p>
            </div>
            <div className="flex flex-wrap items-center gap-2">
              <div className="relative">
                <Search className="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-muted" />
                <input
                  value={searchQuery}
                  onChange={(e) => setSearchQuery(e.target.value)}
                  placeholder="搜索书库名称、类型、路径"
                  className="w-56 rounded-xl border border-border bg-card/80 py-2 pl-9 pr-3 text-sm text-foreground shadow-sm placeholder:text-muted focus:border-accent/50 focus:outline-none focus:ring-2 focus:ring-accent/20"
                />
              </div>
              <InlineButton variant="ghost" onClick={() => { fetchLibraryList(); fetchOwnershipPreview(); }}>
                <RefreshCw className="h-4 w-4" /> 刷新
              </InlineButton>
              <InlineButton variant="soft" onClick={() => setShowCreateForm(true)}>
                <Plus className="h-4 w-4" /> 创建书库
              </InlineButton>
            </div>
          </div>

          <div className="mt-5 grid grid-cols-2 gap-3 sm:grid-cols-4 lg:grid-cols-4">
            <VaultMetric icon={<Database className="h-4 w-4" />} label="书库数量" value={summary.total} />
            <VaultMetric icon={<BookOpen className="h-4 w-4" />} label="作品 / 文件" value={`${summary.works} / ${summary.content}`} />
            <VaultMetric icon={<Activity className="h-4 w-4" />} label="自动扫描" value={`${summary.scanEnabledCount} 个开启`} />
            <VaultMetric icon={<ShieldAlert className="h-4 w-4" />} label="待关注" value={`${summary.alerts} 项`} />
          </div>
        </div>
      </VaultCardShell>

      {error && (
        <div className="flex items-center gap-2 rounded-2xl border border-rose-500/20 bg-rose-500/10 p-4 text-rose-600 dark:text-rose-400">
          <AlertTriangle className="h-4 w-4" />
          {error}
        </div>
      )}
      {success && (
        <div className="flex items-center gap-2 rounded-2xl border border-emerald-500/20 bg-emerald-500/10 p-4 text-emerald-600 dark:text-emerald-400">
          <Check className="h-4 w-4" />
          {success}
        </div>
      )}

      {ownershipPreview && ownershipPreview.rootConflicts.length > 0 && (
        <div className="flex items-start gap-3 rounded-2xl border border-rose-500/20 bg-rose-500/10 p-4 text-rose-700 dark:text-rose-300">
          <ShieldAlert className="mt-0.5 h-4 w-4 flex-shrink-0" />
          <div className="min-w-0 flex-1 text-sm">
            <div className="font-medium">检测到重复书库根目录，相关目录已暂停扫描</div>
            {rootConflictGroups.map((conflict) => (
              <div key={conflict.path} className="mt-2 flex flex-col gap-2 sm:flex-row sm:items-center">
                <span className="min-w-0 flex-1 truncate text-xs opacity-80">{conflict.path}</span>
                <select
                  value={rootOwnerSelections[conflict.path] || ""}
                  onChange={(event) => setRootOwnerSelections((current) => ({
                    ...current,
                    [conflict.path]: event.target.value,
                  }))}
                  className="rounded-lg border border-rose-500/20 bg-card px-2 py-1.5 text-xs text-foreground"
                >
                  <option value="">选择保留书库</option>
                  {conflict.options.map((option) => (
                    <option key={option.id} value={option.id}>{option.name}</option>
                  ))}
                </select>
              </div>
            ))}
            <div className="mt-3">
              <InlineButton variant="danger" onClick={handleReconcileOwnership} disabled={reconcilingOwnership}>
                {reconcilingOwnership ? <RefreshCw className="h-4 w-4 animate-spin" /> : <Check className="h-4 w-4" />}
                {reconcilingOwnership ? "合并中..." : "按所选书库合并记录"}
              </InlineButton>
            </div>
          </div>
        </div>
      )}

      {ownershipPreview && ownershipPreview.issueCount > 0 && (
        <div className="flex flex-col gap-3 rounded-2xl border border-amber-500/20 bg-amber-500/10 p-4 text-amber-800 dark:text-amber-300 sm:flex-row sm:items-center sm:justify-between">
          <div className="flex min-w-0 items-start gap-3">
            <AlertTriangle className="mt-0.5 h-4 w-4 flex-shrink-0" />
            <div className="text-sm">
              <div className="font-medium">发现 {ownershipPreview.issueCount} 个文件归属问题</div>
              <div className="mt-0.5 text-xs opacity-80">其中 {ownershipPreview.duplicateRows} 条为同一物理文件的重复记录。</div>
            </div>
          </div>
          <InlineButton
            variant="soft"
            onClick={handleReconcileOwnership}
            disabled={!ownershipPreview.canReconcile || reconcilingOwnership || ownershipPreview.rootConflicts.length > 0}
          >
            {reconcilingOwnership ? <RefreshCw className="h-4 w-4 animate-spin" /> : <Check className="h-4 w-4" />}
            {reconcilingOwnership ? "修复中..." : "修复归属"}
          </InlineButton>
        </div>
      )}

      {showCreateForm && (
        <VaultCardShell active>
          <div className="p-5 sm:p-6">
            <div className="flex items-center justify-between">
              <div>
                <h3 className="text-lg font-semibold text-slate-900">创建新书库</h3>
                <p className="mt-1 text-sm text-slate-500">新建一个独立藏书空间，设置目录与默认访问范围。</p>
              </div>
              <button onClick={() => setShowCreateForm(false)} className="rounded-lg p-1.5 text-slate-400 hover:text-slate-600">
                <X className="h-4 w-4" />
              </button>
            </div>

            <div className="mt-5 grid grid-cols-1 gap-4 md:grid-cols-2">
              <div>
                <label className="block text-sm font-medium text-muted">
                  书库名称 <span className="text-rose-500">*</span>
                </label>
                <input
                  type="text"
                  value={newName}
                  onChange={(e) => setNewName(e.target.value)}
                  placeholder="例如：家庭漫画"
                  className="mt-2 w-full rounded-xl border border-border bg-card px-3 py-2.5 text-sm text-foreground shadow-sm focus:border-accent/50 focus:outline-none focus:ring-2 focus:ring-accent/20"
                />
              </div>
              <div>
                <label className="block text-sm font-medium text-muted">书库类型</label>
                <select
                  value={newType}
                  onChange={(e) => {
                    const nextType = e.target.value as "comic" | "novel" | "mixed";
                    setNewType(nextType);
                    if (nextType === "comic") {
                      setNewSeriesEnabled(true);
                    } else {
                      setNewSeriesEnabled(false);
                      setNewSeriesDepth(1);
                    }
                  }}
                  className="mt-2 w-full rounded-xl border border-border bg-card px-3 py-2.5 text-sm text-foreground shadow-sm focus:border-accent/50 focus:outline-none focus:ring-2 focus:ring-accent/20"
                >
                  <option value="comic">漫画</option>
                  <option value="novel">小说</option>
                  <option value="mixed">混合</option>
                </select>
              </div>
              <SeriesDepthSelector
                libraryType={newType}
                seriesEnabled={newSeriesEnabled}
                onSeriesEnabledChange={setNewSeriesEnabled}
                value={newSeriesDepth}
                onChange={setNewSeriesDepth}
              />
              <EditionMergeScopeSelector
                value={newEditionMergeScope}
                onChange={setNewEditionMergeScope}
              />
              <div>
                <label className="block text-sm font-medium text-muted">默认可见性</label>
                <select
                  value={newDefaultAccess}
                  onChange={(e) => setNewDefaultAccess(e.target.value as "public" | "private")}
                  className="mt-2 w-full rounded-xl border border-border bg-card px-3 py-2.5 text-sm text-foreground shadow-sm focus:border-accent/50 focus:outline-none focus:ring-2 focus:ring-accent/20"
                >
                  <option value="private">私密 — 仅授权用户可查看</option>
                  <option value="public">公开 — 所有登录用户可查看</option>
                </select>
                <p className="text-xs text-muted mt-1">
                  {newDefaultAccess === "public"
                    ? "公开书库不需要在用户权限中单独勾选"
                    : "私密书库需要为用户单独授权或通过权限组授权"}
                </p>
              </div>
              <div className="flex items-end gap-3">
                <label className="flex items-center gap-2 text-sm text-muted">
                  <input
                    type="checkbox"
                    className="h-4 w-4 rounded border-border text-accent focus:ring-accent"
                    checked={newScanEnabled}
                    onChange={(e) => setNewScanEnabled(e.target.checked)}
                  />
                  创建后自动扫描
                </label>
              </div>
              <div className="md:col-span-2">
                <label className="block text-sm font-medium text-muted">
                  根目录路径 <span className="text-rose-500">*</span>
                </label>
                <div className="mt-2 space-y-2">
                  {newRootPaths.map((path, index) => (
                    <div key={index} className="flex gap-2">
                      <input
                        type="text"
                        value={path}
                        onChange={(e) => {
                          const newPaths = [...newRootPaths];
                          newPaths[index] = e.target.value;
                          setNewRootPaths(newPaths);
                        }}
                        placeholder="例如：/mnt/comics 或 D:\Comics"
                        className="flex-1 rounded-xl border border-border bg-card px-3 py-2.5 text-sm text-foreground shadow-sm focus:border-accent/50 focus:outline-none focus:ring-2 focus:ring-accent/20"
                      />
                      <InlineButton variant="ghost" type="button" onClick={() => {
                        setNewRootPaths(prev => prev.filter((_, i) => i !== index));
                      }}>
                        <X className="h-4 w-4" />
                      </InlineButton>
                    </div>
                  ))}
                  <div className="flex gap-2">
                    <InlineButton variant="ghost" type="button" onClick={() => { setBrowseTarget("create"); setBrowseOpen(true); }}>
                      <FolderOpen className="h-4 w-4" /> 浏览添加
                    </InlineButton>
                    <InlineButton variant="ghost" type="button" onClick={() => setNewRootPaths(prev => [...prev, ""])}>
                      <Plus className="h-4 w-4" /> 手动添加
                    </InlineButton>
                  </div>
                </div>
              </div>
            </div>

            <div className="mt-6 flex flex-wrap items-center gap-2">
              <InlineButton variant="primary" onClick={handleCreate} disabled={creating}>
                {creating ? <RefreshCw className="h-4 w-4 animate-spin" /> : <Save className="h-4 w-4" />}
                {creating ? "创建中..." : "创建书库"}
              </InlineButton>
              <InlineButton variant="ghost" onClick={() => setShowCreateForm(false)}>取消</InlineButton>
            </div>
          </div>
        </VaultCardShell>
      )}
      {loading ? (
        <div className="grid grid-cols-1 gap-4 xl:grid-cols-2">
          {Array.from({ length: 4 }).map((_, index) => (
            <div key={index} className="h-48 animate-pulse rounded-[20px] border border-border/70 bg-card/70" />
          ))}
        </div>
      ) : filteredLibraries.length === 0 ? (
        <VaultCardShell>
          <div className="flex flex-col items-center justify-center px-6 py-16 text-center">
            <div className="mb-4 flex h-14 w-14 items-center justify-center rounded-2xl bg-accent/10 text-accent">
              <Library className="h-6 w-6" />
            </div>
            <h3 className="text-lg font-semibold text-foreground">还没有书库</h3>
            <p className="mt-1 max-w-md text-sm text-muted">创建第一个书库，把漫画、小说或混合内容集中到专属藏书空间。</p>
            <div className="mt-5">
              <InlineButton variant="soft" onClick={() => setShowCreateForm(true)}>
                <Plus className="h-4 w-4" /> 创建第一个书库
              </InlineButton>
            </div>
          </div>
        </VaultCardShell>
      ) : (
        <div className="grid grid-cols-1 gap-4 xl:grid-cols-2">
          {filteredLibraries.map((lib) => {
            const statuses = getStatuses(lib);
            return (
              <VaultCardShell key={lib.id} active={editingId === lib.id} disabled={!lib.enabled} className={useTypePalette(lib.type).glow}>
                {editingId !== lib.id && (
                <MoreMenu>
                  <button
                    type="button"
                    aria-label="更多选项"
                    title="更多选项"
                    className="flex h-9 w-9 items-center justify-center rounded-xl bg-card/90 text-muted shadow-sm ring-1 ring-border transition-colors hover:text-foreground"
                    onClick={(e) => {
                      e.stopPropagation();
                      setOpenMenuId((prev) => (prev === lib.id ? null : lib.id));
                    }}
                  >
                    <MoreHorizontal className="h-4 w-4" />
                  </button>
                  {openMenuId === lib.id && (
                    <div className="absolute right-0 top-11 z-30 w-48 overflow-hidden rounded-xl border border-border bg-card p-1 shadow-xl">
                      <button
                        className="flex w-full items-center gap-2 rounded-lg px-3 py-2 text-left text-sm text-muted hover:bg-card-hover hover:text-foreground"
                        onClick={(e) => {
                          e.stopPropagation();
                          setOpenMenuId(null);
                          handleScan(lib.id);
                        }}
                      >
                        <ScanLine className="h-4 w-4" /> 立即扫描
                      </button>
                      <button
                        className="flex w-full items-center gap-2 rounded-lg px-3 py-2 text-left text-sm text-muted hover:bg-card-hover hover:text-foreground"
                        onClick={(e) => {
                          e.stopPropagation();
                          setOpenMenuId(null);
                          const paths = lib.rootPaths && lib.rootPaths.length > 0 ? lib.rootPaths : [lib.rootPath];
                          navigator.clipboard.writeText(paths.join("\n"));
                          showMessage("已复制书库路径");
                        }}
                      >
                        <Copy className="h-4 w-4" /> 复制路径
                      </button>
                      <button
                        className="flex w-full items-center gap-2 rounded-lg px-3 py-2 text-left text-sm text-muted hover:bg-card-hover hover:text-foreground"
                        onClick={(e) => {
                          e.stopPropagation();
                          setOpenMenuId(null);
                          toggleEnabled(lib.id, lib.enabled);
                        }}
                      >
                        {lib.enabled ? <ToggleLeft className="h-4 w-4" /> : <ToggleRight className="h-4 w-4" />}
                        {lib.enabled ? "禁用书库" : "启用书库"}
                      </button>
                      <button
                        className="flex w-full items-center gap-2 rounded-lg px-3 py-2 text-left text-sm text-muted hover:bg-card-hover hover:text-foreground"
                        onClick={(e) => {
                          e.stopPropagation();
                          setOpenMenuId(null);
                          startEdit(lib);
                        }}
                      >
                        <Edit className="h-4 w-4" /> 编辑书库
                      </button>
                      <div className="my-1 h-px bg-border" />
                      <button
                        className="flex w-full items-center gap-2 rounded-lg px-3 py-2 text-left text-sm text-rose-600 dark:text-rose-400 hover:bg-rose-500/10"
                        onClick={(e) => {
                          e.stopPropagation();
                          setOpenMenuId(null);
                          setDeletingTarget(lib);
                        }}
                      >
                        <Trash2 className="h-4 w-4" /> 删除书库
                      </button>
                    </div>
                  )}
                </MoreMenu>
                )}

                {editingId === lib.id ? (
                  <div className="p-5 sm:p-6">
                    <div className="flex items-center justify-between gap-3">
                      <div>
                        <h3 className="text-lg font-semibold text-foreground">编辑书库</h3>
                        <p className="mt-1 text-sm text-muted">调整书库名称、目录或扫描设置。</p>
                      </div>
                      <button
                        type="button"
                        aria-label="关闭"
                        title="关闭"
                        onClick={cancelEdit}
                        className="shrink-0 rounded-lg p-1.5 text-muted hover:bg-card-hover hover:text-foreground transition-colors"
                      >
                        <X className="h-4 w-4" />
                      </button>
                    </div>

                    <div className="mt-5 grid grid-cols-1 gap-4 md:grid-cols-2">
                      <div>
                        <label className="block text-sm font-medium text-muted">
                          书库名称 <span className="text-rose-500">*</span>
                        </label>
                        <input
                          type="text"
                          value={editName}
                          onChange={(e) => setEditName(e.target.value)}
                          className="mt-2 w-full rounded-xl border border-border bg-card px-3 py-2.5 text-sm text-foreground shadow-sm focus:border-accent/50 focus:outline-none focus:ring-2 focus:ring-accent/20"
                        />
                      </div>
                      <div>
                        <label className="block text-sm font-medium text-muted">书库类型</label>
                        <select
                          value={editType}
                          onChange={(e) => {
                            const nextType = e.target.value as "comic" | "novel" | "mixed";
                            setEditType(nextType);
                            if (nextType === "comic") {
                              setEditSeriesEnabled(true);
                            } else if (nextType === "novel") {
                              setEditSeriesEnabled(lib.type === "novel" ? Boolean(lib.seriesEnabled) : false);
                              if (lib.type !== "novel" || !lib.seriesEnabled) setEditSeriesDepth(1);
                            } else {
                              setEditSeriesEnabled(false);
                              setEditSeriesDepth(1);
                            }
                          }}
                          className="mt-2 w-full rounded-xl border border-border bg-card px-3 py-2.5 text-sm text-foreground shadow-sm focus:border-accent/50 focus:outline-none focus:ring-2 focus:ring-accent/20"
                        >
                          <option value="comic">漫画</option>
                          <option value="novel">小说</option>
                          <option value="mixed">混合</option>
                        </select>
                      </div>
                      <SeriesDepthSelector
                        libraryType={editType}
                        seriesEnabled={editSeriesEnabled}
                        onSeriesEnabledChange={setEditSeriesEnabled}
                        value={editSeriesDepth}
                        onChange={setEditSeriesDepth}
                      />
                      <EditionMergeScopeSelector
                        value={editEditionMergeScope}
                        onChange={setEditEditionMergeScope}
                      />
                      <div>
                        <label className="block text-sm font-medium text-muted">默认可见性</label>
                        <select
                          value={editDefaultAccess}
                          onChange={(e) => setEditDefaultAccess(e.target.value as "public" | "private")}
                          className="mt-2 w-full rounded-xl border border-border bg-card px-3 py-2.5 text-sm text-foreground shadow-sm focus:border-accent/50 focus:outline-none focus:ring-2 focus:ring-accent/20"
                        >
                          <option value="private">私密 — 仅授权用户可查看</option>
                          <option value="public">公开 — 所有登录用户可查看</option>
                        </select>
                        <p className="text-xs text-muted mt-1">
                          {editDefaultAccess === "public"
                            ? "公开书库不需要在用户权限中单独勾选"
                            : "私密书库需要为用户单独授权或通过权限组授权"}
                        </p>
                      </div>
                      <div className="flex items-end gap-3">
                        <label className="flex items-center gap-2 text-sm text-muted">
                          <input
                            type="checkbox"
                            className="h-4 w-4 rounded border-border text-accent focus:ring-accent"
                            checked={editScanEnabled}
                            onChange={(e) => setEditScanEnabled(e.target.checked)}
                          />
                          自动扫描
                        </label>
                      </div>
                      <div className="md:col-span-2">
                        <label className="block text-sm font-medium text-muted">
                          根目录路径 <span className="text-rose-500">*</span>
                        </label>
                        <div className="mt-2 space-y-2">
                          {editRootPaths.map((path, index) => (
                            <div key={index} className="flex gap-2">
                              <input
                                type="text"
                                value={path}
                                onChange={(e) => {
                                  const newPaths = [...editRootPaths];
                                  newPaths[index] = e.target.value;
                                  setEditRootPaths(newPaths);
                                }}
                                className="flex-1 rounded-xl border border-border bg-card px-3 py-2.5 text-sm text-foreground shadow-sm focus:border-accent/50 focus:outline-none focus:ring-2 focus:ring-accent/20"
                              />
                              <InlineButton variant="ghost" type="button" onClick={() => {
                                setEditRootPaths(prev => prev.filter((_, i) => i !== index));
                              }}>
                                <X className="h-4 w-4" />
                              </InlineButton>
                            </div>
                          ))}
                          <div className="flex gap-2">
                            <InlineButton variant="ghost" type="button" onClick={() => { setBrowseTarget("edit"); setBrowseOpen(true); }}>
                              <FolderOpen className="h-4 w-4" /> 浏览添加
                            </InlineButton>
                            <InlineButton variant="ghost" type="button" onClick={() => setEditRootPaths(prev => [...prev, ""])}>
                              <Plus className="h-4 w-4" /> 手动添加
                            </InlineButton>
                          </div>
                        </div>
                      </div>
                    </div>

                    {(editType === "comic" || (editType === "novel" && editSeriesEnabled)) &&
                      lib.type === editType &&
                      (editSeriesDepth !== (lib.seriesDepth ?? 1) ||
                        (editType === "novel" && editSeriesEnabled !== Boolean(lib.seriesEnabled))) && (
                      <SeriesLayoutPreviewCard
                        preview={layoutPreview}
                        loading={layoutPreviewLoading}
                        error={layoutPreviewError}
                        overrideLockConflicts={saveLockConflicts}
                        onRetry={() => setPreviewNonce((n) => n + 1)}
                      />
                    )}

                    <div className="mt-6 flex flex-wrap items-center gap-2">
                      <InlineButton
                        variant="primary"
                        onClick={() => handleSave(lib.id)}
                        disabled={
                          saving ||
                          ((editType === "comic" || (editType === "novel" && editSeriesEnabled)) &&
                            lib.type === editType &&
                            (editSeriesDepth !== (lib.seriesDepth ?? 1) ||
                              (editType === "novel" && editSeriesEnabled !== Boolean(lib.seriesEnabled))) &&
                            (layoutPreviewLoading ||
                              Boolean(layoutPreview?.hasLockConflicts) ||
                              saveLockConflicts.length > 0))
                        }
                      >
                        {saving ? <RefreshCw className="h-4 w-4 animate-spin" /> : <Save className="h-4 w-4" />}
                        {saving ? "保存中..." : "保存修改"}
                      </InlineButton>
                      <InlineButton variant="ghost" onClick={cancelEdit}>取消</InlineButton>
                    </div>
                  </div>
                ) : (
                  <div className="p-5 sm:p-6">
                    <div className="flex flex-wrap items-start gap-4 pr-10">
                      <div className={`flex h-12 w-12 items-center justify-center rounded-2xl ${useTypePalette(lib.type).iconWrap}`}>
                        {getTypeIcon(lib.type)}
                      </div>
                      <div className="min-w-0 flex-1">
                        <div className="flex flex-wrap items-center gap-2">
                          <h3 className={`truncate text-lg font-semibold ${useTypePalette(lib.type).accentText}`}>{lib.name}</h3>
                          <span className={`rounded-full px-2.5 py-0.5 text-xs font-medium ${useTypePalette(lib.type).tag}`}>
                            {getTypeName(lib.type)}
                          </span>
                          {(lib.type === "comic" || (lib.type === "novel" && lib.seriesEnabled)) && (
                            <span className="inline-flex items-center gap-1 rounded-full border border-border/60 bg-background/70 px-2.5 py-0.5 text-xs font-medium text-muted">
                              <Layers className="h-3 w-3 text-accent" />
                              {lib.type === "novel" ? `目录作品 · 深度 ${lib.seriesDepth ?? 1}` : `作品深度 ${lib.seriesDepth ?? 1}`}
                            </span>
                          )}
                          {lib.editionMergeScope && lib.editionMergeScope !== "directory" && (
                            <span className="inline-flex items-center gap-1 rounded-full border border-border/60 bg-background/70 px-2.5 py-0.5 text-xs font-medium text-muted">
                              多格式：{lib.editionMergeScope === "library" ? "同库合并" : "全局合并"}
                            </span>
                          )}
                        </div>
                        <div className="mt-1 text-sm text-slate-500">
                          {(lib.rootPaths && lib.rootPaths.length > 0 ? lib.rootPaths : [lib.rootPath]).map((path, index) => (
                            <div key={index} className="truncate">
                              <span className="inline-flex items-center gap-1">
                                <FolderOpen className="h-3.5 w-3.5 flex-shrink-0" />
                                <span className="truncate">{path}</span>
                              </span>
                            </div>
                          ))}
                        </div>
                      </div>
                    </div>

                    <div className="mt-4 flex flex-wrap gap-2">
                      {statuses.map((status) => (
                        <StatusChip key={status} status={status} />
                      ))}
                    </div>

                    <div className="mt-5 grid grid-cols-2 gap-x-6 gap-y-3 text-sm text-muted sm:grid-cols-4">
                      <div className="space-y-0.5">
                        <div className="text-[11px] uppercase tracking-wide text-muted/70">作品数</div>
                        <div className="text-base font-semibold text-foreground">{lib.shelfCount ?? lib.comicCount ?? 0}</div>
                      </div>
                      <div className="space-y-0.5">
                        <div className="text-[11px] uppercase tracking-wide text-muted/70">可读文件数</div>
                        <div className="text-base font-semibold text-foreground">{lib.comicCount ?? 0}</div>
                      </div>
                      <div className="space-y-0.5">
                        <div className="text-[11px] uppercase tracking-wide text-muted/70">上次扫描</div>
                        <div className="font-medium text-foreground">{formatDate(lib.lastScanAt)}</div>
                      </div>
                      <div className="space-y-0.5">
                        <div className="text-[11px] uppercase tracking-wide text-muted/70">上次新增</div>
                        <div className="text-base font-semibold text-foreground">{lib.lastScanAdded ?? 0}</div>
                      </div>
                    </div>

                    <div className="mt-5 flex flex-wrap items-center gap-2">
                      <InlineButton variant="primary" onClick={() => handleScan(lib.id)} disabled={scanningId === lib.id}>
                        {scanningId === lib.id ? <RefreshCw className="h-4 w-4 animate-spin" /> : <ScanLine className="h-4 w-4" />}
                        立即扫描
                      </InlineButton>
                      <InlineButton variant="ghost" onClick={() => startEdit(lib)}>
                        <Edit className="h-4 w-4" /> 编辑
                      </InlineButton>
                    </div>
                  </div>
                )}
              </VaultCardShell>
            );
          })}
        </div>
      )}
      {deletingTarget && (
        <div className="fixed inset-0 z-[80] flex items-center justify-center">
          <div className="absolute inset-0 bg-black/50 backdrop-blur-sm" onClick={() => { if (!deleting) setDeletingTarget(null); }} />
          <div className="relative mx-4 w-full max-w-md overflow-hidden rounded-2xl border border-border bg-card shadow-2xl">
            <div className="flex items-center justify-between border-b border-border px-5 py-4">
              <h3 className="text-base font-semibold text-foreground">删除书库？</h3>
              <button
                disabled={deleting}
                onClick={() => setDeletingTarget(null)}
                className="rounded-lg p-1.5 text-muted hover:text-foreground"
              >
                <X className="h-4 w-4" />
              </button>
            </div>
            <div className="space-y-3 px-5 py-4 text-sm text-muted">
              <p>
                即将从管理中心移除 <span className="font-semibold text-foreground">{deletingTarget.name}</span>。
              </p>
              <p>
                该操作仅移除书库记录，不会删除本地文件。若需彻底清理，请在服务器文件系统中手动处理。
              </p>
            </div>
            <div className="flex items-center justify-end gap-2 border-t border-border px-5 py-4">
              <InlineButton variant="ghost" disabled={deleting} onClick={() => setDeletingTarget(null)}>取消</InlineButton>
              <InlineButton variant="danger" disabled={deleting} onClick={handleDelete}>
                {deleting ? <RefreshCw className="h-4 w-4 animate-spin" /> : <Trash2 className="h-4 w-4" />}
                确认删除
              </InlineButton>
            </div>
          </div>
        </div>
      )}

      <FolderBrowser
        open={browseOpen}
        onClose={() => setBrowseOpen(false)}
        onSelect={(path) => {
          const setPaths = browseTarget === "create" ? setNewRootPaths : setEditRootPaths;
          setPaths(prev => {
            const emptyIndex = prev.findIndex(p => !p.trim());
            if (emptyIndex !== -1) {
              const updated = [...prev];
              updated[emptyIndex] = path;
              return updated;
            }
            return [...prev, path];
          });
        }}
      />
    </div>
  );
}
