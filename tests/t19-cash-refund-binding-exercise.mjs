import assert from 'node:assert/strict';
import {randomUUID} from 'node:crypto';
import {access,unlink,writeFile} from 'node:fs/promises';
import path from 'node:path';

// Real confirmed invoice refunds created by the isolated T11 Billing scenario.
export async function exerciseCashRefundBinding({call,item,request,expect,sql,maker,checker,clinician,facility,email,login,enroll,cashPayment,cashRefundResult,appliedDepositRefund,key,pass,root,delay,makerSecret,checkerSecret,password,origin,ui,cutoffReview}) {
  const base='finance/cash-bank-accounts';
  const accounts=(await call('GET',base,maker)).items;
  const a=accounts.find(x=>x.code==='SYN_BIND_A'), b=accounts.find(x=>x.code==='SYN_BIND_B'), different=accounts.find(x=>x.code==='SYN_BIND_DIFFERENT');
  assert.ok(a&&b&&different);
  const intents=(await call('GET',`finance/settlements?payment_id=${cashPayment.id}`,maker)).items;
  const source=intents.find(x=>x.source_id===cashRefundResult.id && x.kind==='refund');assert.ok(source);
  const depositIntents=(await call('GET',`finance/settlements?payment_id=${appliedDepositRefund.payment_id}`,maker)).items;
  const depositSource=depositIntents.find(x=>x.source_id===appliedDepositRefund.id);assert.ok(depositSource);
  const route=(account,si=source.id)=>`${base}/${account.id}/refunds/${si}/bind`;
  const body={request_key:key(),evidence_ref:'Synthetic refund attribution evidence'};
  expect(await request('GET',`${base}/${a.id}/refunds`),401,'anonymous refund list');
  await call('GET',`${base}/${a.id}/refunds`,clinician,undefined,403);
  await call('POST',route(a),clinician,body,403);
  expect(await request('POST',route(a),{session:maker,csrf:'bad',body}),403,'refund binding CSRF');
  const noMfa=await login(email('binding-no-mfa')); await call('GET',`${base}/${a.id}/refunds`,noMfa,undefined,403);
  const initial=(await call('GET',`${base}/${a.id}/refunds`,maker)).items;
  assert.ok(initial.some(x=>x.settlement_id===source.id && x.refund_id===cashRefundResult.id && !x.binding_id));
  assert.ok(initial.some(x=>x.settlement_id===depositSource.id), "applied deposit refund is eligible");
  pass('refund binding requires permission MFA and CSRF; lists confirmed invoice refund');
  const foreignID=randomUUID(),foreignFacility=randomUUID();
  await sql(`INSERT INTO iam.users(id,email,name,password_hash,role,facility_id,unit_id,active) SELECT '${foreignID}'::uuid,'${email('refund-binding-foreign')}','Synthetic Foreign',password_hash,'admin','${foreignFacility}'::uuid,'${randomUUID()}'::uuid,true FROM iam.users WHERE id='${maker.user.id}'::uuid;`);
  const foreign=await login(email('refund-binding-foreign'));await enroll(foreign);await call('GET',`${base}/${a.id}/refunds`,foreign,undefined,404);
  await call('POST',route(a),foreign,{request_key:key(),evidence_ref:'Foreign refund evidence'},404);
  await call('POST',route(different),maker,{request_key:key(),evidence_ref:'Wrong refund COA evidence'},409);
  const originalReceipt=intents.find(x=>x.kind==='cash_receipt');assert.ok(originalReceipt);
  await call('POST',route(a,originalReceipt.id),maker,{request_key:key(),evidence_ref:'Receipt is not refund evidence'},409);
  let bypass=false;try {await sql(`SET ROLE aluraya_runtime; INSERT INTO finance.cash_bank_refund_bindings(id,facility_id,account_id,settlement_id,status,version,evidence_ref,created_by,created_at) VALUES ('${randomUUID()}'::uuid,'${facility}'::uuid,'${a.id}'::uuid,'${originalReceipt.id}'::uuid,'active',1,'Receipt is not refund evidence','${maker.user.id}'::uuid,now());`);bypass=true;}catch{}
  assert.equal(bypass,false,'database must reject receipt as refund');
  pass('refund facility, COA and wrong-source guards');
  const simultaneous=await Promise.all([request('POST',route(a),{session:maker,body}),request('POST',route(a),{session:maker,body})]);
  assert.deepEqual(simultaneous.map(x=>x.response.status).sort(),[200,201]);
  let binding=simultaneous[0].value.item;assert.equal(binding.id,simultaneous[1].value.item.id);
  await call('POST',route(a),maker,{...body,evidence_ref:'Changed same key evidence'},409);
  await call('POST',route(b),maker,{request_key:key(),evidence_ref:'Other refund account evidence'},409);
  await call('POST',`${base}/${a.id}/refund-bindings/${binding.id}/cancel`,maker,{version:binding.version,reason:'Synthetic refund wrong cash'},403);
  pass('refund duplicate replay, same source conflict and independent reviewer');
  await sql("CREATE FUNCTION audit.synthetic_block_refund_cancel() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.action='finance.cash_bank_refund.cancelled' THEN RAISE EXCEPTION 'synthetic audit unavailable'; END IF; RETURN NEW; END $$; CREATE TRIGGER synthetic_block_refund_cancel BEFORE INSERT ON audit.events FOR EACH ROW EXECUTE FUNCTION audit.synthetic_block_refund_cancel();");
  try {await call('POST',`${base}/${a.id}/refund-bindings/${binding.id}/cancel`,checker,{version:binding.version,reason:'Synthetic failed refund audit'},503);} finally {await sql('DROP TRIGGER synthetic_block_refund_cancel ON audit.events; DROP FUNCTION audit.synthetic_block_refund_cancel();');}
  assert.equal((await call('GET',`${base}/${a.id}/refund-bindings`,maker)).items.find(x=>x.id===binding.id).status,'active');
  binding=await item('POST',`${base}/${a.id}/refund-bindings/${binding.id}/cancel`,checker,{version:binding.version,reason:'Synthetic refund wrong cash'});
  assert.equal(binding.status,'cancelled');
  await call('POST',`${base}/${a.id}/refund-bindings/${binding.id}/cancel`,checker,{version:1,reason:'Synthetic refund wrong cash'},409);
  await sql("CREATE FUNCTION audit.synthetic_block_refund_create() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.action='finance.cash_bank_refund.bound' THEN RAISE EXCEPTION 'synthetic audit unavailable'; END IF; RETURN NEW; END $$; CREATE TRIGGER synthetic_block_refund_create BEFORE INSERT ON audit.events FOR EACH ROW EXECUTE FUNCTION audit.synthetic_block_refund_create();");
  try {await call('POST',route(a),maker,{request_key:key(),evidence_ref:'Synthetic refund audit evidence'},503);} finally {await sql('DROP TRIGGER synthetic_block_refund_create ON audit.events; DROP FUNCTION audit.synthetic_block_refund_create();');}
  assert.equal((await sql(`SELECT count(*) FROM finance.cash_bank_refund_bindings WHERE settlement_id='${source.id}'::uuid AND status='active';`)).trim(),'0');
  const competitors=await Promise.all([request('POST',route(a),{session:maker,body:{request_key:key(),evidence_ref:'Synthetic refund account A'}}),request('POST',route(b),{session:maker,body:{request_key:key(),evidence_ref:'Synthetic refund account B'}})]);
  assert.deepEqual(competitors.map(x=>x.response.status).sort(),[201,409]);
  let rebound=competitors.find(x=>x.response.status===201).value.item; assert.equal(rebound.status,'active');
  pass('refund audit rollback, cancellation and competing cash accounts');
  const receiptRow=(await call('GET',`${base}/${a.id}/receipts`,maker)).items.find(x=>x.payment_id===cashPayment.id);
  assert.ok(receiptRow?.binding_account_id); const target=receiptRow.binding_account_id===a.id?a:b;
  if(rebound.account_id!==target.id){
    await item('POST',`${base}/${rebound.account_id}/refund-bindings/${rebound.id}/cancel`,checker,{version:rebound.version,reason:'Align synthetic activity fixture'});
    rebound=await item('POST',route(target),maker,{request_key:key(),evidence_ref:'Synthetic activity attribution'},201);
  }
  await call('GET',`${base}/${target.id}/activity`,clinician,undefined,403);
  await call('GET',`${base}/${target.id}/activity`,foreign,undefined,404);
  const page1=await call('GET',`${base}/${target.id}/activity?limit=1&offset=0`,maker);
  const page2=await call('GET',`${base}/${target.id}/activity?limit=1&offset=1`,maker);
  assert.equal(page1.items.length,1);assert.equal(page2.items.length,1);
  assert.deepEqual(new Set([page1.items[0].kind,page2.items[0].kind]),new Set(['cash_receipt','refund']));
  assert.ok(Date.parse(page1.items[0].occurred_at)>=Date.parse(page2.items[0].occurred_at));
  assert.equal(page1.items[0].kind,'refund');assert.equal(page1.items[0].settlement_id,source.id);
  assert.equal(page2.items[0].payment_id,cashPayment.id);
  await sql("CREATE FUNCTION audit.synthetic_block_cash_activity() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.action='finance.cash_bank_activity.list' THEN RAISE EXCEPTION 'synthetic audit unavailable'; END IF; RETURN NEW; END $$; CREATE TRIGGER synthetic_block_cash_activity BEFORE INSERT ON audit.events FOR EACH ROW EXECUTE FUNCTION audit.synthetic_block_cash_activity();");
  try {await call('GET',`${base}/${target.id}/activity`,maker,undefined,503);} finally {await sql('DROP TRIGGER synthetic_block_cash_activity ON audit.events; DROP FUNCTION audit.synthetic_block_cash_activity();');}
  // Pause audit after the activity SELECT, then cancel in another transaction.
  // The first response must retain its repeatable-read snapshot; a later read sees the cancel.
  await sql("CREATE FUNCTION audit.synthetic_hold_cash_activity() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.action='finance.cash_bank_activity.list' THEN PERFORM pg_advisory_xact_lock(91234567); END IF; RETURN NEW; END $$; CREATE TRIGGER synthetic_hold_cash_activity BEFORE INSERT ON audit.events FOR EACH ROW EXECUTE FUNCTION audit.synthetic_hold_cash_activity();");
  const hold=sql('SELECT pg_advisory_lock(91234567); SELECT pg_sleep(8); SELECT pg_advisory_unlock(91234567);');
  let pending;
  try {
    await delay(350); pending=request('GET',`${base}/${target.id}/activity`,{session:maker});
    let blocked=false;for(let i=0;i<60;i++){if(Number((await sql("SELECT count(*) FROM pg_stat_activity WHERE datname=current_database() AND wait_event='advisory';")).trim())>0){blocked=true;break;}await delay(50);}
    assert.ok(blocked,'activity audit must wait after the snapshot read');
    await item('POST',`${base}/${target.id}/refund-bindings/${rebound.id}/cancel`,checker,{version:rebound.version,reason:'Verify cancellation from activity'});
    const earlier=expect(await pending,200,'activity prior snapshot');
    assert.ok(earlier.items.some(x=>x.binding_id===rebound.id),'snapshot must retain pre-cancel binding');
  } finally {await hold;await sql('DROP TRIGGER synthetic_hold_cash_activity ON audit.events; DROP FUNCTION audit.synthetic_hold_cash_activity();');}
  const afterCancel=(await call('GET',`${base}/${target.id}/activity`,maker)).items;
  assert.equal(afterCancel.length,1);assert.equal(afterCancel[0].kind,'cash_receipt');
  assert.ok((await call('GET',`${base}/${target.id}/refund-bindings`,maker)).items.some(x=>x.id===rebound.id && x.status==='cancelled'));
  pass('combined partial activity pagination, ordering, access, audit failure and cancellation');
  if(cutoffReview){const {exerciseCutoffActivity}=await import('./t19-cash-cutoff-activity-exercise.mjs');await exerciseCutoffActivity({call,item,sql,maker,checker,source,coaID:a.coa_account_id,key,pass,request,expect,delay});}
  if(ui){
    const fixture=path.join(root,'work/t19-cash-refund-binding-ui-fixture.json'),done=path.join(root,'work/t19-cash-refund-binding-ui-done');
    try{await unlink(done);}catch{}
    await writeFile(fixture,JSON.stringify({origin,email:email('maker'),password,totp_secret:makerSecret,reviewer_email:email('checker'),reviewer_totp_secret:checkerSecret,account_id:a.id,settlement_id:source.id}),{mode:0o600,flag:'wx'});
    console.log('CASH_REFUND_BINDING_UI_READY');
    try {const deadline=Date.now()+12*60000;let completed=false;while(Date.now()<deadline){try{await access(done);completed=true;break;}catch{}await delay(1000);}if(!completed)throw Error('Cash refund binding UI fixture timed out');} finally {try{await unlink(fixture);}catch{}try{await unlink(done);}catch{}}
  }
}

export async function exerciseCashRefundFromDigital({call,item,maker,checker,digital,cashFromDigital,key,pass}) {
  const base='finance/cash-bank-accounts';
  const account=(await call('GET',base,maker)).items.find(x=>x.code==='SYN_BIND_A'); assert.ok(account);
  const intents=(await call('GET',`finance/settlements?payment_id=${digital.id}`,maker)).items;
  const source=intents.find(x=>x.kind==='refund'&&x.source_id===cashFromDigital.id&&x.method==='cash'); assert.ok(source);
  const rows=(await call('GET',`${base}/${account.id}/refunds`,maker)).items;
  assert.ok(rows.some(x=>x.settlement_id===source.id),'cash refund from digital invoice payment must appear');
  const binding=await item('POST',`${base}/${account.id}/refunds/${source.id}/bind`,maker,{request_key:key(),evidence_ref:'Synthetic cash refund from digital'},201);
  await item('POST',`${base}/${account.id}/refund-bindings/${binding.id}/cancel`,checker,{version:binding.version,reason:'Synthetic test cleanup reason'});
  pass('confirmed cash refund from digital invoice payment binds to cash without bank assumption');
}
