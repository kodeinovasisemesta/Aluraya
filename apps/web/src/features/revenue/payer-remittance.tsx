"use client";

import Link from "next/link";
import { useEffect, useRef, useState, type FormEvent } from "react";
import { Box, Button, Field, Grid, HStack, Input, NativeSelect, Text } from "@chakra-ui/react";
import { Notice, useSession } from "@/components/platform/shell";
import { apiRequest } from "@/lib/api/client";
import { formatIDR, isWholeIDR } from "./decimal";
import { Confirmation, timeLabel, useList, utcInput } from "../billing/shared";
import { AccountPicker } from "./finance-account-picker";
import type { Account } from "./inventory-valuation";
import { allocationGap, toggleChoice } from "./receivable-choices";
import { PayerSelect, ReceivablePicker } from "./receivable-picker";
import { settlementInvoiceHref, settlementReceiptHref, settlementSourceHref } from "./finance-links";
import { Datum, DemoVerificationNotice, dayLabel, errorMessage, Money, Panel } from "./shared";
import {
  batchLabels,
  canReviewTransfer,
  isTransferStatement,
  heldAmount,
  matchesPreview,
  validBatch,
  type Allocation,
  type Batch,
  type Check,
  type Preview,
  type Statement,
  type Submission
} from "./payer-remittance-validation";

type Decision = "approve" | "reject";
type FormProps = {
  busy: boolean;
  onDirty: (dirty: boolean) => void;
  save: (payload: Record<string, unknown>, decision?: Decision) => Promise<void>;
};
const validRef = (value: string) => value.trim().length >= 10 && value.trim().length <= 200;
const reasons: Record<string, string> = {
  within_limit: "Dalam batas alokasi",
  ineligible: "Periksa nomor, status terbit dan penjamin invoice.",
  check_claim: "Periksa klaim sebelum melanjutkan.",
  exceeds_due: "Alokasi melampaui sisa tagihan.",
  exceeds_claim: "Alokasi melampaui sisa klaim yang disetujui.",
  allocate_first: "Isi alokasi sampai penuh sebelum sisanya dicatat sebagai titipan."
};
const claims: Record<string, string> = {
  none: "Belum ada klaim",
  paid: "Klaim pernah direkonsiliasi",
  unconfirmed: "Klaim belum disetujui",
  stale: "Bukti klaim dan invoice perlu dicocokkan ulang",
  accepted: "Klaim disetujui"
};

function receivedWIB(day: string, clock: string) {
  const value = utcInput(day.slice(0, 10) + "T" + clock);
  if (Date.parse(value) > Date.now()) throw new Error("Waktu penerimaan tidak boleh di masa depan.");
  return value;
}

function RowCheck({ item }: { item: Check }) {
  return (
    <Text mt="1" fontSize="sm" color={item.status === "within_limit" ? "brand.700" : "orange.800"}>
      {reasons[item.status] ?? "Periksa alokasi."}
      {item.available && (
        <>
          {" "}
          · Sisa tersedia <Money value={item.available} />
        </>
      )}
      {item.reserved && item.reserved !== "0.0000" && (
        <>
          {" "}
          · Dicadangkan <Money value={item.reserved} />
        </>
      )}
      {item.claim_status && <> · {claims[item.claim_status]}</>}
      {item.claim_remaining && (
        <>
          {" "}
          · Sisa klaim tersedia <Money value={item.claim_remaining} />
        </>
      )}
    </Text>
  );
}

