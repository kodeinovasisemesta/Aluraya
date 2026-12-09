#!/usr/bin/env node
// Source-tagged delayed transcription on the isolated active rehearsal fixture.
// This verifies online reconciliation input, not hospital downtime acceptance.
import assert from "node:assert/strict";
import {createHmac,randomUUID} from "node:crypto";
import {readFile,writeFile} from "node:fs/promises";
import {fileURLToPath} from "node:url";
import path from "node:path";
import {setTimeout as delay} from "node:timers/promises";
const root=path.resolve(path.dirname(fileURLToPath(import.meta.url)),".."),f=JSON.parse(await readFile(path.join(root,"work/t12-ui-fixture.json"),"utf8"));
assert.match(f.database,/^aluraya_t12_[0-9]+_[a-f0-9]+_test$/);assert.equal(new URL(f.origin).hostname,"127.0.0.1");
function totp(secret){const alphabet="ABCDEFGHIJKLMNOPQRSTUVWXYZ234567",bytes=[];let b=0,v=0;for(const c of secret){v=(v<<5)|alphabet.indexOf(c);b+=5;if(b>=8){bytes.push((v>>>(b-8))&255);b-=8;}}const counter=Buffer.alloc(8);counter.writeBigUInt64BE(BigInt(Math.floor(Date.now()/30000)));const d=createHmac("sha1",Buffer.from(bytes)).update(counter).digest(),o=d.at(-1)&15;return ((d.readUInt32BE(o)&0x7fffffff)%1000000).toString().padStart(6,"0");}
let session;
async function request(method,route,body){const headers={Origin:f.origin,...(session?{Cookie:session.cookie,"X-CSRF-Token":session.csrf}:{}),...(body?{"Content-Type":"application/json"}:{})};const r=await fetch(f.origin+"/api/backend/"+route,{method,headers,body:body?JSON.stringify(body):undefined,signal:AbortSignal.timeout(30000)});return {r,v:await r.json()};}
async function call(method,route,body,status=200){const {r,v}=await request(method,route,body);assert.equal(r.status,status,route);return v;}
try{
 let login=await request("POST","auth/login",{email:f.clinician_email,password:f.password,mfa_code:totp(f.clinician_totp_secret)});if(login.r.status===401){await delay(30100-Date.now()%30000);login=await request("POST","auth/login",{email:f.clinician_email,password:f.password,mfa_code:totp(f.clinician_totp_secret)});}assert.equal(login.r.status,200,"synthetic clinician login");session={cookie:login.r.headers.getSetCookie().find(x=>x.startsWith("aluraya_session=")).split(";")[0],csrf:login.v.csrf_token};
 const context=(await call("GET","emr/encounters/"+f.encounter_id+"/context")).context,parent=(await call("GET","emr/documents/"+f.sample_final_document_id)).item;
 const occurredAt=new Date(Date.now()-300000).toISOString(),common={encounter_id:f.encounter_id,patient_id:context.patient.canonical.id,patient_version:context.patient.canonical.version,encounter_version:context.encounter.version,identity_confirmed:true};
 const input={...common,idempotency_key:randomUUID(),kind:"soap",title:"Synthetic downtime paper transcription",occurred_at:occurredAt,reason:"Synthetic late transcription from source SYN_PAPER_DOWNTIME_1; original final record retained",content:{subjective:"Synthetic paper interview",objective:"Synthetic paper observation",assessment:"Synthetic documented assessment",plan:"Synthetic reconciliation followup",summary:"SYN_PAPER_DOWNTIME_1: delayed transcription exercise, not actual patient treatment",diagnoses:[{code:f.sample_diagnosis_code,role:"primary"}],vitals:[]}};
 const replies=await Promise.all(Array.from({length:3},()=>request("POST","emr/documents/"+parent.id+"/addenda",input)));assert.ok(replies.every(x=>[200,201].includes(x.r.status)));assert.ok(replies.every(x=>x.v.item.id===replies[0].v.item.id));let document=replies[0].v.item;
 document=(await call("POST","emr/documents/"+document.id+"/finalize",{...common,idempotency_key:randomUUID(),version:document.version,reason:input.reason})).item;
 const original=(await call("GET","emr/documents/"+parent.id)).item;assert.equal(original.sha256,parent.sha256);assert.equal(document.addendum_of_id,parent.id);assert.equal(Date.parse(document.occurred_at),Date.parse(occurredAt));assert.ok(Date.parse(document.created_at)>Date.parse(document.occurred_at));assert.equal(document.status,"final");
 const report={status:"passed",report_kind:"delayed_downtime_transcription",database:f.database,synthetic_data_only:true,retry_count:3,addendum_id:document.id,final_sha256:document.sha256,original_final_preserved:true,occurred_and_recorded_times_distinct:true,one_effect:true,hospital_downtime_accepted:false};await writeFile(path.join(root,"work/t12-downtime-input.json"),JSON.stringify(report,null,2),{mode:0o600});console.log("PASS source-tagged delayed downtime transcription preserves occurrence, original final hash and one effect under retry");
}catch(e){console.error("Synthetic delayed-transcription check failed; inspect endpoint contract and isolated fixture. No credentials or clinical content printed.");process.exitCode=1;}
