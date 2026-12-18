// Non-production rehearsal. Uses a new PostgreSQL database and new random logins.
// No local demo credentials, service tokens, real records or external systems.
import assert from "node:assert/strict";
import { spawn, execFileSync } from "node:child_process";
import { once } from "node:events";
import { createHmac, randomBytes, randomUUID } from "node:crypto";
import { mkdtemp, rm } from "node:fs/promises";
import { createServer } from "node:net";
import { tmpdir } from "node:os";
import path from "node:path";
import { setTimeout as delay } from "node:timers/promises";
import { localAPI } from "../deploy/local-demo-api.mjs";
import { currentMonth, prepareOutpatientDemo } from "../deploy/seed-outpatient-demo.mjs";
import { ensureMappingAccounts } from "./finance-coa-fixture.mjs";

const withClosing = process.argv.includes("--finance");
const complete = withClosing || process.argv.includes("--complete");
assert.ok(!complete || !process.argv.includes("--rbac"), "Run --rbac separately from --complete or --finance.");
const id = randomUUID;
const db = "aluraya_journey_" + randomBytes(9).toString("hex") + "_test";
const localURL = name => {
  const u = new URL(process.env[name]);
  assert.ok(["localhost","127.0.0.1"].includes(u.hostname));
  u.pathname = "/" + db;
  return u.toString();
};
const databaseURL = localURL("DATABASE_URL");
const migratorURL = localURL("MIGRATOR_DATABASE_URL");
async function freePort() {
  const socket = createServer();
  await new Promise((ok,fail) => socket.once("error",fail).listen(0,"127.0.0.1",ok));
  const port = socket.address().port;
  await new Promise(ok => socket.close(ok));
  return port;
}
const port = await freePort();
const rbac = process.argv.includes("--rbac");
const webPort = rbac || process.argv.includes("--ui") ? await freePort() : null;
const dir = await mkdtemp(path.join(tmpdir(),"aluraya-journey-"));
const unit = id(), facility = id();
const price = complete ? "350000.0000" : "75000.0000";
const formattedPrice = complete ? "Rp350.000" : "Rp75.000";
const env = { ...process.env, DATABASE_URL:databaseURL, MIGRATOR_DATABASE_URL:migratorURL, TEST_DATABASE_NAME:db,
  IDENTITY_ENCRYPTION_KEY:randomBytes(32).toString("base64"), FILE_STORAGE_DIR:dir, CLAMAV_ADDR:"127.0.0.1:3310",
  APP_ENV:"development", HTTP_ADDR:"127.0.0.1:" + port, LOCAL_DEMO_PASSWORD_ONLY:"true", REQUIRE_ADMIN_MFA:"true",
  SATUSEHAT_MODE:"disabled", PAYMENT_GATEWAY_DRIVER:"disabled", TRUSTED_ORIGINS:"http://localhost:3100",
  BOOTSTRAP_EMAIL:"admin.test@aluraya.local",BOOTSTRAP_NAME:"DEMO Admin", BOOTSTRAP_FACILITY_ID:facility,BOOTSTRAP_UNIT_ID:unit,
};
if (webPort) env.TRUSTED_ORIGINS += ",http://127.0.0.1:" + webPort;
delete env.BOOTSTRAP_PASSWORD;
delete env.BOOTSTRAP_PASSWORD_FILE;
const password = () => randomBytes(24).toString("base64url");
const adminCred = {email:env.BOOTSTRAP_EMAIL,password:password()};
const api = localAPI(port);
const {request,login} = api;
const get = async (route,session,body) => (await request(route,session,body)).item;
const iso = (days=0) => new Date(Date.now()+days*86400000).toISOString();
const today = new Intl.DateTimeFormat("sv-SE",{timeZone:"Asia/Jakarta"}).format(new Date());
const action = () => ({idempotency_key:id(),reason:"Simulasi rawat jalan terisolasi",evidence_ref:"SYN-RJ-TEST-DEMO"});
const approve = async (route,maker,checker,data) => {
  const row = await get(route,maker,data);
  const base = route + "/" + row.id;
  const version = row => ["diagnostics/profiles","pharmacy/dispensing/policies"].includes(route) ? {version:row.version,idempotency_key:id()} : {version:row.version};
  const submitted = await get(base + "/submit",maker,version(row));
  return get(base + "/approve",checker,version(submitted));
};

