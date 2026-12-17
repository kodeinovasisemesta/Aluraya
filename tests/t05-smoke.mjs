#!/usr/bin/env node
import { ensureMappingAccounts } from "./finance-coa-fixture.mjs";
// T05: real browser-origin Next proxy -> Go -> fresh PostgreSQL database.
// All users, organization and clinical references are synthetic. No credentials
// are logged, no existing database is reset/deleted, and no external API is used.
import assert from "node:assert/strict";
import { spawn } from "node:child_process";
import { createHmac, randomBytes, randomUUID } from "node:crypto";
import { access, mkdir, mkdtemp, unlink, writeFile } from "node:fs/promises";
import { createServer } from "node:net";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { setTimeout as delay } from "node:timers/promises";

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
try { process.loadEnvFile(path.join(root, ".env")); } catch { throw new Error("Create .env with make env before running T05 smoke."); }
const runID = `${Date.now()}_${randomBytes(4).toString("hex")}`;
const databaseName = `aluraya_t05_${runID}_test`;
assert.match(databaseName, /^aluraya_t05_[0-9]+_[a-f0-9]+_test$/);
const apiPort = Number(process.env.T05_API_PORT ?? 8087), webPort = Number(process.env.T05_WEB_PORT ?? 3104);
for (const port of [apiPort, webPort]) assert.ok(Number.isInteger(port) && port > 1024 && port < 65536);
assert.notEqual(apiPort, webPort);
const origin = `http://127.0.0.1:${webPort}`, apiOrigin = `http://127.0.0.1:${apiPort}`;
const compose = ["compose", "--env-file", path.join(root, ".env"), "-f", path.join(root, "deploy/compose.yaml")];
const children = [], results = [];
const uiReview = process.argv.includes("--ui-review");
const uiFixturePath = path.join(root, "work/t05-ui-fixture.json"), uiDonePath = path.join(root, "work/t05-ui-done");
let uiFixtureCreated = false;
const password = randomBytes(24).toString("base64url");
const facility = randomUUID(), unitID = randomUUID();
const email = (role) => `t05-${role}-${runID}@example.test`;
function dbURL(value) {
  const url = new URL(value); assert.ok(["localhost", "127.0.0.1"].includes(url.hostname));
  url.pathname = `/${databaseName}`; return url.toString();
}
const env = {
  ...process.env, APP_ENV: "test", APP_VERSION: "t05-smoke", HTTP_ADDR: `127.0.0.1:${apiPort}`,
  DATABASE_URL: dbURL(process.env.DATABASE_URL), MIGRATIONS_DIR: path.join(root, "migrations"),
  TRUSTED_ORIGINS: origin, REQUIRE_ADMIN_MFA: "true", SESSION_TTL: "1h", LOG_LEVEL: "error",
  INTERNAL_API_URL: apiOrigin, NEXT_DIST_DIR: ".next-t05-smoke", PORT: String(webPort),
};
assert.equal(Buffer.from(env.IDENTITY_ENCRYPTION_KEY ?? "", "base64").length, 32);
function command(program, args, { input, commandEnv = env, cwd = root } = {}) {
  return new Promise((resolve, reject) => {
    const child = spawn(program, args, { cwd, env: commandEnv, stdio: ["pipe", "pipe", "pipe"] });
    let output = ""; child.stdout.on("data", (chunk) => { output = (output + chunk).slice(-65536); }); child.stderr.resume();
    child.once("error", () => reject(new Error(`${program} could not start`)));
    child.once("close", (code) => code === 0 ? resolve(output) : reject(new Error(`${program} task failed: ${code}`)));
    child.stdin.end(input ?? "");
  });
}
const sql = (input, database = databaseName) => command("docker", [...compose, "exec", "-T", "db", "psql", "-U", "postgres", "-d", database, "-At", "-v", "ON_ERROR_STOP=1"], { input });
function launch(program, args, cwd) {
  const child = spawn(program, args, { cwd, env, detached: true, stdio: "ignore" });
  child.once("error", () => {}); children.push(child); return child;
}
async function portFree(port) {
  await new Promise((resolve, reject) => {
    const server = createServer(); server.once("error", () => reject(new Error(`Port ${port} occupied; choose T05_API_PORT/T05_WEB_PORT`)));
    server.listen(port, "127.0.0.1", () => server.close(resolve));
  });
}
async function ready(url, child) {
  const deadline = Date.now() + 120000;
  while (Date.now() < deadline) {
    if (child.exitCode !== null) throw new Error("T05 server exited before readiness");
    try { if ((await fetch(url, { signal: AbortSignal.timeout(2000) })).ok) return; } catch {}
    await delay(350);
  }
  throw new Error("T05 readiness timed out");
}
async function request(method, route, { session, body, csrf, key, originValue = origin } = {}) {
  const headers = new Headers({ Origin: originValue });
  if (session) { headers.set("Cookie", session.cookie); headers.set("X-CSRF-Token", csrf ?? session.csrf); }
  if (key) headers.set("Idempotency-Key", key);
  if (body !== undefined) headers.set("Content-Type", "application/json");
  const response = await fetch(`${origin}/api/backend/${route}`, { method, headers, body: body === undefined ? undefined : JSON.stringify(body), redirect: "manual", signal: AbortSignal.timeout(60000) });
  const value = (response.headers.get("Content-Type") ?? "").includes("application/json") ? await response.json() : await response.text();
  return { response, value };
}
function expect(result, status, label) {
  assert.equal(result.response.status, status, `${label}: expected HTTP ${status}, got ${result.response.status}`);
  assert.match(result.response.headers.get("Cache-Control") ?? "", /no-store/, `${label}: response must be private`);
  return result.value;
}
async function call(method, route, session, body, status = 200) { return expect(await request(method, route, { session, body }), status, `${method} ${route}`); }
async function item(method, route, session, body, status = 200) { return (await call(method, route, session, body, status)).item; }
async function login(address) {
  const result = await request("POST", "auth/login", { body: { email: address, password } });
  const value = expect(result, 200, "login");
  const cookie = result.response.headers.getSetCookie().find((value) => value.startsWith("aluraya_session="));
  assert.ok(cookie && /HttpOnly/.test(cookie) && /SameSite=Strict/.test(cookie));
  return { cookie: cookie.split(";")[0], csrf: value.csrf_token, user: value.user };
}
function totp(secret) {
  const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567"; let bits = 0, value = 0; const bytes = [];
  for (const character of secret.replace(/=+$/, "")) { const digit = alphabet.indexOf(character); assert.ok(digit >= 0); value = (value << 5) | digit; bits += 5; if (bits >= 8) { bytes.push((value >>> (bits - 8)) & 255); bits -= 8; } }
  const counter = Buffer.alloc(8); counter.writeBigUInt64BE(BigInt(Math.floor(Date.now() / 30000)));
  const digest = createHmac("sha1", Buffer.from(bytes)).update(counter).digest(), offset = digest.at(-1) & 15;
  return ((digest.readUInt32BE(offset) & 0x7fffffff) % 1000000).toString().padStart(6, "0");
}
async function enroll(session) {
  const setup = await call("POST", "auth/mfa/setup", session, {});
  const result = await call("POST", "auth/mfa/confirm", session, { code: totp(setup.secret) });
  assert.equal(result.recovery_codes.length, 8);
  return setup.secret;
}
function pass(name) { results.push(name); console.log(`PASS ${name}`); }
const iso = (days) => new Date(Date.now() + days * 86400000).toISOString();

