"use client";

import { createContext, useContext, useEffect, useRef, useState, type ReactNode } from "react";
import { apiRequest } from "@/lib/api/client";
import { ApiError, type Session } from "@/lib/api/types";
import { taskSnapshot, tasksEnabled, type Snapshot } from "./tasks";

type Feed = {
  snapshot?: Snapshot;
  problem?: string;
  expired?: boolean;
  refreshing: boolean;
  refresh: () => void;
};
const TaskContext = createContext<Feed | null>(null);
export function useTasks() { return useContext(TaskContext); }

// The header and overview share one request. No data survives a change of session.
export function TaskProvider({ session, children }: { session: Session; children: ReactNode }) {
  const enabled = tasksEnabled(session);
  const [state, setState] = useState<(Omit<Feed, "refresh"> & { owner: Session }) | null>(null);
  const refresh = useRef<() => void>(() => {});

  useEffect(() => {
    if (!enabled) return;
    let pending: AbortController | null = null;
    let expired = false;
    async function load() {
      if (pending || expired || document.hidden) return;
      const request = new AbortController();
      pending = request;
      setState(current => ({ owner: session, refreshing: true,
        snapshot: current?.owner === session ? current.snapshot : undefined }));
      try {
        const signal = AbortSignal.any([request.signal, AbortSignal.timeout(15000)]);
        const raw = await apiRequest<unknown>("workspace/tasks", { signal }, session.csrf_token);
        if (pending !== request) return;
        const snapshot = taskSnapshot(raw, session.permissions);
        setState({ owner: session, snapshot, refreshing: false });
      } catch (error) {
        if (pending !== request) return;
        expired = error instanceof ApiError && (error.status === 401 || error.status === 403);
        setState({ owner: session, expired, refreshing: false, problem: expired
          ? "Sesi atau akses berubah. Muat ulang halaman untuk memeriksa akses Anda."
          : "Tugas belum dapat dimuat. Coba perbarui lagi." });
      } finally {
        if (pending === request) pending = null;
      }
    }
    function cancel() {
      pending?.abort();
      pending = null;
    }
    function pause() {
      cancel();
      if (!expired) setState(null);
    }
    function visibility() {
      if (document.hidden) pause();
      else void load();
    }
    refresh.current = load;
    const first = window.setTimeout(load, 0);
    const interval = window.setInterval(load, 60000);
    document.addEventListener("visibilitychange", visibility);
    window.addEventListener("pagehide", pause);
    window.addEventListener("pageshow", visibility);
    window.addEventListener("online", load);
    return () => {
      refresh.current = () => {};
      cancel();
      window.clearTimeout(first);
      window.clearInterval(interval);
      document.removeEventListener("visibilitychange", visibility);
      window.removeEventListener("pagehide", pause);
      window.removeEventListener("pageshow", visibility);
      window.removeEventListener("online", load);
    };
  }, [enabled, session]);

  const current = state?.owner === session ? state : null;
  const feed = enabled ? {
    snapshot: current?.snapshot, problem: current?.problem, expired: current?.expired,
    refreshing: current?.refreshing ?? true, refresh: () => refresh.current(),
  } : null;
  return <TaskContext.Provider value={feed}>{children}</TaskContext.Provider>;
}
