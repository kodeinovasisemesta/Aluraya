#!/usr/bin/env node
// T04: real browser-origin Next proxy -> Go -> fresh PostgreSQL database.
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
try { process.loadEnvFile(path.join(root, ".env")); } catch { throw new Error("Create .env with make env before running T04 smoke."); }
const runID = `${Date.now()}_${randomBytes(4).toString("hex")}`;
const databaseName = `aluraya_t04_${runID}_test`;
assert.match(databaseName, /^aluraya_t04_[0-9]+_[a-f0-9]+_test$/);
const apiPort = Number(process.env.T04_API_PORT ?? 8084), webPort = Number(process.env.T04_WEB_PORT ?? 3103);
for (const port of [apiPort, webPort]) assert.ok(Number.isInteger(port) && port > 1024 && port < 65536);
assert.notEqual(apiPort, webPort);
const origin = `http://127.0.0.1:${webPort}`, apiOrigin = `http://127.0.0.1:${apiPort}`;
const compose = ["compose", "--env-file", path.join(root, ".env"), "-f", path.join(root, "deploy/compose.yaml")];
const children = [], results = [];
const uiReview = process.argv.includes("--ui-review");
const uiFixturePath = path.join(root, "work/t04-ui-fixture.json"), uiDonePath = path.join(root, "work/t04-ui-done");
let uiFixtureCreated = false;
const password = randomBytes(24).toString("base64url");
const facility = randomUUID(), unitID = randomUUID();
const email = (role) => `t04-${role}-${runID}@example.test`;
function dbURL(value) {
  const url = new URL(value); assert.ok(["localhost", "127.0.0.1"].includes(url.hostname));
  url.pathname = `/${databaseName}`; return url.toString();
}
const env = {
  ...process.env, APP_ENV: "test", APP_VERSION: "t04-smoke", HTTP_ADDR: `127.0.0.1:${apiPort}`,
  DATABASE_URL: dbURL(process.env.DATABASE_URL), MIGRATIONS_DIR: path.join(root, "migrations"),
  TRUSTED_ORIGINS: origin, REQUIRE_ADMIN_MFA: "true", SESSION_TTL: "1h", LOG_LEVEL: "error",
  INTERNAL_API_URL: apiOrigin, NEXT_DIST_DIR: ".next-t04-smoke", PORT: String(webPort),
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
    const server = createServer(); server.once("error", () => reject(new Error(`Port ${port} occupied; choose T04_API_PORT/T04_WEB_PORT`)));
    server.listen(port, "127.0.0.1", () => server.close(resolve));
  });
}
async function ready(url, child) {
  const deadline = Date.now() + 120000;
  while (Date.now() < deadline) {
    if (child.exitCode !== null) throw new Error("T04 server exited before readiness");
    try { if ((await fetch(url, { signal: AbortSignal.timeout(2000) })).ok) return; } catch {}
    await delay(350);
  }
  throw new Error("T04 readiness timed out");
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
  await mkdir(path.join(root, "work"), { recursive: true }); env.FILE_STORAGE_DIR = await mkdtemp(path.join(root, "work/t04-smoke-files-"));
  const bootstrapEnv = { ...env, BOOTSTRAP_EMAIL: email("maker"), BOOTSTRAP_NAME: "Synthetic T04 Maker", BOOTSTRAP_FACILITY_ID: facility, BOOTSTRAP_UNIT_ID: unitID };
  delete bootstrapEnv.BOOTSTRAP_PASSWORD; delete bootstrapEnv.BOOTSTRAP_PASSWORD_FILE;
  await command("go", ["run", "./cmd/bootstrap"], { commandEnv: bootstrapEnv, cwd: path.join(root, "backend"), input: `${password}\n` });
  const api = launch("go", ["run", "./cmd/api"], path.join(root, "backend")); await ready(`${apiOrigin}/health/ready`, api);
  const web = launch("npm", ["run", "dev", "--workspace", "@aluraya/web", "--", "--hostname", "127.0.0.1", "--port", String(webPort)], root); await ready(`${origin}/health`, web);
  expect(await request("GET", "mpi/merges"), 401, "anonymous MPI access");
  const maker = await login(email("maker")); await call("GET", "mpi/merges", maker, undefined, 403); await enroll(maker);
  const checkerUser = (await call("POST", "admin/users", maker, { email: email("checker"), name: "Synthetic MPI Checker", password, role: "admin", facility_id: facility, unit_id: unitID }, 201)).user;
  const checker = await login(email("checker")), checkerSecret = await enroll(checker);
  await call("POST", "admin/users", maker, { email: email("clinician"), name: "Synthetic Clinician", password, role: "clinician", facility_id: facility, unit_id: unitID }, 201);
  const clinician = await login(email("clinician")); await call("GET", "mpi/merges", clinician, undefined, 403);
  expect(await request("POST", "mpi/patients", { session: maker, csrf: "invalid", body: {} }), 403, "MPI CSRF");
  pass("fresh migrations1–11, real Next/Go proxy, two MFA admins and MPI role/CSRF gates");

  const input = (name, extra = {}) => ({ name, sex: "unknown", identity_status: "unverified", identity_kind: "known", verification_source: "patient_statement", evidence_note: "SYNTHETIC-PHI-MARKER no real patient", ...extra });
  async function create(name, extra = {}, key = `t04-${randomUUID()}`) { return expect(await request("POST", "mpi/patients", { session: maker, body: input(name, extra), key }), 201, "create synthetic patient").patient; }
  const replayKey = `t04-${randomUUID()}`, replayInput = input("Synthetic Replay Patient");
  const first = expect(await request("POST", "mpi/patients", { session: maker, body: replayInput, key: replayKey }), 201, "initial registration").patient;
  const replayResult = await request("POST", "mpi/patients", { session: maker, body: replayInput, key: replayKey });
  const replay = expect(replayResult, 200, "registration replay").patient; assert.equal(replay.id, first.id); assert.equal(replayResult.response.headers.get("Idempotency-Replayed"), "true");
  expect(await request("POST", "mpi/patients", { session: maker, body: { ...replayInput, name: "Different Synthetic Payload" }, key: replayKey }), 409, "idempotency payload conflict");
  const parallel = await Promise.all(Array.from({ length: 4 }, (_, n) => create(`Synthetic Parallel ${n}`))); assert.equal(new Set(parallel.map((p) => p.mrn)).size, 4);
  const unknown = await create("Synthetic Unknown Emergency", { identity_kind: "unknown", identity_status: "temporary", verification_source: "unknown" }); assert.equal(unknown.identifiers.length, 0);
  const mother = await create("Synthetic Mother", { sex: "female" });
  const infant = await create("Synthetic Infant", { identity_kind: "infant", infant_of_patient_id: mother.id }); assert.notEqual(infant.id, mother.id); assert.notEqual(infant.mrn, mother.mrn);
  const sourceIdentifier = `SYN-${randomUUID()}`;
  let a = await create("Synthetic Alias Source", { birth_date: "1990-01-01", phone: "+62000012345", identifiers: [{ system: "local_demo", value: sourceIdentifier }], related_people: [{ name: "Synthetic Guardian", relationship: "guardian", evidence_type: "synthetic_statement", evidence_reference: "Synthetic relationship evidence, no portal access" }] });
  await call("POST", "mpi/patients", maker, input("Synthetic Duplicate Identifier", { identifiers: [{ system: "local_demo", value: sourceIdentifier }] }), 409);
  pass("unique concurrent MRNs, idempotent registration, unknown identity, infant separation and claimed identifiers");

  const search = await call("POST", "mpi/patients/search", maker, { identifier: { system: "local_demo", value: sourceIdentifier } }); assert.equal(search.items[0].id, a.id);
  const match = await call("POST", "mpi/patients/matches", maker, { name: a.name, birth_date: "1990-01-01", phone: "+62000012345" }); assert.equal(match.auto_merge, false); assert.equal(match.score_kind, "heuristic"); assert.ok(match.candidates.some((c) => c.patient.id === a.id && c.reasons.includes("name_exact")));
  assert.equal((await call("GET", `mpi/patients/${a.id}`, maker)).patient.status, "active");
  pass("POST search and explained heuristic candidates identify possible duplicates without automatic merge");

  async function correct(patient, patch) {
    const c = (await call("POST", `mpi/patients/${patient.id}/corrections`, maker, { version: patient.version, reason: "Synthetic identity correction evidence", verification_source: "patient_statement", evidence_note: "Synthetic correction evidence", patch }, 201)).correction;
    await call("POST", `mpi/corrections/${c.id}/approve`, maker, { version: c.version }, 403);
    return (await call("POST", `mpi/corrections/${c.id}/approve`, checker, { version: c.version, note: "Synthetic independent review" })).patient;
  }
  const oldName = a.name; a = await correct(a, { name: "Synthetic Corrected Alias Source" });
  const snapshots = (await call("GET", `mpi/patients/${a.id}/snapshots`, maker)).items;
  assert.ok(snapshots.some((s) => s.payload.name === oldName)); assert.ok(snapshots.some((s) => s.payload.name === a.name));
  pass("independent demographic correction advances version and retains immutable prior identity snapshots");

  async function propose(source, target) { return item("POST", "mpi/merges", maker, { source_id: source.id, target_id: target.id, source_version: source.version, target_version: target.version, reason: "Synthetic explicit identity duplicate review", evidence: "SYNTHETIC-PHI-MARKER two records compared manually" }, 201); }
  async function approve(m) { return item("POST", `mpi/merges/${m.id}/approve`, checker, { version: m.version, decision_note: "Synthetic independent match review" }); }
  async function recovery(m) { return item("POST", `mpi/merges/${m.id}/recoveries`, maker, { source_version: m.post_source_version, target_version: m.post_target_version, reason: "Synthetic incorrect merge identified", evidence: "Synthetic evidence confirms separate identities" }, 201); }
  const b = await create("Synthetic Canonical Target"); const oldMRN = a.mrn;
  await call("POST", "mpi/merges", maker, { source_id: mother.id, target_id: infant.id, source_version: mother.version, target_version: infant.version, reason: "Synthetic mother infant check", evidence: "Known separate mother and infant identities" }, 422);
  let merge = await propose(a, b); await call("POST", `mpi/merges/${merge.id}/approve`, maker, { version: merge.version }, 403);
  await call("POST", `mpi/merges/${merge.id}/approve`, checker, { version: 99 }, 409); merge = await approve(merge);
  const alias = await call("GET", `mpi/patients/${a.id}`, maker); assert.equal(alias.patient.id, a.id); assert.equal(alias.patient.mrn, oldMRN); assert.equal(alias.patient.name, a.name); assert.equal(alias.patient.identifiers[0].value, sourceIdentifier); assert.equal(alias.patient.related_people[0].name, "Synthetic Guardian"); assert.equal(alias.canonical_patient.id, b.id);
  assert.equal((await call("POST", "mpi/patients/resolve", maker, { mrn: oldMRN })).canonical_patient.id, b.id);
  const impact = (await call("GET", `mpi/merges/${merge.id}`, maker)).impact; assert.equal(impact.moves_identifiers, false); assert.equal(impact.rewrites_clinical_rows, false);
  pass("explicit reviewed merge preserves UUID/MRN, source demographics, identifier ownership and relationship provenance");

  const currentB = (await call("GET", `mpi/patients/${b.id}`, maker)).patient, c = await create("Synthetic Chain Target");
  let chained = await approve(await propose(currentB, c));
  const chainedResolution = await call("POST", "mpi/patients/resolve", maker, { mrn: oldMRN }); assert.equal(chainedResolution.canonical_patient.id, c.id); assert.equal(chainedResolution.alias_chain.length, 3);
  assert.equal((await call("POST", "mpi/patients/search", maker, { identifier: { system: "local_demo", value: sourceIdentifier } })).items[0].id, c.id);
  await call("POST", "mpi/merges", maker, { source_id: c.id, target_id: a.id, source_version: chained.post_target_version, target_version: merge.post_source_version, reason: "Synthetic cycle attempt rejected", evidence: "Alias cannot be a new merge destination" }, 409);
  await call("POST", `mpi/merges/${merge.id}/recoveries`, maker, { source_version: merge.post_source_version, target_version: merge.post_target_version, reason: "Synthetic unsafe earlier edge", evidence: "Later dependent merge must block this recovery" }, 409);
  const chainRecovery = await recovery(chained); await item("POST", `mpi/recoveries/${chainRecovery.id}/approve`, checker, { version: chainRecovery.version });
  assert.equal((await call("POST", "mpi/patients/resolve", maker, { mrn: oldMRN })).canonical_patient.id, b.id);
  pass("chained old UUID/MRN/identifier resolution, cycle rejection and recovery of only an eligible latest edge");

  const d = await create("Synthetic Recover Source"), e = await create("Synthetic Recover Target"); const safeMerge = await approve(await propose(d, e));
  const safeRecovery = await recovery(safeMerge); await call("POST", `mpi/recoveries/${safeRecovery.id}/approve`, maker, { version: safeRecovery.version }, 403);
  const recovered = await item("POST", `mpi/recoveries/${safeRecovery.id}/approve`, checker, { version: safeRecovery.version }); assert.equal(recovered.status, "approved");
  const recoveredPatient = (await call("GET", `mpi/patients/${d.id}`, maker)).patient; assert.equal(recoveredPatient.status, "active"); assert.equal(recoveredPatient.name, d.name); assert.equal(recoveredPatient.mrn, d.mrn); assert.equal(recoveredPatient.merged_into, null);
  await call("POST", `mpi/recoveries/${safeRecovery.id}/approve`, checker, { version: recovered.version }, 409);
  const rejectSource = await create("Synthetic Reject Source"), rejectTarget = await create("Synthetic Reject Target"), rejectMerge = await propose(rejectSource, rejectTarget);
  assert.equal((await item("POST", `mpi/merges/${rejectMerge.id}/reject`, checker, { version: 1, decision_note: "Synthetic evidence does not establish same person" })).status, "rejected");
  assert.equal((await call("GET", `mpi/patients/${rejectSource.id}`, maker)).patient.status, "active");
  pass("independent controlled recovery restores source without deletion; replay and rejected matches do not mutate identity");

  let staleSource = await create("Synthetic Stale Source"); const staleTarget = await create("Synthetic Stale Target"), staleProposal = await propose(staleSource, staleTarget);
  staleSource = await correct(staleSource, { phone: "+62000098765" }); await call("POST", `mpi/merges/${staleProposal.id}/approve`, checker, { version: 1 }, 409);
  const unsafeSource = await create("Synthetic Unsafe Recovery Source"), unsafeTarget = await create("Synthetic Unsafe Recovery Target"), unsafeMerge = await approve(await propose(unsafeSource, unsafeTarget));
  const unsafeRecovery = await recovery(unsafeMerge), afterTarget = (await call("GET", `mpi/patients/${unsafeTarget.id}`, maker)).patient;
  await correct(afterTarget, { name: "Synthetic Target Corrected After Merge" }); await call("POST", `mpi/recoveries/${unsafeRecovery.id}/approve`, checker, { version: 1 }, 409);
  pass("patient changes invalidate pending merge and recovery approvals rather than overwrite newer identity data");

  const foreignUser = randomUUID(), foreignFacility = randomUUID();
  await sql(`INSERT INTO iam.users(id,email,name,password_hash,role,facility_id,unit_id,active) SELECT '${foreignUser}'::uuid,'${email("foreign")}','Synthetic Foreign Reviewer',password_hash,'admin','${foreignFacility}'::uuid,'${randomUUID()}'::uuid,true FROM iam.users WHERE id='${maker.user.id}'::uuid;`);
  const foreign = await login(email("foreign")); await enroll(foreign);
  await call("GET", `mpi/patients/${a.id}`, foreign, undefined, 404); await call("GET", `mpi/merges/${merge.id}`, foreign, undefined, 404);
  assert.equal((await call("POST", "mpi/patients/search", foreign, { mrn: oldMRN })).items.length, 0);
  assert.equal((await call("GET", `mpi/merges?patient_id=${a.id}`, foreign)).items.length, 0);
  const foreignPatient = (await call("POST", "mpi/patients", foreign, input("Synthetic Foreign Identity"), 201)).patient;
  await call("POST", "mpi/merges", maker, { source_id: a.id, target_id: foreignPatient.id, source_version: merge.post_source_version, target_version: foreignPatient.version, reason: "Synthetic cross facility attempt", evidence: "Must not read or merge another facility identity" }, 404);
  const audit = await call("GET", "audit/events", maker); assert.ok(audit.events.some((event) => event.action === "mpi.merge.approved")); assert.ok(audit.events.some((event) => event.action === "mpi.merge_recovery.approved")); assert.ok(!JSON.stringify(audit).includes("SYNTHETIC-PHI-MARKER"));
  pass("actual foreign-facility patient/merge scope and content-free audit for identity mutations");

  await command("go", ["test", "-race", "./internal/modules/mpi/..."], { cwd: path.join(root, "backend"), commandEnv: { ...env, TEST_DATABASE_URL: env.DATABASE_URL } });
  pass("MPI PostgreSQL race tests include concurrent approval and downstream-reference recovery blockade");
  console.log(JSON.stringify({ status: "passed", database: databaseName, checks: results.length, synthetic_data_only: true, external_delivery_enabled: false }, null, 2));
  if (uiReview) {
    await writeFile(uiFixturePath, JSON.stringify({ origin, email: email("checker"), password, totp_secret: checkerSecret, mfa_reuse_after: new Date((Math.floor(Date.now() / 30000) + 1) * 30000).toISOString(), database: databaseName, sample_patient_id: a.id, canonical_patient_id: b.id }), { mode: 0o600, flag: "wx" }); uiFixtureCreated = true;
    console.log(`UI_REVIEW_READY ${origin}`); const deadline = Date.now() + 15 * 60000; let completed = false;
    while (Date.now() < deadline) { try { await access(uiDonePath); completed = true; break; } catch {} await delay(1000); }
    if (!completed) throw new Error("UI review exceeded the bounded 15-minute handoff");
  }
} catch (error) {
  console.error(`FAIL ${error instanceof Error ? error.message : "T04 smoke failed"}`); console.error(JSON.stringify({ status: "failed", database: databaseName, passed: results.length, synthetic_data_only: true })); process.exitCode = 1;
} finally {
  if (uiFixtureCreated) { try { await unlink(uiFixturePath); } catch {} }
  for (const child of children.reverse()) { if (child.pid) { try { process.kill(-child.pid, "SIGTERM"); } catch {} } }
  await delay(1500);
  for (const child of children) { if (child.pid && child.exitCode === null) { try { process.kill(-child.pid, "SIGKILL"); } catch {} } }
}