try {
  await portFree(apiPort); await portFree(webPort);
  await sql(`CREATE DATABASE "${databaseName}";`, "postgres");
  await sql(`REVOKE ALL ON DATABASE "${databaseName}" FROM PUBLIC;
GRANT CONNECT, CREATE ON DATABASE "${databaseName}" TO aluraya_migrator;
GRANT CONNECT ON DATABASE "${databaseName}" TO aluraya_runtime;
REVOKE CREATE ON SCHEMA public FROM PUBLIC;
REVOKE ALL ON SCHEMA public FROM aluraya_runtime;
CREATE SCHEMA platform AUTHORIZATION aluraya_migrator;
GRANT USAGE ON SCHEMA platform TO aluraya_runtime;
ALTER DEFAULT PRIVILEGES FOR ROLE aluraya_migrator IN SCHEMA platform GRANT SELECT ON TABLES TO aluraya_runtime;
ALTER DEFAULT PRIVILEGES FOR ROLE aluraya_migrator REVOKE EXECUTE ON FUNCTIONS FROM PUBLIC;`);
  await command("go", ["run", "./cmd/migrate"], { commandEnv: { ...env, DATABASE_URL: dbURL(process.env.MIGRATOR_DATABASE_URL) }, cwd: path.join(root, "backend") });
  await mkdir(path.join(root, "work"), { recursive: true }); env.FILE_STORAGE_DIR = await mkdtemp(path.join(root, "work/t05-smoke-files-"));
  const bootstrapEnv = { ...env, BOOTSTRAP_EMAIL: email("maker"), BOOTSTRAP_NAME: "Synthetic T05 Maker", BOOTSTRAP_FACILITY_ID: facility, BOOTSTRAP_UNIT_ID: unitID }; delete bootstrapEnv.BOOTSTRAP_PASSWORD; delete bootstrapEnv.BOOTSTRAP_PASSWORD_FILE;
  await command("go", ["run", "./cmd/bootstrap"], { commandEnv: bootstrapEnv, cwd: path.join(root, "backend"), input: `${password}\n` });
  const api = launch("go", ["run", "./cmd/api"], path.join(root, "backend")); await ready(`${apiOrigin}/health/ready`, api);
  const web = launch("npm", ["run", "dev", "--workspace", "@aluraya/web", "--", "--hostname", "127.0.0.1", "--port", String(webPort)], root); await ready(`${origin}/health`, web);
  expect(await request("GET", "revenue/charges"), 401, "anonymous ledger"); const maker = await login(email("maker")); await call("GET", "finance/intents", maker, undefined, 403); await enroll(maker);
  await call("POST", "admin/users", maker, { email: email("checker"), name: "Synthetic Finance Reviewer", password, role: "admin", facility_id: facility, unit_id: unitID }, 201);
  const checker = await login(email("checker")), checkerSecret = await enroll(checker);
  await call("POST", "admin/users", maker, { email: email("clinician"), name: "Synthetic Clinician", password, role: "clinician", facility_id: facility, unit_id: unitID }, 201); const clinician = await login(email("clinician"));
  await call("GET", "finance/intents", clinician, undefined, 403); await call("POST", "revenue/charges/test", clinician, {}, 403);
  expect(await request("POST", "finance/mappings", { session: maker, csrf: "bad", body: {} }), 403, "financial CSRF");
  pass("fresh migrations1–15, real proxy, MFA, financial role and CSRF boundaries");

  await item("POST", "master/organization/facilities", maker, { code: "SYN_REV", name: "Synthetic Revenue Facility" }, 201);
  await item("POST", "master/organization/units", maker, { id: unitID, parent_id: facility, code: "SYN_REV_UNIT", name: "Synthetic Revenue Unit" }, 201);
  const serviceClass = await item("POST", "master/organization/service-classes", maker, { parent_id: facility, code: "SYN_REV_CLASS", name: "Synthetic Service Class" }, 201);
  const yesterday = new Date(Date.now() - 86400000).toLocaleDateString("en-CA", { timeZone: "Asia/Jakarta" }), today = new Date().toLocaleDateString("en-CA", { timeZone: "Asia/Jakarta" });
  for (const [kind, code] of [["procedure", "SYN_REV_PROC"], ["examination", "SYN_REV_EXAM"]]) {
    let row = await item("POST", "master/catalogs", maker, { kind, code, name: `Synthetic ${kind}`, code_system: "SYNTHETIC", code_version: "1", effective_from: yesterday, mapping: {} }, 201);
    row = await item("POST", `master/catalogs/${row.id}/submit`, maker, { version: row.version }); await item("POST", `master/catalogs/${row.id}/approve`, checker, { version: row.version });
  }
  const patient = (await call("POST", "mpi/patients", maker, { name: "Synthetic Revenue Patient", sex: "unknown", identity_status: "unverified", identity_kind: "known", verification_source: "patient_statement", evidence_note: "Synthetic billing identity, no real financial transaction", phone: "+62000012345" }, 201)).patient;
  pass("approved clinical references, service class and minimum billing identity fixture");

  let mapping = await item("POST", "finance/mappings", maker, { code: "SYN_REVENUE", name: "Synthetic Pending Mapping", patient_ar_account: "SYN_AR_PATIENT", payer_ar_account: "SYN_AR_PAYER", unbilled_revenue_account: "SYN_UNBILLED" }, 201);
  await ensureMappingAccounts({ item, call, maker, checker }, mapping);
  mapping = await item("POST", `finance/mappings/${mapping.id}/submit`, maker, { version: mapping.version }); await call("POST", `finance/mappings/${mapping.id}/approve`, maker, { version: mapping.version }, 403);
  mapping = await item("POST", `finance/mappings/${mapping.id}/approve`, checker, { version: mapping.version }); assert.equal(mapping.status, "active");
  await call("PATCH", `finance/mappings/${mapping.id}`, maker, { version: mapping.version, patient_ar_account: "FORBIDDEN" }, 409);
  pass("native-pending account mapping requires independent review and approved content is immutable");

  async function review(kind, row) { row = await item("POST", `revenue/${kind}/${row.id}/submit`, maker, { version: row.version }); await call("POST", `revenue/${kind}/${row.id}/approve`, maker, { version: row.version }, 403); return item("POST", `revenue/${kind}/${row.id}/approve`, checker, { version: row.version }); }
  const guarantor = await item("POST", "revenue/guarantors", maker, { code: "SYN_INSURANCE", name: "Synthetic Insurance", kind: "insurance" }, 201);
  let contract = await item("POST", "revenue/contracts", maker, { code: "SYN_CONTRACT", name: "Synthetic Per Quote Contract", currency: "IDR", guarantor_id: guarantor.id, coverage_percent: "80", coverage_cap: "100", discount_percent: "10", discount_cap: "20", effective_from: yesterday }, 201); contract = await review("contracts", contract);
  const tariffInput = { code: "SYN_TARIFF", name: "Synthetic Procedure Tariff", currency: "IDR", service_kind: "procedure", service_code: "SYN_REV_PROC", service_class_id: serviceClass.id, contract_id: contract.id, price: "100.5000", effective_from: yesterday };
  await call("POST", "revenue/tariffs", maker, { ...tariffInput, code: "SYN_BAD_FLOAT", price: 100.5 }, 422); await call("POST", "revenue/tariffs", maker, { ...tariffInput, code: "SYN_BAD_NAN", price: "NaN" }, 422);
  let tariff = await item("POST", "revenue/tariffs", maker, tariffInput, 201); tariff = await review("tariffs", tariff);
  async function quote(tariffID = tariff.id) { return (await call("POST", "revenue/quotes", maker, { tariff_id: tariffID, contract_id: contract.id, service_class_id: serviceClass.id, quantity: "2.5", occurred_at: new Date().toISOString() }, 201)).quote; }
  const preview = await quote(); assert.equal(preview.price_snapshot.net_amount, "231.0000"); assert.equal(preview.price_snapshot.patient_amount, "131.0000"); assert.equal(preview.price_snapshot.payer_amount, "100.0000");
  assert.equal((await call("GET", "revenue/charges", maker)).items.length, 0); assert.equal((await call("GET", "finance/intents", maker)).items.length, 0);
  pass("finite decimal pricing, whole-IDR rounding and capped per-quote split preview without charging");

  const capture = { quote_id: preview.id, patient_id: patient.id, source_domain: "development.manual", source_key: randomUUID(), source_revision: 1, component_key: "SYN_REV_PROC", event_kind: "performed_procedure", synthetic: true };
  await call("POST", "revenue/charges/test", maker, { ...capture, event_kind: "ordered" }, 422); await call("POST", "revenue/charges/test", maker, { ...capture, event_kind: "medication_administration" }, 422); await call("POST", "revenue/charges/test", maker, { ...capture, source_domain: "clinical.real", synthetic: false }, 422);
  const captures = await Promise.all(Array.from({ length: 6 }, () => request("POST", "revenue/charges/test", { session: maker, body: capture })));
  assert.equal(captures.filter((r) => r.response.status === 201).length, 1); assert.ok(captures.every((r) => [200, 201].includes(r.response.status))); const charge = captures[0].value.item; assert.ok(captures.every((r) => r.value.item.id === charge.id));
  assert.equal(charge.net_amount, "231.0000"); assert.equal(charge.synthetic, true); assert.ok(!JSON.stringify(charge.patient_snapshot).includes("+62000012345"));
  let intent = (await call("GET", `finance/intents/${charge.finance_intent_id}`, maker)).item; assert.equal(intent.status, "native_pending"); assert.equal(intent.total_dr, "231.0000"); assert.equal(intent.total_cr, "231.0000"); assert.equal(intent.lines[0].dr, "131.0000"); assert.equal(intent.lines[1].dr, "100.0000"); assert.equal(intent.lines[2].cr, "231.0000");
  await call("POST", "revenue/charges/test", maker, { ...capture, source_revision: 2 }, 409);
  pass("six duplicate synthetic performed events create one charge and balanced pending intent; ordered/admin events denied");

  let revised = await item("POST", `revenue/tariffs/${tariff.id}/revise`, maker, { version: tariff.version }, 201);
  revised = await item("PATCH", `revenue/tariffs/${revised.id}`, maker, { ...tariffInput, version: revised.version, price: "200.5000", effective_from: today }); revised = await review("tariffs", revised);
  const newQuote = await quote(revised.id); assert.equal(newQuote.price_snapshot.net_amount, "481.0000");
  const historical = (await call("GET", `revenue/charges/${charge.id}`, maker)).item; assert.equal(historical.price_snapshot.unit_price, "100.5000"); assert.deepEqual(historical.price_snapshot, charge.price_snapshot);
  await call("POST", "revenue/charges/test", maker, { ...capture, quote_id: newQuote.id }, 409);
  assert.equal((await call("POST", "revenue/charges/test", maker, capture)).item.id, charge.id);
  pass("new tariff revisions change new quotes while historical price/contract/payer snapshots and replay stay fixed");

  let newMapping = await item("POST", `finance/mappings/${mapping.id}/revisions`, maker, { version: mapping.version }, 201);
  newMapping = await item("PATCH", `finance/mappings/${newMapping.id}`, maker, { version: newMapping.version, patient_ar_account: "SYN_NEW_AR_PATIENT", payer_ar_account: "SYN_NEW_AR_PAYER", unbilled_revenue_account: "SYN_NEW_UNBILLED" });
  await ensureMappingAccounts({ item, call, maker, checker }, newMapping);
  newMapping = await item("POST", `finance/mappings/${newMapping.id}/submit`, maker, { version: newMapping.version }); newMapping = await item("POST", `finance/mappings/${newMapping.id}/approve`, checker, { version: newMapping.version });
  const reverseBody = { idempotency_key: randomUUID(), reason: "Synthetic full reversal with original account mapping" };
  const reversal = await item("POST", `revenue/charges/${charge.id}/reverse`, maker, reverseBody, 201); assert.equal(reversal.net_amount, "-231.0000"); assert.equal(reversal.patient_amount, "-131.0000"); assert.equal(reversal.payer_amount, "-100.0000"); assert.equal(reversal.reversal_of_id, charge.id);
  const reverseIntent = (await call("GET", `finance/intents/${reversal.finance_intent_id}`, maker)).item; assert.equal(reverseIntent.mapping_id, intent.mapping_id); assert.equal(reverseIntent.lines[0].cr, "131.0000"); assert.equal(reverseIntent.lines[2].dr, "231.0000");
  assert.equal((await call("POST", `revenue/charges/${charge.id}/reverse`, maker, reverseBody)).item.id, reversal.id);
  await call("POST", `revenue/charges/${charge.id}/reverse`, maker, { ...reverseBody, reason: "Changed synthetic reason must conflict with used key" }, 409); await call("POST", `revenue/charges/${charge.id}/reverse`, maker, { ...reverseBody, idempotency_key: randomUUID() }, 409);
  const rebill = await item("POST", "revenue/charges/test", maker, { ...capture, source_revision: 2, quote_id: newQuote.id }, 201); assert.equal(rebill.net_amount, "481.0000"); assert.notEqual(rebill.id, charge.id);
  assert.equal((await call("GET", `finance/intents/${rebill.finance_intent_id}`, maker)).item.mapping_id, newMapping.id); assert.equal((await call("GET", `revenue/charges/${charge.id}`, maker)).active, false);
  pass("full exact-negative reversal keeps original accounts; replay/double reversal gates and higher-revision rebill work");

  let pack = await item("POST", "revenue/packages", maker, { code: "SYN_FIXED_PACKAGE", name: "Synthetic Fixed Package", currency: "IDR", price: "125.5000", effective_from: yesterday, components: [{ service_kind: "procedure", service_code: "SYN_REV_PROC", quantity: "1", included: true }, { service_kind: "examination", service_code: "SYN_REV_EXAM", quantity: "1", included: false }] }, 201); pack = await review("packages", pack);
  const packQuote = (await call("POST", "revenue/quotes", maker, { package_id: pack.id, quantity: "1", occurred_at: new Date().toISOString() }, 201)).quote; assert.equal(packQuote.price_snapshot.net_amount, "126.0000");
  const packCharge = await item("POST", "revenue/charges/test", maker, { ...capture, quote_id: packQuote.id, source_key: randomUUID(), component_key: "SYN_FIXED_PACKAGE", event_kind: "completed_package" }, 201); assert.equal(packCharge.price_snapshot.service_kind, "package"); assert.equal((await call("GET", "revenue/charges", maker)).items.filter((r) => r.source_key === packCharge.source_key).length, 1);
  pass("completed fixed package charges once with included/excluded snapshots and no automatic child charges");

  const foreignUser = randomUUID(), foreignFacility = randomUUID(); await sql(`INSERT INTO iam.users(id,email,name,password_hash,role,facility_id,unit_id,active) SELECT '${foreignUser}'::uuid,'${email("foreign")}','Synthetic Foreign Finance Admin',password_hash,'admin','${foreignFacility}'::uuid,'${randomUUID()}'::uuid,true FROM iam.users WHERE id='${maker.user.id}'::uuid;`);
  const foreign = await login(email("foreign")); await enroll(foreign); await call("GET", `revenue/charges/${charge.id}`, foreign, undefined, 404); await call("GET", `finance/intents/${intent.id}`, foreign, undefined, 404); assert.equal((await call("GET", "revenue/charges", foreign)).items.length, 0); await call("POST", "revenue/charges/test", foreign, { ...capture, source_key: randomUUID() }, 404);
  const audit = await call("GET", "audit/events", maker); assert.ok(audit.events.some((e) => e.action === "revenue.charge.captured")); assert.ok(audit.events.some((e) => e.action === "finance.intent.recorded")); assert.ok(!JSON.stringify(audit).includes("Synthetic Revenue Patient"));
  pass("financial object/facility scope and audit evidence exclude patient snapshots and payloads");

  await command("go", ["test", "-race", "./internal/platform/decimal", "./internal/modules/revenue/...", "./internal/modules/finance/..."], { cwd: path.join(root, "backend"), commandEnv: { ...env, TEST_DATABASE_URL: env.DATABASE_URL } });
  pass("real PostgreSQL race tests cover caller-transaction rollback, source concurrency and finite exact arithmetic");
  console.log(JSON.stringify({ status: "passed", database: databaseName, checks: results.length, synthetic_data_only: true, external_financial_delivery: false, posting_strategy: "native_pending" }, null, 2));
  if (uiReview) {
    await writeFile(uiFixturePath, JSON.stringify({ origin, email: email("checker"), password, totp_secret: checkerSecret, mfa_reuse_after: new Date((Math.floor(Date.now() / 30000) + 1) * 30000).toISOString(), database: databaseName, sample_patient_id: patient.id, sample_quote_id: newQuote.id, sample_charge_id: rebill.id }), { mode: 0o600, flag: "wx" }); uiFixtureCreated = true; console.log(`UI_REVIEW_READY ${origin}`); const deadline = Date.now() + 15 * 60000; let completed = false; while (Date.now() < deadline) { try { await access(uiDonePath); completed = true; break; } catch {} await delay(1000); } if (!completed) throw new Error("UI review exceeded the bounded 15-minute handoff");
  }
} catch (error) {
  console.error(`FAIL ${error instanceof Error ? error.message : "T05 smoke failed"}`); console.error(JSON.stringify({ status: "failed", database: databaseName, passed: results.length, synthetic_data_only: true })); process.exitCode = 1;
} finally {
  if (uiFixtureCreated) { try { await unlink(uiFixturePath); } catch {} }
  for (const child of children.reverse()) { if (child.pid) { try { process.kill(-child.pid, "SIGTERM"); } catch {} } } await delay(1500); for (const child of children) { if (child.pid && child.exitCode === null) { try { process.kill(-child.pid, "SIGKILL"); } catch {} } }
}