// Only disposable test logins are enrolled. The permanent demo never receives a test secret.
async function enroll(session) {
  const {secret} = await request("auth/mfa/setup",session,{});
  let bits=0, value=0;
  const bytes=[];
  for (const ch of secret.replace(/=+$/,"")) {
    value = (value << 5) | "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567".indexOf(ch);
    bits += 5;
    if (bits>=8) { bytes.push((value >>> (bits-8)) & 255); bits-=8; }
  }
  const tick = Buffer.alloc(8);
  tick.writeBigUInt64BE(BigInt(Math.floor(Date.now()/30000)));
  const mac = createHmac("sha1",Buffer.from(bytes)).update(tick).digest();
  const code = ((mac.readUInt32BE(mac.at(-1)&15)&0x7fffffff)%1000000).toString().padStart(6,"0");
  await request("auth/mfa/confirm",session,{code});
}

async function fixture() {
  const admin = await login(adminCred);
  assert.equal(admin.user.facility_id,facility);
  async function staff(label,role) {
    const account = {email:label + ".test@aluraya.local", password:password()};
    await request("admin/users",admin,{...account, name:"DEMO " + label,role,facility_id:facility,unit_id:unit});
    return login(account);
  }
  const reviewer=await staff("reviewer","admin"), doctor=await staff("dokter","clinician"), nurse=await staff("perawat","clinician");
  await get("master/organization/facilities",admin,{code:"DEMO_FACILITY",name:"DEMO Fasilitas"});
  await get("master/organization/units",admin,{id:unit,parent_id:facility,code:"DEMO_UNIT",name:"Poli Uji Aluraya"});
  for (const [kind,code] of [["procedure","DEMO_CONSULT"],["diagnosis","DEMO_DX"]]) {
    await approve("master/catalogs",admin,reviewer,{kind,code,name:"DEMO " + code,code_system:"SYNTHETIC",code_version:"1",effective_from:today,mapping:{}});
  }
  async function bindStaff(session,profession,employee_code,action_code) {
    const staff = await get("people/staff",admin,{employee_code,name:"DEMO " + profession,profession,user_id:session.user.id});
    const staff_id = staff.id;
    await get("people/assignments",admin,{staff_id,unit_id:unit,effective_from:iso(-1),effective_until:iso(365)});
    const cred = await approve("people/credentials",admin,reviewer,{staff_id,document_type:"SYNTHETIC-LICENSE",number:"SYN-" + employee_code,issuer:"Demo lokal",valid_from:iso(-1),valid_until:iso(360)});
    await approve("people/privileges",admin,reviewer,{staff_id,credential_id:cred.id,unit_id:unit,action_code,effective_from:iso(-0.5),effective_until:iso(300)});
    return staff_id;
  }
  await bindStaff(doctor,"doctor","DEMO_DOC","DEMO_CONSULT");
  await bindStaff(nurse,"nurse","DEMO_NURSE","DEMO_CONSULT");
  const template = await approve("governance/documents",admin,reviewer,{type:"clinical_template",code:"DEMO_CONSENT",title:"Demo formulir simulasi",body:"Persetujuan simulasi. Hanya untuk pengujian sistem.",content_type:"text/plain"});
  await get("governance/documents/"+template.id+"/publish",reviewer,{version:template.version});
  const tariff = await approve("revenue/tariffs",admin,reviewer,{code:"DEMO_CONSULT_PRICE",name:"DEMO Tarif Konsultasi",currency:"IDR",service_kind:"procedure",service_code:"DEMO_CONSULT",price:"75000",effective_from:today});
  for (const [route,mapping] of [
    ["finance/mappings",{code:"DEMO_AR",name:"DEMO Piutang",patient_ar_account:"DEMO_PATIENT_AR",payer_ar_account:"DEMO_PAYER_AR",unbilled_revenue_account:"DEMO_UNBILLED"}],
    ["finance/cash-mappings",{code:"DEMO_CASH",name:"DEMO Kas",cash_account:"DEMO_CASH_ACCOUNT",bank_account:"DEMO_BANK",deposit_liability_account:"DEMO_DEPOSIT",discount_account:"DEMO_DISCOUNT"}]
  ]) {
    await ensureMappingAccounts({maker:admin,checker:reviewer,call:(_method,...args)=>request(...args),item:(_method,...args)=>get(...args)},mapping);
    await approve(route,admin,reviewer,mapping);
  }
  const pharmacyVerifier = complete ? await staff("apoteker.verifikasi","apoteker") : null;
  return {doctor,nurse,tariff,template,validator:reviewer,bindStaff,pharmacyVerifier,staff};
}

