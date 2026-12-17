// These helpers only communicate with the local development API. Never follow redirects
// when the body or headers contain credentials.
export function localAPI(port = 8080) {
  if (!Number.isInteger(port) || port < 1024 || port > 65535) throw new Error("Port API lokal tidak valid.");
  const base = "http://127.0.0.1:" + port + "/api/v1/";
  const sessions = new Set();
  async function request(path, session, body, method = body === undefined ? "GET" : "POST") {
    const url = new URL(path, base);
    if (!url.href.startsWith(base)) throw new Error("Alamat API harus berada di localhost.");
    const headers = { Origin: "http://localhost:3100", "Content-Type": "application/json" };
    if (session) {
      headers.Cookie = session.cookie;
      headers["X-CSRF-Token"] = session.csrf_token;
    }
    const response = await fetch(url, {
      method, headers, body: JSON.stringify(body), redirect: "error", signal: AbortSignal.timeout(30000),
    });
    const data = await response.json();
    if (!response.ok) {
      const err = new Error(method + " " + url.pathname + " (" + response.status + ") " + (data.error?.message || data.error?.code || ""));
      err.status = response.status;
      throw err;
    }
    if (path === "auth/login") {
      const cookie = response.headers.getSetCookie().find(c => c.startsWith("aluraya_session="))?.split(";")[0];
      if (!cookie || !data.csrf_token) throw new Error("Sesi lokal tidak valid.");
      data.cookie = cookie;
      sessions.add(data);
    }
    if (path === "auth/logout") sessions.delete(session);
    return data;
  }
  async function login({email,password}, verify = false) {
    if (!email.endsWith("@aluraya.local") || !password) throw new Error("Akun demo tidak lengkap.");
    const session = await request("auth/login", null, {email, password, verify_mfa: verify});
    if (!verify && session.local_demo_password_only !== true) throw new Error("Mode demo lokal tidak aktif.");
    return session;
  }
  async function close() {
    for (const session of sessions) {
      await request("auth/logout", session, {}).catch(() => console.warn("Sesi lokal belum dapat ditutup."));
    }
    sessions.clear();
  }
  return { request, login, close };
}
