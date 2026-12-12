"use client";

import { apiPath } from "@/lib/base-path";
import { useState, useEffect, useCallback, useRef } from "react";
import type { ApiComic, ComicsResponse } from "./useComicTypes";

/**
 * 客户端缓存：漫画列表 API 响应
 * Key = userScope + URL 查询字符串, Value = { data, timestamp }
 * 保留最近访问的页面供阅读返回时立即展示，后台重新验证进度与权限。
 * userScope 用于隔离不同用户的缓存，防止权限变更后看到旧数据。
 */
const comicsCache = new Map<string, { data: ComicsResponse; ts: number }>();
const COMICS_CACHE_TTL = 15 * 60_000; // 最多保留 15 分钟，阅读后返回立即恢复
const MAX_CACHE_ENTRIES = 20;
export const LIBRARY_ACCESS_CHANGED_EVENT = "nowen-library-access-changed";
export const COMICS_LOAD_ERROR_EVENT = "nowen-comics-load-error";

/** 当前用户作用域，用于缓存 key 隔离不同用户的缓存 */
let currentUserScope = "";
let cacheRevision = 0;

/** 设置当前用户作用域（在 login/logout/refreshUser 时调用） */
export function setUserScope(userId: string, role: string) {
  const newScope = `${userId}:${role}`;
  if (currentUserScope !== newScope) {
    currentUserScope = newScope;
    // 用户身份变更时清空所有缓存
    invalidateComicsCache();
  }
}

function getCachedResponse(key: string): ComicsResponse | null {
  const entry = comicsCache.get(key);
  if (!entry) return null;
  if (Date.now() - entry.ts > COMICS_CACHE_TTL) {
    comicsCache.delete(key);
    return null;
  }
  return entry.data;
}

function setCachedResponse(key: string, data: ComicsResponse) {
  if (comicsCache.size >= MAX_CACHE_ENTRIES) {
    const oldest = comicsCache.keys().next().value;
    if (oldest !== undefined) comicsCache.delete(oldest);
  }
  comicsCache.set(key, { data, ts: Date.now() });
}

/** 清除所有缓存（在变更操作后调用） */
export function invalidateComicsCache() {
  cacheRevision += 1;
  comicsCache.clear();
}

/** 读取当前漫画缓存的用户作用域与修订号（供目录分类缓存共享权限隔离与失效时机） */
export function getComicCacheState(): { scope: string; revision: number } {
  return { scope: currentUserScope, revision: cacheRevision };
}

/** 通知当前页面里的漫画列表刷新权限敏感数据。 */
export function notifyLibraryAccessChanged() {
  invalidateComicsCache();
  if (typeof window !== "undefined") {
    window.dispatchEvent(new Event(LIBRARY_ACCESS_CHANGED_EVENT));
    try {
      window.localStorage.setItem(LIBRARY_ACCESS_CHANGED_EVENT, `${Date.now()}:${Math.random()}`);
    } catch {
      // 存储不可用时仍保留当前页面的即时刷新。
    }
  }
}

async function comicsResponseError(res: Response): Promise<string> {
  let detail = "";
  try {
    const body = await res.json();
    if (typeof body?.error === "string") detail = body.error.trim();
  } catch {
    // Non-JSON gateway/proxy errors are represented by the HTTP status below.
  }
  return detail || `书库内容加载失败（HTTP ${res.status}）`;
}

function notifyComicsLoadError(message: string) {
  if (typeof window === "undefined") return;
  window.dispatchEvent(new CustomEvent<string>(COMICS_LOAD_ERROR_EVENT, { detail: message }));
}

export interface ComicListOptions {
  search?: string;
  tags?: string[];
  favoritesOnly?: boolean;
  sortBy?: string;
  sortOrder?: string;
  page?: number;
  pageSize?: number;
  category?: string;
  contentType?: string; // "comic" | "novel" | ""
  excludeGrouped?: boolean; // 排除已在合集中的漫画（合集视图）
  readingStatus?: string; // 用户级阅读状态筛选
  uncategorized?: boolean;
  untagged?: boolean;
  libraryIds?: string[]; // 书库筛选：只返回这些书库的内容（空=不过滤）
  directoryPath?: string; // 单书库目录分类路径前缀（按段边界匹配）
  seriesView?: boolean; // 将目录成员折叠为逻辑作品
}

/**
 * Hook: 获取漫画列表（带客户端缓存 + AbortController）
 */
