#!/usr/bin/env node
import { ensureMappingAccounts } from "./finance-coa-fixture.mjs";
// T10: real browser-origin Next proxy -> Go -> fresh PostgreSQL database.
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
try { process.loadEnvFile(path.join(root, ".env")); } catch { throw new Error("Create .env with make env before running T10 smoke."); }
const runID = `${Date.now()}_${randomBytes(4).toString("hex")}`;
const databaseName = `aluraya_t10_${runID}_test`;
assert.match(databaseName, /^aluraya_t10_[0-9]+_[a-f0-9]+_test$/);
const apiPort = Number(process.env.T10_API_PORT ?? 8092), webPort = Number(process.env.T10_WEB_PORT ?? 3109);
for (const port of [apiPort, webPort]) assert.ok(Number.isInteger(port) && port > 1024 && port < 65536);
assert.notEqual(apiPort, webPort);
const origin = `http://127.0.0.1:${webPort}`, apiOrigin = `http://127.0.0.1:${apiPort}`;
const compose = ["compose", "--env-file", path.join(root, ".env"), "-f", path.join(root, "deploy/compose.yaml")];
const children = [], results = [];
const uiReview = process.argv.includes("--ui-review");
const uiFixturePath = path.join(root, "work/t10-ui-fixture.json"), uiDonePath = path.join(root, "work/t10-ui-done");
let uiFixtureCreated = false;
const password = randomBytes(24).toString("base64url");
const facility = randomUUID(), unitID = randomUUID();
const email = (role) => `t10-${role}-${runID}@example.test`;
function dbURL(value) {
  const url = new URL(value); assert.ok(["localhost", "127.0.0.1"].includes(url.hostname));
  url.pathname = `/${databaseName}`; return url.toString();
}
const env = {
  ...process.env, APP_ENV: "test", APP_VERSION: "t10-smoke", HTTP_ADDR: `127.0.0.1:${apiPort}`,
  DATABASE_URL: dbURL(process.env.DATABASE_URL), MIGRATIONS_DIR: path.join(root, "migrations"),
  TRUSTED_ORIGINS: origin, REQUIRE_ADMIN_MFA: "true", SESSION_TTL: "1h", LOG_LEVEL: "error",
  INTERNAL_API_URL: apiOrigin, NEXT_DIST_DIR: ".next-t10-smoke", PORT: String(webPort),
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
    const server = createServer(); server.once("error", () => reject(new Error(`Port ${port} occupied; choose T10_API_PORT/T10_WEB_PORT`)));
    server.listen(port, "127.0.0.1", () => server.close(resolve));
  });
}
async function ready(url, child) {
  const deadline = Date.now() + 120000;
  while (Date.now() < deadline) {
    if (child.exitCode !== null) throw new Error("T10 server exited before readiness");
    try { if ((await fetch(url, { signal: AbortSignal.timeout(2000) })).ok) return; } catch {}
    await delay(350);
  }
  throw new Error("T10 readiness timed out");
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
  await mkdir(path.join(root,"work"),{recursive:true});env.FILE_STORAGE_DIR=await mkdtemp(path.join(root,"work/t10-smoke-files-"));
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
  const early=await stock(drugA,"SYN_PH_EARLY","60",30),late=await stock(drugA,"SYN_PH_LATE","120",60),batchB=await stock(drugB,"SYN_PH_B_LOT","20",60);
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
  const order=await rx(drugA,"4.0000");
  const work=await call("GET",prefix+"worklist",maker);assert.ok(work.items.some(v=>v.id===order.id&&v.prescriber_user_id===clinician.user.id));
  const accept={...rxContext,idempotency_key:key(),order_id:order.id,policy_id:policy.id};
  await call("POST",prefix+"cases",maker,{...accept,patient_id:patient2.id},409);
  const accepted=await Promise.all(Array.from({length:3},()=>request("POST",prefix+"cases",{session:maker,body:accept})));
  assert.equal(accepted.filter(v=>v.response.status===201).length,1);assert.ok(accepted.every(v=>[200,201].includes(v.response.status)));
  const c=accepted[0].value.item;assert.ok(accepted.every(v=>v.value.item.id===c.id));
  const ctx=await call("GET",prefix+"cases/"+c.id+"/context",maker);assert.equal(ctx.order.current_safety.version,safety.version);
  await call("GET",prefix+"cases/"+c.id,other,undefined,403);
  const candidates=await call("GET",prefix+"cases/"+c.id+"/stock",maker);assert.equal(candidates.items[0].batch_id,early.id);assert.equal(candidates.items[0].conversion_factor,"12.000000");assert.ok(candidates.items[0].batch_version>0);
  pass("actual prescription owner acceptance is idempotent; patient checks, source safety and FEFO stock retain exact conversion metadata");
  async function review(id,extra={}){
    return caseAction(id,"reviews",{allergy_status:"reviewed_none",interaction_status:"reviewed_none",findings:"SYN_PRIVATE_REVIEW_FINDINGS",source_ref:"Synthetic published local review source",decision:"approved",...extra});
  }
  await review(c.id);
  const prepare=async(id,quantity,allocations,extra={})=>caseAction(id,"preparations",{kind:"normal",quantity,allocations,instructions:"Synthetic label instructions; not medical advice",...extra});
  const alloc=(batch,quantity,extra={})=>({batch_id:batch.id,location_id:loc.id,quantity,...extra});
  await call("POST",prefix+"cases/"+c.id+"/preparations",maker,body({version:(await detail(c.id)).item.version,pharmacist_staff_id:makerPharmacist.staff.id,kind:"normal",quantity:"1",allocations:[alloc(late,"1")],instructions:"Synthetic FEFO override test"}),409);
  const prepared=await prepare(c.id,"1.0000",[alloc(early,"1.0000")]);
  let prep=prepared.item;
  assert.equal(prepared.lines[0].base_quantity,"12.0000");assert.equal((await balance(early)).reserved,"12.0000");
  const prepAction=async(id,prepID,actionName,extra={},actor=checker,status=201)=>{
    const current=(await detail(id)).preparations.find(v=>v.id===prepID);
    return call("POST",prefix+"preparations/"+prepID+"/"+actionName,actor,body({version:current.version,pharmacist_staff_id:actor===maker?makerPharmacist.staff.id:checkerPharmacist.staff.id,...extra}),status);
  };
  await prepAction(c.id,prep.id,"verify",{witness_ref:evidence},maker,403);
  await prepAction(c.id,prep.id,"verify",{},checker,422);
  prep=(await prepAction(c.id,prep.id,"verify",{witness_ref:evidence})).item;
  const label=await call("GET",prefix+"preparations/"+prep.id+"/label",maker);assert.match(label,/Synthetic/);assert.match(label,new RegExp(prep.label_token));
  const commitBody=async(id,prepID,extra={})=>{
    const d=await detail(id),p=d.preparations.find(v=>v.id===prepID),lines=d.lines.filter(v=>v.preparation_id===prepID);
    return body({version:p.version,pharmacist_staff_id:checkerPharmacist.staff.id,recipient_name:"Synthetic Recipient",recipient_role:"patient",handed_at:new Date().toISOString(),witness_ref:evidence,tariffs:lines.map(v=>({line_id:v.id,tariff_id:v.code===drugB.code?tariffB.id:tariffA.id})),...extra});
  };
  const failedCommit=await commitBody(c.id,prep.id);
  const failure=await request("POST",prefix+"preparations/"+prep.id+"/commit",{session:checker,body:failedCommit});assert.ok(failure.response.status>=400);
  assert.equal((await balance(early)).on_hand,"60.0000");assert.equal((await balance(early)).reserved,"12.0000");assert.equal((await detail(c.id)).preparations.find(v=>v.id===prep.id).status,"verified");
  assert.equal((await call("GET","revenue/charges",maker)).items.length,0);
  pass("preparation reserves stock; independent controlled-drug verification and missing-Finance rollback prevent partial handover effects");
  let mapping=await item("POST","finance/mappings",maker,{code:"SYN_PH_ACCOUNT",name:"Synthetic Pharmacy Accounting",patient_ar_account:"SYN_PATIENT_AR",payer_ar_account:"SYN_PAYER_AR",unbilled_revenue_account:"SYN_UNBILLED"},201);
  await ensureMappingAccounts({ item, call, maker, checker }, mapping);
  mapping=await item("POST","finance/mappings/"+mapping.id+"/submit",maker,{version:mapping.version});await item("POST","finance/mappings/"+mapping.id+"/approve",checker,{version:mapping.version});
  const commit=await commitBody(c.id,prep.id);
  await call("POST",prefix+"preparations/"+prep.id+"/commit",maker,{...commit,idempotency_key:key(),pharmacist_staff_id:makerPharmacist.staff.id},403);
  const committed=await Promise.all(Array.from({length:3},()=>request("POST",prefix+"preparations/"+prep.id+"/commit",{session:checker,body:commit})));
  assert.equal(committed.filter(v=>v.response.status===201).length,1);assert.ok(committed.every(v=>[200,201].includes(v.response.status)));
  assert.equal((await balance(early)).on_hand,"48.0000");assert.equal((await balance(early)).reserved,"0.0000");
  assert.equal((await detail(c.id)).item.status,"partial");
  let task=(await call("GET","emr/encounters/"+encounter.id+"/tasks",clinician)).items.find(v=>v.order_id===order.id);assert.equal(task.status,"started");
  const firstCharge=(await call("GET","revenue/charges",maker)).items[0];assert.equal(firstCharge.net_amount,"26.0000");assert.equal(firstCharge.source_domain,"pharmacy.dispensing");
  const intent=await item("GET","finance/intents/"+firstCharge.finance_intent_id,maker);assert.equal(intent.status,"native_pending");assert.equal(intent.total_dr,intent.total_cr);
  pass("concurrent handover records one stock issue, exact drug charge and balanced pending intent; partial recipe leaves source task started");
  // Continue from the same actual prescription and the one charge produced by
  // concurrent handover retries. Cash retries must not issue stock a second time.
  const billing="revenue/billing/";
  const financial=extra=>({patient_id:patient.id,patient_version:patient.version,identity_confirmed:true,idempotency_key:key(),reason,evidence_ref:evidence,...extra});
  const source=(await call("GET",billing+"worklist?encounter_id="+encounter.id,maker)).items.find(v=>v.id===firstCharge.id);
  assert.ok(source?.eligible);assert.equal(source.source.encounter_id,encounter.id);
  const draft=await item("POST",billing+"invoices",maker,financial({encounter_id:encounter.id,charge_ids:[firstCharge.id],package_group_ids:[],due_date:date(7)}),201);
  const issued=await item("POST",billing+"invoices/"+draft.id+"/issue",maker,financial({version:draft.version}),201);
  assert.equal(issued.status,"issued");assert.equal(issued.patient_amount,firstCharge.net_amount);
  let cash=await item("POST","finance/cash-mappings",maker,{code:"SYN_PH_CASH",name:"Synthetic Pharmacy Cash Accounts",cash_account:"SYN_CASH",bank_account:"SYN_BANK",deposit_liability_account:"SYN_DEPOSIT",discount_account:"SYN_DISCOUNT"},201);
  await ensureMappingAccounts({ item, call, maker, checker }, cash);
  cash=await item("POST","finance/cash-mappings/"+cash.id+"/submit",maker,{version:cash.version});
  await item("POST","finance/cash-mappings/"+cash.id+"/approve",checker,{version:cash.version});
  const shift=await item("POST",billing+"shifts",maker,{idempotency_key:key(),opening_cash:"0",reason,evidence_ref:evidence},201);
  const paymentInput=financial({invoice_id:issued.id,kind:"invoice",party:"patient",method:"cash",amount:issued.patient_amount,shift_id:shift.id,received_at:new Date().toISOString(),external_reference:"SYN_PH_CASH"});
  const payments=await Promise.all(Array.from({length:3},()=>request("POST",billing+"payments",{session:maker,body:paymentInput})));
  assert.equal(payments.filter(v=>v.response.status===201).length,1);assert.ok(payments.every(v=>[200,201].includes(v.response.status)));
  const payment=payments[0].value.item;assert.ok(payments.every(v=>v.value.item.id===payment.id));
  const paidInvoice=await call("GET",billing+"invoices/"+issued.id,maker);
  assert.equal(paidInvoice.balance.patient_due,"0.0000");assert.equal(paidInvoice.balance.patient_paid,issued.patient_amount);
  assert.equal(paidInvoice.lines.filter(v=>v.charge_id===firstCharge.id).length,1);
  assert.ok((await call("GET",billing+"payments/"+payment.id,maker)).receipt?.number);
  assert.equal((await balance(early)).on_hand,"48.0000");assert.equal((await balance(early)).reserved,"0.0000");
  assert.equal((await call("GET","revenue/charges",maker)).items.length,1);
  pass("idempotent prescription handover reaches one paid invoice and receipt without duplicate charge or stock issue");
  const remainder=await prepare(c.id,"3.0000",[alloc(early,"3.0000")]);await prepAction(c.id,remainder.item.id,"verify",{witness_ref:evidence});
  await call("POST",prefix+"preparations/"+remainder.item.id+"/commit",checker,await commitBody(c.id,remainder.item.id),201);
  assert.equal((await detail(c.id)).item.status,"completed");assert.equal((await balance(early)).on_hand,"12.0000");
  task=(await call("GET","emr/encounters/"+encounter.id+"/tasks",clinician)).items.find(v=>v.order_id===order.id);assert.equal(task.status,"completed");
  const line=(await detail(c.id)).lines.find(v=>v.preparation_id===prep.id);
  const returned=await caseAction(c.id,"returns",{line_id:line.id,quantity:"1.0000",returned_at:new Date().toISOString()});
  assert.equal(returned.item.financial_status,"pending_review");assert.equal((await balance(early)).on_hand,"24.0000");
  const blocked=(await call("GET",prefix+"cases/"+c.id+"/stock",maker)).items.find(v=>v.batch_id===early.id);assert.equal(blocked.blocked,true);
  await call("POST",prefix+"cases/"+c.id+"/preparations",maker,body({version:(await detail(c.id)).item.version,pharmacist_staff_id:makerPharmacist.staff.id,kind:"normal",quantity:"1",allocations:[alloc(late,"1")],instructions:"Synthetic no reopened allowance"}),409);
  const trace=await call("GET",prefix+"traces?batch_id="+early.id,maker);assert.ok(trace.items.some(v=>v.case_id===c.id));
  assert.equal((await call("GET","revenue/charges",maker)).items.length,2);
  pass("remaining quantity completes the original task; return quarantines batch and retains charges for financial review without reopening prescription");
  const compoundOrder=await rx(drugA,"2.0000");
  const compound=await item("POST",prefix+"cases",maker,{...rxContext,idempotency_key:key(),order_id:compoundOrder.id,policy_id:policy.id},201);
  const components=[{code:drugA.code,quantity:"2.0000",unit:"BOX",instructions:"Synthetic component A"},{code:drugB.code,quantity:"6.0000",unit:"UNIT",instructions:"Synthetic component B"}];
  const clarification=(await caseAction(compound.id,"clarifications",{proposed_plan:{...rxPlan(drugA,"2.0000"),components,yield:"2.0000"}})).item;
  const decision=body({version:clarification.version});
  await call("POST",prefix+"clarifications/"+clarification.id+"/approve",maker,decision,403);
  await call("POST",prefix+"clarifications/"+clarification.id+"/approve",other,decision,403);
  await call("POST",prefix+"clarifications/"+clarification.id+"/approve",clinician,decision,201);
  assert.equal((await call("GET","emr/encounters/"+encounter.id+"/orders",clinician)).items.find(v=>v.id===compoundOrder.id).prescription.components,undefined);
  await review(compound.id);
  const partialComponents=[{...components[0],quantity:"1.0000"},{...components[1],quantity:"3.0000"}];
  const cp=await prepare(compound.id,"1.0000",[alloc(late,"1.0000",{component_code:drugA.code}),alloc(batchB,"3.0000",{component_code:drugB.code})],{kind:"compound",components:partialComponents,yield:"1.0000",beyond_use_at:new Date(Date.now()+3600000).toISOString()});
  assert.deepEqual(cp.lines.map(v=>v.base_quantity).sort(),["12.0000","3.0000"].sort());
  await prepAction(compound.id,cp.item.id,"verify",{witness_ref:evidence});
  const chargesBefore=(await call("GET","revenue/charges",maker)).items.length;
  const invalidCompound=await commitBody(compound.id,cp.item.id), compoundLines=(await detail(compound.id)).lines.filter(v=>v.preparation_id===cp.item.id);
  const lastIngredient=compoundLines.at(-1);invalidCompound.tariffs.find(v=>v.line_id===lastIngredient.id).tariff_id=lastIngredient.code===drugA.code?tariffB.id:tariffA.id;
  const failedCompound=await request("POST",prefix+"preparations/"+cp.item.id+"/commit",{session:checker,body:invalidCompound});assert.ok(failedCompound.response.status>=400);
  assert.equal((await call("GET","revenue/charges",maker)).items.length,chargesBefore);assert.equal((await balance(late)).on_hand,"120.0000");assert.equal((await balance(batchB)).on_hand,"20.0000");
  assert.equal((await balance(late)).reserved,"12.0000");assert.equal((await balance(batchB)).reserved,"3.0000");assert.equal((await detail(compound.id)).preparations.find(v=>v.id===cp.item.id).status,"verified");
  await call("POST",prefix+"preparations/"+cp.item.id+"/commit",checker,await commitBody(compound.id,cp.item.id),201);
  assert.equal((await balance(late)).on_hand,"108.0000");assert.equal((await balance(batchB)).on_hand,"17.0000");
  assert.equal((await call("GET","revenue/charges",maker)).items.length,chargesBefore+2);assert.equal((await detail(compound.id)).item.committed_quantity,"1.0000");
  pass("assigned doctor approves two-ingredient recipe; late ingredient pricing failure rolls back all owners, then exact proportional compound commits");
  const cancelPrep=await prepare(compound.id,"1.0000",[alloc(late,"1.0000",{component_code:drugA.code}),alloc(batchB,"3.0000",{component_code:drugB.code})],{kind:"compound",components:partialComponents,yield:"1.0000",beyond_use_at:new Date(Date.now()+3600000).toISOString()});
  await prepAction(compound.id,cancelPrep.item.id,"cancel",{},maker);
  assert.equal((await balance(late)).reserved,"0.0000");assert.equal((await balance(batchB)).reserved,"0.0000");
  assert.equal((await detail(compound.id)).item.status,"partial");
  const recon=await caseAction(compound.id,"reconciliations",{event:"transfer",medications:[{code:drugA.code,name:"Synthetic Documentary Medication",instructions:"Synthetic medication reconciliation",action:"continue",source_ref:"Synthetic interview"}]});assert.equal(recon.item.event,"transfer");
  const adverse=await caseAction(compound.id,"adverse-reactions",{summary:"Synthetic Pharmacovigilance Exercise",description:"SYN_PRIVATE_ADVERSE_DESCRIPTION",severity:"high",occurred_at:new Date().toISOString()});assert.ok(adverse.item.quality_snapshot.case_id);
  const incidents=(await call("GET","quality/cases",maker)).items;assert.ok(incidents.some(v=>v.id===adverse.item.quality_snapshot.case_id&&v.priority==="high"));
  pass("cancellation releases all compound reservations; documentary medication reconciliation and adverse reaction create linked Quality evidence");
  const lateStock=(await call("GET",prefix+"cases/"+compound.id+"/stock",maker)).items.find(v=>v.batch_id===late.id);
  await call("POST",prefix+"recalls",maker,{idempotency_key:key(),policy_id:policy.id,pharmacist_staff_id:makerPharmacist.staff.id,batch_id:late.id,version:lateStock.batch_version,reason,evidence_ref:evidence},201);
  const recalled=(await call("GET",prefix+"cases/"+compound.id+"/stock",maker)).items.find(v=>v.batch_id===late.id);assert.equal(recalled.blocked,true);assert.equal(recalled.status,"recalled");
  const disposal=await item("POST",prefix+"disposals",maker,{idempotency_key:key(),policy_id:policy.id,pharmacist_staff_id:makerPharmacist.staff.id,batch_id:late.id,location_id:loc.id,base_quantity:"1.0000",balance_version:recalled.balance_version,reason,evidence_ref:evidence,witness_ref:evidence},201);
  await call("POST",prefix+"disposals/"+disposal.id+"/approve",maker,{idempotency_key:key(),version:disposal.version,pharmacist_staff_id:makerPharmacist.staff.id,reason,evidence_ref:evidence,witness_ref:evidence},403);
  await call("POST",prefix+"disposals/"+disposal.id+"/approve",checker,{idempotency_key:key(),version:disposal.version,pharmacist_staff_id:checkerPharmacist.staff.id,reason,evidence_ref:evidence,witness_ref:evidence},201);
  assert.equal((await balance(late)).on_hand,"107.0000");assert.equal((await call("GET","supply/reconciliation",maker)).consistent,true);
  pass("recall blocks traced stock and two-person witnessed destruction posts an exact negative movement with ledger reconciliation");
  await item("POST","people/privileges/"+checkerPharmacist.privilege.id+"/revoke",maker,{version:checkerPharmacist.privilege.version,reason:"Synthetic current-authority replay check"});
  await call("POST",prefix+"preparations/"+prep.id+"/commit",checker,commit,403);
  const generic=await sql("SELECT coalesce(jsonb_agg(details)::text,'[]') FROM audit.events WHERE facility_id='"+facility+"';");
  const events=await sql("SELECT coalesce(jsonb_agg(payload)::text,'[]') FROM platform.outbox_events WHERE facility_id='"+facility+"' AND kind LIKE 'pharmacy.dispensing.%';");
  for(const marker of [evidence,"SYN_PRIVATE_REVIEW_FINDINGS","SYN_PRIVATE_ADVERSE_DESCRIPTION"]){assert.ok(!generic.includes(marker));assert.ok(!events.includes(marker));}
  pass("revoked pharmacist authority blocks durable handover replay and generic audit/outbox omit private clinical evidence");
  console.log(JSON.stringify({status:"passed",database:databaseName,checks:results.length,synthetic_data_only:true,external_delivery:false,financial_returns:"pending_review",medication_administration:false},null,2));
  if(uiReview){
    for(let index=0;index<21;index++)await stock(drugB,"SYN_PH_UI_PAGE_"+String(index).padStart(2,"0"),"1.0000",90);
    const uiOrder=await rx(drugB,"1.0000");
    safety=await item("PUT","emr/encounters/"+encounter.id+"/safety",clinician,common({version:safety.version,allergy_status:"present",allergies:[{substance:"Synthetic retained allergy evidence",manifestation:"SYNTHETIC_ONLY",severity:"unknown",drug_code:""}],problems:[],source:"Synthetic historical evidence for UI test only",reviewed_at:new Date().toISOString()}));
    safety=await item("PUT","emr/encounters/"+encounter.id+"/safety",clinician,common({version:safety.version,allergy_status:"reviewed_none",allergies:[],problems:[],source:"Synthetic later review retains original history",reviewed_at:new Date().toISOString()}));
    try{await unlink(uiDonePath);}catch{}
    await writeFile(uiFixturePath,JSON.stringify({origin,email:email("maker"),password,totp_secret:makerSecret,reviewer_email:email("checker"),reviewer_totp_secret:checkerSecret,clinician_email:email("clinician"),clinician_totp_secret:clinicianSecret,database:databaseName,sample_pending_order_id:uiOrder.id,sample_case_id:compound.id,sample_completed_case_id:c.id,sample_encounter_id:encounter.id,expect_retained_positive:true}),{mode:0o600,flag:"wx"});uiFixtureCreated=true;
    console.log("UI_REVIEW_READY "+origin);const deadline=Date.now()+15*60000;let done=false;while(Date.now()<deadline){try{await access(uiDonePath);done=true;break;}catch{}await delay(1000);}if(!done)throw Error("T10 bounded UI handoff timed out");
  }
}catch(error){console.error(error instanceof Error?error.stack:"T10 smoke failed");console.error(JSON.stringify({status:"failed",database:databaseName,checks:results.length,synthetic_data_only:true}));process.exitCode=1;}
finally{if(uiFixtureCreated){try{await unlink(uiFixturePath);}catch{}}for(const child of children.reverse()){try{process.kill(-child.pid,"SIGTERM");}catch{}}}

