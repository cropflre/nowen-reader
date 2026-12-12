import { apiPath } from "@/lib/base-path";
import type { ApiCategory, ApiComic } from "@/hooks/useComicTypes";
import type { ServerUserBookmark, ServerUserHighlight } from "@/api/readerAssets";

type Entry = {
  id: number; type: "comic" | "novel"; title: string; originalTitle: string; aliases: string[];
  author: string; publisher: string; published: string; description: string; genres: string[]; score: number;
};
type ShowcaseBook = ApiComic & { aliases: string[] };
type PersonalBook = Partial<Pick<ApiComic, "rating" | "lastReadPage" | "lastReadAt" | "lastReadPositionRatio" | "readingStatus" | "isFavorite">> & {
  bookmarks?: ServerUserBookmark[];
  highlights?: ServerUserHighlight[];
};
type Profile = { books: Record<string, PersonalBook>; preferences: Record<string, Record<string, unknown>> };

const storageKey = "nowen:showcase:reader:v1";
const colors = ["#8fb8ee", "#c19be4", "#7fbca3", "#d7af7c"];
const panels = ["shadow", "wanderer", "northwind", "ember", "afterglow", "apothecary", "winter"];
const prose = [
  "晨光穿过窗沿，落在那张泛黄的地图上。她把最后一封信放进包里，推开木门。远处的山林被薄雾笼罩，只有河水还在缓缓流动。",
  "她在桥边停了一会儿，想起昨晚听见的故事。旅人说，答案往往在一次次出发的路上。她决定沿着河岸走，去看看河流转弯的地方。",
  "太阳慢慢升起，村庄里传来了开门的声音。新的旅途就这样开始。路旁的灯还亮着，风从街角吹过，带来烘烤面包的香气。",
];

function loadProfile(): Profile {
  try {
    const saved = JSON.parse(localStorage.getItem(storageKey) || "null");
    if (saved?.books && saved?.preferences) return saved;
    const old = JSON.parse(localStorage.getItem("nowen:cloudflare-showcase:v1") || "{}");
    const books: Record<string, PersonalBook> = {};
    for (const [id, state] of Object.entries(old as Record<string, { page?: number; favorite?: boolean }>)) {
      if (!/^bgm-\d+$/.test(id)) continue;
      books[id] = { isFavorite: state.favorite, ...(typeof state.page === "number" ? {
        lastReadPage: state.page, lastReadAt: new Date().toISOString(), readingStatus: "reading",
      } : {}) };
    }
    return { books, preferences: {} };
  } catch {
    return { books: {}, preferences: {} };
  }
}

function makeBooks(entries: Entry[]) {
  const tags = Array.from(new Set(entries.flatMap(({ genres }) => genres))).sort();
  const categories = tags.map((name, index): ApiCategory => ({
    id: index + 1, name, slug: `demo-${index + 1}`, icon: "tag",
    count: entries.filter(({ genres }) => genres.includes(name)).length,
  }));
  const byName = new Map(categories.map((category) => [category.name, category]));
  const now = Date.now();
  const books = entries.map((entry, index): ShowcaseBook => {
    const { genres, type, published, score, originalTitle, aliases, title, author, publisher, description } = entry;
    const format = type === "comic" ? "cbz" : "epub";
    const reading = index < 10;
    return {
      id: `bgm-${entry.id}`, title, aliases: [originalTitle, ...aliases], author, publisher,
      year: Number(published.slice(0, 4)) || null, description, language: "",
      genre: genres[0] || "", metadataSource: "bangumi",
      externalRating: score, externalRatingMax: 10, externalRatingSource: "bangumi",
      type, libraryId: type, filename: `${title}.${format}`, format, pageCount: 8, fileSize: 0,
      coverUrl: `/covers/${entry.id}.webp`, coverAspectRatio: 2 / 3,
      tags: genres.map((name, i) => ({ name, color: colors[i % colors.length] })),
      categories: genres.flatMap((name) => byName.get(name) || []),
      addedAt: new Date(now - index * 3600_000).toISOString(),
      lastReadAt: reading ? new Date(now - index * 3600_000).toISOString() : null,
      lastReadPage: reading ? index % 5 : 0, readingStatus: reading ? "reading" : "unread",
      isFavorite: index < 2, sortOrder: index, totalReadTime: 0, rating: null,
      canManage: false, canDownload: false,
    };
  });
  return { books, tags, categories };
}

