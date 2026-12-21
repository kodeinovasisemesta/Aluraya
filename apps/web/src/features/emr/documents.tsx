"use client";

import Link from "next/link";

import { useCallback, useEffect, useState, type FormEvent } from "react";
import { Box, Button, Grid, HStack, Table, Text } from "@chakra-ui/react";
import { Notice, useSession } from "@/components/platform/shell";
import { apiRequest } from "@/lib/api/client";
import {
  Confirmation,
  Datum,
  errorMessage,
  exactDecimal,
  formValue,
  jakartaInput,
  Pagination,
  Panel,
  SelectField,
  shortID,
  Status,
  TextArea,
  TextField,
  timeLabel,
  useIdempotency,
  utcInput
} from "./shared";
import { VisitPicker } from "./visits";
import { teamDocumentKind, visitDocumentKinds, visitPayload, type VisitOptions } from "./visit-rules";
import { dischargePlanKinds, dischargePlanPayload } from "./discharge-plan-rules";
import { DischargePlanFields, DischargePlanView } from "./discharge-plan";
import {
  contextInput,
  documentKindLabels,
  type ClinicalContext,
  type ClinicalDocument,
  type Diagnosis,
  type DocumentContent,
  type DocumentKind,
  type DocumentResult,
  type ListResult,
  type Reference,
  type Vital
} from "./types";

const vitalSpecs: Record<string, { label: string; unit: string }> = {
  weight: { label: "Berat badan", unit: "kg" },
  height: { label: "Tinggi badan", unit: "cm" },
  temperature: { label: "Suhu", unit: "C" },
  heart_rate: { label: "Frekuensi nadi", unit: "beats/min" },
  respiratory_rate: { label: "Frekuensi napas", unit: "breaths/min" },
  systolic_bp: { label: "Tekanan darah sistolik", unit: "mmHg" },
  diastolic_bp: { label: "Tekanan darah diastolik", unit: "mmHg" },
  spo2: { label: "SpO₂", unit: "%" }
};
const emptyContent: DocumentContent = {
  assessment: "",
  subjective: "",
  objective: "",
  plan: "",
  summary: "",
  instructions: "",
  text: "",
  diagnoses: [],
  vitals: []
};

function AcuteContentView({ content }: { content: DocumentContent }) {
  const outcomes: Record<string, string> = {
    discharged: "Pulang klinis",
    referred: "Dirujuk",
    deceased: "Meninggal",
    admitted: "Dilanjutkan rawat inap"
  };
  return (
    <>
      {content.triage && (
        <Box bg="#ECF0F3" p="4" borderRadius="lg" mb="5">
          <Text fontSize="13px" fontWeight="600" mb="3">
            Sumber penilaian triase
          </Text>
          <Grid templateColumns={{ base: "1fr", md: "1fr 1fr" }} gap="4">
            <Datum label="Tingkat menurut protokol" value={content.triage.level_code} />
            <Datum label="Protokol terikat" value={content.triage.protocol_document_id} />
            <Datum label="SHA-256 protokol" value={content.triage.protocol_hash} />
            <Datum
              label="Sumber penilaian"
              value={
                content.triage.source === "manual_clinician" ? "Penilaian manual petugas klinis" : content.triage.source
              }
            />
          </Grid>
        </Box>
      )}
      {content.outcome && (
        <Box bg="#ECF0F3" p="4" borderRadius="lg" mb="5">
          <Text fontSize="13px" fontWeight="600" mb="3">
            Hasil klinis episode
          </Text>
          <Grid templateColumns={{ base: "1fr", md: "1fr 1fr" }} gap="4">
            <Datum label="Hasil" value={outcomes[content.outcome.code] ?? content.outcome.code} />
            <Datum label="Waktu kejadian klinis" value={timeLabel(content.outcome.event_at)} />
            <Datum label="Tujuan / episode lanjutan" value={content.outcome.destination_ref} />
          </Grid>
        </Box>
      )}
    </>
  );
}

