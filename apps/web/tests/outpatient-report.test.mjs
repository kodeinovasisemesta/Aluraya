import test from "node:test";
import assert from "node:assert/strict";
import { csvCell, rangeLabel, rangeProblem, reportCSV } from "../src/features/frontdesk/outpatient-report.ts";
import { permittedPath } from "../src/lib/api/proxy-policy.ts";

test("rentang laporan paling lama 31 hari dan tidak melewati hari ini", () => {
  const today = "2026-12-24";
  assert.equal(rangeProblem("2026-12-24", "2026-12-24", today), "");
  assert.equal(rangeProblem("2026-11-24", "2026-12-24", today), "");
  assert.match(rangeProblem("2026-11-23", "2026-12-24", today), /31 hari/);
  assert.match(rangeProblem("2026-12-24", "2026-12-23", today), /sebelum/);
  assert.match(rangeProblem("2026-12-24", "2026-12-25", today), /hari ini/);
  assert.match(rangeProblem("", "2026-12-24", today), /Isi tanggal/);
  assert.equal(rangeLabel("2026-12-20", "2026-12-24"), "20/12/2026 – 24/12/2026");
});

test("sel CSV aman dari rumus dan pemisah", () => {
  assert.equal(csvCell("=HYPERLINK(1)"), "'=HYPERLINK(1)");
  assert.equal(csvCell("Poli; Umum"), '"Poli; Umum"');
  assert.equal(csvCell('dr. "A"'), '"dr. ""A"""');
  assert.equal(csvCell(undefined), "");
  assert.equal(csvCell(0), "0");
});

test("CSV satu baris per booking, waktu kosong tetap kosong", () => {
  const csv = reportCSV(
    {
      visits: [
        {
          date: "2026-12-24",
          unit: "Poli Umum",
          doctor: "dr. Demo",
          payer: "BPJS",
          status: "visit",
          encounter_id: "e1",
          timeline: {
            points: [
              { key: "arrived", state: "missing" },
              { key: "registered", state: "recorded", at: "2026-12-24T01:05:00Z" }
            ],
            waits: [{ key: "desk", state: "missing" }]
          }
        },
        { date: "2026-12-24", unit: "Poli Umum", doctor: "dr. Demo", payer: "BPJS", status: "no_show" }
      ]
    },
    { arrived: "Pasien datang", registered: "Check-in" },
    { desk: "Tunggu loket" }
  );
  const lines = csv.replace("\uFEFF", "").trim().split("\r\n");
  assert.equal(lines.length, 3);
  assert.equal(
    lines[0],
    "Tanggal;Poli;Dokter;Penjamin;Status;No. kunjungan;Pasien datang (WIB);Check-in (WIB);Tunggu loket (menit);Waktu lengkap"
  );
  assert.equal(lines[1], "2026-12-24;Poli Umum;dr. Demo;BPJS;Berkunjung;e1;;08:05;;Tidak");
  assert.equal(lines[2], "2026-12-24;Poli Umum;dr. Demo;BPJS;Tidak hadir;;;;;");
});

test("proxy hanya membuka laporan, cetaknya, dan pencatatan kedatangan", () => {
  const ok = path => permittedPath(path.split("/"));
  assert.equal(ok("frontdesk/outpatient-report"), true);
  assert.equal(ok("frontdesk/outpatient-report/prints"), true);
  assert.equal(ok("frontdesk/outpatient-report/export"), false);
  assert.equal(ok("frontdesk/bookings/2209cd7e-3335-418e-a383-b2023d97c568/arrive"), true);
});