// Recreate demo assignments with one-use passwords only in the disposable facility.
async function auditRoles(browser,root) {
  const {doctor,nurse,validator,staff} = await fixture();
  const {admin,accounts,maker,reviewer,cashier} = await prepareOutpatientDemo(api,adminCred,path.join(dir,"users.tsv"));
  const sessions = {admin,reviewer:validator,dokter:doctor,perawat:nurse,
    viewer:await staff("viewer","viewer"), "apoteker.verifikasi":await staff("apoteker.verifikasi","apoteker"),
    "finance.maker":maker,"finance.reviewer":reviewer,kasir:cashier};
  for (const [name,account] of Object.entries(accounts)) {
    sessions[name] ??= await login(account);
  }
  const demo = await request("frontdesk/daily-demo",admin,{});
  const {checkWorkspaces} = await import("./rbac-workspaces.mjs");
  await checkWorkspaces({browser,root,sessions,mrn:demo.patient_mrn,request});
}

async function exercise(inspectTariff, inspectResults) {
  const {doctor,nurse,tariff,template,validator,bindStaff,pharmacyVerifier} = await fixture();
  const accountFile = path.join(dir,"users.tsv");
  const {admin,accounts,maker,reviewer,cashier} = await prepareOutpatientDemo(api,adminCred,accountFile,withClosing);
  const desk = await login(accounts.loket);
  const invoiceUser = await login(accounts.invoice);
  let services, checkDashboard;
  if (complete) {
    const {prepareServices} = await import("./outpatient-services.mjs");
    ({checkDashboard} = await import("./outpatient-dashboard.mjs"));
    services = await prepareServices({request,get,login,approve,bindStaff,admin,validator,accounts,
      pharmacyVerifier,unit,facility,template,today});
  }
  const daily = "frontdesk/daily-demo";
  await assert.rejects(request(daily,desk,{}),{status:403});
  await assert.rejects(request(daily,admin,{date:today}),{status:400});
  const [demo,again] = await Promise.all([request(daily,admin,{}),request(daily,admin,{})]);
  assert.equal(demo.date,today);
  assert.ok(demo.schedule_id && demo.patient_mrn);
  assert.deepEqual(again,demo);
  assert.deepEqual(demo.services,complete ? {lab:true,radiology:true,pharmacy:true} : undefined);
  for (const key of ["patient","tariff","schedule","nurse","cashier","period","owner","cash","coa"])
    assert.ok(demo.checks.find(c=>c.key===key)?.ready,key);
  assert.equal(demo.checks.find(c=>c.key==="stock")?.ready,complete);
  console.log("PASS admin only, concurrent daily setup, stock readiness");
  const patient = (await request("mpi/patients/search",desk,{mrn:demo.patient_mrn})).items[0];
  const identity = {patient_id:patient.id,expected_patient_version:patient.version,identity_confirmed:true};
  const booking = await get("frontdesk/bookings",desk,{...identity,idempotency_key:id(),schedule_id:demo.schedule_id,
    referral:{kind:"self",source:"",reference:""},verification:{status:"pending",source:"synthetic_intake",reference:"",reason:"Simulasi mandiri"},priority:"normal",priority_reason:""});
  assert.equal((await request(daily,admin,{})).booking_id,booking.id);
  const beforeVisit = (await request("workspace/tasks",desk)).items;
  assert.deepEqual(beforeVisit.map(({key,count,target_id})=>[key,count,target_id]),[["check_in",1,booking.id]]);
  const encounter = await get("frontdesk/bookings/"+booking.id+"/check-in",desk,{...identity,idempotency_key:id(),version:booking.version});
  const eid = encounter.id, visit = "frontdesk/encounters/" + eid + "/summary";
  assert.equal((await request(daily,admin,{})).encounter_id,eid);
  const notify = (phase,extra={}) => checkDashboard?.(phase,{request,login,accounts,admin,desk,doctor,nurse,
    maker,reviewer,cashier,invoiceUser,eid,...services.sessions,...extra});
  await notify("check-in");
  const advance = async (stage,actions) => {
    let ticket = (await request("frontdesk/queue?stage="+stage,desk)).items.find(row=>row.encounter_id===eid);
    for (const cmd of actions) ticket = await get("frontdesk/queue/"+ticket.id+"/"+cmd,desk,{version:ticket.version,idempotency_key:id(),reason:""});
  };
  for (const stage of ["registration","clinic"]) await advance(stage,["call","start","finish"]);
  await advance("doctor",["call","start"]);
  const ctx = (await request("care/encounters/"+eid,nurse)).context;
  const bound = {patient_id:patient.id,patient_version:ctx.patient.canonical.version,encounter_version:ctx.encounter.version,identity_confirmed:true};
  const note = await get("care/encounters/"+eid+"/notes",nurse,{...bound,...action(),kind:"assessment",title:"Asesmen demo",text:"Hanya simulasi",event_at:iso(),
    assessment:{complaint:"Keluhan sintetis",vitals:[{code:"temperature",value:"36.5",unit:"°C",occurred_at:iso()}],allergy:complete ? {status:"denied",source:"Simulasi"} : {status:"present",allergen:"DEMO",reaction:"DEMO",source:"Simulasi"}}});
  await get("care/notes/"+note.id+"/finalize",nurse,{...bound,...action(),version:note.version});
  assert.equal((await request(visit,nurse)).care.status,"final");
  console.log("PASS booking, check-in, queue and nursing assessment");
  const prefix = "emr/encounters/"+eid;
  const clinical = () => ({...bound,encounter_id:eid,idempotency_key:id()});
  const soap = await get(prefix+"/documents",doctor,{...clinical(),kind:"soap",title:"Dokumen SOAP simulasi",occurred_at:iso(),
    content:{subjective:"DEMO S",objective:"DEMO O",assessment:"DEMO A",plan:"DEMO P",diagnoses:[{code:"DEMO_DX",role:"primary"}]}});
  await get("emr/documents/"+soap.id+"/finalize",doctor,{...clinical(),version:soap.version,reason:"Verifikasi simulasi"});
  const consent = await get(prefix+"/consents",doctor,{...clinical(),action_code:"DEMO_CONSULT",template_id:template.id,status:"granted",signatory_type:"patient",signatory_name:"DEMO Pasien",relationship:"self",authority_source:"Simulasi lokal",authority_reference:"SYN-RJ",evidence_reference:"SYN-RJ-TEST",decision_at:iso()});
  let order = await get(prefix+"/orders",doctor,{...clinical(),kind:"procedure",code:"DEMO_CONSULT",priority:"routine",instructions:"Simulasi lokal",quantity:"1",requested_at:iso(),consent_id:consent.id});
  order = await get("emr/orders/"+order.id+"/submit",doctor,{...clinical(),version:order.version,reason:"Simulasi konsultasi"});
  const task = (await request(prefix+"/tasks",doctor)).items.find(row=>row.order_id===order.id);
  const orderPath = "emr/orders/"+order.id;
  const procedure = {...clinical(),order_version:order.version,task_version:task.version,occurred_at:iso(),evidence:"Pelaksanaan simulasi"};
  if (complete) {
    const {auto_tariff:offer} = await request(orderPath+"/procedure-tariffs?occurred_at="+encodeURIComponent(procedure.occurred_at),doctor);
    assert.equal(offer?.tariff_id,tariff.id);
    assert.equal(offer.net_amount,"75000.0000");
    assert.equal(offer.patient_amount,offer.net_amount);
    assert.equal(offer.payer_amount,"0.0000");
    assert.ok(offer.token);
    procedure.tariff_id = offer.tariff_id;
    procedure.auto_tariff_token = offer.token;
    await assert.rejects(get(orderPath+"/performed",doctor,{...procedure,idempotency_key:id(),auto_tariff_token:"0".repeat(64)}),{status:409});
  } else {
    procedure.tariff_id = tariff.id;
  }
  if (complete) await inspectTariff?.("procedure",doctor,eid,tariff.id);
  const performed = await get(orderPath+"/performed",doctor,procedure);
  assert.ok(performed.charge_id);
  assert.equal((await get(orderPath+"/performed",doctor,procedure)).charge_id,performed.charge_id);
  if (services) await services.provide({eid,doctor,nurse,desk,bound,clinical,notify,inspectTariff});
  if (complete) await inspectResults?.(doctor,eid);
  await advance("doctor",["finish"]);
  const review = await request(prefix+"/completion",doctor);
  await get(prefix+"/completion",doctor,{...clinical(),review_hash:review.review_hash,document_id:soap.id,followup_instructions:"Selesai simulasi",responsible_confirmed:true});
  const doctorView = await request(visit,doctor);
  assert.equal(doctorView.clinical.status,"completed");
  assert.equal(doctorView.journey.orders.find(o=>o.kind==="procedure").completed,1);
  assert.ok(!doctorView.journey.billing && !doctorView.journey.finance);
  if (complete) {
    for (const kind of ["lab","radiology","pharmacy"]) {
      assert.equal(doctorView.journey.orders.find(o=>o.kind===kind)?.completed,1,kind);
    }
  }
  const expected = {"care.procedure":"75000.0000"};
  if (complete) Object.assign(expected,{"diagnostics.lab":"100000.0000","diagnostics.radiology":"150000.0000","pharmacy.dispensing":"25000.0000"});
  const charges = (await request("revenue/charges",admin)).items;
  assert.equal(charges.length,Object.keys(expected).length);
  assert.deepEqual(Object.fromEntries(charges.map(c=>[c.source_domain,c.net_amount])),expected);
  assert.equal(charges.find(c=>c.source_domain==="care.procedure").id,performed.charge_id);
  assert.ok(charges.every(c=>c.canonical_patient_id===patient.id));
  assert.equal((await request(visit,admin)).journey.billing.unbilled_count,charges.length);
  console.log("PASS SOAP, simulated consent, performed procedure and exactly one charge per service");
  return {eid,finish:async (closeInBrowser) => {
    await settle({eid,visit,patient,charges,accounts,maker,reviewer,cashier,admin,desk,invoiceUser,notify,closeInBrowser});
    if (services) await services.checkStock("99.0000","0.0000");
  }};
}

