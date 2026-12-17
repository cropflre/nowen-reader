"use client";

import { apiPath } from "@/lib/base-path";
import { useState, useMemo, useRef, useCallback, useEffect } from "react";
import { useRouter } from "next/navigation";
import Link from "next/link";
import ModalDialog from "@/components/ModalDialog";
import { useRandomComic, type ComicListOptions } from "@/hooks/useComicList";
import { libraryCardState } from "@/lib/library-card";
import Navbar from "@/components/Navbar";
import ComicCard from "@/components/ComicCard";
import TagFilter from "@/components/TagFilter";
import StatsBar from "@/components/StatsBar";
import CategoryFilter from "@/components/CategoryFilter";
import BatchToolbar from "@/components/BatchToolbar";
import {
  useComics,
  uploadComics,
  ApiComic,
  batchOperation,
  updateSortOrders,
  useCategories,
  invalidateComicsCache,
  LIBRARY_ACCESS_CHANGED_EVENT,
} from "@/hooks/useComics";
import { Comic } from "@/types/comic";
import { useTranslation, useLocale } from "@/lib/i18n";
import { CheckSquare, CheckCheck, LayoutGrid, List, Copy, Upload, Image, BookOpen, Brain, Loader2, Eye, EyeOff, Settings2, FolderTree, Folder, ChevronRight, ArrowLeft, Shuffle, X } from "lucide-react";
import DuplicateDetector from "@/components/DuplicateDetector";
import MergeGroupDialog from "@/components/MergeGroupDialog";
import UploadDialog from "@/components/UploadDialog";
import { LibraryTabsBar } from "@/components/home/LibraryTabsBar";

import AddToGroupDialog from "@/components/AddToGroupDialog";
import ComicContextMenu from "@/components/ComicContextMenu";
import ScrollReveal from "@/components/ScrollReveal";
import { useToast } from "@/components/Toast";
import { useAIStatus } from "@/hooks/useAIStatus";
import { createGroup } from "@/api/groups";
import { toggleComicFavorite, deleteComicById } from "@/api/comics";
import { deleteSeriesContent } from "@/api/series";
import {
  fetchLibraries,
  fetchAccessibleLibraries,
  fetchLibraryDirectories,
  getCachedLibraryDirectories,
  clearLibraryDirectoriesCache,
  LibraryApiError,
  type Library,
  type LibraryDirectoryBreadcrumb,
  type LibraryDirectoryListResponse,
} from "@/api/libraries";
import { useAuth } from "@/lib/auth-context";
import { calculateStoredReadingProgress } from "@/lib/progress";
import { seriesIdFromShelfId } from "@/lib/series-id";
import { useLibraryTags } from "@/hooks/useLibraryTags";
import { emitTagsUpdated } from "@/lib/sync-event";
import { readTagFilters } from "@/lib/tag-navigation";

const DEFAULT_PAGE_SIZE = 24;

/** Debounce hook: delays value updates to avoid rapid-fire API calls */
function useDebouncedValue<T>(value: T, delay: number): T {
  const [debouncedValue, setDebouncedValue] = useState(value);
  useEffect(() => {
    const timer = setTimeout(() => setDebouncedValue(value), delay);
    return () => clearTimeout(timer);
  }, [value, delay]);
  return debouncedValue;
}

// Convert API comic to display comic
function apiToComic(api: ApiComic, fileView = false): Comic {
  const isSeriesItem = seriesIdFromShelfId(api.id) !== null;
  const progress = isSeriesItem
    ? api.readingStatus === "finished" || (api.pageCount > 0 && api.lastReadPage >= api.pageCount)
      ? 100
      : api.pageCount > 0
        ? Math.min(100, Math.max(0, Math.round((api.lastReadPage / api.pageCount) * 100)))
        : 0
    : api.pageCount > 0
      ? calculateStoredReadingProgress(api.lastReadPage, api.pageCount, api.lastReadAt, api.readingStatus)
      : 0;
  return {
    id: api.id,
    title: api.title,
    titleSortKey: api.titleSortKey,
    coverUrl: api.coverUrl,
    coverAspectRatio: api.coverAspectRatio || 0,
    tags: (api.tags || []).map((t) => t.name),
    tagData: api.tags || [],
    pageCount: api.pageCount,
    fileSize: api.fileSize,
    addedAt: api.addedAt || undefined,
    progress,
    lastRead: api.lastReadAt || undefined,
    lastReadAt: api.lastReadAt,
    isFavorite: api.isFavorite,
    rating: api.rating ?? undefined,
    lastReadPage: api.lastReadPage,
    sortOrder: api.sortOrder,
    totalReadTime: api.totalReadTime,
    readingStatus: api.readingStatus,
    categories: api.categories || [],
    filename: api.filename,
    author: api.author || undefined,
    type: api.type,
    externalRating: api.externalRating,
    externalRatingMax: api.externalRatingMax,
    externalRatingSource: api.externalRatingSource,
    libraryId: api.libraryId,
    comicCount: api.comicCount,
    canManage: api.canManage,
    canDownload: api.canDownload,
    relativePath: api.relativePath,
    format: api.format,
    editionLabel: api.editionLabel,
    editionGroupId: api.editionGroupId,
    formats: fileView ? undefined : api.formats,
    editionCount: fileView ? 1 : api.editionCount,
    preferredComicId: api.preferredComicId,
    fileLocation: api.fileLocation,
    editions: api.editions,
  };
}


interface RandomBookProps {
  filters: Omit<ComicListOptions, "page" | "pageSize">;
  total: number;
}

function RandomBookButton({ filters, total, disabled }: RandomBookProps & { disabled: boolean }) {
  const t = useTranslation();
  const [open, setOpen] = useState(false);
  return (
    <>
      <button
        type="button"
        aria-haspopup="dialog"
        onClick={() => setOpen(true)}
        disabled={!total || disabled}
        className="motion-button flex h-9 sm:h-8 items-center gap-1.5 rounded-lg border border-accent/25 bg-accent/10 px-2.5 sm:px-3 text-xs font-medium text-accent transition-colors hover:bg-accent/20 disabled:opacity-50"
      >
        <Shuffle className="h-3.5 w-3.5" />
        {t.home.randomBook}
      </button>
      {open && <RandomBookDialog filters={filters} total={total} onClose={() => setOpen(false)} />}
    </>
  );
}

function RandomBookDialog({ filters, total, onClose }: RandomBookProps & { onClose: () => void }) {
  const t = useTranslation();
  const { comic, loading, error, retry, shuffle, canShuffle } = useRandomComic(total, filters);
  const book = comic && apiToComic(comic, !filters.seriesView);
  const card = book && libraryCardState(book);

  return (
    <ModalDialog onClose={onClose} ariaLabel={t.home.randomBook} className="w-[90vw] max-w-xs">
      <div className="rounded-2xl border border-border bg-surface p-4">
        <div className="mb-3 flex items-center justify-between">
          <h2 className="flex items-center gap-2 font-semibold">
            <Shuffle className="h-4 w-4 text-accent" /> {t.home.randomBook}
          </h2>
          <button type="button" onClick={onClose} aria-label={t.common.close}
            className="flex h-9 w-9 items-center justify-center rounded-lg text-muted hover:bg-card-hover">
            <X className="h-4 w-4" />
          </button>
        </div>
        <div aria-live="polite" aria-busy={loading}>
          {error ? (
            <div className="py-6 text-center text-sm">
              <p>{t.reader.loadError}</p>
              <button type="button" onClick={retry} className="mt-2 p-2 text-accent">{t.reader.retry}</button>
            </div>
          ) : book && card ? (
            <>
              <div className="mx-auto w-full max-w-[min(14rem,42dvh)]">
                <ComicCard key={book.id} comic={book} isReal appearance="shelf" hideMeta />
              </div>
              <div className="mt-4 flex gap-2 text-sm font-medium">
                {canShuffle && (
                  <button type="button" disabled={loading} onClick={shuffle}
                    className="flex h-10 flex-1 items-center justify-center gap-2 rounded-lg border border-border hover:bg-card-hover disabled:opacity-60">
                    {loading ? <Loader2 className="h-4 w-4 animate-spin" /> : <Shuffle className="h-4 w-4" />}
                    {t.dashboard.shuffle}
                  </button>
                )}
                <Link href={card.readerUrl} className="flex h-10 flex-1 items-center justify-center gap-2 rounded-lg bg-accent text-white hover:opacity-90">
                  <BookOpen className="h-4 w-4" />
                  {card.seriesId ? t.comicCard.detail : t.contextMenu?.read || t.comicDetail.startReading}
                </Link>
              </div>
            </>
          ) : (
            <p className="py-8 text-center text-sm text-muted">{loading ? t.common.loading : t.common.noSearchResults}</p>
          )}
        </div>
      </div>
    </ModalDialog>
  );
}

/** 安全读取 localStorage 中的字符串数组，损坏时 fallback 到 [] */
function readStringArrayFromLocalStorage(key: string): string[] {
  try {
    const raw = localStorage.getItem(key);
    if (!raw) return [];
    const parsed = JSON.parse(raw);
    return Array.isArray(parsed) ? parsed.filter((item): item is string => typeof item === "string") : [];
  } catch {
    return [];
  }
}

