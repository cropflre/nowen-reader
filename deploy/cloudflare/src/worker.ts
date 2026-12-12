import { DurableObject } from "cloudflare:workers";
import { CHUNK_SIZE, FORMATS, MAX_BOOK_SIZE, MAX_LIBRARY_SIZE, type Account, type Book, type Bookmark, type Format } from "./model";
import { showcase } from "./showcase";

interface Env {
  ADMIN_PASSWORD?: string;
  DEMO_MODE?: string;
}

type Upload = Pick<Book, "format" | "size" | "created_at"> & { received: number };
type Session = { digest: string; account: Account };
type User = { username: string; salt: string; hash: string };
const BOOK_COLUMNS = "b.id, b.filename, b.format, b.title, b.author, b.collection, b.size, b.created_at, COALESCE(s.page, CASE WHEN ? = 'admin' THEN b.page ELSE 0 END) AS page, COALESCE(s.favorite, 0) AS favorite";
const SESSION = "__Host-nowen-reader";
const SESSION_AGE = 7 * 24 * 60 * 60;
const UPLOAD_AGE = 60 * 60 * 1000;
const LOGIN_WINDOW = 10 * 60 * 1000;
const encoder = new TextEncoder();

function fail(status: number, message: string) {
  return Response.json({ error: message }, { status });
}

async function readBody(request: Request, limit: number) {
  if (!request.body || Number(request.headers.get("Content-Length")) > limit) return null;
  const reader = request.body.getReader();
  const result = new Uint8Array(limit);
  let size = 0;
  try {
    while (true) {
      const { done, value } = await reader.read();
      if (done) return result.slice(0, size).buffer;
      if (size + value.length > limit) {
        await reader.cancel();
        return null;
      }
      result.set(value, size);
      size += value.length;
    }
  } finally {
    reader.releaseLock();
  }
}

async function payload(request: Request): Promise<Record<string, unknown>> {
  const bytes = await readBody(request, 4096);
  try {
    const value = bytes && JSON.parse(new TextDecoder().decode(bytes));
    return value && typeof value === "object" && !Array.isArray(value) ? value : {};
  } catch {
    return {};
  }
}

const textField = (value: unknown, limit: number) => typeof value === "string" ? value.trim().slice(0, limit) : "";
const sessionCookie = (value: string, age: number) =>
  `${SESSION}=${value}; Path=/; Max-Age=${age}; HttpOnly; SameSite=Strict; Secure`;
const usernamePattern = /^[a-z0-9][a-z0-9_.-]{2,39}$/;
const usernameField = (value: unknown) => textField(value, 40).toLowerCase();
const passwordValid = (value: unknown): value is string => typeof value === "string" && value.length >= 12 && value.length <= 1024;
const hex = (value: ArrayBuffer) => Array.from(new Uint8Array(value), (n) => n.toString(16).padStart(2, "0")).join("");

async function memberHash(password: string, salt: string) {
  const key = await crypto.subtle.importKey("raw", encoder.encode(password), "PBKDF2", false, ["deriveBits"]);
  return crypto.subtle.deriveBits({ name: "PBKDF2", salt: encoder.encode(salt), iterations: 100_000, hash: "SHA-256" }, key, 256);
}

export class Library extends DurableObject<Env> {
  private readonly sql: SqlStorage;
  private readonly key: Promise<CryptoKey> | null;