async function settle({eid,visit,patient,charges,accounts,maker,reviewer,cashier,admin,desk,invoiceUser,notify,closeInBrowser}) {
  const chargeIDs = charges.map(c=>c.id);
  const journalCount = charges.length + 1;
  const financial = () => ({...action(),patient_id:patient.id,patient_version:patient.version,identity_confirmed:true});
  const billing = "revenue/billing/";
  const invoicePath = billing + "invoice-operations";
  let invoice = await get(invoicePath,invoiceUser,{...financial(),encounter_id:eid,charge_ids:chargeIDs,package_group_ids:[],due_date:today});
  assert.equal(invoice.status,"draft");
  await notify("draft",{invoice});
  invoice=await get(invoicePath+"/"+invoice.id+"/issue",invoiceUser,{...financial(),version:invoice.version});
  assert.equal(invoice.net_amount,price);
  const {lines} = await request(billing+"invoices/"+invoice.id,invoiceUser);
  assert.deepEqual(lines.map(line=>line.charge_id).sort(),[...chargeIDs].sort());
  await notify("invoice",{invoice});
  const summary = async () => (await request(visit,admin)).journey;
  assert.equal((await summary()).billing.invoices[0].payment_status,"unpaid");
  const shift = (await request(billing+"shifts?mine=true&status=open",cashier)).items[0];
  const payload = {...financial(),invoice_id:invoice.id,kind:"invoice",party:"patient",method:"cash",amount:price,shift_id:shift.id,received_at:iso(),external_reference:"SYN-CASH"};
  const pay = () => get(billing+"cashier/payments",cashier,payload);
  const payment = await pay();
  assert.equal((await pay()).id,payment.id);
  const {billing:bill,finance} = await summary();
  assert.equal(bill.invoices.length,1);
  assert.equal(bill.unbilled_count,0);
  const [paid]=bill.invoices;
  assert.equal(paid.payment_status,"settled");
  assert.equal(paid.receipts.length,1);
  assert.equal(paid.receipts[0].payment_id,payment.id);
  assert.equal(paid.patient_due,"0.0000");
  assert.equal(paid.payer_due,"0.0000");
  assert.equal(finance.cash_total,1);
  assert.equal(finance.cash_linked,0);
  const expectedAmounts = new Map(charges.map(c=>[c.finance_intent_id,c.net_amount]));
  assert.equal(finance.sources.length,journalCount);
  assert.equal(expectedAmounts.size,charges.length);
  assert.deepEqual(finance.sources.filter(s=>s.source_kind==="intent").map(s=>s.source_id).sort(),[...expectedAmounts.keys()].sort());
  assert.equal(finance.sources.filter(s=>s.source_kind==="settlement").length,1);
  await notify("payment",{invoice,payment});
  const restricted = await request(visit,desk);
  assert.ok(!restricted.journey?.finance && !restricted.journey?.billing && !restricted.emr);
  console.log("PASS invoice "+formattedPrice+", one receipt on replay, zero due, desk scope");
  const cashPath = "finance/cash-bank-accounts";
  const cash = (await request(cashPath,maker)).items.find(row=>row.code==="DEMO_KAS_RJ");
  const receipt = finance.sources.find(s=>s.source_kind==="settlement");
  await request(cashPath+"/"+cash.id+"/receipts/"+receipt.source_id+"/bind",maker,{request_key:id(),evidence_ref:"SYN-CASH-BINDING"});
  assert.equal((await summary()).finance.cash_linked,1);
  const period = (await request("finance/periods",maker)).items.find(p=>p.code===currentMonth(new Date()).code);
  const poster = await login(accounts["finance.poster"],true);
  await enroll(poster);
  const unverified = await login(accounts["finance.poster"]);
  for (const {source_kind,source_id,status} of finance.sources) {
    assert.equal(status,"none");
    const prepared = await get("finance/journals",maker,{source_kind,source_id,period_id:period.id,accounting_date:today,...action()});
    const ref = "finance/journals/"+prepared.id;
    const submitted = await get(ref+"/submit",maker,{version:prepared.version});
    await notify("submitted",{poster});
    const draft = await get(ref+"/approve",reviewer,{version:submitted.version});
    await notify("approved",{poster});
    const path = "finance/journals/"+draft.id+"/post";
    const input = {version:draft.version,request_key:id()};
    await assert.rejects(request(path,reviewer,input),{status:403});
    await assert.rejects(request(path,unverified,input),{status:403});
    await request(path,poster,input);
    await request(path,poster,input);
  }
  const final = await summary();
  assert.equal(final.finance.sources.length,journalCount);
  assert.equal(new Set(final.finance.sources.map(s=>s.entry_id)).size,journalCount);
  assert.deepEqual(final.finance.sources.map(s=>s.source_id).sort(),finance.sources.map(s=>s.source_id).sort());
  for(const entry of final.finance.sources) {
    assert.equal(entry.status,"posted");
    assert.ok(entry.entry_id && entry.journal_id);
    const expected = entry.source_kind==="intent" ? expectedAmounts.get(entry.source_id) : price;
    assert.equal(entry.total_dr,expected);
    assert.equal(entry.total_cr,expected);
  }
  const trial = await get("finance/trial-balance?period_id="+period.id,poster);
  assert.equal(trial.document_count,journalCount);
  assert.equal(trial.unposted_journals,0);
  assert.equal(trial.totals.assets,price);
  assert.equal(trial.totals.net_income,price);
  const {position} = await request(cashPath+"/"+cash.id+"/coverage",maker);
  assert.equal(position.linked_balance,price);
  await notify("posted",{invoice,payment,poster});
  if (withClosing) {
    const {exerciseClosing} = await import("./finance-cycle.mjs");
    await exerciseClosing({get,request,login,enroll,accounts,maker,reviewer,poster,desk,period,today,price,action,closeInBrowser});
  }
  console.log("PASS linked cash "+formattedPrice+", MFA enforced, "+journalCount+" posted and balanced journals, trial balance");
}

