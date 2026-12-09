#!/usr/bin/env node
// T12 local rehearsal: actual T11 clinical/financial flow, release controls,
// bounded workload, private-file/scanner checks and worker restart. No main seed.
import assert from "node:assert/strict";
import { spawn } from "node:child_process";
import { createHmac,createHash,randomUUID } from "node:crypto";
import { access,readFile,writeFile,unlink,mkdir } from "node:fs/promises";
import { createWriteStream } from "node:fs";
import { fileURLToPath } from "node:url";
import path from "node:path";
import { setTimeout as delay } from "node:timers/promises";

const root=path.resolve(path.dirname(fileURLToPath(import.meta.url)),"..");
process.loadEnvFile(path.join(root,".env"));
const work=path.join(root,"work"), fixturePath=path.join(work,"t12-ui-fixture.json"), donePath=path.join(work,"t12-scenario-done");
await mkdir(work,{recursive:true});
const uiReview=process.argv.includes("--ui-review");
const results=[],children=[];
let fixture,scenario,scenarioClosed=false,scenarioExit,loadReport,privateFile;
const key=()=>randomUUID(), hash=v=>createHash("sha256").update(typeof v==="string"?v:JSON.stringify(v)).digest("hex");
const reason="Synthetic pilot engineering workflow verification; no real hospital approval";
const evidenceRef="SYN_PRIVATE_PILOT_EVIDENCE";
const pass=name=>{results.push(name);console.log("PASS "+name);};
function command(program,args,{env=process.env,cwd=root,input}={}){return new Promise((resolve,reject)=>{const child=spawn(program,args,{env,cwd,stdio:["pipe","pipe","pipe"]});let output="";child.stdout.on("data",chunk=>output=(output+chunk).slice(-65536));child.stderr.resume();child.once("error",()=>reject(Error(program+" start failed")));child.once("close",code=>code===0?resolve(output):reject(Error(program+" task failed "+code)));child.stdin.end(input??"");});}
function launchWorker(){const url=new URL(process.env.DATABASE_URL);url.pathname="/"+fixture.database;const child=spawn("go",["run","./cmd/worker"],{cwd:path.join(root,"backend"),env:{...process.env,APP_ENV:"test",DATABASE_URL:url.toString(),WORKER_INTERVAL:"100ms",LOG_LEVEL:"error"},detached:true,stdio:"ignore"});children.push(child);return child;}
function stopWorker(child){try{process.kill(-child.pid,"SIGTERM");}catch{}}
const sql=input=>command("docker",["compose","--env-file",path.join(root,".env"),"-f",path.join(root,"deploy/compose.yaml"),"exec","-T","db","psql","-U","postgres","-d",fixture.database,"-At","-v","ON_ERROR_STOP=1"],{input});
function totp(secret){const alphabet="ABCDEFGHIJKLMNOPQRSTUVWXYZ234567",bytes=[];let bits=0,value=0;for(const ch of secret.replace(/=+$/,"")){value=(value<<5)|alphabet.indexOf(ch);bits+=5;if(bits>=8){bytes.push((value>>>(bits-8))&255);bits-=8;}}const counter=Buffer.alloc(8);counter.writeBigUInt64BE(BigInt(Math.floor(Date.now()/30000)));const d=createHmac("sha1",Buffer.from(bytes)).update(counter).digest(),offset=d.at(-1)&15;return ((d.readUInt32BE(offset)&0x7fffffff)%1000000).toString().padStart(6,"0");}
async function request(method,route,session,body,{headers:extra={},raw}={}){const headers=new Headers(extra);headers.set("Origin",fixture.origin);if(session){headers.set("Cookie",session.cookie);headers.set("X-CSRF-Token",session.csrf);}if(body!==undefined)headers.set("Content-Type","application/json");const response=await fetch(fixture.origin+"/api/backend/"+route,{method,headers,body:raw??(body===undefined?undefined:JSON.stringify(body)),redirect:"manual",signal:AbortSignal.timeout(60000)});const value=(response.headers.get("Content-Type")??"").includes("json")?await response.json():await response.text();return {response,value};}
async function call(method,route,session,body,status=200,options){const {response,value}=await request(method,route,session,body,options);assert.equal(response.status,status,method+" "+route);assert.match(response.headers.get("Cache-Control")??"",/no-store/);return value;}
async function login(email,secret){let result=await request("POST","auth/login",undefined,{email,password:fixture.password,...(secret?{mfa_code:totp(secret)}:{})});if(result.response.status===401&&secret){await delay(30100-Date.now()%30000);result=await request("POST","auth/login",undefined,{email,password:fixture.password,mfa_code:totp(secret)});}assert.equal(result.response.status,200,"synthetic actor login");const cookie=result.response.headers.getSetCookie().find(v=>v.startsWith("aluraya_session="));assert.ok(cookie);return {cookie:cookie.split(";")[0],csrf:result.value.csrf_token,user:result.value.user};}
const action=(version,extra={})=>({idempotency_key:key(),version,reason,evidence_ref:evidenceRef,...extra});
const base="governance/pilot/";
async function stopScenario(){if(!scenario||scenarioClosed)return;await writeFile(donePath,"Coordinator completed\n",{mode:0o600});const deadline=Date.now()+15000;while(!scenarioClosed&&Date.now()<deadline)await delay(100);if(!scenarioClosed){scenario.kill("SIGTERM");await delay(1000);}}

