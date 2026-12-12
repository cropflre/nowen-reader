export const MiB = 1024 * 1024;
export const CHUNK_SIZE = MiB;
export const MAX_BOOK_SIZE = 64 * MiB;
// Reserve space in the 5 GB account-wide SQLite allowance for indexes and other projects.
export const MAX_LIBRARY_SIZE = 3_800 * MiB;
export const FORMATS = ["cbz", "zip", "epub", "txt", "pdf", "html", "htm"] as const;
export type Format = (typeof FORMATS)[number];
export type Account = { username: string; role: "admin" | "member" | "demo" };
export type Bookmark = { page: number; label: string };

export type Book = {
  id: string;
  filename: string;
  format: Format;
  title: string;
  author: string;
  collection: string;
  size: number;
  page: number;
  favorite: number;
  created_at: number;
  cover?: string;
  description?: string;
  originalTitle?: string;
  publisher?: string;
  published?: string;
  rank?: number;
  score?: number;
  source?: string;
  type?: "comic" | "novel";
};

export interface Shelf {
  books: Book[];
  bytes: number;
  limit: number;
}
