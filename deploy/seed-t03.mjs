#!/usr/bin/env node
// Development fixtures travel through the same Next proxy/session/CSRF API as
// the UI. No SQL, default account, clinical grants or automatic review is used.
import { readFile } from "node:fs/promises";
import { fileURLToPath } from "node:url";
import path from "node:path";

const fixtureURL = new URL("./fixtures/t03-synthetic.json", import.meta.url);
const uuid = /^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$/i;
const code = /^DEMO_[A-Z0-9_]{1,59}$/;
const requiredPermissions = ["master.read", "master.write", "catalog.read", "catalog.write", "people.read", "people.write", "pharmacy.read", "pharmacy.write", "governance.read", "governance.write"];

function ensure(condition, message) { if (!condition) throw new Error(message); }
function fields(value, keys) {
  ensure(value && typeof value === "object" && !Array.isArray(value), "Invalid synthetic fixture object.");
  ensure(Object.keys(value).length === keys.length && keys.every(key => Object.hasOwn(value, key)), "Unexpected synthetic fixture fields.");
}
function syntheticName(value) { return typeof value === "string" && value.startsWith("DEMO ") && value.length <= 160; }
function mapping(value) { return value && typeof value === "object" && !Array.isArray(value) && value.synthetic === true; }

export function validateFixture(fixture) {
  fields(fixture, ["schema_version", "synthetic", "purpose", "facility", "unit", "staff", "catalogs", "formulary", "documents"]);
  ensure(fixture.schema_version === 1 && fixture.synthetic === true && fixture.purpose === "synthetic-development-only", "Only the synthetic development fixture is supported.");
  for (const node of [fixture.facility, fixture.unit]) {
    fields(node, ["code", "name"]);
    ensure(code.test(node.code) && syntheticName(node.name), "Organization fixtures must use DEMO codes and names.");
  }
  for (const key of ["staff", "catalogs", "formulary", "documents"]) ensure(Array.isArray(fixture[key]) && fixture[key].length > 0 && fixture[key].length <= 20, "Invalid synthetic fixture collection.");
  const keys = new Set();
  for (const row of fixture.staff) {
    fields(row, ["employee_code", "name", "profession"]);
    ensure(code.test(row.employee_code) && syntheticName(row.name) && row.profession === "administrative", "Seed staff must be synthetic administrative staff without an IAM account.");
    ensure(!keys.has(row.employee_code), "Duplicate synthetic fixture code."); keys.add(row.employee_code);
  }
  for (const row of fixture.catalogs) {
    fields(row, ["kind", "code", "name", "code_system", "code_version", "mapping"]);
    ensure(["diagnosis", "procedure", "examination", "unit"].includes(row.kind) && code.test(row.code) && syntheticName(row.name) && row.code_system === "ALURAYA-DEMO" && row.code_version === "1" && mapping(row.mapping), "Catalog fixtures must use synthetic terminology.");
    ensure(!keys.has(row.code), "Duplicate synthetic fixture code."); keys.add(row.code);
  }
  for (const row of fixture.formulary) {
    fields(row, ["code", "name", "code_system", "code_version", "dosage_form", "strength", "base_unit", "dispense_unit", "conversion_factor", "mapping"]);
    ensure(code.test(row.code) && syntheticName(row.name) && row.name.includes("Bukan Obat") && row.code_system === "ALURAYA-DEMO" && row.code_version === "1" && row.dosage_form === "SIMULASI" && row.strength === "SIMULASI" && row.base_unit === "DEMO_UNIT" && row.dispense_unit === "DEMO_UNIT" && row.conversion_factor === "1" && mapping(row.mapping), "Formulary fixtures must remain synthetic non-drug examples.");
    ensure(!keys.has(row.code), "Duplicate synthetic fixture code."); keys.add(row.code);
  }
  for (const row of fixture.documents) {
    fields(row, ["type", "code", "title", "content_type", "body"]);
    ensure(["sop", "configuration"].includes(row.type) && code.test(row.code) && syntheticName(row.title) && typeof row.body === "string" && row.body.length > 0 && row.body.length <= 32768, "Invalid synthetic document fixture.");
    ensure(!keys.has(row.code), "Duplicate synthetic fixture code."); keys.add(row.code);
    if (row.type === "configuration") {
      let body;
      try { body = JSON.parse(row.body); } catch { throw new Error("Synthetic configuration must contain valid JSON."); }
      ensure(row.content_type === "application/json" && body.synthetic === true && body.clinical_use === false, "Synthetic configuration must disable clinical use.");
    } else ensure(row.content_type === "text/plain" && row.body.startsWith("DEMO SINTETIS."), "SOP fixture must identify its synthetic purpose.");
  }
  return 2 + fixture.staff.length + fixture.catalogs.length + fixture.formulary.length + fixture.documents.length;
}

