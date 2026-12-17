"use client";

import { useState, type FormEvent } from "react";
import { Box, Button, Field, Grid, HStack, Input, Table, Text } from "@chakra-ui/react";
import { Notice, useSession } from "@/components/platform/shell";
import { Confirmation, Datum, Feedback, FormButtons, Pagination, Panel, Select, fv, timeLabel, useList, useMutation } from "@/features/billing/shared";

const decisions = {
  billable: "Perlu pemeriksaan tagihan",
  bundled: "Termasuk paket",
  unit_expense: "Beban unit",
};
const corrections = { evidence: "Perbaiki bukti", decision: "Perbaiki klasifikasi", both: "Perbaiki bukti dan klasifikasi" };
const statuses = { pending: "Belum diajukan", adjusted: "Jumlah berubah", submitted: "Menunggu penelaah", returned: "Dikembalikan", approved: "Disetujui" };
const actions = { submit: "Ajukan klasifikasi", approve: "Setujui", return: "Kembalikan" };
const options = (labels: Record<string, string>) => Object.entries(labels).map(([value, label]) => ({ value, label }));
type Row = {
  movement_id: string; occurred_at: string; item_code: string; location_code: string; batch_code: string;
  base_unit: string; quantity: string; version: number; status: keyof typeof statuses; mine: boolean;
  decision?: keyof typeof decisions; evidence_ref?: string; submitted_at?: string;
  review_ref?: string; reviewed_at?: string; correction?: keyof typeof corrections;
};
type Action = keyof typeof actions;

function movementLabel(row: Row) {
  return `${row.location_code} · ${row.movement_id.slice(0, 8).toUpperCase()}`;
}

function StockEvidence({ row }: { row: Row }) {
  return <>
    {row.decision && <Text>{row.status === "adjusted" && "Usulan lama · "}{decisions[row.decision]}</Text>}
    {row.evidence_ref && <Text fontSize="xs" color="fg.muted">Usulan {row.evidence_ref} · {timeLabel(row.submitted_at)}</Text>}
    {row.review_ref && <Text fontSize="xs" color="fg.muted">Telaah {row.review_ref} · {timeLabel(row.reviewed_at)}</Text>}
    {row.correction && <Text color="orange.700">{corrections[row.correction]}</Text>}
  </>;
}