export function DocumentContentView({ content }: { content: DocumentContent }) {
  return (
    <>
      <AcuteContentView content={content} />
      {content.discharge_plan && <DischargePlanView plan={content.discharge_plan} />}
      {content.visit && (
        <Box bg="#ECF0F3" p="4" borderRadius="lg" mb="5">
          <Datum label="Kode visite" value={content.visit.code} />
        </Box>
      )}
      <Grid templateColumns={{ base: "1fr", md: "1fr 1fr" }} gap="5">
        {[
          ["Subjektif", content.subjective],
          ["Objektif", content.objective],
          ["Asesmen", content.assessment],
          ["Rencana", content.plan],
          ["Ringkasan", content.summary],
          ["Instruksi", content.instructions],
          ["Isi surat", content.text]
        ]
          .filter(([, value]) => value)
          .map(([label, value]) => (
            <Datum key={label} label={label} value={value} />
          ))}
      </Grid>
      {!!content.diagnoses?.length && (
        <Box mt="5">
          <Text as="h3" fontSize="13px" fontWeight="600" mb="3">
            Diagnosis terstruktur
          </Text>
          {content.diagnoses.map((item, index) => (
            <Text key={`${item.code}:${index}`} fontSize="12px" mb="2">
              {item.snapshot?.name ?? item.code} · {item.code} · {item.role === "primary" ? "Utama" : "Sekunder"}
            </Text>
          ))}
        </Box>
      )}
      {!!content.vitals?.length && (
        <Box mt="5" overflowX="auto">
          <Text as="h3" fontSize="13px" fontWeight="600" mb="3">
            Vital sign
          </Text>
          <Table.Root size="sm">
            <Table.Header>
              <Table.Row>
                <Table.ColumnHeader>Pengukuran</Table.ColumnHeader>
                <Table.ColumnHeader>Nilai / satuan</Table.ColumnHeader>
                <Table.ColumnHeader>Waktu</Table.ColumnHeader>
              </Table.Row>
            </Table.Header>
            <Table.Body>
              {content.vitals.map((item, index) => (
                <Table.Row key={`${item.code}:${index}`}>
                  <Table.Cell>{vitalSpecs[item.code]?.label ?? item.code}</Table.Cell>
                  <Table.Cell>
                    {item.value} {item.unit}
                  </Table.Cell>
                  <Table.Cell>{timeLabel(item.occurred_at)}</Table.Cell>
                </Table.Row>
              ))}
            </Table.Body>
          </Table.Root>
        </Box>
      )}
    </>
  );
}

