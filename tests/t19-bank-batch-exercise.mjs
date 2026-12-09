import assert from 'node:assert/strict';
import {randomUUID} from 'node:crypto';
import {access,unlink,writeFile} from 'node:fs/promises';
import path from 'node:path';
import {execFile} from 'node:child_process';
import {promisify} from 'node:util';

// Only the isolated T11 signed-provider fixture calls this; no local user data is used.
export async function exerciseBankBatch({call,item,request,expect,sql,maker,checker,clinician,facility,unitID,email,login,enroll,password,origin,digital,digitalRefund,digitalDeposit,digitalDepositRefund,allocatedDigitalRefund,digitalFixture,key,pass,root,databaseName,delay,makerSecret,checkerSecret,ui}) {
 const base='finance/cash-bank-accounts', {a,b,different}=digitalFixture, statement=`${base}/${a.id}/statement-lines`;
 const groupPath=(line)=>`${statement}/${line}/groups`, group=(line,id,action='')=>`${groupPath(line)}/${id}${action?'/'+action:''}`;
 const reason='Synthetic independent review evidence';
 const exact=(v)=>{const [i,f='']=String(v).split('.');return BigInt(i)*10000n+BigInt((f+'0000').slice(0,4));};
 const total=(rows)=>{const n=rows.reduce((sum,row)=>sum+exact(row.amount),0n);return `${n/10000n}.${String(n%10000n).padStart(4,'0')}`;};
 const historySnapshot=()=>Promise.all(['finance.native_ledger_entries','finance.journals','finance.settlement_intents','revenue.billing_payments','revenue.billing_refunds'].map(t=>sql(`SELECT count(*)::text||':'||md5(COALESCE(string_agg(to_jsonb(x)::text,'' ORDER BY id),'')) FROM ${t} x;`)));
 const before=await historySnapshot();
 const receipts=(await call('GET',`${base}/${a.id}/receipts?limit=100`,maker)).items;
 const refunds=(await call('GET',`${base}/${a.id}/refunds?limit=100`,maker)).items;
 let r1=receipts.find(x=>x.payment_id===digital.id),r2=receipts.find(x=>x.payment_id===digitalDeposit.id);
 const f1=refunds.find(x=>x.refund_id===digitalRefund.id),f2=refunds.find(x=>x.refund_id===digitalDepositRefund.id),f3=refunds.find(x=>x.refund_id===allocatedDigitalRefund.id);
 assert.ok(r1?.binding_id&&r2?.binding_id&&f1?.binding_id&&f2?.binding_id&&f3?.binding_id,'confirmed signed provider sources should exist');
 if(r2.binding_account_id!==a.id){await item('POST',`${base}/${r2.binding_account_id}/bindings/${r2.binding_id}/cancel`,checker,{version:r2.binding_version,reason:'Synthetic release from other bank'});await item('POST',`${base}/${a.id}/receipts/${r2.settlement_id}/bind`,maker,{request_key:key(),evidence_ref:'Synthetic rebind deposit to test account'},201);r2=(await call('GET',`${base}/${a.id}/receipts?limit=100`,maker)).items.find(x=>x.payment_id===digitalDeposit.id);}
 assert.equal(r1.binding_account_id,a.id);assert.equal(r2.binding_account_id,a.id);
 const mkLine=async(ref,amount,direction='in')=>{let x=await item('POST',statement,maker,{reference:ref,booked_date:'2026-01-01',direction,amount,evidence_ref:'Synthetic manually reviewed bank evidence',binding_kind:'none',binding_id:'',request_key:key()},201);x=await item('POST',`${statement}/${x.id}/submit`,maker,{version:x.version,reason:''});return item('POST',`${statement}/${x.id}/approve`,checker,{version:x.version,reason:''});};
 const good=await mkLine('SYN_BATCH_EXACT',total([r1,r2]));
 const wrong=await mkLine('SYN_BATCH_WRONG','1');
 const ids=[r1.binding_id,r2.binding_id];const body=(list=ids)=>({binding_kind:'receipt',binding_ids:list,request_key:key()});
 expect(await request('GET',groupPath(good.id)),401,'anonymous batch list');
 await call('GET',groupPath(good.id),clinician,undefined,403);
 expect(await request('POST',groupPath(good.id),{session:maker,csrf:'bad',body:body()}),403,'batch CSRF');
 await call('POST',groupPath(good.id),maker,body([ids[0]]),422);
 await call('POST',groupPath(good.id),maker,body([ids[0],ids[0]]),422);
 await call('POST',groupPath(wrong.id),maker,body(),409);
 assert.equal((await sql(`SELECT count(*) FROM finance.bank_binding_claims WHERE owner_type='group';`)).trim(),'0','failed total leaves no source claims');
 await call('POST',`${base}/${b.id}/statement-lines/${good.id}/groups`,maker,body(),404);
 pass('group access, 2-source minimum, same bank and exact total');
 // A single-source statement and a group cannot consume the same binding concurrently.
 const single={reference:'SYN_BATCH_RACE_SINGLE',booked_date:'2026-01-01',direction:'in',amount:r1.amount,evidence_ref:'Synthetic race evidence for statement',binding_kind:'receipt',binding_id:r1.binding_id,request_key:key()};
 const race=await Promise.all([request('POST',groupPath(good.id),{session:maker,body:body()}),request('POST',statement,{session:maker,body:single})]);
 const codes=race.map(x=>x.response.status);assert.ok((codes[0]===201&&codes[1]===409)||(codes[0]===409&&codes[1]===201),`cross single/group race must not double claim: ${codes}`);
 if(codes[0]===201){let x=race[0].value.item;await item('POST',group(good.id,x.id,'cancel'),maker,{version:x.version,reason:'Synthetic clear racing draft'});} else {let x=race[1].value.item;await item('POST',`${statement}/${x.id}/cancel`,maker,{version:x.version,reason:'Synthetic clear racing statement'});}
 const payload=body();const same=await Promise.all([request('POST',groupPath(good.id),{session:maker,body:payload}),request('POST',groupPath(good.id),{session:maker,body:payload})]);assert.deepEqual(same.map(x=>x.response.status).sort(),[200,201]);let g=same[0].value.item;assert.equal(g.id,same[1].value.item.id);
 await call('POST',groupPath(good.id),maker,{...payload,binding_ids:[ids[0],randomUUID()]},409);
 await call('POST',statement,maker,{...single,reference:'SYN_BATCH_DUP_SINGLE',request_key:key()},409);
 await call('POST',`${base}/${a.id}/bindings/${r1.binding_id}/cancel`,checker,{version:r1.binding_version,reason:'Synthetic source protected by group'},409);
 await call('POST',`${statement}/${good.id}/void`,maker,{version:good.version,reason:'Synthetic parent must remain approved'},403);
 const detail=await call('GET',group(good.id,g.id),maker);assert.equal(detail.members.length,2);assert.deepEqual(detail.members.map(x=>x.binding_id).sort(),[...ids].sort());
 pass('cross-mode race, retry idempotency and source binding protection');
 // Distinct reviewer cannot approve its own authored proposal; audit failure must roll back.
 g=await item('POST',group(good.id,g.id,'submit'),maker,{version:g.version,reason:''});
 await call('POST',group(good.id,g.id,'approve'),maker,{version:g.version,reason:''},403);
 await sql("CREATE FUNCTION audit.synthetic_batch_block() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.action='finance.bank_statement_group.approve' THEN RAISE EXCEPTION 'synthetic audit unavailable'; END IF; RETURN NEW; END $$; CREATE TRIGGER synthetic_batch_block BEFORE INSERT ON audit.events FOR EACH ROW EXECUTE FUNCTION audit.synthetic_batch_block();");
 try{await call('POST',group(good.id,g.id,'approve'),checker,{version:g.version,reason:''},503);}finally{await sql('DROP TRIGGER synthetic_batch_block ON audit.events; DROP FUNCTION audit.synthetic_batch_block();');}
 assert.equal((await call('GET',group(good.id,g.id),maker)).item.status,'submitted');
 g=await item('POST',group(good.id,g.id,'approve'),checker,{version:g.version,reason:''});
 await call('POST',group(good.id,g.id,'void'),checker,{version:g.version,reason},403);
 await call('POST','admin/users',maker,{email:email('batch-reviewer2'),name:'Synthetic second finance reviewer',password,role:'finance_reviewer',facility_id:facility,unit_id:unitID},201);
 const third=await login(email('batch-reviewer2'));const thirdSecret=await enroll(third);
 await call('POST',`${statement}/${good.id}/void`,third,{version:good.version,reason:'Synthetic line protection by live group'},409);
 const work=await call('GET',`${base}/${a.id}/reconciliation-worklist?limit=100`,maker);
 assert.ok(work.items.some(x=>x.statement_id===good.id),'worklist must include grouped statement');
 assert.ok(!work.items.some(x=>x.status==='binding_unmatched'&&ids.includes(x.binding_id)),'grouped sources must not appear unmatched');
 assert.ok(work.items.some(x=>x.statement_id===good.id&&x.status==='group_approved'&&x.source_valid===true),'approved group must be classified accurately');
 await sql('ALTER TABLE revenue.billing_payments DISABLE TRIGGER billing_payment_guard;');
 try {
  const old=(await sql(`SELECT provider_evidence FROM revenue.billing_payments WHERE id='${digital.id}'::uuid;`)).trim();assert.match(old,/^[A-Za-z0-9_.-]+$/);
  await sql(`UPDATE revenue.billing_payments SET provider_evidence='' WHERE id='${digital.id}'::uuid;`);
  try {const anomalies=await call('GET',`${base}/${a.id}/reconciliation-worklist?status=source_inconsistent&limit=100`,maker);assert.ok(anomalies.items.some(x=>x.statement_id===good.id&&x.source_valid===false),'source corruption must flag group');}
  finally {await sql(`UPDATE revenue.billing_payments SET provider_evidence='${old.replaceAll("'","''")}' WHERE id='${digital.id}'::uuid;`);}
 } finally {await sql('ALTER TABLE revenue.billing_payments ENABLE TRIGGER billing_payment_guard;');}
 g=await item('POST',group(good.id,g.id,'void'),third,{version:g.version,reason:'Synthetic independent group correction'});assert.equal(g.status,'voided');
 const detailAfter=await call('GET',group(good.id,g.id),maker);assert.ok(detailAfter.members.every(x=>x.released_at));
 await assert.rejects(sql(`BEGIN; SET LOCAL ROLE aluraya_runtime; UPDATE finance.bank_statement_group_members SET released_at=NULL WHERE group_id='${g.id}'::uuid; COMMIT;`),'released historical member cannot be reactivated by runtime');
 const hist=await call('GET',group(good.id,g.id,'history'),maker);assert.ok(hist.items.length>=4);
 const afterVoid=await call('GET',`${base}/${a.id}/reconciliation-worklist?limit=100`,maker);assert.ok(afterVoid.items.some(x=>x.statement_id===good.id&&x.status==='statement_unmatched_approved'));for(const bid of ids)assert.ok(afterVoid.items.some(x=>x.binding_id===bid&&x.status==='binding_unmatched'),'released source returns to unmatched worklist');
 pass('independent review, audit rollback, grouped worklist and historical void');
 // A second kind tests direct SQL insert into an existing draft; deferred aggregate must roll back.
 const refundLine=await mkLine('SYN_BATCH_REFUNDS',total([f1,f2]),'out');
 let rg=await item('POST',groupPath(refundLine.id),maker,{binding_kind:'refund',binding_ids:[f1.binding_id,f2.binding_id],request_key:key()},201);
 await assert.rejects(sql(`BEGIN; SET LOCAL ROLE aluraya_runtime; INSERT INTO finance.bank_statement_group_members(group_id,facility_id,account_id,binding_kind,binding_id,refund_binding_id,amount) VALUES ('${rg.id}'::uuid,'${facility}'::uuid,'${a.id}'::uuid,'refund','${f3.binding_id}'::uuid,'${f3.binding_id}'::uuid,${f3.amount}); COMMIT;`),'adding a member outside group creation must fail at commit');
 assert.equal((await sql(`SELECT count(*) FROM finance.bank_statement_group_members WHERE group_id='${rg.id}'::uuid;`)).trim(),'2');
 assert.equal((await sql(`SELECT count(*) FROM finance.bank_binding_claims WHERE binding_kind='refund' AND binding_id='${f3.binding_id}'::uuid;`)).trim(),'0','failed member insert releases claim');
 rg=await item('POST',group(refundLine.id,rg.id,'cancel'),maker,{version:rg.version,reason:'Synthetic refund grouping cleanup'});
 assert.equal(rg.status,'cancelled');
 const legacy=await item('POST',statement,maker,{...single,reference:'SYN_BATCH_LEGACY',request_key:key()},201);
 await promisify(execFile)(process.execPath,[path.join(root,'tests/t19-bank-batch-upgrade.mjs'),databaseName],{cwd:root,timeout:120000});
 await item('POST',`${statement}/${legacy.id}/cancel`,maker,{version:legacy.version,reason:'Synthetic legacy test cleanup'});
 pass('synthetic reconstructed 82→83 upgrade preserves data and backfills source claims');
 assert.deepEqual(await historySnapshot(),before,'group operations must not mutate source finances');
 pass('refund group direction, deferred SQL guard and source-owner invariants');
 if(ui){
  const fixture=path.join(root,'work/t19-bank-batch-ui-fixture.json'),done=path.join(root,'work/t19-bank-batch-ui-done');try{await unlink(done);}catch{}
  await writeFile(fixture,JSON.stringify({origin,email:email('maker'),password,totp_secret:makerSecret,reviewer_email:email('checker'),reviewer_totp_secret:checkerSecret,third_email:email('batch-reviewer2'),third_totp_secret:thirdSecret,account_id:a.id,account_code:a.code,statement_id:good.id,statement_reference:good.reference,receipt_binding_ids:ids,receipt_settlement_ids:[r1.settlement_id,r2.settlement_id],amount:good.amount}),{mode:0o600,flag:'wx'});
  console.log('BANK_BATCH_UI_READY');try{const deadline=Date.now()+12*60000;let complete=false;while(Date.now()<deadline){try{await access(done);complete=true;break;}catch{}await delay(1000);}if(!complete)throw Error('synthetic browser fixture timed out');}finally{try{await unlink(fixture);}catch{}try{await unlink(done);}catch{}}
 }
}