function RemittanceForm({
  accountID,
  busy,
  onBusy,
  onDirty,
  save
}: FormProps & {
  accountID: string;
  onBusy: (busy: boolean) => void;
}) {
  const { csrf_token, permissions, local_demo_password_only } = useSession();
  const base = "finance/cash-bank-accounts/" + accountID + "/statement-lines";
  const [page, setPage] = useState(0),
    [revision, setRevision] = useState(0);
  const [loaded, setLoaded] = useState<{ key: string; items: Statement[]; error?: string } | null>(null);
  const [statement, setStatement] = useState(""),
    [payer, setPayer] = useState("");
  const [items, setItems] = useState<Allocation[]>([]);
  const [checked, setChecked] = useState<{ preview: Preview; payload: Submission } | null>(null);
  const [received, setReceived] = useState(""),
    [evidence, setEvidence] = useState("");
  const [checking, setChecking] = useState(false),
    [error, setError] = useState("");
  const [held, setHeld] = useState<Account | null>(null);
  const result = checked?.preview;
  const pageKey = [accountID, page, revision].join("-");
  useEffect(() => {
    const controller = new AbortController();
    apiRequest<{ items: Statement[] }>(base + "?limit=50&offset=" + page * 50, { signal: controller.signal })
      .then(({ items }) => {
        if (!controller.signal.aborted) setLoaded({ key: pageKey, items });
      })
      .catch(problem => {
        if (!controller.signal.aborted) setLoaded({ key: pageKey, items: [], error: errorMessage(problem) });
      });
    return () => controller.abort();
  }, [base, page, pageKey]);
  const current = loaded?.key === pageKey ? loaded : null;
  const lines = current?.items.filter(isTransferStatement) ?? [];
  const source = lines.find(row => row.id === statement);
  const gap = source ? allocationGap(source.amount, items) : null,
    excess = !!gap && items.length > 0 && !gap.gap.startsWith("-") && gap.gap !== "0",
    hold = excess ? held : null;
  function clear() {
    setChecked(null);
    setError("");
    onDirty(true);
  }
  function selectStatement(next: string) {
    if ((received || evidence) && !window.confirm("Ganti mutasi dan hapus waktu serta referensi bukti sebelumnya?"))
      return false;
    if (statement || next) clear();
    setStatement(next);
    setEvidence("");
    setReceived("");
    return true;
  }
  function changePage(next: number) {
    if (selectStatement("")) {
      setPage(next);
      setRevision(v => v + 1);
    }
  }
  function edit(index: number, changes: Partial<Allocation>) {
    clear();
    setItems(items.map((item, i) => (i === index ? { ...item, ...changes } : item)));
  }
  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!source || busy) return;
    clear();
    const rows = items.map(item => ({
      invoice_number: item.invoice_number.trim().toUpperCase(),
      amount: item.amount.trim()
    }));
    if (!payer.trim() || rows.some(row => !row.invoice_number)) {
      setError("Pilih penjamin dan centang invoicenya.");
      return;
    }
    if (new Set(rows.map(row => row.invoice_number)).size !== rows.length) {
      setError("Nomor invoice tidak boleh berulang.");
      return;
    }
    if (rows.some(row => !isWholeIDR(row.amount) || !/[1-9]/.test(row.amount))) {
      setError("Isi rupiah bulat positif tanpa pemisah ribuan.");
      return;
    }
    onBusy(true);
    setChecking(true);
    try {
      const payload = {
        version: source.version,
        guarantor_code: payer.trim(),
        items: rows,
        ...(hold?.id && { overpayment_account_id: hold.id })
      };
      const preview = await apiRequest<Preview>(
        base + "/" + source.id + "/payer-remittance-preview",
        {
          method: "POST",
          body: JSON.stringify(payload)
        },
        csrf_token
      );
      if (!Array.isArray(preview.items) || (preview.matches && !matchesPreview(preview, source.amount, rows))) {
        throw new Error("Hasil pemeriksaan tidak sesuai dengan rincian mutasi. Muat ulang dan coba lagi.");
      }
      setChecked({ preview, payload: { ...payload, statement_id: source.id } });
    } catch (problem) {
      setError(errorMessage(problem));
    } finally {
      onBusy(false);
      setChecking(false);
    }
  }
  async function propose(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (
      local_demo_password_only ||
      busy ||
      !source ||
      !checked?.preview.matches ||
      !permissions.includes("finance.write")
    )
      return;
    if (!validRef(evidence)) {
      setError("Referensi bukti harus berisi 10–200 karakter.");
      return;
    }
    try {
      const received_at = receivedWIB(source.booked_date, received);
      setError("");
      await save({ ...checked.payload, received_at, evidence_ref: evidence.trim() });
    } catch (problem) {
      setError(errorMessage(problem));
    }
  }
  return (
    <>
      <form onSubmit={submit}>
        <fieldset disabled={busy} style={{ minWidth: 0 }}>
          <Grid templateColumns={{ base: "1fr", md: "2fr 1fr" }} gap="4" mt="4">
            <Field.Root required>
              <Field.Label>Mutasi masuk yang disetujui</Field.Label>
              <NativeSelect.Root>
                <NativeSelect.Field
                  name="statement_id"
                  value={statement}
                  aria-required
                  onChange={event => {
                    selectStatement(event.target.value);
                  }}
                >
                  <option value="">
                    {!current ? "Memuat…" : lines.length ? "Pilih mutasi…" : "Tidak ada pilihan di halaman ini"}
                  </option>
                  {lines.map(line => (
                    <option key={line.id} value={line.id}>
                      {line.reference} · {dayLabel(line.booked_date)} · {formatIDR(line.amount)}
                    </option>
                  ))}
                </NativeSelect.Field>
                <NativeSelect.Indicator />
              </NativeSelect.Root>
            </Field.Root>
            <PayerSelect
              value={payer}
              change={next => {
                clear();
                setItems([]);
                setPayer(next);
              }}
            />
          </Grid>
          <HStack my="3" flexWrap="wrap">
            <Button type="button" variant="ghost" size="xs" disabled={page === 0} onClick={() => changePage(page - 1)}>
              Sebelumnya
            </Button>
            <Text fontSize="xs">Halaman mutasi {page + 1}</Text>
            <Button
              type="button"
              variant="ghost"
              size="xs"
              disabled={current?.items.length !== 50}
              onClick={() => changePage(page + 1)}
            >
              Berikutnya
            </Button>
            <Button type="button" variant="outline" size="xs" onClick={() => changePage(page)}>
              Muat ulang
            </Button>
          </HStack>
          {current?.error && <Notice error>{current.error}</Notice>}
          {payer && (
            <ReceivablePicker
              key={payer}
              payer={payer}
              selected={items.map(item => item.invoice_number)}
              toggle={row => {
                clear();
                setItems(toggleChoice(items, row));
              }}
            />
          )}
          {items.map((item, i) => (
            <Box key={item.invoice_number} py="3" borderTop="1px solid #DAE1E7">
              <Grid templateColumns={{ base: "1fr auto", md: "1fr 1fr auto" }} alignItems="end" gap="3">
                <Datum label={"Invoice " + (i + 1)} value={item.invoice_number} />
                <Field.Root required gridColumn={{ base: "1 / -1", md: "auto" }} gridRow={{ base: 2, md: "auto" }}>
                  <Field.Label>Alokasi {item.invoice_number} (Rp)</Field.Label>
                  <Input
                    autoComplete="off"
                    required
                    inputMode="numeric"
                    maxLength={16}
                    value={item.amount}
                    onChange={event => edit(i, { amount: event.target.value })}
                  />
                </Field.Root>
                <Button
                  variant="ghost"
                  size="sm"
                  type="button"
                  aria-label={"Hapus invoice " + item.invoice_number}
                  onClick={() => {
                    clear();
                    setItems(items.filter((_, index) => index !== i));
                  }}
                >
                  Hapus
                </Button>
              </Grid>
              {result?.items[i] && <RowCheck item={result.items[i]} />}
            </Box>
          ))}
          {source && items.length > 0 && (
            <Text fontSize="sm" role="status" my="3">
              {items.length} invoice dipilih.{" "}
              {gap ? (
                <>
                  Total alokasi <Money value={gap.total} /> dari mutasi <Money value={source.amount} />.{" "}
                  {gap.gap === "0" ? (
                    "Sudah cocok."
                  ) : excess ? (
                    <>
                      Mutasi lebih <Money value={gap.gap} />.
                    </>
                  ) : (
                    <>
                      Alokasi lebih <Money value={gap.gap.slice(1)} />, kurangi alokasinya.
                    </>
                  )}
                </>
              ) : (
                "Isi setiap alokasi dalam rupiah bulat."
              )}
            </Text>
          )}
          {excess && gap && (
            <Box my="4">
              <Text fontSize="sm" mb="3">
                Centang invoice lain bila masih ada yang dibayar penjamin. Bila tidak, <Money value={gap.gap} /> dapat
                dicatat sebagai titipan lebih bayar.
              </Text>
              <AccountPicker
                rule={{ label: "Akun titipan lebih bayar", category: "liability", normal: "credit" }}
                label="akun titipan"
                value={hold ?? { code: "" }}
                choose={account => {
                  clear();
                  setHeld(account);
                }}
              />
              {hold && (
                <Button
                  type="button"
                  size="xs"
                  variant="ghost"
                  mt="2"
                  onClick={() => {
                    clear();
                    setHeld(null);
                  }}
                >
                  Jangan catat titipan
                </Button>
              )}
            </Box>
          )}
          <HStack my="3" flexWrap="wrap">
            <Button
              size="sm"
              colorPalette="brand"
              type="submit"
              disabled={!source || busy || items.length < (hold ? 1 : 2)}
              loading={checking}
            >
              Periksa alokasi
            </Button>
          </HStack>
          {result && (
            <Box role="status" fontSize="sm">
              <Text fontWeight="600">
                {result.matches
                  ? heldAmount(result) === "0"
                    ? "Nominal cocok dan semua alokasi dalam batas."
                    : "Semua alokasi penuh dan sisanya dicatat sebagai titipan."
                  : "Periksa kembali alokasi atau selisih."}
              </Text>
              <Text>
                Mutasi <Money value={result.statement_amount} /> · Total alokasi <Money value={result.total} /> · Mutasi
                dikurangi alokasi <Money value={result.difference} />
                {heldAmount(result) !== "0" && (
                  <>
                    {" "}
                    · Titipan <Money value={result.overpayment} /> ke akun {hold?.code}
                  </>
                )}
              </Text>
              <Text mt="1">
                Hasil ini hanya berlaku saat pemeriksaan. Konfirmasi penerimaan dan rekonsiliasi klaim dilakukan
                terpisah.
              </Text>
            </Box>
          )}
        </fieldset>
      </form>
      {source && result?.matches && !local_demo_password_only && permissions.includes("finance.write") && (
        <form onSubmit={propose}>
          <fieldset disabled={busy} style={{ minWidth: 0 }}>
            <Grid templateColumns={{ base: "1fr", md: "1fr 2fr" }} gap="4" mt="4">
              <Field.Root required>
                <Field.Label>Jam penerimaan · {dayLabel(source.booked_date)} WIB</Field.Label>
                <Input
                  type="time"
                  step={1}
                  required
                  value={received}
                  onChange={event => setReceived(event.target.value)}
                />
              </Field.Root>
              <Field.Root required>
                <Field.Label>Referensi bukti transfer</Field.Label>
                <Input
                  required
                  minLength={10}
                  maxLength={200}
                  autoComplete="off"
                  value={evidence}
                  onChange={event => setEvidence(event.target.value)}
                />
                <Field.HelperText>10–200 karakter. Hindari data pasien dan nomor rekening lengkap.</Field.HelperText>
              </Field.Root>
            </Grid>
            <Confirmation key={received + "|" + evidence}>
              Saya sudah memeriksa bukti dan alokasi {items.length} invoice senilai <Money value={result.total} />
              {heldAmount(result) !== "0" && (
                <>
                  {" "}
                  serta titipan lebih bayar <Money value={result.overpayment} />
                </>
              )}
              . Pengajuan ini memerlukan persetujuan petugas lain.
            </Confirmation>
            <Button size="sm" colorPalette="brand" type="submit" loading={busy}>
              Ajukan transfer
            </Button>
          </fieldset>
        </form>
      )}
      {error && <Notice error>{error}</Notice>}
    </>
  );
}

