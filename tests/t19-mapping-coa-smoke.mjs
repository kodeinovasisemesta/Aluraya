#!/usr/bin/env node
// T19 mapping/COA review: real browser-origin Next proxy -> Go -> fresh PostgreSQL database.
// All users, organization and clinical references are synthetic. No credentials
// are logged, no existing database is reset/deleted, and no external API is used.
import { ensureMappingAccounts } from "./finance-coa-fixture.mjs";
import assert from "node:assert/strict";
import { spawn } from "node:child_process";
import { createHmac, randomBytes, randomUUID } from "node:crypto";
import { access, mkdir, mkdtemp, unlink, writeFile } from "node:fs/promises";
import { createServer } from "node:net";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { setTimeout as delay } from "node:timers/promises";

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
try { process.loadEnvFile(path.join(root, ".env")); } catch { throw new Error("Create .env with make env before running T19_MAPPING_COA smoke."); }
const runID = `${Date.now()}_${randomBytes(4).toString("hex")}`;
const databaseName = `aluraya_t19_mapping_coa_${runID}_test`;
assert.match(databaseName, /^aluraya_t19_mapping_coa_[0-9]+_[a-f0-9]+_test$/);
const apiPort = Number(process.env.T19_MAPPING_COA_API_PORT ?? 8096), webPort = Number(process.env.T19_MAPPING_COA_WEB_PORT ?? 3116);
for (const port of [apiPort, webPort]) assert.ok(Number.isInteger(port) && port > 1024 && port < 65536);
assert.notEqual(apiPort, webPort);
const origin = `http://127.0.0.1:${webPort}`, apiOrigin = `http://127.0.0.1:${apiPort}`;
const compose = ["compose", "--env-file", path.join(root, ".env"), "-f", path.join(root, "deploy/compose.yaml")];
const children = [], results = [];
const uiReview = process.argv.includes("--ui-review");
const uiFixturePath = path.join(root, "work/t19_mapping_coa-ui-fixture.json"), uiDonePath = path.join(root, "work/t19_mapping_coa-ui-done");
let uiFixtureCreated = false;
const password = randomBytes(24).toString("base64url");
const facility = randomUUID(), unitID = randomUUID();
const email = (role) => `t19_mapping_coa-${role}-${runID}@example.test`;
function dbURL(value) {
  const url = new URL(value); assert.ok(["localhost", "127.0.0.1"].includes(url.hostname));
  url.pathname = `/${databaseName}`; return url.toString();
}
const env = {
  ...process.env, APP_ENV: "test", APP_VERSION: "t19_mapping_coa-smoke", HTTP_ADDR: `127.0.0.1:${apiPort}`,
  DATABASE_URL: dbURL(process.env.DATABASE_URL), MIGRATIONS_DIR: path.join(root, "migrations"),
  TRUSTED_ORIGINS: origin, REQUIRE_ADMIN_MFA: "true", SESSION_TTL: "1h", LOG_LEVEL: "error",
  INTERNAL_API_URL: apiOrigin, NEXT_DIST_DIR: ".next-t19_mapping_coa-smoke", PORT: String(webPort),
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
    const server = createServer(); server.once("error", () => reject(new Error(`Port ${port} occupied; choose T19_MAPPING_COA_API_PORT/T19_MAPPING_COA_WEB_PORT`)));
    server.listen(port, "127.0.0.1", () => server.close(resolve));
  });
}
async function ready(url, child) {
  const deadline = Date.now() + 120000;
  while (Date.now() < deadline) {
    if (child.exitCode !== null) throw new Error("T19_MAPPING_COA server exited before readiness");
    try { if ((await fetch(url, { signal: AbortSignal.timeout(2000) })).ok) return; } catch {}
    await delay(350);
  }
  throw new Error("T19_MAPPING_COA readiness timed out");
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
  await mkdir(path.join(root, "work"), { recursive: true }); env.FILE_STORAGE_DIR = await mkdtemp(path.join(root, "work/t19-mapping-coa-smoke-files-"));
  const bootstrapEnv = { ...env, BOOTSTRAP_EMAIL: email("maker"), BOOTSTRAP_NAME: "Synthetic Mapping Review Maker", BOOTSTRAP_FACILITY_ID: facility, BOOTSTRAP_UNIT_ID: unitID }; delete bootstrapEnv.BOOTSTRAP_PASSWORD; delete bootstrapEnv.BOOTSTRAP_PASSWORD_FILE;
  await command("go", ["run", "./cmd/bootstrap"], { commandEnv: bootstrapEnv, cwd: path.join(root, "backend"), input: `${password}\n` });
  const api = launch("go", ["run", "./cmd/api"], path.join(root, "backend")); await ready(`${apiOrigin}/health/ready`, api);
  const web = launch("npm", ["run", "dev", "--workspace", "@aluraya/web", "--", "--hostname", "127.0.0.1", "--port", String(webPort)], root); await ready(`${origin}/health`, web);
  const maker = await login(email("maker")); await call("GET", "finance/accounts", maker, undefined, 403); const makerSecret=await enroll(maker);
  await call("POST", "admin/users", maker, { email: email("checker"), name: "Synthetic Mapping Review Checker", password, role: "admin", facility_id: facility, unit_id: unitID }, 201);
  const checker=await login(email("checker")), checkerSecret=await enroll(checker);
  await call("POST", "admin/users", maker, { email: email("clinician"), name: "Synthetic Clinical User", password, role: "clinician", facility_id: facility, unit_id: unitID }, 201);
  const clinician=await login(email("clinician"));
  pass("fresh isolated database, real proxy, staff accounts and MFA");

  async function createAccount(code, wanted, category="asset", normal_balance="debit") {
    let a=await item("POST","finance/accounts",maker,{code,name:`Synthetic ${code}`,category,normal_balance},201);
    if (wanted !== "draft") a=await item("POST",`finance/accounts/${a.id}/submit`,maker,{version:a.version});
    if (["active","retired"].includes(wanted)) a=await item("POST",`finance/accounts/${a.id}/approve`,checker,{version:a.version});
    if (wanted === "retired") a=await item("POST",`finance/accounts/${a.id}/retire`,maker,{version:a.version,reason:"Synthetic test retirement only"});
    assert.equal(a.status,wanted); return a;
  }
  const active=await createAccount("SYN_ACTIVE", "active");
  const draft=await createAccount("SYN_DRAFT", "draft");
  const submitted=await createAccount("SYN_SUBMITTED", "submitted", "liability", "credit");
  const retired=await createAccount("SYN_RETIRED", "retired", "expense", "debit");
  async function activateMapping(resource, body) {
    let row=await item("POST", resource, maker, body, 201);
    const accounts=await ensureMappingAccounts({ item, call, maker, checker }, row);
    const path=resource+"/"+row.id;
    row=await item("POST", path+"/submit", maker, {version:row.version});
    await call("POST", path+"/return", maker, {version:row.version}, 403);
    row=await item("POST", path+"/return", checker, {version:row.version});
    assert.equal(row.status, "draft");
    row=await item("POST", path+"/submit", maker, {version:row.version});
    row=await item("POST", path+"/approve", checker, {version:row.version});
    assert.equal(row.status, "active");
    for (const account of accounts.values()) {
      await call("POST", "finance/accounts/"+account.id+"/retire", maker, {version:account.version, reason:"Synthetic active mapping dependency"}, 409);
    }
    return row;
  }
  const currentAR=await activateMapping("finance/mappings",{code:"SYN_CURRENT_AR",name:"Synthetic current AR",patient_ar_account:"SYN_PATIENT",payer_ar_account:"SYN_PAYER",unbilled_revenue_account:"SYN_REVENUE"});
  await activateMapping("finance/cash-mappings",{code:"SYN_CURRENT_CASH",name:"Synthetic current cash",cash_account:"SYN_CASH",bank_account:"SYN_BANK",deposit_liability_account:"SYN_DEPOSIT",discount_account:"SYN_DISCOUNT"});
  pass("independent review can return and approve both mappings, all seven active references block retirement");
  const ar=await item("POST","finance/mappings",maker,{code:"SYN_AR_MAPPING",name:"Synthetic AR mapping",patient_ar_account:"syn_active",payer_ar_account:"SYN_SUBMITTED",unbilled_revenue_account:"SYN_MISSING_AR"},201);
  const cash=await item("POST","finance/cash-mappings",maker,{code:"SYN_CASH_MAPPING",name:"Synthetic Cash mapping",cash_account:"SYN_ACTIVE",bank_account:"syn_draft",deposit_liability_account:"SYN_RETIRED",discount_account:"SYN_MISSING_CASH"},201);
  await call("POST",`finance/mappings/${ar.id}/submit`,maker,{version:ar.version},409);
  await call("POST",`finance/cash-mappings/${cash.id}/submit`,maker,{version:cash.version},409);
  const candidate=await createAccount("SYN_CANDIDATE", "active");
  let stale=await item("POST","finance/mappings",maker,{code:"SYN_STALE",name:"Synthetic stale AR",patient_ar_account:candidate.code,payer_ar_account:"SYN_PAYER",unbilled_revenue_account:"SYN_REVENUE"},201);
  stale=await item("POST",`finance/mappings/${stale.id}/submit`,maker,{version:stale.version});
  await item("POST",`finance/accounts/${candidate.id}/retire`,maker,{version:candidate.version,reason:"Synthetic retirement after submission"});
  await call("POST",`finance/mappings/${stale.id}/approve`,checker,{version:stale.version},409);
  assert.equal((await item("GET",`finance/mappings/${currentAR.id}`,maker)).status,"active");
  pass("invalid drafts and stale approvals cannot replace active mappings");
  const arPath=`finance/mappings/${ar.id}/coa-review`,cashPath=`finance/cash-mappings/${cash.id}/coa-review`;
  // A valid synthetic immutable posting intent makes the no-mutation assertion
  // cover historical Finance data without involving a real patient or service.
  const intentID=randomUUID(),sourceID=randomUUID();
  await sql(`INSERT INTO finance.posting_intents(id,facility_id,source_key,source_type,source_id,payload_hash,currency,status,patient_amount,payer_amount,net_amount,total_dr,total_cr,mapping_id,mapping_snapshot,money_snapshot,lines,created_at)
SELECT '${intentID}'::uuid,facility_id,'SYN_INTENT_REVIEW','charge','${sourceID}'::uuid,repeat('a',64),'IDR','native_pending',9,11,20,20,20,id,to_jsonb(m),'{}'::jsonb,'[{"account_code":"SYN_PATIENT","dimension":"patient_ar","dr":"9.0000","cr":"0.0000"},{"account_code":"SYN_PAYER","dimension":"payer_ar","dr":"11.0000","cr":"0.0000"},{"account_code":"SYN_REVENUE","dimension":"unbilled_revenue","dr":"0.0000","cr":"20.0000"}]'::jsonb,now() FROM finance.mappings AS m WHERE id='${currentAR.id}'::uuid;`);
  const snapshot=()=>sql(`SELECT md5(jsonb_build_object(
    'mappings',(SELECT jsonb_agg(to_jsonb(x) ORDER BY x.id) FROM finance.mappings x WHERE facility_id='${facility}'::uuid),
    'cash',(SELECT jsonb_agg(to_jsonb(x) ORDER BY x.id) FROM finance.cash_mappings x WHERE facility_id='${facility}'::uuid),
    'accounts',(SELECT jsonb_agg(to_jsonb(x) ORDER BY x.id) FROM finance.accounts x WHERE facility_id='${facility}'::uuid),
    'history',(SELECT jsonb_agg(to_jsonb(x) ORDER BY x.id) FROM finance.account_history x WHERE facility_id='${facility}'::uuid),
    'intents',(SELECT jsonb_agg(to_jsonb(x) ORDER BY x.id) FROM finance.posting_intents x WHERE facility_id='${facility}'::uuid),
    'settlements',(SELECT jsonb_agg(to_jsonb(x) ORDER BY x.id) FROM finance.settlement_intents x WHERE facility_id='${facility}'::uuid))::text);`);
  const before=(await snapshot()).trim();
  const assertField=(review,field,status,account)=>{
    const row=review.accounts.find(x=>x.field===field); assert.ok(row,`missing field ${field}`);assert.equal(row.match_status,status);
    if(account){assert.equal(row.account?.id,account.id);assert.equal(row.account?.status,status);assert.equal(row.account?.normal_balance,account.normal_balance);}else assert.ok(!row.account);
  };
  const arResult=await call("GET",arPath,maker), cashResult=await call("GET",cashPath,maker);
  assert.equal(arResult.mapping.id,ar.id);assert.equal(arResult.mapping.kind,"ar");assert.equal(arResult.mapping.version,ar.version);assert.equal(arResult.accounts.length,3);
  assertField(arResult,"patient_ar_account","active",active);assertField(arResult,"payer_ar_account","submitted",submitted);assertField(arResult,"unbilled_revenue_account","missing");
  assert.equal(cashResult.mapping.id,cash.id);assert.equal(cashResult.mapping.kind,"cash");assert.equal(cashResult.mapping.version,cash.version);assert.equal(cashResult.accounts.length,4);
  assertField(cashResult,"cash_account","active",active);assertField(cashResult,"bank_account","draft",draft);assertField(cashResult,"deposit_liability_account","retired",retired);assertField(cashResult,"discount_account","missing");
  assert.equal((await snapshot()).trim(),before,"review must not alter mappings, historical intents, accounts, history or settlements");
  pass("AR and cash reviews match codes case-insensitively, expose all account states, and never mutate financial source snapshots");

  expect(await request("GET",arPath),401,"anonymous AR review");
  expect(await request("GET",cashPath),401,"anonymous cash review");
  await call("GET",arPath,clinician,undefined,403);await call("GET",cashPath,clinician,undefined,403);
  const foreignUser = randomUUID(), foreignFacility = randomUUID();
  await sql(`INSERT INTO iam.users(id,email,name,password_hash,role,facility_id,unit_id,active) SELECT '${foreignUser}'::uuid,'${email("foreign")}','Synthetic Foreign Mapping Admin',password_hash,'admin','${foreignFacility}'::uuid,'${randomUUID()}'::uuid,true FROM iam.users WHERE id='${maker.user.id}'::uuid;`);
  const foreign=await login(email("foreign")); await enroll(foreign);
  await call("GET",arPath,foreign,undefined,404);await call("GET",cashPath,foreign,undefined,404);
  let outside=await item("POST","finance/accounts",foreign,{code:"SYN_MISSING_AR",name:"Synthetic Foreign Only",category:"asset",normal_balance:"debit"},201);
  outside=await item("POST",`finance/accounts/${outside.id}/submit`,foreign,{version:outside.version});
  assertField(await call("GET",arPath,maker),"unbilled_revenue_account","missing");
  const randomID=randomUUID();await call("GET",`finance/mappings/${randomID}/coa-review`,maker,undefined,404);await call("GET",`finance/cash-mappings/${randomID}/coa-review`,maker,undefined,404);
  pass("anonymous and clinician reads denied, cross-facility mapping/account references do not leak");

  const readBefore=await call("GET",arPath,maker);
  // Activate a referenced account after an earlier review: re-reading must show
  // the current version/status, without changing the historical intent snapshot.
  const activated=await item("POST",`finance/accounts/${submitted.id}/approve`,checker,{version:submitted.version});
  const readAfter=await call("GET",arPath,maker);
  assertField(readBefore,"payer_ar_account","submitted",submitted);assertField(readAfter,"payer_ar_account","active",activated);
  assert.equal(readAfter.mapping.version,ar.version);
  assert.ok(readAfter.accounts.every(row=>row.issue), "mismatched case, category and missing code need correction");
  const historic=await item("GET",`finance/intents/${intentID}`,maker);
  assert.equal(historic.status,"native_pending");assert.equal(historic.mapping_id,currentAR.id);assert.equal(historic.mapping_snapshot.payer_ar_account,"SYN_PAYER");
  pass("new COA approval is visible only on a fresh read and leaves historical snapshot and pending status intact");

  const auditRows=JSON.parse(await sql(`SELECT coalesce(jsonb_agg(jsonb_build_object('actor',actor_id,'facility',facility_id,'action',action,'object_id',object_id,'details',details)),'[]'::jsonb)::text FROM audit.events WHERE facility_id='${facility}'::uuid AND action='finance.mapping.coa_review.read';`));
  assert.ok(auditRows.some(row=>row.actor===maker.user.id && row.object_id===ar.id));assert.ok(auditRows.some(row=>row.actor===maker.user.id && row.object_id===cash.id));
  assert.ok(!JSON.stringify(auditRows).includes("SYN_MISSING_AR"));
  const failBefore=(await snapshot()).trim();
  await sql(`CREATE FUNCTION audit.synthetic_block_coa_review() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.action='finance.mapping.coa_review.read' THEN RAISE EXCEPTION 'synthetic audit unavailable'; END IF; RETURN NEW; END $$; CREATE TRIGGER synthetic_block_coa_review BEFORE INSERT ON audit.events FOR EACH ROW EXECUTE FUNCTION audit.synthetic_block_coa_review();`);
  try { await call("GET",arPath,maker,undefined,503);await call("GET",cashPath,maker,undefined,503); } finally { await sql("DROP TRIGGER synthetic_block_coa_review ON audit.events; DROP FUNCTION audit.synthetic_block_coa_review();"); }
  assert.equal((await snapshot()).trim(),failBefore);
  pass("successful reviews carry minimal audit and audit failure closes both read paths without data mutation");

  console.log(JSON.stringify({status:"passed",database:databaseName,checks:results.length,synthetic_data_only:true,posting_status:"native_pending",official_coa:false},null,2));
  if (uiReview) {
    try { await unlink(uiDonePath); } catch {}
    await writeFile(uiFixturePath,JSON.stringify({origin,email:email("maker"),password,totp_secret:makerSecret,reviewer_email:email("checker"),reviewer_totp_secret:checkerSecret,database:databaseName,ar_mapping_id:ar.id,cash_mapping_id:cash.id,ar_mapping_code:ar.code,cash_mapping_code:cash.code}),{mode:0o600,flag:"wx"});
    uiFixtureCreated=true; console.log(`UI_REVIEW_READY ${origin}`);
    const deadline=Date.now()+15*60000; let done=false;
    while(Date.now()<deadline){try{await access(uiDonePath);done=true;break;}catch{}await delay(1000);}
    if(!done)throw Error("T19 mapping COA bounded UI handoff timed out");
  }
} catch(error) {
  console.error(error instanceof Error?error.stack:"T19 mapping COA smoke failed");
  console.error(JSON.stringify({status:"failed",database:databaseName,checks:results.length,synthetic_data_only:true}));
  process.exitCode=1;
} finally {
  if(uiFixtureCreated){try{await unlink(uiFixturePath);}catch{}}
  for(const child of children.reverse()){try{process.kill(-child.pid,"SIGTERM");}catch{}}
}
