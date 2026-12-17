#!/usr/bin/env node
// Synthetic, isolated Next proxy -> Go -> PostgreSQL T08 verification.
// No existing database is reset, no real stock/patient or external service used.
import assert from "node:assert/strict";
import { spawn } from "node:child_process";
import { createHmac, randomBytes, randomUUID } from "node:crypto";
import { access, mkdir, mkdtemp, unlink, writeFile } from "node:fs/promises";
import { createServer } from "node:net";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { setTimeout as delay } from "node:timers/promises";

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
process.loadEnvFile(path.join(root, ".env"));
const runID = `${Date.now()}_${randomBytes(4).toString("hex")}`;
const databaseName = `aluraya_t08_${runID}_test`;
assert.match(databaseName, /^aluraya_t08_[0-9]+_[a-f0-9]+_test$/);
const apiPort = Number(process.env.T08_API_PORT ?? 8090), webPort = Number(process.env.T08_WEB_PORT ?? 3107);
for (const port of [apiPort, webPort]) assert.ok(Number.isInteger(port) && port > 1024 && port < 65536);
assert.notEqual(apiPort, webPort);
const origin = `http://127.0.0.1:${webPort}`, apiOrigin = `http://127.0.0.1:${apiPort}`;
const compose = ["compose", "--env-file", path.join(root, ".env"), "-f", path.join(root, "deploy/compose.yaml")];
const password = randomBytes(24).toString("base64url"), facility = randomUUID(), unitID = randomUUID();
const email = role => `t08-${role}-${runID}@example.test`;
const children = [], results = [];
const uiReview = process.argv.includes("--ui-review"), fixturePath = path.join(root, "work/t08-ui-fixture.json"), donePath = path.join(root, "work/t08-ui-done");
let fixtureCreated = false;
function dbURL(value) { const u = new URL(value); assert.ok(["localhost", "127.0.0.1"].includes(u.hostname)); u.pathname = "/"+databaseName; return u.toString(); }
const env = {...process.env, APP_ENV:"test", LOCAL_DEMO_PASSWORD_ONLY:"false", APP_VERSION:"t08-smoke", HTTP_ADDR:`127.0.0.1:${apiPort}`, DATABASE_URL:dbURL(process.env.DATABASE_URL), MIGRATIONS_DIR:path.join(root,"migrations"), TRUSTED_ORIGINS:origin, REQUIRE_ADMIN_MFA:"true", SESSION_TTL:"1h", LOG_LEVEL:"error", INTERNAL_API_URL:apiOrigin, NEXT_DIST_DIR:".next-t08-smoke", PORT:String(webPort)};
assert.equal(Buffer.from(env.IDENTITY_ENCRYPTION_KEY ?? "", "base64").length, 32);
function command(program,args,{input,commandEnv=env,cwd=root}={}) {
  return new Promise((resolve,reject)=>{const c=spawn(program,args,{cwd,env:commandEnv,stdio:["pipe","pipe","pipe"]});let output="";c.stdout.on("data",b=>{output=(output+b).slice(-65536);});c.stderr.resume();c.once("error",()=>reject(Error(program+" could not start")));c.once("close",code=>code===0?resolve(output):reject(Error(program+" task failed: "+code)));c.stdin.end(input??"");});
}
const sql=(input,database=databaseName)=>command("docker",[...compose,"exec","-T","db","psql","-U","postgres","-d",database,"-At","-v","ON_ERROR_STOP=1"],{input});
function launch(program,args,cwd=root){const c=spawn(program,args,{cwd,env,detached:true,stdio:"ignore"});c.once("error",()=>{});children.push(c);return c;}
async function portFree(port){await new Promise((resolve,reject)=>{const s=createServer();s.once("error",()=>reject(Error("T08 port occupied: "+port)));s.listen(port,"127.0.0.1",()=>s.close(resolve));});}
async function ready(url,child){const deadline=Date.now()+120000;while(Date.now()<deadline){if(child.exitCode!==null)throw Error("T08 server exited before readiness");try{if((await fetch(url,{signal:AbortSignal.timeout(2000)})).ok)return;}catch{}await delay(350);}throw Error("T08 readiness timed out");}
async function request(method,route,{session,body,csrf}={}){
  const headers=new Headers({Origin:origin});if(session){headers.set("Cookie",session.cookie);headers.set("X-CSRF-Token",csrf??session.csrf);}if(body!==undefined)headers.set("Content-Type","application/json");
  const response=await fetch(`${origin}/api/backend/${route}`,{method,headers,body:body===undefined?undefined:JSON.stringify(body),redirect:"manual",signal:AbortSignal.timeout(60000)});
  const value=(response.headers.get("Content-Type")??"").includes("application/json")?await response.json():await response.text();return {response,value};
}
function expect(r,status,label){if(r.response.status!==status&&r.value?.error)console.error(JSON.stringify({label,expected:status,actual:r.response.status,error:r.value.error}));assert.equal(r.response.status,status,label);assert.match(r.response.headers.get("Cache-Control")??"",/no-store/);return r.value;}
const call=async(method,route,session,body,status=200)=>expect(await request(method,route,{session,body}),status,method+" "+route);
const item=async(method,route,session,body,status=200)=>(await call(method,route,session,body,status)).item;
async function login(address){const r=await request("POST","auth/login",{body:{email:address,password}}),v=expect(r,200,"login");const cookie=r.response.headers.getSetCookie().find(v=>v.startsWith("aluraya_session="));assert.ok(cookie&&/HttpOnly/.test(cookie)&&/SameSite=Strict/.test(cookie));return {cookie:cookie.split(";")[0],csrf:v.csrf_token,user:v.user};}
function totp(secret){const alphabet="ABCDEFGHIJKLMNOPQRSTUVWXYZ234567";let bits=0,value=0;const bytes=[];for(const c of secret.replace(/=+$/,"")){const n=alphabet.indexOf(c);assert.ok(n>=0);value=(value<<5)|n;bits+=5;if(bits>=8){bytes.push((value>>>(bits-8))&255);bits-=8;}}const counter=Buffer.alloc(8);counter.writeBigUInt64BE(BigInt(Math.floor(Date.now()/30000)));const hash=createHmac("sha1",Buffer.from(bytes)).update(counter).digest(),offset=hash.at(-1)&15;return ((hash.readUInt32BE(offset)&0x7fffffff)%1000000).toString().padStart(6,"0");}
async function enroll(session){const setup=await call("POST","auth/mfa/setup",session,{});await call("POST","auth/mfa/confirm",session,{code:totp(setup.secret)});return setup.secret;}
function pass(name){results.push(name);console.log("PASS "+name);}
const key=()=>randomUUID(), mutation=body=>({idempotency_key:key(),...body});
const now=()=>new Date().toISOString(), earlier=seconds=>new Date(Date.now()-seconds*1000).toISOString();
const date=days=>new Date(Date.now()+days*86400000).toLocaleDateString("en-CA",{timeZone:"Asia/Jakarta"});
const evidence="SYNTHETIC-PRIVATE-STOCK-EVIDENCE", reason="Synthetic stock verification; no real goods or patient";

