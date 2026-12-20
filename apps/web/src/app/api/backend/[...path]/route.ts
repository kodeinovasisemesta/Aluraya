import { type NextRequest } from "next/server";
import { apiBaseURL } from "@/lib/api/server";
import { boundedBody, forwardedClientIP, permittedPath, sessionCookieOnly, trustedProxyHops } from "@/lib/api/proxy-policy";

export const runtime = "nodejs";
export const dynamic = "force-dynamic";

async function proxy(request: NextRequest, context: { params: Promise<{ path: string[] }> }) {
  const { path } = await context.params;
  if (!permittedPath(path)) return Response.json({ error: { message: "Alamat API tidak tersedia." } }, { status: 404 });
  const target = new URL(`/api/v1/${path.map(encodeURIComponent).join("/")}`, apiBaseURL());
  target.search = request.nextUrl.search;
  const headers = new Headers();
  for (const name of ["content-type", "accept", "origin", "x-csrf-token", "range", "if-match", "idempotency-key", "traceparent"]) {
    const value = request.headers.get(name);
    if (value) headers.set(name, value);
  }
  headers.set("Cookie", sessionCookieOnly(request.headers.get("cookie")));
  // The API trusts this only from TRUSTED_PROXY_CIDRS, for per-address login limits.
  const clientIP = forwardedClientIP(request.headers.get("x-forwarded-for"), trustedProxyHops(process.env.TRUSTED_PROXY_HOPS));
  if (clientIP) headers.set("X-Aluraya-Client-IP", clientIP);
  try {
    const body = ["GET", "HEAD"].includes(request.method) ? undefined : await boundedBody(request.body, 12 * 1024 * 1024);
    const response = await fetch(target, {
      method: request.method, headers, body: body as BodyInit | undefined,
      cache: "no-store", redirect: "manual", signal: AbortSignal.timeout(30000)
    });
    const resultHeaders = new Headers({ "Cache-Control": "private, no-store", "X-Content-Type-Options": "nosniff" });
    for (const name of ["content-type", "content-disposition", "content-range", "accept-ranges", "x-request-id", "traceparent", "content-security-policy", "retry-after", "idempotency-replayed"]) {
      const value = response.headers.get(name);
      if (value) resultHeaders.set(name, value);
    }
    for (const value of response.headers.getSetCookie()) resultHeaders.append("Set-Cookie", value);
    return new Response(response.body, { status: response.status, headers: resultHeaders });
  } catch (error) {
    return Response.json({ error: { message: error instanceof RangeError ? "Ukuran berkas melebihi batas." : "Layanan belum dapat dihubungi. Coba lagi sebentar." } }, { status: error instanceof RangeError ? 413 : 502, headers: { "Cache-Control": "no-store" } });
  }
}
export { proxy as GET, proxy as POST, proxy as PUT, proxy as PATCH, proxy as DELETE };
