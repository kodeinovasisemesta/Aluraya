import assert from 'node:assert/strict';
import { access, unlink, writeFile } from 'node:fs/promises';
import path from 'node:path';

// Synthetic gateway-proven Billing transactions, on the isolated T11 DB only.
export async function exerciseBankCutoff({call,item,request,expect,sql,maker,checker,clinician,facility,unitID,email,login,enroll,password,origin,digital,digitalRefund,digitalFixture,key,pass,root,delay,makerSecret,checkerSecret,ui}) {
  const base='finance/cash-bank-accounts', {a,b}=digitalFixture;
  const ledgerSnapshot=()=>sql("SELECT jsonb_build_object('entries',(SELECT count(*) FROM finance.native_ledger_entries),'journals',(SELECT count(*) FROM finance.journals),'intents',(SELECT count(*) FROM finance.posting_intents),'settlements',(SELECT count(*) FROM finance.settlement_intents),'payments',(SELECT count(*) FROM revenue.billing_payments),'refunds',(SELECT count(*) FROM revenue.billing_refunds))::text;");
  await call('POST','admin/users',maker,{email:email('bank-cutoff-no-mfa'),name:'Synthetic Bank Cutoff No MFA',password,role:'finance_maker',facility_id:facility,unit_id:unitID},201);
  const noMfa=await login(email('bank-cutoff-no-mfa'));
  async function finRole(label,role){await call('POST','admin/users',maker,{email:email(label),name:`Synthetic ${label}`,password,role,facility_id:facility,unit_id:unitID},201);const session=await login(email(label));await enroll(session);return session;}
  const fm=await finRole('bank-cutoff-maker','finance_maker'),fr=await finRole('bank-cutoff-reviewer','finance_reviewer'),fv=await finRole('bank-cutoff-viewer','finance_viewer');
  const {exerciseCashCutoff}=await import('./t19-cash-cutoff-exercise.mjs');
  await exerciseCashCutoff({call,item,request,expect,sql,base,record:b,fm,fr,fv,noMfa,clinician,key,pass,ledgerSnapshot});
  const intents=(await call('GET',`finance/settlements?payment_id=${digital.id}`,maker)).items;
  const receipt=intents.find(x=>x.kind==='digital_receipt'), source=intents.find(x=>x.kind==='refund'&&x.source_id===digitalRefund.id);
  assert.ok(receipt&&source);assert.equal(receipt.verified_provider,'synthetic-v1');assert.equal(source.method,'digital');
  let previous=(await call('GET',`${base}/${a.id}/refunds?limit=100`,maker)).items.find(x=>x.settlement_id===source.id);
  assert.ok(previous?.binding_id);
  await item('POST',`${base}/${a.id}/refund-bindings/${previous.binding_id}/cancel`,checker,{version:previous.binding_version,reason:'Release synthetic bank cutoff refund'});
  const sourceID=source.id;
  const date=(await sql(`SELECT to_char(occurred_at AT TIME ZONE 'Asia/Jakarta','YYYY-MM-DD') FROM finance.settlement_intents WHERE id='${sourceID}'::uuid;`)).trim();
  const stamps=(await sql(`SELECT to_char((occurred_at - interval '1 microsecond') AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"')||'|'||to_char(occurred_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"')||'|'||to_char((occurred_at + interval '1 microsecond') AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"') FROM finance.settlement_intents WHERE id='${sourceID}'::uuid;`)).trim().split('|');
  for(const [idx,expected] of ['at_or_after','at_or_after','before'].entries()){
    let account=await item('POST',base,maker,{code:`SYN_BANK_BOUNDARY_${idx}`,name:'Synthetic bank boundary',kind:'bank',coa_account_id:a.coa_account_id,bank_name:'Synthetic bank',account_last4:'4400',opening_amount:'0',opening_date:date,opening_evidence:'Synthetic bank opening evidence',request_key:key()},201);
    account=await item('POST',`${base}/${account.id}/submit`,maker,{version:account.version});account=await item('POST',`${base}/${account.id}/approve`,checker,{version:account.version});
    let binding=await item('POST',`${base}/${account.id}/refunds/${sourceID}/bind`,maker,{request_key:key(),evidence_ref:'Synthetic bank cutoff attribution'},201);
    let cutoff=await item('POST',`${base}/${account.id}/cutoff`,maker,{cutoff_at:stamps[idx],evidence_ref:'Synthetic bank timestamp evidence',request_key:key()},201);
    cutoff=await item('POST',`${base}/${account.id}/cutoff/submit`,maker,{version:cutoff.version});
    let before=await call('GET',`${base}/${account.id}/activity`,maker);assert.equal(before.cutoff,null);assert.equal(before.items.find(x=>x.binding_id===binding.id)?.cutoff_relation,null);
    cutoff=await item('POST',`${base}/${account.id}/cutoff/approve`,checker,{version:cutoff.version});
    const act=await call('GET',`${base}/${account.id}/activity`,maker), coverage=await call('GET',`${base}/${account.id}/coverage?limit=100`,maker);
    assert.equal(act.cutoff.id,cutoff.id);assert.equal(act.items.find(x=>x.binding_id===binding.id)?.cutoff_relation,expected);
    assert.equal(coverage.cutoff.id,cutoff.id);assert.equal(coverage.items.find(x=>x.settlement_id===sourceID)?.cutoff_relation,expected);
    binding=await item('POST',`${base}/${account.id}/refund-bindings/${binding.id}/cancel`,checker,{version:binding.version,reason:'Release synthetic bank boundary refund'});
    assert.equal(binding.status,'cancelled');
  }
  pass('bank activity and coverage use provider time before, exactly at, and after cutoff, microsecond precision');
  if(ui){
    const fixture=path.join(root,'work/t19-bank-cutoff-ui-fixture.json'), done=path.join(root,'work/t19-bank-cutoff-ui-done');try{await unlink(done);}catch{}
    await writeFile(fixture,JSON.stringify({origin,email:email('maker'),password,totp_secret:makerSecret,reviewer_email:email('checker'),reviewer_totp_secret:checkerSecret,account_id:a.id,account_code:a.code,opening_date:a.opening_date,settlement_id:receipt.id}),{mode:0o600,flag:'wx'});
    console.log('BANK_CUTOFF_UI_READY');
    try{let complete=false;const deadline=Date.now()+12*60000;while(Date.now()<deadline){try{await access(done);complete=true;break;}catch{}await delay(1000);}if(!complete)throw Error('Bank cutoff browser fixture timed out');}finally{try{await unlink(fixture);}catch{}try{await unlink(done);}catch{}}
  }
}
