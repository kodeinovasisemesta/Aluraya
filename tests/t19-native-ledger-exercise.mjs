import assert from "node:assert/strict";
import { randomUUID } from "node:crypto";
import path from "node:path";

// Every financial source, account, period and journal comes from the real
// owner-composed T11 scenario, in its newly created disposable database.
// Ledger INSERTs use the migrator only as a synthetic fixture; no posting
// endpoint or runtime ledger writer is present in the product.
export async function exerciseNativeLedger({call,item,request,expect,sql,maker,checker,clinician,facility,chargeIntent,receiptIntent,journalFixture,date,key,pass,email,login,enroll,origin,password,makerSecret,root,access,writeFile,unlink,delay,nativeLedgerUI,setFixtureCreated}) {
  const route="finance/native-ledger", ownerRoute="finance/gl-owner";
  expect(await request("GET",route),401,"anonymous ledger");
  await call("GET",route,clinician,undefined,403);
  const empty=await call("GET",route,maker); assert.deepEqual(empty.items,[]); assert.equal(empty.has_more,false);
  let owner=await item("POST",ownerRoute,maker,{mode:"native",reason:"Synthetic isolated native owner selection",evidence_ref:"SYN-OWNER-LEDGER"},201);
  owner=await item("POST",`${ownerRoute}/submit`,maker,{version:owner.version});
  owner=await item("POST",`${ownerRoute}/approve`,checker,{version:owner.version});
  const journal=await item("GET",`finance/journals/${journalFixture.journal_approved_id}`,maker);
  assert.equal(journal.status,"approved"); assert.equal(journal.source_id,chargeIntent.id);
  const bid=randomUUID(),lid=randomUUID();
  function insert(journalID,entryID,bindingID, fields="") {
    // Synthetic-only fixture. A future writer MUST create both binding and
    // verified posting together, and validate audit in the SAME transaction.
    return `INSERT INTO finance.gl_owner_bindings(id,facility_id,owner_id,owner_version,mode,binding_kind,source_kind,source_id,created_at) SELECT '${bindingID}'::uuid,j.facility_id,'${owner.id}'::uuid,${owner.version},'native','native_posting',j.source_kind,j.source_id,now() FROM finance.journals j WHERE j.id='${journalID}'::uuid;
INSERT INTO finance.native_ledger_entries(id,facility_id,journal_id,binding_id,owner_id,owner_version,source_kind,source_id,period_id,accounting_date,currency,total_dr,total_cr,lines,created_at) SELECT '${entryID}'::uuid,j.facility_id,j.id,'${bindingID}'::uuid,'${owner.id}'::uuid,${owner.version},j.source_kind,j.source_id,j.period_id,j.accounting_date,j.currency,${fields === "amount" ? "j.total_dr+1" : "j.total_dr"},j.total_cr,${fields === "lines" ? "jsonb_set(j.lines,'{0,account_code}',to_jsonb('SYN-TAMPERED'::text),false)" : "j.lines"},now() FROM finance.journals j WHERE j.id='${journalID}'::uuid;`;
  }
  const privileged=(body)=>`BEGIN; SET LOCAL ROLE aluraya_migrator; ${body} COMMIT;`;
  async function fails(query,message) { let ok=false; try{await sql(query);ok=true;}catch{} assert.equal(ok,false,message); }
  await fails(`BEGIN; SET LOCAL ROLE aluraya_runtime; ${insert(journal.id,lid,bid)} COMMIT;`,"runtime cannot manufacture bindings or ledger entries");
  await fails(privileged(insert(journal.id,lid,bid,"amount")),"wrong amount cannot be inserted");
  assert.equal(Number(await sql(`SELECT count(*) FROM finance.gl_owner_bindings WHERE id='${bid}'::uuid;`)),0,"failed ledger insert rolls back binding");
  await fails(privileged(insert(journal.id,lid,bid,"lines")),"incorrect lines cannot be inserted");
  assert.equal(Number(await sql(`SELECT count(*) FROM finance.gl_owner_bindings WHERE id='${bid}'::uuid;`)),0);
  const ownerRaceName=`synthetic_owner_${randomUUID().replaceAll("-","")}`;
  const ownerFirst=sql(`SET application_name='${ownerRaceName}'; BEGIN; SET LOCAL ROLE aluraya_runtime; UPDATE finance.gl_owner_decisions SET status='draft',submitted_by=NULL,reviewed_by=NULL,reviewed_at=NULL,last_edited_by='${maker.user.id}'::uuid,version=version+1,updated_at=now() WHERE id='${owner.id}'::uuid; SELECT pg_sleep(2); COMMIT;`);
  let ownerSleeping=false; for(let i=0;i<100;i++){if(Number(await sql(`SELECT count(*) FROM pg_stat_activity WHERE application_name='${ownerRaceName}' AND wait_event='PgSleep';`))===1){ownerSleeping=true;break;} await delay(30);} assert.ok(ownerSleeping,"owner reopen must hold owner lock before ledger race");
  const ownerFirstOutcome=await Promise.allSettled([ownerFirst,sql(privileged(insert(journal.id,lid,bid)))]);
  assert.equal(ownerFirstOutcome[0].status,"fulfilled"); assert.equal(ownerFirstOutcome[1].status,"rejected","stale ledger binding must fail when owner reopens first");
  assert.equal(Number(await sql(`SELECT count(*) FROM finance.gl_owner_bindings WHERE id='${bid}'::uuid;`)),0,"failed owner race creates no binding");
  owner=await item("GET",ownerRoute,maker); assert.equal(owner.status,"draft");
  owner=await item("POST",`${ownerRoute}/submit`,maker,{version:owner.version});
  owner=await item("POST",`${ownerRoute}/approve`,checker,{version:owner.version});
  const ledgerOwnerRace=`synthetic_owner_bound_${randomUUID().replaceAll("-","")}`;
  const firstLedger=sql(`SET application_name='${ledgerOwnerRace}'; BEGIN; SET LOCAL ROLE aluraya_migrator; ${insert(journal.id,lid,bid)} SELECT pg_sleep(2); COMMIT;`);
  ownerSleeping=false; for(let i=0;i<100;i++){if(Number(await sql(`SELECT count(*) FROM pg_stat_activity WHERE application_name='${ledgerOwnerRace}' AND wait_event='PgSleep';`))===1){ownerSleeping=true;break;} await delay(30);} assert.ok(ownerSleeping,"ledger must hold owner lock before owner reopening");
  const ledgerFirstOutcome=await Promise.allSettled([firstLedger,request("POST",`${ownerRoute}/reopen`,{session:maker,body:{version:owner.version,reason:"Synthetic owner reopening race check"}})]);
  assert.equal(ledgerFirstOutcome[0].status,"fulfilled");assert.equal(ledgerFirstOutcome[1].status,"fulfilled");assert.equal(ledgerFirstOutcome[1].value.response.status,409,"binding-first rejects concurrently started owner reopen");
  pass("owner-first rejects ledger and ledger-first rejects owner reopening under concurrency");
  const ledger=await item("GET",`${route}/${lid}`,maker);
  assert.equal(ledger.id,lid); assert.equal(ledger.journal_id,journal.id); assert.equal(ledger.source_kind,"intent"); assert.equal(ledger.source_id,chargeIntent.id);
  assert.equal(ledger.total_dr,journal.total_dr); assert.equal(ledger.total_cr,journal.total_cr); assert.deepEqual(ledger.lines,journal.lines);
  const list=await call("GET",`${route}?limit=1&offset=0`,maker); assert.equal(list.items.length,1); assert.equal(list.items[0].id,lid); assert.equal(list.has_more,false);
  assert.ok(!JSON.stringify(list).includes("Synthetic EMR Patient"));
  await fails(privileged(insert(journal.id,randomUUID(),randomUUID())),"duplicate journal and source cannot be inserted");
  await fails(`SET ROLE aluraya_migrator; UPDATE finance.native_ledger_entries SET currency='IDR' WHERE id='${lid}'::uuid;`,"ledger entry cannot be updated");
  await fails(`SET ROLE aluraya_migrator; DELETE FROM finance.native_ledger_entries WHERE id='${lid}'::uuid;`,"ledger entry cannot be deleted");
  await call("POST",`finance/journals/${journal.id}/withdraw-request`,maker,{version:journal.version,reason:"Synthetic posted journal withdrawal must fail"},409);
  await call("POST",`${ownerRoute}/reopen`,maker,{version:owner.version,reason:"Synthetic bound owner reopening must fail"},409);
  assert.equal((await item("GET",`finance/intents/${chargeIntent.id}`,maker)).status,"native_pending");
  pass("native ledger fixture retains exact journal snapshot, prevents duplicate/mutation, and guards journal and owner");

  const foreignUser=randomUUID(),foreignFacility=randomUUID();
  await sql(`INSERT INTO iam.users(id,email,name,password_hash,role,facility_id,unit_id,active) SELECT '${foreignUser}'::uuid,'${email("ledger-foreign")}','Synthetic Foreign Ledger Admin',password_hash,'admin','${foreignFacility}'::uuid,'${randomUUID()}'::uuid,true FROM iam.users WHERE id='${maker.user.id}'::uuid;`);
  const foreign=await login(email("ledger-foreign")); await enroll(foreign);
  assert.deepEqual((await call("GET",route,foreign)).items,[]);
  await call("GET",`${route}/${lid}`,foreign,undefined,404);
  await call("GET",`${route}/${lid}`,clinician,undefined,403);
  await call("GET",`${route}/bad-id`,maker,undefined,404);
  await call("GET",`${route}?limit=0`,maker,undefined,422);
  // Audit event names are asserted via OpenAPI/backend implementation below.
  const audits=JSON.parse(await sql(`SELECT coalesce(json_agg(json_build_object('actor',actor_id,'action',action,'details',details)),'[]'::json)::text FROM audit.events WHERE facility_id='${facility}'::uuid AND action LIKE 'finance.native_ledger%';`));
  assert.ok(audits.length>0,"ledger reads must be audited");
  assert.ok(audits.every(a=>a.actor!==clinician.user.id && JSON.stringify(a.details)==="{}"));
  await sql(`CREATE FUNCTION audit.synthetic_block_native_ledger_read() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.action LIKE 'finance.native_ledger%' THEN RAISE EXCEPTION 'synthetic audit unavailable'; END IF; RETURN NEW; END $$; CREATE TRIGGER synthetic_block_native_ledger_read BEFORE INSERT ON audit.events FOR EACH ROW EXECUTE FUNCTION audit.synthetic_block_native_ledger_read();`);
  try {const failed=await request("GET",route,{session:maker});assert.equal(failed.response.status,503);assert.equal(failed.value.items,undefined);const failedDetail=await request("GET",`${route}/${lid}`,{session:maker});assert.equal(failedDetail.response.status,503);assert.equal(failedDetail.value.item,undefined);}
  finally {await sql("DROP TRIGGER synthetic_block_native_ledger_read ON audit.events; DROP FUNCTION audit.synthetic_block_native_ledger_read();");}
  pass("ledger reads enforce role, scope, validation and mandatory audit");

  // Use a second source to exercise a real concurrent withdrawal vs ledger.
  let settle=await item("GET",`finance/journals/${journalFixture.journal_draft_id}`,maker);
  settle=await item("POST",`finance/journals/${settle.id}/submit`,maker,{version:settle.version});
  settle=await item("POST",`finance/journals/${settle.id}/approve`,checker,{version:settle.version});
  assert.equal(settle.source_id,receiptIntent.id);
  const settleBinding=randomUUID(),settleLedger=randomUUID(), appName=`synthetic_ledger_${randomUUID().replaceAll("-","")}`;
  const first=sql(`SET application_name='${appName}'; BEGIN; SET LOCAL ROLE aluraya_migrator; ${insert(settle.id,settleLedger,settleBinding)} SELECT pg_sleep(2); COMMIT;`);
  let sleeping=false; for(let i=0;i<100;i++){if(Number(await sql(`SELECT count(*) FROM pg_stat_activity WHERE application_name='${appName}' AND wait_event='PgSleep';`))===1){sleeping=true;break;} await delay(30);} assert.ok(sleeping,"ledger must lock journal before withdrawal race");
  const directWithdrawal=`BEGIN; SET LOCAL ROLE aluraya_runtime; UPDATE finance.journals SET status='withdraw_pending',withdrawal_requested_by='${maker.user.id}'::uuid,withdrawal_requested_at=now(),withdrawal_reason='Synthetic withdrawal raced ledger entry',version=version+1,updated_at=now() WHERE id='${settle.id}'::uuid; COMMIT;`;
  const outcome=await Promise.allSettled([first,sql(directWithdrawal)]);
  assert.equal(outcome[0].status,"fulfilled"); assert.equal(outcome[1].status,"rejected","direct withdrawal begun before entry commit must fail");
  await call("POST",`finance/journals/${settle.id}/withdraw-request`,maker,{version:settle.version,reason:"Synthetic withdrawal after ledger entry"},409);
  const second=await call("GET",`${route}?limit=1&offset=0`,maker); assert.equal(second.items.length,1); assert.equal(second.has_more,true);
  const next=await call("GET",`${route}?limit=1&offset=1`,maker);assert.equal(next.items.length,1);assert.notEqual(next.items[0].id,second.items[0].id); assert.equal(next.has_more,false);
  pass("ledger-first race rejects concurrent withdrawal and pagination remains complete");

  const spareBody={source_kind:"intent",source_id:journalFixture.journal_spare_intent_id,period_id:journalFixture.journal_period_id,accounting_date:date(0),reason:"Synthetic independent journal for race",evidence_ref:"SYN-LEDGER-RACE",idempotency_key:key()};
  let spare=await item("POST","finance/journals",maker,spareBody,201);
  spare=await item("POST",`finance/journals/${spare.id}/submit`,maker,{version:spare.version});
  spare=await item("POST",`finance/journals/${spare.id}/approve`,checker,{version:spare.version});
  const spareBinding=randomUUID(), appName2=`synthetic_withdraw_${randomUUID().replaceAll("-","")}`;
  const withdrawFirst=sql(`SET application_name='${appName2}'; BEGIN; SET LOCAL ROLE aluraya_runtime; UPDATE finance.journals SET status='withdraw_pending',withdrawal_requested_by='${maker.user.id}'::uuid,withdrawal_requested_at=now(),withdrawal_reason='Synthetic withdrawal race evidence',version=version+1,updated_at=now() WHERE id='${spare.id}'::uuid; SELECT pg_sleep(2); COMMIT;`);
  sleeping=false; for(let i=0;i<100;i++){if(Number(await sql(`SELECT count(*) FROM pg_stat_activity WHERE application_name='${appName2}' AND wait_event='PgSleep';`))===1){sleeping=true;break;}await delay(30);} assert.ok(sleeping,"withdrawal must lock journal before ledger race");
  const reverse=await Promise.allSettled([withdrawFirst,sql(privileged(insert(spare.id,randomUUID(),spareBinding)))]);
  assert.equal(reverse[0].status,"fulfilled");assert.equal(reverse[1].status,"rejected","entry begun before withdrawal commit must not bind withdrawn journal");
  assert.equal(Number(await sql(`SELECT count(*) FROM finance.gl_owner_bindings WHERE id='${spareBinding}'::uuid;`)),0,"failed raced entry rolls back binding");
  pass("withdrawal-first race rejects ledger and rolls back its owner binding");

  // Withdrawal transitions under stale REPEATABLE READ snapshots are rejected,
  // even when no entry yet exists. This preserves the guard's fresh snapshot.
  spare=await item("GET",`finance/journals/${spare.id}`,maker);
  spare=await item("POST",`finance/journals/${spare.id}/withdraw-reject`,checker,{version:spare.version,reason:"Synthetic reject to exercise ledger guards"});
  await fails(`BEGIN ISOLATION LEVEL REPEATABLE READ; SET LOCAL ROLE aluraya_runtime; SELECT count(*) FROM finance.native_ledger_entries; UPDATE finance.journals SET status='withdraw_pending',withdrawal_requested_by='${maker.user.id}'::uuid,withdrawal_requested_at=now(),withdrawal_reason='Synthetic repeatable read withdrawal',version=version+1,updated_at=now() WHERE id='${spare.id}'::uuid; COMMIT;`,"repeatable-read withdrawal must fail closed before future entries");
  const account=await item("GET",`finance/accounts/${spare.lines[0].account_id}`,maker);
  await item("POST",`finance/accounts/${account.id}/retire`,maker,{version:account.version,reason:"Synthetic account retired before ledger recording"});
  const staleAccountBinding=randomUUID();
  await fails(privileged(insert(spare.id,randomUUID(),staleAccountBinding)),"inactive account snapshot must block a ledger entry");
  assert.equal(Number(await sql(`SELECT count(*) FROM finance.gl_owner_bindings WHERE id='${staleAccountBinding}'::uuid;`)),0,"rejected account rollback removes binding");
  pass("stale transaction isolation and retired account both prevent ledger entry without leaving binding");

  if(nativeLedgerUI){
    const fixture=path.join(root,"work/t19-native-ledger-ui-fixture.json"),done=path.join(root,"work/t19-native-ledger-ui-done");
    await unlink(done).catch(()=>{});
    await writeFile(fixture,JSON.stringify({origin,email:email("maker"),password,totp_secret:makerSecret,ledger_id:lid,journal_id:journal.id,source_id:chargeIntent.id,source_kind:"intent"}),{mode:0o600,flag:"wx"});
    setFixtureCreated(true); console.log("NATIVE_LEDGER_UI_READY "+origin);
    try{const deadline=Date.now()+15*60000;let complete=false;while(Date.now()<deadline){try{await access(done);complete=true;break;}catch{}await delay(1000);}if(!complete)throw Error("Synthetic native ledger UI handoff timed out");}
    finally{await unlink(fixture).catch(()=>{});await unlink(done).catch(()=>{});setFixtureCreated(false);}
  }
}