  constructor(ctx: DurableObjectState, env: Env) {
    super(ctx, env);
    this.sql = ctx.storage.sql;
    this.key = env.ADMIN_PASSWORD && env.ADMIN_PASSWORD.length >= 12 && env.ADMIN_PASSWORD.length <= 1024
      ? crypto.subtle.importKey("raw", encoder.encode(env.ADMIN_PASSWORD), { name: "HMAC", hash: "SHA-256" }, false, ["sign", "verify"])
      : null;
    this.sql.exec(`
      CREATE TABLE IF NOT EXISTS book (
        id TEXT PRIMARY KEY, filename TEXT NOT NULL, format TEXT NOT NULL, title TEXT NOT NULL,
        author TEXT NOT NULL DEFAULT '', size INTEGER NOT NULL, page INTEGER NOT NULL DEFAULT 0,
        created_at INTEGER NOT NULL, received INTEGER NOT NULL DEFAULT 0, ready INTEGER NOT NULL DEFAULT 0
      );
      CREATE TABLE IF NOT EXISTS book_chunk (
        book_id TEXT NOT NULL REFERENCES book(id) ON DELETE CASCADE, position INTEGER NOT NULL, data BLOB NOT NULL,
        PRIMARY KEY (book_id, position)
      );
      CREATE TABLE IF NOT EXISTS session (digest TEXT PRIMARY KEY, expires_at INTEGER NOT NULL);
      CREATE TABLE IF NOT EXISTS login_attempt (address TEXT PRIMARY KEY, attempts INTEGER NOT NULL, expires_at INTEGER NOT NULL);
    `);
    this.sql.exec("PRAGMA foreign_keys=ON");
    this.ctx.storage.transactionSync(() => {
      const bookColumns = this.sql.exec<{ name: string }>("PRAGMA table_info(book)").toArray();
      if (!bookColumns.some(({ name }) => name === "collection")) this.sql.exec("ALTER TABLE book ADD COLUMN collection TEXT NOT NULL DEFAULT ''");
      const sessionColumns = this.sql.exec<{ name: string }>("PRAGMA table_info(session)").toArray();
      if (!sessionColumns.some(({ name }) => name === "username")) this.sql.exec("ALTER TABLE session ADD COLUMN username TEXT NOT NULL DEFAULT 'admin'");
      this.sql.exec(`
        CREATE TABLE IF NOT EXISTS account (username TEXT PRIMARY KEY, salt TEXT NOT NULL, hash TEXT NOT NULL);
        CREATE TABLE IF NOT EXISTS reading_state (
          username TEXT NOT NULL, book_id TEXT NOT NULL REFERENCES book(id) ON DELETE CASCADE,
          page INTEGER, favorite INTEGER NOT NULL DEFAULT 0, PRIMARY KEY (username, book_id)
        );
        CREATE TABLE IF NOT EXISTS bookmark (
          username TEXT NOT NULL, book_id TEXT NOT NULL REFERENCES book(id) ON DELETE CASCADE,
          page INTEGER NOT NULL, label TEXT NOT NULL DEFAULT '', PRIMARY KEY (username, book_id, page)
        );
      `);
    });
  }

  async fetch(request: Request): Promise<Response> {
    const url = new URL(request.url);
    const { pathname } = url;
    if (!["GET", "HEAD"].includes(request.method) && request.headers.get("Origin") !== url.origin) {
      return fail(403, "请求来源无效");
    }

    if (pathname === "/api/session" && request.method === "GET") {
      const session = await this.session(request);
      return Response.json({ configured: this.key !== null, authenticated: Boolean(session), account: session?.account ?? null, showcase: false });
    }
    if (!this.key) return fail(503, "请先在 Cloudflare 中设置 ADMIN_PASSWORD");
    if (pathname === "/api/login" && request.method === "POST") return this.login(request);
    const session = await this.session(request);
    if (!session) return fail(401, "请重新登录");
    const { username, role } = session.account;
    if (pathname === "/api/logout" && request.method === "POST") {
      this.sql.exec("DELETE FROM session WHERE digest = ?", session.digest);
      return new Response(null, { status: 204, headers: { "Set-Cookie": sessionCookie("", 0) } });
    }
    if (pathname === "/api/books" && request.method === "GET") {
      const books = this.books(username);
      return Response.json({ books, bytes: books.reduce((sum, book) => sum + book.size, 0), limit: MAX_LIBRARY_SIZE });
    }
    if (pathname === "/api/users" && request.method === "GET") {
      if (role !== "admin") return fail(403, "需要管理员权限");
      return Response.json(this.sql.exec("SELECT username FROM account ORDER BY username").toArray());
    }
    const targetUser = /^\/api\/users\/([a-z0-9_.-]+)$/.exec(pathname)?.[1];
    if (targetUser && ["PUT", "DELETE"].includes(request.method)) {
      if (role !== "admin") return fail(403, "需要管理员权限");
      return this.manageUser(request, targetUser);
    }
    if (pathname === "/api/uploads" && request.method === "POST") {
      if (role !== "admin") return fail(403, "需要管理员权限");
      return this.beginUpload(request);
    }

    const upload = /^\/api\/uploads\/([a-f0-9-]{36})(?:\/(\d+))?$/.exec(pathname);
    if (upload) {
      if (role !== "admin") return fail(403, "需要管理员权限");
      if (request.method === "PUT" && upload[2]) return this.uploadChunk(request, upload[1], Number(upload[2]));
      if (request.method === "DELETE" && !upload[2]) {
        this.sql.exec("DELETE FROM book WHERE id = ? AND ready = 0", upload[1]);
        return new Response(null, { status: 204 });
      }
    }

    const match = /^\/api\/books\/([a-f0-9-]{36})(?:\/(file|bookmarks)(?:\/(\d+))?)?$/.exec(pathname);
    if (match) {
      const book = this.books(username, match[1])[0];
      if (!book) return fail(404, "未找到书籍");
      if (match[2] === "file" && !match[3] && request.method === "GET") return this.download(book);
      if (match[2] === "bookmarks") return this.readingBookmarks(request, username, book.id, match[3]);
      if (!match[2] && request.method === "PATCH") return this.updateBook(request, session.account, book.id);
      if (!match[2] && request.method === "DELETE") {
        if (role !== "admin") return fail(403, "需要管理员权限");
        this.sql.exec("DELETE FROM book WHERE id = ?", book.id);
        return new Response(null, { status: 204 });
      }
    }
    return fail(404, "接口不存在");
  }

