/**
 * 漫画相关的共享类型定义
 * 被所有 useComic*.ts hooks 和 api/comics.ts 共用
 */

import type { ComicEditionInfo, ComicFileLocation } from "@/types/comic";

export interface ApiComicTag {
  name: string;
  color: string;
}

export interface ApiComic {
  id: string;
  title: string;
  titleSortKey?: string;
  filename: string;
  pageCount: number;
  fileSize: number;
  addedAt: string;
  lastReadPage: number;
  lastReadPositionRatio?: number;
  lastReadAt: string | null;
  isFavorite: boolean;
  rating: number | null;
  coverUrl: string;
  coverAspectRatio: number;
  sortOrder: number;
  totalReadTime: number;
  tags: ApiComicTag[];
  categories: { id: number; name: string; slug: string; icon: string }[];
  // 元数据字段
  author: string;
  publisher: string;
  year: number | null;
  description: string;
  language: string;
  genre: string;
  metadataSource: string;
  type: string; // 内容类型："comic" | "novel"
  readingStatus?: string; // 用户级阅读状态

  // External rating from scraping sources
  externalRating?: number; // 外部评分原始分数
  externalRatingMax?: number; // 满分值（如 10, 100）
  externalRatingSource?: string; // 评分来源（"anilist", "bangumi"）
  externalRatingUpdatedAt?: string; // 评分更新时间

  // Library & Multi-format Editions
  libraryId?: string;
  comicCount?: number;
  seriesId?: string;
  canManage?: boolean;
  canDownload?: boolean;
  relativePath?: string;
  format?: string;
  editionLabel?: string;
  editionGroupId?: string;
  formats?: string[];
  editionCount?: number;
  preferredComicId?: string;
  fileLocation?: ComicFileLocation;
  editions?: ComicEditionInfo[];
}

export interface ComicsResponse {
  comics: ApiComic[];
  total: number;
  page: number;
  pageSize: number;
  totalPages: number;
}

export interface ApiCategory {
  id: number;
  name: string;
  slug: string;
  icon: string;
  count: number;
}

// ============================================================
// Comic Groups (自定义合并合集)
// ============================================================

export interface ComicGroup {
  id: number;
  name: string;
  coverUrl: string;
  sortOrder: number;
  shelfSeries: boolean;
  shelfSortMode: "custom" | "publication" | "volume";
  author: string;
  description: string;
  tags: string;
  year: number | null;
  publisher: string;
  language: string;
  genre: string;
  status: string;
  createdAt: string;
  updatedAt: string;
  comicCount: number;
}

export interface GroupComicItem {
  id: string;
  filename: string;
  title: string;
  pageCount: number;
  fileSize: number;
  lastReadPage: number;
  totalReadTime: number;
  coverUrl: string;
  sortIndex: number;
  readingStatus: string;
  lastReadAt: string | null;
  type?: string; // "comic" | "novel"
}

export interface GroupSeriesItem {
  id: string;
  title: string;
  rootRelativePath: string;
  coverComicId: string;
  coverUrl: string;
  sortIndex: number;
  comics: GroupComicItem[];
}

export interface ComicGroupDetail {
  id: number;
  name: string;
  coverUrl: string;
  sortOrder: number;
  shelfSeries: boolean;
  shelfSortMode: "custom" | "publication" | "volume";
  author: string;
  description: string;
  tags: string;
  year: number | null;
  publisher: string;
  language: string;
  genre: string;
  status: string;
  createdAt: string;
  updatedAt: string;
  comicCount: number;
  seriesList?: GroupSeriesItem[];
  comics: GroupComicItem[];
}

export interface AutoDetectGroup {
  name: string;
  comicIds: string[];
  titles: string[];
  reason?: string;  // AI 分析理由
  source?: "local" | "ai"; // 检测来源
}
