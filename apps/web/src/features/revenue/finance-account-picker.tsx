"use client";

import { useState } from "react";
import { Box, Button, Field, HStack, Input, Text } from "@chakra-ui/react";
import { Notice } from "@/components/platform/shell";
import { Pagination, useList } from "@/features/billing/shared";
import { acceptsAccount, type Account } from "./inventory-valuation";

const categories = { asset: "Aset", liability: "Liabilitas", expense: "Beban", equity: "Ekuitas" };

export function AccountPicker({ rule, label, value, locked = false, choose }: {
  rule: { label: string; category: keyof typeof categories; normal: string }; label: string;
  value: { code: string; name?: string }; locked?: boolean; choose: (account: Account) => void;
}) {
  const [open, setOpen] = useState(false);
  const [query, setQuery] = useState("");
  const [input, setInput] = useState("");
  const list = useList<Account>("finance/accounts", `&status=active&category=${rule.category}&q=${encodeURIComponent(query)}`, open);
  const candidates = list.items.filter(item => acceptsAccount(rule, item));
  function search() {
    list.setOffset(0);
    setQuery(input.trim());
    if (query === input.trim()) list.reload();
  }
  return <Box p="4" borderWidth="1px" borderRadius="lg" minW="0">
    <Text fontWeight="medium" fontSize="sm">{rule.label}</Text>
    <Text fontSize="xs" color="fg.muted" mb="3">{categories[rule.category]} · saldo normal {rule.normal === "debit" ? "debit" : "kredit"}</Text>
    {value.code && <Text fontSize="sm" mb="2" overflowWrap="anywhere">{value.code}{value.name && " · " + value.name}</Text>}
    {locked ? <Text fontSize="xs">Mengikuti akun yang telah ditetapkan.</Text> :
      <Button type="button" size="xs" variant="outline" aria-expanded={open} onClick={() => setOpen(!open)}>
        {open ? "Tutup pencarian" : (value.code ? "Ubah " : "Pilih ") + label}
      </Button>}
    {!locked && open && <Box mt="3">
      <HStack gap="2" align="end" flexWrap="wrap">
        <Field.Root flex="1" minW="130px">
          <Field.Label>Cari {label}</Field.Label>
          <Input size="sm" value={input} placeholder="Kode atau nama akun" maxLength={64}
            onKeyDown={event => { if (event.key === "Enter") { event.preventDefault(); search(); } }}
            onChange={event => setInput(event.target.value)} />
        </Field.Root>
        <Button type="button" size="sm" variant="outline" onClick={search}>Cari</Button>
      </HStack>
      {list.error && <Notice error>{list.error}</Notice>}
      {list.loading && <Text mt="2" fontSize="sm" role="status">Memuat akun…</Text>}
      {!list.loading && !list.error && !candidates.length &&
        <Text mt="2" fontSize="sm">Tidak ada akun yang sesuai di halaman ini. Periksa COA atau ubah pencarian.</Text>}
      <Box maxH="216px" overflowY="auto">
        {candidates.map(account => <HStack key={account.code} justify="space-between" py="2" gap="2" borderBottomWidth="1px">
          <Text fontSize="sm" overflowWrap="anywhere">{account.code} · {account.name}</Text>
          <Button type="button" size="xs" variant="ghost" colorPalette="brand" aria-label={"Pilih " + account.code}
            onClick={() => { choose(account); setOpen(false); }}>Pilih</Button>
        </HStack>)}
      </Box>
      {(list.offset > 0 || list.items.length >= 20) && <Pagination offset={list.offset} count={list.items.length}
        loading={list.loading} change={list.setOffset} hasMore={list.hasMore} />}
    </Box>}
  </Box>;
}