  private books(username: string, id?: string) {
    return this.sql.exec<Book>(
      `SELECT ${BOOK_COLUMNS} FROM book b LEFT JOIN reading_state s ON s.username = ? AND s.book_id = b.id
       WHERE b.ready = 1 AND (? IS NULL OR b.id = ?) ORDER BY b.created_at DESC, b.id`,
      username, username, id ?? null, id ?? null,
    ).toArray();
  }

  private async digest(value: string) {
    return hex(await crypto.subtle.sign("HMAC", (await this.key)!, encoder.encode(value)));
  }

  private async session(request: Request): Promise<Session | null> {
    if (!this.key) return null;
    const token = request.headers.get("Cookie")?.split(/;\s*/).find((cookie) => cookie.startsWith(SESSION + "="))?.slice(SESSION.length + 1);
    if (!token || !/^[a-f0-9]{64}$/.test(token)) return null;
    const digest = await this.digest("session:" + token);
    const row = this.sql.exec<{ username: string }>("SELECT username FROM session WHERE digest = ? AND expires_at > ?", digest, Date.now()).toArray()[0];
    return row ? { digest, account: { username: row.username, role: row.username === "admin" ? "admin" : "member" } } : null;
  }

  private async login(request: Request) {
    const { password, username: name } = await payload(request);
    const username = name === undefined ? "admin" : usernameField(name);
    if (!usernamePattern.test(username) || typeof password !== "string" || password.length > 1024) return fail(400, "请输入账号与密码");
    const now = Date.now();
    const address = request.headers.get("CF-Connecting-IP") || "local";
    this.sql.exec("DELETE FROM login_attempt WHERE expires_at <= ?", now);
    const attempts = this.sql.exec<{ address: string; attempts: number }>("SELECT address, attempts FROM login_attempt WHERE address IN (?, '*')", address).toArray();
    if (attempts.some((row) => row.attempts >= (row.address === "*" ? 120 : 10))) return fail(429, "登录尝试过多，请稍后再试");
    for (const key of [address, "*"]) {
      this.sql.exec("INSERT INTO login_attempt VALUES (?, 1, ?) ON CONFLICT(address) DO UPDATE SET attempts = attempts + 1", key, now + LOGIN_WINDOW);
    }

    const user = username === "admin" ? undefined : this.sql.exec<User>("SELECT username, salt, hash FROM account WHERE username = ?", username).toArray()[0];
    const key = (await this.key)!;
    if (username === "admin") {
      const expected = await crypto.subtle.sign("HMAC", key, encoder.encode("login:" + this.env.ADMIN_PASSWORD));
      if (!await crypto.subtle.verify("HMAC", key, expected, encoder.encode("login:" + password))) return fail(401, "账号或密码不正确");
    } else {
      const supplied = hex(await memberHash(password, user?.salt ?? "unregistered-account"));
      const expected = await crypto.subtle.sign("HMAC", key, encoder.encode(user?.hash ?? ""));
      if (!user || !await crypto.subtle.verify("HMAC", key, expected, encoder.encode(supplied))) return fail(401, "账号或密码不正确");
    }
    const token = hex(crypto.getRandomValues(new Uint8Array(32)).buffer);
    const digest = await this.digest("session:" + token);
    const created = this.ctx.storage.transactionSync(() => {
      if (user && !this.sql.exec("SELECT 1 FROM account WHERE username = ? AND salt = ?", username, user.salt).toArray().length) return false;
      this.sql.exec("DELETE FROM login_attempt WHERE address = ?", address);
      this.sql.exec("DELETE FROM session WHERE expires_at <= ?", now);
      this.sql.exec("INSERT INTO session (digest, expires_at, username) VALUES (?, ?, ?)", digest, now + SESSION_AGE * 1000, username);
      return true;
    });
    if (!created) return fail(401, "账号信息已更新，请重新登录");
    return Response.json({ authenticated: true, account: { username, role: username === "admin" ? "admin" : "member" } }, { headers: { "Set-Cookie": sessionCookie(token, SESSION_AGE) } });
  }

