"use client";
import { useState, type FormEvent } from "react";
import { Box, Button, HStack, Text } from "@chakra-ui/react";
import { useSession } from "@/components/platform/shell";
import { Feedback, fv, Panel, Select, TextField, useDetail, useMutation } from "./shared";
import type { PaymentMethod } from "./payment-rules";

// Master cara bayar kasir (C1). Daftar bawaan dipakai sampai fasilitas
// menambah atau mengubah cara bayarnya sendiri.
export function PaymentMethodsPanel() {
  const session = useSession(), canEdit = session.permissions.includes("master.write");
  const [revision, setRevision] = useState(0), [adding, setAdding] = useState(false);
  const list = useDetail<{ items: PaymentMethod[] }>("revenue/billing/payment-methods", revision);
  const command = useMutation(() => setRevision(v => v + 1));
  async function add(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const data = new FormData(event.currentTarget);
    const result = await command.run("revenue/billing/payment-methods", { code: fv(data, "code").toUpperCase(), name: fv(data, "name"), settlement: "noncash", requires_reference: fv(data, "requires_reference") === "yes", sort_order: Number(fv(data, "sort_order") || 100) }, "Cara bayar ditambahkan.", "POST", false);
    if (result) setAdding(false);
  }
  async function toggle(row: PaymentMethod) {
    if (!row.id) {
      command.setError("Tambahkan satu cara bayar dulu untuk menyimpan daftar bawaan sebagai milik fasilitas, lalu ubah statusnya.");
      return;
    }
    await command.run(`revenue/billing/payment-methods/${row.id}`, { version: row.version, active: !row.active }, row.active ? `${row.name} dinonaktifkan.` : `${row.name} diaktifkan.`, "PATCH", false);
  }
  return <Panel title="Cara bayar kasir">
    <Text fontSize="12px" mb="3">Tunai memakai shift kas. Cara bayar non-tunai dicatat manual dengan nomor referensi dan masuk ke akun bank untuk direkonsiliasi. Belum terhubung langsung ke bank atau mesin EDC.</Text>
    <Feedback error={command.error || list.error} message={command.message} />
    {(list.data?.items ?? []).map(row => <HStack key={row.code} justify="space-between" borderTop="1px solid #DBE1E6" py="2" flexWrap="wrap">
      <Box><Text fontSize="sm" fontWeight="600">{row.name} <Text as="span" fontSize="11px" color="#44525E">{row.code}</Text></Text>
        <Text fontSize="12px">{row.settlement === "cash" ? "Tunai · shift kas" : `Non-tunai · ${row.requires_reference ? "referensi wajib" : "referensi opsional"}`} · {row.active ? "aktif" : "nonaktif"}</Text></Box>
      {canEdit && row.settlement === "noncash" && <Button size="xs" variant="outline" disabled={command.busy} onClick={() => toggle(row)}>{row.active ? "Nonaktifkan" : "Aktifkan"}</Button>}
    </HStack>)}
    {canEdit && !adding && <Button size="sm" mt="3" variant="outline" onClick={() => setAdding(true)}>Tambah cara bayar non-tunai</Button>}
    {canEdit && adding && <form onSubmit={add}><fieldset disabled={command.busy} style={{ border: 0, padding: 0, minWidth: 0, marginTop: 12 }}>
      <TextField name="code" label="Kode (huruf besar, mis. EWALLET)" maxLength={32} required />
      <TextField name="name" label="Nama yang tampil di kasir" maxLength={80} required />
      <Select name="requires_reference" label="Nomor referensi" initial="yes" options={[{ value: "yes", label: "Wajib" }, { value: "no", label: "Opsional" }]} />
      <TextField name="sort_order" label="Urutan tampil (0–999)" type="number" initial="60" />
      <HStack mt="3"><Button type="submit" size="sm" loading={command.busy}>Simpan</Button><Button size="sm" variant="ghost" onClick={() => setAdding(false)}>Batal</Button></HStack>
    </fieldset></form>}
  </Panel>;
}