try {
  await portFree(apiPort);await portFree(webPort);
  await sql('CREATE DATABASE "'+databaseName+'";',"postgres");
  await sql('REVOKE ALL ON DATABASE "'+databaseName+'" FROM PUBLIC; GRANT CONNECT, CREATE ON DATABASE "'+databaseName+'" TO aluraya_migrator; GRANT CONNECT ON DATABASE "'+databaseName+'" TO aluraya_runtime; REVOKE CREATE ON SCHEMA public FROM PUBLIC; REVOKE ALL ON SCHEMA public FROM aluraya_runtime; CREATE SCHEMA platform AUTHORIZATION aluraya_migrator; GRANT USAGE ON SCHEMA platform TO aluraya_runtime; ALTER DEFAULT PRIVILEGES FOR ROLE aluraya_migrator IN SCHEMA platform GRANT SELECT ON TABLES TO aluraya_runtime; ALTER DEFAULT PRIVILEGES FOR ROLE aluraya_migrator REVOKE EXECUTE ON FUNCTIONS FROM PUBLIC;');
  await command("go",["run","./cmd/migrate"],{commandEnv:{...env,DATABASE_URL:dbURL(process.env.MIGRATOR_DATABASE_URL)},cwd:path.join(root,"backend")});
  await mkdir(path.join(root,"work"),{recursive:true});env.FILE_STORAGE_DIR=await mkdtemp(path.join(root,"work/t08-smoke-files-"));
  const bootstrapEnv={...env,BOOTSTRAP_EMAIL:email("maker"),BOOTSTRAP_NAME:"Synthetic Supply Maker",BOOTSTRAP_FACILITY_ID:facility,BOOTSTRAP_UNIT_ID:unitID};delete bootstrapEnv.BOOTSTRAP_PASSWORD;delete bootstrapEnv.BOOTSTRAP_PASSWORD_FILE;
  await command("go",["run","./cmd/bootstrap"],{commandEnv:bootstrapEnv,cwd:path.join(root,"backend"),input:password+"\n"});
  const api=launch("go",["run","./cmd/api"],path.join(root,"backend"));await ready(apiOrigin+"/health/ready",api);
  const web=launch("npm",["run","dev","--workspace","@aluraya/web","--","--hostname","127.0.0.1","--port",String(webPort)]);await ready(origin+"/health",web);
  expect(await request("GET","supply/balances"),401,"anonymous stock");
  const maker=await login(email("maker"));await call("GET","supply/items",maker,undefined,403);const makerSecret=await enroll(maker);
  await call("POST","admin/users",maker,{email:email("checker"),name:"Synthetic Supply Reviewer",password,role:"admin",facility_id:facility,unit_id:unitID},201);
  const checker=await login(email("checker")),checkerSecret=await enroll(checker);
  await call("POST","admin/users",maker,{email:email("clinician"),name:"Synthetic Clinician Without Stock Permission",password,role:"clinician",facility_id:facility,unit_id:unitID},201);
  const clinician=await login(email("clinician"));await call("GET","supply/balances",clinician,undefined,403);
  expect(await request("POST","supply/items",{session:maker,csrf:"bad",body:mutation({})}),403,"stock CSRF");
  pass("fresh migrations, session/MFA/CSRF and facility stock permissions through real proxy");
  await item("POST","master/organization/facilities",maker,{code:"SYN_SUP",name:"Synthetic Supply Facility"},201);
  const warehouse=await item("POST","master/organization/warehouses",maker,{parent_id:facility,code:"SYN_SUP_WH",name:"Synthetic Supply Warehouse"},201);
  let drug=await item("POST","pharmacy/formulary",maker,{code:"SYN_SUP_DRUG",name:"Synthetic Non-drug Supply Fixture",dosage_form:"SIMULATION",strength:"SIMULATION",base_unit:"UNIT",dispense_unit:"BOX",conversion_factor:"12.000000",code_system:"SYNTHETIC",code_version:"1",effective_from:date(-1)},201);
  drug=await item("POST",`pharmacy/formulary/${drug.id}/submit`,maker,{version:drug.version});drug=await item("POST",`pharmacy/formulary/${drug.id}/approve`,checker,{version:drug.version});
  const refs=await call("GET","supply/references?kind=warehouse",maker);assert.ok(refs.items.some(v=>v.id===warehouse.id));
  const drugRefs=await call("GET","supply/references?kind=drug",maker);assert.ok(drugRefs.items.some(v=>v.id===drug.id&&v.conversion_factor==="12.000000"));
  await call("POST","supply/locations",maker,mutation({warehouse_id:randomUUID(),code:"BAD",name:"Wrong facility"}),422);
  const drugItem=await item("POST","supply/items",maker,mutation({code:"SYN_SUP_DRUG_ITEM",name:"Synthetic Pharmacy Linked Item",kind:"drug",drug_code:drug.code,serial_tracked:false,expiry_required:true}),201);
  assert.equal(drugItem.base_unit,"UNIT");assert.equal(drugItem.conversion_factor,"12.000000");assert.equal(drugItem.source_snapshot.id,drug.id);
  pass("owner warehouse and approved Pharmacy references preserve source identity and exact conversion metadata");
  const baseItem=mutation({code:"SYN_SUP_ITEM",name:"Synthetic Consumable",kind:"consumable",base_unit:"UNIT",dispense_unit:"BOX",conversion_factor:"12.000000",serial_tracked:false,expiry_required:true});
  const consumable=await item("POST","supply/items",maker,baseItem,201),same=await item("POST","supply/items",maker,baseItem,200);assert.equal(same.id,consumable.id);
  await call("POST","supply/items",maker,{...baseItem,name:"Changed payload"},409);
  await call("PATCH",`supply/items/${consumable.id}`,maker,mutation({version:999,name:"Stale item",active:true}),409);
  await call("PATCH",`supply/items/${consumable.id}`,maker,mutation({version:consumable.version,name:consumable.name,active:true,base_unit:"OTHER"}),422);
  const loc=await item("POST","supply/locations",maker,mutation({warehouse_id:warehouse.id,code:"SYN_MAIN",name:"Synthetic Main Shelf"}),201);
  const dest=await item("POST","supply/locations",maker,mutation({warehouse_id:warehouse.id,code:"SYN_UNIT",name:"Synthetic Unit Shelf"}),201);
  const makeBatch=async(code,extra={})=>item("POST","supply/batches",maker,mutation({item_id:consumable.id,code,serial_number:"",expires_on:date(300),status:"released",evidence_ref:evidence,reason,...extra}),201);
  const batch=await makeBatch("SYN_LOT_MAIN");
  const receive=async(batchID,quantity,extra={})=>call("POST","supply/receipts",maker,mutation({batch_id:batchID,location_id:loc.id,base_quantity:quantity,kind:"receipt",source_key:key(),evidence_ref:evidence,occurred_at:now(),cutoff_at:null,reason,...extra}),201);
  const balances=async(batchID)=>(await call("GET",`supply/balances?batch_id=${batchID}`,maker)).items;
  const opening=mutation({batch_id:batch.id,location_id:loc.id,base_quantity:"10",kind:"opening",source_key:"SYN_OPENING_MAIN",evidence_ref:evidence,occurred_at:earlier(120),cutoff_at:earlier(60),reason});
  const opened=await call("POST","supply/receipts",maker,opening,201);assert.equal(opened.balance.on_hand,"10.0000");
  const replayOpening=await call("POST","supply/receipts",maker,opening);assert.equal(replayOpening.movement.id,opened.movement.id);
  await call("POST","supply/receipts",maker,mutation({...opening,idempotency_key:key(),source_key:"SYN_SECOND_OPENING"}),409);
  await call("POST","supply/receipts",maker,mutation({...opening,kind:"receipt",idempotency_key:key(),source_key:"SYN_BACKDATE",cutoff_at:null,occurred_at:earlier(180)}),409);
  await call("POST","supply/receipts",maker,mutation({...opening,idempotency_key:key(),kind:"receipt",cutoff_at:null,occurred_at:now(),base_quantity:1}),422);
  pass("items and immutable units, optimistic edits, opening cutoff, source evidence and durable idempotency are enforced");
  const last=await makeBatch("SYN_LAST_UNIT");await receive(last.id,"1");
  const reserveInput=id=>mutation({batch_id:id,location_id:loc.id,base_quantity:"1",source_key:key(),reason});
  const concurrent=await Promise.all([request("POST","supply/reservations",{session:maker,body:reserveInput(last.id)}),request("POST","supply/reservations",{session:maker,body:reserveInput(last.id)})]);
  assert.deepEqual(concurrent.map(r=>r.response.status).sort(),[201,409]);
  const reservation=concurrent.find(r=>r.response.status===201).value.item;
  let lastBalance=(await balances(last.id))[0];assert.equal(lastBalance.reserved,"1.0000");assert.equal(lastBalance.available,"0.0000");
  await item("POST",`supply/reservations/${reservation.id}/release`,maker,mutation({version:reservation.version,reason}),201);
  lastBalance=(await balances(last.id))[0];assert.equal(lastBalance.available,"1.0000");assert.equal(lastBalance.on_hand,"1.0000");
  pass("two requests for the last unit yield one reservation; release restores availability without moving stock");
  const rule=await item("POST","supply/reorder-rules",checker,mutation({
    item_id:consumable.id,location_id:dest.id,version:0,active:true,minimum:"0",target:"8",evidence_ref:evidence,
  }),201);
  const forecast=async()=> (await call("GET","supply/reorder-rules?id="+rule.id,maker)).items[0];
  assert.equal(rule.suggested,"8.0000");
  const transferBody=mutation({batch_id:batch.id,from_location_id:loc.id,to_location_id:dest.id,base_quantity:"4",source_key:"SYN_TRANSFER",evidence_ref:evidence,reason});
  const transfer=await item("POST","supply/transfers",maker,transferBody,201);
  assert.equal(transfer.status,"requested");
  assert.equal((await item("POST","supply/transfers",maker,transferBody)).id,transfer.id);
  const handoff=(version)=>mutation({version,evidence_ref:evidence,reason});
  const transferPath="supply/transfers/"+transfer.id+"/";
  assert.equal((await forecast()).suggested,"8.0000");
  await call("POST",transferPath+"dispatch",maker,handoff(1),403);
  const sent=await item("POST",transferPath+"dispatch",checker,handoff(1),201);
  assert.equal(sent.status,"in_transit");assert.ok(sent.out_movement_id);assert.ok(!sent.in_movement_id);
  assert.equal((await balances(batch.id)).find(v=>v.location_id===loc.id).on_hand,"6.0000");
  await call("POST",transferPath+"receive",checker,handoff(2),403);
  const onRoad=await forecast();
  assert.equal(onRoad.available,"0.0000");
  assert.equal(onRoad.in_transit,"4.0000");
  assert.equal(onRoad.suggested,"0.0000");
  const receiptProof=handoff(2);
  const delivered=await item("POST",transferPath+"receive",maker,receiptProof,201);
  assert.equal(delivered.status,"received");assert.equal(delivered.out_movement_id,sent.out_movement_id);
  assert.ok(delivered.in_movement_id);assert.notEqual(delivered.in_movement_id,sent.out_movement_id);
  assert.equal((await item("POST",transferPath+"receive",maker,receiptProof)).in_movement_id,delivered.in_movement_id);
  assert.equal((await balances(batch.id)).find(v=>v.location_id===dest.id).on_hand,"4.0000");
  await call("POST","supply/transfers",maker,mutation({...transferBody,idempotency_key:key(),source_key:"SYN_OVERDRAW",base_quantity:"7"}),409);
  let sourceBalance=(await balances(batch.id)).find(v=>v.location_id===loc.id);assert.equal(sourceBalance.on_hand,"6.0000");
  pass("independent dispatch and receipt produce one immutable movement each and reject overdraw/retry duplication");
  const atDestination=await forecast();
  assert.equal(atDestination.available,"4.0000");
  assert.equal(atDestination.in_transit,"0.0000");
  assert.equal(atDestination.projected,onRoad.projected);
  pass("minimum zero is allowed and transfers count once in projected stock from dispatch to receipt");
  const countStock=async balance=>{
    const snapshot=await item("POST","supply/counts",maker,mutation({batch_id:batch.id,location_id:loc.id,balance_version:balance.version,reason,evidence_ref:evidence}),201);
    assert.equal(snapshot.status,"cutoff");
    assert.equal(snapshot.counted_quantity,null);
    return item("POST",`supply/counts/${snapshot.id}/submit`,maker,mutation({version:snapshot.version,counted_quantity:"5",reason,evidence_ref:evidence}),201);
  };
  const staleCount=await countStock(sourceBalance);await receive(batch.id,"1");
  await call("POST",`supply/counts/${staleCount.id}/approve`,checker,mutation({version:staleCount.version,reason,evidence_ref:evidence}),409);
  await call("POST",`supply/counts/${staleCount.id}/reject`,checker,mutation({version:staleCount.version,reason,evidence_ref:evidence}),201);
  sourceBalance=(await balances(batch.id)).find(v=>v.location_id===loc.id);
  const count=await countStock(sourceBalance),approval=mutation({version:count.version,reason,evidence_ref:evidence});
  await call("POST",`supply/counts/${count.id}/approve`,maker,approval,403);
  const approved=await item("POST",`supply/counts/${count.id}/approve`,checker,approval,201);assert.equal(approved.status,"approved");
  assert.equal((await item("POST",`supply/counts/${count.id}/approve`,checker,approval)).id,count.id);
  assert.equal((await balances(batch.id)).find(v=>v.location_id===loc.id).on_hand,"5.0000");
  pass("stock count snapshots reject intervening movements and require a different reviewer for one exact adjustment");
  let quarantine=await item("POST",`supply/batches/${batch.id}/status`,maker,mutation({version:batch.version,status:"quarantine",reason,evidence_ref:evidence}),201);
  const blocked=(await balances(batch.id)).find(v=>v.location_id===loc.id);assert.equal(blocked.available,"0.0000");assert.equal(blocked.on_hand,"5.0000");
  await call("POST","supply/reservations",maker,reserveInput(batch.id),409);
  await call("POST",`supply/batches/${batch.id}/status`,maker,mutation({version:quarantine.version,status:"released",reason,evidence_ref:evidence}),403);
  let released=await item("POST",`supply/batches/${batch.id}/status`,checker,mutation({version:quarantine.version,status:"released",reason,evidence_ref:evidence}),201);
  const reserved=await item("POST","supply/reservations",maker,reserveInput(batch.id),201);
  const recalled=await item("POST",`supply/batches/${batch.id}/status`,maker,mutation({version:released.version,status:"recalled",reason,evidence_ref:evidence}),201);
  const blockedReserved=(await balances(batch.id)).find(v=>v.location_id===loc.id);assert.equal(blockedReserved.reserved,"1.0000");assert.equal(blockedReserved.available,"0.0000");
  await item("POST",`supply/reservations/${reserved.id}/release`,maker,mutation({version:reserved.version,reason}),201);
  await call("POST",`supply/batches/${batch.id}/status`,checker,mutation({version:recalled.version,status:"released",reason,evidence_ref:evidence}),409);
  const history=await call("GET",`supply/batches/${batch.id}`,maker);assert.ok(history.history.length>=4);
  pass("quarantine and irreversible recall block use while retaining physical stock, reservation visibility and status evidence");
  assert.equal((await forecast()).suggested,"8.0000");
  const disposeBalance=(await balances(batch.id)).find(v=>v.location_id===dest.id);
  const disposal=await item("POST","supply/disposals",maker,mutation({
    batch_id:batch.id,location_id:dest.id,base_quantity:"4",balance_version:disposeBalance.version,
    batch_version:recalled.version,document_number:"BA-SYN-01",witness_ref:"SYN-WITNESS",reason,evidence_ref:evidence,
  }),201);
  const approvePath="supply/disposals/"+disposal.id+"/approve";
  await call("POST",approvePath,maker,handoff(disposal.version),403);
  const decision=handoff(disposal.version);
  const closed=await item("POST",approvePath,checker,decision,201);
  assert.ok(closed.movement_id);
  assert.equal((await item("POST",approvePath,checker,decision)).movement_id,closed.movement_id);
  assert.equal((await call("GET","supply/disposals/"+disposal.id+"/history",maker)).items.length,2);
  const impact=(await call("GET","supply/batches/"+batch.id,maker)).impact;
  assert.equal(impact.on_hand,"5.0000");
  assert.equal(impact.destroyed,"4.0000");
  pass("recall reopens the shortfall and only an independent disposal decision reduces physical stock once");
  const expired=await makeBatch("SYN_EXPIRED",{expires_on:date(-1),status:"quarantine"});await receive(expired.id,"2");
  assert.equal((await balances(expired.id))[0].available,"0.0000");await call("POST","supply/reservations",maker,reserveInput(expired.id),409);
  const serialItem=await item("POST","supply/items",maker,mutation({code:"SYN_SERIAL",name:"Synthetic Serial Device",kind:"consumable",base_unit:"UNIT",dispense_unit:"UNIT",conversion_factor:"1.000000",serial_tracked:true,expiry_required:false}),201);
  const serial=await makeBatch("SYN_SERIAL_LOT",{item_id:serialItem.id,serial_number:"SYN_SERIAL_001",expires_on:null});
  await call("POST","supply/receipts",maker,mutation({batch_id:serial.id,location_id:loc.id,base_quantity:"0.5",kind:"receipt",source_key:key(),evidence_ref:evidence,occurred_at:now(),cutoff_at:null,reason}),422);
  await receive(serial.id,"1");
  await call("POST","supply/receipts",maker,mutation({batch_id:serial.id,location_id:dest.id,base_quantity:"1",kind:"receipt",source_key:key(),evidence_ref:evidence,occurred_at:now(),cutoff_at:null,reason}),409);
  await call("POST","supply/batches",maker,mutation({item_id:serialItem.id,code:"SYN_DUP_SERIAL",serial_number:"SYN_SERIAL_001",expires_on:null,status:"released",reason,evidence_ref:evidence}),409);
  pass("expired stock stays unavailable and serial inventory cannot accept fractions or duplicate the same physical unit");
  const rec=await call("GET","supply/reconciliation",maker);assert.equal(rec.consistent,true);assert.ok(rec.items.length>0&&rec.items.every(v=>v.consistent));
  const ledger=await call("GET",`supply/movements?batch_id=${batch.id}&limit=100`,maker);assert.ok(ledger.items.length>=5);
  await call("GET","supply/balances?limit=101",maker,undefined,422);
  await call("GET",`supply/batches/${randomUUID()}`,maker,undefined,404);
  for(const route of ["supply/issue","supply/returns","supply/reservations/id/consume"])expect(await request("POST",route,{session:maker,body:{}}),404,"no simulated fulfillment");
  const metadata=await sql("SELECT coalesce(jsonb_agg(details)::text,'[]') FROM audit.events WHERE facility_id='"+facility+"';");assert.ok(!metadata.includes(evidence));
  const outbox=await sql("SELECT coalesce(jsonb_agg(payload)::text,'[]') FROM platform.outbox_events WHERE facility_id='"+facility+"' AND kind LIKE 'supply.%';");assert.ok(!outbox.includes(evidence));
  pass("ledger/reservation reconciliation is consistent, histories are scoped and operational evidence stays out of general event metadata");
  await command("go",["test","-race","./internal/modules/supply/...","./internal/modules/master/api","-count=1"],{cwd:path.join(root,"backend"),commandEnv:{...env,TEST_DATABASE_URL:env.DATABASE_URL}});
  pass("real PostgreSQL/race tests prove caller transaction, source receipts, issue/return quarantine, rollback and SQL immutability");
  console.log(JSON.stringify({status:"passed",database:databaseName,checks:results.length,synthetic_data_only:true,external_delivery:false,dispensing:false},null,2));
  if(uiReview){try{await unlink(donePath);}catch{}await writeFile(fixturePath,JSON.stringify({origin,password,email:email("maker"),totp_secret:makerSecret,reviewer_email:email("checker"),reviewer_totp_secret:checkerSecret,mfa_reuse_after:new Date((Math.floor(Date.now()/30000)+1)*30000).toISOString(),database:databaseName,item_id:consumable.id,batch_id:last.id,location_id:loc.id}),{mode:0o600,flag:"wx"});fixtureCreated=true;console.log("UI_REVIEW_READY "+origin);const deadline=Date.now()+15*60000;let done=false;while(Date.now()<deadline){try{await access(donePath);done=true;break;}catch{}await delay(1000);}if(!done)throw Error("T08 bounded UI handoff timed out");}
}catch(error){console.error(error instanceof Error?error.stack:"T08 smoke failed");process.exitCode=1;}
finally{if(fixtureCreated){try{await unlink(fixturePath);}catch{}}for(const child of children.reverse()){try{process.kill(-child.pid,"SIGTERM");}catch{}}}