  private async manageUser(request: Request, username: string) {
    if (!usernamePattern.test(username) || username === "admin" || username === "demo") return fail(400, "该用户名不可用");
    if (request.method === "DELETE") {
      this.ctx.storage.transactionSync(() => {
        this.sql.exec("DELETE FROM session WHERE username = ?", username);
        this.sql.exec("DELETE FROM reading_state WHERE username = ?", username);
        this.sql.exec("DELETE FROM bookmark WHERE username = ?", username);
        this.sql.exec("DELETE FROM account WHERE username = ?", username);
      });
    } else {
      const { password } = await payload(request);
      if (!passwordValid(password)) return fail(400, "密码应为 12 至 1024 个字符");
      const salt = crypto.randomUUID();
      const hash = hex(await memberHash(password, salt));
      this.ctx.storage.transactionSync(() => {
        this.sql.exec("INSERT INTO account VALUES (?, ?, ?) ON CONFLICT(username) DO UPDATE SET salt = excluded.salt, hash = excluded.hash", username, salt, hash);
        this.sql.exec("DELETE FROM session WHERE username = ?", username);
      });
    }
    return new Response(null, { status: 204 });
  }

  private async beginUpload(request: Request) {
    const data = await payload(request);
    const filename = textField(data.filename, 240).replace(/[\\/\u0000-\u001f\u007f]/g, "_");
    const format = filename.split(".").at(-1)?.toLowerCase() as Format;
    if (!filename || !FORMATS.includes(format) || !filename.includes(".")) return fail(415, "请选择 CBZ、ZIP、EPUB 或 TXT 文件");
    const size = data.size;
    if (typeof size !== "number" || !Number.isSafeInteger(size) || size < 1 || size > MAX_BOOK_SIZE) {
      return fail(413, "单本书须在 64 MiB 以内");
    }
    const id = crypto.randomUUID();
    const now = Date.now();
    const title = textField(filename.slice(0, filename.lastIndexOf(".")), 160) || filename;
    const reserved = this.ctx.storage.transactionSync(() => {
      this.sql.exec("DELETE FROM book WHERE ready = 0 AND created_at < ?", now - UPLOAD_AGE);
      const { total } = this.sql.exec<{ total: number }>("SELECT COALESCE(SUM(size), 0) AS total FROM book").one();
      if (total + size > MAX_LIBRARY_SIZE) return false;
      this.sql.exec("INSERT INTO book (id, filename, format, title, size, created_at) VALUES (?, ?, ?, ?, ?, ?)", id, filename, format, title, size, now);
      return true;
    });
    if (!reserved) return fail(409, "书库已达到容量上限");
    return Response.json({ id }, { status: 201 });
  }

  private async uploadChunk(request: Request, id: string, position: number) {
    if (!Number.isSafeInteger(position) || position < 0 || position % CHUNK_SIZE !== 0 || position >= MAX_BOOK_SIZE) {
      return fail(400, "分片位置无效");
    }
    const bytes = await readBody(request, CHUNK_SIZE);
    if (!bytes) return fail(413, "分片过大");
    return this.ctx.storage.transactionSync(() => {
      const book = this.sql.exec<Upload>("SELECT format, size, received, created_at FROM book WHERE id = ?", id).toArray()[0];
      if (!book) return fail(404, "上传已取消或过期");
      if (book.received < book.size && Date.now() - book.created_at > UPLOAD_AGE) return fail(410, "上传已过期");
      if (position >= book.size || bytes.byteLength !== Math.min(CHUNK_SIZE, book.size - position)) return fail(400, "分片大小无效");
      if (position > book.received) return fail(409, "请按顺序上传分片");
      if (position < book.received) return Response.json({ received: book.received, complete: book.received === book.size });

      const prefix = new Uint8Array(bytes, 0, Math.min(bytes.byteLength, 5));
      if (position === 0 && ["zip", "cbz", "epub"].includes(book.format) && !(prefix[0] === 0x50 && prefix[1] === 0x4b && prefix[2] === 3 && prefix[3] === 4)) {
        return fail(415, "文件不是有效的 ZIP 或 EPUB");
      }
      if (position === 0 && book.format === "pdf" && new TextDecoder().decode(prefix) !== "%PDF-") {
        return fail(415, "文件不是有效的 PDF");
      }
      const received = position + bytes.byteLength;
      this.sql.exec("INSERT INTO book_chunk VALUES (?, ?, ?)", id, position, bytes);
      this.sql.exec("UPDATE book SET received = ?, ready = ? WHERE id = ?", received, Number(received === book.size), id);
      return Response.json({ received, complete: received === book.size });
    });
  }

