// T12 restored application access drill: isolated restored PostgreSQL/files only.
// Private credentials are read from mode0600 handoff and never printed.
import assert from "node:assert/strict";
import { spawn, spawnSync } from "node:child_process";
import { createHash, createHmac } from "node:crypto";
import { access, readFile, stat, unlink, writeFile } from "node:fs/promises";
import { createServer } from "node:net";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { setTimeout as delay } from "node:timers/promises";

const root=path.resolve(path.dirname(fileURLToPath(import.meta.url)),"..");
process.loadEnvFile(path.join(root,".env"));
const work=path.join(root,"work"), accessPath=path.join(work,"t12-restore-access.json"),reportPath=path.join(work,"t12-restored-access-report.json");
let child,fixture;const checks=[];let complete=false;
const port=Number(process.env.T12_RESTORE_API_PORT??8095),origin="http://127.0.0.1:3111",base=`http://127.0.0.1:${port}`;
const hash=value=>createHash("sha256").update(value).digest("hex");
const uuid=/^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$/;
const safeName=value=>typeof value==="string"&&/^[a-zA-Z0-9_]+$/.test(value);
function dbURL(name){assert.ok(safeName(name),"safe database identifier required");const u=new URL(process.env.DATABASE_URL);assert.ok(["127.0.0.1","localhost"].includes(u.hostname),"loopback development database required");u.pathname="/"+name;return u.toString();}
async function privateJSON(file){const mode=(await stat(file)).mode&0o777;assert.equal(mode,0o600,"handoff credentials must be mode0600");return JSON.parse(await readFile(file,"utf8"));}
async function portFree(){assert.ok(Number.isInteger(port)&&port>1024&&port<65536&&![8080,8084,3000,3100].includes(port));await new Promise((resolve,reject)=>{const server=createServer();server.once("error",()=>reject(Error("Restored API port occupied; use T12_RESTORE_API_PORT")));server.listen(port,"127.0.0.1",()=>server.close(resolve));});}
function totp(secret){const alphabet="ABCDEFGHIJKLMNOPQRSTUVWXYZ234567";let bits=0,value=0;const bytes=[];for(const c of secret.replace(/=+$/,"")){const digit=alphabet.indexOf(c);assert.ok(digit>=0,"valid synthetic TOTP secret");value=(value<<5)|digit;bits+=5;if(bits>=8){bytes.push((value>>>(bits-8))&255);bits-=8;}}const counter=Buffer.alloc(8);counter.writeBigUInt64BE(BigInt(Math.floor(Date.now()/30000)));const digest=createHmac("sha1",Buffer.from(bytes)).update(counter).digest(),offset=digest.at(-1)&15;return ((digest.readUInt32BE(offset)&0x7fffffff)%1000000).toString().padStart(6,"0");}
async function request(method,route,session,body){const headers={Origin:origin};if(session){headers.Cookie=session.cookie;headers["X-CSRF-Token"]=session.csrf;}if(body!==undefined)headers["Content-Type"]="application/json";const response=await fetch(base+"/api/v1/"+route,{method,headers,body:body===undefined?undefined:JSON.stringify(body),redirect:"manual",signal:AbortSignal.timeout(10000)});const bytes=Buffer.from(await response.arrayBuffer());let value;if(response.headers.get("content-type")?.includes("application/json")){try{value=JSON.parse(bytes.toString());}catch{throw Error("Invalid JSON from restored API");}}return {response,bytes,value};}
async function login(email,secret){let r=await request("POST","auth/login",undefined,{email,password:fixture.password,mfa_code:totp(secret)});if(r.response.status===401){await delay(30100-Date.now()%30000);r=await request("POST","auth/login",undefined,{email,password:fixture.password,mfa_code:totp(secret)});}assert.equal(r.response.status,200,"restored MFA login succeeds with recovered encryption configuration");assert.equal(r.value.mfa_setup_required,false,"restored MFA remains enrolled");const cookie=r.response.headers.getSetCookie().find(v=>v.startsWith("aluraya_session="));assert.ok(cookie,"restored HTTP-only session cookie present");return {cookie:cookie.split(";")[0],csrf:r.value.csrf_token,user:r.value.user};}
function sourceActive(database,email){
 // Queries are sent over stdin to psql. No SQL/credential is printed.
 const sql="SELECT count(*) FROM iam.users WHERE email='"+email.replaceAll("'","''")+"' AND active=true;";
 const r=spawnSync("docker",["compose","--env-file",path.join(root,".env"),"-f",path.join(root,"deploy/compose.yaml"),"exec","-T","db","psql","--username=postgres","--dbname="+database,"--no-psqlrc","--tuples-only","--set=ON_ERROR_STOP=1"],{cwd:root,input:sql,encoding:"utf8",stdio:["pipe","pipe","pipe"]});
 assert.equal(r.status,0,"read source synthetic actor state");return Number(r.stdout.trim());
}
function stop(){if(child){try{process.kill(-child.pid,"SIGTERM");}catch{}child=undefined;}}
for(const signal of ["SIGTERM","SIGINT"])process.once(signal,()=>{stop();process.exit(signal==="SIGTERM"?143:130);});
try{
 fixture=await privateJSON(accessPath);const recovery=JSON.parse(await readFile(path.join(work,"t12-recovery-drill.json"),"utf8")),source=JSON.parse(await readFile(path.join(work,"t12-recovery-context.json"),"utf8"));
 assert.ok(/^aluraya_restore_[A-Za-z0-9_]+$/.test(recovery.restored_database),"new isolated restored database required");assert.ok(safeName(source.database)&&source.database.endsWith("_test"),"source must be synthetic test database");assert.notEqual(recovery.restored_database,source.database);assert.ok(source.writers_quiesced,"source writers must be stopped before recovery drill");
 assert.ok(typeof recovery.restored_files_dir==="string"&&path.isAbsolute(recovery.restored_files_dir),"restored private file directory required");await access(recovery.restored_files_dir);assert.notEqual(path.resolve(recovery.restored_files_dir),path.resolve(source.files_dir));
 for(const name of ["email","reviewer_email"])assert.ok(typeof fixture[name]==="string"&&fixture[name].endsWith("@example.test"),"synthetic recovery actors only");assert.ok(uuid.test(fixture.private_file_id));assert.match(fixture.private_file_sha256,/^[a-f0-9]{64}$/);assert.equal(source.private_file_id,fixture.private_file_id);assert.equal(source.private_file_sha256,fixture.private_file_sha256);assert.equal(sourceActive(source.database,fixture.email),1,"source actor active before isolated restored mutation");
 await portFree();const env={...process.env,APP_ENV:"test",APP_VERSION:"t12-restored-access",HTTP_ADDR:"127.0.0.1:"+port,DATABASE_URL:dbURL(recovery.restored_database),FILE_STORAGE_DIR:recovery.restored_files_dir,TRUSTED_ORIGINS:origin,REQUIRE_ADMIN_MFA:"true",PAYMENT_GATEWAY_DRIVER:"disabled",CLAMAV_ADDR:"127.0.0.1:3310"};
 child=spawn("go",["run","./cmd/api"],{cwd:path.join(root,"backend"),env,detached:true,stdio:"ignore"});child.once("error",()=>{});
 let ready=false;for(let i=0;i<100;i++){if(child.exitCode!==null)throw Error("Restored API exited before readiness");try{const r=await fetch(base+"/health/ready",{signal:AbortSignal.timeout(1000)});if(r.status===200){ready=true;break;}}catch{}await delay(300);}assert.ok(ready,"restored schema and API ready");checks.push("restored_schema_and_api_ready");
 const fileRoute="files/"+fixture.private_file_id+"/download";assert.equal((await request("GET",fileRoute)).response.status,401);checks.push("anonymous_private_file_denied");
 const maker=await login(fixture.email,fixture.totp_secret),reviewer=await login(fixture.reviewer_email,fixture.reviewer_totp_secret);checks.push("restored_encrypted_mfa_logins");
 const downloaded=await request("GET",fileRoute,maker);assert.equal(downloaded.response.status,200);assert.equal(hash(downloaded.bytes),fixture.private_file_sha256,"restored private bytes match source SHA256");checks.push("authorized_private_file_hash_matches");
 const catalog=await request("GET","governance/pilot/catalog",maker);assert.equal(catalog.response.status,200);assert.equal(catalog.value.runtime.schema_version,30);assert.equal(catalog.value.runtime.required_schema_version,30);assert.equal(catalog.value.runtime.ready,true);checks.push("restored_pilot_runtime_schema30");
 assert.ok(uuid.test(maker.user.id));const disabled=await request("PATCH","admin/users/"+maker.user.id,reviewer,{active:false});assert.equal(disabled.response.status,200);assert.equal((await request("GET",fileRoute,maker)).response.status,401);checks.push("restored_actor_revoke_blocks_existing_session");
 assert.equal(sourceActive(source.database,fixture.email),1,"isolated restored revoke leaves source actor active");checks.push("source_database_remains_unchanged");
 await writeFile(reportPath,JSON.stringify({status:"passed",restored_database:recovery.restored_database,schema_version:30,checks:checks.length,proof:checks,private_file_sha256:fixture.private_file_sha256,anonymous_download_denied:true,mfa_configuration_recovered:true,current_access_revoke_verified:true,source_actor_unchanged:true,synthetic_data_only:true,production_recovery_objectives_validated:false},null,2)+"\n",{mode:0o600});
 await unlink(accessPath);complete=true;console.log(JSON.stringify({status:"passed",checks:checks.length,report:"work/t12-restored-access-report.json",synthetic_data_only:true,credentials_removed:true}));
}catch(e){let message=e instanceof Error?e.message:"Restored application access drill failed";for(const [key,value]of Object.entries(fixture??{}))if(/email|password|secret/.test(key))message=message.split(String(value)).join("[redacted]");message=message.replace(/postgres(?:ql)?:\/\/\S+/g,"[redacted-dsn]");console.error(JSON.stringify({status:"failed",checks:checks.length,message,synthetic_data_only:true,credentials_retained_for_retry:!complete}));process.exitCode=1;}
finally{stop();}