function DocumentEditor({
  context,
  initial,
  addendum,
  done,
  dirty
}: {
  context: ClinicalContext;
  initial: ClinicalDocument | null;
  addendum: ClinicalDocument | null;
  done: () => Promise<void>;
  dirty: (value: boolean) => void;
}) {
  const session = useSession(),
    key = useIdempotency();
  const [kind, setKind] = useState<DocumentKind>(initial?.kind ?? addendum?.kind ?? "soap"),
    [diagnoses, setDiagnoses] = useState<{ key: string; item?: Diagnosis }[]>(
      () => initial?.content.diagnoses?.map((item, index) => ({ key: `diagnosis:${index}`, item })) ?? []
    ),
    [vitals, setVitals] = useState<{ key: string; item?: Vital; code: string }[]>(
      () => initial?.content.vitals?.map((item, index) => ({ key: `vital:${index}`, item, code: item.code })) ?? []
    ),
    [refs, setRefs] = useState<Reference[]>([]),
    [error, setError] = useState(""),
    [busy, setBusy] = useState(false);
  useEffect(() => {
    let current = true;
    apiRequest<ListResult<Reference>>(
      `emr/encounters/${context.encounter.id}/references?kind=diagnosis&limit=100&offset=0`
    )
      .then(result => {
        if (current) setRefs(result.items ?? []);
      })
      .catch(error => {
        if (current) setError(errorMessage(error));
      });
    return () => {
      current = false;
    };
  }, [context.encounter.id]);
  const content = initial?.content ?? emptyContent;
  const [visitOptions, setVisitOptions] = useState<VisitOptions>();
  useEffect(() => {
    if (kind !== "visit") return;
    let current = true;
    apiRequest<VisitOptions>(`emr/encounters/${context.encounter.id}/visit-options`)
      .then(r => {
        if (current) setVisitOptions(r);
      })
      .catch(error => {
        if (current) setError(errorMessage(error));
      });
    return () => {
      current = false;
    };
  }, [kind, context.encounter.id]);
  async function save(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setError("");
    const data = new FormData(event.currentTarget);
    try {
      const fields = Object.fromEntries(
        ["assessment", "subjective", "objective", "plan", "summary", "instructions", "text"].map(name => [
          name,
          formValue(data, name)
        ])
      );
      const payload = {
        ...contextInput(context),
        ...(initial ? { version: initial.version } : {}),
        kind,
        title: formValue(data, "title"),
        occurred_at: utcInput(formValue(data, "occurred_at")),
        content: {
          ...fields,
          ...(content.triage ? { triage: content.triage } : {}),
          ...(content.outcome ? { outcome: content.outcome } : {}),
          ...(kind === "visit"
            ? {
                visit: visitPayload(
                  formValue(data, "visit_code"),
                  formValue(data, "visit_tariff_id"),
                  visitOptions?.items.find(item => item.code === formValue(data, "visit_code"))
                )
              }
            : {}),
          ...(kind === "discharge_plan"
            ? {
                discharge_plan: dischargePlanPayload(
                  name => formValue(data, name),
                  data.getAll("plan_medication").map(String)
                )
              }
            : {}),
          diagnoses: diagnoses.map((row, index) => ({
            code: formValue(data, `diagnosis_${index}_code`),
            role: formValue(data, `diagnosis_${index}_role`)
          })),
          vitals: vitals.map((row, index) => ({
            code: row.code,
            value: exactDecimal(formValue(data, `vital_${index}_value`)),
            unit: vitalSpecs[row.code]?.unit ?? "",
            occurred_at: utcInput(formValue(data, `vital_${index}_time`))
          }))
        },
        ...(addendum ? { reason: formValue(data, "reason") } : {})
      };
      if (addendum && formValue(data, "reason").length < 10)
        throw new Error("Alasan addendum minimal 10 karakter wajib dicatat.");
      setBusy(true);
      await apiRequest(
        addendum
          ? `emr/documents/${addendum.id}/addenda`
          : initial
            ? `emr/documents/${initial.id}`
            : `emr/encounters/${context.encounter.id}/documents`,
        { method: initial ? "PATCH" : "POST", body: JSON.stringify({ ...payload, idempotency_key: key(payload) }) },
        session.csrf_token
      );
      dirty(false);
      await done();
    } catch (error) {
      setError(errorMessage(error));
    } finally {
      setBusy(false);
    }
  }
  return (
    <Panel title={addendum ? "Draft addendum baru" : initial ? "Sunting draft server" : "Dokumen klinis baru"}>
      {error && <Notice error>{error}</Notice>}
      {addendum && (
        <Notice>
          Addendum merujuk dokumen final “{addendum.title}”. Dokumen asli tetap terkunci; isi di bawah adalah catatan
          tambahan baru.
        </Notice>
      )}
      <form onSubmit={save} onChange={() => dirty(true)}>
        <Grid templateColumns={{ base: "1fr", md: "repeat(3,1fr)" }} gap="5">
          <SelectField
            name="kind"
            label="Jenis dokumen"
            initial={kind}
            required
            options={Object.entries(documentKindLabels)
              .filter(
                ([value]) =>
                  (value !== "visit" || visitDocumentKinds(context.encounter.encounter_kind)) &&
                  (value !== "discharge_plan" || dischargePlanKinds(context.encounter.encounter_kind)) &&
                  teamDocumentKind(value, context.team_role)
              )
              .map(([value, label]) => ({ value, label }))}
            onChange={value => setKind(value as DocumentKind)}
          />
          <TextField
            name="title"
            label="Judul dokumen"
            initial={initial?.title ?? (addendum ? `Addendum: ${addendum.title}` : "")}
            required
          />
          <TextField
            name="occurred_at"
            label="Waktu kejadian / asesmen (WIB)"
            type="datetime-local"
            initial={jakartaInput(initial?.occurred_at ?? new Date().toISOString())}
            required
          />
        </Grid>
        <Grid templateColumns={{ base: "1fr", md: "1fr 1fr" }} gap="5" mt="5">
          {(kind === "soap" || kind === "visit") && (
            <>
              <TextArea name="subjective" label="Subjektif" initial={content.subjective} />
              <TextArea name="objective" label="Objektif" initial={content.objective} />
            </>
          )}
          {(kind === "soap" || kind === "visit" || kind === "assessment") && (
            <TextArea name="assessment" label="Asesmen" initial={content.assessment} />
          )}
          {(kind === "soap" || kind === "visit") && <TextArea name="plan" label="Rencana" initial={content.plan} />}
          {kind === "discharge_summary" && (
            <TextArea name="summary" label="Ringkasan kunjungan" initial={content.summary} />
          )}
          {(kind === "discharge_summary" || kind === "instructions") && (
            <TextArea name="instructions" label="Instruksi pasien" initial={content.instructions} />
          )}
          {kind === "medical_letter" && <TextArea name="text" label="Isi surat medis" initial={content.text} />}
        </Grid>
        {kind === "discharge_plan" && (
          <DischargePlanFields encounterID={context.encounter.id} initial={content.discharge_plan} />
        )}
        {kind === "visit" && !addendum && (
          <VisitPicker
            options={visitOptions}
            initialCode={content.visit?.code}
            initialTariff={content.visit?.tariff_id}
          />
        )}
        <Box mt="6">
          <HStack justify="space-between" flexWrap="wrap" mb="4">
            <Text as="h3" fontWeight="600" fontSize="13px">
              Diagnosis berkode
            </Text>
            <Button
              type="button"
              size="xs"
              variant="outline"
              onClick={() => {
                setDiagnoses(rows => [...rows, { key: crypto.randomUUID() }]);
                dirty(true);
              }}
            >
              Tambah diagnosis
            </Button>
          </HStack>
          {diagnoses.map((row, index) => (
            <Box key={row.key} border="1px solid #DDE4E9" p="4" borderRadius="lg" mb="3">
              <Grid templateColumns={{ base: "1fr", md: "2fr 1fr" }} gap="4">
                <SelectField
                  name={`diagnosis_${index}_code`}
                  label={`Diagnosis ${index + 1}`}
                  initial={row.item?.code}
                  required
                  options={refs.map(item => ({ value: item.code, label: `${item.name} · ${item.code}` }))}
                />
                <SelectField
                  name={`diagnosis_${index}_role`}
                  label={`Peran diagnosis ${index + 1}`}
                  initial={row.item?.role}
                  required
                  options={[
                    { value: "primary", label: "Utama" },
                    { value: "secondary", label: "Sekunder" }
                  ]}
                />
              </Grid>
              <Button
                type="button"
                variant="ghost"
                size="xs"
                mt="2"
                onClick={() => {
                  setDiagnoses(rows => rows.filter(item => item.key !== row.key));
                  dirty(true);
                }}
              >
                Hapus baris diagnosis ini
              </Button>
            </Box>
          ))}
        </Box>
        <Box mt="6">
          <HStack justify="space-between" flexWrap="wrap" mb="4">
            <Text as="h3" fontWeight="600" fontSize="13px">
              Vital sign
            </Text>
            <Button
              type="button"
              size="xs"
              variant="outline"
              onClick={() => {
                setVitals(rows => [...rows, { key: crypto.randomUUID(), code: "" }]);
                dirty(true);
              }}
            >
              Tambah pengukuran
            </Button>
          </HStack>
          {vitals.map((row, index) => (
            <Box key={row.key} border="1px solid #DDE4E9" p="4" borderRadius="lg" mb="3">
              <Grid templateColumns={{ base: "1fr", md: "repeat(3,1fr)" }} gap="4">
                <SelectField
                  name={`vital_${index}_code`}
                  label={`Jenis pengukuran ${index + 1}`}
                  initial={row.code}
                  required
                  options={Object.entries(vitalSpecs).map(([value, spec]) => ({
                    value,
                    label: `${spec.label} · ${spec.unit}`
                  }))}
                  onChange={code =>
                    setVitals(rows => rows.map(item => (item.key === row.key ? { ...item, code } : item)))
                  }
                />
                <TextField
                  name={`vital_${index}_value`}
                  label={`Nilai ${index + 1}${row.code ? ` (${vitalSpecs[row.code]?.unit ?? ""})` : ""}`}
                  initial={row.item?.value}
                  required
                  hint="Angka tepat; titik untuk pecahan, tanpa pemisah ribuan."
                />
                <TextField
                  name={`vital_${index}_time`}
                  label={`Waktu pengukuran ${index + 1} (WIB)`}
                  type="datetime-local"
                  initial={jakartaInput(row.item?.occurred_at ?? new Date().toISOString())}
                  required
                />
              </Grid>
              <Button
                type="button"
                size="xs"
                variant="ghost"
                mt="2"
                onClick={() => {
                  setVitals(rows => rows.filter(item => item.key !== row.key));
                  dirty(true);
                }}
              >
                Hapus baris pengukuran ini
              </Button>
            </Box>
          ))}
        </Box>
        {addendum && (
          <Box mt="5">
            <TextArea name="reason" label="Alasan addendum" required minLength={10} maxLength={1000} />
          </Box>
        )}
        <Confirmation>
          Saya telah mencocokkan pasien dan encounter pada bar konteks, serta memeriksa waktu kejadian, diagnosis dan
          satuan pengukuran sebelum menyimpan.
        </Confirmation>
        <HStack flexWrap="wrap">
          <Button type="submit" size="sm" colorPalette="brand" loading={busy}>
            Simpan draft server
          </Button>
          <Button
            size="sm"
            variant="ghost"
            onClick={() => {
              if (window.confirm("Tutup formulir dan abaikan perubahan dokumen yang belum disimpan?")) {
                dirty(false);
                void done();
              }
            }}
          >
            Tutup formulir
          </Button>
        </HStack>
        <Text fontSize="11px" color="fg.muted" mt="4">
          Draft dapat disimpan sebelum lengkap. Finalisasi memeriksa isian sesuai jenis dokumen dan mengunci versi.
          Pilihan diagnosis memuat maksimal 100 referensi aktif.
        </Text>
      </form>
    </Panel>
  );
}

