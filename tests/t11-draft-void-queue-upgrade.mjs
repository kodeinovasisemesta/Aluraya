#!/usr/bin/env node
// Synthetic disposable DB: upgrade 61→62 with historical duplicate pending voids.
import assert from "node:assert/strict";
import { spawn } from "node:child_process";
import { randomBytes, randomUUID } from "node:crypto";
import { mkdtemp, readdir, copyFile, rm } from "node:fs/promises";
import path from "node:path";
import os from "node:os";
import { fileURLToPath } from "node:url";
const root=path.resolve(path.dirname(fileURLToPath(import.meta.url)),"..");process.loadEnvFile(path.join(root,".env"));
const name=`aluraya_draft_queue_upgrade_${Date.now()}_${randomBytes(3).toString("hex")}_test`;
assert.match(name,/^aluraya_draft_queue_upgrade_\d+_[a-f0-9]+_test$/);
const migrationDir=await mkdtemp(path.join(os.tmpdir(),"aluraya-draft-queue-61-"));
const url=new URL(process.env.MIGRATOR_DATABASE_URL);assert.ok(["localhost","127.0.0.1"].includes(url.hostname));url.pathname=`/${name}`;
const run=(program,args,{input="",env=process.env,cwd=root}={})=>new Promise((resolve,reject)=>{const p=spawn(program,args,{cwd,env,stdio:["pipe","pipe","pipe"]});let out="",err="";p.stdout.on("data",x=>out+=x);p.stderr.on("data",x=>err+=x);p.once("error",reject);p.once("close",c=>c===0?resolve(out):reject(Error(`${program} failed (${c}): ${(err+out).replace(/postgres(?:ql)?:\/\/\S+/g,"[database URL redacted]")}`)));p.stdin.end(input)});
const sql=input=>run("docker",["exec","-i","aluraya-db-1","psql","-U","postgres","-d",name,"-At","-v","ON_ERROR_STOP=1"],{input});
let created=false;
try {
  await run("docker",["exec","aluraya-db-1","psql","-U","postgres","-d","postgres","-c",`CREATE DATABASE ${name};`]);created=true;
  await sql(`REVOKE ALL ON DATABASE "${name}" FROM PUBLIC; GRANT CONNECT, CREATE ON DATABASE "${name}" TO aluraya_migrator; GRANT CONNECT ON DATABASE "${name}" TO aluraya_runtime; REVOKE CREATE ON SCHEMA public FROM PUBLIC; REVOKE ALL ON SCHEMA public FROM aluraya_runtime; CREATE SCHEMA platform AUTHORIZATION aluraya_migrator; GRANT USAGE ON SCHEMA platform TO aluraya_runtime; ALTER DEFAULT PRIVILEGES FOR ROLE aluraya_migrator IN SCHEMA platform GRANT SELECT ON TABLES TO aluraya_runtime; ALTER DEFAULT PRIVILEGES FOR ROLE aluraya_migrator REVOKE EXECUTE ON FUNCTIONS FROM PUBLIC;`);
  for(const f of await readdir(path.join(root,"migrations"))) if(/^0*\d+_.*\.up\.sql$/.test(f)&&Number(f.split("_")[0])<=61) await copyFile(path.join(root,"migrations",f),path.join(migrationDir,f));
  const migrate=dir=>run("go",["run","./cmd/migrate"],{cwd:path.join(root,"backend"),env:{...process.env,DATABASE_URL:url.toString(),MIGRATIONS_DIR:dir}});
  await migrate(migrationDir);assert.equal((await sql("SELECT max(version) FROM platform.schema_migrations;")).trim(),"61");
  const facility=randomUUID(),user=randomUUID(),invoice=randomUUID(),encounter=randomUUID(),patient=randomUUID(),mapping=randomUUID(),unit=randomUUID();
  // FK triggers are disabled only for this test's synthetic minimal fixture: the
  // purpose is to prove the additive index tolerates legacy duplicate rows.
  await sql(`SET session_replication_role=replica;
INSERT INTO iam.users(id,email,name,password_hash,role,facility_id,unit_id,active) VALUES('${user}','synthetic-invoice-void@example.test','Synthetic invoice void','unused','admin','${facility}','${unit}',true);
INSERT INTO revenue.billing_invoices(id,facility_id,number,encounter_id,original_patient_id,canonical_patient_id,patient_snapshot,currency,patient_amount,payer_amount,net_amount,due_date,status,version,reason,evidence_ref,created_by,created_at,updated_at,ar_mapping_id)
VALUES('${invoice}','${facility}','SYN-VOID-1','${encounter}','${patient}','${patient}','{}','IDR',100,0,100,CURRENT_DATE,'draft',1,'Synthetic reason','SYN_EVIDENCE','${user}',now(),now(),'${mapping}');
INSERT INTO revenue.billing_adjustments(id,facility_id,invoice_id,kind,patient_amount,payer_amount,return_snapshot,status,version,reason,evidence_ref,finance_snapshot,created_by,created_at)
VALUES(gen_random_uuid(),'${facility}','${invoice}','void',0,0,'{}','pending',1,'Synthetic legacy request','SYN_EVIDENCE','{}','${user}',now()),(gen_random_uuid(),'${facility}','${invoice}','void',0,0,'{}','pending',1,'Synthetic duplicate request','SYN_EVIDENCE','{}','${user}',now());
RESET session_replication_role;`);
  const read=()=>sql("SELECT coalesce(jsonb_agg(to_jsonb(a) ORDER BY id),'[]'::jsonb) FROM revenue.billing_adjustments a;");
  const before=await read();assert.equal(JSON.parse(before).length,2);
  await migrate(path.join(root,"migrations"));
  assert.equal((await sql("SELECT max(version) FROM platform.schema_migrations;")).trim(),"62");assert.equal(await read(),before);
  const indexes=await sql("SELECT indexname || '|' || indexdef FROM pg_indexes WHERE schemaname='revenue' AND indexname IN ('billing_draft_void_queue_order','billing_invoice_lines_facility_invoice') ORDER BY indexname;");
  assert.equal(indexes.trim().split("\n").length,2);assert.doesNotMatch(indexes,/CREATE UNIQUE INDEX/i);
  console.log("PASS: real migration 61→62 preserves legacy duplicate pending voids and adds two non-unique indexes (minimal synthetic FK-disabled fixture).");
} finally { await rm(migrationDir,{recursive:true,force:true});if(created) await run("docker",["exec","aluraya-db-1","psql","-U","postgres","-d","postgres","-c",`DROP DATABASE ${name} WITH (FORCE);`]); }
