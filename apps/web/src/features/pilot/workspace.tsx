"use client";

import Link from "next/link";
import { useState } from "react";
import { useRouter } from "next/navigation";
import { Box, Button, HStack, Text } from "@chakra-ui/react";
import { Notice, PageIntro, useSession } from "@/components/platform/shell";
import { Datum, Details, Feedback, Pagination, Panel, Select, timeLabel, useDetail, useList, useMutation, useWorkspaceNavigation, WorkspaceState } from "@/features/billing/shared";
import { base, purposeLabels, type Catalog, type Release } from "./types";
import { PilotLinks, PilotStatus, RuntimeView } from "./shared";
import { ScopeForm } from "./scope-form";

function Releases() {
  const [status, setStatus] = useState(""), list = useList<Release>(`${base}/releases`, status ? `&status=${status}` : "");
  return <Panel title="Paket pilot rawat jalan"><HStack gap="4" align="end" flexWrap="wrap"><Select name="release_status" label="Status paket" value={status} required={false} onChange={value => { list.setOffset(0); setStatus(value); }} options={[{ value: "draft", label: "Draft" }, { value: "submitted", label: "Menunggu keputusan" }, { value: "closed", label: "Keputusan tercatat" }]} /><Button size="sm" variant="outline" disabled={list.loading} onClick={list.reload}>Muat ulang paket</Button></HStack><Feedback error={list.error} />{list.loading ? <Text mt="4">Memuat paket pilot…</Text> : !list.items.length ? <Text mt="4" fontSize="12px">Belum ada paket pada halaman dan filter ini.</Text> : list.items.map(item => <Box key={item.id} borderTop="1px solid #DBE1E6" py="5" mt="4" data-record-id={item.id}><HStack justify="space-between" gap="3" flexWrap="wrap"><Text fontSize="15px" fontWeight="600">{item.name}</Text><PilotStatus value={item.status} /></HStack><Details><Datum label="Kode / revisi" value={`${item.code} · r${item.revision}`} /><Datum label="Tujuan" value={purposeLabels[item.purpose]} /><Datum label="Jadwal mulai" value={timeLabel(item.starts_at)} /></Details><Button asChild size="sm" variant="outline"><Link href={`/pilot/releases/${item.id}`}>Buka cakupan dan kesiapan</Link></Button></Box>)}<Pagination offset={list.offset} count={list.items.length} hasMore={list.hasMore} loading={list.loading} change={list.setOffset} /></Panel>;
}
function Content() {
  const session = useSession(), navigation = useWorkspaceNavigation(), router = useRouter();
  const [tab, setTab] = useState("releases"), catalog = useDetail<Catalog>(`${base}/catalog`);
  const command = useMutation(() => {});
  async function create(input: Record<string, unknown>) {
    const result = await command.run<{ item: Release }>(`${base}/releases`, input, "Paket pilot disimpan sebagai draft.");
    if (result) router.push(`/pilot/releases/${result.item.id}`);
    return !!result;
  }
  return <><PageIntro eyebrow="GOVERNANCE / PILOT RAWAT JALAN" title="Persiapan pilot yang dapat ditelaah bersama." description="Cakupan, bukti, masalah dan keputusan tetap terhubung dalam satu paket. Periksa sumber dan kewenangan sebelum menerima sebuah unit untuk operasional." /><PilotLinks /><HStack as="nav" aria-label="Ruang kerja pilot" gap="3" flexWrap="wrap" mb="6">{[["releases", "Paket pilot"], ["create", "Buat paket"], ["runtime", "Kondisi sistem"]].map(([value, label]) => <Button key={value} size="sm" variant={tab === value ? "solid" : "outline"} colorPalette="brand" disabled={navigation.busy || value === "create" && !session.permissions.includes("pilot.write")} onClick={() => { if (navigation.canLeave()) { navigation.clearDirty(); command.clear(); setTab(value); } }}>{label}</Button>)}</HStack><Feedback error={command.error || catalog.error} message={command.message} />{tab === "releases" && <Releases />}{tab === "create" && (catalog.data ? <ScopeForm catalog={catalog.data} busy={command.busy} save={create} cancel={() => setTab("releases")} /> : <Notice>Menunggu katalog kapabilitas dan gate sebelum cakupan dapat disimpan.</Notice>)}{tab === "runtime" && <Panel title="Kondisi sistem dan integrasi">{catalog.data ? <RuntimeView runtime={catalog.data.runtime} /> : <Text>Memuat kondisi sistem…</Text>}<Text fontSize="12px" color="fg.muted" mt="4">Status konfigurasi dan verifikasi berasal dari pemeriksaan server. Pemilihan integrasi pada cakupan belum membuktikan koneksi mitra siap.</Text></Panel>}<Text fontSize="11px" color="fg.muted" lineHeight="1.8" mt="6">Paket latihan engineering hanya berlaku untuk latihan. Penerimaan operasional RS, pelatihan petugas dan aktivasi unit mengikuti bukti serta otorisasi pada cakupan yang disahkan.</Text></>;
}
export function PilotWorkspace() { return useSession().permissions.includes("pilot.read") ? <WorkspaceState>{() => <Content />}</WorkspaceState> : <Notice>Akses persiapan pilot belum diberikan untuk akun ini.</Notice>; }
