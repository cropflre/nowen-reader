import type { Book, Bookmark, Shelf } from "./model";
import type { ReaderPage } from "./book-reader";

type DemoBookState = { page?: number; favorite?: boolean; bookmarks?: Bookmark[] };
const key = "nowen:cloudflare-showcase:v1";

function state(): Record<string, DemoBookState> {
  try {
    const current = localStorage.getItem(key);
    if (current) return JSON.parse(current) || {};
    const older = JSON.parse(localStorage.getItem("nowen:reader-demo:v1") || "{}");
    const legacy: Record<string, DemoBookState> = {};
    if (Array.isArray(older?.favorites)) {
      for (const id of older.favorites) if (typeof id === "string" && /^bgm-\d+$/.test(id)) legacy[id] = { favorite: true };
    }
    return legacy;
  } catch {
    return {};
  }
}

export function saveDemoBook(id: string, patch: DemoBookState) {
  const items = state();
  items[id] = { ...items[id], ...patch };
  try { localStorage.setItem(key, JSON.stringify(items)); } catch { /* Storage is optional for the demo. */ }
}

export function demoBookmarks(id: string): Bookmark[] {
  const bookmarks = state()[id]?.bookmarks;
  return Array.isArray(bookmarks) ? bookmarks : [];
}

export async function loadDemoShelf(): Promise<Shelf> {
  const response = await fetch("/showcase/catalog.json");
  if (!response.ok) throw new Error("无法加载演示书库，请重试");
  const records: Book[] = await response.json();
  const saved = state();
  return {
    books: records.map((book) => ({ ...book, page: saved[book.id]?.page ?? book.page, favorite: Number(saved[book.id]?.favorite ?? book.favorite) })),
    bytes: 0,
    limit: 0,
  };
}

export function demoPages(book: Book): ReaderPage[] {
  if (book.type === "comic") {
    return [book.cover!, "/shelf-preview/shadow.jpg", "/shelf-preview/wanderer.jpg"].map((image) => ({ image }));
  }
  return [
    { label: "第一章 · 河谷的来信", text: "晨光穿过窗沿，落在那张泛黄的地图上。她把最后一封信放进包里，推开木门。远处的山林被薄雾笼罩，只有河水仍在缓缓流动。" },
    { label: "第二章 · 石桥", text: "她在桥边停了一会儿，想起昨晚听见的故事。旅人说，答案在一次次出发的路上。她决定先去看看河流转弯的地方。" },
    { label: "第三章 · 长路", text: "太阳慢慢升起，村庄里传来了开门的声音。她沿着河岸向北，听见远处有人唱起一支旧歌。" },
  ];
}