const normalize = (value: string) => value.trim().normalize("NFKC").toLocaleLowerCase();
const list = (params: URLSearchParams, key: string) => params.get(key)?.split(",").map((value) => value.trim()).filter(Boolean) ?? [];
function selectBooks(books: ShowcaseBook[], params: URLSearchParams) {
  const query = normalize(params.get("search") || "");
  const tags = list(params, "tags");
  const libraries = list(params, "libraryIds");
  const contentType = params.get("contentType");
  const category = params.get("category");
  const status = params.get("readingStatus");
  const filtered = books.filter((book) =>
    (!contentType || contentType === "all" || book.type === contentType) &&
    (!libraries.length || libraries.includes(book.libraryId!)) &&
    (!params.has("favorites") || params.get("favorites") !== "true" || book.isFavorite) &&
    (!category || book.categories.some(({ slug }) => slug === category)) &&
    (!status || status === "all" || book.readingStatus === status) &&
    (params.get("uncategorized") !== "true" || !book.categories.length) &&
    (params.get("untagged") !== "true" || !book.tags.length) &&
    tags.every((tag) => book.tags.some(({ name }) => name === tag)) &&
    (!query || normalize([book.title, book.author, book.publisher, ...book.aliases, ...book.tags.map(({ name }) => name)].join(" ")).includes(query)),
  );
  const order = params.get("sortOrder") === "asc" ? 1 : -1;
  const sortBy = params.get("sortBy");
  if (sortBy === "random") {
    for (let i = filtered.length - 1; i > 0; i--) {
      const j = Math.floor(Math.random() * (i + 1));
      [filtered[i], filtered[j]] = [filtered[j], filtered[i]];
    }
  } else if (sortBy === "title" || sortBy === "filename") {
    filtered.sort((a, b) => order * a[sortBy].localeCompare(b[sortBy], "zh-CN", { numeric: true }));
  } else if (sortBy === "rating") {
    filtered.sort((a, b) => order * ((a.rating ?? 0) - (b.rating ?? 0)));
  } else if (sortBy === "addedAt" || sortBy === "lastReadAt") {
    filtered.sort((a, b) => order * (a[sortBy] || "").localeCompare(b[sortBy] || ""));
  }
  return filtered;
}

const empty = () => new Response(null, { status: 204 });
const blocked = () => Response.json({ error: "演示书库不开放此操作" }, { status: 403 });
const chapterTitle = (index: number) => `第 ${index + 1} 章 · 阅读示例`;
const recommendation = (book: ShowcaseBook) => ({
  ...book, reasons: book.tags.slice(0, 2).map(({ name }) => name), score: book.externalRating ?? 0,
});

function similarBooks(books: ShowcaseBook[], book: ShowcaseBook) {
  const tags = new Set(book.tags.map(({ name }) => name));
  return books.filter((item) => item.id !== book.id && item.type === book.type)
    .map((item) => ({ item, overlap: item.tags.filter(({ name }) => tags.has(name)).length }))
    .filter(({ overlap }) => overlap > 0)
    .sort((a, b) => b.overlap - a.overlap || (b.item.externalRating ?? 0) - (a.item.externalRating ?? 0))
    .map(({ item }) => recommendation(item));
}