function History({ base, inspect }: { base: string; inspect: (row: Batch) => void }) {
  const list = useList<Batch>(base);
  return (
    <Box mt="4">
      <HStack gap="2" mb="3" flexWrap="wrap">
        <Button type="button" size="xs" variant="outline" disabled={list.loading} onClick={list.reload}>
          Muat ulang
        </Button>
        <Button
          type="button"
          size="xs"
          variant="ghost"
          disabled={list.loading || !list.offset}
          onClick={() => list.setOffset(list.offset - 20)}
        >
          Sebelumnya
        </Button>
        <Text fontSize="xs">Halaman {list.offset / 20 + 1}</Text>
        <Button
          type="button"
          size="xs"
          variant="ghost"
          disabled={list.loading || !list.hasMore}
          onClick={() => list.setOffset(list.offset + 20)}
        >
          Berikutnya
        </Button>
      </HStack>
      {list.loading ? (
        <Text role="status">Memuat riwayat transfer…</Text>
      ) : list.error ? (
        <Notice error>{list.error}</Notice>
      ) : !list.items.every(validBatch) ? (
        <Notice error>Rincian transfer belum lengkap. Muat ulang untuk memeriksa kembali.</Notice>
      ) : !list.items.length ? (
        <Text fontSize="sm">Belum ada transfer penjamin di halaman ini.</Text>
      ) : (
        list.items.map(batch => (
          <Grid
            key={batch.id}
            py="3"
            gap="3"
            alignItems="center"
            borderTop="1px solid #DAE1E7"
            templateColumns={{ base: "1fr 1fr", lg: "2fr 1fr 1fr 1fr auto" }}
          >
            <Datum label={dayLabel(batch.booked_date)} value={batch.statement_reference} />
            <Datum label="Penjamin" value={batch.guarantor_code} />
            <Datum label={batch.items.length + " invoice"} value={formatIDR(batch.amount)} />
            <Datum label="Status" value={batchLabels[batch.status]} />
            <Button type="button" size="sm" variant="outline" onClick={() => inspect(batch)}>
              Lihat rincian
            </Button>
          </Grid>
        ))
      )}
    </Box>
  );
}