  private download(book: Book) {
    let position = 0;
    const body = new ReadableStream<Uint8Array>({
      pull: (controller) => {
        const chunk = this.sql.exec<{ data: ArrayBuffer }>("SELECT data FROM book_chunk WHERE book_id = ? AND position = ?", book.id, position).one();
        controller.enqueue(new Uint8Array(chunk.data));
        position += chunk.data.byteLength;
        if (position >= book.size) controller.close();
      },
    });
    const filename = encodeURIComponent(book.filename.toWellFormed()).replace(/['()*]/g, (c) => "%" + c.charCodeAt(0).toString(16));
    return new Response(body, { headers: {
      "Content-Type": "application/octet-stream",
      "Content-Disposition": `attachment; filename*=UTF-8''${filename}`,
      "Content-Length": String(book.size),
    } });
  }

  private async updateBook(request: Request, account: Account, id: string) {
    const { page, favorite, title, author, collection } = await payload(request);
    if (typeof page === "number" && Number.isSafeInteger(page) && page >= 0 && page < 10000) {
      this.sql.exec("INSERT INTO reading_state (username, book_id, page) VALUES (?, ?, ?) ON CONFLICT(username, book_id) DO UPDATE SET page = excluded.page", account.username, id, page);
    } else if (typeof favorite === "boolean") {
      this.sql.exec("INSERT INTO reading_state (username, book_id, favorite) VALUES (?, ?, ?) ON CONFLICT(username, book_id) DO UPDATE SET favorite = excluded.favorite", account.username, id, Number(favorite));
    } else if (typeof title === "string" && title.trim() && typeof author === "string") {
      if (account.role !== "admin") return fail(403, "需要管理员权限");
      this.sql.exec("UPDATE book SET title = ?, author = ?, collection = COALESCE(?, collection) WHERE id = ?", textField(title, 160), textField(author, 160), collection === undefined ? null : textField(collection, 40), id);
    } else {
      return fail(400, "书籍资料或阅读进度无效");
    }
    return new Response(null, { status: 204 });
  }

  private async readingBookmarks(request: Request, username: string, id: string, position?: string) {
    if (request.method === "GET" && position === undefined) {
      return Response.json(this.sql.exec<Bookmark>("SELECT page, label FROM bookmark WHERE username = ? AND book_id = ? ORDER BY page", username, id).toArray());
    }
    const value = position === undefined ? await payload(request) : { page: Number(position), label: undefined };
    const { page } = value;
    if (typeof page !== "number" || !Number.isSafeInteger(page) || page < 0 || page >= 10000) return fail(400, "书签页码无效");
    if (request.method === "PUT" && position === undefined) {
      this.sql.exec("INSERT INTO bookmark VALUES (?, ?, ?, ?) ON CONFLICT(username, book_id, page) DO UPDATE SET label = excluded.label", username, id, page, textField(value.label, 80));
    } else if (request.method === "DELETE" && position !== undefined) {
      this.sql.exec("DELETE FROM bookmark WHERE username = ? AND book_id = ? AND page = ?", username, id, page);
    } else {
      return fail(405, "接口不支持此操作");
    }
    return new Response(null, { status: 204 });
  }
}

export default {
  async fetch(request, env, ctx): Promise<Response> {
    const { pathname } = new URL(request.url);
    if (pathname !== "/api" && !pathname.startsWith("/api/")) return new Response(null, { status: 404 });
    if (env.DEMO_MODE === "public") return showcase(request);
    const result = await ctx.exports.Library.getByName("private-library").fetch(request);
    const response = new Response(result.body, result);
    response.headers.set("Cache-Control", "private, no-store");
    response.headers.set("X-Content-Type-Options", "nosniff");
    response.headers.set("X-Robots-Tag", "noindex");
    return response;
  },
} satisfies ExportedHandler<Env>;
