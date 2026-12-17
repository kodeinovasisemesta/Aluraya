import "server-only";

import { cache } from "react";
import { cookies } from "next/headers";
import { redirect } from "next/navigation";
import { localDemoEnabled } from "@/features/auth/login-policy";
import type { Session } from "./types";

export function apiBaseURL(): string {
  const url = new URL(process.env.INTERNAL_API_URL || "http://127.0.0.1:8080");
  if (!["http:", "https:"].includes(url.protocol) || url.username || url.password || url.search || url.hash || url.pathname !== "/") {
    throw new Error("INTERNAL_API_URL must be an http(s) origin");
  }
  return url.origin;
}

export const getSession = cache(async (): Promise<Session | null> => {
  const sessionCookie = (await cookies()).get("aluraya_session")?.value;
  if (!sessionCookie) return null;
  try {
    const response = await fetch(`${apiBaseURL()}/api/v1/auth/me`, {
      headers: { Cookie: `aluraya_session=${encodeURIComponent(sessionCookie)}` },
      cache: "no-store", signal: AbortSignal.timeout(5000)
    });
    if (!response.ok) return null;
    return await response.json() as Session;
  } catch { return null; }
});

export async function requireSession(): Promise<Session> {
  const session = await getSession();
  if (!session) redirect("/login");
  return session;
}

export async function localDemoLogin(): Promise<boolean> {
  try {
    const response = await fetch(`${apiBaseURL()}/api/v1/auth/login-policy`, {
      cache: "no-store", signal: AbortSignal.timeout(3000)
    });
    return response.ok && localDemoEnabled(await response.json());
  } catch { return false; }
}

export async function serviceHealth(): Promise<boolean> {
  try {
    const response = await fetch(`${apiBaseURL()}/health/ready`, { cache: "no-store", signal: AbortSignal.timeout(3000) });
    return response.ok;
  } catch { return false; }
}
