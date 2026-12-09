#!/usr/bin/env node
// Read-only preparation validation. This module never connects to a database.
import { createHash } from "node:crypto";
import { readFile, open } from "node:fs/promises";
import path from "node:path";
import { fileURLToPath } from "node:url";

export const SCHEMA = "ALURAYA_PILOT_MIGRATION_V1";
const MAX_ROWS = 100_000, MAX_BYTES = 10 * 1024 * 1024;
const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[1-5][0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/i;
const LOCAL = /^[A-Za-z][A-Za-z0-9_.:-]{1,99}$/;
const CODE = /^[A-Za-z][A-Za-z0-9_.:-]{0,99}$/;
const KINDS = new Set(["facility", "unit", "room", "bed", "service_class", "warehouse", "stock_location", "catalog", "drug", "stock_item", "payer", "account"]);
const SECTION = ["patients", "master", "opening_stock", "opening_finance", "external_ids"];
const object = x => !!x && typeof x === "object" && !Array.isArray(x);
const string = (x, min = 1, max = 200) => typeof x === "string" && x.length >= min && x.length <= max && x.trim() === x && !/[\x00-\x1f\x7f]/.test(x);
const sha = value => createHash("sha256").update(value).digest("hex");
const canonical = value => Array.isArray(value) ? value.map(canonical) : object(value) ? Object.fromEntries(Object.keys(value).sort().map(k => [k, canonical(value[k])])) : value;
const exact = (v, max = 16) => {
  if (typeof v !== "string" || !new RegExp(`^(?:0|[1-9][0-9]{0,${max - 1}})(?:\\.[0-9]{1,4})?$`).test(v)) return null;
  const [whole, fraction = ""] = v.split(".");
  return BigInt(whole) * 10_000n + BigInt(fraction.padEnd(4, "0"));
};
const decimal = v => `${v / 10_000n}.${String(v % 10_000n).padStart(4, "0")}`;
const validDate = v => typeof v === "string" && /^\d{4}-\d{2}-\d{2}$/.test(v) && Number.isFinite(Date.parse(v)) && new Date(v).toISOString().slice(0, 10) === v;
const validTime = v => typeof v === "string" && /^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:\.\d{1,3})?(?:Z|[+-]\d{2}:\d{2})$/.test(v) && validDate(v.slice(0,10)) && Number.isFinite(Date.parse(v));
const tuple = (...values) => JSON.stringify(values);

