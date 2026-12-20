import test from "node:test";
import assert from "node:assert/strict";
import { readFile, mkdtemp, writeFile, stat } from "node:fs/promises";
import { tmpdir } from "node:os";
import path from "node:path";
import { spawnSync } from "node:child_process";
import { fileURLToPath } from "node:url";
import { validateMigration } from "../deploy/pilot/validate.mjs";
import { validateDrillArguments } from "../deploy/pilot/recovery-drill.mjs";

const fixture = JSON.parse(await readFile(new URL("../deploy/pilot/fixtures/migration-synthetic.json", import.meta.url)));
const fresh = () => structuredClone(fixture);
const codes = result => result.errors.map(v => v.code);

test("migration dry run conserves exact values beyond Number precision and is deterministic without writes", () => {
  const a = validateMigration(fresh()), b = validateMigration(fresh());
  assert.deepEqual(a, b);
  assert.equal(a.status, "validation_passed");
  assert.equal(a.reconciled_totals.patient_ar, "9007199254740993.0000");
  assert.equal(a.reconciled_stock_units[0].quantity, "2.5000");
  assert.equal(a.applied, false); assert.equal(a.ready_for_apply, false);
  assert.equal(a.mapping_evidence.external_api_verified, false);
});

test("duplicate identifiers and cross-owner external mapping conflicts are diagnosed without row values", () => {
  const v = fresh(); v.patients.push({...v.patients[0], name:"Synthetic Private Patient"});
  v.external_ids.push({...v.external_ids[0],local_id:"SYN-NONEXISTENT"});
  const r = validateMigration(v);
  for (const code of ["duplicate_local_id","duplicate_mrn","conflicting_external_id","missing_mapping_owner","count_mismatch"]) assert.ok(codes(r).includes(code),code);
  const output = JSON.stringify(r);
  for (const value of ["Synthetic Private Patient", "SYN-LEGACY-001", "SYN-NONEXISTENT", fixture.facility_id]) assert.ok(!output.includes(value));
});

test("strict decimal transport rejects floats, fractions of rupiah, exponent, NaN and excessive precision", () => {
  for (const bad of [1, "1.0001", "1e3", "NaN", "Infinity", "-1", "99999999999999999"]) {
    const v=fresh();v.opening_finance[0].amount=bad;
    assert.ok(codes(validateMigration(v)).includes("whole_idr_required"),String(bad));
  }
  const v=fresh();v.opening_stock[0].quantity="0.00001";
  assert.ok(codes(validateMigration(v)).includes("positive_exact_quantity_required"));
});

test("control totals compare source rows rather than accepting declared balances", () => {
  const v=fresh();v.control_totals.patient_ar="9007199254740992.0000";v.control_totals.stock_units[0].quantity="2.4999";
  const r=validateMigration(v);assert.equal(r.status,"validation_failed");
  assert.ok(codes(r).includes("amount_mismatch"));assert.ok(codes(r).includes("unit_quantity_mismatch"));
});

test("missing references, parent cycles, target collisions and expired available stock block preparation", () => {
  const v=fresh();v.master[0].parent_local_id="SYN-L1";
  v.master[0].target_id=v.master[1].target_id="22222222-2222-4222-8222-222222222222";
  v.opening_stock[0].item_local_id="SYN-UNKNOWN";v.opening_stock[0].expired_on="2020-01-01";
  v.opening_finance[1].payer_local_id="SYN-UNKNOWN";
  const c=codes(validateMigration(v));
  for(const code of ["master_parent_cycle","conflicting_target_id","missing_stock_item","expired_stock_not_available","missing_payer"])assert.ok(c.includes(code),code);
});

test("manual mapping attestation is bounded evidence and never external API verification", () => {
  const v=fresh();v.external_ids[0].verification="verified";
  assert.ok(codes(validateMigration(v)).includes("mapping_verification_required"));
  v.external_ids[0].verification="operator_attested";delete v.external_ids[0].evidence_reference;
  assert.ok(codes(validateMigration(v)).includes("mapping_evidence_required"));
});

