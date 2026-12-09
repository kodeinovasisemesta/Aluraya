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
const target=`aluraya_t19_deposit_upgrade_${Date.now()}_${randomBytes(4).toString('hex')}_test`;
assert.match(target,/^aluraya_t19_deposit_upgrade_[0-9]+_[a-f0-9]+_test$/);
function run(program,args,{input='',env=process.env,cwd=root}={}) {return new Promise((ok,bad)=>{const p=spawn(program,args,{cwd,env,stdio:['pipe','pipe','pipe']});let out='',err='';p.stdout.on('data',d=>out+=d);p.stderr.on('data',d=>err=(err+d).slice(-4000));p.once('error',bad);p.once('close',code=>code===0?ok(out):bad(Error(`${program} failed (${code}): ${err}`)));p.stdin.end(input);});}
const sql=(query,db=target)=>run('docker',['exec','-i','aluraya-db-1','psql','-U','postgres','-d',db,'-At','-v','ON_ERROR_STOP=1'],{input:query});
async function clone(){return new Promise((ok,bad)=>{const d=spawn('docker',['exec','aluraya-db-1','pg_dump','-U','postgres','-d',source],{stdio:['ignore','pipe','pipe']});const p=spawn('docker',['exec','-i','aluraya-db-1','psql','-U','postgres','-d',target,'-v','ON_ERROR_STOP=1'],{stdio:['pipe','ignore','pipe']});let err='';d.stderr.on('data',v=>err=(err+v).slice(-4000));p.stderr.on('data',v=>err=(err+v).slice(-4000));d.stdout.pipe(p.stdin);let dc,pc;const finish=()=>{if(dc===undefined||pc===undefined)return;dc===0&&pc===0?ok():bad(Error(`synthetic dump/restore failed: ${err}`));};d.once('error',bad);p.once('error',bad);d.once('close',c=>{dc=c;finish();});p.once('close',c=>{pc=c;finish();});});}
let created=false;
try{
  await sql(`CREATE DATABASE "${target}";`,'postgres');created=true;
  await clone();
  assert.equal((await sql('SELECT max(version) FROM platform.schema_migrations;')).trim(),'79');
  const files=['migrations/000075_cash_bank_receipt_bindings.up.sql','migrations/000076_cash_bank_refund_bindings.up.sql'];
  const names=['guard_cash_bank_receipt_binding','guard_cash_bank_refund_binding'];
  let guards='';for(let i=0;i<files.length;i++){const text=await readFile(path.join(root,files[i]),'utf8');const pattern=new RegExp(`CREATE FUNCTION finance\\.${names[i]}\\(\\)[\\s\\S]*?END \\$\\$;`);const found=text.match(pattern);assert.ok(found,`legacy guard ${names[i]}`);guards+=found[0].replace('CREATE FUNCTION','CREATE OR REPLACE FUNCTION')+'\n';}
  // New deposit bindings could not have existed in schema 78; delete only those
  // from this disposable clone before restoring the original guard definitions.
  await sql(`BEGIN;
    DELETE FROM finance.cash_bank_binding_requests WHERE binding_id IN (SELECT b.id FROM finance.cash_bank_receipt_bindings b JOIN finance.settlement_intents si ON si.id=b.settlement_id WHERE si.kind='deposit_receipt');
    DELETE FROM finance.cash_bank_receipt_bindings WHERE settlement_id IN (SELECT id FROM finance.settlement_intents WHERE kind='deposit_receipt');
    DELETE FROM finance.cash_bank_refund_binding_requests WHERE binding_id IN (SELECT b.id FROM finance.cash_bank_refund_bindings b JOIN finance.settlement_intents si ON si.id=b.settlement_id JOIN revenue.billing_payments p ON p.id=si.payment_id WHERE si.kind='deposit_refund' OR p.kind='deposit');
    DELETE FROM finance.cash_bank_refund_bindings WHERE settlement_id IN (SELECT si.id FROM finance.settlement_intents si JOIN revenue.billing_payments p ON p.id=si.payment_id WHERE si.kind='deposit_refund' OR p.kind='deposit');
    ${guards}
    DROP FUNCTION finance.cash_bank_receipt_source_valid(uuid,uuid,text);
    DROP FUNCTION finance.cash_bank_refund_source_valid(uuid,uuid,text);
    DELETE FROM platform.schema_migrations WHERE version=79;
    COMMIT;`);
  // Recreate one real previously supported refund binding using its original
  // Billing-confirmed invoice/refund and matching COA. Trigger 76 validates it.
  await sql(`INSERT INTO finance.cash_bank_refund_bindings(id,facility_id,account_id,settlement_id,status,version,evidence_ref,created_by,created_at)
    SELECT gen_random_uuid(),si.facility_id,cb.id,si.id,'active',1,'Synthetic legacy refund evidence',cb.created_by,now()
    FROM finance.settlement_intents si JOIN revenue.billing_payments p ON p.id=si.payment_id AND p.facility_id=si.facility_id
    JOIN finance.cash_bank_accounts cb ON cb.facility_id=si.facility_id AND cb.code='SYN_BIND_A'
    WHERE si.kind='refund' AND si.method='cash' AND p.kind='invoice' AND p.invoice_id=si.invoice_id
    AND NOT EXISTS (SELECT 1 FROM finance.cash_bank_refund_bindings b WHERE b.facility_id=si.facility_id AND b.settlement_id=si.id AND b.status='active') LIMIT 1;`);
  const tables=['finance.accounts','finance.cash_bank_accounts','finance.cash_bank_receipt_bindings','finance.cash_bank_refund_bindings','finance.cash_bank_cutoffs','finance.settlement_intents','revenue.billing_payments','revenue.billing_refunds','iam.users'];
  const snapshot=async()=>Promise.all(tables.map(t=>sql(`SELECT count(*)::text||':'||md5(COALESCE(string_agg(to_jsonb(x)::text,'' ORDER BY id),'')) FROM ${t} x;`)));
  const count=await sql("SELECT (SELECT count(*) FROM finance.cash_bank_receipt_bindings WHERE status='active')||','||(SELECT count(*) FROM finance.cash_bank_refund_bindings WHERE status='active');");
  const [receipts,refunds]=count.trim().split(',').map(Number);assert.ok(receipts>0&&refunds>0,'synthetic legacy active bindings present');
  const before=await snapshot();
  const u=new URL(process.env.MIGRATOR_DATABASE_URL);assert.ok(['localhost','127.0.0.1'].includes(u.hostname));u.pathname=`/${target}`;
  await run('go',['run','./cmd/migrate'],{cwd:path.join(root,'backend'),env:{...process.env,DATABASE_URL:u.toString(),MIGRATIONS_DIR:path.join(root,'migrations')}});
  assert.equal((await sql('SELECT max(version) FROM platform.schema_migrations;')).trim(),'79');assert.deepEqual(await snapshot(),before,'upgrade preserves populated legacy data exactly');
  const verified=await sql(`SELECT count(*) FROM finance.cash_bank_receipt_bindings b JOIN finance.cash_bank_accounts cb ON cb.id=b.account_id JOIN finance.accounts ca ON ca.id=cb.coa_account_id WHERE b.status='active' AND NOT finance.cash_bank_receipt_source_valid(b.facility_id,b.settlement_id,ca.code); SELECT count(*) FROM finance.cash_bank_refund_bindings b JOIN finance.cash_bank_accounts cb ON cb.id=b.account_id JOIN finance.accounts ca ON ca.id=cb.coa_account_id WHERE b.status='active' AND NOT finance.cash_bank_refund_source_valid(b.facility_id,b.settlement_id,ca.code);`);
  assert.deepEqual(verified.trim().split('\n'),['0','0'],'legacy active source bindings remain valid under migration 79');
  console.log('PASS 78→79 preserves populated legacy bindings and helper validation');
} finally {if(created){await sql(`SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname='${target}' AND pid<>pg_backend_pid(); DROP DATABASE "${target}";`,'postgres');}}
