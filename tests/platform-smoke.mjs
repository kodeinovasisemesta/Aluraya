#!/usr/bin/env node
// Real HTTP smoke: browser-origin Next.js proxy -> Go API -> isolated PostgreSQL.
// Credentials, cookies, MFA secrets and keys stay in memory and are never logged.
import assert from "node:assert/strict";
import { spawn } from "node:child_process";
import { createHmac, randomBytes, randomUUID } from "node:crypto";
import { mkdir, mkdtemp } from "node:fs/promises";
import { createServer } from "node:net";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { setTimeout as delay } from "node:timers/promises";

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
try { process.loadEnvFile(path.join(root, ".env")); } catch (error) {
  throw new Error("Create the local .env with make env before running the smoke test.", { cause: error });
}
const runID = `${Date.now()}_${randomBytes(4).toString("hex")}`;
const databaseName = `aluraya_e2e_${runID}_test`;
assert.match(databaseName, /^aluraya_e2e_[0-9]+_[a-f0-9]+_test$/);
const apiPort = Number(process.env.SMOKE_API_PORT ?? 8082);
const webPort = Number(process.env.SMOKE_WEB_PORT ?? 3101);
for (const port of [apiPort, webPort]) assert.ok(Number.isInteger(port) && port > 1024 && port < 65536, "Invalid smoke port");
assert.notEqual(apiPort, webPort, "Smoke ports must differ");
const origin = `http://127.0.0.1:${webPort}`;
const apiOrigin = `http://127.0.0.1:${apiPort}`;
const compose = ["compose", "--env-file", path.join(root, ".env"), "-f", path.join(root, "deploy/compose.yaml")];
const children = [];
const results = [];
const fixturePassword = randomBytes(24).toString("base64url");
const facility = randomUUID(), unit = randomUUID(), otherUnit = randomUUID(), patient = randomUUID();
const adminEmail = `smoke-admin-${runID}@example.test`;
const clinicianEmail = `smoke-clinician-${runID}@example.test`;
const viewerEmail = `smoke-viewer-${runID}@example.test`;

function scopedURL(value) {
  const url = new URL(value);
  assert.ok(["127.0.0.1", "localhost"].includes(url.hostname), "Smoke database must be local");
  url.pathname = `/${databaseName}`;
  return url.toString();
}

const testEnv = {
  ...process.env,
  APP_ENV: "test", HTTP_ADDR: `127.0.0.1:${apiPort}`, APP_VERSION: "platform-smoke",
  DATABASE_URL: scopedURL(process.env.DATABASE_URL),
  MIGRATIONS_DIR: path.join(root, "migrations"),
  TRUSTED_ORIGINS: origin, REQUIRE_ADMIN_MFA: "true", SESSION_TTL: "1h",
  WORKER_INTERVAL: "300ms", LOG_LEVEL: "error", INTERNAL_API_URL: apiOrigin,
  NEXT_DIST_DIR: ".next-smoke", PORT: String(webPort),
};
assert.equal(Buffer.from(testEnv.IDENTITY_ENCRYPTION_KEY ?? "", "base64").length, 32, "Run make env to generate the encryption key");

function command(program, args, { input, env = testEnv, cwd = root } = {}) {
  return new Promise((resolve, reject) => {
    const child = spawn(program, args, { cwd, env, stdio: ["pipe", "pipe", "pipe"] });
    // Capture bounded diagnostics in memory; never echo command environment/input.
    let stdout = "";
    child.stdout.on("data", (chunk) => { stdout = (stdout + chunk).slice(-65536); });
    child.stderr.resume();
    child.once("error", () => reject(new Error(`${program} could not start`)));
    child.once("close", (code) => code === 0 ? resolve(stdout) : reject(new Error(`${program} task failed with exit ${code}`)));
    child.stdin.end(input ?? "");
  });
}

function launch(program, args, env, cwd) {
  const child = spawn(program, args, { cwd, env, detached: true, stdio: ["ignore", "ignore", "ignore"] });
  child.once("error", () => {});
  children.push(child);
  return child;
}

