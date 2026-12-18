import assert from "node:assert/strict";
import test from "node:test";
import { patientFormValues } from "../src/features/mpi/patient-validation.ts";

const now = new Date("2026-12-17T17:00:00Z"); // Midnight in Jakarta.
function form(values = {}) {
  const data = new FormData();
  for (const [key, value] of Object.entries({
    name: "Pasien simulasi", sex: "unknown", identity_kind: "known", identity_status: "unverified",
    verification_source: "unknown", identifier_rows: "0", "identifier.0.system": "nik", ...values,
  })) data.set(key, value);
  return data;
}

test("optional empty NIK and contacts are omitted or empty", () => {
  const { input, errors } = patientFormValues(form(), now);
  assert.deepEqual(errors, {});
  assert.deepEqual(input.identifiers, []);
  assert.equal(input.birth_date, null);
});

test("a valid name does not mask the actual phone and date errors", () => {
  const data = form({ phone: "+62 (12)", birth_date: "2026-12-19", email: "invalid" });
  assert.deepEqual(Object.keys(patientFormValues(data, now).errors), ["birth_date", "phone", "email"]);
  data.set("phone", "+62 (123)");
  data.set("email", "nama@example.org");
  for (const day of ["1799-12-31","2025-02-29"]) {
    data.set("birth_date", day);
    assert.ok(patientFormValues(data, now).errors.birth_date);
  }
  data.set("birth_date", "2026-12-18");
  assert.deepEqual(patientFormValues(data, now).errors, {});
});

test("checks temporary status and verified evidence independently", () => {
  const data = form({ name: "  x ", identity_kind: "unknown", identity_status: "verified", evidence_note: " xx " });
  assert.deepEqual(Object.keys(patientFormValues(data, now).errors), ["name", "identity_status", "verification_source", "evidence_note"]);
  data.set("name", "Pasien tanpa identitas");
  data.set("identity_status", "temporary");
  assert.deepEqual(patientFormValues(data, now).errors, {});
});

test("identifier rows remain addressable after removing a sibling or skipping a blank NIK", () => {
  const data = form();
  data.append("identifier_rows", "1002");
  data.set("identifier.1002.system", "NIK");
  data.set("identifier.1002.value", "1234");
  const result = patientFormValues(data, now);
  assert.deepEqual(Object.keys(result.errors), ["identifier.1002.value"]);
  assert.equal(result.fields["identifiers.0.value"], "identifier.1002.value");
  data.set("identifier.1002.value", "0".repeat(16));
  assert.deepEqual(patientFormValues(data, now).errors, {});
  data.set("identifier.0.value", "0".repeat(16));
  assert.match(patientFormValues(data, now).errors["identifier.1002.value"], /sudah diisi/);
});

test("an invalid relationship period points at its own end, preserves other input and accepts an open end", () => {
  const data = form({related_rows:"1007"});
  const prefix = "related.1007.";
  const start = "2026-12-18T12:30";
  for (const [field,value] of Object.entries({
    name:"Wali simulasi", relationship:"Wali", evidence_type:"Surat", evidence_reference:"REF-UJI",
    valid_from:start, valid_until:start,
  })) data.set(prefix + field, value);
  const result = patientFormValues(data, now);
  assert.deepEqual(Object.keys(result.errors), [prefix+"valid_until"]);
  assert.equal(result.fields["related_people.0.valid_until"],prefix+"valid_until");
  assert.equal(result.input.related_people[0].evidence_reference, "REF-UJI");
  data.set(prefix+"valid_until","2026-12-18T12:31");
  assert.deepEqual(patientFormValues(data, now).errors, {});
  data.delete(prefix+"valid_until");
  assert.deepEqual(patientFormValues(data, now).errors, {});
  data.delete(prefix+"valid_from");
  data.set(prefix+"valid_until","2024-01-01T00:00");
  assert.match(patientFormValues(data, now).errors[prefix+"valid_until"], /sekarang/);
  data.set(prefix+"valid_from", "invalid");
  assert.ok(patientFormValues(data, now).errors[prefix+"valid_from"]);
});
