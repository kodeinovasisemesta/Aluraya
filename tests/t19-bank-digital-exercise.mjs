import assert from 'node:assert/strict';
import { randomUUID } from 'node:crypto';
import { access, unlink, writeFile } from 'node:fs/promises';
import path from 'node:path';

export async function setupBankDigital({call,item,maker,checker,key}) {
  const base='finance/cash-bank-accounts';
  async function activeCoa(code){let row=await item('POST','finance/accounts',maker,{code,name:'Synthetic bank asset account',category:'asset',normal_balance:'debit'},201);row=await item('POST',`finance/accounts/${row.id}/submit`,maker,{version:row.version});return item('POST',`finance/accounts/${row.id}/approve`,checker,{version:row.version});}
  const coa=await activeCoa('SYN_BANK'),other=await activeCoa('SYN_BANK_OTHER');
  async function account(code,coaID){let row=await item('POST',base,maker,{code,name:'Synthetic bank account',kind:'bank',coa_account_id:coaID,bank_name:'Synthetic bank',account_last4:'1234',opening_amount:'0',opening_date:'2026-01-01',opening_evidence:'Synthetic opening bank evidence',request_key:key()},201);row=await item('POST',`${base}/${row.id}/submit`,maker,{version:row.version});return item('POST',`${base}/${row.id}/approve`,checker,{version:row.version});}
  return {a:await account('SYN_DIGITAL_A',coa.id),b:await account('SYN_DIGITAL_B',coa.id),different:await account('SYN_DIGITAL_OTHER',other.id)};
}

