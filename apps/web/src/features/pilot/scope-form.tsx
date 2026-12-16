"use client";

import { useState, type FormEvent } from "react";
import { Box, Button, Grid, HStack, Text } from "@chakra-ui/react";
import { Confirmation, Evidence, Feedback, FormButtons, fv, Narrative, Panel, Select, TextField, useDetail, useFormDirty, utcInput } from "@/features/billing/shared";
import { capabilityLabels, purposeLabels, type Capability, type Catalog, type Release, type SOP } from "./types";
import { localTime, splitValues } from "./shared";

type Save = (input: Record<string, unknown>) => Promise<boolean>;
type Unit = { id: string; name: string; code: string; active: boolean };
const requiredDependencies: Record<string, string[]> = { bpjs_jkn: ["vclaim", "eklaim"], payment_digital: ["payment_gateway"], satusehat: ["satusehat"], pacs: ["pacs"] };
const blankCapability = (code: string): Capability => ({ code, status: "partial", requirement_status: "partial", requirement_ids: [], acceptance_criteria: "", reason: "", required_integrations: requiredDependencies[code] ?? [] });

export function ScopeForm({ catalog, item, busy, save, cancel }: { catalog: Catalog; item?: Release; busy: boolean; save: Save; cancel: () => void }) {
  const markDirty = useFormDirty();
  const [capabilities, setCapabilities] = useState<Capability[]>(item?.capabilities ?? []);
  const [purpose, setPurpose] = useState(item?.purpose ?? "engineering_rehearsal");
  const [unitID, setUnitID] = useState(item?.unit_id ?? "");
  const [environment, setEnvironment] = useState(item?.target_environment ?? "development");
  const [sops, setSops] = useState<string[]>(item?.sop_document_ids ?? []);
  const [error, setError] = useState("");
  const [plannedTimes] = useState(() => ({ starts: localTime(item?.starts_at ?? new Date(Date.now() + 3600000).toISOString()), ends: localTime(item?.ends_at ?? new Date(Date.now() + 86400000).toISOString()) }));
  const units = useDetail<{ items: Unit[] }>("master/organization/units?limit=100");
  const sopRefs = useDetail<{ items: SOP[] }>("governance/documents?type=sop&status=active&limit=100");
  const update = (index: number, changes: Partial<Capability>) => {
    setCapabilities(rows => rows.map((row, i) => i === index ? { ...row, ...changes } : row));
    markDirty(true);
  };
  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault(); setError("");
    try {
      const data = new FormData(event.currentTarget);
      if (!capabilities.some(row => row.status !== "excluded")) throw new Error("Sertakan sedikitnya satu kapabilitas pada paket pilot.");
      if (purpose === "engineering_rehearsal" && environment === "production") throw new Error("Latihan engineering memerlukan lingkungan development atau staging.");
      const input = {
        code: item?.code ?? fv(data, "code"), name: fv(data, "name"), unit_id: fv(data, "unit_id"), purpose,
        target_environment: environment, starts_at: utcInput(fv(data, "starts_at")), ends_at: utcInput(fv(data, "ends_at")),
        capabilities, sop_document_ids: sops, support_contact: fv(data, "support_contact"), rollback_plan: fv(data, "rollback_plan"),
        reason: fv(data, "reason"), evidence_ref: fv(data, "evidence_ref"), ...(item ? { version: item.version } : {})
      };
      // Code is an immutable creation field; the update contract omits it.
      if (item) delete (input as Partial<typeof input>).code;
      await save(input);
    } catch (e) { setError(e instanceof Error ? e.message : "Isian cakupan belum lengkap."); }
  }
  return <Panel title={item ? "Ubah cakupan draft" : "Buat paket pilot"}><Feedback error={error || units.error || sopRefs.error} />{(units.loading || sopRefs.loading) && <Text fontSize="12px" mb="4">Memuat referensi unit dan SOP…</Text>}<form onSubmit={submit}><fieldset disabled={busy || units.loading || sopRefs.loading || !!units.error || !!sopRefs.error} style={{ border: 0, padding: 0, minWidth: 0 }}>
    <Grid templateColumns={{ base: "1fr", md: "repeat(2,minmax(0,1fr))" }} gap="4">
      <TextField name="code" label="Kode paket" initial={item?.code} disabled={!!item} required maxLength={64} />
      <TextField name="name" label="Nama paket pilot" initial={item?.name} required maxLength={200} />
      <Select name="unit_id" label="Unit pilot" value={unitID} onChange={setUnitID} options={(units.data?.items ?? []).filter(row => row.active).map(row => ({ value: row.id, label: `${row.code} · ${row.name}` }))} />
      <Select name="purpose" label="Tujuan paket" value={purpose} onChange={value => { setPurpose(value as Release["purpose"]); if (value === "operational_pilot") setEnvironment("production"); else if (environment === "production") setEnvironment("development"); }} options={Object.entries(purposeLabels).map(([value, label]) => ({ value, label }))} />
      <Select name="target_environment" label="Lingkungan tujuan" value={environment} onChange={value => setEnvironment(value as Release["target_environment"])} options={[{ value: "development", label: "Development" }, { value: "staging", label: "Staging" }, { value: "production", label: "Production" }]} />
      <TextField name="support_contact" label="Kontak bantuan / penanggung jawab" initial={item?.support_contact} required maxLength={500} hint="Kontak internal yang benar-benar ditugaskan untuk cakupan ini." />
      <TextField name="starts_at" label="Mulai rencana (WIB)" type="datetime-local" initial={plannedTimes.starts} required />
      <TextField name="ends_at" label="Akhir rencana (WIB)" type="datetime-local" initial={plannedTimes.ends} required />
    </Grid>
    <Text fontSize="12px" mt="4" color="fg.muted">Lingkungan yang dipilih adalah batas rencana. Kesiapan aktual tetap diperiksa server; pilihan ini tidak mengubah lingkungan aplikasi atau mengaktifkan unit.</Text>
    <Text as="h3" fontSize="15px" fontWeight="600" mt="7" mb="4">Matriks kapabilitas dan requirement</Text>
    {capabilities.map((row, index) => <Box key={`${row.code}-${index}`} border="1px solid #DAE1E7" borderRadius="lg" p="4" mb="4" data-capability-index={index}>
      <Grid templateColumns={{ base: "1fr", md: "repeat(3,minmax(0,1fr))" }} gap="4">
        <Select name={`capability_${index}_code`} label="Kapabilitas" value={row.code} onChange={code => update(index, { code, required_integrations: [...new Set([...row.required_integrations, ...(requiredDependencies[code] ?? [])])] })} options={catalog.capabilities.filter(option => option.code === row.code || !capabilities.some(other => other.code === option.code)).map(option => ({ value: option.code, label: option.name }))} />
        <Select name={`capability_${index}_status`} label="Cakupan layanan" value={row.status} onChange={status => update(index, { status: status as Capability["status"], requirement_status: status === "excluded" ? "excluded" : status === "partial" || row.requirement_status === "excluded" ? "partial" : row.requirement_status })} options={["enabled", "partial", "excluded"].map(value => ({ value, label: capabilityLabels[value] }))} />
        <Select name={`capability_${index}_requirement_status`} label="Pemenuhan requirement" value={row.requirement_status} onChange={status => update(index, { requirement_status: status as Capability["requirement_status"] })} options={(row.status === "excluded" ? ["excluded"] : row.status === "partial" ? ["partial"] : ["met", "partial"]).map(value => ({ value, label: capabilityLabels[value] }))} />
      </Grid>
      <TextField name={`capability_${index}_requirements`} label="ID requirement terkait" initial={row.requirement_ids.join(", ")} onChange={value => update(index, { requirement_ids: splitValues(value) })} required maxLength={1500} hint="Pisahkan dengan koma; gunakan ID FR dari BRS yang benar-benar ditelaah." />
      <TextField name={`capability_${index}_acceptance`} label="Kriteria penerimaan" value={row.acceptance_criteria} onChange={value => update(index, { acceptance_criteria: value })} required maxLength={4000} />
      <TextField name={`capability_${index}_reason`} label="Batas cakupan / alasan" value={row.reason} onChange={value => update(index, { reason: value })} required maxLength={2000} />
      <Text fontSize="12px" fontWeight="600" mt="4" mb="2">Integrasi yang diperlukan</Text>
      <HStack gap="4" flexWrap="wrap">{catalog.runtime.integrations.map(integration => {
        const mandatory = (requiredDependencies[row.code] ?? []).includes(integration.code);
        return <Box as="label" key={integration.code} display="flex" alignItems="start" gap="2" fontSize="12px"><input type="checkbox" name={`capability_${index}_integration_${integration.code}`} checked={row.required_integrations.includes(integration.code) || mandatory} disabled={mandatory} onChange={event => update(index, { required_integrations: event.target.checked ? [...new Set([...row.required_integrations, integration.code])] : row.required_integrations.filter(value => value !== integration.code) })} /><span>{integration.code}{mandatory ? " · wajib" : ""}</span></Box>;
      })}</HStack>
      <Button type="button" size="xs" variant="ghost" mt="4" onClick={() => { setCapabilities(rows => rows.filter((_, i) => i !== index)); markDirty(true); }}>Hapus kapabilitas dari draft</Button>
    </Box>)}
    <Button type="button" size="sm" variant="outline" disabled={capabilities.length >= Math.min(30, catalog.capabilities.length)} onClick={() => { const next = catalog.capabilities.find(option => !capabilities.some(row => row.code === option.code)); if (next) { setCapabilities(rows => [...rows, blankCapability(next.code)]); markDirty(true); } }}>Tambahkan kapabilitas</Button>
    <Text as="h3" fontSize="15px" fontWeight="600" mt="7" mb="3">SOP yang menjadi acuan</Text>
    {(sopRefs.data?.items ?? []).filter(sop => sop.status === "active").map(sop => <Box as="label" key={sop.id} display="flex" gap="3" alignItems="start" my="3" fontSize="12px"><input type="checkbox" name={`sop_${sop.id}`} checked={sops.includes(sop.id)} onChange={event => setSops(current => event.target.checked ? [...current, sop.id] : current.filter(id => id !== sop.id))} /><span>{sop.code} · {sop.title} · r{sop.revision}</span></Box>)}
    {sops.filter(id => !(sopRefs.data?.items ?? []).some(row => row.id === id)).map(id => <Box as="label" key={id} display="flex" gap="3" alignItems="start" my="3" fontSize="12px"><input type="checkbox" checked onChange={() => setSops(current => current.filter(value => value !== id))} /><span>Referensi SOP tersimpan {id} — periksa status sumber sebelum penelaahan.</span></Box>)}
    <Text fontSize="12px" color="fg.muted">Referensi menampilkan paling banyak100 unit/SOP per pemuatan. SOP yang belum tersedia dapat disiapkan melalui kontrol dokumen; draft belum memenuhi gate sampai sumber efektif diterima.</Text>
    <Narrative name="rollback_plan" label="Rencana penghentian dan pemulihan" initial={item?.rollback_plan} required minLength={10} maxLength={4000} />
    <Evidence /><Confirmation>Saya mencocokkan unit, cakupan, requirement dan rencana. Penyimpanan draft belum menjadi persetujuan pilot RS atau aktivasi layanan.</Confirmation>
    <FormButtons busy={busy} cancel={cancel} label={item ? "Simpan cakupan draft" : "Simpan paket pilot"} />
  </fieldset></form></Panel>;
}
