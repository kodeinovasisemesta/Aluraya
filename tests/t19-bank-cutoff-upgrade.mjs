#!/usr/bin/env node
// Clone ONLY an explicitly named, live synthetic T11 test DB; reconstruct its
// legacy guard definitions, then migrate it forward. Never touch the source.
import assert from 'node:assert/strict';
import {spawn} from 'node:child_process';
import {randomBytes} from 'node:crypto';
import {readFile} from 'node:fs/promises';
import path from 'node:path';
import {fileURLToPath} from 'node:url';
const root=path.resolve(path.dirname(fileURLToPath(import.meta.url)),'..');
process.loadEnvFile(path.join(root,'.env'));
const source=process.argv[2];assert.match(source??'',/^aluraya_t11_[0-9]+_[a-f0-9]+_test$/);
const target=`aluraya_t19_bank_cutoff_upgrade_${Date.now()}_${randomBytes(4).toString('hex')}_test`;
assert.match(target,/^aluraya_t19_bank_cutoff_upgrade_[0-9]+_[a-f0-9]+_test$/);
function run(program,args,{input='',env=process.env,cwd=root}={}) {return new Promise((ok,bad)=>{const p=spawn(program,args,{cwd,env,stdio:['pipe','pipe','pipe']});let out='',err='';p.stdout.on('data',d=>out+=d);p.stderr.on('data',d=>err=(err+d).slice(-4000));p.once('error',bad);p.once('close',code=>code===0?ok(out):bad(Error(`${program} failed (${code}): ${err}`)));p.stdin.end(input);});}
const sql=(query,db=target)=>run('docker',['exec','-i','aluraya-db-1','psql','-U','postgres','-d',db,'-At','-v','ON_ERROR_STOP=1'],{input:query});
async function clone(){return new Promise((ok,bad)=>{const d=spawn('docker',['exec','aluraya-db-1','pg_dump','-U','postgres','-d',source],{stdio:['ignore','pipe','pipe']});const p=spawn('docker',['exec','-i','aluraya-db-1','psql','-U','postgres','-d',target,'-v','ON_ERROR_STOP=1'],{stdio:['pipe','ignore','pipe']});let err='';d.stderr.on('data',v=>err=(err+v).slice(-4000));p.stderr.on('data',v=>err=(err+v).slice(-4000));d.stdout.pipe(p.stdin);let dc,pc;const finish=()=>{if(dc===undefined||pc===undefined)return;dc===0&&pc===0?ok():bad(Error(`synthetic dump/restore failed: ${err}`));};d.once('error',bad);p.once('error',bad);d.once('close',c=>{dc=c;finish();});p.once('close',c=>{pc=c;finish();});});}
let created=false;
try{
  await sql(`CREATE DATABASE "${target}";`,'postgres');created=true;
  await clone();
  assert.equal((await sql('SELECT max(version) FROM platform.schema_migrations;')).trim(),'81');
  const file=await readFile(path.join(root,'migrations/000077_cash_bank_cutoffs.up.sql'),'utf8');
  const found=file.match(/CREATE FUNCTION finance\.guard_cash_bank_cutoff\(\)[\s\S]*?END \$\$;/);assert.ok(found,'legacy cutoff guard');
  const guard=found[0].replace('CREATE FUNCTION','CREATE OR REPLACE FUNCTION');
  // Reconstruct schema 80 only in the disposable clone. Bank cutoffs did not exist then.
  await sql(`BEGIN;
    DELETE FROM finance.cash_bank_cutoff_requests WHERE cutoff_id IN (SELECT c.id FROM finance.cash_bank_cutoffs c JOIN finance.cash_bank_accounts a ON a.id=c.account_id WHERE a.kind='bank');
    DELETE FROM finance.cash_bank_cutoff_history WHERE cutoff_id IN (SELECT c.id FROM finance.cash_bank_cutoffs c JOIN finance.cash_bank_accounts a ON a.id=c.account_id WHERE a.kind='bank');
    DELETE FROM finance.cash_bank_cutoffs WHERE account_id IN (SELECT id FROM finance.cash_bank_accounts WHERE kind='bank');
    ${guard}
    DELETE FROM platform.schema_migrations WHERE version=81;
    COMMIT;`);
  const tables=['finance.accounts','finance.cash_bank_accounts','finance.cash_bank_receipt_bindings','finance.cash_bank_refund_bindings','finance.cash_bank_cutoffs','finance.settlement_intents','revenue.billing_payments','revenue.billing_refunds','iam.users'];
  const snapshot=async()=>Promise.all(tables.map(t=>sql(`SELECT count(*)::text||':'||md5(COALESCE(string_agg(to_jsonb(x)::text,'' ORDER BY id),'')) FROM ${t} x;`)));
  const before=await snapshot();
  const count=await sql("SELECT (SELECT count(*) FROM finance.cash_bank_accounts WHERE kind='bank' AND status='active')||','||(SELECT count(*) FROM finance.cash_bank_receipt_bindings WHERE status='active')||','||(SELECT count(*) FROM finance.cash_bank_refund_bindings WHERE status='active');");
  const [banks,receipts,refunds]=count.trim().split(',').map(Number);assert.ok(banks>0&&receipts>0&&refunds>0,'synthetic active banks and bindings present');
  const u=new URL(process.env.MIGRATOR_DATABASE_URL);assert.ok(['localhost','127.0.0.1'].includes(u.hostname));u.pathname=`/${target}`;
  await run('go',['run','./cmd/migrate'],{cwd:path.join(root,'backend'),env:{...process.env,DATABASE_URL:u.toString(),MIGRATIONS_DIR:path.join(root,'migrations')}});
  assert.equal((await sql('SELECT max(version) FROM platform.schema_migrations;')).trim(),'81');assert.deepEqual(await snapshot(),before,'upgrade preserves populated legacy data exactly');
  console.log('PASS 80→81 reconstructs schema 80 and preserves active bank and binding data');
} finally {if(created){await sql(`SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname='${target}' AND pid<>pg_backend_pid(); DROP DATABASE "${target}";`,'postgres');}}
