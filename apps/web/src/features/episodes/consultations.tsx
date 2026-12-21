"use client";

import Link from "next/link";
import { useState, type FormEvent } from "react";
import { Box, Button, HStack, Table, Text } from "@chakra-ui/react";
import { useSession } from "@/components/platform/shell";
import { usePrivacy } from "@/components/platform/privacy";
import {
  Confirmation,
  Datum,
  Details,
  Feedback,
  FormButtons,
  fv,
  Narrative,
  Panel,
  Select,
  TextField,
  timeLabel,
  useDetail,
  useMutation
} from "@/features/billing/shared";
import { episodeBase } from "./shared";
import { patientContext, type EpisodeDetail } from "./types";
import {
  canRequest,
  closeAction,
  consultKindLabels,
  consultStatusLabels,
  requestKinds,
  responseChoices,
  responseLabels,
  type Consultation,
  type Consultations,
  type ConsultKind,
  type InboxItem
} from "./consult-rules";

type Candidate = { id: string; name: string; employee_code?: string };
type Action =
  | { kind: "request" }
  | { kind: "respond"; item: Consultation; decision: "answer" | "accept" | "decline" }
  | { kind: "close"; item: Consultation; mode: "cancel" | "end" };

/** F3. Konsultasi, rawat bersama, alih DPJP dan riwayat DPJP sebuah episode. */
export function ConsultationPanel({ detail, changed }: { detail: EpisodeDetail; changed: () => void }) {
  const session = useSession(),
    item = detail.item;
  const [revision, setRevision] = useState(0),
    [action, setAction] = useState<Action | null>(null),
    [kind, setKind] = useState<ConsultKind>("consult");
  const data = useDetail<Consultations>(
    `${episodeBase}/${item.id}/consultations`,
    item.version * 1000 + revision,
    session.permissions.includes("episodes.clinical")
  );
  const candidates = useDetail<{ items: Candidate[] }>(
    `${episodeBase}/${item.id}/consultation-candidates?kind=${kind}`,
    item.version,
    action?.kind === "request"
  );
  const command = useMutation(() => {
    setAction(null);
    setRevision(v => v + 1);
    changed();
  });
  if (!data.data && !data.loading && !data.error) return null;
  const role = data.data?.role ?? "team",
    userID = session.user.id;
  const options = (candidates.data?.items ?? []).map(row => ({
    value: row.id,
    label: row.employee_code ? `${row.name} · ${row.employee_code}` : row.name
  }));
  const base = { ...patientContext(detail), reason: "", evidence_ref: "" };
  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!action) return;
    const form = new FormData(event.currentTarget),
      evidence = { reason: fv(form, "reason"), evidence_ref: fv(form, "evidence_ref") };
    if (action.kind === "request") {
      await command.run(
        `${episodeBase}/${item.id}/consultations`,
        { ...base, ...evidence, kind, doctor_staff_id: fv(form, "doctor_staff_id"), question: fv(form, "question") },
        kind === "transfer"
          ? "Permintaan alih DPJP dikirim. DPJP berpindah setelah dokter tujuan menerima."
          : "Permintaan dikirim ke dokter tujuan."
      );
    } else if (action.kind === "respond") {
      await command.run(
        `${episodeBase}/consultations/${action.item.id}/respond`,
        { ...base, ...evidence, version: action.item.version, decision: action.decision, answer: fv(form, "answer") },
        action.decision === "accept" && action.item.kind === "transfer"
          ? "Anda sekarang DPJP pasien ini."
          : "Jawaban disimpan."
      );
    } else {
      await command.run(
        `${episodeBase}/consultations/${action.item.id}/close`,
        { ...base, ...evidence, version: action.item.version },
        action.mode === "end" ? "Rawat bersama diakhiri." : "Permintaan dibatalkan."
      );
    }
  }
  const title =
    action?.kind === "request"
      ? `Ajukan ${consultKindLabels[kind].toLowerCase()}`
      : action?.kind === "respond"
        ? `${responseLabels[action.decision]} · ${consultKindLabels[action.item.kind]}`
        : action?.kind === "close"
          ? action.mode === "end"
            ? "Akhiri rawat bersama"
            : "Batalkan permintaan"
          : "";
  return (
    <Panel title="Konsultasi, rawat bersama & DPJP">
      <Text fontSize="12px" color="fg.muted" mb="4">
        Dokter konsulen dapat membaca RME selama permintaan belum dijawab. Dokter rawat bersama dapat menulis catatan
        SOAP/visite sampai rawat bersama diakhiri. Alih DPJP rawat inap berlaku saat dokter tujuan menerima.
      </Text>
      <Feedback error={data.error || command.error || candidates.error} message={command.message} />
      {data.loading && !data.data && <Text fontSize="12px">Memuat konsultasi…</Text>}
      {data.data && (
        <>
          <Text fontSize="13px" fontWeight="600" mb="2">
            Riwayat DPJP
          </Text>
          <Box overflowX="auto" mb="5">
            <Table.Root size="sm" data-testid="dpjp-periods">
              <Table.Header>
                <Table.Row>
                  <Table.ColumnHeader>Dokter</Table.ColumnHeader>
                  <Table.ColumnHeader>Mulai</Table.ColumnHeader>
                  <Table.ColumnHeader>Selesai</Table.ColumnHeader>
                </Table.Row>
              </Table.Header>
              <Table.Body>
                {data.data.dpjp.map((row, index) => (
                  <Table.Row key={`${row.staff_id}:${index}`}>
                    <Table.Cell>{row.snapshot?.name ?? row.staff_id}</Table.Cell>
                    <Table.Cell>{timeLabel(row.from)}</Table.Cell>
                    <Table.Cell>{row.to ? timeLabel(row.to) : "Sekarang"}</Table.Cell>
                  </Table.Row>
                ))}
              </Table.Body>
            </Table.Root>
          </Box>
          {!data.data.items.length && (
            <Text fontSize="12px" mb="3">
              Belum ada permintaan konsultasi pada episode ini.
            </Text>
          )}
          {data.data.items.map(row => {
            const choices = responseChoices(row, userID),
              close = closeAction(row, userID, role);
            return (
              <Box key={row.id} py="3" borderTop="1px solid #DBE1E6" data-record-id={row.id}>
                <Details>
                  <Datum
                    label="Jenis / status"
                    value={`${consultKindLabels[row.kind]} · ${consultStatusLabels[row.status]}`}
                  />
                  <Datum
                    label="Dari → kepada"
                    value={`${row.from_snapshot?.name ?? "—"} → ${row.to_snapshot?.name ?? "—"}`}
                  />
                  <Datum label="Diajukan" value={timeLabel(row.requested_at)} />
                  <Datum label="Pertanyaan / alasan" value={row.question} />
                  {row.answer && (
                    <Datum label={row.status === "declined" ? "Alasan menolak" : "Jawaban"} value={row.answer} />
                  )}
                  {row.close_reason && (
                    <Datum
                      label={row.status === "ended" ? "Alasan selesai" : "Alasan batal"}
                      value={row.close_reason}
                    />
                  )}
                </Details>
                {!action && (choices.length > 0 || close) && (
                  <HStack gap="2" flexWrap="wrap" mt="2">
                    {choices.map(decision => (
                      <Button
                        key={decision}
                        size="xs"
                        colorPalette={decision === "decline" ? "red" : "brand"}
                        variant={decision === "decline" ? "outline" : "solid"}
                        onClick={() => {
                          command.clear();
                          setAction({ kind: "respond", item: row, decision });
                        }}
                      >
                        {decision === "accept" && row.kind === "transfer"
                          ? "Terima menjadi DPJP"
                          : responseLabels[decision]}
                      </Button>
                    ))}
                    {close && (
                      <Button
                        size="xs"
                        variant="outline"
                        colorPalette="red"
                        onClick={() => {
                          command.clear();
                          setAction({ kind: "close", item: row, mode: close });
                        }}
                      >
                        {close === "end" ? "Akhiri rawat bersama" : "Batalkan permintaan"}
                      </Button>
                    )}
                  </HStack>
                )}
              </Box>
            );
          })}
          {canRequest(data.data) && !action && (
            <HStack gap="2" flexWrap="wrap" mt="4">
              {requestKinds(item.kind).map(value => (
                <Button
                  key={value}
                  size="sm"
                  variant="outline"
                  onClick={() => {
                    command.clear();
                    setKind(value);
                    setAction({ kind: "request" });
                  }}
                >
                  Ajukan {consultKindLabels[value].toLowerCase()}
                </Button>
              ))}
            </HStack>
          )}
        </>
      )}
      {action && (
        <Box mt="5" p="4" border="1px solid #CDD8DF" borderRadius="lg">
          <Text fontWeight="600" mb="3">
            {title}
          </Text>
          <form onSubmit={submit}>
            <fieldset
              disabled={command.busy || (action.kind === "request" && candidates.loading)}
              style={{ border: 0, padding: 0, minWidth: 0 }}
            >
              {action.kind === "request" && (
                <>
                  <Select
                    name="doctor_staff_id"
                    label="Dokter tujuan"
                    options={options}
                    empty={
                      candidates.loading
                        ? "Memuat dokter…"
                        : options.length
                          ? "Pilih dokter…"
                          : "Tidak ada dokter yang dapat dipilih"
                    }
                  />
                  <Narrative
                    name="question"
                    label={kind === "consult" ? "Pertanyaan konsultasi" : "Alasan dan ringkasan kondisi"}
                    required
                    minLength={10}
                    maxLength={2000}
                  />
                  {kind === "transfer" && (
                    <Text fontSize="12px" color="fg.muted" mb="3">
                      Hanya dokter yang punya penugasan dan kewenangan di unit pasien yang muncul. Setelah diterima,
                      Anda tidak lagi menjadi DPJP.
                    </Text>
                  )}
                </>
              )}
              {action.kind === "respond" && action.decision !== "accept" && (
                <Narrative
                  name="answer"
                  label={action.decision === "answer" ? "Jawaban konsultasi" : "Alasan menolak"}
                  required
                  minLength={10}
                  maxLength={4000}
                />
              )}
              <Narrative
                name="reason"
                label={action.kind === "close" ? "Alasan menutup" : "Alasan dicatat"}
                required
                minLength={10}
                maxLength={1000}
                initial={
                  action.kind === "request"
                    ? `Permintaan ${consultKindLabels[kind].toLowerCase()} oleh DPJP`
                    : action.kind === "respond"
                      ? "Tanggapan dokter tujuan atas permintaan"
                      : ""
                }
              />
              <TextField
                name="evidence_ref"
                label="Referensi bukti (misalnya nomor lembar konsul)"
                required
                maxLength={500}
                initial="LEMBAR-KONSUL"
              />
              <Confirmation>
                Saya mencocokkan identitas pasien ({detail.patient.canonical.mrn}) dan isian ini sesuai keadaan
                sebenarnya.
              </Confirmation>
              <FormButtons
                busy={command.busy}
                label={
                  action.kind === "request"
                    ? "Kirim permintaan"
                    : action.kind === "respond"
                      ? responseLabels[action.decision]
                      : "Simpan"
                }
                cancel={() => setAction(null)}
                disabled={action.kind === "request" && !options.length}
              />
            </fieldset>
          </form>
        </Box>
      )}
    </Panel>
  );
}

