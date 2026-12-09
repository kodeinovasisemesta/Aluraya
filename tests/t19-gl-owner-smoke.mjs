#!/usr/bin/env node
// T19 GL owner: real browser-origin Next proxy -> Go -> fresh PostgreSQL database.
// All users, organization and clinical references are synthetic. No credentials
// are logged, no existing database is reset/deleted, and no external API is used.
import assert from "node:assert/strict";
import { exerciseGLOwnerGuard } from "./t19-gl-owner-guard-exercise.mjs";
import { spawn } from "node:child_process";
import { createHmac, randomBytes, randomUUID } from "node:crypto";
import { access, copyFile, mkdir, mkdtemp, readdir, rm, unlink, writeFile } from "node:fs/promises";
import { createServer } from "node:net";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { setTimeout as delay } from "node:timers/promises";

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
try { process.loadEnvFile(path.join(root, ".env")); } catch { throw new Error("Create .env with make env before running T19_GL_OWNER smoke."); }
const runID = `${Date.now()}_${randomBytes(4).toString("hex")}`;
const databaseName = `aluraya_t19_gl_owner_${runID}_test`;
assert.match(databaseName, /^aluraya_t19_gl_owner_[0-9]+_[a-f0-9]+_test$/);
const apiPort = Number(process.env.T19_GL_OWNER_API_PORT ?? 8097), webPort = Number(process.env.T19_GL_OWNER_WEB_PORT ?? 3117);
for (const port of [apiPort, webPort]) assert.ok(Number.isInteger(port) && port > 1024 && port < 65536);
assert.notEqual(apiPort, webPort);
const origin = `http://127.0.0.1:${webPort}`, apiOrigin = `http://127.0.0.1:${apiPort}`;
const compose = ["compose", "--env-file", path.join(root, ".env"), "-f", path.join(root, "deploy/compose.yaml")];
const children = [], results = [];
const uiReview = process.argv.includes("--ui-review");
const uiFixturePath = path.join(root, "work/t19_gl_owner-ui-fixture.json"), uiDonePath = path.join(root, "work/t19_gl_owner-ui-done");
const bindRequestPath = path.join(root, "work/t19_gl_owner-ui-bind-request"), bindDonePath = path.join(root, "work/t19_gl_owner-ui-bind-done");
let uiFixtureCreated = false, databaseCreated = false, testMigrationDir = "";
const password = randomBytes(24).toString("base64url");
const facility = randomUUID(), unitID = randomUUID();
const email = (role) => `t19_gl_owner-${role}-${runID}@example.test`;
function dbURL(value) {
  const url = new URL(value); assert.ok(["localhost", "127.0.0.1"].includes(url.hostname));
  url.pathname = `/${databaseName}`; return url.toString();
}
const env = {
  ...process.env, APP_ENV: "test", APP_VERSION: "t19_gl_owner-smoke", HTTP_ADDR: `127.0.0.1:${apiPort}`,
  DATABASE_URL: dbURL(process.env.DATABASE_URL), MIGRATIONS_DIR: path.join(root, "migrations"),
  TRUSTED_ORIGINS: origin, REQUIRE_ADMIN_MFA: "true", SESSION_TTL: "1h", LOG_LEVEL: "error",
  INTERNAL_API_URL: apiOrigin, NEXT_DIST_DIR: ".next-t19_gl_owner-smoke", PORT: String(webPort),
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
    const server = createServer(); server.once("error", () => reject(new Error(`Port ${port} occupied; choose T19_GL_OWNER_API_PORT/T19_GL_OWNER_WEB_PORT`)));
    server.listen(port, "127.0.0.1", () => server.close(resolve));
  });
}
async function ready(url, child) {
  const deadline = Date.now() + 120000;
  while (Date.now() < deadline) {
    if (child.exitCode !== null) throw new Error("T19_GL_OWNER server exited before readiness");
    try { if ((await fetch(url, { signal: AbortSignal.timeout(2000) })).ok) return; } catch {}
    await delay(350);
  }
  throw new Error("T19_GL_OWNER readiness timed out");
}
async function request(method, route, { session, body, csrf, key, originValue = origin } = {}) {
  const headers = new Headers({ Origin: originValue });
  if (session) { headers.set("Cookie", session.cookie); headers.set("X-CSRF-Token", csrf ?? session.csrf); }
  if (key) headers.set("Idempotency-Key", key);
  if (body !== undefined) headers.set("Content-Type", "application/json");
  const response = await fetch(`${origin}/api/backend/${route}`, { method, headers, body: body === undefined ? undefined : JSON.stringify(body), redirect: "manual", signal: AbortSignal.timeout(180000) });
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
  await sql(`CREATE DATABASE "${databaseName}";`, "postgres"); databaseCreated = true;
  await sql(`REVOKE ALL ON DATABASE "${databaseName}" FROM PUBLIC;
GRANT CONNECT, CREATE ON DATABASE "${databaseName}" TO aluraya_migrator;
GRANT CONNECT ON DATABASE "${databaseName}" TO aluraya_runtime;
REVOKE CREATE ON SCHEMA public FROM PUBLIC;
REVOKE ALL ON SCHEMA public FROM aluraya_runtime;
CREATE SCHEMA platform AUTHORIZATION aluraya_migrator;
GRANT USAGE ON SCHEMA platform TO aluraya_runtime;
ALTER DEFAULT PRIVILEGES FOR ROLE aluraya_migrator IN SCHEMA platform GRANT SELECT ON TABLES TO aluraya_runtime;
ALTER DEFAULT PRIVILEGES FOR ROLE aluraya_migrator REVOKE EXECUTE ON FUNCTIONS FROM PUBLIC;`);
  await mkdir(path.join(root, "work"), { recursive: true });
  testMigrationDir = await mkdtemp(path.join(root, "work/t19-gl-owner-migrations-"));
  for (const name of await readdir(path.join(root, "migrations"))) { const match = /^(\d{6})_.*\.sql$/.exec(name); if (match && Number(match[1]) <= 64) await copyFile(path.join(root,"migrations",name),path.join(testMigrationDir,name)); }
  await command("go", ["run", "./cmd/migrate"], { commandEnv: { ...env, MIGRATIONS_DIR: testMigrationDir, DATABASE_URL: dbURL(process.env.MIGRATOR_DATABASE_URL) }, cwd: path.join(root, "backend") });
  assert.equal((await sql("SELECT max(version) FROM platform.schema_migrations;")).trim(),"64");
  await mkdir(path.join(root, "work"), { recursive: true }); env.FILE_STORAGE_DIR = await mkdtemp(path.join(root, "work/t19-gl-owner-smoke-files-"));
  const bootstrapEnv = { ...env, BOOTSTRAP_EMAIL: email("maker"), BOOTSTRAP_NAME: "Synthetic COA Maker", BOOTSTRAP_FACILITY_ID: facility, BOOTSTRAP_UNIT_ID: unitID }; delete bootstrapEnv.BOOTSTRAP_PASSWORD; delete bootstrapEnv.BOOTSTRAP_PASSWORD_FILE;
  await command("go", ["run", "./cmd/bootstrap"], { commandEnv: bootstrapEnv, cwd: path.join(root, "backend"), input: `${password}\n` });
  const existingUserSnapshot=await sql(`SELECT jsonb_build_object('id',id,'email',email,'role',role,'facility_id',facility_id,'active',active) FROM iam.users WHERE email='${email("maker")}';`);
  const upgradeOwnerID = randomUUID(), upgradeFacilityID = randomUUID();
  await sql(`INSERT INTO finance.gl_owner_decisions(id,facility_id,mode,reason,evidence_ref,status,version,created_by,last_edited_by,created_at,updated_at) SELECT '${upgradeOwnerID}'::uuid,'${upgradeFacilityID}'::uuid,'native','Synthetic previously approved upgrade owner','SYN-UPGRADE','draft',1,id,id,now(),now() FROM iam.users WHERE email='${email("maker")}';`);
  const upgradeSnapshot = await sql(`SELECT to_jsonb(o) FROM finance.gl_owner_decisions o WHERE id='${upgradeOwnerID}'::uuid;`);
  await command("go", ["run", "./cmd/migrate"], { commandEnv: { ...env, DATABASE_URL: dbURL(process.env.MIGRATOR_DATABASE_URL) }, cwd: path.join(root, "backend") });
  assert.equal((await sql("SELECT count(*) FROM platform.schema_migrations WHERE version=65;")).trim(),"1");
  assert.equal(await sql(`SELECT to_jsonb(o) FROM finance.gl_owner_decisions o WHERE id='${upgradeOwnerID}'::uuid;`),upgradeSnapshot,"migration must preserve existing owner decision");
  assert.equal(await sql(`SELECT jsonb_build_object('id',id,'email',email,'role',role,'facility_id',facility_id,'active',active) FROM iam.users WHERE email='${email("maker")}';`),existingUserSnapshot,"migration must preserve existing users");
  assert.equal((await sql("SELECT count(*) FROM finance.gl_owner_decisions;")).trim(),"1");
  assert.equal((await sql("SELECT count(*) FROM finance.gl_owner_bindings;")).trim(),"0");
  pass("migration 64 to 65 preserves existing decisions and creates no bindings");
  const api = launch("go", ["run", "./cmd/api"], path.join(root, "backend")); await ready(`${apiOrigin}/health/ready`, api);
  const web = launch("npm", ["run", "dev", "--workspace", "@aluraya/web", "--", "--hostname", "127.0.0.1", "--port", String(webPort)], root); await ready(`${origin}/health`, web);
  console.log("Synthetic servers ready, beginning GL owner checks");
  const route="finance/gl-owner";
  expect(await request("GET",route),401,"anonymous");
  console.log("Checking anonymous boundary and login");
  const maker=await login(email("maker"));
  await call("GET",route,maker,undefined,403);
  const makerSecret=await enroll(maker); console.log("Admin MFA confirmed");
  await call("POST","admin/users",maker,{email:email("checker"),name:"Synthetic GL Reviewer",password,role:"admin",facility_id:facility,unit_id:unitID},201);
  const checker=await login(email("checker")); const checkerSecret=await enroll(checker);
  await call("POST","admin/users",maker,{email:email("clinician"),name:"Synthetic Clinical User",password,role:"clinician",facility_id:facility,unit_id:unitID},201);
  const clinician=await login(email("clinician"));
  await call("GET",route,clinician,undefined,403);
  await call("POST",route,clinician,{},403);
  expect(await request("POST",route,{session:maker,csrf:"bad",body:{}}),403,"CSRF");
  assert.equal(await item("GET",route,maker),null);
  assert.deepEqual((await call("GET",`${route}/history`,maker)).items,[]);
  await call("POST",route,maker,{mode:"invalid",reason:"Synthetic invalid owner mode",evidence_ref:"TEST-INVALID"},422);
  await call("POST",route,maker,{mode:"native",reason:"too short",evidence_ref:"TEST-INVALID"},422);
  const candidate={mode:"native",reason:"Synthetic decision to use native ledger",evidence_ref:"SYN-GL-OWNER"};
  const attempts=await Promise.all(Array.from({length:5},()=>request("POST",route,{session:maker,body:candidate})));
  assert.equal(attempts.filter(x=>x.response.status===201).length,1);
  assert.ok(attempts.every(x=>[201,409].includes(x.response.status)));
  let owner=await item("GET",route,maker); assert.equal(owner.status,"draft"); assert.equal(owner.mode,"native");
  assert.equal(owner.created_by,maker.user.id);
  const originalVersion=owner.version;
  owner=await item("PATCH",route,maker,{version:owner.version,mode:"erp",reason:"Synthetic decision to delegate ledger",evidence_ref:"SYN-ERP"});
  assert.equal(owner.mode,"erp"); assert.ok(owner.version>originalVersion);
  await call("PATCH",route,maker,{version:originalVersion,...candidate},409);
  await call("POST",`${route}/submit`,maker,{version:originalVersion},409);
  owner=await item("POST",`${route}/submit`,maker,{version:owner.version}); assert.equal(owner.status,"submitted");
  await call("POST",`${route}/approve`,maker,{version:owner.version},403);
  await call("POST",`${route}/return`,maker,{version:owner.version,reason:"Synthetic maker cannot review own decision"},403);
  await call("POST",`${route}/return`,checker,{version:owner.version,reason:"short"},422);
  owner=await item("POST",`${route}/return`,checker,{version:owner.version,reason:"Synthetic review requests explicit native owner"}); assert.equal(owner.status,"draft");
  owner=await item("PATCH",route,maker,{version:owner.version,...candidate});
  owner=await item("POST",`${route}/submit`,maker,{version:owner.version});
  const race=await Promise.all(Array.from({length:2},()=>request("POST",`${route}/approve`,{session:checker,body:{version:owner.version}})));
  assert.equal(race.filter(x=>x.response.status===200).length,1);
  assert.ok(race.every(x=>[200,409].includes(x.response.status)));
  owner=await item("GET",route,maker); assert.equal(owner.status,"approved"); assert.equal(owner.mode,"native"); assert.equal(owner.reviewed_by,checker.user.id);
  await call("PATCH",route,maker,{version:owner.version,...candidate},409);
  await call("POST",`${route}/reopen`,checker,{version:owner.version,reason:"Synthetic approving reviewer cannot reopen"},403);
  await call("POST",`${route}/reopen`,clinician,{version:owner.version,reason:"Synthetic role cannot reopen"},403);
  await call("POST",`${route}/reopen`,maker,{version:owner.version,reason:"short"},422);
  const approvedVersion=owner.version;
  const reopenRace=await Promise.all(Array.from({length:2},()=>request("POST",`${route}/reopen`,{session:maker,body:{version:owner.version,reason:"Synthetic change requires review"}})));
  assert.equal(reopenRace.filter(x=>x.response.status===200).length,1); assert.ok(reopenRace.every(x=>[200,409].includes(x.response.status)));
  owner=await item("GET",route,maker); assert.equal(owner.status,"draft");
  await call("POST",`${route}/reopen`,maker,{version:approvedVersion,reason:"Synthetic stale request rejected"},409);
  const history=await call("GET",`${route}/history`,maker);
  for(const action of ["created","updated","submit","return","approve","reopen"]) assert.ok(history.items.some(h=>h.action===action),`missing ${action}`);
  assert.ok(history.items.some(h=>h.action==="reopen" && h.reason==="Synthetic change requires review" && h.actor_id===maker.user.id));
  pass("empty default, unique concurrent create, native/ERP, stale versions, maker-checker and controlled reopen");

  const foreignUser=randomUUID(),foreignFacility=randomUUID();
  await sql(`INSERT INTO iam.users(id,email,name,password_hash,role,facility_id,unit_id,active) SELECT '${foreignUser}'::uuid,'${email("foreign")}','Synthetic Foreign GL Admin',password_hash,'admin','${foreignFacility}'::uuid,'${randomUUID()}'::uuid,true FROM iam.users WHERE id='${maker.user.id}'::uuid;`);
  const foreign=await login(email("foreign")); await enroll(foreign);
  assert.equal(await item("GET",route,foreign),null);
  assert.deepEqual((await call("GET",`${route}/history`,foreign)).items,[]);
  const foreignDecision=await item("POST",route,foreign,{mode:"erp",reason:"Synthetic separate foreign ERP decision",evidence_ref:"SYN-FOREIGN"},201);
  assert.equal(foreignDecision.facility_id,foreignFacility); assert.notEqual(foreignDecision.id,owner.id);
  let deleted=false; try { await sql(`SET ROLE aluraya_runtime; DELETE FROM finance.gl_owner_decisions WHERE id='${owner.id}'::uuid;`); deleted=true; } catch {} assert.equal(deleted,false,"cannot delete owner decision");
  let modifiedHistory=false; try { await sql(`SET ROLE aluraya_runtime; UPDATE finance.gl_owner_history SET reason='Synthetic history altered' WHERE owner_id='${owner.id}'::uuid;`); modifiedHistory=true; } catch {} assert.equal(modifiedHistory,false,"cannot rewrite owner history");
  let invalidSQL=false; try { await sql(`SET ROLE aluraya_runtime; UPDATE finance.gl_owner_decisions SET mode='erp' WHERE id='${owner.id}'::uuid;`); invalidSQL=true; } catch {} assert.equal(invalidSQL,false,"cannot mutate without version");
  pass("facility isolation and database integrity preserve decision and history");

  await sql(`CREATE FUNCTION audit.synthetic_block_gl_owner() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.action IN ('finance.gl_owner.updated','finance.gl_owner.read','finance.gl_owner.history.read') THEN RAISE EXCEPTION 'synthetic audit unavailable'; END IF; RETURN NEW; END $$; CREATE TRIGGER synthetic_block_gl_owner BEFORE INSERT ON audit.events FOR EACH ROW EXECUTE FUNCTION audit.synthetic_block_gl_owner();`);
  try {
    await call("PATCH",route,maker,{version:owner.version,mode:"erp",reason:"Synthetic audit rollback change",evidence_ref:"SYN-ROLLBACK"},503);
    await call("GET",route,maker,undefined,503);
    await call("GET",`${route}/history`,maker,undefined,503);
  } finally { await sql("DROP TRIGGER synthetic_block_gl_owner ON audit.events; DROP FUNCTION audit.synthetic_block_gl_owner();"); }
  const after=await item("GET",route,maker); assert.equal(after.version,owner.version); assert.equal(after.mode,owner.mode);
  const audits=Number(await sql(`SELECT count(*) FROM audit.events WHERE facility_id='${facility}'::uuid AND action LIKE 'finance.gl_owner.%';`)); assert.ok(audits>0);
  pass("audit failure rolls back mutation and successful actions are auditable");

  await exerciseGLOwnerGuard({call,item,request,expect,sql,maker,checker,clinician,facility,owner,randomUUID,email,login,enroll,pass,delay});

  if(uiReview){
    const uiFacility=randomUUID(),uiMakerID=randomUUID(),uiCheckerID=randomUUID(),uiUnit=randomUUID();
    await sql(`INSERT INTO iam.users(id,email,name,password_hash,role,facility_id,unit_id,active) SELECT '${uiMakerID}'::uuid,'${email("ui-maker")}','Synthetic GL UI Maker',password_hash,'admin','${uiFacility}'::uuid,'${uiUnit}'::uuid,true FROM iam.users WHERE id='${maker.user.id}'::uuid; INSERT INTO iam.users(id,email,name,password_hash,role,facility_id,unit_id,active) SELECT '${uiCheckerID}'::uuid,'${email("ui-checker")}','Synthetic GL UI Reviewer',password_hash,'admin','${uiFacility}'::uuid,'${uiUnit}'::uuid,true FROM iam.users WHERE id='${maker.user.id}'::uuid;`);
    const uiMaker=await login(email("ui-maker")),uiMakerSecret=await enroll(uiMaker),uiChecker=await login(email("ui-checker")),uiCheckerSecret=await enroll(uiChecker);
    await unlink(uiDonePath).catch(()=>{}); await unlink(bindRequestPath).catch(()=>{}); await unlink(bindDonePath).catch(()=>{});
    await writeFile(uiFixturePath,JSON.stringify({origin,email:email("ui-maker"),password,totp_secret:uiMakerSecret,reviewer_email:email("ui-checker"),reviewer_totp_secret:uiCheckerSecret,locked_email:email("maker"),locked_totp_secret:makerSecret,database:databaseName}),{mode:0o600,flag:"wx"});
    uiFixtureCreated=true; console.log(`GL_OWNER_UI_READY ${origin}`);
    const deadline=Date.now()+15*60000; let done=false, injected=false; while(Date.now()<deadline){
      try { await access(uiDonePath); done=true; break; } catch {}
      if(!injected){ try { await access(bindRequestPath); await sql(`SET ROLE aluraya_migrator; INSERT INTO finance.gl_owner_bindings(id,facility_id,owner_id,owner_version,mode,binding_kind,source_kind,source_id,created_at) SELECT '${randomUUID()}'::uuid,facility_id,id,version,mode,CASE mode WHEN 'native' THEN 'native_posting' ELSE 'erp_delivery' END,'synthetic.ui','${randomUUID()}'::uuid,now() FROM finance.gl_owner_decisions WHERE facility_id='${uiFacility}'::uuid AND status='approved';`); assert.equal(Number(await sql(`SELECT count(*) FROM finance.gl_owner_bindings WHERE facility_id='${uiFacility}'::uuid;`)),1); await writeFile(bindDonePath,"ok\n",{mode:0o600}); injected=true; } catch(error) { if (error?.code !== "ENOENT") throw error; } }
      await delay(300);
    } if(!done)throw Error("GL owner UI handoff timed out");
  }
  console.log(JSON.stringify({status:"passed",database:databaseName,checks:results.length,synthetic_data_only:true},null,2));
} catch(error) {
  console.error(error instanceof Error?error.stack:"T19 GL owner smoke failed");
  console.error(JSON.stringify({status:"failed",database:databaseName,checks:results.length,synthetic_data_only:true})); process.exitCode=1;
} finally {
  if(uiFixtureCreated) { await unlink(uiFixturePath).catch(()=>{}); await unlink(uiDonePath).catch(()=>{}); await unlink(bindRequestPath).catch(()=>{}); await unlink(bindDonePath).catch(()=>{}); }
  for(const child of children.reverse()){try{process.kill(-child.pid,"SIGTERM");}catch{}}
  if(databaseCreated) { try { await sql(`DROP DATABASE "${databaseName}" WITH (FORCE);`,"postgres"); } catch { console.error("Could not remove this run's disposable test database:",databaseName); process.exitCode=1; } }
  if(testMigrationDir) await rm(testMigrationDir,{recursive:true,force:true}).catch(()=>{});
  if(env.FILE_STORAGE_DIR) await rm(env.FILE_STORAGE_DIR,{recursive:true,force:true}).catch(()=>{});
}
