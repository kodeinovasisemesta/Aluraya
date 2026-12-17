#!/usr/bin/env node
import { ensureMappingAccounts } from "./finance-coa-fixture.mjs";
// T09: real browser-origin Next proxy -> Go -> fresh PostgreSQL database.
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
try { process.loadEnvFile(path.join(root, ".env")); } catch { throw new Error("Create .env with make env before running T09 smoke."); }
const runID = `${Date.now()}_${randomBytes(4).toString("hex")}`;
const databaseName = `aluraya_t09_${runID}_test`;
assert.match(databaseName, /^aluraya_t09_[0-9]+_[a-f0-9]+_test$/);
const apiPort = Number(process.env.T09_API_PORT ?? 8091), webPort = Number(process.env.T09_WEB_PORT ?? 3108);
for (const port of [apiPort, webPort]) assert.ok(Number.isInteger(port) && port > 1024 && port < 65536);
assert.notEqual(apiPort, webPort);
const origin = `http://127.0.0.1:${webPort}`, apiOrigin = `http://127.0.0.1:${apiPort}`;
const compose = ["compose", "--env-file", path.join(root, ".env"), "-f", path.join(root, "deploy/compose.yaml")];
const children = [], results = [];
const uiReview = process.argv.includes("--ui-review");
const uiFixturePath = path.join(root, "work/t09-ui-fixture.json"), uiDonePath = path.join(root, "work/t09-ui-done");
let uiFixtureCreated = false;
const password = randomBytes(24).toString("base64url");
const facility = randomUUID(), unitID = randomUUID();
const email = (role) => `t09-${role}-${runID}@example.test`;
function dbURL(value) {
  const url = new URL(value); assert.ok(["localhost", "127.0.0.1"].includes(url.hostname));
  url.pathname = `/${databaseName}`; return url.toString();
}
const env = {
  ...process.env, APP_ENV: "test", APP_VERSION: "t09-smoke", HTTP_ADDR: `127.0.0.1:${apiPort}`,
  DATABASE_URL: dbURL(process.env.DATABASE_URL), MIGRATIONS_DIR: path.join(root, "migrations"),
  TRUSTED_ORIGINS: origin, REQUIRE_ADMIN_MFA: "true", SESSION_TTL: "1h", LOG_LEVEL: "error",
  INTERNAL_API_URL: apiOrigin, NEXT_DIST_DIR: process.env.T09_NEXT_DIST_DIR || ".next-t09-smoke", PORT: String(webPort),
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
    const server = createServer(); server.once("error", () => reject(new Error(`Port ${port} occupied; choose T09_API_PORT/T09_WEB_PORT`)));
    server.listen(port, "127.0.0.1", () => server.close(resolve));
  });
}
async function ready(url, child) {
  const deadline = Date.now() + 120000;
  while (Date.now() < deadline) {
    if (child.exitCode !== null) throw new Error("T09 server exited before readiness");
    try { if ((await fetch(url, { signal: AbortSignal.timeout(2000) })).ok) return; } catch {}
    await delay(350);
  }
  throw new Error("T09 readiness timed out");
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
  await mkdir(path.join(root,"work"),{recursive:true});env.FILE_STORAGE_DIR=await mkdtemp(path.join(root,"work/t09-smoke-files-"));
  const bootstrapEnv={...env,BOOTSTRAP_EMAIL:email("maker"),BOOTSTRAP_NAME:"Synthetic EMR Maker",BOOTSTRAP_FACILITY_ID:facility,BOOTSTRAP_UNIT_ID:unitID};delete bootstrapEnv.BOOTSTRAP_PASSWORD;delete bootstrapEnv.BOOTSTRAP_PASSWORD_FILE;
  await command("go",["run","./cmd/bootstrap"],{commandEnv:bootstrapEnv,cwd:path.join(root,"backend"),input:password+"\n"});
  const api=launch("go",["run","./cmd/api"],path.join(root,"backend"));await ready(apiOrigin+"/health/ready",api);
  const web=launch("npm",["run","dev","--workspace","@aluraya/web","--","--hostname","127.0.0.1","--port",String(webPort)],root);await ready(origin+"/health",web);
  expect(await request("GET","frontdesk/bookings"),401,"anonymous bookings");
  const maker=await login(email("maker"));await call("GET","frontdesk/bookings",maker,undefined,403);const makerSecret=await enroll(maker);
  await call("POST","admin/users",maker,{email:email("checker"),name:"Synthetic EMR Reviewer",password,role:"admin",facility_id:facility,unit_id:unitID},201);
  const checker=await login(email("checker")),checkerSecret=await enroll(checker);
  await call("POST","admin/users",maker,{email:email("clinician"),name:"Synthetic EMR Doctor Account",password,role:"clinician",facility_id:facility,unit_id:unitID},201);
  const clinician=await login(email("clinician"));await call("GET","frontdesk/encounters",clinician,undefined,403);await call("GET","frontdesk/queue/display",clinician,undefined,403);
  expect(await request("POST","frontdesk/schedules",{session:maker,csrf:"bad",body:{}}),403,"schedule CSRF");
  pass("fresh migrations, real proxy, administrator MFA, staff role and CSRF boundaries");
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
  let session=await item("POST","frontdesk/schedules",maker,{code:"SYN_EMR_SESSION",name:"Synthetic Clinical Session",unit_id:unitID,doctor_staff_id:doctor.staff.id,action_code:procedure.code,starts_at:new Date(Date.now()+10*60000).toISOString(),ends_at:new Date(Date.now()+90*60000).toISOString(),quota:4},201);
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

  const key=()=>randomUUID(), reason="Synthetic diagnostics verification; no real patient or investigation", evidence="SYN_PRIVATE_DIAGNOSTIC_EVIDENCE";
  const diagContext={patient_id:patient.id,patient_version:patient.version,encounter_version:encounter.version,identity_confirmed:true};
  const body=extra=>({...diagContext,idempotency_key:key(),...extra});
  const detail=id=>call("GET","diagnostics/cases/"+id,maker);
  const caseAction=async(id,action,extra={},actor=maker)=>{const d=await detail(id);return call("POST","diagnostics/cases/"+id+"/"+action,actor,body({version:d.item.version,reason:action==="specimens"?undefined:reason,evidence_ref:evidence,...extra}),201);};
  expect(await request("GET","diagnostics/worklist?kind=lab"),401,"anonymous diagnostics");
  await call("GET","diagnostics/worklist?kind=lab",clinician,undefined,403);
  expect(await request("POST","diagnostics/profiles",{session:maker,csrf:"bad",body:{}}),403,"diagnostics CSRF");
  let action=await item("POST","master/catalogs",maker,{kind:"procedure",code:"SYN_DX_VALIDATE",name:"Synthetic Diagnostic Validation Authority",code_system:"SYNTHETIC",code_version:"1",effective_from:today,mapping:{}},201);
  action=await item("POST","master/catalogs/"+action.id+"/submit",maker,{version:action.version});action=await item("POST","master/catalogs/"+action.id+"/approve",checker,{version:action.version});
  const validator=await createDoctor("SYN_DX_VALIDATOR","Synthetic Diagnostic Validator",checker.user.id);
  let grant=await item("POST","people/privileges",maker,{staff_id:validator.staff.id,credential_id:validator.credential.id,unit_id:unitID,action_code:action.code,effective_from:iso(-0.5),effective_until:iso(300)},201);
  grant=await item("POST","people/privileges/"+grant.id+"/submit",maker,{version:grant.version});grant=await item("POST","people/privileges/"+grant.id+"/approve",checker,{version:grant.version});
  const profiles={};
  for(const kind of ["lab","radiology"]){
    let p=await item("POST","diagnostics/profiles",maker,{idempotency_key:key(),code:"SYN_DX_"+kind.toUpperCase(),name:"Synthetic "+kind+" profile",kind,examination_code:references.examination.code,unit_id:unitID,validation_action_code:action.code,specimen_type:kind==="lab"?"SYNTHETIC_SPECIMEN":"",method:"SYNTHETIC_MANUAL",result_unit:kind==="lab"?"SYN_UNIT":"not_applicable",reference_range:"SYNTHETIC_REFERENCE_NOT_CLINICAL"},201);
    p=await item("POST","diagnostics/profiles/"+p.id+"/submit",maker,{idempotency_key:key(),version:p.version},201);
    await call("POST","diagnostics/profiles/"+p.id+"/approve",maker,{idempotency_key:key(),version:p.version},403);
    profiles[kind]=await item("POST","diagnostics/profiles/"+p.id+"/approve",checker,{idempotency_key:key(),version:p.version},201);
  }
  let tariff=await item("POST","revenue/tariffs",maker,{code:"SYN_DX_TARIFF",name:"Synthetic Diagnostic Self-pay Tariff",currency:"IDR",service_kind:"examination",service_code:references.examination.code,price:"100.5000",effective_from:today},201);
  tariff=await item("POST","revenue/tariffs/"+tariff.id+"/submit",maker,{version:tariff.version});tariff=await item("POST","revenue/tariffs/"+tariff.id+"/approve",checker,{version:tariff.version});
  const orders={};for(const kind of ["lab","radiology"]){let o=await item("POST","emr/encounters/"+encounter.id+"/orders",clinician,common({kind,code:references.examination.code,priority:"routine",instructions:"Synthetic examination instructions",quantity:"1.5000",requested_at:new Date().toISOString()}),201);orders[kind]=await item("POST","emr/orders/"+o.id+"/submit",clinician,common({version:o.version}));}
  const work=await call("GET","diagnostics/worklist?kind=lab",maker);assert.ok(work.items.some(v=>v.id===orders.lab.id&&v.patient_snapshot.canonical.id===patient.id&&v.patient_version===patient.version));
  pass("approved profiles, current owner references and doctor validation grants prepare diagnostics without admin-only clinical bypass");
  let finalDocument = await item("POST", "emr/encounters/" + encounter.id + "/documents", clinician,
    common({kind:"soap", title:"Synthetic outpatient note", occurred_at:new Date().toISOString(),
    content:{subjective:"Synthetic history", objective:"Synthetic finding", assessment:"Synthetic review",
      plan:"Synthetic followup plan", summary:"", instructions:"", text:"", diagnoses:[], vitals:[]}}), 201);
  finalDocument = await item("POST", "emr/documents/" + finalDocument.id + "/finalize", clinician,
    common({version:finalDocument.version, reason:"Synthetic final outpatient review"}));
  const completionPath = "emr/encounters/" + encounter.id + "/completion";
  const originalReview = await call("GET", completionPath, clinician);
  assert.equal(originalReview.sources.results.length, 0);
  assert.equal(originalReview.sources.tasks.length, 2);
  const closure = await item("POST", completionPath, clinician, {
    ...context, idempotency_key:randomUUID(), review_hash:originalReview.review_hash,
    document_id:finalDocument.id, followup_instructions:"Synthetic doctor will review the pending laboratory and radiology results",
    responsible_confirmed:true,
  }, 201);
  assert.equal(closure.reviewed_snapshot.results.length, 0);
  const savedSnapshot = closure.reviewed_snapshot;
  pass("clinical completion records doctor follow-up with lab and radiology still pending");
  const accept=body({order_id:orders.lab.id,profile_id:profiles.lab.id});
  await call("POST","diagnostics/cases",maker,{...accept,patient_id:patient2.id},409);
  const accepted=await Promise.all(Array.from({length:4},()=>request("POST","diagnostics/cases",{session:maker,body:accept})));
  assert.equal(accepted.filter(v=>v.response.status===201).length,1);assert.ok(accepted.every(v=>[200,201].includes(v.response.status)));
  const lab=accepted[0].value.item;assert.ok(accepted.every(v=>v.value.item.id===lab.id));
  const radio=await item("POST","diagnostics/cases",maker,body({order_id:orders.radiology.id,profile_id:profiles.radiology.id}),201);
  const label=await call("GET","diagnostics/cases/"+lab.id+"/label",maker);assert.match(label,/<svg/);assert.match(label,new RegExp(lab.barcode));
  const empty=await call("GET","emr/encounters/"+encounter.id+"/diagnostic-results",clinician);assert.equal(empty.items.length,0);
  pass("concurrent acceptance creates one accession and accepted source task; protected scanner label and current patient context match the order");
  const collected=await caseAction(lab.id,"specimens",{specimen_type:"SYNTHETIC_SPECIMEN",collected_at:new Date().toISOString()});let specimen=collected.item;
  const specimenAction=(id,action,extra={})=>call("POST","diagnostics/specimens/"+id+"/"+action,maker,body({version:specimen.version,scanned_barcode:specimen.barcode,occurred_at:new Date().toISOString(),reason,evidence_ref:evidence,...extra}),201);
  const mismatch=await specimenAction(specimen.id,"receive",{scanned_barcode:radio.barcode});specimen=mismatch.item;assert.equal(mismatch.blocked,true);assert.equal((await detail(lab.id)).item.blocked,true);
  const blockedVersion=(await detail(lab.id)).item.version;
  await call("POST","diagnostics/cases/"+lab.id+"/start",maker,body({version:blockedVersion,scanned_barcode:lab.barcode,reason,evidence_ref:evidence}),409);
  await call("POST","diagnostics/cases/"+lab.id+"/resolve-mismatch",maker,body({version:blockedVersion,reason,evidence_ref:evidence}),403);
  await caseAction(lab.id,"resolve-mismatch",{},checker);
  specimen=(await specimenAction(specimen.id,"receive")).item;
  specimen=(await specimenAction(specimen.id,"reject")).item;
  const oldSpecimenID=specimen.id;specimen=(await specimenAction(specimen.id,"recollect")).item;assert.notEqual(specimen.id,oldSpecimenID);
  specimen=(await specimenAction(specimen.id,"receive")).item;
  const chain=await detail(lab.id);assert.ok(chain.specimens.some(v=>v.id===oldSpecimenID));assert.ok(chain.history.some(v=>v.object_id===oldSpecimenID&&v.snapshot?.status==="rejected"));assert.ok(chain.history.some(v=>v.action.includes("mismatch")));
  pass("wrong scan persists a processing block; independent verification and recollection preserve rejected specimen and custody evidence");
  await caseAction(lab.id,"start",{scanned_barcode:lab.barcode});await caseAction(lab.id,"perform",{performed_at:new Date().toISOString()});
  const resultContent={method:"SYNTHETIC_MANUAL",unit:"SYN_UNIT",reference_range:"SYNTHETIC_REFERENCE_NOT_CLINICAL",value:"7.1250",interpretation:"SYN_PRIVATE_RESULT_INTERPRETATION",report:"Synthetic manual laboratory record; not a real clinical result",source:"manual",observed_at:new Date().toISOString(),critical:true,critical_summary:"Synthetic critical-result communication exercise"};
  const latestCase=(await detail(lab.id)).item;
  let result=await item("POST","diagnostics/cases/"+lab.id+"/results",maker,body({version:latestCase.version,...resultContent}),201);
  assert.equal((await call("GET","emr/encounters/"+encounter.id+"/diagnostic-results",clinician)).items.length,0);
  await call("POST","diagnostics/results/"+result.id+"/validate",maker,body({version:result.version,reason,evidence_ref:evidence}),403);
  result=await item("POST","diagnostics/results/"+result.id+"/validate",checker,body({version:result.version,reason,evidence_ref:evidence}),201);
  const release=body({version:result.version,validator_staff_id:validator.staff.id,tariff_id:tariff.id,reason,evidence_ref:evidence});
  const withoutFinance=await request("POST","diagnostics/results/"+result.id+"/release",{session:checker,body:release});assert.ok(withoutFinance.response.status>=400);
  assert.equal((await detail(lab.id)).results.find(v=>v.id===result.id).status,"validated");assert.equal((await call("GET","emr/encounters/"+encounter.id+"/diagnostic-results",clinician)).items.length,0);
  assert.equal(await sql("SELECT count(*) FROM revenue.charges WHERE facility_id='"+facility+"';"),"0\n");
  pass("draft and technically validated results stay outside released EMR; missing Finance mapping rolls the complete release transaction back");
  let mapping=await item("POST","finance/mappings",maker,{code:"SYN_DX_ACCOUNT",name:"Synthetic Diagnostic Accounting",patient_ar_account:"SYN_PATIENT_AR",payer_ar_account:"SYN_PAYER_AR",unbilled_revenue_account:"SYN_UNBILLED"},201);
  await ensureMappingAccounts({ item, call, maker, checker }, mapping);
  mapping=await item("POST","finance/mappings/"+mapping.id+"/submit",maker,{version:mapping.version});mapping=await item("POST","finance/mappings/"+mapping.id+"/approve",checker,{version:mapping.version});
  await call("POST","diagnostics/results/"+result.id+"/release",maker,{...release,idempotency_key:key()},403);
  const released=await Promise.all(Array.from({length:4},()=>request("POST","diagnostics/results/"+result.id+"/release",{session:checker,body:release})));assert.equal(released.filter(v=>v.response.status===201).length,1);assert.ok(released.every(v=>[200,201].includes(v.response.status)));
  result=released[0].value.item;assert.equal(result.status,"released");assert.match(result.sha256,/^[a-f0-9]{64}$/);
  const afterLabRelease = await call("GET", completionPath, clinician);
  assert.equal(afterLabRelease.completion.id, closure.id);
  assert.deepEqual(afterLabRelease.completion.reviewed_snapshot, savedSnapshot);
  assert.equal(afterLabRelease.sources.results.length, 1);
  assert.equal(afterLabRelease.sources.results[0].order_id, orders.lab.id);
  assert.equal(afterLabRelease.sources.results[0].source_revision, 1);
  assert.equal(afterLabRelease.sources.tasks.find(task=>task.order_id===orders.lab.id).status, "completed");
  assert.equal(afterLabRelease.sources.critical[0].status, "received");
  pass("actual laboratory release after clinical completion appears as a late result and critical result while snapshot remains immutable");
  const published=await call("GET","emr/encounters/"+encounter.id+"/diagnostic-results",clinician);assert.equal(published.items.length,1);assert.equal(published.items[0].publication.content.value,"7.1250");
  await call("GET","emr/encounters/"+encounter.id+"/diagnostic-results",other,undefined,403);await call("GET","emr/encounters/"+encounter.id+"/diagnostic-results",maker,undefined,403);
  const charges=await call("GET","revenue/charges",maker);assert.equal(charges.items.length,1);assert.equal(charges.items[0].net_amount,"151.0000");
  const intent=await item("GET","finance/intents/"+charges.items[0].finance_intent_id,maker);assert.equal(intent.status,"native_pending");assert.equal(intent.total_dr,intent.total_cr);
  let task=(await call("GET","emr/encounters/"+encounter.id+"/tasks",clinician)).items.find(v=>v.order_id===orders.lab.id);assert.equal(task.status,"completed");
  let critical=(await call("GET","emr/encounters/"+encounter.id+"/critical-results",clinician)).items[0];assert.equal(critical.status,"received");
  pass("qualified independent release atomically publishes final EMR, completes task, records one exact charge/pending intent and receives critical result");
  // A result arriving after clinical completion must remain billable for the
  // original patient and encounter, and payment must retain that same source.
  const labCharge = charges.items[0];
  const billableLab = (await call("GET", "revenue/billing/worklist?encounter_id="+encounter.id, maker)).items.find(row => row.id === labCharge.id);
  assert.ok(billableLab?.eligible);
  assert.equal(billableLab.source.encounter_id, encounter.id);
  const financial = {patient_id:patient.id, patient_version:patient.version, identity_confirmed:true,
    idempotency_key:key(), reason:"Synthetic late laboratory billing review", evidence_ref:"SYN_LATE_LAB_BILLING"};
  const labInvoice = await item("POST", "revenue/billing/invoices", maker, {...financial,
    encounter_id:encounter.id, charge_ids:[labCharge.id], package_group_ids:[],
    due_date:new Date(Date.now()+7*86400000).toLocaleDateString("en-CA",{timeZone:"Asia/Jakarta"})}, 201);
  const issuedLabInvoice = await item("POST", "revenue/billing/invoices/"+labInvoice.id+"/issue", maker,
    {...financial, idempotency_key:key(), version:labInvoice.version}, 201);
  assert.equal(issuedLabInvoice.status, "issued");
  assert.equal(issuedLabInvoice.net_amount, labCharge.net_amount);
  let cashMapping = await item("POST", "finance/cash-mappings", maker,
    {code:"SYN_DX_CASH", name:"Synthetic late lab cash accounts", cash_account:"SYN_CASH",
     bank_account:"SYN_BANK", deposit_liability_account:"SYN_DEPOSIT", discount_account:"SYN_DISCOUNT"}, 201);
  await ensureMappingAccounts({ item, call, maker, checker }, cashMapping);
  cashMapping = await item("POST", "finance/cash-mappings/"+cashMapping.id+"/submit", maker, {version:cashMapping.version});
  await item("POST", "finance/cash-mappings/"+cashMapping.id+"/approve", checker, {version:cashMapping.version});
  const shift = await item("POST", "revenue/billing/shifts", maker,
    {idempotency_key:key(), opening_cash:"0", reason:"Synthetic late lab cashier shift", evidence_ref:evidence}, 201);
  const payment = await item("POST", "revenue/billing/payments", maker, {...financial,
    idempotency_key:key(), invoice_id:labInvoice.id, kind:"invoice", party:"patient", method:"cash",
    amount:issuedLabInvoice.patient_amount, shift_id:shift.id, received_at:new Date().toISOString(),
    external_reference:"SYN-LATE-LAB-CASH"}, 201);
  const paidLabInvoice = await call("GET", "revenue/billing/invoices/"+labInvoice.id, maker);
  assert.equal(paidLabInvoice.balance.patient_due, "0.0000");
  assert.equal(paidLabInvoice.balance.patient_paid, issuedLabInvoice.patient_amount);
  assert.equal(paidLabInvoice.lines.filter(line => line.charge_id === labCharge.id).length, 1);
  assert.ok((await call("GET", "revenue/billing/payments/"+payment.id, maker)).receipt?.number);
  pass("late laboratory result remains billable on its completed encounter and reaches a cash receipt with zero patient balance");
  const comm=await caseAction(lab.id,"communications",{result_id:result.id,receiver_name:"Synthetic Ordering Doctor",receiver_role:"doctor",channel:"phone",occurred_at:new Date().toISOString(),read_back:true});assert.ok(comm.item.id);
  await caseAction(lab.id,"escalate",{result_id:result.id});
  assert.equal((await call("GET","emr/encounters/"+encounter.id+"/critical-results",clinician)).items[0].status,"received");
  critical=await item("POST","emr/critical-results/"+critical.id+"/acknowledge",clinician,common({version:critical.version,reason}));assert.equal(critical.status,"acknowledged");
  const amendedContent={...resultContent,value:"7.2500",critical:false,critical_summary:"",observed_at:new Date().toISOString()};
  const amendment=await item("POST","diagnostics/cases/"+lab.id+"/results",maker,body({version:(await detail(lab.id)).item.version,...amendedContent,amendment_of_id:result.id,amendment_reason:"Synthetic correction retaining the original released result"}),201);
  let validated=await item("POST","diagnostics/results/"+amendment.id+"/validate",checker,body({version:amendment.version,reason,evidence_ref:evidence}),201);
  const amendmentReleased=await item("POST","diagnostics/results/"+validated.id+"/release",checker,body({version:validated.version,validator_staff_id:validator.staff.id,reason,evidence_ref:evidence}),201);
  assert.equal(amendmentReleased.revision,2);assert.equal((await call("GET","emr/encounters/"+encounter.id+"/diagnostic-results",clinician)).items.length,2);assert.equal((await call("GET","revenue/charges",maker)).items.length,1);
  const invoiceAfterAmendment = await call("GET", "revenue/billing/invoices/"+labInvoice.id, maker);
  assert.equal(invoiceAfterAmendment.lines.filter(line => line.charge_id === labCharge.id).length, 1);
  assert.equal(invoiceAfterAmendment.balance.patient_due, "0.0000");
  assert.equal(invoiceAfterAmendment.balance.patient_paid, paidLabInvoice.balance.patient_paid);
  const afterLabAmendment = await call("GET", completionPath, clinician);
  assert.equal(afterLabAmendment.completion.id, closure.id);
  assert.deepEqual(afterLabAmendment.completion.reviewed_snapshot, savedSnapshot);
  assert.deepEqual(afterLabAmendment.sources.results.filter(row=>row.order_id===orders.lab.id)
    .map(row=>row.source_revision).sort(), [1, 2]);
  assert.equal(afterLabAmendment.sources.critical[0].status, "acknowledged");
  pass("released lab amendment remains linked to the completed encounter without a duplicate financial charge");
  await caseAction(lab.id,"communications",{result_id:amendmentReleased.id,receiver_name:"Synthetic Ordering Doctor",receiver_role:"doctor",channel:"phone",occurred_at:new Date().toISOString(),read_back:true,reason:"Synthetic noncritical amendment correction communicated explicitly"});
  assert.equal((await call("GET","emr/encounters/"+encounter.id+"/critical-results",clinician)).items[0].status,"acknowledged");
  pass("communication/read-back and escalation remain distinct from doctor acknowledgement; amendment preserves final history without a second charge");
  const starts=new Date(Date.now()-120000).toISOString(),ends=new Date(Date.now()+600000).toISOString();
  await caseAction(radio.id,"schedule",{modality:"SYN_MODALITY",starts_at:starts,ends_at:ends});
  await caseAction(radio.id,"study",{status:"unavailable",study_instance_uid:"",archive_code:"",reason:"Synthetic PACS downtime; no external connection"});
  const viewer=await request("GET","diagnostics/cases/"+radio.id+"/viewer",{session:maker});assert.ok(viewer.response.status>=400);
  await caseAction(radio.id,"start",{scanned_barcode:radio.barcode});await caseAction(radio.id,"perform",{performed_at:new Date().toISOString()});
  let radioResult=await item("POST","diagnostics/cases/"+radio.id+"/results",maker,body({version:(await detail(radio.id)).item.version,method:"SYNTHETIC_MANUAL",unit:"",reference_range:"",value:"",interpretation:"",report:"Synthetic radiology downtime report, no actual image or clinical interpretation",source:"manual",observed_at:new Date().toISOString(),critical:false,critical_summary:""}),201);
  radioResult=await item("POST","diagnostics/results/"+radioResult.id+"/validate",checker,body({version:radioResult.version,reason,evidence_ref:evidence}),201);
  const radiologyRelease = body({version:radioResult.version,validator_staff_id:validator.staff.id,tariff_id:tariff.id,reason,evidence_ref:evidence});
  const radioReleaseAttempts = await Promise.all(Array.from({length:4}, () => request("POST", "diagnostics/results/"+radioResult.id+"/release", {session:checker, body:radiologyRelease})));
  assert.equal(radioReleaseAttempts.filter(v=>v.response.status===201).length,1);
  assert.ok(radioReleaseAttempts.every(v=>[200,201].includes(v.response.status)));
  assert.ok(radioReleaseAttempts.every(v=>v.value.item.id===radioResult.id && v.value.item.status==="released"));
  radioResult=radioReleaseAttempts[0].value.item;
  assert.equal((await detail(radio.id)).study.status,"unavailable");
  const releasedRadio = (await call("GET","emr/encounters/"+encounter.id+"/diagnostic-results",clinician)).items.filter(v=>v.order_id===orders.radiology.id);
  assert.equal(releasedRadio.length,1);
  assert.equal(releasedRadio[0].source_domain,"diagnostics.radiology");
  assert.equal(releasedRadio[0].source_key,radio.id);
  assert.equal(releasedRadio[0].publication.content.report,"Synthetic radiology downtime report, no actual image or clinical interpretation");
  const radiologyTask = (await call("GET","emr/encounters/"+encounter.id+"/tasks",clinician)).items.find(v=>v.order_id===orders.radiology.id);
  assert.equal(radiologyTask.status,"completed");
  const allCharges = (await call("GET","revenue/charges",maker)).items;
  assert.equal(allCharges.length,2);
  const radiologyCharges = allCharges.filter(v=>v.source_domain==="diagnostics.radiology" && v.source_key===radio.id);
  assert.equal(radiologyCharges.length,1);
  pass("radiology manual downtime release is idempotent and publishes one report, completed task and charge without claiming PACS availability");
  const radiologyCharge = radiologyCharges[0];
  const radioSource = (await call("GET","revenue/billing/worklist?encounter_id="+encounter.id,maker)).items.find(v=>v.id===radiologyCharge.id);
  assert.ok(radioSource?.eligible);
  assert.equal(radioSource.source.encounter_id,encounter.id);
  const radioInvoice = await item("POST","revenue/billing/invoices",maker,{...financial,idempotency_key:key(),encounter_id:encounter.id,charge_ids:[radiologyCharge.id],package_group_ids:[],due_date:new Date(Date.now()+7*86400000).toLocaleDateString("en-CA",{timeZone:"Asia/Jakarta"})},201);
  const radioIssued = await item("POST","revenue/billing/invoices/"+radioInvoice.id+"/issue",maker,{...financial,idempotency_key:key(),version:radioInvoice.version},201);
  assert.equal(radioIssued.status,"issued");
  assert.equal(radioIssued.patient_amount,radiologyCharge.patient_amount);
  const radioPaymentInput = {...financial,idempotency_key:key(),invoice_id:radioInvoice.id,kind:"invoice",party:"patient",method:"cash",amount:radioIssued.patient_amount,shift_id:shift.id,received_at:new Date().toISOString(),external_reference:"SYN-RADIO-CASH"};
  const radioPayments = await Promise.all(Array.from({length:3},()=>request("POST","revenue/billing/payments",{session:maker,body:radioPaymentInput})));
  assert.equal(radioPayments.filter(v=>v.response.status===201).length,1);
  assert.ok(radioPayments.every(v=>[200,201].includes(v.response.status)));
  assert.ok(radioPayments.every(v=>v.value.item.id===radioPayments[0].value.item.id));
  const paidRadioInvoice = await call("GET","revenue/billing/invoices/"+radioInvoice.id,maker);
  assert.equal(paidRadioInvoice.balance.patient_due,"0.0000");
  assert.equal(paidRadioInvoice.balance.patient_paid,radioIssued.patient_amount);
  assert.equal(paidRadioInvoice.lines.filter(v=>v.charge_id===radiologyCharge.id).length,1);
  assert.ok((await call("GET","revenue/billing/payments/"+radioPayments[0].value.item.id,maker)).receipt?.number);
  assert.equal((await call("GET","revenue/charges",maker)).items.length,2);
  pass("radiology charge remains on the original encounter and concurrent cash retries produce one payment and receipt");
  // A completed laboratory task with an escalated critical result still needs
  // a follow-up plan until the ordering doctor acknowledges that result.
  const escalationBooking = await item("POST", "frontdesk/bookings", maker, {
    idempotency_key:key(), schedule_id:session.id, patient_id:patient3.id,
    expected_patient_version:patient3.version, identity_confirmed:true,
    referral:{kind:"self",source:"",reference:""},
    verification:{status:"pending",source:"synthetic_intake",reference:"",reason:"No external partner configured"},
    priority:"normal", priority_reason:"",
  }, 201);
  const escalationEncounter = await item("POST", "frontdesk/bookings/"+escalationBooking.id+"/check-in", maker, {
    version:escalationBooking.version, idempotency_key:key(), patient_id:patient3.id,
    expected_patient_version:patient3.version, identity_confirmed:true,
  }, 201);
  const escalationContext = (await call("GET", "emr/encounters/"+escalationEncounter.id+"/context", clinician)).context;
  const escalationClinical = {encounter_id:escalationEncounter.id, patient_id:patient3.id,
    patient_version:escalationContext.patient.canonical.version, encounter_version:escalationContext.encounter.version,
    identity_confirmed:true};
  const escalationCommon = extra => ({...escalationClinical, idempotency_key:key(), ...extra});
  const escalationBody = extra => ({patient_id:patient3.id, patient_version:escalationContext.patient.canonical.version,
    encounter_version:escalationContext.encounter.version, identity_confirmed:true, idempotency_key:key(), ...extra});
  let escalationDocument = await item("POST", "emr/encounters/"+escalationEncounter.id+"/documents", clinician,
    escalationCommon({kind:"soap", title:"Synthetic escalation review", occurred_at:new Date().toISOString(),
      content:{subjective:"Synthetic history",objective:"Synthetic finding",assessment:"Synthetic assessment",plan:"Synthetic plan",summary:"",instructions:"",text:"",diagnoses:[],vitals:[]}}), 201);
  escalationDocument = await item("POST", "emr/documents/"+escalationDocument.id+"/finalize", clinician,
    escalationCommon({version:escalationDocument.version,reason}));
  let escalationOrder = await item("POST", "emr/encounters/"+escalationEncounter.id+"/orders", clinician,
    escalationCommon({kind:"lab", code:references.examination.code, priority:"routine", instructions:"Synthetic laboratory request",
      quantity:"1.0000", requested_at:new Date().toISOString()}), 201);
  escalationOrder = await item("POST", "emr/orders/"+escalationOrder.id+"/submit", clinician,
    escalationCommon({version:escalationOrder.version}));
  const escalationCase = await item("POST", "diagnostics/cases", maker,
    escalationBody({order_id:escalationOrder.id, profile_id:profiles.lab.id}), 201);
  const escalationDetail = () => call("GET", "diagnostics/cases/"+escalationCase.id, maker);
  const collectedEscalation = await item("POST", "diagnostics/cases/"+escalationCase.id+"/specimens", maker,
    escalationBody({version:(await escalationDetail()).item.version, specimen_type:"SYNTHETIC_SPECIMEN", collected_at:new Date().toISOString(), evidence_ref:evidence}), 201);
  await item("POST", "diagnostics/specimens/"+collectedEscalation.id+"/receive", maker,
    escalationBody({version:collectedEscalation.version,scanned_barcode:collectedEscalation.barcode,
      occurred_at:new Date().toISOString(),reason,evidence_ref:evidence}), 201);
  await item("POST", "diagnostics/cases/"+escalationCase.id+"/start", maker,
    escalationBody({version:(await escalationDetail()).item.version,scanned_barcode:escalationCase.barcode,reason,evidence_ref:evidence}), 201);
  await item("POST", "diagnostics/cases/"+escalationCase.id+"/perform", maker,
    escalationBody({version:(await escalationDetail()).item.version,performed_at:new Date().toISOString(),reason,evidence_ref:evidence}), 201);
  let escalationResult = await item("POST", "diagnostics/cases/"+escalationCase.id+"/results", maker,
    escalationBody({version:(await escalationDetail()).item.version,...resultContent,observed_at:new Date().toISOString()}), 201);
  escalationResult = await item("POST", "diagnostics/results/"+escalationResult.id+"/validate", checker,
    escalationBody({version:escalationResult.version,reason,evidence_ref:evidence}), 201);
  await item("POST", "diagnostics/results/"+escalationResult.id+"/release", checker,
    escalationBody({version:escalationResult.version,validator_staff_id:validator.staff.id,tariff_id:tariff.id,reason,evidence_ref:evidence}), 201);
  let escalationCritical = (await call("GET", "emr/encounters/"+escalationEncounter.id+"/critical-results", clinician)).items[0];
  escalationCritical = await item("POST", "emr/critical-results/"+escalationCritical.id+"/escalate", clinician,
    escalationCommon({version:escalationCritical.version,reason}));
  assert.equal(escalationCritical.status, "escalated");
  const escalationPath = "emr/encounters/"+escalationEncounter.id+"/completion";
  let escalationReview = await call("GET", escalationPath, clinician);
  assert.ok(escalationReview.sources.tasks.every(task => ["completed","cancelled"].includes(task.status)));
  assert.ok(escalationReview.sources.critical.some(row => row.id === escalationCritical.id && row.status === "escalated"));
  const escalationCompletion = { ...escalationClinical, idempotency_key:key(), review_hash:escalationReview.review_hash,
    document_id:escalationDocument.id, followup_instructions:"", responsible_confirmed:true };
  await call("POST", escalationPath, clinician, escalationCompletion, 422);
  await item("POST", "emr/critical-results/"+escalationCritical.id+"/acknowledge", clinician,
    escalationCommon({version:escalationCritical.version,reason}));
  escalationReview = await call("GET", escalationPath, clinician);
  const escalationClosed = await item("POST", escalationPath, clinician,
    {...escalationCompletion,idempotency_key:key(),review_hash:escalationReview.review_hash}, 201);
  assert.equal(escalationClosed.encounter_id, escalationEncounter.id);
  pass("escalated critical result requires follow-up until the ordering doctor acknowledges it");
  grant=await item("POST","people/privileges/"+grant.id+"/revoke",maker,{version:grant.version,reason:"Synthetic validator authority revoked for replay check"});
  await call("POST","diagnostics/results/"+result.id+"/release",checker,release,403);
  const audit=await sql("SELECT coalesce(jsonb_agg(details)::text,'[]') FROM audit.events WHERE facility_id='"+facility+"';");assert.ok(!audit.includes(evidence)&&!audit.includes("SYN_PRIVATE_RESULT_INTERPRETATION"));
  const events=await sql("SELECT coalesce(jsonb_agg(payload)::text,'[]') FROM platform.outbox_events WHERE facility_id='"+facility+"' AND kind LIKE 'diagnostics.%';");assert.ok(!events.includes(evidence)&&!events.includes("SYN_PRIVATE_RESULT_INTERPRETATION")&&!events.includes(patient.id));
  await command("go",["test","-race","./internal/modules/diagnostics/...","./internal/modules/emr","./internal/modules/revenue","-count=1"],{cwd:path.join(root,"backend"),commandEnv:{...env,TEST_DATABASE_URL:env.DATABASE_URL}});
  pass("revoked current validator authority blocks committed replay; actual PostgreSQL/race covers barcode decoding, SQL immutability and owner rollback contracts");
  console.log(JSON.stringify({status:"passed",database:databaseName,checks:results.length,synthetic_data_only:true,pacs_adapter:"unconfigured",external_delivery:false},null,2));
  if(uiReview){const uiOrder=await item("POST","emr/encounters/"+encounter.id+"/orders",clinician,common({kind:"lab",code:references.examination.code,priority:"routine",instructions:"Synthetic UI diagnostics workflow; no actual investigation",quantity:"1.0000",requested_at:new Date().toISOString()}),201);await item("POST","emr/orders/"+uiOrder.id+"/submit",clinician,common({version:uiOrder.version}));try{await unlink(uiDonePath);}catch{}await writeFile(uiFixturePath,JSON.stringify({origin,email:email("maker"),password,totp_secret:makerSecret,reviewer_email:email("checker"),reviewer_totp_secret:checkerSecret,clinician_email:email("clinician"),clinician_totp_secret:clinicianSecret,database:databaseName,sample_case_id:lab.id,sample_pending_order_id:uiOrder.id,sample_radio_case_id:radio.id,sample_encounter_id:encounter.id}),{mode:0o600,flag:"wx"});uiFixtureCreated=true;console.log("UI_REVIEW_READY "+origin);const deadline=Date.now()+15*60000;let done=false;while(Date.now()<deadline){try{await access(uiDonePath);done=true;break;}catch{}await delay(1000);}if(!done)throw Error("T09 bounded UI handoff timed out");}
}catch(error){console.error(error instanceof Error?error.stack:"T09 smoke failed");console.error(JSON.stringify({status:"failed",database:databaseName,checks:results.length,synthetic_data_only:true}));process.exitCode=1;}
finally{if(uiFixtureCreated){try{await unlink(uiFixturePath);}catch{}}for(const child of children.reverse()){try{process.kill(-child.pid,"SIGTERM");}catch{}}}