export function installShowcase() {
  const realFetch = window.fetch.bind(window);
  const profile = loadProfile();
  let catalog: Promise<ReturnType<typeof makeBooks>> | undefined;
  const load = () => catalog ??= realFetch("/showcase-assets/catalog.json").then(async (response) => {
    if (!response.ok) throw new Error("演示书库加载失败");
    return makeBooks(await response.json() as Entry[]);
  });
  const personal = (id: string) => profile.books[id] ??= {};
  const persist = () => {
    try { localStorage.setItem(storageKey, JSON.stringify(profile)); } catch { /* Browser storage is optional. */ }
  };
  const json = Response.json;

  window.fetch = async (input, init) => {
    const raw = input instanceof Request ? input.url : input;
    const url = new URL(raw, window.location.href);
    const endpoint = url.pathname;
    const method = (init?.method || (input instanceof Request ? input.method : "GET")).toUpperCase();
    if (url.origin !== window.location.origin || !endpoint.startsWith(apiPath("")) ||
        endpoint.startsWith(apiPath("auth/")) || endpoint === apiPath("site-settings/icon")) {
      return realFetch(input, init);
    }

    const readBody = async (): Promise<Record<string, unknown>> => {
      try {
        const value = typeof init?.body === "string" ? JSON.parse(init.body)
          : input instanceof Request ? await input.clone().json() : {};
        return value && typeof value === "object" && !Array.isArray(value) ? value : {};
      } catch { return {}; }
    };

    if (endpoint === apiPath("site-settings")) return method === "GET"
      ? json({ siteName: "Nowen Reader", siteIcon: "", scraperEnabled: false }) : blocked();
    if (endpoint === apiPath("health")) return json({
      status: "ok", version: "Demo", uptime: "0s",
      runtime: { go: "demo", os: "Cloudflare", arch: "Workers", cpus: 0, memoryMB: 0, goroutines: 0 },
    });
    if (endpoint === apiPath("user/reader-preferences")) {
      if (method === "PUT") {
        const { scope, prefs } = await readBody();
        if (typeof scope === "string" && prefs && typeof prefs === "object") {
          profile.preferences[scope] = prefs as Record<string, unknown>;
          persist();
        }
        return empty();
      }
      return json({
        globalComic: profile.preferences["global-comic"] || {}, globalNovel: profile.preferences["global-novel"] || {},
        seriesOverride: null, comicOverride: null, resolvedComic: profile.preferences["global-comic"] || {},
      });
    }
    if (method === "GET" && [apiPath("ai/status"), apiPath("tts/status")].includes(endpoint)) return json({ enabled: false, configured: false });
    if (method === "GET" && [apiPath("goals"), apiPath("translate/engines")].includes(endpoint)) return json([]);
    if (method === "GET" && endpoint === apiPath("groups/comic-map")) return json({ map: {} });
    if (method === "GET" && endpoint === apiPath("groups")) return json({ groups: [] });
    if (method === "GET" && endpoint === apiPath("stats/enhanced")) return json({
      totalReadTime: 0, totalSessions: 0, totalComicsRead: 0, todayReadTime: 0, weekReadTime: 0,
      currentStreak: 0, longestStreak: 0, avgPagesPerHour: 0, recentSessions: [], dailyStats: [], monthlyStats: [], genreStats: [],
    });
    if (endpoint.startsWith(apiPath("stats/session")) || endpoint.startsWith(apiPath("reading/"))) {
      return method === "POST" ? json({ sessionId: crypto.randomUUID() }) : empty();
    }

    try {
      const data = await load();
      const current = data.books.map((book) => ({ ...book, ...profile.books[book.id] }));
      if (method === "GET" && endpoint === apiPath("tags")) return json({
        tags: data.tags.map((name) => ({ name, count: current.filter((book) => book.tags.some((tag) => tag.name === name)).length })),
      });
      if (method === "GET" && endpoint === apiPath("categories")) return json({ categories: data.categories });
      if (method === "GET" && endpoint === apiPath("libraries/accessible")) return json({
        libraries: (["comic", "novel"] as const).map((type) => {
          const count = current.filter((book) => book.type === type).length;
          return { id: type, name: type === "comic" ? "漫画书库" : "小说书库", type, comicCount: count, shelfCount: count, enabled: true };
        }),
      });
      const requestedLimit = Number.parseInt(url.searchParams.get("limit") || "", 10);
      const limit = Math.max(1, Math.min(50, requestedLimit || 30));
      if (method === "GET" && endpoint === apiPath("recommendations")) {
        const params = new URLSearchParams(url.searchParams);
        if (params.get("shuffle") === "true") params.set("sortBy", "random");
        return json({ recommendations: selectBooks(current, params).slice(0, limit).map(recommendation) });
      }
      if (method === "GET" && endpoint.startsWith(apiPath("recommendations/similar/"))) {
        const book = current.find(({ id }) => endpoint === apiPath(`recommendations/similar/${id}`));
        return json({ similar: book ? similarBooks(current, book).slice(0, limit) : [] });
      }
      if (method === "GET" && endpoint === apiPath("comics")) {
        const matches = selectBooks(current, url.searchParams);
        const pageSize = Math.max(1, Math.min(200, Number.parseInt(url.searchParams.get("pageSize") || "", 10) || 24));
        const totalPages = Math.ceil(matches.length / pageSize);
        const page = Math.max(1, Math.min(totalPages, Number.parseInt(url.searchParams.get("page") || "", 10) || 1));
        return json({ comics: matches.slice((page - 1) * pageSize, page * pageSize), total: matches.length, page, pageSize, totalPages });
      }
      const match = /^\/api\/comics\/(bgm-\d+)(?:\/([^/]+))?(?:\/([^/]+))?$/.exec(endpoint);
      const book = match && current.find(({ id }) => id === match[1]);
      if (!match || !book) return method === "GET" ? json({ error: "演示接口未开放" }, { status: 404 }) : blocked();
      const [, id, action, arg] = match;
      const novel = book.type === "novel";
      const page = Number(arg);
      if (method === "GET") {
        if (!action) return json(book);
        if (action === "thumbnail") return realFetch(book.coverUrl, init);
        if (action === "pages") return json({
          comicId: id, title: book.title, totalPages: book.pageCount, isNovel: novel, isPdf: false,
          pages: Array.from({ length: book.pageCount }, (_, index) => ({
            index, name: chapterTitle(index), title: chapterTitle(index),
            url: novel ? apiPath(`comics/${id}/chapter/${index}`) : index === 0 ? book.coverUrl : `/showcase-assets/${panels[(index - 1) % panels.length]}.jpg`,
          })),
        });
        if (action === "chapter" && novel && Number.isInteger(page) && page >= 0 && page < book.pageCount) {
          const text = [...prose.slice(page % prose.length), ...prose.slice(0, page % prose.length)];
          return json({ title: chapterTitle(page), mimeType: "text/plain", content: ["这是一段用于体验排版和阅读操作的示例正文。", ...text, ...text].join("\n\n") });
        }
        if (action === "bookmarks") return json({ bookmarks: personal(id).bookmarks || [] });
        if (action === "highlights") return json({ highlights: personal(id).highlights || [] });
        if (action === "tags-with-source") return json({ tags: book.tags });
        if (action === "embedded-images") return json({ images: [] });
        if (action === "related") return json({ comics: current.filter((item) => item.id !== id && item.type === book.type && item.genre === book.genre).slice(0, 8) });
        if (action === "search") return json({ results: [], total: 0 });
      }
      if (method === "PUT") {
        if (action === "favorite") {
          const isFavorite = !book.isFavorite;
          personal(id).isFavorite = isFavorite;
          persist();
          return json({ isFavorite });
        }
        if (action === "progress" || action === "rating" || action === "reading-status") {
          const body = await readBody();
          const state = personal(id);
          if (action === "progress" && typeof body.page === "number" && Number.isInteger(body.page)) {
            state.lastReadPage = Math.min(book.pageCount - 1, Math.max(0, body.page));
            state.lastReadAt = new Date().toISOString();
            state.lastReadPositionRatio = typeof body.positionRatio === "number" ? Math.max(0, Math.min(1, body.positionRatio)) : 0;
            state.readingStatus = "reading";
          }
          if (action === "rating" && (typeof body.rating === "number" || body.rating === null)) state.rating = body.rating;
          if (action === "reading-status" && typeof body.status === "string") state.readingStatus = body.status;
          persist();
          return empty();
        }
      }
      if ((action === "bookmarks" || action === "highlights") && ["POST", "PUT", "DELETE"].includes(method)) {
        const key = action === "bookmarks" ? "bookmark" : "highlight";
        const state = personal(id);
        const records = (state[action] || []) as (ServerUserBookmark | ServerUserHighlight)[];
        if (method === "DELETE" && arg) {
          Object.assign(state, { [action]: records.filter((item) => item.id !== arg) });
          persist();
          return empty();
        }
        if (arg && method === "POST") return blocked();
        const body = await readBody();
        const recordId = arg || (typeof body.id === "string" ? body.id : crypto.randomUUID());
        const previous = records.find((item) => item.id === recordId);
        const record = { ...previous, ...body, id: recordId, comicId: id, createdAt: previous?.createdAt || Date.now(), updatedAt: Date.now() };
        Object.assign(state, { [action]: [...records.filter((item) => item.id !== recordId), record] });
        persist();
        return json({ [key]: record });
      }
      return method === "GET" ? json({ error: "演示接口未开放" }, { status: 404 }) : blocked();
    } catch {
      return json({ error: "演示书库暂时无法加载" }, { status: 503 });
    }
  };
}
