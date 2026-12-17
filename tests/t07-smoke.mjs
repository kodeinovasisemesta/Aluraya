#!/usr/bin/env node
import { ensureMappingAccounts } from "./finance-coa-fixture.mjs";
// T07: real browser-origin Next proxy -> Go -> fresh PostgreSQL database.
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
try { process.loadEnvFile(path.join(root, ".env")); } catch { throw new Error("Create .env with make env before running T07 smoke."); }
const runID = `${Date.now()}_${randomBytes(4).toString("hex")}`;
const databaseName = `aluraya_t07_${runID}_test`;
assert.match(databaseName, /^aluraya_t07_[0-9]+_[a-f0-9]+_test$/);
const apiPort = Number(process.env.T07_API_PORT ?? 8089), webPort = Number(process.env.T07_WEB_PORT ?? 3106);
for (const port of [apiPort, webPort]) assert.ok(Number.isInteger(port) && port > 1024 && port < 65536);
assert.notEqual(apiPort, webPort);
const origin = `http://127.0.0.1:${webPort}`, apiOrigin = `http://127.0.0.1:${apiPort}`;
const compose = ["compose", "--env-file", path.join(root, ".env"), "-f", path.join(root, "deploy/compose.yaml")];
const children = [], results = [];
const uiReview = process.argv.includes("--ui-review");
const uiFixturePath = path.join(root, "work/t07-ui-fixture.json"), uiDonePath = path.join(root, "work/t07-ui-done");
let uiFixtureCreated = false;
const password = randomBytes(24).toString("base64url");
const facility = randomUUID(), unitID = randomUUID();
const email = (role) => `t07-${role}-${runID}@example.test`;
function dbURL(value) {
  const url = new URL(value); assert.ok(["localhost", "127.0.0.1"].includes(url.hostname));
  url.pathname = `/${databaseName}`; return url.toString();
}
const env = {
  ...process.env, APP_ENV: "test", APP_VERSION: "t07-smoke", HTTP_ADDR: `127.0.0.1:${apiPort}`,
  DATABASE_URL: dbURL(process.env.DATABASE_URL), MIGRATIONS_DIR: path.join(root, "migrations"),
  TRUSTED_ORIGINS: origin, REQUIRE_ADMIN_MFA: "true", SESSION_TTL: "1h", LOG_LEVEL: "error",
  INTERNAL_API_URL: apiOrigin, NEXT_DIST_DIR: process.env.T07_NEXT_DIST_DIR || ".next-t07-smoke", PORT: String(webPort),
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
    const server = createServer(); server.once("error", () => reject(new Error(`Port ${port} occupied; choose T07_API_PORT/T07_WEB_PORT`)));
    server.listen(port, "127.0.0.1", () => server.close(resolve));
  });
}
async function ready(url, child) {
  const deadline = Date.now() + 120000;
  while (Date.now() < deadline) {
    if (child.exitCode !== null) throw new Error("T07 server exited before readiness");
    try { if ((await fetch(url, { signal: AbortSignal.timeout(2000) })).ok) return; } catch {}
    await delay(350);
  }
  throw new Error("T07 readiness timed out");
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
  await mkdir(path.join(root,"work"),{recursive:true});env.FILE_STORAGE_DIR=await mkdtemp(path.join(root,"work/t07-smoke-files-"));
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
  async function createClinicalStaff(profession,code,name,userID) {
    const staff=await item("POST","people/staff",maker,{employee_code:code,name,profession,...(userID?{user_id:userID}:{})},201);
    await item("POST","people/assignments",maker,{staff_id:staff.id,unit_id:unitID,effective_from:iso(-1),effective_until:iso(365)},201);
    let credential=await item("POST","people/credentials",maker,{staff_id:staff.id,document_type:"SYNTHETIC-LICENSE",number:"SYN-ONLY-"+code,issuer:"Synthetic Issuer",valid_from:iso(-1),valid_until:iso(365)},201);
    credential=await item("POST","people/credentials/"+credential.id+"/submit",maker,{version:credential.version});credential=await item("POST","people/credentials/"+credential.id+"/approve",checker,{version:credential.version});
    let privilege=await item("POST","people/privileges",maker,{staff_id:staff.id,credential_id:credential.id,unit_id:unitID,action_code:procedure.code,effective_from:iso(-0.5),effective_until:iso(300)},201);
    privilege=await item("POST","people/privileges/"+privilege.id+"/submit",maker,{version:privilege.version});privilege=await item("POST","people/privileges/"+privilege.id+"/approve",checker,{version:privilege.version});
    return {staff,credential,privilege};
  }
  const doctor=await createClinicalStaff("doctor","SYN_FD_DOC","Synthetic Doctor One",clinician.user.id);
  const doctor2=await createClinicalStaff("doctor","SYN_FD_DOC2","Synthetic Doctor Two");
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
  const visitPath = "frontdesk/encounters/" + encounter.id + "/summary";
  const deskVisit = await call("GET", visitPath, maker);
  assert.equal(deskVisit.mrn, workspace.context.patient.canonical.mrn);
  assert.equal(deskVisit.invoice.status, "empty");
  assert.ok(!("emr" in deskVisit) && !("care" in deskVisit));
  const doctorVisit = await call("GET", visitPath, clinician);
  assert.equal(doctorVisit.emr.status, "empty");
  assert.equal(doctorVisit.care.status, "empty");
  assert.ok(!("invoice" in doctorVisit));
  await call("GET", visitPath, other, undefined, 404);
  await call("GET", "frontdesk/encounters/" + randomUUID() + "/summary", other, undefined, 404);
  pass("visit summary limits financial and professional records to their authorized readers");
  await call("POST", "admin/users", maker, { email: email("nurse"), name: "Synthetic Shift Nurse", password,
    role: "clinician", facility_id: facility, unit_id: unitID }, 201);
  const nurse = await login(email("nurse"));
  const nurseSecret = await enroll(nurse);
  const { staff: nurseStaff } = await createClinicalStaff("nurse", "SYN_SHIFT_NURSE", "Synthetic Shift Nurse", nurse.user.id);
  const careAction = () => ({ idempotency_key: randomUUID(), reason: "Synthetic visit summary shift verification", evidence_ref: "SYN_T07_SHIFT" });
  const assignShift = end => item("POST", "care/assignments", maker, {
    ...careAction(), user_id: nurse.user.id, staff_id: nurseStaff.id, unit_id: unitID,
    action_code: procedure.code, shift_start: iso(-0.01), shift_end: end,
  }, 201);
  await call("GET", visitPath, nurse, undefined, 404);
  const shift = await assignShift(iso(0.25));
  const nursingContext = (await call("GET", "care/encounters/" + encounter.id, nurse)).context;
  const nursingNote = await item("POST", "care/encounters/" + encounter.id + "/notes", nurse, {
    ...careAction(), patient_id: nursingContext.patient.canonical.id, patient_version: nursingContext.patient.canonical.version,
    encounter_version: nursingContext.encounter.version, identity_confirmed: true, kind: "assessment",
    title: "Synthetic nursing assessment", text: "SYN_PRIVATE_SHIFT_NOTE", event_at: new Date().toISOString(),
  }, 201);
  const measuredAt = new Date().toISOString();
  const structured = {
    complaint: "SYN_STRUCTURED_COMPLAINT",
    vitals: [
      { code: "systolic", value: "120", unit: "mmHg", occurred_at: measuredAt },
      { code: "temperature", value: "36.5", unit: "°C", occurred_at: measuredAt },
    ],
    allergy: { status: "present", allergen: "SYN_ALLERGEN", reaction: "SYN_REACTION", source: "Synthetic patient interview" },
  };
  const assessmentPayload = {
    ...careAction(), patient_id: nursingContext.patient.canonical.id, patient_version: nursingContext.patient.canonical.version,
    encounter_version: nursingContext.encounter.version, identity_confirmed: true,
    kind: "assessment", title: "Synthetic structured assessment", text: "Synthetic supporting note", event_at: measuredAt,
    assessment: structured,
  };
  await call("POST", "care/encounters/" + encounter.id + "/notes", nurse,
    { ...assessmentPayload, idempotency_key: randomUUID(), assessment: { ...structured, allergy: { ...structured.allergy, reaction: "" } } }, 422);
  await call("POST", "care/encounters/" + encounter.id + "/notes", nurse,
    { ...assessmentPayload, idempotency_key: randomUUID(), assessment: { ...structured, vitals: [{ ...structured.vitals[0], unit: "%" }] } }, 422);
  await call("POST", "care/encounters/" + encounter.id + "/notes", clinician,
    { ...assessmentPayload, idempotency_key: randomUUID() }, 403);
  const newAssessment = await item("POST", "care/encounters/" + encounter.id + "/notes", nurse, assessmentPayload, 201);
  assert.equal(newAssessment.assessment.recorded_by_name, "Synthetic Shift Nurse");
  assert.equal(newAssessment.assessment.vitals[0].value, "120");
  const repeatAssessment = await item("POST", "care/encounters/" + encounter.id + "/notes", nurse, assessmentPayload, 200);
  assert.equal(repeatAssessment.id, newAssessment.id);
  const doctorDraft = await call("GET", "care/encounters/" + encounter.id, clinician);
  assert.ok(!JSON.stringify(doctorDraft).includes("SYN_STRUCTURED_COMPLAINT"));
  const finalized = await item("POST", "care/notes/" + newAssessment.id + "/finalize", nurse, {
    ...careAction(), patient_id: nursingContext.patient.canonical.id, patient_version: nursingContext.patient.canonical.version,
    encounter_version: nursingContext.encounter.version, identity_confirmed: true, version: newAssessment.version,
  }, 201);
  assert.equal(finalized.status, "final"); assert.ok(finalized.sha256);
  const doctorFinal = await call("GET", "care/encounters/" + encounter.id, clinician);
  assert.equal(doctorFinal.notes.find(row => row.id === finalized.id).assessment.complaint, structured.complaint);
  const nursingAddendum = await item("POST", "care/notes/" + finalized.id + "/addenda", nurse, {
    ...careAction(), patient_id: nursingContext.patient.canonical.id, patient_version: nursingContext.patient.canonical.version,
    encounter_version: nursingContext.encounter.version, identity_confirmed: true, version: finalized.version,
    text: "SYN_STRUCTURED_CORRECTION", event_at: new Date().toISOString(),
  }, 201);
  const doctorCorrected = await call("GET", "care/encounters/" + encounter.id, clinician);
  assert.equal(doctorCorrected.notes.find(row => row.id === finalized.id).sha256, finalized.sha256);
  assert.ok(doctorCorrected.addenda.some(row => row.id === nursingAddendum.id));
  pass("outpatient nursing assessment validates vitals and allergies, hides draft from physician, retains final and addendum");
  const nurseView = await call("GET", visitPath, nurse);
  assert.equal(nurseView.id, encounter.id);
  assert.equal(nurseView.care.status, finalized.status);
  assert.ok(nurseView.care.updated_at);
  assert.ok(!("emr" in nurseView) && !("invoice" in nurseView));
  assert.deepEqual(Object.keys(nurseView.care).sort(), ["status", "updated_at"]);
  assert.ok(!JSON.stringify(nurseView).includes("SYN_PRIVATE_SHIFT_NOTE"));
  await item("POST", "care/assignments/" + shift.id + "/revoke", maker, { ...careAction(), version: shift.version }, 201);
  await call("GET", visitPath, nurse, undefined, 404);
  const expiresAt = Date.now() + 6000;
  await assignShift(new Date(expiresAt).toISOString());
  assert.equal((await call("GET", visitPath, nurse)).care.status, finalized.status);
  await delay(Math.max(0, expiresAt - Date.now()) + 250);
  await call("GET", visitPath, nurse, undefined, 404);
  pass("nursing shift exposes only current care status, with no EMR, invoice or narrative; both revocation and natural expiry remove visit access");
  const worklist=await call("GET","emr/worklist",clinician);assert.ok(worklist.items.some(row=>row.id===encounter.id));
  assert.equal((await call("GET","emr/worklist",other)).items.length,0);assert.equal((await call("GET","emr/worklist",maker)).items.length,0);
  for(const kind of ["diagnosis","procedure","examination","drug","unit","template"]){
    const rows=await call("GET","emr/encounters/"+encounter.id+"/references?kind="+kind+"&limit=100",clinician);assert.ok(rows.items.length>0,kind+" owner list");
  }
  pass("assigned qualified doctor receives clinical context/worklist; administrator and unrelated clinician cannot open patient records");
  const context={encounter_id:encounter.id,patient_id:patient.id,patient_version:workspace.context.patient.canonical.version,encounter_version:workspace.context.encounter.version,identity_confirmed:true};
  const common=(extra={})=>({...context,idempotency_key:randomUUID(),...extra});
  let safety=await item("PUT","emr/encounters/"+encounter.id+"/safety",clinician,common({version:0,allergy_status:"unknown",allergies:[],problems:[],source:"Synthetic patient interview",reviewed_at:new Date().toISOString()}));
  safety=await item("PUT","emr/encounters/"+encounter.id+"/safety",clinician,common({version:safety.version,allergy_status:"reviewed_none",allergies:[],problems:[{code:references.diagnosis.code,status:"active"}],source:"Synthetic clinician reconciliation",reviewed_at:new Date().toISOString()}));
  const content={subjective:"SYN_PRIVATE_SOAP: synthetic patient history",objective:"Synthetic observation only",assessment:"Synthetic coded assessment, not a clinical recommendation",plan:"Synthetic plan for testing only",summary:"",instructions:"",text:"",diagnoses:[{code:references.diagnosis.code,role:"primary"}],vitals:[{code:"temperature",value:"36.5000",unit:"C",occurred_at:new Date().toISOString()}]};
  const docInput=common({kind:"soap",title:"Synthetic SOAP record",occurred_at:new Date().toISOString(),content});
  await call("POST","emr/encounters/"+encounter.id+"/documents",clinician,{...docInput,patient_id:patient2.id},409);
  await call("POST","emr/encounters/"+encounter.id+"/documents",clinician,{...docInput,encounter_version:999},409);
  await call("POST","emr/encounters/"+encounter.id+"/documents",clinician,{...docInput,content:{...content,vitals:[{code:"temperature",value:36.5,unit:"C",occurred_at:new Date().toISOString()}]}},422);
  const drafts=await Promise.all(Array.from({length:4},()=>request("POST","emr/encounters/"+encounter.id+"/documents",{session:clinician,body:docInput})));
  assert.equal(drafts.filter(r=>r.response.status===201).length,1);assert.ok(drafts.every(r=>[200,201].includes(r.response.status)));let document=drafts[0].value.item;assert.ok(drafts.every(r=>r.value.item.id===document.id));
  assert.equal(document.patient_snapshot.original.id,patient.id);
  const updatedVisit = await call("GET", visitPath, clinician);
  assert.equal(updatedVisit.emr.status, "draft");
  assert.ok(updatedVisit.emr.updated_at);
  assert.ok(!JSON.stringify(updatedVisit).includes("SYN_PRIVATE_SOAP"));
  const edits=await Promise.all(["one","two"].map(marker=>request("PATCH","emr/documents/"+document.id,{session:clinician,body:common({...docInput,idempotency_key:randomUUID(),version:document.version,content:{...content,plan:"Synthetic concurrent plan "+marker}})})));
  assert.deepEqual(edits.map(r=>r.response.status).sort(),[200,409]);document=edits.find(r=>r.response.status===200).value.item;
  pass("server drafts retain authorship and exact vital units; wrong patient, stale context and concurrent edit are guarded");
  document=await item("POST","emr/documents/"+document.id+"/finalize",clinician,common({version:document.version,reason:"Synthetic document reviewed and finalized"}));
  assert.equal(document.status,"final");assert.match(document.sha256,/^[0-9a-f]{64}$/);assert.equal(document.attestation.method,"authenticated_local_attestation");
  const immutable=JSON.stringify(document);
  const editFinal=await request("PATCH","emr/documents/"+document.id,{session:clinician,body:common({...docInput,version:document.version})});assert.ok([403,409].includes(editFinal.response.status));
  let addendum=await item("POST","emr/documents/"+document.id+"/addenda",clinician,common({kind:"soap",title:"Synthetic SOAP addendum",occurred_at:new Date().toISOString(),content:{...content,plan:"Synthetic corrected plan in append-only addendum"},reason:"Synthetic correction retains original final evidence"}),201);
  addendum=await item("POST","emr/documents/"+addendum.id+"/finalize",clinician,common({version:addendum.version,reason:"Synthetic addendum review complete"}));assert.equal(addendum.addendum_of_id,document.id);
  const originalAfterAddendum=(await call("GET","emr/documents/"+document.id,clinician)).item;
  assert.equal(Date.parse(originalAfterAddendum.finalized_at),Date.parse(document.finalized_at));
  assert.deepEqual({...originalAfterAddendum,finalized_at:null},{...JSON.parse(immutable),finalized_at:null});
  const exported=await request("GET","emr/documents/"+document.id+"/export?format=markdown",{session:clinician});assert.equal(exported.response.status,200);assert.match(exported.response.headers.get("Content-Disposition")??"",/attachment/);assert.ok(String(exported.value).includes(document.sha256));
  await call("GET","emr/documents/"+document.id+"/export",other,undefined,403);
  pass("final records preserve hash/local attestation and original content; addendum and authorized export keep evidence without certified-TTE claims");
  const consentBody=common({action_code:procedure.code,template_id:template.id,status:"granted",signatory_type:"patient",signatory_name:"Synthetic EMR Patient",relationship:"self",authority_source:"Synthetic direct patient statement",authority_reference:"SYN-AUTHORITY",evidence_reference:"SYN-LOCAL-CONSENT-EVIDENCE",decision_at:new Date().toISOString()});
  let consent=await item("POST","emr/encounters/"+encounter.id+"/consents",clinician,consentBody,201);
  assert.equal(consent.status,"granted");assert.equal(consent.template_snapshot.content_hash,template.content_hash);
  const orderInput=(kind,code,extra={})=>common({kind,code,priority:"routine",instructions:"SYN_PRIVATE_ORDER: explicit synthetic instructions only",quantity:"1",requested_at:new Date().toISOString(),...extra});
  let procedureOrder=await item("POST","emr/encounters/"+encounter.id+"/orders",clinician,orderInput("procedure",procedure.code,{consent_id:consent.id}),201);
  consent=await item("POST","emr/consents/"+consent.id+"/revoke",clinician,common({version:consent.version,reason:"Synthetic patient withdraws local procedural consent"}));
  const consentHistory=(await call("GET","emr/encounters/"+encounter.id+"/consents",clinician)).history.filter(row=>row.consent_id===consent.id);
  assert.equal(consentHistory.length,2);assert.equal(consentHistory[0].snapshot.status,"granted");assert.equal(consentHistory[1].snapshot.status,"revoked");
  await call("POST","emr/orders/"+procedureOrder.id+"/submit",clinician,common({version:procedureOrder.version,reason:"Synthetic submission blocked after consent revoke"}),409);
  let replacement=await item("POST","emr/encounters/"+encounter.id+"/consents",clinician,{...consentBody,idempotency_key:randomUUID()},201);
  procedureOrder=await item("PATCH","emr/orders/"+procedureOrder.id,clinician,orderInput("procedure",procedure.code,{consent_id:replacement.id,version:procedureOrder.version}));
  procedureOrder=await item("POST","emr/orders/"+procedureOrder.id+"/submit",clinician,common({version:procedureOrder.version,reason:"Synthetic procedure order with recorded consent"}));
  assert.equal(procedureOrder.status,"submitted");
  pass("clinical consent retains template/evidence/signatory; revoked consent cannot authorize procedure submission");
  const prescription={dose:"1.0000",dose_unit:"UNIT",route:"SYNTHETIC_ROUTE",frequency:"SYNTHETIC_FREQUENCY",duration:"SYNTHETIC_DURATION",quantity_unit:"UNIT",allergy_review_version:safety.version,allergy_review_confirmed:true,allergy_review_reason:""};
  await call("POST","emr/encounters/"+encounter.id+"/orders",clinician,orderInput("prescription",drug.code,{prescription:{...prescription,allergy_review_version:1}}),409);
  let rx=await item("POST","emr/encounters/"+encounter.id+"/orders",clinician,orderInput("prescription",drug.code,{quantity:"2",prescription}),201);
  assert.equal(rx.source_snapshot.dosage_form,"SIMULASI");assert.equal(rx.source_snapshot.strength,"SIMULASI");assert.equal(rx.source_snapshot.conversion_factor,"1.000000");
  const submitRx=common({version:rx.version,reason:"Synthetic prescriber explicitly reviewed structured directions"});
  const submitted=await Promise.all(Array.from({length:4},()=>request("POST","emr/orders/"+rx.id+"/submit",{session:clinician,body:submitRx})));
  assert.ok(submitted.every(r=>r.response.status===200));rx=submitted[0].value.item;assert.equal(rx.status,"submitted");
  let lab=await item("POST","emr/encounters/"+encounter.id+"/orders",clinician,orderInput("lab",references.examination.code),201);
  lab=await item("POST","emr/orders/"+lab.id+"/submit",clinician,common({version:lab.version,reason:"Synthetic laboratory order submission"}));
  let radiology=await item("POST","emr/encounters/"+encounter.id+"/orders",clinician,orderInput("radiology",references.examination.code),201);
  radiology=await item("POST","emr/orders/"+radiology.id+"/submit",clinician,common({version:radiology.version,reason:"Synthetic radiology order submission"}));
  let consultation=await item("POST","emr/encounters/"+encounter.id+"/orders",clinician,orderInput("consultation",unitID),201);
  consultation=await item("POST","emr/orders/"+consultation.id+"/submit",clinician,common({version:consultation.version,reason:"Synthetic consultation order submission"}));
  const tasks=(await call("GET","emr/encounters/"+encounter.id+"/tasks",clinician)).items;assert.equal(tasks.length,5);assert.ok(tasks.every(t=>t.status==="pending"));
  assert.equal(tasks.filter(t=>t.order_id===rx.id).length,1);assert.equal((await call("GET","revenue/charges",maker)).items.length,0);
  lab=await item("POST","emr/orders/"+lab.id+"/cancel",clinician,common({version:lab.version,reason:"Synthetic lab cancelled before downstream acceptance"}));assert.equal(lab.status,"cancelled");
  const correction=await item("POST","emr/orders/"+rx.id+"/corrections",clinician,common({version:rx.version,reason:"Synthetic prescriber correction requested for downstream review"}),201);assert.equal(correction.status,"pending");
  const critical=await call("GET","emr/encounters/"+encounter.id+"/critical-results",clinician);assert.equal(critical.items.length,0);
  pass("typed procedure/consultation/lab/radiology/eRx create one pending downstream task each; no fulfillment, stock or charge is simulated");
  let procedureTariff = await item("POST", "revenue/tariffs", maker, {code:"SYN_T07_PROC_PRICE",name:"Synthetic procedure price",currency:"IDR",service_kind:"procedure",service_code:procedure.code,price:"150.25",effective_from:today,effective_until:today}, 201);
  procedureTariff = await item("POST", "revenue/tariffs/"+procedureTariff.id+"/submit", maker, {version:procedureTariff.version});
  procedureTariff = await item("POST", "revenue/tariffs/"+procedureTariff.id+"/approve", checker, {version:procedureTariff.version});
  let futureTariff = await item("POST", "revenue/tariffs", maker, {code:"SYN_T07_PROC_FUTURE",name:"Synthetic future procedure price",currency:"IDR",service_kind:"procedure",service_code:procedure.code,price:"300",effective_from:new Date(Date.now()+86400000).toLocaleDateString("en-CA",{timeZone:"Asia/Jakarta"})}, 201);
  futureTariff = await item("POST", "revenue/tariffs/"+futureTariff.id+"/submit", maker, {version:futureTariff.version});
  futureTariff = await item("POST", "revenue/tariffs/"+futureTariff.id+"/approve", checker, {version:futureTariff.version});
  let ar = await item("POST","finance/mappings",maker,{code:"SYN_T07_AR",name:"Synthetic procedure AR",patient_ar_account:"SYN_PATIENT_AR",payer_ar_account:"SYN_PAYER_AR",unbilled_revenue_account:"SYN_UNBILLED"},201);
  await ensureMappingAccounts({ item, call, maker, checker }, ar);
  ar = await item("POST","finance/mappings/"+ar.id+"/submit",maker,{version:ar.version});
  await item("POST","finance/mappings/"+ar.id+"/approve",checker,{version:ar.version});
  const procTask = tasks.find(task => task.order_id === procedureOrder.id);
  const performedAt = new Date().toISOString();
  const tariffsPath = "emr/orders/"+procedureOrder.id+"/procedure-tariffs?occurred_at="+encodeURIComponent(performedAt);
  const candidates = (await call("GET", tariffsPath, clinician)).items;
  assert.ok(candidates.some(tariff => tariff.id === procedureTariff.id && tariff.price === "150.2500"));
  assert.ok(!candidates.some(tariff => tariff.id === futureTariff.id));
  await call("GET",tariffsPath,other,undefined,403);
  await call("GET","emr/orders/"+procedureOrder.id+"/procedure-tariffs?occurred_at="+encodeURIComponent(iso(1)),clinician,undefined,422);
  const procedurePath = "emr/orders/"+procedureOrder.id+"/performed";
  const procedureBody = {...context,idempotency_key:randomUUID(),order_version:procedureOrder.version,task_version:procTask.version,tariff_id:procedureTariff.id,occurred_at:performedAt,evidence:"Synthetic actual procedure evidence"};
  const procedureCounts = async () => (await sql("SELECT (SELECT count(*) FROM emr.outpatient_procedures)::text||','||(SELECT count(*) FROM emr.outpatient_procedure_charges)::text||','||(SELECT count(*) FROM revenue.charges WHERE source_domain='care.procedure')::text||','||(SELECT count(*) FROM revenue.quotes)::text||','||(SELECT count(*) FROM finance.posting_intents)::text")).trim();
  const priorCounts = await procedureCounts();
  await call("POST",procedurePath,other,procedureBody,403);
  await call("POST",procedurePath,clinician,{...procedureBody,patient_id:patient2.id,idempotency_key:randomUUID()},409);
  await call("POST",procedurePath,clinician,{...procedureBody,tariff_id:randomUUID(),idempotency_key:randomUUID()},404);
  assert.equal(await procedureCounts(),priorCounts);
  const revokedConsent = await item("POST","emr/encounters/"+encounter.id+"/consents",clinician,{...consentBody,idempotency_key:randomUUID()},201);
  let revokedOrder = await item("POST","emr/encounters/"+encounter.id+"/orders",clinician,orderInput("procedure",procedure.code,{consent_id:revokedConsent.id}),201);
  revokedOrder = await item("POST","emr/orders/"+revokedOrder.id+"/submit",clinician,common({version:revokedOrder.version,reason:"Synthetic consent revocation test"}));
  const revokedTask = (await call("GET","emr/encounters/"+encounter.id+"/tasks",clinician)).items.find(task=>task.order_id===revokedOrder.id);
  await item("POST","emr/consents/"+revokedConsent.id+"/revoke",clinician,common({version:revokedConsent.version,reason:"Synthetic withdrawal before performance"}));
  await call("POST","emr/orders/"+revokedOrder.id+"/performed",clinician,{...procedureBody,idempotency_key:randomUUID(),order_version:revokedOrder.version,task_version:revokedTask.version,occurred_at:new Date().toISOString()},409);
  assert.equal(await procedureCounts(),priorCounts);
  await sql("CREATE FUNCTION emr.synthetic_proc_failure() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'synthetic failure'; END $$; CREATE TRIGGER synthetic_proc_failure BEFORE INSERT ON emr.outpatient_procedure_charges FOR EACH ROW EXECUTE FUNCTION emr.synthetic_proc_failure();");
  try { await call("POST",procedurePath,clinician,procedureBody,503); } finally { await sql("DROP TRIGGER synthetic_proc_failure ON emr.outpatient_procedure_charges; DROP FUNCTION emr.synthetic_proc_failure();"); }
  assert.equal(await procedureCounts(),priorCounts);
  assert.equal((await call("GET","emr/encounters/"+encounter.id+"/tasks",clinician)).items.find(task=>task.id===procTask.id).status,"pending");
  const procedureAttempts = await Promise.all(Array.from({length:4},()=>request("POST",procedurePath,{session:clinician,body:procedureBody})));
  assert.equal(procedureAttempts.filter(value=>value.response.status===201).length,1);
  assert.ok(procedureAttempts.every(value=>[200,201].includes(value.response.status)));
  const performance = procedureAttempts[0].value.item;
  assert.ok(procedureAttempts.every(value=>value.value.item.id===performance.id));
  assert.equal((await call("GET","emr/encounters/"+encounter.id+"/tasks",clinician)).items.find(task=>task.id===procTask.id).status,"completed");
  const worklistRows = (await call("GET","revenue/billing/worklist?encounter_id="+encounter.id,maker)).items;
  const billable = worklistRows.find(row=>row.id===performance.charge_id);
  assert.ok(billable && billable.eligible);
  assert.equal(billable.source.id,performance.id);
  assert.equal(billable.source.charge_id,performance.charge_id);
  assert.equal(billable.source.encounter_id,encounter.id);
  assert.equal(billable.source.code,procedure.code);
  assert.equal(Number(billable.source.quantity),Number(procedureOrder.quantity));
  const financial = { patient_id:patient.id, patient_version:patient.version, identity_confirmed:true,
    idempotency_key:randomUUID(), reason:"Synthetic procedure billing review", evidence_ref:"Synthetic procedure billing evidence" };
  const invoice = await item("POST","revenue/billing/invoices",maker,{...financial,encounter_id:encounter.id,charge_ids:[performance.charge_id],package_group_ids:[],due_date:new Date(Date.now()+7*86400000).toLocaleDateString("en-CA",{timeZone:"Asia/Jakarta"})},201);
  const issuedInvoice = await item("POST","revenue/billing/invoices/"+invoice.id+"/issue",maker,{...financial,idempotency_key:randomUUID(),version:invoice.version},201);
  assert.equal(issuedInvoice.status,"issued"); assert.equal(issuedInvoice.net_amount,"150.0000");
  const invoiceDetail = await call("GET","revenue/billing/invoices/"+invoice.id,maker);
  assert.ok(invoiceDetail.lines.some(line=>line.charge_id===performance.charge_id));
  // Exercise the entire outpatient procedure-to-cash handoff on this same
  // synthetic encounter, including the finance prerequisite used by the UI.
  let cashMapping = await item("POST","finance/cash-mappings",maker,{code:"SYN_T07_CASH",name:"Synthetic outpatient cash accounts",cash_account:"SYN_CASH",bank_account:"SYN_BANK",deposit_liability_account:"SYN_DEPOSIT",discount_account:"SYN_DISCOUNT"},201);
  await ensureMappingAccounts({ item, call, maker, checker }, cashMapping);
  cashMapping = await item("POST","finance/cash-mappings/"+cashMapping.id+"/submit",maker,{version:cashMapping.version});
  await item("POST","finance/cash-mappings/"+cashMapping.id+"/approve",checker,{version:cashMapping.version});
  const cashierShift = await item("POST","revenue/billing/shifts",maker,{idempotency_key:randomUUID(),opening_cash:"0",reason:"Synthetic outpatient cashier shift",evidence_ref:"SYN-T07-SHIFT"},201);
  const payment = await item("POST","revenue/billing/payments",maker,{...financial,idempotency_key:randomUUID(),invoice_id:invoice.id,kind:"invoice",party:"patient",method:"cash",amount:issuedInvoice.patient_amount,shift_id:cashierShift.id,received_at:new Date().toISOString(),external_reference:"SYN-T07-CASH-PAYMENT"},201);
  const paidInvoice = await call("GET","revenue/billing/invoices/"+invoice.id,maker);
  assert.equal(paidInvoice.balance.patient_due,"0.0000");
  assert.equal(paidInvoice.balance.patient_paid,issuedInvoice.patient_amount);
  const paymentDetail = await call("GET","revenue/billing/payments/"+payment.id,maker);
  assert.ok(paymentDetail.receipt?.number);
  pass("performed outpatient procedure reaches an issued invoice, cash receipt and zero patient balance");
  await call("POST",procedurePath,clinician,{...procedureBody,idempotency_key:randomUUID()},409);
  pass("performed procedure has one immutable owner source and billable charge; consent, tariff, rollback and concurrent replay are enforced");
  const deferredConsent = await item("POST","emr/encounters/"+encounter.id+"/consents",clinician,{...consentBody,idempotency_key:randomUUID()},201);
  let deferredOrder = await item("POST","emr/encounters/"+encounter.id+"/orders",clinician,orderInput("procedure",procedure.code,{consent_id:deferredConsent.id}),201);
  deferredOrder = await item("POST","emr/orders/"+deferredOrder.id+"/submit",clinician,common({version:deferredOrder.version,reason:"Synthetic deferred charge order"}));
  const deferredTask = (await call("GET","emr/encounters/"+encounter.id+"/tasks",clinician)).items.find(task=>task.order_id===deferredOrder.id);
  const deferred = await item("POST","emr/orders/"+deferredOrder.id+"/performed",clinician,{...context,idempotency_key:randomUUID(),order_version:deferredOrder.version,task_version:deferredTask.version,occurred_at:new Date().toISOString(),evidence:"Synthetic performed service for deferred billing"},201);
  assert.equal(deferred.charge_id,null);
  assert.equal((await call("GET","emr/encounters/"+encounter.id+"/tasks",clinician)).items.find(task=>task.id===deferredTask.id).status,"completed");
  const pendingPath="revenue/billing/pending-procedures?limit=100&offset=0";
  await call("GET",pendingPath,clinician,undefined,403);
  const pending=(await call("GET",pendingPath,maker)).items.find(row=>row.id===deferred.id);
  assert.ok(pending);assert.equal(pending.patient_id,patient.id);assert.ok(!JSON.stringify(pending).includes("Synthetic performed service"));
  const deferredTariffs=(await call("GET","revenue/billing/procedures/"+deferred.id+"/tariffs",maker)).items;
  assert.ok(deferredTariffs.some(tariff=>tariff.id===procedureTariff.id));
  await item("POST","emr/consents/"+deferredConsent.id+"/revoke",clinician,common({version:deferredConsent.version,reason:"Synthetic consent revoked after performance"}));
  const deferredChargePath="revenue/billing/procedures/"+deferred.id+"/charge";
  const deferredCharge={idempotency_key:randomUUID(),patient_id:pending.patient_id,patient_version:pending.patient_version,identity_confirmed:true,tariff_id:procedureTariff.id};
  await call("POST",deferredChargePath,clinician,deferredCharge,403);
  await call("POST",deferredChargePath,maker,{...deferredCharge,idempotency_key:randomUUID(),patient_id:patient2.id},409);
  await call("POST",deferredChargePath,maker,{...deferredCharge,idempotency_key:randomUUID(),tariff_id:randomUUID()},404);
  assert.ok((await call("GET",pendingPath,maker)).items.some(row=>row.id===deferred.id));
  const deferredAttempts=await Promise.all(Array.from({length:4},()=>request("POST",deferredChargePath,{session:maker,body:deferredCharge})));
  assert.equal(deferredAttempts.filter(result=>result.response.status===201).length,1);
  assert.ok(deferredAttempts.every(result=>[200,201].includes(result.response.status)));
  const deferredReceipt=deferredAttempts[0].value.item;
  assert.ok(deferredReceipt.charge_id && deferredAttempts.every(result=>result.value.item.charge_id===deferredReceipt.charge_id));
  assert.ok(!(await call("GET",pendingPath,maker)).items.some(row=>row.id===deferred.id));
  const deferredBillable=(await call("GET","revenue/billing/worklist?encounter_id="+encounter.id,maker)).items.find(row=>row.id===deferredReceipt.charge_id);
  assert.ok(deferredBillable?.eligible);assert.equal(deferredBillable.source.id,deferred.id);
  await call("POST",deferredChargePath,maker,{...deferredCharge,idempotency_key:randomUUID()},409);
  pass("performed care can wait for Billing; authorized staff charges it exactly once even after consent changes");
  // Synthetic records are created only in this disposable test database to exercise the real pagination boundary.
  await sql(`CREATE TABLE emr.synthetic_paging_ids AS SELECT gen_random_uuid() AS order_id,gen_random_uuid() AS task_id,gen_random_uuid() AS procedure_id FROM generate_series(1,101);
    INSERT INTO emr.orders SELECT (jsonb_populate_record(NULL::emr.orders,to_jsonb(src)||jsonb_build_object('id',ids.order_id))).* FROM emr.orders src CROSS JOIN emr.synthetic_paging_ids ids WHERE src.id='${procedureOrder.id}';
    INSERT INTO emr.order_tasks SELECT (jsonb_populate_record(NULL::emr.order_tasks,to_jsonb(src)||jsonb_build_object('id',ids.task_id,'order_id',ids.order_id))).* FROM emr.order_tasks src CROSS JOIN emr.synthetic_paging_ids ids WHERE src.id='${procTask.id}';
    INSERT INTO emr.outpatient_procedures SELECT (jsonb_populate_record(NULL::emr.outpatient_procedures,to_jsonb(src)||jsonb_build_object('id',ids.procedure_id,'order_id',ids.order_id,'task_id',ids.task_id))).* FROM emr.outpatient_procedures src CROSS JOIN emr.synthetic_paging_ids ids WHERE src.id='${deferred.id}';`);
  try {
    const page1=await call("GET","revenue/billing/pending-procedures?limit=100&offset=0",maker);
    const page2=await call("GET","revenue/billing/pending-procedures?limit=100&offset=100",maker);
    assert.equal(page1.items.length,100);assert.equal(page1.has_more,true);assert.equal(page2.items.length,1);
    assert.ok(!page1.items.some(row=>row.id===page2.items[0].id));
  } finally {
    await sql("DELETE FROM emr.outpatient_procedures WHERE id IN (SELECT procedure_id FROM emr.synthetic_paging_ids); DELETE FROM emr.order_tasks WHERE id IN (SELECT task_id FROM emr.synthetic_paging_ids); DELETE FROM emr.orders WHERE id IN (SELECT order_id FROM emr.synthetic_paging_ids); DROP TABLE emr.synthetic_paging_ids;");
  }
  pass("pending procedure worklist reaches records after the first 100 without duplicating rows");




  const completionPath = "emr/encounters/" + encounter.id + "/completion";
  const conditionPath = "emr/encounters/" + encounter.id + "/satusehat/conditions";
  const finishedPath = "emr/encounters/" + encounter.id + "/satusehat/finished";
  const departureCorrectionsPath = "emr/encounters/" + encounter.id + "/satusehat/departure/corrections";
  const departurePublicationPath = "emr/encounters/" + encounter.id + "/satusehat/departure/publication";
  expect(await request("GET", finishedPath), 401, "anonymous encounter closure");
  expect(await request("GET", departurePublicationPath), 401, "anonymous correction publication");
  expect(await request("GET", departureCorrectionsPath), 401, "anonymous departure corrections");
  await call("GET", finishedPath, maker, undefined, 403);
  await call("GET", finishedPath, other, undefined, 403);
  await call("GET", departureCorrectionsPath, maker, undefined, 403);
  await call("GET", departureCorrectionsPath, other, undefined, 403);
  await call("GET", departurePublicationPath, maker, undefined, 403);
  await call("GET", departurePublicationPath, other, undefined, 403);
  expect(await request("GET", conditionPath), 401, "anonymous diagnosis publication");
  await call("GET", conditionPath, maker, undefined, 403);
  await call("GET", conditionPath, other, undefined, 403);
  const beforeClosure = await call("GET", conditionPath, clinician);
  assert.ok(beforeClosure.blockers.includes("completion_missing"));
  assert.deepEqual(beforeClosure.items, []);
  const firstReview = await call("GET", completionPath, clinician);
  assert.equal(firstReview.completion, null);
  assert.equal((await call("GET", visitPath, clinician)).clinical.status, "open");
  await call("GET", completionPath, maker, undefined, 403);
  await call("GET", completionPath, other, undefined, 403);
  assert.ok(!("clinical" in await call("GET", visitPath, maker)));
  assert.ok(firstReview.sources.tasks.some(task => task.status === "pending"));
  const pendingDraft = await item("POST", "emr/encounters/" + encounter.id + "/orders", clinician,
    orderInput("lab", references.examination.code), 201);
  const completionBody = { ...context, idempotency_key: randomUUID(), review_hash: firstReview.review_hash,
    document_id: document.id, followup_instructions: "Synthetic followup plan", responsible_confirmed: true };
  await call("POST", completionPath, clinician, completionBody, 409);
  let freshReview = await call("GET", completionPath, clinician);
  await call("POST", completionPath, clinician, { ...completionBody, idempotency_key: randomUUID(),
    review_hash: freshReview.review_hash, followup_instructions: "" }, 422);
  await call("POST", completionPath, clinician, { ...completionBody, idempotency_key: randomUUID(),
    review_hash: freshReview.review_hash, patient_id: patient2.id }, 409);
  await call("POST", completionPath, clinician, { ...completionBody, idempotency_key: randomUUID(),
    review_hash: freshReview.review_hash, document_id: randomUUID() }, 409);
  const body = { ...completionBody, idempotency_key: randomUUID(), review_hash: freshReview.review_hash };
  const closureAttempts = await Promise.all(Array.from({ length: 3 }, () => request("POST", completionPath, { session: clinician, body })));
  assert.equal(closureAttempts.filter(value => value.response.status === 201).length, 1);
  assert.ok(closureAttempts.every(value => [200, 201].includes(value.response.status)));
  const closureID = closureAttempts[0].value.item.id;
  assert.ok(closureAttempts.every(value => value.value.item.id === closureID));
  assert.equal(closureAttempts[0].value.item.responsible_user_id, clinician.user.id);
  const afterCompletion = await call("GET", completionPath, clinician);
  const finish = await call("GET", finishedPath, clinician);
  assert.equal(finish.mode, "disabled");
  assert.equal(finish.can_send, false);
  assert.ok(finish.blockers.includes("connector_disabled"));
  const sendFinish = { action: "send", review_token: finish.review_token };
  const departureCorrection = { departed_at: new Date().toISOString(), reason: "Synthetic corrected departure time", review_token: finish.review_token };
  const outboundCorrection = await call("GET", departurePublicationPath, clinician);
  assert.equal(outboundCorrection.mode, "disabled");
  assert.equal(outboundCorrection.can_send, false);
  const publishCorrection = { action: "send", review_token: outboundCorrection.review_token };
  expect(await request("POST", departurePublicationPath, { session: clinician, csrf: "invalid", body: publishCorrection }), 403, "correction publication CSRF");
  await call("POST", departurePublicationPath, other, publishCorrection, 403);
  await call("POST", departurePublicationPath, clinician, publishCorrection, 409);
  expect(await request("POST", departureCorrectionsPath, { session: clinician, csrf: "invalid", body: departureCorrection }), 403, "departure correction CSRF");
  await call("POST", departureCorrectionsPath, other, departureCorrection, 403);
  await call("POST", departureCorrectionsPath, clinician, departureCorrection, 409);
  expect(await request("POST", finishedPath, { session: clinician, csrf: "invalid", body: sendFinish }), 403, "encounter closure CSRF");
  await call("POST", finishedPath, other, sendFinish, 403);
  await call("POST", finishedPath, clinician, sendFinish, 409);
  pass("sandbox encounter closure respects clinical authority, disabled mode and CSRF");
  const diagnoses = await call("GET", conditionPath, clinician);
  assert.equal(diagnoses.mode, "disabled");
  assert.ok(diagnoses.blockers.includes("connector_disabled"));
  assert.ok(diagnoses.blockers.includes("addendum_review"));
  assert.equal(diagnoses.document_id, document.id);
  assert.equal(diagnoses.items.length, 1);
  const localDiagnosis = diagnoses.items[0];
  assert.ok(localDiagnosis.blockers.includes("terminology_unmapped"));
  assert.equal(localDiagnosis.can_send, false);
  assert.ok(!JSON.stringify(diagnoses).includes("SYN_PRIVATE_SOAP"));
  const sendCondition = { action: "send", diagnosis_key: localDiagnosis.diagnosis_key, review_token: localDiagnosis.review_token };
  expect(await request("POST", conditionPath, { session: clinician, csrf: "invalid", body: sendCondition }), 403, "condition CSRF");
  await call("POST", conditionPath, other, sendCondition, 403);
  await call("POST", conditionPath, clinician, sendCondition, 409);
  assert.equal((await call("GET", conditionPath, clinician)).items[0].status, "not_sent");
  pass("diagnosis publication follows the assigned doctor, signed closure document, approved terminology and addendum state");
  assert.equal(afterCompletion.completion.id, closureID);
  assert.ok(afterCompletion.completion.reviewed_snapshot.orders.some(order => order.id === pendingDraft.id));
  assert.equal((await call("GET", visitPath, clinician)).clinical.status, "completed");
  assert.ok(!("clinical" in await call("GET", visitPath, maker)));
  await call("POST", completionPath, clinician, { ...body, idempotency_key: randomUUID() }, 409);
  pass("DPJP completes outpatient clinical review with pending-work plan, stale-snapshot protection and a single idempotent record");

  const noOrderBooking = await item("POST", "frontdesk/bookings", maker, {
    idempotency_key: randomUUID(), schedule_id: session.id, patient_id: patient3.id,
    expected_patient_version: patient3.version, identity_confirmed: true,
    referral: { kind: "self", source: "", reference: "" },
    verification: { status: "pending", source: "synthetic_intake", reference: "", reason: "" },
    priority: "normal", priority_reason: "",
  }, 201);
  const noOrderEncounter = await item("POST", "frontdesk/bookings/" + noOrderBooking.id + "/check-in", maker, {
    version: noOrderBooking.version, idempotency_key: randomUUID(), patient_id: patient3.id,
    expected_patient_version: patient3.version, identity_confirmed: true,
  }, 201);
  const emptyContext = (await call("GET", "emr/encounters/" + noOrderEncounter.id + "/context", clinician)).context;
  const noOrderContext = { encounter_id: noOrderEncounter.id, patient_id: emptyContext.patient.canonical.id,
    patient_version: emptyContext.patient.canonical.version, encounter_version: emptyContext.encounter.version,
    identity_confirmed: true };
  let emptyDoc = await item("POST", "emr/encounters/" + noOrderEncounter.id + "/documents", clinician, {
    ...noOrderContext, idempotency_key: randomUUID(), kind: "soap", title: "Synthetic visit without order",
    occurred_at: new Date().toISOString(), content,
  }, 201);
  emptyDoc = await item("POST", "emr/documents/" + emptyDoc.id + "/finalize", clinician, {
    ...noOrderContext, idempotency_key: randomUUID(), version: emptyDoc.version, reason: "Synthetic final review without an order",
  });
  const noOrderPath = "emr/encounters/" + noOrderEncounter.id + "/completion";
  const noOrderReview = await call("GET", noOrderPath, clinician);
  assert.equal(noOrderReview.sources.orders.length, 0);
  const noOrderCompletion = await item("POST", noOrderPath, clinician, {
    ...noOrderContext, idempotency_key: randomUUID(), review_hash: noOrderReview.review_hash,
    document_id: emptyDoc.id, followup_instructions: "", responsible_confirmed: true,
  }, 201);
  assert.equal(noOrderCompletion.document_id, emptyDoc.id);
  assert.equal((await call("GET", "frontdesk/encounters/" + noOrderEncounter.id + "/summary", clinician)).clinical.status, "completed");
  pass("outpatient without orders can be completed using a finalized clinical document");


  const timeline=await call("GET","emr/encounters/"+encounter.id+"/timeline",clinician);assert.ok(timeline.documents.some(d=>d.id===document.id));assert.ok(timeline.documents.some(d=>d.id===addendum.id));
  const audit=await call("GET","audit/events",maker);assert.ok(audit.events.some(e=>e.action.startsWith("emr.")));assert.ok(!JSON.stringify(audit).includes("SYN_PRIVATE_"));
  const payloads=await sql("SELECT payload::text FROM platform.outbox_events WHERE facility_id='"+facility+"'::uuid AND kind LIKE 'emr.%';");
  assert.ok(payloads.includes(document.id));assert.ok(payloads.includes(rx.id));assert.ok(!payloads.includes("SYN_PRIVATE_"));assert.ok(!payloads.includes(patient.id));assert.ok(!payloads.includes("Synthetic Non-drug"));assert.ok(!payloads.includes("SYNTHETIC_ROUTE"));
  const delivered=await sql("SELECT count(*) FROM platform.outbox_events WHERE facility_id='"+facility+"'::uuid AND kind LIKE 'emr.%' AND status='delivered';");assert.equal(delivered.trim(),"0");
  pass("timeline, clinical audit and outbox metadata retain evidence while excluding clinical narratives, regimens and patient identifiers");
  await call("POST","people/privileges/"+doctor.privilege.id+"/revoke",checker,{version:doctor.privilege.version,reason:"Synthetic privilege revoked for clinical access regression"});
  await call("GET","emr/encounters/"+encounter.id+"/context",clinician,undefined,403);await call("GET","emr/documents/"+document.id+"/export",clinician,undefined,403);
  await call("GET", visitPath, clinician, undefined, 404);
  await call("GET", conditionPath, clinician, undefined, 403);
  await call("GET", finishedPath, clinician, undefined, 403);
  await call("GET", departureCorrectionsPath, clinician, undefined, 403);
  await call("GET", departurePublicationPath, clinician, undefined, 403);
  await call("POST","emr/encounters/"+encounter.id+"/documents",clinician,docInput,403);
  let restored=await item("POST","people/privileges",maker,{staff_id:doctor.staff.id,credential_id:doctor.credential.id,unit_id:unitID,action_code:procedure.code,effective_from:iso(-0.5),effective_until:iso(200),supersedes_id:doctor.privilege.id},201);
  restored=await item("POST","people/privileges/"+restored.id+"/submit",maker,{version:restored.version});await item("POST","people/privileges/"+restored.id+"/approve",checker,{version:restored.version});
  assert.equal((await call("GET","emr/encounters/"+encounter.id+"/context",clinician)).context.encounter.id,encounter.id);
  pass("current privilege revocation blocks reads, export and committed-response replay; restored reviewed privilege permits care context again");
  await command("go",["test","-race","-count=1","./internal/modules/emr/...","./internal/modules/people/api/...","./internal/modules/master/api/..."],{cwd:path.join(root,"backend"),commandEnv:{...env,TEST_DATABASE_URL:env.DATABASE_URL}});
  pass("real PostgreSQL/race tests cover final immutability, parallel edits, context guards, task source deduplication and critical acknowledgement contracts");
  console.log(JSON.stringify({status:"passed",database:databaseName,checks:results.length,synthetic_data_only:true,external_clinical_delivery:false,certified_signature:false},null,2));
  if(uiReview){
    let uiProcedureOrder = await item("POST","emr/encounters/"+encounter.id+"/orders",clinician,orderInput("procedure",procedure.code,{consent_id:replacement.id}),201);
    uiProcedureOrder = await item("POST","emr/orders/"+uiProcedureOrder.id+"/submit",clinician,common({version:uiProcedureOrder.version,reason:"Synthetic UI procedure order"}));
    await item("POST", "care/assignments", maker, {
      ...careAction(), user_id: nurse.user.id, staff_id: nurseStaff.id, unit_id: unitID,
      action_code: procedure.code, shift_start: new Date().toISOString(), shift_end: iso(0.1),
    }, 201);
    await writeFile(uiFixturePath,JSON.stringify({origin,email:email("clinician"),maker_email:email("maker"),maker_totp_secret:makerSecret,nurse_email:email("nurse"),nurse_totp_secret:nurseSecret,password,totp_secret:clinicianSecret,mfa_reuse_after:new Date((Math.floor(Date.now()/30000)+1)*30000).toISOString(),database:databaseName,sample_encounter_id:encounter.id,sample_document_id:document.id,sample_order_id:rx.id,sample_procedure_order_id:uiProcedureOrder.id}),{mode:0o600,flag:"wx"});uiFixtureCreated=true;console.log("UI_REVIEW_READY "+origin);const deadline=Date.now()+15*60000;let completed=false;while(Date.now()<deadline){try{if((await readFile(uiDonePath,"utf8")).trim()===databaseName){completed=true;break;}}catch{}await delay(1000);}if(!completed)throw new Error("UI review exceeded bounded handoff");
  }
}catch(error){
 console.error("FAIL "+(error instanceof Error?error.message:"T07 smoke failed"));console.error(JSON.stringify({status:"failed",database:databaseName,passed:results.length,synthetic_data_only:true}));process.exitCode=1;
}finally{
 if(uiFixtureCreated){try{await unlink(uiFixturePath);}catch{}}
 for(const child of children.reverse()){if(child.pid){try{process.kill(-child.pid,"SIGTERM");}catch{}}}await delay(1500);for(const child of children){if(child.pid&&child.exitCode===null){try{process.kill(-child.pid,"SIGKILL");}catch{}}}
}

