#!/usr/bin/env node
import { ensureMappingAccounts } from "./finance-coa-fixture.mjs";
// T19 Period: real browser-origin Next proxy -> Go -> fresh PostgreSQL database.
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
try { process.loadEnvFile(path.join(root, ".env")); } catch { throw new Error("Create .env with make env before running T19_PERIOD smoke."); }
const runID = `${Date.now()}_${randomBytes(4).toString("hex")}`;
const databaseName = `aluraya_t19_period_${runID}_test`;
assert.match(databaseName, /^aluraya_t19_period_[0-9]+_[a-f0-9]+_test$/);
const apiPort = Number(process.env.T19_PERIOD_API_PORT ?? 8098), webPort = Number(process.env.T19_PERIOD_WEB_PORT ?? 3118);
for (const port of [apiPort, webPort]) assert.ok(Number.isInteger(port) && port > 1024 && port < 65536);
assert.notEqual(apiPort, webPort);
const origin = `http://127.0.0.1:${webPort}`, apiOrigin = `http://127.0.0.1:${apiPort}`;
const compose = ["compose", "--env-file", path.join(root, ".env"), "-f", path.join(root, "deploy/compose.yaml")];
const children = [], results = [];
const uiReview = process.argv.includes("--ui-review");
const uiFixturePath = path.join(root, "work/t19_period-ui-fixture.json"), uiDonePath = path.join(root, "work/t19_period-ui-done");
let uiFixtureCreated = false;
const password = randomBytes(24).toString("base64url");
const facility = randomUUID(), unitID = randomUUID();
const email = (role) => `t19_period-${role}-${runID}@example.test`;
function dbURL(value) {
  const url = new URL(value); assert.ok(["localhost", "127.0.0.1"].includes(url.hostname));
  url.pathname = `/${databaseName}`; return url.toString();
}
const env = {
  ...process.env, APP_ENV: "test", APP_VERSION: "t19_period-smoke", HTTP_ADDR: `127.0.0.1:${apiPort}`,
  DATABASE_URL: dbURL(process.env.DATABASE_URL), MIGRATIONS_DIR: path.join(root, "migrations"),
  TRUSTED_ORIGINS: origin, REQUIRE_ADMIN_MFA: "true", SESSION_TTL: "1h", LOG_LEVEL: "error",
  INTERNAL_API_URL: apiOrigin, NEXT_DIST_DIR: `.next-t19_period-smoke-${runID}`, PORT: String(webPort),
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
    const server = createServer(); server.once("error", () => reject(new Error(`Port ${port} occupied; choose T19_PERIOD_API_PORT/T19_PERIOD_WEB_PORT`)));
    server.listen(port, "127.0.0.1", () => server.close(resolve));
  });
}
async function ready(url, child) {
  const deadline = Date.now() + 120000;
  while (Date.now() < deadline) {
    if (child.exitCode !== null) throw new Error("T19_PERIOD server exited before readiness");
    try { if ((await fetch(url, { signal: AbortSignal.timeout(2000) })).ok) return; } catch {}
    await delay(350);
  }
  throw new Error("T19_PERIOD readiness timed out");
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
  await command("go", ["run", "./cmd/migrate"], { commandEnv: {...env, DATABASE_URL:dbURL(process.env.MIGRATOR_DATABASE_URL)}, cwd:path.join(root,"backend") });
  await mkdir(path.join(root,"work"),{recursive:true}); env.FILE_STORAGE_DIR=await mkdtemp(path.join(root,"work/t19-period-smoke-files-"));
  const bootstrapEnv={...env,BOOTSTRAP_EMAIL:email("maker"),BOOTSTRAP_NAME:"Synthetic Period Maker",BOOTSTRAP_FACILITY_ID:facility,BOOTSTRAP_UNIT_ID:unitID}; delete bootstrapEnv.BOOTSTRAP_PASSWORD; delete bootstrapEnv.BOOTSTRAP_PASSWORD_FILE;
  await command("go",["run","./cmd/bootstrap"],{commandEnv:bootstrapEnv,cwd:path.join(root,"backend"),input:`${password}\n`});
  const api=launch("go",["run","./cmd/api"],path.join(root,"backend"));await ready(`${apiOrigin}/health/ready`,api);
  const web=launch("npm",["run","dev","--workspace","@aluraya/web","--","--hostname","127.0.0.1","--port",String(webPort)],root);await ready(`${origin}/health`,web);
  expect(await request("GET","finance/periods"),401,"anonymous periods");
  const maker=await login(email("maker")); await call("GET","finance/periods",maker,undefined,403); const makerSecret=await enroll(maker);
  await call("POST","admin/users",maker,{email:email("checker"),name:"Synthetic Period Reviewer",password,role:"admin",facility_id:facility,unit_id:unitID},201);
  const checker=await login(email("checker")),checkerSecret=await enroll(checker);
  await call("POST","admin/users",maker,{email:email("clinician"),name:"Synthetic Clinical User",password,role:"clinician",facility_id:facility,unit_id:unitID},201);
  const clinician=await login(email("clinician"));
  await call("GET","finance/periods",clinician,undefined,403);
  await call("POST","finance/periods",clinician,{},403);
  expect(await request("POST","finance/periods",{session:maker,csrf:"bad",body:{}}),403,"period CSRF");
  pass("isolated migrations, real proxy, MFA, role and CSRF boundaries");

  const create=async(code,start_date,end_date)=>item("POST","finance/periods",maker,{code,name:"Synthetic "+code,start_date,end_date},201);
  const submit=async(row)=>item("POST",`finance/periods/${row.id}/submit`,maker,{version:row.version});
  const approve=async(row)=>item("POST",`finance/periods/${row.id}/approve`,checker,{version:row.version});
  await call("POST","finance/periods",maker,{code:"SYN_INVALID_DATE",name:"Synthetic Bad Date",start_date:"2026-02-29",end_date:"2026-03-01"},422);
  await call("POST","finance/periods",maker,{code:"SYN_INVERSE",name:"Synthetic Reversed Dates",start_date:"2026-03-03",end_date:"2026-03-02"},422);
  let single=await create("SYN_ONE_DAY","2026-01-01","2026-01-01");assert.equal(single.status,"draft");
  const stale=single.version;
  single=await item("PATCH",`finance/periods/${single.id}`,maker,{version:single.version,name:"Synthetic corrected single-day",start_date:"2026-01-01",end_date:"2026-01-01"});
  await call("POST",`finance/periods/${single.id}/submit`,maker,{version:stale},409);
  single=await submit(single);await call("POST",`finance/periods/${single.id}/approve`,maker,{version:single.version},403);
  await call("POST",`finance/periods/${single.id}/return`,maker,{version:single.version,reason:"Synthetic self review must be forbidden"},403);
  await call("POST",`finance/periods/${single.id}/return`,checker,{version:single.version,reason:"short"},422);
  const returned=await item("POST",`finance/periods/${single.id}/return`,checker,{version:single.version,reason:"Synthetic reviewer requests correction"}); assert.equal(returned.status,"draft");
  single=await item("PATCH",`finance/periods/${single.id}`,maker,{version:returned.version,name:"Synthetic corrected one-day period",start_date:"2026-01-01",end_date:"2026-01-01"});
  single=await submit(single);single=await approve(single);assert.equal(single.status,"open");
  const history=await call("GET",`finance/periods/${single.id}/history`,maker);assert.ok(history.items.some(row=>row.reason==="Synthetic reviewer requests correction"));
  await call("PATCH",`finance/periods/${single.id}`,maker,{version:single.version,name:"Synthetic tampering"},409);
  let adjacent=await create("SYN_ADJACENT","2026-01-02","2026-01-31");adjacent=await submit(adjacent);adjacent=await approve(adjacent);assert.equal(adjacent.status,"open");
  let overlapping=await create("SYN_SHARED_DAY","2025-12-31","2026-01-01");overlapping=await submit(overlapping);
  const overlapResult=await call("POST",`finance/periods/${overlapping.id}/approve`,checker,{version:overlapping.version},409);
  assert.equal(overlapResult.error?.message,"Periode terbuka bertumpang tindih dengan periode lain.");
  assert.ok(!JSON.stringify(overlapResult).includes(single.id));
  assert.ok(!JSON.stringify(overlapResult).includes(single.code));
  pass("single-day and adjacent periods open; shared inclusive day conflicts; independent review, corrections, stale versions and history hold");

  let raceA=await submit(await create("SYN_RACE_A","2026-04-01","2026-04-10"));
  let raceB=await submit(await create("SYN_RACE_B","2026-04-10","2026-04-20"));
  const approvals=await Promise.all([request("POST",`finance/periods/${raceA.id}/approve`,{session:checker,body:{version:raceA.version}}),request("POST",`finance/periods/${raceB.id}/approve`,{session:checker,body:{version:raceB.version}})]);
  assert.equal(approvals.filter(row=>row.response.status===200).length,1);assert.equal(approvals.filter(row=>row.response.status===409).length,1);
  const raceRows=await call("GET","finance/periods?q=SYN_RACE&limit=20&offset=0",maker);assert.equal(raceRows.items.filter(row=>row.status==="open").length,1);
  pass("overlapping period approvals racing on a shared date create at most one open period");

  await call("POST",`finance/periods/${single.id}/cancel`,maker,{version:single.version,reason:"Synthetic creator cannot cancel own period"},403);
  await call("POST",`finance/periods/${single.id}/cancel`,checker,{version:single.version,reason:"short"},422);
  const cancelled=await item("POST",`finance/periods/${single.id}/cancel`,checker,{version:single.version,reason:"Synthetic test cancellation with review"});assert.equal(cancelled.status,"cancelled");
  const cancelledHistory=await call("GET",`finance/periods/${single.id}/history`,maker);assert.ok(cancelledHistory.items.some(row=>row.action==="cancel"&&row.reason==="Synthetic test cancellation with review"));
  await call("POST","finance/periods",maker,{code:"syn_one_day",name:"Synthetic Reused Period",start_date:"2030-01-01",end_date:"2030-01-01"},409);
  let deleted=false;try {await sql(`SET ROLE aluraya_runtime; DELETE FROM finance.periods WHERE id='${single.id}'::uuid;`);deleted=true;}catch{}assert.equal(deleted,false);
  let tampered=false;try {await sql(`SET ROLE aluraya_runtime; UPDATE finance.periods SET start_date='2026-05-01',version=version+1 WHERE id='${adjacent.id}'::uuid;`);tampered=true;}catch{}assert.equal(tampered,false);
  const historyID=cancelledHistory.items[0]?.id;assert.ok(historyID);
  let alteredHistory=false;try {await sql(`SET ROLE aluraya_runtime; UPDATE finance.period_history SET reason='Synthetic tampering' WHERE id='${historyID}'::uuid;`);alteredHistory=true;}catch{}assert.equal(alteredHistory,false);
  let deletedHistory=false;try {await sql(`SET ROLE aluraya_runtime; DELETE FROM finance.period_history WHERE id='${historyID}'::uuid;`);deletedHistory=true;}catch{}assert.equal(deletedHistory,false);
  pass("independent cancellation preserves reserved code and append-only period/history evidence");

  const foreignUser=randomUUID(),foreignFacility=randomUUID();
  await sql(`INSERT INTO iam.users(id,email,name,password_hash,role,facility_id,unit_id,active) SELECT '${foreignUser}'::uuid,'${email("foreign")}','Synthetic Foreign Period Admin',password_hash,'admin','${foreignFacility}'::uuid,'${randomUUID()}'::uuid,true FROM iam.users WHERE id='${maker.user.id}'::uuid;`);
  const foreign=await login(email("foreign"));await enroll(foreign);
  await call("GET",`finance/periods/${adjacent.id}`,foreign,undefined,404);
  assert.equal((await call("GET","finance/periods",foreign)).items.length,0);
  await call("POST",`finance/periods/${adjacent.id}/cancel`,foreign,{version:adjacent.version,reason:"Synthetic cross facility forbidden"},404);
  let foreignPeriod=await item("POST","finance/periods",foreign,{code:"SYN_ADJACENT",name:"Synthetic Other Facility",start_date:"2026-01-02",end_date:"2026-01-31"},201);assert.equal(foreignPeriod.status,"draft");
  pass("period catalog and history remain facility scoped");

  let ar=await item("POST","finance/mappings",maker,{code:"SYN_PERIOD_AR",name:"Synthetic AR mapping",patient_ar_account:"syn_patient",payer_ar_account:"syn_payer",unbilled_revenue_account:"syn_revenue"},201);
  await ensureMappingAccounts({ item, call, maker, checker }, ar);
  ar=await item("POST",`finance/mappings/${ar.id}/submit`,maker,{version:ar.version});ar=await item("POST",`finance/mappings/${ar.id}/approve`,checker,{version:ar.version});
  const intentID=randomUUID(),sourceID=randomUUID();
  await sql(`INSERT INTO finance.posting_intents(id,facility_id,source_key,source_type,source_id,payload_hash,currency,status,patient_amount,payer_amount,net_amount,total_dr,total_cr,mapping_id,mapping_snapshot,money_snapshot,lines,created_at)
SELECT '${intentID}'::uuid,facility_id,'SYN_PERIOD_INTENT','charge','${sourceID}'::uuid,repeat('a',64),'IDR','native_pending',9,11,20,20,20,id,to_jsonb(m),'{}'::jsonb,'[{"account_code":"syn_patient","dimension":"patient_ar","dr":"9.0000","cr":"0.0000"},{"account_code":"syn_payer","dimension":"payer_ar","dr":"11.0000","cr":"0.0000"},{"account_code":"syn_revenue","dimension":"unbilled_revenue","dr":"0.0000","cr":"20.0000"}]'::jsonb,now() FROM finance.mappings AS m WHERE id='${ar.id}'::uuid;`);
  const sourceHash=async()=>String(await sql(`SELECT md5(to_jsonb(i)::text) FROM finance.posting_intents i WHERE id='${intentID}'::uuid;`)).trim();
  const beforeHash=await sourceHash();assert.ok(beforeHash);
  const lastDraft=await create("SYN_UNRELATED_DRAFT","2029-08-01","2029-08-31");
  await call("GET",`finance/periods/${lastDraft.id}`,maker);await call("GET",`finance/periods/${lastDraft.id}/history`,maker);
  const afterHash=await sourceHash();assert.equal(afterHash,beforeHash);
  assert.equal((await item("GET",`finance/intents/${intentID}`,maker)).status,"native_pending");
  pass("period actions leave existing immutable mapping snapshots and pending financial intents untouched");

  await sql(`CREATE FUNCTION audit.synthetic_block_period_create() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.action='finance.period.created' THEN RAISE EXCEPTION 'synthetic audit unavailable'; END IF; RETURN NEW; END $$; CREATE TRIGGER synthetic_block_period_create BEFORE INSERT ON audit.events FOR EACH ROW EXECUTE FUNCTION audit.synthetic_block_period_create();`);
  try {
    await call("POST","finance/periods",maker,{code:"SYN_PERIOD_ROLLBACK",name:"Synthetic Audit Rollback",start_date:"2031-01-01",end_date:"2031-01-31"},503);
    assert.equal((await call("GET","finance/periods?q=SYN_PERIOD_ROLLBACK",maker)).items.length,0);
  } finally { await sql("DROP TRIGGER synthetic_block_period_create ON audit.events; DROP FUNCTION audit.synthetic_block_period_create();"); }
  const audits=await sql(`SELECT count(*) FROM audit.events WHERE facility_id='${facility}'::uuid AND action='finance.period.created';`);assert.ok(Number(audits)>0);
  pass("audit failure rolls back period creation and successful actions remain auditable");

  console.log(JSON.stringify({status:"passed",database:databaseName,checks:results.length,synthetic_data_only:true,posting_status:"native_pending",period_closing:false},null,2));
  if(uiReview){
    try{await unlink(uiDonePath);}catch{}
    await writeFile(uiFixturePath,JSON.stringify({origin,email:email("maker"),password,totp_secret:makerSecret,reviewer_email:email("checker"),reviewer_totp_secret:checkerSecret,database:databaseName,open_period_id:adjacent.id,open_period_code:adjacent.code,draft_period_id:lastDraft.id}),{mode:0o600,flag:"wx"});
    uiFixtureCreated=true;console.log(`UI_REVIEW_READY ${origin}`);
    const deadline=Date.now()+15*60000;let done=false;while(Date.now()<deadline){try{await access(uiDonePath);done=true;break;}catch{}await delay(1000);}if(!done)throw Error("T19 Period bounded UI handoff timed out");
  }
}catch(error){
  console.error(error instanceof Error?error.stack:"T19 Period smoke failed");
  console.error(JSON.stringify({status:"failed",database:databaseName,checks:results.length,synthetic_data_only:true}));process.exitCode=1;
}finally{
  if(uiFixtureCreated){try{await unlink(uiFixturePath);}catch{}}
  for(const child of children.reverse()){try{process.kill(-child.pid,"SIGTERM");}catch{}}
}
