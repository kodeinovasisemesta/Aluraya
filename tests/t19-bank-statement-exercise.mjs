import assert from 'node:assert/strict';
import {randomUUID} from 'node:crypto';
import {access,unlink,writeFile} from 'node:fs/promises';
import path from 'node:path';
import {execFile} from 'node:child_process';
import {promisify} from 'node:util';

// Only called by isolated T11 fixture: signed gateway -> Billing -> Finance -> bank attribution.
export async function exerciseBankStatement({call,item,request,expect,sql,maker,checker,clinician,facility,unitID,email,login,enroll,password,origin,digital,digitalRefund,digitalFixture,key,pass,root,databaseName,delay,makerSecret,checkerSecret,ui}) {
 const base='finance/cash-bank-accounts',a=digitalFixture.a,b=digitalFixture.b;
 const rows=(await call('GET',`${base}/${a.id}/receipts?limit=100`,maker)).items;
 const refunds=(await call('GET',`${base}/${a.id}/refunds?limit=100`,maker)).items;
 const receipt=rows.find(x=>x.payment_id===digital.id),refund=refunds.find(x=>x.refund_id===digitalRefund.id);
 assert.ok(receipt?.binding_id && refund?.binding_id,'synthetic confirmed digital bindings must exist');
 const before=await Promise.all(['finance.native_ledger_entries','finance.journals','finance.settlement_intents','revenue.billing_payments','revenue.billing_refunds'].map(t=>sql(`SELECT count(*)::text||':'||md5(COALESCE(string_agg(to_jsonb(x)::text,'' ORDER BY id),'')) FROM ${t} x;`)));
 const prefix=`${base}/${a.id}/statement-lines`,on=(account)=>`${base}/${account.id}/statement-lines`,stmt=(id,action='')=>`${prefix}/${id}${action?'/'+action:''}`;
 const body=(ref,kind='receipt',bind=receipt.binding_id)=>({reference:ref,booked_date:'2026-01-01',direction:kind==='refund'?'out':'in',amount:kind==='refund'?refund.amount:receipt.amount,evidence_ref:'Synthetic manually observed statement evidence',binding_kind:kind,binding_id:bind,request_key:key()});
 expect(await request('GET',prefix),401,'anonymous statement');await call('GET',prefix,clinician,undefined,403);
 expect(await request('POST',prefix,{session:maker,csrf:'bad',body:body('SYN_BAD_CSRF')}),403,'statement CSRF');
 await call('POST','admin/users',maker,{email:email('statement-no-mfa'),name:'Synthetic Finance no MFA',password,role:'finance_maker',facility_id:facility,unit_id:unitID},201);
 const noMfa=await login(email('statement-no-mfa'));await call('GET',prefix,noMfa,undefined,403);
 const foreignID=randomUUID(),foreignFacility=randomUUID();await sql(`INSERT INTO iam.users(id,email,name,password_hash,role,facility_id,unit_id,active) SELECT '${foreignID}'::uuid,'${email('statement-foreign')}','Synthetic Foreign',password_hash,'admin','${foreignFacility}'::uuid,'${randomUUID()}'::uuid,true FROM iam.users WHERE id='${maker.user.id}'::uuid;`);
 const foreign=await login(email('statement-foreign'));await enroll(foreign);await call('GET',prefix,foreign,undefined,404);
 const badAmount=body('SYN_BAD_AMT');badAmount.amount='0';await call('POST',prefix,maker,badAmount,422);
 const badDate=body('SYN_BAD_DATE');badDate.booked_date='2026-02-30';await call('POST',prefix,maker,badDate,422);
 const badDir=body('SYN_BAD_DIRECTION');badDir.direction='out';await call('POST',prefix,maker,badDir,422);
 const wrong=body('SYN_WRONG_SUM');wrong.amount='39';await call('POST',prefix,maker,wrong,409);
 await call('POST',on(b),maker,body('SYN_WRONG_BANK'),409);
 const maxAmount=body('SYN_MAX_PRECISION','none','');maxAmount.amount='9999999999999999.9999';let maxLine=await item('POST',prefix,maker,maxAmount,201);assert.equal(maxLine.amount,'9999999999999999.9999');maxLine=await item('POST',stmt(maxLine.id,'submit'),maker,{version:maxLine.version,reason:''});maxLine=await item('POST',stmt(maxLine.id,'approve'),checker,{version:maxLine.version,reason:''});assert.equal(maxLine.status,'approved');
 const excess=body('SYN_PRECISION_OVERFLOW','none','');excess.amount='10000000000000000';await call('POST',prefix,maker,excess,422);
 pass('bank statement authorization, scope and exact direction/value validation');
 await sql("CREATE FUNCTION audit.synthetic_statement_block() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.action='finance.bank_statement.created' THEN RAISE EXCEPTION 'synthetic audit unavailable'; END IF; RETURN NEW; END $$; CREATE TRIGGER synthetic_statement_block BEFORE INSERT ON audit.events FOR EACH ROW EXECUTE FUNCTION audit.synthetic_statement_block();");
 try {await call('POST',prefix,maker,body('SYN_AUDIT_FAIL'),503);} finally {await sql('DROP TRIGGER synthetic_statement_block ON audit.events; DROP FUNCTION audit.synthetic_statement_block();');}
 assert.equal((await sql("SELECT count(*) FROM finance.bank_statement_lines WHERE reference='SYN_AUDIT_FAIL';")).trim(),'0');
 const create=body('SYN_STATEMENT_A');const race=await Promise.all([request('POST',prefix,{session:maker,body:create}),request('POST',prefix,{session:maker,body:create})]);
 assert.deepEqual(race.map(x=>x.response.status).sort(),[200,201]);let line=race[0].value.item;assert.equal(line.id,race[1].value.item.id);
 const changed={...create,amount:'39'};await call('POST',prefix,maker,changed,409);
 await call('POST',prefix,maker,body('syn_statement_a','none',''),409);
 await call('POST',prefix,maker,body('SYN_SAME_BINDING'),409);
 await call('POST',`${base}/${a.id}/bindings/${receipt.binding_id}/cancel`,checker,{version:receipt.binding_version,reason:'Synthetic cannot cancel while referenced'},409);
 line=await item('POST',stmt(line.id,'submit'),maker,{version:line.version,reason:''});
 await call('POST',stmt(line.id,'approve'),maker,{version:line.version,reason:''},403);
 await sql("CREATE FUNCTION audit.synthetic_statement_block() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.action='finance.bank_statement.approve' THEN RAISE EXCEPTION 'synthetic audit unavailable'; END IF; RETURN NEW; END $$; CREATE TRIGGER synthetic_statement_block BEFORE INSERT ON audit.events FOR EACH ROW EXECUTE FUNCTION audit.synthetic_statement_block();");
 try {await call('POST',stmt(line.id,'approve'),checker,{version:line.version,reason:''},503);} finally {await sql('DROP TRIGGER synthetic_statement_block ON audit.events; DROP FUNCTION audit.synthetic_statement_block();');}
 assert.equal((await call('GET',stmt(line.id),maker)).item.status,'submitted');
 const approveRace=await Promise.all([request('POST',stmt(line.id,'approve'),{session:checker,body:{version:line.version,reason:''}}),request('POST',`${base}/${a.id}/bindings/${receipt.binding_id}/cancel`,{session:checker,body:{version:receipt.binding_version,reason:'Synthetic concurrent approval protection'}})]);
 assert.deepEqual(approveRace.map(x=>x.response.status),[200,409]);line=approveRace[0].value.item;
 assert.equal(line.status,'approved');await call('POST',stmt(line.id,'void'),checker,{version:line.version,reason:'Synthetic independent correction'},403);
 await call('POST',`${base}/${a.id}/bindings/${receipt.binding_id}/cancel`,checker,{version:receipt.binding_version,reason:'Synthetic approved statement protects source'},409);
 await call('POST','admin/users',maker,{email:email('statement-reviewer2'),name:'Synthetic Finance reviewer two',password,role:'finance_reviewer',facility_id:facility,unit_id:unitID},201);
 const third=await login(email('statement-reviewer2'));const thirdSecret=await enroll(third);
 line=await item('POST',stmt(line.id,'void'),third,{version:line.version,reason:'Synthetic independent correction'});assert.equal(line.status,'voided');
 const old=body('SYN_STATEMENT_A','none','');const replace=await item('POST',prefix,maker,old,201);await item('POST',stmt(replace.id,'cancel'),maker,{version:replace.version,reason:'Synthetic replacement draft cancelled'});
 pass('audit rollback, immutable review, source protection and independent void');
 const rbody=body('SYN_REFUND_STATEMENT','refund',refund.binding_id);let out=await item('POST',prefix,maker,rbody,201);out=await item('POST',stmt(out.id,'submit'),maker,{version:out.version,reason:''});out=await item('POST',stmt(out.id,'approve'),checker,{version:out.version,reason:''});
 await call('POST',`${base}/${a.id}/refund-bindings/${refund.binding_id}/cancel`,checker,{version:refund.binding_version,reason:'Synthetic refund statement protects source'},409);
 out=await item('POST',stmt(out.id,'void'),third,{version:out.version,reason:'Synthetic refund correction evidence'});
 const history=await call('GET',stmt(out.id,'history'),maker);assert.ok(history.items.length>=4);
 pass('refund direction and previously approved source protected until void');
 // Concurrent cancellation of the source vs first reference to it must serialize.
 const raceBody=body('SYN_RACE_STATEMENT');const cancelPath=`${base}/${a.id}/bindings/${receipt.binding_id}/cancel`;
 const conflict=await Promise.all([request('POST',prefix,{session:maker,body:raceBody}),request('POST',cancelPath,{session:checker,body:{version:receipt.binding_version,reason:'Synthetic concurrent source cancellation'}})]);
 const statuses=conflict.map(x=>x.response.status);assert.ok((statuses[0]===201&&statuses[1]===409)||(statuses[0]===409&&statuses[1]===200),`unsafe race ${statuses}`);
 if(statuses[0]===201){const row=conflict[0].value.item;await item('POST',stmt(row.id,'cancel'),maker,{version:row.version,reason:'Synthetic concurrent row cleanup'});await item('POST',cancelPath,checker,{version:receipt.binding_version,reason:'Synthetic concurrent binding cleanup'});}
 const rebound=await item('POST',`${base}/${a.id}/receipts/${receipt.settlement_id}/bind`,maker,{request_key:key(),evidence_ref:'Synthetic source attribution restored'},201);assert.equal(rebound.status,'active');
 assert.deepEqual(await Promise.all(['finance.native_ledger_entries','finance.journals','finance.settlement_intents','revenue.billing_payments','revenue.billing_refunds'].map(t=>sql(`SELECT count(*)::text||':'||md5(COALESCE(string_agg(to_jsonb(x)::text,'' ORDER BY id),'')) FROM ${t} x;`))),before,'source financial data must not change');
 pass('concurrent binding cancellation versus statement creation preserves source integrity');
 await promisify(execFile)(process.execPath,[path.join(root,'tests/t19-bank-statement-upgrade.mjs'),databaseName],{cwd:root,timeout:120000});
 pass('synthetic reconstructed 81→83 upgrade preserves old data and bindings');
 if(ui){
   const fixture=path.join(root,'work/t19-bank-statement-ui-fixture.json'),done=path.join(root,'work/t19-bank-statement-ui-done');try{await unlink(done);}catch{}
   await writeFile(fixture,JSON.stringify({origin,email:email('maker'),password,totp_secret:makerSecret,reviewer_email:email('checker'),reviewer_totp_secret:checkerSecret,third_email:email('statement-reviewer2'),third_totp_secret:thirdSecret,account_id:a.id,account_code:a.code,receipt_binding_id:rebound.id,receipt_settlement_id:receipt.settlement_id,receipt_amount:receipt.amount,refund_binding_id:refund.binding_id,refund_amount:refund.amount}),{mode:0o600,flag:'wx'});
   console.log('BANK_STATEMENT_UI_READY');try{const deadline=Date.now()+12*60000;let complete=false;while(Date.now()<deadline){try{await access(done);complete=true;break;}catch{}await delay(1000);}if(!complete)throw Error('synthetic browser fixture timed out');}finally{try{await unlink(fixture);}catch{}try{await unlink(done);}catch{}}
 }
}
