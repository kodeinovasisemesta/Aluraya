import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import test from "node:test";
import { localOrigin, seedT03, validateFixture } from "./seed-t03.mjs";

const fixture = JSON.parse(await readFile(new URL("./fixtures/t03-synthetic.json", import.meta.url), "utf8"));
const facility = "11111111-1111-4111-8111-111111111111";
const unit = "22222222-2222-4222-8222-222222222222";
const env = { APP_ENV: "test", ALURAYA_SEED_SYNTHETIC: "1", SEED_WEB_URL: "http://127.0.0.1:3100", SEED_ADMIN_EMAIL: "synthetic@example.test", SEED_ADMIN_PASSWORD: "synthetic-seed-test-password", SEED_ADMIN_MFA_CODE: "123456" };
const permissions = ["master.read", "master.write", "catalog.read", "catalog.write", "people.read", "people.write", "pharmacy.read", "pharmacy.write", "governance.read", "governance.write"];

function fakeServer({ mfaEnabled = true } = {}) {
  const store = new Map([
    ["master/organization/facilities", [{ id: facility, facility_id: facility, code: "EXISTING", name: "Existing facility", active: true }]],
    ["master/organization/units", [{ id: unit, facility_id: facility, code: "EXISTING", name: "Existing unit", active: true }]],
    ["people/staff", []], ["master/catalogs", []], ["pharmacy/formulary", []], ["governance/documents", []],
  ]);
  const calls = [];
  const response = (body, status = 200, headers = {}) => new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json", ...headers } });
  const fetchImpl = async (target, options) => {
    const url = new URL(target);
    assert.equal(url.origin, env.SEED_WEB_URL);
    assert.equal(options.headers.get("Origin"), env.SEED_WEB_URL);
    assert.equal(options.redirect, "manual");
    assert.equal(options.cache, "no-store");
    const route = url.pathname.replace("/api/backend/", "");
    const body = options.body === undefined ? undefined : JSON.parse(options.body);
    calls.push({ route, method: options.method, body });
    if (route === "auth/login") {
      assert.equal(body.email, env.SEED_ADMIN_EMAIL);
      assert.equal(body.password, env.SEED_ADMIN_PASSWORD);
      assert.equal(body.mfa_code, env.SEED_ADMIN_MFA_CODE);
      return response({ csrf_token: "c".repeat(64) }, 200, { "Set-Cookie": "aluraya_session=synthetic-session; Path=/; HttpOnly; SameSite=Strict" });
    }
    assert.equal(options.headers.get("Cookie"), "aluraya_session=synthetic-session");
    assert.equal(options.headers.get("X-CSRF-Token"), "c".repeat(64));
    if (route === "auth/me") return response({ user: { role: "admin", active: true, mfa_enabled: mfaEnabled, facility_id: facility, unit_id: unit }, mfa_setup_required: !mfaEnabled, permissions });
    if (route === "auth/logout") return response({ ok: true });
    assert.ok(store.has(route), "Unexpected seed route");
    if (options.method === "GET") {
      let items = store.get(route);
      if (url.searchParams.has("kind")) items = items.filter(row => row.kind === url.searchParams.get("kind"));
      if (url.searchParams.has("type")) items = items.filter(row => row.type === url.searchParams.get("type"));
      const q = url.searchParams.get("q");
      if (q) items = items.filter(row => [row.code, row.employee_code, row.title, row.name].some(value => value?.includes(q)));
      const offset = Number(url.searchParams.get("offset"));
      return response({ items: items.slice(offset, offset + 100), limit: 100, offset });
    }
    assert.equal(options.method, "POST", "Seed must never update, delete or auto-review");
    const item = { ...body, id: `synthetic-${store.get(route).length}`, facility_id: facility, status: "draft" };
    store.get(route).push(item);
    return response({ item }, 201);
  };
  return { store, calls, fetchImpl };
}

