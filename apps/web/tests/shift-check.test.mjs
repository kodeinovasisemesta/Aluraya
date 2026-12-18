import test from "node:test";
import assert from "node:assert/strict";
import { authorizedActions, authorizedUnits, shiftCheck } from "../src/features/care/shift-check.ts";

const labels = { outpatient: "Rawat jalan", emergency: "IGD", inpatient: "Rawat inap (termasuk ICU/HCU)", other: "Lainnya / penunjang" };
const units = [
  { id: "u-igd", name: "IGD", service_setting: "emergency" },
  { id: "u-icu", name: "ICU", service_setting: "inpatient" },
  { id: "u-poli", name: "Poli Umum" },
];
const nurse = { id: "s1", name: "Ns. Uji", authorities: [
  { unit_id: "U-IGD", action_code: "IGD_CARE", until: "2027-01-01T00:00:00Z" },
  { unit_id: "u-icu", action_code: "ICU_CARE", until: "2027-02-01T00:00:00Z" },
] };

test("unit dan tindakan yang boleh dipilih mengikuti kewenangan aktif", () => {
  assert.deepEqual([...authorizedUnits(nurse)].sort(), ["u-icu", "u-igd"]);
  assert.deepEqual(authorizedActions(nurse, "u-igd"), ["IGD_CARE"]);
  assert.deepEqual(authorizedActions(nurse, "u-poli"), []);
});

test("peringatan bila unit atau tindakan tidak cocok, info bila cocok", () => {
  assert.equal(shiftCheck(undefined, "", "", units, labels), null);
  assert.match(shiftCheck(nurse, "", "", units, labels).text, /Kewenangan aktif di: IGD, ICU/);
  const wrongUnit = shiftCheck(nurse, "u-poli", "", units, labels);
  assert.equal(wrongUnit.tone, "warning");
  assert.match(wrongUnit.text, /tidak punya kewenangan di Poli Umum/);
  const wrongAction = shiftCheck(nurse, "u-icu", "IGD_CARE", units, labels);
  assert.equal(wrongAction.tone, "warning");
  assert.match(wrongAction.text, /Pilih: ICU_CARE/);
  const ok = shiftCheck(nurse, "u-icu", "icu_care", units, labels);
  assert.equal(ok.tone, "info");
  assert.match(ok.text, /membuka pasien Rawat inap \(termasuk ICU\/HCU\) di ICU/);
  assert.equal(shiftCheck({ id: "s2", name: "Ns. Baru", authorities: [] }, "u-igd", "", units, labels).tone, "warning");
});

test("unit tanpa jenis layanan disebut belum ditandai", () => {
  const poliNurse = { id: "s3", authorities: [{ unit_id: "u-poli", action_code: "POLI", until: "2027-01-01T00:00:00Z" }] };
  assert.match(shiftCheck(poliNurse, "u-poli", "POLI", units, labels).text, /jenis layanan belum ditandai/);
});
