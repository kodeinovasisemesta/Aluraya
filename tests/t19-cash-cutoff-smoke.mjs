#!/usr/bin/env node
// T19 COA: real browser-origin Next proxy -> Go -> fresh PostgreSQL database.
// All users, organization and clinical references are synthetic. No credentials
// are logged, no existing database is reset/deleted, and no external API is used.
import { installLegacyIdentity, removeLegacyIdentity } from "./t19-legacy-identity-fixture.mjs";
import assert from "node:assert/strict";
import { spawn } from "node:child_process";
import { createHmac, randomBytes, randomUUID } from "node:crypto";
import { access, copyFile, mkdir, mkdtemp, readdir, rm, unlink, writeFile } from "node:fs/promises";
import { createServer } from "node:net";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { setTimeout as delay } from "node:timers/promises";

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
try { process.loadEnvFile(path.join(root, ".env")); } catch { throw new Error("Create .env with make env before running T19_CUTOFF smoke."); }
const runID = `${Date.now()}_${randomBytes(4).toString("hex")}`;
const databaseName = `aluraya_t19_cutoff_${runID}_test`;
assert.match(databaseName, /^aluraya_t19_cutoff_[0-9]+_[a-f0-9]+_test$/);
const apiPort = Number(process.env.T19_CUTOFF_API_PORT ?? 8139), webPort = Number(process.env.T19_CUTOFF_WEB_PORT ?? 3159);
for (const port of [apiPort, webPort]) assert.ok(Number.isInteger(port) && port > 1024 && port < 65536);
assert.notEqual(apiPort, webPort);
const origin = `http://127.0.0.1:${webPort}`, apiOrigin = `http://127.0.0.1:${apiPort}`;
const compose = ["compose", "--env-file", path.join(root, ".env"), "-f", path.join(root, "deploy/compose.yaml")];
const children = [], results = [];
const uiReview = process.argv.includes("--ui-review");
const refundUpgrade = true;
const bindingUpgrade = true;
const uiFixturePath = path.join(root, "work/t19_cutoff-ui-fixture.json"), uiDonePath = path.join(root, "work/t19_cutoff-ui-done");
let uiFixtureCreated = false;
let databaseCreated = false;
const password = randomBytes(24).toString("base64url");
const facility = randomUUID(), unitID = randomUUID();
const email = (role) => `t19_cutoff-${role}-${runID}@example.test`;
function dbURL(value) {
  const url = new URL(value); assert.ok(["localhost", "127.0.0.1"].includes(url.hostname));
  url.pathname = `/${databaseName}`; return url.toString();
}
const env = {
  ...process.env, APP_ENV: "test", APP_VERSION: "t19_cutoff-smoke", HTTP_ADDR: `127.0.0.1:${apiPort}`,
  DATABASE_URL: dbURL(process.env.DATABASE_URL), MIGRATIONS_DIR: path.join(root, "migrations"),
  TRUSTED_ORIGINS: origin, REQUIRE_ADMIN_MFA: "true", SESSION_TTL: "1h", LOG_LEVEL: "error",
  INTERNAL_API_URL: apiOrigin, NEXT_DIST_DIR: `.next-t19_cutoff-smoke-${runID}`, PORT: String(webPort),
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
    const server = createServer(); server.once("error", () => reject(new Error(`Port ${port} occupied; choose T19_CUTOFF_API_PORT/T19_CUTOFF_WEB_PORT`)));
    server.listen(port, "127.0.0.1", () => server.close(resolve));
  });
}
async function ready(url, child) {
  const deadline = Date.now() + 120000;
  while (Date.now() < deadline) {
    if (child.exitCode !== null) throw new Error("T19_CUTOFF server exited before readiness");
    try { if ((await fetch(url, { signal: AbortSignal.timeout(2000) })).ok) return; } catch {}
    await delay(350);
  }
  throw new Error("T19_CUTOFF readiness timed out");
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
  await sql(`CREATE DATABASE "${databaseName}";`, "postgres"); databaseCreated=true;
  await sql(`REVOKE ALL ON DATABASE "${databaseName}" FROM PUBLIC;
GRANT CONNECT, CREATE ON DATABASE "${databaseName}" TO aluraya_migrator;
GRANT CONNECT ON DATABASE "${databaseName}" TO aluraya_runtime;
REVOKE CREATE ON SCHEMA public FROM PUBLIC;
REVOKE ALL ON SCHEMA public FROM aluraya_runtime;
CREATE SCHEMA platform AUTHORIZATION aluraya_migrator;
GRANT USAGE ON SCHEMA platform TO aluraya_runtime;
ALTER DEFAULT PRIVILEGES FOR ROLE aluraya_migrator IN SCHEMA platform GRANT SELECT ON TABLES TO aluraya_runtime;
ALTER DEFAULT PRIVILEGES FOR ROLE aluraya_migrator REVOKE EXECUTE ON FUNCTIONS FROM PUBLIC;`);
  await mkdir(path.join(root, "work"), { recursive: true }); env.FILE_STORAGE_DIR = await mkdtemp(path.join(root, "work/t19-cutoff-smoke-files-"));
  const oldMigrations=path.join(env.FILE_STORAGE_DIR,'migrations-73'); await mkdir(oldMigrations);
  for(const file of await readdir(path.join(root,'migrations'))) {const m=file.match(/^(\d+)_.*\.sql$/); if(m && Number(m[1])<=73) await copyFile(path.join(root,'migrations',file),path.join(oldMigrations,file));}
  await command("go", ["run", "./cmd/migrate"], { commandEnv: { ...env, MIGRATIONS_DIR:oldMigrations, DATABASE_URL: dbURL(process.env.MIGRATOR_DATABASE_URL) }, cwd: path.join(root, "backend") });
  assert.equal((await sql('SELECT max(version) FROM platform.schema_migrations;')).trim(),'73');
  await installLegacyIdentity(sql);
  const bootstrapEnv = { ...env, BOOTSTRAP_EMAIL: email("maker"), BOOTSTRAP_NAME: "Synthetic COA Maker", BOOTSTRAP_FACILITY_ID: facility, BOOTSTRAP_UNIT_ID: unitID }; delete bootstrapEnv.BOOTSTRAP_PASSWORD; delete bootstrapEnv.BOOTSTRAP_PASSWORD_FILE;
  await command("go", ["run", "./cmd/bootstrap"], { commandEnv: bootstrapEnv, cwd: path.join(root, "backend"), input: `${password}\n` });
  if(!bindingUpgrade) await removeLegacyIdentity(sql);
  const oldAccount=randomUUID();
  await sql(`INSERT INTO finance.accounts(id,facility_id,code,name,category,normal_balance,status,version,created_by,last_edited_by,created_at,updated_at) SELECT '${oldAccount}'::uuid,'${facility}'::uuid,'SYN_PRE_UPGRADE','Synthetic existing COA','asset','debit','draft',1,id,id,now(),now() FROM iam.users WHERE facility_id='${facility}'::uuid LIMIT 1;`);
  const beforeUpgrade=await sql(`SELECT to_jsonb(a) FROM finance.accounts a WHERE id='${oldAccount}'::uuid;`);
  const usersBefore=await sql('SELECT count(*) FROM iam.users;');
  let cashMigrationDir=path.join(root,'migrations');
  if(bindingUpgrade){const version=76;cashMigrationDir=path.join(env.FILE_STORAGE_DIR,`migrations-${version}`);await mkdir(cashMigrationDir);for(const file of await readdir(path.join(root,'migrations'))){const m=file.match(/^(\d+)_.*\.sql$/);if(m&&Number(m[1])<=version) await copyFile(path.join(root,'migrations',file),path.join(cashMigrationDir,file));}}
  await command("go", ["run", "./cmd/migrate"], { commandEnv: { ...env, MIGRATIONS_DIR:cashMigrationDir, DATABASE_URL: dbURL(process.env.MIGRATOR_DATABASE_URL) }, cwd: path.join(root, "backend") });
  assert.equal(await sql(`SELECT to_jsonb(a) FROM finance.accounts a WHERE id='${oldAccount}'::uuid;`),beforeUpgrade);
  assert.equal(await sql('SELECT count(*) FROM iam.users;'),usersBefore);
  assert.equal((await sql('SELECT count(*) FROM finance.cash_bank_accounts;')).trim(),'0');
  pass('upgrade 73 to 74 retains existing COA and user, creates no cash or bank records');
  const api = launch("go", ["run", "./cmd/api"], path.join(root, "backend")); await ready(apiOrigin + (bindingUpgrade ? "/health/live" : "/health/ready"), api);
  const web = launch("npm", ["run", "dev", "--workspace", "@aluraya/web", "--", "--hostname", "127.0.0.1", "--port", String(webPort)], root); await ready(`${origin}/health`, web);
  expect(await request("GET", "finance/accounts"), 401, "anonymous account catalog");
  const maker = await login(email("maker")); await call("GET", "finance/accounts", maker, undefined, 403); const makerSecret=await enroll(maker);
  await call("POST", "admin/users", maker, { email: email("checker"), name: "Synthetic COA Reviewer", password, role: "admin", facility_id: facility, unit_id: unitID }, 201);
  const checker=await login(email("checker")), checkerSecret=await enroll(checker);
  await call("POST", "admin/users", maker, { email: email("clinician"), name: "Synthetic Clinical User", password, role: "clinician", facility_id: facility, unit_id: unitID }, 201);
  const clinician=await login(email("clinician"));
  await call("GET", "finance/accounts", clinician, undefined, 403);
  await call("POST", "finance/accounts", clinician, {}, 403);
  expect(await request("POST", "finance/accounts", { session: maker, csrf: "bad", body: {} }), 403, "account CSRF");
  pass("isolated migrations, real proxy, MFA, role and CSRF boundaries");

  const base = 'finance/cash-bank-accounts';
  const mkRole = async (label, role, mfa=true) => {
    await call('POST','admin/users',maker,{email:email(label),name:`Synthetic ${label}`,password,role,facility_id:facility,unit_id:unitID},201);
    const session=await login(email(label)); if(mfa) session.test_secret=await enroll(session); return session;
  };
  const fm=await mkRole('finance-maker','finance_maker');
  const fr=await mkRole('finance-reviewer','finance_reviewer');
  const fv=await mkRole('finance-viewer','finance_viewer');
  const noMfa=await mkRole('finance-no-mfa','finance_maker',false);
  const key=()=>randomUUID();
  const initial={code:'SYN_CASH_01',name:'Synthetic cash account',kind:'cash',coa_account_id:randomUUID(),bank_name:'',account_last4:'',opening_amount:'100.0000',opening_date:'2026-01-01',opening_evidence:'Synthetic source document',request_key:key()};
  expect(await request('GET',base),401,'anonymous cash bank');
  await call('GET',base,noMfa,undefined,403);
  await call('GET',base,clinician,undefined,403);
  await call('POST',base,fv,initial,403);
  await call('POST',base,fr,initial,403);
  expect(await request('POST',base,{session:fm,csrf:'bad',body:initial}),403,'cash bank CSRF');
  pass('cash bank MFA, role, and CSRF boundary');
  let coa=await item('POST','finance/accounts',maker,{code:'SYN_CASH_ASSET',name:'Synthetic Cash COA',category:'asset',normal_balance:'debit'},201);
  coa=await item('POST',`finance/accounts/${coa.id}/submit`,maker,{version:coa.version});
  coa=await item('POST',`finance/accounts/${coa.id}/approve`,checker,{version:coa.version});
  let contra=await item('POST','finance/accounts',maker,{code:'SYN_CONTRA',name:'Synthetic Contra',category:'asset',normal_balance:'credit'},201);
  contra=await item('POST',`finance/accounts/${contra.id}/submit`,maker,{version:contra.version});
  contra=await item('POST',`finance/accounts/${contra.id}/approve`,checker,{version:contra.version});
  const payload={...initial,coa_account_id:coa.id};
  const ledgerSnapshot=()=>sql("SELECT jsonb_build_object('entries',(SELECT count(*) FROM finance.native_ledger_entries),'journals',(SELECT count(*) FROM finance.journals),'reversals',(SELECT count(*) FROM finance.native_ledger_reversals),'intents',(SELECT count(*) FROM finance.posting_intents),'settlements',(SELECT count(*) FROM finance.settlement_intents))::text;");
  const beforeLedger=await ledgerSnapshot();
  await call('POST',base,fm,{...payload,request_key:key(),opening_amount:'-1'},422);
  await call('POST',base,fm,{...payload,request_key:key(),opening_amount:'1.00001'},422);
  await call('POST',base,fm,{...payload,request_key:key(),opening_date:'2026-13-99'},422);
  await call('POST',base,fm,{...payload,request_key:key(),kind:'bank',bank_name:'Synthetic Bank',account_last4:'12345'},422);
  const creates=await Promise.all([request('POST',base,{session:fm,body:payload}),request('POST',base,{session:fm,body:payload})]);
  assert.deepEqual(creates.map(x=>x.response.status).sort(),[200,201]);
  let record=creates[0].value.item; assert.equal(record.id,creates[1].value.item.id); assert.equal(record.status,'draft');
  await call('POST',base,fm,{...payload,name:'Changed same key'},409);
  await call('POST',base,fm,{...payload,request_key:key()},409);
  assert.ok((await call('GET',base,fv)).items.some(x=>x.id===record.id));
  pass('validation, exact opening amount and concurrent create replay');
  await call('POST',`${base}/${record.id}/approve`,fm,{version:record.version},403);
  await call('PATCH',`${base}/${record.id}`,fm,{version:record.version+1,name:'Stale'},409);
  record=await item('POST',`${base}/${record.id}/submit`,fm,{version:record.version});
  await call('POST',`${base}/${record.id}/approve`,fm,{version:record.version},403);
  record=await item('POST',`${base}/${record.id}/return`,fr,{version:record.version,reason:'Synthetic correction requested'}); assert.equal(record.status,'draft');
  record=await item('POST',`${base}/${record.id}/submit`,fm,{version:record.version});
  const approvals=await Promise.all([request('POST',`${base}/${record.id}/approve`,{session:fr,body:{version:record.version}}),request('POST',`${base}/${record.id}/approve`,{session:fr,body:{version:record.version}})]);
  assert.deepEqual(approvals.map(x=>x.response.status).sort(),[200,409]);
  record=approvals.find(x=>x.response.status===200).value.item; assert.equal(record.status,'active');
  if(bindingUpgrade){
    assert.equal((await sql('SELECT max(version) FROM platform.schema_migrations;')).trim(),'76');
    const priorCash=await sql(`SELECT to_jsonb(a) FROM finance.cash_bank_accounts a WHERE id='${record.id}'::uuid;`);
    const priorLedger=await ledgerSnapshot();
    await removeLegacyIdentity(sql);
    await command('go',['run','./cmd/migrate'],{commandEnv:{...env,DATABASE_URL:dbURL(process.env.MIGRATOR_DATABASE_URL)},cwd:path.join(root,'backend')});
    await ready(apiOrigin + "/health/ready", api);
    assert.equal((await sql("SELECT count(*) FROM platform.schema_migrations WHERE version=77;")).trim(),"1");
    assert.equal(await sql(`SELECT to_jsonb(a) FROM finance.cash_bank_accounts a WHERE id='${record.id}'::uuid;`),priorCash);
    assert.equal(await ledgerSnapshot(),priorLedger);
    assert.equal((await sql('SELECT count(*) FROM finance.cash_bank_receipt_bindings;')).trim(),'0');
    if(refundUpgrade) assert.equal((await sql('SELECT count(*) FROM finance.cash_bank_refund_bindings;')).trim(),'0'); assert.equal((await sql('SELECT count(*) FROM finance.cash_bank_cutoffs;')).trim(),'0');
    pass('upgrade 76 to 77 retains active cash master and ledger, creates no cutoff');
  }
  const {exerciseCashCutoff}=await import('./t19-cash-cutoff-exercise.mjs');
  await exerciseCashCutoff({call,item,request,expect,sql,base,record,fm,fr,fv,noMfa,clinician,key,pass,ledgerSnapshot});
  await call('PATCH',`${base}/${record.id}`,fm,{version:record.version,name:'Changed active account'},409);
  const history=(await call('GET',`${base}/${record.id}/history`,fv)).items; assert.ok(history.length>=4);
  assert.equal(await ledgerSnapshot(),beforeLedger,'master and opening balance must not post ledger or mutate billing');
  pass('independent review, concurrent approval, immutable activation and no financial posting');
  await call('POST',base,fm,{...payload,code:'SYN_CONTRA_ACCOUNT',coa_account_id:contra.id,request_key:key()},409);
  let retireCoa=await item('POST','finance/accounts',maker,{code:'SYN_RETIRE_COA',name:'Synthetic retire COA',category:'asset',normal_balance:'debit'},201);
  retireCoa=await item('POST',`finance/accounts/${retireCoa.id}/submit`,maker,{version:retireCoa.version});
  retireCoa=await item('POST',`finance/accounts/${retireCoa.id}/approve`,checker,{version:retireCoa.version});
  let stale=await item('POST',base,fm,{...payload,code:'SYN_STALE_COA',coa_account_id:retireCoa.id,request_key:key()},201);
  stale=await item('POST',`${base}/${stale.id}/submit`,fm,{version:stale.version});
  await item('POST',`finance/accounts/${retireCoa.id}/retire`,checker,{version:retireCoa.version,reason:'Synthetic COA deactivation'});
  await call('POST',`${base}/${stale.id}/approve`,fr,{version:stale.version},409);
  pass('COA classification and active status revalidated at review');
  let raceCoa=await item('POST','finance/accounts',maker,{code:'SYN_RACE_COA',name:'Synthetic race COA',category:'asset',normal_balance:'debit'},201);
  raceCoa=await item('POST',`finance/accounts/${raceCoa.id}/submit`,maker,{version:raceCoa.version});
  raceCoa=await item('POST',`finance/accounts/${raceCoa.id}/approve`,checker,{version:raceCoa.version});
  let raceCash=await item('POST',base,fm,{...payload,code:'SYN_RACE_ACCOUNT',coa_account_id:raceCoa.id,request_key:key()},201);
  raceCash=await item('POST',`${base}/${raceCash.id}/submit`,fm,{version:raceCash.version});
  const race=await Promise.all([request('POST',`finance/accounts/${raceCoa.id}/retire`,{session:checker,body:{version:raceCoa.version,reason:'Synthetic concurrent COA retire'}}),request('POST',`${base}/${raceCash.id}/approve`,{session:fr,body:{version:raceCash.version}})]);
  assert.deepEqual(race.map(row => row.response.status).sort(), [200,409]);
  raceCash=await item('GET',`${base}/${raceCash.id}`,fv); assert.equal(raceCash.status,race[1].response.status===200?'active':'submitted');
  pass('concurrent COA retirement and cash account review serialize without an invalid transition');
  let submitCoa=await item('POST','finance/accounts',maker,{code:'SYN_SUBMIT_RACE_COA',name:'Synthetic submit race COA',category:'asset',normal_balance:'debit'},201);
  submitCoa=await item('POST',`finance/accounts/${submitCoa.id}/submit`,maker,{version:submitCoa.version});
  submitCoa=await item('POST',`finance/accounts/${submitCoa.id}/approve`,checker,{version:submitCoa.version});
  let submitCash=await item('POST',base,fm,{...payload,code:'SYN_SUBMIT_RACE',coa_account_id:submitCoa.id,request_key:key()},201);
  const submitRace=await Promise.all([request('POST',`finance/accounts/${submitCoa.id}/retire`,{session:checker,body:{version:submitCoa.version,reason:'Synthetic concurrent COA retire before submission'}}),request('POST',`${base}/${submitCash.id}/submit`,{session:fm,body:{version:submitCash.version}})]);
  assert.equal(submitRace[0].response.status,200); assert.ok([200,409].includes(submitRace[1].response.status));
  submitCash=await item('GET',`${base}/${submitCash.id}`,fv); assert.equal(submitCash.status,submitRace[1].response.status===200?'submitted':'draft');
  if(submitCash.status==='submitted') await call('POST',`${base}/${submitCash.id}/approve`,fr,{version:submitCash.version},409);
  pass('concurrent COA retirement and cash submission revalidate before approval');


  const foreignID=randomUUID(),foreignFacility=randomUUID();
  await sql(`INSERT INTO iam.users(id,email,name,password_hash,role,facility_id,unit_id,active) SELECT '${foreignID}'::uuid,'${email('foreign')}','Synthetic Foreign Admin',password_hash,'admin','${foreignFacility}'::uuid,'${randomUUID()}'::uuid,true FROM iam.users WHERE id='${maker.user.id}'::uuid;`);
  const foreign=await login(email('foreign')); await enroll(foreign);
  await call('GET',`${base}/${record.id}`,foreign,undefined,404);
  await call('GET',`${base}/${record.id}/cutoff`,foreign,undefined,404);
  await call('POST',`${base}/${record.id}/cutoff`,foreign,{request_key:key(),cutoff_at:'2026-01-01T01:00:00+07:00',evidence_ref:'Synthetic cross facility attempt'},404);
  await call('POST',base,foreign,{...payload,code:'SYN_FOREIGN',request_key:key()},422);
  const histories=(await sql(`SELECT count(*) FROM finance.cash_bank_account_history WHERE account_id='${record.id}'::uuid;`)).trim();
  let tampered=false; try{await sql(`SET ROLE aluraya_runtime; UPDATE finance.cash_bank_account_history SET reason='tampered' WHERE account_id='${record.id}'::uuid;`);tampered=true;}catch{} assert.equal(tampered,false);
  assert.equal((await sql(`SELECT count(*) FROM finance.cash_bank_account_history WHERE account_id='${record.id}'::uuid;`)).trim(),histories);
  pass('facility isolation and immutable history');
  const countBefore=(await sql('SELECT count(*) FROM finance.cash_bank_accounts;')).trim();
  await sql("CREATE FUNCTION audit.synthetic_block_cash_bank() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.action='finance.cash_bank_account.created' THEN RAISE EXCEPTION 'synthetic audit unavailable'; END IF; RETURN NEW; END $$; CREATE TRIGGER synthetic_block_cash_bank BEFORE INSERT ON audit.events FOR EACH ROW EXECUTE FUNCTION audit.synthetic_block_cash_bank();");
  try { await call('POST',base,fm,{...payload,code:'SYN_AUDIT_FAILURE',request_key:key()},503); } finally {await sql('DROP TRIGGER synthetic_block_cash_bank ON audit.events; DROP FUNCTION audit.synthetic_block_cash_bank();');}
  assert.equal((await sql('SELECT count(*) FROM finance.cash_bank_accounts;')).trim(),countBefore);
  assert.equal(await ledgerSnapshot(),beforeLedger);
  pass('audit failure rolls back creation without posting');
  let auditCash=await item('POST',base,fm,{...payload,code:'SYN_REVIEW_AUDIT',request_key:key()},201);
  auditCash=await item('POST',`${base}/${auditCash.id}/submit`,fm,{version:auditCash.version});
  const auditHistory=(await call('GET',`${base}/${auditCash.id}/history`,fv)).items.length;
  await sql("CREATE FUNCTION audit.synthetic_block_cash_bank_approve() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.action='finance.cash_bank_account.approve' THEN RAISE EXCEPTION 'synthetic audit unavailable'; END IF; RETURN NEW; END $$; CREATE TRIGGER synthetic_block_cash_bank_approve BEFORE INSERT ON audit.events FOR EACH ROW EXECUTE FUNCTION audit.synthetic_block_cash_bank_approve();");
  try { await call('POST',`${base}/${auditCash.id}/approve`,fr,{version:auditCash.version},503); } finally {await sql('DROP TRIGGER synthetic_block_cash_bank_approve ON audit.events; DROP FUNCTION audit.synthetic_block_cash_bank_approve();');}
  const afterFailedApproval=await item('GET',`${base}/${auditCash.id}`,fv); assert.equal(afterFailedApproval.status,'submitted'); assert.equal(afterFailedApproval.version,auditCash.version);
  assert.equal((await call('GET',`${base}/${auditCash.id}/history`,fv)).items.length,auditHistory); assert.equal(await ledgerSnapshot(),beforeLedger);
  pass('audit failure rolls back review and history');

  console.log(JSON.stringify({status:'passed',checks:results.length,synthetic_data_only:true},null,2));
  if(process.argv.includes('--cutoff-ui')) {
    let uiCash=await item('POST',base,fm,{...payload,code:'SYN_UI_CUTOFF',request_key:key()},201);
    uiCash=await item('POST',`${base}/${uiCash.id}/submit`,fm,{version:uiCash.version});
    uiCash=await item('POST',`${base}/${uiCash.id}/approve`,fr,{version:uiCash.version});
    try { await unlink(uiDonePath); } catch {}
    await writeFile(uiFixturePath, JSON.stringify({origin,email:email('finance-maker'),password,totp_secret:fm.test_secret,reviewer_email:email('finance-reviewer'),reviewer_totp_secret:fr.test_secret,coa_id:coa.id,coa_code:coa.code,account_id:uiCash.id,opening_date:uiCash.opening_date}), {mode:0o600,flag:'wx'});
    uiFixtureCreated=true; console.log('CUTOFF_UI_READY');
    const deadline=Date.now()+15*60000; let done=false;
    while(Date.now()<deadline) { try { await access(uiDonePath); done=true; break; } catch {} await delay(1000); }
    if(!done) throw Error('Cash bank browser handoff timed out');
  }
} catch(error) {
  console.error(error instanceof Error ? error.stack : 'cash bank smoke failed');
  process.exitCode=1;
} finally {
  if(uiFixtureCreated) { try { await unlink(uiFixturePath); } catch {} try { await unlink(uiDonePath); } catch {} }
  for(const child of children.reverse()){try{process.kill(-child.pid,'SIGTERM');}catch{}}
  if(databaseCreated) {
    try { await sql(`SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname='${databaseName}' AND pid<>pg_backend_pid(); DROP DATABASE "${databaseName}";`, 'postgres'); } catch { console.error('Could not clean isolated test database: '+databaseName); process.exitCode=1; }
  }
  if(env.FILE_STORAGE_DIR) { try { await rm(env.FILE_STORAGE_DIR,{recursive:true,force:true}); } catch {} }
  if(env.NEXT_DIST_DIR.startsWith('.next-t19_cutoff-smoke-')) { try { await rm(path.join(root,'apps/web',env.NEXT_DIST_DIR),{recursive:true,force:true}); } catch {} }
}
