const cookie = "__Host-nowen-reader-demo";
const user = { id: "demo", username: "demo", nickname: "demo", role: "user", aiEnabled: false };

function accountResponse(active, state) {
  const headers = new Headers({ "Cache-Control": "private, no-store", Vary: "Cookie" });
  if (state) {
    headers.append("Set-Cookie", `${cookie}=${state}; Path=/; Max-Age=31536000; Secure; HttpOnly; SameSite=Lax`);
  }
  return Response.json({
    user: active ? user : null,
    needsSetup: false,
    registrationMode: "closed",
    configured: true,
    authenticated: active,
    account: active ? { username: "demo", role: "demo" } : null,
    showcase: true,
  }, { headers });
}

export default {
  fetch(request, env) {
    const url = new URL(request.url);
    const route = url.pathname;
    const legacy = route === "/api/demo/session";
    if (request.method === "GET" && (legacy || ["/api/auth/me", "/api/session"].includes(route))) {
      return accountResponse(!request.headers.get("Cookie")?.split(/;\s*/).includes(`${cookie}=signed-out`));
    }
    if ((request.method === "POST" && (legacy || ["/api/auth/login", "/api/auth/logout", "/api/login", "/api/logout"].includes(route))) ||
        (legacy && request.method === "DELETE")) {
      if (request.headers.get("Origin") !== url.origin) return new Response(null, { status: 403 });
      const active = legacy ? request.method === "POST" : route.endsWith("/login");
      return accountResponse(active, active ? "active" : "signed-out");
    }
    if (route === "/api/site-settings/icon") {
      return env.ASSETS.fetch(new URL("/icons/icon-192.png", url));
    }
    const thumbnail = /^\/api\/comics\/bgm-(\d+)\/thumbnail$/.exec(route);
    if (thumbnail && request.method === "GET") {
      return env.ASSETS.fetch(new URL(`/covers/${thumbnail[1]}.webp`, url));
    }
    if (route.startsWith("/api/")) {
      return Response.json({ error: "此接口仅在自部署服务中开放" }, { status: 403, headers: { "Cache-Control": "private, no-store" } });
    }
    return env.ASSETS.fetch(request);
  },
};
