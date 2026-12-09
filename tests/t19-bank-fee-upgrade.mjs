import assert from 'node:assert/strict';
import {randomBytes} from 'node:crypto';
import {readFile} from 'node:fs/promises';
import {spawn} from 'node:child_process';
import path from 'node:path';
const root=process.cwd(),source=process.argv[2],groupID=process.argv[3];
assert.match(source??'',/^aluraya_t11_[0-9]+_[a-f0-9]+_test$/);assert.match(groupID??'',/^[a-f0-9-]{36}$/i);
const target=`aluraya_t19_fee_upgrade_${Date.now()}_${randomBytes(4).toString('hex')}_test`;
function run(program,args,{env=process.env,input='',cwd=root}={}) {return new Promise((ok,bad)=>{const p=spawn(program,args,{cwd,env,stdio:['pipe','pipe','pipe']});let out='',err='';p.stdout.on('data',d=>out+=d);p.stderr.on('data',d=>err=(err+d).slice(-5000));p.once('error',bad);p.once('close',code=>code===0?ok(out):bad(Error(`${program} failed (${code}): ${err}`)));p.stdin.end(input);});}
const sql=(query,db=target)=>run('docker',['exec','-i','aluraya-db-1','psql','-U','postgres','-d',db,'-At','-v','ON_ERROR_STOP=1'],{input:query});
async function clone(){return new Promise((ok,bad)=>{const d=spawn('docker',['exec','aluraya-db-1','pg_dump','-U','postgres','-d',source],{stdio:['ignore','pipe','pipe']});const p=spawn('docker',['exec','-i','aluraya-db-1','psql','-U','postgres','-d',target,'-v','ON_ERROR_STOP=1'],{stdio:['pipe','ignore','pipe']});let err='';d.stderr.on('data',v=>err=(err+v).slice(-4000));p.stderr.on('data',v=>err=(err+v).slice(-4000));d.stdout.pipe(p.stdin);let dc,pc;const finish=()=>{if(dc===undefined||pc===undefined)return;dc===0&&pc===0?ok():bad(Error(`synthetic dump/restore failed: ${err}`));};d.once('error',bad);p.once('error',bad);d.once('close',c=>{dc=c;finish();});p.once('close',c=>{pc=c;finish();});});}
let created=false;
try {
 await sql(`CREATE DATABASE "${target}";`,'postgres');created=true;await clone();
 assert.equal((await sql('SELECT max(version) FROM platform.schema_migrations;')).trim(),'84');
 const m83=await readFile(path.join(root,'migrations/000083_bank_statement_groups.up.sql'),'utf8');
 const restore=['bank_statement_group_valid','bank_statement_group_guard','bank_statement_group_deferred','bank_statement_group_member_deferred'].map(name=>{const re=new RegExp(`CREATE FUNCTION finance\\.${name}\\([^]*?\\$\\$;`);const match=m83.match(re);assert.ok(match,`missing original function ${name}`);return match[0].replace('CREATE FUNCTION','CREATE OR REPLACE FUNCTION');}).join('\n');
 await sql(`BEGIN; ${restore}\n DROP FUNCTION finance.bank_statement_group_structural_valid(uuid); ALTER TABLE finance.bank_statement_groups DROP COLUMN fee_amount CASCADE, DROP COLUMN fee_account_id CASCADE, DROP COLUMN fee_account_code CASCADE, DROP COLUMN fee_evidence_ref CASCADE; DELETE FROM platform.schema_migrations WHERE version=84; COMMIT;`);
 const tables=['finance.accounts','finance.cash_bank_accounts','finance.cash_bank_receipt_bindings','finance.cash_bank_refund_bindings','finance.cash_bank_cutoffs','finance.bank_statement_lines','finance.bank_statement_groups','finance.bank_statement_group_members','finance.bank_statement_group_history','finance.bank_statement_group_requests','finance.bank_binding_claims','finance.settlement_intents','revenue.billing_payments','revenue.billing_refunds','iam.users'];
 const snap=async(after=false)=>Promise.all(tables.map(t=>{const row=t==='finance.bank_statement_groups'&&after?"to_jsonb(x)-'fee_amount'-'fee_account_id'-'fee_account_code'-'fee_evidence_ref'":"to_jsonb(x)";return sql(`SELECT count(*)::text||':'||md5(COALESCE(string_agg((${row})::text,'' ORDER BY (${row})::text),'')) FROM ${t} x;`);}));
 assert.equal((await sql(`SELECT count(*) FROM finance.bank_statement_groups WHERE id='${groupID}'::uuid AND status='approved';`)).trim(),'1');
 const before=await snap();const u=new URL(process.env.MIGRATOR_DATABASE_URL);assert.ok(['localhost','127.0.0.1'].includes(u.hostname));u.pathname=`/${target}`;
 await run('go',['run','./cmd/migrate'],{cwd:path.join(root,'backend'),env:{...process.env,DATABASE_URL:u.toString(),MIGRATIONS_DIR:path.join(root,'migrations')}});
 assert.equal((await sql('SELECT max(version) FROM platform.schema_migrations;')).trim(),'84');assert.deepEqual(await snap(true),before);
 assert.equal((await sql(`SELECT fee_amount::text||':'||coalesce(fee_account_id::text,'')||':'||fee_account_code||':'||fee_evidence_ref FROM finance.bank_statement_groups WHERE id='${groupID}'::uuid;`)).trim(),'0.0000:::');
 assert.equal((await sql(`SELECT finance.bank_statement_group_valid('${groupID}'::uuid);`)).trim(),'t');
 console.log('PASS reconstructed 83→84 preserves existing active no-fee group, claims, request and historical records');
} finally {if(created)await sql(`SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname='${target}' AND pid<>pg_backend_pid(); DROP DATABASE "${target}";`,'postgres');}
