#!/usr/bin/env node
// Dedicated throwaway database only: migrate through 57, create old-format
// open/closing/closed shifts, then run the real migrator for 58.
import assert from "node:assert/strict";
import {spawn} from "node:child_process";
import {randomBytes,randomUUID} from "node:crypto";
import {mkdtemp,readdir,copyFile,rm} from "node:fs/promises";
import path from "node:path";
import os from "node:os";
import {fileURLToPath} from "node:url";
const root=path.resolve(path.dirname(fileURLToPath(import.meta.url)),"..");process.loadEnvFile(path.join(root,".env"));
const name=`aluraya_recount_upgrade_${Date.now()}_${randomBytes(3).toString("hex")}_test`;
assert.match(name,/^aluraya_recount_upgrade_\d+_[a-f0-9]+_test$/);
const migrationDir=await mkdtemp(path.join(os.tmpdir(),"aluraya-recount-57-"));
const dbURL=new URL(process.env.MIGRATOR_DATABASE_URL);assert.ok(["localhost","127.0.0.1"].includes(dbURL.hostname));dbURL.pathname=`/${name}`;
const run=(program,args,{input="",env=process.env,cwd=root}={})=>new Promise((resolve,reject)=>{const p=spawn(program,args,{cwd,env,stdio:["pipe","pipe","pipe"]});let out="",err="";p.stdout.on("data",x=>out+=x);p.stderr.on("data",x=>err+=x);p.once("error",reject);p.once("close",c=>c===0?resolve(out):reject(Error(`${program} failed (${c}): ${(err+out).replace(/postgres(?:ql)?:\/\/\S+/g,"[database URL redacted]")}`)));p.stdin.end(input)});
const sql=input=>run("docker",["exec","-i","aluraya-db-1","psql","-U","postgres","-d",name,"-At","-v","ON_ERROR_STOP=1"],{input});
let created=false;
try {
  await run("docker",["exec","aluraya-db-1","psql","-U","postgres","-d","postgres","-c",`CREATE DATABASE ${name};`]);created=true;
  await sql(`REVOKE ALL ON DATABASE "${name}" FROM PUBLIC; GRANT CONNECT, CREATE ON DATABASE "${name}" TO aluraya_migrator; GRANT CONNECT ON DATABASE "${name}" TO aluraya_runtime; REVOKE CREATE ON SCHEMA public FROM PUBLIC; REVOKE ALL ON SCHEMA public FROM aluraya_runtime; CREATE SCHEMA platform AUTHORIZATION aluraya_migrator; GRANT USAGE ON SCHEMA platform TO aluraya_runtime; ALTER DEFAULT PRIVILEGES FOR ROLE aluraya_migrator IN SCHEMA platform GRANT SELECT ON TABLES TO aluraya_runtime; ALTER DEFAULT PRIVILEGES FOR ROLE aluraya_migrator REVOKE EXECUTE ON FUNCTIONS FROM PUBLIC;`);
  for(const f of await readdir(path.join(root,"migrations"))) if(/^0*\d+_.*\.up\.sql$/.test(f)&&Number(f.split("_")[0])<=57) await copyFile(path.join(root,"migrations",f),path.join(migrationDir,f));
  const migrate=dir=>run("go",["run","./cmd/migrate"],{cwd:path.join(root,"backend"),env:{...process.env,DATABASE_URL:dbURL.toString(),MIGRATIONS_DIR:dir}});
  await migrate(migrationDir);assert.equal((await sql("SELECT max(version) FROM platform.schema_migrations;")).trim(),"57");
  const facility=randomUUID(),unit=randomUUID(),users=[randomUUID(),randomUUID(),randomUUID(),randomUUID()],ids=[randomUUID(),randomUUID(),randomUUID()];
  const rows=users.map((id,i)=>`('${id}','synthetic-shift-${i}@example.test','Synthetic ${i}','unused','admin','${facility}','${unit}',true)`).join(",");
  await sql(`INSERT INTO iam.users (id,email,name,password_hash,role,facility_id,unit_id,active) VALUES ${rows};
INSERT INTO revenue.billing_shifts(id,facility_id,status,opening_cash,expected_cash,counted_cash,difference,version,opened_by,opened_at,submitted_at,closed_by,closed_at,reason,evidence_ref) VALUES
('${ids[0]}','${facility}','open',100,NULL,NULL,NULL,1,'${users[0]}',now(),NULL,NULL,NULL,'Synthetic old opening','SYN_OPEN'),
('${ids[1]}','${facility}','closing',100,100,101,1,2,'${users[1]}',now(),now(),NULL,NULL,'Synthetic old closing','SYN_CLOSING'),
('${ids[2]}','${facility}','closed',100,100,100,0,3,'${users[2]}',now(),now(),'${users[3]}',now(),'Synthetic old closed','SYN_CLOSED');
INSERT INTO revenue.billing_history(id,facility_id,object_type,object_id,version,action,snapshot,actor_id,occurred_at) SELECT gen_random_uuid(),facility_id,'shift',id,version,'synthetic_old_snapshot',to_jsonb(s),opened_by,now() FROM revenue.billing_shifts s;`);
  const readRows=()=>sql("SELECT coalesce(jsonb_agg(to_jsonb(s) ORDER BY id),'[]'::jsonb) FROM revenue.billing_shifts s;");
  const readHistory=()=>sql("SELECT coalesce(jsonb_agg(to_jsonb(h) ORDER BY id),'[]'::jsonb) FROM revenue.billing_history h;");
  const readOtherGuards=()=>sql("SELECT coalesce(jsonb_agg(jsonb_build_object('table',c.relname,'definition',pg_get_triggerdef(t.oid),'function',pg_get_functiondef(t.tgfoid)) ORDER BY c.relname),'[]'::jsonb) FROM pg_trigger t JOIN pg_class c ON c.oid=t.tgrelid JOIN pg_namespace n ON n.oid=c.relnamespace WHERE n.nspname='revenue' AND t.tgname IN ('billing_invoice_guard','billing_package_guard','billing_binding_guard','billing_payment_guard','billing_adjustment_guard','billing_refund_guard');");
  const before=await readRows(),history=await readHistory(),other=await readOtherGuards();assert.notEqual(other.trim(),"[]");
  await migrate(path.join(root,"migrations"));
  assert.equal((await sql("SELECT max(version) FROM platform.schema_migrations;")).trim(),"58");assert.equal(await readRows(),before);assert.equal(await readHistory(),history);assert.equal(await readOtherGuards(),other);
  await sql(`UPDATE revenue.billing_shifts SET status='recount_pending',version=version+1,reason='Synthetic return',evidence_ref='SYN_RETURN' WHERE id='${ids[1]}';`);
  assert.equal((await sql(`SELECT status FROM revenue.billing_shifts WHERE id='${ids[1]}';`)).trim(),"recount_pending");
  console.log("PASS: real migration 57→58 preserves open/closing/closed shifts, history and other billing guards; closing can enter frozen recount.");
} finally {
  await rm(migrationDir,{recursive:true,force:true});
  if(created) await run("docker",["exec","aluraya-db-1","psql","-U","postgres","-d","postgres","-c",`DROP DATABASE ${name} WITH (FORCE);`]);
}
