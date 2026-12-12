import { BookOpen, LogIn } from "lucide-react";
import { useEffect, useState } from "react";
import { createRoot } from "react-dom/client";
import { apiPath } from "@/lib/base-path";
import catalog from "./catalog.json";
import { Dashboard } from "./main";
import type { PreviewBook } from "./library-data";

const now = Date.now();
const accents = ["#77a6d4", "#c6a075", "#8dbcad", "#af95c8"];

const books: PreviewBook[] = catalog.map((entry, index) => {
  const novel = entry.type === "novel";
  const library = novel ? "小说书库" : "漫画书库";
  const filename = `${entry.title}.${novel ? "epub" : "cbz"}`;
  const pageCount = novel ? 32 + index % 17 : 76 + index % 31;
  const reading = index < 8;
  const finished = index >= 12 && index < 18;
  const lastReadPage = finished ? pageCount - 1 : reading ? Math.round(pageCount * (index + 3) / 14) : 0;
  const accent = accents[index % accents.length];

  return {
    ...entry,
    id: `bgm-${entry.id}`,
    filename,
    pageCount,
    fileSize: 0,
    addedAt: new Date(now - index * 3600_000).toISOString(),
    lastReadPage,
    lastReadAt: reading || finished ? new Date(now - (index + 1) * 1800_000).toISOString() : null,
    readingStatus: finished ? "finished" : reading ? "reading" : "",
    isFavorite: index === 0 || index === 1,
    rating: null,
    coverUrl: `/covers/${entry.id}.webp`,
    coverAspectRatio: 2 / 3,
    sortOrder: index,
    totalReadTime: 0,
    tags: entry.genres.map((name) => ({ name, color: accent })),
    categories: [{ id: novel ? 2 : 1, name: library, slug: entry.type, icon: "book" }],
    year: Number(entry.published.slice(0, 4)),
    language: "",
    genre: entry.genres[0] || "",
    metadataSource: "bangumi",
    sourceUrl: `https://bgm.tv/subject/${entry.id}`,
    externalRating: entry.score,
    externalRatingMax: 10,
    externalRatingSource: "bangumi",
    accent,
    library,
  };
});

type Account = { username: string };

async function requestAccount(method: "GET" | "POST" | "DELETE", signal?: AbortSignal): Promise<Account | null> {
  const response = await fetch(apiPath("/demo/session"), { method, signal, cache: "no-store" });
  if (!response.ok) throw new Error("无法连接演示书库，请重试。");
  const { account } = await response.json() as { account: Account | null };
  return account;
}

function DemoApp() {
  const [account, setAccount] = useState<Account | null | undefined>();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  useEffect(() => {
    const abort = new AbortController();
    requestAccount("GET", abort.signal).then(setAccount, () => {
      if (!abort.signal.aborted) setError("无法加载 demo 账号，请重试。");
    });
    return () => abort.abort();
  }, []);

  async function changeSession(method: "GET" | "POST" | "DELETE") {
    setBusy(true);
    setError("");
    try {
      setAccount(await requestAccount(method));
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : "操作失败，请重试。");
    } finally {
      setBusy(false);
    }
  }

  if (account) {
    return <>
      <Dashboard seed={books} catalog account={{ username: account.username, busy, signOut: () => void changeSession("DELETE") }} />
      {error && <p className="catalog-session-error" role="alert">{error}</p>}
    </>;
  }

  const loading = account === undefined;
  return <main className="catalog-gate">
    <section className="catalog-login">
      <div className="catalog-login-brand"><BookOpen size={22} aria-hidden="true" />弄文阅读</div>
      <h1>{loading ? "演示书库" : "登录弄文阅读"}</h1>
      {error && <p className="catalog-login-error" role="alert">{error}</p>}
      {loading && !error ? <p role="status">正在加载 demo 账号…</p> : loading ?
        <button className="secondary-button" onClick={() => void changeSession("GET")} disabled={busy}>重新连接</button> :
        <>
          <p>用 demo 账号浏览演示书库，体验搜索、收藏和阅读。</p>
          <button className="primary-button" onClick={() => void changeSession("POST")} disabled={busy}><LogIn size={17} />{busy ? "正在登录…" : "以 demo 身份登录"}</button>
        </>}
    </section>
  </main>;
}

const root = createRoot(document.getElementById("shelf-preview-root")!);
root.render(<DemoApp />);
import.meta.hot?.dispose(() => root.unmount());
