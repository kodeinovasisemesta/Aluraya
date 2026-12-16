"use client";

import { useRef } from "react";
import { Box, chakra } from "@chakra-ui/react";
import type { LucideIcon } from "lucide-react";

export type TabItem<T extends string> = { value: T; label: string; icon: LucideIcon };

export function UnderlineTabs<T extends string>({ value, items, onChange, label = "Bagian" }: { value: T; items: TabItem<T>[]; onChange(next: T): void; label?: string }) {
  const refs = useRef<(HTMLButtonElement | null)[]>([]);
  function move(from: number, step: number) {
    const next = (from + step + items.length) % items.length;
    refs.current[next]?.focus();
    onChange(items[next].value);
  }
  return <Box role="tablist" aria-label={label} display="flex" gap="1" overflowX="auto" overflowY="hidden" borderBottom="1px solid" borderColor="border.line" mb="5" css={{ scrollbarWidth: "thin" }}>
    {items.map((item, index) => {
      const active = item.value === value, Icon = item.icon;
      return <chakra.button key={item.value} ref={(element: HTMLButtonElement | null) => { refs.current[index] = element; }} type="button" role="tab" aria-selected={active} tabIndex={active ? 0 : -1}
        onClick={() => onChange(item.value)}
        onKeyDown={(event: React.KeyboardEvent) => { if (event.key === "ArrowRight") { event.preventDefault(); move(index, 1); } else if (event.key === "ArrowLeft") { event.preventDefault(); move(index, -1); } }}
        display="inline-flex" alignItems="center" gap="2" px="3.5" minH="44px" flexShrink="0" fontSize="14px" fontWeight={active ? "650" : "500"}
        color={active ? "brand.700" : "fg.muted"} borderBottom="2px solid" borderColor={active ? "brand.600" : "transparent"} mb="-1px"
        transition="color .15s, border-color .15s" _hover={{ color: "brand.700" }}>
        <Icon size={16} strokeWidth={1.9} aria-hidden />{item.label}
      </chakra.button>;
    })}
  </Box>;
}
