#!/usr/bin/env node
// T03: real browser-origin Next proxy -> Go -> fresh PostgreSQL database.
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
import { seedT03 } from "../deploy/seed-t03.mjs";

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
try { process.loadEnvFile(path.join(root, ".env")); } catch { throw new Error("Create .env with make env before running T03 smoke."); }
const runID = `${Date.now()}_${randomBytes(4).toString("hex")}`;
const databaseName = `aluraya_t03_${runID}_test`;
assert.match(databaseName, /^aluraya_t03_[0-9]+_[a-f0-9]+_test$/);
const apiPort = Number(process.env.T03_API_PORT ?? 8083), webPort = Number(process.env.T03_WEB_PORT ?? 3102);
for (const port of [apiPort, webPort]) assert.ok(Number.isInteger(port) && port > 1024 && port < 65536);
assert.notEqual(apiPort, webPort);
const origin = `http://127.0.0.1:${webPort}`, apiOrigin = `http://127.0.0.1:${apiPort}`;
const compose = ["compose", "--env-file", path.join(root, ".env"), "-f", path.join(root, "deploy/compose.yaml")];
const children = [], results = [];
const uiReview = process.argv.includes("--ui-review");
const uiFixturePath = path.join(root, "work/t03-ui-fixture.json"), uiDonePath = path.join(root, "work/t03-ui-done");
let uiFixtureCreated = false;
const password = randomBytes(24).toString("base64url");
const facility = randomUUID(), unitID = randomUUID();
const email = (role) => `t03-${role}-${runID}@example.test`;
function dbURL(value) {
  const url = new URL(value); assert.ok(["localhost", "127.0.0.1"].includes(url.hostname));
  url.pathname = `/${databaseName}`; return url.toString();
}
const env = {
  ...process.env, APP_ENV: "test", APP_VERSION: "t03-smoke", HTTP_ADDR: `127.0.0.1:${apiPort}`,
  DATABASE_URL: dbURL(process.env.DATABASE_URL), MIGRATIONS_DIR: path.join(root, "migrations"),
  TRUSTED_ORIGINS: origin, REQUIRE_ADMIN_MFA: "true", SESSION_TTL: "1h", LOG_LEVEL: "error",
  INTERNAL_API_URL: apiOrigin, NEXT_DIST_DIR: ".next-t03-smoke", PORT: String(webPort),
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
    const server = createServer(); server.once("error", () => reject(new Error(`Port ${port} occupied; choose T03_API_PORT/T03_WEB_PORT`)));
    server.listen(port, "127.0.0.1", () => server.close(resolve));
  });
}
async function ready(url, child) {
  const deadline = Date.now() + 120000;
  while (Date.now() < deadline) {
    if (child.exitCode !== null) throw new Error("T03 server exited before readiness");
    try { if ((await fetch(url, { signal: AbortSignal.timeout(2000) })).ok) return; } catch {}
    await delay(350);
  }
  throw new Error("T03 readiness timed out");
}
async function request(method, route, { session, body, csrf, originValue = origin } = {}) {
  const headers = new Headers({ Origin: originValue });
  if (session) { headers.set("Cookie", session.cookie); headers.set("X-CSRF-Token", csrf ?? session.csrf); }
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
  await mkdir(path.join(root, "work"), { recursive: true }); env.FILE_STORAGE_DIR = await mkdtemp(path.join(root, "work/t03-smoke-files-"));
  const bootstrapEnv = { ...env, BOOTSTRAP_EMAIL: email("maker"), BOOTSTRAP_NAME: "Synthetic T03 Maker", BOOTSTRAP_FACILITY_ID: facility, BOOTSTRAP_UNIT_ID: unitID };
  delete bootstrapEnv.BOOTSTRAP_PASSWORD; delete bootstrapEnv.BOOTSTRAP_PASSWORD_FILE;
  await command("go", ["run", "./cmd/bootstrap"], { commandEnv: bootstrapEnv, cwd: path.join(root, "backend"), input: `${password}\n` });
  const api = launch("go", ["run", "./cmd/api"], path.join(root, "backend")); await ready(`${apiOrigin}/health/ready`, api);
  const web = launch("npm", ["run", "dev", "--workspace", "@aluraya/web", "--", "--hostname", "127.0.0.1", "--port", String(webPort)], root); await ready(`${origin}/health`, web);
  pass("migrations 1–9 on a fresh synthetic database and real Next/Go servers");
  expect(await request("GET", "master/catalogs"), 401, "anonymous master access");
  const maker = await login(email("maker"));
  await call("GET", "master/organization/facilities", maker, undefined, 403); await enroll(maker);
  expect(await request("POST", "master/organization/facilities", { session: maker, csrf: "invalid", body: { code: "SYN", name: "Synthetic Hospital" } }), 403, "CSRF enforced");

  const facilityNode = await item("POST", "master/organization/facilities", maker, { code: "SYN", name: "Synthetic Hospital" }, 201); assert.equal(facilityNode.id, facility);
  const unit = await item("POST", "master/organization/units", maker, { id: unitID, parent_id: facility, code: "SYN-UNIT", name: "Synthetic Unit" }, 201);
  const room = await item("POST", "master/organization/rooms", maker, { parent_id: unit.id, code: "SYN-ROOM", name: "Synthetic Room" }, 201);
  const bed = await item("POST", "master/organization/beds", maker, { parent_id: room.id, code: "SYN-BED", name: "Synthetic Bed" }, 201);
  await item("POST", "master/organization/warehouses", maker, { parent_id: facility, code: "SYN-WH", name: "Synthetic Warehouse" }, 201);
  await item("POST", "master/organization/service-classes", maker, { parent_id: facility, code: "SYN-CLASS", name: "Synthetic Class" }, 201);
  await call("PATCH", `master/organization/units/${unit.id}`, maker, { version: unit.version, active: false }, 409);
  await call("POST", "master/organization/beds", maker, { parent_id: facility, code: "INVALID", name: "Invalid Parent" }, 422);
  await call("PATCH", `master/organization/beds/${bed.id}`, maker, { version: 999, name: "Stale Edit" }, 409);
  pass("organization hierarchy, parent references, stale versions and dependent deactivation");

  const createUser = async (role, suffix) => (await call("POST", "admin/users", maker, { email: email(suffix), name: `Synthetic ${suffix}`, password, role, facility_id: facility, unit_id: unit.id }, 201)).user;
  const checkerUser = await createUser("admin", "checker"), clinicianUser = await createUser("clinician", "clinician");
  await createUser("viewer", "viewer");
  const checker = await login(email("checker")); const checkerSecret = await enroll(checker);
  const clinician = await login(email("clinician")), viewer = await login(email("viewer"));
  await call("POST", "master/catalogs", clinician, {}, 403);
  await call("GET", "people/staff", viewer, undefined, 403);
  pass("two independently enrolled MFA admins and least-privilege roles");

  const catalogInput = { kind: "procedure", code: "SYN-ACT", name: "Synthetic Action", code_system: "SYNTHETIC", code_version: "1", effective_from: "2020-01-01", effective_to: "2099-12-31", mapping: {} };
  let action = await item("POST", "master/catalogs", maker, catalogInput, 201);
  action = await item("POST", `master/catalogs/${action.id}/submit`, maker, { version: action.version });
  await call("POST", `master/catalogs/${action.id}/approve`, maker, { version: action.version }, 403);
  action = await item("POST", `master/catalogs/${action.id}/approve`, checker, { version: action.version }); assert.equal(action.status, "active");
  await call("PATCH", `master/catalogs/${action.id}`, maker, { ...catalogInput, version: action.version, name: "Forbidden Rewrite" }, 409);
  const revision = await item("POST", `master/catalogs/${action.id}/revise`, maker, { version: action.version }, 201); assert.equal(revision.revision, 2);
  const original = (await call("GET", "master/catalogs?q=SYN-ACT", maker)).items.find((row) => row.id === action.id); assert.equal(original.status, "active");
  const drugInput = { code: "SYN-DRUG", name: "Synthetic Formulary Item", code_system: "SYNTHETIC", code_version: "1", dosage_form: "tablet", strength: "synthetic 1", base_unit: "tablet", dispense_unit: "box", conversion_factor: "10.000000", effective_from: "2020-01-01", effective_to: "2099-12-31", mapping: {} };
  await call("POST", "pharmacy/formulary", maker, { ...drugInput, conversion_factor: "0" }, 422);
  let drug = await item("POST", "pharmacy/formulary", maker, drugInput, 201);
  drug = await item("POST", `pharmacy/formulary/${drug.id}/submit`, maker, { version: drug.version });
  await call("POST", `pharmacy/formulary/${drug.id}/approve`, maker, { version: drug.version }, 403);
  drug = await item("POST", `pharmacy/formulary/${drug.id}/approve`, checker, { version: drug.version }); assert.equal(drug.status, "active");
  assert.equal(Number(drug.conversion_factor), 10);
  pass("versioned action catalog and formulary require separate review; conversion validated");

  const staff = await item("POST", "people/staff", maker, { employee_code: "SYN-DOC", name: "Synthetic Doctor", profession: "doctor", user_id: clinicianUser.id }, 201);
  let assignment = await item("POST", "people/assignments", maker, { staff_id: staff.id, unit_id: unit.id, effective_from: iso(-1), effective_until: iso(365) }, 201);
  const checkPrivilege = async () => call("GET", `people/privilege-check?unit_id=${unit.id}&action_code=SYN-ACT`, clinician);
  assert.equal((await checkPrivilege()).allowed, false);
  let credential = await item("POST", "people/credentials", maker, { staff_id: staff.id, document_type: "SYNTHETIC-LICENSE", number: "SYN-ONLY", issuer: "Synthetic Issuer", valid_from: iso(-1), valid_until: iso(365) }, 201);
  credential = await item("POST", `people/credentials/${credential.id}/submit`, maker, { version: credential.version });
  await call("POST", `people/credentials/${credential.id}/approve`, maker, { version: credential.version }, 403);
  credential = await item("POST", `people/credentials/${credential.id}/approve`, checker, { version: credential.version });
  let privilege = await item("POST", "people/privileges", maker, { staff_id: staff.id, credential_id: credential.id, unit_id: unit.id, action_code: "SYN-ACT", effective_from: iso(-0.001), effective_until: iso(30) }, 201);
  privilege = await item("POST", `people/privileges/${privilege.id}/submit`, maker, { version: privilege.version });
  await call("POST", `people/privileges/${privilege.id}/approve`, maker, { version: privilege.version }, 403);
  privilege = await item("POST", `people/privileges/${privilege.id}/approve`, checker, { version: privilege.version });
  const allowed = await checkPrivilege(); assert.equal(allowed.allowed, true); assert.equal(allowed.clinical_privilege_verified, true); assert.equal(allowed.patient_relationship_verified, false);
  assignment = await item("PATCH", `people/assignments/${assignment.id}`, maker, { version: assignment.version, active: false });
  assert.equal((await checkPrivilege()).allowed, false);
  assignment = await item("PATCH", `people/assignments/${assignment.id}`, maker, { version: assignment.version, active: true });
  assert.equal((await checkPrivilege()).allowed, true);
  await item("POST", `people/credentials/${credential.id}/revoke`, checker, { version: credential.version, reason: "Synthetic revocation verification" });
  assert.equal((await checkPrivilege()).allowed, false);
  pass("linked staff, unit assignment, maker/checker credential and privilege gates fail closed on revoke");

  let doc = await item("POST", "governance/documents", maker, { type: "sop", code: "SYN-SOP", title: "Synthetic Intake SOP", body: "DO_NOT_LOG_SYNTHETIC_BODY: identify unit and record intake", content_type: "text/plain" }, 201);
  await call("GET", `governance/documents/${doc.id}`, clinician, undefined, 404);
  await call("PATCH", `governance/documents/${doc.id}`, maker, { version: 999, title: "Stale" }, 409);
  doc = await item("POST", `governance/documents/${doc.id}/submit`, maker, { version: doc.version });
  await call("POST", `governance/documents/${doc.id}/approve`, maker, { version: doc.version }, 403);
  doc = await item("POST", `governance/documents/${doc.id}/approve`, checker, { version: doc.version });
  await call("PATCH", `governance/documents/${doc.id}`, maker, { version: doc.version, body: "Forbidden" }, 409);
  doc = await item("POST", `governance/documents/${doc.id}/publish`, checker, { version: doc.version });
  const snapshot = await call("GET", `governance/documents/${doc.id}/snapshot`, clinician); assert.equal(snapshot.immutable, true); assert.match(snapshot.sha256, /^[a-f0-9]{64}$/);
  let nextDoc = await item("POST", `governance/documents/${doc.id}/revisions`, maker, { version: doc.version, body: "Synthetic SOP revision two" }, 201);
  assert.equal((await call("GET", `governance/documents/${doc.id}`, maker)).item.status, "active");
  nextDoc = await item("POST", `governance/documents/${nextDoc.id}/submit`, maker, { version: nextDoc.version });
  nextDoc = await item("POST", `governance/documents/${nextDoc.id}/approve`, checker, { version: nextDoc.version });
  await item("POST", `governance/documents/${nextDoc.id}/publish`, checker, { version: nextDoc.version });
  assert.deepEqual(await call("GET", `governance/documents/${doc.id}/snapshot`, clinician), snapshot);
  assert.equal((await call("GET", `governance/documents/${doc.id}`, maker)).item.status, "retired");
  let future = await item("POST", "governance/documents", maker, { type: "configuration", code: "SYN-FUTURE", title: "Synthetic Future Config", body: '{"demo":true}', content_type: "application/json", effective_at: iso(1) }, 201);
  future = await item("POST", `governance/documents/${future.id}/submit`, maker, { version: future.version });
  future = await item("POST", `governance/documents/${future.id}/approve`, checker, { version: future.version });
  await call("POST", `governance/documents/${future.id}/publish`, checker, { version: future.version }, 422);
  await call("POST", "governance/documents", maker, { type: "clinical_template", code: "SYN-BADJSON", title: "Synthetic invalid JSON", body: "{broken", content_type: "application/json" }, 422);
  pass("immutable published SOP snapshots survive revision; future publication and bad JSON rejected");

  let incident = await item("POST", "quality/cases", clinician, { type: "incident", title: "Synthetic Unit Incident", description: "DO_NOT_LOG_SYNTHETIC_CASE: intake only, no real patient data", unit_id: unit.id, occurred_at: iso(-0.01), priority: "normal" }, 201);
  const complaint = await item("POST", "quality/cases", maker, { type: "complaint", title: "Synthetic Complaint", description: "Synthetic complaint without patient identifiers", unit_id: unit.id, occurred_at: iso(-0.01), priority: "low" }, 201);
  const ownCases = (await call("GET", "quality/cases", clinician)).items; assert.ok(ownCases.some((row) => row.id === incident.id)); assert.ok(!ownCases.some((row) => row.id === complaint.id));
  await call("POST", `quality/cases/${incident.id}/assign`, clinician, { version: incident.version, assigned_to: checkerUser.id }, 403);
  await call("POST", `quality/cases/${incident.id}/assign`, maker, { version: incident.version, assigned_to: randomUUID() }, 422);
  incident = await item("POST", `quality/cases/${incident.id}/assign`, maker, { version: incident.version, assigned_to: checkerUser.id }); assert.equal(incident.status, "assigned");
  await call("PATCH", `quality/cases/${incident.id}`, maker, { version: 1, status: "closed" }, 409);
  incident = await item("PATCH", `quality/cases/${incident.id}`, maker, { version: incident.version, status: "closed" }); assert.equal(incident.status, "closed");
  await call("POST", "quality/cases", clinician, { type: "incident", title: "Bad unit", description: "Synthetic unknown unit", unit_id: randomUUID(), occurred_at: iso(-0.01), priority: "low" }, 422);
  pass("Quality intake, reporter visibility, active PIC validation and optimistic case management");

  const foreignUser = randomUUID(), foreignFacility = randomUUID();
  // Controlled fixture SQL copies only the already synthetic password hash;
  // credentials stay in memory and the fixture cannot change the main facility.
  await sql(`INSERT INTO iam.users(id,email,name,password_hash,role,facility_id,unit_id,active)
SELECT '${foreignUser}'::uuid,'${email("foreign")}','Synthetic Foreign Clinician',password_hash,'clinician','${foreignFacility}'::uuid,'${randomUUID()}'::uuid,true FROM iam.users WHERE id='${maker.user.id}'::uuid;`);
  const foreign = await login(email("foreign"));
  await call("GET", `governance/documents/${doc.id}/snapshot`, foreign, undefined, 404);
  assert.equal((await call("GET", "master/catalogs?q=SYN-ACT", foreign)).items.length, 0);
  assert.equal((await call("GET", "quality/cases?q=Synthetic", foreign)).items.length, 0);
  await call("POST", "admin/users", maker, { email: email("outside-denied"), name: "Synthetic Outside", password, role: "viewer", facility_id: foreignFacility, unit_id: unit.id }, 403);
  const audit = await call("GET", "audit/events", maker); assert.ok(audit.events.some((event) => event.action.startsWith("governance.document.")));
  assert.ok(audit.events.some((event) => event.action === "quality.case.report")); assert.ok(!JSON.stringify(audit).includes("DO_NOT_LOG_SYNTHETIC"));
  pass("cross-facility list/object scope and content-free atomic audit evidence");

  // Each seed invocation performs a real, independent MFA login through Next.
  // Enrollment/login TOTP counters are one-use, so wait for an unused step;
  // never reuse enrollment codes or weaken the administrator policy for a test.
  const seedEnv = { APP_ENV: "test", ALURAYA_SEED_SYNTHETIC: "1", SEED_WEB_URL: origin, SEED_ADMIN_EMAIL: email("checker"), SEED_ADMIN_PASSWORD: password };
  for (let run = 1; run <= 2; run++) {
    await delay(30000 - (Date.now() % 30000) + 350);
    const result = await seedT03({ env: { ...seedEnv, SEED_ADMIN_MFA_CODE: totp(checkerSecret) }, log: () => {} });
    assert.deepEqual(result, run === 1 ? { validated: 10, created: 8, preserved: 2 } : { validated: 10, created: 0, preserved: 10 });
  }
  for (const route of ["master/catalogs", "pharmacy/formulary", "governance/documents"]) {
    const drafts = (await call("GET", `${route}?q=DEMO_`, checker)).items;
    assert.ok(drafts.length > 0); assert.ok(drafts.every((row) => row.status === "draft" && row.version === 1));
  }
  assert.equal((await call("GET", "master/organization/facilities", checker)).items[0].code, "SYN");
  pass("real MFA synthetic seed creates drafts once and resumes without overwriting existing rows");
  await command("go", ["test", "./internal/modules/governance", "./internal/modules/master", "./internal/modules/pharmacy", "./internal/modules/people"], { cwd: path.join(root, "backend"), commandEnv: { ...env, TEST_DATABASE_URL: env.DATABASE_URL } });
  pass("domain integration tests on the isolated migrated runtime database");
  console.log(JSON.stringify({ status: "passed", database: databaseName, checks: results.length, synthetic_data_only: true, external_delivery_enabled: false }, null, 2));
  if (uiReview) {
    // Optional, explicit local UI review handoff. The short-lived credential
    // artifact is private, never printed, and removed after the handoff ends.
    // Exclusive creation prevents overwriting another active UI fixture.
    await writeFile(uiFixturePath, JSON.stringify({ origin, email: email("checker"), password, totp_secret: checkerSecret, mfa_reuse_after: new Date((Math.floor(Date.now() / 30000) + 1) * 30000).toISOString(), database: databaseName }), { mode: 0o600, flag: "wx" });
    uiFixtureCreated = true;
    console.log(`UI_REVIEW_READY ${origin}`);
    const deadline = Date.now() + 15 * 60000;
    let completed = false;
    while (Date.now() < deadline) {
      try { await access(uiDonePath); completed = true; break; } catch {}
      await delay(1000);
    }
    if (!completed) throw new Error("UI review exceeded the bounded 15-minute handoff");
  }
} catch (error) {
  console.error(`FAIL ${error instanceof Error ? error.message : "T03 smoke failed"}`);
  console.error(JSON.stringify({ status: "failed", database: databaseName, passed: results.length, synthetic_data_only: true })); process.exitCode = 1;
} finally {
  if (uiFixtureCreated) { try { await unlink(uiFixturePath); } catch {} }
  for (const child of children.reverse()) { if (child.pid) { try { process.kill(-child.pid, "SIGTERM"); } catch {} } }
  await delay(1500);
  for (const child of children) { if (child.pid && child.exitCode === null) { try { process.kill(-child.pid, "SIGKILL"); } catch {} } }
}