export function FloorStock({ onBusy, onDirty }: { onBusy: (value: boolean) => void; onDirty: (value: boolean) => void }) {
  const { permissions } = useSession();
  const [status, setStatus] = useState("");
  const list = useList<Row>("finance/floor-stock", `&status=${status}`);
  const [edit, setEdit] = useState<{ row: Row; action: Action } | null>(null);
  const mutation = useMutation(() => { setEdit(null); onDirty(false); list.setOffset(0); list.reload(); });

  async function save(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!edit || mutation.busy) return;
    const { row, action } = edit;
    const data = new FormData(event.currentTarget);
    const input = {
      version: row.version, quantity: row.quantity, evidence_ref: fv(data, "evidence_ref"),
      ...(action === "submit" && { decision: fv(data, "decision") }),
      ...(action === "return" && { correction: fv(data, "correction") }),
    };
    onBusy(true);
    try {
      await mutation.run(`finance/floor-stock/${row.movement_id}/${action}`, input,
        "Keputusan tersimpan. Klasifikasi ini tidak mengubah tagihan atau jurnal.", "POST", false);
    } finally { onBusy(false); }
  }

  function button(row: Row, action: Action) {
    return <Button size="xs" variant="outline" onClick={() => { mutation.clear(); setEdit({ row, action }); }}>
      {actions[action]}
    </Button>;
  }

  return <Panel title="Klasifikasi obat stok unit">
    <Text fontSize="sm" color="fg.muted" mb="4">
      Jumlah neto berasal dari pengeluaran stok unit setelah retur. Persetujuan hanya mencatat klasifikasi.
      Untuk obat yang perlu ditagih, periksa paket, penjamin, dan tagihan yang sudah ada di Billing.
    </Text>
    <Feedback error={mutation.error} message={mutation.message} />
    {edit ? <form onSubmit={save} onChange={() => onDirty(true)}>
      <fieldset disabled={mutation.busy} style={{ border: 0, padding: 0, minWidth: 0 }}>
        <Grid gap="4" templateColumns={{ base: "1fr", md: "1fr 1fr" }} mb="4">
          <Datum label="Lokasi · referensi · waktu keluar (WIB)" value={`${movementLabel(edit.row)} · ${timeLabel(edit.row.occurred_at)}`} />
          <Datum label="Kode obat · batch · neto" value={`${edit.row.item_code} · ${edit.row.batch_code} · ${edit.row.quantity} ${edit.row.base_unit}`} />
        </Grid>
        <Box mb="4" fontSize="sm" overflowWrap="anywhere"><StockEvidence row={edit.row} /></Box>
        <Grid gap="4" templateColumns={{ base: "1fr", md: "1fr 1fr" }}>
          {edit.action === "submit" && <Select label="Klasifikasi" name="decision" options={options(decisions)} />}
          {edit.action === "return" && <Select label="Alasan pengembalian" name="correction" options={options(corrections)} />}
          <Field.Root required>
            <Field.Label>Kode bukti {edit.action === "submit" ? "usulan" : "telaah"}</Field.Label>
            <Input name="evidence_ref" required minLength={3} maxLength={80} pattern="[A-Za-z][A-Za-z0-9_.\/\-]{2,79}" placeholder="Contoh FIN-2026/012" autoComplete="off" />
            <Field.HelperText>Gunakan kode dokumen internal berawalan huruf. Hindari data pasien, catatan klinis dan tautan.</Field.HelperText>
          </Field.Root>
        </Grid>
        <Confirmation>Saya sudah memeriksa jumlah neto dan bukti pemakaian untuk pergerakan ini.</Confirmation>
        <FormButtons busy={mutation.busy} label={actions[edit.action]} cancel={() => { setEdit(null); onDirty(false); mutation.clear(); }} />
      </fieldset>
    </form> : <>
      <HStack align="end" mb="4" gap="4">
        <Box flex="1" maxW="sm">
          <Select name="status" label="Status klasifikasi" value={status} empty="Semua yang belum disetujui" required={false}
            options={options({ ...statuses, billable: "Disetujui · periksa tagihan" })}
            onChange={value => { setStatus(value); list.setOffset(0); mutation.clear(); }} />
        </Box>
        <Button variant="outline" disabled={list.loading} onClick={list.reload}>Muat ulang</Button>
      </HStack>
      {list.error && <Notice error>{list.error}</Notice>}
      {list.loading && <Text role="status">Memuat pemakaian stok…</Text>}
      {!list.error && !list.loading && !list.items.length && <Text>Tidak ada pemakaian stok pada halaman ini.</Text>}
      {list.items.length > 0 && <Box overflowX="auto"><Table.Root size="sm">
        <Table.Header><Table.Row>
          <Table.ColumnHeader>Keluar (WIB) · lokasi · referensi</Table.ColumnHeader>
          <Table.ColumnHeader>Obat · batch</Table.ColumnHeader>
          <Table.ColumnHeader>Neto</Table.ColumnHeader>
          <Table.ColumnHeader>Klasifikasi dan bukti</Table.ColumnHeader>
          <Table.ColumnHeader>Status</Table.ColumnHeader>
        </Table.Row></Table.Header>
        <Table.Body>{list.items.map(row => <Table.Row key={row.movement_id}>
          <Table.Cell>{timeLabel(row.occurred_at)}<Text>{movementLabel(row)}</Text></Table.Cell>
          <Table.Cell>{row.item_code}<Text color="fg.muted">{row.batch_code}</Text></Table.Cell>
          <Table.Cell whiteSpace="nowrap">{row.quantity} {row.base_unit}</Table.Cell>
          <Table.Cell maxW="320px" overflowWrap="anywhere">{row.decision ? <StockEvidence row={row} /> : "—"}</Table.Cell>
          <Table.Cell>
            <Text mb="1">{statuses[row.status]}</Text>
            {["pending", "returned", "adjusted"].includes(row.status) && permissions.includes("finance.write") && button(row, "submit")}
            {row.status === "submitted" && row.mine && <Text fontSize="xs">Perlu penelaah lain</Text>}
            {row.status === "submitted" && !row.mine && permissions.includes("finance.review") &&
              <HStack gap="1">{button(row, "approve")}{button(row, "return")}</HStack>}
          </Table.Cell>
        </Table.Row>)}</Table.Body>
      </Table.Root></Box>}
      <Pagination offset={list.offset} count={list.items.length} loading={list.loading} change={list.setOffset} hasMore={list.hasMore} />
    </>}
  </Panel>;
}
