import { Bookmark as BookmarkIcon, BookOpen, BookOpenText, ChevronLeft, ChevronRight, Download, Heart, Info, LibraryBig, LogOut, Pencil, Search, Trash2, Upload, Users, X } from "lucide-react";
import { lazy, Suspense, useEffect, useRef, useState, type FormEvent, type ReactNode } from "react";
import { createRoot } from "react-dom/client";
import { ApiError, bookDownloadUrl, deleteBookmark, deleteUser, downloadBook, listBookmarks, listUsers, loadSession, loadShelf, login, logout, putBookmark, removeBook, saveBook, setUser, uploadBook } from "./api";
import type { ReaderPage } from "./book-reader";
import { FORMATS, MAX_BOOK_SIZE, type Account, type Book, type Bookmark, type Shelf } from "./model";
import { demoBookmarks, demoPages, loadDemoShelf, saveDemoBook } from "./demo-library";
import "./style.css";

const PdfPage = lazy(async () => ({ default: (await import("./pdf-reader")).PdfPage }));
const perPage = 30;

const message = (error: unknown) => error instanceof Error ? error.message : "操作失败，请重试";
const size = (value: number) => value < 1024 * 1024
  ? `${Math.max(1, Math.ceil(value / 1024))} KiB`
  : `${(value / (1024 * 1024)).toFixed(1)} MiB`;

function Modal({ label, children, close, className = "" }: { label: string; children: ReactNode; close: () => void; className?: string }) {
  const dialog = useRef<HTMLDialogElement>(null);
  useEffect(() => {
    const current = dialog.current;
    current?.showModal();
    return () => current?.close();
  }, []);
  return <dialog ref={dialog} className={className} aria-label={label} onCancel={(event) => { event.preventDefault(); close(); }}>
    {children}
  </dialog>;
}

