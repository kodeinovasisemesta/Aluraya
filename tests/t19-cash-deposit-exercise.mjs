import assert from 'node:assert/strict';
import { randomUUID } from 'node:crypto';
import { access, unlink, writeFile } from 'node:fs/promises';
import path from 'node:path';

// Actual cash Billing deposit and independently executed refunds in the isolated T11 fixture.
export async function exerciseCashDeposit({call,item,request,expect,sql,maker,checker,clinician,facility,email,login,enroll,password,origin,deposit,appliedDepositRefund,secondAppliedDepositRefund,directDepositRefund,key,pass,root,delay,makerSecret,checkerSecret,ui}) {
  const base='finance/cash-bank-accounts';
  const accounts=(await call('GET',base,maker)).items;
  const a=accounts.find(x=>x.code==='SYN_BIND_A'),b=accounts.find(x=>x.code==='SYN_BIND_B'),different=accounts.find(x=>x.code==='SYN_BIND_DIFFERENT');
  assert.ok(a&&b&&different);
  const intents=(await call('GET',`finance/settlements?payment_id=${deposit.item.id}`,maker)).items;
  const receipt=intents.find(x=>x.kind==='deposit_receipt');
  const application=intents.find(x=>x.kind==='deposit_apply');
  const applied=intents.find(x=>x.kind==='refund'&&x.source_id===appliedDepositRefund.id);
  const secondApplied=intents.find(x=>x.kind==='refund'&&x.source_id===secondAppliedDepositRefund.id);
  const direct=intents.find(x=>x.kind==='deposit_refund'&&x.source_id===directDepositRefund.id);
  assert.ok(receipt&&application&&applied&&secondApplied&&direct,'real deposit, application and both refund types exist');
  assert.equal(receipt.amount,'50.0000');assert.equal(applied.amount,'2.0000');assert.equal(secondApplied.amount,'4.0000');assert.equal(direct.amount,'19.0000');
  assert.equal(receipt.invoice_id,null);assert.equal(direct.invoice_id,null);
  const snapshots=async()=>Promise.all(['finance.native_ledger_entries','finance.journals','finance.settlement_intents','revenue.billing_payments','revenue.billing_refunds'].map(t=>sql(`SELECT count(*)::text||':'||md5(COALESCE(string_agg(to_jsonb(x)::text,'' ORDER BY id),'')) FROM ${t} x;`)));
  const before=await snapshots();
  const rr=(account,source=receipt.id)=>`${base}/${account.id}/receipts/${source}/bind`;
  const rf=(account,source=direct.id)=>`${base}/${account.id}/refunds/${source}/bind`;
  const receiptRows=(await call('GET',`${base}/${a.id}/receipts?limit=100`,maker)).items;
  assert.ok(receiptRows.some(x=>x.settlement_id===receipt.id&&x.kind==='deposit_receipt'&&x.invoice_id===null));
  assert.ok(!receiptRows.some(x=>x.settlement_id===application.id),'deposit application must not create second cash receipt');
  const refundRows=(await call('GET',`${base}/${a.id}/refunds?limit=100`,maker)).items;
  assert.ok(refundRows.some(x=>x.settlement_id===direct.id&&x.kind==='deposit_refund'&&x.invoice_id===null));
  assert.ok(refundRows.some(x=>x.settlement_id===applied.id&&x.kind==='refund'&&x.payment_kind==='deposit'));
  assert.ok(refundRows.some(x=>x.settlement_id===secondApplied.id&&x.kind==='refund'&&x.payment_kind==='deposit'));
  expect(await request('POST',rr(a),{session:maker,csrf:'bad',body:{request_key:key(),evidence_ref:'Synthetic deposit test proof'}}),403,'CSRF deposit');
  await call('POST',rr(a),clinician,{request_key:key(),evidence_ref:'Synthetic deposit test proof'},403);
  await call('POST',rf(a),clinician,{request_key:key(),evidence_ref:'Synthetic deposit refund proof'},403);
  const noMfa=await login(email('binding-no-mfa'));await call('GET',`${base}/${a.id}/receipts`,noMfa,undefined,403);
  const foreignFacility=randomUUID(),foreignID=randomUUID();
  await sql(`INSERT INTO iam.users(id,email,name,password_hash,role,facility_id,unit_id,active) SELECT '${foreignID}'::uuid,'${email('deposit-binding-foreign')}','Synthetic Foreign',password_hash,'admin','${foreignFacility}'::uuid,'${randomUUID()}'::uuid,true FROM iam.users WHERE id='${maker.user.id}'::uuid;`);
  const foreign=await login(email('deposit-binding-foreign'));await enroll(foreign);
  await call('POST',rr(a),foreign,{request_key:key(),evidence_ref:'Synthetic cross facility proof'},404);
  await call('POST',rr(different),maker,{request_key:key(),evidence_ref:'Synthetic wrong account proof'},409);
  await call('POST',rf(different),maker,{request_key:key(),evidence_ref:'Synthetic wrong account proof'},409);
  await call('POST',rr(a,application.id),maker,{request_key:key(),evidence_ref:'Synthetic application proof'},409);
  let bypass=false;try {await sql(`SET ROLE aluraya_runtime; INSERT INTO finance.cash_bank_receipt_bindings(id,facility_id,account_id,settlement_id,status,version,evidence_ref,created_by,created_at) VALUES ('${randomUUID()}'::uuid,'${facility}'::uuid,'${a.id}'::uuid,'${application.id}'::uuid,'active',1,'Synthetic application proof','${maker.user.id}'::uuid,now());`);bypass=true;}catch{}
  assert.equal(bypass,false,'database rejects application as cash receipt');
  pass('deposit source, partial refunds, access and non-cash deposit application');
  const body={request_key:key(),evidence_ref:'Synthetic deposit attribution proof'};
  const same=await Promise.all([request('POST',rr(a),{session:maker,body}),request('POST',rr(a),{session:maker,body})]);
  assert.deepEqual(same.map(x=>x.response.status).sort(),[200,201]);let rb=same[0].value.item;assert.equal(rb.id,same[1].value.item.id);
  await call('POST',rr(a),maker,{...body,evidence_ref:'Synthetic altered attribution'},409);
  await call('POST',rr(b),maker,{request_key:key(),evidence_ref:'Synthetic duplicate account proof'},409);
  await call('POST',`${base}/${a.id}/bindings/${rb.id}/cancel`,maker,{version:rb.version,reason:'Synthetic wrong deposit account'},403);
  pass('deposit receipt idempotency and independent cancellation');
  await sql("CREATE FUNCTION audit.synthetic_block_deposit_cancel() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.action='finance.cash_bank_receipt.cancelled' THEN RAISE EXCEPTION 'synthetic audit unavailable'; END IF; RETURN NEW; END $$; CREATE TRIGGER synthetic_block_deposit_cancel BEFORE INSERT ON audit.events FOR EACH ROW EXECUTE FUNCTION audit.synthetic_block_deposit_cancel();");
  try{await call('POST',`${base}/${a.id}/bindings/${rb.id}/cancel`,checker,{version:rb.version,reason:'Synthetic rollback deposit cancel'},503);}finally{await sql('DROP TRIGGER synthetic_block_deposit_cancel ON audit.events; DROP FUNCTION audit.synthetic_block_deposit_cancel();');}
  assert.equal((await call('GET',`${base}/${a.id}/bindings`,maker)).items.find(x=>x.id===rb.id).status,'active');
  rb=await item('POST',`${base}/${a.id}/bindings/${rb.id}/cancel`,checker,{version:rb.version,reason:'Synthetic wrong deposit account'});
  await sql("CREATE FUNCTION audit.synthetic_block_deposit_bind() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.action='finance.cash_bank_receipt.bound' THEN RAISE EXCEPTION 'synthetic audit unavailable'; END IF; RETURN NEW; END $$; CREATE TRIGGER synthetic_block_deposit_bind BEFORE INSERT ON audit.events FOR EACH ROW EXECUTE FUNCTION audit.synthetic_block_deposit_bind();");
  try{await call('POST',rr(a),maker,{request_key:key(),evidence_ref:'Synthetic audit rollback proof'},503);}finally{await sql('DROP TRIGGER synthetic_block_deposit_bind ON audit.events; DROP FUNCTION audit.synthetic_block_deposit_bind();');}
  assert.equal((await sql(`SELECT count(*) FROM finance.cash_bank_receipt_bindings WHERE settlement_id='${receipt.id}'::uuid AND status='active';`)).trim(),'0');
  const competing=await Promise.all([request('POST',rr(a),{session:maker,body:{request_key:key(),evidence_ref:'Synthetic deposit account one'}}),request('POST',rr(b),{session:maker,body:{request_key:key(),evidence_ref:'Synthetic deposit account two'}})]);
  assert.deepEqual(competing.map(x=>x.response.status).sort(),[201,409]);rb=competing.find(x=>x.response.status===201).value.item;
  pass('deposit receipt audit rollback and concurrent distinct cash accounts');
  const directBody={request_key:key(),evidence_ref:'Synthetic direct deposit refund proof'};
  const directRace=await Promise.all([request('POST',rf(a),{session:maker,body:directBody}),request('POST',rf(a),{session:maker,body:directBody})]);
  assert.deepEqual(directRace.map(x=>x.response.status).sort(),[200,201]);let fb=directRace[0].value.item;assert.equal(fb.id,directRace[1].value.item.id);
  await call('POST',rf(b),maker,{request_key:key(),evidence_ref:'Synthetic duplicate refund proof'},409);
  await call('POST',`${base}/${a.id}/refund-bindings/${fb.id}/cancel`,maker,{version:fb.version,reason:'Synthetic cancel wrong refund'},403);
  await sql("CREATE FUNCTION audit.synthetic_block_deposit_refund_cancel() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.action='finance.cash_bank_refund.cancelled' THEN RAISE EXCEPTION 'synthetic audit unavailable'; END IF; RETURN NEW; END $$; CREATE TRIGGER synthetic_block_deposit_refund_cancel BEFORE INSERT ON audit.events FOR EACH ROW EXECUTE FUNCTION audit.synthetic_block_deposit_refund_cancel();");
  try{await call('POST',`${base}/${a.id}/refund-bindings/${fb.id}/cancel`,checker,{version:fb.version,reason:'Synthetic failed refund audit'},503);}finally{await sql('DROP TRIGGER synthetic_block_deposit_refund_cancel ON audit.events; DROP FUNCTION audit.synthetic_block_deposit_refund_cancel();');}
  assert.equal((await call('GET',`${base}/${a.id}/refund-bindings`,maker)).items.find(x=>x.id===fb.id).status,'active');
  fb=await item('POST',`${base}/${a.id}/refund-bindings/${fb.id}/cancel`,checker,{version:fb.version,reason:'Synthetic cancel wrong refund'});
  await sql("CREATE FUNCTION audit.synthetic_block_deposit_refund_bind() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.action='finance.cash_bank_refund.bound' THEN RAISE EXCEPTION 'synthetic audit unavailable'; END IF; RETURN NEW; END $$; CREATE TRIGGER synthetic_block_deposit_refund_bind BEFORE INSERT ON audit.events FOR EACH ROW EXECUTE FUNCTION audit.synthetic_block_deposit_refund_bind();");
  try{await call('POST',rf(a),maker,{request_key:key(),evidence_ref:'Synthetic refund audit failure'},503);}finally{await sql('DROP TRIGGER synthetic_block_deposit_refund_bind ON audit.events; DROP FUNCTION audit.synthetic_block_deposit_refund_bind();');}
  const refundRace=await Promise.all([request('POST',rf(a),{session:maker,body:{request_key:key(),evidence_ref:'Synthetic refund account one'}}),request('POST',rf(b),{session:maker,body:{request_key:key(),evidence_ref:'Synthetic refund account two'}})]);
  assert.deepEqual(refundRace.map(x=>x.response.status).sort(),[201,409]);fb=refundRace.find(x=>x.response.status===201).value.item;
  let ab=await item('POST',rf(a,applied.id),maker,{request_key:key(),evidence_ref:'Synthetic applied deposit refund'},201);assert.equal(ab.status,'active');
  await call('POST',rf(b,applied.id),maker,{request_key:key(),evidence_ref:'Synthetic applied refund duplicate'},409);
  const second=await item('POST',rf(b,secondApplied.id),maker,{request_key:key(),evidence_ref:'Synthetic second partial refund'},201);assert.equal(second.status,'active');
  pass('deposit refund idempotency, partial applied refund, audit rollback and concurrency');
  const activityA=(await call('GET',`${base}/${a.id}/activity?limit=100`,maker)).items;
  assert.ok(activityA.some(x=>x.settlement_id===applied.id&&x.kind==='refund'&&x.payment_kind==='deposit'));
  assert.ok(!activityA.some(x=>x.settlement_id===application.id));
  assert.ok((await call('GET',`${base}/${rb.account_id}/activity?limit=100`,maker)).items.some(x=>x.settlement_id===receipt.id&&x.kind==='deposit_receipt'));
  assert.ok((await call('GET',`${base}/${fb.account_id}/activity?limit=100`,maker)).items.some(x=>x.settlement_id===direct.id&&x.kind==='deposit_refund'));
  const coverage=(await call('GET',`${base}/${a.id}/coverage?limit=100`,maker)).items;
  for(const id of [receipt.id,direct.id,applied.id,secondApplied.id])assert.ok(coverage.some(x=>x.settlement_id===id&&['linked_this','linked_other'].includes(x.status)));
  assert.ok(!coverage.some(x=>x.settlement_id===application.id),'deposit application method is not in cash coverage');
  assert.deepEqual(await snapshots(),before,'attribution must not alter Billing, sources, journals or ledger');
  pass('deposit activity, coverage and owner data unchanged');
  if(ui){
    await item('POST',`${base}/${rb.account_id}/bindings/${rb.id}/cancel`,checker,{version:rb.version,reason:'Release deposit browser fixture'});
    await item('POST',`${base}/${fb.account_id}/refund-bindings/${fb.id}/cancel`,checker,{version:fb.version,reason:'Release refund browser fixture'});
    const fixture=path.join(root,'work/t19-cash-deposit-ui-fixture.json'),done=path.join(root,'work/t19-cash-deposit-ui-done');try{await unlink(done);}catch{}
    await writeFile(fixture,JSON.stringify({origin,email:email('maker'),password,totp_secret:makerSecret,reviewer_email:email('checker'),reviewer_totp_secret:checkerSecret,account_id:a.id,receipt_settlement_id:receipt.id,refund_settlement_id:direct.id,allocated_refund_settlement_id:applied.id}),{mode:0o600,flag:'wx'});
    console.log('CASH_DEPOSIT_UI_READY');
    try{const deadline=Date.now()+12*60000;let complete=false;while(Date.now()<deadline){try{await access(done);complete=true;break;}catch{}await delay(1000);}if(!complete)throw Error('Cash deposit browser fixture timed out');}finally{try{await unlink(fixture);}catch{}try{await unlink(done);}catch{}}
  }
}