export function localOrigin(value = "http://127.0.0.1:3100") {
  let url;
  try { url = new URL(value); } catch { throw new Error("SEED_WEB_URL must be a local Next.js origin."); }
  ensure(url.protocol === "http:" && ["localhost", "127.0.0.1", "[::1]"].includes(url.hostname) && !url.username && !url.password && url.pathname === "/" && !url.search && !url.hash, "SEED_WEB_URL must be a local HTTP Next.js origin without credentials or a path.");
  return url.origin;
}

export async function seedT03({ env = process.env, args = [], fixture, fetchImpl = globalThis.fetch, log = console.log, now = new Date() } = {}) {
  ensure(args.every(arg => arg === "--validate-only") && args.length <= 1, "Usage: node deploy/seed-t03.mjs [--validate-only]");
  fixture ??= JSON.parse(await readFile(fixtureURL, "utf8"));
  const planned = validateFixture(fixture);
  const origin = localOrigin(env.SEED_WEB_URL);
  if (args.includes("--validate-only")) {
    log(`Validated ${planned} synthetic T03 fixture records offline; no network requests or writes.`);
    return { validated: planned, created: 0, preserved: 0 };
  }
  ensure(["development", "test"].includes(env.APP_ENV) && env.ALURAYA_SEED_SYNTHETIC === "1", "Set APP_ENV=development or test and ALURAYA_SEED_SYNTHETIC=1 explicitly before seeding.");
  ensure(typeof env.SEED_ADMIN_EMAIL === "string" && /^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(env.SEED_ADMIN_EMAIL) && env.SEED_ADMIN_EMAIL.length <= 254 && typeof env.SEED_ADMIN_PASSWORD === "string" && env.SEED_ADMIN_PASSWORD.length >= 12 && env.SEED_ADMIN_PASSWORD.length <= 72 && /^\d{6}$/.test(env.SEED_ADMIN_MFA_CODE ?? ""), "Set explicit SEED_ADMIN_EMAIL, SEED_ADMIN_PASSWORD and a fresh six-digit SEED_ADMIN_MFA_CODE for an enrolled administrator.");
  ensure(typeof fetchImpl === "function", "HTTP fetch is unavailable.");
  const counts = { validated: planned, created: 0, preserved: 0 };
  let session;
  async function request(method, route, body) {
    const headers = new Headers({ Origin: origin, Accept: "application/json" });
    if (body !== undefined) headers.set("Content-Type", "application/json");
    if (session) { headers.set("Cookie", session.cookie); headers.set("X-CSRF-Token", session.csrf); }
    let response;
    try {
      response = await fetchImpl(`${origin}/api/backend/${route}`, { method, headers, body: body === undefined ? undefined : JSON.stringify(body), cache: "no-store", redirect: "manual", signal: AbortSignal.timeout(30000) });
    } catch { throw new Error("Local seed HTTP request failed; check the Next.js and API services."); }
    ensure(response.ok, `Seed request ${method} ${route.split("?")[0]} failed (HTTP ${response.status}); existing records were preserved. Fix the cause and rerun to resume.`);
    let data;
    try { data = response.status === 204 ? {} : await response.json(); } catch { throw new Error("Seed API returned an invalid JSON response."); }
    return { response, data };
  }
  async function find(route, predicate) {
    for (let offset = 0; offset < 100000; offset += 100) {
      const separator = route.includes("?") ? "&" : "?";
      const { data } = await request("GET", `${route}${separator}limit=100&offset=${offset}`);
      ensure(Array.isArray(data.items), "Seed list response is missing its items array.");
      const match = data.items.find(predicate);
      if (match) return match;
      if (data.items.length < 100) return undefined;
    }
    throw new Error("Seed lookup exceeded its pagination bound; review the local master data.");
  }
  async function preserveOrCreate(route, body, predicate, label, lookup = route) {
    const existing = await find(lookup, predicate);
    if (existing) { counts.preserved++; log(`Preserved existing ${label}.`); return existing; }
    // A concurrent seed may win the create; a later invocation will resume via
    // the scoped lookup. Never turn a conflict into an update or approval.
    const { data } = await request("POST", route, body);
    ensure(data.item && typeof data.item.id === "string", "Seed create response is missing its item.");
    counts.created++; log(`Created synthetic ${label}.`); return data.item;
  }
  const today = new Intl.DateTimeFormat("en-CA", { timeZone: "Asia/Jakarta", year: "numeric", month: "2-digit", day: "2-digit" }).format(now);
  try {
    const login = await request("POST", "auth/login", { email: env.SEED_ADMIN_EMAIL, password: env.SEED_ADMIN_PASSWORD, mfa_code: env.SEED_ADMIN_MFA_CODE });
    const cookies = login.response.headers.getSetCookie();
    const cookie = cookies.find(value => value.startsWith("aluraya_session="));
    ensure(cookie && /;\s*HttpOnly(?:;|$)/i.test(cookie) && /;\s*SameSite=Strict(?:;|$)/i.test(cookie) && typeof login.data.csrf_token === "string" && login.data.csrf_token.length >= 32, "Seed login did not return a protected session and CSRF token.");
    session = { cookie: cookie.split(";")[0], csrf: login.data.csrf_token };
    const { data: me } = await request("GET", "auth/me");
    ensure(me.user?.role === "admin" && me.user.active === true && me.user.mfa_enabled === true && me.mfa_setup_required === false && uuid.test(me.user.facility_id) && uuid.test(me.user.unit_id), "Seed requires an active administrator with enrolled, authenticated MFA and an explicit facility/unit scope.");
    ensure(Array.isArray(me.permissions) && requiredPermissions.every(permission => me.permissions.includes(permission)), "Administrator lacks one or more T03 seed permissions.");
    const facility = await preserveOrCreate("master/organization/facilities", fixture.facility, row => row.id === me.user.facility_id, "facility");
    ensure(facility.id === me.user.facility_id && facility.active === true, "Current facility must be active; review it before seeding.");
    const unit = await preserveOrCreate("master/organization/units", { ...fixture.unit, id: me.user.unit_id, parent_id: me.user.facility_id }, row => row.id === me.user.unit_id, "session unit");
    ensure(unit.id === me.user.unit_id && unit.facility_id === me.user.facility_id && unit.active === true, "Current session unit must be active and in the same facility.");
    for (const row of fixture.staff) await preserveOrCreate("people/staff", row, item => item.employee_code?.toUpperCase() === row.employee_code, "administrative staff", `people/staff?q=${encodeURIComponent(row.employee_code)}`);
    for (const row of fixture.catalogs) await preserveOrCreate("master/catalogs", { ...row, effective_from: today, effective_to: null }, item => item.kind === row.kind && item.code?.toUpperCase() === row.code, "catalog draft", `master/catalogs?kind=${row.kind}&q=${encodeURIComponent(row.code)}`);
    for (const row of fixture.formulary) await preserveOrCreate("pharmacy/formulary", { ...row, effective_from: today, effective_to: null }, item => item.code?.toUpperCase() === row.code, "formulary draft", `pharmacy/formulary?q=${encodeURIComponent(row.code)}`);
    for (const row of fixture.documents) await preserveOrCreate("governance/documents", row, item => item.type === row.type && item.code?.toUpperCase() === row.code, "governance draft", `governance/documents?type=${row.type}&q=${encodeURIComponent(row.code)}`);
    log(`T03 synthetic seed complete: ${counts.created} created, ${counts.preserved} preserved. Review drafts using a different authorized account.`);
    return counts;
  } finally {
    if (session) await request("POST", "auth/logout", {}).catch(() => { log("Seed session logout could not be confirmed; revoke the session from account settings."); });
  }
}

if (process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  seedT03({ args: process.argv.slice(2) }).catch(error => { console.error(error instanceof Error ? error.message : "Synthetic seed failed."); process.exitCode = 1; });
}