const pg = ["compose","--env-file",".env","-f","deploy/compose.yaml","exec","-T","db"];
let server,created=false;
try {
  assert.match(db,/^aluraya_journey_[a-f0-9]{18}_test$/);
  const bin = path.join(dir,"api");
  execFileSync("go",["build","-o",bin,"./cmd/api"],{cwd:"backend",env});
  execFileSync("docker",[...pg,"createdb","-U","postgres",db]);
  created=true;
  execFileSync("bash",["deploy/test-db.sh"],{env,stdio:["ignore","ignore","inherit"]});
  execFileSync("go",["run","./cmd/bootstrap"],{cwd:"backend",env,input:adminCred.password+"\n"});
  server = spawn(bin,[],{cwd:"backend",env,stdio:["ignore","ignore","inherit"]});
  for (let n=0; n<100; n++) {
    assert.equal(server.exitCode,null,"Test API stopped unexpectedly");
    if (await fetch("http://127.0.0.1:"+port+"/health/ready").then(r=>r.ok).catch(()=>false)) break;
    await delay(100);
  }
  if (webPort) {
    const {verifyBrowser} = await import("./outpatient-journey-ui.mjs");
    await verifyBrowser({dir,port,webPort,adminCred,complete,withClosing,exercise,auditRoles:rbac ? auditRoles : undefined});
  } else {
    const {finish}=await exercise();
    await finish();
  }
} finally {
  await api.close();
  if (server && server.exitCode===null && !server.signalCode) {
    const done = once(server,"exit");
    server.kill("SIGTERM");
    await done;
  }
  if (created) execFileSync("docker",[...pg,"dropdb","-U","postgres",db]);
  await rm(dir,{recursive:true});
}
