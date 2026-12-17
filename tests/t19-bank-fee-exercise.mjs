import assert from 'node:assert/strict';
import {randomUUID} from 'node:crypto';
import {access,unlink,writeFile} from 'node:fs/promises';
import path from 'node:path';
import {execFile} from 'node:child_process';
import {promisify} from 'node:util';

// Only the isolated T11 fixture calls this. No user database is modified.
export async function exerciseBankFee({call,item,request,expect,sql,maker,checker,clinician,facility,unitID,email,login,enroll,password,origin,digital,digitalDeposit,digitalFixture,key,pass,root,databaseName,delay,makerSecret,checkerSecret,ui}) {
 const base='finance/cash-bank-accounts',{a}=digitalFixture, statement=`${base}/${a.id}/statement-lines`;
 const pathGroup=line=>`${statement}/${line}/groups`, group=(line,id,action='')=>`${pathGroup(line)}/${id}${action?'/'+action:''}`;
 const reason='Synthetic independent review evidence';
 const snap=()=>Promise.all(['finance.native_ledger_entries','finance.journals','finance.settlement_intents','revenue.billing_payments','revenue.billing_refunds'].map(t=>sql(`SELECT count(*)::text||':'||md5(COALESCE(string_agg(to_jsonb(x)::text,'' ORDER BY id),'')) FROM ${t} x ${t==='finance.settlement_intents'?"WHERE kind<>'provider_fee'":""};`)));
 const before=await snap();
 let receipts=(await call('GET',`${base}/${a.id}/receipts?limit=100`,maker)).items;
 const r1=receipts.find(x=>x.payment_id===digital.id);let r2=receipts.find(x=>x.payment_id===digitalDeposit.id);
 assert.ok(r1?.binding_id&&r2?.binding_id,'provider-confirmed invoice and deposit sources required');
 if(r2.binding_account_id!==a.id){await item('POST',`${base}/${r2.binding_account_id}/bindings/${r2.binding_id}/cancel`,checker,{version:r2.binding_version,reason:'Synthetic release other bank'});await item('POST',`${base}/${a.id}/receipts/${r2.settlement_id}/bind`,maker,{request_key:key(),evidence_ref:'Synthetic rebind deposit to bank'},201);receipts=(await call('GET',`${base}/${a.id}/receipts?limit=100`,maker)).items;r2=receipts.find(x=>x.payment_id===digitalDeposit.id);}
 assert.equal(r1.binding_account_id,a.id);assert.equal(r2.binding_account_id,a.id);
 const exact=v=>{const [i,f='']=String(v).split('.');return BigInt(i)*10000n+BigInt((f+'0000').slice(0,4));};
 const format=n=>`${n/10000n}.${String(n%10000n).padStart(4,'0')}`;
 const gross=exact(r1.amount)+exact(r2.amount), fee=12500n, net=format(gross-fee);
 const ids=[r1.binding_id,r2.binding_id];
 const mkAccount=async(code,category='expense',normal='debit')=>{let v=await item('POST','finance/accounts',maker,{code,name:'Synthetic provider fee account',category,normal_balance:normal},201);v=await item('POST',`finance/accounts/${v.id}/submit`,maker,{version:v.version});return item('POST',`finance/accounts/${v.id}/approve`,checker,{version:v.version});};
 const expense=await mkAccount('SYN_FEE_EXPENSE'), invalidAsset=await mkAccount('SYN_FEE_ASSET','asset');
 const draftCoa=await item('POST','finance/accounts',maker,{code:'SYN_FEE_DRAFT',name:'Synthetic unapproved fee account',category:'expense',normal_balance:'debit'},201);
 await call('POST','admin/users',maker,{email:email('fee-reviewer2'),name:'Synthetic second finance reviewer',password,role:'finance_reviewer',facility_id:facility,unit_id:unitID},201);
 const third=await login(email('fee-reviewer2'));const thirdSecret=await enroll(third);
 const mkLine=async(ref,amount,direction='in')=>{let v=await item('POST',statement,maker,{reference:ref,booked_date:'2026-01-01',direction,amount,evidence_ref:'Synthetic bank evidence for provider fee',binding_kind:'none',binding_id:'',request_key:key()},201);v=await item('POST',`${statement}/${v.id}/submit`,maker,{version:v.version,reason:''});return item('POST',`${statement}/${v.id}/approve`,checker,{version:v.version,reason:''});};
 const line=await mkLine('SYN_FEE_NET',net), grossLine=await mkLine('SYN_FEE_GROSS',format(gross));
 const body=(over={})=>({binding_kind:'receipt',binding_ids:ids,request_key:key(),fee_amount:'1.25',fee_account_id:expense.id,fee_evidence_ref:'Synthetic reviewed provider fee evidence',...over});
 expect(await request('GET',pathGroup(line.id)),401,'anonymous provider fee groups');
 await call('GET',pathGroup(line.id),clinician,undefined,403);
 expect(await request('POST',pathGroup(line.id),{session:maker,csrf:'bad',body:body()}),403,'provider fee CSRF');
 await call('POST',pathGroup(line.id),maker,body({fee_amount:'-1'}),422);
 await call('POST',pathGroup(line.id),maker,body({fee_amount:'0.00001'}),422);
 await call('POST',pathGroup(line.id),maker,body({fee_amount:'10000000000000000'}),422);
 await call('POST',pathGroup(line.id),maker,body({fee_amount:'0',fee_account_id:expense.id}),422);
 await call('POST',pathGroup(line.id),maker,body({fee_account_id:''}),422);
 await call('POST',pathGroup(line.id),maker,body({fee_account_id:randomUUID()}),422);
 const foreignCoa=randomUUID();
 await sql(`ALTER TABLE finance.accounts DISABLE TRIGGER validate_account_insert; INSERT INTO finance.accounts(id,facility_id,code,name,category,normal_balance,status,version,created_by,last_edited_by,submitted_by,reviewed_by,reviewed_at,created_at,updated_at) SELECT '${foreignCoa}'::uuid,facility_id,'SYN_FOREIGN_FEE','Synthetic foreign expense','expense','debit','active',1,id,id,id,'${maker.user.id}'::uuid,now(),now(),now() FROM iam.users WHERE email='${email('bank-digital-foreign')}'; ALTER TABLE finance.accounts ENABLE TRIGGER validate_account_insert;`);
 await call('POST',pathGroup(line.id),maker,body({fee_account_id:foreignCoa}),422);

 await call('POST',pathGroup(line.id),maker,body({fee_account_id:invalidAsset.id}),409);
 await call('POST',pathGroup(line.id),maker,body({fee_account_id:draftCoa.id}),409);
 await call('POST',pathGroup(line.id),maker,body({fee_amount:'1.24'}),409);
 assert.equal((await sql("SELECT count(*) FROM finance.bank_binding_claims WHERE owner_type='group';")).trim(),'0');
 pass('fee precision, invalid account, exact net, role and no partial claims');
 // Legacy-compatible zero fee hashes exactly as pre-84 input, including retry with explicit zero.
 const legacyBody={binding_kind:'receipt',binding_ids:ids,request_key:key()};
 let legacy=await item('POST',pathGroup(grossLine.id),maker,legacyBody,201);
 legacy=await item('POST',group(grossLine.id,legacy.id,'submit'),maker,{version:legacy.version,reason:''});legacy=await item('POST',group(grossLine.id,legacy.id,'approve'),checker,{version:legacy.version,reason:''});
 const legacyReplay=await item('POST',pathGroup(grossLine.id),maker,{...legacyBody,fee_amount:'0.0000'},200);assert.equal(legacyReplay.id,legacy.id);
 await promisify(execFile)(process.execPath,[path.join(root,'tests/t19-bank-fee-upgrade.mjs'),databaseName,legacy.id],{cwd:root,timeout:120000});
 legacy=await item('POST',group(grossLine.id,legacy.id,'void'),third,{version:legacy.version,reason:'Synthetic release legacy fee test'});assert.equal(legacy.status,'voided');
 pass('legacy no-fee replay and synthetic 83 to 84 upgrade');
 // A failing audit must roll back fee group creation and every claim.
 await sql("CREATE FUNCTION audit.synthetic_fee_block() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.action='finance.bank_statement_group.created' THEN RAISE EXCEPTION 'synthetic audit unavailable'; END IF; RETURN NEW; END $$; CREATE TRIGGER synthetic_fee_block BEFORE INSERT ON audit.events FOR EACH ROW EXECUTE FUNCTION audit.synthetic_fee_block();");
 try{await call('POST',pathGroup(line.id),maker,body(),503);}finally{await sql('DROP TRIGGER synthetic_fee_block ON audit.events; DROP FUNCTION audit.synthetic_fee_block();');}
 assert.equal((await sql("SELECT count(*) FROM finance.bank_binding_claims WHERE owner_type='group';")).trim(),'0');
 const sameBody=body(), pair=await Promise.all([request('POST',pathGroup(line.id),{session:maker,body:sameBody}),request('POST',pathGroup(line.id),{session:maker,body:sameBody})]);assert.deepEqual(pair.map(x=>x.response.status).sort(),[200,201]);let g=pair[0].value.item;assert.equal(g.id,pair[1].value.item.id);
 assert.equal(g.fee_amount,'1.2500');assert.equal(g.fee_account_id,expense.id);assert.equal(g.fee_account_code,expense.code);assert.equal(g.fee_evidence_ref,'Synthetic reviewed provider fee evidence');
 await call('POST',pathGroup(line.id),maker,{...sameBody,fee_amount:'1.20'},409);
 await assert.rejects(sql(`BEGIN; SET LOCAL ROLE aluraya_runtime; UPDATE finance.bank_statement_groups SET fee_amount=0,fee_account_id=NULL,fee_account_code='',fee_evidence_ref='',version=version+1 WHERE id='${g.id}'::uuid; COMMIT;`),'fee evidence and amount immutable');
 g=await item('POST',group(line.id,g.id,'submit'),maker,{version:g.version,reason:''});
 await call('POST',group(line.id,g.id,'approve'),maker,{version:g.version,reason:''},403);
 await sql("CREATE FUNCTION audit.synthetic_fee_approve_block() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.action='finance.bank_statement_group.approve' THEN RAISE EXCEPTION 'synthetic audit unavailable'; END IF; RETURN NEW; END $$; CREATE TRIGGER synthetic_fee_approve_block BEFORE INSERT ON audit.events FOR EACH ROW EXECUTE FUNCTION audit.synthetic_fee_approve_block();");
 try{await call('POST',group(line.id,g.id,'approve'),checker,{version:g.version,reason:''},503);}finally{await sql('DROP TRIGGER synthetic_fee_approve_block ON audit.events; DROP FUNCTION audit.synthetic_fee_approve_block();');}
 assert.equal((await call('GET',group(line.id,g.id),maker)).item.status,'submitted');
 const sourceQuery=`SELECT count(*) FROM finance.settlement_intents WHERE kind='provider_fee' AND source_id='${g.id}'::uuid;`;
 assert.equal((await sql(sourceQuery)).trim(),'0','audit failure rolled back fee');
 g=await item('POST',group(line.id,g.id,'approve'),checker,{version:g.version,reason:''});
 assert.equal((await sql(sourceQuery)).trim(),'1');
 await promisify(execFile)(process.execPath,[path.join(root,'tests/t19-bank-fee-upgrade.mjs'),databaseName,g.id,'--backfill'],{cwd:root,timeout:120000});
 pass('upgrade from 91 to 95 adds precisely one fee to an existing approved group');
 const feeDetail=(await call('GET',group(line.id,g.id),maker)).fee_source;
 assert.equal(feeDetail.status,'native_pending');
 const pending=await item('GET',`finance/settlements/${feeDetail.id}`,maker);
 assert.equal(pending.kind,'provider_fee');assert.equal(pending.source_id,g.id);
 assert.equal(pending.patient_amount,'0.0000');assert.equal(pending.payer_amount,'0.0000');
 const bankCode=(await sql(`SELECT code FROM finance.accounts WHERE id='${a.coa_account_id}'::uuid;`)).trim();
 assert.deepEqual(pending.lines,[
   {account_code:expense.code,dimension:'provider_fee',dr:'1.2500',cr:'0.0000'},
   {account_code:bankCode,dimension:'bank',dr:'0.0000',cr:'1.2500'}
 ]);
 await assert.rejects(sql(`BEGIN; SET LOCAL ROLE aluraya_runtime; SELECT finance.create_provider_fee('${g.id}'); COMMIT;`));
 const forged=randomUUID();
 await assert.rejects(sql(`BEGIN; SET LOCAL ROLE aluraya_runtime;
  INSERT INTO finance.settlement_intents
  SELECT (jsonb_populate_record(NULL::finance.settlement_intents,
    to_jsonb(s)||jsonb_build_object('id',gen_random_uuid(),'source_id','${forged}','source_key','bank:provider_fee:${forged}'))).*
  FROM finance.settlement_intents s WHERE id='${pending.id}'::uuid;
  COMMIT;`),'the runtime cannot insert a synthetic fee source directly');
 await sql(`BEGIN; SET LOCAL ROLE aluraya_migrator; SELECT finance.create_provider_fee('${g.id}'); COMMIT;`);
 assert.equal((await sql(sourceQuery)).trim(),'1','idempotent fee rebuild');
 await call('POST',group(line.id,g.id,'void'),checker,{version:g.version,reason},403);
 g=await item('POST',group(line.id,g.id,'void'),third,{version:g.version,reason:'Synthetic reviewed correction'});assert.equal(g.status,'voided');
 assert.equal((await item('GET',`finance/settlements/${feeDetail.id}`,maker)).status,'voided');
 pass('fee group idempotency, independent approval, immutable snapshot and audit rollback');
 // Retiring expense after submission must block approval but permit return and cancel to free claims.
 const retired=await mkAccount('SYN_FEE_RETIRED');
 let blocked=await item('POST',pathGroup(line.id),maker,body({fee_account_id:retired.id}),201);blocked=await item('POST',group(line.id,blocked.id,'submit'),maker,{version:blocked.version,reason:''});
 await item('POST',`finance/accounts/${retired.id}/retire`,checker,{version:retired.version,reason:'Synthetic retirement during review'});
 await call('POST',group(line.id,blocked.id,'approve'),checker,{version:blocked.version,reason:''},409);
 blocked=await item('POST',group(line.id,blocked.id,'return'),checker,{version:blocked.version,reason:'Synthetic account retired during review'});assert.equal(blocked.status,'draft');
 blocked=await item('POST',group(line.id,blocked.id,'cancel'),maker,{version:blocked.version,reason:'Synthetic release after account retirement'});assert.equal(blocked.status,'cancelled');
 assert.equal((await sql("SELECT count(*) FROM finance.bank_binding_claims WHERE owner_type='group';")).trim(),'0');
 // Race submit against retirement: either order is valid, but approval must never accept retired COA.
 const raceCoa=await mkAccount('SYN_FEE_RACE');let raceGroup=await item('POST',pathGroup(line.id),maker,body({fee_account_id:raceCoa.id}),201);
 const race=await Promise.all([request('POST',group(line.id,raceGroup.id,'submit'),{session:maker,body:{version:raceGroup.version,reason:''}}),request('POST',`finance/accounts/${raceCoa.id}/retire`,{session:checker,body:{version:raceCoa.version,reason:'Synthetic racing account retirement'}})]);
 assert.equal(race[1].response.status,200);assert.ok([200,409].includes(race[0].response.status));raceGroup=(await call('GET',group(line.id,raceGroup.id),maker)).item;
 if(raceGroup.status==='submitted'){await call('POST',group(line.id,raceGroup.id,'approve'),checker,{version:raceGroup.version,reason:''},409);raceGroup=await item('POST',group(line.id,raceGroup.id,'return'),checker,{version:raceGroup.version,reason:'Synthetic return after race'});}
 raceGroup=await item('POST',group(line.id,raceGroup.id,'cancel'),maker,{version:raceGroup.version,reason:'Synthetic release after race'});assert.equal(raceGroup.status,'cancelled');
 // Concurrent approval and retirement must serialize, and the group can be corrected in either outcome.
 const approveRaceCoa=await mkAccount('SYN_FEE_APPROVE_RACE');let approveRaceGroup=await item('POST',pathGroup(line.id),maker,body({fee_account_id:approveRaceCoa.id}),201);approveRaceGroup=await item('POST',group(line.id,approveRaceGroup.id,'submit'),maker,{version:approveRaceGroup.version,reason:''});
 const approveRace=await Promise.all([request('POST',group(line.id,approveRaceGroup.id,'approve'),{session:checker,body:{version:approveRaceGroup.version,reason:''}}),request('POST',`finance/accounts/${approveRaceCoa.id}/retire`,{session:third,body:{version:approveRaceCoa.version,reason:'Synthetic concurrent fee account retire'}})]);
 assert.deepEqual(approveRace.map(v=>v.response.status).sort(),[200,409]);approveRaceGroup=(await call('GET',group(line.id,approveRaceGroup.id),maker)).item;
 if(approveRaceGroup.status==='approved'){approveRaceGroup=await item('POST',group(line.id,approveRaceGroup.id,'void'),third,{version:approveRaceGroup.version,reason:'Synthetic void after approval race'});assert.equal(approveRaceGroup.status,'voided');}
 else{assert.equal(approveRaceGroup.status,'submitted');approveRaceGroup=await item('POST',group(line.id,approveRaceGroup.id,'return'),checker,{version:approveRaceGroup.version,reason:'Synthetic return after approval race'});approveRaceGroup=await item('POST',group(line.id,approveRaceGroup.id,'cancel'),maker,{version:approveRaceGroup.version,reason:'Synthetic release approval race'});assert.equal(approveRaceGroup.status,'cancelled');}
 // An unposted fee holds its active expense account until the group is voided.
 const voidCoa=await mkAccount('SYN_FEE_VOID_RETIRED');let voidGroup=await item('POST',pathGroup(line.id),maker,body({fee_account_id:voidCoa.id}),201);voidGroup=await item('POST',group(line.id,voidGroup.id,'submit'),maker,{version:voidGroup.version,reason:''});voidGroup=await item('POST',group(line.id,voidGroup.id,'approve'),checker,{version:voidGroup.version,reason:''});
 await call('POST',`finance/accounts/${voidCoa.id}/retire`,checker,{version:voidCoa.version,reason:'Synthetic retirement after approval'},409);voidGroup=await item('POST',group(line.id,voidGroup.id,'void'),third,{version:voidGroup.version,reason:'Synthetic void before retirement'});assert.equal(voidGroup.status,'voided');
 await item('POST',`finance/accounts/${voidCoa.id}/retire`,checker,{version:voidCoa.version,reason:'Synthetic retirement after void'});
 // If the upstream provider becomes inconsistent, return/cancel releases claims without claiming success.
 let stale=await item('POST',pathGroup(line.id),maker,body(),201);stale=await item('POST',group(line.id,stale.id,'submit'),maker,{version:stale.version,reason:''});
 await sql('ALTER TABLE revenue.billing_payments DISABLE TRIGGER billing_payment_guard;');
 try {const old=(await sql(`SELECT provider_evidence FROM revenue.billing_payments WHERE id='${digital.id}'::uuid;`)).trim();assert.match(old,/^[A-Za-z0-9_.-]+$/);await sql(`UPDATE revenue.billing_payments SET provider_evidence='' WHERE id='${digital.id}'::uuid;`);
  try{await call('POST',group(line.id,stale.id,'approve'),checker,{version:stale.version,reason:''},409);stale=await item('POST',group(line.id,stale.id,'return'),checker,{version:stale.version,reason:'Synthetic stale provider source'});stale=await item('POST',group(line.id,stale.id,'cancel'),maker,{version:stale.version,reason:'Synthetic release stale source'});assert.equal(stale.status,'cancelled');}
  finally{await sql(`UPDATE revenue.billing_payments SET provider_evidence='${old.replaceAll("'","''")}' WHERE id='${digital.id}'::uuid;`);}
 } finally {await sql('ALTER TABLE revenue.billing_payments ENABLE TRIGGER billing_payment_guard;');}
 pass('retired expense COA blocks approval and permits return/cancel, including race');
 assert.deepEqual(await snap(),before,'fee grouping must not mutate source finances');
 // Exercise the same authenticated journal, posting and reversal commands used by staff.
 await call('POST','admin/users',maker,{email:email('fee-poster'),name:'Synthetic fee poster',password,role:'finance_poster',facility_id:facility,unit_id:unitID},201);
 const poster=await login(email('fee-poster'));await enroll(poster);
 const approve=async(route,payload)=>{
  let row=await item('POST',route,maker,payload,201);
  const path=route==='finance/gl-owner'||route.endsWith('/cutoff')?route:`${route}/${row.id}`;
  row=await item('POST',`${path}/submit`,maker,{version:row.version});
  return item('POST',`${path}/approve`,checker,{version:row.version});
 };
 const today=new Date().toLocaleDateString('en-CA',{timeZone:'Asia/Jakarta'});
 await approve('finance/gl-owner',{mode:'native',reason,evidence_ref:'SYN-FEE-OWNER'});
 const period=await approve('finance/periods',{code:'SYN_FEE_PERIOD',name:'Synthetic fee period',start_date:today,end_date:today});
 const journalInput=sourceID=>({source_kind:'settlement',source_id:sourceID,period_id:period.id,accounting_date:today,reason,evidence_ref:'SYN-FEE-JOURNAL',idempotency_key:key()});
 await call('POST','finance/journals',maker,journalInput(feeDetail.id),409);
 await approve(`${base}/${a.id}/cutoff`,{cutoff_at:'2026-01-01T00:00:00+07:00',evidence_ref:reason,request_key:key()});
 const position=async()=> (await call('GET',`${base}/${a.id}/coverage`,maker)).position;
 const bookedGroup=await approve(pathGroup(line.id),body());
 const readSource=async()=>(await call('GET',group(line.id,bookedGroup.id),maker)).fee_source;
 const source=await readSource();
 const doVoid=status=>call('POST',group(line.id,bookedGroup.id,'void'),third,{version:bookedGroup.version,reason},status);
 const journal=await approve('finance/journals',journalInput(source.id));
 assert.equal((await readSource()).journal_id,journal.id);
 await doVoid(409);
 const postRoute=`finance/journals/${journal.id}/post`,postBody={version:journal.version,request_key:key()};
 const posted=await call('POST',postRoute,poster,postBody);
 assert.equal((await call('POST',postRoute,poster,postBody)).entry_id,posted.entry_id);
 assert.equal((await readSource()).entry_id,posted.entry_id);
 await doVoid(409);
 // A posted fee is not a second payment. Apply it only when both gross
 // receipts have posted on this account and remain unreversed.
 assert.equal((await position()).applied_fees,'0.0000');
 for(const receipt of [r1,r2]){
  const member=await approve('finance/journals',journalInput(receipt.settlement_id));
  await call('POST',`finance/journals/${member.id}/post`,poster,{version:member.version,request_key:key()});
  const result=await position();
  assert.equal(result.applied_fees,receipt===r2?'1.2500':'0.0000');
  assert.equal(exact(result.linked_balance),receipt===r2?gross-fee:exact(r1.amount));
 }
 const proposal=await approve('finance/reversal-proposals',{entry_id:posted.entry_id,period_id:period.id,accounting_date:today,reason,evidence_ref:'SYN-FEE-REVERSE',idempotency_key:key()});
 const reversed=await call('POST',`finance/reversal-proposals/${proposal.id}/execute`,poster,{version:proposal.version,request_key:key()});
 assert.equal((await readSource()).reversal_id,reversed.reversal_id);
 const corrected=await position();
 assert.equal(corrected.applied_fees,'0.0000');assert.equal(exact(corrected.linked_balance),gross);
 await doVoid(200);
 assert.equal((await position()).applied_fees,'0.0000');
 assert.equal((await readSource()).reversal_id,reversed.reversal_id);
 assert.equal((await sql(`SELECT count(*) FROM finance.native_ledger_entries WHERE source_kind='settlement' AND source_id='${source.id}'::uuid;`)).trim(),'1');
 pass('provider fee journal, duplicate posting protection, net after both members, reversal and release of group');
 if(ui){
  const fixture=path.join(root,'work/t19-bank-fee-ui-fixture.json'),done=path.join(root,'work/t19-bank-fee-ui-done');try{await unlink(done);}catch{}
  await writeFile(fixture,JSON.stringify({origin,email:email('maker'),password,totp_secret:makerSecret,reviewer_email:email('checker'),reviewer_totp_secret:checkerSecret,third_email:email('fee-reviewer2'),third_totp_secret:thirdSecret,account_id:a.id,account_code:a.code,statement_id:line.id,statement_reference:line.reference,receipt_binding_ids:ids,receipt_settlement_ids:[r1.settlement_id,r2.settlement_id],amount:line.amount,fee_account_code:expense.code,fee_account_id:expense.id,fee_amount:'1.2500'}),{mode:0o600,flag:'wx'});
  console.log('BANK_FEE_UI_READY');try{const deadline=Date.now()+12*60000;let complete=false;while(Date.now()<deadline){try{await access(done);complete=true;break;}catch{}await delay(1000);}if(!complete)throw Error('synthetic browser fixture timed out');}finally{try{await unlink(fixture);}catch{}try{await unlink(done);}catch{}}
 }
}