function AllocationDetails({ item, confirmed }: { item: Batch["items"][number]; confirmed: boolean }) {
  const { permissions } = useSession();
  const invoice = confirmed && settlementInvoiceHref(item.invoice_id, permissions);
  const receipt = confirmed && settlementReceiptHref(item.receipt_id, permissions);
  const source = confirmed && settlementSourceHref(item.settlement_id, permissions);
  return (
    <Box py="3" borderTop="1px solid #DAE1E7">
      <Grid gap="3" templateColumns={{ base: "1fr 1fr", md: "repeat(3, minmax(0, 1fr))" }}>
        <Datum label="Invoice" value={item.invoice_number} />
        <Datum label="Alokasi" value={formatIDR(item.amount)} />
        <Datum label="Nomor kuitansi" value={confirmed ? item.receipt_number : null} />
      </Grid>
      {(invoice || receipt || source) && (
        <HStack flexWrap="wrap" mt="2">
          {invoice && (
            <Button asChild size="xs" variant="outline">
              <Link href={invoice}>Buka invoice</Link>
            </Button>
          )}
          {receipt && (
            <Button asChild size="xs" variant="outline">
              <a href={receipt} target="_blank" rel="noopener noreferrer">
                Buka kuitansi
              </a>
            </Button>
          )}
          {source && (
            <Button asChild size="xs" variant="outline">
              <Link href={source}>Buka sumber jurnal</Link>
            </Button>
          )}
        </HStack>
      )}
    </Box>
  );
}

