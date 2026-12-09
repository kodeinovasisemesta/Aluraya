import assert from 'node:assert/strict';
import { randomUUID } from 'node:crypto';
import { access, unlink, writeFile } from 'node:fs/promises';
import path from 'node:path';

// Runs against real Billing sources in the isolated T11 database only.
export async function exerciseCashCoverage({call,item,request,expect,sql,maker,checker,clinician,facility,email,login,enroll,password,origin,cashPayment,cashRefundResult,appliedDepositRefund,receiptIntent,deposit,key,pass,root,delay,makerSecret,checkerSecret,ui}) {
  const base='finance/cash-bank-accounts';
  const accounts=(await call('GET',base,maker)).items;
  const a=accounts.find(x=>x.code==='SYN_BIND_A'), b=accounts.find(x=>x.code==='SYN_BIND_B');
  assert.ok(a&&b&&a.coa_account_id===b.coa_account_id);
  const source=(await call('GET',`finance/settlements?payment_id=${cashPayment.id}`,maker)).items.find(x=>x.kind==='refund'&&x.source_id===cashRefundResult.id); assert.ok(source);
  const dateTime=(await sql(`SELECT to_char(occurred_at AT TIME ZONE 'Asia/Jakarta','YYYY-MM-DD')||'|'||to_char(occurred_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"') FROM finance.settlement_intents WHERE id='${source.id}'::uuid;`)).trim().split('|');
  let c=await item('POST',base,maker,{code:'SYN_COVERAGE_C',name:'Synthetic coverage cash',kind:'cash',coa_account_id:a.coa_account_id,bank_name:'',account_last4:'',opening_amount:'0',opening_date:dateTime[0],opening_evidence:'Synthetic starting evidence for coverage',request_key:key()},201);
  c=await item('POST',`${base}/${c.id}/submit`,maker,{version:c.version});c=await item('POST',`${base}/${c.id}/approve`,checker,{version:c.version});
  const route=`${base}/${c.id}/coverage`;
  expect(await request('GET',route),401,'coverage anonymous');await call('GET',route,clinician,undefined,403);
  const noMfa=await login(email('binding-no-mfa'));await call('GET',route,noMfa,undefined,403);
  const foreignFacility=randomUUID(),foreignID=randomUUID();await sql(`INSERT INTO iam.users(id,email,name,password_hash,role,facility_id,unit_id,active) SELECT '${foreignID}'::uuid,'${email('coverage-foreign')}','Synthetic Foreign',password_hash,'admin','${foreignFacility}'::uuid,'${randomUUID()}'::uuid,true FROM iam.users WHERE id='${maker.user.id}'::uuid;`);
  const foreign=await login(email('coverage-foreign'));await enroll(foreign);await call('GET',route,foreign,undefined,404);
  await call('GET',`${route}?limit=0`,maker,undefined,422);
  pass('cash coverage access, MFA, invalid pagination and facility isolation');
  let raw=await call('GET',`${route}?limit=100`,maker);assert.equal(raw.cutoff,null);assert.ok(Number.isFinite(Date.parse(raw.checked_at)));assert.equal(raw.coa_status,'active');assert.equal(raw.has_more,false);
  assert.ok(raw.items.some(x=>x.settlement_id===receiptIntent.id&&x.status==='linked_other'),'another cash account remains distinct');
  assert.ok(raw.items.some(x=>x.settlement_id===source.id&&x.status==='unlinked'),'unlinked refund appears');
  const depID=(await call('GET',`finance/settlements?payment_id=${deposit.item.id}`,maker)).items.find(x=>x.kind==='deposit_receipt')?.id;assert.ok(depID);
  assert.ok(raw.items.some(x=>x.settlement_id===depID&&x.status==='unlinked'),'cash deposit appears unlinked');
  const depRefund=(await call('GET',`finance/settlements?payment_id=${appliedDepositRefund.payment_id}`,maker)).items.find(x=>x.source_id===appliedDepositRefund.id);assert.ok(depRefund);
  assert.ok(raw.items.some(x=>x.settlement_id===depRefund.id&&x.status==='unlinked'),'applied deposit refund appears unlinked');
  assert.ok(raw.items.every(x=>x.cutoff_relation==='unknown'||x.cutoff_relation===null),'no approved cutoff must be unknown');
  let cut=await item('POST',`${base}/${c.id}/cutoff`,maker,{cutoff_at:dateTime[1],evidence_ref:'Synthetic exact cutoff evidence',request_key:key()},201);
  cut=await item('POST',`${base}/${c.id}/cutoff/submit`,maker,{version:cut.version});
  cut=await item('POST',`${base}/${c.id}/cutoff/approve`,checker,{version:cut.version});
  let bind=await item('POST',`${base}/${c.id}/refunds/${source.id}/bind`,maker,{request_key:key(),evidence_ref:'Synthetic coverage refund attribution'},201);
  raw=await call('GET',`${route}?limit=100`,maker);assert.equal(raw.cutoff.id,cut.id);
  const exact=raw.items.find(x=>x.settlement_id===source.id);assert.equal(exact.status,'linked_this');assert.equal(exact.cutoff_relation,'at_or_after');
  assert.ok(raw.items.some(x=>x.status==='linked_other'));
  const before=raw.items.filter(x=>x.cutoff_relation==='before');assert.ok(before.length>0,'older source classified before cutoff');
  const filtered=await call('GET',`${route}?limit=1&status=linked_this&cutoff_relation=at_or_after`,maker);
  assert.deepEqual(filtered.summary,raw.summary,'summary must cover entire scope regardless of filters');
  assert.equal(filtered.items.length,1);assert.equal(filtered.items[0].status,'linked_this');assert.equal(filtered.items[0].cutoff_relation,'at_or_after');
  pass('coverage distinguishes shared COA cash, unsupported sources, exact cutoff and filtered summary');
  // Add inconsistent sources without altering any existing source, then remove only our fixture rows.
  await sql(`DO $$ DECLARE x finance.settlement_intents%ROWTYPE; i integer; BEGIN SELECT * INTO x FROM finance.settlement_intents WHERE id='${source.id}'::uuid; FOR i IN 1..25 LOOP x.id=gen_random_uuid(); x.source_id=gen_random_uuid(); x.source_key='coverage_test_only_'||i; INSERT INTO finance.settlement_intents SELECT (x).*; END LOOP; END $$;`);
  try {
    const first=await call('GET',`${route}?status=source_inconsistent&limit=10&offset=0`,maker),second=await call('GET',`${route}?status=source_inconsistent&limit=10&offset=10`,maker);
    assert.ok(first.summary.source_inconsistent>=25);assert.equal(first.items.length,10);assert.equal(second.items.length,10);assert.equal(first.offset,0);assert.equal(second.offset,10);assert.equal(first.has_more,true);assert.equal(second.has_more,true);assert.ok(Number.isFinite(Date.parse(first.checked_at)));
    assert.ok(first.items.every(x=>x.status==='source_inconsistent'));assert.ok(second.items.every(x=>x.status==='source_inconsistent'));
    assert.equal(new Set([...first.items,...second.items].map(x=>x.settlement_id)).size,20);
    pass('coverage detects inconsistent Billing sources and pagination across full summary');
  } finally {await sql("DELETE FROM finance.settlement_intents WHERE source_key LIKE 'coverage_test_only_%';");}
  await sql("CREATE FUNCTION audit.synthetic_block_cash_coverage() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.action='finance.cash_bank_coverage.read' THEN RAISE EXCEPTION 'synthetic audit unavailable'; END IF; RETURN NEW; END $$; CREATE TRIGGER synthetic_block_cash_coverage BEFORE INSERT ON audit.events FOR EACH ROW EXECUTE FUNCTION audit.synthetic_block_cash_coverage();");
  try{await call('GET',route,maker,undefined,503);}finally{await sql('DROP TRIGGER synthetic_block_cash_coverage ON audit.events; DROP FUNCTION audit.synthetic_block_cash_coverage();');}
  await sql("CREATE FUNCTION audit.synthetic_hold_cash_coverage() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.action='finance.cash_bank_coverage.read' THEN PERFORM pg_advisory_xact_lock(91234909); END IF; RETURN NEW; END $$; CREATE TRIGGER synthetic_hold_cash_coverage BEFORE INSERT ON audit.events FOR EACH ROW EXECUTE FUNCTION audit.synthetic_hold_cash_coverage();");
  const hold=sql('SELECT pg_advisory_lock(91234909); SELECT pg_sleep(8); SELECT pg_advisory_unlock(91234909);');
  try {
    await delay(350);const pending=request('GET',`${route}?limit=100`,{session:maker});
    let blocked=false;for(let i=0;i<60;i++){if(Number((await sql("SELECT count(*) FROM pg_stat_activity WHERE datname=current_database() AND wait_event='advisory';")).trim())>0){blocked=true;break;}await delay(50);}assert.ok(blocked,'coverage waits on audit after snapshot');
    bind=await item('POST',`${base}/${c.id}/refund-bindings/${bind.id}/cancel`,checker,{version:bind.version,reason:'Synthetic coverage snapshot cancellation'});
    const previous=expect(await pending,200,'coverage prior snapshot');assert.equal(previous.items.find(x=>x.settlement_id===source.id)?.status,'linked_this');
    const current=await call('GET',`${route}?limit=100`,maker);assert.equal(current.items.find(x=>x.settlement_id===source.id)?.status,'unlinked');
    pass('coverage audit failure is closed and snapshot remains consistent during cancellation');
  } finally {await hold;await sql('DROP TRIGGER synthetic_hold_cash_coverage ON audit.events; DROP FUNCTION audit.synthetic_hold_cash_coverage();');}
  if(ui){
    await sql(`DO $$ DECLARE x finance.settlement_intents%ROWTYPE; BEGIN SELECT * INTO x FROM finance.settlement_intents WHERE id='${source.id}'::uuid; x.id=gen_random_uuid(); x.source_id=gen_random_uuid(); x.source_key='coverage_ui_inconsistent'; INSERT INTO finance.settlement_intents SELECT (x).*; END $$;`);
    const fixture=path.join(root,'work/t19-cash-coverage-ui-fixture.json'),done=path.join(root,'work/t19-cash-coverage-ui-done');try{await unlink(done);}catch{}
    await writeFile(fixture,JSON.stringify({origin,email:email('maker'),password,totp_secret:makerSecret,reviewer_email:email('checker'),reviewer_totp_secret:checkerSecret,account_id:c.id,settlement_id:source.id}),{mode:0o600,flag:'wx'});
    console.log('CASH_COVERAGE_UI_READY');
    try{const deadline=Date.now()+12*60000;let complete=false;while(Date.now()<deadline){try{await access(done);complete=true;break;}catch{}await delay(1000);}if(!complete)throw Error('Cash coverage browser fixture timed out');}finally{try{await unlink(fixture);}catch{}try{await unlink(done);}catch{}}
  }
}
