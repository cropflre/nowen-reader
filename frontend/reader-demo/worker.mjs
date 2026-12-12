const cookieName = "__Host-nowen-reader-demo";
const cookieAge = 365 * 24 * 60 * 60;
const demoAccount = { username: "demo" };

function session(account, state) {
  const headers = new Headers({ "Cache-Control": "private, no-store", Vary: "Cookie" });
  if (state) {
    headers.set("Set-Cookie", `${cookieName}=${state}; Path=/; Max-Age=${cookieAge}; Secure; HttpOnly; SameSite=Lax`);
  }
  return Response.json({ account }, { headers });
}

export default {
  fetch(request) {
    const url = new URL(request.url);
    if (url.pathname !== "/api/demo/session") return new Response(null, { status: 404 });

    if (request.method === "GET") {
      const signedOut = request.headers.get("Cookie")?.split(/;\s*/).includes(`${cookieName}=signed-out`);
      return session(signedOut ? null : demoAccount);
    }

    if (request.method !== "POST" && request.method !== "DELETE") {
      return new Response(null, { status: 405, headers: { Allow: "GET, POST, DELETE" } });
    }
    if (request.headers.get("Origin") !== url.origin) return new Response(null, { status: 403 });
    if (request.method === "POST") return session(demoAccount, "active");
    return session(null, "signed-out");
  },
};
