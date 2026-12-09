#!/usr/bin/env node
// Clone an isolated synthetic T11 fixture and reconstruct schema 82; never touch the user's database.
import assert from 'node:assert/strict';
import {spawn} from 'node:child_process';
import {randomBytes} from 'node:crypto';
import path from 'node:path';
import {fileURLToPath} from 'node:url';
const root=path.resolve(path.dirname(fileURLToPath(import.meta.url)),'..');
process.loadEnvFile(path.join(root,'.env'));
const source=process.argv[2];assert.match(source??'',/^aluraya_t11_[0-9]+_[a-f0-9]+_test$/);
const target=`aluraya_t19_batch_upgrade_${Date.now()}_${randomBytes(4).toString('hex')}_test`;
function run(program,args,{input='',env=process.env,cwd=root}={}) {return new Promise((ok,bad)=>{const p=spawn(program,args,{cwd,env,stdio:['pipe','pipe','pipe']});let out='',err='';p.stdout.on('data',d=>out+=d);p.stderr.on('data',d=>err=(err+d).slice(-4000));p.once('error',bad);p.once('close',code=>code===0?ok(out):bad(Error(`${program} failed (${code}): ${err}`)));p.stdin.end(input);});}
const sql=(query,db=target)=>run('docker',['exec','-i','aluraya-db-1','psql','-U','postgres','-d',db,'-At','-v','ON_ERROR_STOP=1'],{input:query});
async function clone(){return new Promise((ok,bad)=>{const d=spawn('docker',['exec','aluraya-db-1','pg_dump','-U','postgres','-d',source],{stdio:['ignore','pipe','pipe']});const p=spawn('docker',['exec','-i','aluraya-db-1','psql','-U','postgres','-d',target,'-v','ON_ERROR_STOP=1'],{stdio:['pipe','ignore','pipe']});let err='';d.stderr.on('data',v=>err=(err+v).slice(-4000));p.stderr.on('data',v=>err=(err+v).slice(-4000));d.stdout.pipe(p.stdin);let dc,pc;const finish=()=>{if(dc===undefined||pc===undefined)return;dc===0&&pc===0?ok():bad(Error(`synthetic dump/restore failed: ${err}`));};d.once('error',bad);p.once('error',bad);d.once('close',c=>{dc=c;finish();});p.once('close',c=>{pc=c;finish();});});}
let created=false;
try {
 await sql(`CREATE DATABASE "${target}";`,'postgres');created=true;await clone();
 assert.equal((await sql('SELECT max(version) FROM platform.schema_migrations;')).trim(),'84');
 await sql(`BEGIN;
 DROP TABLE finance.bank_statement_group_requests,finance.bank_statement_group_history,finance.bank_statement_group_members,finance.bank_statement_groups CASCADE;
 DROP TRIGGER statement_binding_claim_guard ON finance.bank_statement_lines;
 DROP FUNCTION finance.statement_binding_claim_guard() CASCADE;
 DROP FUNCTION finance.bank_group_member_guard() CASCADE;
 DROP FUNCTION finance.bank_statement_group_valid(uuid) CASCADE;
 DROP FUNCTION IF EXISTS finance.bank_statement_group_structural_valid(uuid) CASCADE;
 DROP FUNCTION finance.bank_statement_group_guard() CASCADE;
 DROP FUNCTION finance.bank_statement_group_deferred() CASCADE;
 DROP FUNCTION finance.bank_statement_group_member_deferred() CASCADE;
 DROP TABLE finance.bank_binding_claims;
 ALTER TABLE finance.bank_statement_lines DROP CONSTRAINT bank_statement_group_reference;
 DELETE FROM platform.schema_migrations WHERE version IN (83,84); COMMIT;`);
 const tables=['finance.accounts','finance.cash_bank_accounts','finance.cash_bank_receipt_bindings','finance.cash_bank_refund_bindings','finance.cash_bank_cutoffs','finance.bank_statement_lines','finance.bank_statement_line_history','finance.settlement_intents','revenue.billing_payments','revenue.billing_refunds','iam.users'];
 const snapshot=async()=>Promise.all(tables.map(t=>sql(`SELECT count(*)::text||':'||md5(COALESCE(string_agg(to_jsonb(x)::text,'' ORDER BY id),'')) FROM ${t} x;`)));
 const expected=(await sql("SELECT count(*) FROM finance.bank_statement_lines WHERE status IN ('draft','submitted','approved') AND binding_kind IN ('receipt','refund');")).trim();assert.ok(Number(expected)>0,'legacy live single-source match required');
 const before=await snapshot();const u=new URL(process.env.MIGRATOR_DATABASE_URL);assert.ok(['localhost','127.0.0.1'].includes(u.hostname));u.pathname=`/${target}`;
 await run('go',['run','./cmd/migrate'],{cwd:path.join(root,'backend'),env:{...process.env,DATABASE_URL:u.toString(),MIGRATIONS_DIR:path.join(root,'migrations')}});
 assert.equal((await sql('SELECT max(version) FROM platform.schema_migrations;')).trim(),'84');assert.deepEqual(await snapshot(),before);
 assert.equal((await sql("SELECT count(*) FROM finance.bank_binding_claims WHERE owner_type='statement';")).trim(),expected);
 assert.equal((await sql("SELECT count(*) FROM finance.bank_statement_groups;")).trim(),'0');
 assert.equal((await sql("SELECT count(*) FROM finance.bank_statement_lines l LEFT JOIN finance.bank_binding_claims c ON c.facility_id=l.facility_id AND c.binding_kind=l.binding_kind AND c.binding_id=COALESCE(l.receipt_binding_id,l.refund_binding_id) AND c.owner_type='statement' AND c.owner_id=l.id WHERE l.status IN ('draft','submitted','approved') AND l.binding_kind IN ('receipt','refund') AND c.owner_id IS NULL;")).trim(),'0');
 console.log('PASS synthetic reconstructed 82→84 preserves legacy records and backfills active single claims');
} finally {if(created)await sql(`SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname='${target}' AND pid<>pg_backend_pid(); DROP DATABASE "${target}";`,'postgres');}
