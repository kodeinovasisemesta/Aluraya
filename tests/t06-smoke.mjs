#!/usr/bin/env node
// T06: real browser-origin Next proxy -> Go -> fresh PostgreSQL database.
// All users, organization and clinical references are synthetic. No credentials
// are logged, no existing database is reset/deleted, and no external API is used.
import assert from "node:assert/strict";
import { spawn } from "node:child_process";
import { createHmac, randomBytes, randomUUID } from "node:crypto";
import { access, mkdir, mkdtemp, readFile, unlink, writeFile } from "node:fs/promises";
import { createServer } from "node:net";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { setTimeout as delay } from "node:timers/promises";

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
try { process.loadEnvFile(path.join(root, ".env")); } catch { throw new Error("Create .env with make env before running T06 smoke."); }
const runID = `${Date.now()}_${randomBytes(4).toString("hex")}`;
const databaseName = `aluraya_t06_${runID}_test`;
assert.match(databaseName, /^aluraya_t06_[0-9]+_[a-f0-9]+_test$/);
const apiPort = Number(process.env.T06_API_PORT ?? 8088), webPort = Number(process.env.T06_WEB_PORT ?? 3105);
for (const port of [apiPort, webPort]) assert.ok(Number.isInteger(port) && port > 1024 && port < 65536);
assert.notEqual(apiPort, webPort);
const origin = `http://127.0.0.1:${webPort}`, apiOrigin = `http://127.0.0.1:${apiPort}`;
const compose = ["compose", "--env-file", path.join(root, ".env"), "-f", path.join(root, "deploy/compose.yaml")];
const children = [], results = [];
const loketReview = process.argv.includes("--loket-review");
const uiReview = loketReview || process.argv.includes("--ui-review");
const uiPrefix = loketReview ? "loket" : "t06";
const uiFixturePath = path.join(root, "work", uiPrefix + "-ui-fixture.json"), uiDonePath = path.join(root, "work", uiPrefix + "-ui-done");
let uiFixtureCreated = false;
const password = randomBytes(24).toString("base64url");
const facility = randomUUID(), unitID = randomUUID();
const email = (role) => `t06-${role}-${runID}@example.test`;
function dbURL(value) {
  const url = new URL(value); assert.ok(["localhost", "127.0.0.1"].includes(url.hostname));
  url.pathname = `/${databaseName}`; return url.toString();
}
const env = {
  ...process.env, APP_ENV: "test", APP_VERSION: "t06-smoke", HTTP_ADDR: `127.0.0.1:${apiPort}`,
  DATABASE_URL: dbURL(process.env.DATABASE_URL), MIGRATIONS_DIR: path.join(root, "migrations"),
  TRUSTED_ORIGINS: origin, REQUIRE_ADMIN_MFA: "true", SESSION_TTL: "1h", LOG_LEVEL: "error",
  INTERNAL_API_URL: apiOrigin, NEXT_DIST_DIR: ".next-t06-smoke", PORT: String(webPort),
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
    const server = createServer(); server.once("error", () => reject(new Error(`Port ${port} occupied; choose T06_API_PORT/T06_WEB_PORT`)));
    server.listen(port, "127.0.0.1", () => server.close(resolve));
  });
}
async function ready(url, child) {
  const deadline = Date.now() + 120000;
  while (Date.now() < deadline) {
    if (child.exitCode !== null) throw new Error("T06 server exited before readiness");
    try { if ((await fetch(url, { signal: AbortSignal.timeout(2000) })).ok) return; } catch {}
    await delay(350);
  }
  throw new Error("T06 readiness timed out");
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


try {
  await portFree(apiPort); await portFree(webPort);
  await sql('CREATE DATABASE "'+databaseName+'";',"postgres");
  await sql('REVOKE ALL ON DATABASE "'+databaseName+'" FROM PUBLIC; GRANT CONNECT, CREATE ON DATABASE "'+databaseName+'" TO aluraya_migrator; GRANT CONNECT ON DATABASE "'+databaseName+'" TO aluraya_runtime; REVOKE CREATE ON SCHEMA public FROM PUBLIC; REVOKE ALL ON SCHEMA public FROM aluraya_runtime; CREATE SCHEMA platform AUTHORIZATION aluraya_migrator; GRANT USAGE ON SCHEMA platform TO aluraya_runtime; ALTER DEFAULT PRIVILEGES FOR ROLE aluraya_migrator IN SCHEMA platform GRANT SELECT ON TABLES TO aluraya_runtime; ALTER DEFAULT PRIVILEGES FOR ROLE aluraya_migrator REVOKE EXECUTE ON FUNCTIONS FROM PUBLIC;');
  await command("go",["run","./cmd/migrate"],{commandEnv:{...env,DATABASE_URL:dbURL(process.env.MIGRATOR_DATABASE_URL)},cwd:path.join(root,"backend")});
  await mkdir(path.join(root,"work"),{recursive:true});env.FILE_STORAGE_DIR=await mkdtemp(path.join(root,"work/t06-smoke-files-"));
  const bootstrapEnv={...env,BOOTSTRAP_EMAIL:email("maker"),BOOTSTRAP_NAME:"Synthetic Frontdesk Maker",BOOTSTRAP_FACILITY_ID:facility,BOOTSTRAP_UNIT_ID:unitID};delete bootstrapEnv.BOOTSTRAP_PASSWORD;delete bootstrapEnv.BOOTSTRAP_PASSWORD_FILE;
  await command("go",["run","./cmd/bootstrap"],{commandEnv:bootstrapEnv,cwd:path.join(root,"backend"),input:password+"\n"});
  const api=launch("go",["run","./cmd/api"],path.join(root,"backend"));await ready(apiOrigin+"/health/ready",api);
  const web=launch("npm",["run","dev","--workspace","@aluraya/web","--","--hostname","127.0.0.1","--port",String(webPort)],root);await ready(origin+"/health",web);
  expect(await request("GET","frontdesk/bookings"),401,"anonymous bookings");
  const maker=await login(email("maker"));await call("GET","frontdesk/bookings",maker,undefined,403);await enroll(maker);
  await call("POST","admin/users",maker,{email:email("checker"),name:"Synthetic Frontdesk Reviewer",password,role:"admin",facility_id:facility,unit_id:unitID},201);
  const checker=await login(email("checker")),checkerSecret=await enroll(checker);
  await call("POST","admin/users",maker,{email:email("clinician"),name:"Synthetic Frontdesk Doctor Account",password,role:"clinician",facility_id:facility,unit_id:unitID},201);
  const clinician=await login(email("clinician"));await call("GET","frontdesk/encounters",clinician,undefined,403);await call("GET","frontdesk/queue/display",clinician,undefined,403);
  expect(await request("POST","frontdesk/schedules",{session:maker,csrf:"bad",body:{}}),403,"schedule CSRF");
  pass("fresh migrations, real proxy, administrator MFA, staff role and CSRF boundaries");
  await item("POST","master/organization/facilities",maker,{code:"SYN_FD",name:"Synthetic Frontdesk Facility"},201);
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
  const patient=await createPatient("Synthetic Frontdesk Patient One"),patient2=await createPatient("Synthetic Frontdesk Patient Two"),patient3=await createPatient("Synthetic Frontdesk Patient Three");
  const guarantor=await item("POST","revenue/guarantors",maker,{code:"SYN_FD_BPJS",name:"Synthetic BPJS Reference",kind:"bpjs"},201);
  pass("owner APIs use approved catalog, doctor assignments, credentials, privileges and MPI references");
  // Same-day duplicate and check-in assertions must use today's WIB date.
  // Fit the short sessions before midnight; wait for the next date only when
  // too little time remains to create and exercise valid future sessions.
  const wibDayEnd=()=>{const local=new Date(Date.now()+7*60*60*1000);return Date.UTC(local.getUTCFullYear(),local.getUTCMonth(),local.getUTCDate()+1)-7*60*60*1000;};
  let midnight=wibDayEnd();
  while(midnight-Date.now()<5*60*1000){console.log("Waiting for a full WIB service-day window for T06 fixtures");await delay(Math.min(midnight-Date.now()+1000,60000));midnight=wibDayEnd();}
  const baseTime=Date.now(),shortMinute=Math.min(60000,(midnight-baseTime-2*60*1000)/120);
  const tomorrowNine=midnight+9*60*60*1000;
  const at=(minutes)=>new Date(minutes>=1440?tomorrowNine+(minutes-1440)*60000:baseTime+minutes*shortMinute).toISOString();
  async function createSchedule(code,start,end,quota=1,doctorStaff=doctor.staff.id) {
    let row=await item("POST","frontdesk/schedules",maker,{code,name:"Synthetic "+code,unit_id:unitID,doctor_staff_id:doctorStaff,action_code:procedure.code,starts_at:at(start),ends_at:at(end),quota},201);
    return item("POST","frontdesk/schedules/"+row.id+"/publish",maker,{version:row.version});
  }
  let schedule=await createSchedule("SYN_FD_LAST",10,35);
  let schedule2=await createSchedule("SYN_FD_NEXT",40,70,4);
  let future=await createSchedule("SYN_FD_FUTURE",1450,1480,3);
  // Publish the UI session while its start time is still in the future, before the Go race suite.
  const loketSession = loketReview ? await createSchedule("SYN_LOKET_UI", 2, 120, 100, doctor2.staff.id) : null;
  const unqualified=await item("POST","people/staff",maker,{employee_code:"SYN_FD_UNQUALIFIED",name:"Synthetic Unqualified Doctor",profession:"doctor"},201);
  await call("POST","frontdesk/schedules",maker,{code:"SYN_FD_BAD",name:"Invalid doctor",unit_id:unitID,doctor_staff_id:unqualified.id,action_code:procedure.code,starts_at:at(90),ends_at:at(110),quota:1},422);
  let overlapping=await item("POST","frontdesk/schedules",maker,{code:"SYN_FD_OVERLAP",name:"Overlapping draft",unit_id:unitID,doctor_staff_id:doctor.staff.id,action_code:procedure.code,starts_at:at(15),ends_at:at(30),quota:2},201);
  await call("POST","frontdesk/schedules/"+overlapping.id+"/publish",maker,{version:overlapping.version},409);
  pass("published one-off sessions validate doctor eligibility and reject overlapping published sessions");
  function bookingInput(person,sessionID=schedule.id,extra={}) {
    return {idempotency_key:randomUUID(),schedule_id:sessionID,patient_id:person.id,expected_patient_version:person.version,identity_confirmed:true,referral:{kind:"self",source:"",reference:""},verification:{status:"pending",source:"staff_intake",reference:"",reason:"Awaiting local administrative review"},priority:"normal",priority_reason:"",...extra};
  }
  const input1=bookingInput(patient),input2=bookingInput(patient2);
  const race=await Promise.all([request("POST","frontdesk/bookings",{session:maker,body:input1}),request("POST","frontdesk/bookings",{session:maker,body:input2})]);
  assert.deepEqual(race.map(r=>r.response.status).sort(),[201,409]);
  const winnerIndex=race.findIndex(r=>r.response.status===201),winner=winnerIndex===0?patient:patient2,loser=winnerIndex===0?patient2:patient,winningInput=winnerIndex===0?input1:input2;
  let booking=race[winnerIndex].value.item;
  assert.equal((await call("POST","frontdesk/bookings",maker,winningInput)).item.id,booking.id);
  await call("POST","frontdesk/bookings",maker,{...winningInput,priority:"priority",priority_reason:"Changed request at same key"},409);
  await call("POST","frontdesk/bookings",maker,bookingInput(winner,schedule2.id),409);
  assert.equal((await call("GET","frontdesk/bookings",maker)).items.length,1);
  pass("concurrent final-slot booking has one winner; exact retry replays and duplicate patient/key conflicts reject");
  booking=await item("POST","frontdesk/bookings/"+booking.id+"/reschedule",maker,{version:booking.version,idempotency_key:randomUUID(),reason:"Synthetic patient requested another session",target_schedule_id:schedule2.id,expected_patient_version:winner.version,identity_confirmed:true});
  assert.equal(booking.schedule_id,schedule2.id);
  let freed=await item("POST","frontdesk/bookings",maker,bookingInput(loser,schedule.id),201);
  await call("POST","frontdesk/bookings/"+freed.id+"/no-show",maker,{version:freed.version,idempotency_key:randomUUID(),reason:"Synthetic premature no-show test"},409);
  freed=await item("POST","frontdesk/bookings/"+freed.id+"/cancel",maker,{version:freed.version,idempotency_key:randomUUID(),reason:"Synthetic booking cancellation before check-in"});
  booking=await item("POST","frontdesk/bookings/"+booking.id+"/confirm",maker,{version:booking.version,idempotency_key:randomUUID(),reason:"Synthetic attendance confirmation"});
  const checkin={version:booking.version,idempotency_key:randomUUID(),patient_id:winner.id,expected_patient_version:winner.version,identity_confirmed:true};
  await call("POST","frontdesk/bookings/"+booking.id+"/check-in",maker,{...checkin,patient_id:loser.id},409);
  await call("POST","frontdesk/bookings/"+booking.id+"/check-in",maker,{...checkin,identity_confirmed:false},422);
  const checks=await Promise.all(Array.from({length:4},()=>request("POST","frontdesk/bookings/"+booking.id+"/check-in",{session:maker,body:checkin})));
  assert.equal(checks.filter(r=>r.response.status===201).length,1);assert.ok(checks.every(r=>[200,201].includes(r.response.status)));
  const encounter=checks[0].value.item;assert.ok(checks.every(r=>r.value.item.id===encounter.id));
  assert.equal(encounter.canonical_patient_id,winner.id);assert.equal(encounter.clinical_status,"not_documented");assert.equal(encounter.financial_status,"not_invoiced");
  assert.equal((await call("GET","revenue/charges",maker)).items.length,0);
  const visits=await call("POST","frontdesk/encounters/search?limit=10&offset=0",maker,{patient_id:winner.id});assert.equal(visits.items.length,1);
  assert.equal((await call("POST","frontdesk/bookings/search?limit=20&offset=0",maker,{patient_id:winner.id})).items.length,1);
  await call("POST","frontdesk/encounters/search",maker,{patient_id:winner.id,limit:10},422);
  pass("atomic reschedule frees quota; early no-show/wrong-patient reject and four check-ins create one encounter without charge");
  let pendingBook=await item("POST","frontdesk/bookings",maker,bookingInput(patient3,schedule.id,{guarantor_id:guarantor.id,verification:{status:"failed",source:"staff_recorded_failure",reference:"SYN-SEP-LOCAL",reason:"Synthetic partner unavailable; no external API call"}}),201);
  assert.equal(pendingBook.coverage_snapshot.pricing_status,"pending_contract");assert.equal(pendingBook.verification.adapter_status,"unconfigured");
  let pendingEncounter=await item("POST","frontdesk/bookings/"+pendingBook.id+"/check-in",maker,{version:pendingBook.version,idempotency_key:randomUUID(),patient_id:patient3.id,expected_patient_version:patient3.version,identity_confirmed:true},201);
  pendingEncounter=await item("POST","frontdesk/encounters/"+pendingEncounter.id+"/verification",maker,{version:pendingEncounter.version,idempotency_key:randomUUID(),verification:{status:"manual",source:"synthetic_document_review",reference:"SYN-LOCAL-ONLY",reason:"Synthetic local administrative document review"}});
  assert.equal(pendingEncounter.verification.status,"manual");assert.equal(pendingEncounter.verification.adapter_status,"unconfigured");
  assert.equal(pendingEncounter.coverage_snapshot.external_verification,"not_configured");
  await call("POST","frontdesk/encounters/"+pendingEncounter.id+"/verification",maker,{version:pendingEncounter.version,idempotency_key:randomUUID(),verification:{status:"verified",source:"pretend_api_success",reference:"",reason:"No real adapter"}},422);
  pass("failed/pending payer permits administrative intake; local evidence never claims external BPJS/SEP success");
  await call("POST","frontdesk/encounters/"+encounter.id+"/admin-status",maker,{version:encounter.version,idempotency_key:randomUUID(),status:"completed",reason:"Synthetic attempted completion before queue finishes"},409);
  for(const stage of ["registration","clinic","doctor"]) {
    let tickets=(await call("GET","frontdesk/queue?stage="+stage,maker)).items;
    let ticket=tickets.find(t=>t.encounter_id===encounter.id);assert.ok(ticket);
    if(stage==="registration")await call("POST","frontdesk/queue/"+ticket.id+"/finish",maker,{version:ticket.version,idempotency_key:randomUUID(),reason:""},409);
    ticket=await item("POST","frontdesk/queue/"+ticket.id+"/call",maker,{version:ticket.version,idempotency_key:randomUUID(),reason:""});
    ticket=await item("POST","frontdesk/queue/"+ticket.id+"/start",maker,{version:ticket.version,idempotency_key:randomUUID(),reason:""});
    if(stage==="registration") {
      ticket=await item("POST","frontdesk/queue/"+ticket.id+"/skip",maker,{version:ticket.version,idempotency_key:randomUUID(),reason:"Synthetic patient temporarily away from desk"});
      ticket=await item("POST","frontdesk/queue/"+ticket.id+"/call",maker,{version:ticket.version,idempotency_key:randomUUID(),reason:""});
      ticket=await item("POST","frontdesk/queue/"+ticket.id+"/start",maker,{version:ticket.version,idempotency_key:randomUUID(),reason:""});
    }
    const finish={version:ticket.version,idempotency_key:randomUUID(),reason:"Synthetic administrative queue step completed"};
    const finished=await item("POST","frontdesk/queue/"+ticket.id+"/finish",maker,finish);
    assert.equal((await item("POST","frontdesk/queue/"+ticket.id+"/finish",maker,finish)).id,finished.id);
    const history=await call("GET","frontdesk/queue/"+ticket.id,maker);assert.ok(history.history.length>=3);assert.equal(finished.status,"finished");
  }
  const current=(await call("GET","frontdesk/encounters/"+encounter.id,maker)).item;
  const completed=await item("POST","frontdesk/encounters/"+encounter.id+"/admin-status",maker,{version:current.version,idempotency_key:randomUUID(),status:"completed",reason:"Synthetic administrative worklist completed"});
  assert.equal(completed.administrative_status,"completed");assert.equal(completed.clinical_status,"not_documented");assert.equal(completed.financial_status,"not_invoiced");
  const display=await call("GET","frontdesk/queue/display",maker);
  assert.ok(display.items.length>0);for(const row of display.items)assert.deepEqual(Object.keys(row).sort(),["number","stage","status"]);
  assert.ok(!JSON.stringify(display).includes(winner.name));assert.ok(!JSON.stringify(display).includes(winner.id));assert.ok(!JSON.stringify(display).includes(encounter.id));
  pass("three queue stages track call/start/skip/finish history; public projection excludes identity and admin completion stays distinct");
  let futureBooking=await item("POST","frontdesk/bookings",maker,bookingInput(winner,future.id),201);
  let leave=await item("POST","frontdesk/leaves",maker,{doctor_staff_id:doctor.staff.id,starts_at:at(1445),ends_at:at(1490),reason:"Synthetic planned doctor availability change"},201);
  future=(await call("GET","frontdesk/schedules/"+future.id,maker)).item;assert.equal(future.status,"suspended");
  futureBooking=(await call("GET","frontdesk/bookings/"+futureBooking.id,maker)).item;assert.equal(futureBooking.status,"needs_reschedule");assert.equal(futureBooking.schedule_snapshot.doctor_staff_id,doctor.staff.id);
  assert.equal((await call("GET","frontdesk/schedules/"+future.id+"/affected-bookings",maker)).items.length,1);
  await call("POST","frontdesk/schedules/"+future.id+"/publish",maker,{version:future.version},409);
  leave=await item("POST","frontdesk/leaves/"+leave.id+"/revoke",maker,{version:leave.version,reason:"Synthetic leave retracted; staff must republish explicitly"});
  assert.equal((await call("GET","frontdesk/schedules/"+future.id,maker)).item.status,"suspended");
  future=await item("PATCH","frontdesk/schedules/"+future.id,maker,{version:future.version,code:future.code,name:future.name,unit_id:unitID,doctor_staff_id:doctor2.staff.id,action_code:procedure.code,starts_at:future.starts_at,ends_at:future.ends_at,quota:future.quota,reason:"Synthetic explicit replacement doctor requested"});
  future=await item("POST","frontdesk/schedules/"+future.id+"/publish",maker,{version:future.version});
  await call("POST","frontdesk/bookings/"+futureBooking.id+"/reschedule",maker,{version:futureBooking.version,idempotency_key:randomUUID(),reason:"Synthetic stale booking after replacement doctor",target_schedule_id:future.id,expected_patient_version:winner.version,identity_confirmed:true},409);
  futureBooking=(await call("GET","frontdesk/bookings/"+futureBooking.id,maker)).item;
  futureBooking=await item("POST","frontdesk/bookings/"+futureBooking.id+"/reschedule",maker,{version:futureBooking.version,idempotency_key:randomUUID(),reason:"Synthetic patient agrees to replacement doctor",target_schedule_id:future.id,expected_patient_version:winner.version,identity_confirmed:true});
  assert.equal(futureBooking.schedule_snapshot.doctor_staff_id,doctor2.staff.id);
  pass("leave suspends sessions and exposes affected bookings; revoke does not silently republish or reassign doctor");
  const foreignUser=randomUUID(),foreignFacility=randomUUID();
  await sql("INSERT INTO iam.users(id,email,name,password_hash,role,facility_id,unit_id,active) SELECT '"+foreignUser+"'::uuid,'"+email("foreign")+"','Synthetic Foreign Frontdesk Admin',password_hash,'admin','"+foreignFacility+"'::uuid,'"+randomUUID()+"'::uuid,true FROM iam.users WHERE id='"+maker.user.id+"'::uuid;");
  const foreign=await login(email("foreign"));await enroll(foreign);
  await call("GET","frontdesk/bookings/"+booking.id,foreign,undefined,404);await call("GET","frontdesk/encounters/"+encounter.id,foreign,undefined,404);assert.equal((await call("GET","frontdesk/bookings",foreign)).items.length,0);
  const publicationPath = "frontdesk/encounters/" + encounter.id + "/satusehat";
  const publication = await call("GET", publicationPath, maker);
  assert.equal(publication.mode, "disabled");
  assert.equal(publication.can_send, false);
  assert.ok(publication.blockers.includes("connector_disabled"));
  const sendRegistration = { action: "send", review_token: publication.review_token };
  expect(await request("GET", publicationPath), 401, "anonymous publication");
  await call("GET", publicationPath, clinician, undefined, 403);
  await call("GET", publicationPath, foreign, undefined, 404);
  expect(await request("POST", publicationPath, { session: maker, csrf: "bad", body: sendRegistration }), 403, "registration CSRF");
  await call("POST", publicationPath, foreign, sendRegistration, 404);
  await call("POST", publicationPath, maker, sendRegistration, 409);
  assert.equal((await call("GET", publicationPath, maker)).status, "not_sent");
  pass("sandbox registration state is scoped by session, facility and permission; disabled connector and invalid CSRF cannot dispatch");
  const progressPath = publicationPath + "/in-progress";
  const progress = await call("GET", progressPath, maker);
  assert.equal(progress.status, "not_sent");
  assert.equal(progress.mode, "disabled");
  assert.equal(progress.can_send, false);
  assert.equal(progress.can_reconcile, false);
  assert.ok(progress.blockers.includes("connector_disabled"));
  const sendProgress = { action: "send", review_token: progress.review_token };
  expect(await request("GET", progressPath), 401, "anonymous doctor start publication");
  await call("GET", progressPath, clinician, undefined, 403);
  await call("GET", progressPath, foreign, undefined, 404);
  expect(await request("POST", progressPath, { session: maker, csrf: "invalid", body: sendProgress }), 403, "doctor start CSRF");
  await call("POST", progressPath, foreign, sendProgress, 404);
  await call("POST", progressPath, maker, sendProgress, 409);
  pass("doctor-start publication respects session, facility, permission, CSRF and disabled mode through the web proxy");
  const audit=await call("GET","audit/events",maker);assert.ok(audit.events.some(e=>e.action.startsWith("frontdesk.")));assert.ok(!JSON.stringify(audit).includes(winner.name));assert.ok(!JSON.stringify(audit).includes("SYN-SEP-LOCAL"));
  pass("facility scope and audit retain object evidence without patient or payer narrative payloads");
  await command("go",["test","-race","-count=1","./internal/modules/frontdesk/...","./internal/modules/people/api/..."],{cwd:path.join(root,"backend"),commandEnv:{...env,TEST_DATABASE_URL:env.DATABASE_URL}});
  pass("real PostgreSQL race tests validate quota, idempotency, physician changes, no-show and transactional rollback");
  console.log(JSON.stringify({status:"passed",database:databaseName,checks:results.length,synthetic_data_only:true,bpjs_adapter:"unconfigured",clinical_documentation:false,financial_charge_created:false},null,2));
  if(uiReview) {
    const extra = loketSession ? { loket_schedule_id: loketSession.id } : {};
    await writeFile(uiFixturePath,JSON.stringify({...extra,origin,email:email("checker"),password,totp_secret:checkerSecret,mfa_reuse_after:new Date((Math.floor(Date.now()/30000)+1)*30000).toISOString(),database:databaseName,sample_patient_id:winner.id,sample_schedule_id:future.id,sample_booking_id:futureBooking.id,sample_encounter_id:pendingEncounter.id}),{mode:0o600,flag:"wx"});uiFixtureCreated=true;console.log("UI_REVIEW_READY "+origin);
    const deadline = Date.now() + (loketReview ? 40 : 15) * 60000;
    let completed = false;
    while (Date.now() < deadline) {
      try {
        if (loketReview) {
          completed = (await readFile(uiDonePath, "utf8")).trim() === databaseName;
        } else {
          await access(uiDonePath);
          completed = true;
        }
      } catch (error) { if (error.code !== "ENOENT") throw error; }
      if (completed) break;
      await delay(1000);
    }
    if (!completed) throw new Error("UI review exceeded bounded handoff");
    if (loketReview) await unlink(uiDonePath);
  }
} catch(error) {
  console.error("FAIL "+(error instanceof Error?error.message:"T06 smoke failed"));console.error(JSON.stringify({status:"failed",database:databaseName,passed:results.length,synthetic_data_only:true}));process.exitCode=1;
} finally {
  if(uiFixtureCreated){try{await unlink(uiFixturePath);}catch{}}
  for(const child of children.reverse()){if(child.pid){try{process.kill(-child.pid,"SIGTERM");}catch{}}}
  await delay(1500);for(const child of children){if(child.pid&&child.exitCode===null){try{process.kill(-child.pid,"SIGKILL");}catch{}}}
}