async function portFree(port) {
  await new Promise((resolve, reject) => {
    const server = createServer();
    server.once("error", () => reject(new Error(`Port ${port} is occupied; select a different SMOKE_*_PORT`)));
    server.listen(port, "127.0.0.1", () => server.close(resolve));
  });
}

async function waitHTTP(url, child, timeout = 90000) {
  const end = Date.now() + timeout;
  while (Date.now() < end) {
    if (child.exitCode !== null) throw new Error("Smoke server exited before readiness");
    try { const response = await fetch(url, { signal: AbortSignal.timeout(2000) }); if (response.ok) return; } catch { /* wait for own server */ }
    await delay(350);
  }
  throw new Error("Smoke server readiness timed out");
}

function pass(name) { results.push({ name, status: "pass" }); console.log(`PASS ${name}`); }
function skip(name) { results.push({ name, status: "skip" }); console.log(`SKIP ${name}`); }

async function request(method, route, { body, session, originValue = origin, csrf, key, rawBody, headers: extra = {} } = {}) {
  const headers = new Headers(extra);
  headers.set("Origin", originValue);
  if (session) { headers.set("Cookie", session.cookie); headers.set("X-CSRF-Token", csrf ?? session.csrf); }
  if (key) headers.set("Idempotency-Key", key);
  if (body !== undefined) headers.set("Content-Type", "application/json");
  const response = await fetch(`${origin}/api/backend/${route}`, {
    method, headers, body: rawBody ?? (body === undefined ? undefined : JSON.stringify(body)),
    redirect: "manual", signal: AbortSignal.timeout(45000),
  });
  const type = response.headers.get("Content-Type") ?? "";
  const value = type.includes("application/json") ? await response.json() : await response.text();
  return { response, value };
}

function expect(result, status, name) {
  assert.equal(result.response.status, status, `${name}: expected HTTP ${status}, received ${result.response.status}`);
  assert.match(result.response.headers.get("Cache-Control") ?? "", /no-store/, `${name}: private response was cacheable`);
  return result.value;
}

async function login(email, extra = {}) {
  const result = await request("POST", "auth/login", { body: { email, password: fixturePassword, ...extra } });
  const value = expect(result, 200, "login");
  const cookieHeader = result.response.headers.getSetCookie().find((value) => value.startsWith("aluraya_session="));
  assert.ok(cookieHeader && /HttpOnly/i.test(cookieHeader) && /SameSite=Strict/i.test(cookieHeader), "Session cookie protections missing");
  return { cookie: cookieHeader.split(";")[0], csrf: value.csrf_token, user: value.user, setupRequired: value.mfa_setup_required };
}

function totp(secret) {
  const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567";
  let bits = 0, value = 0;
  const bytes = [];
  for (const character of secret.replace(/=+$/, "")) {
    const digit = alphabet.indexOf(character); assert.ok(digit >= 0, "Invalid TOTP secret");
    value = (value << 5) | digit; bits += 5;
    if (bits >= 8) { bytes.push((value >>> (bits - 8)) & 0xff); bits -= 8; }
  }
  const counter = Buffer.alloc(8); counter.writeBigUInt64BE(BigInt(Math.floor(Date.now() / 30000)));
  const digest = createHmac("sha1", Buffer.from(bytes)).update(counter).digest();
  const offset = digest[digest.length - 1] & 0x0f;
  return ((digest.readUInt32BE(offset) & 0x7fffffff) % 1000000).toString().padStart(6, "0");
}

async function upload(text, name, session) {
  const form = new FormData(); form.append("file", new Blob([text], { type: "text/plain" }), name);
  return request("POST", "files", { rawBody: form, session });
}

