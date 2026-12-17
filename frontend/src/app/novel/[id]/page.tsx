"use client";

import { useState, useEffect, useCallback, useRef, useMemo } from "react";
import { useParams, useRouter } from "next/navigation";
import Link from "next/link";
import {
  useComicPages,
  useComicDetail,
  toggleComicFavorite,
  updateComicRating,
  addComicTags,
  removeComicTag,
  clearAllComicTags,
} from "@/hooks/useComics";
import TextReaderView from "@/components/reader/TextReaderView";
import NovelToolbar from "@/components/reader/NovelToolbar";
import { Heart, Star, Tag, X, Plus, Trash2, Layers, ChevronLeft, ChevronRight } from "lucide-react";
import { useTranslation, useLocale } from "@/lib/i18n";
import ForbiddenPage from "@/components/ForbiddenPage";
import { calculateReadingProgress, calculateStoredReadingProgress } from "@/lib/progress";
import { useTheme } from "@/lib/theme-context";
import type { ReaderTheme } from "@/components/reader/ReaderToolbar";
import AIChatPanel from "@/components/reader/AIChatPanel";
import { useAIStatus } from "@/hooks/useAIStatus";
import { useReadingActivity } from "@/hooks/useReadingActivity";
import { fetchSeriesDetail } from "@/api/series";
import { fetchGroupedComicMap, fetchGroupDetail } from "@/api/groups";

interface NovelVolumeItem {
  comicId: string;
  title: string;
  sectionTitle?: string;
  pageCount: number;
  lastReadPage: number;
  lastReadAt?: string | null;
  readingStatus?: string;
  volumeIndex: number;
}