export function validateMigration(input) {
  const errors = []; let errorCount = 0;
  const fail = (location, code) => { errorCount++; if (errors.length < 100) errors.push({ location, code }); };
  const shape = (row, location, keys) => {
    if (!object(row)) { fail(location, "object_required"); return false; }
    if (Object.keys(row).some(k => !keys.includes(k))) fail(location, "unknown_field");
    return true;
  };
  const empty = { schema_version: SCHEMA, report_kind: "migration_dry_run", applied: false, ready_for_apply: false };
  if (!shape(input, "$", ["schema_version", "data_classification", "facility_id", "cutoff_at", ...SECTION, "control_totals"])) return { ...empty, status: "validation_failed", errors, error_count: errorCount };
  if (input.schema_version !== SCHEMA) fail("$.schema_version", "unsupported_schema");
  if (!["synthetic", "restricted"].includes(input.data_classification)) fail("$.data_classification", "classification_required");
  if (!UUID.test(input.facility_id ?? "")) fail("$.facility_id", "uuid_required");
  if (!validTime(input.cutoff_at)) fail("$.cutoff_at", "timestamp_with_zone_required");
  let count = 0;
  for (const key of SECTION) {
    if (!Array.isArray(input[key])) fail(`$.${key}`, "array_required");
    count += Array.isArray(input[key]) ? input[key].length : 0;
  }
  if (count > MAX_ROWS) fail("$", "row_limit_exceeded");
  const rows = key => count > MAX_ROWS ? [] : Array.isArray(input[key]) ? input[key] : [];
  const patients = new Map(), masters = new Map(), used = new Set(), target = new Set();
  const unique = (set, key, at, code) => { if (set.has(key)) fail(at, code); else set.add(key); };
  const identity = (row, at, kind, map) => {
    if (!LOCAL.test(row.local_id ?? "")) fail(`${at}.local_id`, "local_id_required");
    else {
      unique(used, `${kind}:${row.local_id}`, at, "duplicate_local_id");
      map?.set(row.local_id, row);
    }
    if (row.target_id != null) {
      if (!UUID.test(row.target_id)) fail(`${at}.target_id`, "uuid_required");
      else unique(target, `${kind}:${row.target_id.toLowerCase()}`, at, "conflicting_target_id");
    }
  };
  const mrns = new Set();
  rows("patients").forEach((row, i) => {
    const at = `$.patients[${i}]`;
    if (!shape(row, at, ["local_id", "target_id", "mrn", "name", "birth_date", "sex"])) return;
    identity(row, at, "patient", patients);
    if (!CODE.test(row.mrn ?? "")) fail(`${at}.mrn`, "mrn_required");
    else unique(mrns, row.mrn.toUpperCase(), at, "duplicate_mrn");
    if (!string(row.name)) fail(`${at}.name`, "name_required");
    if (row.birth_date != null && !validDate(row.birth_date)) fail(`${at}.birth_date`, "invalid_date");
    if (!["male", "female", "other", "unknown"].includes(row.sex)) fail(`${at}.sex`, "sex_required");
    if (input.data_classification === "synthetic" && (!/^SYN[_.:-]/i.test(row.mrn ?? "") || !/^(?:Synthetic|Pasien Sintetis)\b/i.test(row.name ?? ""))) fail(at, "synthetic_label_required");
  });
  const masterCodes = new Set();
  rows("master").forEach((row, i) => {
    const at = `$.master[${i}]`;
    if (!shape(row, at, ["local_id", "target_id", "kind", "code", "name", "parent_local_id"])) return;
    identity(row, at, "master", masters);
    if (!KINDS.has(row.kind)) fail(`${at}.kind`, "unsupported_master_kind");
    if (!CODE.test(row.code ?? "")) fail(`${at}.code`, "code_required");
    else unique(masterCodes, `${row.kind}:${row.code.toUpperCase()}`, at, "duplicate_master_code");
    if (!string(row.name)) fail(`${at}.name`, "name_required");
  });
  rows("master").forEach((row, i) => {
    if (!object(row) || row.parent_local_id == null) return;
    const at = `$.master[${i}].parent_local_id`;
    if (!masters.has(row.parent_local_id)) { fail(at, "missing_master_parent"); return; }
    if (row.kind === "stock_location" && masters.get(row.parent_local_id)?.kind !== "warehouse") fail(at, "warehouse_parent_required");
  });
  const visitedParents=new Set();
  rows("master").forEach((row,i)=>{
    if(!object(row)||visitedParents.has(row.local_id))return;
    const chain=[],inChain=new Set();let cursor=row.local_id;
    while(masters.has(cursor)&&!visitedParents.has(cursor)){
      if(inChain.has(cursor)){fail(`$.master[${i}].parent_local_id`,"master_parent_cycle");break;}
      chain.push(cursor);inChain.add(cursor);cursor=masters.get(cursor).parent_local_id;
    }
    chain.forEach(key=>visitedParents.add(key));
  });
  const totals = { stock_value: 0n, patient_ar: 0n, payer_ar: 0n, deposit: 0n };
  const stockUnits = new Map();
  const stockKeys = new Set();
  const money = (v, at, positive = false) => {
    const n = exact(v);
    if (n == null || n % 10_000n !== 0n || positive && n <= 0n) { fail(at, "whole_idr_required"); return 0n; }
    return n;
  };
  const cutoffDay = validTime(input.cutoff_at) ? new Date(Date.parse(input.cutoff_at) + 7 * 3_600_000).toISOString().slice(0, 10) : null;
  rows("opening_stock").forEach((row, i) => {
    const at = `$.opening_stock[${i}]`;
    if (!shape(row, at, ["local_id", "item_local_id", "location_local_id", "batch_key", "unit_code", "quantity", "value", "expired_on", "status"])) return;
    identity(row, at, "opening_stock");
    if (!["drug", "stock_item"].includes(masters.get(row.item_local_id)?.kind)) fail(`${at}.item_local_id`, "missing_stock_item");
    if (!["warehouse", "stock_location"].includes(masters.get(row.location_local_id)?.kind)) fail(`${at}.location_local_id`, "missing_stock_location");
    if (!CODE.test(row.batch_key ?? "") || !CODE.test(row.unit_code ?? "")) fail(at, "batch_unit_required");
    unique(stockKeys, tuple(row.item_local_id,row.location_local_id,row.batch_key), at, "duplicate_stock_batch_location");
    const qty = exact(row.quantity);
    if (qty == null || qty <= 0n) fail(`${at}.quantity`, "positive_exact_quantity_required");
    else if(CODE.test(row.unit_code ?? "")) stockUnits.set(row.unit_code,(stockUnits.get(row.unit_code)??0n)+qty);
    totals.stock_value += money(row.value, `${at}.value`);
    if (row.expired_on != null && !validDate(row.expired_on)) fail(`${at}.expired_on`, "invalid_date");
    if (!["available", "quarantine", "recall"].includes(row.status)) fail(`${at}.status`, "stock_status_required");
    if (row.status === "available" && validDate(row.expired_on) && cutoffDay && row.expired_on < cutoffDay) fail(at, "expired_stock_not_available");
  });
  rows("opening_finance").forEach((row, i) => {
    const at = `$.opening_finance[${i}]`;
    if (!shape(row, at, ["local_id", "patient_local_id", "payer_local_id", "kind", "amount", "source_reference"])) return;
    identity(row, at, "opening_finance");
    if (!patients.has(row.patient_local_id)) fail(`${at}.patient_local_id`, "missing_patient");
    if (!["patient_ar", "payer_ar", "deposit"].includes(row.kind)) fail(`${at}.kind`, "unsupported_finance_kind");
    const amount = money(row.amount, `${at}.amount`, true);
    if (Object.hasOwn(totals, row.kind)) totals[row.kind] += amount;
    if (!string(row.source_reference, 3, 200)) fail(`${at}.source_reference`, "source_reference_required");
    if (row.kind === "payer_ar" && masters.get(row.payer_local_id)?.kind !== "payer") fail(`${at}.payer_local_id`, "missing_payer");
    if (row.kind !== "payer_ar" && row.payer_local_id != null) fail(`${at}.payer_local_id`, "unexpected_payer");
  });
  const external = new Set(), assignments = new Set();
  let operatorAttestedMappings = 0;
  rows("external_ids").forEach((row, i) => {
    const at = `$.external_ids[${i}]`;
    if (!shape(row, at, ["owner_kind", "local_id", "namespace", "external_id", "verification", "evidence_reference"])) return;
    const owner = row.owner_kind === "patient" ? patients : row.owner_kind === "master" ? masters : null;
    if (!owner?.has(row.local_id)) fail(at, "missing_mapping_owner");
    if (!CODE.test(row.namespace ?? "") || !string(row.external_id, 1, 200)) fail(at, "external_mapping_required");
    unique(external, tuple(row.namespace,row.external_id), at, "conflicting_external_id");
    unique(assignments, tuple(row.owner_kind,row.local_id,row.namespace), at, "duplicate_owner_namespace");
    if (!["unverified", "operator_attested"].includes(row.verification)) fail(`${at}.verification`, "mapping_verification_required");
    if (row.verification === "operator_attested") {
      operatorAttestedMappings++;
      if (!string(row.evidence_reference, 3, 200)) fail(`${at}.evidence_reference`, "mapping_evidence_required");
    }
    if (input.data_classification === "synthetic" && !/^SYN[_.:-]/i.test(row.external_id ?? "")) fail(at, "synthetic_external_id_required");
  });
  const stockUnitSummary=[];
  if (shape(input.control_totals, "$.control_totals", ["patients", "master", "stock_units", ...Object.keys(totals)])) {
    for (const key of ["patients", "master"]) if (input.control_totals[key] !== String(rows(key).length)) fail(`$.control_totals.${key}`, "count_mismatch");
    for (const [key, value] of Object.entries(totals)) if (exact(input.control_totals[key], 30) !== value) fail(`$.control_totals.${key}`, "amount_mismatch");
    const seenUnits = new Set();
    if(!Array.isArray(input.control_totals.stock_units)) fail("$.control_totals.stock_units","array_required");
    else input.control_totals.stock_units.forEach((row,i)=>{
      const at=`$.control_totals.stock_units[${i}]`;
      if(!shape(row,at,["unit_code","quantity"]))return;
      if(!CODE.test(row.unit_code??"")) fail(at,"unit_code_required");
      unique(seenUnits,row.unit_code,at,"duplicate_unit_total");
      const actual=stockUnits.get(row.unit_code);
      if(actual==null || exact(row.quantity,30)!==actual)fail(at,"unit_quantity_mismatch");
      stockUnitSummary.push({input_index:i,quantity:decimal(actual??0n)});
    });
    if([...stockUnits.keys()].some(key=>!seenUnits.has(key)))fail("$.control_totals.stock_units","missing_unit_total");
  }
  return {
    ...empty, status: errorCount ? "validation_failed" : "validation_passed",
    data_classification: ["synthetic", "restricted"].includes(input.data_classification) ? input.data_classification : "unknown",
    source_sha256: sha(JSON.stringify(canonical(input))),
    counts: Object.fromEntries(SECTION.map(key => [key, rows(key).length])),
    reconciled_totals: Object.fromEntries(Object.entries(totals).map(([key, v]) => [key, decimal(v)])),
    reconciled_stock_units: stockUnitSummary,
    mapping_evidence: { operator_attested: operatorAttestedMappings, external_api_verified: false },
    error_count: errorCount, errors, errors_truncated: errorCount > errors.length,
    required_follow_up: ["owner_api_import_authorization", "source_to_target_reconciliation", "master_and_saldo_approval", "external_mapping_owner_verification", "hospital_acceptance"],
  };
}

async function cli() {
  const args = process.argv.slice(2);
  if (![1, 3].includes(args.length) || args.length === 3 && args[1] !== "--output") throw Error("usage");
  const bytes = await readFile(args[0]);
  if (bytes.length > MAX_BYTES) throw Error("input_limit");
  const report = validateMigration(JSON.parse(bytes.toString("utf8")));
  report.tool_sha256=sha(await readFile(fileURLToPath(import.meta.url)));
  const output = JSON.stringify(report, null, 2) + "\n";
  if (args[2]) {
    const file = await open(args[2], "wx", 0o600);
    try { await file.writeFile(output); } finally { await file.close(); }
    console.log(JSON.stringify({ status: report.status, report_kind: report.report_kind, report_sha256: sha(output), counts: report.counts, error_count: report.error_count, applied: false }));
  } else process.stdout.write(output);
  if (report.status !== "validation_passed") process.exitCode = 1;
}
if (process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)) cli().catch(() => {
  console.error("Pilot migration dry run failed; check input schema, size, file access and exclusive report destination. No row values or credentials were printed.");
  process.exitCode = 1;
});
