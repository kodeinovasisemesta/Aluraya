import test from "node:test";
import assert from "node:assert/strict";
import { reportAmount } from "../src/features/revenue/decimal.ts";
import { incomeLabel, reportPart, reportSpan, sourceLabel } from "../src/features/revenue/report-rules.ts";
import { permittedPath } from "../src/lib/api/proxy-policy.ts";

const id = "1a123456-789a-4abc-8123-456789abcdef";

test("H1: angka negatif ditulis dalam kurung dan nol tetap nol", () => {
  assert.equal(reportAmount("-303.3333"), "(Rp 303,3333)");
  assert.equal(reportAmount("1250000.0000"), "Rp 1.250.000");
  assert.equal(reportAmount("0.0000"), "Rp 0");
  assert.equal(incomeLabel("-1.0000"), "Rugi periode");
  assert.equal(incomeLabel("0.0000"), "Laba periode");
});

test("H1: laba rugi memakai rentang, posisi keuangan memakai tanggal akhir", () => {
  const period = { start_date: "2026-11-01", end_date: "2026-11-30" };
  assert.equal(reportSpan("range", period), "1 November 2026 – 30 November 2026");
  assert.equal(reportSpan("date", period), "Per 30 November 2026");
});

test("H1: proxy hanya meneruskan laporan dan cetak yang dikenal", () => {
  for (const path of [
    "financial-statements",
    `reports/income-statement/${id}/prints`,
    `reports/balance-sheet/${id}/prints`
  ])
    assert.equal(permittedPath(["finance", ...path.split("/")]), true, path);
  for (const path of [
    "financial-statements/edit",
    "reports",
    "reports/income-statement/x/prints",
    `reports/cash-flow/${id}/prints`,
    `reports/income-statement/${id}`
  ])
    assert.equal(permittedPath(["finance", ...path.split("/")]), false, path);
});

test("H2: uraian memakai nama sumber dan menandai pembalikan", () => {
  assert.equal(sourceLabel({ kind: "entry", source_type: "supplier_payment" }), "Pembayaran pemasok");
  assert.equal(sourceLabel({ kind: "reversal", source_type: "payroll_accrual" }), "Pembalikan: Beban gaji");
  assert.equal(sourceLabel({ kind: "entry", source_type: "jenis_baru" }), "jenis baru");
});

test("H2: laporan yang terpotong selalu menyebut bagiannya", () => {
  assert.equal(reportPart(0, 40, 40), null);
  assert.equal(reportPart(0, 1000, 1200), "Baris 1–1000 dari 1200");
  assert.equal(reportPart(1000, 200, 1200), "Baris 1001–1200 dari 1200");
});

test("H2: proxy meneruskan buku besar dan laporan jurnal", () => {
  for (const path of [
    "account-ledger",
    "journal-report",
    `reports/account-ledger/${id}/prints`,
    `reports/journal-report/${id}/prints`
  ])
    assert.equal(permittedPath(["finance", ...path.split("/")]), true, path);
  assert.equal(permittedPath(["finance", "account-ledger", id]), false);
});
