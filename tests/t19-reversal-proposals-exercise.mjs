import assert from 'node:assert/strict';
import {randomUUID} from 'node:crypto';
import path from 'node:path';

// Synthetic fixtures only: no writes to the user's facility/database.
export async function exerciseReversalProposals({call,item,request,expect,sql,maker,checker,clinician,facility,pass,root,origin,email,password,makerSecret,access,writeFile,unlink,delay,login,enroll,key,date,entry_reversed_id,entry_unreversed_id,entry_ui_id,period,setProposalFixtureCreated,command,env,dbURL,executionFixtures}) {
  const base='finance/reversal-proposals';
  const roleSessions={};
  for(const [label,role] of [['maker','finance_maker'],['reviewer','finance_reviewer'],['viewer','finance_viewer']]) {
    const address=email('proposal-'+label);
    await call('POST','admin/users',maker,{email:address,name:`Synthetic Finance ${label}`,password,role,facility_id:facility,unit_id:maker.user.unit_id},201);
    const session=await login(address), secret=await enroll(session);
    roleSessions[label]={session,email:address,secret};
  }
  const fm=roleSessions.maker.session, fr=roleSessions.reviewer.session, fv=roleSessions.viewer.session;
  const payload={entry_id:entry_unreversed_id,period_id:period.id,accounting_date:period.date,reason:'Synthetic documented reversal proposal',evidence_ref:'SYN-PROPOSAL-EVIDENCE',idempotency_key:key()};
  const domain=()=>sql(`SELECT jsonb_build_object('entries',(SELECT jsonb_agg(to_jsonb(t) ORDER BY id) FROM finance.native_ledger_entries t),'bindings',(SELECT jsonb_agg(to_jsonb(t) ORDER BY id) FROM finance.gl_owner_bindings t),'reversals',(SELECT jsonb_agg(to_jsonb(t) ORDER BY id) FROM finance.native_ledger_reversals t),'journals',(SELECT jsonb_agg(to_jsonb(t) ORDER BY id) FROM finance.journals t),'sources',(SELECT jsonb_agg(to_jsonb(t) ORDER BY id) FROM finance.posting_intents t),'settlements',(SELECT jsonb_agg(to_jsonb(t) ORDER BY id) FROM finance.settlement_intents t))::text;`);
  const before=await domain();
  expect(await request('GET',base),401,'anonymous proposal');
  await call('GET',base,clinician,undefined,403);
  await call('POST',base,fv,payload,403);
  await call('POST',base,fr,payload,403);
  const bad={...payload,entry_id:randomUUID(),idempotency_key:key()};
  await call('POST',base,fm,bad,404);
  await call('POST',base,fm,{...payload,entry_id:entry_reversed_id,idempotency_key:key()},409);
  await call('POST',base,fm,{...payload,accounting_date:'invalid',idempotency_key:key()},422);
  await call('POST',base,fm,{...payload,reason:'short',idempotency_key:key()},422);
  const attempts=await Promise.all([request('POST',base,{session:fm,body:payload}),request('POST',base,{session:fm,body:payload})]);
  assert.deepEqual(attempts.map(x=>x.response.status).sort(),[200,201]);
  const first=attempts.map(x=>x.value.item); assert.equal(first[0].id,first[1].id); let proposal=first[0];
  assert.equal(proposal.status,'draft'); assert.equal(proposal.entry_id,entry_unreversed_id);
  await call('POST',base,fm,{...payload,reason:'Synthetic changed idempotency body'},409);
  await call('POST',base,fm,{...payload,idempotency_key:key()},409);
  const list=await call('GET',`${base}?entry_id=${entry_unreversed_id}`,fv); assert.ok(list.items.some(x=>x.id===proposal.id));
  await call('PATCH',`${base}/${proposal.id}`,fv,{version:proposal.version,reason:'Synthetic viewer may not edit'},403);
  await call('PATCH',`${base}/${proposal.id}`,fr,{version:proposal.version,reason:'Synthetic reviewer may not edit'},403);
  await call('PATCH',`${base}/${proposal.id}`,fm,{version:proposal.version+1,reason:'Synthetic stale version edit'},409);
  proposal=await item('PATCH',`${base}/${proposal.id}`,fm,{version:proposal.version,reason:'Synthetic updated reversal reason'});
  proposal=await item('POST',`${base}/${proposal.id}/submit`,fm,{version:proposal.version});
  await call('POST',`${base}/${proposal.id}/approve`,fm,{version:proposal.version},403);
  await call('POST',`${base}/${proposal.id}/return`,fv,{version:proposal.version,reason:'Synthetic viewer no review'},403);
  proposal=await item('POST',`${base}/${proposal.id}/return`,fr,{version:proposal.version,reason:'Synthetic return for correction'}); assert.equal(proposal.status,'draft');
  proposal=await item('PATCH',`${base}/${proposal.id}`,fm,{version:proposal.version,evidence_ref:'SYN-PROPOSAL-CORRECTED'});
  proposal=await item('POST',`${base}/${proposal.id}/submit`,fm,{version:proposal.version});
  const historyBeforeAudit=(await call('GET',`${base}/${proposal.id}/history`,fv)).items.length;
  await sql(`CREATE FUNCTION audit.synthetic_block_proposal_approve() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.action='finance.reversal_proposal.approve' THEN RAISE EXCEPTION 'synthetic audit unavailable'; END IF; RETURN NEW; END $$; CREATE TRIGGER synthetic_block_proposal_approve BEFORE INSERT ON audit.events FOR EACH ROW EXECUTE FUNCTION audit.synthetic_block_proposal_approve();`);
  try {await call('POST',`${base}/${proposal.id}/approve`,fr,{version:proposal.version},503);} finally {await sql('DROP TRIGGER synthetic_block_proposal_approve ON audit.events; DROP FUNCTION audit.synthetic_block_proposal_approve();');}
  const afterAudit=await item('GET',`${base}/${proposal.id}`,fv); assert.equal(afterAudit.status,'submitted'); assert.equal(afterAudit.version,proposal.version); assert.equal((await call('GET',`${base}/${proposal.id}/history`,fv)).items.length,historyBeforeAudit);
  const decisions=await Promise.all([request('POST',`${base}/${proposal.id}/approve`,{session:fr,body:{version:proposal.version}}),request('POST',`${base}/${proposal.id}/approve`,{session:fr,body:{version:proposal.version}})]);
  assert.deepEqual(decisions.map(x=>x.response.status).sort(),[200,409]); proposal=decisions.find(x=>x.response.status===200).value.item; assert.equal(proposal.status,'approved');
  assert.equal(await domain(),before,'review must not mutate entries, bindings, reversals, journals or source');
  const history=await call('GET',`${base}/${proposal.id}/history`,fv); for(const action of ['created','updated','submit','return','approve']) assert.ok(history.items.some(x=>x.action===action),`missing ${action}`);
  pass('proposal create/retry, role isolation, return/correct, independent concurrent review and no posting');
  await call('POST',`${base}/${proposal.id}/reopen`,fr,{version:proposal.version,reason:'Synthetic reviewer cannot reopen'},403);
  const stale=proposal.version;
  proposal=await item('POST',`${base}/${proposal.id}/reopen`,fm,{version:proposal.version,reason:'Synthetic proposal needs correction'}); assert.equal(proposal.status,'draft');
  await call('POST',`${base}/${proposal.id}/reopen`,fm,{version:stale,reason:'Synthetic stale reopen request'},409);
  proposal=await item('POST',`${base}/${proposal.id}/submit`,fm,{version:proposal.version});
  proposal=await item('POST',`${base}/${proposal.id}/approve`,fr,{version:proposal.version});
  proposal=await item('POST',`${base}/${proposal.id}/reopen`,fm,{version:proposal.version,reason:'Synthetic correction before cancellation'});
  proposal=await item('POST',`${base}/${proposal.id}/cancel`,fm,{version:proposal.version,reason:'Synthetic cancellation of proposal'}); assert.equal(proposal.status,'cancelled');
  const second=await item('POST',base,fm,{...payload,idempotency_key:key(),reason:'Synthetic second draft after cancel'},201);
  await call('POST',`${base}/${second.id}/cancel`,fm,{version:second.version,reason:'Synthetic second draft cancellation'});
  let self=await item('POST',base,maker,{...payload,idempotency_key:key(),reason:'Synthetic self review must fail'},201);
  self=await item('POST',`${base}/${self.id}/submit`,maker,{version:self.version});
  await call('POST',`${base}/${self.id}/approve`,maker,{version:self.version},403);
  self=await item('POST',`${base}/${self.id}/return`,checker,{version:self.version,reason:'Synthetic independent return'});
  await call('POST',`${base}/${self.id}/cancel`,maker,{version:self.version,reason:'Synthetic self review cleanup'});
  const competing=await Promise.all([request('POST',base,{session:fm,body:{...payload,idempotency_key:key()}}),request('POST',base,{session:fm,body:{...payload,idempotency_key:key()}})]);
  assert.deepEqual(competing.map(x=>x.response.status).sort(),[201,409]);
  const active=competing.find(x=>x.response.status===201).value.item;
  await call('POST',`${base}/${active.id}/cancel`,fm,{version:active.version,reason:'Synthetic concurrent draft cleanup'});
  let tampered=false; try{await sql(`SET ROLE aluraya_runtime; UPDATE finance.reversal_proposals SET entry_snapshot='{}'::jsonb,version=version+1 WHERE id='${second.id}'::uuid;`);tampered=true;}catch{}assert.equal(tampered,false,'snapshot identity cannot be rewritten');
  let wrongCreator=false;try{await sql(`SET ROLE aluraya_runtime; INSERT INTO finance.reversal_proposal_create_requests(facility_id,actor_id,request_key,payload_hash,proposal_id,created_at) VALUES('${facility}'::uuid,'${fr.user.id}'::uuid,'${randomUUID()}'::uuid,repeat('a',64),'${second.id}'::uuid,now());`);wrongCreator=true;}catch{}assert.equal(wrongCreator,false,'request actor must match original creator');
  const foreignFacility=randomUUID(),foreignUser=randomUUID();
  await sql(`INSERT INTO iam.users(id,email,name,password_hash,role,facility_id,unit_id,active) SELECT '${foreignUser}'::uuid,'${email('proposal-foreign')}','Synthetic proposal foreign admin',password_hash,'admin','${foreignFacility}'::uuid,'${randomUUID()}'::uuid,true FROM iam.users WHERE id='${maker.user.id}'::uuid;`);
  const foreign=await login(email('proposal-foreign')); await enroll(foreign);
  const foreignReviewerID=randomUUID();
  await sql(`INSERT INTO iam.users(id,email,name,password_hash,role,facility_id,unit_id,active) SELECT '${foreignReviewerID}'::uuid,'${email('proposal-foreign-reviewer')}','Synthetic proposal foreign reviewer',password_hash,'admin','${foreignFacility}'::uuid,'${randomUUID()}'::uuid,true FROM iam.users WHERE id='${maker.user.id}'::uuid;`);
  const foreignReviewer=await login(email('proposal-foreign-reviewer')); await enroll(foreignReviewer);
  let foreignOwner=await item('POST','finance/gl-owner',foreign,{mode:'native',reason:'Synthetic foreign native owner',evidence_ref:'SYN-FOREIGN'},201);
  foreignOwner=await item('POST','finance/gl-owner/submit',foreign,{version:foreignOwner.version});
  await item('POST','finance/gl-owner/approve',foreignReviewer,{version:foreignOwner.version});
  await call('GET',`${base}/${proposal.id}`,foreign,undefined,404);
  await call('POST',base,foreign,{...payload,idempotency_key:key()},404);
  let mutableHistory=false;try{await sql(`SET ROLE aluraya_runtime; UPDATE finance.reversal_proposal_history SET reason='tampered' WHERE proposal_id='${proposal.id}'::uuid;`);mutableHistory=true;}catch{}assert.equal(mutableHistory,false,'runtime cannot rewrite proposal history');
  pass('reopen/cancel lifecycle, unique active source, isolation and append-only history');
  const snapshot=()=>sql(`SELECT jsonb_build_object('proposals',(SELECT count(*) FROM finance.reversal_proposals),'history',(SELECT count(*) FROM finance.reversal_proposal_history),'requests',(SELECT count(*) FROM finance.reversal_proposal_create_requests))::text;`);
  const counts=await snapshot();
  await sql(`CREATE FUNCTION audit.synthetic_block_reversal_proposal() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.action='finance.reversal_proposal.created' THEN RAISE EXCEPTION 'synthetic audit unavailable'; END IF; RETURN NEW; END $$; CREATE TRIGGER synthetic_block_reversal_proposal BEFORE INSERT ON audit.events FOR EACH ROW EXECUTE FUNCTION audit.synthetic_block_reversal_proposal();`);
  try {await call('POST',base,fm,{...payload,idempotency_key:key(),reason:'Synthetic audit rollback proposal'},503);} finally {await sql('DROP TRIGGER synthetic_block_reversal_proposal ON audit.events; DROP FUNCTION audit.synthetic_block_reversal_proposal();');}
  assert.equal(await snapshot(),counts,'audit failure must roll back proposal, history and idempotency request');
  assert.equal(await domain(),before,'proposal actions must not create or edit financial records');
  pass('audit failure rolls back proposal and financial records remain unchanged');
  // A proposal does not bind the target period: cancellation may win, but an
  // approval after cancellation must fail until a valid period is selected.
  let racePeriod=await item('POST','finance/periods',maker,{code:'SYN_PROPOSAL_RACE',name:'Synthetic proposal race period',start_date:date(85),end_date:date(86)},201);
  racePeriod=await item('POST',`finance/periods/${racePeriod.id}/submit`,maker,{version:racePeriod.version});
  racePeriod=await item('POST',`finance/periods/${racePeriod.id}/approve`,checker,{version:racePeriod.version});
  let raceProposal=await item('POST',base,fm,{...payload,period_id:racePeriod.id,accounting_date:date(85),idempotency_key:key(),reason:'Synthetic proposal period race'},201);
  const raced=await Promise.all([request('POST',`finance/periods/${racePeriod.id}/cancel`,{session:fr,body:{version:racePeriod.version,reason:'Synthetic cancel target period'}}),request('POST',`${base}/${raceProposal.id}/submit`,{session:fm,body:{version:raceProposal.version}})]);
  assert.equal(raced[0].response.status,200); assert.ok([200,409].includes(raced[1].response.status));
  raceProposal=await item('GET',`${base}/${raceProposal.id}`,fv);
  if(raceProposal.status==='submitted') {await call('POST',`${base}/${raceProposal.id}/approve`,fr,{version:raceProposal.version},409); raceProposal=await item('POST',`${base}/${raceProposal.id}/return`,fr,{version:raceProposal.version,reason:'Synthetic cancelled period return'});}
  else await call('POST',`${base}/${raceProposal.id}/submit`,fm,{version:raceProposal.version},409);
  await call('POST',`${base}/${raceProposal.id}/cancel`,fm,{version:raceProposal.version,reason:'Synthetic cleanup cancelled period'});
  pass('target period cancellation and submission race revalidates approval');
  if(process.argv.includes('--proposal-execution')) {
    const {exerciseProposalExecution}=await import('./t19-proposal-execution-exercise.mjs');
    await exerciseProposalExecution({call,item,request,expect,sql,maker,clinician,facility,pass,root,origin,email,password,makerSecret,access,writeFile,unlink,delay,key,period,entry_unreversed_id,entry_ui_id,roleSessions,foreign,command,env,dbURL,executionFixtures});
    return;
  }
  if(process.argv.includes('--reversal-proposals-ui')) {
    const file=path.join(root,'work/t19-reversal-proposals-ui-fixture.json'), done=path.join(root,'work/t19-reversal-proposals-ui-done'); await unlink(done).catch(()=>{});
    const roleInfo=r=>({email:roleSessions[r].email,totp_secret:roleSessions[r].secret});
    // Enrollment consumes a TOTP step; hand off after its next boundary.
    await delay(30000 - (Date.now() % 30000) + 500);
    await writeFile(file,JSON.stringify({origin,password,maker:roleInfo('maker'),reviewer:roleInfo('reviewer'),viewer:roleInfo('viewer'),admin:{email:email('maker'),totp_secret:makerSecret},entry_id:entry_ui_id,entry_reversed_id,period_id:period.id,accounting_date:period.date}),{mode:0o600,flag:'wx'});
    setProposalFixtureCreated(true);
    try {console.log(`REVERSAL_PROPOSALS_UI_READY ${origin}`); const deadline=Date.now()+15*60000;let completed=false;while(Date.now()<deadline){try{await access(done);completed=true;break;}catch{}await delay(1000);}if(!completed)throw Error('Synthetic proposal UI handoff timed out');}
    finally {await unlink(file).catch(()=>{});await unlink(done).catch(()=>{});setProposalFixtureCreated(false);}
  }
  // Retire an actual account only after browser has finished: this database is
  // disposable, and no subsequent UI scenario depends on active accounts.
  let retiredProposal=await item('POST',base,fm,{...payload,idempotency_key:key(),reason:'Synthetic retired account proposal'},201);
  const accountID=(await sql(`SELECT lines->0->>'account_id' FROM finance.native_ledger_entries WHERE id='${entry_unreversed_id}'::uuid;`)).trim();
  assert.match(accountID,/^[0-9a-f-]{36}$/);
  const account=await item('GET',`finance/accounts/${accountID}`,fr);
  await call('POST',`finance/accounts/${accountID}/retire`,fr,{version:account.version,reason:'Synthetic retired account guard'});
  await call('POST',`${base}/${retiredProposal.id}/submit`,fm,{version:retiredProposal.version},409);
  await call('POST',`${base}/${retiredProposal.id}/cancel`,fm,{version:retiredProposal.version,reason:'Synthetic retired proposal cleanup'});
  pass('inactive account blocks proposal submission');

}