try{
  try{await access(fixturePath);throw Error("Existing private T12 fixture must be released by its owner first");}catch(e){if(e.code!=="ENOENT")throw e;}
  const log=createWriteStream(path.join(work,"t12-e2e.log"),{mode:0o600});let announced=false;
  scenario=spawn(process.execPath,["tests/t11-smoke.mjs","--pilot-review"],{cwd:root,env:{...process.env,CLAMAV_ADDR:process.env.CLAMAV_ADDR??"127.0.0.1:3310"},stdio:["ignore","pipe","pipe"]});
  scenario.stdout.on("data",chunk=>{log.write(chunk);if(String(chunk).includes("PILOT_SCENARIO_READY"))announced=true;});scenario.stderr.on("data",chunk=>log.write(chunk));scenario.on("close",code=>{scenarioClosed=true;scenarioExit=code;log.end();});
  const deadline=Date.now()+240000;while(!announced&&Date.now()<deadline){if(scenarioClosed)throw Error("Clinical/financial baseline failed; inspect work/t12-e2e.log");await delay(300);}assert.ok(announced,"Clinical/financial fixture timed out");
  fixture=JSON.parse(await readFile(fixturePath,"utf8"));assert.match(fixture.database,/^aluraya_t12_[0-9]+_[a-f0-9]+_test$/);assert.equal(new URL(fixture.origin).hostname,"127.0.0.1");
  pass("fresh isolated database completes MPI booking RME diagnostics dispensing billing and manual claims with distinct clinical actors");
  const maker=await login(fixture.email,fixture.totp_secret),reviewer=await login(fixture.reviewer_email,fixture.reviewer_totp_secret),clinician=await login(fixture.clinician_email,fixture.clinician_totp_secret);
  await call("GET",base+"catalog",undefined,undefined,401);await call("GET",base+"catalog",clinician,undefined,403);
  const catalog=await call("GET",base+"catalog",maker);assert.equal(catalog.gates.length,10);assert.equal(catalog.runtime.environment,"test");assert.equal(catalog.runtime.ready,true);assert.ok(catalog.runtime.integrations.every(v=>!v.verified));assert.equal(catalog.runtime.integrations.find(v=>v.code==="payment_gateway").configured,true);
  pass("pilot controls require authorized MFA administrators and derive schema environment plus unverified external integrations from server facts");
  let sop=(await call("POST","governance/documents",maker,{type:"sop",code:"SYN_PILOT_SOP",title:"Synthetic Rehearsal SOP",body:"Synthetic local rehearsal instructions; no clinical or operational hospital authorization.",content_type:"text/plain"},201)).item;
  sop=(await call("POST","governance/documents/"+sop.id+"/submit",maker,{version:sop.version})).item;sop=(await call("POST","governance/documents/"+sop.id+"/approve",reviewer,{version:sop.version})).item;sop=(await call("POST","governance/documents/"+sop.id+"/publish",reviewer,{version:sop.version})).item;
  const capability={code:"frontdesk",status:"partial",requirement_status:"partial",requirement_ids:["FR-FO-02"],acceptance_criteria:"Rawat jalan administratif terbukti; IGD dan rawat inap tetap di luar scope",reason:"Synthetic outpatient only; full FR-FO-02 not declared complete",required_integrations:[]};
  const scope={code:"SYN_PILOT",name:"Synthetic Outpatient Engineering Rehearsal",unit_id:fixture.unit_id,purpose:"engineering_rehearsal",target_environment:"development",starts_at:new Date(Date.now()+60000).toISOString(),ends_at:new Date(Date.now()+86400000).toISOString(),capabilities:[capability],sop_document_ids:[sop.id],support_contact:"Synthetic local test coordinator",rollback_plan:"Stop only isolated rehearsal writers, reconcile every source and restore into a new test database"};
  async function createRelease(code,extra={}){return (await call("POST",base+"releases",maker,{...action(0),...scope,code,...extra},201)).item;}
  const detail=id=>call("GET",base+"releases/"+id,maker);
  async function mutate(id,path,actor,extra={}){const current=await detail(id);return call("POST",base+"releases/"+id+"/"+path,actor,action(current.item.version,extra),201);}
  let release=await createRelease(scope.code);let current=await detail(release.id);assert.equal(current.readiness.ready,false);assert.equal(current.readiness.gates.filter(v=>v.status==="missing").length,10);
  const staleVersion=release.version;release=(await mutate(release.id,"submit",maker)).item;
  await call("PATCH",base+"releases/"+release.id,maker,{...action(staleVersion),...scope},409);
  await call("POST",base+"releases/"+release.id+"/decisions",maker,action(release.version,{outcome:"no_go",acknowledgement:"no_go_review_only"}),403);
  await call("POST",base+"releases/"+release.id+"/decisions",reviewer,action(release.version,{outcome:"go",acknowledgement:"engineering_rehearsal_only"}),409);
  const closed=await mutate(release.id,"decisions",reviewer,{outcome:"no_go",acknowledgement:"no_go_review_only"});assert.equal(closed.item.outcome,"no_go");assert.equal(closed.release.status,"closed");
  const frozen=await call("GET",base+"releases/"+release.id+"/manifest",maker);assert.ok(JSON.stringify(frozen).includes("no_go"));
  const revised=await mutate(release.id,"revisions",maker);assert.equal(revised.item.parent_id,release.id);assert.equal(revised.item.status,"draft");assert.equal((await detail(revised.item.id)).evidence.length,0);
  const foreignEmail="foreign-"+key()+"@example.test";
  // Controlled IAM fixture only; the first-admin bootstrap intentionally cannot
  // create a second installation. Password hashes never leave PostgreSQL.
  await sql("INSERT INTO iam.users(id,email,name,password_hash,role,facility_id,unit_id,active) SELECT '"+key()+"'::uuid,'"+foreignEmail+"','Synthetic Foreign Pilot Reviewer',password_hash,'admin','"+key()+"'::uuid,'"+key()+"'::uuid,true FROM iam.users WHERE id='"+maker.user.id+"'::uuid");
  const foreign=await login(foreignEmail);const setup=await call("POST","auth/mfa/setup",foreign,{});await call("POST","auth/mfa/confirm",foreign,{code:totp(setup.secret)});
  await call("GET",base+"releases/"+release.id,foreign,undefined,404);assert.equal((await call("GET",base+"releases",foreign)).items.length,0);
  pass("incomplete gates deny GO; independent NO-GO freezes manifest while a new revision preserves lineage and requires fresh evidence");
  const positive=await createRelease("SYN_REHEARSAL_PROOF");await mutate(positive.id,"submit",maker);
  const proofHash=hash({schema:"SYNTHETIC_PILOT_WORKFLOW_TEST",scope:positive.scope_hash,warning:"Control workflow fixture; not RS approval or vendor validation"});
  let firstProof;
  for(const gate of catalog.gates){const result=await mutate(positive.id,"evidence",maker,{gate_code:gate.code,origin:"engineering",reference:"SYN_WORKFLOW_"+gate.code,content_sha256:proofHash,summary:"Synthetic workflow acceptance fixture for independent review; not actual hospital sign-off",observed_at:new Date(Date.now()-1000).toISOString(),expires_at:new Date(Date.now()+3600000).toISOString()});if(!firstProof){firstProof=result.item;await call("POST",base+"releases/"+positive.id+"/evidence/"+firstProof.id+"/review",maker,action(result.release.version,{outcome:"accepted"}),403);}await mutate(positive.id,"evidence/"+result.item.id+"/review",reviewer,{outcome:"accepted"});}
  assert.equal((await detail(positive.id)).readiness.result,"ready_for_rehearsal");
  const issue=(await mutate(positive.id,"issues",maker,{title:"Synthetic stock and money safety blocker",severity:"low",risk_class:"stock_money",description:"Synthetic workflow fixture verifies that safety risks block GO regardless of severity"})).item;assert.equal((await detail(positive.id)).readiness.ready,false);
  await call("POST",base+"releases/"+positive.id+"/issues/"+issue.id+"/resolve",maker,action((await detail(positive.id)).item.version),403);
  await mutate(positive.id,"issues/"+issue.id+"/resolve",reviewer);
  const go=await mutate(positive.id,"decisions",reviewer,{outcome:"go",acknowledgement:"engineering_rehearsal_only"});assert.equal(go.item.outcome,"go");assert.equal(go.readiness.result,"ready_for_rehearsal");
  pass("reviewed engineering evidence permits rehearsal only; stock-money risk blocks regardless of severity and requires separate resolution");
  const operational=await createRelease("SYN_OPERATIONAL_NO_GO",{purpose:"operational_pilot",target_environment:"production"});await mutate(operational.id,"submit",maker);
  const op=await detail(operational.id);assert.equal(op.readiness.ready,false);assert.ok(op.readiness.blockers.some(v=>/environment|lingkungan|production/i.test(v)));
  await call("POST",base+"releases/"+operational.id+"/decisions",reviewer,action(op.item.version,{outcome:"go",acknowledgement:"rs_operational_authorization_recorded"}),409);
  const opProof=(await mutate(operational.id,"evidence",maker,{gate_code:"uat",origin:"engineering",reference:"SYN_ENGINEERING_NOT_RS",content_sha256:proofHash,summary:"Engineering review cannot substitute for hospital operational UAT",observed_at:new Date(Date.now()-1000).toISOString(),expires_at:new Date(Date.now()+3600000).toISOString()})).item;
  await mutate(operational.id,"evidence/"+opProof.id+"/review",reviewer,{outcome:"accepted"});assert.equal((await detail(operational.id)).readiness.gates.find(v=>v.code==="uat").status,"missing");
  pass("operational production GO remains blocked by actual environment and missing hospital partner evidence; engineering evidence cannot satisfy RS UAT");
  const parallel=await createRelease("SYN_CONCURRENT_EVIDENCE");const input=action(parallel.version,{gate_code:"e2e",origin:"engineering",reference:"SYN_CONCURRENT",content_sha256:proofHash,summary:"Synthetic same-key concurrent source evidence fixture",observed_at:new Date(Date.now()-1000).toISOString(),expires_at:new Date(Date.now()+3600000).toISOString()});
  const retries=await Promise.all(Array.from({length:4},()=>request("POST",base+"releases/"+parallel.id+"/evidence",maker,input)));assert.ok(retries.every(v=>[200,201].includes(v.response.status)));assert.ok(retries.every(v=>v.value.item.id===retries[0].value.item.id));assert.equal((await detail(parallel.id)).evidence.length,1);
  await call("POST",base+"releases/"+parallel.id+"/evidence",maker,{...input,summary:"Different payload with same key must fail"},409);
  pass("concurrent identical evidence writes have one durable effect and same-key changed source is rejected");
  const workloadRoutes=[base+"catalog",base+"releases/"+operational.id,"revenue/billing/invoices/"+fixture.source_invoice_id,"revenue/billing/reconciliation?invoice_id="+fixture.source_invoice_id,"supply/reconciliation"];
  const latencies=[];let next=0;const requests=40,concurrency=4,start=performance.now();await Promise.all(Array.from({length:concurrency},async()=>{for(;;){const n=next++;if(n>=requests)return;const begin=performance.now();await call("GET",workloadRoutes[n%workloadRoutes.length],maker);latencies.push(performance.now()-begin);}}));latencies.sort((a,b)=>a-b);loadReport={report_kind:"bounded_local_workload",requests,concurrency,errors:0,elapsed_ms:Math.round(performance.now()-start),p50_ms:Math.round(latencies[Math.floor(latencies.length*.5)]),p95_ms:Math.round(latencies[Math.floor(latencies.length*.95)]),production_capacity_validated:false};await writeFile(path.join(work,"t12-workload.json"),JSON.stringify(loadReport,null,2),{mode:0o600});
  pass("bounded four-user forty-request workload reconciles actual billing supply and pilot reads without asserting production capacity");
  const fileBody="Synthetic T12 private recovery evidence. No patient data.\n",form=new FormData();form.append("file",new Blob([fileBody],{type:"text/plain"}),"synthetic-pilot-recovery.txt");
  privateFile=await call("POST","files",maker,undefined,201,{raw:form});assert.equal(privateFile.status,"clean");assert.equal(await call("GET","files/"+privateFile.id+"/download",maker),fileBody);await call("GET","files/"+privateFile.id+"/download",undefined,undefined,401);
  pass("real scanner accepts private rehearsal evidence and authenticated download preserves exact bytes");
  await command(process.execPath,["tests/t12-downtime-input.mjs"]);
  pass("source-tagged delayed downtime transcription preserves event time final history and idempotent recovery input");
  const noop=await call("POST","platform/outbox/test",maker,{},202,{headers:{"Idempotency-Key":"pilot-"+key()}});let worker=launchWorker();
  for(let n=0;n<150;n++){if((await sql("SELECT count(*) FROM platform.noop_effects WHERE event_id='"+noop.id+"'::uuid")).trim()==="1")break;if(n===149)throw Error("Worker failed to consume test event");await delay(100);}stopWorker(worker);await delay(400);worker=launchWorker();await delay(800);stopWorker(worker);assert.equal((await sql("SELECT count(*) FROM platform.noop_effects WHERE event_id='"+noop.id+"'::uuid")).trim(),"1");
  const queues=await call("GET","platform/outbox",maker);assert.equal(queues.external_delivery_enabled,false);
  pass("worker restart preserves one inbox effect and leaves external clinical and financial event delivery disabled");
  const uiRelease=await createRelease("SYN_UI_REHEARSAL");
  if(uiReview){fixture.sample_release_id=uiRelease.id;fixture.sop_document_id=sop.id;await writeFile(fixturePath,JSON.stringify(fixture),{mode:0o600});const uiDone=path.join(work,"t12-ui-done");try{await unlink(uiDone);}catch{}console.log("UI_REVIEW_READY "+fixture.origin);const end=Date.now()+15*60000;let done=false;while(Date.now()<end){try{await access(uiDone);done=true;break;}catch{}await delay(1000);}assert.ok(done,"Bounded pilot UI handoff timed out");}
  const report={status:"passed",schema_version:catalog.runtime.schema_version,database:fixture.database,baseline_workflow_checks:15,pilot_checks:results.length,synthetic_data_only:true,operational_pilot_authorized:false,live_integrations_verified:false,load:loadReport,checks:results};await writeFile(path.join(work,"t12-rehearsal-report.json"),JSON.stringify(report,null,2),{mode:0o600});
  await stopScenario();assert.equal(scenarioExit,0,"Baseline scenario cleanup");
  for(let n=0;n<40;n++){const active=Number((await sql("SELECT count(*) FROM pg_stat_activity WHERE datname=current_database() AND pid<>pg_backend_pid() AND backend_type='client backend'")).trim());if(active===0)break;if(n===39)throw Error("Synthetic writers did not quiesce");await delay(500);}
  await writeFile(path.join(work,"t12-restore-access.json"),JSON.stringify({email:fixture.email,password:fixture.password,totp_secret:fixture.totp_secret,reviewer_email:fixture.reviewer_email,reviewer_totp_secret:fixture.reviewer_totp_secret,private_file_id:privateFile.id,private_file_sha256:hash(fileBody)}),{mode:0o600,flag:"wx"});
  await writeFile(path.join(work,"t12-recovery-context.json"),JSON.stringify({database:fixture.database,files_dir:fixture.files_dir,private_file_id:privateFile.id,private_file_sha256:hash(fileBody),writers_quiesced:true,report_sha256:hash(JSON.stringify(report,null,2))}),{mode:0o600});
  console.log(JSON.stringify({status:"passed",database:fixture.database,baseline_checks:15,pilot_checks:results.length,synthetic_data_only:true,operational_go:false,recovery_context:"work/t12-recovery-context.json"},null,2));
}catch(e){let message=e instanceof Error?e.stack:String(e);for(const [name,v]of Object.entries(fixture??{}))if(/password|secret|email/.test(name))message=message.split(String(v)).join("[redacted]");console.error(message);console.error(JSON.stringify({status:"failed",checks:results.length,synthetic_data_only:true}));process.exitCode=1;}
finally{for(const child of children)stopWorker(child);await stopScenario();}