// T11 creates receipt through signed gateway callback and refund via signed lookup.
export async function exerciseBankDigital({call,item,request,expect,sql,maker,checker,clinician,facility,unitID,email,login,enroll,password,origin,digital,digitalRefund,digitalDeposit,digitalDepositRefund,allocatedDigitalRefund,digitalFixture,key,pass,root,delay,makerSecret,checkerSecret,ui}) {
  const base='finance/cash-bank-accounts',{a,b,different}=digitalFixture;
  const intents=(await call('GET',`finance/settlements?payment_id=${digital.id}`,maker)).items;
  const receipt=intents.find(x=>x.kind==='digital_receipt'),refund=intents.find(x=>x.kind==='refund'&&x.source_id===digitalRefund.id);
  assert.ok(receipt&&refund,'confirmed Billing receipt and refund must each have settlement');
  assert.equal(receipt.method,'digital');assert.equal(refund.method,'digital');assert.equal(receipt.verified_provider,'synthetic-v1');
  const depositIntents=(await call('GET',`finance/settlements?payment_id=${digitalDeposit.id}`,maker)).items;
  const dep=depositIntents.find(x=>x.kind==='deposit_receipt'), depRefund=depositIntents.find(x=>x.kind==='deposit_refund'&&x.source_id===digitalDepositRefund.id), allocatedRefund=depositIntents.find(x=>x.kind==='refund'&&x.source_id===allocatedDigitalRefund.id), application=depositIntents.find(x=>x.kind==='deposit_apply');
  assert.ok(dep&&depRefund&&allocatedRefund&&application,'confirmed digital deposit, allocation and both refunds must have settlement');
  assert.equal(dep.method,'digital');assert.equal(depRefund.method,'digital');assert.equal(dep.invoice_id,null);assert.equal(depRefund.invoice_id,null);
  const snapshots=async()=>Promise.all(['finance.native_ledger_entries','finance.journals','finance.settlement_intents','revenue.billing_payments','revenue.billing_refunds'].map(t=>sql(`SELECT count(*)::text||':'||md5(COALESCE(string_agg(to_jsonb(x)::text,'' ORDER BY id),'')) FROM ${t} x;`)));
  const before=await snapshots(),rr=(account,source=receipt.id)=>`${base}/${account.id}/receipts/${source}/bind`,rf=(account,source=refund.id)=>`${base}/${account.id}/refunds/${source}/bind`;
  expect(await request('GET',`${base}/${a.id}/receipts`),401,'anonymous digital receipt list');
  await call('GET',`${base}/${a.id}/receipts`,clinician,undefined,403);
  expect(await request('POST',rr(a),{session:maker,csrf:'bad',body:{request_key:key(),evidence_ref:'Synthetic digital evidence'}}),403,'digital CSRF');
  await call('POST','admin/users',maker,{email:email('bank-digital-no-mfa'),name:'Synthetic Bank No MFA',password,role:'finance_maker',facility_id:facility,unit_id:unitID},201);
  const noMfa=await login(email('bank-digital-no-mfa'));await call('GET',`${base}/${a.id}/receipts`,noMfa,undefined,403);
  const foreignID=randomUUID(), foreignFacility=randomUUID();
  await sql(`INSERT INTO iam.users(id,email,name,password_hash,role,facility_id,unit_id,active) SELECT '${foreignID}'::uuid,'${email('bank-digital-foreign')}','Synthetic Foreign',password_hash,'admin','${foreignFacility}'::uuid,'${randomUUID()}'::uuid,true FROM iam.users WHERE id='${maker.user.id}'::uuid;`);
  const foreign=await login(email('bank-digital-foreign'));await enroll(foreign);
  await call('POST',rr(a),foreign,{request_key:key(),evidence_ref:'Synthetic foreign evidence'},404);
  await call('POST',rr(different),maker,{request_key:key(),evidence_ref:'Synthetic wrong COA evidence'},409);
  await call('POST',rf(different),maker,{request_key:key(),evidence_ref:'Synthetic wrong COA evidence'},409);
  const listed=(await call('GET',`${base}/${a.id}/receipts?limit=100`,maker)).items;
  assert.ok(listed.some(x=>x.settlement_id===receipt.id&&x.kind==='digital_receipt'));
  assert.ok((await call('GET',`${base}/${a.id}/refunds?limit=100`,maker)).items.some(x=>x.settlement_id===refund.id));
  pass('digital provider-confirmed Billing sources, access and matching COA');
  await sql("CREATE FUNCTION audit.synthetic_block_bank_receipt() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.action='finance.cash_bank_receipt.bound' THEN RAISE EXCEPTION 'synthetic audit unavailable'; END IF; RETURN NEW; END $$; CREATE TRIGGER synthetic_block_bank_receipt BEFORE INSERT ON audit.events FOR EACH ROW EXECUTE FUNCTION audit.synthetic_block_bank_receipt();");
  try{await call('POST',rr(a),maker,{request_key:key(),evidence_ref:'Synthetic bank audit failure'},503);}finally{await sql('DROP TRIGGER synthetic_block_bank_receipt ON audit.events; DROP FUNCTION audit.synthetic_block_bank_receipt();');}
  assert.equal((await sql(`SELECT count(*) FROM finance.cash_bank_receipt_bindings WHERE settlement_id='${receipt.id}'::uuid AND status='active';`)).trim(),'0');
  // Synthetic corruption is confined to this temporary DB and immediately restored.
  await sql('ALTER TABLE revenue.billing_payments DISABLE TRIGGER billing_payment_guard;');
  try {
    for(const [field,bad] of [['provider_evidence',''],['provider','different_vendor'],['external_id','']]){
      const original=await sql(`SELECT ${field} FROM revenue.billing_payments WHERE id='${digital.id}'::uuid;`);
      assert.match(original,/^[A-Za-z0-9_.-]+\n?$/);const escaped=original.trim().replaceAll("'","''");
      await sql(`UPDATE revenue.billing_payments SET ${field}='${bad}' WHERE id='${digital.id}'::uuid;`);
      try{
        const badCoverage=await call('GET',`${base}/${a.id}/coverage?limit=100`,maker);
        assert.equal(badCoverage.items.find(x=>x.settlement_id===receipt.id)?.status,'source_inconsistent',`${field} mismatch flagged`);
        assert.ok(!(await call('GET',`${base}/${a.id}/receipts?limit=100`,maker)).items.some(x=>x.settlement_id===receipt.id));
        await call('POST',rr(a),maker,{request_key:key(),evidence_ref:'Synthetic invalid provider source'},409);
      }finally{await sql(`UPDATE revenue.billing_payments SET ${field}='${escaped}' WHERE id='${digital.id}'::uuid;`);}
    }
  } finally {await sql('ALTER TABLE revenue.billing_payments ENABLE TRIGGER billing_payment_guard;');}
  pass('missing provider evidence, mismatch and missing external ID fail closed');
  const body={request_key:key(),evidence_ref:'Synthetic bank receipt attribution'};
  const same=await Promise.all([request('POST',rr(a),{session:maker,body}),request('POST',rr(a),{session:maker,body})]);
  assert.deepEqual(same.map(x=>x.response.status).sort(),[200,201]);let rb=same[0].value.item;assert.equal(rb.id,same[1].value.item.id);
  await call('POST',rr(b),maker,{request_key:key(),evidence_ref:'Synthetic duplicate digital receipt'},409);
  await call('POST',`${base}/${a.id}/bindings/${rb.id}/cancel`,maker,{version:rb.version,reason:'Synthetic cancellation restriction'},403);
  await sql("CREATE FUNCTION audit.synthetic_block_bank_refund() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.action='finance.cash_bank_refund.bound' THEN RAISE EXCEPTION 'synthetic audit unavailable'; END IF; RETURN NEW; END $$; CREATE TRIGGER synthetic_block_bank_refund BEFORE INSERT ON audit.events FOR EACH ROW EXECUTE FUNCTION audit.synthetic_block_bank_refund();");
  try{await call('POST',rf(a),maker,{request_key:key(),evidence_ref:'Synthetic bank refund audit failure'},503);}finally{await sql('DROP TRIGGER synthetic_block_bank_refund ON audit.events; DROP FUNCTION audit.synthetic_block_bank_refund();');}
  assert.equal((await sql(`SELECT count(*) FROM finance.cash_bank_refund_bindings WHERE settlement_id='${refund.id}'::uuid AND status='active';`)).trim(),'0');
  await sql('ALTER TABLE revenue.billing_refunds DISABLE TRIGGER billing_refund_guard;');
  try {
    for(const field of ['provider_evidence','external_id']){
      const original=await sql(`SELECT ${field} FROM revenue.billing_refunds WHERE id='${digitalRefund.id}'::uuid;`);
      assert.match(original,/^[A-Za-z0-9_.-]+\n?$/);const escaped=original.trim().replaceAll("'","''");
      await sql(`UPDATE revenue.billing_refunds SET ${field}='' WHERE id='${digitalRefund.id}'::uuid;`);
      try{
        const badCoverage=await call('GET',`${base}/${a.id}/coverage?limit=100`,maker);
        assert.equal(badCoverage.items.find(x=>x.settlement_id===refund.id)?.status,'source_inconsistent',`refund ${field} missing flagged`);
        assert.ok(!(await call('GET',`${base}/${a.id}/refunds?limit=100`,maker)).items.some(x=>x.settlement_id===refund.id));
        await call('POST',rf(a),maker,{request_key:key(),evidence_ref:'Synthetic invalid refund provider'},409);
      }finally{await sql(`UPDATE revenue.billing_refunds SET ${field}='${escaped}' WHERE id='${digitalRefund.id}'::uuid;`);}
    }
  } finally {await sql('ALTER TABLE revenue.billing_refunds ENABLE TRIGGER billing_refund_guard;');}
  pass('missing digital refund evidence or external ID fails closed');
  const refundBody={request_key:key(),evidence_ref:'Synthetic bank refund attribution'};
  const rfRace=await Promise.all([request('POST',rf(a),{session:maker,body:refundBody}),request('POST',rf(a),{session:maker,body:refundBody})]);
  assert.deepEqual(rfRace.map(x=>x.response.status).sort(),[200,201]);let fb=rfRace[0].value.item;assert.equal(fb.id,rfRace[1].value.item.id);
  await call('POST',rf(b),maker,{request_key:key(),evidence_ref:'Synthetic duplicate digital refund'},409);
  await call('POST',`${base}/${a.id}/refund-bindings/${fb.id}/cancel`,maker,{version:fb.version,reason:'Synthetic cancellation restriction'},403);
  pass('digital attribution replay, duplicate account and independent reviewer');
  const depRace=await Promise.all([request('POST',rr(a,dep.id),{session:maker,body:{request_key:key(),evidence_ref:'Synthetic deposit bank A'}}),request('POST',rr(b,dep.id),{session:maker,body:{request_key:key(),evidence_ref:'Synthetic deposit bank B'}})]);
  assert.deepEqual(depRace.map(x=>x.response.status).sort(),[201,409]);const depBinding=depRace.find(x=>x.response.status===201).value.item;
  const depRefundBinding=await item('POST',rf(a,depRefund.id),maker,{request_key:key(),evidence_ref:'Synthetic deposit refund bank'},201);
  assert.equal(depRefundBinding.status,'active');
  const allocatedBinding=await item('POST',rf(a,allocatedRefund.id),maker,{request_key:key(),evidence_ref:'Synthetic allocated deposit refund bank'},201);assert.equal(allocatedBinding.status,'active');
  pass('digital deposit and refund, audit rollback and concurrent distinct bank accounts');
  const activity=await call('GET',`${base}/${a.id}/activity?limit=100`,maker);
  assert.equal(activity.cutoff,null,'bank has no implicit cutoff');
  assert.ok(activity.items.some(x=>x.settlement_id===receipt.id&&x.kind==='digital_receipt'&&x.cutoff_relation===null));
  assert.ok(activity.items.some(x=>x.settlement_id===refund.id&&x.kind==='refund'&&x.cutoff_relation===null));
  assert.ok((await call('GET',`${base}/${depBinding.account_id}/activity?limit=100`,maker)).items.some(x=>x.settlement_id===dep.id&&x.kind==='deposit_receipt'));
  assert.ok(activity.items.some(x=>x.settlement_id===depRefund.id&&x.kind==='deposit_refund'));
  assert.ok(activity.items.some(x=>x.settlement_id===allocatedRefund.id&&x.kind==='refund'&&x.payment_kind==='deposit'));
  assert.ok(!activity.items.some(x=>x.settlement_id===application.id),'application does not become a second receipt');
  const coverage=await call('GET',`${base}/${a.id}/coverage?limit=100`,maker);
  assert.ok(coverage.items.some(x=>x.settlement_id===receipt.id&&x.status==='linked_this'));
  assert.ok(coverage.items.some(x=>x.settlement_id===refund.id&&x.status==='linked_this'));
  assert.deepEqual(await snapshots(),before,'binding must not alter ledger, billing, or settlement data');
  pass('digital activity, coverage and owner data unchanged');
  if(ui){
    await item('POST',`${base}/${a.id}/bindings/${rb.id}/cancel`,checker,{version:rb.version,reason:'Release digital receipt browser fixture'});
    await item('POST',`${base}/${a.id}/refund-bindings/${fb.id}/cancel`,checker,{version:fb.version,reason:'Release digital refund browser fixture'});
    const fixture=path.join(root,'work/t19-bank-digital-ui-fixture.json'),done=path.join(root,'work/t19-bank-digital-ui-done');try{await unlink(done);}catch{}
    await writeFile(fixture,JSON.stringify({origin,email:email('maker'),password,totp_secret:makerSecret,reviewer_email:email('checker'),reviewer_totp_secret:checkerSecret,account_id:a.id,account_code:a.code,receipt_settlement_id:receipt.id,refund_settlement_id:refund.id}),{mode:0o600,flag:'wx'});
    console.log('BANK_DIGITAL_UI_READY');
    try{const deadline=Date.now()+12*60000;let complete=false;while(Date.now()<deadline){try{await access(done);complete=true;break;}catch{}await delay(1000);}if(!complete)throw Error('bank digital browser fixture timed out');}finally{try{await unlink(fixture);}catch{}try{await unlink(done);}catch{}}
  }
}
