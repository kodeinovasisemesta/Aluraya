import test from "node:test";
import assert from "node:assert/strict";
import { complaintText, parseScreeningInstrument, previewScreening, scoreChange, screeningAppliesTo, screeningHistory, screeningInstruments, structuredAssessmentAllowed } from "../src/features/care/screening-rules.ts";

// Instrumen sintetis untuk uji format; bukan instrumen klinis RS.
const body = JSON.stringify({
  purpose: "nursing_screening", domain: "fall_risk", source: "Instrumen sintetis uji",
  items: [
    { code: "Q1", label: "Butir sintetis 1", options: [{ code: "A", label: "Pilihan A", score: 0 }, { code: "B", label: "Pilihan B", score: 3 }] },
    { code: "Q2", label: "Butir sintetis 2", options: [{ code: "A", label: "Pilihan A", score: 0 }, { code: "B", label: "Pilihan B", score: 2 }] },
  ],
  bands: [
    { code: "HIGH", label: "Tinggi sintetis", min_score: 3, max_score: 5, follow_up: "Tindak lanjut sintetis" },
    { code: "LOW", label: "Rendah sintetis", min_score: 0, max_score: 2 },
  ],
});

test("instrumen sah ditawarkan, dokumen lain diabaikan", () => {
  const rows = screeningInstruments([
    { id: "1", title: "Instrumen", content_hash: "h", body },
    { id: "2", title: "Protokol triase", content_hash: "h", body: JSON.stringify({ purpose: "emergency_triage", levels: [] }) },
    { id: "3", title: "Tanpa hash", body },
  ]);
  assert.deepEqual(rows.map(row => row.id), ["1"]);
});

test("pratinjau skor dan kategori dari instrumen", () => {
  const instrument = parseScreeningInstrument(body);
  assert.ok(instrument);
  assert.deepEqual(previewScreening(instrument, { Q1: "B" }), { complete: false, total: 3, band: null });
  const done = previewScreening(instrument, { Q1: "B", Q2: "B" });
  assert.equal(done.total, 5);
  assert.equal(done.band?.code, "HIGH");
  assert.equal(previewScreening(instrument, { Q1: "A", Q2: "B" }).band?.code, "LOW");
});

test("instrumen dengan kategori bercelah atau skor pecahan ditolak", () => {
  const raw = JSON.parse(body);
  assert.equal(parseScreeningInstrument(JSON.stringify({ ...raw, bands: [{ code: "L", label: "Rendah", min_score: 0, max_score: 1 }, { code: "H", label: "Tinggi", min_score: 3, max_score: 5 }] })), null);
  assert.equal(parseScreeningInstrument(JSON.stringify({ ...raw, bands: [{ code: "L", label: "Rendah", min_score: 0, max_score: 4 }] })), null);
  raw.items[0].options[1].score = 2.5;
  assert.equal(parseScreeningInstrument(JSON.stringify(raw)), null);
  assert.equal(parseScreeningInstrument("bukan json"), null);
});

test("teks keluhan dirangkai dari pilihan", () => {
  assert.equal(complaintText(["Demam", "Batuk"], " sejak dua hari "), "Demam, Batuk. Catatan: sejak dua hari");
  assert.equal(complaintText(["Demam"], ""), "Demam");
});

test("tempat pakai instrumen mengikuti kolom settings", () => {
  const plain = parseScreeningInstrument(body);
  assert.ok(plain && screeningAppliesTo(plain, "outpatient"));
  assert.equal(screeningAppliesTo(plain, "emergency"), false);
  const ward = parseScreeningInstrument(JSON.stringify({ ...JSON.parse(body), settings: ["inpatient", "emergency"] }));
  assert.ok(ward && screeningAppliesTo(ward, "inpatient") && screeningAppliesTo(ward, "emergency"));
  assert.equal(screeningAppliesTo(ward, "outpatient"), false);
  for (const settings of [[], ["icu"], ["inpatient", "inpatient"], "inpatient"])
    assert.equal(parseScreeningInstrument(JSON.stringify({ ...JSON.parse(body), settings })), null);
});

test("asesmen awal terstruktur untuk rawat jalan, IGD dan rawat inap", () => {
  assert.equal(structuredAssessmentAllowed("outpatient"), true);
  assert.equal(structuredAssessmentAllowed("inpatient"), true);
  assert.equal(structuredAssessmentAllowed("emergency"), true);
  assert.equal(structuredAssessmentAllowed("home_care"), false);
});

test("riwayat skrining menggabungkan asesmen awal dan skrining ulang, terbaru di atas", () => {
  const r = (domain, total, band) => ({ domain, total, band_label: band });
  const notes = [
    { id: "n2", status: "final", event_at: "2026-12-18T05:00:00Z", screening: { instrument_document_id: "i1", instrument_title: "UJI A", recorded_by_name: "Ns. B", result: r("fall_risk", 1, "Rendah") } },
    { id: "n1", status: "final", event_at: "2026-12-18T01:00:00Z", assessment: { recorded_by_name: "Ns. A", screenings: [{ instrument_document_id: "i1", instrument_title: "UJI A", result: r("fall_risk", 3, "Tinggi") }, { instrument_document_id: "i9", instrument_title: "UJI N", result: r("pain", 2, "Sedang") }] } },
    { id: "n3", status: "draft", event_at: "2026-12-18T07:00:00Z", screening: { instrument_document_id: "i2", instrument_title: "UJI B", result: r("fall_risk", 4, "Lain") } },
  ];
  const all = screeningHistory(notes, false);
  assert.deepEqual(all.map(g => g.domain), ["pain", "fall_risk"]);
  const fall = all.find(g => g.domain === "fall_risk").rows;
  assert.deepEqual(fall.map(x => [x.note_id, x.total, x.previous, x.source]), [["n3", 4, null, "rescreen"], ["n2", 1, 3, "rescreen"], ["n1", 3, null, "assessment"]]);
  assert.equal(fall[1].recorded_by, "Ns. B");
  assert.equal(fall[2].recorded_by, "Ns. A");
  const finals = screeningHistory(notes, true).find(g => g.domain === "fall_risk").rows;
  assert.deepEqual(finals.map(x => x.note_id), ["n2", "n1"]);
  assert.deepEqual(screeningHistory([{ id: "x", status: "final", event_at: "2026-12-18T00:00:00Z", screening: { instrument_document_id: "i", result: null } }], false), []);
});

test("perubahan skor hanya dibandingkan dengan instrumen yang sama dan tanpa tafsiran", () => {
  assert.equal(scoreChange({ total: 3, previous: null }), "");
  assert.equal(scoreChange({ total: 3, previous: 1 }), "naik dari 1");
  assert.equal(scoreChange({ total: 1, previous: 3 }), "turun dari 3");
  assert.equal(scoreChange({ total: 2, previous: 2 }), "sama dengan sebelumnya (2)");
});