export default function NovelReaderPage() {
  const params = useParams();
  const router = useRouter();
  const comicId = params.id as string;
  const t = useTranslation();
  const { locale } = useLocale();
  const { aiConfigured } = useAIStatus();

  // Fetch chapters from API
  const {
    chapters: apiChapters,
    title: apiTitle,
    isNovel,
    loading: apiLoading,
    error: apiError,
  } = useComicPages(comicId);

  // Comic detail from DB
  const { comic: comicDetail, refetch: refetchDetail } =
    useComicDetail(comicId);

  const title = apiTitle || comicDetail?.title || t.reader.unknownComic;
  const isLoading = apiLoading;
  const totalChapters = apiChapters.length;

  // 如果后端检测到不是小说（如图片为主的 MOBI/AZW3），自动重定向到漫画阅读器
  useEffect(() => {
    if (!apiLoading && !isNovel) {
      router.replace(`/reader/${comicId}`);
    }
  }, [apiLoading, isNovel, comicId, router]);

  // State
  const [currentPage, setCurrentPage] = useState(0);
  const [initialPositionRatio, setInitialPositionRatio] = useState<number | undefined>(undefined);
  const initialProgressAppliedForRef = useRef<string | null>(null);
  const [toolbarVisible, setToolbarVisible] = useState(false);
  const [isFullscreen, setIsFullscreen] = useState(false);
  const [showInfoPanel, setShowInfoPanel] = useState(false);
  const [newTag, setNewTag] = useState("");
  const [isFavorite, setIsFavorite] = useState(false);
  const [rating, setRating] = useState<number>(0);
  const [readerTheme, setReaderTheme] = useState<ReaderTheme>(() => {
    if (typeof window !== "undefined") {
      return (localStorage.getItem("novelReaderTheme") as ReaderTheme) || "night";
    }
    return "night";
  });
  const { theme: globalTheme } = useTheme();
  // 章节文本缓存（用于 AI Chat 上下文，按需惰性提取以避免冗余请求和重渲染）
  const rawChapterContentRef = useRef("");
  const aiChatOpenedRef = useRef(false);
  const [currentChapterText, setCurrentChapterText] = useState("");

  // TOC 和 Settings 的外部控制状态
  const [showTOC, setShowTOC] = useState(false);
  const [showSettingsPanel, setShowSettingsPanel] = useState(false);
  const [showVolumeDrawer, setShowVolumeDrawer] = useState(false);
  // 跨卷导航（优先读取所属目录作品 ComicSeries，回退到合集 ComicGroup）
  const [seriesName, setSeriesName] = useState("");
  const [seriesHref, setSeriesHref] = useState<string | null>(null);
  const [seriesVolumes, setSeriesVolumes] = useState<NovelVolumeItem[]>([]);
  // TTS 和 自动翻页状态（仅用于工具栏按钮状态同步）
  const [isTTSPlaying, setIsTTSPlaying] = useState(false);
  const [isAutoScrolling, setIsAutoScrolling] = useState(false);

  // Sync readerTheme with global theme（仅初始化时同步，之后用户可独立选择）
  useEffect(() => {
    const saved = localStorage.getItem("novelReaderTheme");
    if (!saved) {
      setReaderTheme(globalTheme === "light" ? "day" : "night");
    }
  }, [globalTheme]);

  // 保存主题到 localStorage
  useEffect(() => {
    localStorage.setItem("novelReaderTheme", readerTheme);
  }, [readerTheme]);

  // 监听来自 TextReaderView 设置面板的主题切换事件
  useEffect(() => {
    const handleThemeChange = (e: Event) => {
      const detail = (e as CustomEvent).detail as ReaderTheme;
      if (detail) setReaderTheme(detail);
    };
    window.addEventListener('novel-theme-change', handleThemeChange);
    return () => window.removeEventListener('novel-theme-change', handleThemeChange);
  }, []);

  const [activityReadyComicID, setActivityReadyComicID] = useState("");
  const {
    finish: finishReadingActivity,
    updatePositionRatio,
  } = useReadingActivity({
    comicId,
    enabled: activityReadyComicID === comicId && totalChapters > 0,
    page: currentPage,
    totalPages: totalChapters,
  });
  const handleBack = useCallback(async () => {
    await finishReadingActivity();
    router.back("/books");
  }, [finishReadingActivity, router]);

  // Restore reading progress when comic detail loads
  useEffect(() => {
    if (comicDetail && totalChapters > 0) {
      if (initialProgressAppliedForRef.current !== comicId) {
        initialProgressAppliedForRef.current = comicId;
        if (comicDetail.lastReadPage > 0 && comicDetail.lastReadPage < totalChapters) {
          setCurrentPage(comicDetail.lastReadPage);
        }
        if (
          typeof comicDetail.lastReadPositionRatio === "number" &&
          comicDetail.lastReadPositionRatio > 0
        ) {
          const clampedRatio = Math.max(0, Math.min(1, comicDetail.lastReadPositionRatio));
          setInitialPositionRatio(clampedRatio);
          updatePositionRatio(clampedRatio);
        } else {
          setInitialPositionRatio(undefined);
          updatePositionRatio(undefined);
        }
      }
      setIsFavorite(comicDetail.isFavorite);
      setRating(comicDetail.rating || 0);
      setActivityReadyComicID(comicId);
    }
  }, [comicDetail, comicId, totalChapters, updatePositionRatio]);

  // 加载所属目录作品或合集的跨卷列表（用于「上一卷 / 下一卷」切换）
  useEffect(() => {
    if (!comicDetail) return;
    let cancelled = false;

    const loadVolumes = async () => {
      if (comicDetail.seriesId) {
        try {
          const detail = await fetchSeriesDetail(comicDetail.seriesId);
          if (cancelled) return;
          const ordered: NovelVolumeItem[] = [];
          const sortedSections = [...(detail.sections || [])].sort((a, b) => a.sortIndex - b.sortIndex);
          for (const sec of sortedSections) {
            const secItems = [...(sec.items || [])].sort((a, b) => a.sortIndex - b.sortIndex);
            for (const item of secItems) {
              ordered.push({
                comicId: item.comic.id,
                title: item.displayLabel || item.comic.title,
                sectionTitle: sec.title,
                pageCount: item.comic.pageCount || 0,
                lastReadPage: item.comic.lastReadPage || 0,
                lastReadAt: item.comic.lastReadAt,
                readingStatus: item.comic.readingStatus,
                volumeIndex: ordered.length + 1,
              });
            }
          }
          const sortedUnsectioned = [...(detail.unsectioned || [])].sort((a, b) => a.sortIndex - b.sortIndex);
          for (const item of sortedUnsectioned) {
            ordered.push({
              comicId: item.comic.id,
              title: item.displayLabel || item.comic.title,
              pageCount: item.comic.pageCount || 0,
              lastReadPage: item.comic.lastReadPage || 0,
              lastReadAt: item.comic.lastReadAt,
              readingStatus: item.comic.readingStatus,
              volumeIndex: ordered.length + 1,
            });
          }
          if (ordered.length > 1) {
            setSeriesName(detail.series.title);
            setSeriesHref(`/series/${encodeURIComponent(detail.series.id)}`);
            setSeriesVolumes(ordered);
            return;
          }
        } catch {
          // fall through to group lookup
        }
      }

      try {
        const gmap = await fetchGroupedComicMap();
        if (cancelled) return;
        const groupIds = gmap[comicId];
        if (groupIds && groupIds.length > 0) {
          const gid = groupIds[0];
          const detail = await fetchGroupDetail(gid);
          if (cancelled) return;
          if (detail && detail.comics.length > 1) {
            setSeriesName(detail.name);
            setSeriesHref(`/group/${gid}`);
            setSeriesVolumes(
              detail.comics.map((c, idx) => ({
                comicId: c.id,
                title: c.title,
                pageCount: c.pageCount || 0,
                lastReadPage: c.lastReadPage || 0,
                lastReadAt: c.lastReadAt,
                readingStatus: c.readingStatus,
                volumeIndex: idx + 1,
              }))
            );
            return;
          }
        }
      } catch {
        // ignore
      }

      if (!cancelled) {
        setSeriesName("");
        setSeriesHref(null);
        setSeriesVolumes([]);
      }
    };

    void loadVolumes();
    return () => {
      cancelled = true;
    };
  }, [comicDetail, comicId]);

  const currentVolumeIdx = useMemo(
    () => seriesVolumes.findIndex((v) => v.comicId === comicId),
    [seriesVolumes, comicId]
  );
  const prevVolume = currentVolumeIdx > 0 ? seriesVolumes[currentVolumeIdx - 1] : null;
  const nextVolume =
    currentVolumeIdx >= 0 && currentVolumeIdx < seriesVolumes.length - 1
      ? seriesVolumes[currentVolumeIdx + 1]
      : null;

  const handleSwitchVolume = useCallback(
    async (targetComicId: string) => {
      if (!targetComicId || targetComicId === comicId) return;
      setShowVolumeDrawer(false);
      await finishReadingActivity();
      router.push(`/novel/${encodeURIComponent(targetComicId)}`);
    },
    [comicId, finishReadingActivity, router]
  );

  // 从 TextReaderView 已加载的章节内容中惰性提取纯文本（仅在打开 AI Chat 后计算）
  const extractChapterContext = useCallback((raw: string) => {
    if (!raw) return "";
    const text = raw.replace(/<[^>]*>/g, " ").replace(/\s+/g, " ").trim();
    return text.length > 3000 ? text.slice(0, 3000) : text;
  }, []);

  const handleChapterContentLoaded = useCallback(
    (rawContent: string) => {
      rawChapterContentRef.current = rawContent;
      if (aiChatOpenedRef.current) {
        setCurrentChapterText(extractChapterContext(rawContent));
      }
    },
    [extractChapterContext]
  );

  const handleAIChatInteract = useCallback(() => {
    if (!aiChatOpenedRef.current) {
      aiChatOpenedRef.current = true;
      setCurrentChapterText(extractChapterContext(rawChapterContentRef.current));
    }
  }, [extractChapterContext]);

  useEffect(() => {
    rawChapterContentRef.current = "";
    if (aiChatOpenedRef.current) {
      setCurrentChapterText("");
    }
  }, [comicId, currentPage]);

  // 监听 TTS 和自动翻页状态变化（从 TextReaderView 同步到工具栏）
  useEffect(() => {
    const handleTtsStateChange = (e: Event) => {
      const detail = (e as CustomEvent).detail as boolean;
      setIsTTSPlaying(detail);
    };
    const handleAutoScrollStateChange = (e: Event) => {
      const detail = (e as CustomEvent).detail as boolean;
      setIsAutoScrolling(detail);
    };
    window.addEventListener('novel-tts-state-change', handleTtsStateChange);
    window.addEventListener('novel-auto-scroll-state-change', handleAutoScrollStateChange);
    return () => {
      window.removeEventListener('novel-tts-state-change', handleTtsStateChange);
      window.removeEventListener('novel-auto-scroll-state-change', handleAutoScrollStateChange);
    };
  }, []);

  // Auto-hide toolbar（面板打开时不隐藏，避免操作中途工具栏消失）
  useEffect(() => {
    if (!toolbarVisible) return;
    // 如果有面板处于打开状态，不自动隐藏工具栏
    if (showTOC || showSettingsPanel || showInfoPanel || showVolumeDrawer) return;
    const timer = setTimeout(() => setToolbarVisible(false), 4000);
    return () => clearTimeout(timer);
  }, [toolbarVisible, currentPage, showTOC, showSettingsPanel, showInfoPanel, showVolumeDrawer]);

  // Keyboard navigation (Escape, F, I)
  const handleKeyDown = useCallback(
    (e: KeyboardEvent) => {
      if (showInfoPanel) return;

      if (e.key === "Escape") {
        if (isFullscreen) {
          document.exitFullscreen?.();
        } else {
          void handleBack();
        }
      } else if (e.key === "f") {
        toggleFullscreen();
      } else if (e.key === "i") {
        setShowInfoPanel((v) => !v);
      }
    },
    [handleBack, isFullscreen, showInfoPanel]
  );

  useEffect(() => {
    window.addEventListener("keydown", handleKeyDown);
    return () => window.removeEventListener("keydown", handleKeyDown);
  }, [handleKeyDown]);

  // Fullscreen
  const toggleFullscreen = useCallback(() => {
    if (!document.fullscreenElement) {
      document.documentElement.requestFullscreen?.();
      setIsFullscreen(true);
    } else {
      document.exitFullscreen?.();
      setIsFullscreen(false);
    }
  }, []);

  useEffect(() => {
    const onFsChange = () => {
      setIsFullscreen(!!document.fullscreenElement);
    };
    document.addEventListener("fullscreenchange", onFsChange);
    return () => document.removeEventListener("fullscreenchange", onFsChange);
  }, []);

  // 移动端手势返回支持：push 一个虚拟 history state，popstate 时导航回书库
  useEffect(() => {
    // 仅在没有自定义 state 时 push
    if (!window.history.state?.novelReader) {
      window.history.pushState({ novelReader: true }, "");
    }
    const handlePopState = (e: PopStateEvent) => {
      // 如果有面板打开，先关闭面板而不是返回
      if (showTOC || showSettingsPanel || showInfoPanel || showVolumeDrawer) {
        // 重新 push state 以保持历史栈
        window.history.pushState({ novelReader: true }, "");
        setShowTOC(false);
        setShowSettingsPanel(false);
        setShowInfoPanel(false);
        setShowVolumeDrawer(false);
        return;
      }
      // 否则返回上一页
      void handleBack();
    };
    window.addEventListener("popstate", handlePopState);
    return () => window.removeEventListener("popstate", handlePopState);
  }, [handleBack, showTOC, showSettingsPanel, showInfoPanel, showVolumeDrawer]);

  const handleTapCenter = useCallback(() => {
    setToolbarVisible((v) => !v);
  }, []);

  const handlePageChange = useCallback(
    (page: number) => {
      const clamped = Math.max(0, Math.min(totalChapters - 1, page));
      setInitialPositionRatio(undefined);
      updatePositionRatio(0);
      setCurrentPage(clamped);
    },
    [totalChapters, updatePositionRatio]
  );

  // Favorite toggle
  const handleToggleFavorite = async () => {
    const result = await toggleComicFavorite(comicId);
    if (result !== null) {
      setIsFavorite(result);
    }
  };

  // Rating update
  const handleRating = async (newRating: number) => {
    const r = newRating === rating ? 0 : newRating;
    setRating(r);
    await updateComicRating(comicId, r || null);
  };

  // Tag management
  const handleAddTag = async () => {
    if (!newTag.trim()) return;
    await addComicTags(comicId, [newTag.trim()]);
    setNewTag("");
    refetchDetail();
  };

  const handleRemoveTag = async (tagName: string) => {
    await removeComicTag(comicId, tagName);
    refetchDetail();
  };

  // 一键清除所有标签
  const handleClearAllTags = async () => {
    if (!comicDetail?.tags || comicDetail.tags.length === 0) return;
    if (!window.confirm(t.reader.clearAllTagsConfirm)) return;
    await clearAllComicTags(comicId);
    refetchDetail();
  };

  // Loading state
  if (isLoading) {
    return (
      <div className="flex h-screen items-center justify-center bg-black relative overflow-hidden">
        <div className="absolute inset-0 bg-[radial-gradient(ellipse_at_center,rgba(59,130,246,0.04)_0%,transparent_70%)] pointer-events-none" />
        <div className="flex flex-col items-center gap-5">
          <div className="h-10 w-10 animate-spin rounded-full border-2 border-white/10 border-t-accent" />
          <p className="text-sm font-medium text-white/50">{t.reader.loading || "正在加载..."}</p>
        </div>
      </div>
    );
  }

  // Error state
  if (apiError && (apiError.startsWith("403") || apiError.toLowerCase().includes("forbidden") || apiError.includes("do not have access"))) {
    return <ForbiddenPage />;
  }

  if (apiError) {
    return (
      <div className="flex h-screen items-center justify-center bg-black text-white relative overflow-hidden">
        <div className="absolute inset-0 bg-[radial-gradient(ellipse_at_center,rgba(239,68,68,0.04)_0%,transparent_70%)] pointer-events-none" />
        <div className="mx-4 max-w-sm rounded-2xl bg-zinc-900/95 backdrop-blur-xl border border-white/[0.08] shadow-2xl shadow-black/60 p-8 text-center">
          <div className="text-4xl mb-4">⚠️</div>
          <p className="text-lg font-medium">{t.reader.loadError || "加载失败"}</p>
          <p className="mt-2 text-sm text-white/40">{apiError}</p>
          <div className="mt-6 flex gap-3 justify-center">
            <button
              onClick={() => window.location.reload()}
              className="rounded-xl bg-accent px-5 py-2.5 text-sm font-medium text-white shadow-lg shadow-accent/25 transition-all duration-150 motion-button active:scale-[0.96]"
            >
              {t.reader.retry || "重试"}
            </button>
            <button
              onClick={() => { void handleBack(); }}
              className="rounded-xl bg-white/[0.06] border border-white/[0.08] px-5 py-2.5 text-sm text-white/70 hover:text-white hover:bg-white/[0.10] transition-all duration-150 motion-button active:scale-[0.96]"
            >
              {t.reader.backToShelf}
            </button>
          </div>
        </div>
      </div>
    );
  }

  // No chapters found
  if (totalChapters === 0) {
    return (
      <div className="flex h-screen items-center justify-center bg-black text-white relative overflow-hidden">
        <div className="absolute inset-0 bg-[radial-gradient(ellipse_at_center,rgba(255,255,255,0.02)_0%,transparent_70%)] pointer-events-none" />
        <div className="mx-4 max-w-sm rounded-2xl bg-zinc-900/95 backdrop-blur-xl border border-white/[0.08] shadow-2xl shadow-black/60 p-8 text-center">
          <div className="text-4xl mb-4">📖</div>
          <p className="text-lg font-medium">{t.reader.comicNotFound}</p>
          <button
            onClick={() => { void handleBack(); }}
            className="mt-6 rounded-xl bg-accent px-5 py-2.5 text-sm font-medium text-white shadow-lg shadow-accent/25 transition-all duration-150 motion-button active:scale-[0.96]"
          >
            {t.reader.backToShelf}
          </button>
        </div>
      </div>
    );
  }

  return (
    <div className="relative h-screen w-full overflow-hidden">
      {/* Text Reader View */}
      <TextReaderView
        chapters={apiChapters}
        currentPage={currentPage}
        onPageChange={handlePageChange}
        onTapCenter={handleTapCenter}
        readerTheme={readerTheme}
        externalShowTOC={showTOC}
        externalShowSettings={showSettingsPanel}
        onShowTOCChange={setShowTOC}
        onShowSettingsChange={setShowSettingsPanel}
        comicId={comicId}
        initialPositionRatio={initialPositionRatio}
        onPositionRatioChange={updatePositionRatio}
        onReaderThemeChange={setReaderTheme}
        onChapterContentLoaded={handleChapterContentLoaded}
        prevVolume={prevVolume ? { comicId: prevVolume.comicId, title: prevVolume.title } : null}
        nextVolume={nextVolume ? { comicId: nextVolume.comicId, title: nextVolume.title } : null}
        onSwitchVolume={(targetId) => { void handleSwitchVolume(targetId); }}
      />

      {/* Series Cross-Volume Navigation Bar (shown below top bar when toolbar is visible) */}
      {seriesVolumes.length > 1 && toolbarVisible && (
        <div className="fixed top-14 left-1/2 z-40 mt-2 flex max-w-[94vw] -translate-x-1/2 items-center gap-1.5 rounded-full border border-white/10 bg-zinc-900/90 px-3 py-1.5 text-xs text-white/85 shadow-lg backdrop-blur-xl">
          <button
            onClick={() => prevVolume && void handleSwitchVolume(prevVolume.comicId)}
            disabled={!prevVolume}
            title={prevVolume ? `${t.series?.prevVolume || "上一卷"}: ${prevVolume.title}` : undefined}
            className="flex items-center gap-0.5 rounded-full px-2 py-0.5 transition-colors hover:bg-white/10 hover:text-white disabled:opacity-35 disabled:hover:bg-transparent"
          >
            <ChevronLeft className="h-3.5 w-3.5" />
            <span className="hidden sm:inline">{t.series?.prevVolume || "上一卷"}</span>
          </button>
          <button
            onClick={() => setShowVolumeDrawer(true)}
            className="flex min-w-0 items-center gap-1.5 rounded-full px-2 py-0.5 text-white/95 transition-colors hover:bg-white/10"
            title={t.series?.volumes || "分卷列表"}
          >
            <Layers className="h-3.5 w-3.5 shrink-0 text-accent" />
            <span className="max-w-[160px] truncate font-medium">{seriesName}</span>
            {currentVolumeIdx >= 0 && (
              <span className="shrink-0 text-white/55">
                ({currentVolumeIdx + 1}/{seriesVolumes.length})
              </span>
            )}
          </button>
          <button
            onClick={() => nextVolume && void handleSwitchVolume(nextVolume.comicId)}
            disabled={!nextVolume}
            title={nextVolume ? `${t.series?.nextVolume || "下一卷"}: ${nextVolume.title}` : undefined}
            className="flex items-center gap-0.5 rounded-full px-2 py-0.5 transition-colors hover:bg-white/10 hover:text-white disabled:opacity-35 disabled:hover:bg-transparent"
          >
            <span className="hidden sm:inline">{t.series?.nextVolume || "下一卷"}</span>
            <ChevronRight className="h-3.5 w-3.5" />
          </button>
        </div>
      )}

      {/* Volume Drawer */}
      {showVolumeDrawer && seriesVolumes.length > 1 && (
        <>
          <div
            className="fixed inset-0 z-50 bg-black/50 backdrop-blur-xs"
            onClick={() => setShowVolumeDrawer(false)}
          />
          <div className="fixed top-0 left-0 z-50 flex h-full w-80 max-w-[85vw] flex-col bg-zinc-900/95 text-white shadow-2xl backdrop-blur-xl">
            <div className="flex items-center justify-between border-b border-white/10 px-4 py-3.5">
              <div className="min-w-0">
                <h3 className="truncate text-sm font-semibold">{seriesName}</h3>
                <p className="text-xs text-white/50">
                  {seriesVolumes.length} {locale === "en" ? "volumes" : "卷"}
                  {currentVolumeIdx >= 0 ? ` · ${currentVolumeIdx + 1}/${seriesVolumes.length}` : ""}
                </p>
              </div>
              <div className="flex items-center gap-1">
                {seriesHref && (
                  <Link
                    href={seriesHref}
                    onClick={() => { void finishReadingActivity(); }}
                    className="rounded-lg px-2 py-1 text-xs text-accent hover:bg-white/10"
                  >
                    {locale === "en" ? "Details" : "详情"}
                  </Link>
                )}
                <button
                  onClick={() => setShowVolumeDrawer(false)}
                  className="rounded-lg p-1.5 text-white/60 hover:bg-white/10 hover:text-white"
                >
                  <X className="h-4 w-4" />
                </button>
              </div>
            </div>
            <div className="flex-1 overflow-y-auto p-2 space-y-1">
              {seriesVolumes.map((vol) => {
                const isCurrent = vol.comicId === comicId;
                const volProgress =
                  vol.pageCount > 0
                    ? calculateStoredReadingProgress(
                        vol.lastReadPage,
                        vol.pageCount,
                        vol.lastReadAt,
                        vol.readingStatus
                      )
                    : 0;
                return (
                  <button
                    key={vol.comicId}
                    onClick={() => void handleSwitchVolume(vol.comicId)}
                    className={`flex w-full items-center justify-between gap-2 rounded-xl px-3 py-2.5 text-left text-xs transition-colors ${
                      isCurrent
                        ? "bg-accent/20 text-accent font-medium"
                        : "text-white/80 hover:bg-white/10"
                    }`}
                  >
                    <div className="min-w-0 flex-1">
                      {vol.sectionTitle && (
                        <div className="truncate text-[10px] text-white/45">{vol.sectionTitle}</div>
                      )}
                      <div className="truncate">
                        <span className="mr-1.5 text-white/45">#{vol.volumeIndex}</span>
                        {vol.title}
                      </div>
                    </div>
                    {vol.pageCount > 0 && (
                      <span className="shrink-0 text-[10px] text-white/50">
                        {volProgress > 0 ? `${volProgress}%` : `${vol.pageCount}${locale === "en" ? "ch" : "章"}`}
                      </span>
                    )}
                  </button>
                );
              })}
            </div>
          </div>
        </>
      )}

      {/* Novel Toolbar */}
      <NovelToolbar
        visible={toolbarVisible}
        title={title}
        currentChapter={currentPage}
        totalChapters={totalChapters}
        isFullscreen={isFullscreen}
        readerTheme={readerTheme}
        onBack={() => { void handleBack(); }}
        onChapterChange={handlePageChange}
        onToggleFullscreen={toggleFullscreen}
        onThemeChange={setReaderTheme}
        onShowInfo={() => setShowInfoPanel(true)}
        onShowTOC={() => setShowTOC(true)}
        onShowSettings={() => setShowSettingsPanel(true)}
        onShowBookmarks={() => {
          setShowTOC(true);
          // 利用自定义事件通知 TextReaderView 切换到书签Tab
          setTimeout(() => {
            window.dispatchEvent(new CustomEvent('novel-show-bookmarks'));
          }, 50);
        }}
        onShowSearch={() => {
          window.dispatchEvent(new CustomEvent('novel-show-search'));
        }}
        onToggleTTS={() => {
          window.dispatchEvent(new CustomEvent('novel-tts-toggle'));
        }}
        onToggleAutoScroll={() => {
          window.dispatchEvent(new CustomEvent('novel-auto-scroll-toggle'));
        }}
        isTTSPlaying={isTTSPlaying}
        isAutoScrolling={isAutoScrolling}
      />

      {/* AI Chat Panel */}
      {aiConfigured && (
        <div onClickCapture={handleAIChatInteract}>
          <AIChatPanel
            comicId={comicId}
            locale={locale}
            contextText={currentChapterText}
            contextLabel={`${apiChapters[currentPage]?.title || `Chapter ${currentPage + 1}`} (${currentPage + 1}/${totalChapters})`}
            readerTheme={readerTheme}
          />
        </div>
      )}

      {/* Info Panel (slide-in from right) */}
      {showInfoPanel && (
        <>
          {/* Backdrop */}
          <div
            className="fixed inset-0 z-40 bg-black/50 animate-backdrop-in"
            onClick={() => setShowInfoPanel(false)}
          />

          {/* Panel */}
          <div className="fixed top-0 right-0 z-50 h-full w-full sm:w-80 overflow-y-auto bg-zinc-900/95 p-4 sm:p-6 shadow-2xl backdrop-blur-xl animate-modal-in">
            {/* Close */}
            <button
              onClick={() => setShowInfoPanel(false)}
              className="absolute top-4 right-4 rounded-lg p-1 text-white/50 transition-colors hover:text-white"
            >
              <X className="h-5 w-5" />
            </button>

            <h2 className="mb-4 sm:mb-6 pr-8 text-lg font-semibold text-white">
              {title}
            </h2>

            {/* Favorite */}
            <div className="mb-4 sm:mb-6">
              <button
                onClick={handleToggleFavorite}
                className={`flex items-center gap-2 rounded-lg px-4 py-2 text-sm font-medium transition-all ${
                  isFavorite
                    ? "bg-rose-500/20 text-rose-400"
                    : "bg-white/5 text-white/60 hover:text-white"
                }`}
              >
                <Heart
                  className={`h-4 w-4 ${isFavorite ? "fill-rose-500" : ""}`}
                />
                {isFavorite ? t.reader.favorited : t.reader.addFavorite}
              </button>
            </div>

            {/* Rating */}
            <div className="mb-4 sm:mb-6">
              <h3 className="mb-2 text-xs font-medium uppercase tracking-wider text-white/40">
                {t.reader.rating}
              </h3>
              <div className="flex gap-1">
                {[1, 2, 3, 4, 5].map((star) => (
                  <button
                    key={star}
                    onClick={() => handleRating(star)}
                    className="p-0.5 transition-transform hover:scale-110"
                  >
                    <Star
                      className={`h-6 w-6 ${
                        star <= rating
                          ? "fill-amber-400 text-amber-400"
                          : "text-white/20"
                      }`}
                    />
                  </button>
                ))}
              </div>
            </div>

            {/* Tags */}
            <div className="mb-4 sm:mb-6">
              <div className="mb-2 flex items-center justify-between">
                <h3 className="text-xs font-medium uppercase tracking-wider text-white/40">
                  {t.reader.tagsLabel}
                </h3>
                {(comicDetail?.tags || []).length > 0 && (
                  <button
                    onClick={handleClearAllTags}
                    className="flex items-center gap-1 rounded-md px-2 py-0.5 text-[10px] text-white/40 transition-colors hover:bg-red-500/10 hover:text-red-400"
                    title={t.reader.clearAllTags}
                  >
                    <Trash2 className="h-3 w-3" />
                    <span>{t.reader.clearAllTags}</span>
                  </button>
                )}
              </div>

              <div className="mb-3 flex flex-wrap gap-2">
                {(comicDetail?.tags || []).map((tag) => (
                  <span
                    key={tag.name}
                    className="flex items-center gap-1 rounded-md bg-accent/20 px-2 py-1 text-xs text-accent"
                  >
                    <Tag className="h-3 w-3" />
                    {tag.name}
                    <button
                      onClick={() => handleRemoveTag(tag.name)}
                      className="ml-0.5 rounded-full p-0.5 transition-colors hover:bg-white/10"
                    >
                      <X className="h-3 w-3" />
                    </button>
                  </span>
                ))}

                {(!comicDetail?.tags || comicDetail.tags.length === 0) && (
                  <span className="text-xs text-white/30">{t.reader.noTags}</span>
                )}
              </div>

              <div className="flex gap-2">
                <input
                  type="text"
                  value={newTag}
                  onChange={(e) => setNewTag(e.target.value)}
                  onKeyDown={(e) => e.key === "Enter" && handleAddTag()}
                  placeholder={t.reader.addTagPlaceholder}
                  className="flex-1 rounded-lg bg-white/5 px-3 py-1.5 text-xs text-white placeholder-white/30 outline-none focus:ring-1 focus:ring-accent/50"
                />
                <button
                  onClick={handleAddTag}
                  disabled={!newTag.trim()}
                  className="rounded-lg bg-accent/20 px-2 py-1.5 text-accent transition-colors hover:bg-accent/30 disabled:opacity-30"
                >
                  <Plus className="h-4 w-4" />
                </button>
              </div>
            </div>

            {/* Reading Info */}
            <div className="mb-4 sm:mb-6">
              <h3 className="mb-2 text-xs font-medium uppercase tracking-wider text-white/40">
                {t.reader.readingInfo}
              </h3>
              <div className="space-y-2 text-xs text-white/60">
                <div className="flex justify-between">
                  <span>{t.reader.currentPage}</span>
                  <span className="text-white/80">
                    {currentPage + 1} / {totalChapters}
                  </span>
                </div>
                <div className="flex justify-between">
                  <span>{t.reader.readProgress}</span>
                  <span className="text-white/80">
                    {calculateReadingProgress(currentPage, totalChapters)}%
                  </span>
                </div>
                {comicDetail?.lastReadAt && (
                  <div className="flex justify-between">
                    <span>{t.reader.lastRead}</span>
                    <span className="text-white/80">
                      {new Date(comicDetail.lastReadAt).toLocaleDateString(locale)}
                    </span>
                  </div>
                )}
              </div>
              {/* Progress bar */}
              <div className="mt-3 h-1.5 overflow-hidden rounded-full bg-white/10">
                <div
                  className="h-full rounded-full bg-accent transition-all duration-300"
                  style={{
                    width: `${calculateReadingProgress(currentPage, totalChapters)}%`,
                  }}
                />
              </div>
            </div>

            {/* Keyboard Shortcuts - 仅桌面端显示 */}
            <div className="hidden sm:block">
              <h3 className="mb-2 text-xs font-medium uppercase tracking-wider text-white/40">
                {t.reader.shortcuts}
              </h3>
              <div className="space-y-1.5 text-xs text-white/40">
                <div className="flex justify-between">
                  <span>{t.reader.turnPage}</span>
                  <span>← → / A D</span>
                </div>
                <div className="flex justify-between">
                  <span>{t.reader.fullscreen}</span>
                  <span>F</span>
                </div>
                <div className="flex justify-between">
                  <span>{t.reader.infoPanel}</span>
                  <span>I</span>
                </div>
                <div className="flex justify-between">
                  <span>{t.reader.goBack}</span>
                  <span>Esc</span>
                </div>
              </div>
            </div>
          </div>
        </>
      )}
    </div>
  );
}