export default function BooksPage({ favoritesView = false }: { favoritesView?: boolean }) {
  const t = useTranslation();
  const router = useRouter();
  const { locale: rawLocale } = useLocale();
  const locale = rawLocale === "zh-CN" ? "zh" : "en";
  const toast = useToast();
  const { user } = useAuth();
  const isAdmin = user?.role === "admin";
  // “最近添加 → 查看全部”从所有可访问书库的第一页开始，不套用上次的筛选。
  const [fromRecent] = useState(() => new URLSearchParams(window.location.search).get("recent") === "1");
  const [initialTags] = useState(() => readTagFilters(window.location.search) ?? (fromRecent ? [] : null));
  const [fileView, setFileView] = useState(() => {
    const view = new URLSearchParams(window.location.search).get("view");
    return fromRecent || (view ?? sessionStorage.getItem("homeFilter:view")) === "files";
  });

  useEffect(() => {
    const params = new URLSearchParams(window.location.search);
    if (params.has("recent")) localStorage.removeItem("home:selectedLibraryIds");
    params.delete("recent");
    if (fileView) params.set("view", "files");
    else params.delete("view");
    sessionStorage.setItem("homeFilter:view", fileView ? "files" : "works");
    const query = params.toString();
    window.history.replaceState(window.history.state, "", `${window.location.pathname}${query ? `?${query}` : ""}${window.location.hash}`);
  }, [fileView]);

  // 会话筛选条件保持（sessionStorage）
  const [searchQuery, setSearchQuery] = useState(() => {
    if (typeof window !== "undefined") {
      const search = new URLSearchParams(window.location.search).get("search");
      if (search !== null) return search;
      return initialTags !== null ? "" : sessionStorage.getItem("homeFilter:search") || "";
    }
    return "";
  });
  const debouncedSearch = useDebouncedValue(searchQuery, 300);
  const [selectedTags, setSelectedTags] = useState<string[]>(() => {
    if (initialTags !== null) return initialTags;
    if (typeof window !== "undefined") {
      try {
        const saved = sessionStorage.getItem("homeFilter:tags");
        if (saved) {
          const tags = JSON.parse(saved);
          return Array.isArray(tags) ? tags.filter((tag): tag is string => typeof tag === "string") : [];
        }
      } catch {}
    }
    return [];
  });
  const [viewMode, setViewMode] = useState<"grid" | "list">(() => {
    if (typeof window !== "undefined") {
      const saved = localStorage.getItem("viewMode");
      if (saved === "grid" || saved === "list") return saved;
    }
    return "grid";
  });
  const [selectedLibraryIds, setSelectedLibraryIds] = useState<string[]>(() => {
    if (typeof window !== "undefined") {
      const urlLib = new URLSearchParams(window.location.search).get("lib");
      if (urlLib && urlLib.trim()) return [urlLib.trim()];
    }
    return initialTags !== null ? [] : readStringArrayFromLocalStorage("home:selectedLibraryIds");
  });
  const [directoryPath, setDirectoryPath] = useState<string>(() => {
    if (typeof window !== "undefined") {
      const params = new URLSearchParams(window.location.search);
      if (params.has("dir")) return params.get("dir") || "";
      return initialTags !== null ? "" : sessionStorage.getItem("homeFilter:dir") || "";
    }
    return "";
  });
  const [directoryLibraryHint, setDirectoryLibraryHint] = useState<string>(() => {
    if (typeof window !== "undefined") {
      return initialTags !== null ? "" : sessionStorage.getItem("homeFilter:dirLibId") || "";
    }
    return "";
  });
  const [uploading, setUploading] = useState(false);
  const [uploadDialogOpen, setUploadDialogOpen] = useState(false);
  const [selectedLibraryId, setSelectedLibraryId] = useState("");
  const [libraries, setLibraries] = useState<Library[]>([]);

  // Accessible libraries for homepage tabs (all logged-in users)
  const [accessibleLibraries, setAccessibleLibraries] = useState<Library[]>([]);
  const [accessibleLibrariesLoaded, setAccessibleLibrariesLoaded] = useState(false);
  const [directoryRefreshTick, setDirectoryRefreshTick] = useState(0);
  const [libraryRevision, setLibraryRevision] = useState(0);

  const hasManageableLibrary = useMemo(() => {
    return isAdmin || (accessibleLibraries?.some(lib => lib.canManage) ?? false);
  }, [isAdmin, accessibleLibraries]);

  // Load libraries for upload selector (admin only)
  useEffect(() => {
    if (!hasManageableLibrary) return;
    fetchLibraries()
      .then(setLibraries)
      .catch(() => {});
  }, [hasManageableLibrary]);

  useEffect(() => {
    clearLibraryDirectoriesCache();
  }, [user?.id, libraryRevision]);

  useEffect(() => {
    let disposed = false;
    let requestVersion = 0;
    const loadLibraries = () => {
      const version = ++requestVersion;
      fetchAccessibleLibraries()
        .then((libs) => {
          if (disposed || version !== requestVersion) return;
          setAccessibleLibraries(libs);
          setAccessibleLibrariesLoaded(true);
          setDirectoryRefreshTick((n) => n + 1);
          const validIds = new Set(libs.map((l) => l.id));
          // 清理 selectedLibraryIds 中失效的 ID
          setSelectedLibraryIds((prev) => {
            if (prev.length === 0) return prev;
            const cleaned = prev.filter((id) => validIds.has(id));
            if (cleaned.length !== prev.length) {
              localStorage.setItem("home:selectedLibraryIds", JSON.stringify(cleaned));
            }
            return cleaned.length !== prev.length ? cleaned : prev;
          });
        })
        .catch(() => {});
    };
    const handleVisibility = () => {
      if (document.visibilityState === "visible") loadLibraries();
    };
    const handleStorage = (event: StorageEvent) => {
      if (event.key === LIBRARY_ACCESS_CHANGED_EVENT) {
        window.dispatchEvent(new Event(LIBRARY_ACCESS_CHANGED_EVENT));
      }
    };
    loadLibraries();
    window.addEventListener("focus", loadLibraries);
    window.addEventListener(LIBRARY_ACCESS_CHANGED_EVENT, loadLibraries);
    document.addEventListener("visibilitychange", handleVisibility);
    window.addEventListener("storage", handleStorage);
    return () => {
      disposed = true;
      window.removeEventListener("focus", loadLibraries);
      window.removeEventListener(LIBRARY_ACCESS_CHANGED_EVENT, loadLibraries);
      document.removeEventListener("visibilitychange", handleVisibility);
      window.removeEventListener("storage", handleStorage);
    };
  }, [user?.id, libraryRevision]);

  const handleLibraryTabsChange = useCallback((ids: string[]) => {
    setSelectedLibraryIds(ids);
    localStorage.setItem("home:selectedLibraryIds", JSON.stringify(ids));
    setDirectoryPath("");
    sessionStorage.removeItem("homeFilter:dir");
    sessionStorage.removeItem("homeFilter:dirLibId");
    setCurrentPage(1);
  }, []);

  const [scanningLibrary, setScanningLibrary] = useState(false);
  const favoritesOnly = favoritesView;
  const [sortBy, setSortBy] = useState<string>(() => {
    if (fromRecent) return "addedAt";
    if (typeof window !== "undefined") {
      return sessionStorage.getItem("homeFilter:sortBy") || "title";
    }
    return "title";
  });
  const [sortOrder, setSortOrder] = useState<string>(() => {
    if (fromRecent) return "desc";
    if (typeof window !== "undefined") {
      return sessionStorage.getItem("homeFilter:sortOrder") || "asc";
    }
    return "asc";
  });
  const [selectedCategory, setSelectedCategory] = useState<string | null>(() => {
    if (typeof window !== "undefined") {
      return initialTags !== null ? null : sessionStorage.getItem("homeFilter:category") || null;
    }
    return null;
  });
  const fileInputRef = useRef<HTMLInputElement>(null);
  const initializedRef = useRef(false);

  // AI 语义搜索 (Phase 4)
  const { aiConfigured } = useAIStatus();
  const [aiSearchMode, setAiSearchMode] = useState(false);
  const [aiSearchLoading, setAiSearchLoading] = useState(false);
  const [aiSearchResults, setAiSearchResults] = useState<{comicId:string;title:string;score:number;reason:string;matchedOn:string[]}[]>([]);

  // Batch selection
  const [batchMode, setBatchMode] = useState(false);
  const [selectedIds, setSelectedIds] = useState<Set<string>>(new Set());
  const lastSelectedIdRef = useRef<string | null>(null);
  const [contextDeleteTarget, setContextDeleteTarget] = useState<Comic | null>(null);
  const [contextDeleteFiles, setContextDeleteFiles] = useState(false);
  const [contextDeleteEditions, setContextDeleteEditions] = useState(true);
  const [contextDeleting, setContextDeleting] = useState(false);

  // Duplicate detection
  const [showDuplicates, setShowDuplicates] = useState(false);

  const [showMergeDialog, setShowMergeDialog] = useState(false);

  const [showAddToGroup, setShowAddToGroup] = useState(false);

  // AI 批量标签状态
  const [aiTagsLoading, setAiTagsLoading] = useState(false);
  const [aiCategoryLoading, setAiCategoryLoading] = useState(false);

  // 挂载保护：防止首次挂载时 effect 将页码重置为1并清除 sessionStorage
  const pageResetGuardRef = useRef(true);

  // 受保护的页码 setter：在挂载保护期内阻止将页码重置为1
  const safeSetCurrentPage = useCallback((v: number | ((prev: number) => number)) => {
    if (pageResetGuardRef.current && typeof v === 'number' && v === 1) return;
    setCurrentPage(v as number);
  }, []);

  // 右键菜单状态
  const [contextMenu, setContextMenu] = useState<{
    x: number;
    y: number;
    comic: Comic;
  } | null>(null);

  const handleComicContextMenu = useCallback((e: React.MouseEvent, c: Comic) => {
    setContextMenu({ x: e.clientX, y: e.clientY, comic: c });
  }, []);
  // 右键"加入合集"时暂存的漫画ID
  const [contextAddToGroupIds, setContextAddToGroupIds] = useState<string[] | null>(null);

  // 内容类型 Tab
  const [readingStatusFilter, setReadingStatusFilter] = useState<string>(() => {
    return initialTags !== null ? "" : sessionStorage.getItem("homeFilter:readingStatus") || "";
  });
  const [uncategorized, setUncategorized] = useState(() => initialTags === null && sessionStorage.getItem("homeFilter:uncategorized") === "true");
  const [untagged, setUntagged] = useState(() => initialTags === null && sessionStorage.getItem("homeFilter:untagged") === "true");

  // 筛选条件变更时同步到 sessionStorage
  useEffect(() => {
    sessionStorage.setItem("homeFilter:search", searchQuery);
    const params = new URLSearchParams(window.location.search);
    if (searchQuery) params.set("search", searchQuery);
    else params.delete("search");
    const query = params.toString();
    window.history.replaceState(window.history.state, "", `${window.location.pathname}${query ? `?${query}` : ""}${window.location.hash}`);
  }, [searchQuery]);
  useEffect(() => {
    sessionStorage.setItem("homeFilter:tags", JSON.stringify(selectedTags));
    const params = new URLSearchParams(window.location.search);
    params.delete("tags");
    selectedTags.forEach((tag) => params.append("tags", tag));
    const query = params.toString();
    window.history.replaceState(window.history.state, "", `${window.location.pathname}${query ? `?${query}` : ""}${window.location.hash}`);
  }, [selectedTags]);
  useEffect(() => {
    sessionStorage.setItem("homeFilter:sortBy", sortBy);
  }, [sortBy]);
  useEffect(() => {
    sessionStorage.setItem("homeFilter:sortOrder", sortOrder);
  }, [sortOrder]);
  useEffect(() => {
    sessionStorage.setItem("homeFilter:category", selectedCategory || "");
  }, [selectedCategory]);

  useEffect(() => {
    sessionStorage.setItem("homeFilter:readingStatus", readingStatusFilter);
  }, [readingStatusFilter]);

  useEffect(() => {
    sessionStorage.setItem("homeFilter:uncategorized", String(uncategorized));
  }, [uncategorized]);

  useEffect(() => {
    sessionStorage.setItem("homeFilter:untagged", String(untagged));
  }, [untagged]);
  useEffect(() => {
    localStorage.setItem("home:selectedLibraryIds", JSON.stringify(selectedLibraryIds));
  }, [selectedLibraryIds]);

  // AI 语义搜索 handler
  const handleAiSearch = useCallback(async (query: string) => {
    if (!query.trim() || aiSearchLoading) return;
    setAiSearchLoading(true);
    setAiSearchResults([]);
    try {
      const res = await fetch(apiPath("/api/ai/semantic-search"), {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ query, targetLang: locale }),
      });
      if (res.ok) {
        const data = await res.json();
        setAiSearchResults(data.results || []);
      }
    } catch { /* ignore */ }
    finally { setAiSearchLoading(false); }
  }, [aiSearchLoading, locale]);

  // 当 AI 模式下搜索词变化时触发 AI 搜索
  useEffect(() => {
    if (aiSearchMode && debouncedSearch && debouncedSearch.length >= 2) {
      handleAiSearch(debouncedSearch);
    }
    if (!debouncedSearch) {
      setAiSearchResults([]);
    }
  }, [aiSearchMode, debouncedSearch]); // eslint-disable-line react-hooks/exhaustive-deps



  // Drag state
  const [dragId, setDragId] = useState<string | null>(null);
  const [dragOverId, setDragOverId] = useState<string | null>(null);

  // 删除动画状态
  const [removingIds, setRemovingIds] = useState<Set<string>>(new Set());

  // Explicit page/search/dir URLs take precedence over the saved list page.
  const [currentPage, setCurrentPage] = useState(() => {
    if (typeof window !== "undefined") {
      const params = new URLSearchParams(window.location.search);
      if (params.has("page") || params.has("recent") || params.has("search") || params.has("dir") || params.has("tags")) {
        const page = Number(params.get("page") || 1);
        return Number.isInteger(page) && page > 0 ? page : 1;
      }
      // 优先从 sessionStorage 恢复
      const saved = sessionStorage.getItem(favoritesView ? "favoritesPage" : "homePage");
      if (saved) {
        const n = parseInt(saved, 10);
        if (n > 0) return n;
      }
    }
    return 1;
  });
  const [pageSize, setPageSize] = useState(DEFAULT_PAGE_SIZE);

  // 单书库目录分类解析：显式选中单书库，或用户仅拥有 1 个可访问书库时自动启用目录分类视图
  const activeSingleLibrary = useMemo(() => {
    if (selectedLibraryIds.length === 1) {
      return accessibleLibraries.find((lib) => lib.id === selectedLibraryIds[0]) ?? null;
    }
    if (selectedLibraryIds.length === 0 && accessibleLibraries.length === 1) {
      return accessibleLibraries[0];
    }
    return null;
  }, [accessibleLibraries, selectedLibraryIds]);

  const activeDirectoryLibraryId = useMemo(() => {
    if (selectedLibraryIds.length === 1) return selectedLibraryIds[0];
    if (activeSingleLibrary) return activeSingleLibrary.id;
    if (selectedLibraryIds.length === 0 && !accessibleLibrariesLoaded && directoryPath && directoryLibraryHint) {
      return directoryLibraryHint;
    }
    return "";
  }, [selectedLibraryIds, activeSingleLibrary, accessibleLibrariesLoaded, directoryPath, directoryLibraryHint]);

  const supportsDirectoryNav = useMemo(() => {
    if (!activeSingleLibrary) return false;
    return (activeSingleLibrary.type === "comic" || Boolean(activeSingleLibrary.seriesEnabled)) && (activeSingleLibrary.seriesDepth ?? 1) > 1;
  }, [activeSingleLibrary]);

  const multiDepthComicLibraries = useMemo(
    () => accessibleLibraries.filter((lib) => (lib.type === "comic" || Boolean(lib.seriesEnabled)) && (lib.seriesDepth ?? 1) > 1),
    [accessibleLibraries]
  );

  // 当可访问书库加载完成后，校验 directoryPath（深度导航仅在支持目录作品且 depth>1 下裁剪深度，普通书库保留详情页跳入的 dir 筛选）
  useEffect(() => {
    if (!accessibleLibrariesLoaded || !directoryPath) return;
    if (!activeSingleLibrary) {
      setDirectoryPath("");
      return;
    }
    if ((activeSingleLibrary.type === "comic" || Boolean(activeSingleLibrary.seriesEnabled)) && (activeSingleLibrary.seriesDepth ?? 1) > 1) {
      const maxDirDepth = (activeSingleLibrary.seriesDepth ?? 1) - 1;
      const segments = directoryPath.split("/").filter(Boolean);
      if (segments.length > maxDirDepth) {
        setDirectoryPath(segments.slice(0, maxDirDepth).join("/"));
      }
    }
  }, [accessibleLibrariesLoaded, activeSingleLibrary, directoryPath]);

  const effectiveDirectoryPath = activeDirectoryLibraryId ? directoryPath : "";
  const effectiveLibraryIds = useMemo(() => {
    if (effectiveDirectoryPath && activeDirectoryLibraryId) {
      return [activeDirectoryLibraryId];
    }
    return selectedLibraryIds.length > 0 ? selectedLibraryIds : undefined;
  }, [effectiveDirectoryPath, activeDirectoryLibraryId, selectedLibraryIds]);

  const directoryQueryKey = JSON.stringify([user?.id, user?.role, activeDirectoryLibraryId, effectiveDirectoryPath]);
  const [directoryPagination, setDirectoryPagination] = useState<{ key: string; page: number } | null>(() => {
    try {
      const saved = JSON.parse(sessionStorage.getItem("homeFilter:directoryPagination") || "null");
      return saved && typeof saved.key === "string" && Number.isInteger(saved.page) && saved.page > 0 ? saved : null;
    } catch {
      return null;
    }
  });
  const directoryPage = directoryPagination?.key === directoryQueryKey ? directoryPagination.page : 1;
  useEffect(() => {
    if (directoryPagination) {
      sessionStorage.setItem("homeFilter:directoryPagination", JSON.stringify(directoryPagination));
    }
  }, [directoryPagination]);

  const [directoryListingResult, setDirectoryListing] = useState<LibraryDirectoryListResponse | null>(() => {
    const initialLibId =
      selectedLibraryIds.length === 1
        ? selectedLibraryIds[0]
        : directoryLibraryHint;
    if (!initialLibId) return null;
    return getCachedLibraryDirectories(initialLibId, { parent: directoryPath, page: directoryPage });
  });
  const [directoryLoading, setDirectoryLoading] = useState(false);
  const [directoryListingKey, setDirectoryListingKey] = useState(directoryQueryKey);
  const directoryListing = directoryListingKey === directoryQueryKey
    && directoryListingResult?.libraryId === activeDirectoryLibraryId
    && directoryListingResult.parent === effectiveDirectoryPath
    && directoryListingResult.page === directoryPage ? directoryListingResult : null;

  const handleNavigateDirectory = useCallback(
    (nextPath: string) => {
      setDirectoryPath(nextPath);
      if (nextPath && activeDirectoryLibraryId) {
        setDirectoryLibraryHint(activeDirectoryLibraryId);
        sessionStorage.setItem("homeFilter:dirLibId", activeDirectoryLibraryId);
      } else if (!nextPath) {
        sessionStorage.removeItem("homeFilter:dirLibId");
      }
      setCurrentPage(1);
    },
    [activeDirectoryLibraryId]
  );

  useEffect(() => {
    setDirectoryListingKey(directoryQueryKey);
    if (!supportsDirectoryNav || !activeSingleLibrary) {
      if (accessibleLibrariesLoaded) {
        setDirectoryListing(null);
        setDirectoryLoading(false);
      }
      return;
    }
    const targetLibId = activeSingleLibrary.id;
    const cached = getCachedLibraryDirectories(targetLibId, { parent: effectiveDirectoryPath, page: directoryPage });
    if (cached) {
      setDirectoryListing(cached);
      setDirectoryLoading(false);
    } else {
      setDirectoryListing(null);
      setDirectoryLoading(true);
    }
    const controller = new AbortController();
    fetchLibraryDirectories(targetLibId, {
      parent: effectiveDirectoryPath,
      page: directoryPage,
      signal: controller.signal,
    })
      .then((res) => {
        if (controller.signal.aborted) return;
        const lastPage = Math.max(1, res.totalPages);
        if (directoryPage > lastPage) {
          setDirectoryPagination({ key: directoryQueryKey, page: lastPage });
          return;
        }
        setDirectoryListing(res);
        setDirectoryLoading(false);
      })
      .catch((err) => {
        if (controller.signal.aborted) return;
        if (err instanceof LibraryApiError) {
          if (err.status === 400 && effectiveDirectoryPath) {
            setDirectoryPath("");
          } else if (err.status === 401 || err.status === 403) {
            setDirectoryListing(null);
            setDirectoryPath("");
          }
        }
        setDirectoryLoading(false);
      });
    return () => controller.abort();
  }, [supportsDirectoryNav, activeSingleLibrary, accessibleLibrariesLoaded, effectiveDirectoryPath, directoryRefreshTick, user?.id, directoryPage, directoryQueryKey]);

  const activeDirectoryBreadcrumbs = useMemo<LibraryDirectoryBreadcrumb[]>(() => {
    if (!effectiveDirectoryPath) return [];
    if (directoryListing && directoryListing.parent === effectiveDirectoryPath && directoryListing.breadcrumbs.length > 0) {
      return directoryListing.breadcrumbs;
    }
    const parts = effectiveDirectoryPath.split("/").filter(Boolean);
    return parts.map((name, idx) => ({
      name,
      path: parts.slice(0, idx + 1).join("/"),
    }));
  }, [effectiveDirectoryPath, directoryListing]);

  // viewMode 持久化
  useEffect(() => {
    localStorage.setItem("viewMode", viewMode);
  }, [viewMode]);

  const { categories, refetch: refetchCategories, initCategories } = useCategories();

  // 挂载保护期结束后解除保护（延迟 600ms，确保所有首次 effect 都已执行完毕）
  useEffect(() => {
    const timer = setTimeout(() => {
      pageResetGuardRef.current = false;
    }, 600);
    return () => clearTimeout(timer);
  }, []);

  // 分页与目录路径变化时同步 URL 并持久化到 sessionStorage（确保从阅读页/详情页返回时可恢复）
  useEffect(() => {
    const params = new URLSearchParams(window.location.search);
    if (currentPage > 1) {
      params.set("page", String(currentPage));
      sessionStorage.setItem(favoritesView ? "favoritesPage" : "homePage", String(currentPage));
    } else {
      params.delete("page");
      sessionStorage.removeItem(favoritesView ? "favoritesPage" : "homePage");
    }
    if (selectedLibraryIds.length === 1) {
      params.set("lib", selectedLibraryIds[0]);
    } else {
      params.delete("lib");
    }
    const activeDir = typeof effectiveDirectoryPath !== "undefined" ? effectiveDirectoryPath : "";
    if (activeDir) {
      params.set("dir", activeDir);
      sessionStorage.setItem("homeFilter:dir", activeDir);
    } else {
      params.delete("dir");
      sessionStorage.removeItem("homeFilter:dir");
    }
    const query = params.toString();
    const newUrl = `${window.location.pathname}${query ? `?${query}` : ""}${window.location.hash}`;
    window.history.replaceState(window.history.state, "", newUrl);
  }, [currentPage, favoritesView, effectiveDirectoryPath, selectedLibraryIds]);

  // Load pageSize from site settings
  useEffect(() => {
    fetch(apiPath("/api/site-settings"))
      .then((r) => r.json())
      .then((data) => {
        if (data.pageSize) setPageSize(data.pageSize);
      })
      .catch(() => {});
  }, []);

  // 文件视图和首页最近添加使用同一个逐文件分页接口。
  const shelfFilters = {
    seriesView: !fileView,
    search: debouncedSearch || undefined,
    tags: selectedTags.length > 0 ? selectedTags : undefined,
    favoritesOnly: favoritesOnly || undefined,
    sortBy: sortBy || undefined,
    sortOrder: sortOrder || undefined,
    category: selectedCategory || undefined,
    readingStatus: readingStatusFilter || undefined,
    uncategorized: uncategorized || undefined,
    untagged: untagged || undefined,
    libraryIds: effectiveLibraryIds,
    directoryPath: effectiveDirectoryPath || undefined,
  };
  const { comics: apiComics, setComics, loading, fetching, error: shelfError, total: apiTotal, totalPages, refetch } = useComics({
    ...shelfFilters,
    page: currentPage,
    pageSize,
  });

  const favoriteRequests = useRef(new Set<string>());
  const [favoritePendingIds, setFavoritePendingIds] = useState(new Set<string>());
  const handleToggleFavorite = useCallback(async (id: string) => {
    if (seriesIdFromShelfId(id) || favoriteRequests.current.has(id)) return;
    favoriteRequests.current.add(id);
    setFavoritePendingIds(new Set(favoriteRequests.current));
    try {
      const result = await toggleComicFavorite(id);
      if (result === null) throw new Error("Favorite update failed");
      setComics((previous) => previous.map((comic) => comic.id === id ? { ...comic, isFavorite: result } : comic));
      invalidateComicsCache();
      if (favoritesOnly) await refetch();
    } catch {
      toast.error(t.contextMenu?.favoriteFailed || "操作失败，请重试");
    } finally {
      favoriteRequests.current.delete(id);
      setFavoritePendingIds(new Set(favoriteRequests.current));
    }
  }, [setComics, favoritesOnly, refetch, toast, t.contextMenu?.favoriteFailed]);

  // 只显示有内容的分类（count > 0）
  const effectiveCategories = categories.filter(c => c.count > 0);

  const activePage = currentPage;
  const setActivePage = setCurrentPage;

  // Reset to page 1 when filters change（使用受保护的 setter，在挂载保护期内不会重置页码）
  const filterKeyRef = useRef(
    JSON.stringify([debouncedSearch, selectedTags, favoritesOnly, selectedCategory, sortBy, sortOrder, readingStatusFilter, uncategorized, untagged, selectedLibraryIds, effectiveDirectoryPath])
  );
  useEffect(() => {
    const newKey = JSON.stringify([debouncedSearch, selectedTags, favoritesOnly, selectedCategory, sortBy, sortOrder, readingStatusFilter, uncategorized, untagged, selectedLibraryIds, effectiveDirectoryPath]);
    if (filterKeyRef.current === newKey) return; // 值没变，不重置
    filterKeyRef.current = newKey;
    safeSetCurrentPage(1);
  }, [debouncedSearch, selectedTags, favoritesOnly, selectedCategory, sortBy, sortOrder, readingStatusFilter, uncategorized, untagged, selectedLibraryIds, effectiveDirectoryPath, safeSetCurrentPage]);

  // Use real comics if API has been initialized (even if current page is empty due to filters)
  const useRealData = apiTotal > 0 || apiComics.length > 0 || initializedRef.current;
  if (useRealData && !initializedRef.current) {
    initializedRef.current = true;
  }
  const displayComics: Comic[] = useMemo(() => {
    return apiComics.map((item) => apiToComic(item, fileView));
  }, [apiComics, fileView]);

  const { tags: allTags, loaded: tagsLoaded, refresh: fetchTags } = useLibraryTags(user?.id);

  // Renamed, merged or deleted selections must not leave an invisible, empty filter.
  // Only reconcile after a successful response, preserving filters while offline.
  useEffect(() => {
    if (!tagsLoaded) return;
    const validTags = new Set(allTags);
    const remaining = selectedTags.filter((tag) => validTags.has(tag));
    if (remaining.length !== selectedTags.length) {
      setSelectedTags(remaining);
      setCurrentPage(1);
    }
  }, [allTags, tagsLoaded, selectedTags]);

  // Filter comics (server-side filtering is primary)
  const filteredComics = useMemo(() => {
    return displayComics;
  }, [displayComics]);

  // ── 滚动位置保存 & 恢复 ──
  // 离开页面时保存滚动位置
  useEffect(() => {
    const handleBeforeUnload = () => {
      sessionStorage.setItem("homeScrollY", String(window.scrollY));
    };
    // 使用 visibilitychange 和 beforeunload 双重保存
    const handleVisibility = () => {
      if (document.visibilityState === "hidden") {
        sessionStorage.setItem("homeScrollY", String(window.scrollY));
      }
    };
    window.addEventListener("beforeunload", handleBeforeUnload);
    document.addEventListener("visibilitychange", handleVisibility);
    return () => {
      // 组件卸载时保存（SPA 内部导航）
      sessionStorage.setItem("homeScrollY", String(window.scrollY));
      window.removeEventListener("beforeunload", handleBeforeUnload);
      document.removeEventListener("visibilitychange", handleVisibility);
    };
  }, []);

  // 数据加载完成后恢复滚动位置（仅首次加载时恢复一次）
  const scrollRestoredRef = useRef(false);
  useEffect(() => {
    if (scrollRestoredRef.current) return;
    if (loading) return;
    // 缓存已可渲染时即恢复位置，不等待后台刷新
    // 数据已加载完成，尝试恢复滚动位置
    const savedY = initialTags !== null && !new URLSearchParams(window.location.search).has("page")
      ? null : sessionStorage.getItem("homeScrollY");
    if (savedY === null && initialTags !== null) window.scrollTo(0, 0);
    if (savedY) {
      const y = parseInt(savedY, 10);
      if (!isNaN(y) && y > 0) {
        // 延迟恢复，确保 DOM 已渲染
        requestAnimationFrame(() => {
          window.scrollTo(0, y);
        });
      }
    }
    scrollRestoredRef.current = true;
  }, [loading]);

  // Sort comics (server-side sorting is primary)
  const sortedComics = useMemo(() => {
    return filteredComics;
  }, [filteredComics]);

  const sortFieldLabel = {
    title: t.home.sortByTitle,
    addedAt: t.home.sortByAdded,
    lastReadAt: t.home.sortByLastRead,
    rating: t.home.sortByRating,
    custom: t.home.sortByCustom,
  }[sortBy] || t.home.sortByTitle;
  const sortDirectionLabel = sortOrder === "asc" ? t.home.ascending : t.home.descending;
  const nextSortDirectionLabel = sortOrder === "asc" ? t.home.descending : t.home.ascending;
  const sortStatus = `${sortFieldLabel} · ${sortDirectionLabel}`;
  const sortToggleLabel = `${sortStatus} → ${nextSortDirectionLabel}`;

  const effectiveTotalPages = Math.max(1, totalPages);

  useEffect(() => {
    if (!loading && !fetching && !pageResetGuardRef.current && currentPage > effectiveTotalPages) {
      setCurrentPage(effectiveTotalPages);
    }
  }, [currentPage, effectiveTotalPages, loading, fetching]);

  const handleTagToggle = (tag: string) => {
    setSelectedTags((prev) =>
      prev.includes(tag) ? prev.filter((t) => t !== tag) : [...prev, tag]
    );
  };

  // Upload handler
  const handleUpload = useCallback(() => {
    setUploadDialogOpen(true);
  }, []);

  const refreshLibrary = useCallback(async () => {
    setLibraryRevision((revision) => revision + 1);
    fetchTags();
    await refetch();
  }, [refetch, fetchTags]);

  const handleScanLibrary = useCallback(async () => {
    setScanningLibrary(true);
    try {
      const response = await fetch(apiPath("/api/sync"), { method: "POST" });
      if (!response.ok) throw new Error();
      await refreshLibrary();
    } catch {
      toast.error(t.home.scanFailed);
    } finally {
      setScanningLibrary(false);
    }
  }, [refreshLibrary, toast, t.home.scanFailed]);

  const handleFileChange = useCallback(
    async (e: React.ChangeEvent<HTMLInputElement>) => {
      const files = e.target.files;
      if (!files || files.length === 0) return;

      setUploading(true);
      try {
        const libId = selectedLibraryId || undefined;
        const result = await uploadComics(files, undefined, libId);
        if (result.success) {
          // 触发后端扫描，确保新文件入库
          try {
            await fetch(apiPath("/api/sync"), { method: "POST" });
          } catch {
            // 扫描失败不影响提示
          }
          await refetch();
          fetchTags();
          toast.success(
            `${t.home.uploadSuccess || "上传成功"}: ${result.successCount}/${result.totalCount}`
          );
        } else {
          toast.error(result.message || t.home.uploadFailed);
        }
      } catch {
        toast.error(t.home.uploadFailed);
      } finally {
        setUploading(false);
        if (fileInputRef.current) fileInputRef.current.value = "";
      }
    },
    [refetch, fetchTags, toast, t, selectedLibraryId]
  );

  // Batch selection handlers (supports Shift+click range selection)
  const toggleSelect = useCallback((id: string, shiftKey?: boolean) => {
    setSelectedIds((prev) => {
      const next = new Set(prev);
      if (shiftKey && lastSelectedIdRef.current && lastSelectedIdRef.current !== id) {
        const anchorIdx = sortedComics.findIndex((c) => c.id === lastSelectedIdRef.current);
        const targetIdx = sortedComics.findIndex((c) => c.id === id);
        if (anchorIdx !== -1 && targetIdx !== -1) {
          const [start, end] = anchorIdx < targetIdx ? [anchorIdx, targetIdx] : [targetIdx, anchorIdx];
          for (let i = start; i <= end; i++) {
            next.add(sortedComics[i].id);
          }
          return next;
        }
      }
      if (next.has(id)) next.delete(id);
      else next.add(id);
      return next;
    });
    lastSelectedIdRef.current = id;
  }, [sortedComics]);

  const handleSelectAll = useCallback(() => {
    const allComicIds = new Set(sortedComics.map((c) => c.id));
    const allComicsSelected = allComicIds.size > 0 && selectedIds.size === allComicIds.size;
    if (allComicsSelected) {
      setSelectedIds(new Set());
    } else {
      setSelectedIds(allComicIds);
    }
    lastSelectedIdRef.current = null;
  }, [sortedComics, selectedIds.size]);

  const handleInvertSelection = useCallback(() => {
    setSelectedIds((prev) => {
      const next = new Set<string>();
      for (const c of sortedComics) {
        if (!prev.has(c.id)) next.add(c.id);
      }
      return next;
    });
    lastSelectedIdRef.current = null;
  }, [sortedComics]);

  const exitBatchMode = useCallback(() => {
    setBatchMode(false);
    setSelectedIds(new Set());
    lastSelectedIdRef.current = null;
  }, []);

  const handleBatchDelete = useCallback(async (deleteFiles?: boolean, deleteEditions = true) => {
    const ids = Array.from(selectedIds);
    if (ids.length === 0) return;
    // 先播放删除动画
    setRemovingIds(new Set(ids));
    // 等动画播完后再真正删除
    setTimeout(async () => {
      const res = await batchOperation("delete", ids, {
        deleteFiles: Boolean(deleteFiles),
        deleteEditions: !fileView && deleteEditions,
      });
      setRemovingIds(new Set());
      if (res.success) {
        exitBatchMode();
        await refetch();
        toast.success(t.comicDetail?.deleteSuccess || "已删除");
      } else {
        toast.error(res.error || "批量删除失败");
      }
    }, 400);
  }, [selectedIds, exitBatchMode, refetch, toast, t, fileView]);

  const handleBatchFavorite = useCallback(async () => {
    await batchOperation("favorite", Array.from(selectedIds), { isFavorite: true });
    exitBatchMode();
    await refetch();
  }, [selectedIds, exitBatchMode, refetch]);

  const handleBatchUnfavorite = useCallback(async () => {
    await batchOperation("unfavorite", Array.from(selectedIds));
    exitBatchMode();
    await refetch();
  }, [selectedIds, exitBatchMode, refetch]);

  const handleBatchAddTags = useCallback(
    async (tags: string[]) => {
      const result = await batchOperation("addTags", Array.from(selectedIds), { tags });
      if (result.success) emitTagsUpdated("*", "batch");
      exitBatchMode();
      await refetch();
    },
    [selectedIds, exitBatchMode, refetch]
  );

  // AI 批量标签标注
  const handleAIBatchSuggestTags = useCallback(async () => {
    const ids = Array.from(selectedIds);
    if (ids.length === 0) return;
    setAiTagsLoading(true);
    try {
      const res = await fetch(apiPath("/api/ai/batch-suggest-tags"), {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          comicIds: ids,
          targetLang: locale === "en" ? "en" : "zh",
          apply: true,
        }),
      });
      if (!res.ok) {
        const err = await res.json();
        throw new Error(err.error || "Request failed");
      }
      const reader = res.body?.getReader();
      const decoder = new TextDecoder();
      if (!reader) throw new Error("No reader");
      let successCount = 0;
      let failCount = 0;
      while (true) {
        const { done, value } = await reader.read();
        if (done) break;
        const chunk = decoder.decode(value, { stream: true });
        const lines = chunk.split("\n");
        for (const line of lines) {
          if (!line.startsWith("data: ")) continue;
          try {
            const data = JSON.parse(line.slice(6));
            if (data.done) {
              successCount = data.success || successCount;
              failCount = data.failed || failCount;
            } else if (data.suggestedTags) {
              successCount++;
            } else if (data.error) {
              failCount++;
            }
          } catch {
            // ignore
          }
        }
      }
      toast.success(
        `${t.batch?.aiSuggestTagsDone || "AI 标签完成"}: ${successCount} ✓${failCount > 0 ? ` / ${failCount} ✗` : ""}`
      );
      exitBatchMode();
      await refetch();
    } catch (err: unknown) {
      toast.error(err instanceof Error ? err.message : "AI tags failed");
    } finally {
      // A streamed batch can apply some tags before the connection fails.
      emitTagsUpdated("*", "batch");
      setAiTagsLoading(false);
    }
  }, [selectedIds, exitBatchMode, refetch, toast, t, locale]);

  // AI 批量分类
  const handleAIBatchSuggestCategory = useCallback(async () => {
    const ids = Array.from(selectedIds);
    if (ids.length === 0) return;
    setAiCategoryLoading(true);
    try {
      const res = await fetch(apiPath("/api/ai/batch-suggest-category"), {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          comicIds: ids,
          targetLang: locale === "en" ? "en" : "zh",
          apply: true,
        }),
      });
      if (!res.ok) {
        const err = await res.json();
        throw new Error(err.error || "Request failed");
      }
      const reader = res.body?.getReader();
      const decoder = new TextDecoder();
      if (!reader) throw new Error("No reader");
      let successCount = 0;
      let failCount = 0;
      while (true) {
        const { done, value } = await reader.read();
        if (done) break;
        const chunk = decoder.decode(value, { stream: true });
        const lines = chunk.split("\n");
        for (const line of lines) {
          if (!line.startsWith("data: ")) continue;
          try {
            const data = JSON.parse(line.slice(6));
            if (data.done) {
              successCount = data.success || successCount;
              failCount = data.failed || failCount;
            } else if (data.suggestedCategories) {
              successCount++;
            } else if (data.error) {
              failCount++;
            }
          } catch {
            // ignore
          }
        }
      }
      toast.success(
        `${t.batch?.aiSuggestCategoryDone || "AI 分类完成"}: ${successCount} ✓${failCount > 0 ? ` / ${failCount} ✗` : ""}`
      );
      exitBatchMode();
      await refetch();
      refetchCategories();
    } catch (err: unknown) {
      toast.error(err instanceof Error ? err.message : "AI category failed");
    } finally {
      setAiCategoryLoading(false);
    }
  }, [selectedIds, exitBatchMode, refetch, refetchCategories, toast, t, locale]);

  const handleBatchSetCategory = useCallback(
    async (categorySlugs: string[]) => {
      await batchOperation("setCategory", Array.from(selectedIds), { categorySlugs });
      exitBatchMode();
      await refetch();
      refetchCategories();
    },
    [selectedIds, exitBatchMode, refetch, refetchCategories]
  );


  const handleBatchRemoveTags = useCallback(
    async (tags: string[]) => {
      const result = await batchOperation("removeTags", Array.from(selectedIds), { tags });
      if (result.success) emitTagsUpdated("*", "batch");
      exitBatchMode();
      await refetch();
    },
    [selectedIds, exitBatchMode, refetch]
  );

  const handleBatchSetReadingStatus = useCallback(
    async (status: string) => {
      await batchOperation("setReadingStatus", Array.from(selectedIds), { readingStatus: status });
      exitBatchMode();
      await refetch();
    },
    [selectedIds, exitBatchMode, refetch]
  );

  // 合并为合集
  const handleMergeToGroup = useCallback(
    async (groupName: string) => {
      const ids = Array.from(selectedIds);
      if (ids.length < 2) return;
      const comicIds: string[] = [];
      const seriesIds: string[] = [];
      for (const id of ids) {
        const seriesId = seriesIdFromShelfId(id);
        if (seriesId) seriesIds.push(seriesId);
        else comicIds.push(id);
      }
      const result = await createGroup(groupName, comicIds, seriesIds);
      if (result.success) {
        toast.success(t.comicGroup?.created?.replace("{count}", "1") || "已创建 1 个合集");
        exitBatchMode();
      }
    },
    [selectedIds, exitBatchMode, toast, t]
  );

  // Drag & Drop handlers
  const handleDragStart = useCallback((id: string) => {
    setDragId(id);
  }, []);

  const handleDragOver = useCallback((id: string) => {
    setDragOverId(id);
  }, []);

  const handleDragEnd = useCallback(async () => {
    if (!dragId || !dragOverId || dragId === dragOverId) {
      setDragId(null);
      setDragOverId(null);
      return;
    }

    const items = [...sortedComics];
    const fromIndex = items.findIndex((c) => c.id === dragId);
    const toIndex = items.findIndex((c) => c.id === dragOverId);

    if (fromIndex === -1 || toIndex === -1) {
      setDragId(null);
      setDragOverId(null);
      return;
    }

    // Reorder
    const [moved] = items.splice(fromIndex, 1);
    items.splice(toIndex, 0, moved);

    // Build new sort orders
    const orders = items.map((c, i) => ({ id: c.id, sortOrder: i }));

    // Switch to custom sort to see the effect
    setSortBy("custom");
    setSortOrder("asc");

    setDragId(null);
    setDragOverId(null);

    await updateSortOrders(orders);
    await refetch();
  }, [dragId, dragOverId, sortedComics, refetch]);

  const selectedHasSeries = useMemo(
    () => Array.from(selectedIds).some((id) => seriesIdFromShelfId(id) !== null),
    [selectedIds]
  );
  const selectedSummary = useMemo(() => {
    let seriesCount = 0;
    let multiFormatCount = 0;
    let estimatedFileCount = 0;
    for (const c of sortedComics) {
      if (!selectedIds.has(c.id)) continue;
      const isSeries = seriesIdFromShelfId(c.id) !== null;
      const edCount = c.editionCount ?? 1;
      if (isSeries) {
        seriesCount++;
        estimatedFileCount += Math.max(1, c.comicCount || 1);
      } else {
        if (edCount > 1) multiFormatCount++;
        estimatedFileCount += Math.max(1, edCount);
      }
    }
    return {
      totalWorks: selectedIds.size,
      seriesCount,
      multiFormatCount,
      estimatedFileCount: Math.max(selectedIds.size, estimatedFileCount),
    };
  }, [sortedComics, selectedIds]);
  const pageHasSeries = useMemo(
    () => sortedComics.some((comic) => seriesIdFromShelfId(comic.id) !== null),
    [sortedComics]
  );
  const hasContentFilters = !!searchQuery || !!readingStatusFilter
    || uncategorized || untagged || !!selectedCategory || selectedTags.length > 0 || !!effectiveDirectoryPath;
  const hasActiveFilters = hasContentFilters || selectedLibraryIds.length > 0;
  const fileCount = accessibleLibraries.reduce((total, lib) =>
    selectedLibraryIds.length && !selectedLibraryIds.includes(lib.id) ? total : total + (lib.rawComicCount ?? lib.comicCount), 0);
  const showFileCount = !fileView && !favoritesOnly && !hasContentFilters && !shelfError && fileCount > apiTotal;
  const shelfLabel = fileView ? t.home.allFiles : t.directoryNav?.allWorks || "全部作品";
  const libraryIsEmpty = apiTotal === 0 && !favoritesOnly && !hasActiveFilters;

  return (
    <>

      <Navbar
        searchQuery={searchQuery}
        onSearchChange={setSearchQuery}
        searchPlaceholder={t.navbar.bookSearchPlaceholder}
        onUpload={handleUpload}
        uploading={uploading}
        aiSearchMode={aiSearchMode}
        onAiSearchModeChange={aiConfigured ? setAiSearchMode : undefined}
        onScanLibrary={handleScanLibrary}
        scanning={scanningLibrary}
        withinShell
        secondaryNavigation={accessibleLibraries.length > 0 ? (
          <LibraryTabsBar
            libraries={accessibleLibraries}
            fileView={fileView}
            selectedIds={selectedLibraryIds}
            onChange={handleLibraryTabsChange}
          />
        ) : undefined}
      />

      {/* Main Content */}
      <div id="library-content-panel" role={accessibleLibraries.length > 0 ? "tabpanel" : undefined} aria-labelledby={accessibleLibraries.length > 0 ? (selectedLibraryIds.length ? selectedLibraryIds.map((id) => `library-tab-library-${id}`).join(" ") : "library-tab-all") : undefined} className={`w-full px-4 sm:px-6 lg:px-8 ${accessibleLibraries.length > 0 ? "pt-[100px] sm:pt-[108px] lg:pt-16" : "pt-14 sm:pt-16"} ${batchMode ? "pb-32" : "pb-20 sm:pb-12"}`}>
      <main className="min-w-0 space-y-4 pt-6 sm:pt-8">
        <h1 className="sr-only">{favoritesOnly ? t.home.favorites : "书库"}</h1>
        {/* Data Source Indicator — 空库提示 */}
        {!loading && displayComics.length === 0 && libraryIsEmpty && (
          <div className="mb-4 flex items-center gap-2 rounded-lg border border-amber-500/20 bg-amber-500/5 px-4 py-3">
            <span className="text-sm text-amber-400">
              {t.home.mockDataNotice}{" "}
              <code className="rounded bg-amber-500/10 px-1.5 py-0.5 font-mono text-xs">.zip</code>{" / "}
              <code className="rounded bg-amber-500/10 px-1.5 py-0.5 font-mono text-xs">.cbz</code>{" / "}
              <code className="rounded bg-amber-500/10 px-1.5 py-0.5 font-mono text-xs">.epub</code>{" / "}
              <code className="rounded bg-amber-500/10 px-1.5 py-0.5 font-mono text-xs">.txt</code>{" "}
              {t.home.mockDataNotice2}{" "}
              <code className="rounded bg-amber-500/10 px-1.5 py-0.5 font-mono text-xs">
                comics/
              </code>{" "}
              {t.home.mockDataNotice3}
            </span>
          </div>
        )}

        {/* Loading — 骨架屏 */}
        {loading && (
          <div className="space-y-6">
            <section className="home-hero dashboard-glass rounded-2xl p-4 sm:p-6">
              <div className="flex flex-col gap-3 sm:flex-row sm:items-end sm:justify-between">
                <div className="min-w-0">
                  <div className="skeleton-shimmer mb-2 h-6 w-40 rounded" />
                  <div className="skeleton-shimmer h-4 w-64 max-w-full rounded" />
                </div>
                <div className="flex flex-wrap gap-2">
                  <div className="skeleton-shimmer h-9 w-20 rounded-lg" />
                  <div className="skeleton-shimmer h-9 w-20 rounded-lg" />
                </div>
              </div>
            </section>

            {/* 骨架：Tab 栏 */}
            <div className="flex items-center gap-2">
              {[1, 2, 3].map((i) => (
                <div key={i} className="skeleton-shimmer h-8 w-16 rounded-lg" />
              ))}
            </div>
            {/* 骨架：漫画网格 */}
            <div className="library-card-grid">
              {Array.from({ length: 12 }).map((_, i) => (
                <div key={i} className="library-book-card">
                  <div className="library-book-cover skeleton-shimmer" />
                  <div className="space-y-2 p-3">
                    <div className="skeleton-shimmer h-4 w-3/4 rounded" />
                    <div className="flex gap-1.5">
                      <div className="skeleton-shimmer h-4 w-12 rounded-md" />
                      <div className="skeleton-shimmer h-4 w-10 rounded-md" />
                    </div>
                  </div>
                </div>
              ))}
            </div>
          </div>
        )}

        {!loading && (
          <>
            {/* Library Control Console */}
            <section className="rounded-xl dashboard-glass px-3 py-2.5 sm:px-4 sm:py-3 space-y-2">
            {/* Stats + Sort Controls */}
            <div className="library-toolbar">
              <div className="library-toolbar-stats min-w-0">
                <StatsBar
                  totalComics={apiTotal}
                  filteredCount={apiTotal}
                  sortStatus={sortStatus}
                  unit={fileView ? t.home.fileUnit : t.directoryNav?.workCountUnit}
                />
              </div>

              {/* Sort and filter controls wrap within the available width. */}
              <div className="library-toolbar-filters min-w-0">
                <div className="flex flex-wrap items-center gap-1.5 sm:gap-2 lg:justify-end">
                <RandomBookButton
                  filters={shelfFilters}
                  total={apiTotal}
                  disabled={fetching || !!shelfError || searchQuery !== debouncedSearch}
                />

                {/* Detect Duplicates */}
                <button
                  onClick={() => setShowDuplicates(true)}
                  className="motion-button flex h-8 items-center gap-1.5 rounded-lg border border-border/40 bg-card px-2.5 sm:px-3 text-xs font-medium text-muted transition-all hover:text-foreground"
                  title={t.duplicates.detect}
                >
                  <Copy className="h-3.5 w-3.5" />
                  <span className="hidden sm:inline">{t.duplicates.detect}</span>
                </button>

                {/* Batch Mode Toggle — 仅管理员可见 */}
                {hasManageableLibrary && (
                <button
                  onClick={() => {
                    if (batchMode) exitBatchMode();
                    else setBatchMode(true);
                  }}
                  className={`flex h-8 items-center gap-1.5 rounded-lg px-2.5 sm:px-3 text-xs font-medium transition-all ${
                    batchMode
                      ? "motion-button bg-accent text-white shadow-sm shadow-accent/25"
                      : "bg-card text-muted hover:text-foreground"
                  }`}
                  title={t.navbar.batch}
                >
                  <CheckSquare className="h-3.5 w-3.5" />
                  <span className="hidden sm:inline">{batchMode ? t.navbar.exitBatch : t.navbar.batch}</span>
                </button>
                )}

                {/* Select All & Invert Selection (only in batch mode) */}
                {batchMode && (
                  <>
                    <button
                      onClick={handleSelectAll}
                      className={`flex h-8 items-center gap-1.5 rounded-lg px-2.5 sm:px-3 text-xs font-medium transition-all ${
                        selectedIds.size === sortedComics.length && sortedComics.length > 0
                          ? "bg-accent/20 text-accent"
                          : "bg-card text-muted hover:text-foreground"
                      }`}
                      title={`${t.navbar.selectAll}（支持 Shift+点击区间连选）`}
                    >
                      <CheckCheck className="h-3.5 w-3.5" />
                      <span className="hidden sm:inline">{t.navbar.selectAll}</span>
                    </button>
                    <button
                      onClick={handleInvertSelection}
                      className="flex h-8 items-center gap-1 rounded-lg bg-card px-2.5 text-xs font-medium text-muted transition-all hover:text-foreground"
                      title="反选本页（支持 Shift+点击区间连选）"
                    >
                      <span>反选</span>
                    </button>
                  </>
                )}

                <div className="h-5 w-px bg-border/40" />

                {/* Favorites toggle */}
                <button
                  onClick={() => router.push(favoritesOnly ? "/books" : "/favorites")}
                  aria-pressed={favoritesOnly}
                  className={`flex h-8 items-center gap-1.5 rounded-lg px-2.5 sm:px-3 text-xs font-medium transition-all ${
                    favoritesOnly
                      ? "bg-rose-500/20 text-rose-400"
                      : "bg-card text-muted hover:text-foreground"
                  }`}
                >
                  <span>{favoritesOnly ? "♥" : "♡"}</span>
                  <span className="hidden sm:inline">{t.home.favorites}</span>
                </button>

                {/* Reading Status filter */}
                <select
                  value={readingStatusFilter}
                  onChange={(e) => setReadingStatusFilter(e.target.value)}
                  className="h-8 rounded-lg bg-card px-2 text-xs text-foreground outline-none"
                >
                  <option value="">{t.home.allStatuses}</option>
                  <option value="want">{t.home.statusWant}</option>
                  <option value="reading">{t.home.statusReading}</option>
                  <option value="finished">{t.home.statusFinished}</option>
                </select>

                {/* Uncategorized filter */}
                <button
                  onClick={() => { setUncategorized(!uncategorized); if (!uncategorized) setSelectedCategory(null); }}
                  className={`flex h-8 items-center gap-1 rounded-lg px-2.5 text-xs font-medium transition-all ${
                    uncategorized
                      ? "bg-orange-500/20 text-orange-400"
                      : "bg-card text-muted hover:text-foreground"
                  }`}
                >
                  未分类
                </button>

                {/* Untagged filter */}
                <button
                  onClick={() => { setUntagged(!untagged); if (!untagged) setSelectedTags([]); }}
                  className={`flex h-8 items-center gap-1 rounded-lg px-2.5 text-xs font-medium transition-all ${
                    untagged
                      ? "bg-orange-500/20 text-orange-400"
                      : "bg-card text-muted hover:text-foreground"
                  }`}
                >
                  无标签
                </button>

                {/* Sort selector */}
                <select
                  value={sortBy}
                  onChange={(e) => setSortBy(e.target.value)}
                  className="h-8 rounded-lg bg-card px-2 text-xs text-foreground outline-none"
                >
                  <option value="title">{t.home.sortByTitle}</option>
                  <option value="addedAt">{t.home.sortByAdded}</option>
                  <option value="lastReadAt">{t.home.sortByLastRead}</option>
                  <option value="rating">{t.home.sortByRating}</option>
                  <option value="custom">{t.home.sortByCustom}</option>
                </select>

                <button
                  onClick={() =>
                    setSortOrder((o) => (o === "asc" ? "desc" : "asc"))
                  }
                  className="motion-button flex h-8 w-8 items-center justify-center rounded-lg border border-border/40 bg-card text-muted transition-colors hover:text-foreground"
                  title={sortToggleLabel}
                  aria-label={sortToggleLabel}
                >
                  {sortOrder === "asc" ? "↑" : "↓"}
                </button>
                </div>
              </div>
              <div className="library-view-switch flex shrink-0 items-center rounded-lg border border-border/60 bg-card/50 p-0.5" role="group" aria-label={`${t.comicCard.gridView} / ${t.comicCard.listView}`}>
                <button
                  onClick={() => setViewMode("grid")}
                  aria-label={t.comicCard.gridView}
                  aria-pressed={viewMode === "grid"}
                  title={t.comicCard.gridView}
                  className={`flex h-7 w-7 items-center justify-center rounded-md transition-all duration-200 ${
                    viewMode === "grid"
                      ? "bg-accent text-white shadow-sm"
                      : "text-muted hover:text-foreground"
                  }`}
                >
                  <LayoutGrid className="h-3.5 w-3.5" />
                </button>
                <button
                  onClick={() => setViewMode("list")}
                  aria-label={t.comicCard.listView}
                  aria-pressed={viewMode === "list"}
                  title={t.comicCard.listView}
                  className={`flex h-7 w-7 items-center justify-center rounded-md transition-all duration-200 ${
                    viewMode === "list"
                      ? "bg-accent text-white shadow-sm"
                      : "text-muted hover:text-foreground"
                  }`}
                >
                  <List className="h-3.5 w-3.5" />
                </button>
              </div>
            </div>

            {/* Category Filter */}
            {effectiveCategories.length > 0 && (
              <div className="mt-1.5">
                <CategoryFilter
                  categories={effectiveCategories}
                  selectedCategory={selectedCategory}
                  onCategorySelect={setSelectedCategory}
                />
              </div>
            )}

            {/* Tag Filter */}
            <div className="mt-1.5">
              <TagFilter
                allTags={allTags}
                selectedTags={selectedTags}
                onTagToggle={handleTagToggle}
                onClearAll={() => setSelectedTags([])}
                onTagsTranslated={() => {
                  refetch();
                  // Refresh global tags after translation
                  fetchTags();
                }}
              />
            </div>

              {/* Clear filters — visible when any filter is active */}
              {hasActiveFilters && (
                <div className="flex items-center">
                  <button
                    onClick={() => {
                      setSearchQuery("");
                      setCurrentPage(1);
                      sessionStorage.removeItem(favoritesView ? "favoritesPage" : "homePage");
                      setReadingStatusFilter("");
                      setUncategorized(false);
                      setUntagged(false);
                      setSelectedCategory(null);
                      setSelectedTags([]);
                      handleLibraryTabsChange([]);
                    }}
                    className="motion-button flex h-8 items-center gap-1.5 rounded-lg border border-border/40 px-3 text-xs font-medium text-muted transition-colors hover:text-foreground hover:border-border"
                  >
                    ✖ {t.dataExport?.clearFilters || "清除筛选"}
                  </button>
                </div>
              )}
            </section>

            {/* Directory Classification Navigation (derived from physical directory prefixes, separate from manual Categories) */}
            {!favoritesOnly && !supportsDirectoryNav && selectedLibraryIds.length !== 1 && accessibleLibraries.length > 1 && multiDepthComicLibraries.length > 0 && (
              <section
                aria-label={t.directoryNav?.label || "目录分类"}
                className="flex flex-wrap items-center gap-2 rounded-xl border border-border/40 bg-card/40 px-3.5 py-2.5 text-xs"
              >
                <span className="inline-flex items-center gap-1.5 font-medium text-muted">
                  <FolderTree className="h-3.5 w-3.5 text-accent" />
                  {t.directoryNav?.label || "目录分类"}：
                </span>
                <span className="text-muted/80">
                  {t.directoryNav?.selectSingleLibraryHint || "选择单个开启多层深度的漫画书库后可按目录分类浏览"}
                </span>
                <div className="flex flex-wrap items-center gap-1.5">
                  {multiDepthComicLibraries.map((lib) => (
                    <button
                      key={lib.id}
                      type="button"
                      onClick={() => handleLibraryTabsChange([lib.id])}
                      className="inline-flex h-7 items-center gap-1 rounded-lg border border-accent/30 bg-accent/10 px-2.5 text-xs font-medium text-accent transition-colors hover:bg-accent/20"
                    >
                      <Folder className="h-3 w-3" />
                      <span>{lib.name}</span>
                      <ChevronRight className="h-3 w-3 opacity-70" />
                    </button>
                  ))}
                </div>
              </section>
            )}

            {((supportsDirectoryNav && ((directoryListing?.directories.length ?? 0) > 0 || !!effectiveDirectoryPath || directoryLoading || directoryPage > 1)) || (!!activeSingleLibrary && !!effectiveDirectoryPath)) && (
              <section
                aria-label={t.directoryNav?.label || "目录分类"}
                className="rounded-xl dashboard-glass px-3.5 py-3 sm:px-4 sm:py-3.5 space-y-2.5"
              >
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <nav aria-label={t.directoryNav?.label || "目录分类"} className="flex flex-wrap items-center gap-1 text-xs min-w-0">
                    <span className="mr-1 inline-flex items-center gap-1 rounded-md bg-accent/12 px-2 py-0.5 text-[11px] font-medium text-accent">
                      <FolderTree className="h-3 w-3" />
                      {t.directoryNav?.label || "目录分类"}
                    </span>
                    <button
                      type="button"
                      onClick={() => handleNavigateDirectory("")}
                      className={`rounded-md px-2 py-1 font-medium transition-colors ${
                        !effectiveDirectoryPath
                          ? "bg-accent text-white shadow-sm"
                          : "text-muted hover:bg-card hover:text-foreground"
                      }`}
                    >
                      {t.directoryNav?.allWorks || "全部作品"}
                    </button>
                    {activeDirectoryBreadcrumbs.map((crumb, idx) => {
                      const isCurrent = idx === activeDirectoryBreadcrumbs.length - 1;
                      return (
                        <span key={crumb.path} className="inline-flex items-center gap-1 min-w-0">
                          <ChevronRight className="h-3.5 w-3.5 shrink-0 text-muted/60" />
                          <button
                            type="button"
                            onClick={() => handleNavigateDirectory(crumb.path)}
                            className={`max-w-[180px] truncate rounded-md px-2 py-1 font-medium transition-colors ${
                              isCurrent
                                ? "bg-accent/15 text-accent"
                                : "text-muted hover:bg-card hover:text-foreground"
                            }`}
                            title={crumb.name}
                          >
                            {crumb.name}
                          </button>
                        </span>
                      );
                    })}
                    {directoryLoading && (
                      <Loader2 className="ml-1 h-3.5 w-3.5 animate-spin text-muted" />
                    )}
                  </nav>

                  {effectiveDirectoryPath && (
                    <div className="flex items-center gap-1.5">
                      <button
                        type="button"
                        onClick={() => {
                          const parentCrumb =
                            activeDirectoryBreadcrumbs.length > 1
                              ? activeDirectoryBreadcrumbs[activeDirectoryBreadcrumbs.length - 2].path
                              : "";
                          handleNavigateDirectory(parentCrumb);
                        }}
                        className="inline-flex h-7 items-center gap-1 rounded-lg border border-border/50 bg-card px-2.5 text-xs font-medium text-muted transition-colors hover:text-foreground"
                      >
                        <ArrowLeft className="h-3 w-3" />
                        <span>{t.directoryNav?.upOneLevel || "返回上级"}</span>
                      </button>
                      {activeDirectoryBreadcrumbs.length > 1 && (
                        <button
                          type="button"
                          onClick={() => handleNavigateDirectory("")}
                          className="inline-flex h-7 items-center rounded-lg border border-border/50 bg-card px-2.5 text-xs font-medium text-muted transition-colors hover:text-foreground"
                        >
                          {t.directoryNav?.allWorks || "全部作品"}
                        </button>
                      )}
                    </div>
                  )}
                </div>

                {supportsDirectoryNav && (directoryListing?.directories.length ?? 0) > 0 && (
                  <div className="grid grid-cols-2 gap-2 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-6">
                    {directoryListing!.directories.map((node) => (
                      <button
                        key={node.path}
                        type="button"
                        onClick={() => handleNavigateDirectory(node.path)}
                        className="group flex items-center gap-2.5 rounded-xl border border-border/40 bg-card/70 p-2 text-left transition-all hover:border-accent/40 hover:bg-card"
                      >
                        <div className="relative h-11 w-9 shrink-0 overflow-hidden rounded-lg bg-muted/20 flex items-center justify-center">
                          {node.coverUrl ? (
                            <img
                              src={apiPath(node.coverUrl)}
                              alt={node.name}
                              loading="lazy"
                              className="h-full w-full object-cover transition-transform duration-200 group-hover:scale-105"
                            />
                          ) : (
                            <Folder className="h-4 w-4 text-accent/80" />
                          )}
                          <span className="absolute bottom-0.5 right-0.5 rounded bg-black/65 p-0.5 text-white">
                            <Folder className="h-2.5 w-2.5" />
                          </span>
                        </div>
                        <div className="min-w-0 flex-1">
                          <div className="truncate text-xs font-medium text-foreground group-hover:text-accent" title={node.name}>
                            {node.name}
                          </div>
                          <div className="mt-0.5 flex items-center gap-1 text-[11px] text-muted">
                            <span>
                              {node.workCount} {t.directoryNav?.workCountUnit || "部作品"}
                            </span>
                            {node.hasChildren && (
                              <ChevronRight className="h-3 w-3 shrink-0 opacity-70" />
                            )}
                          </div>
                        </div>
                      </button>
                    ))}
                  </div>
                )}
                {((directoryListing?.totalPages ?? 1) > 1 || directoryPage > 1) && (
                  <div className="flex items-center justify-end gap-3 text-xs text-muted">
                    <button
                      type="button"
                      disabled={directoryLoading || directoryPage <= 1}
                      onClick={() => setDirectoryPagination({ key: directoryQueryKey, page: directoryPage - 1 })}
                      className="rounded-lg border border-border/50 px-3 py-1.5 enabled:hover:text-foreground disabled:opacity-40"
                    >
                      {t.home.prevPage}
                    </button>
                    <span aria-live="polite">{directoryPage} / {Math.max(directoryPage, directoryListing?.totalPages ?? 1)}</span>
                    <button
                      type="button"
                      disabled={directoryLoading || !directoryListing || directoryPage >= directoryListing.totalPages}
                      onClick={() => setDirectoryPagination({ key: directoryQueryKey, page: directoryPage + 1 })}
                      className="rounded-lg border border-border/50 px-3 py-1.5 enabled:hover:text-foreground disabled:opacity-40"
                    >
                      {t.home.nextPage}
                    </button>
                  </div>
                )}
              </section>
            )}

            {/* AI Semantic Search Results (Phase 4) */}
            {aiSearchMode && debouncedSearch && (
              <div className="mb-6">
                <div className="mb-3 flex items-center gap-2">
                  <Brain className="h-4 w-4 text-purple-400" />
                  <span className="text-sm font-medium text-purple-400">
                    {t.navbar?.aiSearchTitle || "AI 语义搜索结果"}
                  </span>
                  {aiSearchLoading && <Loader2 className="h-3.5 w-3.5 animate-spin text-purple-400" />}
                </div>
                {aiSearchResults.length > 0 ? (
                  <div className="space-y-2">
                    {aiSearchResults.map((result) => (
                      <a
                        key={result.comicId}
                        href={`/comic/${result.comicId}`}
                        className="flex items-center gap-4 rounded-xl border border-purple-500/15 bg-purple-500/5 p-3 transition-all hover:border-purple-500/30 hover:bg-purple-500/10"
                      >
                        <div className="flex h-10 w-10 shrink-0 items-center justify-center rounded-lg bg-purple-500/15">
                          <span className="text-xs font-bold text-purple-400">{Math.round(result.score)}</span>
                        </div>
                        <div className="flex-1 min-w-0">
                          <p className="text-sm font-medium text-foreground truncate">{result.title}</p>
                          {result.reason && (
                            <p className="mt-0.5 text-xs text-purple-400/70 line-clamp-1">{result.reason}</p>
                          )}
                        </div>
                        {result.matchedOn && result.matchedOn.length > 0 && (
                          <div className="flex shrink-0 gap-1">
                            {result.matchedOn.slice(0, 3).map((m) => (
                              <span key={m} className="rounded bg-purple-500/10 px-1.5 py-0.5 text-[9px] text-purple-400/60">
                                {m}
                              </span>
                            ))}
                          </div>
                        )}
                      </a>
                    ))}
                  </div>
                ) : !aiSearchLoading ? (
                  <p className="text-xs text-muted/50 py-4 text-center">
                    {t.navbar?.aiSearchNoResults || "未找到匹配结果，试试换个描述方式"}
                  </p>
                ) : null}
              </div>
            )}

            {/* Library Content Header */}
            <div className="mt-6 mb-5 flex flex-wrap items-center justify-between gap-3">
              <div>
                <h2 className="text-base font-semibold text-foreground text-balance">
                  {favoritesOnly ? t.home.favorites : shelfLabel}
                  {activeDirectoryBreadcrumbs.length > 0 && " / " + activeDirectoryBreadcrumbs.map((c) => c.name).join(" / ")}
                </h2>
                <p className="text-[11px] text-muted mt-0.5">
                  {apiTotal} {fileView ? t.home.fileUnit : t.directoryNav?.workCountUnit}
                  {showFileCount && <span className="text-accent"> · {t.home.groupedFiles.replace("{count}", String(fileCount))}</span>}
                  {activePage > 1 && " · " + t.home.pageNumber.replace("{page}", String(activePage))}
                </p>
              </div>
              <div role="group" aria-label={t.home.grouping} className="inline-flex rounded-lg border border-border bg-card p-0.5">
                {[false, true].map((files) => (
                  <button
                    key={String(files)}
                    type="button"
                    aria-pressed={fileView === files}
                    disabled={batchMode}
                    onClick={() => {
                      if (fileView === files) return;
                      setCurrentPage(1);
                      setFileView(files);
                    }}
                    className={`rounded-md px-3 py-2 text-xs font-medium transition-colors disabled:opacity-50 ${fileView === files
                      ? "bg-accent/15 text-accent" : "text-muted hover:text-foreground"}`}
                  >
                    {files ? t.home.byFile : t.home.byWork}
                  </button>
                ))}
              </div>
            </div>
            {/* Comics Grid */}
            <div aria-busy={fetching}>
            {sortedComics.length > 0 ? (
              <div
                className={
                  viewMode === "grid"
                    ? "library-card-grid"
                    : "grid grid-cols-1 gap-2 sm:gap-3"
                }
              >
                {sortedComics.map((comic, index) => (
                    <ScrollReveal
                      key={comic.id}
                      disabled={index < 20}
                      delay={index >= 20 ? (index - 20) % 6 * 50 : 0}
                      className={index >= 20 ? (viewMode === "grid" ? "cv-auto-card" : "cv-auto-list-item") : undefined}
                    >
                    <ComicCard
                      comic={comic}
                      isReal={useRealData}
                      viewMode={viewMode}
                      appearance="shelf"
                      onToggleFavorite={hasManageableLibrary ? handleToggleFavorite : undefined}
                      favoritePending={favoritePendingIds.has(comic.id)}
                      batchMode={batchMode}
                      isSelected={selectedIds.has(comic.id)}
                      onSelect={toggleSelect}
                      draggable={sortBy === "custom" && !batchMode && !pageHasSeries}
                      onDragStart={handleDragStart}
                      onDragOver={handleDragOver}
                      onDragEnd={handleDragEnd}
                      isDragOver={dragOverId === comic.id}
                      isDragging={dragId === comic.id}
                      tagData={comic.tagData}
                      animationIndex={index < 20 ? index : undefined}
                      isRemoving={removingIds.has(comic.id)}
                      onContextMenu={handleComicContextMenu}
                    />
                    </ScrollReveal>
                ))}
              </div>
            ) : (
              <div className="flex flex-col items-center justify-center py-24 sm:py-32 text-center">
                <div className="mb-4 flex h-20 w-20 items-center justify-center rounded-2xl bg-card">
                  <span className="text-4xl">{favoritesOnly ? "❤️" : libraryIsEmpty ? "📚" : "🔍"}</span>
                </div>
                <h3 className="mb-2 text-lg font-medium text-foreground/80">
                  {favoritesOnly ? "暂无匹配的收藏" : libraryIsEmpty ? t.home.emptyLibrary : t.home.noMatchingComics}
                </h3>
                <p className="max-w-sm text-sm text-muted mb-5">
                  {hasActiveFilters ? t.home.noMatchingHint : favoritesOnly ? "收藏的作品会显示在这里。" : t.home.emptyLibraryHint}
                </p>
                {/* 引导性操作按钮 */}
                <div className="flex flex-wrap items-center justify-center gap-3">
                  {favoritesOnly && !hasActiveFilters ? (
                    <button
                      onClick={() => router.push("/books")}
                      className="flex items-center gap-2 rounded-lg bg-accent px-4 py-2.5 text-sm font-medium text-white transition-colors hover:bg-accent-hover"
                    >
                      <BookOpen className="h-4 w-4" /> {t.dashboard.browseLibrary}
                    </button>
                  ) : libraryIsEmpty ? (
                    <>
                      <button
                        onClick={handleUpload}
                        className="flex items-center gap-2 rounded-lg bg-accent px-4 py-2.5 text-sm font-medium text-white transition-colors hover:bg-accent-hover"
                      >
                        <Upload className="h-4 w-4" />
                        {t.dataExport?.uploadFiles || "上传文件"}
                      </button>
                      <button
                        onClick={handleScanLibrary}
                        disabled={scanningLibrary}
                        className="flex items-center gap-2 rounded-lg border border-border/60 px-4 py-2.5 text-sm font-medium text-foreground transition-colors hover:bg-card"
                      >
                        🔄 {t.dataExport?.scanDirs || "扫描目录"}
                      </button>
                    </>
                  ) : (
                    <button
                      onClick={() => {
                        setSearchQuery("");
                        setSelectedTags([]);
                        setCurrentPage(1);
                        sessionStorage.removeItem(favoritesView ? "favoritesPage" : "homePage");
                        setReadingStatusFilter("");
                        setUncategorized(false);
                        setUntagged(false);
                        setSelectedCategory(null);
                        handleLibraryTabsChange([]);
                      }}
                      className="flex items-center gap-2 rounded-lg bg-accent px-4 py-2.5 text-sm font-medium text-white transition-colors hover:bg-accent-hover"
                    >
                      ✖ {t.dataExport?.clearFilters || "清除筛选条件"}
                    </button>
                  )}
                </div>
              </div>
            )}
            </div>

            {/* Pagination */}
            {effectiveTotalPages > 1 && (
              <div className="mt-6 sm:mt-8 flex flex-wrap items-center justify-center gap-1.5 sm:gap-2">
                <button
                  onClick={() => setActivePage(1)}
                  disabled={activePage === 1}
                  className="motion-button flex h-8 w-8 sm:h-9 sm:w-9 items-center justify-center rounded-lg border border-border/60 text-sm text-muted transition-colors hover:border-border hover:text-foreground disabled:opacity-30 disabled:pointer-events-none"
                  title={t.home.firstPage}
                >
                  «
                </button>
                <button
                  onClick={() => setActivePage((p) => Math.max(1, p - 1))}
                  disabled={activePage === 1}
                  className="motion-button flex h-8 w-8 sm:h-9 sm:w-9 items-center justify-center rounded-lg border border-border/60 text-sm text-muted transition-colors hover:border-border hover:text-foreground disabled:opacity-30 disabled:pointer-events-none"
                  title={t.home.prevPage}
                >
                  ‹
                </button>

                {(() => {
                  const pages: (number | string)[] = [];
                  const maxVisible = typeof window !== "undefined" && window.innerWidth < 640 ? 5 : 7;
                  if (effectiveTotalPages <= maxVisible) {
                    for (let i = 1; i <= effectiveTotalPages; i++) pages.push(i);
                  } else {
                    pages.push(1);
                    if (activePage > 3) pages.push("...");
                    const start = Math.max(2, activePage - 1);
                    const end = Math.min(effectiveTotalPages - 1, activePage + 1);
                    for (let i = start; i <= end; i++) pages.push(i);
                    if (activePage < effectiveTotalPages - 2) pages.push("...");
                    pages.push(effectiveTotalPages);
                  }
                  return pages.map((p, idx) =>
                    typeof p === "string" ? (
                      <span key={`ellipsis-${idx}`} className="px-0.5 sm:px-1 text-muted">
                        ...
                      </span>
                    ) : (
                      <button
                        key={p}
                        onClick={() => setActivePage(p)}
                        className={`flex h-8 min-w-[32px] sm:h-9 sm:min-w-[36px] items-center justify-center rounded-lg px-1.5 sm:px-2 text-xs sm:text-sm font-medium transition-colors ${
                          activePage === p
                            ? "bg-accent text-white"
                            : "motion-button border border-border/60 text-muted hover:border-border hover:text-foreground"
                        }`}
                      >
                        {p}
                      </button>
                    )
                  );
                })()}

                <button
                  onClick={() => setActivePage((p) => Math.min(effectiveTotalPages, p + 1))}
                  disabled={activePage === effectiveTotalPages}
                  className="motion-button flex h-8 w-8 sm:h-9 sm:w-9 items-center justify-center rounded-lg border border-border/60 text-sm text-muted transition-colors hover:border-border hover:text-foreground disabled:opacity-30 disabled:pointer-events-none"
                  title={t.home.nextPage}
                >
                  ›
                </button>
                <button
                  onClick={() => setActivePage(effectiveTotalPages)}
                  disabled={activePage === effectiveTotalPages}
                  className="motion-button flex h-8 w-8 sm:h-9 sm:w-9 items-center justify-center rounded-lg border border-border/60 text-sm text-muted transition-colors hover:border-border hover:text-foreground disabled:opacity-30 disabled:pointer-events-none"
                  title={t.home.lastPage}
                >
                  »
                </button>

                <span className="ml-2 sm:ml-3 text-xs text-muted">
                  {activePage} / {effectiveTotalPages}
                </span>

                {/* 页码跳转 */}
                <div className="ml-2 sm:ml-3 flex items-center gap-1">
                  <input
                    type="number"
                    min={1}
                    max={effectiveTotalPages}
                    placeholder={t.home.pageInputPlaceholder || "页码"}
                    className="w-14 sm:w-16 rounded-lg border border-border/60 bg-card px-2 py-1 text-xs text-center text-foreground outline-none focus:border-accent/50 transition-colors [appearance:textfield] [&::-webkit-outer-spin-button]:appearance-none [&::-webkit-inner-spin-button]:appearance-none"
                    onKeyDown={(e) => {
                      if (e.key === "Enter") {
                        if (e.nativeEvent.isComposing || e.keyCode === 229) return;
                        const val = parseInt((e.target as HTMLInputElement).value, 10);
                        if (val >= 1 && val <= effectiveTotalPages) {
                          setActivePage(val);
                          (e.target as HTMLInputElement).value = "";
                          (e.target as HTMLInputElement).blur();
                        }
                      }
                    }}
                    onBlur={(e) => {
                      const val = parseInt(e.target.value, 10);
                      if (val >= 1 && val <= effectiveTotalPages) {
                        setActivePage(val);
                        e.target.value = "";
                      }
                    }}
                  />
                  <button
                    onClick={(e) => {
                      const input = (e.currentTarget as HTMLElement).previousElementSibling as HTMLInputElement;
                      const val = parseInt(input?.value, 10);
                      if (val >= 1 && val <= effectiveTotalPages) {
                        setActivePage(val);
                        input.value = "";
                      }
                    }}
                    className="motion-button rounded-lg border border-border/60 px-2 py-1 text-xs text-muted hover:text-foreground hover:border-border transition-colors"
                  >
                    {t.home.goToPage || "跳转"}
                  </button>
                </div>

                <div className="hidden sm:flex ml-4 items-center gap-1.5">
                  <LayoutGrid className="h-3.5 w-3.5 text-muted" />
                  <select
                    value={pageSize}
                    onChange={(e) => {
                      const newSize = parseInt(e.target.value);
                      setPageSize(newSize);
                      setCurrentPage(1);
                      fetch(apiPath("/api/site-settings"))
                        .then((r) => r.json())
                        .then((data) => {
                          fetch(apiPath("/api/site-settings"), {
                            method: "PUT",
                            headers: { "Content-Type": "application/json" },
                            body: JSON.stringify({ ...data, pageSize: newSize }),
                          });
                        })
                        .catch(() => {});
                    }}
                    className="motion-button rounded-lg border border-border/60 bg-card px-2 py-1 text-xs text-foreground outline-none focus:border-accent/50 transition-colors"
                  >
                    {[12, 24, 36, 48, 60, 96].map((n) => (
                      <option key={n} value={n}>{n}</option>
                    ))}
                  </select>
                </div>
              </div>
            )}
          </>
        )}
      </main>
    </div>

      {/* Batch Toolbar */}
      {batchMode && selectedIds.size > 0 && (
        <BatchToolbar
          selectedCount={selectedIds.size}
          onCancel={exitBatchMode}
          onDelete={isAdmin ? handleBatchDelete : undefined}
          selectedSummary={selectedSummary}
          onFavorite={selectedHasSeries ? undefined : handleBatchFavorite}
          onUnfavorite={selectedHasSeries ? undefined : handleBatchUnfavorite}
          onAddTags={selectedHasSeries ? undefined : handleBatchAddTags}
          onSetCategory={selectedHasSeries ? undefined : handleBatchSetCategory}
          onRemoveTags={selectedHasSeries ? undefined : handleBatchRemoveTags}
          onSetReadingStatus={selectedHasSeries ? undefined : handleBatchSetReadingStatus}
          onMergeGroup={selectedIds.size >= 2 ? () => setShowMergeDialog(true) : undefined}
          onAddToGroup={() => setShowAddToGroup(true)}
          onAISuggestTags={aiConfigured && !selectedHasSeries ? handleAIBatchSuggestTags : undefined}
          aiTagsLoading={aiTagsLoading}
          onAISuggestCategory={aiConfigured && !selectedHasSeries ? handleAIBatchSuggestCategory : undefined}
          aiCategoryLoading={aiCategoryLoading}
          isAdmin={hasManageableLibrary}
        />
      )}

      {/* Merge Group Dialog */}
      {showMergeDialog && (
        <MergeGroupDialog
          selectedCount={selectedIds.size}
          onConfirm={(name) => {
            handleMergeToGroup(name);
            setShowMergeDialog(false);
          }}
          onClose={() => setShowMergeDialog(false)}
        />
      )}

      {/* Add to Group Dialog */}
      {showAddToGroup && (
        <AddToGroupDialog
          comicIds={Array.from(selectedIds)}
          onClose={() => setShowAddToGroup(false)}
          onDone={() => {
            setShowAddToGroup(false);
            exitBatchMode();
            toast.success(t.comicGroup?.addToGroup || "已加入合集");
          }}
        />
      )}
      {/* 漫画右键菜单 */}
      {contextMenu && (
        <ComicContextMenu
          x={contextMenu.x}
          y={contextMenu.y}
          comicId={contextMenu.comic.id}
          comicTitle={contextMenu.comic.title}
          isFavorite={contextMenu.comic.isFavorite}
          isAdmin={hasManageableLibrary}
          canFavorite={!seriesIdFromShelfId(contextMenu.comic.id)}
          canDelete={isAdmin}
          onClose={() => setContextMenu(null)}
          onRead={(id) => {
            const seriesId = seriesIdFromShelfId(id);
            if (seriesId) {
              router.push(`/series/${seriesId}`);
              return;
            }
            const c = sortedComics.find((c) => c.id === id);
            if (c) {
              const isNovel = c.type === "novel" || (!c.type && c.filename && /\.(txt|epub|mobi|azw3|html|htm)$/i.test(c.filename));
              router.push(isNovel ? `/novel/${id}` : `/reader/${id}`);
            }
          }}
          onDetail={(id) => {
            const seriesId = seriesIdFromShelfId(id);
            router.push(seriesId ? `/series/${seriesId}` : `/comic/${id}`);
          }}
          onToggleFavorite={handleToggleFavorite}
          onAddToGroup={(id) => {
            setContextAddToGroupIds([id]);
          }}
          onDelete={(id) => {
            const target = sortedComics.find((c) => c.id === id) || (contextMenu?.comic?.id === id ? contextMenu.comic : null);
            if (!target) return;
            setContextDeleteFiles(false);
            setContextDeleteEditions(!fileView);
            setContextDeleteTarget(target);
          }}
        />
      )}

      {/* 右键菜单单本/单系列删除确认弹窗 */}
      {contextDeleteTarget && (
        <>
          <div
            className="fixed inset-0 z-[70] bg-black/60 backdrop-blur-sm animate-backdrop-in"
            onClick={() => {
              if (!contextDeleting) setContextDeleteTarget(null);
            }}
          />
          <div className="fixed left-1/2 top-1/2 z-[70] w-[calc(100%-2rem)] max-w-md -translate-x-1/2 -translate-y-1/2 rounded-2xl border border-border bg-card p-6 shadow-2xl animate-modal-in">
            <h3 className="text-lg font-semibold text-foreground">
              {seriesIdFromShelfId(contextDeleteTarget.id) ? "删除目录作品" : (t.comicDetail?.confirmDelete || "确认删除")}
            </h3>
            <p className="mt-2 text-sm text-muted">
              即将删除 <span className="font-medium text-foreground">{contextDeleteTarget.title}</span>
              {seriesIdFromShelfId(contextDeleteTarget.id)
                ? `（目录系列，共 ${Math.max(1, contextDeleteTarget.comicCount || 1)} 个文件/章节）`
                : (contextDeleteTarget.editionCount ?? 1) > 1
                  ? `（多格式合并作品，共 ${contextDeleteTarget.editionCount} 个格式版本）`
                  : ""}
              。
            </p>
            <div className="mt-4 space-y-2">
              <label
                className="flex cursor-pointer items-center gap-3 rounded-lg border border-border/60 p-3 transition-colors hover:bg-card/80"
                onClick={() => setContextDeleteFiles(false)}
              >
                <div className={`flex h-4 w-4 items-center justify-center rounded-full border-2 ${!contextDeleteFiles ? "border-accent" : "border-muted/50"}`}>
                  {!contextDeleteFiles && <div className="h-2 w-2 rounded-full bg-accent" />}
                </div>
                <div>
                  <div className="text-sm font-medium text-foreground">{t.comicDetail?.deleteRecordOnly || "仅移除记录"}</div>
                  <div className="text-xs text-muted">{t.comicDetail?.deleteRecordOnlyDesc || "从书库移除，保留磁盘源文件"}</div>
                </div>
              </label>
              <label
                className="flex cursor-pointer items-center gap-3 rounded-lg border border-red-500/30 p-3 transition-colors hover:bg-red-500/5"
                onClick={() => setContextDeleteFiles(true)}
              >
                <div className={`flex h-4 w-4 items-center justify-center rounded-full border-2 ${contextDeleteFiles ? "border-red-500" : "border-muted/50"}`}>
                  {contextDeleteFiles && <div className="h-2 w-2 rounded-full bg-red-500" />}
                </div>
                <div>
                  <div className="text-sm font-medium text-red-400">{t.comicDetail?.deleteWithFiles || "同时删除磁盘源文件"}</div>
                  <div className="text-xs text-muted">{t.comicDetail?.deleteWithFilesDesc || "从书库移除并删除磁盘源文件（自动清理空子目录），不可恢复"}</div>
                </div>
              </label>
            </div>
            {(contextDeleteTarget.editionCount ?? 1) > 1 && !seriesIdFromShelfId(contextDeleteTarget.id) && (
              <label className="mt-3 flex cursor-pointer items-center gap-2.5 rounded-lg border border-border/50 bg-background/40 px-3 py-2 text-xs text-foreground">
                <input
                  type="checkbox"
                  checked={contextDeleteEditions}
                  onChange={(e) => setContextDeleteEditions(e.target.checked)}
                  className="h-4 w-4 rounded border-border accent-accent"
                />
                <span>同时删除该书关联的全部 {contextDeleteTarget.editionCount} 个格式版本</span>
              </label>
            )}
            <div className="mt-5 flex justify-end gap-3">
              <button
                disabled={contextDeleting}
                onClick={() => setContextDeleteTarget(null)}
                className="rounded-lg bg-card px-4 py-2 text-sm text-foreground disabled:opacity-50"
              >
                {t.common.cancel}
              </button>
              <button
                disabled={contextDeleting}
                onClick={async () => {
                  const target = contextDeleteTarget;
                  if (!target) return;
                  setContextDeleting(true);
                  setRemovingIds(new Set([target.id]));
                  const seriesId = seriesIdFromShelfId(target.id);
                  const res = seriesId
                    ? await deleteSeriesContent(seriesId, {
                        deleteContent: true,
                        deleteFiles: contextDeleteFiles,
                        deleteEditions: contextDeleteEditions,
                      })
                    : await deleteComicById(target.id, contextDeleteFiles, contextDeleteEditions);
                  setContextDeleting(false);
                  setRemovingIds(new Set());
                  setContextDeleteTarget(null);
                  if (res.success) {
                    await refetch();
                    toast.success(t.comicDetail?.deleteSuccess || "已删除");
                  } else {
                    toast.error(res.error || "删除失败");
                  }
                }}
                className={`rounded-lg px-4 py-2 text-sm font-medium text-white disabled:opacity-50 ${contextDeleteFiles ? "bg-red-600 hover:bg-red-700" : "bg-red-500 hover:bg-red-600"}`}
              >
                {contextDeleting
                  ? "删除中..."
                  : contextDeleteFiles
                    ? (t.comicDetail?.deleteWithFiles || "删除源文件")
                    : (t.common.delete || "确认删除")}
              </button>
            </div>
          </div>
        </>
      )}

      {/* 右键菜单"加入合集"弹窗 */}
      {contextAddToGroupIds && (
        <AddToGroupDialog
          comicIds={contextAddToGroupIds}
          onClose={() => setContextAddToGroupIds(null)}
          onDone={() => {
            setContextAddToGroupIds(null);
            toast.success(t.comicGroup?.addToGroup || "已加入合集");
          }}
        />
      )}

      {/* Duplicate Detector */}
      <DuplicateDetector
        open={showDuplicates}
        onClose={() => setShowDuplicates(false)}
        onDeleted={refetch}
      />

      {/* Unified Upload Dialog */}
      <UploadDialog
        open={uploadDialogOpen}
        onClose={() => setUploadDialogOpen(false)}
        defaultLibraryId={selectedLibraryId}
        onUploaded={refreshLibrary}
      />
    </>
  );
}