test("validate-only is offline and needs no account or write authorization", async () => {
  let called = false;
  const result = await seedT03({ env: {}, args: ["--validate-only"], fixture, fetchImpl: () => { called = true; throw new Error("network forbidden"); }, log: () => {} });
  assert.equal(called, false);
  assert.deepEqual(result, { validated: 10, created: 0, preserved: 0 });
});

test("write guards reject unsafe environments, destinations and missing credentials before HTTP", async () => {
  const fetchImpl = () => { throw new Error("guard failed to stop network"); };
  for (const override of [{ APP_ENV: "production" }, { APP_ENV: "" }, { ALURAYA_SEED_SYNTHETIC: "0" }, { SEED_WEB_URL: "http://remote.example:3100" }, { SEED_WEB_URL: "http://localhost.attacker.example" }, { SEED_ADMIN_MFA_CODE: "" }, { SEED_ADMIN_PASSWORD: "" }]) {
    await assert.rejects(seedT03({ env: { ...env, ...override }, fixture, fetchImpl, log: () => {} }), error => !error.message.includes("guard failed"));
  }
  for (const value of ["http://localhost:3100/path", "http://user:password@localhost:3100", "https://remote.example", "http://localhost:3100?x=1"]) assert.throws(() => localOrigin(value));
  assert.equal(localOrigin(), "http://127.0.0.1:3100");
});

test("fixture validation rejects actual terminology, clinical staff linkage and non-synthetic medication", () => {
  assert.equal(validateFixture(fixture), 10);
  const realTerm = structuredClone(fixture); realTerm.catalogs[0].code_system = "ICD-10";
  assert.throws(() => validateFixture(realTerm));
  const linked = structuredClone(fixture); linked.staff[0].user_id = facility;
  assert.throws(() => validateFixture(linked));
  const drug = structuredClone(fixture); drug.formulary[0].strength = "500 mg";
  assert.throws(() => validateFixture(drug));
});

test("seed preserves current organization, creates drafts and resumes without overwrite or review", async () => {
  const server = fakeServer();
  const logs = [];
  const options = { env, fixture, fetchImpl: server.fetchImpl, log: message => logs.push(message), now: new Date("2026-11-24T18:00:00Z") };
  assert.deepEqual(await seedT03(options), { validated: 10, created: 8, preserved: 2 });
  assert.equal(server.store.get("master/organization/facilities")[0].code, "EXISTING");
  assert.equal(server.store.get("master/organization/units")[0].code, "EXISTING");
  for (const route of ["master/catalogs", "pharmacy/formulary", "governance/documents"]) {
    assert.ok(server.store.get(route).every(row => row.status === "draft"));
  }
  assert.equal(server.store.get("master/catalogs")[0].effective_from, "2026-11-25");
  assert.equal(server.store.get("people/staff")[0].user_id, undefined);
  const afterFirst = structuredClone([...server.store]);
  assert.deepEqual(await seedT03(options), { validated: 10, created: 0, preserved: 10 });
  assert.deepEqual([...server.store], afterFirst);
  assert.equal(server.calls.filter(call => call.route === "auth/logout").length, 2);
  assert.ok(!server.calls.some(call => /approve|submit|publish|retire|revoke/.test(call.route)));
  for (const secret of [env.SEED_ADMIN_EMAIL, env.SEED_ADMIN_PASSWORD, env.SEED_ADMIN_MFA_CODE, "synthetic-session", "c".repeat(64)]) assert.ok(!logs.join("\n").includes(secret));
});

test("an administrator without enrolled MFA is rejected and its session is logged out", async () => {
  const server = fakeServer({ mfaEnabled: false });
  await assert.rejects(seedT03({ env, fixture, fetchImpl: server.fetchImpl, log: () => {} }), /enrolled, authenticated MFA/);
  assert.deepEqual(server.calls.map(call => call.route), ["auth/login", "auth/me", "auth/logout"]);
});
