import assert from 'node:assert/strict';
import {randomUUID} from 'node:crypto';
import {access,unlink,writeFile} from 'node:fs/promises';
import path from 'node:path';

// Runs inside the T11 isolated scenario. All source payments and receipts are
// produced by the real Billing owner before testing the Finance binding.
export async function exerciseCashBinding({call,item,request,expect,sql,maker,checker,clinician,facility,unitID,email,login,enroll,password,origin,receiptIntent,cash,deposit,key,pass,root,delay,makerSecret,checkerSecret,ui}) {
  const base='finance/cash-bank-accounts';
  let coa=await item('POST','finance/accounts',maker,{code:cash.cash_account,name:'Synthetic binding cash COA',category:'asset',normal_balance:'debit'},201);
  coa=await item('POST',`finance/accounts/${coa.id}/submit`,maker,{version:coa.version});
  coa=await item('POST',`finance/accounts/${coa.id}/approve`,checker,{version:coa.version});
  async function activeAccount(code,coaID=coa.id){
    let v=await item('POST',base,maker,{code,name:'Synthetic binding account',kind:'cash',coa_account_id:coaID,bank_name:'',account_last4:'',opening_amount:'0',opening_date:'2026-01-01',opening_evidence:'Synthetic starting evidence',request_key:key()},201);
    v=await item('POST',`${base}/${v.id}/submit`,maker,{version:v.version});
    return item('POST',`${base}/${v.id}/approve`,checker,{version:v.version});
  }
  const a=await activeAccount('SYN_BIND_A'),b=await activeAccount('SYN_BIND_B');
  const route=(account,si=receiptIntent.id)=>`${base}/${account.id}/receipts/${si}/bind`;
  const body={request_key:key(),evidence_ref:'Synthetic attribution evidence'};
  expect(await request('GET',`${base}/${a.id}/receipts`),401,'anonymous binding list');
  await call('GET',`${base}/${a.id}/receipts`,clinician,undefined,403);
  await call('POST',route(a),clinician,body,403);
  expect(await request('POST',route(a),{session:maker,csrf:'bad',body}),403,'binding CSRF');
  await call('POST','admin/users',maker,{email:email('binding-no-mfa'),name:'Synthetic Binding No MFA',password,role:'finance_maker',facility_id:facility,unit_id:unitID},201);
  const noMfa=await login(email('binding-no-mfa'));
  await call('GET',`${base}/${a.id}/receipts`,noMfa,undefined,403);
  const before=(await call('GET',`${base}/${a.id}/receipts`,maker)).items;
  assert.ok(before.some(x=>x.settlement_id===receiptIntent.id && !x.binding_id));
  pass('binding permission MFA CSRF and confirmed source list');
  const race=await Promise.all([request('POST',route(a),{session:maker,body}),request('POST',route(a),{session:maker,body})]);
  assert.deepEqual(race.map(x=>x.response.status).sort(),[200,201]);
  let binding=race[0].value.item; assert.equal(binding.id,race[1].value.item.id);
  await call('POST',route(a),maker,{...body,evidence_ref:'Changed same key evidence'},409);
  await call('POST',route(b),maker,{request_key:key(),evidence_ref:'Other account evidence'},409);
  await call('POST',`${base}/${a.id}/bindings/${binding.id}/cancel`,maker,{version:binding.version,reason:'Synthetic duplicate attribution'},403);
  pass('same request replay, distinct account conflict and independent cancel');
  const foreignFacility=randomUUID(),foreignID=randomUUID();
  await sql(`INSERT INTO iam.users(id,email,name,password_hash,role,facility_id,unit_id,active) SELECT '${foreignID}'::uuid,'${email('binding-foreign')}','Synthetic Foreign',password_hash,'admin','${foreignFacility}'::uuid,'${randomUUID()}'::uuid,true FROM iam.users WHERE id='${maker.user.id}'::uuid;`);
  const foreign=await login(email('binding-foreign'));await enroll(foreign);
  await call('GET',`${base}/${a.id}/receipts`,foreign,undefined,404);
  await call('POST',route(a),foreign,{request_key:key(),evidence_ref:'Foreign source evidence'},404);
  let other=await item('POST','finance/accounts',maker,{code:'SYN_BIND_OTHER',name:'Other Synthetic Cash COA',category:'asset',normal_balance:'debit'},201);
  other=await item('POST',`finance/accounts/${other.id}/submit`,maker,{version:other.version});
  other=await item('POST',`finance/accounts/${other.id}/approve`,checker,{version:other.version});
  const different=await activeAccount('SYN_BIND_DIFFERENT',other.id);
  await call('POST',route(different),maker,{request_key:key(),evidence_ref:'Mismatched COA evidence'},409);
  const depositIntent=(await call('GET',`finance/settlements?payment_id=${deposit.item.id}`,maker)).items.find(x=>x.kind==='deposit_receipt');assert.ok(depositIntent);
  const depositApply=(await call('GET',`finance/settlements?payment_id=${deposit.item.id}`,maker)).items.find(x=>x.kind==='deposit_apply');assert.ok(depositApply);
  await call('POST',route(a,depositApply.id),maker,{request_key:key(),evidence_ref:'Unsupported application evidence'},409);
  let guardBypassed=false;
  try {await sql(`SET ROLE aluraya_runtime; INSERT INTO finance.cash_bank_receipt_bindings(id,facility_id,account_id,settlement_id,status,version,evidence_ref,created_by,created_at) VALUES ('${randomUUID()}'::uuid,'${facility}'::uuid,'${a.id}'::uuid,'${depositApply.id}'::uuid,'active',1,'Unsupported application evidence','${maker.user.id}'::uuid,now());`);guardBypassed=true;} catch {}
  assert.equal(guardBypassed,false,'runtime SQL must reject deposit application source');
  pass('facility isolation and mismatched COA rejected');
  await sql("CREATE FUNCTION audit.synthetic_block_binding_cancel() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.action='finance.cash_bank_receipt.cancelled' THEN RAISE EXCEPTION 'synthetic audit unavailable'; END IF; RETURN NEW; END $$; CREATE TRIGGER synthetic_block_binding_cancel BEFORE INSERT ON audit.events FOR EACH ROW EXECUTE FUNCTION audit.synthetic_block_binding_cancel();");
  try {await call('POST',`${base}/${a.id}/bindings/${binding.id}/cancel`,checker,{version:binding.version,reason:'Synthetic failed audit reason'},503);} finally {await sql('DROP TRIGGER synthetic_block_binding_cancel ON audit.events; DROP FUNCTION audit.synthetic_block_binding_cancel();');}
  assert.equal((await call('GET',`${base}/${a.id}/bindings`,maker)).items.find(x=>x.id===binding.id).status,'active');
  binding=await item('POST',`${base}/${a.id}/bindings/${binding.id}/cancel`,checker,{version:binding.version,reason:'Synthetic duplicate attribution'});
  assert.equal(binding.status,'cancelled');
  await call('POST',`${base}/${a.id}/bindings/${binding.id}/cancel`,checker,{version:1,reason:'Synthetic duplicate attribution'},409);
  await sql("CREATE FUNCTION audit.synthetic_block_binding_create() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.action='finance.cash_bank_receipt.bound' THEN RAISE EXCEPTION 'synthetic audit unavailable'; END IF; RETURN NEW; END $$; CREATE TRIGGER synthetic_block_binding_create BEFORE INSERT ON audit.events FOR EACH ROW EXECUTE FUNCTION audit.synthetic_block_binding_create();");
  try {await call('POST',route(b),maker,{request_key:key(),evidence_ref:'Synthetic audit failure evidence'},503);} finally {await sql('DROP TRIGGER synthetic_block_binding_create ON audit.events; DROP FUNCTION audit.synthetic_block_binding_create();');}
  assert.equal((await sql(`SELECT count(*) FROM finance.cash_bank_receipt_bindings WHERE settlement_id='${receiptIntent.id}'::uuid AND status='active';`)).trim(),'0');
  const competitors=await Promise.all([request('POST',route(a),{session:maker,body:{request_key:key(),evidence_ref:'Synthetic competing account A'}}),request('POST',route(b),{session:maker,body:{request_key:key(),evidence_ref:'Synthetic competing account B'}})]);
  assert.deepEqual(competitors.map(x=>x.response.status).sort(),[201,409]);
  const rebound=competitors.find(x=>x.response.status===201).value.item;
  assert.equal(rebound.status,'active');
  pass('audit failure rollback, independent cancellation and reattribution');
  if(ui){
    // Leave a free source for interactive browser use.
    await item('POST',`${base}/${rebound.account_id}/bindings/${rebound.id}/cancel`,checker,{version:rebound.version,reason:'Release synthetic browser fixture'});
    const fixture=path.join(root,'work/t19-cash-binding-ui-fixture.json'),done=path.join(root,'work/t19-cash-binding-ui-done');
    try{await unlink(done);}catch{}
    await writeFile(fixture,JSON.stringify({origin,email:email('maker'),password,totp_secret:makerSecret,reviewer_email:email('checker'),reviewer_totp_secret:checkerSecret,account_id:a.id,settlement_id:receiptIntent.id}),{mode:0o600,flag:'wx'});
    console.log('CASH_BINDING_UI_READY');
    try {const deadline=Date.now()+15*60000;let completed=false;while(Date.now()<deadline){try{await access(done);completed=true;break;}catch{}await delay(1000);}if(!completed)throw Error('Cash binding UI fixture timed out');} finally {try{await unlink(fixture);}catch{}try{await unlink(done);}catch{}}
  }
}

export async function exerciseCashBindingRefund({call,maker,receiptIntent,pass}) {
  const records=(await call('GET','finance/cash-bank-accounts',maker)).items;
  const account=records.find(x=>x.code==='SYN_BIND_A'); assert.ok(account);
  const source=(await call('GET',`finance/cash-bank-accounts/${account.id}/receipts`,maker)).items.find(x=>x.settlement_id===receiptIntent.id);
  assert.ok(source?.refund_exists, 'cash refund must flag original receipt source');
  pass('cash refund is flagged without automatically reducing a balance');
}