function BatchDetails({ batch, busy, save, onDirty }: FormProps & { batch: Batch }) {
  const { user, permissions, local_demo_password_only } = useSession();
  const [decision, setDecision] = useState<Decision | null>(null);
  const [reference, setReference] = useState("");
  const author = user.id === batch.created_by;
  const mayReview = !local_demo_password_only && canReviewTransfer(batch, user.id, permissions);
  const approve = decision === "approve";
  function choose(next: Decision | null) {
    if (busy || (reference && !window.confirm("Abaikan referensi pemeriksaan ini?"))) return;
    setReference("");
    setDecision(next);
    onDirty(false);
  }
  return (
    <Box mt="5">
      <Text fontWeight="600" mb="3">
        {batchLabels[batch.status]} · <Money value={batch.amount} />
      </Text>
      <Grid templateColumns={{ base: "1fr", md: "repeat(3, minmax(0, 1fr))" }} gap="3">
        <Datum label="Referensi mutasi" value={batch.statement_reference} />
        <Datum label="Tanggal pembukuan" value={dayLabel(batch.booked_date)} />
        <Datum label="Waktu penerimaan" value={timeLabel(batch.received_at)} />
        <Datum label="Penjamin" value={batch.guarantor_code} />
        <Datum label="Referensi bukti transfer" value={batch.evidence_ref} />
        {heldAmount(batch) !== "0" && (
          <Datum
            label="Titipan lebih bayar"
            value={`${formatIDR(batch.overpayment)} · ${batch.overpayment_account_code} ${batch.overpayment_account_name}`}
          />
        )}
        <Datum label="Pengaju" value={batch.created_by + " · " + timeLabel(batch.created_at)} />
        {batch.reviewed_by && (
          <>
            <Datum label="Pemeriksa" value={batch.reviewed_by} />
            <Datum label="Waktu pemeriksaan" value={timeLabel(batch.reviewed_at)} />
            <Datum
              label={batch.status === "rejected" ? "Alasan penolakan" : "Referensi pemeriksaan"}
              value={batch.review_ref}
            />
          </>
        )}
      </Grid>
      <Box my="4">
        {batch.items.map(item => (
          <AllocationDetails key={item.invoice_number} item={item} confirmed={batch.status === "confirmed"} />
        ))}
      </Box>
      {batch.status === "confirmed" && settlementSourceHref(batch.overpayment_settlement_id, permissions) && (
        <Button asChild size="xs" variant="outline" mb="4">
          <Link href={settlementSourceHref(batch.overpayment_settlement_id, permissions) ?? ""}>
            Buka sumber jurnal titipan
          </Link>
        </Button>
      )}
      {batch.status === "submitted" && author && <Notice>Transfer Anda menunggu pemeriksaan oleh petugas lain.</Notice>}
      {batch.status === "confirmed" && (
        <Notice>
          Setiap invoice memiliki kuitansi dan sumber jurnal tersendiri. Rekonsiliasi klaim dilakukan terpisah.
        </Notice>
      )}
      {mayReview &&
        (!decision ? (
          <HStack flexWrap="wrap">
            <Button size="sm" type="button" colorPalette="brand" disabled={busy} onClick={() => choose("approve")}>
              Setujui transfer
            </Button>
            <Button size="sm" type="button" variant="outline" disabled={busy} onClick={() => choose("reject")}>
              Tolak transfer
            </Button>
          </HStack>
        ) : (
          <form
            onSubmit={event => {
              event.preventDefault();
              if (!busy && validRef(reference))
                void save({ version: batch.version, review_ref: reference.trim() }, decision);
            }}
          >
            <fieldset disabled={busy} style={{ minWidth: 0 }}>
              <Field.Root required>
                <Field.Label>{approve ? "Referensi pemeriksaan" : "Alasan penolakan"}</Field.Label>
                <Input
                  required
                  minLength={10}
                  maxLength={200}
                  autoComplete="off"
                  value={reference}
                  onChange={event => {
                    setReference(event.target.value);
                    onDirty(true);
                  }}
                />
                <Field.HelperText>10–200 karakter. Hindari data pasien dan nomor rekening lengkap.</Field.HelperText>
              </Field.Root>
              <Confirmation key={reference}>
                {approve
                  ? `Saya sudah memeriksa mutasi, waktu penerimaan, penjamin dan seluruh alokasi. Persetujuan mencatat penerimaan dan membuat kuitansi per invoice${heldAmount(batch) === "0" ? "" : `, serta mencatat titipan lebih bayar ${formatIDR(batch.overpayment)}`}.`
                  : "Saya menolak seluruh alokasi ini. Penerimaan tidak akan dicatat."}
              </Confirmation>
              <HStack flexWrap="wrap">
                <Button
                  type="submit"
                  size="sm"
                  colorPalette={approve ? "brand" : "red"}
                  disabled={!validRef(reference)}
                  loading={busy}
                >
                  {approve ? "Konfirmasi penerimaan" : "Konfirmasi penolakan"}
                </Button>
                <Button type="button" size="sm" variant="ghost" onClick={() => choose(null)}>
                  Batal
                </Button>
              </HStack>
            </fieldset>
          </form>
        ))}
    </Box>
  );
}

