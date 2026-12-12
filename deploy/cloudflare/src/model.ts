export const CHUNK_SIZE = 1024 * 1024;
export const MAX_BOOK_SIZE = 64 * CHUNK_SIZE;
export const MAX_LIBRARY_SIZE = 900 * CHUNK_SIZE;
export const FORMATS = ["cbz", "zip", "epub", "txt"] as const;
export type Format = (typeof FORMATS)[number];

export type Book = {
  id: string;
  filename: string;
  format: Format;
  title: string;
  author: string;
  size: number;
  page: number;
  created_at: number;
};

export interface Shelf {
  books: Book[];
  bytes: number;
  limit: number;
}