export function useComics(options?: ComicListOptions) {
  const [comics, setComics] = useState<ApiComic[]>([]);
  const [loading, setLoading] = useState(true);
  const [fetching, setFetching] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [total, setTotal] = useState(0);
  const [totalPages, setTotalPages] = useState(1);
  const abortControllerRef = useRef<AbortController | null>(null);

  const fetchComics = useCallback(async () => {
    // 取消之前的请求
    if (abortControllerRef.current) {
      abortControllerRef.current.abort();
    }
    const abortController = new AbortController();
    abortControllerRef.current = abortController;

    const params = new URLSearchParams();
    if (options?.search) params.set("search", options.search);
    if (options?.tags?.length) params.set("tags", options.tags.join(","));
    if (options?.favoritesOnly) params.set("favorites", "true");
    if (options?.sortBy) params.set("sortBy", options.sortBy);
    if (options?.sortOrder) params.set("sortOrder", options.sortOrder);
    if (options?.seriesView) params.set("seriesView", "true");
    if (options?.page) params.set("page", String(options.page));
    if (options?.pageSize) params.set("pageSize", String(options.pageSize));
    if (options?.category) params.set("category", options.category);
    if (options?.contentType) params.set("contentType", options.contentType);
    if (options?.excludeGrouped) params.set("excludeGrouped", "true");
    if (options?.readingStatus) params.set("readingStatus", options.readingStatus);
    if (options?.uncategorized) params.set("uncategorized", "true");
    if (options?.untagged) params.set("untagged", "true");
    if (options?.libraryIds && options.libraryIds.length > 0) params.set("libraryIds", options.libraryIds.join(","));
    if (options?.directoryPath && options?.libraryIds && options.libraryIds.length === 1) {
      params.set("directoryPath", options.directoryPath);
    }

    const qs = params.toString();
    // 缓存 key 包含用户作用域，防止不同用户间缓存串用
    const scope = currentUserScope;
    const revision = cacheRevision;
    const cacheKey = `${scope}::${qs || "__default__"}`;
    const url = `/api/comics${qs ? `?${qs}` : ""}`;

    // Check client cache first
    const cached = getCachedResponse(cacheKey);
    if (cached) {
      setComics(cached.comics);
      setTotal(cached.total);
      setTotalPages(cached.totalPages);
      setLoading(false);
    }

    if (!cached) {
      setLoading(true);
    }
    setFetching(true);
    setError(null);

    try {
      const res = await fetch(apiPath(url), { signal: abortController.signal, cache: "no-store" });
      if (abortController.signal.aborted || scope !== currentUserScope) return;
      if (!res.ok) {
        if (res.status === 401 || res.status === 403) {
          const message = await comicsResponseError(res);
          if (abortController.signal.aborted || scope !== currentUserScope) return;
          invalidateComicsCache();
          setComics([]);
          setTotal(0);
          setTotalPages(1);
          setError(message);
          notifyComicsLoadError(message);
          return;
        }
        throw new Error(await comicsResponseError(res));
      }
      const data: ComicsResponse = await res.json();
      // 检查请求是否被取消
      if (abortController.signal.aborted || scope !== currentUserScope) return;
      const safeComics = (data.comics || []).map((c) => ({
        ...c,
        tags: c.tags || [],
        categories: c.categories || [],
      }));
      setComics(safeComics);
      setTotal(data.total);
      setTotalPages(data.totalPages);
      if (revision === cacheRevision) setCachedResponse(cacheKey, { ...data, comics: safeComics });
    } catch (err) {
      if (abortController.signal.aborted || scope !== currentUserScope) return;
      // 忽略取消的请求
      if (err instanceof Error && err.name === "AbortError") return;
      if (!cached) {
        const message = err instanceof Error ? err.message : "书库内容加载失败";
        setError(message);
        notifyComicsLoadError(message);
      }
    } finally {
      // 只有当前请求没有被取消时才更新状态
      if (!abortController.signal.aborted) {
        setLoading(false);
        setFetching(false);
      }
    }
  }, [options?.search, JSON.stringify(options?.tags), options?.favoritesOnly, options?.sortBy, options?.sortOrder, options?.page, options?.pageSize, options?.category, options?.contentType, options?.excludeGrouped, options?.seriesView, options?.readingStatus, options?.uncategorized, options?.untagged, JSON.stringify(options?.libraryIds ?? []), options?.directoryPath]);

  useEffect(() => {
    fetchComics();
    return () => {
      // 组件卸载时取消请求
      if (abortControllerRef.current) {
        abortControllerRef.current.abort();
      }
    };
  }, [fetchComics]);

  useEffect(() => {
    const handleLibraryAccessChanged = () => {
      invalidateComicsCache();
      fetchComics();
    };
    const handleStorage = (event: StorageEvent) => {
      if (event.key === LIBRARY_ACCESS_CHANGED_EVENT) handleLibraryAccessChanged();
    };
    window.addEventListener("storage", handleStorage);
    window.addEventListener(LIBRARY_ACCESS_CHANGED_EVENT, handleLibraryAccessChanged);
    return () => {
      window.removeEventListener("storage", handleStorage);
      window.removeEventListener(LIBRARY_ACCESS_CHANGED_EVENT, handleLibraryAccessChanged);
    };
  }, [fetchComics]);

  const refetch = useCallback(async () => {
    // 取消之前的请求
    if (abortControllerRef.current) {
      abortControllerRef.current.abort();
    }
    invalidateComicsCache();
    return fetchComics();
  }, [fetchComics]);

  // 导出 setComics 供外部直接更新状态（乐观更新）
  return { comics, setComics, loading, fetching, error, total, totalPages, refetch };
}

// 每页只取一本，页码就是作品在整个筛选结果中的位置。换一本时跳过上次的位置。
function randomPage(total: number, previous = 0) {
  const skip = previous > 0 && previous <= total && total > 1;
  const page = 1 + Math.floor(Math.random() * (skip ? total - 1 : total));
  return skip && page >= previous ? page + 1 : page;
}

export function useRandomComic(initialTotal: number, filters?: Omit<ComicListOptions, "page" | "pageSize">) {
  const [page, setPage] = useState(() => randomPage(initialTotal));
  const { comics, total, loading, fetching, error, refetch } = useComics({ ...filters, page, pageSize: 1 });

  // 扫描或删除可能让原来的页码超出范围，按服务端最新数量重新抽取。
  useEffect(() => {
    if (!loading && !fetching && !error && total > 0 && page > total) {
      setPage(randomPage(total));
    }
  }, [page, total, loading, fetching, error]);

  return {
    comic: error ? undefined : comics[0],
    loading: loading || fetching,
    error,
    retry: refetch,
    canShuffle: total > 1,
    shuffle: () => setPage(randomPage(total, page)),
  };
}