function Reader({ book, demo, close, progress, expired }: { book: Book; demo: boolean; close: () => void; progress: (page: number) => void; expired: () => void }) {
  const [pages, setPages] = useState<ReaderPage[]>([]);
  const [current, setCurrent] = useState(book.page);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [saving, setSaving] = useState(false);
  const [bookmarks, setBookmarks] = useState<Bookmark[]>([]);
  const [showBookmarks, setShowBookmarks] = useState(false);
  const scroll = useRef<HTMLDivElement>(null);
  const busy = useRef(false);
  useEffect(() => {
    const abort = new AbortController();
    let dispose = () => {};
    async function open() {
      try {
        let contents: ReaderPage[];
        if (demo) {
          contents = demoPages(book);
        } else {
          const file = await downloadBook(book.id, abort.signal);
          const bytes = new Uint8Array(await file.arrayBuffer());
          if (book.format === "pdf") {
            const { openPdf } = await import("./pdf-reader");
            if (abort.signal.aborted) return;
            const opened = await openPdf(bytes, abort.signal);
            contents = opened.pages;
            dispose = opened.dispose;
          } else {
            const module = await import("./book-reader");
            if (abort.signal.aborted) return;
            contents = module.readBook(book.format, bytes);
            dispose = () => module.releasePages(contents);
          }
        }
        if (abort.signal.aborted) {
          dispose();
          return;
        }
        if (!contents.length) throw new Error("书籍中没有可阅读的内容");
        setCurrent(Math.min(book.page, contents.length - 1));
        setPages(contents);
      } catch (reason) {
        if (!abort.signal.aborted) {
          if (reason instanceof ApiError && reason.status === 401) expired();
          else setError(message(reason));
        }
      } finally {
        if (!abort.signal.aborted) setLoading(false);
      }
    }
    void open();
    return () => { abort.abort(); dispose(); };
  }, [book.id, book.format, demo]);
  useEffect(() => {
    let active = true;
    const source = demo ? Promise.resolve(demoBookmarks(book.id)) : listBookmarks(book.id);
    void source.then((items) => { if (active) setBookmarks(items); }, (reason) => { if (active) handleReaderError(reason); });
    return () => { active = false; };
  }, [book.id, demo]);
  useEffect(() => { scroll.current?.scrollTo({ top: 0 }); }, [current]);

  function handleReaderError(reason: unknown) {
    if (reason instanceof ApiError && reason.status === 401) expired();
    else setError(message(reason));
  }

  async function toggleBookmark() {
    if (saving || !pages.length) return;
    setSaving(true);
    setError("");
    const existing = bookmarks.find((bookmark) => bookmark.page === current);
    const updated = existing
      ? bookmarks.filter((bookmark) => bookmark.page !== current)
      : [...bookmarks, { page: current, label: "" }].sort((a, b) => a.page - b.page);
    try {
      if (demo) saveDemoBook(book.id, { bookmarks: updated });
      else if (existing) await deleteBookmark(book.id, current);
      else await putBookmark(book.id, { page: current, label: "" });
      setBookmarks(updated);
    } catch (reason) {
      handleReaderError(reason);
    } finally {
      setSaving(false);
    }
  }

  async function turn(next: number) {
    if (busy.current || next < 0 || next >= pages.length || next === current) return;
    busy.current = true;
    setSaving(true);
    setError("");
    try {
      if (demo) saveDemoBook(book.id, { page: next });
      else await saveBook(book.id, { page: next });
      setCurrent(next);
      progress(next);
    } catch (reason) {
      handleReaderError(reason);
    } finally {
      busy.current = false;
      setSaving(false);
    }
  }

  const page = pages[current];
  return <Modal className="reader-dialog" label={`阅读 ${book.title}`} close={close}>
    <section className="reader-shell" onKeyDown={(event) => {
      if (event.key === "ArrowLeft" || event.key === "ArrowRight") {
        event.preventDefault();
        void turn(current + (event.key === "ArrowRight" ? 1 : -1));
      }
    }}>
      <header className="reader-header"><BookOpen size={19} /><strong>{book.title}{demo && <small> · 示例内容</small>}</strong>
        <button className="icon" aria-label="书签列表" aria-expanded={showBookmarks} onClick={() => setShowBookmarks(!showBookmarks)}><BookmarkIcon size={19} /></button>
        <button className="icon" autoFocus aria-label="关闭阅读器" onClick={close}><X size={22} /></button></header>
      {showBookmarks && <div className="bookmark-list" aria-label="书签">
        <button className="quiet" disabled={saving || !pages.length} onClick={() => void toggleBookmark()}>
          {bookmarks.some(({ page }) => page === current) ? "移除本页书签" : "添加本页书签"}
        </button>
        {bookmarks.length ? bookmarks.map(({ page, label }) => <button key={page} className="quiet" disabled={saving} onClick={() => void turn(page)}>{label || `第 ${page + 1} 页`}</button>) : <span className="muted">还没有书签</span>}
      </div>}
      <div ref={scroll} className={`reading-area${page && "image" in page ? " picture-area" : ""}`}>
        {loading && <p role="status" className="reading-notice">正在打开书籍…</p>}
        {error && <p role="alert" className="error reading-notice">{error}</p>}
        {page && ("image" in page
          ? <img src={page.image} alt={`第 ${current + 1} 页`} />
          : "pdf" in page ? <Suspense fallback={<p className="reading-notice">正在渲染 PDF…</p>}><PdfPage document={page.pdf} number={page.number} /></Suspense>
          : <article>{page.label && <h2>{page.label}</h2>}<div>{page.text}</div></article>)}
      </div>
      {pages.length > 0 && <footer className="reader-footer">
        <button className="quiet" aria-label="上一页" disabled={saving || current === 0} onClick={() => void turn(current - 1)}><ChevronLeft size={19} /> 上一页</button>
        <span>{current + 1} / {pages.length}</span>
        <button className="quiet" aria-label="下一页" disabled={saving || current === pages.length - 1} onClick={() => void turn(current + 1)}>下一页 <ChevronRight size={19} /></button>
      </footer>}
    </section>
  </Modal>;
}

