"use client";

import { useEffect, useState } from "react";
import { apiRequest } from "@/lib/api/client";
import { errorMessage } from "./shared";

export function useDeskRead<T>(path: string | null, body?: string, csrf?: string) {
  const [revision, setRevision] = useState(0);
  const [result, setResult] = useState<{ key: string; data?: T; error?: string } | null>(null);
  const key = JSON.stringify([revision, path, body]);

  useEffect(() => {
    if (!path) return;
    const controller = new AbortController();
    apiRequest<T>(path, { method: body ? "POST" : "GET", body, signal: controller.signal }, csrf).then(data => {
      if (!controller.signal.aborted) setResult({ key, data });
    }).catch(error => {
      if (!controller.signal.aborted) setResult({ key, error: errorMessage(error) });
    });
    return () => controller.abort();
  }, [path, key, body, csrf]);

  return {
    data: result?.key === key ? result.data : undefined,
    error: result?.key === key ? result.error : undefined,
    loading: path !== null && result?.key !== key,
    reload: () => setRevision(value => value + 1),
  };
}

export function useDeskClock() {
  const [clock, setClock] = useState(() => new Date().toISOString());
  useEffect(() => {
    const tick = () => setClock(new Date().toISOString());
    const timer = window.setInterval(tick, 30_000);
    window.addEventListener("focus", tick);
    return () => { window.clearInterval(timer); window.removeEventListener("focus", tick); };
  }, []);
  return clock;
}
