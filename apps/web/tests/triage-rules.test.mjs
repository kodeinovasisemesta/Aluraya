import { test } from "node:test";
import assert from "node:assert/strict";
import { composeTriage, optionIsDanger, parseDangerThresholds, triageGroups } from "../src/features/episodes/triage-rules.ts";

// Semua angka di sini sintetis untuk menguji perilaku, bukan nilai klinis RS.
const synthetic = {
  source: "SOP sintetis uji",
  age_groups: [{ code: "SYN_A", label: "Kelompok sintetis A", vitals: { heart_rate: { min: 11, max: 22 }, spo2: { min: 50 }, temperature: { max: 38.5 } } }],
  gcs_danger_at_or_below: 5,
  pain_danger_at_or_above: 9,
  response_target_minutes: 7,
  danger_signs: ["Nyeri dada", "Meninggal saat tiba (DOA)"],
};
const filled = { round: ["Triase awal"], alive: ["Ada tanda kehidupan"], age: ["Kelompok sintetis A"], arrival: ["Datang sendiri"], case: ["Non-trauma"], complaint: ["Nyeri dada", "Demam"], airway: ["Paten"], breathing: ["Spontan, normal"], pulse: ["Kuat, teratur"], avpu: ["Alert"], allergy: ["Tidak ada"], pain: ["9"] };
const timing = { arrivedAt: "2026-12-17T01:00:00Z", contactAt: "2026-12-17T01:10:00Z" };

test("tanpa protokol: tidak ada penanda bahaya dan tidak ada angka bawaan", () => {
  const result = composeTriage({ ...filled, age: ["Remaja / dewasa ≥ 13 tahun"] }, { heart_rate: "250", spo2: "10", temperature: "44" }, { E: "1", V: "1", M: "1" }, "", timing, null);
  assert.deepEqual(result.dangers, []);
  assert.match(result.text, /Acuan tanda bahaya: tidak ada ambang dari protokol RS/);
  assert.doesNotMatch(result.text, /melebihi/);
  assert.equal(optionIsDanger("complaint", "Nyeri dada", null), false);
  assert.equal(optionIsDanger("pain", "10", null), false);
});

test("dengan protokol: penanda dihitung dari ambang master", () => {
  const { thresholds, error } = parseDangerThresholds(synthetic);
  assert.equal(error, "");
  const result = composeTriage(filled, { heart_rate: "23", spo2: "50", temperature: "38.6" }, { E: "1", V: "2", M: "2" }, "", timing, thresholds);
  assert.ok(result.dangers.includes("Keluhan utama: Nyeri dada"));
  assert.ok(result.dangers.includes("Skala nyeri (0–10): 9"));
  assert.ok(result.dangers.some(d => d.startsWith("Nadi 23")), "nadi di atas max");
  assert.ok(result.dangers.some(d => d.startsWith("Suhu 38.6")), "suhu di atas max");
  assert.ok(!result.dangers.some(d => d.startsWith("SpO₂")), "nilai sama dengan min bukan bahaya");
  assert.ok(result.dangers.includes("GCS 5 (≤ 5)"));
  assert.ok(!result.dangers.some(d => d.includes("Demam")));
  assert.match(result.text, /Waktu tanggap: 10 menit \(melebihi target 7 menit\)/);
  assert.match(result.text, /Acuan tanda bahaya: SOP sintetis uji/);
  assert.equal(optionIsDanger("pain", "8", thresholds), false);
});

test("kelompok usia mengikuti protokol, ambang tidak dipakai untuk usia lain", () => {
  const { thresholds } = parseDangerThresholds(synthetic);
  const ages = triageGroups(thresholds.age_groups.map(g => g.label))[0].groups.find(g => g.key === "age").options.map(o => o.value);
  assert.deepEqual(ages, ["Kelompok sintetis A"]);
  const result = composeTriage({ ...filled, age: ["Bayi < 1 tahun"] }, { heart_rate: "250" }, {}, "", timing, thresholds);
  assert.ok(!result.dangers.some(d => d.startsWith("Nadi")));
  assert.ok(result.missing.length === 0 || !result.missing.includes("Kelompok usia"));
});

test("format ambang salah: ditolak tanpa penanda (fail closed)", () => {
  const bad = [
    { ...synthetic, source: "" },
    { source: "SOP sintetis" },
    { ...synthetic, age_groups: [{ code: "A", label: "Kelompok A", vitals: { glucose: { min: 1 } } }] },
    { ...synthetic, age_groups: [{ code: "A", label: "Kelompok A", vitals: { heart_rate: { min: 50, max: 50 } } }] },
    { ...synthetic, age_groups: [{ code: "A", label: "Kelompok A", vitals: { temperature: { min: 35.15 } } }] },
    { ...synthetic, gcs_danger_at_or_below: 7.5 },
    { ...synthetic, pain_danger_at_or_above: 11 },
    { ...synthetic, response_target_minutes: 0 },
    { ...synthetic, danger_signs: ["X", "X"] },
    { ...synthetic, auto_level: "ATS1" },
    "teks",
    [],
  ];
  for (const raw of bad) {
    const parsed = parseDangerThresholds(raw);
    assert.equal(parsed.thresholds, null, JSON.stringify(raw));
    assert.match(parsed.error, /tidak sesuai format/);
  }
  assert.deepEqual(parseDangerThresholds(undefined), { thresholds: null, error: "" });
});