/** Permintaan yang menunggu dokter ini dan rawat bersama yang sedang berjalan. */
export function ConsultationInbox() {
  const { display } = usePrivacy();
  const data = useDetail<{ items: InboxItem[] }>(`${episodeBase}/consultation-inbox`, 0);
  if (!data.data?.items.length) return null;
  return (
    <Panel title="Permintaan konsultasi untuk Anda">
      {data.data.items.map(row => (
        <Box key={row.id} py="3" borderTop="1px solid #DBE1E6" data-record-id={row.id}>
          <Details>
            <Datum
              label="Pasien"
              value={`${row.patient_snapshot?.canonical?.name ? display(row.patient_snapshot.canonical.name) : "—"} · ${row.patient_snapshot?.canonical?.mrn ?? "—"}`}
            />
            <Datum
              label="Jenis / status"
              value={`${consultKindLabels[row.kind]} · ${consultStatusLabels[row.status]}`}
            />
            <Datum label="Dari" value={row.from_snapshot?.name} />
            <Datum label="Diajukan" value={timeLabel(row.requested_at)} />
          </Details>
          <HStack gap="2" flexWrap="wrap">
            <Button asChild size="xs" colorPalette="brand">
              <Link href={`/acute/episodes/${row.episode_id}`}>Buka permintaan</Link>
            </Button>
            <Button asChild size="xs" variant="outline">
              <Link href={`/emr/encounters/${row.episode_id}`}>Buka RME</Link>
            </Button>
          </HStack>
        </Box>
      ))}
    </Panel>
  );
}
