import test from "node:test";
import assert from "node:assert/strict";
import { serviceSettingLabels, setNestedField } from "../src/lib/service-settings.ts";

test("jenis layanan unit hanya rawat jalan, IGD, rawat inap dan lainnya", () => {
  assert.deepEqual(Object.keys(serviceSettingLabels), ["outpatient", "emergency", "inpatient", "other"]);
  assert.match(serviceSettingLabels.inpatient, /ICU\/HCU/);
});

test("kolom bertitik mengisi satu kunci tanpa membuang atribut lain", () => {
  const edited = {};
  setNestedField(edited, { attributes: { floor: "2", service_setting: "outpatient" } }, "attributes.service_setting", "inpatient");
  assert.deepEqual(edited, { attributes: { floor: "2", service_setting: "inpatient" } });

  const fromJson = { attributes: { floor: "3" } };
  setNestedField(fromJson, { attributes: { floor: "2" } }, "attributes.service_setting", "emergency");
  assert.deepEqual(fromJson, { attributes: { floor: "3", service_setting: "emergency" } });

  const cleared = {};
  setNestedField(cleared, { attributes: { floor: "2", service_setting: "other" } }, "attributes.service_setting", "");
  assert.deepEqual(cleared, { attributes: { floor: "2" } });

  const created = {};
  setNestedField(created, null, "attributes.service_setting", "outpatient");
  assert.deepEqual(created, { attributes: { service_setting: "outpatient" } });
});