function BookDetails({ book, editable, close, changed, expired }: { book: Book; editable: boolean; close: () => void; changed: () => Promise<void>; expired: () => void }) {
  const [title, setTitle] = useState(book.title);
  const [author, setAuthor] = useState(book.author);
  const [collection, setCollection] = useState(book.collection);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  async function update(action: "save" | "delete") {
    if (busy) return;
    if (action === "delete" && !window.confirm(`删除《${book.title}》及其阅读进度？`)) return;
    setBusy(true);
    setError("");
    try {
      if (action === "save") await saveBook(book.id, { title, author, collection });
      else await removeBook(book.id);
      await changed();
      close();
    } catch (reason) {
      if (reason instanceof ApiError && reason.status === 401) expired();
      else setError(message(reason));
    } finally {
      setBusy(false);
    }
  }

  return <Modal label="书籍资料" close={close} className="details-dialog">
    <div className="dialog-heading"><h2>书籍资料</h2><button className="icon" aria-label="关闭书籍资料" onClick={close}><X size={20} /></button></div>
    {editable ? <form onSubmit={(event) => { event.preventDefault(); void update("save"); }}>
      <label>书名<input value={title} onChange={(event) => setTitle(event.target.value)} required maxLength={160} /></label>
      <label>作者<input value={author} onChange={(event) => setAuthor(event.target.value)} maxLength={160} /></label>
      <label>分类<input value={collection} onChange={(event) => setCollection(event.target.value)} maxLength={40} /></label>
      <p className="muted">{book.filename} · {size(book.size)}</p>
      {error && <p className="error" role="alert">{error}</p>}
      <div className="detail-actions">
        <button className="danger" type="button" disabled={busy} onClick={() => void update("delete")}><Trash2 size={16} /> 删除</button>
        <button className="primary" disabled={busy}>保存</button>
      </div>
    </form> : <div className="book-details">
      {book.cover && <img className="detail-cover" src={book.cover} alt={`${book.title} 封面`} />}
      <h3>{book.title}</h3>
      {book.originalTitle && book.originalTitle !== book.title && <p className="muted">{book.originalTitle}</p>}
      <p>{[book.author, book.publisher, book.published, book.collection].filter(Boolean).join(" · ")}</p>
      {book.score && <p className="muted">Bangumi 总榜 #{book.rank} · {book.score} / 10</p>}
      {book.description && <p className="book-description">{book.description}</p>}
      {book.source && <a className="quiet" href={book.source} target="_blank" rel="noreferrer">查看 Bangumi 条目</a>}
    </div>}
  </Modal>;
}

function UsersDialog({ close, expired }: { close: () => void; expired: () => void }) {
  const [users, setUsers] = useState<{ username: string }[]>([]);
  const [name, setName] = useState("");
  const [password, setPassword] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const read = async () => setUsers(await listUsers());
  function report(reason: unknown) {
    if (reason instanceof ApiError && reason.status === 401) expired();
    else setError(message(reason));
  }
  useEffect(() => { void read().catch(report); }, []);

  async function update(event: FormEvent) {
    event.preventDefault();
    setBusy(true);
    setError("");
    try {
      await setUser(name.toLowerCase(), password);
      await read();
      setName("");
      setPassword("");
    } catch (reason) { report(reason); }
    finally { setBusy(false); }
  }

  async function remove(username: string) {
    if (!window.confirm(`删除 ${username} 及其个人阅读记录？`)) return;
    setBusy(true);
    setError("");
    try { await deleteUser(username); await read(); }
    catch (reason) { report(reason); }
    finally { setBusy(false); }
  }

  return <Modal label="用户管理" close={close} className="details-dialog">
    <div className="dialog-heading"><h2>用户管理</h2><button className="icon" aria-label="关闭用户管理" onClick={close}><X size={20} /></button></div>
    <form onSubmit={update}>
      <label>用户名<input value={name} onChange={(event) => setName(event.target.value)} pattern="[a-z0-9][a-z0-9_.-]{2,39}" required /></label>
      <label>密码<input type="password" autoComplete="new-password" value={password} onChange={(event) => setPassword(event.target.value)} required minLength={12} maxLength={1024} /></label>
      <button className="primary" disabled={busy}>创建账号或重设密码</button>
    </form>
    {error && <p className="error" role="alert">{error}</p>}
    <ul className="member-list">{users.map(({ username }) => <li key={username}><span>{username}</span>
      <button className="icon" aria-label={`删除 ${username}`} disabled={busy} onClick={() => void remove(username)}><Trash2 size={18} /></button>
    </li>)}</ul>
  </Modal>;
}

function App() {
  const [state, setState] = useState<"pending" | "setup" | "login" | "shelf" | "offline">("pending");
  const [shelf, setShelf] = useState<Shelf>({ books: [], bytes: 0, limit: 0 });
  const [query, setQuery] = useState("");
  const [username, setUsername] = useState("admin");
  const [password, setPassword] = useState("");
  const [account, setAccount] = useState<Account | null>(null);
  const [showcase, setShowcase] = useState(false);
  const [users, setUsers] = useState(false);
  const [filter, setFilter] = useState<"all" | "comic" | "novel" | "favorite">("all");
  const [category, setCategory] = useState("");
  const [page, setPage] = useState(1);
  const [busy, setBusy] = useState(false);
  const [upload, setUpload] = useState("");
  const [error, setError] = useState("");
  const [edit, setEdit] = useState<Book | null>(null);
  const [open, setOpen] = useState<Book | null>(null);
  const fileInput = useRef<HTMLInputElement>(null);
  const demo = account?.role === "demo";
  const admin = account?.role === "admin";
  const refresh = async (isDemo = demo) => setShelf(await (isDemo ? loadDemoShelf() : loadShelf()));

  function clearShelf() {
    setShelf({ books: [], bytes: 0, limit: 0 });
    setOpen(null);
    setEdit(null);
    setUsers(false);
    setAccount(null);
    setState("login");
  }

  function expired() {
    clearShelf();
    setError("登录已过期，请重新登录");
  }
  function handle(reason: unknown) {
    if (reason instanceof ApiError && reason.status === 401 && state === "shelf") expired();
    else setError(message(reason));
  }
  async function start() {
    setError("");
    setState("pending");
    try {
      const session = await loadSession();
      setShowcase(session.showcase);
      if (session.account) await refresh(session.account.role === "demo");
      setAccount(session.account);
      setState(!session.configured ? "setup" : session.account ? "shelf" : "login");
    } catch (reason) {
      setError(message(reason));
      setState("offline");
    }
  }
  useEffect(() => { void start(); }, []);
  useEffect(() => { setPage(1); }, [query, filter, category]);

  async function signIn(event: FormEvent) {
    event.preventDefault();
    setBusy(true);
    setError("");
    try {
      const response = await login(showcase ? "demo" : username, password);
      const result = await response.json() as { account: Account };
      setPassword("");
      await refresh(result.account.role === "demo");
      setAccount(result.account);
      setState("shelf");
    } catch (reason) {
      handle(reason);
    } finally {
      setBusy(false);
    }
  }

  async function signOut() {
    try {
      await logout();
      clearShelf();
      setQuery("");
      setFilter("all");
      setCategory("");
      setError("");
    } catch (reason) {
      handle(reason);
    }
  }

  async function addFiles(files: File[]) {
    if (!files.length || upload) return;
    setError("");
    const failures = [];
    for (const file of files) {
      setUpload(`${file.name} · 0%`);
      try {
        await uploadBook(file, (progress) => setUpload(`${file.name} · ${Math.round(progress * 100)}%`));
      } catch (reason) {
        if (reason instanceof ApiError && reason.status === 401) {
          expired();
          setUpload("");
          return;
        }
        failures.push(`${file.name} · ${message(reason)}`);
      }
    }
    try {
      await refresh();
      if (failures.length) setError(failures.join("\n"));
    } catch (reason) {
      handle(reason);
    } finally {
      setUpload("");
    }
  }

  async function favorite(book: Book) {
    const favorite = !book.favorite;
    try {
      if (demo) saveDemoBook(book.id, { favorite });
      else await saveBook(book.id, { favorite });
      setShelf((previous) => ({ ...previous, books: previous.books.map((item) => item.id === book.id ? { ...item, favorite: Number(favorite) } : item) }));
    } catch (reason) { handle(reason); }
  }

  const type = (book: Book) => book.type ?? (["cbz", "zip", "pdf"].includes(book.format) ? "comic" : "novel");
  const term = query.trim().normalize("NFKC").toLocaleLowerCase();
  const categories = Array.from(new Set(shelf.books.map((book) => book.collection).filter(Boolean))).sort();
  const books = shelf.books.filter((book) => (
    (filter === "all" || (filter === "favorite" ? Boolean(book.favorite) : type(book) === filter)) &&
    (!category || category === book.collection) &&
    [book.title, book.author, book.filename, book.originalTitle, book.publisher, book.collection].join(" ").normalize("NFKC").toLocaleLowerCase().includes(term)
  ));
  const pageCount = Math.max(1, Math.ceil(books.length / perPage));
  const activePage = Math.min(page, pageCount);

  return <>
    <header className="topbar"><a className="brand" href="/"><LibraryBig size={23} /><span>弄文阅读</span></a>
      {account && <div className="account-actions"><span>{account.username}</span>
        {admin && <button className="quiet" aria-label="用户管理" onClick={() => setUsers(true)}><Users size={17} /> <span>用户管理</span></button>}
        <button className="quiet" aria-label="退出登录" onClick={() => void signOut()}><LogOut size={17} /> <span>退出</span></button>
      </div>}
    </header>
    {state !== "shelf" ? <main className="gate">
      {state === "login" ? <form className="setup-card" onSubmit={signIn}>
        <BookOpenText size={28} /><h1>{showcase ? "登录弄文阅读" : "登录私人书库"}</h1>
        {showcase ? <p>用 demo 账号浏览演示书库，体验搜索、收藏和阅读。</p> : <>
          <label>用户名<input autoComplete="username" value={username} onChange={(event) => setUsername(event.target.value)} required maxLength={40} /></label>
          <label>密码<input type="password" autoComplete="current-password" value={password} onChange={(event) => setPassword(event.target.value)} required maxLength={1024} /></label>
        </>}
        {error && <p className="error" role="alert">{error}</p>}
        <button className="primary" disabled={busy}>{busy ? "正在登录…" : showcase ? "以 demo 身份登录" : "登录"}</button>
      </form> : <div className="setup-card"><BookOpenText size={28} />
        <h1>{state === "pending" ? "正在连接书库…" : state === "setup" ? "配置私人书库" : "暂时无法连接书库"}</h1>
        {state === "setup" && <p>在 Cloudflare 的 Worker 设置中添加名为 <code>ADMIN_PASSWORD</code> 的 Secret，密码至少 12 位。部署生效后，刷新本页，以 admin 登录。</p>}
        {error && <p className="error" role="alert">{error}</p>}
        {state !== "pending" && <button className="quiet" onClick={() => void start()}>重新检查</button>}
      </div>}
    </main> : <main className={`shelf${demo ? " demo-shelf" : ""}`}>
      <div className="shelf-heading">
        <div><h1>{demo ? "演示书库" : "我的书库"}</h1><p className="muted">{shelf.books.length} 本
          {demo ? " · 封面和条目资料来自 Bangumi" : ` · 已用 ${shelf.bytes ? size(shelf.bytes) : "0 MiB"} / ${size(shelf.limit)}`}</p></div>
        {admin && <><input ref={fileInput} type="file" accept={FORMATS.map((format) => "." + format).join(",")} multiple hidden
          onChange={(event) => { const files = Array.from(event.target.files || []); event.target.value = ""; void addFiles(files); }} />
          <button className="primary" disabled={Boolean(upload)} onClick={() => fileInput.current?.click()}><Upload size={18} /> 上传书籍</button></>}
        {demo && <a className="quiet deploy-link" href="https://github.com/cropflre/nowen-reader#cloudflare-workers-一键部署" target="_blank" rel="noreferrer">部署自己的书库</a>}
      </div>
      <div className="shelf-tools"><label className="search"><Search size={18} /><input aria-label="搜索书籍" placeholder="搜索书名、作者或文件名" value={query} onChange={(event) => setQuery(event.target.value)} /></label>
        {categories.length > 0 && <select aria-label="书籍分类" value={category} onChange={(event) => setCategory(event.target.value)}><option value="">全部分类</option>{categories.map((item) => <option key={item}>{item}</option>)}</select>}
      </div>
      <div className="shelf-filters" aria-label="书库筛选">{([["all", "全部"], ["comic", "漫画"], ["novel", "小说"], ["favorite", "收藏"]] as const).map(([value, label]) => (
        <button key={value} className="quiet" aria-pressed={filter === value} onClick={() => setFilter(value)}>
          {label} {shelf.books.filter((book) => value === "all" || (value === "favorite" ? book.favorite : type(book) === value)).length}
        </button>
      ))}</div>
      {upload && <p className="upload-status" role="status">正在上传 {upload}</p>}
      {error && <p className="error" role="alert">{error}</p>}
      {books.length ? <section className="book-grid" aria-label="书籍">
        {books.slice((activePage - 1) * perPage, activePage * perPage).map((book) => <article key={book.id} className="book">
          <button className="book-main" onClick={() => setOpen(book)} aria-label={`阅读 ${book.title}`}>
            {book.cover ? <img className="catalog-cover" src={book.cover} alt="" loading="lazy" /> : <div className={`book-cover format-${book.format}`}><BookOpen size={32} /><span>{book.format.toUpperCase()}</span></div>}
            <h2 title={book.title}>{book.title}</h2><p>{book.author || size(book.size)}</p>
          </button>
          <div className="book-actions">
            <button className="icon" aria-label={`${book.favorite ? "取消收藏" : "收藏"} ${book.title}`} aria-pressed={Boolean(book.favorite)} onClick={() => void favorite(book)}>
              <Heart size={18} fill={book.favorite ? "currentColor" : "none"} />
            </button>
            {!demo && <a className="icon" href={bookDownloadUrl(book.id)} aria-label={`下载 ${book.title}`} title="下载原文件"><Download size={18} /></a>}
            <button className="icon" onClick={() => setEdit(book)} aria-label={`${admin ? "编辑" : "详情"} ${book.title}`} title={admin ? "编辑书籍资料" : "查看书籍资料"}>{admin ? <Pencil size={17} /> : <Info size={18} />}</button>
            {book.page > 0 && <span>第 {book.page + 1} 页</span>}
          </div>
        </article>)}
      </section> : <section className="empty"><BookOpen size={34} /><h2>{query || filter !== "all" || category ? "没有匹配的书籍" : "书库还没有书"}</h2>
        {!query && filter === "all" && admin && <p>上传 CBZ、ZIP、EPUB、TXT、PDF 或 HTML 文件。每本最多 {Math.round(MAX_BOOK_SIZE / (1024 * 1024))} MiB。</p>}
      </section>}
      {pageCount > 1 && <nav className="pagination" aria-label="书库分页">
        <button className="quiet" disabled={activePage === 1} onClick={() => { setPage(activePage - 1); window.scrollTo(0, 0); }}>上一页</button>
        <span>{activePage} / {pageCount}</span>
        <button className="quiet" disabled={activePage === pageCount} onClick={() => { setPage(activePage + 1); window.scrollTo(0, 0); }}>下一页</button>
      </nav>}
      {demo && <footer className="demo-footer"><a href="https://bgm.tv/about/copyright" target="_blank" rel="noreferrer">条目、简介与封面由 Bangumi 提供 · CC BY-SA</a></footer>}
    </main>}
    {open && <Reader book={open} demo={demo} close={() => setOpen(null)} expired={expired} progress={(page) => setShelf((previous) => ({
      ...previous, books: previous.books.map((book) => book.id === open.id ? { ...book, page } : book),
    }))} />}
    {edit && <BookDetails book={edit} editable={admin} close={() => setEdit(null)} changed={refresh} expired={expired} />}
    {users && admin && <UsersDialog close={() => setUsers(false)} expired={expired} />}
  </>;
}

createRoot(document.getElementById("root")!).render(<App />);
