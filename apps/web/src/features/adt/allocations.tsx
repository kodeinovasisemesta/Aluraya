"use client";

import Link from "next/link";
import { useState } from "react";
import { Button, HStack, Text } from "@chakra-ui/react";
import { useSession } from "@/components/platform/shell";
import { Datum, Details, Feedback, Pagination, Panel, Select, timeLabel, useDetail, useList, useMutation, useWorkspaceNavigation, utcInput } from "@/features/billing/shared";
import { adtBase, AcuteStatus, episodeBase, uuid } from "@/features/episodes/shared";
import type { EpisodeDetail } from "@/features/episodes/types";
import { ADTForm, AllocationView, EpisodeIdentity, HistoryView, type InputField } from "./shared";
import { contextFor, type Allocation, type AllocationDetail, type Policy, type Tariff } from "./types";

type Action = "expire" | "exit" | "room-charge";
const labels: Record<Action, string> = { expire: "Catat berakhirnya reservasi", exit: "Catat keluar fisik", "room-charge": "Catat biaya kamar dari sumber" };


export function Allocations({ selected, select }: { selected: string; select: (id: string) => void }) {
  const session = useSession(), navigation = useWorkspaceNavigation(), [status, setStatus] = useState(""), [revision, setRevision] = useState(0), [action, setAction] = useState<Action | null>(null);
  const list = useList<Allocation>(`${adtBase}/allocations`, status ? `&status=${status}` : ""), detail = useDetail<AllocationDetail>(`${adtBase}/allocations/${selected}`, revision, !!selected);
  const context = useDetail<EpisodeDetail>(`${episodeBase}/${detail.data?.item.episode_id ?? ""}/context`, revision, !!detail.data?.item.episode_id);
  const policies = useDetail<{ items: Policy[] }>(`${adtBase}/room-policies?limit=100&offset=0`, revision);
  const coverage = context.data?.coverage;
  const pending = !coverage || !["self_pay", "contract_reference"].includes(coverage.pricing_status);
  const tariffs = useDetail<{ items: Tariff[] }>(`${adtBase}/allocations/${selected}/tariffs`, revision, action === "room-charge" && !!selected && !pending);
  const coverageLabel = coverage?.pricing_status === "self_pay" ? "Umum" :
    [coverage?.guarantor_name || coverage?.guarantor_id, coverage?.contract_name || coverage?.contract_id].filter(Boolean).join(" · ");
  const command = useMutation(() => { setAction(null); setRevision(value => value + 1); list.reload(); }, true), canWrite = session.permissions.includes("adt.write"), item = detail.data?.item;
  function inspect(id: string) { if (navigation.canLeave()) { navigation.clearDirty(); command.clear(); setAction(null); select(id); } }
  function open(next: Action) { if (navigation.canLeave()) { navigation.clearDirty(); command.clear(); setAction(next); } }
  const roomTariffs = tariffs.data?.items ?? [];
  let fields: InputField[] = [];
  if (action === "exit") fields = [{ name: "effective_at", label: "Waktu keluar fisik sebenarnya (WIB)", type: "datetime-local" }];
  if (action === "room-charge") fields = [{ name: "policy_id", label: "Kebijakan satuan pemakaian yang disetujui", type: "select", options: policies.data?.items.filter(row => row.status === "active").map(row => ({ value: row.id, label: `${row.name} · ${row.mode === "per_hour_ceiling" ? "per jam" : "per 24 jam"}` })) ?? [] }, { name: "tariff_id", label: "Tarif kamar sesuai sumber", type: "select", required: false, options: roomTariffs.map(row => ({ value: row.id, label: `${row.code} · ${row.name}` })) }, { name: "tariff_reference_id", label: "Pengenal tarif historis lain (opsional)", required: false, maxLength: 36, hint: "Gunakan bila tarif sah belum ada pada 100 referensi yang dimuat. Owner memeriksa tanggal, sumber dan kelas." }];
  async function save(data: Record<string, string>) {
    if (!item || !context.data || !action) return;
    let extra: Record<string, unknown> = {};
    if (action === "exit") extra = { effective_at: utcInput(data.effective_at) };
    if (action === "room-charge") {
      const tariffID = data.tariff_reference_id || data.tariff_id;
      if (!uuid(tariffID)) throw new Error("Pilih tarif kamar sah atau isi pengenal tarif historis yang benar.");
      if (pending) throw new Error("Lengkapi cara bayar pada ringkasan episode.");
      extra = { policy_id: data.policy_id, tariff_id: tariffID };
    }
    await command.run(`${adtBase}/allocations/${item.id}/${action}`, { ...contextFor(context.data), version: item.version, reason: data.reason, evidence_ref: data.evidence_ref, ...extra }, action === "room-charge" ? "Charge kamar tercatat satu kali dari pemakaian fisik dan kebijakan yang disetujui." : action === "exit" ? "Keluar fisik tercatat bersama penutupan lokasi; bed memerlukan pembersihan." : "Reservasi kedaluwarsa ditutup dengan histori yang dipertahankan.");
  }
  return <><Panel title="Sumber penempatan, keluar dan biaya kamar"><HStack gap="4" align="end" flexWrap="wrap"><Select name="allocation_status" label="Status sumber bed" value={status} onChange={value => { list.setOffset(0); setStatus(value); }} required={false} options={[{ value: "reserved", label: "Direservasi" }, { value: "occupied", label: "Sedang dipakai" }, { value: "closed", label: "Pemakaian ditutup" }, { value: "expired", label: "Kedaluwarsa" }, { value: "cancelled", label: "Dibatalkan" }]} /><Button size="sm" variant="outline" disabled={command.busy} onClick={() => { if (navigation.canLeave()) { navigation.clearDirty(); setAction(null); setRevision(value => value + 1); list.reload(); } }}>Muat ulang penempatan</Button></HStack><Feedback error={list.error || detail.error || context.error || command.error} message={command.message} />{list.loading ? <Text mt="4">Memuat sumber penempatan…</Text> : list.items.length ? list.items.map(row => <AllocationView key={row.id} item={row}><Button size="sm" variant="outline" disabled={command.busy} onClick={() => inspect(row.id)}>Buka sumber dan tindakan</Button></AllocationView>) : <Text fontSize="12px" mt="4">Belum ada sumber bed pada halaman/filter ini.</Text>}<Pagination offset={list.offset} count={list.items.length} hasMore={list.hasMore} loading={list.loading} change={list.setOffset} /></Panel>{item && <><Panel title="Konteks penempatan yang ditelaah">{context.data ? <EpisodeIdentity detail={context.data} /> : <Text fontSize="12px">Memuat identitas dan episode aktif…</Text>}<AllocationView item={item} /><HStack gap="3" flexWrap="wrap"><Button size="sm" variant="outline" disabled={!canWrite || command.busy || !context.data || item.status !== "reserved" || item.effective_status !== "expired"} onClick={() => open("expire")}>Tutup reservasi yang kedaluwarsa</Button><Button size="sm" colorPalette="brand" disabled={!canWrite || command.busy || !context.data || item.status !== "occupied" || context.data.item.clinical_outcome === "pending"} onClick={() => open("exit")}>Catat pasien keluar fisik</Button><Button size="sm" variant="outline" disabled={!canWrite || command.busy || !context.data || item.status !== "closed" || !item.occupied_at || !item.exited_at || !!item.charge_id} onClick={() => open("room-charge")}>Hitung dan catat biaya kamar</Button>{item.charge_id && <Button asChild size="sm" variant="outline"><Link href={`/revenue/charges/${item.charge_id}`}>Buka charge kamar</Link></Button>}</HStack><Details><Datum label="Hasil klinis episode"><AcuteStatus value={context.data?.item.clinical_outcome} /></Datum><Datum label="Waktu masuk fisik" value={timeLabel(item.occupied_at)} /><Datum label="Waktu keluar sumber" value={timeLabel(item.exited_at)} /></Details><Text fontSize="12px" color="fg.muted">Keluar fisik tidak menunggu tagihan lunas. Setelah sumber ditutup, biaya dihitung dari durasi pemakaian fisik yang sah; durasi hold/reservasi tidak dibebankan sebagai kamar.</Text></Panel>{action && context.data && <ADTForm key={`${item.id}:${item.version}:${action}`} title={labels[action]} busy={command.busy} save={save} cancel={() => { navigation.clearDirty(); setAction(null); }} fields={fields} label={action === "room-charge" ? "Konfirmasi charge kamar sumber ini" : action === "exit" ? "Konfirmasi keluar fisik pasien" : "Konfirmasi expiry reservasi"} disabled={action === "room-charge" && (policies.loading || tariffs.loading || pending || !!policies.error || !!tariffs.error)} description={action === "room-charge" ? pending ? "Lengkapi cara bayar pada ringkasan episode sebelum mencatat biaya kamar." : "Cara bayar mengikuti episode (" + coverageLabel + "). Pilih kebijakan yang disetujui dan tarif yang berlaku saat pelayanan. Jumlah satuan dihitung server dari interval pemakaian nyata; nilai pasien/penjamin dan referensi keuangan disimpan bersama charge. Tidak ada input manual jumlah kamar pada formulir ini." : action === "exit" ? "Pastikan hasil klinis sudah dicatat oleh dokter dan pasien benar-benar meninggalkan penempatan. Bed beralih perlu pembersihan, bukan langsung siap." : "Waktu expiry ditetapkan sumber reservasi. Histori interval tetap disimpan untuk pemeriksaan bentrok, termasuk pencatatan terlambat."}><Feedback error={policies.error || tariffs.error} /></ADTForm>}<HistoryView rows={detail.data?.history ?? []} /></>}</>;
}