type View = "preview" | "history" | Batch | null;
export function PayerRemittance({
  accountID,
  onBusy,
  onDirty,
  onChanged
}: {
  accountID: string;
  onBusy: (busy: boolean) => void;
  onDirty: (dirty: boolean) => void;
  onChanged: () => void;
}) {
  const { csrf_token, permissions, user, local_demo_password_only } = useSession();
  const base = "finance/cash-bank-accounts/" + accountID + "/payer-remittances";
  const [view, setView] = useState<View>(null);
  const [busy, setBusy] = useState(false),
    [dirty, setDirty] = useState(false);
  const [error, setError] = useState(""),
    [message, setMessage] = useState("");
  const inFlight = useRef(false),
    pending = useRef<{ signature: string; key: string } | null>(null);
  if (!permissions.includes("finance.read")) return null;

  function markBusy(value: boolean) {
    setBusy(value);
    onBusy(value);
  }
  function markDirty(value: boolean) {
    setDirty(value);
    onDirty(value);
    setError("");
  }
  function changeView(next: View) {
    if (busy || inFlight.current || (dirty && !window.confirm("Abaikan isian transfer penjamin yang belum disimpan?")))
      return;
    markDirty(false);
    setMessage("");
    setView(next);
  }
  async function save(payload: Record<string, unknown>, decision?: Decision) {
    if (busy || inFlight.current) return;
    const batch = typeof view === "object" ? view : null;
    if (local_demo_password_only) return;
    if (
      decision
        ? !batch || !canReviewTransfer(batch, user.id, permissions)
        : view !== "preview" || !permissions.includes("finance.write")
    )
      return;
    const path = decision && batch ? base + "/" + batch.id + "/" + decision : base;
    inFlight.current = true;
    markBusy(true);
    setError("");
    setMessage("");
    try {
      const signature = JSON.stringify([path, payload]);
      if (pending.current?.signature !== signature) pending.current = { signature, key: crypto.randomUUID() };
      const { item, replayed } = await apiRequest<{ item: Batch; replayed: boolean }>(
        path,
        {
          method: "POST",
          body: JSON.stringify({ ...payload, request_key: pending.current.key })
        },
        csrf_token
      );
      const expected = decision === "approve" ? "confirmed" : decision === "reject" ? "rejected" : "submitted";
      if (
        !validBatch(item) ||
        (batch ? item.id !== batch.id : item.statement_id !== payload.statement_id) ||
        ((!replayed || decision) && item.status !== expected)
      ) {
        throw new Error("Rincian hasil belum lengkap.");
      }
      pending.current = null;
      markDirty(false);
      setView(item);
      setMessage(
        replayed
          ? "Hasil sebelumnya dimuat kembali."
          : item.status === "submitted"
            ? "Transfer diajukan untuk pemeriksaan."
            : item.status === "confirmed"
              ? "Penerimaan tercatat. Nomor kuitansi tersedia di setiap alokasi."
              : "Transfer ditolak."
      );
      onChanged();
    } catch (problem) {
      setError(errorMessage(problem) + " Pengulangan tanpa perubahan memakai kunci yang sama.");
    } finally {
      inFlight.current = false;
      markBusy(false);
    }
  }
  return (
    <Panel title="Transfer penjamin">
      {local_demo_password_only && <DemoVerificationNotice />}
      <Text fontSize="sm" mb="3">
        Cocokkan satu mutasi masuk dengan 2–50 invoice terbit dari penjamin yang sama. Bila mutasi melebihi tagihannya,
        sisanya dapat dicatat sebagai titipan. Sisa tersedia memperhitungkan pembayaran tertunda. Pemeriksaan alokasi
        belum mencatat penerimaan. Persetujuan mencatat dana yang sudah diterima tanpa mengirim dana atau melunasi
        klaim.
      </Text>
      <HStack flexWrap="wrap" mb="3">
        <Button
          type="button"
          size="sm"
          variant="outline"
          disabled={busy}
          aria-expanded={view === "preview"}
          onClick={() => changeView(view === "preview" ? null : "preview")}
        >
          {view === "preview" ? "Tutup pratinjau" : "Cocokkan invoice"}
        </Button>
        <Button
          type="button"
          size="sm"
          variant="outline"
          disabled={busy}
          aria-expanded={view === "history"}
          onClick={() => changeView(view === "history" ? null : "history")}
        >
          {view === "history" ? "Tutup riwayat" : "Riwayat transfer"}
        </Button>
      </HStack>
      {message && <Notice>{message}</Notice>}
      {view === "preview" && (
        <RemittanceForm accountID={accountID} busy={busy} onBusy={markBusy} onDirty={markDirty} save={save} />
      )}
      {view === "history" && <History base={base} inspect={changeView} />}
      {view && typeof view === "object" && <BatchDetails batch={view} busy={busy} onDirty={markDirty} save={save} />}
      {error && <Notice error>{error}</Notice>}
    </Panel>
  );
}
