import type { Account } from "./model";

// This public account is only enabled by the showcase deployment.
const account: Account = { username: "demo", role: "demo" };
const cookie = "__Host-nowen-reader-demo";

export function showcase(request: Request): Response {
  const url = new URL(request.url);
  const signedOut = request.headers.get("Cookie")?.split(/;\s*/).includes(`${cookie}=signed-out`);
  const headers = new Headers({ "Cache-Control": "private, no-store", Vary: "Cookie" });
  const session = (active: boolean) => Response.json({
    configured: true, authenticated: active, account: active ? account : null, showcase: true,
  }, { headers });

  const legacy = url.pathname === "/api/demo/session";
  if (request.method === "GET" && (url.pathname === "/api/session" || legacy)) return session(!signedOut);
  if ((request.method === "POST" && (legacy || ["/api/login", "/api/logout"].includes(url.pathname))) || (legacy && request.method === "DELETE")) {
    if (request.headers.get("Origin") !== url.origin) return new Response(null, { status: 403, headers });
    const active = url.pathname === "/api/login" || (legacy && request.method === "POST");
    headers.set("Set-Cookie", `${cookie}=${active ? "active" : "signed-out"}; Path=/; Max-Age=31536000; Secure; HttpOnly; SameSite=Lax`);
    return session(active);
  }
  return Response.json({ error: "公开书库仅供演示" }, { status: 403, headers });
}