try {
  await portFree(apiPort); await portFree(webPort);
  // The name is generated here, never supplied by the caller. No existing DB is
  // reset, truncated or deleted. The isolated synthetic database remains as evidence.
  await command("docker", [...compose, "exec", "-T", "db", "psql", "-U", "postgres", "-d", "postgres", "-v", "ON_ERROR_STOP=1"], {
    input: `CREATE DATABASE "${databaseName}";\n`,
  });
  await command("docker", [...compose, "exec", "-T", "db", "psql", "-U", "postgres", "-d", databaseName, "-v", "ON_ERROR_STOP=1"], {
    input: `REVOKE ALL ON DATABASE "${databaseName}" FROM PUBLIC;
GRANT CONNECT, CREATE ON DATABASE "${databaseName}" TO aluraya_migrator;
GRANT CONNECT ON DATABASE "${databaseName}" TO aluraya_runtime;
REVOKE CREATE ON SCHEMA public FROM PUBLIC;
REVOKE ALL ON SCHEMA public FROM aluraya_runtime;
CREATE SCHEMA platform AUTHORIZATION aluraya_migrator;
GRANT USAGE ON SCHEMA platform TO aluraya_runtime;
ALTER DEFAULT PRIVILEGES FOR ROLE aluraya_migrator IN SCHEMA platform GRANT SELECT ON TABLES TO aluraya_runtime;
ALTER DEFAULT PRIVILEGES FOR ROLE aluraya_migrator REVOKE EXECUTE ON FUNCTIONS FROM PUBLIC;\n`,
  });
  await command("go", ["run", "./cmd/migrate"], { env: { ...testEnv, DATABASE_URL: scopedURL(process.env.MIGRATOR_DATABASE_URL) }, cwd: path.join(root, "backend") });
  await mkdir(path.join(root, "work"), { recursive: true });
  testEnv.FILE_STORAGE_DIR = await mkdtemp(path.join(root, "work/platform-smoke-files-"));
  const bootstrapEnv = { ...testEnv, BOOTSTRAP_EMAIL: adminEmail, BOOTSTRAP_NAME: "Synthetic Smoke Admin", BOOTSTRAP_FACILITY_ID: facility, BOOTSTRAP_UNIT_ID: unit };
  delete bootstrapEnv.BOOTSTRAP_PASSWORD; delete bootstrapEnv.BOOTSTRAP_PASSWORD_FILE;
  await command("go", ["run", "./cmd/bootstrap"], { env: bootstrapEnv, cwd: path.join(root, "backend"), input: `${fixturePassword}\n` });
  pass("isolated database migrated and one-time synthetic admin bootstrapped");

  const api = launch("go", ["run", "./cmd/api"], testEnv, path.join(root, "backend"));
  launch("go", ["run", "./cmd/worker"], testEnv, path.join(root, "backend"));
  await waitHTTP(`${apiOrigin}/health/ready`, api);
  const web = launch("npm", ["run", "dev", "--workspace", "@aluraya/web", "--", "--hostname", "127.0.0.1", "--port", String(webPort)], testEnv, root);
  await waitHTTP(`${origin}/health`, web);
  const page = await fetch(`${origin}/login`, { signal: AbortSignal.timeout(60000) }); assert.equal(page.status, 200); assert.match(await page.text(), /Aluraya/); pass("Next.js login page renders through the real web server");
  expect(await request("GET", "admin/users"), 401, "anonymous user list");
  expect(await request("POST", "auth/login", { body: { email: adminEmail, password: fixturePassword }, originValue: "https://untrusted.example" }), 403, "untrusted origin");
  pass("proxy preserves origin and backend rejects anonymous/cross-origin access");

  const admin = await login(adminEmail); assert.equal(admin.setupRequired, true);
  expect(await request("GET", "admin/users", { session: admin }), 403, "MFA gate");
  expect(await request("POST", "auth/mfa/setup", { body: {}, session: admin, csrf: "invalid-token" }), 403, "CSRF gate");
  const enrollment = expect(await request("POST", "auth/mfa/setup", { body: {}, session: admin }), 200, "MFA setup");
  const confirmed = expect(await request("POST", "auth/mfa/confirm", { body: { code: totp(enrollment.secret) }, session: admin }), 200, "MFA confirmation");
  assert.equal(confirmed.recovery_codes.length, 8);
  expect(await request("GET", "admin/users", { session: admin }), 200, "admin after MFA");
  pass("session cookie, CSRF and mandatory admin TOTP enrollment work through the proxy");

  const clinician = expect(await request("POST", "admin/users", { session: admin, body: { email: clinicianEmail, name: "Synthetic Clinician", password: fixturePassword, role: "clinician", facility_id: facility, unit_id: unit } }), 201, "create clinician").user;
  expect(await request("POST", "admin/users", { session: admin, body: { email: viewerEmail, name: "Synthetic Viewer", password: fixturePassword, role: "viewer", facility_id: facility, unit_id: unit } }), 201, "create viewer");
  const clinicalSession = await login(clinicianEmail), viewer = await login(viewerEmail);
  expect(await request("GET", "admin/users", { session: clinicalSession }), 403, "clinician admin access");
  expect(await request("GET", "audit/events", { session: viewer }), 403, "viewer audit access");
  expect(await request("POST", "admin/users", { session: admin, body: { email: `outside-${runID}@example.test`, name: "Outside", password: fixturePassword, role: "viewer", facility_id: randomUUID(), unit_id: unit } }), 403, "cross-facility create");
  pass("role and facility boundaries reject direct unauthorized requests");

  expect(await request("GET", "platform/metrics"), 401, "anonymous metrics");
  expect(await request("GET", "platform/metrics", { session: viewer }), 403, "viewer metrics");
  const traceID = "1d96c7b379fa4e57a985880ec09842c8";
  const metricsResult = await request("GET", "platform/metrics", { session: admin, headers: { traceparent: `00-${traceID}-31b149afc59277ad-01` } });
  const metrics = expect(metricsResult, 200, "protected metrics");
  assert.match(metrics, /aluraya_http_requests_total/);
  assert.match(metrics, /aluraya_http_request_duration_seconds_bucket/);
  assert.match(metricsResult.response.headers.get("traceparent") ?? "", new RegExp(`^00-${traceID}-[a-f0-9]{16}-01$`));
  assert.notEqual(metricsResult.response.headers.get("traceparent"), `00-${traceID}-31b149afc59277ad-01`);
  pass("metrics stay protected and trace context propagates through the Next.js proxy");

  const check = async (targetPatient = patient) => expect(await request("GET", `access/check?unit_id=${otherUnit}&patient_id=${targetPatient}&action=records.read`, { session: clinicalSession }), 200, "scope check");
  assert.equal((await check()).allowed, false);
  const grant = expect(await request("POST", "break-glass", { session: clinicalSession, body: { patient_id: patient, unit_id: otherUnit, reason: "Synthetic patient-specific emergency scope test", duration_minutes: 10 } }), 201, "grant request").grant;
  assert.equal((await check()).allowed, true); assert.equal((await check(randomUUID())).allowed, false);
  expect(await request("POST", `break-glass/${grant.id}/review`, { session: clinicalSession, body: { decision: "accepted", note: "Self review must be denied" } }), 403, "self review");
  expect(await request("POST", `break-glass/${grant.id}/review`, { session: admin, body: { decision: "rejected", note: "Synthetic reviewer rejects this scope grant" } }), 200, "grant review");
  assert.equal((await check()).allowed, false);
  pass("break-glass remains patient-scoped and reviewer rejection revokes the grant");

  const key = `smoke-${runID}`;
  const first = expect(await request("POST", "platform/outbox/test", { body: {}, session: admin, key }), 202, "outbox enqueue");
  const duplicate = expect(await request("POST", "platform/outbox/test", { body: {}, session: admin, key }), 202, "outbox duplicate");
  assert.equal(first.id, duplicate.id, "Idempotency-Key was lost or did not deduplicate");
  let delivered = false;
  for (let n = 0; n < 40; n++) {
    const list = expect(await request("GET", "platform/outbox", { session: admin }), 200, "outbox list");
    assert.equal(list.external_delivery_enabled, false);
    if (list.events.some((event) => event.id === first.id && event.status === "delivered")) { delivered = true; break; }
    await delay(250);
  }
  assert.equal(delivered, true, "Internal test event was not consumed");
  const effectCount = await command("docker", [...compose, "exec", "-T", "db", "psql", "-U", "postgres", "-d", databaseName, "-At", "-v", "ON_ERROR_STOP=1"], { input: `SELECT count(*) FROM platform.noop_effects WHERE event_id='${first.id}'::uuid;\n` });
  assert.equal(effectCount.trim(), "1", "Duplicate event had multiple internal effects");
  pass("Idempotency-Key survives the proxy and outbox/inbox produce one internal effect");

  const scanner = await request("GET", "files/scan-status", { session: admin });
  if (scanner.response.status === 200) {
    const text = "Synthetic Aluraya private file smoke fixture.\n";
    const clean = expect(await upload(text, "smoke-private.txt", clinicalSession), 201, "clean file upload");
    assert.equal(clean.status, "clean");
    const download = await request("GET", `files/${clean.id}/download`, { session: clinicalSession }); expect(download, 200, "owner file download"); assert.equal(download.value, text);
    expect(await request("GET", `files/${clean.id}/download`, { session: viewer }), 403, "viewer file access");
    const eicar = "X5O!P%@AP[4\\PZX54(P^)7CC)7}$EICAR-STANDARD-ANTIVIRUS-TEST-FILE!$H+H*";
    const infected = expect(await upload(eicar, "antivirus-test.txt", clinicalSession), 422, "EICAR rejection"); assert.equal(infected.status, "infected");
    expect(await request("GET", `files/${infected.id}/download`, { session: clinicalSession }), 404, "infected download blocked");
    pass("real ClamAV accepts clean upload, rejects EICAR and blocks private/infected downloads");
  } else {
    assert.equal(scanner.response.status, 503, "Unexpected scanner status");
    const closed = expect(await upload("Synthetic scanner unavailable fixture.", "quarantined.txt", clinicalSession), 503, "scanner fail-closed");
    assert.equal(closed.status, "scan_failed");
    expect(await request("GET", `files/${closed.id}/download`, { session: clinicalSession }), 404, "unscanned download blocked");
    pass("unavailable scanner fails closed and quarantined files cannot be downloaded");
    if (process.env.SMOKE_REQUIRE_SCANNER === "1") throw new Error("Real ClamAV unavailable but SMOKE_REQUIRE_SCANNER=1");
    skip("clean/EICAR real scanner checks: start ClamAV and rerun with SMOKE_REQUIRE_SCANNER=1");
  }

  expect(await request("PATCH", `admin/users/${clinician.id}`, { session: admin, body: { active: false } }), 200, "disable clinician");
  expect(await request("GET", "auth/me", { session: clinicalSession }), 401, "revoked clinician session");
  const audit = expect(await request("GET", "audit/events", { session: admin }), 200, "audit list");
  assert.ok(audit.events.some((event) => event.action === "identity.user.update"));
  expect(await request("POST", "auth/logout", { session: admin, body: {} }), 200, "logout");
  expect(await request("GET", "auth/me", { session: admin }), 401, "logged-out session");
  pass("user disable and logout revoke sessions; audit records the administrative changes");

  await login(adminEmail, { recovery_code: confirmed.recovery_codes[0] });
  expect(await request("POST", "auth/login", { body: { email: adminEmail, password: fixturePassword, recovery_code: confirmed.recovery_codes[0] } }), 401, "reused recovery code");
  pass("MFA recovery code works once and cannot be replayed");
  console.log(JSON.stringify({ status: "passed", database: databaseName, checks: results.length, passed: results.filter((item) => item.status === "pass").length, skipped: results.filter((item) => item.status === "skip").length, synthetic_data_only: true, external_delivery_enabled: false }, null, 2));
} catch (error) {
  console.error(`FAIL ${error instanceof Error ? error.message : "Platform smoke failed"}`);
  console.error(JSON.stringify({ status: "failed", database: databaseName, passed: results.filter((item) => item.status === "pass").length, synthetic_data_only: true }));
  process.exitCode = 1;
} finally {
  for (const child of children.reverse()) {
    if (!child.pid) continue;
    try { process.kill(-child.pid, "SIGTERM"); } catch { /* only this test's process groups */ }
  }
  await delay(1500);
  for (const child of children) {
    if (!child.pid || child.exitCode !== null) continue;
    try { process.kill(-child.pid, "SIGKILL"); } catch { /* already stopped */ }
  }
}
