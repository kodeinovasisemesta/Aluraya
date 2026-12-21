"use client";

import { useState } from "react";
import { Box, Button, HStack, Input, Table, Text } from "@chakra-ui/react";
import { Notice, useSession } from "@/components/platform/shell";
import {
  Datum,
  Details,
  Feedback,
  Panel,
  timeLabel,
  useDetail,
  useMutation,
  useWorkspaceNavigation,
  utcInput
} from "@/features/billing/shared";
import { CareCard, careBase, CareForm, type CareField } from "./shared";
import { contextInput, type CareContext } from "./types";
import {
  balanceLabel,
  directionLabels,
  fluidDayOf,
  mlLabel,
  routeLabel,
  shiftHours,
  volumeValid,
  type FluidDay,
  type FluidDirection,
  type FluidEntry
} from "./fluid-rules";

// F2. Cairan masuk dan keluar pasien IGD/rawat inap, dengan balance per shift dan per hari.
export function FluidBalanceWorkspace({
  context,
  revision,
  changed
}: {
  context: CareContext;
  revision: number;
  changed: () => void;
}) {
  const canWrite = useSession().permissions.includes("care.write");
  const navigation = useWorkspaceNavigation(),
    [day, setDay] = useState(() => fluidDayOf(new Date())),
    [action, setAction] = useState<{ kind: "create" } | { kind: "cancel"; item: FluidEntry } | null>(null),
    [direction, setDirection] = useState<FluidDirection>("intake");
  const data = useDetail<FluidDay>(`${careBase}/encounters/${context.encounter.id}/fluids?day=${day}`, revision),
    command = useMutation(() => {
      setAction(null);
      changed();
    });
  const routes = data.data?.routes,
    summary = data.data?.summary;
  const fields: CareField[] = [
    {
      name: "direction",
      label: "Arah",
      type: "select",
      initial: direction,
      options: (["intake", "output"] as FluidDirection[]).map(value => ({ value, label: directionLabels[value] }))
    },
    {
      name: "route",
      label: direction === "intake" ? "Jalur masuk" : "Jalur keluar",
      type: "select",
      options: Object.entries(routes?.[direction] ?? {}).map(([value, label]) => ({ value, label }))
    },
    { name: "volume_ml", label: "Volume (ml)", maxLength: 7, hint: "Contoh 250 atau 12.5 (titik untuk desimal)." },
    { name: "occurred_at", label: "Waktu (WIB)", type: "datetime-local" },
    {
      name: "late_reason",
      label: "Alasan pencatatan terlambat",
      required: false,
      maxLength: 1000,
      hint: "Wajib bila dicatat lebih dari 1 jam setelah kejadian."
    },
    { name: "note", label: "Catatan", type: "narrative", required: false, maxLength: 500 }
  ];
  async function record(values: Record<string, string>) {
    if (!volumeValid(values.volume_ml))
      throw new Error("Volume harus lebih dari 0 sampai 10.000 ml, paling banyak satu desimal.");
    await command.run(
      `${careBase}/encounters/${context.encounter.id}/fluids`,
      {
        ...contextInput(context),
        reason: values.reason,
        evidence_ref: values.evidence_ref,
        direction: values.direction,
        route: values.route,
        volume_ml: values.volume_ml,
        occurred_at: utcInput(values.occurred_at),
        late_reason: values.late_reason,
        note: values.note
      },
      "Catatan cairan disimpan."
    );
  }
  async function cancel(item: FluidEntry, values: Record<string, string>) {
    await command.run(
      `${careBase}/fluids/${item.id}/cancel`,
      { ...contextInput(context), version: item.version, reason: values.reason, evidence_ref: values.evidence_ref },
      "Catatan cairan dibatalkan."
    );
  }
  const open = (next: typeof action) => {
    if (navigation.canLeave()) {
      navigation.clearDirty();
      setDirection("intake");
      setAction(next);
    }
  };
  const close = () => {
    navigation.clearDirty();
    setAction(null);
  };
  const rows = summary
    ? [
        ...(data.data?.shifts ?? []).map(s => ({
          key: s.code,
          label: `${s.label} (${shiftHours(s)})`,
          total: summary.shifts[s.code]
        })),
        { key: "day", label: "24 jam", total: summary.day }
      ]
    : [];
  return (
    <>
      <Panel title="Pemantauan cairan">
        <Text fontSize="12px" color="fg.muted" mb="4">
          Hari cairan dimulai pukul 07.00 WIB. Shift sementara: pagi 07–14, sore 14–21, malam 21–07. Catatan yang sudah
          disimpan hanya bisa dibatalkan dengan alasan.
        </Text>
        <Feedback error={data.error || command.error} message={command.message} />
        <HStack gap="3" mb="4" flexWrap="wrap">
          <Box>
            <Text fontSize="12px" mb="1">
              Hari cairan
            </Text>
            <Input
              type="date"
              size="sm"
              value={day}
              onChange={e => e.target.value && setDay(e.target.value)}
              aria-label="Hari cairan"
              bg="white"
            />
          </Box>
          {canWrite && data.data?.can_record && !action && (
            <Button
              size="sm"
              colorPalette="brand"
              alignSelf="end"
              onClick={() => open({ kind: "create" })}
              disabled={navigation.busy}
            >
              Catat cairan
            </Button>
          )}
        </HStack>
        {canWrite && data.data && !data.data.can_record && (
          <Notice>Hanya perawat/bidan yang bertugas yang dapat mencatat cairan.</Notice>
        )}
        {summary && (
          <Box overflowX="auto" mb="4">
            <Table.Root size="sm" data-testid="fluid-summary">
              <Table.Header>
                <Table.Row>
                  <Table.ColumnHeader>Periode</Table.ColumnHeader>
                  <Table.ColumnHeader textAlign="end">Masuk</Table.ColumnHeader>
                  <Table.ColumnHeader textAlign="end">Keluar</Table.ColumnHeader>
                  <Table.ColumnHeader textAlign="end">Balance</Table.ColumnHeader>
                </Table.Row>
              </Table.Header>
              <Table.Body>
                {rows.map(row => (
                  <Table.Row key={row.key} fontWeight={row.key === "day" ? "600" : undefined}>
                    <Table.Cell>{row.label}</Table.Cell>
                    <Table.Cell textAlign="end">{mlLabel(row.total?.intake_ml ?? "0")}</Table.Cell>
                    <Table.Cell textAlign="end">{mlLabel(row.total?.output_ml ?? "0")}</Table.Cell>
                    <Table.Cell textAlign="end">{balanceLabel(row.total?.balance_ml ?? "0")}</Table.Cell>
                  </Table.Row>
                ))}
              </Table.Body>
            </Table.Root>
          </Box>
        )}
        {data.loading && <Text fontSize="12px">Memuat catatan cairan…</Text>}
        {data.data && !data.data.items.length && <Text fontSize="12px">Belum ada catatan cairan pada hari ini.</Text>}
        {data.data?.items.map(item => (
          <CareCard
            key={item.id}
            id={item.id}
            title={`${directionLabels[item.direction]} · ${routeLabel(routes, item)} · ${mlLabel(item.volume_ml)}`}
            status={item.status === "recorded" ? "Tercatat" : "Dibatalkan"}
            at={item.occurred_at}
          >
            <Details>
              <Datum label="Dicatat" value={timeLabel(item.created_at)} />
              {item.note && <Datum label="Catatan" value={item.note} />}
              {item.late_reason && <Datum label="Alasan terlambat" value={item.late_reason} />}
              {item.status === "cancelled" && <Datum label="Alasan pembatalan" value={item.cancel_reason} />}
            </Details>
            {canWrite && data.data?.can_record && item.status === "recorded" && !action && (
              <HStack mt="3">
                <Button
                  size="xs"
                  variant="outline"
                  colorPalette="red"
                  onClick={() => open({ kind: "cancel", item })}
                  disabled={navigation.busy}
                >
                  Batalkan dengan alasan
                </Button>
              </HStack>
            )}
          </CareCard>
        ))}
      </Panel>
      {action?.kind === "create" && (
        <CareForm
          key={`create:${direction}`}
          title="Catat cairan"
          fields={fields}
          save={record}
          cancel={close}
          busy={command.busy}
          label="Simpan catatan cairan"
          onSelect={(name, value) => {
            if (name === "direction" && (value === "intake" || value === "output")) setDirection(value);
          }}
          confirmation="Saya telah mencocokkan identitas pasien dan mengukur volume ini sendiri atau dari alat ukur yang sah."
        />
      )}
      {action?.kind === "cancel" && (
        <CareForm
          key={action.item.id}
          title="Batalkan catatan cairan"
          fields={[]}
          save={values => cancel(action.item, values)}
          cancel={close}
          busy={command.busy}
          label="Batalkan catatan"
          description="Pembatalan tidak menghapus catatan; balance dihitung ulang tanpa catatan ini."
          confirmation="Saya memastikan catatan ini salah catat."
        />
      )}
    </>
  );
}