export function Documents({
  context,
  changed,
  dirty,
  openDocumentID,
  createSOAP
}: {
  createSOAP?: boolean;
  context: ClinicalContext;
  changed: () => Promise<void>;
  dirty: (value: boolean) => void;
  openDocumentID?: string | null;
}) {
  const session = useSession(),
    key = useIdempotency();
  const [items, setItems] = useState<ClinicalDocument[]>([]),
    [offset, setOffset] = useState(0),
    [selected, setSelected] = useState<DocumentResult | null>(null),
    [editing, setEditing] = useState<ClinicalDocument | null | undefined>(createSOAP ? null : undefined),
    [addendum, setAddendum] = useState<ClinicalDocument | null>(null),
    [finalizing, setFinalizing] = useState(false),
    [busy, setBusy] = useState(false),
    [error, setError] = useState(""),
    [message, setMessage] = useState("");
  const load = useCallback(async () => {
    const result = await apiRequest<ListResult<ClinicalDocument>>(
      `emr/encounters/${context.encounter.id}/documents?limit=20&offset=${offset}`
    );
    setItems(result.items ?? []);
  }, [context.encounter.id, offset]);
  const select = useCallback(async (id: string) => {
    setError("");
    try {
      setSelected(await apiRequest<DocumentResult>(`emr/documents/${id}`));
      setFinalizing(false);
    } catch (error) {
      setError(errorMessage(error));
    }
  }, []);
  useEffect(() => {
    void Promise.resolve()
      .then(load)
      .catch(error => setError(errorMessage(error)));
  }, [load]);
  useEffect(() => {
    if (openDocumentID) void Promise.resolve().then(() => select(openDocumentID));
  }, [openDocumentID, select]);
  async function done() {
    setEditing(undefined);
    setAddendum(null);
    await load();
    await changed();
  }
  async function finalize(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!selected) return;
    setBusy(true);
    setError("");
    try {
      const payload = {
        ...contextInput(context),
        version: selected.item.version,
        reason: formValue(new FormData(event.currentTarget), "reason")
      };
      await apiRequest(
        `emr/documents/${selected.item.id}/finalize`,
        { method: "POST", body: JSON.stringify({ ...payload, idempotency_key: key(payload) }) },
        session.csrf_token
      );
      setMessage("Dokumen difinalisasi dengan bukti atribusi lokal dan hash. Versi final terkunci.");
      setFinalizing(false);
      await select(selected.item.id);
      await load();
      await changed();
    } catch (error) {
      setError(errorMessage(error));
    } finally {
      setBusy(false);
    }
  }
  const writable = session.permissions.includes("emr.write") && context.team_role !== "consultant",
    author = selected?.item.author_id === session.user.id;
  return (
    <>
      {error && <Notice error>{error}</Notice>}
      {message && <Notice>{message}</Notice>}
      <Panel title="Dokumen klinis tersimpan">
        <HStack justify="space-between" flexWrap="wrap" mb="5">
          <Text fontSize="12px" color="fg.muted">
            Draft dan versi final disimpan server; penulis, waktu dan perubahan dapat ditelusuri.
          </Text>
          {writable && (
            <Button
              size="sm"
              colorPalette="brand"
              onClick={() => {
                setEditing(null);
                setAddendum(null);
                setSelected(null);
              }}
            >
              Buat dokumen
            </Button>
          )}
        </HStack>
        <Box overflowX="auto">
          <Table.Root size="sm">
            <Table.Header>
              <Table.Row>
                <Table.ColumnHeader>Dokumen</Table.ColumnHeader>
                <Table.ColumnHeader>Waktu kejadian</Table.ColumnHeader>
                <Table.ColumnHeader>Status</Table.ColumnHeader>
                <Table.ColumnHeader>Aksi</Table.ColumnHeader>
              </Table.Row>
            </Table.Header>
            <Table.Body>
              {items.map(item => (
                <Table.Row key={item.id}>
                  <Table.Cell>
                    <Text fontWeight="600">{item.title}</Text>
                    <Text fontSize="11px" color="fg.muted">
                      {documentKindLabels[item.kind]}
                      {item.addendum_of_id ? " · addendum" : ""}
                    </Text>
                  </Table.Cell>
                  <Table.Cell>{timeLabel(item.occurred_at)}</Table.Cell>
                  <Table.Cell>
                    <Status value={item.status} />
                  </Table.Cell>
                  <Table.Cell>
                    <Button variant="outline" size="xs" onClick={() => void select(item.id)}>
                      Buka dokumen
                    </Button>
                  </Table.Cell>
                </Table.Row>
              ))}
            </Table.Body>
          </Table.Root>
        </Box>
        {!items.length && (
          <Text fontSize="12px" color="fg.muted" mt="4">
            Belum ada dokumen pada kunjungan ini.
          </Text>
        )}
        <Pagination offset={offset} count={items.length} busy={busy} change={setOffset} />
      </Panel>
      {editing !== undefined && (
        <DocumentEditor
          key={`${editing?.id ?? "new"}:${editing?.version ?? 0}:${addendum?.id ?? ""}`}
          context={context}
          initial={editing}
          addendum={addendum}
          done={done}
          dirty={dirty}
        />
      )}
      {selected && (
        <Panel title={selected.item.title}>
          <Grid templateColumns={{ base: "1fr", md: "repeat(3,1fr)" }} gap="5" mb="6">
            <Datum
              label="Jenis / status / versi"
              value={`${documentKindLabels[selected.item.kind]} · ${selected.item.status} · v${selected.item.version}`}
            />
            <Datum
              label="Penulis"
              value={
                selected.item.author_snapshot?.name ??
                selected.item.author_snapshot?.staff_name ??
                shortID(selected.item.author_id)
              }
            />
            <Datum label="Waktu kejadian" value={timeLabel(selected.item.occurred_at)} />
            <Datum label="Disimpan" value={timeLabel(selected.item.updated_at)} />
            <Datum label="Finalisasi" value={timeLabel(selected.item.finalized_at)} />
            {selected.item.addendum_of_id && (
              <Datum
                label="Referensi addendum"
                value={`${shortID(selected.item.addendum_of_id)} · ${selected.item.addendum_reason}`}
              />
            )}
          </Grid>
          <DocumentContentView content={selected.item.content} />
          {selected.item.status === "final" && (
            <Box mt="6" bg="#E9EEF1" p="5" borderRadius="lg">
              <Text fontWeight="600" fontSize="13px">
                Bukti finalisasi lokal
              </Text>
              <Text fontSize="12px" mt="2">
                Dokumen dikunci setelah tindakan dokter terautentikasi. Bukti ini bukan tanda tangan elektronik
                tersertifikasi.
              </Text>
              <Box mt="4">
                <Datum label="SHA-256 versi final" value={selected.item.sha256} />
              </Box>
            </Box>
          )}
          <HStack mt="5" flexWrap="wrap">
            {writable && author && selected.item.status === "draft" && (
              <Button
                size="sm"
                variant="outline"
                onClick={() => {
                  setEditing(selected.item);
                  setAddendum(null);
                }}
              >
                Sunting draft
              </Button>
            )}
            {session.permissions.includes("emr.finalize") && author && selected.item.status === "draft" && (
              <Button size="sm" colorPalette="brand" onClick={() => setFinalizing(true)}>
                Tinjau finalisasi
              </Button>
            )}
            {writable && selected.item.status === "final" && (
              <Button
                size="sm"
                variant="outline"
                onClick={() => {
                  setEditing(null);
                  setAddendum(selected.item);
                }}
              >
                Buat addendum
              </Button>
            )}
            {selected.item.kind === "discharge_plan" && selected.item.status === "final" && (
              <Button asChild size="sm" variant="outline">
                <Link href={`/emr/documents/${selected.item.id}/rencana-pulang`}>Cetak rencana pulang</Link>
              </Button>
            )}
            {session.permissions.includes("emr.export") && selected.item.status === "final" && (
              <>
                <Button asChild size="sm" variant="outline">
                  <a href={`/api/backend/emr/documents/${selected.item.id}/export?format=markdown`} download>
                    Unduh dokumen Markdown
                  </a>
                </Button>
                <Button asChild size="sm" variant="outline">
                  <a href={`/api/backend/emr/documents/${selected.item.id}/export?format=json`} download>
                    Unduh dokumen JSON
                  </a>
                </Button>
              </>
            )}
          </HStack>
          {finalizing && (
            <form onSubmit={finalize}>
              <Box mt="5">
                <TextArea name="reason" label="Catatan finalisasi (opsional)" maxLength={1000} />
              </Box>
              <Confirmation>
                Saya sebagai penulis telah memeriksa identitas pasien, encounter dan isi dokumen ini. Saya menyatakan
                catatan sesuai hasil pencatatan saya; versi final akan terkunci dan perubahan berikutnya melalui
                addendum.
              </Confirmation>
              <HStack>
                <Button type="submit" size="sm" colorPalette="brand" loading={busy}>
                  Konfirmasi finalisasi lokal
                </Button>
                <Button size="sm" variant="ghost" onClick={() => setFinalizing(false)}>
                  Batal
                </Button>
              </HStack>
            </form>
          )}
          <Text as="h3" fontSize="13px" fontWeight="600" mt="6" mb="3">
            Histori dokumen
          </Text>
          {selected.history?.map(item => (
            <Box key={item.id} borderTop="1px solid #DEE4E8" py="3">
              <Text fontSize="12px">
                Versi {item.version} · {item.action}
              </Text>
              <Text fontSize="11px" color="fg.muted">
                {timeLabel(item.occurred_at)}
              </Text>
            </Box>
          ))}
          <Button
            size="sm"
            variant="ghost"
            mt="5"
            onClick={() => {
              setSelected(null);
              setFinalizing(false);
            }}
          >
            Tutup dokumen
          </Button>
        </Panel>
      )}
    </>
  );
}
