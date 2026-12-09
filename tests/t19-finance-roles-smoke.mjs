#!/usr/bin/env node
// Finance role integration: real browser-origin Next proxy -> Go -> fresh PostgreSQL database.
// All users, organization and clinical references are synthetic. No credentials
// are logged, no existing database is reset/deleted, and no external API is used.
import assert from "node:assert/strict";
import { spawn } from "node:child_process";
import { createHmac, randomBytes, randomUUID } from "node:crypto";
import { access, copyFile, mkdir, mkdtemp, readdir, rm, unlink, writeFile } from "node:fs/promises";
import { createServer } from "node:net";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { setTimeout as delay } from "node:timers/promises";

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
try { process.loadEnvFile(path.join(root, ".env")); } catch { throw new Error("Create .env with make env before running T19_FINANCE_ROLES smoke."); }
const runID = `${Date.now()}_${randomBytes(4).toString("hex")}`;
const databaseName = `aluraya_t19_finance_roles_${runID}_test`;
assert.match(databaseName, /^aluraya_t19_finance_roles_[0-9]+_[a-f0-9]+_test$/);
const apiPort = Number(process.env.T19_FINANCE_ROLES_API_PORT ?? 8147), webPort = Number(process.env.T19_FINANCE_ROLES_WEB_PORT ?? 3177);
for (const port of [apiPort, webPort]) assert.ok(Number.isInteger(port) && port > 1024 && port < 65536);
assert.notEqual(apiPort, webPort);
const origin = `http://127.0.0.1:${webPort}`, apiOrigin = `http://127.0.0.1:${apiPort}`;
const compose = ["compose", "--env-file", path.join(root, ".env"), "-f", path.join(root, "deploy/compose.yaml")];
const children = [], results = [];
const uiReview = process.argv.includes("--finance-roles-ui");
const uiFixturePath = path.join(root, "work/t19-finance-roles-ui-fixture.json"), uiDonePath = path.join(root, "work/t19-finance-roles-ui-done");
let uiFixtureCreated = false, databaseCreated = false, testMigrationDir = "";
const password = randomBytes(24).toString("base64url");
const facility = randomUUID(), unitID = randomUUID();
const email = (role) => `t19_finance_roles-${role}-${runID}@example.test`;
function dbURL(value) {
  const url = new URL(value); assert.ok(["localhost", "127.0.0.1"].includes(url.hostname));
  url.pathname = `/${databaseName}`; return url.toString();
}
const env = {
  ...process.env, APP_ENV: "test", APP_VERSION: "t19_finance_roles-smoke", HTTP_ADDR: `127.0.0.1:${apiPort}`,
  DATABASE_URL: dbURL(process.env.DATABASE_URL), MIGRATIONS_DIR: path.join(root, "migrations"),
  TRUSTED_ORIGINS: origin, REQUIRE_ADMIN_MFA: "false", SESSION_TTL: "1h", LOG_LEVEL: "error",
  INTERNAL_API_URL: apiOrigin, NEXT_DIST_DIR: ".next-t19_finance_roles-smoke", PORT: String(webPort),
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
    const server = createServer(); server.once("error", () => reject(new Error(`Port ${port} occupied; choose T19_FINANCE_ROLES_API_PORT/T19_FINANCE_ROLES_WEB_PORT`)));
    server.listen(port, "127.0.0.1", () => server.close(resolve));
  });
}
async function ready(url, child) {
  const deadline = Date.now() + 120000;
  while (Date.now() < deadline) {
    if (child.exitCode !== null) throw new Error("T19_FINANCE_ROLES server exited before readiness");
    try { if ((await fetch(url, { signal: AbortSignal.timeout(2000) })).ok) return; } catch {}
    await delay(350);
  }
  throw new Error("T19_FINANCE_ROLES readiness timed out");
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
async function login(address, recoveryCode = "") {
  const result = await request("POST", "auth/login", { body: { email: address, password, recovery_code: recoveryCode } });
  const value = expect(result, 200, "login");
  const cookie = result.response.headers.getSetCookie().find((value) => value.startsWith("aluraya_session="));
  assert.ok(cookie && /HttpOnly/.test(cookie) && /SameSite=Strict/.test(cookie));
  return { cookie: cookie.split(";")[0], csrf: value.csrf_token, user: value.user, mfa_setup_required: value.mfa_setup_required };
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
  return { secret: setup.secret, recovery: result.recovery_codes[0] };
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
  testMigrationDir = await mkdtemp(path.join(root, "work/t19-finance-roles-migrations-"));
  for (const name of await readdir(path.join(root, "migrations"))) { const match = /^(\d{6})_.*\.sql$/.exec(name); if (match && Number(match[1]) <= 70) await copyFile(path.join(root,"migrations",name),path.join(testMigrationDir,name)); }
  await command("go", ["run", "./cmd/migrate"], { commandEnv: { ...env, MIGRATIONS_DIR: testMigrationDir, DATABASE_URL: dbURL(process.env.MIGRATOR_DATABASE_URL) }, cwd: path.join(root, "backend") });
  assert.equal((await sql("SELECT max(version) FROM platform.schema_migrations;")).trim(),"70");
  env.FILE_STORAGE_DIR = await mkdtemp(path.join(root, "work/t19-finance-roles-files-"));
  const bootstrapEnv = { ...env, BOOTSTRAP_EMAIL: email("admin"), BOOTSTRAP_NAME: "Synthetic Finance Administrator", BOOTSTRAP_FACILITY_ID: facility, BOOTSTRAP_UNIT_ID: unitID }; delete bootstrapEnv.BOOTSTRAP_PASSWORD; delete bootstrapEnv.BOOTSTRAP_PASSWORD_FILE;
  await command("go", ["run", "./cmd/bootstrap"], { commandEnv: bootstrapEnv, cwd: path.join(root, "backend"), input: `${password}\n` });
  const oldSnapshot=await sql(`SELECT md5(to_jsonb(u)::text) FROM iam.users u WHERE email='${email("admin")}';`);
  await command("go", ["run", "./cmd/migrate"], { commandEnv: { ...env, DATABASE_URL: dbURL(process.env.MIGRATOR_DATABASE_URL) }, cwd: path.join(root, "backend") });
  assert.equal((await sql("SELECT max(version) FROM platform.schema_migrations;")).trim(),"71");
  assert.equal(await sql(`SELECT md5(to_jsonb(u)::text) FROM iam.users u WHERE email='${email("admin")}';`),oldSnapshot);
  assert.equal((await sql("SELECT count(*) FROM iam.users;")).trim(),"1");
  pass("migration 70 to 71 preserves existing user and creates no staff");

  const api=launch("go",["run","./cmd/api"],path.join(root,"backend")); await ready(`${apiOrigin}/health/ready`,api);
  const web=launch("npm",["run","dev","--workspace","@aluraya/web","--","--hostname","127.0.0.1","--port",String(webPort)],root); await ready(`${origin}/health`,web);
  const admin=await login(email("admin"));
  await call("POST","admin/users",admin,{email:email("invalid"),name:"Synthetic Invalid Role",password,role:"finance_unapproved",facility_id:facility,unit_id:unitID},422);
  let invalidRoleAccepted=false; try { await sql(`UPDATE iam.users SET role='finance_unapproved' WHERE id='${admin.user.id}'::uuid;`); invalidRoleAccepted=true; } catch {} assert.equal(invalidRoleAccepted,false,"database must reject unapproved role");
  const roleNames=["finance_viewer","finance_maker","finance_reviewer"], staff={}, secrets={};
  for(const role of roleNames) {
    const created=await call("POST","admin/users",admin,{email:email(role),name:`Synthetic ${role}`,password,role,facility_id:facility,unit_id:unitID},201);
    assert.equal(created.user.role,role);
    staff[role]=await login(email(role));
    assert.equal(staff[role].mfa_setup_required,true,`${role} requires MFA even with admin MFA config disabled`);
    await call("GET","finance/gl-owner",staff[role],undefined,403);
    await call("POST","finance/gl-owner",staff[role],{mode:"native",reason:"Synthetic before MFA rejection",evidence_ref:"SYN-MFA"},403);
    secrets[role]=await enroll(staff[role]);
    const me=await call("GET","auth/me",staff[role]);
    assert.equal(me.mfa_setup_required,false); assert.equal(me.permissions.includes("finance.read"),true);
    assert.equal(me.permissions.includes("finance.write"),role==="finance_maker");
    assert.equal(me.permissions.includes("finance.review"),role==="finance_reviewer");
    assert.equal(me.permissions.includes("finance.account.retire"),role==="finance_reviewer");
    assert.equal(me.permissions.includes("finance.post"),false);
    for(const p of ["identity.users.read","billing.read","mpi.read","emr.read","revenue.read","finance.post","finance.reverse"]) assert.equal(me.permissions.includes(p),false,`${role} must not have ${p}`);
    await call("GET","finance/gl-owner",staff[role]);
    await call("GET","finance/accounts",staff[role]);
    await call("GET","finance/periods",staff[role]);
    await call("GET","finance/ledger-reconciliation",staff[role]);
    await call("GET","finance/native-ledger",staff[role]);
    await call("GET","admin/users",staff[role],undefined,403);
    await call("GET","revenue/charges",staff[role],undefined,403);
    await call("GET","revenue/billing/invoices",staff[role],undefined,403);
    await call("POST","mpi/patients/search",staff[role],{},403);
    await call("GET","audit/events",staff[role],undefined,403);
    await call("POST","finance/native-ledger",staff[role],{},405);
  }
  const viewer=staff.finance_viewer, maker=staff.finance_maker, reviewer=staff.finance_reviewer;
  pass("three scoped roles require MFA with admin MFA disabled and deny unrelated modules");

  const ownerInput={mode:"native",reason:"Synthetic native owner policy test",evidence_ref:"SYN-FINANCE-OWNER"};
  await call("POST","finance/gl-owner",viewer,ownerInput,403); await call("POST","finance/gl-owner",reviewer,ownerInput,403);
  let owner=await item("POST","finance/gl-owner",maker,ownerInput,201);
  await call("PATCH","finance/gl-owner",viewer,{version:owner.version,...ownerInput},403);
  await call("POST","finance/gl-owner/submit",reviewer,{version:owner.version},403);
  owner=await item("POST","finance/gl-owner/submit",maker,{version:owner.version});
  await call("POST","finance/gl-owner/approve",maker,{version:owner.version},403);
  await call("POST","finance/gl-owner/approve",viewer,{version:owner.version},403);
  owner=await item("POST","finance/gl-owner/approve",reviewer,{version:owner.version}); assert.equal(owner.status,"approved");
  await call("POST","finance/gl-owner/reopen",maker,{version:owner.version,reason:"Synthetic maker not permitted"},403);
  await call("POST","finance/gl-owner/reopen",reviewer,{version:owner.version,reason:"Synthetic previous reviewer denied"},403);

  const accountInput={code:"T19-FIN",name:"Synthetic Finance Account",category:"asset",normal_balance:"debit"};
  await call("POST","finance/accounts",viewer,accountInput,403); await call("POST","finance/accounts",reviewer,accountInput,403);
  let account=await item("POST","finance/accounts",maker,accountInput,201);
  await call("POST",`finance/accounts/${account.id}/submit`,reviewer,{version:account.version},403);
  account=await item("POST",`finance/accounts/${account.id}/submit`,maker,{version:account.version});
  await call("POST",`finance/accounts/${account.id}/approve`,maker,{version:account.version},403);
  account=await item("POST",`finance/accounts/${account.id}/approve`,reviewer,{version:account.version}); assert.equal(account.status,"active");
  await call("POST",`finance/accounts/${account.id}/retire`,maker,{version:account.version,reason:"Synthetic maker retirement denied"},403);
  await call("POST",`finance/accounts/${account.id}/retire`,viewer,{version:account.version,reason:"Synthetic viewer retirement denied"},403);
  account=await item("POST",`finance/accounts/${account.id}/retire`,reviewer,{version:account.version,reason:"Synthetic reviewer retirement authorized"}); assert.equal(account.status,"retired");
  await call("GET",`finance/accounts/${account.id}`,viewer);
  pass("maker/reviewer lifecycle, read-only viewer, and account retire separation");

  const foreignID=randomUUID(),foreignFacility=randomUUID();
  await sql(`INSERT INTO iam.users(id,email,name,password_hash,role,facility_id,unit_id,active) SELECT '${foreignID}'::uuid,'${email("foreign")}','Synthetic Foreign Finance Viewer',password_hash,'finance_viewer','${foreignFacility}'::uuid,'${randomUUID()}'::uuid,true FROM iam.users WHERE id='${admin.user.id}'::uuid;`);
  const foreign=await login(email("foreign")); assert.equal(foreign.mfa_setup_required,true); await enroll(foreign);
  await call("GET",`finance/accounts/${account.id}`,foreign,undefined,404); assert.equal(await item("GET","finance/gl-owner",foreign),null);
  await sql(`CREATE FUNCTION audit.synthetic_block_finance_roles() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.action='finance.gl_owner.read' THEN RAISE EXCEPTION 'synthetic audit unavailable'; END IF; RETURN NEW; END $$; CREATE TRIGGER synthetic_block_finance_roles BEFORE INSERT ON audit.events FOR EACH ROW EXECUTE FUNCTION audit.synthetic_block_finance_roles();`);
  try { await call("GET","finance/gl-owner",viewer,undefined,503); } finally { await sql("DROP TRIGGER synthetic_block_finance_roles ON audit.events; DROP FUNCTION audit.synthetic_block_finance_roles();"); }
  const events=Number(await sql(`SELECT count(*) FROM audit.events WHERE facility_id='${facility}'::uuid AND actor_id='${maker.user.id}'::uuid AND action LIKE 'finance.%';`)); assert.ok(events>0);
  pass("facility isolation and audit fail-closed");

  const changed=await call("POST","admin/users",admin,{email:email("changed"),name:"Synthetic Role Change",password,role:"viewer",facility_id:facility,unit_id:unitID},201);
  const legacy=await login(email("changed")); await call("GET","finance/gl-owner",legacy,undefined,403);
  await call("PATCH",`admin/users/${changed.user.id}`,admin,{role:"finance_maker"});
  await call("GET","auth/me",legacy,undefined,401);
  const changedMaker=await login(email("changed")); assert.equal(changedMaker.mfa_setup_required,true); await call("GET","finance/gl-owner",changedMaker,undefined,403);
  const changedSecret=await enroll(changedMaker);
  let sameAccount=await item("POST","finance/accounts",changedMaker,{code:"T19-SELF",name:"Synthetic Separation Account",category:"asset",normal_balance:"debit"},201);
  sameAccount=await item("POST",`finance/accounts/${sameAccount.id}/submit`,changedMaker,{version:sameAccount.version});
  await call("PATCH",`admin/users/${changed.user.id}`,admin,{role:"finance_reviewer"});
  await call("GET","auth/me",changedMaker,undefined,401);
  const changedReviewer=await login(email("changed"),changedSecret.recovery); assert.equal(changedReviewer.mfa_setup_required,false);
  await call("POST",`finance/accounts/${sameAccount.id}/approve`,changedReviewer,{version:sameAccount.version},403);
  await call("PATCH",`admin/users/${maker.user.id}`,admin,{role:"finance_viewer"});
  await call("GET","auth/me",maker,undefined,401);
  pass("role changes revoke sessions, require MFA and preserve independent review");

  if(uiReview){
    const uiFacility=randomUUID(), uiUnit=randomUUID(), uiUsers={};
    for(const role of roleNames){const id=randomUUID();await sql(`INSERT INTO iam.users(id,email,name,password_hash,role,facility_id,unit_id,active) SELECT '${id}'::uuid,'${email("ui-"+role)}','Synthetic Finance UI',password_hash,'${role}','${uiFacility}'::uuid,'${uiUnit}'::uuid,true FROM iam.users WHERE id='${admin.user.id}'::uuid;`); const session=await login(email("ui-"+role)); const secret=await enroll(session); uiUsers[role.replace("finance_","")]={email:email("ui-"+role),totp_secret:secret.secret,recovery_code:secret.recovery};}
    const unconfiguredID=randomUUID(); await sql(`INSERT INTO iam.users(id,email,name,password_hash,role,facility_id,unit_id,active) SELECT '${unconfiguredID}'::uuid,'${email("ui-unconfigured")}','Synthetic Finance Unconfigured',password_hash,'finance_viewer','${uiFacility}'::uuid,'${uiUnit}'::uuid,true FROM iam.users WHERE id='${admin.user.id}'::uuid;`);
    await unlink(uiDonePath).catch(()=>{});
    await writeFile(uiFixturePath,JSON.stringify({origin,password,...uiUsers,unconfigured:{email:email("ui-unconfigured")}}),{mode:0o600,flag:"wx"});uiFixtureCreated=true;console.log(`FINANCE_ROLES_UI_READY ${origin}`);
    const deadline=Date.now()+15*60000;let done=false;while(Date.now()<deadline){try{await access(uiDonePath);done=true;break;}catch{}await delay(300);}if(!done)throw Error("Finance roles UI handoff timed out");
  }
  console.log(JSON.stringify({status:"passed",database:databaseName,checks:results.length,synthetic_data_only:true},null,2));
} catch(error) {
  console.error(error instanceof Error?error.stack:"Finance role smoke failed"); process.exitCode=1;
} finally {
  if(uiFixtureCreated){await unlink(uiFixturePath).catch(()=>{});await unlink(uiDonePath).catch(()=>{});}
  for(const child of children.reverse()){try{process.kill(-child.pid,"SIGTERM");}catch{}}
  if(databaseCreated){try{await sql(`DROP DATABASE "${databaseName}" WITH (FORCE);`,"postgres");}catch{console.error("Could not remove this run's disposable test database",databaseName);process.exitCode=1;}}
  if(testMigrationDir)await rm(testMigrationDir,{recursive:true,force:true}).catch(()=>{});
  if(env.FILE_STORAGE_DIR)await rm(env.FILE_STORAGE_DIR,{recursive:true,force:true}).catch(()=>{});
}
