#!/usr/bin/env node
// T19 COA: real browser-origin Next proxy -> Go -> fresh PostgreSQL database.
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
try { process.loadEnvFile(path.join(root, ".env")); } catch { throw new Error("Create .env with make env before running T19_COA smoke."); }
const runID = `${Date.now()}_${randomBytes(4).toString("hex")}`;
const databaseName = `aluraya_t19_coa_${runID}_test`;
assert.match(databaseName, /^aluraya_t19_coa_[0-9]+_[a-f0-9]+_test$/);
const apiPort = Number(process.env.T19_COA_API_PORT ?? 8097), webPort = Number(process.env.T19_COA_WEB_PORT ?? 3117);
for (const port of [apiPort, webPort]) assert.ok(Number.isInteger(port) && port > 1024 && port < 65536);
assert.notEqual(apiPort, webPort);
const origin = `http://127.0.0.1:${webPort}`, apiOrigin = `http://127.0.0.1:${apiPort}`;
const compose = ["compose", "--env-file", path.join(root, ".env"), "-f", path.join(root, "deploy/compose.yaml")];
const children = [], results = [];
const uiReview = process.argv.includes("--ui-review");
const uiFixturePath = path.join(root, "work/t19_coa-ui-fixture.json"), uiDonePath = path.join(root, "work/t19_coa-ui-done");
let uiFixtureCreated = false;
const password = randomBytes(24).toString("base64url");
const facility = randomUUID(), unitID = randomUUID();
const email = (role) => `t19_coa-${role}-${runID}@example.test`;
function dbURL(value) {
  const url = new URL(value); assert.ok(["localhost", "127.0.0.1"].includes(url.hostname));
  url.pathname = `/${databaseName}`; return url.toString();
}
const env = {
  ...process.env, APP_ENV: "test", APP_VERSION: "t19_coa-smoke", HTTP_ADDR: `127.0.0.1:${apiPort}`,
  DATABASE_URL: dbURL(process.env.DATABASE_URL), MIGRATIONS_DIR: path.join(root, "migrations"),
  TRUSTED_ORIGINS: origin, REQUIRE_ADMIN_MFA: "true", SESSION_TTL: "1h", LOG_LEVEL: "error",
  INTERNAL_API_URL: apiOrigin, NEXT_DIST_DIR: ".next-t19_coa-smoke", PORT: String(webPort),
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
    const server = createServer(); server.once("error", () => reject(new Error(`Port ${port} occupied; choose T19_COA_API_PORT/T19_COA_WEB_PORT`)));
    server.listen(port, "127.0.0.1", () => server.close(resolve));
  });
}
async function ready(url, child) {
  const deadline = Date.now() + 120000;
  while (Date.now() < deadline) {
    if (child.exitCode !== null) throw new Error("T19_COA server exited before readiness");
    try { if ((await fetch(url, { signal: AbortSignal.timeout(2000) })).ok) return; } catch {}
    await delay(350);
  }
  throw new Error("T19_COA readiness timed out");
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
  await mkdir(path.join(root, "work"), { recursive: true }); env.FILE_STORAGE_DIR = await mkdtemp(path.join(root, "work/t19-coa-smoke-files-"));
  const bootstrapEnv = { ...env, BOOTSTRAP_EMAIL: email("maker"), BOOTSTRAP_NAME: "Synthetic COA Maker", BOOTSTRAP_FACILITY_ID: facility, BOOTSTRAP_UNIT_ID: unitID }; delete bootstrapEnv.BOOTSTRAP_PASSWORD; delete bootstrapEnv.BOOTSTRAP_PASSWORD_FILE;
  await command("go", ["run", "./cmd/bootstrap"], { commandEnv: bootstrapEnv, cwd: path.join(root, "backend"), input: `${password}\n` });
  const api = launch("go", ["run", "./cmd/api"], path.join(root, "backend")); await ready(`${apiOrigin}/health/ready`, api);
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

  const input={code:"SYN_COA_CASH",name:"Synthetic Cash Account",category:"asset",normal_balance:"debit"};
  await call("POST", "finance/accounts", maker, {...input, code:"SYN_BAD_CATEGORY",category:"unknown"}, 422);
  await call("POST", "finance/accounts", maker, {...input, code:"SYN_BAD_SIDE",normal_balance:"unknown"}, 422);
  let account=await item("POST", "finance/accounts", maker, input, 201);
  assert.equal(account.status,"draft"); assert.equal(account.category,"asset"); assert.equal(account.normal_balance,"debit");
  await call("POST", "finance/accounts", maker, {...input, code:input.code.toLowerCase()}, 409);
  const concurrentInput={code:"SYN_COA_RACE",name:"Synthetic Concurrent Account",category:"asset",normal_balance:"debit"};
  const concurrent=await Promise.all(Array.from({length:6},(_,index)=>request("POST", "finance/accounts", {session:maker,body:{...concurrentInput,code:index%2?concurrentInput.code.toLowerCase():concurrentInput.code}})));
  assert.equal(concurrent.filter(row=>row.response.status===201).length,1);
  assert.ok(concurrent.every(row=>[201,409].includes(row.response.status)));
  const staleVersion=account.version;
  account=await item("PATCH", `finance/accounts/${account.id}`, maker, {version:account.version,name:"Synthetic Cash Account Revised",category:"asset",normal_balance:"debit"});
  assert.ok(account.version>staleVersion);
  await call("PATCH", `finance/accounts/${account.id}`, maker, {version:staleVersion,name:"Stale Synthetic Cash",category:"asset",normal_balance:"debit"},409);
  await call("POST", `finance/accounts/${account.id}/submit`, maker, {version:staleVersion},409);
  account=await item("POST", `finance/accounts/${account.id}/submit`, maker, {version:account.version}); assert.equal(account.status,"submitted");
  await call("POST", `finance/accounts/${account.id}/return`, checker, {version:staleVersion,reason:"Synthetic reviewer requires correction"},409);
  await call("POST", `finance/accounts/${account.id}/return`, checker, {version:account.version,reason:"short"},422);
  await call("POST", `finance/accounts/${account.id}/return`, maker, {version:account.version,reason:"Synthetic creator cannot review own account"},403);
  const returned=await item("POST", `finance/accounts/${account.id}/return`, checker, {version:account.version,reason:"Synthetic review requests an explicit correction"});
  assert.equal(returned.status,"draft"); assert.equal(returned.submitted_by,null);
  account=await item("PATCH", `finance/accounts/${account.id}`, maker, {version:returned.version,name:"Synthetic Cash Account Corrected",category:"asset",normal_balance:"debit"});
  account=await item("POST", `finance/accounts/${account.id}/submit`, maker, {version:account.version});
  await call("POST", `finance/accounts/${account.id}/approve`, maker, {version:account.version},403);
  account=await item("POST", `finance/accounts/${account.id}/approve`, checker, {version:account.version}); assert.equal(account.status,"active");
  const history=await call("GET", `finance/accounts/${account.id}/history`, maker);
  assert.ok(history.items.some(row=>row.reason==="Synthetic review requests an explicit correction"));
  assert.ok(history.items.some(row=>row.actor_id===checker.user.id && row.version===returned.version));
  await call("PATCH", `finance/accounts/${account.id}`, maker, {version:account.version,name:"Synthetic Tampering",category:"expense",normal_balance:"credit"},409);
  pass("case-insensitive account uniqueness, stale versions, independent review and immutable active classification");

  let contra=await item("POST", "finance/accounts", maker, {code:"SYN_COA_CONTRA",name:"Synthetic Contra Asset",category:"asset",normal_balance:"credit"},201);
  contra=await item("POST", `finance/accounts/${contra.id}/submit`, maker, {version:contra.version});
  contra=await item("POST", `finance/accounts/${contra.id}/approve`, checker, {version:contra.version}); assert.equal(contra.normal_balance,"credit");
  let draft=await item("POST", "finance/accounts", maker, {code:"SYN_COA_DRAFT",name:"Synthetic Draft Revenue",category:"revenue",normal_balance:"credit"},201);
  let staleSQLSucceeded=false;
  try { await sql(`SET ROLE aluraya_runtime; UPDATE finance.accounts SET name='Synthetic Stale SQL' WHERE id='${draft.id}'::uuid;`); staleSQLSucceeded=true; } catch {}
  assert.equal(staleSQLSucceeded,false,"Runtime SQL cannot change a draft without incrementing version");
  let retired=await item("POST", "finance/accounts", maker, {code:"SYN_COA_RETIRED",name:"Synthetic Retired Liability",category:"liability",normal_balance:"credit"},201);
  retired=await item("POST", `finance/accounts/${retired.id}/submit`, maker, {version:retired.version});
  retired=await item("POST", `finance/accounts/${retired.id}/approve`, checker, {version:retired.version});
  await call("POST", `finance/accounts/${retired.id}/retire`, maker, {version:retired.version,reason:"short"},422);
  retired=await item("POST", `finance/accounts/${retired.id}/retire`, maker, {version:retired.version,reason:"Synthetic retirement for historical COA validation"}); assert.equal(retired.status,"retired");
  await call("POST", "finance/accounts", maker, {code:"SYN_COA_RETIRED",name:"Synthetic Reused Account",category:"liability",normal_balance:"credit"},409);
  await call("PATCH", `finance/accounts/${retired.id}`, maker, {version:retired.version,name:"Synthetic Mutation After Retirement",category:"asset",normal_balance:"debit"},409);
  const filtered=await call("GET", "finance/accounts?status=active&limit=1&offset=0", maker); assert.equal(filtered.items.length,1); assert.equal(filtered.items[0].status,"active");
  const query=await call("GET", "finance/accounts?q=SYN_COA_CASH&limit=20&offset=0", maker); assert.ok(query.items.some(row=>row.id===account.id));
  pass("contra balance is supported, retirement preserves code identity, and filtered pagination isolates active accounts");

  const foreignUser = randomUUID(), foreignFacility = randomUUID();
  await sql(`INSERT INTO iam.users(id,email,name,password_hash,role,facility_id,unit_id,active) SELECT '${foreignUser}'::uuid,'${email("foreign")}','Synthetic Foreign COA Admin',password_hash,'admin','${foreignFacility}'::uuid,'${randomUUID()}'::uuid,true FROM iam.users WHERE id='${maker.user.id}'::uuid;`);
  const foreign=await login(email("foreign")); await enroll(foreign);
  await call("GET", `finance/accounts/${account.id}`, foreign, undefined, 404);
  assert.equal((await call("GET", "finance/accounts", foreign)).items.length,0);
  await call("POST", `finance/accounts/${account.id}/retire`, foreign, {version:account.version,reason:"Synthetic cross facility unauthorized action"},404);
  assert.ok(await item("POST", "finance/accounts", foreign, input,201));
  let deleted=false;
  try { await sql(`SET ROLE aluraya_runtime; DELETE FROM finance.accounts WHERE id='${account.id}'::uuid;`); deleted=true; } catch {}
  assert.equal(deleted,false,"Runtime must not delete COA master records");
  let tampered=false;
  try { await sql(`SET ROLE aluraya_runtime; UPDATE finance.accounts SET name='Synthetic Altered',category='expense',normal_balance='credit',version=version+1 WHERE id='${account.id}'::uuid;`); tampered=true; } catch {}
  assert.equal(tampered,false,"Runtime SQL cannot change approved account content");
  const historyID=history.items[0]?.id; assert.ok(historyID);
  let modifiedHistory=false;
  try { await sql(`SET ROLE aluraya_runtime; UPDATE finance.account_history SET reason='Synthetic tampering' WHERE id='${historyID}'::uuid;`); modifiedHistory=true; } catch {}
  assert.equal(modifiedHistory,false,"Runtime SQL cannot modify COA history");
  let deletedHistory=false;
  try { await sql(`SET ROLE aluraya_runtime; DELETE FROM finance.account_history WHERE id='${historyID}'::uuid;`); deletedHistory=true; } catch {}
  assert.equal(deletedHistory,false,"Runtime SQL cannot delete COA history");
  assert.equal((await item("GET", `finance/accounts/${account.id}`, maker)).status,"active");
  pass("facility scope isolates account records and database runtime cannot delete account history");

  await sql(`CREATE FUNCTION audit.synthetic_block_coa_create() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.action='finance.account.created' THEN RAISE EXCEPTION 'synthetic audit unavailable'; END IF; RETURN NEW; END $$; CREATE TRIGGER synthetic_block_coa_create BEFORE INSERT ON audit.events FOR EACH ROW EXECUTE FUNCTION audit.synthetic_block_coa_create();`);
  try {
    await call("POST", "finance/accounts", maker, {code:"SYN_COA_ROLLBACK",name:"Synthetic Audit Rollback",category:"asset",normal_balance:"debit"},503);
    assert.equal((await call("GET", "finance/accounts?q=SYN_COA_ROLLBACK", maker)).items.length,0);
  } finally {
    await sql("DROP TRIGGER synthetic_block_coa_create ON audit.events; DROP FUNCTION audit.synthetic_block_coa_create();");
  }
  const audits=await sql(`SELECT count(*) FROM audit.events WHERE facility_id='${facility}'::uuid AND action='finance.account.created';`);
  assert.ok(Number(audits)>0);
  pass("audit failure rolls back account creation and successful actions remain auditable");

  console.log(JSON.stringify({status:"passed",database:databaseName,checks:results.length,synthetic_data_only:true,posting_status:"native_pending",official_coa:false},null,2));
  if (uiReview) {
    try { await unlink(uiDonePath); } catch {}
    await writeFile(uiFixturePath,JSON.stringify({origin,email:email("maker"),password,totp_secret:makerSecret,reviewer_email:email("checker"),reviewer_totp_secret:checkerSecret,database:databaseName,active_account_id:account.id,active_account_code:account.code,draft_account_id:draft.id}),{mode:0o600,flag:"wx"});
    uiFixtureCreated=true; console.log(`UI_REVIEW_READY ${origin}`);
    const deadline=Date.now()+15*60000; let done=false;
    while(Date.now()<deadline){try{await access(uiDonePath);done=true;break;}catch{}await delay(1000);}
    if(!done)throw Error("T19 COA bounded UI handoff timed out");
  }
} catch(error) {
  console.error(error instanceof Error?error.stack:"T19 COA smoke failed");
  console.error(JSON.stringify({status:"failed",database:databaseName,checks:results.length,synthetic_data_only:true}));
  process.exitCode=1;
} finally {
  if(uiFixtureCreated){try{await unlink(uiFixturePath);}catch{}}
  for(const child of children.reverse()){try{process.kill(-child.pid,"SIGTERM");}catch{}}
}
