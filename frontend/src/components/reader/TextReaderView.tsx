"use client";

import { useState, useEffect, useRef, useCallback, useMemo } from "react";
import { ChevronLeft, ChevronRight, List, Minus, Plus, Type, Brain, Loader2, BookOpenCheck, Bookmark, BookmarkPlus, Trash2, Search, X, Copy, MessageSquare, Highlighter, Volume2, Pause, Play, Timer, Square, Pencil, Download } from "lucide-react";
import type { ReaderTheme } from "@/components/reader/ReaderToolbar";
import { useLocale, useTranslation, pickLocaleText } from "@/lib/i18n";
import { useAIStatus } from "@/hooks/useAIStatus";
import { useAuth } from "@/lib/auth-context";
import { apiPath } from "@/lib/base-path";
import { idbSave, idbLoad } from "@/lib/idb-backup";
import { useNeuralTtsPlayer } from "@/hooks/useNeuralTtsPlayer";
import { fetchTtsStatus, loadWebTtsPreferences, saveWebTtsPreferences, TTS_PREFERENCES_EVENT, type TtsStatus, type WebTtsPreferences } from "@/lib/tts-api";
import {
  listBookmarks,
  upsertBookmark,
  updateBookmark,
  deleteBookmark,
  importBookmarks,
  listHighlights,
  upsertHighlight,
  deleteHighlight,
  importHighlights,
  getHighlightsExportUrl,
  getReaderPreferences,
  saveReaderPreference,
} from "@/api/readerAssets";
import { calculateReadingProgress } from "@/lib/progress";
import { themeColorMap, themePreviewColorKeys, paddingOptions, pageModeOptions, isPageMode, loadWebNovelPageMode } from "./text-reader-themes";
import type { ThemeColors, PageMode } from "./text-reader-themes";
import type { NovelBookmark, TextHighlight, SearchResult, ChapterInfo, TextReaderViewProps } from "./text-reader-types";
import NovelBookmarkEditor from "./NovelBookmarkEditor";
import { createNovelBookmark, normalizeNovelBookmarks, sortNovelBookmarks } from "./novel-bookmarks";
import { extractPlainTextFromHTML } from "@/lib/sanitize-html";
import SanitizedHtmlContent from "./SanitizedHtmlContent";
import RealisticNovelView from "./RealisticNovelView";
import { loadPageFlipSoundEnabled, savePageFlipSoundEnabled } from "@/lib/reader/paperSound";

