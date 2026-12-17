"use client";

import Link from "next/link";
import { useState, type FormEvent } from "react";
import { Box, Button, Grid, HStack, Table, Text } from "@chakra-ui/react";
import { Notice, useSession } from "@/components/platform/shell";
import { apiRequest } from "@/lib/api/client";
import { Confirmation, dateLabel, Datum, Feedback, FormButtons, fv, gridColumns, itemLabel, messageOf, Pagination, Panel, Reason, Select, shortID, Status, TextField, timeLabel, useList, useMutation } from "./shared";
import type { Batch, BatchHistory, BatchImpact, ReferenceData } from "./types";

type BatchDetail = { item: Batch; history: BatchHistory[]; impact: BatchImpact };

function Impact({ detail, isDrug }: { detail: BatchDetail; isDrug: boolean }) {
  const { item, impact } = detail;
  const { permissions } = useSession();
  if (!impact) return null;
  return <Box mt="5" p="4" borderRadius="lg" bg={item.status === "recalled" ? "orange.50" : "gray.50"}>
    <Text fontWeight="semibold" fontSize="sm" mb="3">Dampak batch di seluruh lokasi</Text>
    <Grid templateColumns={gridColumns} gap="3">
      <Datum label="Stok fisik di lokasi" value={impact.on_hand} />
      <Datum label="Lokasi dengan stok" value={impact.location_count} />
      <Datum label="Reservasi aktif" value={impact.reserved + " · " + impact.active_reservations + " reservasi"} />
      <Datum label="Dalam perjalanan" value={impact.in_transit} />
      <Datum label="Pengeluaran bruto" value={impact.issued} />
      <Datum label="Dimusnahkan" value={impact.destroyed} />
    </Grid>
    <Text fontSize="xs" mt="3">Jumlah dalam satuan dasar. Pengeluaran bruto belum dikurangi retur.</Text>
    {item.status === "recalled" && <Text fontSize="sm" mt="2">Periksa pengiriman yang masih dalam perjalanan dan reservasi aktif. Cocokkan barang di setiap lokasi dengan catatan mutasi.</Text>}
    <HStack flexWrap="wrap" mt="4">
      <Button asChild size="xs" variant="outline"><Link href={"/supply?tab=transfers&filter=in_transit&batch=" + item.id}>Transfer berjalan</Link></Button>
      <Button asChild size="xs" variant="outline"><Link href={"/supply?tab=reservations&batch=" + item.id}>Reservasi</Link></Button>
      <Button asChild size="xs" variant="outline"><Link href={"/supply?tab=ledger&batch=" + item.id}>Ledger batch</Link></Button>
      {isDrug
        ? permissions.includes("pharmacy.dispensing.read") && <Button asChild size="xs" variant="outline"><Link href="/dispensing">Penelusuran obat di Farmasi</Link></Button>
        : <Button asChild size="xs" variant="outline"><Link href={"/supply?tab=disposals&batch=" + item.id}>Pemusnahan</Link></Button>}
    </HStack>
  </Box>;
}

