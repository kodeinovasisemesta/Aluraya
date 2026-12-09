import assert from 'node:assert/strict';
import {randomUUID} from 'node:crypto';
import {access,unlink,writeFile} from 'node:fs/promises';
import path from 'node:path';

// Synthetic T11 fixture exercises signed gateway -> Billing -> bank binding -> reviewed statement.
export async function exerciseBankWorklist({call,item,request,expect,sql,maker,checker,clinician,facility,unitID,email,login,enroll,password,origin,digital,digitalRefund,digitalFixture,key,pass,root,delay,makerSecret,checkerSecret,ui}) {
 const base='finance/cash-bank-accounts',a=digitalFixture.a,b=digitalFixture.b;
 const receipt=(await call('GET',`${base}/${a.id}/receipts?limit=100`,maker)).items.find(x=>x.payment_id===digital.id);
 const refund=(await call('GET',`${base}/${a.id}/refunds?limit=100`,maker)).items.find(x=>x.refund_id===digitalRefund.id);
 assert.ok(receipt?.binding_id && refund?.binding_id,'digital sources must be bound');
 const pre=async()=>Promise.all(['finance.native_ledger_entries','finance.journals','finance.settlement_intents','revenue.billing_payments','revenue.billing_refunds'].map(t=>sql(`SELECT count(*)::text||':'||md5(COALESCE(string_agg(to_jsonb(x)::text,'' ORDER BY id),'')) FROM ${t} x;`)));
 const original=await pre(), prefix=`${base}/${a.id}/statement-lines`, line=(id,act='')=>`${prefix}/${id}${act?'/'+act:''}`, report=`${base}/${a.id}/reconciliation-worklist`;
 const body=(reference,kind='none',binding='',amount='17',direction='in')=>({reference,booked_date:'2026-01-01',direction,amount,evidence_ref:'Synthetic bank statement test evidence',binding_kind:kind,binding_id:binding,request_key:key()});
 expect(await request('GET',report),401,'anonymous worklist'); await call('GET',report,clinician,undefined,403);
 await call('POST','admin/users',maker,{email:email('worklist-no-mfa'),name:'Synthetic Finance no MFA',password,role:'finance_maker',facility_id:facility,unit_id:unitID},201);
 await call('GET',report,await login(email('worklist-no-mfa')),undefined,403);
 const foreignID=randomUUID(),foreignFacility=randomUUID();await sql(`INSERT INTO iam.users(id,email,name,password_hash,role,facility_id,unit_id,active) SELECT '${foreignID}'::uuid,'${email('worklist-foreign')}','Synthetic Foreign',password_hash,'admin','${foreignFacility}'::uuid,'${randomUUID()}'::uuid,true FROM iam.users WHERE id='${maker.user.id}'::uuid;`);
 const foreign=await login(email('worklist-foreign'));await enroll(foreign);await call('GET',report,foreign,undefined,404);
 const thirdEmail=email('worklist-reviewer2');await call('POST','admin/users',maker,{email:thirdEmail,name:'Synthetic reviewer independent',password,role:'finance_reviewer',facility_id:facility,unit_id:unitID},201);
 const third=await login(thirdEmail);await enroll(third);
 let matched=await item('POST',prefix,maker,body('WL_MATCHED','receipt',receipt.binding_id,receipt.amount),201);
 matched=await item('POST',line(matched.id,'submit'),maker,{version:matched.version,reason:''});matched=await item('POST',line(matched.id,'approve'),checker,{version:matched.version,reason:''});
 let submitted=await item('POST',prefix,maker,body('WL_SUBMITTED','refund',refund.binding_id,refund.amount,'out'),201);submitted=await item('POST',line(submitted.id,'submit'),maker,{version:submitted.version,reason:''});
 let unmatched=await item('POST',prefix,maker,body('WL_UNMATCHED'),201);unmatched=await item('POST',line(unmatched.id,'submit'),maker,{version:unmatched.version,reason:''});unmatched=await item('POST',line(unmatched.id,'approve'),checker,{version:unmatched.version,reason:''});
 let cancelled=await item('POST',prefix,maker,body('WL_CANCELLED'),201);cancelled=await item('POST',line(cancelled.id,'cancel'),maker,{version:cancelled.version,reason:'Synthetic cancellation for test'});
 let voided=await item('POST',prefix,maker,body('WL_VOIDED'),201);voided=await item('POST',line(voided.id,'submit'),maker,{version:voided.version,reason:''});voided=await item('POST',line(voided.id,'approve'),checker,{version:voided.version,reason:''});voided=await item('POST',line(voided.id,'void'),third,{version:voided.version,reason:'Synthetic independent void for test'});
 for(let i=0;i<24;i++) await item('POST',prefix,maker,body(`WL_PAGING_${String(i).padStart(2,'0')}`),201);
 pass('worklist source fixture, authorization and facility isolation');
 const r=await call('GET',`${report}?limit=5&offset=0`,maker);assert.ok(r.summary.total>=29);assert.ok(r.summary.matched_approved>=1);assert.ok(r.summary.matched_submitted>=1);assert.ok(r.summary.statement_unmatched_approved>=1);assert.ok(r.summary.cancelled>=1);assert.ok(r.summary.voided>=1);assert.ok(r.summary.binding_unmatched>=1);assert.equal(r.items.length,5);assert.equal(r.has_more,true);
 const categories=['binding_unmatched','statement_unmatched_draft','statement_unmatched_submitted','statement_unmatched_approved','matched_draft','matched_submitted','matched_approved','cancelled','voided'];assert.equal(categories.reduce((n,x)=>n+r.summary[x],0),r.summary.total,'summary covers every row exactly once');
 for (const status of ['matched_approved','matched_submitted','statement_unmatched_approved','cancelled','voided','binding_unmatched']) { const q=await call('GET',`${report}?status=${status}&limit=100`,maker);assert.deepEqual(q.summary,r.summary,'summary excludes filter');assert.ok(q.items.every(x=>x.status===status),status); }
 const first=await call('GET',`${report}?limit=5&offset=0`,maker),second=await call('GET',`${report}?limit=5&offset=5`,maker);assert.ok(!first.items.some(x=>second.items.some(y=>x.statement_id&&x.statement_id===y.statement_id||x.binding_id&&x.item_type==='binding'&&x.binding_id===y.binding_id&&y.item_type==='binding')),'pagination no duplicate items');
 await call('GET',`${report}?status=invalid`,maker,undefined,422);const other=await call('GET',`${base}/${b.id}/reconciliation-worklist?limit=100`,maker);assert.ok(!other.items.some(x=>x.statement_id===matched.id),'other bank cannot see source records');
 pass('worklist status categories, full-scope summary, filters and pagination');
 const savedProvider=(await sql(`SELECT provider_evidence FROM revenue.billing_payments WHERE id='${digital.id}'::uuid;`)).trim();
 await sql('ALTER TABLE revenue.billing_payments DISABLE TRIGGER billing_payment_guard;');
 try {
   await sql(`UPDATE revenue.billing_payments SET provider_evidence='' WHERE id='${digital.id}'::uuid;`);
   const corrupted=await call('GET',`${report}?status=source_inconsistent&limit=100`,maker);
   const ordinary=await call('GET',`${report}?limit=5`,maker);assert.ok(!ordinary.items.some(x=>x.statement_id===matched.id),'anomaly is beyond first page');
   assert.ok(corrupted.summary.source_inconsistent>=1,'invalid source counted separately');
   assert.ok(corrupted.items.some(x=>x.statement_id===matched.id&&x.source_valid===false),'invalid matched source remains visible');
   assert.ok(corrupted.items.every(x=>x.source_valid===false),'anomaly filter excludes valid items');
 } finally {
   await sql(`UPDATE revenue.billing_payments SET provider_evidence='${savedProvider.replaceAll("'","''")}' WHERE id='${digital.id}'::uuid;`);
   await sql('ALTER TABLE revenue.billing_payments ENABLE TRIGGER billing_payment_guard;');
 }
 pass('corrupt provider source is counted and filterable even when matched');
 await sql("CREATE FUNCTION audit.synthetic_hold_bank_worklist() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.action='finance.bank_reconciliation_worklist.read' THEN PERFORM pg_advisory_xact_lock(91234923); END IF; RETURN NEW; END $$; CREATE TRIGGER synthetic_hold_bank_worklist BEFORE INSERT ON audit.events FOR EACH ROW EXECUTE FUNCTION audit.synthetic_hold_bank_worklist();");
 const hold=sql('SELECT pg_advisory_lock(91234923); SELECT pg_sleep(8); SELECT pg_advisory_unlock(91234923);');
 try {
   await delay(350);const pending=request('GET',`${report}?limit=100`,{session:maker});let blocked=false;
   for(let i=0;i<60;i++){if(Number((await sql("SELECT count(*) FROM pg_stat_activity WHERE datname=current_database() AND wait_event='advisory';")).trim())>0){blocked=true;break;}await delay(50);}
   assert.ok(blocked,'worklist waits on audit after snapshot');
   submitted=await item('POST',line(submitted.id,'return'),checker,{version:submitted.version,reason:'Synthetic snapshot return for correction'});
   const previous=expect(await pending,200,'worklist prior snapshot');assert.equal(previous.items.find(x=>x.statement_id===submitted.id)?.status,'matched_submitted');
   const current=await call('GET',`${report}?limit=100`,maker);assert.equal(current.items.find(x=>x.statement_id===submitted.id)?.status,'matched_draft');
   submitted=await item('POST',line(submitted.id,'submit'),maker,{version:submitted.version,reason:''});
   pass('worklist summary and items use a consistent snapshot during a concurrent return');
 } finally {await hold;await sql('DROP TRIGGER synthetic_hold_bank_worklist ON audit.events; DROP FUNCTION audit.synthetic_hold_bank_worklist();');}
 await sql("CREATE FUNCTION audit.synthetic_worklist_block() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.action='finance.bank_reconciliation_worklist.read' THEN RAISE EXCEPTION 'synthetic audit unavailable'; END IF; RETURN NEW; END $$; CREATE TRIGGER synthetic_worklist_block BEFORE INSERT ON audit.events FOR EACH ROW EXECUTE FUNCTION audit.synthetic_worklist_block();");
 try {await call('GET',report,maker,undefined,503);} finally {await sql('DROP TRIGGER synthetic_worklist_block ON audit.events; DROP FUNCTION audit.synthetic_worklist_block();');}
 assert.deepEqual(await pre(),original,'read-only worklist leaves Billing and Finance sources unchanged');
 pass('worklist audit failure closed and financial sources unchanged');
 if(ui){
   const fixture=path.join(root,'work/t19-bank-worklist-ui-fixture.json'),done=path.join(root,'work/t19-bank-worklist-ui-done');try{await unlink(done);}catch{}
   await writeFile(fixture,JSON.stringify({origin,email:email('maker'),password,totp_secret:makerSecret,reviewer_email:email('checker'),reviewer_totp_secret:checkerSecret,account_id:a.id,account_code:a.code,matched_statement_id:matched.id,unmatched_statement_id:unmatched.id}),{mode:0o600,flag:'wx'});
   console.log('BANK_WORKLIST_UI_READY');try{const deadline=Date.now()+12*60000;let complete=false;while(Date.now()<deadline){try{await access(done);complete=true;break;}catch{}await delay(1000);}if(!complete)throw Error('synthetic browser fixture timed out');}finally{try{await unlink(fixture);}catch{}try{await unlink(done);}catch{}}
 }
}
