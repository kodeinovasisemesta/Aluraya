"use client";

import { createContext, useCallback, useContext, useEffect, useMemo, useState } from "react";
import { maskName } from "@/lib/privacy";

type Privacy = { hidden: boolean; toggle(): void; display(name: string): string };
const KEY = "aluraya.privacy.hidden";
const PrivacyContext = createContext<Privacy>({ hidden: false, toggle() {}, display: name => name });

/** Mode samaran untuk demo/berbagi layar. Hanya mengubah tampilan, tidak mengubah data. */
export function PrivacyProvider({ children }: { children: React.ReactNode }) {
  const [hidden, setHidden] = useState(false);
  useEffect(() => {
    let saved = false;
    try { saved = window.localStorage.getItem(KEY) === "1"; } catch { /* preferensi opsional */ }
    if (saved) queueMicrotask(() => setHidden(true));
  }, []);
  const toggle = useCallback(() => setHidden(current => {
    const next = !current;
    try { window.localStorage.setItem(KEY, next ? "1" : "0"); } catch { /* abaikan */ }
    return next;
  }), []);
  const value = useMemo<Privacy>(() => ({ hidden, toggle, display: name => hidden ? maskName(name) : name }), [hidden, toggle]);
  return <PrivacyContext.Provider value={value}>{children}</PrivacyContext.Provider>;
}

export function usePrivacy() { return useContext(PrivacyContext); }
