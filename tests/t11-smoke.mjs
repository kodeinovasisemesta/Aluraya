#!/usr/bin/env node
import { ensureMappingAccounts } from "./finance-coa-fixture.mjs";
// T11: real browser-origin Next proxy -> Go -> fresh PostgreSQL database.
// All users, organization and clinical references are synthetic. No credentials
// are logged, no existing database is reset/deleted, and no external API is used.
import { installLegacyIdentity, removeLegacyIdentity } from "./t19-legacy-identity-fixture.mjs";
import assert from "node:assert/strict";
import { spawn } from "node:child_process";
import { createHmac, randomBytes, randomUUID } from "node:crypto";
import { access, copyFile, mkdir, mkdtemp, readdir, rm, unlink, writeFile } from "node:fs/promises";
import { createServer } from "node:net";
import { createServer as createHTTPServer } from "node:http";
import path from "node:path";
import os from "node:os";
import { fileURLToPath } from "node:url";
import { setTimeout as delay } from "node:timers/promises";

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
// T12 reuses this established clinical/financial scenario on a fresh isolated
// database. Its coordinator owns release gates, workload and recovery evidence.
const pilotReview = process.argv.includes("--pilot-review");
const adtReview = process.argv.includes("--adt-review");
const careReview = process.argv.includes("--care-review");
const precheckReview = process.argv.includes("--precheck-review");
const returnCandidatesReview = process.argv.includes("--return-candidates-review");
const returnCandidatesUI = process.argv.includes("--return-candidates-ui");
const returnWorklistReview = process.argv.includes("--return-worklist-review");
const returnWorklistUI = process.argv.includes("--return-worklist-ui");
const billingViewerReview = process.argv.includes("--billing-viewer-review");
const billingViewerUI = process.argv.includes("--billing-viewer-ui");
const returnRolesReview = process.argv.includes("--return-roles-review") || process.argv.includes("--return-roles-ui");
const returnRolesUI = process.argv.includes("--return-roles-ui");
const cashierRolesReview = process.argv.includes("--cashier-roles-review") || process.argv.includes("--cashier-roles-ui");
const cashierRolesUI = process.argv.includes("--cashier-roles-ui");
const shiftRecountReview = process.argv.includes("--shift-recount-review") || process.argv.includes("--shift-recount-ui");
const shiftRecountUI = process.argv.includes("--shift-recount-ui");
const invoiceOfficerReview = process.argv.includes("--invoice-officer-review") || process.argv.includes("--invoice-officer-ui");
const invoiceOfficerUI = process.argv.includes("--invoice-officer-ui");
const billingMrnReview = process.argv.includes("--billing-mrn-review") || process.argv.includes("--billing-mrn-ui");
const billingMrnUI = process.argv.includes("--billing-mrn-ui");
const invoiceVoidReview = process.argv.includes("--invoice-void-review") || process.argv.includes("--invoice-void-ui");
const invoiceVoidUI = process.argv.includes("--invoice-void-ui");
const draftVoidReviewerReview = process.argv.includes("--draft-void-reviewer-review") || process.argv.includes("--draft-void-reviewer-ui");
const draftVoidReviewerUI = process.argv.includes("--draft-void-reviewer-ui");
const draftVoidQueueReview = process.argv.includes("--draft-void-queue-review") || process.argv.includes("--draft-void-queue-ui");
const draftVoidQueueUI = process.argv.includes("--draft-void-queue-ui");
const nativeReversalUI = process.argv.includes("--native-reversal-ui");
const nativeReversalReview = nativeReversalUI || process.argv.includes("--native-reversal-review");
const nativePostingReview = process.argv.includes("--native-posting-review");
const bankCutoffReview = process.argv.includes("--bank-cutoff-review") || process.argv.includes("--bank-cutoff-ui");
const bankStatementReview = process.argv.includes("--bank-statement-review") || process.argv.includes("--bank-statement-ui");
const bankWorklistReview = process.argv.includes("--bank-worklist-review") || process.argv.includes("--bank-worklist-ui");
const bankFeeReview = process.argv.includes("--bank-fee-review") || process.argv.includes("--bank-fee-ui");
const bankBatchReview = process.argv.includes("--bank-batch-review") || process.argv.includes("--bank-batch-ui");
const bankDigitalReview = process.argv.includes("--bank-digital-review") || process.argv.includes("--bank-digital-ui") || bankCutoffReview || bankStatementReview || bankWorklistReview || bankBatchReview || bankFeeReview;
const cashDepositReview = process.argv.includes("--cash-deposit-review") || process.argv.includes("--cash-deposit-ui");
const cashCoverageReview = process.argv.includes("--cash-coverage-review") || process.argv.includes("--cash-coverage-ui");
const cashCutoffReview = process.argv.includes("--cash-cutoff-review") || cashCoverageReview;
const cashRefundBindingReview = process.argv.includes("--cash-refund-binding-review") || process.argv.includes("--cash-refund-binding-ui") || cashCutoffReview || cashDepositReview;
const cashBindingReview = process.argv.includes("--cash-binding-review") || process.argv.includes("--cash-binding-ui") || cashRefundBindingReview;
const nativeLedgerUI = process.argv.includes("--native-ledger-ui");
const nativeLedgerReview = nativeReversalReview || nativePostingReview || nativeLedgerUI || process.argv.includes("--native-ledger-review");
const journalQueueUI = process.argv.includes("--journal-queue-ui");
const journalQueueReview = journalQueueUI || process.argv.includes("--journal-queue-review");
const journalLinkUI = process.argv.includes("--journal-link-ui");
const journalLinkReview = journalLinkUI || journalQueueReview || process.argv.includes("--journal-link-review");
const withdrawalReview = precheckReview || journalLinkReview || process.argv.includes("--withdraw-review");
const journalReview = nativeLedgerReview || withdrawalReview || process.argv.includes("--journal-review");
const coordinatorReview = pilotReview || adtReview || careReview;
const stage = withdrawalReview ? "t19_withdraw" : journalReview ? "t19_journal" : careReview ? "t14" : adtReview ? "t13" : pilotReview ? "t12" : "t11";
try { process.loadEnvFile(path.join(root, ".env")); } catch { throw new Error("Create .env with make env before running T11 smoke."); }
const runID = `${Date.now()}_${randomBytes(4).toString("hex")}`;
const databaseName = `aluraya_${stage}_${runID}_test`;
assert.match(databaseName, /^aluraya_t(?:11|12|13|14|19_journal|19_withdraw)_[0-9]+_[a-f0-9]+_test$/);
const apiPort = Number(careReview ? process.env.T14_API_PORT ?? 8098 : adtReview ? process.env.T13_API_PORT ?? 8097 : pilotReview ? process.env.T12_API_PORT ?? 8094 : process.env.T11_API_PORT ?? 8093), webPort = Number(careReview ? process.env.T14_WEB_PORT ?? 3114 : adtReview ? process.env.T13_WEB_PORT ?? 3113 : pilotReview ? process.env.T12_WEB_PORT ?? 3111 : process.env.T11_WEB_PORT ?? 3110);
for (const port of [apiPort, webPort]) assert.ok(Number.isInteger(port) && port > 1024 && port < 65536);
assert.notEqual(apiPort, webPort);
const origin = `http://127.0.0.1:${webPort}`, apiOrigin = `http://127.0.0.1:${apiPort}`;
const compose = ["compose", "--env-file", path.join(root, ".env"), "-f", path.join(root, "deploy/compose.yaml")];
const children = [], results = [];
const uiReview = process.argv.includes("--ui-review");
const uiFixturePath = path.join(root, `work/${stage}-ui-fixture.json`);
const reviewDonePath = path.join(root,withdrawalReview?"work/t19_withdraw-ui-done":journalReview?"work/t19_journal-ui-done":careReview?"work/t14-scenario-done":adtReview?"work/t13-scenario-done":pilotReview?"work/t12-scenario-done":"work/t11-ui-done");
let uiFixtureCreated = false;
let journalLinkFixtureCreated = false;
let journalQueueFixtureCreated = false;
let nativeLedgerFixtureCreated = false;
let nativeReversalFixtureCreated = false;
let nativeReconciliationFixtureCreated = false;
let nativeMovementFixtureCreated = false;
let proposalFixtureCreated = false;
let nativeLedgerDatabaseCreated = false;
let nativeLedgerFilesDir = "";
let journalFixture = {};
let legacyMigrationDir;
const password = randomBytes(24).toString("base64url");
const facility = randomUUID(), unitID = randomUUID();
const email = (role) => `t11-${role}-${runID}@example.test`;
function dbURL(value) {
  const url = new URL(value); assert.ok(["localhost", "127.0.0.1"].includes(url.hostname));
  url.pathname = `/${databaseName}`; return url.toString();
}
const env = {
  ...process.env, APP_ENV: "test", APP_VERSION: `${stage}-smoke`, HTTP_ADDR: `127.0.0.1:${apiPort}`,
  DATABASE_URL: dbURL(process.env.DATABASE_URL), MIGRATIONS_DIR: path.join(root, "migrations"),
  TRUSTED_ORIGINS: origin, REQUIRE_ADMIN_MFA: "true", SESSION_TTL: "1h", LOG_LEVEL: "error",
  INTERNAL_API_URL: apiOrigin, NEXT_DIST_DIR: `.next-${stage}-smoke-${runID}`, PORT: String(webPort),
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
    const server = createServer(); server.once("error", () => reject(new Error(`Port ${port} occupied; choose T11_API_PORT/T11_WEB_PORT`)));
    server.listen(port, "127.0.0.1", () => server.close(resolve));
  });
}
async function ready(url, child) {
  const deadline = Date.now() + 120000;
  while (Date.now() < deadline) {
    if (child.exitCode !== null) throw new Error("T11 server exited before readiness");
    try { if ((await fetch(url, { signal: AbortSignal.timeout(2000) })).ok) return; } catch {}
    await delay(350);
  }
  throw new Error("T11 readiness timed out");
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
  if(result.response.status!==status && result.value?.error) console.error(JSON.stringify({label,expected:status,actual:result.response.status,error:result.value.error}));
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



let gatewayServer;
async function cleanupScenario(){
  if(proposalFixtureCreated){try{await unlink(path.join(root,"work/t19-reversal-proposals-ui-fixture.json"));}catch{}try{await unlink(path.join(root,"work/t19-reversal-proposals-ui-done"));}catch{}proposalFixtureCreated=false;}
  if(nativeMovementFixtureCreated){try{await unlink(path.join(root,"work/t19-native-movements-ui-fixture.json"));}catch{}try{await unlink(path.join(root,"work/t19-native-movements-ui-done"));}catch{}nativeMovementFixtureCreated=false;}
  if(nativeReconciliationFixtureCreated){try{await unlink(path.join(root,"work/t19-native-reconciliation-ui-fixture.json"));}catch{}try{await unlink(path.join(root,"work/t19-native-reconciliation-ui-done"));}catch{}nativeReconciliationFixtureCreated=false;}
  if(nativeReversalFixtureCreated){try{await unlink(path.join(root,"work/t19-native-reversal-ui-fixture.json"));}catch{}try{await unlink(path.join(root,"work/t19-native-reversal-ui-done"));}catch{}nativeReversalFixtureCreated=false;}
  if(nativeLedgerFixtureCreated){try{await unlink(path.join(root,"work/t19-native-ledger-ui-fixture.json"));}catch{}try{await unlink(path.join(root,"work/t19-native-ledger-ui-done"));}catch{}nativeLedgerFixtureCreated=false;}
  if(journalQueueFixtureCreated){try{await unlink(path.join(root,"work/t19-journal-queue-ui-fixture.json"));}catch{}journalQueueFixtureCreated=false;}
  if(journalLinkFixtureCreated){try{await unlink(path.join(root,"work/t19-journal-link-ui-fixture.json"));}catch{}journalLinkFixtureCreated=false;}
  if(uiFixtureCreated){try{await unlink(uiFixturePath);}catch{}uiFixtureCreated=false;}
  if(legacyMigrationDir){await rm(legacyMigrationDir,{recursive:true,force:true});legacyMigrationDir=undefined;}
  for(const child of children.reverse()){try{process.kill(-child.pid,"SIGTERM");}catch{}}children.length=0;
  if(gatewayServer?.listening){gatewayServer.closeAllConnections();await new Promise(resolve=>gatewayServer.close(resolve));}
  if(nativeLedgerFilesDir){await rm(nativeLedgerFilesDir,{recursive:true,force:true});nativeLedgerFilesDir="";}
  if(nativeLedgerReview || cashBindingReview || bankDigitalReview) await rm(path.join(root,"apps/web",env.NEXT_DIST_DIR),{recursive:true,force:true});
  if(nativeLedgerDatabaseCreated){nativeLedgerDatabaseCreated=false;try{await sql(`DROP DATABASE "${databaseName}" WITH (FORCE);`,"postgres");}catch{console.error("Could not remove this run synthetic database:",databaseName);process.exitCode=1;}}
}
for(const signal of ["SIGTERM","SIGINT"])process.once(signal,()=>{void cleanupScenario().finally(()=>process.exit(signal==="SIGTERM"?143:130));});
const gatewaySecret=randomBytes(32), gatewayProvider="synthetic-v1", gatewayCounters={create:0,refund:0,lookup:0}, gatewayFailures=[];
const gatewaySignature=(purpose,stamp,binding,raw)=>createHmac("sha256",gatewaySecret).update("ALURAYA_GATEWAY_V1\n"+purpose+"\n"+stamp+"\n"+binding+"\n"+raw).digest("hex");
async function startGateway(){
  gatewayServer=createHTTPServer(async(req,res)=>{
    try{
      let raw="";for await(const chunk of req){raw+=chunk;if(raw.length>131072)throw Error("gateway request too large");}
      const value=JSON.parse(raw), binding="POST "+req.url+" "+value.request_key;
      assert.equal(req.method,"POST");assert.equal(req.headers["idempotency-key"],value.request_key);
      assert.equal(req.headers["x-aluraya-gateway-signature"],gatewaySignature("request",req.headers["x-aluraya-gateway-time"],binding,raw));
      let status="unknown";
      if(req.url==="/v1/payments")gatewayCounters.create++;
      else if(req.url==="/v1/refunds"){gatewayCounters.refund++;assert.equal(value.external_id,"SYN_PAYMENT_"+value.payment_id);}
      else if(req.url==="/v1/lookup"){gatewayCounters.lookup++;status="confirmed";}
      else throw Error("unsupported synthetic gateway route");
      const result={provider:gatewayProvider,operation:value.operation,payment_id:value.payment_id,request_key:value.request_key,amount:value.amount,currency:value.currency,external_id:(value.operation==="refund"?"SYN_REFUND_"+value.refund_id:"SYN_PAYMENT_"+value.payment_id),status,checkout_url:"",evidence_ref:"SYN_PRIVATE_GATEWAY_EVIDENCE",occurred_at:new Date().toISOString(),...(value.refund_id?{refund_id:value.refund_id}:{})};
      const encoded=JSON.stringify(result),stamp=String(Math.floor(Date.now()/1000));
      res.writeHead(200,{"Content-Type":"application/json","X-Aluraya-Gateway-Time":stamp,"X-Aluraya-Gateway-Signature":gatewaySignature("response",stamp,binding,encoded)});res.end(encoded);
    }catch{gatewayFailures.push("synthetic gateway request rejected");res.writeHead(400);res.end();}
  });
  await new Promise(resolve=>gatewayServer.listen(0,"127.0.0.1",resolve));
  env.PAYMENT_GATEWAY_DRIVER="signed_gateway_v1";env.PAYMENT_GATEWAY_URL="http://127.0.0.1:"+gatewayServer.address().port;env.PAYMENT_GATEWAY_PROVIDER=gatewayProvider;env.PAYMENT_GATEWAY_SECRET=gatewaySecret.toString("base64");env.PAYMENT_GATEWAY_TIMEOUT="500ms";env.PAYMENT_CHECKOUT_ORIGIN="";
}
async function providerEvent(event,{badSignature=false}={}){
  const raw=JSON.stringify(event),stamp=String(Math.floor(Date.now()/1000));
  const response=await fetch(apiOrigin+"/api/v1/revenue/billing/provider-events/"+gatewayProvider,{method:"POST",headers:{"Content-Type":"application/json","X-Aluraya-Gateway-Time":stamp,"X-Aluraya-Gateway-Signature":badSignature?"invalid":gatewaySignature("callback",stamp,gatewayProvider,raw)},body:raw,signal:AbortSignal.timeout(20000)});
  return {response,value:await response.json()};
}

try {
  await startGateway();
  await portFree(apiPort); await portFree(webPort);
  await sql('CREATE DATABASE "'+databaseName+'";',"postgres");
  if(nativeLedgerReview || cashBindingReview || bankDigitalReview) nativeLedgerDatabaseCreated=true;
  await sql('REVOKE ALL ON DATABASE "'+databaseName+'" FROM PUBLIC; GRANT CONNECT, CREATE ON DATABASE "'+databaseName+'" TO aluraya_migrator; GRANT CONNECT ON DATABASE "'+databaseName+'" TO aluraya_runtime; REVOKE CREATE ON SCHEMA public FROM PUBLIC; REVOKE ALL ON SCHEMA public FROM aluraya_runtime; CREATE SCHEMA platform AUTHORIZATION aluraya_migrator; GRANT USAGE ON SCHEMA platform TO aluraya_runtime; ALTER DEFAULT PRIVILEGES FOR ROLE aluraya_migrator IN SCHEMA platform GRANT SELECT ON TABLES TO aluraya_runtime; ALTER DEFAULT PRIVILEGES FOR ROLE aluraya_migrator REVOKE EXECUTE ON FUNCTIONS FROM PUBLIC;');
  if(withdrawalReview || nativeLedgerReview || cashCoverageReview){
    legacyMigrationDir=await mkdtemp(path.join(os.tmpdir(),"aluraya-t19-migrations-"));
    const maxLegacyVersion=cashCoverageReview?77:withdrawalReview?52:nativeReversalReview?67:nativePostingReview?66:65;
    for(const file of await readdir(env.MIGRATIONS_DIR)) if(/^0*\d+_.*\.up\.sql$/.test(file) && Number(file.split("_")[0])<=maxLegacyVersion) await copyFile(path.join(env.MIGRATIONS_DIR,file),path.join(legacyMigrationDir,file));
  }
  await command("go",["run","./cmd/migrate"],{commandEnv:{...env,MIGRATIONS_DIR:legacyMigrationDir??env.MIGRATIONS_DIR,DATABASE_URL:dbURL(process.env.MIGRATOR_DATABASE_URL)},cwd:path.join(root,"backend")});
  if (legacyMigrationDir) await installLegacyIdentity(sql);
  // The v52 schema has no posting evidence yet. Expose the empty, read-only
  // projection needed by the current journal detail query during the upgrade.
  if (withdrawalReview) await sql(`
    CREATE VIEW finance.native_ledger_entries AS SELECT NULL::uuid AS id, NULL::uuid AS facility_id, NULL::uuid AS period_id, NULL::uuid AS journal_id WHERE false;
    CREATE VIEW finance.native_ledger_reversals AS SELECT NULL::uuid AS id, NULL::uuid AS facility_id, NULL::uuid AS period_id, NULL::uuid AS original_entry_id WHERE false;
    GRANT SELECT ON finance.native_ledger_entries,finance.native_ledger_reversals TO aluraya_runtime;`);
  // The current Go model includes these empty columns. Provide a temporary shim
  // while it creates an ordinary 52-compatible approved journal via real APIs;
  // the shim is removed before applying migration 53 through the migrator.
  if(withdrawalReview) await sql("ALTER TABLE finance.journals ADD COLUMN withdrawal_requested_by uuid, ADD COLUMN withdrawal_requested_at timestamptz, ADD COLUMN withdrawal_reason text NOT NULL DEFAULT '', ADD COLUMN withdrawal_reviewed_by uuid, ADD COLUMN withdrawal_reviewed_at timestamptz, ADD COLUMN withdrawal_review_reason text NOT NULL DEFAULT ''; ");
  await mkdir(path.join(root,"work"),{recursive:true});env.FILE_STORAGE_DIR=await mkdtemp(path.join(root,"work/t11-smoke-files-"));
  if(nativeLedgerReview || cashBindingReview || bankDigitalReview) nativeLedgerFilesDir=env.FILE_STORAGE_DIR;
  const bootstrapEnv={...env,BOOTSTRAP_EMAIL:email("maker"),BOOTSTRAP_NAME:"Synthetic EMR Maker",BOOTSTRAP_FACILITY_ID:facility,BOOTSTRAP_UNIT_ID:unitID};delete bootstrapEnv.BOOTSTRAP_PASSWORD;delete bootstrapEnv.BOOTSTRAP_PASSWORD_FILE;
  await command("go",["run","./cmd/bootstrap"],{commandEnv:bootstrapEnv,cwd:path.join(root,"backend"),input:password+"\n"});
  if (legacyMigrationDir && !withdrawalReview && !nativeReversalReview) await removeLegacyIdentity(sql);
  if(cashCoverageReview){
    assert.equal((await sql("SELECT max(version) FROM platform.schema_migrations;")).trim(),"77");
    const before=await sql("SELECT count(*)::text||':'||md5(COALESCE(string_agg((to_jsonb(x)-'permissions')::text,'' ORDER BY id),'')) FROM iam.users x;");
    await command("go",["run","./cmd/migrate"],{commandEnv:{...env,MIGRATIONS_DIR:env.MIGRATIONS_DIR,DATABASE_URL:dbURL(process.env.MIGRATOR_DATABASE_URL)},cwd:path.join(root,"backend")});
    assert.equal((await sql("SELECT count(*) FROM platform.schema_migrations WHERE version=79;")).trim(),"1");
    assert.equal(await sql("SELECT count(*)::text||':'||md5(COALESCE(string_agg((to_jsonb(x)-'permissions')::text,'' ORDER BY id),'')) FROM iam.users x;"),before);
    pass("migration 77 to 79 preserves synthetic users before cash integration");
  }
  if(nativeLedgerReview){
    assert.equal((await sql("SELECT max(version) FROM platform.schema_migrations;")).trim(),nativeReversalReview?"67":nativePostingReview?"66":"65");
    const upgradeOwner=randomUUID(),upgradeFacility=randomUUID();
    await sql(`INSERT INTO finance.gl_owner_decisions(id,facility_id,mode,reason,evidence_ref,status,version,created_by,last_edited_by,created_at,updated_at) SELECT '${upgradeOwner}'::uuid,'${upgradeFacility}'::uuid,'native','Synthetic owner from version sixty five','SYN-UPGRADE-LEDGER','draft',1,id,id,now(),now() FROM iam.users WHERE email='${email("maker")}';`);
    const snapshot=await sql(`SELECT to_jsonb(o)::text FROM finance.gl_owner_decisions o WHERE id='${upgradeOwner}'::uuid;`);
    if(nativeReversalReview){for(const file of await readdir(env.MIGRATIONS_DIR))if(/^0*68_.*\.up\.sql$/.test(file))await copyFile(path.join(env.MIGRATIONS_DIR,file),path.join(legacyMigrationDir,file));}
    await command("go",["run","./cmd/migrate"],{commandEnv:{...env,MIGRATIONS_DIR:nativeReversalReview?legacyMigrationDir:env.MIGRATIONS_DIR,DATABASE_URL:dbURL(process.env.MIGRATOR_DATABASE_URL)},cwd:path.join(root,"backend")});
    assert.equal((await sql(`SELECT count(*) FROM platform.schema_migrations WHERE version=${nativeReversalReview?68:nativePostingReview?67:66};`)).trim(),"1");
    assert.equal(await sql(`SELECT to_jsonb(o)::text FROM finance.gl_owner_decisions o WHERE id='${upgradeOwner}'::uuid;`),snapshot,"upgrade preserves existing decision");
    assert.equal((await sql("SELECT count(*) FROM finance.native_ledger_entries;")).trim(),"0","upgrade does not create ledger entries");
    if(nativeReversalReview){assert.equal((await sql("SELECT count(*) FROM finance.native_ledger_reversals;")).trim(),"0");assert.equal((await sql("SELECT count(*) FROM finance.native_reversal_requests;")).trim(),"0");pass("migration 67 to 68 preserves existing decision and creates no reversals");}else if(nativePostingReview){assert.equal((await sql("SELECT count(*) FROM finance.native_post_requests;")).trim(),"0");pass("migration 66 to 67 preserves existing decision and creates no posting requests");}else pass("migration 65 to 66 preserves existing decision and creates no ledger entries");
  }
  const api=launch("go",["run","./cmd/api"],path.join(root,"backend"));
  // The two deliberately pinned upgrade scenarios must report not-ready
  // before the upgrade and pass full readiness after the real migration.
  const stagedUpgrade=withdrawalReview || nativeReversalReview;
  if (stagedUpgrade) {
    await ready(apiOrigin+"/health/live",api);
    assert.equal((await fetch(apiOrigin+"/health/ready")).status,503);
  } else await ready(apiOrigin+"/health/ready",api);
  const web=launch("npm",["run","dev","--workspace","@aluraya/web","--","--hostname","127.0.0.1","--port",String(webPort)],root);await ready(origin+"/health",web);
  expect(await request("GET","frontdesk/bookings"),401,"anonymous bookings");
  const maker=await login(email("maker"));await call("GET","frontdesk/bookings",maker,undefined,403);const makerSecret=await enroll(maker);
  await call("POST","admin/users",maker,{email:email("checker"),name:"Synthetic EMR Reviewer",password,role:"admin",facility_id:facility,unit_id:unitID},201);
  const checker=await login(email("checker")),checkerSecret=await enroll(checker);
  await call("POST","admin/users",maker,{email:email("clinician"),name:"Synthetic EMR Doctor Account",password,role:"clinician",facility_id:facility,unit_id:unitID},201);
  const clinician=await login(email("clinician"));await call("GET","frontdesk/encounters",clinician,undefined,403);await call("GET","frontdesk/queue/display",clinician,undefined,403);
  expect(await request("POST","frontdesk/schedules",{session:maker,csrf:"bad",body:{}}),403,"schedule CSRF");
  pass(withdrawalReview?"migration 52 baseline, real proxy, administrator MFA, staff role and CSRF boundaries":"fresh migrations, real proxy, administrator MFA, staff role and CSRF boundaries");
  await item("POST","master/organization/facilities",maker,{code:"SYN_FD",name:"Synthetic EMR Facility"},201);
  await item("POST","master/organization/units",maker,{id:unitID,parent_id:facility,code:"SYN_FD_UNIT",name:"Synthetic Outpatient Clinic"},201);
  const today=new Date().toLocaleDateString("en-CA",{timeZone:"Asia/Jakarta"});
  let procedure=await item("POST","master/catalogs",maker,{kind:"procedure",code:"SYN_FD_CONSULT",name:"Synthetic Consultation Reference",code_system:"SYNTHETIC",code_version:"1",effective_from:today,mapping:{}},201);
  procedure=await item("POST","master/catalogs/"+procedure.id+"/submit",maker,{version:procedure.version});await item("POST","master/catalogs/"+procedure.id+"/approve",checker,{version:procedure.version});
  async function createDoctor(code,name,userID) {
    const staff=await item("POST","people/staff",maker,{employee_code:code,name,profession:"doctor",...(userID?{user_id:userID}:{})},201);
    await item("POST","people/assignments",maker,{staff_id:staff.id,unit_id:unitID,effective_from:iso(-1),effective_until:iso(365)},201);
    let credential=await item("POST","people/credentials",maker,{staff_id:staff.id,document_type:"SYNTHETIC-LICENSE",number:"SYN-ONLY-"+code,issuer:"Synthetic Issuer",valid_from:iso(-1),valid_until:iso(365)},201);
    credential=await item("POST","people/credentials/"+credential.id+"/submit",maker,{version:credential.version});credential=await item("POST","people/credentials/"+credential.id+"/approve",checker,{version:credential.version});
    let privilege=await item("POST","people/privileges",maker,{staff_id:staff.id,credential_id:credential.id,unit_id:unitID,action_code:procedure.code,effective_from:iso(-0.5),effective_until:iso(300)},201);
    privilege=await item("POST","people/privileges/"+privilege.id+"/submit",maker,{version:privilege.version});privilege=await item("POST","people/privileges/"+privilege.id+"/approve",checker,{version:privilege.version});
    return {staff,credential,privilege};
  }
  const doctor=await createDoctor("SYN_FD_DOC","Synthetic Doctor One",clinician.user.id);
  const doctor2=await createDoctor("SYN_FD_DOC2","Synthetic Doctor Two");
  async function createPatient(name) {return (await call("POST","mpi/patients",maker,{name,sex:"unknown",identity_status:"unverified",identity_kind:"known",verification_source:"patient_statement",evidence_note:"Synthetic frontdesk test; no real patient or service"},201)).patient;}
  const patient=await createPatient("Synthetic EMR Patient One"),patient2=await createPatient("Synthetic EMR Patient Two"),patient3=await createPatient("Synthetic EMR Patient Three");
  const guarantor=await item("POST","revenue/guarantors",maker,{code:"SYN_FD_BPJS",name:"Synthetic BPJS Reference",kind:"bpjs"},201);
  pass("owner APIs use approved catalog, doctor assignments, credentials, privileges and MPI references");


  const clinicianSecret=await enroll(clinician);
  const otherAccount=await call("POST","admin/users",maker,{email:email("other"),name:"Synthetic Unassigned Doctor",password,role:"clinician",facility_id:facility,unit_id:unitID},201);
  const other=await login(email("other"));
  const references={};
  for(const [kind,code] of [["diagnosis","SYN_EMR_DX"],["examination","SYN_EMR_EXAM"]]){
    let row=await item("POST","master/catalogs",maker,{kind,code,name:"Synthetic "+kind+" clinical reference",code_system:"SYNTHETIC",code_version:"1",effective_from:today,mapping:{}},201);
    row=await item("POST","master/catalogs/"+row.id+"/submit",maker,{version:row.version});references[kind]=await item("POST","master/catalogs/"+row.id+"/approve",checker,{version:row.version});
  }
  let drug=await item("POST","pharmacy/formulary",maker,{code:"SYN_EMR_DRUG",name:"Synthetic Non-drug Prescribing Fixture",dosage_form:"SIMULASI",strength:"SIMULASI",base_unit:"UNIT",dispense_unit:"UNIT",conversion_factor:"1.000000",code_system:"SYNTHETIC",code_version:"1",effective_from:today,mapping:{}},201);
  drug=await item("POST","pharmacy/formulary/"+drug.id+"/submit",maker,{version:drug.version});drug=await item("POST","pharmacy/formulary/"+drug.id+"/approve",checker,{version:drug.version});
  let template=await item("POST","governance/documents",maker,{type:"clinical_template",code:"SYN_EMR_CONSENT",title:"Synthetic Clinical Consent Template",body:"Synthetic consent form for development only. No real treatment authorization.",content_type:"text/plain"},201);
  template=await item("POST","governance/documents/"+template.id+"/submit",maker,{version:template.version});template=await item("POST","governance/documents/"+template.id+"/approve",checker,{version:template.version});template=await item("POST","governance/documents/"+template.id+"/publish",checker,{version:template.version});
  pass("approved synthetic diagnosis, examination, formulary and immutable published consent-template references");
  while(new Date().toLocaleDateString("en-CA",{timeZone:"Asia/Jakarta"})!==new Date(Date.now()+60000).toLocaleDateString("en-CA",{timeZone:"Asia/Jakarta"}))await delay(30000);
  let session=await item("POST","frontdesk/schedules",maker,{code:"SYN_EMR_SESSION",name:"Synthetic Clinical Session",unit_id:unitID,doctor_staff_id:doctor.staff.id,action_code:procedure.code,starts_at:new Date(Date.now()+60000).toISOString(),ends_at:new Date(Date.now()+90*60000).toISOString(),quota:4},201);
  session=await item("POST","frontdesk/schedules/"+session.id+"/publish",maker,{version:session.version});
  let booking=await item("POST","frontdesk/bookings",maker,{idempotency_key:randomUUID(),schedule_id:session.id,patient_id:patient.id,expected_patient_version:patient.version,identity_confirmed:true,referral:{kind:"self",source:"",reference:""},verification:{status:"pending",source:"synthetic_intake",reference:"",reason:"No external partner configured"},priority:"normal",priority_reason:""},201);
  const encounter=await item("POST","frontdesk/bookings/"+booking.id+"/check-in",maker,{version:booking.version,idempotency_key:randomUUID(),patient_id:patient.id,expected_patient_version:patient.version,identity_confirmed:true},201);
  expect(await request("GET","emr/encounters/"+encounter.id+"/context"),401,"anonymous clinical context");
  await call("GET","emr/encounters/"+encounter.id+"/context",maker,undefined,403);
  await call("GET","emr/encounters/"+encounter.id+"/context",other,undefined,403);
  const workspace=await call("GET","emr/encounters/"+encounter.id+"/context",clinician);
  assert.equal(workspace.context.encounter.id,encounter.id);assert.equal(workspace.context.patient.canonical.id,patient.id);
  const worklist=await call("GET","emr/worklist",clinician);assert.ok(worklist.items.some(row=>row.id===encounter.id));
  assert.equal((await call("GET","emr/worklist",other)).items.length,0);assert.equal((await call("GET","emr/worklist",maker)).items.length,0);
  for(const kind of ["diagnosis","procedure","examination","drug","unit","template"]){
    const rows=await call("GET","emr/encounters/"+encounter.id+"/references?kind="+kind+"&limit=100",clinician);assert.ok(rows.items.length>0,kind+" owner list");
  }
  pass("assigned qualified doctor receives clinical context/worklist; administrator and unrelated clinician cannot open patient records");
  const context={encounter_id:encounter.id,patient_id:patient.id,patient_version:workspace.context.patient.canonical.version,encounter_version:workspace.context.encounter.version,identity_confirmed:true};
  const common=(extra={})=>({...context,idempotency_key:randomUUID(),...extra});
  const key=()=>randomUUID(), reason="Synthetic pharmacy verification; no real patient or medicine", evidence="SYN_PRIVATE_DISPENSING_EVIDENCE";
  const prefix="pharmacy/dispensing/";
  const rxContext={patient_id:patient.id,patient_version:patient.version,encounter_version:encounter.version,identity_confirmed:true};
  const body=extra=>({...rxContext,idempotency_key:key(),reason,evidence_ref:evidence,...extra});
  const detail=id=>call("GET",prefix+"cases/"+id,maker);
  const caseAction=async(id,action,extra={},actor=maker)=>{
    const d=await detail(id);return call("POST",prefix+"cases/"+id+"/"+action,actor,body({version:d.item.version,pharmacist_staff_id:actor===checker?checkerPharmacist.staff.id:makerPharmacist.staff.id,...extra}),201);
  };
  const date=days=>new Date(Date.now()+days*86400000).toLocaleDateString("en-CA",{timeZone:"Asia/Jakarta"});
  let safety=await item("PUT","emr/encounters/"+encounter.id+"/safety",clinician,common({version:0,allergy_status:"reviewed_none",allergies:[],problems:[],source:"Synthetic doctor interview for dispensing test",reviewed_at:new Date().toISOString()}));
  expect(await request("GET",prefix+"worklist"),401,"anonymous dispensing");
  await call("GET",prefix+"worklist",clinician,undefined,403);
  expect(await request("POST",prefix+"policies",{session:maker,csrf:"bad",body:{}}),403,"dispensing CSRF");
  let action=await item("POST","master/catalogs",maker,{kind:"procedure",code:"SYN_PH_REVIEW",name:"Synthetic Pharmacy Authority",code_system:"SYNTHETIC",code_version:"1",effective_from:today,mapping:{}},201);
  action=await item("POST","master/catalogs/"+action.id+"/submit",maker,{version:action.version});action=await item("POST","master/catalogs/"+action.id+"/approve",checker,{version:action.version});
  async function pharmacist(code,userID){
    const staff=await item("POST","people/staff",maker,{employee_code:code,name:"Synthetic Pharmacist "+code,profession:"pharmacist",user_id:userID},201);
    await item("POST","people/assignments",maker,{staff_id:staff.id,unit_id:unitID,effective_from:iso(-1),effective_until:iso(365)},201);
    let credential=await item("POST","people/credentials",maker,{staff_id:staff.id,document_type:"SYNTHETIC-LICENSE",number:"SYN-ONLY-"+code,issuer:"Synthetic Issuer",valid_from:iso(-1),valid_until:iso(365)},201);
    credential=await item("POST","people/credentials/"+credential.id+"/submit",maker,{version:credential.version});credential=await item("POST","people/credentials/"+credential.id+"/approve",checker,{version:credential.version});
    let privilege=await item("POST","people/privileges",maker,{staff_id:staff.id,credential_id:credential.id,unit_id:unitID,action_code:action.code,effective_from:iso(-0.5),effective_until:iso(300)},201);
    privilege=await item("POST","people/privileges/"+privilege.id+"/submit",maker,{version:privilege.version});privilege=await item("POST","people/privileges/"+privilege.id+"/approve",checker,{version:privilege.version});
    return {staff,credential,privilege};
  }
  const makerPharmacist=await pharmacist("SYN_PH_MAKER",maker.user.id),checkerPharmacist=await pharmacist("SYN_PH_CHECKER",checker.user.id);
  let policy=await item("POST",prefix+"policies",maker,{idempotency_key:key(),code:"SYN_PH_POLICY",name:"Synthetic Pharmacy Review Policy",unit_id:unitID,action_code:action.code,safety_template_id:template.id},201);
  policy=await item("POST",prefix+"policies/"+policy.id+"/submit",maker,{idempotency_key:key(),version:policy.version},201);
  await call("POST",prefix+"policies/"+policy.id+"/approve",maker,{idempotency_key:key(),version:policy.version},403);
  policy=await item("POST",prefix+"policies/"+policy.id+"/approve",checker,{idempotency_key:key(),version:policy.version},201);
  for(const kind of ["unit","procedure","drug","template","pharmacist"]){assert.ok((await call("GET",prefix+"references?kind="+kind,maker)).items.length>0);}
  pass("pharmacy MFA/CSRF boundaries, two-person policy and current bound licensed pharmacist references");
  async function newDrug(code,factor,control="regular",unit="BOX"){
    let row=await item("POST","pharmacy/formulary",maker,{code,name:"Synthetic Pharmacy Fixture "+code,dosage_form:"SIMULASI",strength:"SIMULASI",base_unit:"UNIT",dispense_unit:unit,conversion_factor:factor,control_class:control,code_system:"SYNTHETIC",code_version:"1",effective_from:today,mapping:{}},201);
    row=await item("POST","pharmacy/formulary/"+row.id+"/submit",maker,{version:row.version});return item("POST","pharmacy/formulary/"+row.id+"/approve",checker,{version:row.version});
  }
  const drugA=await newDrug("SYN_PH_A","12.000000","narcotic"),drugB=await newDrug("SYN_PH_B","1.000000","regular","UNIT");
  const warehouse=await item("POST","master/organization/warehouses",maker,{parent_id:facility,code:"SYN_PH_WH",name:"Synthetic Pharmacy Warehouse"},201);
  const loc=await item("POST","supply/locations",maker,{idempotency_key:key(),warehouse_id:warehouse.id,code:"SYN_PH_SHELF",name:"Synthetic Pharmacy Shelf"},201);
  const inventoryItems={};
  for(const d of [drugA,drugB]){inventoryItems[d.code]=await item("POST","supply/items",maker,{idempotency_key:key(),code:d.code+"_ITEM",name:"Synthetic Item "+d.code,kind:"drug",drug_code:d.code,serial_tracked:false,expiry_required:true},201);}
  async function stock(d,code,quantity,days=30,status="released"){
    const batch=await item("POST","supply/batches",maker,{idempotency_key:key(),item_id:inventoryItems[d.code].id,code,serial_number:"",expires_on:date(days),status,reason,evidence_ref:evidence},201);
    await call("POST","supply/receipts",maker,{idempotency_key:key(),batch_id:batch.id,location_id:loc.id,base_quantity:quantity,kind:"receipt",source_key:key(),evidence_ref:evidence,occurred_at:new Date().toISOString(),reason},201);
    return batch;
  }
  const early=await stock(drugA,"SYN_PH_EARLY","60",30),late=await stock(drugA,"SYN_PH_LATE",careReview?"600":"120",60),batchB=await stock(drugB,"SYN_PH_B_LOT","20",60);
  async function tariff(d,price){
    let t=await item("POST","revenue/tariffs",maker,{code:d.code+"_PRICE",name:"Synthetic Pharmacy Price "+d.code,currency:"IDR",service_kind:"drug",service_code:d.code,price,effective_from:today},201);
    t=await item("POST","revenue/tariffs/"+t.id+"/submit",maker,{version:t.version});return item("POST","revenue/tariffs/"+t.id+"/approve",checker,{version:t.version});
  }
  const tariffA=await tariff(drugA,"25.5000"),tariffB=await tariff(drugB,"1.2500");
  const balance=async(batch)=>(await call("GET","supply/balances?batch_id="+batch.id,maker)).items.find(v=>v.location_id===loc.id);
  const rxPlan=(d,quantity)=>({code:d.code,quantity,dose:"1.0000",dose_unit:"UNIT",route:"SYNTHETIC_ROUTE",frequency:"SYNTHETIC_FREQUENCY",duration:"SYNTHETIC_DURATION",quantity_unit:d.dispense_unit});
  async function rx(d,quantity){
    const {code:unusedCode,quantity:unusedQuantity,...regimen}=rxPlan(d,quantity);
    const prescription={...regimen,allergy_review_version:safety.version,allergy_review_confirmed:true,allergy_review_reason:"Synthetic prescriber safety reconciliation"};
    let o=await item("POST","emr/encounters/"+encounter.id+"/orders",clinician,common({kind:"prescription",code:d.code,priority:"routine",instructions:"Synthetic prescribing instructions for test only",quantity,requested_at:new Date().toISOString(),prescription}),201);
    return item("POST","emr/orders/"+o.id+"/submit",clinician,common({version:o.version}));
  }

  const b="revenue/billing/",c="revenue/claims/";
  const financial=extra=>({patient_id:patient.id,patient_version:patient.version,identity_confirmed:true,idempotency_key:key(),reason,evidence_ref:evidence,...extra});
  const claimBody=extra=>({...rxContext,idempotency_key:key(),reason,evidence_ref:evidence,...extra});
  expect(await request("GET",b+"invoices"),401,"anonymous billing");
  await call("GET",b+"invoices",clinician,undefined,403);
  await call("GET",c+"cases",clinician,undefined,403);
  expect(await request("POST",b+"invoices",{session:maker,csrf:"bad",body:{}}),403,"billing CSRF");
  let ar=await item("POST","finance/mappings",maker,{code:"SYN_BILL_AR",name:"Synthetic Billing Accounts",patient_ar_account:"SYN_PATIENT_AR",payer_ar_account:"SYN_PAYER_AR",unbilled_revenue_account:"SYN_UNBILLED"},201);
  await ensureMappingAccounts({ item, call, maker, checker }, ar);
  ar=await item("POST","finance/mappings/"+ar.id+"/submit",maker,{version:ar.version});ar=await item("POST","finance/mappings/"+ar.id+"/approve",checker,{version:ar.version});
  async function fulfilled(d,quantity,batch,tariffID,coverage={},orderedQuantity=quantity){
    const order=await rx(d,orderedQuantity),accepted=await item("POST",prefix+"cases",maker,{...rxContext,idempotency_key:key(),order_id:order.id,policy_id:policy.id},201);
    await caseAction(accepted.id,"reviews",{allergy_status:"reviewed_none",interaction_status:"reviewed_none",findings:"SYN_PRIVATE_BILLING_REVIEW",source_ref:"Synthetic published review",decision:"approved"});
    const prepared=await caseAction(accepted.id,"preparations",{kind:"normal",quantity,allocations:[{batch_id:batch.id,location_id:loc.id,quantity,fefo_override_reason:batch.id===late.id?reason:""}],instructions:"Synthetic fulfillment for billing integration"});
    let prep=prepared.item;
    prep=await item("POST",prefix+"preparations/"+prep.id+"/verify",checker,body({version:prep.version,pharmacist_staff_id:checkerPharmacist.staff.id,witness_ref:evidence}),201);
    const committed=await call("POST",prefix+"preparations/"+prep.id+"/commit",checker,body({version:prep.version,pharmacist_staff_id:checkerPharmacist.staff.id,witness_ref:evidence,recipient_name:"Synthetic Recipient",recipient_role:"patient",handed_at:new Date().toISOString(),tariffs:prepared.lines.map(v=>({line_id:v.id,tariff_id:tariffID})),...coverage}),201);
    const line=committed.lines[0];assert.ok(line.charge_snapshot.charge_id);return {case:committed.case,prep:committed.item,line,charge_id:line.charge_snapshot.charge_id};
  }
  const sourceA=await fulfilled(drugA,"2.0000",early,tariffA.id);
  let contract=await item("POST","revenue/contracts",maker,{code:"SYN_BILL_PAYER",name:"Synthetic Payer Contract",currency:"IDR",guarantor_id:guarantor.id,coverage_percent:"80",discount_percent:"0",effective_from:today},201);
  contract=await item("POST","revenue/contracts/"+contract.id+"/submit",maker,{version:contract.version});contract=await item("POST","revenue/contracts/"+contract.id+"/approve",checker,{version:contract.version});
  let coveredTariff=await item("POST","revenue/tariffs",maker,{code:"SYN_BILL_PAYER_TARIFF",name:"Synthetic Payer Drug Price",currency:"IDR",service_kind:"drug",service_code:drugB.code,contract_id:contract.id,price:"125",effective_from:today},201);
  coveredTariff=await item("POST","revenue/tariffs/"+coveredTariff.id+"/submit",maker,{version:coveredTariff.version});coveredTariff=await item("POST","revenue/tariffs/"+coveredTariff.id+"/approve",checker,{version:coveredTariff.version});
  const coverage={contract_id:contract.id,guarantor_id:guarantor.id};
  const sourceB=await fulfilled(drugB,"1.0000",batchB,coveredTariff.id,coverage),sourcePack=await fulfilled(drugA,"1.0000",late,tariffA.id);
  const roleSource=returnRolesReview ? await fulfilled(drugA,"1.0000",early,tariffA.id) : null;
  const roleUISource=returnRolesUI ? await fulfilled(drugA,"1.0000",early,tariffA.id) : null;
  const cashierSource=cashierRolesReview ? await fulfilled(drugA,"1.0000",late,tariffA.id) : null;
  const cashierUISource=cashierRolesUI ? await fulfilled(drugA,"1.0000",late,tariffA.id) : null;
  const recountSource=shiftRecountReview ? await fulfilled(drugA,"1.0000",late,tariffA.id) : null;
  const recountUISource=shiftRecountUI ? await fulfilled(drugA,"1.0000",late,tariffA.id) : null;
  const invoiceOfficerSources=invoiceOfficerReview ? await Promise.all([0,1,2,3,4].map(() => fulfilled(drugA,"1.0000",late,tariffA.id))) : [];
  const billingMrnSources=[], billingMrnOtherSources=[];
  let billingMrnOtherEncounter;
  if (billingMrnReview) {
    // A second genuine outpatient visit supplies interleaved, owner-backed
    // charges; this verifies patient filtering before pagination.
    const otherBooking=await item("POST","frontdesk/bookings",maker,{idempotency_key:key(),schedule_id:session.id,patient_id:patient2.id,expected_patient_version:patient2.version,identity_confirmed:true,referral:{kind:"self",source:"",reference:""},verification:{status:"pending",source:"synthetic_intake",reference:"",reason:"Synthetic test"},priority:"normal",priority_reason:""},201);
    billingMrnOtherEncounter=await item("POST",`frontdesk/bookings/${otherBooking.id}/check-in`,maker,{version:otherBooking.version,idempotency_key:key(),patient_id:patient2.id,expected_patient_version:patient2.version,identity_confirmed:true},201);
    const otherContext={encounter_id:billingMrnOtherEncounter.id,patient_id:patient2.id,patient_version:patient2.version,encounter_version:billingMrnOtherEncounter.version,identity_confirmed:true};
    const otherCommon=extra=>({...otherContext,idempotency_key:key(),...extra});
    const otherSafety=await item("PUT",`emr/encounters/${billingMrnOtherEncounter.id}/safety`,clinician,otherCommon({version:0,allergy_status:"reviewed_none",allergies:[],problems:[],source:"Synthetic doctor interview",reviewed_at:new Date().toISOString()}));
    const otherBody=extra=>({patient_id:patient2.id,patient_version:patient2.version,encounter_version:billingMrnOtherEncounter.version,identity_confirmed:true,idempotency_key:key(),reason,evidence_ref:evidence,...extra});
    async function otherFulfilled() {
      const {code,quantity,...regimen}=rxPlan(drugA,"1.0000");
      let order=await item("POST",`emr/encounters/${billingMrnOtherEncounter.id}/orders`,clinician,otherCommon({kind:"prescription",code,priority:"routine",instructions:"Synthetic prescribing",quantity,requested_at:new Date().toISOString(),prescription:{...regimen,allergy_review_version:otherSafety.version,allergy_review_confirmed:true,allergy_review_reason:"Synthetic prescriber review"}}),201);
      order=await item("POST",`emr/orders/${order.id}/submit`,clinician,otherCommon({version:order.version}));
      const accepted=await item("POST",prefix+"cases",maker,{patient_id:patient2.id,patient_version:patient2.version,encounter_version:billingMrnOtherEncounter.version,identity_confirmed:true,idempotency_key:key(),order_id:order.id,policy_id:policy.id},201);
      async function actionOther(action,extra) {const d=await detail(accepted.id);return call("POST",`${prefix}cases/${accepted.id}/${action}`,maker,otherBody({version:d.item.version,pharmacist_staff_id:makerPharmacist.staff.id,...extra}),201);}
      await actionOther("reviews",{allergy_status:"reviewed_none",interaction_status:"reviewed_none",findings:"Synthetic review",source_ref:"Synthetic published review",decision:"approved"});
      const prepared=await actionOther("preparations",{kind:"normal",quantity,allocations:[{batch_id:late.id,location_id:loc.id,quantity,fefo_override_reason:reason}],instructions:"Synthetic fulfillment"});
      const prep=await item("POST",`${prefix}preparations/${prepared.item.id}/verify`,checker,otherBody({version:prepared.item.version,pharmacist_staff_id:checkerPharmacist.staff.id,witness_ref:evidence}),201);
      const committed=await call("POST",`${prefix}preparations/${prep.id}/commit`,checker,otherBody({version:prep.version,pharmacist_staff_id:checkerPharmacist.staff.id,witness_ref:evidence,recipient_name:"Synthetic Recipient",recipient_role:"patient",handed_at:new Date().toISOString(),tariffs:prepared.lines.map(v=>({line_id:v.id,tariff_id:tariffA.id}))}),201);
      return {charge_id:committed.lines[0].charge_snapshot.charge_id};
    }
    billingMrnSources.push(await fulfilled(drugA,"1.0000",late,tariffA.id));
    billingMrnOtherSources.push(await otherFulfilled());
    billingMrnSources.push(await fulfilled(drugA,"1.0000",late,tariffA.id));
    billingMrnOtherSources.push(await otherFulfilled());
    billingMrnSources.push(await fulfilled(drugA,"1.0000",late,tariffA.id));
  }
  const invoiceVoidSources=invoiceVoidReview ? await Promise.all(Array.from({length: 8}, () => fulfilled(drugA,"1.0000",late,tariffA.id))) : [];
  const draftVoidReviewerSources=draftVoidReviewerReview ? await Promise.all(Array.from({length: 9}, () => fulfilled(drugA,"1.0000",late,tariffA.id))) : [];
  const draftVoidQueueSources=draftVoidQueueReview ? await Promise.all(Array.from({length: 8}, () => fulfilled(drugA,"1.0000",late,tariffA.id))) : [];
  let doc=await item("POST","emr/encounters/"+encounter.id+"/documents",clinician,common({kind:"soap",title:"Synthetic Final Summary for Claims",occurred_at:new Date().toISOString(),content:{subjective:"Synthetic interview",objective:"Synthetic observation",assessment:"Synthetic assessment",plan:"Synthetic followup",summary:"Synthetic final summary; not actual medical care",diagnoses:[{code:references.diagnosis.code,role:"primary"}],vitals:[]}}),201);
  doc=await item("POST","emr/documents/"+doc.id+"/finalize",clinician,common({version:doc.version,reason}));
  const sourceList=await call("GET",b+"worklist?patient_id="+patient.id,maker);assert.ok(sourceList.items.some(v=>v.id===sourceA.charge_id&&v.eligible));
  pass("billing access and real clinical sources bind performed drug charges, payer split, final clinical evidence and original AR mapping");
  await call("POST","admin/users",maker,{email:email("diagnostic"),name:"Synthetic Diagnostic Billing Validator",password,role:"admin",facility_id:facility,unit_id:unitID},201);
  const diagnosticActor=await login(email("diagnostic"));await enroll(diagnosticActor);
  const diagnosticDoctor=await createDoctor("SYN_BILL_DX_DOCTOR","Synthetic Diagnostic Billing Doctor",diagnosticActor.user.id);
  let dxProfile=await item("POST","diagnostics/profiles",maker,{idempotency_key:key(),code:"SYN_BILL_LAB",name:"Synthetic Billing Lab Profile",kind:"lab",examination_code:references.examination.code,unit_id:unitID,validation_action_code:procedure.code,specimen_type:"SYN_SPECIMEN",method:"SYN_MANUAL",result_unit:"SYN_UNIT",reference_range:"SYNTHETIC_NOT_CLINICAL"},201);
  dxProfile=await item("POST","diagnostics/profiles/"+dxProfile.id+"/submit",maker,{idempotency_key:key(),version:dxProfile.version},201);dxProfile=await item("POST","diagnostics/profiles/"+dxProfile.id+"/approve",checker,{idempotency_key:key(),version:dxProfile.version},201);
  let dxTariff=await item("POST","revenue/tariffs",maker,{code:"SYN_BILL_LAB_PRICE",name:"Synthetic Performed Examination Price",currency:"IDR",service_kind:"examination",service_code:references.examination.code,price:"10",effective_from:today},201);
  dxTariff=await item("POST","revenue/tariffs/"+dxTariff.id+"/submit",maker,{version:dxTariff.version});dxTariff=await item("POST","revenue/tariffs/"+dxTariff.id+"/approve",checker,{version:dxTariff.version});
  let dxOrder=await item("POST","emr/encounters/"+encounter.id+"/orders",clinician,common({kind:"lab",code:references.examination.code,priority:"routine",instructions:"Synthetic diagnostic billing source only",quantity:"1",requested_at:new Date().toISOString()}),201);dxOrder=await item("POST","emr/orders/"+dxOrder.id+"/submit",clinician,common({version:dxOrder.version}));
  const dx=await item("POST","diagnostics/cases",maker,{...rxContext,idempotency_key:key(),order_id:dxOrder.id,profile_id:dxProfile.id},201);
  const dxRead=()=>call("GET","diagnostics/cases/"+dx.id,maker);
  const dxAction=async(actionName,extra={})=>call("POST","diagnostics/cases/"+dx.id+"/"+actionName,maker,{...rxContext,idempotency_key:key(),version:(await dxRead()).item.version,...(actionName==="results"?{}:actionName==="specimens"?{evidence_ref:evidence}:{reason,evidence_ref:evidence}),...extra},201);
  let specimen=(await dxAction("specimens",{specimen_type:"SYN_SPECIMEN",collected_at:new Date().toISOString()})).item;
  specimen=await item("POST","diagnostics/specimens/"+specimen.id+"/receive",maker,body({version:specimen.version,scanned_barcode:specimen.barcode,occurred_at:new Date().toISOString()}),201);
  await dxAction("start",{scanned_barcode:dx.barcode});await dxAction("perform",{performed_at:new Date().toISOString()});
  let dxResult=(await dxAction("results",{method:"SYN_MANUAL",unit:"SYN_UNIT",reference_range:"SYNTHETIC_NOT_CLINICAL",value:"SYNTHETIC",interpretation:"",report:"Synthetic manual result for billing integration",source:"manual",observed_at:new Date().toISOString(),critical:careReview,critical_summary:careReview?"Synthetic critical source for separate nurse receipt verification":""})).item;
  dxResult=await item("POST","diagnostics/results/"+dxResult.id+"/validate",diagnosticActor,body({version:dxResult.version}),201);
  await call("POST","diagnostics/results/"+dxResult.id+"/release",diagnosticActor,body({version:dxResult.version,validator_staff_id:diagnosticDoctor.staff.id,tariff_id:dxTariff.id}),201);
  const dxChargeID=(await dxRead()).item.charge_snapshot.charge_id;
  const invoiceRead=id=>call("GET",b+"invoices/"+id,maker);
  async function invoice(chargeIDs=[],groups=[]){
    const fresh=await call("POST",b+"invoices",maker,financial({encounter_id:encounter.id,charge_ids:chargeIDs,package_group_ids:groups,due_date:date(7)}),201);
    const issued=await call("POST",b+"invoices/"+fresh.item.id+"/issue",maker,financial({version:fresh.item.version}),201);
    return issued.item;
  }
  let invoiceOfficerFixture;
  if (invoiceOfficerReview) {
    const { exerciseInvoiceOfficer } = await import("./t11-invoice-officer-exercise.mjs");
    invoiceOfficerFixture = await exerciseInvoiceOfficer({call,item,request,expect,sql,maker,clinician,patient,patient2,encounter,facility,unitID,email,login,totp,password,origin,b,financial,date,invoiceRead,sourceA,invoiceOfficerSources,pass,delay,invoiceOfficerUI,root,access,writeFile,unlink});
  }
  let invoiceVoidFixture;
  if (invoiceVoidReview) {
    const { exerciseInvoiceVoid } = await import("./t11-invoice-void-exercise.mjs");
    invoiceVoidFixture = await exerciseInvoiceVoid({call,item,request,expect,sql,maker,checker,clinician,patient,patient2,encounter,facility,unitID,email,login,totp,password,origin,b,financial,date,invoiceRead,invoiceVoidSources,pass,delay,invoiceVoidUI,root,access,writeFile,unlink,makerSecret});
  }
  let draftVoidReviewerFixture;
  if (draftVoidReviewerReview) {
    const { exerciseDraftVoidReviewer } = await import("./t11-draft-void-reviewer-exercise.mjs");
    draftVoidReviewerFixture = await exerciseDraftVoidReviewer({call,item,request,expect,sql,maker,checker,clinician,patient,patient2,encounter,facility,unitID,email,login,totp,password,origin,b,financial,date,invoiceRead,draftVoidReviewerSources,pass,delay,draftVoidReviewerUI,root,access,writeFile,unlink});
  }
  let draftVoidQueueFixture;
  if (draftVoidQueueReview) {
    const { exerciseDraftVoidQueue } = await import("./t11-draft-void-queue-exercise.mjs");
    draftVoidQueueFixture = await exerciseDraftVoidQueue({call,item,request,expect,sql,maker,checker,clinician,patient,patient2,encounter,facility,unitID,email,login,totp,password,origin,b,financial,date,invoiceRead,draftVoidQueueSources,pass,delay,draftVoidQueueUI,root,access,writeFile,unlink});
  }
  const invoiceA=await invoice([sourceA.charge_id]),invoiceB=await invoice([sourceB.charge_id]);
  const diagnosticInvoice=await invoice([dxChargeID]);assert.equal(diagnosticInvoice.net_amount,"10.0000");
  const visit=await call("GET","frontdesk/encounters/"+encounter.id+"/summary",maker);
  assert.equal(visit.invoice.id,diagnosticInvoice.id);
  assert.equal(visit.invoice.status,"issued");
  assert.ok(visit.invoice.updated_at);
  pass("performed and independently released Diagnostics source also invoices through its owner without treating an order as completed service");
  const roleInvoice=roleSource ? await invoice([roleSource.charge_id]) : null;
  const roleUIInvoice=roleUISource ? await invoice([roleUISource.charge_id]) : null;
  const cashierInvoice=cashierSource ? await invoice([cashierSource.charge_id]) : null;
  const cashierUIInvoice=cashierUISource ? await invoice([cashierUISource.charge_id]) : null;
  const recountInvoice=recountSource ? await invoice([recountSource.charge_id]) : null;
  const recountUIInvoice=recountUISource ? await invoice([recountUISource.charge_id]) : null;
  assert.equal(invoiceA.net_amount,"51.0000");assert.equal(invoiceB.patient_amount,"25.0000");assert.equal(invoiceB.payer_amount,"100.0000");assert.equal(invoiceA.ar_mapping_id,ar.id);
  await call("POST","revenue/charges/"+sourceA.charge_id+"/reverse",maker,{idempotency_key:key(),reason},409);
  await call("POST",b+"invoices",maker,financial({encounter_id:encounter.id,charge_ids:[sourceA.charge_id],package_group_ids:[],due_date:date(7)}),409);
  await call("POST",b+"invoices",maker,financial({patient_id:patient2.id,encounter_id:encounter.id,charge_ids:[sourcePack.charge_id],package_group_ids:[],due_date:date(7)}),409);
  const shift=await item("POST",b+"shifts",maker,{idempotency_key:key(),opening_cash:"100",reason,evidence_ref:evidence},201);
  const paymentInput=financial({invoice_id:invoiceA.id,kind:"invoice",party:"patient",method:"cash",amount:"20",shift_id:shift.id,received_at:new Date().toISOString(),external_reference:"SYN_CASH_INTAKE"});
  await call("POST",b+"payments",maker,paymentInput,409);
  assert.equal((await invoiceRead(invoiceA.id)).balance.patient_paid,"0.0000");assert.equal((await call("GET",b+"payments",maker)).items.length,0);
  pass("invoice snapshots preserve source amounts; duplicate/wrong-patient billing and legacy reversal are blocked, missing cash mapping rolls back receipt");
  let cash=await item("POST","finance/cash-mappings",maker,{code:"SYN_BILL_CASH",name:"Synthetic Cash and Deposit Accounts",cash_account:"SYN_CASH",bank_account:"SYN_BANK",deposit_liability_account:"SYN_DEPOSIT",discount_account:"SYN_DISCOUNT"},201);
  await ensureMappingAccounts({ item, call, maker, checker }, cash);
  cash=await item("POST","finance/cash-mappings/"+cash.id+"/submit",maker,{version:cash.version});
  await call("POST","finance/cash-mappings/"+cash.id+"/approve",maker,{version:cash.version},403);
  cash=await item("POST","finance/cash-mappings/"+cash.id+"/approve",checker,{version:cash.version});
  if (invoiceOfficerUI) {
    const { runInvoiceOfficerUI } = await import("./t11-invoice-officer-exercise.mjs");
    await runInvoiceOfficerUI({call,expect,maker,facility,unitID,email,login,totp,password,origin,b,invoiceOfficerFixture,delay,root,access,writeFile,unlink});
  }
  if (cashierRolesReview) {
    const { exerciseCashierRoles } = await import("./t11-cashier-roles-exercise.mjs");
    await exerciseCashierRoles({call,item,request,expect,sql,maker,checker,clinician,patient,patient2,facility,unitID,email,login,totp,password,origin,b,financial,invoiceRead,invoiceA,invoiceB,adminShift:shift,cashierInvoice,cashierUIInvoice,pass,delay,cashierRolesUI,root,access,writeFile,unlink});
  }
  if (shiftRecountReview) {
    const { exerciseShiftRecount } = await import("./t11-shift-recount-exercise.mjs");
    await exerciseShiftRecount({call,item,request,expect,sql,maker,checker,clinician,patient,patient2,facility,unitID,email,login,totp,password,origin,b,financial,invoiceRead,adminShift:shift,recountInvoice,recountUIInvoice,pass,delay,shiftRecountUI,root,access,writeFile,unlink});
  }
  const paid=await Promise.all(Array.from({length:3},()=>request("POST",b+"payments",{session:maker,body:paymentInput})));
  assert.equal(paid.filter(v=>v.response.status===201).length,1);assert.ok(paid.every(v=>[200,201].includes(v.response.status)));
  const cashPayment=paid[0].value.item;assert.ok(paid.every(v=>v.value.item.id===cashPayment.id));assert.equal((await invoiceRead(invoiceA.id)).balance.patient_due,"31.0000");
  const beforeDeposit=await call("GET","finance/receivable-aging",maker);
  await call("GET","finance/receivable-aging",clinician,undefined,403);
  await call("GET","finance/receivable-aging?as_of=2000-01-01",maker,undefined,422);
  const deposit=await call("POST",b+"payments",maker,financial({kind:"deposit",party:"patient",method:"cash",amount:"50",shift_id:shift.id,received_at:new Date().toISOString(),external_reference:"SYN_DEPOSIT"}),201);
  await call("POST",b+"deposit-applications",maker,financial({invoice_id:invoiceA.id,deposit_payment_id:deposit.item.id,amount:"31"}),201);
  assert.equal((await invoiceRead(invoiceA.id)).balance.patient_due,"0.0000");
  const afterDeposit=await call("GET","finance/receivable-aging",maker);
  const whole = value => BigInt(value.replace(/\.0+$/, ""));
  assert.equal(whole(beforeDeposit.total.patient_due)-whole(afterDeposit.total.patient_due),31n);
  assert.equal(whole(beforeDeposit.total.payer_due),whole(afterDeposit.total.payer_due));
  assert.equal(afterDeposit.buckets.length,5);
  assert.deepEqual(Object.keys(afterDeposit.total).sort(),["bucket","invoices","patient_due","payer_due","total_due"]);
  pass("aging reduces only patient receivables for an applied deposit and discloses no invoice or patient identity");
  const depRows=(await call("GET",b+"deposits?patient_id="+patient.id,maker)).items;assert.equal(depRows.find(v=>v.payment_id===deposit.item.id).available_amount,"19.0000");
  const printed=await call("GET",b+"receipts/"+paid[0].value.receipt.id,maker);assert.match(printed,/<html/);
  const native=(await call("GET","finance/settlements?invoice_id="+invoiceA.id,maker)).items;assert.ok(native.length>=2&&native.every(v=>v.status==="native_pending"&&v.total_dr===v.total_cr));
  pass("concurrent partial cash payment produces one receipt; deposit application settles only patient AR and retains unused balance with balanced Finance intents");
  // Follow one real clinical source and one receipt to their separate Finance
  // intents. The intent is evidence to review, not a posted journal.
  const postedCharge=await item("GET","revenue/charges/"+sourceA.charge_id,maker);
  const chargeIntent=await item("GET","finance/intents/"+postedCharge.finance_intent_id,maker);
  assert.equal(chargeIntent.status,"native_pending");
  assert.equal(chargeIntent.source_id,sourceA.charge_id);
  assert.equal(chargeIntent.mapping_id,ar.id);
  assert.equal(chargeIntent.total_dr,chargeIntent.total_cr);
  assert.equal(chargeIntent.net_amount,invoiceA.net_amount);
  const paymentProof=await call("GET",b+"payments/"+cashPayment.id,maker);
  assert.equal(paymentProof.receipt.payment_id,cashPayment.id);
  const receiptIntents=(await call("GET","finance/settlements?payment_id="+cashPayment.id,maker)).items;
  assert.equal(receiptIntents.length,1);
  const receiptIntent=receiptIntents[0];
  assert.equal(receiptIntent.kind,"cash_receipt");
  assert.equal(receiptIntent.status,"native_pending");
  assert.equal(receiptIntent.source_id,cashPayment.id);
  assert.equal(receiptIntent.invoice_id,invoiceA.id);
  assert.equal(receiptIntent.payment_id,cashPayment.id);
  assert.equal(receiptIntent.patient_id,patient.id);
  assert.equal(receiptIntent.cash_mapping_id,cash.id);
  assert.equal(receiptIntent.ar_mapping_id,invoiceA.ar_mapping_id);
  assert.equal(receiptIntent.amount,"20.0000");
  assert.equal(receiptIntent.patient_amount,"20.0000");
  assert.equal(receiptIntent.payer_amount,"0.0000");
  assert.equal(receiptIntent.total_dr,receiptIntent.total_cr);
  assert.ok(receiptIntent.lines.some(line=>line.dimension==="cash"&&line.account_code===cash.cash_account&&line.dr==="20.0000"));
  assert.ok(receiptIntent.lines.some(line=>line.dimension==="patient_ar"&&line.account_code===ar.patient_ar_account&&line.cr==="20.0000"));
  if (cashBindingReview) {
    const {exerciseCashBinding} = await import("./t19-cash-receipt-binding-exercise.mjs");
    await exerciseCashBinding({call,item,request,expect,sql,maker,checker,clinician,facility,unitID,email,login,enroll,password,origin,receiptIntent,cash,deposit,key,pass,root,delay,makerSecret,checkerSecret,ui:process.argv.includes("--cash-binding-ui")});
  }
  const receiptIntentDetail=await item("GET","finance/settlements/"+receiptIntent.id,maker);
  assert.equal(receiptIntentDetail.id,receiptIntent.id);
  await call("GET","finance/settlements/"+receiptIntent.id,clinician,undefined,403);
  pass("invoice and receipt trace to distinct balanced pending Finance intents with historical account mappings and finance-only access");
  if (journalReview) {
    const { exerciseJournal } = await import("./t19-journal-exercise.mjs");
    journalFixture = await exerciseJournal({ call, item, request, expect, sql, maker, checker, clinician,
      facility, chargeIntent, receiptIntent, date, key, pass, ar, cash, email, login, enroll,
      spareChargeID: dxChargeID, raceChargeID: sourcePack.charge_id, patientID: patient.id, uiReview: uiReview || withdrawalReview || nativeLedgerReview });
    if (withdrawalReview) {
      const { exerciseUpgrade } = await import("./t19-journal-upgrade-exercise.mjs");
      await removeLegacyIdentity(sql);
      await sql("DROP VIEW finance.native_ledger_entries,finance.native_ledger_reversals;");
      await exerciseUpgrade({sql, journalID:journalFixture.journal_approved_id, pass,
        migrate: () => command("go",["run","./cmd/migrate"],{commandEnv:{...env,DATABASE_URL:dbURL(process.env.MIGRATOR_DATABASE_URL)},cwd:path.join(root,"backend")})});
      const { exerciseWithdrawal } = await import("./t19-journal-withdraw-exercise.mjs");
      journalFixture = { ...journalFixture, ...(await exerciseWithdrawal({ call, item, request, expect, sql,
        maker, checker, clinician, facility, chargeIntent, journalFixture, date, key, pass, email, login, enroll })) };
      if (precheckReview) {
        const { exercisePrecheck } = await import("./t19-journal-precheck-exercise.mjs");
        await exercisePrecheck({ call, item, request, expect, sql, maker, checker, clinician,
          facility, chargeIntent, journalFixture, date, key, pass, email, login, enroll });
      }
    }
  }
  await call("GET","finance/intents?limit=20&offset=0",maker);
  await call("GET","finance/intents/"+chargeIntent.id,clinician,undefined,403);
  const intentReadAudits = JSON.parse(await sql(`SELECT coalesce(json_agg(json_build_object('actor',actor_id,'facility',facility_id,'action',action,'object_id',object_id,'request_id',request_id,'details',details)),'[]'::json)::text FROM audit.events WHERE facility_id='${facility}' AND action IN ('finance.intents.read','finance.intent.read');`));
  assert.ok(intentReadAudits.some(row=>row.action==="finance.intents.read"&&row.actor===maker.user.id&&row.facility===facility&&row.object_id===""&&row.request_id));
  assert.ok(intentReadAudits.some(row=>row.action==="finance.intent.read"&&row.actor===maker.user.id&&row.facility===facility&&row.object_id===chargeIntent.id&&row.request_id));
  assert.ok(intentReadAudits.every(row=>row.actor!==clinician.user.id&&JSON.stringify(row.details)==="{}"));
  assert.ok(!JSON.stringify(intentReadAudits).includes("Synthetic EMR Patient"));
  // Reads must fail closed if a mandatory audit write fails. The trigger is
  // scoped to the isolated database and removed even if an assertion fails.
  await sql(`CREATE FUNCTION audit.synthetic_block_intent_read() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.action IN ('finance.intents.read','finance.intent.read') THEN RAISE EXCEPTION 'synthetic audit unavailable'; END IF; RETURN NEW; END $$; CREATE TRIGGER synthetic_block_intent_read BEFORE INSERT ON audit.events FOR EACH ROW EXECUTE FUNCTION audit.synthetic_block_intent_read();`);
  try {
    const failedList=await request("GET","finance/intents",{session:maker});
    assert.equal(failedList.response.status,503);assert.equal(failedList.value.items,undefined);
    const failedDetail=await request("GET","finance/intents/"+chargeIntent.id,{session:maker});
    assert.equal(failedDetail.response.status,503);assert.equal(failedDetail.value.item,undefined);
  } finally {
    await sql("DROP TRIGGER synthetic_block_intent_read ON audit.events; DROP FUNCTION audit.synthetic_block_intent_read();");
  }
  pass("posting-intent list and detail audit authorized reads without PHI and fail closed if the audit store fails");
  let pkg=await item("POST","revenue/packages",maker,{code:"SYN_BILL_PACKAGE",name:"Synthetic Completed Service Package",currency:"IDR",price:"20",components:[{service_kind:"drug",service_code:drugA.code,quantity:"1",included:true},{service_kind:"drug",service_code:drugB.code,quantity:"1",included:false}],effective_from:today},201);
  pkg=await item("POST","revenue/packages/"+pkg.id+"/submit",maker,{version:pkg.version});pkg=await item("POST","revenue/packages/"+pkg.id+"/approve",checker,{version:pkg.version});
  let group=await item("POST",b+"package-groups",maker,financial({encounter_id:encounter.id,package_id:pkg.id,quantity:"1",charge_ids:[sourcePack.charge_id],occurred_at:new Date().toISOString()}),201);
  await call("POST",b+"package-groups/"+group.id+"/approve",maker,financial({version:group.version}),403);
  group=await item("POST",b+"package-groups/"+group.id+"/approve",checker,financial({version:group.version}),201);
  let packagePhysicalReturn;
  const worklistPhase = async (phase, extra = {}) => {
    if (!returnWorklistReview) return;
    const { exerciseReturnWorklist } = await import("./t11-return-worklist-exercise.mjs");
    await exerciseReturnWorklist({ phase, call, item, request, expect, sql, maker, checker, clinician, facility, schedule: session,
      email, login, enroll, patient, patient2, invoiceA, invoiceB, packageInvoice: extra.packageInvoice,
      physicalReturn: extra.physicalReturn, packagePhysicalReturn, credit: extra.credit, b, pass });
  };
  await worklistPhase("empty");
  if (returnCandidatesReview || returnWorklistReview) {
    packagePhysicalReturn=(await caseAction(sourcePack.case.id,"returns",{line_id:sourcePack.line.id,quantity:"1",returned_at:new Date().toISOString()})).item;
    if (returnCandidatesReview) {
      const awaitingInvoice=await call("GET",b+`pharmacy-returns/${packagePhysicalReturn.id}/invoices`,maker);
      assert.deepEqual(awaitingInvoice.items,[]);
    }
    await worklistPhase("package_without_invoice");
  }
  const chargeCount=(await call("GET","revenue/charges",maker)).items.length;
  if (invoiceVoidReview) {
    const { exerciseInvoiceVoidPackage } = await import("./t11-invoice-void-exercise.mjs");
    await exerciseInvoiceVoidPackage({call,item,b,financial,date,invoiceRead,group,maker,checker,invoiceVoidFixture,pass});
  }
  if (draftVoidReviewerReview) {
    const { exerciseDraftVoidReviewerPackage } = await import("./t11-draft-void-reviewer-exercise.mjs");
    await exerciseDraftVoidReviewerPackage({call,item,b,financial,date,group,maker,checker,draftVoidReviewerFixture,pass});
  }
  if (draftVoidQueueReview) {
    const { exerciseDraftVoidQueuePackage } = await import("./t11-draft-void-queue-exercise.mjs");
    await exerciseDraftVoidQueuePackage({call,item,b,financial,date,group,maker,checker,draftVoidQueueFixture,pass});
  }
  let packageInvoice;
  if (invoiceOfficerReview) { const { exerciseInvoicePackageGuard } = await import("./t11-invoice-officer-exercise.mjs"); packageInvoice=await exerciseInvoicePackageGuard({call,item,request,expect,b,financial,date,group,maker,email,password,invoiceOfficerFixture,pass}); }
  else packageInvoice=await invoice([], [group.id]);
  assert.equal(packageInvoice.net_amount,"20.0000");assert.equal((await call("GET","revenue/charges",maker)).items.length,chargeCount);
  const packageDetail=await invoiceRead(packageInvoice.id);assert.equal(packageDetail.lines.length,1);assert.equal(packageDetail.lines[0].kind,"package");
  await worklistPhase("package_invoice", { packageInvoice });
  if (returnCandidatesReview) {
    const candidates=await call("GET",b+`pharmacy-returns/${packagePhysicalReturn.id}/invoices`,maker);
    assert.deepEqual(candidates.items.map(row=>row.id),[packageInvoice.id]);
    const packageValuation=await call("GET",b+`invoices/${packageInvoice.id}/return-valuation?return_id=${packagePhysicalReturn.id}`,maker);
    assert.equal(packageValuation.valuation_policy,"manual_package");
    assert.equal(packageValuation.manual_valuation_required,true);
    await call("POST",b+"adjustments",maker,financial({invoice_id:packageInvoice.id,version:packageDetail.item.version,kind:"credit",patient_amount:"1",payer_amount:"0",pharmacy_return_id:packagePhysicalReturn.id,valuation_policy:"proportional_source"}),409);
    pass("package source waits for invoice binding and requires manual package valuation");
  }
  const packageIntents=(await call("GET","finance/settlements?invoice_id="+packageInvoice.id,maker)).items;assert.ok(packageIntents.some(v=>v.kind==="package_adjustment"&&v.patient_amount==="-6.0000"));
  const originalPackageIntent=packageIntents.find(v=>v.kind==="package_adjustment");
  let voidPackage=await item("POST",b+"adjustments",maker,financial({invoice_id:packageInvoice.id,version:packageDetail.item.version,kind:"void",patient_amount:"20",payer_amount:"0"}),201);
  voidPackage=await item("POST",b+"adjustments/"+voidPackage.id+"/approve",checker,financial({version:voidPackage.version}),201);
  assert.equal((await invoiceRead(packageInvoice.id)).item.status,"void");
  await worklistPhase("package_void", { packageInvoice });
  const reversedPackageIntents=(await call("GET","finance/settlements?invoice_id="+packageInvoice.id,maker)).items;
  const packageReversal=reversedPackageIntents.find(v=>v.reversal_of_intent_id===originalPackageIntent.id);assert.ok(packageReversal);
  assert.deepEqual(packageReversal.lines,originalPackageIntent.lines.map(v=>({...v,dr:v.cr,cr:v.dr})));
  assert.equal(packageReversal.cash_mapping_id,originalPackageIntent.cash_mapping_id);assert.equal(packageReversal.ar_mapping_id,originalPackageIntent.ar_mapping_id);
  pass("approved package consolidates fulfilled components once and posts only signed pricing difference; source clinical charges remain immutable");
  const physicalReturn=(await caseAction(sourceA.case.id,"returns",{line_id:sourceA.line.id,quantity:"1",returned_at:new Date().toISOString()})).item;
  await worklistPhase("unreviewed", { physicalReturn, packageInvoice });
  if (returnRolesReview) {
    const roleReturn=(await caseAction(roleSource.case.id,"returns",{line_id:roleSource.line.id,quantity:"1",returned_at:new Date().toISOString()})).item;
    const roleUIReturn=returnRolesUI ? (await caseAction(roleUISource.case.id,"returns",{line_id:roleUISource.line.id,quantity:"1",returned_at:new Date().toISOString()})).item : null;
    const { exerciseReturnRoles } = await import("./t11-return-roles-exercise.mjs");
    await exerciseReturnRoles({call, item, request, expect, sql, maker, checker, clinician, patient, patient2, facility, unitID, email, login, totp, password, origin, b, reason, evidence, financial, invoiceRead, invoiceA, invoiceB, roleReturn, roleInvoice, roleUIReturn, roleUIInvoice, pass, delay, returnRolesUI, root, access, writeFile, unlink});
  }
  if (billingViewerReview) {
    const { exerciseBillingViewer, finishBillingViewer } = await import("./t11-billing-viewer-exercise.mjs");
    const roleFixture = await exerciseBillingViewer({call, request, expect, sql, maker, facility, unitID, email, login, totp, password, origin, b, physicalReturn, invoiceA, patient, pass, delay});
    if (billingViewerUI) {
      const fixture = path.join(root,"work/t11-billing-viewer-ui-fixture.json"), marker = path.join(root,"work/t11-billing-viewer-ui-done");
      try {
        await writeFile(fixture,JSON.stringify({origin,email:email("billing-viewer"),password,totp_secret:roleFixture.secret,return_id:physicalReturn.id,invoice_id:invoiceA.id,patient_id:patient.id}),{mode:0o600,flag:"wx"});
        console.log("BILLING_VIEWER_UI_READY " + origin);
        const deadline=Date.now()+15*60000; let done=false;
        while(Date.now()<deadline){try{await access(marker);done=true;break;}catch{}await delay(1000);}
        if(!done)throw Error("Billing viewer UI handoff timed out");
      } finally { try{await unlink(fixture);}catch{} try{await unlink(marker);}catch{} }
    }
    await finishBillingViewer({call,request,expect,maker,email,password,b,pass,...roleFixture});
  }

  if (returnWorklistUI) {
    const fixture = path.join(root,"work/t11-return-worklist-ui-fixture.json"), marker = path.join(root,"work/t11-return-worklist-ui-done");
    try {
      await writeFile(fixture,JSON.stringify({origin,email:email("maker"),password,totp_secret:makerSecret,return_id:physicalReturn.id,invoice_id:invoiceA.id,patient_id:patient.id}),{mode:0o600,flag:"wx"});
      console.log("RETURN_WORKLIST_UI_READY "+origin);
      const deadline=Date.now()+15*60000; let done=false;
      while(Date.now()<deadline){try{await access(marker);done=true;break;}catch{}await delay(1000);}
      if(!done)throw Error("Return worklist UI handoff timed out");
    } finally { try{await unlink(fixture);}catch{} try{await unlink(marker);}catch{} }
  }
  if (returnCandidatesReview) {
    const { exerciseReturnCandidates } = await import("./t11-return-candidates-exercise.mjs");
    await exerciseReturnCandidates({call, request, expect, sql, maker, clinician, facility, email, login, enroll,
      invoiceRead, physicalReturn, invoiceA, invoiceB, patient2, packageInvoice, packagePhysicalReturn, b, pass});
    if (returnCandidatesUI) {
      const fixture = path.join(root,"work/t11-return-candidates-ui-fixture.json"), marker = path.join(root,"work/t11-return-candidates-ui-done");
      try {
        await writeFile(fixture,JSON.stringify({origin,email:email("maker"),password,totp_secret:makerSecret,pharmacy_case_id:sourceA.case.id,return_id:physicalReturn.id,invoice_id:invoiceA.id,patient_id:patient.id}),{mode:0o600,flag:"wx"});
        console.log("RETURN_CANDIDATES_UI_READY "+origin);
        const deadline=Date.now()+15*60000; let done=false;
        while(Date.now()<deadline){try{await access(marker);done=true;break;}catch{}await delay(1000);}
        if(!done)throw Error("Return candidates UI handoff timed out");
      } finally { try{await unlink(fixture);}catch{} try{await unlink(marker);}catch{} }
    }
  }
  const valuation=await call("GET",b+"invoices/"+invoiceA.id+"/return-valuation?return_id="+physicalReturn.id,maker);
  let credit=await item("POST",b+"adjustments",maker,financial({invoice_id:invoiceA.id,version:(await invoiceRead(invoiceA.id)).item.version,kind:"credit",patient_amount:"26",payer_amount:"0",pharmacy_return_id:physicalReturn.id,valuation_policy:"proportional_source"}),201);
  if (returnWorklistReview) {
    await worklistPhase("pending", { physicalReturn, credit });
    await item("POST",b+"adjustments/"+credit.id+"/reject",checker,financial({version:credit.version}),201);
    await worklistPhase("rejected", { physicalReturn, credit });
    credit=await item("POST",b+"adjustments",maker,financial({invoice_id:invoiceA.id,version:(await invoiceRead(invoiceA.id)).item.version,kind:"credit",patient_amount:"26",payer_amount:"0",pharmacy_return_id:physicalReturn.id,valuation_policy:"proportional_source"}),201);
  }
  await call("POST",b+"adjustments/"+credit.id+"/approve",maker,financial({version:credit.version}),403);
  await call("POST",b+"adjustments/"+credit.id+"/approve",checker,financial({version:credit.version}),201);
  assert.equal((await invoiceRead(invoiceA.id)).balance.patient_refundable,"26.0000");assert.equal((await detail(sourceA.case.id)).returns.find(v=>v.id===physicalReturn.id).financial_status,"reviewed");
  await worklistPhase("approved", { physicalReturn, credit });
  await call("POST",b+"adjustments",maker,financial({invoice_id:invoiceA.id,kind:"credit",patient_amount:"26",payer_amount:"0",pharmacy_return_id:physicalReturn.id,valuation_policy:"proportional_source"}),409);
  async function cashRefund(paymentID,invoiceID,amount){
    let refund=await item("POST",b+"refunds",maker,financial({payment_id:paymentID,invoice_id:invoiceID,amount,method:"cash"}),201);
    await call("POST",b+"refunds/"+refund.id+"/approve",maker,financial({version:refund.version}),403);
    refund=await item("POST",b+"refunds/"+refund.id+"/approve",checker,financial({version:refund.version}),201);
    return item("POST",b+"refunds/"+refund.id+"/execute",maker,financial({version:refund.version,shift_id:shift.id,refunded_at:new Date().toISOString(),recipient_ref:"SYN_REFUND_RECIPIENT"}),201);
  }
  const cashRefundResult = await cashRefund(cashPayment.id,invoiceA.id,"20"); const appliedDepositRefund = await cashRefund(deposit.item.id,invoiceA.id,cashDepositReview?"2":"6"); const secondAppliedDepositRefund = cashDepositReview ? await cashRefund(deposit.item.id,invoiceA.id,"4") : null;
  if(cashBindingReview){const {exerciseCashBindingRefund}=await import("./t19-cash-receipt-binding-exercise.mjs");await exerciseCashBindingRefund({call,maker,receiptIntent,pass});}
  if(cashRefundBindingReview){const {exerciseCashRefundBinding}=await import("./t19-cash-refund-binding-exercise.mjs");await exerciseCashRefundBinding({call,item,request,expect,sql,maker,checker,clinician,facility,unitID,email,login,enroll,password,origin,cashPayment,cashRefundResult,appliedDepositRefund,key,pass,root,delay,makerSecret,checkerSecret,ui:process.argv.includes("--cash-refund-binding-ui"),cutoffReview:cashCutoffReview});}
  if(cashCoverageReview){
    assert.equal((await sql("SELECT count(*) FROM platform.schema_migrations WHERE version=79;")).trim(),"1");
    const {exerciseCashCoverage}=await import("./t19-cash-coverage-exercise.mjs");await exerciseCashCoverage({call,item,request,expect,sql,maker,checker,clinician,facility,unitID,email,login,enroll,password,origin,cashPayment,cashRefundResult,appliedDepositRefund,receiptIntent,deposit,key,pass,root,delay,makerSecret,checkerSecret,ui:process.argv.includes("--cash-coverage-ui")});}
  assert.equal((await invoiceRead(invoiceA.id)).balance.patient_refundable,"0.0000");
  assert.equal((await call("GET",b+"deposits?patient_id="+patient.id,maker)).items.find(v=>v.payment_id===deposit.item.id).available_amount,"19.0000");
  const directDepositRefund=await cashRefund(deposit.item.id,null,"19");
  if(cashDepositReview){const {exerciseCashDeposit}=await import("./t19-cash-deposit-exercise.mjs");await exerciseCashDeposit({call,item,request,expect,sql,maker,checker,clinician,facility,unitID,email,login,enroll,password,origin,deposit,appliedDepositRefund,secondAppliedDepositRefund,directDepositRefund,key,pass,root,delay,makerSecret,checkerSecret,ui:process.argv.includes("--cash-deposit-ui")});}
  assert.equal((await call("GET",b+"deposits?patient_id="+patient.id,maker)).items.find(v=>v.payment_id===deposit.item.id).available_amount,"0.0000");
  await call("POST",b+"refunds",maker,financial({payment_id:deposit.item.id,amount:"1",method:"cash"}),409);
  pass("physical Pharmacy return gets reviewed proportional credit; separate refund approval/execution consumes original cash and applied-deposit entitlements without reopening deposit");
  async function activateProfile(code, payerKind) {
    let profile = await item("POST", c+"profiles", maker, {idempotency_key:key(),code,name:"Synthetic Payer Claim Profile",payer_kind:payerKind,schema_version:"SYN_SCHEMA_1",grouper_version:"SYN_GROUPER_1",required_documents:["clinical_summary","service_detail","payer_authorization","grouper_output"],vclaim_adapter:"manual_reference",eklaim_adapter:"manual_handoff",manual_transport:"manual_handoff",instructions:"Synthetic manual pilot evidence; no external BPJS or grouper"}, 201);
    profile = await item("POST",c+"profiles/"+profile.id+"/submit",maker,{idempotency_key:key(),version:profile.version},201);
    return item("POST",c+"profiles/"+profile.id+"/approve",checker,{idempotency_key:key(),version:profile.version},201);
  }
  const profile=await activateProfile("SYN_CLAIM_PROFILE", "bpjs");
  const otherProfile=await activateProfile("SYN_INS_PROFILE", "insurance");
  const claimRead=id=>call("GET",c+"cases/"+id,maker);
  let claim=await item("POST",c+"cases",maker,claimBody({invoice_id:invoiceB.id,profile_id:profile.id}),201);
  const eligibleProfiles=await call("GET",c+"profiles?status=active&invoice_id="+invoiceB.id,maker);
  assert.ok(eligibleProfiles.items.some(row=>row.id===profile.id));
  assert.ok(!eligibleProfiles.items.some(row=>row.id===otherProfile.id));
  assert.ok(eligibleProfiles.items.every(row=>row.payer_kind==="bpjs"&&row.status==="active"));
  await call("GET",c+"profiles?invoice_id=invalid",maker,undefined,422);
  await call("GET",c+"profiles?invoice_id="+invoiceB.id,clinician,undefined,403);
  assert.deepEqual((await call("GET",c+"cases?invoice_id="+invoiceB.id,maker)).items.map(row=>row.id),[claim.id]);
  assert.deepEqual((await call("GET",c+"cases?invoice_id="+invoiceA.id,maker)).items,[]);
  async function claimAction(id,actionName,extra={},actor=maker){
    const d=await claimRead(id);return call("POST",c+"cases/"+id+"/"+actionName,actor,claimBody({version:d.item.version,...extra}),201);
  }
  const deficits=await call("GET",c+"cases/"+claim.id+"/deficiencies",maker);assert.equal(deficits.ready,false);
  await claimAction(claim.id,"codings",{kind:"diagnosis",code:references.diagnosis.code,position:"primary",source_ref:doc.id});
  await claimAction(claim.id,"documents",{kind:"clinical_summary",reference:doc.id,content_sha256:doc.sha256,notes:"Synthetic final clinical evidence"});
  const billForClaim=await invoiceRead(invoiceB.id);
  await claimAction(claim.id,"documents",{kind:"service_detail",reference:invoiceB.id,content_sha256:billForClaim.content_hash,notes:"Synthetic frozen invoice evidence"});
  const grouperHash=randomBytes(32).toString("hex");
  for(const kind of ["payer_authorization","grouper_output"])await claimAction(claim.id,"documents",{kind,reference:kind==="grouper_output"?"SYN_MANUAL_GROUPER":"SYN_MANUAL_"+kind,content_sha256:kind==="grouper_output"?grouperHash:randomBytes(32).toString("hex"),notes:"Synthetic operator-attested reference, no live partner validation"});
  await claimAction(claim.id,"grouper",{group_code:"SYN_GROUP",description:"Synthetic manual grouping output",amount:"100",schema_version:profile.schema_version,grouper_version:profile.grouper_version,result_ref:"SYN_MANUAL_GROUPER",result_sha256:grouperHash});
  assert.equal((await call("GET",c+"cases/"+claim.id+"/deficiencies",maker)).ready,true);
  let packet=(await claimAction(claim.id,"packets")).item;
  packet=await item("POST",c+"packets/"+packet.id+"/submit",maker,claimBody({version:packet.version}),201);
  await call("POST",c+"packets/"+packet.id+"/approve",maker,claimBody({version:packet.version,variance_confirmed:false}),403);
  packet=await item("POST",c+"packets/"+packet.id+"/approve",checker,claimBody({version:packet.version,variance_confirmed:false}),201);
  const exported=await call("GET",c+"packets/"+packet.id+"/export",maker);assert.equal(exported.delivery.external_delivery_verified,false);
  let handoff=await item("POST",c+"packets/"+packet.id+"/handoffs",maker,claimBody({version:packet.version,external_reference:"SYN_CLAIM_HANDOFF_1",channel:"manual_portal",sent_at:new Date().toISOString()}),201);
  let outcome=await item("POST",c+"handoffs/"+handoff.id+"/outcomes",maker,claimBody({version:handoff.version,outcome:"unknown",external_reference:handoff.external_reference,response_ref:"SYN_PENDING_CHECK",response_sha256:randomBytes(32).toString("hex"),occurred_at:new Date().toISOString()}),201);
  await call("POST",c+"outcomes/"+outcome.id+"/approve",checker,claimBody({version:outcome.version}),201);
  await call("POST",c+"cases/"+claim.id+"/corrections",maker,claimBody({version:(await claimRead(claim.id)).item.version}),409);
  const claimAfterUnknown=await claimRead(claim.id);handoff=claimAfterUnknown.handoffs.find(v=>v.id===handoff.id);
  outcome=await item("POST",c+"handoffs/"+handoff.id+"/outcomes",maker,claimBody({version:handoff.version,outcome:"rejected",external_reference:handoff.external_reference,response_ref:"SYN_REJECTION",response_sha256:randomBytes(32).toString("hex"),occurred_at:new Date().toISOString()}),201);
  await call("POST",c+"outcomes/"+outcome.id+"/approve",checker,claimBody({version:outcome.version}),201);
  await claimAction(claim.id,"corrections");
  let revised=(await claimAction(claim.id,"packets",{correction_reason:"Synthetic corrected version retaining prior packet"})).item;assert.equal(revised.previous_packet_id,packet.id);
  revised=await item("POST",c+"packets/"+revised.id+"/submit",maker,claimBody({version:revised.version}),201);revised=await item("POST",c+"packets/"+revised.id+"/approve",checker,claimBody({version:revised.version,variance_confirmed:false}),201);
  handoff=await item("POST",c+"packets/"+revised.id+"/handoffs",maker,claimBody({version:revised.version,external_reference:"SYN_CLAIM_HANDOFF_2",channel:"manual_portal",sent_at:new Date().toISOString()}),201);
  outcome=await item("POST",c+"handoffs/"+handoff.id+"/outcomes",maker,claimBody({version:handoff.version,outcome:"accepted",external_reference:handoff.external_reference,response_ref:"SYN_ACCEPTED_90",response_sha256:randomBytes(32).toString("hex"),amount:"90",occurred_at:new Date().toISOString()}),201);
  await call("POST",c+"outcomes/"+outcome.id+"/approve",checker,claimBody({version:outcome.version}),201);
  // A single invoice may contain both patient and payer liabilities. Patient
  // cash is not evidence of payer settlement, even when the claim is accepted.
  const patientPart=await item("POST",b+"payments",maker,financial({invoice_id:invoiceB.id,kind:"invoice",party:"patient",method:"cash",amount:"10",shift_id:shift.id,received_at:new Date().toISOString(),external_reference:"SYN_SPLIT_PATIENT_CASH"}),201);
  assert.ok((await call("GET",b+"payments/"+patientPart.id,maker)).receipt?.number);
  const splitBeforePayer=await invoiceRead(invoiceB.id);
  assert.equal(splitBeforePayer.balance.patient_paid,"10.0000");assert.equal(splitBeforePayer.balance.patient_due,"15.0000");
  assert.equal(splitBeforePayer.balance.payer_paid,"0.0000");assert.equal(splitBeforePayer.balance.payer_due,"100.0000");
  await call("POST",c+"cases/"+claim.id+"/reconcile",maker,claimBody({version:(await claimRead(claim.id)).item.version}),409);
  pass("versioned manual claim requires real final diagnosis/invoice evidence and independent review; unknown blocks retry, rejected correction preserves packet chain, patient receipt is not payer settlement");
  await call("POST","admin/users",maker,{email:email("departed"),name:"Synthetic Departed Cashier",password,role:"admin",facility_id:facility,unit_id:unitID},201);
  const departed=await login(email("departed"));await enroll(departed);
  let digitalFixture;
  if(bankDigitalReview){const {setupBankDigital}=await import("./t19-bank-digital-exercise.mjs");digitalFixture=await setupBankDigital({call,item,request,expect,sql,maker,checker,clinician,facility,unitID,email,login,enroll,password,key,pass});}
  let digital=await item("POST",b+"payments",departed,financial({invoice_id:invoiceB.id,kind:"invoice",party:"payer",method:"digital",amount:"40",received_at:new Date().toISOString(),external_reference:"SYN_DIGITAL_PAYER"}),201);
  const dispatch=financial({version:digital.version});
  const sends=await Promise.all(Array.from({length:3},()=>request("POST",b+"payments/"+digital.id+"/dispatch",{session:departed,body:dispatch})));
  assert.ok(sends.every(v=>[200,201].includes(v.response.status)));assert.equal(gatewayCounters.create,1);
  digital=(await call("GET",b+"payments/"+digital.id,maker)).item;assert.equal(digital.status,"unknown");assert.equal((await invoiceRead(invoiceB.id)).balance.payer_paid,"0.0000");
  if(bankDigitalReview){const rows=await call("GET",`finance/cash-bank-accounts/${digitalFixture.a.id}/receipts`,maker);assert.ok(!rows.items.some(x=>x.payment_id===digital.id),"unknown provider payment must not be a candidate");const pendingIntents=(await call("GET",`finance/settlements?payment_id=${digital.id}`,maker)).items;assert.equal(pendingIntents.length,0,"unknown provider result must not create settlement");await call("POST",`finance/cash-bank-accounts/${digitalFixture.a.id}/receipts/${digital.id}/bind`,maker,{request_key:key(),evidence_ref:"Synthetic unknown provider evidence"},404);}
  const event={kind:"payment",event_id:"SYN_SIGNED_PAYMENT_EVENT_1",facility_id:facility,payment_id:digital.id,external_id:"SYN_PAYMENT_"+digital.id,status:"confirmed",amount:"40.0000",currency:"IDR",evidence_ref:"SYN_PRIVATE_CALLBACK_EVIDENCE",occurred_at:new Date().toISOString()};
  const unsigned=await providerEvent(event,{badSignature:true});assert.ok([401,403].includes(unsigned.response.status));
  expect(await providerEvent({...event,event_id:"SYN_BAD_AMOUNT_EVENT",amount:"41.0000"}),409,"signed callback wrong amount");
  await call("PATCH","admin/users/"+departed.user.id,maker,{active:false});
  const callbacks=await Promise.all(Array.from({length:3},()=>providerEvent(event)));assert.equal(callbacks.filter(v=>v.response.status===201).length,1);assert.ok(callbacks.every(v=>[200,201].includes(v.response.status)));
  assert.equal((await invoiceRead(invoiceB.id)).balance.payer_paid,"40.0000");
  const verifiedIntent=(await call("GET","finance/settlements?payment_id="+digital.id,maker)).items[0];assert.equal(verifiedIntent.verified_provider,gatewayProvider);
  expect(await providerEvent({...event,event_id:"SYN_CONFLICTING_FINAL",status:"failed"}),409,"terminal callback conflict");
  await call("POST",b+"payments",maker,financial({invoice_id:invoiceB.id,kind:"invoice",party:"payer",method:"cash",amount:"50",shift_id:shift.id,received_at:new Date().toISOString(),external_reference:"SYN_PAYER_CASH"}),201);
  await claimAction(claim.id,"reconcile");
  const settledClaim=await claimRead(claim.id);assert.equal(settledClaim.item.status,"paid");
  const splitSettled=await invoiceRead(invoiceB.id);
  assert.equal(splitSettled.balance.payer_due,"10.0000");assert.equal(splitSettled.balance.payer_paid,"90.0000");
  assert.equal(splitSettled.balance.patient_due,"15.0000");assert.equal(splitSettled.balance.patient_paid,"10.0000");
  pass("signed local gateway remains unknown until verified evidence; payer receipts settle accepted claim while separate patient and payer balances stay visible");
  const payerCredit=await item("POST",b+"adjustments",maker,financial({invoice_id:invoiceB.id,kind:"credit",patient_amount:"0",payer_amount:"20"}),201);
  await call("POST",b+"adjustments/"+payerCredit.id+"/approve",checker,financial({version:payerCredit.version}),201);
  const stalePaid=await claimRead(claim.id);assert.equal(stalePaid.item.stored_status,"paid");assert.equal(stalePaid.item.status,"accepted");assert.equal(stalePaid.item.settlement_status,"reconciliation_required");
  let digitalRefund=await item("POST",b+"refunds",maker,financial({payment_id:digital.id,invoice_id:invoiceB.id,amount:"10",method:"digital"}),201);
  digitalRefund=await item("POST",b+"refunds/"+digitalRefund.id+"/approve",checker,financial({version:digitalRefund.version}),201);
  await call("POST",b+"refunds/"+digitalRefund.id+"/dispatch",maker,financial({version:digitalRefund.version}),201);
  digitalRefund=(await call("GET",b+"refunds/"+digitalRefund.id,maker)).item;assert.equal(digitalRefund.status,"unknown");
  await call("POST",b+"refunds/"+digitalRefund.id+"/reconcile",maker,financial({version:digitalRefund.version}),201);
  assert.equal((await invoiceRead(invoiceB.id)).balance.payer_paid,"80.0000");assert.equal((await invoiceRead(invoiceB.id)).balance.payer_refundable,"0.0000");
  assert.equal(gatewayCounters.refund,1);assert.equal(gatewayCounters.lookup,1);assert.deepEqual(gatewayFailures,[]);
  if(bankDigitalReview){
    let digitalDeposit=await item("POST",b+"payments",maker,financial({kind:"deposit",party:"patient",method:"digital",amount:"17",received_at:new Date().toISOString(),external_reference:"SYN_DIGITAL_DEPOSIT"}),201);
    await call("POST",b+"payments/"+digitalDeposit.id+"/dispatch",maker,financial({version:digitalDeposit.version}),201);
    digitalDeposit=(await call("GET",b+"payments/"+digitalDeposit.id,maker)).item;assert.equal(digitalDeposit.status,"unknown");
    expect(await providerEvent({kind:"payment",event_id:"SYN_DIGITAL_DEPOSIT_EVENT_1",facility_id:facility,payment_id:digitalDeposit.id,external_id:"SYN_PAYMENT_"+digitalDeposit.id,status:"confirmed",amount:"17.0000",currency:"IDR",evidence_ref:"SYN_PRIVATE_CALLBACK_EVIDENCE",occurred_at:new Date().toISOString()}),201,"verified digital deposit callback");
    let digitalDepositRefund=await item("POST",b+"refunds",maker,financial({payment_id:digitalDeposit.id,amount:"4",method:"digital"}),201);
    digitalDepositRefund=await item("POST",b+"refunds/"+digitalDepositRefund.id+"/approve",checker,financial({version:digitalDepositRefund.version}),201);
    await call("POST",b+"refunds/"+digitalDepositRefund.id+"/dispatch",maker,financial({version:digitalDepositRefund.version}),201);
    digitalDepositRefund=(await call("GET",b+"refunds/"+digitalDepositRefund.id,maker)).item;assert.equal(digitalDepositRefund.status,"unknown");
    await call("POST",b+"refunds/"+digitalDepositRefund.id+"/reconcile",maker,financial({version:digitalDepositRefund.version}),201);
    await call("POST",b+"deposit-applications",maker,financial({invoice_id:invoiceB.id,deposit_payment_id:digitalDeposit.id,amount:"5"}),201);
    const patientCredit=await item("POST",b+"adjustments",maker,financial({invoice_id:invoiceB.id,kind:"credit",patient_amount:"12",payer_amount:"0"}),201);
    await call("POST",b+"adjustments/"+patientCredit.id+"/approve",checker,financial({version:patientCredit.version}),201);
    let allocatedDigitalRefund=await item("POST",b+"refunds",maker,financial({payment_id:digitalDeposit.id,invoice_id:invoiceB.id,amount:"2",method:"digital"}),201);
    allocatedDigitalRefund=await item("POST",b+"refunds/"+allocatedDigitalRefund.id+"/approve",checker,financial({version:allocatedDigitalRefund.version}),201);
    await call("POST",b+"refunds/"+allocatedDigitalRefund.id+"/dispatch",maker,financial({version:allocatedDigitalRefund.version}),201);
    allocatedDigitalRefund=(await call("GET",b+"refunds/"+allocatedDigitalRefund.id,maker)).item;assert.equal(allocatedDigitalRefund.status,"unknown");
    await call("POST",b+"refunds/"+allocatedDigitalRefund.id+"/reconcile",maker,financial({version:allocatedDigitalRefund.version}),201);
    const {exerciseBankDigital}=await import("./t19-bank-digital-exercise.mjs");await exerciseBankDigital({call,item,request,expect,sql,maker,checker,clinician,facility,unitID,email,login,enroll,password,origin,digital,digitalRefund,digitalDeposit,digitalDepositRefund,allocatedDigitalRefund,digitalFixture,key,pass,root,delay,makerSecret,checkerSecret,ui:process.argv.includes("--bank-digital-ui")});
    if(bankCutoffReview){const {exerciseBankCutoff}=await import("./t19-bank-cutoff-exercise.mjs");await exerciseBankCutoff({call,item,request,expect,sql,maker,checker,clinician,facility,unitID,email,login,enroll,password,origin,digital,digitalRefund,digitalFixture,key,pass,root,delay,makerSecret,checkerSecret,ui:process.argv.includes("--bank-cutoff-ui")});}
    if(bankStatementReview){const {exerciseBankStatement}=await import("./t19-bank-statement-exercise.mjs");await exerciseBankStatement({call,item,request,expect,sql,maker,checker,clinician,facility,unitID,email,login,enroll,password,origin,digital,digitalRefund,digitalFixture,key,pass,root,databaseName,delay,makerSecret,checkerSecret,ui:process.argv.includes("--bank-statement-ui")});}
    if(bankWorklistReview){const {exerciseBankWorklist}=await import("./t19-bank-worklist-exercise.mjs");await exerciseBankWorklist({call,item,request,expect,sql,maker,checker,clinician,facility,unitID,email,login,enroll,password,origin,digital,digitalRefund,digitalFixture,key,pass,root,databaseName,delay,makerSecret,checkerSecret,ui:process.argv.includes("--bank-worklist-ui")});}
    if(bankBatchReview){const {exerciseBankBatch}=await import("./t19-bank-batch-exercise.mjs");await exerciseBankBatch({call,item,request,expect,sql,maker,checker,clinician,facility,unitID,email,login,enroll,password,origin,digital,digitalRefund,digitalDeposit,digitalDepositRefund,allocatedDigitalRefund,digitalFixture,key,pass,root,databaseName,delay,makerSecret,checkerSecret,ui:process.argv.includes("--bank-batch-ui")});}
    if(bankFeeReview){const {exerciseBankFee}=await import("./t19-bank-fee-exercise.mjs");await exerciseBankFee({call,item,request,expect,sql,maker,checker,clinician,facility,unitID,email,login,enroll,password,origin,digital,digitalRefund,digitalDeposit,digitalDepositRefund,allocatedDigitalRefund,digitalFixture,key,pass,root,databaseName,delay,makerSecret,checkerSecret,ui:process.argv.includes("--bank-fee-ui")});}
  }
  if(cashRefundBindingReview){
    const extraCredit=await item("POST",b+"adjustments",maker,financial({invoice_id:invoiceB.id,kind:"credit",patient_amount:"0",payer_amount:"10"}),201);
    await call("POST",b+"adjustments/"+extraCredit.id+"/approve",checker,financial({version:extraCredit.version}),201);
    const cashFromDigital=await cashRefund(digital.id,invoiceB.id,"10");
    const {exerciseCashRefundFromDigital}=await import("./t19-cash-refund-binding-exercise.mjs");
    await exerciseCashRefundFromDigital({call,item,maker,checker,digital,cashFromDigital,key,pass});
  }

  const shiftRead=await call("GET",b+"shifts/"+shift.id,maker);
  const expectedCash=shiftRead.totals.expected_cash;
  let closing=await item("POST",b+"shifts/"+shift.id+"/close",maker,{idempotency_key:key(),version:shiftRead.item.version,counted_cash:expectedCash,reason,evidence_ref:evidence},201);
  await call("POST",b+"shifts/"+shift.id+"/approve-close",maker,{idempotency_key:key(),version:closing.version,reason,evidence_ref:evidence},403);
  await call("POST",b+"shifts/"+shift.id+"/approve-close",checker,{idempotency_key:key(),version:closing.version,reason,evidence_ref:evidence},201);
  const reconciliation=await call("GET",b+"reconciliation?invoice_id="+invoiceB.id,maker);assert.equal(reconciliation.consistent,true);
  pass("credit invalidates current paid-claim assertion; approved digital refund stays unknown until signed lookup and cash shift closes through independent review");
  const audit=await sql("SELECT coalesce(jsonb_agg(details)::text,'[]') FROM audit.events WHERE facility_id='"+facility+"';");
  for(const marker of [evidence,"SYN_PRIVATE_BILLING_REVIEW","SYN_PRIVATE_CALLBACK_EVIDENCE","SYN_PRIVATE_GATEWAY_EVIDENCE"])assert.ok(!audit.includes(marker));
  pass("financial history preserves source evidence while generic audit omits private narratives; no GL, BPJS or live grouper success is simulated");
  if (billingMrnReview) {
    const {exerciseBillingMrn} = await import("./t11-billing-mrn-exercise.mjs");
    await exerciseBillingMrn({call,item,request,expect,sql,maker,checker,clinician,patient,patient2,patient3,encounter,facility,unitID,email,login,totp,password,origin,b,financial,date,createPatient,billingMrnSources,billingMrnOtherSources,billingMrnOtherEncounter,pass,delay,billingMrnUI,root,access,writeFile,unlink});
  }
  if (journalLinkReview) {
    const {exerciseJournalLink} = await import("./t19-journal-link-exercise.mjs");
    await exerciseJournalLink({call,item,request,expect,sql,maker,checker,clinician,facility,chargeIntent,receiptIntent,journalFixture,date,key,pass,email,login,enroll,origin,password,makerSecret,root,access,writeFile,unlink,delay,journalLinkUI,setLinkFixtureCreated:(created)=>{journalLinkFixtureCreated=created;}});
  }
  if (journalQueueReview) {
    const { exerciseJournalQueue } = await import("./t19-journal-queue-exercise.mjs");
    await exerciseJournalQueue({call,item,request,expect,sql,maker,checker,clinician,facility,chargeIntent,receiptIntent,journalFixture,date,key,pass,email,login,enroll,origin,password,makerSecret,root,access,writeFile,unlink,delay,journalQueueUI,setQueueFixtureCreated:(created)=>{journalQueueFixtureCreated=created;}});
  }
  if (nativePostingReview) {
    const {exerciseNativePosting} = await import("./t19-native-post-exercise.mjs");
    await exerciseNativePosting({call,item,sql,maker,checker,clinician,facility,chargeIntent,receiptIntent,journalFixture,date,key,pass,command,env,dbURL,root});
  }
  if (nativeReversalReview) {
    const {exerciseNativeReversal} = await import("./t19-native-reversal-exercise.mjs");
    await exerciseNativeReversal({call,item,request,expect,sql,maker,checker,clinician,facility,chargeIntent,receiptIntent,journalFixture,date,key,pass,env,dbURL,root,origin,email,password,makerSecret,access,writeFile,unlink,delay,nativeReversalUI,login,enroll,command,setReversalFixtureCreated:(created)=>{nativeReversalFixtureCreated=created;},setReconciliationFixtureCreated:(created)=>{nativeReconciliationFixtureCreated=created;},setMovementFixtureCreated:(created)=>{nativeMovementFixtureCreated=created;},setProposalFixtureCreated:(created)=>{proposalFixtureCreated=created;}});
  }
  if (nativeLedgerReview && !nativePostingReview && !nativeReversalReview) {
    const {exerciseNativeLedger} = await import("./t19-native-ledger-exercise.mjs");
    await exerciseNativeLedger({call,item,request,expect,sql,maker,checker,clinician,facility,chargeIntent,receiptIntent,journalFixture,date,key,pass,email,login,enroll,origin,password,makerSecret,root,access,writeFile,unlink,delay,nativeLedgerUI,setFixtureCreated:(created)=>{nativeLedgerFixtureCreated=created;}});
  }
  if (stagedUpgrade) assert.equal((await fetch(apiOrigin+"/health/ready")).status,200);
  console.log(JSON.stringify({status:"passed",phase:withdrawalReview?"t19_withdraw":journalReview?"t19_journal":coordinatorReview?"baseline_integration":"t11",database:databaseName,checks:results.length,synthetic_data_only:true,payment_adapter:"signed_local_protocol",claims_transport:"manual_handoff",external_vendor_delivery:false,posting_status:"native_pending"},null,2));
  if(uiReview||coordinatorReview){
    const uiA=await fulfilled(drugA,"1.0000",late,tariffA.id),uiInvoice=await invoice([uiA.charge_id]);
    const uiB=await fulfilled(drugB,"1.0000",batchB,coveredTariff.id,coverage),uiPayerInvoice=await invoice([uiB.charge_id]);
    const uiClaim=await item("POST",c+"cases",maker,claimBody({invoice_id:uiPayerInvoice.id,profile_id:profile.id}),201);
    let unclaimedInvoice;
    if(uiReview){
      const covered=await fulfilled(drugB,"1.0000",batchB,coveredTariff.id,coverage);
      unclaimedInvoice=await invoice([covered.charge_id]);
    }
    const careRoutine=careReview?await fulfilled(drugA,"12.0000",late,tariffA.id):uiA;
    const careStop=careReview?await fulfilled(drugA,"1.0000",late,tariffA.id,{},"2.0000"):uiA;
    try{await unlink(reviewDonePath);}catch{}
    await writeFile(uiFixturePath,JSON.stringify({origin,email:email("maker"),password,totp_secret:makerSecret,reviewer_email:email("checker"),reviewer_totp_secret:checkerSecret,sample_invoice_id:uiInvoice.id,sample_unclaimed_invoice_id:unclaimedInvoice?.id,sample_claim_case_id:uiClaim.id,sample_diagnosis_code:references.diagnosis.code,sample_final_document_id:doc.id,database:databaseName,sample_patient_mrn:patient.mrn,...(journalReview?journalFixture:{}),...(coordinatorReview?{api_origin:apiOrigin,facility_id:facility,unit_id:unitID,files_dir:env.FILE_STORAGE_DIR,clinician_email:email("clinician"),clinician_totp_secret:clinicianSecret,patient_id:patient.id,encounter_id:encounter.id,source_invoice_id:invoiceB.id,doctor_staff_id:doctor.staff.id,action_code:procedure.code,...(careReview?{routine_order_id:careRoutine.case.order_id,routine_preparation_id:careRoutine.prep.id,routine_case_id:careRoutine.case.id,routine_line_id:careRoutine.line.id,stop_order_id:careStop.case.order_id,stop_preparation_id:careStop.prep.id,stop_case_id:careStop.case.id,drug_code:drugA.code,drug_quantity_unit:drugA.dispense_unit,floor_stock_batch_id:late.id,floor_stock_location_id:loc.id,maker_pharmacist_staff_id:makerPharmacist.staff.id,reviewer_pharmacist_staff_id:checkerPharmacist.staff.id,pharmacy_action_code:action.code,pharmacy_policy_id:policy.id,drug_tariff_id:tariffA.id}: {})}: {})}),{mode:0o600,flag:"wx"});uiFixtureCreated=true;
    console.log((careReview?"CARE_BASELINE_READY ":adtReview?"ADT_SCENARIO_READY ":pilotReview?"PILOT_SCENARIO_READY ":"UI_REVIEW_READY ")+origin);const deadline=Date.now()+(coordinatorReview?30:15)*60000;let done=false;while(Date.now()<deadline){try{await access(reviewDonePath);done=true;break;}catch{}await delay(1000);}if(!done)throw Error("Bounded synthetic review handoff timed out");
  }
}catch(error){console.error(error instanceof Error?error.stack:"T11 smoke failed");console.error(JSON.stringify({status:"failed",database:databaseName,checks:results.length,synthetic_data_only:true}));process.exitCode=1;}
finally{await cleanupScenario();}

