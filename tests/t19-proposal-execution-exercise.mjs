import { removeLegacyIdentity } from "./t19-legacy-identity-fixture.mjs";
import assert from 'node:assert/strict';
import path from 'node:path';
import {spawn} from 'node:child_process';

// This fixture exists only in the disposable T19 test database.
export async function exerciseProposalExecution({call,item,request,expect,sql,maker,clinician,facility,pass,root,origin,email,password,makerSecret,access,writeFile,unlink,delay,key,period,entry_unreversed_id,entry_ui_id,roleSessions,foreign,command,env,dbURL,executionFixtures}) {
  const base='finance/reversal-proposals', fm=roleSessions.maker.session, fr=roleSessions.reviewer.session, fv=roleSessions.viewer.session;
  const create=async (entry,target=period)=>{
    let p=await item('POST',base,fm,{entry_id:entry,period_id:target.id,accounting_date:target.date,reason:'Synthetic approved execution proposal',evidence_ref:'SYN-EXECUTION-TEST',idempotency_key:key()},201);
    p=await item('POST',`${base}/${p.id}/submit`,fm,{version:p.version});
    return item('POST',`${base}/${p.id}/approve`,fr,{version:p.version});
  };
  const executed=await create(entry_unreversed_id), pending=await create(entry_ui_id), cancelled=await create(executionFixtures.cancelEntry,executionFixtures.cancelPeriod), reopenRace=await create(executionFixtures.reopenEntry,executionFixtures.reopenPeriod), periodRace=await create(executionFixtures.periodRaceEntry,executionFixtures.periodRacePeriod), retireRace=await create(executionFixtures.retireEntry);
  assert.equal((await sql('SELECT max(version) FROM platform.schema_migrations;')).trim(),'72');
  const snapshot=()=>sql(`SELECT jsonb_build_object('p',(SELECT jsonb_agg(to_jsonb(t) ORDER BY id) FROM finance.reversal_proposals t),'e',(SELECT jsonb_agg(to_jsonb(t) ORDER BY id) FROM finance.native_ledger_entries t),'b',(SELECT jsonb_agg(to_jsonb(t) ORDER BY id) FROM finance.gl_owner_bindings t),'r',(SELECT jsonb_agg(to_jsonb(t) ORDER BY id) FROM finance.native_ledger_reversals t),'q',(SELECT jsonb_agg(to_jsonb(t) ORDER BY request_key) FROM finance.native_reversal_requests t))::text;`);
  const before=await snapshot();
  await removeLegacyIdentity(sql);
  await command('go',['run','./cmd/migrate'],{commandEnv:{...env,DATABASE_URL:dbURL(process.env.MIGRATOR_DATABASE_URL)},cwd:path.join(root,'backend')});
  assert.equal((await sql('SELECT count(*) FROM platform.schema_migrations WHERE version=73;')).trim(),'1');
  assert.equal(await snapshot(),before,'migration 72→73 preserves populated proposals, entries, bindings and reversals');
  assert.equal((await sql('SELECT count(*) FROM finance.reversal_proposal_executions;')).trim(),'0');
  pass('migration 72 to 73 preserves populated proposal and ledger');
  const targetPeriod=await item('GET',`finance/periods/${executionFixtures.cancelPeriod.id}`,fr);
  await call('POST',`finance/periods/${targetPeriod.id}/cancel`,fr,{version:targetPeriod.version,reason:'Synthetic cancelled target period'});
  const route=id=>`${base}/${id}/execution`;
  assert.equal((await call('GET',route(executed.id),fv)).item,null);
  await call('GET',route(executed.id),clinician,undefined,403);
  await call('GET',route(executed.id),foreign,undefined,404);
  expect(await request('GET',route(executed.id)),401,'anonymous execution');
  const noWriter=await request('POST',`${base}/${pending.id}/execute`,{session:fr,body:{version:pending.version}});
  assert.ok([404,405].includes(noWriter.response.status),'no public execution route must exist');
  const envTest={...env,TEST_DATABASE_URL:dbURL(process.env.MIGRATOR_DATABASE_URL),ALURAYA_SYNTHETIC_RUNTIME_DSN:dbURL(process.env.DATABASE_URL),ALURAYA_EXECUTION_TEST:'1',ALURAYA_EXECUTION_FIXTURE:JSON.stringify({facility,actor:maker.user.id,reviewer:fr.user.id,clinician:clinician.user.id,proposal:executed, pending,cancelled,reopenRace,periodRace,retireRace,foreignFacility:foreign.user.facility_id})};
  const args=['test','-tags','aluraya_testfixture','./internal/modules/finance','-run','^TestReversalProposalExecutionIntegration$','-count=1','-v'];
  await new Promise((resolve,reject)=>{const child=spawn('go',args,{cwd:path.join(root,'backend'),env:envTest,stdio:['ignore','pipe','pipe']});let output='';child.stdout.on('data',v=>output=(output+v).slice(-40000));child.stderr.on('data',v=>output=(output+v).slice(-40000));child.once('error',reject);child.once('close',code=>code===0?(console.log(output),resolve()):reject(Error('Synthetic coordinator test failed:\n'+output)));});
  const receipt=(await call('GET',route(executed.id),fv)).item;
  assert.equal(receipt.proposal_id,executed.id); assert.equal(receipt.executed_by,maker.user.id); assert.ok(receipt.reversal_id && receipt.executed_at);
  assert.equal((await call('GET',route(pending.id),fv)).item,null);
  await sql(`CREATE FUNCTION audit.synthetic_block_execution_read() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.action='finance.reversal_proposal.execution.read' THEN RAISE EXCEPTION 'synthetic audit unavailable'; END IF; RETURN NEW; END $$; CREATE TRIGGER synthetic_block_execution_read BEFORE INSERT ON audit.events FOR EACH ROW EXECUTE FUNCTION audit.synthetic_block_execution_read();`);
  try {const result=await request('GET',route(executed.id),{session:fv}); expect(result,503,'execution read audit failure');assert.equal(result.value.item,undefined);} finally {await sql('DROP TRIGGER synthetic_block_execution_read ON audit.events; DROP FUNCTION audit.synthetic_block_execution_read();');}
  pass('execution reads isolate facilities and fail closed when audit fails');
  if(process.argv.includes('--proposal-execution-ui')) {
    const file=path.join(root,'work/t19-proposal-execution-ui-fixture.json'),done=path.join(root,'work/t19-proposal-execution-ui-done');
    await unlink(done).catch(()=>{});
    const roleInfo=r=>({email:roleSessions[r].email,totp_secret:roleSessions[r].secret});
    await delay(30000-(Date.now()%30000)+500);
    await writeFile(file,JSON.stringify({origin,password,maker:roleInfo('maker'),reviewer:roleInfo('reviewer'),viewer:roleInfo('viewer'),admin:{email:email('maker'),totp_secret:makerSecret},pending:{id:pending.id,entry_id:entry_ui_id},executed:{id:executed.id,entry_id:entry_unreversed_id,reversal_id:receipt.reversal_id}}),{mode:0o600,flag:'wx'});
    try {console.log(`PROPOSAL_EXECUTION_UI_READY ${origin}`);const deadline=Date.now()+15*60000;let complete=false;while(Date.now()<deadline){try{await access(done);complete=true;break;}catch{}await delay(1000);}if(!complete)throw Error('Synthetic execution UI handoff timed out');}
    finally {await unlink(file).catch(()=>{});await unlink(done).catch(()=>{});}
  }
  // Only after the browser handoff: retirement is irreversible in this
  // disposable fixture and must never affect a user's facility.
  const accountID=(await sql(`SELECT lines->0->>'account_id' FROM finance.native_ledger_entries WHERE id='${entry_ui_id}'::uuid;`)).trim();
  assert.match(accountID,/^[0-9a-f-]{36}$/);
  envTest.ALURAYA_RETIRE_ACCOUNT_ID=accountID;
  await new Promise((resolve,reject)=>{const child=spawn('go',['test','-tags','aluraya_testfixture','./internal/modules/finance','-run','^TestReversalProposalExecutionAccountRace$','-count=1','-v'],{cwd:path.join(root,'backend'),env:envTest,stdio:['ignore','pipe','pipe']});let output='';child.stdout.on('data',v=>output=(output+v).slice(-20000));child.stderr.on('data',v=>output=(output+v).slice(-20000));child.once('error',reject);child.once('close',code=>code===0?(console.log(output),resolve()):reject(Error('Synthetic account race failed:\n'+output)));});
  await new Promise((resolve,reject)=>{const child=spawn('go',['test','-tags','aluraya_testfixture','./internal/modules/finance','-run','^TestReversalProposalExecutionRetiredAccount$','-count=1','-v'],{cwd:path.join(root,'backend'),env:envTest,stdio:['ignore','pipe','pipe']});let output='';child.stdout.on('data',v=>output=(output+v).slice(-20000));child.stderr.on('data',v=>output=(output+v).slice(-20000));child.once('error',reject);child.once('close',code=>code===0?(console.log(output),resolve()):reject(Error('Synthetic retired-account guard failed:\n'+output)));});
  pass('retired account blocks execution without a reversal');
}
