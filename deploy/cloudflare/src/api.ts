import { CHUNK_SIZE, type Book, type Shelf } from "./model";

export class ApiError extends Error {
  constructor(readonly status: number, message: string) { super(message); }
}

export async function request(path: string, init?: RequestInit) {
  const response = await fetch(`/api${path}`, { ...init, cache: "no-store", credentials: "same-origin" });
  if (!response.ok) {
    const detail = await response.json().catch(() => null) as { error?: string } | null;
    throw new ApiError(response.status, detail?.error || `请求失败 (${response.status})`);
  }
  return response;
}

const json = (method: string, data: object): RequestInit => ({
  method, body: JSON.stringify(data), headers: { "Content-Type": "application/json" },
});

export const loadSession = async (): Promise<{ configured: boolean; authenticated: boolean }> =>
  (await request("/session")).json();
export const loadShelf = async (): Promise<Shelf> => (await request("/books")).json();
export const login = (password: string) => request("/login", json("POST", { password }));
export const logout = () => request("/logout", { method: "POST" });
export const bookDownloadUrl = (id: string) => `/api/books/${id}/file`;
export const downloadBook = (id: string, signal: AbortSignal) => request(`/books/${id}/file`, { signal });
export const saveBook = (id: string, changes: Pick<Book, "title" | "author"> | Pick<Book, "page">) =>
  request(`/books/${id}`, json("PATCH", changes));
export const removeBook = (id: string) => request(`/books/${id}`, { method: "DELETE" });

export async function uploadBook(file: File, onProgress: (value: number) => void) {
  const { id }: { id: string } = await (await request("/uploads", json("POST", { filename: file.name, size: file.size }))).json();
  try {
    for (let offset = 0; offset < file.size;) {
      const part = file.slice(offset, offset + CHUNK_SIZE);
      const send = () => request(`/uploads/${id}/${offset}`, { method: "PUT", body: part });
      let response: Response;
      try {
        response = await send();
      } catch (error) {
        if (error instanceof ApiError && error.status < 500) throw error;
        response = await send();
      }
      const { received }: { received: number } = await response.json();
      offset = received;
      onProgress(received / file.size);
    }
  } catch (error) {
    await request(`/uploads/${id}`, { method: "DELETE" }).catch(() => undefined);
    throw error;
  }
}
