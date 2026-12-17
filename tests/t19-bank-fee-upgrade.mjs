import assert from 'node:assert/strict';
import {randomBytes} from 'node:crypto';
import {copyFile,mkdtemp,readdir,rm} from 'node:fs/promises';
import {tmpdir} from 'node:os';
import {spawn} from 'node:child_process';
import path from 'node:path';
const root=process.cwd(),source=process.argv[2],groupID=process.argv[3];
assert.match(source??'',/^aluraya_t11_[0-9]+_[a-f0-9]+_test$/);assert.match(groupID??'',/^[a-f0-9-]{36}$/i);
const target=`aluraya_t19_fee_upgrade_${Date.now()}_${randomBytes(4).toString('hex')}_test`;
function run(program,args,{env=process.env,input='',cwd=root}={}) {return new Promise((ok,bad)=>{const p=spawn(program,args,{cwd,env,stdio:['pipe','pipe','pipe']});let out='',err='';p.stdout.on('data',d=>out+=d);p.stderr.on('data',d=>err=(err+d).slice(-5000));p.once('error',bad);p.once('close',code=>code===0?ok(out):bad(Error(`${program} failed (${code}): ${err}`)));p.stdin.end(input);});}
const sql=(query,db=target)=>run('docker',['exec','-i','aluraya-db-1','psql','-U','postgres','-d',db,'-At','-v','ON_ERROR_STOP=1'],{input:query});
// Exercise the actual migration prefix against the T11 fixture, never roll back
// a current database or edit the migrator's checksum records.
const backfill=process.argv[4]==='--backfill';
const from=backfill?91:83,to=backfill?95:84;
const prefix=await mkdtemp(path.join(tmpdir(),'aluraya-fee-upgrade-'));
const directory=path.join(root,'migrations');
const tables=[
 'finance.accounts','finance.cash_bank_accounts','finance.cash_bank_receipt_bindings',
 'finance.cash_bank_refund_bindings','finance.cash_bank_cutoffs','finance.bank_statement_lines',
 'finance.bank_statement_groups','finance.bank_statement_group_members','finance.bank_statement_group_history',
 'finance.bank_statement_group_requests','finance.bank_binding_claims','finance.settlement_intents',
 'finance.cash_mappings','finance.mappings','revenue.billing_payments','revenue.billing_receipts',
 'revenue.billing_refunds','iam.users',
];
async function migrate(version){
 const u=new URL(process.env.MIGRATOR_DATABASE_URL);
 assert.ok(['localhost','127.0.0.1'].includes(u.hostname));
 u.pathname=`/${target}`;
 for(const file of await readdir(directory)){
  if(file.endsWith('.up.sql')&&Number(file.split('_')[0])<=version) await copyFile(path.join(directory,file),path.join(prefix,file));
 }
 await run('go',['run','./cmd/migrate'],{cwd:path.join(root,'backend'),env:{...process.env,DATABASE_URL:u.toString(),MIGRATIONS_DIR:prefix}});
 assert.equal(Number((await sql('SELECT max(version) FROM platform.schema_migrations;')).trim()),version);
}
// Copy only columns available at the old version. The subset restore skips
// triggers like pg_dump --disable-triggers, exclusively in the disposable DB.
async function restore(table){
 const columns=(await sql(`SELECT string_agg(quote_ident(attname),',' ORDER BY attnum)
   FROM pg_attribute WHERE attrelid='${table}'::regclass AND attnum>0 AND NOT attisdropped AND attgenerated='';`)).trim();
 const where=table==='finance.settlement_intents'?"WHERE kind<>'provider_fee'":'';
 const data=await sql(`COPY (SELECT ${columns} FROM ${table} ${where}) TO STDOUT;`,source);
 await sql(`BEGIN; SET LOCAL session_replication_role=replica; COPY ${table} (${columns}) FROM STDIN;\n${data}\\.\nCOMMIT;`);
}
const snapshot=()=>sql(tables.map(table=>{
 const row=table==='finance.bank_statement_groups'&&!backfill?"to_jsonb(x)-'fee_amount'-'fee_account_id'-'fee_account_code'-'fee_evidence_ref'":
   table==='revenue.billing_payments'?"to_jsonb(x)-'bank_transfer_id'":"to_jsonb(x)";
 const where=table==='finance.settlement_intents'?"WHERE kind<>'provider_fee'":'';
 return `SELECT '${table}:'||count(*)::text||':'||md5(coalesce(string_agg((${row})::text,'' ORDER BY (${row})::text),'')) FROM ${table} x ${where}`;
}).join(' UNION ALL ')+' ORDER BY 1;');
let created=false;
try {
 await sql(`CREATE DATABASE "${target}" OWNER aluraya_migrator;`,'postgres');
 created=true;
 await sql('CREATE SCHEMA platform AUTHORIZATION aluraya_migrator; ALTER DEFAULT PRIVILEGES FOR ROLE aluraya_migrator REVOKE EXECUTE ON FUNCTIONS FROM PUBLIC;');
 await migrate(from);
 for(const table of tables) await restore(table);
 assert.equal((await sql(`SELECT count(*) FROM finance.bank_statement_groups WHERE id='${groupID}' AND status='approved';`)).trim(),'1');
 const before=await snapshot();
 await migrate(to);
 assert.equal(await snapshot(),before);
 assert.equal((await sql(`SELECT finance.bank_statement_group_valid('${groupID}');`)).trim(),'t');
 if(backfill){
  assert.equal((await sql(`SELECT count(*) FROM finance.settlement_intents WHERE kind='provider_fee' AND source_id='${groupID}' AND amount=1.2500 AND status='native_pending' AND patient_id IS NULL AND cash_mapping_id IS NULL;`)).trim(),'1');
  assert.equal((await sql('SELECT count(*) FROM finance.journals;')).trim(),'0');
  console.log('PASS 91→95 adds one unposted fee to an approved legacy group');
 }else{
  assert.equal((await sql(`SELECT fee_amount::text||':'||coalesce(fee_account_id::text,'')||':'||fee_account_code||':'||fee_evidence_ref FROM finance.bank_statement_groups WHERE id='${groupID}';`)).trim(),'0.0000:::');
  console.log('PASS 83→84 preserves active no-fee group, claims and historical records');
 }
}finally{
 await rm(prefix,{recursive:true,force:true});
 if(created)await sql(`DROP DATABASE "${target}" WITH (FORCE);`,'postgres');
}