export default function TextReaderView({
  chapters,
  currentPage,
  onPageChange,
  onTapCenter,
  readerTheme = "night",
  onShowTOCChange,
  onShowSettingsChange,
  externalShowTOC,
  externalShowSettings,
  comicId,
  initialPositionRatio,
  onPositionRatioChange,
  onReaderThemeChange,
  onChapterContentLoaded,
  prevVolume,
  nextVolume,
  onSwitchVolume,
}: TextReaderViewProps & {
  onChapterContentLoaded?: (content: string) => void;
}) {
  const onChapterContentLoadedRef = useRef(onChapterContentLoaded);
  onChapterContentLoadedRef.current = onChapterContentLoaded;
  const { locale } = useLocale();
  const t = useTranslation();
  const novelUi = useMemo(
    () =>
      pickLocaleText(locale, {
        "zh-CN": {
          recapFailed: "生成前情提要失败，请稍后重试",
          recapNetworkError: "网络异常，生成前情提要失败",
          viewRecap: "📖 查看前情提要",
          recapTitle: "前情提要",
          retry: "重试",
          generatingRecap: "生成前情提要中...",
          noRecap: "暂无前情提要",
          doubleSpread: (on: boolean) => `双页摊开（宽屏）：${on ? "开" : "关"}`,
          paperSound: (on: boolean) => `翻页音效：${on ? "开" : "关"}`,
          aiSummaries: "AI 章节摘要",
          toggleSection: "展开或折叠子目录",
          generating: "生成中...",
        },
        "zh-TW": {
          recapFailed: "產生前情提要失敗，請稍後重試",
          recapNetworkError: "網路異常，產生前情提要失敗",
          viewRecap: "📖 查看前情提要",
          recapTitle: "前情提要",
          retry: "重試",
          generatingRecap: "產生前情提要中...",
          noRecap: "暫無前情提要",
          doubleSpread: (on: boolean) => `雙頁攤開（寬螢幕）：${on ? "開" : "關"}`,
          paperSound: (on: boolean) => `翻頁音效：${on ? "開" : "關"}`,
          aiSummaries: "AI 章節摘要",
          toggleSection: "展開或摺疊子目錄",
          generating: "產生中...",
        },
        ja: {
          recapFailed: "これまでのあらすじの生成に失敗しました。しばらくしてから再試行してください",
          recapNetworkError: "ネットワークエラーによりあらすじを生成できませんでした",
          viewRecap: "📖 これまでのあらすじを見る",
          recapTitle: "これまでのあらすじ",
          retry: "再試行",
          generatingRecap: "あらすじを生成中...",
          noRecap: "あらすじはありません",
          doubleSpread: (on: boolean) => `見開き表示（ワイド画面）：${on ? "オン" : "オフ"}`,
          paperSound: (on: boolean) => `ページめくり効果音：${on ? "オン" : "オフ"}`,
          aiSummaries: "AI 章要約",
          toggleSection: "セクションを展開／折りたたみ",
          generating: "生成中...",
        },
        en: {
          recapFailed: "Failed to generate recap",
          recapNetworkError: "Network error while generating recap",
          viewRecap: "📖 Previously On...",
          recapTitle: "Previously On...",
          retry: "Retry",
          generatingRecap: "Generating recap...",
          noRecap: "No recap available",
          doubleSpread: (on: boolean) => `Book Spread (Wide): ${on ? "On" : "Off"}`,
          paperSound: (on: boolean) => `Paper Sound: ${on ? "On" : "Off"}`,
          aiSummaries: "AI Chapter Summaries",
          toggleSection: "Expand or collapse section",
          generating: "Generating...",
        },
      }),
    [locale]
  );
  const { aiConfigured } = useAIStatus();
  const { user } = useAuth();
  const uid = user?.id ?? "anon";
  const [content, setContent] = useState("");
  const [chapterTitle, setChapterTitle] = useState("");
  const [isHTML, setIsHTML] = useState(false);
  const [loading, setLoading] = useState(false);
  const [fontSize, setFontSize] = useState(() => {
    if (typeof window !== "undefined") {
      return parseInt(localStorage.getItem("textReaderFontSize") || "18", 10);
    }
    return 18;
  });
  const [lineHeight, setLineHeight] = useState(() => {
    if (typeof window !== "undefined") {
      return parseFloat(localStorage.getItem("textReaderLineHeight") || "1.8");
    }
    return 1.8;
  });
  const [letterSpacing, setLetterSpacing] = useState(() => {
    if (typeof window !== "undefined") {
      return parseFloat(localStorage.getItem("textReaderLetterSpacing") || "0");
    }
    return 0;
  });
  const [showTOC, setShowTOC] = useState(false);
  const [showSettings, setShowSettings] = useState(false);
  const [collapsedTOCIndexes, setCollapsedTOCIndexes] = useState<Set<number>>(() => new Set());
  // 章节摘要状态
  const [chapterSummaries, setChapterSummaries] = useState<Record<number, string>>({});
  const [summaryLoadingIdx, setSummaryLoadingIdx] = useState<number | null>(null);
  const [showSummaries, setShowSummaries] = useState(false);
  // 前情提要状态
  const [recapLoading, setRecapLoading] = useState(false);
  const [recapData, setRecapData] = useState<{ summary: string; keyCharacters?: string; lastCliffhanger?: string } | null>(null);
  const [recapError, setRecapError] = useState<string | null>(null);
  const [showRecap, setShowRecap] = useState(false);
  const recapReqIdRef = useRef(0);

  // 当章节切换时隐藏前情提要并使旧请求失效
  useEffect(() => {
    recapReqIdRef.current += 1;
    setShowRecap(false);
    setRecapData(null);
    setRecapError(null);
    setRecapLoading(false);
  }, [currentPage]);

  const handleLoadChapterRecap = useCallback(async () => {
    if (!comicId || recapLoading) return;
    const reqId = ++recapReqIdRef.current;
    setRecapLoading(true);
    setRecapError(null);
    setShowRecap(true);
    try {
      const res = await fetch(apiPath(`/api/comics/${comicId}/ai-chapter-recap`), {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ chapterIndex: currentPage, targetLang: locale }),
      });
      if (recapReqIdRef.current !== reqId) return;
      const data = await res.json().catch(() => null);
      if (!res.ok) {
        setRecapData(null);
        setRecapError(
          (typeof data?.error === "string" && data.error.trim()) || novelUi.recapFailed
        );
        return;
      }
      const raw = data?.recap;
      const normalized =
        raw && typeof raw === "object"
          ? {
              summary: typeof raw.summary === "string" ? raw.summary.trim() : "",
              keyCharacters: typeof raw.keyCharacters === "string" ? raw.keyCharacters.trim() : "",
              lastCliffhanger: typeof raw.lastCliffhanger === "string" ? raw.lastCliffhanger.trim() : "",
            }
          : typeof raw === "string" && raw.trim()
            ? { summary: raw.trim(), keyCharacters: "", lastCliffhanger: "" }
            : null;
      if (normalized && (normalized.summary || normalized.keyCharacters || normalized.lastCliffhanger)) {
        setRecapData(normalized);
      } else {
        setRecapData(null);
      }
    } catch {
      if (recapReqIdRef.current !== reqId) return;
      setRecapData(null);
      setRecapError(novelUi.recapNetworkError);
    } finally {
      if (recapReqIdRef.current === reqId) {
        setRecapLoading(false);
      }
    }
  }, [comicId, currentPage, locale, recapLoading]);

  // 外部控制TOC和Settings的显示
  useEffect(() => {
    if (externalShowTOC !== undefined) setShowTOC(externalShowTOC);
  }, [externalShowTOC]);

  useEffect(() => {
    if (externalShowSettings !== undefined) setShowSettings(externalShowSettings);
  }, [externalShowSettings]);

  // 向父组件通知状态变化
  useEffect(() => {
    onShowTOCChange?.(showTOC);
  }, [showTOC, onShowTOCChange]);

  useEffect(() => {
    onShowSettingsChange?.(showSettings);
  }, [showSettings, onShowSettingsChange]);

  const normalizedTOCChapters = useMemo(() => {
    const ancestors: number[] = [];
    const normalized = chapters.map((chapter, index) => {
      const level = Math.min(Math.max(0, chapter.level ?? 0), ancestors.length);
      while (ancestors.length > level) ancestors.pop();
      let parentIndex = chapter.parentIndex;
      if (parentIndex === undefined && level > 0 && ancestors.length > 0) {
        parentIndex = ancestors[ancestors.length - 1];
      }
      ancestors.push(index);
      return { ...chapter, level, parentIndex };
    });
    return normalized.map((chapter, index) => ({
      ...chapter,
      hasChildren:
        chapter.hasChildren ??
        (index + 1 < normalized.length && normalized[index + 1].level > chapter.level),
    }));
  }, [chapters]);

  const visibleTOCChapters = useMemo(() => {
    return normalizedTOCChapters
      .map((chapter, index) => ({ chapter, index }))
      .filter(({ chapter }) => {
        let parentIndex = chapter.parentIndex;
        const visited = new Set<number>();
        while (parentIndex !== undefined && parentIndex >= 0 && !visited.has(parentIndex)) {
          if (collapsedTOCIndexes.has(parentIndex)) return false;
          visited.add(parentIndex);
          parentIndex = normalizedTOCChapters[parentIndex]?.parentIndex;
        }
        return true;
      });
  }, [normalizedTOCChapters, collapsedTOCIndexes]);

  useEffect(() => {
    setCollapsedTOCIndexes(new Set());
  }, [chapters]);

  useEffect(() => {
    if (!showTOC) return;
    setCollapsedTOCIndexes((previous) => {
      const next = new Set(previous);
      let changed = false;
      let parentIndex = normalizedTOCChapters[currentPage]?.parentIndex;
      const visited = new Set<number>();
      while (parentIndex !== undefined && parentIndex >= 0 && !visited.has(parentIndex)) {
        if (next.delete(parentIndex)) changed = true;
        visited.add(parentIndex);
        parentIndex = normalizedTOCChapters[parentIndex]?.parentIndex;
      }
      return changed ? next : previous;
    });
  }, [showTOC, currentPage, normalizedTOCChapters]);
  const [fontFamily, setFontFamily] = useState(() => {
    if (typeof window !== "undefined") {
      return localStorage.getItem("textReaderFontFamily") || "system";
    }
    return "system";
  });
  // 页边距档位
  const [paddingLevel, setPaddingLevel] = useState(() => {
    if (typeof window !== "undefined") {
      return localStorage.getItem("textReaderPadding") || "standard";
    }
    return "standard";
  });
  // 书签
  const [bookmarks, setBookmarks] = useState<NovelBookmark[]>([]);
  const [bookmarksHydratedFor, setBookmarksHydratedFor] = useState<string | null>(null);
  const [bookmarkEditor, setBookmarkEditor] = useState<{ bookmark: NovelBookmark; isNew: boolean } | null>(null);
  const [pendingBookmark, setPendingBookmark] = useState<NovelBookmark | null>(null);

  // 优先从用户维度缓存恢复，缺失时一次性迁移旧版 localStorage / IndexedDB 并从云端同步。
  useEffect(() => {
    let cancelled = false;
    setBookmarksHydratedFor(null);
    setBookmarks([]);
    setBookmarkEditor(null);
    setPendingBookmark(null);
    if (!comicId) {
      return;
    }

    const scopeKey = `${uid}:${comicId}`;
    const userKey = `novel-bookmarks-${uid}-${comicId}`;
    const legacyKey = `novel-bookmarks-${comicId}`;
    const migratedKey = `nowen-reader:migrated:novel-bookmarks:${uid}:${comicId}`;

    const isMigrated = (() => {
      try {
        return localStorage.getItem(migratedKey) === "1";
      } catch {
        return false;
      }
    })();

    const hydrate = async () => {
      let localList: NovelBookmark[] = [];
      let legacyList: NovelBookmark[] = [];

      try {
        const storedUser = localStorage.getItem(userKey);
        if (storedUser !== null) {
          localList = normalizeNovelBookmarks(JSON.parse(storedUser));
        } else {
          const idbUser = await idbLoad<unknown>(userKey, null);
          if (idbUser !== null) {
            localList = normalizeNovelBookmarks(idbUser);
          }
        }
      } catch {
        // ignore local read errors
      }

      if (!isMigrated) {
        try {
          const storedLegacy = localStorage.getItem(legacyKey);
          if (storedLegacy !== null) {
            legacyList = normalizeNovelBookmarks(JSON.parse(storedLegacy));
          } else {
            const idbLegacy = await idbLoad<unknown>(legacyKey, null);
            if (idbLegacy !== null) {
              legacyList = normalizeNovelBookmarks(idbLegacy);
            }
          }
        } catch {
          // ignore legacy read errors
        }
      }

      if (cancelled) return;
      const initialList = localList.length > 0 ? localList : legacyList;
      setBookmarks(initialList);
      setBookmarksHydratedFor(scopeKey);

      if (!user?.id) return;

      try {
        const remote =
          !isMigrated && legacyList.length > 0
            ? await importBookmarks(
                comicId,
                legacyList.map((b) => ({
                  id: b.id,
                  pageIndex: b.chapterIndex,
                  positionRatio: b.positionRatio,
                  chapterTitle: b.chapterTitle,
                  name: b.name,
                  note: b.note,
                  createdAt: b.timestamp,
                  updatedAt: b.updatedAt,
                }))
              )
            : await listBookmarks(comicId);
        if (cancelled) return;

        if (!isMigrated) {
          try {
            localStorage.setItem(migratedKey, "1");
            if (legacyList.length > 0) {
              localStorage.removeItem(legacyKey);
            }
          } catch {
            // ignore storage errors
          }
        }

        const mapped = normalizeNovelBookmarks(
          remote.map((b) => ({
            id: b.id,
            chapterIndex: b.pageIndex,
            chapterTitle: b.chapterTitle,
            name: b.name,
            note: b.note,
            positionRatio: b.positionRatio,
            timestamp: b.createdAt,
            updatedAt: b.updatedAt,
          }))
        );
        setBookmarks(mapped);
        setBookmarksHydratedFor(scopeKey);
      } catch {
        // Offline / server error: retain local cache
      }
    };

    void hydrate();
    return () => {
      cancelled = true;
    };
  }, [comicId, uid, user?.id]);
  // 目录面板的当前Tab: 'toc' | 'bookmark'
  const [tocTab, setTocTab] = useState<'toc' | 'bookmark'>('toc');
  // 当前时间（用于底部状态条）
  const [currentTime, setCurrentTime] = useState('');
  // 翻页模式（Web 端默认上下滚动；与手机 App 的 pageMode 独立，避免被移动端默认的 swipe 覆盖）
  const [pageMode, setPageMode] = useState<PageMode>(loadWebNovelPageMode);
  // 仿真翻页附加选项：宽屏双页实体书摊开 & 翻页纸张音效
  const [novelDoubleSpread, setNovelDoubleSpread] = useState<boolean>(() => {
    if (typeof window !== "undefined") {
      const saved = localStorage.getItem("textReaderDoubleSpread");
      return saved === null ? true : saved === "1";
    }
    return true;
  });
  const [novelFlipSound, setNovelFlipSound] = useState<boolean>(() =>
    loadPageFlipSoundEnabled()
  );
  useEffect(() => {
    try {
      localStorage.setItem("textReaderDoubleSpread", novelDoubleSpread ? "1" : "0");
    } catch {
      // ignore
    }
  }, [novelDoubleSpread]);
  useEffect(() => {
    savePageFlipSoundEnabled(novelFlipSound);
  }, [novelFlipSound]);
  // 划线标注（用户隔离缓存 + 云端同步 + 旧版一次性迁移）
  const [highlights, setHighlights] = useState<TextHighlight[]>([]);
  const [highlightsHydratedFor, setHighlightsHydratedFor] = useState<string | null>(null);

  useEffect(() => {
    let cancelled = false;
    setHighlightsHydratedFor(null);
    setHighlights([]);
    if (!comicId) return;

    const scopeKey = `${uid}:${comicId}`;
    const userKey = `novel-highlights-${uid}-${comicId}`;
    const legacyKey = `novel-highlights-${comicId}`;
    const migratedKey = `nowen-reader:migrated:novel-highlights:${uid}:${comicId}`;

    const isMigrated = (() => {
      try {
        return localStorage.getItem(migratedKey) === "1";
      } catch {
        return false;
      }
    })();

    const hydrate = async () => {
      let localList: TextHighlight[] = [];
      let legacyList: TextHighlight[] = [];

      try {
        const storedUser = localStorage.getItem(userKey);
        if (storedUser !== null) {
          const parsed = JSON.parse(storedUser);
          if (Array.isArray(parsed)) localList = parsed as TextHighlight[];
        } else {
          const idbUser = await idbLoad<TextHighlight[]>(userKey, []);
          if (Array.isArray(idbUser) && idbUser.length > 0) {
            localList = idbUser;
          }
        }
      } catch {
        // ignore local read errors
      }

      if (!isMigrated) {
        try {
          const storedLegacy = localStorage.getItem(legacyKey);
          if (storedLegacy !== null) {
            const parsed = JSON.parse(storedLegacy);
            if (Array.isArray(parsed)) legacyList = parsed as TextHighlight[];
          } else {
            const idbLegacy = await idbLoad<TextHighlight[]>(legacyKey, []);
            if (Array.isArray(idbLegacy) && idbLegacy.length > 0) {
              legacyList = idbLegacy;
            }
          }
        } catch {
          // ignore legacy read errors
        }
      }

      if (cancelled) return;
      const initialList = localList.length > 0 ? localList : legacyList;
      setHighlights(initialList);
      setHighlightsHydratedFor(scopeKey);

      if (!user?.id) return;

      try {
        const remote =
          !isMigrated && legacyList.length > 0
            ? await importHighlights(
                comicId,
                legacyList.map((h) => ({
                  id: h.id,
                  chapterIndex: h.chapterIndex,
                  chapterTitle: h.chapterTitle || chapters[h.chapterIndex]?.title || chapters[h.chapterIndex]?.name || "",
                  text: h.text,
                  note: h.note,
                  color: h.color || "#fbbf24",
                  createdAt: h.timestamp,
                }))
              )
            : await listHighlights(comicId);
        if (cancelled) return;

        if (!isMigrated) {
          try {
            localStorage.setItem(migratedKey, "1");
            if (legacyList.length > 0) {
              localStorage.removeItem(legacyKey);
            }
          } catch {
            // ignore storage errors
          }
        }

        const mapped: TextHighlight[] = remote.map((h) => ({
          id: h.id,
          chapterIndex: h.chapterIndex,
          chapterTitle: h.chapterTitle,
          text: h.text,
          note: h.note || undefined,
          color: h.color || "#fbbf24",
          timestamp: h.createdAt,
        }));
        setHighlights(mapped);
        setHighlightsHydratedFor(scopeKey);
      } catch {
        // Offline / server error: retain local cache
      }
    };

    void hydrate();
    return () => {
      cancelled = true;
    };
  }, [comicId, uid, user?.id]); // eslint-disable-line react-hooks/exhaustive-deps
  // 选词弹出菜单
  const [selectionMenu, setSelectionMenu] = useState<{
    x: number; y: number; text: string;
  } | null>(null);
  const [highlightNote, setHighlightNote] = useState('');
  const [showNoteInput, setShowNoteInput] = useState(false);
  // 全书搜索
  const [showSearch, setShowSearch] = useState(false);
  const [searchQuery, setSearchQuery] = useState('');
  const [searchResults, setSearchResults] = useState<SearchResult[]>([]);
  const [searchLoading, setSearchLoading] = useState(false);
  const [searchTruncated, setSearchTruncated] = useState(false);
  const searchInputRef = useRef<HTMLInputElement>(null);
  // 左右滑动翻页触摸状态
  const touchStartRef = useRef<{ x: number; y: number } | null>(null);
  // 用于区分「点击」和「滑动后抬起」，防止滚动后误触工具栏
  const scrollTouchStartRef = useRef<{ x: number; y: number } | null>(null);
  // TTS 听书状态
  const [ttsPlaying, setTtsPlaying] = useState(false);
  const [ttsPaused, setTtsPaused] = useState(false);
  const [ttsRate, setTtsRate] = useState(() => {
    if (typeof window !== "undefined") {
      return parseFloat(localStorage.getItem("textReaderTtsRate") || "1.0");
    }
    return 1.0;
  });
  const [ttsSupported, setTtsSupported] = useState(false);
  const [showTtsPanel, setShowTtsPanel] = useState(false);
  const ttsUtteranceRef = useRef<SpeechSynthesisUtterance | null>(null);
  // TTS 会话 ID（用于防止幽灵播放）
  const ttsSessionRef = useRef<number>(0);
  // auto-next 定时器
  const autoNextTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  // 章节加载完成标志
  const chapterLoadedRef = useRef(false);

  // AI 优化朗读状态（aiScript 与设置页 WebTtsPreferences 共用，实时同步）
  const aiTtsRecap = true;
  const [aiTtsSegments, setAiTtsSegments] = useState<Array<{
    type: string;
    speaker: string;
    text: string;
    pauseAfterMs: number;
  }>>([]);
  const [aiTtsCurrentIndex, setAiTtsCurrentIndex] = useState(0);
  const [aiTtsPreparing, setAiTtsPreparing] = useState(false);
  const [aiTtsError, setAiTtsError] = useState<string | null>(null);
  const [aiTtsCached, setAiTtsCached] = useState(false);

  // 服务器神经语音（章节清单 + <audio>），不可用时回退浏览器 speechSynthesis
  const [ttsServerStatus, setTtsServerStatus] = useState<TtsStatus | null>(null);
  const [ttsPrefs, setTtsPrefs] = useState<WebTtsPreferences>(() => loadWebTtsPreferences());
  const aiTtsEnabled = ttsPrefs.aiScript;
  const updateWebTtsPrefs = useCallback((patch: Partial<WebTtsPreferences>) => {
    setTtsPrefs((prev) => {
      const next = { ...prev, ...patch };
      saveWebTtsPreferences(next);
      return next;
    });
  }, []);
  const neuralUsable = !!comicId && ttsPrefs.engine !== "browser" && !!ttsServerStatus?.canUse;
  const neuralChapterEndRef = useRef<() => void>(() => {});
  const stopTTSRef = useRef<() => void>(() => {});
  const neural = useNeuralTtsPlayer({
    rate: ttsRate,
    onChapterEnd: () => neuralChapterEndRef.current(),
    onExternalStop: () => stopTTSRef.current(),
    onPausedChange: (value) => setTtsPaused(value),
  });
  const {
    prime: neuralPrime,
    start: neuralStart,
    stop: neuralStop,
    pause: neuralPause,
    resume: neuralResume,
    seek: neuralSeek,
    active: neuralActive,
    currentIndex: neuralIndex,
    manifest: neuralManifest,
  } = neural;
  const neuralSegment = neuralActive ? neuralManifest?.segments[neuralIndex] : undefined;
  // 本次播放使用的方式（用于断点记录）
  const ttsModeRef = useRef<"neural" | "ai" | "original">("original");
  // 自动下一章 / 断点续听：目标章节加载完成后再开始播放
  const pendingAutoStartRef = useRef<{
    chapter: number;
    from: number;
    session: number;
    resume?: { segmentIndex: number; contentHash?: string };
  } | null>(null);
  const [autoStartTick, setAutoStartTick] = useState(0);

  // 睡眠定时状态
  const [sleepTimer, setSleepTimer] = useState<number | null>(null); // 分钟数，null 表示未设置
  const [sleepTimerRemaining, setSleepTimerRemaining] = useState(0); // 剩余秒数
  const sleepTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  const sleepTimerStartRef = useRef<number>(0);
  const [showSleepMenu, setShowSleepMenu] = useState(false);
  const sleepTimerValueRef = useRef<number | null>(null);
  sleepTimerValueRef.current = sleepTimer;

  // 断点续听状态
  const [resumePrompt, setResumePrompt] = useState<{
    chapterIndex: number;
    segmentIndex: number;
    mode: string;
    contentHash?: string;
  } | null>(null);

  // 自动翻页状态
  const [autoScrollActive, setAutoScrollActive] = useState(false);
  const [autoScrollSpeed, setAutoScrollSpeed] = useState(() => {
    if (typeof window !== "undefined") {
      return parseInt(localStorage.getItem("textReaderAutoScrollSpeed") || "2", 10);
    }
    return 2;
  });
  const autoScrollTimerRef = useRef<ReturnType<typeof setInterval> | null>(null);
  const contentRef = useRef<HTMLDivElement>(null);
  // swipe 模式章内分页
  const [swipePage, setSwipePage] = useState(0);
  const [swipeTotalPages, setSwipeTotalPages] = useState(1);
  const swipeInnerRef = useRef<HTMLDivElement>(null);
  // 追踪异步 HTML 净化何时写入 DOM，避免首章加载 dompurify 前提前计算高度或消费进度恢复
  const [renderedHtmlKey, setRenderedHtmlKey] = useState<string | null>(null);
  const currentHtmlKey = isHTML ? `${comicId ?? ""}:${currentPage}:${content.length}:${content.slice(0, 64)}` : null;
  const htmlReady = !isHTML || (!loading && renderedHtmlKey === currentHtmlKey);
  const handleHtmlRendered = useCallback(() => {
    setRenderedHtmlKey(currentHtmlKey);
  }, [currentHtmlKey]);
  // 搜索取消句柄
  const searchAbortRef = useRef<AbortController | null>(null);

  // Load chapter content
  useEffect(() => {
    if (!chapters[currentPage]) return;

    const url = chapters[currentPage].url;
    const controller = new AbortController();
    setLoading(true);
    chapterLoadedRef.current = false;

    fetch(apiPath(url), { signal: controller.signal })
      .then((res) => {
        if (!res.ok) throw new Error("Failed to load chapter");
        return res.json();
      })
      .then((data) => {
        if (controller.signal.aborted) return;
        const loadedContent = data.content || "";
        setContent(loadedContent);
        setChapterTitle(data.title || chapters[currentPage].title || "");
        // Detect if content is HTML (from EPUB)
        const mime = data.mimeType || "";
        setIsHTML(mime.includes("html"));
        chapterLoadedRef.current = true;
        onChapterContentLoadedRef.current?.(loadedContent);
      })
      .catch((err) => {
        if (controller.signal.aborted || err?.name === "AbortError") return;
        setContent(t.reader.loadError);
        setIsHTML(false);
        chapterLoadedRef.current = true;
        onChapterContentLoadedRef.current?.("");
      })
      .finally(() => {
        if (!controller.signal.aborted) {
          setLoading(false);
        }
      });

    return () => {
      controller.abort();
    };
  }, [currentPage, chapters]);

  // Scroll to top on chapter change + reset swipe page + reset TTS state
  useEffect(() => {
    if (contentRef.current) {
      contentRef.current.scrollTop = 0;
    }
    setSwipePage(0);
    // 清除 AI TTS 状态
    setAiTtsSegments([]);
    setAiTtsCurrentIndex(0);
    setAiTtsError(null);
    // 清除 auto-next 定时器
    if (autoNextTimerRef.current) {
      clearTimeout(autoNextTimerRef.current);
      autoNextTimerRef.current = null;
    }
  }, [currentPage]);

  // swipe 模式下计算章内总页数
  useEffect(() => {
    if (pageMode !== 'swipe' || loading || !htmlReady) {
      setSwipeTotalPages(1);
      return;
    }
    // 延迟计算，等渲染完成
    const timer = setTimeout(() => {
      const container = contentRef.current;
      const inner = swipeInnerRef.current;
      if (!container || !inner) { setSwipeTotalPages(1); return; }
      const viewH = container.clientHeight;
      const contentH = inner.scrollHeight;
      if (viewH <= 0) { setSwipeTotalPages(1); return; }
      setSwipeTotalPages(Math.max(1, Math.ceil(contentH / viewH)));
    }, 100);
    return () => clearTimeout(timer);
  }, [pageMode, loading, htmlReady, content, fontSize, lineHeight, letterSpacing, fontFamily, paddingLevel, currentPage]);

  // 字体/行高等变化时重置 swipePage
  useEffect(() => {
    setSwipePage(0);
  }, [fontSize, lineHeight, letterSpacing, fontFamily, paddingLevel]);

  // swipePage 设置为 Infinity 时 clamp 到实际最后一页
  useEffect(() => {
    if (swipePage >= swipeTotalPages && swipeTotalPages > 0) {
      setSwipePage(swipeTotalPages - 1);
    }
  }, [swipePage, swipeTotalPages]);

  useEffect(() => {
    if (!pendingBookmark || pendingBookmark.chapterIndex !== currentPage || loading || !htmlReady) return;
    const isPaged = pageMode === "swipe" || pageMode === "realistic";
    const timer = window.setTimeout(() => {
      const ratio = Math.min(1, Math.max(0, pendingBookmark.positionRatio));
      if (isPaged) {
        setSwipePage(Math.round(ratio * Math.max(0, swipeTotalPages - 1)));
      } else if (contentRef.current) {
        const maxScroll = Math.max(0, contentRef.current.scrollHeight - contentRef.current.clientHeight);
        contentRef.current.scrollTop = maxScroll * ratio;
      }
      setPendingBookmark(null);
    }, isPaged ? 180 : 50);
    return () => window.clearTimeout(timer);
  }, [pendingBookmark, currentPage, loading, htmlReady, content, pageMode, swipeTotalPages]);

  // Persist font settings
  useEffect(() => {
    localStorage.setItem("textReaderFontSize", String(fontSize));
  }, [fontSize]);

  useEffect(() => {
    localStorage.setItem("textReaderLineHeight", String(lineHeight));
  }, [lineHeight]);

  useEffect(() => {
    localStorage.setItem("textReaderLetterSpacing", String(letterSpacing));
  }, [letterSpacing]);

  useEffect(() => {
    localStorage.setItem("textReaderFontFamily", fontFamily);
  }, [fontFamily]);

  // 保存页边距设置
  useEffect(() => {
    localStorage.setItem("textReaderPadding", paddingLevel);
  }, [paddingLevel]);

  // 初始云端章节内阅读位置恢复与上报节流
  const appliedInitialRatioForRef = useRef<string | null>(null);
  const restoringPositionRef = useRef(false);
  const lastEmittedRatioRef = useRef<number | null>(null);

  useEffect(() => {
    appliedInitialRatioForRef.current = null;
    lastEmittedRatioRef.current = null;
  }, [comicId]);

  const emitPositionRatio = useCallback(
    (ratio: number) => {
      if (!onPositionRatioChange) return;
      const clamped = Math.round(Math.max(0, Math.min(1, ratio)) * 1000) / 1000;
      if (
        lastEmittedRatioRef.current !== null &&
        Math.abs(clamped - lastEmittedRatioRef.current) < 0.01
      ) {
        return;
      }
      lastEmittedRatioRef.current = clamped;
      onPositionRatioChange(clamped);
    },
    [onPositionRatioChange]
  );

  // 小说全局阅读偏好（global_novel）云端同步
  const novelPrefsHydratedForRef = useRef<string | null>(null);
  const suppressNextNovelPrefSaveRef = useRef(false);
  const novelPrefSaveTimerRef = useRef<number | null>(null);
  const remoteGlobalNovelRef = useRef<Record<string, unknown>>({});
  const latestNovelPrefsRef = useRef({
    fontSize,
    lineHeight,
    letterSpacing,
    fontFamily,
    paddingLevel,
    pageMode,
    theme: readerTheme,
  });
  latestNovelPrefsRef.current = {
    fontSize,
    lineHeight,
    letterSpacing,
    fontFamily,
    paddingLevel,
    pageMode,
    theme: readerTheme,
  };

  useEffect(() => {
    let cancelled = false;
    novelPrefsHydratedForRef.current = null;

    if (!user?.id) {
      novelPrefsHydratedForRef.current = uid;
      return;
    }

    const syncNovelPrefs = async () => {
      try {
        const res = await getReaderPreferences();
        if (cancelled) return;
        const remote = res.globalNovel;
        const hasRemote =
          remote && typeof remote === "object" && Object.keys(remote).length > 0;
        const migratedKey = `nowen-reader:migrated:novel-prefs:${uid}`;

        if (hasRemote) {
          remoteGlobalNovelRef.current = { ...remote };
          const cur = latestNovelPrefsRef.current;
          let localStateChanged = false;
          if (
            typeof remote.fontSize === "number" &&
            remote.fontSize >= 12 &&
            remote.fontSize <= 32 &&
            remote.fontSize !== cur.fontSize
          ) {
            localStateChanged = true;
            setFontSize(remote.fontSize);
          }
          if (
            typeof remote.lineHeight === "number" &&
            remote.lineHeight >= 1.2 &&
            remote.lineHeight <= 3.0 &&
            remote.lineHeight !== cur.lineHeight
          ) {
            localStateChanged = true;
            setLineHeight(remote.lineHeight);
          }
          if (
            typeof remote.letterSpacing === "number" &&
            remote.letterSpacing >= -2 &&
            remote.letterSpacing <= 10 &&
            remote.letterSpacing !== cur.letterSpacing
          ) {
            localStateChanged = true;
            setLetterSpacing(remote.letterSpacing);
          }
          if (
            typeof remote.fontFamily === "string" &&
            remote.fontFamily &&
            remote.fontFamily !== cur.fontFamily
          ) {
            localStateChanged = true;
            setFontFamily(remote.fontFamily);
          }
          if (
            (remote.paddingLevel === "compact" ||
              remote.paddingLevel === "standard" ||
              remote.paddingLevel === "wide") &&
            remote.paddingLevel !== cur.paddingLevel
          ) {
            localStateChanged = true;
            setPaddingLevel(remote.paddingLevel);
          }
          // 仅同步 Web 端专属字段 webPageMode，避免把移动端 App 默认的 swipe 同步覆盖到 Web 端
          if (isPageMode(remote.webPageMode) && remote.webPageMode !== cur.pageMode) {
            localStateChanged = true;
            setPageMode(remote.webPageMode);
            try {
              localStorage.setItem("nowen-reader:web-novel-pagemode-v2", "1");
            } catch {
              // ignore storage errors
            }
          }
          if (
            typeof remote.theme === "string" &&
            remote.theme in themeColorMap &&
            remote.theme !== cur.theme &&
            onReaderThemeChange
          ) {
            localStateChanged = true;
            onReaderThemeChange(remote.theme as ReaderTheme);
          }
          if (localStateChanged) {
            suppressNextNovelPrefSaveRef.current = true;
          }
        } else if (!localStorage.getItem(migratedKey)) {
          const initialPayload: Record<string, unknown> = {
            fontSize: latestNovelPrefsRef.current.fontSize,
            lineHeight: latestNovelPrefsRef.current.lineHeight,
            letterSpacing: latestNovelPrefsRef.current.letterSpacing,
            fontFamily: latestNovelPrefsRef.current.fontFamily,
            paddingLevel: latestNovelPrefsRef.current.paddingLevel,
            webPageMode: latestNovelPrefsRef.current.pageMode,
            theme: latestNovelPrefsRef.current.theme,
          };
          remoteGlobalNovelRef.current = initialPayload;
          await saveReaderPreference("global_novel", initialPayload);
          try {
            localStorage.setItem(migratedKey, "1");
          } catch {
            // ignore storage errors
          }
        }
      } catch {
        // Offline / server error: keep local preferences
      } finally {
        if (!cancelled) {
          novelPrefsHydratedForRef.current = uid;
        }
      }
    };

    void syncNovelPrefs();
    return () => {
      cancelled = true;
    };
  }, [uid, user?.id]); // eslint-disable-line react-hooks/exhaustive-deps

  useEffect(() => {
    if (!user?.id || novelPrefsHydratedForRef.current !== uid) return;
    if (suppressNextNovelPrefSaveRef.current) {
      suppressNextNovelPrefSaveRef.current = false;
      return;
    }
    if (novelPrefSaveTimerRef.current !== null) {
      window.clearTimeout(novelPrefSaveTimerRef.current);
    }
    const payload: Record<string, unknown> = {
      ...remoteGlobalNovelRef.current,
      fontSize,
      lineHeight,
      letterSpacing,
      fontFamily,
      paddingLevel,
      webPageMode: pageMode,
      theme: readerTheme,
    };
    remoteGlobalNovelRef.current = payload;
    novelPrefSaveTimerRef.current = window.setTimeout(() => {
      novelPrefSaveTimerRef.current = null;
      void saveReaderPreference("global_novel", payload).catch(() => {});
    }, 500);
    return () => {
      if (novelPrefSaveTimerRef.current !== null) {
        window.clearTimeout(novelPrefSaveTimerRef.current);
        novelPrefSaveTimerRef.current = null;
      }
    };
  }, [fontSize, lineHeight, letterSpacing, fontFamily, paddingLevel, pageMode, readerTheme, uid, user?.id]);

  // 恢复上次云端记录的章内阅读位置（仅在首次加载该书时执行一次）
  useEffect(() => {
    if (
      !comicId ||
      loading ||
      !htmlReady ||
      !chapterLoadedRef.current ||
      typeof initialPositionRatio !== "number" ||
      initialPositionRatio <= 0 ||
      appliedInitialRatioForRef.current === comicId
    ) {
      return;
    }
    const isPaged = pageMode === "swipe" || pageMode === "realistic";
    const timer = window.setTimeout(() => {
      const ratio = Math.min(1, Math.max(0, initialPositionRatio));
      restoringPositionRef.current = true;
      if (isPaged) {
        setSwipePage(Math.round(ratio * Math.max(0, swipeTotalPages - 1)));
      } else if (contentRef.current) {
        const maxScroll = Math.max(
          0,
          contentRef.current.scrollHeight - contentRef.current.clientHeight
        );
        contentRef.current.scrollTop = maxScroll * ratio;
      }
      appliedInitialRatioForRef.current = comicId;
      lastEmittedRatioRef.current = ratio;
      window.setTimeout(() => {
        restoringPositionRef.current = false;
      }, 100);
    }, isPaged ? 180 : 60);
    return () => window.clearTimeout(timer);
  }, [comicId, initialPositionRatio, currentPage, loading, htmlReady, content, pageMode, swipeTotalPages]);

  // swipe / realistic 翻页时上报章内阅读比例
  useEffect(() => {
    if ((pageMode !== "swipe" && pageMode !== "realistic") || loading || swipeTotalPages <= 0) return;
    if (
      comicId &&
      typeof initialPositionRatio === "number" &&
      initialPositionRatio > 0 &&
      appliedInitialRatioForRef.current !== comicId
    ) {
      return;
    }
    const ratio = swipeTotalPages > 1 ? swipePage / (swipeTotalPages - 1) : 0;
    emitPositionRatio(ratio);
  }, [pageMode, swipePage, swipeTotalPages, loading, comicId, initialPositionRatio, emitPositionRatio]);

  // 保存书签（用户隔离缓存 localStorage + IndexedDB 双写）
  useEffect(() => {
    const scopeKey = `${uid}:${comicId}`;
    if (comicId && bookmarksHydratedFor === scopeKey) {
      const userKey = `novel-bookmarks-${uid}-${comicId}`;
      localStorage.setItem(userKey, JSON.stringify(bookmarks));
      idbSave(userKey, bookmarks);
    }
  }, [bookmarks, comicId, uid, bookmarksHydratedFor]);

  // 保存翻页模式
  useEffect(() => {
    localStorage.setItem("textReaderPageMode", pageMode);
  }, [pageMode]);

  // 保存划线标注（用户隔离缓存 localStorage + IndexedDB 双写）
  useEffect(() => {
    const scopeKey = `${uid}:${comicId}`;
    if (comicId && highlightsHydratedFor === scopeKey) {
      const userKey = `novel-highlights-${uid}-${comicId}`;
      localStorage.setItem(userKey, JSON.stringify(highlights));
      idbSave(userKey, highlights);
    }
  }, [highlights, comicId, uid, highlightsHydratedFor]);

  // 选词事件监听（使用 pointerup 兼容鼠标和触摸）
  useEffect(() => {
    const handlePointerUp = () => {
      // 延迟检测选区，等待触摸选词完成
      setTimeout(() => {
        const selection = window.getSelection();
        if (!selection || selection.isCollapsed || !selection.toString().trim()) {
          setTimeout(() => setSelectionMenu(null), 200);
          return;
        }
        const text = selection.toString().trim();
        if (text.length < 2) return;

        const range = selection.getRangeAt(0);
        const rect = range.getBoundingClientRect();
        setSelectionMenu({
          x: rect.left + rect.width / 2,
          y: rect.top - 10,
          text,
        });
      }, 10);
    };

    document.addEventListener('pointerup', handlePointerUp);
    return () => document.removeEventListener('pointerup', handlePointerUp);
  }, []);

  // 添加划线标注
  const addHighlight = useCallback((text: string, note?: string) => {
    const activeChapterTitle =
      chapterTitle ||
      chapters[currentPage]?.title ||
      chapters[currentPage]?.name ||
      "";
    const newHL: TextHighlight = {
      id: `hl-${Date.now()}-${Math.random().toString(36).slice(2, 6)}`,
      chapterIndex: currentPage,
      chapterTitle: activeChapterTitle,
      text,
      note,
      color: '#fbbf24', // amber-400
      timestamp: Date.now(),
    };
    setHighlights(prev => [...prev, newHL]);
    setSelectionMenu(null);
    setHighlightNote('');
    setShowNoteInput(false);
    window.getSelection()?.removeAllRanges();
    if (user?.id && comicId) {
      void upsertHighlight(comicId, {
        id: newHL.id,
        chapterIndex: newHL.chapterIndex,
        chapterTitle: activeChapterTitle,
        text: newHL.text,
        note: newHL.note,
        color: newHL.color,
        createdAt: newHL.timestamp,
      }).catch(() => {});
    }
  }, [currentPage, chapterTitle, chapters, comicId, user?.id]);

  // 删除划线标注
  const removeHighlight = useCallback((id: string) => {
    setHighlights(prev => prev.filter(h => h.id !== id));
    if (user?.id && comicId) {
      void deleteHighlight(comicId, id).catch(() => {});
    }
  }, [comicId, user?.id]);

  // 复制文本
  const copyText = useCallback((text: string) => {
    navigator.clipboard.writeText(text).catch(() => {});
    setSelectionMenu(null);
    window.getSelection()?.removeAllRanges();
  }, []);

  // 全书搜索（单次后端检索接口，支持取消与结果截断提示）
  const handleSearch = useCallback(async (query: string) => {
    const trimmed = query.trim();
    if (!trimmed || !comicId) return;

    if (searchAbortRef.current) {
      searchAbortRef.current.abort();
    }
    const abortController = new AbortController();
    searchAbortRef.current = abortController;

    setSearchLoading(true);
    setSearchResults([]);
    setSearchTruncated(false);

    try {
      const res = await fetch(
        apiPath(`/api/comics/${encodeURIComponent(comicId)}/search?q=${encodeURIComponent(trimmed)}&limit=100`),
        { signal: abortController.signal },
      );
      if (!res.ok) {
        throw new Error(`Search failed: ${res.status}`);
      }
      const data = await res.json();
      if (abortController.signal.aborted) return;

      const list = Array.isArray(data.results) ? (data.results as SearchResult[]) : [];
      setSearchResults(list);
      setSearchTruncated(Boolean(data.truncated));
    } catch (err) {
      if (err instanceof DOMException && err.name === 'AbortError') {
        return;
      }
      setSearchResults([]);
      setSearchTruncated(false);
    } finally {
      if (!abortController.signal.aborted) {
        setSearchLoading(false);
      }
    }
  }, [comicId]);

  // 更新时间
  useEffect(() => {
    const updateTime = () => {
      const now = new Date();
      setCurrentTime(now.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' }));
    };
    updateTime();
    const timer = setInterval(updateTime, 30000);
    return () => clearInterval(timer);
  }, []);

  const getCurrentBookmarkPosition = useCallback(() => {
    if (pageMode === "swipe" || pageMode === "realistic") {
      return swipeTotalPages > 1 ? swipePage / (swipeTotalPages - 1) : 0;
    }
    const container = contentRef.current;
    if (!container) return 0;
    const maxScroll = container.scrollHeight - container.clientHeight;
    return maxScroll > 0 ? container.scrollTop / maxScroll : 0;
  }, [pageMode, swipePage, swipeTotalPages]);

  // 同一章节可以保存多个书签；相同位置再次添加时直接打开已有书签。
  const addBookmark = useCallback(() => {
    const positionRatio = getCurrentBookmarkPosition();
    const existing = bookmarks.find((bookmark) =>
      bookmark.chapterIndex === currentPage &&
      Math.abs(bookmark.positionRatio - positionRatio) <= 0.001,
    );
    if (existing) {
      setBookmarkEditor({ bookmark: existing, isNew: false });
      return;
    }
    setBookmarkEditor({
      bookmark: createNovelBookmark(
        currentPage,
        chapterTitle || t.reader.chapterN.replace("{n}", String(currentPage + 1)),
        positionRatio,
      ),
      isNew: true,
    });
  }, [bookmarks, currentPage, chapterTitle, getCurrentBookmarkPosition, t.reader.chapterN]);

  const saveBookmark = useCallback((name: string, note: string) => {
    if (!bookmarkEditor) return;
    const isNew = bookmarkEditor.isNew;
    const updated = {
      ...bookmarkEditor.bookmark,
      name,
      note,
      updatedAt: Date.now(),
    };
    setBookmarks((previous) => isNew
      ? [...previous, updated]
      : previous.map((bookmark) => bookmark.id === updated.id ? updated : bookmark));
    setBookmarkEditor(null);

    if (user?.id && comicId) {
      if (isNew) {
        void upsertBookmark(comicId, {
          id: updated.id,
          pageIndex: updated.chapterIndex,
          positionRatio: updated.positionRatio,
          chapterTitle: updated.chapterTitle,
          name: updated.name,
          note: updated.note,
          createdAt: updated.timestamp,
          updatedAt: updated.updatedAt,
        }).catch(() => {});
      } else {
        void updateBookmark(comicId, updated.id, {
          name: updated.name,
          note: updated.note,
        }).catch(() => {
          void upsertBookmark(comicId, {
            id: updated.id,
            pageIndex: updated.chapterIndex,
            positionRatio: updated.positionRatio,
            chapterTitle: updated.chapterTitle,
            name: updated.name,
            note: updated.note,
            createdAt: updated.timestamp,
            updatedAt: updated.updatedAt,
          }).catch(() => {});
        });
      }
    }
  }, [bookmarkEditor, comicId, user?.id]);

  // 删除书签
  const removeBookmark = useCallback((bookmarkID: string) => {
    setBookmarks(prev => prev.filter(b => b.id !== bookmarkID));
    setBookmarkEditor((current) => current?.bookmark.id === bookmarkID ? null : current);
    if (user?.id && comicId) {
      void deleteBookmark(comicId, bookmarkID).catch(() => {});
    }
  }, [comicId, user?.id]);

  const goToBookmark = useCallback((bookmark: NovelBookmark) => {
    setPendingBookmark(bookmark);
    setShowTOC(false);
    if (bookmark.chapterIndex !== currentPage) {
      onPageChange(bookmark.chapterIndex);
    }
  }, [currentPage, onPageChange]);

  const hasCurrentChapterBookmarks = bookmarks.some(b => b.chapterIndex === currentPage);

  // 监听来自父组件的书签显示事件
  useEffect(() => {
    const handleShowBookmarks = () => {
      setTocTab('bookmark');
    };
    window.addEventListener('novel-show-bookmarks', handleShowBookmarks);
    return () => window.removeEventListener('novel-show-bookmarks', handleShowBookmarks);
  }, []);

  // 监听来自父组件的搜索显示事件
  useEffect(() => {
    const handleShowSearch = () => {
      setShowSearch(true);
      setTimeout(() => searchInputRef.current?.focus(), 100);
    };
    window.addEventListener('novel-show-search', handleShowSearch);
    return () => window.removeEventListener('novel-show-search', handleShowSearch);
  }, []);

  // ========== TTS 听书 ==========
  // 检测 TTS 是否可用
  useEffect(() => {
    setTtsSupported(typeof window !== 'undefined' && 'speechSynthesis' in window);
  }, []);

  // 服务器神经语音状态与本地偏好（设置页修改后实时生效）
  useEffect(() => {
    let cancelled = false;
    fetchTtsStatus().then((status) => {
      if (!cancelled) setTtsServerStatus(status);
    });
    const onPreferences = () => setTtsPrefs(loadWebTtsPreferences());
    window.addEventListener(TTS_PREFERENCES_EVENT, onPreferences);
    window.addEventListener("storage", onPreferences);
    return () => {
      cancelled = true;
      window.removeEventListener(TTS_PREFERENCES_EVENT, onPreferences);
      window.removeEventListener("storage", onPreferences);
    };
  }, []);

  // 保存 TTS 语速设置
  useEffect(() => {
    localStorage.setItem("textReaderTtsRate", String(ttsRate));
  }, [ttsRate]);

  // TTS 状态变化时通知父组件
  useEffect(() => {
    window.dispatchEvent(new CustomEvent('novel-tts-state-change', { detail: ttsPlaying }));
  }, [ttsPlaying]);

  // 自动翻页状态变化时通知父组件
  useEffect(() => {
    window.dispatchEvent(new CustomEvent('novel-auto-scroll-state-change', { detail: autoScrollActive }));
  }, [autoScrollActive]);

  // 章节切换时停止 TTS
  useEffect(() => {
    if (ttsPlaying) {
      window.speechSynthesis?.cancel();
      neuralStop();
      setTtsPlaying(false);
      setTtsPaused(false);
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [currentPage]);

  // 组件卸载时停止 TTS
  useEffect(() => {
    return () => {
      window.speechSynthesis?.cancel();
    };
  }, []);

  // 获取当前章节的纯文本（用于TTS）
  const getChapterText = useCallback(() => {
    if (isHTML) {
      // 使用安全惰性解析提取纯文本，避免 div.innerHTML 触发解析/外链请求
      return extractPlainTextFromHTML(content);
    }
    return content;
  }, [content, isHTML]);

  // 准备 AI 朗读文本
  const prepareAiTts = useCallback(async (forceRefresh = false) => {
    if (!comicId || !chapters[currentPage]) return null;

    setAiTtsPreparing(true);
    setAiTtsError(null);

    try {
      const res = await fetch(apiPath(`/api/comics/${comicId}/chapter/${currentPage}/audiobook/prepare`), {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          includeRecap: aiTtsRecap,
          forceRefresh,
        }),
      });

      if (!res.ok) {
        throw new Error('AI 准备失败');
      }

      const data = await res.json();

      if (data.error && data.source === 'fallback') {
        setAiTtsError(data.error);
        setAiTtsCached(false);
        return null;
      }

      setAiTtsSegments(data.segments || []);
      setAiTtsCurrentIndex(0);
      setAiTtsCached(data.cached || false);
      return data;
    } catch (err) {
      setAiTtsError(err instanceof Error ? err.message : 'AI 准备失败');
      return null;
    } finally {
      setAiTtsPreparing(false);
    }
  }, [comicId, currentPage, aiTtsRecap]);

  // 播放单个 segment（带会话检查）
  const speakSegment = useCallback((text: string, session: number, onEnd: () => void) => {
    if (!ttsSupported) return;
    // 检查会话是否仍然有效
    if (session !== ttsSessionRef.current) return;

    const utterance = new SpeechSynthesisUtterance(text);
    utterance.lang = 'zh-CN';
    utterance.rate = ttsRate;
    utterance.pitch = 1.0;

    // 尝试选择中文语音
    const voices = window.speechSynthesis.getVoices();
    const zhVoice = voices.find(v => v.lang.startsWith('zh')) || voices.find(v => v.lang.includes('CN'));
    if (zhVoice) utterance.voice = zhVoice;

    utterance.onend = () => {
      // 检查会话是否仍然有效
      if (session === ttsSessionRef.current) {
        onEnd();
      }
    };
    utterance.onerror = () => {
      if (session === ttsSessionRef.current) {
        setTtsPlaying(false);
        setTtsPaused(false);
      }
    };

    ttsUtteranceRef.current = utterance;
    window.speechSynthesis.speak(utterance);
  }, [ttsSupported, ttsRate]);

  // 一章播完：「本章结束停止」时停下（断点移到下一章开头），否则翻到下一章，加载完成后继续
  const finishChapterAndAdvance = useCallback((session: number) => {
    if (session !== ttsSessionRef.current) return;
    setTtsPlaying(false);
    setTtsPaused(false);
    const hasNext = currentPage < chapters.length - 1;
    if (sleepTimerValueRef.current === -1) {
      setSleepTimer(null);
      if (comicId && hasNext) {
        localStorage.setItem(`novel-tts-resume-${comicId}`, JSON.stringify({
          chapterIndex: currentPage + 1,
          segmentIndex: 0,
          mode: ttsModeRef.current,
          timestamp: Date.now(),
        }));
      }
      return;
    }
    if (hasNext) {
      pendingAutoStartRef.current = { chapter: currentPage + 1, from: currentPage, session };
      onPageChange(currentPage + 1);
    }
  }, [comicId, currentPage, chapters.length, onPageChange]);
  neuralChapterEndRef.current = () => finishChapterAndAdvance(ttsSessionRef.current);

  // 播放 AI segments 队列（带会话检查）
  const playSegmentsQueue = useCallback((startIndex: number, session: number) => {
    // 检查会话是否仍然有效
    if (session !== ttsSessionRef.current) return;

    if (startIndex >= aiTtsSegments.length) {
      // 当前章节播放完毕，自动下一章
      finishChapterAndAdvance(session);
      return;
    }

    const segment = aiTtsSegments[startIndex];
    setAiTtsCurrentIndex(startIndex);

    speakSegment(segment.text, session, () => {
      // 暂停后继续播放下一个 segment
      const timer = setTimeout(() => {
        playSegmentsQueue(startIndex + 1, session);
      }, segment.pauseAfterMs || 500);
    });
  }, [aiTtsSegments, finishChapterAndAdvance, speakSegment]);

  // 开始 TTS 朗读：优先服务器神经语音，不可用时回退浏览器朗读（AI 优化 / 原始）
  const startTTS = useCallback(async (
    resume?: { segmentIndex: number; contentHash?: string },
    overrides?: { aiScript?: boolean; multiVoice?: boolean },
  ) => {
    const effectiveAiScript = overrides?.aiScript ?? ttsPrefs.aiScript;
    const effectiveMultiVoice = overrides?.multiVoice ?? ttsPrefs.multiVoice;
    const wantNeural = !!comicId && ttsPrefs.engine !== "browser";
    if (!ttsSupported && !wantNeural) return;

    // 结束上一段神经语音；随后在用户手势内同步解锁 <audio>，之后自动翻章也能出声
    if (neuralActive) neuralStop();
    if (wantNeural) neuralPrime();

    // 增加会话 ID，取消之前的播放
    const session = ++ttsSessionRef.current;
    window.speechSynthesis?.cancel();
    // 清除之前的 auto-next 定时器
    if (autoNextTimerRef.current) {
      clearTimeout(autoNextTimerRef.current);
      autoNextTimerRef.current = null;
    }
    pendingAutoStartRef.current = null;

    // 服务器神经语音
    if (wantNeural) {
      setTtsPlaying(true);
      setTtsPaused(false);
      setShowTtsPanel(true);
      const status = await fetchTtsStatus(!ttsServerStatus?.canUse);
      if (session !== ttsSessionRef.current) return;
      setTtsServerStatus(status);
      if (status?.canUse && comicId) {
        const useAi = effectiveAiScript && aiConfigured;
        ttsModeRef.current = "neural";
        const result = await neuralStart({
          comicId,
          chapterIndex: currentPage,
          startIndex: resume?.segmentIndex,
          expectedContentHash: resume?.contentHash,
          source: useAi ? "ai" : "auto",
          multiVoice: effectiveMultiVoice,
          voice: ttsPrefs.voice || undefined,
          includeRecap: useAi && aiTtsRecap,
          title: chapterTitle || chapters[currentPage]?.title,
        });
        if (session !== ttsSessionRef.current || result !== "unavailable") return;
      }
      // 服务器语音不可用（离线、未开启、无权限）：回退浏览器朗读
      if (!ttsSupported) {
        setTtsPlaying(false);
        setTtsPaused(false);
        return;
      }
    }

    // AI 优化朗读模式
    if (effectiveAiScript && aiConfigured) {
      ttsModeRef.current = "ai";
      setTtsPlaying(true);
      setTtsPaused(false);
      setShowTtsPanel(true);

      const result = await prepareAiTts();
      // 检查会话是否仍然有效
      if (session !== ttsSessionRef.current) return;

      if (result && result.segments.length > 0) {
        // 先播放前情提要
        if (result.recap && aiTtsRecap) {
          speakSegment(result.recap, session, () => {
            setTimeout(() => {
              playSegmentsQueue(0, session);
            }, 800);
          });
        } else {
          playSegmentsQueue(0, session);
        }
      } else {
        // AI 失败，回退到原始朗读
        const text = getChapterText();
        if (!text.trim()) {
          setTtsPlaying(false);
          return;
        }
        speakSegment(text, session, () => finishChapterAndAdvance(session));
      }
      return;
    }

    // 原始朗读模式
    const text = getChapterText();
    if (!text.trim()) {
      setTtsPlaying(false);
      setTtsPaused(false);
      return;
    }
    ttsModeRef.current = "original";

    speakSegment(text, session, () => finishChapterAndAdvance(session));
    setTtsPlaying(true);
    setTtsPaused(false);
  }, [comicId, ttsPrefs, ttsServerStatus?.canUse, ttsSupported, neuralActive, neuralStop, neuralPrime, neuralStart, aiConfigured, aiTtsRecap, chapterTitle, chapters, currentPage, getChapterText, speakSegment, prepareAiTts, playSegmentsQueue, finishChapterAndAdvance]);

  // 暂停/继续 TTS
  const toggleTTSPause = useCallback(() => {
    if (!ttsPlaying) return;
    if (neuralActive) {
      // 暂停状态由播放器回调同步到 ttsPaused
      if (ttsPaused) neuralResume();
      else neuralPause();
      return;
    }
    if (ttsPaused) {
      window.speechSynthesis?.resume();
      setTtsPaused(false);
    } else {
      window.speechSynthesis?.pause();
      setTtsPaused(true);
    }
  }, [ttsPlaying, ttsPaused, neuralActive, neuralPause, neuralResume]);

  // 停止 TTS
  const stopTTS = useCallback(() => {
    // 增加会话 ID，使所有旧的回调失效
    ttsSessionRef.current++;
    window.speechSynthesis?.cancel();
    neuralStop();
    pendingAutoStartRef.current = null;
    // 清除 auto-next 定时器
    if (autoNextTimerRef.current) {
      clearTimeout(autoNextTimerRef.current);
      autoNextTimerRef.current = null;
    }
    // 清除睡眠定时器
    if (sleepTimerRef.current) {
      clearTimeout(sleepTimerRef.current);
      sleepTimerRef.current = null;
    }
    setSleepTimer(null);
    setSleepTimerRemaining(0);
    setTtsPlaying(false);
    setTtsPaused(false);
    setAiTtsCurrentIndex(0);
    // 清除断点续听记录
    if (comicId) {
      localStorage.removeItem(`novel-tts-resume-${comicId}`);
    }
  }, [comicId, neuralStop]);
  stopTTSRef.current = stopTTS;

  // 睡眠定时器
  const startSleepTimer = useCallback((minutes: number | 'chapter-end') => {
    // 清除之前的定时器
    if (sleepTimerRef.current) {
      clearTimeout(sleepTimerRef.current);
      sleepTimerRef.current = null;
    }

    if (minutes === 'chapter-end') {
      setSleepTimer(-1); // -1 表示本章结束停止
      setShowSleepMenu(false);
      return;
    }

    setSleepTimer(minutes);
    setSleepTimerRemaining(minutes * 60);
    sleepTimerStartRef.current = Date.now();
    setShowSleepMenu(false);

    // 启动倒计时
    const tick = () => {
      const elapsed = Math.floor((Date.now() - sleepTimerStartRef.current) / 1000);
      const remaining = (minutes * 60) - elapsed;
      if (remaining <= 0) {
        setSleepTimer(null);
        setSleepTimerRemaining(0);
        stopTTS();
        return;
      }
      setSleepTimerRemaining(remaining);
      sleepTimerRef.current = setTimeout(tick, 1000);
    };
    sleepTimerRef.current = setTimeout(tick, 1000);
  }, [stopTTS]);

  const cancelSleepTimer = useCallback(() => {
    if (sleepTimerRef.current) {
      clearTimeout(sleepTimerRef.current);
      sleepTimerRef.current = null;
    }
    setSleepTimer(null);
    setSleepTimerRemaining(0);
  }, []);

  // 格式化剩余时间
  const formatSleepTime = useCallback((seconds: number) => {
    const mins = Math.floor(seconds / 60);
    const secs = seconds % 60;
    return `${mins}:${secs.toString().padStart(2, '0')}`;
  }, []);

  // 保存断点续听状态
  const saveTtsResumePoint = useCallback(() => {
    if (!comicId || !ttsPlaying) return;
    const resumeData = neuralActive && neuralManifest
      ? {
          chapterIndex: currentPage,
          segmentIndex: neuralIndex,
          mode: 'neural',
          contentHash: neuralManifest.contentHash,
          timestamp: Date.now(),
        }
      : {
          chapterIndex: currentPage,
          segmentIndex: aiTtsCurrentIndex,
          mode: aiTtsEnabled ? 'ai' : 'original',
          timestamp: Date.now(),
        };
    localStorage.setItem(`novel-tts-resume-${comicId}`, JSON.stringify(resumeData));
  }, [comicId, ttsPlaying, currentPage, aiTtsCurrentIndex, aiTtsEnabled, neuralActive, neuralManifest, neuralIndex]);

  // 检查断点续听
  useEffect(() => {
    if (!comicId) return;
    const saved = localStorage.getItem(`novel-tts-resume-${comicId}`);
    if (saved) {
      try {
        const data = JSON.parse(saved);
        // 只提示 24 小时内的记录
        if (Date.now() - data.timestamp < 24 * 60 * 60 * 1000) {
          setResumePrompt(data);
        } else {
          localStorage.removeItem(`novel-tts-resume-${comicId}`);
        }
      } catch {
        localStorage.removeItem(`novel-tts-resume-${comicId}`);
      }
    }
  }, [comicId]);

  // 继续听
  const handleResumeTts = useCallback(() => {
    if (!resumePrompt) return;
    const { chapterIndex, segmentIndex, mode, contentHash } = resumePrompt;
    setResumePrompt(null);

    // 设置 AI 模式
    if (mode === 'ai') {
      updateWebTtsPrefs({ aiScript: true });
    }
    // 在点击中解锁 <audio>：章节加载完成后才真正开播
    if (comicId && ttsPrefs.engine !== "browser") neuralPrime();

    // 跳到断点所在章节，等内容加载完成（且上面的设置生效）后再开始播放
    pendingAutoStartRef.current = {
      chapter: chapterIndex,
      from: currentPage,
      session: ttsSessionRef.current,
      resume: mode === 'neural' ? { segmentIndex, contentHash } : undefined,
    };
    if (chapterIndex !== currentPage) {
      onPageChange(chapterIndex);
    } else {
      setAutoStartTick((tick) => tick + 1);
    }
  }, [resumePrompt, currentPage, onPageChange, comicId, ttsPrefs.engine, neuralPrime, updateWebTtsPrefs]);

  // 自动下一章 / 断点续听：目标章节加载完成后开始播放
  const startTTSRef = useRef(startTTS);
  startTTSRef.current = startTTS;
  useEffect(() => {
    const pending = pendingAutoStartRef.current;
    if (!pending) return;
    if (pending.session !== ttsSessionRef.current) {
      pendingAutoStartRef.current = null;
      return;
    }
    if (currentPage !== pending.chapter) {
      // 用户跳到了别的章节：放弃自动开始
      if (currentPage !== pending.from) pendingAutoStartRef.current = null;
      return;
    }
    if (loading || !chapterLoadedRef.current) return;
    pendingAutoStartRef.current = null;
    const { session, resume } = pending;
    autoNextTimerRef.current = setTimeout(() => {
      autoNextTimerRef.current = null;
      if (session === ttsSessionRef.current) void startTTSRef.current(resume);
    }, 300);
  }, [currentPage, loading, autoStartTick]);

  // 定期保存听书进度
  useEffect(() => {
    if (!ttsPlaying) return;
    const interval = setInterval(saveTtsResumePoint, 5000);
    return () => clearInterval(interval);
  }, [ttsPlaying, saveTtsResumePoint]);

  // 本章结束时检查睡眠定时
  useEffect(() => {
    if (sleepTimer === -1 && !ttsPlaying && ttsSessionRef.current > 0) {
      // 本章播放结束，停止播放
      setSleepTimer(null);
    }
  }, [sleepTimer, ttsPlaying]);

  // 上一句（AI 模式）
  const ttsPrevSegment = useCallback(() => {
    if (neuralActive) {
      neuralSeek(neuralIndex - 1);
      return;
    }
    if (!aiTtsEnabled || aiTtsSegments.length === 0) return;
    // 增加会话 ID，取消之前的播放
    const session = ++ttsSessionRef.current;
    window.speechSynthesis.cancel();
    const prevIndex = Math.max(0, aiTtsCurrentIndex - 1);
    setAiTtsCurrentIndex(prevIndex);
    speakSegment(aiTtsSegments[prevIndex].text, session, () => {
      setTimeout(() => {
        playSegmentsQueue(prevIndex + 1, session);
      }, aiTtsSegments[prevIndex].pauseAfterMs || 500);
    });
  }, [aiTtsEnabled, aiTtsSegments, aiTtsCurrentIndex, speakSegment, playSegmentsQueue, neuralActive, neuralSeek, neuralIndex]);

  // 下一句（AI 模式）
  const ttsNextSegment = useCallback(() => {
    if (neuralActive) {
      neuralSeek(neuralIndex + 1);
      return;
    }
    if (!aiTtsEnabled || aiTtsSegments.length === 0) return;
    // 增加会话 ID，取消之前的播放
    const session = ++ttsSessionRef.current;
    window.speechSynthesis.cancel();
    const nextIndex = Math.min(aiTtsSegments.length - 1, aiTtsCurrentIndex + 1);
    setAiTtsCurrentIndex(nextIndex);
    speakSegment(aiTtsSegments[nextIndex].text, session, () => {
      setTimeout(() => {
        playSegmentsQueue(nextIndex + 1, session);
      }, aiTtsSegments[nextIndex].pauseAfterMs || 500);
    });
  }, [aiTtsEnabled, aiTtsSegments, aiTtsCurrentIndex, speakSegment, playSegmentsQueue, neuralActive, neuralSeek, neuralIndex]);

  // ========== 自动翻页 ==========
  // 保存自动翻页速度
  useEffect(() => {
    localStorage.setItem("textReaderAutoScrollSpeed", String(autoScrollSpeed));
  }, [autoScrollSpeed]);

  // 自动翻页逻辑
  useEffect(() => {
    if (!autoScrollActive || !contentRef.current) {
      if (autoScrollTimerRef.current) {
        clearInterval(autoScrollTimerRef.current);
        autoScrollTimerRef.current = null;
      }
      return;
    }

    // 速度映射：1=慢(1px/50ms), 2=中(2px/50ms), 3=快(4px/50ms)
    const speedPx = autoScrollSpeed === 1 ? 1 : autoScrollSpeed === 2 ? 2 : 4;

    autoScrollTimerRef.current = setInterval(() => {
      const el = contentRef.current;
      if (!el) return;

      const maxScroll = el.scrollHeight - el.clientHeight;
      if (el.scrollTop >= maxScroll - 2) {
        // 到底了，自动翻到下一章
        if (currentPage < chapters.length - 1) {
          onPageChange(currentPage + 1);
        } else {
          // 最后一章，停止自动翻页
          setAutoScrollActive(false);
        }
      } else {
        el.scrollTop += speedPx;
      }
    }, 50);

    return () => {
      if (autoScrollTimerRef.current) {
        clearInterval(autoScrollTimerRef.current);
        autoScrollTimerRef.current = null;
      }
    };
  }, [autoScrollActive, autoScrollSpeed, currentPage, chapters.length, onPageChange]);

  // 章节切换时如果自动翻页开启，需要滚动到顶部（已在 Scroll to top effect 中处理）

  // 切换自动翻页
  const toggleAutoScroll = useCallback(() => {
    setAutoScrollActive(prev => !prev);
  }, []);

  // 监听来自父组件的TTS播放事件
  useEffect(() => {
    const handleTtsToggle = () => {
      if (ttsPlaying) {
        stopTTS();
      } else {
        startTTS();
        setShowTtsPanel(true);
      }
    };
    window.addEventListener('novel-tts-toggle', handleTtsToggle);
    return () => window.removeEventListener('novel-tts-toggle', handleTtsToggle);
  }, [ttsPlaying, stopTTS, startTTS]);

  // 监听来自父组件的自动翻页事件
  useEffect(() => {
    const handleAutoScrollToggle = () => {
      toggleAutoScroll();
    };
    window.addEventListener('novel-auto-scroll-toggle', handleAutoScrollToggle);
    return () => window.removeEventListener('novel-auto-scroll-toggle', handleAutoScrollToggle);
  }, [toggleAutoScroll]);

  // 字体族映射
  const fontFamilyMap: Record<string, string> = {
    system: "system-ui, -apple-system, sans-serif",
    serif: "'Noto Serif SC', 'Source Han Serif SC', 'Songti SC', Georgia, serif",
    sans: "'Noto Sans SC', 'Source Han Sans SC', 'PingFang SC', 'Microsoft YaHei', sans-serif",
    kai: "'KaiTi', 'STKaiti', 'AR PL KaitiM GB', serif",
    mono: "'JetBrains Mono', 'Fira Code', 'Consolas', monospace",
  };

  const fontFamilyLabels: Record<string, string> = {
    system: t.reader.fontSystem,
    serif: t.reader.fontSerif,
    sans: t.reader.fontSans,
    kai: t.reader.fontKai,
    mono: t.reader.fontMono,
  };

  // Keyboard shortcuts for chapter navigation
  const handleKeyDown = useCallback(
    (e: KeyboardEvent) => {
      if (showTOC || showSettings || showSearch || bookmarkEditor) return;

      if (e.key === "ArrowLeft" || e.key === "a") {
        if (pageMode === "realistic" && e.key === "ArrowLeft") return;
        e.preventDefault();
        if (pageMode === 'swipe' || pageMode === 'realistic') {
          if (swipePage > 0) {
            setSwipePage(p => p - 1);
          } else if (currentPage > 0) {
            onPageChange(currentPage - 1);
            setTimeout(() => setSwipePage(Infinity), 200);
          }
        } else {
          if (currentPage > 0) onPageChange(currentPage - 1);
        }
      } else if (e.key === "ArrowRight" || e.key === "d") {
        if (pageMode === "realistic" && e.key === "ArrowRight") return;
        e.preventDefault();
        if (pageMode === 'swipe' || pageMode === 'realistic') {
          if (swipePage < swipeTotalPages - 1) {
            setSwipePage(p => p + 1);
          } else if (currentPage < chapters.length - 1) {
            onPageChange(currentPage + 1);
          }
        } else {
          if (currentPage < chapters.length - 1) onPageChange(currentPage + 1);
        }
      } else if (e.key === "s" && !e.ctrlKey && !e.metaKey) {
        e.preventDefault();
        setShowSearch(true);
      } else if (e.key === "b" && !e.ctrlKey && !e.metaKey) {
        e.preventDefault();
        addBookmark();
      } else if (e.key === "t" && !e.ctrlKey && !e.metaKey) {
        e.preventDefault();
        if (ttsPlaying) {
          stopTTS();
        } else {
          startTTS();
          setShowTtsPanel(true);
        }
      } else if (e.key === "g" && !e.ctrlKey && !e.metaKey) {
        e.preventDefault();
        toggleAutoScroll();
      }
    },
    [currentPage, chapters.length, onPageChange, showTOC, showSettings, showSearch, bookmarkEditor, addBookmark, ttsPlaying, stopTTS, startTTS, toggleAutoScroll, pageMode, swipePage, swipeTotalPages]
  );

  useEffect(() => {
    window.addEventListener("keydown", handleKeyDown);
    return () => window.removeEventListener("keydown", handleKeyDown);
  }, [handleKeyDown]);

  const theme = themeColorMap[readerTheme] || themeColorMap.night;
  const isDark = theme.isDark;
  const currentPadding = paddingOptions.find(p => p.value === paddingLevel) || paddingOptions[1];

  // Format text content: convert newlines to paragraphs (for plain text only)
  const formattedContent = !isHTML
    ? content
        .split("\n")
        .filter((line) => line.trim().length > 0)
        .map((line, i) => (
          <p key={i} className="mb-4" style={{ textIndent: "2em" }}>
            {line.trim()}
          </p>
        ))
    : null;

  // EPUB HTML styles injected for rich rendering
  const epubStyles = `
    .epub-content, .epub-content p, .epub-content li, .epub-content blockquote {
      line-height: inherit;
      letter-spacing: inherit;
    }
    .epub-content p { margin-bottom: 1em; text-indent: 2em; }
    .epub-content h1, .epub-content h2, .epub-content h3,
    .epub-content h4, .epub-content h5, .epub-content h6 {
      font-weight: bold; margin: 1.5em 0 0.5em; text-indent: 0;
    }
    .epub-content h1 { font-size: 1.5em; }
    .epub-content h2 { font-size: 1.3em; }
    .epub-content h3 { font-size: 1.15em; }
    .epub-content em, .epub-content i { font-style: italic; }
    .epub-content strong, .epub-content b { font-weight: bold; }
    .epub-content u { text-decoration: underline; }
    .epub-content blockquote {
      border-left: 3px solid currentColor;
      opacity: 0.7;
      padding-left: 1em;
      margin: 1em 0;
      text-indent: 0;
    }
    .epub-content ul, .epub-content ol {
      padding-left: 2em; margin: 0.5em 0; text-indent: 0;
    }
    .epub-content li { margin-bottom: 0.3em; }
    .epub-content img {
      max-width: 100%; height: auto; display: block;
      margin: 1em auto; border-radius: 4px;
    }
    .epub-content svg {
      width: 100%; max-width: 100%; height: auto; display: block;
      margin: 1em auto;
    }
    .epub-content a { color: inherit; text-decoration: underline; opacity: 0.8; }
    .epub-content hr {
      border: none; border-top: 1px solid currentColor;
      opacity: 0.2; margin: 2em 0;
    }
    .epub-content pre, .epub-content code {
      font-family: monospace; font-size: 0.9em;
    }
    .epub-content pre {
      padding: 1em; border-radius: 6px; overflow-x: auto;
      background: ${theme.epubCodeBg};
      text-indent: 0;
    }
    .epub-content table {
      border-collapse: collapse; width: 100%; margin: 1em 0;
    }
    .epub-content td, .epub-content th {
      border: 1px solid ${theme.epubBorderColor};
      padding: 0.5em;
    }
    .epub-content sup { font-size: 0.75em; vertical-align: super; }
    .epub-content sub { font-size: 0.75em; vertical-align: sub; }
    .epub-content figure { margin: 1em 0; text-align: center; }
    .epub-content figcaption { font-size: 0.85em; opacity: 0.7; margin-top: 0.5em; }
  `;

  return (
    <div
      className={`relative flex h-dvh w-full flex-col transition-colors duration-300 ${theme.bg} ${theme.text}`}
    >
      {/* Chapter title bar */}
      <div
        className={`flex shrink-0 items-center justify-between px-4 py-2 ${theme.headerBg} backdrop-blur-sm`}
      >
        <button
          onClick={() => setShowTOC(true)}
          className={`flex items-center gap-1.5 rounded-lg px-2 py-1 text-xs transition-colors ${theme.headerText} ${theme.hoverBg}`}
        >
          <List className="h-3.5 w-3.5" />
          <span className="hidden sm:inline">{t.reader.tocLabel}</span>
        </button>

        <span
          className={`mx-4 truncate text-xs font-medium ${theme.headerText}`}
        >
          {chapterTitle || t.reader.chapterN.replace('{n}', String(currentPage + 1))}
        </span>

        {/* 移动端仅显示核心按钮，避免小屏溢出 */}
        <div className="flex items-center gap-0.5 sm:gap-1">
          {/* 搜索按钮 */}
          <button
            onClick={() => {
              setShowSearch(true);
              setTimeout(() => searchInputRef.current?.focus(), 100);
            }}
            className={`flex items-center rounded-lg p-1.5 sm:px-2 sm:py-1 text-xs transition-colors ${theme.headerText} ${theme.hoverBg}`}
            title={t.reader.search + " (S)"}
          >
            <Search className="h-3.5 w-3.5" />
          </button>
          {/* 书签按钮 */}
          <button
            onClick={addBookmark}
            className={`flex items-center rounded-lg p-1.5 sm:px-2 sm:py-1 text-xs transition-colors ${
              hasCurrentChapterBookmarks
                ? "text-amber-500"
                : `${theme.headerText} ${theme.hoverBg}`
            }`}
            title={t.reader.addBookmark}
          >
            <BookmarkPlus className="h-3.5 w-3.5" />
          </button>
          {/* 排版设置按钮 */}
          <button
            onClick={() => setShowSettings((v) => !v)}
            className={`flex items-center rounded-lg p-1.5 sm:px-2 sm:py-1 text-xs transition-colors ${theme.headerText} ${theme.hoverBg}`}
            title={t.reader.settingsTitle}
          >
            <Type className="h-3.5 w-3.5" />
            <span className="hidden sm:inline ml-1">{t.reader.typesetting}</span>
          </button>
          {/* TTS 和自动翻页在桌面端显示 */}
          {(ttsSupported || neuralUsable) && (
            <button
              onClick={() => {
                if (ttsPlaying) {
                  setShowTtsPanel(v => !v);
                } else {
                  startTTS();
                  setShowTtsPanel(true);
                }
              }}
              className={`hidden sm:flex items-center rounded-lg p-1.5 sm:px-2 sm:py-1 text-xs transition-colors ${
                ttsPlaying
                  ? "text-accent bg-accent/10"
                  : `${theme.headerText} ${theme.hoverBg}`
              }`}
              title="听书 (T)"
            >
              <Volume2 className={`h-3.5 w-3.5 ${ttsPlaying ? "animate-pulse" : ""}`} />
            </button>
          )}
          <button
            onClick={toggleAutoScroll}
            className={`hidden sm:flex items-center rounded-lg p-1.5 sm:px-2 sm:py-1 text-xs transition-colors ${
              autoScrollActive
                ? "text-green-500 bg-green-500/10"
                : `${theme.headerText} ${theme.hoverBg}`
            }`}
            title="自动翻页 (G)"
          >
            <Timer className={`h-3.5 w-3.5 ${autoScrollActive ? "animate-spin" : ""}`} />
          </button>
        </div>
      </div>

      {/* Main content area */}
      {pageMode === "realistic" && !loading ? (
        <RealisticNovelView
          chapterTitle={chapterTitle || t.reader.chapterN.replace('{n}', String(currentPage + 1))}
          chapterIndex={currentPage}
          totalChapters={chapters.length}
          pageIndex={swipePage}
          onPageIndexChange={setSwipePage}
          onTotalPagesChange={setSwipeTotalPages}
          onNextChapter={() => {
            if (currentPage < chapters.length - 1) {
              onPageChange(currentPage + 1);
            }
          }}
          onPrevChapter={() => {
            if (currentPage > 0) {
              onPageChange(currentPage - 1);
              window.setTimeout(() => setSwipePage(Infinity), 220);
            }
          }}
          onTapCenter={onTapCenter}
          readerTheme={readerTheme}
          theme={theme}
          paddingLevel={paddingLevel}
          doublePageSpread={novelDoubleSpread}
          soundEnabled={novelFlipSound}
          typographyStyle={{
            fontSize: `${fontSize}px`,
            lineHeight: lineHeight,
            letterSpacing: `${letterSpacing}px`,
            fontFamily: fontFamilyMap[fontFamily] || fontFamilyMap.system,
          }}
          layoutKey={`${currentPage}:${content.length}:${fontSize}:${lineHeight}:${letterSpacing}:${fontFamily}:${paddingLevel}:${isHTML}`}
          renderChapterBody={() => (
            <>
              {chapterTitle && (
                <h2
                  className={`mb-6 text-center text-xl font-bold tracking-tight ${theme.titleText}`}
                  style={{ breakAfter: "avoid" }}
                >
                  {chapterTitle}
                </h2>
              )}
              <div className={theme.contentText}>
                {isHTML ? (
                  <>
                    <style>{epubStyles}</style>
                    <SanitizedHtmlContent
                      className="epub-content"
                      html={content}
                      onRendered={handleHtmlRendered}
                    />
                  </>
                ) : (
                  formattedContent
                )}
              </div>
            </>
          )}
        />
      ) : (
      <div
        ref={contentRef}
        className={`flex-1 pb-8 pt-6 ${currentPadding.class} ${
          pageMode === "swipe" ? "overflow-hidden" : "overflow-y-auto"
        }`}
        onScroll={(e) => {
          if (
            pageMode !== "scroll" ||
            loading ||
            restoringPositionRef.current ||
            (comicId &&
              typeof initialPositionRatio === "number" &&
              initialPositionRatio > 0 &&
              appliedInitialRatioForRef.current !== comicId)
          ) {
            return;
          }
          const el = e.currentTarget;
          const maxScroll = Math.max(0, el.scrollHeight - el.clientHeight);
          const ratio = maxScroll > 0 ? el.scrollTop / maxScroll : 0;
          emitPositionRatio(ratio);
        }}
        onClick={(e) => {
          // 如果有选中文本，不处理点击
          const selection = window.getSelection();
          if (selection && !selection.isCollapsed) return;

          // 检查是否是滑动后的抬起（防止滚动误触工具栏）
          if (scrollTouchStartRef.current) {
            // 已经在 onTouchEnd 中处理了，不再重复触发
            return;
          }

          const rect = e.currentTarget.getBoundingClientRect();
          const x = e.clientX - rect.left;
          const y = e.clientY - rect.top;
          const width = rect.width;
          const height = rect.height;

          if (pageMode === "swipe") {
            // 左右翻页模式：左1/3上一页，右1/3下一页，中间1/3呼出菜单
            if (x / width < 0.33) {
              // 上一页
              if (swipePage > 0) {
                setSwipePage(p => p - 1);
              } else if (currentPage > 0) {
                onPageChange(currentPage - 1);
                // 跳到上一章最后一页 — 在 useEffect 中通过 swipeTotalPages 处理
                setTimeout(() => setSwipePage(Infinity), 200);
              }
            } else if (x / width > 0.67) {
              // 下一页
              if (swipePage < swipeTotalPages - 1) {
                setSwipePage(p => p + 1);
              } else if (currentPage < chapters.length - 1) {
                onPageChange(currentPage + 1);
              }
            } else {
              onTapCenter();
            }
          } else {
            // 上下滚动模式：中间区域呼出菜单
            if (y / height > 0.3 && y / height < 0.7) {
              onTapCenter();
            }
          }
        }}
        onTouchStart={(e) => {
          // 始终记录触摸起点，用于区分点击和滑动
          scrollTouchStartRef.current = { x: e.touches[0].clientX, y: e.touches[0].clientY };
          if (pageMode === "swipe") {
            touchStartRef.current = { x: e.touches[0].clientX, y: e.touches[0].clientY };
          }
        }}
        onTouchEnd={(e) => {
          const start = scrollTouchStartRef.current;
          if (start) {
            const dx = e.changedTouches[0].clientX - start.x;
            const dy = e.changedTouches[0].clientY - start.y;
            const moved = Math.abs(dx) > 10 || Math.abs(dy) > 10;

            if (moved) {
              // 有明显滑动，阻止后续 onClick 触发
              // scrollTouchStartRef 保持非 null，onClick 会检查并 return
              // 延迟清除，确保 onClick 能读到
              setTimeout(() => { scrollTouchStartRef.current = null; }, 50);
            } else {
              // 纯点击，清空 ref，让 onClick 正常处理
              scrollTouchStartRef.current = null;
            }
          }

          // swipe 模式的滑动翻页（章内分页）
          if (pageMode === "swipe" && touchStartRef.current) {
            const dx = e.changedTouches[0].clientX - touchStartRef.current.x;
            const dy = e.changedTouches[0].clientY - touchStartRef.current.y;
            touchStartRef.current = null;
            if (Math.abs(dx) > 50 && Math.abs(dx) > Math.abs(dy)) {
              if (dx < 0) {
                // 左滑 — 下一页
                if (swipePage < swipeTotalPages - 1) {
                  setSwipePage(p => p + 1);
                } else if (currentPage < chapters.length - 1) {
                  onPageChange(currentPage + 1);
                }
              } else {
                // 右滑 — 上一页
                if (swipePage > 0) {
                  setSwipePage(p => p - 1);
                } else if (currentPage > 0) {
                  onPageChange(currentPage - 1);
                  setTimeout(() => setSwipePage(Infinity), 200);
                }
              }
            }
          }
        }}
      >
        <div
          ref={swipeInnerRef}
          className={`mx-auto ${currentPadding.maxWidthClass} px-4 sm:px-6`}
          style={{
            fontSize: `${fontSize}px`,
            lineHeight: lineHeight,
            letterSpacing: `${letterSpacing}px`,
            fontFamily: fontFamilyMap[fontFamily] || fontFamilyMap.system,
            ...(pageMode === 'swipe' ? {
              transform: `translateY(-${swipePage * (contentRef.current?.clientHeight || 0)}px)`,
              transition: 'transform 0.3s ease-out',
            } : {}),
          }}
        >
          {loading ? (
            <div className="flex items-center justify-center py-20">
              <div
                className={`h-8 w-8 animate-spin rounded-full border-2 border-t-accent ${
                  isDark ? "border-zinc-700" : "border-zinc-300"
                }`}
              />
            </div>
          ) : (
            <>
              {/* Chapter title */}
              {chapterTitle && (
                <h2
                  className={`mb-10 text-center text-2xl font-bold tracking-tight ${theme.titleText}`}
                >
                  {chapterTitle}
                </h2>
              )}

              {/* AI 前情提要 */}
              {comicId && aiConfigured && currentPage > 0 && (
                <div className="mb-6">
                  {!showRecap ? (
                    <button
                      onClick={handleLoadChapterRecap}
                      disabled={recapLoading}
                      className={`mx-auto flex items-center gap-2 rounded-xl px-4 py-2 text-xs transition-all ${
                        isDark
                          ? "bg-purple-500/10 text-purple-400 hover:bg-purple-500/20 border border-purple-500/20"
                          : "bg-purple-50 text-purple-600 hover:bg-purple-100 border border-purple-200"
                      }`}
                    >
                      <BookOpenCheck className="h-3.5 w-3.5" />
                      {novelUi.viewRecap}
                    </button>
                  ) : (
                    <div className={`rounded-xl p-4 transition-all ${
                      isDark
                        ? "bg-purple-500/5 border border-purple-500/20"
                        : "bg-purple-50/80 border border-purple-200/60"
                    }`}>
                      <div className="flex items-center justify-between mb-2">
                        <span className={`flex items-center gap-1.5 text-xs font-medium ${
                          isDark ? "text-purple-400" : "text-purple-600"
                        }`}>
                          <BookOpenCheck className="h-3.5 w-3.5" />
                          {novelUi.recapTitle}
                        </span>
                        <div className="flex items-center gap-1">
                          {!recapLoading && (
                            <button
                              onClick={handleLoadChapterRecap}
                              className={`text-xs px-2 py-0.5 rounded ${
                                isDark ? "text-purple-400/70 hover:text-purple-300" : "text-purple-500/80 hover:text-purple-700"
                              }`}
                            >
                              {novelUi.retry}
                            </button>
                          )}
                          <button
                            onClick={() => setShowRecap(false)}
                            className={`text-xs px-2 py-0.5 rounded ${
                              isDark ? "text-zinc-500 hover:text-zinc-300" : "text-zinc-400 hover:text-zinc-600"
                            }`}
                          >
                            ✕
                          </button>
                        </div>
                      </div>
                      {recapLoading ? (
                        <div className="flex items-center gap-2 py-4 justify-center">
                          <Loader2 className={`h-4 w-4 animate-spin ${isDark ? "text-purple-400/50" : "text-purple-400"}`} />
                          <span className={`text-xs ${isDark ? "text-zinc-500" : "text-zinc-400"}`}>
                            {novelUi.generatingRecap}
                          </span>
                        </div>
                      ) : recapData ? (
                        <div className="space-y-2">
                          {recapData.summary && (
                            <p className={`text-sm leading-relaxed whitespace-pre-line ${isDark ? "text-zinc-300/80" : "text-zinc-600"}`}>
                              {recapData.summary}
                            </p>
                          )}
                          {recapData.keyCharacters && (
                            <p className={`text-xs ${isDark ? "text-purple-400/60" : "text-purple-500/70"}`}>
                              👤 {recapData.keyCharacters}
                            </p>
                          )}
                          {recapData.lastCliffhanger && (
                            <p className={`text-xs ${isDark ? "text-amber-400/60" : "text-amber-600/70"}`}>
                              ⚡ {recapData.lastCliffhanger}
                            </p>
                          )}
                        </div>
                      ) : recapError ? (
                        <p className={`text-xs py-2 ${isDark ? "text-red-400/80" : "text-red-500"}`}>
                          {recapError}
                        </p>
                      ) : (
                        <p className={`text-xs py-2 ${isDark ? "text-zinc-500" : "text-zinc-400"}`}>
                          {novelUi.noRecap}
                        </p>
                      )}
                    </div>
                  )}
                </div>
              )}

              {/* Text content */}
              <div
                className={theme.contentText}
                style={{
                  fontSize: `${fontSize}px`,
                  lineHeight: lineHeight,
                  letterSpacing: `${letterSpacing}px`,
                }}
              >
                {isHTML ? (
                  <>
                    <style>{epubStyles}</style>
                    <SanitizedHtmlContent
                      className="epub-content"
                      html={content}
                      onRendered={handleHtmlRendered}
                    />
                  </>
                ) : (
                  formattedContent
                )}
              </div>

              {/* 当前章节的划线标注 */}
              {highlights.filter(h => h.chapterIndex === currentPage).length > 0 && (
                <div className={`mt-8 border-t pt-4 ${isDark ? "border-zinc-700" : "border-current/10"}`}>
                  <div className="mb-3 flex items-center justify-between gap-2">
                    <h4 className={`flex items-center gap-1.5 text-xs font-medium ${theme.statusBarText}`}>
                      <Highlighter className="h-3 w-3" />
                      本章划线 ({highlights.filter(h => h.chapterIndex === currentPage).length})
                    </h4>
                    {comicId && (
                      <a
                        href={getHighlightsExportUrl(comicId)}
                        download
                        className={`inline-flex items-center gap-1 rounded-md px-2 py-0.5 text-[11px] font-medium transition-colors ${theme.navBtnBg} ${theme.navBtnText} ${theme.navBtnHoverBg}`}
                      >
                        <Download className="h-3 w-3" />
                        {t.reader.exportHighlightsMarkdown}
                      </a>
                    )}
                  </div>
                  <div className="space-y-2">
                    {highlights
                      .filter(h => h.chapterIndex === currentPage)
                      .map((hl) => (
                        <div
                          key={hl.id}
                          className={`group rounded-lg p-2.5 text-xs transition-colors ${
                            isDark ? "bg-amber-500/5 border border-amber-500/10" : "bg-amber-50 border border-amber-200/30"
                          }`}
                        >
                          <div className="flex items-start gap-2">
                            <div className="mt-0.5 h-1 w-1 shrink-0 rounded-full bg-amber-400" />
                            <div className="flex-1 min-w-0">
                              <p className={`leading-relaxed ${isDark ? "text-amber-200/80" : "text-amber-900/70"}`}>
                                "{hl.text.length > 100 ? hl.text.slice(0, 100) + '...' : hl.text}"
                              </p>
                              {hl.note && (
                                <p className={`mt-1 text-[10px] ${isDark ? "text-zinc-500" : "text-zinc-400"}`}>
                                  💬 {hl.note}
                                </p>
                              )}
                            </div>
                            <button
                              onClick={() => removeHighlight(hl.id)}
                              className="shrink-0 rounded p-0.5 opacity-0 group-hover:opacity-100 transition-opacity text-red-400 hover:bg-red-500/10"
                              title="删除"
                            >
                              <Trash2 className="h-3 w-3" />
                            </button>
                          </div>
                        </div>
                      ))}
                  </div>
                </div>
              )}

              {/* Chapter navigation at bottom */}
              <div className="mt-12 flex items-center justify-between gap-2 border-t border-current/10 pt-6 pb-8">
                {currentPage === 0 && prevVolume && onSwitchVolume ? (
                  <button
                    onClick={() => onSwitchVolume(prevVolume.comicId)}
                    title={prevVolume.title}
                    className={`flex max-w-[44%] items-center gap-1 rounded-lg px-4 py-2 text-sm transition-colors ${theme.navBtnBg} ${theme.navBtnText} ${theme.navBtnHoverBg}`}
                  >
                    <ChevronLeft className="h-4 w-4 shrink-0" />
                    <span className="truncate">
                      {t.series?.prevVolume || "上一卷"}
                    </span>
                  </button>
                ) : (
                  <button
                    onClick={() => currentPage > 0 && onPageChange(currentPage - 1)}
                    disabled={currentPage === 0}
                    className={`flex items-center gap-1 rounded-lg px-4 py-2 text-sm transition-colors ${
                      currentPage === 0
                        ? "opacity-30 cursor-not-allowed"
                        : `${theme.navBtnBg} ${theme.navBtnText} ${theme.navBtnHoverBg}`
                    }`}
                  >
                    <ChevronLeft className="h-4 w-4" />
                    {t.reader.prevChapter}
                  </button>
                )}

                <span
                  className={`shrink-0 text-xs ${theme.statusBarText}`}
                >
                  {currentPage + 1} / {chapters.length}
                </span>

                {currentPage >= chapters.length - 1 && nextVolume && onSwitchVolume ? (
                  <button
                    onClick={() => onSwitchVolume(nextVolume.comicId)}
                    title={nextVolume.title}
                    className={`flex max-w-[44%] items-center gap-1 rounded-lg px-4 py-2 text-sm transition-colors ${theme.navBtnBg} ${theme.navBtnText} ${theme.navBtnHoverBg}`}
                  >
                    <span className="truncate">
                      {`${t.series?.nextVolume || "下一卷"}: ${nextVolume.title}`}
                    </span>
                    <ChevronRight className="h-4 w-4 shrink-0" />
                  </button>
                ) : (
                  <button
                    onClick={() =>
                      currentPage < chapters.length - 1 &&
                      onPageChange(currentPage + 1)
                    }
                    disabled={currentPage >= chapters.length - 1}
                    className={`flex items-center gap-1 rounded-lg px-4 py-2 text-sm transition-colors ${
                      currentPage >= chapters.length - 1
                        ? "opacity-30 cursor-not-allowed"
                        : `${theme.navBtnBg} ${theme.navBtnText} ${theme.navBtnHoverBg}`
                    }`}
                  >
                    {t.reader.nextChapter}
                    <ChevronRight className="h-4 w-4" />
                  </button>
                )}
              </div>
            </>
          )}
        </div>
      </div>
      )}

      {/* 底部阅读状态条（沉浸式微弱显示） */}
      {!showTOC && !showSettings && (
        <div
          className={`absolute bottom-0 left-0 right-0 z-10 flex items-center justify-between px-4 py-1 text-[10px] backdrop-blur-sm ${theme.statusBarBg} ${theme.statusBarText}`}
        >
          <span>{chapterTitle || t.reader.chapterN.replace('{n}', String(currentPage + 1))}</span>
          <div className="flex items-center gap-3">
            {(pageMode === 'swipe' || pageMode === 'realistic') && swipeTotalPages > 1 && (
              <span>{swipePage + 1}/{swipeTotalPages}</span>
            )}
            <span>{calculateReadingProgress(currentPage, chapters.length)}%</span>
            <span>{currentTime}</span>
          </div>
        </div>
      )}

      {/* Settings panel (排版设置) */}
      {showSettings && (
        <>
          <div
            className="fixed inset-0 z-40"
            onClick={() => setShowSettings(false)}
          />
          <div
            className={`fixed bottom-0 left-0 right-0 z-50 max-h-[70vh] overflow-y-auto rounded-t-2xl p-4 sm:p-6 pb-[calc(1rem+env(safe-area-inset-bottom))] shadow-2xl ${theme.settingsBg}`}
          >
            <h3
              className={`mb-4 text-sm font-semibold ${theme.settingsText}`}
            >
              {t.reader.settingsTitle}
            </h3>

            {/* 主题色卡 */}
            <div className="mb-5">
              <label
                className={`mb-2 block text-xs ${theme.settingsLabel}`}
              >
                {t.reader.bgTheme}
              </label>
              <div className="flex items-center gap-3">
                {Object.entries(themePreviewColorKeys).map(([key, { bg, labelKey }]) => (
                  <button
                    key={key}
                    onClick={() => {
                      // 通知父组件切换主题 — 通过触发一个自定义事件
                      window.dispatchEvent(new CustomEvent('novel-theme-change', { detail: key }));
                    }}
                    className={`flex flex-col items-center gap-1 transition-all ${
                      readerTheme === key ? "scale-110" : "opacity-70 hover:opacity-100"
                    }`}
                  >
                    <div
                      className={`h-8 w-8 rounded-full border-2 transition-all ${
                        readerTheme === key
                          ? "border-accent shadow-md shadow-accent/20"
                          : key === "night"
                          ? "border-zinc-600"
                          : "border-zinc-300"
                      }`}
                      style={{ backgroundColor: bg }}
                    />
                    <span className={`text-[10px] ${
                      readerTheme === key ? "font-semibold" : ""
                    } ${theme.settingsLabel}`}>
                      {t.reader[labelKey as keyof typeof t.reader] || labelKey}
                    </span>
                  </button>
                ))}
              </div>
            </div>

            {/* Font size */}
            <div className="mb-4">
              <label
                className={`mb-2 block text-xs ${theme.settingsLabel}`}
              >
                {t.reader.fontSize}: {fontSize}px
              </label>
              <div className="flex items-center gap-3">
                <button
                  onClick={() => setFontSize((s) => Math.max(12, s - 2))}
                  className={`rounded-lg p-2 ${theme.settingsBtnBg} ${theme.settingsBtnText} ${theme.settingsBtnHoverBg}`}
                >
                  <Minus className="h-4 w-4" />
                </button>
                <input
                  type="range"
                  min={12}
                  max={32}
                  value={fontSize}
                  onChange={(e) => setFontSize(Number(e.target.value))}
                  className="flex-1"
                />
                <button
                  onClick={() => setFontSize((s) => Math.min(32, s + 2))}
                  className={`rounded-lg p-2 ${theme.settingsBtnBg} ${theme.settingsBtnText} ${theme.settingsBtnHoverBg}`}
                >
                  <Plus className="h-4 w-4" />
                </button>
              </div>
            </div>

            {/* Line height */}
            <div className="mb-4">
              <label
                className={`mb-2 block text-xs ${theme.settingsLabel}`}
              >
                {t.reader.lineSpacing}: {lineHeight.toFixed(1)}
              </label>
              <div className="flex items-center gap-3">
                <button
                  onClick={() => setLineHeight((h) => Math.round(Math.max(1.2, h - 0.2) * 10) / 10)}
                  className={`rounded-lg p-2 ${theme.settingsBtnBg} ${theme.settingsBtnText} ${theme.settingsBtnHoverBg}`}
                >
                  <Minus className="h-4 w-4" />
                </button>
                <input
                  type="range"
                  min={1.2}
                  max={3.0}
                  step={0.2}
                  value={lineHeight}
                  onChange={(e) => setLineHeight(Number(e.target.value))}
                  className="flex-1"
                />
                <button
                  onClick={() => setLineHeight((h) => Math.round(Math.min(3.0, h + 0.2) * 10) / 10)}
                  className={`rounded-lg p-2 ${theme.settingsBtnBg} ${theme.settingsBtnText} ${theme.settingsBtnHoverBg}`}
                >
                  <Plus className="h-4 w-4" />
                </button>
              </div>
            </div>

            {/* Letter spacing */}
            <div className="mb-4">
              <label
                className={`mb-2 block text-xs ${theme.settingsLabel}`}
              >
                {t.reader.letterSpacing}: {letterSpacing.toFixed(1)}px
              </label>
              <div className="flex items-center gap-3">
                <button
                  onClick={() => setLetterSpacing((s) => Math.round(Math.max(-1, s - 0.5) * 10) / 10)}
                  className={`rounded-lg p-2 ${theme.settingsBtnBg} ${theme.settingsBtnText} ${theme.settingsBtnHoverBg}`}
                >
                  <Minus className="h-4 w-4" />
                </button>
                <input
                  type="range"
                  min={-1}
                  max={6}
                  step={0.5}
                  value={letterSpacing}
                  onChange={(e) => setLetterSpacing(Number(e.target.value))}
                  className="flex-1"
                />
                <button
                  onClick={() => setLetterSpacing((s) => Math.round(Math.min(6, s + 0.5) * 10) / 10)}
                  className={`rounded-lg p-2 ${theme.settingsBtnBg} ${theme.settingsBtnText} ${theme.settingsBtnHoverBg}`}
                >
                  <Plus className="h-4 w-4" />
                </button>
              </div>
            </div>

            {/* 页边距 */}
            <div className="mb-4">
              <label
                className={`mb-2 block text-xs ${theme.settingsLabel}`}
              >
                {t.reader.margin}
              </label>
              <div className="flex flex-wrap gap-2">
                {paddingOptions.map((opt) => (
                  <button
                    key={opt.value}
                    onClick={() => setPaddingLevel(opt.value)}
                    className={`rounded-lg px-3 py-1.5 text-xs transition-colors ${
                      paddingLevel === opt.value
                        ? `bg-accent/20 text-accent ring-1 ${theme.activeRing}`
                        : `${theme.settingsBtnBg} ${theme.settingsBtnText} ${theme.settingsBtnHoverBg}`
                    }`}
                  >
                    {t.reader[opt.labelKey]}
                  </button>
                ))}
              </div>
            </div>

            {/* 翻页方式 */}
            <div className="mb-4">
              <label
                className={`mb-2 block text-xs ${theme.settingsLabel}`}
              >
                {t.reader.pageMode}
              </label>
              <div className="flex flex-wrap gap-2">
                {pageModeOptions.map((opt) => (
                  <button
                    key={opt.value}
                    onClick={() => {
                      try {
                        localStorage.setItem("nowen-reader:web-novel-pagemode-v2", "1");
                      } catch {
                        // ignore storage errors
                      }
                      setPageMode(opt.value);
                    }}
                    className={`rounded-lg px-3 py-1.5 text-xs transition-colors ${
                      pageMode === opt.value
                        ? `bg-accent/20 text-accent ring-1 ${theme.activeRing}`
                        : `${theme.settingsBtnBg} ${theme.settingsBtnText} ${theme.settingsBtnHoverBg}`
                    }`}
                  >
                    {t.reader[opt.labelKey]}
                  </button>
                ))}
              </div>
              {pageMode === "realistic" && (
                <div className="mt-2.5 flex flex-wrap gap-2">
                  <button
                    type="button"
                    onClick={() => setNovelDoubleSpread((v) => !v)}
                    className={`rounded-lg px-3 py-1.5 text-xs transition-colors ${
                      novelDoubleSpread
                        ? `bg-accent/20 text-accent ring-1 ${theme.activeRing}`
                        : `${theme.settingsBtnBg} ${theme.settingsBtnText} ${theme.settingsBtnHoverBg}`
                    }`}
                  >
                    {novelUi.doubleSpread(novelDoubleSpread)}
                  </button>
                  <button
                    type="button"
                    onClick={() => setNovelFlipSound((v) => !v)}
                    className={`rounded-lg px-3 py-1.5 text-xs transition-colors ${
                      novelFlipSound
                        ? `bg-accent/20 text-accent ring-1 ${theme.activeRing}`
                        : `${theme.settingsBtnBg} ${theme.settingsBtnText} ${theme.settingsBtnHoverBg}`
                    }`}
                  >
                    {novelUi.paperSound(novelFlipSound)}
                  </button>
                </div>
              )}
            </div>

            {/* 自动翻页速度 */}
            <div className="mb-4">
              <label
                className={`mb-2 flex items-center gap-1.5 text-xs ${theme.settingsLabel}`}
              >
                <Timer className="h-3 w-3" />
                {t.reader.autoScrollSpeed}
              </label>
              <div className="flex flex-wrap gap-2">
                {[
                  { value: 1, label: t.reader.speedSlow },
                  { value: 2, label: t.reader.speedMedium },
                  { value: 3, label: t.reader.speedFast },
                ].map((opt) => (
                  <button
                    key={opt.value}
                    onClick={() => setAutoScrollSpeed(opt.value)}
                    className={`rounded-lg px-3 py-1.5 text-xs transition-colors ${
                      autoScrollSpeed === opt.value
                        ? `bg-accent/20 text-accent ring-1 ${theme.activeRing}`
                        : `${theme.settingsBtnBg} ${theme.settingsBtnText} ${theme.settingsBtnHoverBg}`
                    }`}
                  >
                    {opt.label}
                  </button>
                ))}
              </div>
              <p className={`mt-1.5 text-[10px] ${theme.statusBarText}`}>
                {t.reader.autoScrollHint}
              </p>
            </div>

            {/* Font family */}
            <div>
              <label
                className={`mb-2 block text-xs ${theme.settingsLabel}`}
              >
                {t.reader.font}
              </label>
              <div className="flex flex-wrap gap-2">
                {Object.entries(fontFamilyLabels).map(([key, label]) => (
                  <button
                    key={key}
                    onClick={() => setFontFamily(key)}
                    className={`rounded-lg px-3 py-1.5 text-xs transition-colors ${
                      fontFamily === key
                        ? `bg-accent/20 text-accent ring-1 ${theme.activeRing}`
                        : `${theme.settingsBtnBg} ${theme.settingsBtnText} ${theme.settingsBtnHoverBg}`
                    }`}
                    style={{ fontFamily: fontFamilyMap[key] }}
                  >
                    {label}
                  </button>
                ))}
              </div>
            </div>
          </div>
        </>
      )}

      {/* TOC / 书签 面板 */}
      {showTOC && (
        <>
          <div
            className="fixed inset-0 z-40 bg-black/50"
            onClick={() => setShowTOC(false)}
          />
          <div
            className={`fixed top-0 left-0 z-50 h-full w-[85vw] max-w-80 sm:w-72 overflow-y-auto shadow-2xl ${theme.tocBg}`}
          >
            {/* Tab 切换头部 */}
            <div className="sticky top-0 z-10">
              <div className={`flex items-center justify-between p-4 pb-2 ${theme.tocBg}`}>
                <div className="flex items-center gap-1">
                  <button
                    onClick={() => setTocTab('toc')}
                    className={`rounded-lg px-3 py-1.5 text-xs font-medium transition-colors ${
                      tocTab === 'toc'
                        ? `${theme.tocActiveBg} ${theme.tocActiveText}`
                        : `${theme.tocText} ${theme.tocHoverBg}`
                    }`}
                  >
                    {t.reader.tocLabel} ({chapters.length})
                  </button>
                  <button
                    onClick={() => setTocTab('bookmark')}
                    className={`flex items-center gap-1 rounded-lg px-3 py-1.5 text-xs font-medium transition-colors ${
                      tocTab === 'bookmark'
                        ? `${theme.tocActiveBg} ${theme.tocActiveText}`
                        : `${theme.tocText} ${theme.tocHoverBg}`
                    }`}
                  >
                    <Bookmark className="h-3 w-3" />
                    {t.reader.bookmarkLabel} ({bookmarks.length})
                  </button>
                </div>
                <div className="flex items-center gap-2">
                  {tocTab === 'toc' && comicId && aiConfigured && (
                    <button
                      onClick={() => setShowSummaries((v) => !v)}
                      className={`flex items-center gap-1 rounded-lg px-2 py-1 text-[10px] transition-colors ${
                        showSummaries
                          ? "bg-purple-500/20 text-purple-400"
                          : `${theme.tocText}`
                      }`}
                      title={novelUi.aiSummaries}
                    >
                      <Brain className="h-3 w-3" />
                      AI
                    </button>
                  )}
                  {tocTab === 'bookmark' && (
                    <button
                      onClick={addBookmark}
                      className={`flex items-center gap-1 rounded-lg px-2 py-1 text-[10px] transition-colors ${theme.tocText}`}
                      title={t.reader.addBookmark}
                    >
                      <BookmarkPlus className="h-3 w-3" />
                    </button>
                  )}
                  <button
                    onClick={() => setShowTOC(false)}
                    className={`rounded-lg p-1 text-xs ${theme.tocText}`}
                  >
                    ✕
                  </button>
                </div>
              </div>
            </div>

            {/* 目录内容 */}
            {tocTab === 'toc' && (
              <div className="px-2 pb-4">
                {visibleTOCChapters.map(({ chapter: ch, index: i }) => (
                  <div
                    key={i}
                    className={`flex w-full items-start rounded-lg pr-1 text-left text-sm transition-colors ${
                      i === currentPage
                        ? `${theme.tocActiveBg} ${theme.tocActiveText}`
                        : `${theme.tocText} ${theme.tocHoverBg}`
                    }`}
                    style={{ paddingLeft: `${Math.min(ch.level, 6) * 12}px` }}
                  >
                    {ch.hasChildren ? (
                      <button
                        type="button"
                        onClick={() => {
                          setCollapsedTOCIndexes((previous) => {
                            const next = new Set(previous);
                            if (next.has(i)) next.delete(i);
                            else next.add(i);
                            return next;
                          });
                        }}
                        className="mt-1.5 flex h-6 w-6 shrink-0 items-center justify-center rounded"
                        title={novelUi.toggleSection}
                        aria-label={novelUi.toggleSection}
                        aria-expanded={!collapsedTOCIndexes.has(i)}
                      >
                        <ChevronRight
                          className={`h-3.5 w-3.5 transition-transform ${
                            collapsedTOCIndexes.has(i) ? "" : "rotate-90"
                          }`}
                        />
                      </button>
                    ) : (
                      <span className="h-6 w-6 shrink-0" />
                    )}
                    <button
                      type="button"
                      onClick={() => {
                        onPageChange(i);
                        setShowTOC(false);
                      }}
                      className="flex min-w-0 flex-1 items-start py-2 text-left"
                    >
                      <span className="mr-2 inline-block w-8 shrink-0 text-right text-xs opacity-50">
                        {i + 1}.
                      </span>
                      <span className="min-w-0 flex-1">
                        <span className={ch.hasChildren ? "font-medium" : ""}>
                          {ch.title || ch.name}
                        </span>
                        {bookmarks.some(b => b.chapterIndex === i) && (
                          <Bookmark className="ml-1 inline-block h-3 w-3 fill-amber-500 text-amber-500" />
                        )}
                        {showSummaries && chapterSummaries[i] && (
                          <span className={`mt-0.5 block text-[10px] leading-tight ${
                            isDark ? "text-purple-400/60" : "text-purple-500/60"
                          }`}>
                            {chapterSummaries[i]}
                          </span>
                        )}
                        {showSummaries && !chapterSummaries[i] && summaryLoadingIdx === i && (
                          <span className={`mt-0.5 flex items-center gap-1 text-[10px] ${
                            isDark ? "text-zinc-500" : "text-zinc-400"
                          }`}>
                            <Loader2 className="h-2.5 w-2.5 animate-spin" />
                            {novelUi.generating}
                          </span>
                        )}
                      </span>
                    </button>
                    {showSummaries && comicId && aiConfigured && !chapterSummaries[i] && summaryLoadingIdx !== i && (
                      <button
                        type="button"
                        onClick={(e) => {
                          e.stopPropagation();
                          setSummaryLoadingIdx(i);
                          fetch(apiPath(`/api/comics/${comicId}/ai-chapter-summary`), {
                            method: "POST",
                            headers: { "Content-Type": "application/json" },
                            body: JSON.stringify({ chapterIndex: i, targetLang: locale }),
                          })
                            .then((res) => res.ok ? res.json() : null)
                            .then((data) => {
                              if (data?.summary?.summary) {
                                setChapterSummaries((prev) => ({ ...prev, [i]: data.summary.summary }));
                              }
                            })
                            .finally(() => setSummaryLoadingIdx(null));
                        }}
                        className={`ml-auto shrink-0 rounded px-1.5 py-0.5 text-[9px] transition-colors ${
                          isDark
                            ? "bg-purple-500/10 text-purple-400 hover:bg-purple-500/20"
                            : "bg-purple-500/10 text-purple-500 hover:bg-purple-500/20"
                        }`}
                      >
                        <Brain className="h-2.5 w-2.5" />
                      </button>
                    )}
                  </div>
                ))}
              </div>
            )}

            {/* 书签内容 */}
            {tocTab === 'bookmark' && (
              <div className="px-2 pb-4">
                {comicId && highlights.length > 0 && (
                  <div className="mb-2 flex justify-end px-1">
                    <a
                      href={getHighlightsExportUrl(comicId)}
                      download
                      className={`inline-flex items-center gap-1 rounded-lg px-2.5 py-1 text-[11px] font-medium transition-colors ${theme.tocText} ${theme.tocHoverBg}`}
                    >
                      <Download className="h-3 w-3" />
                      {t.reader.exportHighlightsMarkdown} ({highlights.length})
                    </a>
                  </div>
                )}
                {bookmarks.length === 0 ? (
                  <div className={`flex flex-col items-center justify-center py-12 ${theme.tocText}`}>
                    <Bookmark className="h-8 w-8 opacity-30 mb-2" />
                    <p className="text-xs opacity-50">{t.reader.noBookmarks}</p>
                    <p className="text-[10px] opacity-30 mt-1">{t.reader.addBookmarkHint}</p>
                  </div>
                ) : (
                  sortNovelBookmarks(bookmarks)
                    .map((bm) => (
                      <div
                        key={bm.id}
                        className={`group flex items-center gap-2 rounded-lg px-3 py-2 text-sm transition-colors ${
                          bm.chapterIndex === currentPage
                            ? `${theme.tocActiveBg} ${theme.tocActiveText}`
                            : `${theme.tocText} ${theme.tocHoverBg}`
                        }`}
                      >
                        <button
                          onClick={() => {
                            goToBookmark(bm);
                          }}
                          className="min-w-0 flex-1 text-left"
                        >
                          <div className="flex items-center gap-1.5">
                            <Bookmark className="h-3 w-3 shrink-0 text-amber-500 fill-amber-500" />
                            <span className="truncate">{bm.name || bm.chapterTitle}</span>
                          </div>
                          {bm.note && (
                            <span className="mt-0.5 block line-clamp-2 text-[11px] opacity-65">{bm.note}</span>
                          )}
                          <span className="mt-0.5 block text-[10px] opacity-40">
                            {bm.chapterTitle} · {t.reader.bookmarkProgress.replace('{n}', String(Math.round(bm.positionRatio * 100)))} · {new Date(bm.timestamp).toLocaleDateString()}
                          </span>
                        </button>
                        <button
                          onClick={() => setBookmarkEditor({ bookmark: bm, isNew: false })}
                          className="shrink-0 rounded p-1 opacity-60 transition-opacity hover:bg-amber-500/10 hover:opacity-100"
                          title={t.reader.editBookmark}
                        >
                          <Pencil className="h-3 w-3" />
                        </button>
                        <button
                          onClick={() => removeBookmark(bm.id)}
                          className="shrink-0 rounded p-1 opacity-60 transition-opacity hover:bg-red-500/10 hover:opacity-100 text-red-400"
                          title={t.reader.removeBookmark}
                        >
                          <Trash2 className="h-3 w-3" />
                        </button>
                      </div>
                    ))
                )}
              </div>
            )}
          </div>
        </>
      )}

      {bookmarkEditor && (
        <NovelBookmarkEditor
          bookmark={bookmarkEditor.bookmark}
          isNew={bookmarkEditor.isNew}
          isDark={isDark}
          onSave={saveBookmark}
          onClose={() => setBookmarkEditor(null)}
        />
      )}

      {/* 选词弹出菜单 */}
      {selectionMenu && (
        <div
          className="fixed z-[60] flex items-center gap-0.5 rounded-xl shadow-2xl py-1 px-1.5 animate-in fade-in zoom-in-95"
          style={{
            left: Math.min(selectionMenu.x, window.innerWidth - 200),
            top: Math.max(selectionMenu.y - 44, 8),
            backgroundColor: isDark ? '#27272a' : '#ffffff',
            border: `1px solid ${isDark ? 'rgba(255,255,255,0.1)' : 'rgba(0,0,0,0.1)'}`,
          }}
        >
          <button
            onClick={() => copyText(selectionMenu.text)}
            className={`flex items-center gap-1.5 rounded-lg px-2.5 py-1.5 text-[11px] transition-colors ${
              isDark ? "text-zinc-300 hover:bg-zinc-700" : "text-zinc-600 hover:bg-zinc-100"
            }`}
          >
            <Copy className="h-3 w-3" />
            {t.reader.copy}
          </button>
          <button
            onClick={() => addHighlight(selectionMenu.text)}
            className={`flex items-center gap-1.5 rounded-lg px-2.5 py-1.5 text-[11px] transition-colors ${
              isDark ? "text-amber-400 hover:bg-amber-500/10" : "text-amber-600 hover:bg-amber-50"
            }`}
          >
            <Highlighter className="h-3 w-3" />
            {t.reader.highlight}
          </button>
          <button
            onClick={() => setShowNoteInput(true)}
            className={`flex items-center gap-1.5 rounded-lg px-2.5 py-1.5 text-[11px] transition-colors ${
              isDark ? "text-blue-400 hover:bg-blue-500/10" : "text-blue-600 hover:bg-blue-50"
            }`}
          >
            <MessageSquare className="h-3 w-3" />
            {t.reader.note}
          </button>
          <button
            onClick={() => {
              setSelectionMenu(null);
              window.getSelection()?.removeAllRanges();
            }}
            className={`rounded-lg p-1.5 transition-colors ${
              isDark ? "text-zinc-500 hover:bg-zinc-700" : "text-zinc-400 hover:bg-zinc-100"
            }`}
          >
            <X className="h-3 w-3" />
          </button>
        </div>
      )}

      {/* 笔记输入弹窗 */}
      {showNoteInput && selectionMenu && (
        <>
          <div
            className="fixed inset-0 z-[65] bg-black/30"
            onClick={() => { setShowNoteInput(false); setHighlightNote(''); }}
          />
          <div
            className={`fixed left-1/2 top-1/2 z-[70] w-80 -translate-x-1/2 -translate-y-1/2 rounded-2xl p-4 shadow-2xl ${theme.settingsBg}`}
          >
            <h4 className={`mb-2 text-sm font-medium ${theme.settingsText}`}>{t.reader.addNote}</h4>
            <p className={`mb-3 rounded-lg p-2 text-xs ${isDark ? "bg-zinc-700/50 text-zinc-300" : "bg-zinc-100 text-zinc-600"}`}>
              "{selectionMenu.text.length > 60 ? selectionMenu.text.slice(0, 60) + '...' : selectionMenu.text}"
            </p>
            <textarea
              value={highlightNote}
              onChange={(e) => setHighlightNote(e.target.value)}
              placeholder={t.reader.writeThoughts}
              className={`w-full rounded-lg p-2.5 text-xs outline-none resize-none h-20 ${
                isDark ? "bg-zinc-700 text-zinc-200 placeholder-zinc-500" : "bg-zinc-100 text-zinc-700 placeholder-zinc-400"
              }`}
              autoFocus
            />
            <div className="mt-3 flex justify-end gap-2">
              <button
                onClick={() => { setShowNoteInput(false); setHighlightNote(''); }}
                className={`rounded-lg px-3 py-1.5 text-xs ${theme.settingsBtnBg} ${theme.settingsBtnText}`}
              >
                {t.reader.cancel}
              </button>
              <button
                onClick={() => addHighlight(selectionMenu.text, highlightNote || undefined)}
                className="rounded-lg bg-accent px-3 py-1.5 text-xs text-white"
              >
                {t.reader.save}
              </button>
            </div>
          </div>
        </>
      )}

      {/* TTS 听书控制面板 - 播放器风格 */}
      {showTtsPanel && ttsPlaying && (
        <div
          className={`fixed bottom-16 left-1/2 z-[55] w-[90vw] max-w-[360px] -translate-x-1/2 rounded-2xl shadow-2xl backdrop-blur-xl ${
            isDark ? "bg-zinc-800/95 border border-zinc-700" : "bg-white/95 border border-zinc-200"
          }`}
        >
          {/* 顶部信息区 */}
          <div className={`px-4 pt-3 pb-2 border-b ${isDark ? "border-zinc-700" : "border-zinc-200"}`}>
            <div className="flex items-center justify-between gap-2">
              <div className="flex-1 min-w-0">
                <div className={`text-xs font-medium truncate ${isDark ? "text-zinc-200" : "text-zinc-800"}`}>
                  {chapterTitle || `第 ${currentPage + 1} 章`}
                </div>
                <div className="flex items-center gap-2 mt-0.5 flex-wrap">
                  {/* 模式标签 */}
                  <span className={`text-[10px] px-1.5 py-0.5 rounded ${
                    neuralActive || (aiTtsEnabled && aiTtsSegments.length > 0)
                      ? "bg-accent/20 text-accent"
                      : isDark ? "bg-zinc-700 text-zinc-400" : "bg-zinc-200 text-zinc-500"
                  }`}>
                    {neuralActive
                      ? neural.loading && !neuralManifest && aiTtsEnabled && aiConfigured
                        ? "AI 分析角色中…"
                        : neural.degraded
                          ? "神经语音·部分回退"
                          : neuralManifest?.source === "ai"
                            ? ttsPrefs.multiVoice
                              ? "神经语音·AI多角色"
                              : "神经语音·AI"
                            : "神经语音·单音色"
                      : aiTtsEnabled && aiTtsSegments.length > 0 ? "AI" : "原始"}
                  </span>
                  {/* 进度 */}
                  {neuralActive && neuralManifest ? (
                    <span className={`text-[10px] ${isDark ? "text-zinc-400" : "text-zinc-500"}`}>
                      {neuralIndex + 1}/{neuralManifest.segments.length}
                    </span>
                  ) : aiTtsEnabled && aiTtsSegments.length > 0 ? (
                    <span className={`text-[10px] ${isDark ? "text-zinc-400" : "text-zinc-500"}`}>
                      {aiTtsCurrentIndex + 1}/{aiTtsSegments.length}
                    </span>
                  ) : null}
                  {/* 睡眠定时 */}
                  {sleepTimer !== null && (
                    <span className={`text-[10px] flex items-center gap-0.5 ${isDark ? "text-amber-400" : "text-amber-600"}`}>
                      <Timer className="h-3 w-3" />
                      {sleepTimer === -1 ? "本章结束" : formatSleepTime(sleepTimerRemaining)}
                    </span>
                  )}
                </div>
              </div>
              <div className="flex items-center gap-1.5 shrink-0">
                {/* 播放中可直接切换 AI 多角色剧本（无需先停止） */}
                {aiConfigured && (
                  <button
                    type="button"
                    onClick={() => {
                      const nextAi = !aiTtsEnabled;
                      updateWebTtsPrefs({ aiScript: nextAi });
                      void startTTS(undefined, { aiScript: nextAi });
                    }}
                    className={`flex items-center gap-1 rounded-full border px-2 py-0.5 text-[10px] transition-colors ${
                      aiTtsEnabled
                        ? "border-accent/40 bg-accent/15 text-accent"
                        : isDark
                          ? "border-zinc-600 text-zinc-400 hover:text-zinc-200"
                          : "border-zinc-300 text-zinc-500 hover:text-zinc-700"
                    }`}
                    title={aiTtsEnabled ? "已开启 AI 多角色剧本，点击切回规则单音色" : "开启 AI 多角色剧本，识别角色并切换不同音色"}
                  >
                    <Brain className="h-3 w-3" />
                    AI多角色
                  </button>
                )}
                {/* 状态指示 */}
                {(aiTtsPreparing || neural.loading) && (
                  <Loader2 className="h-4 w-4 animate-spin text-accent shrink-0" />
                )}
                {aiTtsError && !aiTtsPreparing && (
                  <span className="text-[10px] text-amber-400 shrink-0">已回退</span>
                )}
                {aiTtsCached && !aiTtsPreparing && (
                  <span className={`text-[10px] px-1.5 py-0.5 rounded shrink-0 ${
                    isDark ? "bg-green-500/20 text-green-400" : "bg-green-50 text-green-600"
                  }`}>缓存</span>
                )}
              </div>
            </div>
          </div>

          {/* 控制区 */}
          <div className="px-4 py-2.5">
            <div className="flex items-center justify-between">
              <div className="flex items-center gap-1">
                {/* 上一句 */}
                <button
                  onClick={ttsPrevSegment}
                  disabled={neuralActive
                    ? !neuralManifest || neuralIndex <= 0
                    : !aiTtsEnabled || aiTtsSegments.length === 0 || aiTtsCurrentIndex <= 0}
                  className={`rounded-full p-2 transition-colors disabled:opacity-30 ${
                    isDark ? "hover:bg-zinc-700 text-zinc-200" : "hover:bg-zinc-100 text-zinc-700"
                  }`}
                  title={t.reader.aiTtsPrev || "上一句"}
                >
                  <ChevronLeft className="h-4 w-4" />
                </button>

                {/* 播放/暂停 */}
                <button
                  onClick={toggleTTSPause}
                  className={`rounded-full p-3 transition-colors ${
                    isDark ? "hover:bg-zinc-700 text-zinc-100" : "hover:bg-zinc-100 text-zinc-800"
                  }`}
                  title={ttsPaused ? t.reader.ttsResume : t.reader.ttsPause}
                >
                  {ttsPaused ? <Play className="h-5 w-5" /> : <Pause className="h-5 w-5" />}
                </button>

                {/* 停止 */}
                <button
                  onClick={() => { stopTTS(); setShowTtsPanel(false); }}
                  className={`rounded-full p-2 transition-colors ${
                    isDark ? "hover:bg-zinc-700 text-red-400" : "hover:bg-zinc-100 text-red-500"
                  }`}
                  title={t.reader.ttsStop}
                >
                  <Square className="h-3.5 w-3.5" />
                </button>

                {/* 下一句 */}
                <button
                  onClick={ttsNextSegment}
                  disabled={neuralActive
                    ? !neuralManifest || neuralIndex >= neuralManifest.segments.length - 1
                    : !aiTtsEnabled || aiTtsSegments.length === 0 || aiTtsCurrentIndex >= aiTtsSegments.length - 1}
                  className={`rounded-full p-2 transition-colors disabled:opacity-30 ${
                    isDark ? "hover:bg-zinc-700 text-zinc-200" : "hover:bg-zinc-100 text-zinc-700"
                  }`}
                  title={t.reader.aiTtsNext || "下一句"}
                >
                  <ChevronRight className="h-4 w-4" />
                </button>
              </div>

              <div className="flex items-center gap-1">
                {/* 语速 */}
                <select
                  value={ttsRate}
                  onChange={(e) => {
                    const rate = parseFloat(e.target.value);
                    setTtsRate(rate);
                    // 神经语音直接调整 playbackRate（保持音高），不必重新开始
                    if (ttsPlaying && !ttsPaused && !neuralActive) {
                      window.speechSynthesis?.cancel();
                      setTimeout(() => startTTS(), 100);
                    }
                  }}
                  className={`rounded-lg px-1.5 py-1 text-[10px] outline-none ${
                    isDark ? "bg-zinc-700 text-zinc-300" : "bg-zinc-100 text-zinc-600"
                  }`}
                >
                  {Array.from(new Set([0.5, 0.75, 1.0, 1.25, 1.5, 1.75, 2.0, 2.5, ttsRate]))
                    .sort((a, b) => a - b)
                    .map((value) => (
                      <option key={value} value={value}>{value}x</option>
                    ))}
                </select>

                {/* 睡眠定时 */}
                <div className="relative">
                  <button
                    onClick={() => setShowSleepMenu(!showSleepMenu)}
                    className={`rounded-full p-2 transition-colors ${
                      sleepTimer !== null
                        ? isDark ? "text-amber-400" : "text-amber-600"
                        : isDark ? "text-zinc-400 hover:text-zinc-200" : "text-zinc-500 hover:text-zinc-700"
                    }`}
                    title="睡眠定时"
                  >
                    <Timer className="h-4 w-4" />
                  </button>
                  {/* 睡眠定时菜单 */}
                  {showSleepMenu && (
                    <div className={`absolute bottom-full right-0 mb-2 rounded-xl shadow-xl ${
                      isDark ? "bg-zinc-800 border border-zinc-700" : "bg-white border border-zinc-200"
                    }`}>
                      {sleepTimer !== null && (
                        <button
                          onClick={cancelSleepTimer}
                          className={`block w-full px-4 py-2 text-left text-xs rounded-t-xl ${
                            isDark ? "hover:bg-zinc-700 text-red-400" : "hover:bg-zinc-100 text-red-500"
                          }`}
                        >
                          取消定时
                        </button>
                      )}
                      <button
                        onClick={() => startSleepTimer(15)}
                        className={`block w-full px-4 py-2 text-left text-xs ${
                          isDark ? "hover:bg-zinc-700 text-zinc-200" : "hover:bg-zinc-100 text-zinc-700"
                        }`}
                      >
                        15 分钟
                      </button>
                      <button
                        onClick={() => startSleepTimer(30)}
                        className={`block w-full px-4 py-2 text-left text-xs ${
                          isDark ? "hover:bg-zinc-700 text-zinc-200" : "hover:bg-zinc-100 text-zinc-700"
                        }`}
                      >
                        30 分钟
                      </button>
                      <button
                        onClick={() => startSleepTimer(60)}
                        className={`block w-full px-4 py-2 text-left text-xs ${
                          isDark ? "hover:bg-zinc-700 text-zinc-200" : "hover:bg-zinc-100 text-zinc-700"
                        }`}
                      >
                        60 分钟
                      </button>
                      <button
                        onClick={() => startSleepTimer('chapter-end')}
                        className={`block w-full px-4 py-2 text-left text-xs rounded-b-xl ${
                          isDark ? "hover:bg-zinc-700 text-zinc-200" : "hover:bg-zinc-100 text-zinc-700"
                        }`}
                      >
                        本章结束停止
                      </button>
                    </div>
                  )}
                </div>

                {/* 关闭 */}
                <button
                  onClick={() => setShowTtsPanel(false)}
                  className={`rounded-full p-2 transition-colors ${
                    isDark ? "text-zinc-500 hover:text-zinc-300" : "text-zinc-400 hover:text-zinc-600"
                  }`}
                >
                  <X className="h-3 w-3" />
                </button>
              </div>
            </div>

            {/* 神经语音：当前句（含角色名/类型） */}
            {neuralSegment && (
              <div className={`mt-2 line-clamp-2 text-[11px] leading-relaxed ${isDark ? "text-zinc-400" : "text-zinc-500"}`}>
                {neuralSegment.type === "dialogue" && neuralSegment.speaker ? (
                  <span className="text-accent">{neuralSegment.speaker}：</span>
                ) : neuralSegment.type === "thought" ? (
                  <span className="text-accent/80">心理：</span>
                ) : neuralSegment.type === "system" ? (
                  <span className="text-accent/80">系统：</span>
                ) : null}
                {neuralSegment.text}
              </div>
            )}
            {neuralActive && neuralManifest?.warning === "ai_unavailable" && (
              <div className={`mt-2 px-2 py-1.5 rounded-lg text-[10px] ${
                isDark ? "bg-amber-500/10 text-amber-400" : "bg-amber-50 text-amber-600"
              }`}>
                AI 剧本生成失败，已回退规则分段（仅旁白音色）
              </div>
            )}
            {neuralActive && neuralManifest?.warning === "ai_not_permitted" && (
              <div className={`mt-2 px-2 py-1.5 rounded-lg text-[10px] ${
                isDark ? "bg-amber-500/10 text-amber-400" : "bg-amber-50 text-amber-600"
              }`}>
                当前账号未开通 AI 权限，已回退规则分段（仅旁白音色）
              </div>
            )}
            {neuralActive && neuralManifest?.source === "plain" && !neuralManifest.warning && ttsPrefs.multiVoice && (
              <div className={`mt-2 px-2 py-1.5 rounded-lg text-[10px] ${
                isDark ? "bg-zinc-700/60 text-zinc-400" : "bg-zinc-100 text-zinc-500"
              }`}>
                {aiConfigured
                  ? "当前为规则分段（仅旁白），点击右上角「AI多角色」可按角色切换音色"
                  : "多角色配音需先在「设置 → AI 服务」配置 AI 识别角色，当前仅使用旁白音色"}
              </div>
            )}
            {neuralActive && neural.degraded && (
              <div className={`mt-2 px-2 py-1.5 rounded-lg text-[10px] ${
                isDark ? "bg-amber-500/10 text-amber-400" : "bg-amber-50 text-amber-600"
              }`}>
                服务器语音暂不可用，部分句子改用浏览器朗读
              </div>
            )}

            {/* 错误提示 */}
            {aiTtsError && !aiTtsPreparing && (
              <div className={`mt-2 px-2 py-1.5 rounded-lg text-[10px] ${
                isDark ? "bg-amber-500/10 text-amber-400" : "bg-amber-50 text-amber-600"
              }`}>
                AI 优化失败，已回退原始朗读
              </div>
            )}
          </div>
        </div>
      )}

      {/* 断点续听提示 */}
      {resumePrompt && !ttsPlaying && (
        <div
          className={`fixed bottom-16 left-1/2 z-[55] -translate-x-1/2 flex items-center gap-3 rounded-2xl px-4 py-3 shadow-2xl backdrop-blur-xl ${
            isDark ? "bg-zinc-800/95 border border-zinc-700" : "bg-white/95 border border-zinc-200"
          }`}
        >
          <Volume2 className={`h-5 w-5 ${isDark ? "text-accent" : "text-accent"}`} />
          <div className="flex-1">
            <div className={`text-xs font-medium ${isDark ? "text-zinc-200" : "text-zinc-800"}`}>
              继续听书？
            </div>
            <div className={`text-[10px] ${isDark ? "text-zinc-400" : "text-zinc-500"}`}>
              第 {resumePrompt.chapterIndex + 1} 章 · {resumePrompt.mode === 'neural' ? '神经语音' : resumePrompt.mode === 'ai' ? 'AI 朗读' : '原始朗读'}
            </div>
          </div>
          <button
            onClick={handleResumeTts}
            className="rounded-lg bg-accent px-3 py-1.5 text-xs text-white"
          >
            继续
          </button>
          <button
            onClick={() => setResumePrompt(null)}
            className={`rounded-lg px-3 py-1.5 text-xs ${
              isDark ? "text-zinc-400 hover:bg-zinc-700" : "text-zinc-500 hover:bg-zinc-100"
            }`}
          >
            取消
          </button>
        </div>
      )}

      {/* TTS 播放中但面板隐藏时的迷你指示器 */}
      {ttsPlaying && !showTtsPanel && (
        <button
          onClick={() => setShowTtsPanel(true)}
          className="fixed bottom-16 right-4 z-[55] flex items-center gap-1.5 rounded-full bg-accent/90 px-3 py-1.5 text-[11px] text-white shadow-lg backdrop-blur-sm transition-all hover:bg-accent"
        >
          <Volume2 className="h-3 w-3 animate-pulse" />
          {ttsPaused ? t.reader.ttsPaused : t.reader.ttsReading}
        </button>
      )}

      {/* 自动翻页状态指示条 */}
      {autoScrollActive && (
        <div
          className={`fixed top-12 left-1/2 z-[55] -translate-x-1/2 flex items-center gap-2 rounded-full px-3 py-1 shadow-lg backdrop-blur-sm ${
            isDark ? "bg-green-500/10 border border-green-500/20" : "bg-green-50 border border-green-200"
          }`}
        >
          <div className="h-1.5 w-1.5 rounded-full bg-green-500 animate-pulse" />
          <span className={`text-[10px] ${isDark ? "text-green-400" : "text-green-600"}`}>
            {t.reader.autoScrolling} · {autoScrollSpeed === 1 ? t.reader.speedSlow : autoScrollSpeed === 2 ? t.reader.speedMedium : t.reader.speedFast}
          </span>
          <button
            onClick={() => setAutoScrollActive(false)}
            className={`rounded-full p-0.5 transition-colors ${
              isDark ? "text-green-500 hover:bg-green-500/20" : "text-green-600 hover:bg-green-100"
            }`}
          >
            <X className="h-3 w-3" />
          </button>
        </div>
      )}

      {/* 全书搜索面板 */}
      {showSearch && (
        <>
          <div
            className="fixed inset-0 z-[55] bg-black/50"
            onClick={() => setShowSearch(false)}
          />
          <div
            className={`fixed top-0 right-0 z-[60] h-full w-full sm:w-96 flex flex-col shadow-2xl ${theme.tocBg}`}
          >
            {/* 搜索头部 */}
            <div className={`shrink-0 p-4 border-b ${isDark ? "border-zinc-700" : "border-zinc-200"}`}>
              <div className="flex items-center gap-2">
                <div className={`flex flex-1 items-center gap-2 rounded-xl px-3 py-2 ${
                  isDark ? "bg-zinc-800" : "bg-zinc-100"
                }`}>
                  <Search className={`h-4 w-4 shrink-0 ${theme.statusBarText}`} />
                  <input
                    ref={searchInputRef}
                    type="text"
                    value={searchQuery}
                    onChange={(e) => setSearchQuery(e.target.value)}
                    onKeyDown={(e) => {
                      if (e.key === 'Enter' && !e.nativeEvent.isComposing && e.keyCode !== 229) handleSearch(searchQuery);
                      if (e.key === 'Escape') setShowSearch(false);
                    }}
                    placeholder={t.reader.searchPlaceholder}
                    className={`flex-1 bg-transparent text-sm outline-none ${theme.settingsText} placeholder:${theme.statusBarText}`}
                    autoFocus
                  />
                  {searchQuery && (
                    <button
                      onClick={() => { setSearchQuery(''); setSearchResults([]); }}
                      className={`shrink-0 ${theme.statusBarText}`}
                    >
                      <X className="h-3.5 w-3.5" />
                    </button>
                  )}
                </div>
                <button
                  onClick={() => {
                    if (searchLoading) {
                      // 取消搜索
                      if (searchAbortRef.current) {
                        searchAbortRef.current.abort();
                        searchAbortRef.current = null;
                      }
                      setSearchLoading(false);
                    } else {
                      handleSearch(searchQuery);
                    }
                  }}
                  disabled={!searchQuery.trim() && !searchLoading}
                  className={`shrink-0 rounded-xl px-3 py-2 text-xs text-white disabled:opacity-40 ${
                    searchLoading ? "bg-red-500 hover:bg-red-600" : "bg-accent"
                  }`}
                >
                  {searchLoading ? t.reader.searchCancel : t.reader.search}
                </button>
                <button
                  onClick={() => setShowSearch(false)}
                  className={`shrink-0 rounded-lg p-1.5 ${theme.tocText}`}
                >
                  <X className="h-4 w-4" />
                </button>
              </div>
            </div>

            {/* 搜索结果 */}
            <div className="flex-1 overflow-y-auto p-2">
              {searchLoading && (
                <div className="flex flex-col items-center justify-center py-12 gap-3">
                  <Loader2 className={`h-6 w-6 animate-spin ${isDark ? "text-accent" : "text-accent"}`} />
                  <p className={`text-xs ${theme.statusBarText}`}>{t.reader.searchingAll}</p>
                  <p className={`text-[10px] ${theme.statusBarText}`}>{t.reader.searchChapterCount.replace('{n}', String(chapters.length))}</p>
                </div>
              )}

              {!searchLoading && searchResults.length === 0 && searchQuery && (
                <div className={`flex flex-col items-center justify-center py-12 ${theme.tocText}`}>
                  <Search className="h-8 w-8 opacity-30 mb-2" />
                  <p className="text-xs opacity-50">{t.reader.noSearchResults}</p>
                </div>
              )}

              {!searchLoading && searchResults.length > 0 && (
                <>
                  <div className={`px-2 py-1.5 text-[10px] ${theme.statusBarText}`}>
                    {t.reader.searchFoundMatches.replace('{count}', String(searchResults.reduce((sum, r) => sum + r.matchCount, 0))).replace('{chapters}', String(searchResults.length))}
                  </div>
                  {searchTruncated && (
                    <div className={`mx-2 mb-1.5 rounded-lg px-2.5 py-1.5 text-[10px] ${isDark ? "bg-amber-500/10 text-amber-300" : "bg-amber-500/10 text-amber-700"}`}>
                      {t.reader.searchTruncated.replace('{limit}', '100')}
                    </div>
                  )}
                  {searchResults.map((result) => (
                    <button
                      key={result.chapterIndex}
                      onClick={() => {
                        onPageChange(result.chapterIndex);
                        setShowSearch(false);
                      }}
                      className={`w-full rounded-lg px-3 py-2.5 text-left transition-colors ${
                        result.chapterIndex === currentPage
                          ? `${theme.tocActiveBg} ${theme.tocActiveText}`
                          : `${theme.tocText} ${theme.tocHoverBg}`
                      }`}
                    >
                      <div className="flex items-center justify-between mb-1">
                        <span className="text-xs font-medium truncate">
                          {result.chapterTitle}
                        </span>
                        <span className={`shrink-0 ml-2 text-[10px] rounded-full px-1.5 py-0.5 ${
                          isDark ? "bg-accent/20 text-accent" : "bg-accent/10 text-accent"
                        }>`}>
                          {t.reader.searchMatches.replace('{n}', String(result.matchCount))}
                        </span>                      </div>
                      <p className={`text-[11px] leading-relaxed opacity-60 line-clamp-2`}>
                        {result.matchText}
                      </p>
                    </button>
                  ))}
                </>
              )}

              {!searchLoading && !searchQuery && (
                <div className={`flex flex-col items-center justify-center py-12 ${theme.tocText}`}>
                  <Search className="h-8 w-8 opacity-20 mb-2" />
                  <p className="text-xs opacity-40">{t.reader.searchHint}</p>
                  <p className="text-[10px] opacity-30 mt-1">{t.reader.searchShortcut}</p>
                </div>
              )}
            </div>
          </div>
        </>
      )}
    </div>
  );
}