export function Batches({ refs, refsLoading, refresh, initialFilter }: { initialFilter?: string; refs: ReferenceData; refsLoading: boolean; refresh: () => void }) {
  const session = useSession(), canWrite = session.permissions.includes("supply.write"), canReview = session.permissions.includes("supply.review"), [filter, setFilter] = useState(initialFilter === "recalled" ? "recalled" : "");
  const list = useList<Batch>("batches", filter ? "&status=" + filter : "");
  const [form, setForm] = useState(false), [itemID, setItemID] = useState(""), [status, setStatus] = useState("quarantine"), [detail, setDetail] = useState<BatchDetail | null>(null), [detailLoading, setDetailLoading] = useState(false), [detailError, setDetailError] = useState(""), [action, setAction] = useState<{ batch: Batch; status: string } | null>(null);
  const item = refs.items.find(row => row.id === itemID), command = useMutation(() => { list.reload(); refresh(); });
  async function open(row: Batch) { setDetailLoading(true); setDetailError(""); setAction(null); setDetail(null); try { setDetail(await apiRequest<BatchDetail>(`supply/batches/${row.id}`)); } catch (error) { setDetailError(messageOf(error)); } finally { setDetailLoading(false); } }
  async function create(event: FormEvent<HTMLFormElement>) { event.preventDefault(); const data = new FormData(event.currentTarget);
    if (!item || refsLoading) { command.setError("Pilih item dari referensi persediaan aktif."); return; }
    const result = await command.run<{ item: Batch }>("batches", { item_id: itemID, code: fv(data, "code"), serial_number: fv(data, "serial_number"), expires_on: fv(data, "expires_on") || null, status, evidence_ref: fv(data, "evidence_ref"), reason: fv(data, "reason") }, "Batch disimpan. Pembuatan batch belum menambah stok fisik."); if (result) { setForm(false); await open(result.item); }
  }
  async function updateStatus(event: FormEvent<HTMLFormElement>) { event.preventDefault(); if (!action) return; const data = new FormData(event.currentTarget); const result = await command.run<{ item: Batch }>(`batches/${action.batch.id}/status`, { version: action.batch.version, status: action.status, reason: fv(data, "reason"), evidence_ref: fv(data, "evidence_ref") }, "Status batch diperbarui. Riwayat dan reservasi yang sudah ada tetap dapat ditelusuri."); if (result) { setAction(null); await open(result.item); } }
  return <><Feedback error={command.error || list.error || detailError} message={command.message} /><Panel title="Batch, serial dan kelayakan stok"><HStack justify="space-between" gap="3" flexWrap="wrap" mb="5"><Text fontSize="12px" color="fg.muted" maxW="650px">Karantina, recall dan kedaluwarsa memblokir stok tersedia. Pelepasan karantina memerlukan bukti inspeksi serta reviewer berbeda. Recall tidak dapat dilepas.</Text>{canWrite && <Button size="sm" colorPalette="brand" disabled={command.busy} onClick={() => { setForm(true); setAction(null); setItemID(""); setStatus("quarantine"); command.clear(); }}>Buat batch / serial</Button>}</HStack>
      <HStack mb="4" flexWrap="wrap">
        {[["", "Semua batch"], ["recalled", "Recall"], ["quarantine", "Karantina"], ["released", "Dirilis"]].map(([value, label]) =>
          <Button key={value} size="xs" colorPalette="brand" variant={filter === value ? "solid" : "outline"}
            aria-pressed={filter === value} disabled={!!action || form || detailLoading || command.busy}
            onClick={() => { setDetail(null); setFilter(value); list.setOffset(0); }}>
            {label}
          </Button>)}
      </HStack>
      {list.loading ? <Text fontSize="13px">Memuat batch…</Text> : <Box overflowX="auto"><Table.Root size="sm"><Table.Header><Table.Row>{["Batch / item", "Serial", "Kedaluwarsa", "Status / versi", "Aksi"].map(label => <Table.ColumnHeader key={label}>{label}</Table.ColumnHeader>)}</Table.Row></Table.Header><Table.Body>{list.items.map(row => <Table.Row key={row.id}><Table.Cell><Text fontWeight="600">{row.code}</Text><Text fontSize="11px" color="fg.muted">{itemLabel(refs, row.item_id)}</Text></Table.Cell><Table.Cell fontSize="12px">{row.serial_number || "—"}</Table.Cell><Table.Cell whiteSpace="nowrap">{dateLabel(row.expires_on)}</Table.Cell><Table.Cell><Status value={row.status} /><Text fontSize="11px" mt="1">v{row.version}</Text></Table.Cell><Table.Cell><Button size="xs" variant="outline" disabled={command.busy || detailLoading || !!action || form} onClick={() => void open(row)}>Detail / status</Button></Table.Cell></Table.Row>)}</Table.Body></Table.Root></Box>}{!list.loading && !list.items.length && <Notice>Tidak ada batch pada halaman atau filter ini.</Notice>}<Pagination offset={list.offset} count={list.items.length} loading={list.loading || command.busy} change={list.setOffset} /></Panel>
    {form && <Panel title="Buat batch atau serial"><form onSubmit={create}><fieldset disabled={command.busy} style={{ border: 0, padding: 0, minWidth: 0 }}><Grid templateColumns={gridColumns} gap="4"><Select name="item_id" label="Item persediaan aktif" value={itemID} onChange={setItemID} disabled={refsLoading} options={refs.items.filter(row => row.active).map(row => ({ value: row.id, label: `${row.code} · ${row.name}` }))} /><TextField name="code" label="Kode batch" required maxLength={64} /><Select name="status" label="Status awal batch" value={status} onChange={setStatus} options={[{ value: "quarantine", label: "Karantina — menunggu inspeksi" }, { value: "released", label: "Layak pakai — bukti sudah ditelaah" }]} /></Grid><Grid key={itemID} templateColumns={gridColumns} gap="4" mt="5"><TextField name="serial_number" label="Nomor serial individual" required={item?.serial_tracked} hint={item?.serial_tracked ? "Wajib, satu unit per serial unik." : "Kosongkan untuk item tanpa pelacakan serial."} /><TextField name="expires_on" label="Tanggal kedaluwarsa" type="date" required={item?.expiry_required} /><TextField name="evidence_ref" label="Referensi bukti batch / inspeksi" required /></Grid><Reason label="Alasan status awal dan sumber batch" /><Confirmation>Saya telah memeriksa item, batch/serial, kedaluwarsa, bukti dan status awal. Jumlah fisik dicatat terpisah melalui penerimaan.</Confirmation><FormButtons busy={command.busy} disabled={refsLoading || !item} label="Simpan batch" cancel={() => setForm(false)} /></fieldset></form></Panel>}
    {detail && <Panel title={`Detail batch ${detail.item.code}`}><Grid templateColumns={gridColumns} gap="4"><Datum label="Item" value={itemLabel(refs, detail.item.item_id)} /><Datum label="Serial" value={detail.item.serial_number || "—"} /><Datum label="Kedaluwarsa" value={dateLabel(detail.item.expires_on)} /><Datum label="Status / versi" value={`${detail.item.status} / v${detail.item.version}`} /><Datum label="Pencatat status terakhir" value={shortID(detail.item.status_by)} /><Datum label="Diperbarui" value={timeLabel(detail.item.updated_at)} /></Grid>
      <Impact detail={detail} isDrug={refs.items.some(item => item.id === detail.item.item_id && item.kind === "drug")} />
      <HStack gap="2" flexWrap="wrap" mt="5">{canReview && detail.item.status === "released" && <Button size="sm" variant="outline" disabled={command.busy} onClick={() => { setAction({ batch: detail.item, status: "quarantine" }); setForm(false); command.clear(); }}>Karantina batch</Button>}{canReview && detail.item.status !== "recalled" && <Button size="sm" variant="outline" disabled={command.busy} onClick={() => { setAction({ batch: detail.item, status: "recalled" }); setForm(false); command.clear(); }}>Catat recall</Button>}{canReview && detail.item.status === "quarantine" && detail.item.status_by !== session.user.id && <Button size="sm" colorPalette="brand" disabled={command.busy} onClick={() => { setAction({ batch: detail.item, status: "released" }); setForm(false); command.clear(); }}>Tinjau pelepasan karantina</Button>}</HStack>{detail.item.status === "quarantine" && detail.item.status_by === session.user.id && <Text fontSize="12px" color="fg.muted" mt="4">Pelepasan karantina memerlukan reviewer berwenang yang berbeda dari pencatat karantina.</Text>}<Text fontSize="13px" fontWeight="600" mt="6" mb="3">Histori status dan bukti</Text>{(detail.history ?? []).map(row => <Box key={row.id} p="3" borderTop="1px solid #DEE4E7"><Text fontSize="12px">{row.action ?? row.status ?? row.snapshot?.status ?? "Perubahan batch"} · {timeLabel(row.occurred_at)}</Text><Text fontSize="12px" mt="1">{row.reason}</Text><Text fontSize="11px" color="fg.muted" overflowWrap="anywhere">Bukti {row.evidence_ref || "—"} · actor {shortID(row.actor_id)}</Text></Box>)}<Button size="sm" variant="ghost" mt="4" onClick={() => setDetail(null)}>Tutup detail</Button></Panel>}
    {action && <Panel title={{ released: "Review pelepasan karantina", quarantine: "Karantina batch", recalled: "Catat recall batch" }[action.status]}><Text fontSize="13px" mb="4">Batch {action.batch.code} · {itemLabel(refs, action.batch.item_id)} · v{action.batch.version}</Text><form onSubmit={updateStatus}><TextField name="evidence_ref" label={action.status === "released" ? "Referensi bukti inspeksi independen" : "Referensi bukti status batch"} required /><Reason label={action.status === "released" ? "Hasil review kelayakan dan alasan pelepasan" : "Alasan pemblokiran batch"} /><Confirmation>{action.status === "released" ? "Saya telah memverifikasi kelayakan stok secara independen. Status layak tidak mengabaikan tanggal kedaluwarsa atau reservasi." : "Saya telah memeriksa bukti pemblokiran. Stok dan reservasi terdampak akan saya tindaklanjuti; recall tidak dapat dilepas."}</Confirmation><FormButtons busy={command.busy} label={action.status === "released" ? "Setujui pelepasan" : action.status === "quarantine" ? "Konfirmasi karantina" : "Konfirmasi recall"} cancel={() => setAction(null)} /></form></Panel>}
  </>;
}