test("stock quantities reconcile by unit and cannot silently combine unlike units", () => {
  const v=fresh();v.opening_stock.push({...v.opening_stock[0],local_id:"SYN-S2",batch_key:"SYN_BATCH_2",unit_code:"BOTTLE",quantity:"7.0000",value:"700"});
  v.control_totals.stock_value="3200";
  assert.ok(codes(validateMigration(v)).includes("missing_unit_total"));
  v.control_totals.stock_units.push({unit_code:"BOTTLE",quantity:"7"});
  const result=validateMigration(v);assert.equal(result.status,"validation_passed");
  assert.deepEqual(result.reconciled_stock_units,[{input_index:0,quantity:"2.5000"},{input_index:1,quantity:"7.0000"}]);
});

test("external mapping keys preserve tuple boundaries and dates cannot normalize an invalid day", () => {
  const v=fresh();v.data_classification="restricted";
  v.external_ids=[{...v.external_ids[0],namespace:"AA:BB",external_id:"CC"},{...v.external_ids[1],namespace:"AA",external_id:"BB:CC"}];
  assert.equal(validateMigration(v).status,"validation_passed");
  v.cutoff_at="2026-02-30T00:00:00+07:00";assert.ok(codes(validateMigration(v)).includes("timestamp_with_zone_required"));
});

test("restricted input report stays sanitized and unsupported or incomplete datasets cannot pass", () => {
  const v=fresh();v.data_classification="restricted";v.patients[0].name="PRIVATE_NAME_NEVER_LOG";
  assert.ok(!JSON.stringify(validateMigration(v)).includes("PRIVATE_NAME_NEVER_LOG"));
  delete v.cutoff_at;v.extra_secret="NOT_ALLOWED";v.patients[0].birth_date="2026-02-30";
  const c=codes(validateMigration(v));
  for(const code of ["timestamp_with_zone_required","unknown_field","invalid_date"])assert.ok(c.includes(code));
  assert.equal(validateMigration(null).status,"validation_failed");
});

test("CLI creates private report exclusively and does not expose source records", async () => {
  const dir=await mkdtemp(path.join(tmpdir(),"aluraya-t12-ops-")), source=path.join(dir,"source.json"),out=path.join(dir,"report.json");
  await writeFile(source,JSON.stringify(fixture),{mode:0o600});
  const script=fileURLToPath(new URL("../deploy/pilot/validate.mjs",import.meta.url));
  const run=()=>spawnSync(process.execPath,[script,source,"--output",out],{encoding:"utf8"});
  const result=run();assert.equal(result.status,0,result.stderr);
  const summary=JSON.parse(result.stdout);assert.equal(summary.status,"validation_passed");assert.match(summary.report_sha256,/^[a-f0-9]{64}$/);
  assert.equal((await stat(out)).mode&0o777,0o600);
  assert.ok(!result.stdout.includes("Synthetic Migration Patient"));
  const original=await readFile(out,"utf8");assert.equal(run().status,1);assert.equal(await readFile(out,"utf8"),original);
});

test("populated recovery guards refuse main/shared databases, unsafe destinations and absent writer acknowledgement", () => {
  const valid=["--source-db","aluraya_t12_1796060092909_0d155b9a_test","--files-dir","/private/synthetic/files","--output","work/new-report.json","--writers-quiesced"];
  assert.match(validateDrillArguments(valid).restore,/^aluraya_restore_t12_[0-9]+_[a-f0-9]+_test$/);
  for(const source of ["aluraya","aluraya_test","postgres","aluraya_t12_bad_test","aluraya_t12_123_abcdef_test;DROP DATABASE aluraya"]){const args=[...valid];args[1]=source;assert.throws(()=>validateDrillArguments(args));}
  assert.throws(()=>validateDrillArguments(valid.slice(0,-1)));
  assert.throws(()=>validateDrillArguments([...valid,"--restore-db","aluraya"]));
  const relative=[...valid];relative[3]="relative/files";assert.throws(()=>validateDrillArguments(relative));
  assert.throws(()=>validateDrillArguments([...valid,"--source-db",valid[1]]));
});
