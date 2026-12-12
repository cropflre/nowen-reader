import { BookOpen, BookOpenText, ChevronLeft, ChevronRight, Download, LibraryBig, LogOut, Pencil, Search, Trash2, Upload, X } from "lucide-react";
import { useEffect, useRef, useState, type FormEvent, type ReactNode } from "react";
import { createRoot } from "react-dom/client";
import { ApiError, bookDownloadUrl, downloadBook, loadSession, loadShelf, login, logout, removeBook, saveBook, uploadBook } from "./api";
import type { ReaderPage } from "./book-reader";
import { FORMATS, MAX_BOOK_SIZE, type Book, type Shelf } from "./model";
import "./style.css";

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

function Reader({ book, close, progress, expired }: { book: Book; close: () => void; progress: (page: number) => void; expired: () => void }) {
  const [pages, setPages] = useState<ReaderPage[]>([]);
  const [current, setCurrent] = useState(book.page);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [saving, setSaving] = useState(false);
  const scroll = useRef<HTMLDivElement>(null);
  const busy = useRef(false);
  useEffect(() => {
    const abort = new AbortController();
    let dispose = () => {};
    async function open() {
      try {
        const [file, module] = await Promise.all([downloadBook(book.id, abort.signal), import("./book-reader")]);
        const contents = module.readBook(book.format, new Uint8Array(await file.arrayBuffer()));
        if (abort.signal.aborted) {
          module.releasePages(contents);
          return;
        }
        dispose = () => module.releasePages(contents);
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
  }, [book.id, book.format]);
  useEffect(() => { scroll.current?.scrollTo({ top: 0 }); }, [current]);

  async function turn(next: number) {
    if (busy.current || next < 0 || next >= pages.length || next === current) return;
    busy.current = true;
    setSaving(true);
    setError("");
    try {
      await saveBook(book.id, { page: next });
      setCurrent(next);
      progress(next);
    } catch (reason) {
      if (reason instanceof ApiError && reason.status === 401) expired();
      else setError(message(reason));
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
      <header className="reader-header"><BookOpen size={19} /><strong>{book.title}</strong><button className="icon" autoFocus aria-label="关闭阅读器" onClick={close}><X size={22} /></button></header>
      <div ref={scroll} className={`reading-area${page && "image" in page ? " picture-area" : ""}`}>
        {loading && <p role="status" className="reading-notice">正在打开书籍…</p>}
        {error && <p role="alert" className="error reading-notice">{error}</p>}
        {page && ("image" in page
          ? <img src={page.image} alt={`第 ${current + 1} 页`} />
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

function BookDetails({ book, close, changed, expired }: { book: Book; close: () => void; changed: () => Promise<void>; expired: () => void }) {
  const [title, setTitle] = useState(book.title);
  const [author, setAuthor] = useState(book.author);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  async function update(action: "save" | "delete") {
    if (busy) return;
    if (action === "delete" && !window.confirm(`删除《${book.title}》及其阅读进度？`)) return;
    setBusy(true);
    setError("");
    try {
      if (action === "save") await saveBook(book.id, { title, author });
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
    <form onSubmit={(event) => { event.preventDefault(); void update("save"); }}>
      <label>书名<input value={title} onChange={(event) => setTitle(event.target.value)} required maxLength={160} /></label>
      <label>作者<input value={author} onChange={(event) => setAuthor(event.target.value)} maxLength={160} /></label>
      <p className="muted">{book.filename} · {size(book.size)}</p>
      {error && <p className="error" role="alert">{error}</p>}
      <div className="detail-actions">
        <button className="danger" type="button" disabled={busy} onClick={() => void update("delete")}><Trash2 size={16} /> 删除</button>
        <button className="primary" disabled={busy}>保存</button>
      </div>
    </form>
  </Modal>;
}

function App() {
  const [state, setState] = useState<"pending" | "setup" | "login" | "shelf" | "offline">("pending");
  const [shelf, setShelf] = useState<Shelf>({ books: [], bytes: 0, limit: 0 });
  const [query, setQuery] = useState("");
  const [password, setPassword] = useState("");
  const [busy, setBusy] = useState(false);
  const [upload, setUpload] = useState("");
  const [error, setError] = useState("");
  const [edit, setEdit] = useState<Book | null>(null);
  const [open, setOpen] = useState<Book | null>(null);
  const fileInput = useRef<HTMLInputElement>(null);
  const refresh = async () => setShelf(await loadShelf());

  function expired() {
    setShelf({ books: [], bytes: 0, limit: 0 });
    setOpen(null);
    setEdit(null);
    setState("login");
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
      if (session.authenticated) await refresh();
      setState(!session.configured ? "setup" : session.authenticated ? "shelf" : "login");
    } catch (reason) {
      setError(message(reason));
      setState("offline");
    }
  }
  useEffect(() => { void start(); }, []);

  async function signIn(event: FormEvent) {
    event.preventDefault();
    setBusy(true);
    setError("");
    try {
      await login(password);
      setPassword("");
      await refresh();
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
      setShelf({ books: [], bytes: 0, limit: 0 });
      setQuery("");
      setError("");
      setState("login");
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

  const term = query.trim().toLocaleLowerCase();
  const books = shelf.books.filter((book) => `${book.title} ${book.author} ${book.filename}`.toLocaleLowerCase().includes(term));
  return <>
    <header className="topbar"><a className="brand" href="/"><LibraryBig size={23} /><span>弄文阅读</span></a>
      {state === "shelf" && <button className="quiet" aria-label="退出登录" onClick={() => void signOut()}><LogOut size={17} /> 退出</button>}
    </header>
    {state !== "shelf" ? <main className="gate">
      {state === "login" ? <form className="setup-card" onSubmit={signIn}>
        <BookOpenText size={28} /><h1>登录私人书库</h1>
        <label>管理员密码<input type="password" autoComplete="current-password" value={password} onChange={(event) => setPassword(event.target.value)} required maxLength={1024} /></label>
        {error && <p className="error" role="alert">{error}</p>}
        <button className="primary" disabled={busy}>{busy ? "正在登录…" : "登录"}</button>
      </form> : <div className="setup-card"><BookOpenText size={28} />
        <h1>{state === "pending" ? "正在连接书库…" : state === "setup" ? "配置私人书库" : "暂时无法连接书库"}</h1>
        {state === "setup" && <p>在 Cloudflare 的 Worker 设置中添加名为 <code>ADMIN_PASSWORD</code> 的 Secret，密码至少 12 位。部署生效后，刷新本页登录。</p>}
        {error && <p className="error" role="alert">{error}</p>}
        {state !== "pending" && <button className="quiet" onClick={() => void start()}>重新检查</button>}
      </div>}
    </main> : <main className="shelf">
      <div className="shelf-heading">
        <div><h1>我的书库</h1><p className="muted">{shelf.books.length} 本 · 已用 {shelf.bytes ? size(shelf.bytes) : "0 MiB"} / {size(shelf.limit)}</p></div>
        <input ref={fileInput} type="file" accept={FORMATS.map((format) => "." + format).join(",")} multiple hidden
          onChange={(event) => { const files = Array.from(event.target.files || []); event.target.value = ""; void addFiles(files); }} />
        <button className="primary" disabled={Boolean(upload)} onClick={() => fileInput.current?.click()}><Upload size={18} /> 上传书籍</button>
      </div>
      <div className="shelf-tools"><label className="search"><Search size={18} /><input aria-label="搜索书籍" placeholder="搜索书名、作者或文件名" value={query} onChange={(event) => setQuery(event.target.value)} /></label></div>
      {upload && <p className="upload-status" role="status">正在上传 {upload}</p>}
      {error && <p className="error" role="alert">{error}</p>}
      {books.length ? <section className="book-grid" aria-label="书籍">
        {books.map((book) => <article key={book.id} className="book">
          <button className="book-main" onClick={() => setOpen(book)} aria-label={`阅读 ${book.title}`}>
            <div className={`book-cover format-${book.format}`}><BookOpen size={32} /><span>{book.format.toUpperCase()}</span></div>
            <h2 title={book.title}>{book.title}</h2><p>{book.author || size(book.size)}</p>
          </button>
          <div className="book-actions">
            <a className="icon" href={bookDownloadUrl(book.id)} aria-label={`下载 ${book.title}`} title="下载原文件"><Download size={18} /></a>
            <button className="icon" onClick={() => setEdit(book)} aria-label={`编辑 ${book.title}`} title="编辑书籍资料"><Pencil size={17} /></button>
            {book.page > 0 && <span>第 {book.page + 1} 页</span>}
          </div>
        </article>)}
      </section> : <section className="empty"><BookOpen size={34} /><h2>{query ? "没有匹配的书籍" : "书库还没有书"}</h2>
        {!query && <p>上传 CBZ、ZIP、EPUB 或 TXT 文件。每本最多 {Math.round(MAX_BOOK_SIZE / (1024 * 1024))} MiB。</p>}
      </section>}
    </main>}
    {open && <Reader book={open} close={() => setOpen(null)} expired={expired} progress={(page) => setShelf((previous) => ({
      ...previous, books: previous.books.map((book) => book.id === open.id ? { ...book, page } : book),
    }))} />}
    {edit && <BookDetails book={edit} close={() => setEdit(null)} changed={refresh} expired={expired} />}
  </>;
}

createRoot(document.getElementById("root")!).render(<App />);
