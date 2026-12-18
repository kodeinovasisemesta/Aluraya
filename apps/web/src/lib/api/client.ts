"use client";

import { ApiError } from "./types";

export async function apiRequest<T>(path: string, options: RequestInit = {}, csrf?: string): Promise<T> {
  const headers = new Headers(options.headers);
  if (options.body && !(options.body instanceof FormData)) headers.set("Content-Type", "application/json");
  if (csrf) headers.set("X-CSRF-Token", csrf);
  const response = await fetch(`/api/backend/${path}`, { ...options, headers, credentials: "same-origin", cache: "no-store" });
  const data = response.status === 204 ? {} : await response.json().catch(() => ({}));
  if (!response.ok) {
    const message = typeof data?.error === "string" ? data.error
      : data?.error?.message ?? data?.message ?? (response.status === 401 ? "Sesi berakhir. Silakan masuk kembali." : "Permintaan belum berhasil. Coba lagi.");
    const code = typeof data?.error?.code === "string" ? data.error.code : undefined;
    const field = typeof data?.error?.field === "string" ? data.error.field : undefined;
    throw new ApiError(response.status, message, code, field);
  }
  return data as T;
}
