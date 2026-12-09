import assert from "node:assert/strict";
import {randomUUID} from "node:crypto";
import path from "node:path";

// Operates only on actual owner-produced sources in T19's fresh test database.
export async function exerciseJournalLink({call,item,request,expect,sql,maker,checker,clinician,facility,chargeIntent,receiptIntent,journalFixture,date,key,pass,email,login,enroll,origin,password,makerSecret,root,access,writeFile,unlink,delay,journalLinkUI,setLinkFixtureCreated}) {
  const route=(kind,id)=>`finance/sources/${kind}/${id}/journal`;
  const get=async(kind,id,actor=maker)=>item("GET",route(kind,id),actor);
  const spare=journalFixture.journal_spare_intent_id;
  const reason="Synthetic journal-link integration verification";
  const create=()=>({source_kind:"intent",source_id:spare,period_id:journalFixture.journal_period_id,accounting_date:date(0),reason,evidence_ref:"SYN-LINK",idempotency_key:key()});
  const action=(j,name,actor,reasonNeeded=false)=>item("POST",`finance/journals/${j.id}/${name}`,actor,reasonNeeded?{version:j.version,reason}:{version:j.version});
  const assertSummary=(result,kind,id,journal)=>{
    assert.deepEqual(Object.keys(result).sort(),["active_journal","checked_at","source_id","source_kind"]);
    assert.equal(result.source_kind,kind); assert.equal(result.source_id,id);
    assert.ok(Number.isFinite(Date.parse(result.checked_at)));
    if (!journal) { assert.equal(result.active_journal,null); return; }
    assert.deepEqual(Object.keys(result.active_journal).sort(),["accounting_date","id","period_id","status","version"]);
    for(const prop of ["id","status","version","accounting_date","period_id"]) assert.equal(result.active_journal[prop],journal[prop],prop);
  };
  expect(await request("GET",route("intent",chargeIntent.id)),401,"anonymous source journal");
  await call("GET",route("intent",chargeIntent.id),clinician,undefined,403);
  await call("GET",route("invalid",chargeIntent.id),maker,undefined,404);
  await call("GET",route("intent","not-a-uuid"),maker,undefined,404);
  await call("GET",route("intent",randomUUID()),maker,undefined,404);
  await call("GET",route("settlement",chargeIntent.id),maker,undefined,404);
  const foreignUser=randomUUID(),foreignFacility=randomUUID();
  await sql(`INSERT INTO iam.users(id,email,name,password_hash,role,facility_id,unit_id,active) SELECT '${foreignUser}'::uuid,'${email("link-foreign")}','Synthetic Foreign Journal Link',password_hash,'admin','${foreignFacility}'::uuid,'${randomUUID()}'::uuid,true FROM iam.users WHERE id='${maker.user.id}'::uuid;`);
  const foreign=await login(email("link-foreign")); await enroll(foreign);
  await call("GET",route("intent",chargeIntent.id),foreign,undefined,404);
  await call("GET",route("settlement",receiptIntent.id),foreign,undefined,404);
  const intentJournal=await item("GET",`finance/journals/${journalFixture.journal_withdraw_approved_id}`,maker);
  const settlementJournal=await item("GET",`finance/journals/${journalFixture.journal_withdraw_pending_id}`,maker);
  assert.equal(intentJournal.status,"approved"); assert.equal(settlementJournal.status,"withdraw_pending");
  const before=await sql(`SELECT row_to_json(t)::text FROM (SELECT (SELECT count(*) FROM finance.journals) journal_count,(SELECT count(*) FROM finance.journal_history) history_count,(SELECT count(*) FROM finance.posting_intents) intent_count,(SELECT count(*) FROM finance.settlement_intents) settlement_count) t;`);
  assertSummary(await get("intent",chargeIntent.id),"intent",chargeIntent.id,intentJournal);
  assertSummary(await get("settlement",receiptIntent.id),"settlement",receiptIntent.id,settlementJournal);
  assertSummary(await get("intent",spare),"intent",spare,null);
  assert.equal(await sql(`SELECT row_to_json(t)::text FROM (SELECT (SELECT count(*) FROM finance.journals) journal_count,(SELECT count(*) FROM finance.journal_history) history_count,(SELECT count(*) FROM finance.posting_intents) intent_count,(SELECT count(*) FROM finance.settlement_intents) settlement_count) t;`),before);
  const audits=JSON.parse(await sql(`SELECT coalesce(json_agg(json_build_object('actor',actor_id,'facility',facility_id,'object_type',object_type,'object_id',object_id,'request_id',request_id,'details',details)),'[]'::json)::text FROM audit.events WHERE action='finance.source.journal.read' AND facility_id='${facility}'::uuid;`));
  assert.ok(audits.some(a=>a.actor===maker.user.id&&a.object_type==="finance_journal_source"&&a.object_id===chargeIntent.id&&a.request_id));
  assert.ok(audits.some(a=>a.object_id===receiptIntent.id));
  assert.ok(audits.every(a=>a.actor!==clinician.user.id&&JSON.stringify(a.details)==="{}"));
  await sql(`CREATE FUNCTION audit.synthetic_block_source_journal() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.action='finance.source.journal.read' THEN RAISE EXCEPTION 'synthetic audit unavailable'; END IF; RETURN NEW; END $$; CREATE TRIGGER synthetic_block_source_journal BEFORE INSERT ON audit.events FOR EACH ROW EXECUTE FUNCTION audit.synthetic_block_source_journal();`);
  try { const result=await request("GET",route("intent",chargeIntent.id),{session:maker}); expect(result,503,"source journal audit failure"); assert.equal(result.value.item,undefined); }
  finally {await sql("DROP TRIGGER synthetic_block_source_journal ON audit.events; DROP FUNCTION audit.synthetic_block_source_journal();");}
  pass("source journal summaries honor facility and access, expose only navigation fields and fail closed on audit failure");

  let journal=await item("POST","finance/journals",maker,create(),201);
  assertSummary(await get("intent",spare),"intent",spare,journal);
  journal=await action(journal,"submit",maker);
  assertSummary(await get("intent",spare),"intent",spare,journal);
  journal=await action(journal,"approve",checker);
  assertSummary(await get("intent",spare),"intent",spare,journal);
  journal=await action(journal,"withdraw-request",maker,true);
  assertSummary(await get("intent",spare),"intent",spare,journal);
  journal=await action(journal,"withdraw-approve",checker,true);
  assert.equal(journal.status,"withdrawn");
  assertSummary(await get("intent",spare),"intent",spare,null);
  for(let i=0;i<21;i++) {
    let dead=await item("POST","finance/journals",maker,create(),201);
    dead=await action(dead,"cancel",maker,true);
    assert.equal(dead.status,"cancelled");
  }
  assertSummary(await get("intent",spare),"intent",spare,null);
  const body=create();
  const [read,first,second]=await Promise.all([
    request("GET",route("intent",spare),{session:maker}),
    request("POST","finance/journals",{session:maker,body}),
    request("POST","finance/journals",{session:maker,body:create()}),
  ]);
  expect(read,200,"concurrent summary");
  assert.deepEqual([first.response.status,second.response.status].sort(),[201,409]);
  journal=(first.response.status===201?first:second).value.item;
  assert.ok(read.value.item.active_journal===null||read.value.item.active_journal.id===journal.id);
  assertSummary(await get("intent",spare),"intent",spare,journal);
  // Force the live record behind 20 historical rows, in this disposable DB only,
  // to prove the lookup does not infer state from a paginated journal listing.
  await sql(`BEGIN; ALTER TABLE finance.journals DISABLE TRIGGER protect_journal; UPDATE finance.journals SET created_at=now()-interval '1 day' WHERE id='${journal.id}'::uuid; ALTER TABLE finance.journals ENABLE TRIGGER protect_journal; COMMIT;`);
  const page=await call("GET",`finance/journals?source_kind=intent&source_id=${spare}&limit=20&offset=0`,maker);
  assert.equal(page.items.length,20); assert.ok(page.items.every(row=>row.id!==journal.id));
  assertSummary(await get("intent",spare),"intent",spare,journal);
  journal=await action(journal,"cancel",maker,true);
  assertSummary(await get("intent",spare),"intent",spare,null);
  assert.equal((await item("GET",`finance/intents/${spare}`,maker)).status,"native_pending");
  pass("all journal states, replacements, concurrent creation and more than 20 earlier records resolve accurately");

  if(journalLinkUI) {
    const fixture=path.join(root,"work/t19-journal-link-ui-fixture.json"), done=path.join(root,"work/t19-journal-link-ui-done");
    try {await unlink(done);} catch {}
    await writeFile(fixture,JSON.stringify({origin,email:email("maker"),password,totp_secret:makerSecret,intent_active_id:chargeIntent.id,journal_active_id:intentJournal.id,settlement_active_id:receiptIntent.id,settlement_journal_id:settlementJournal.id,intent_free_id:spare,period_id:journalFixture.journal_period_id,accounting_date:date(0)}),{mode:0o600,flag:"wx"});
    setLinkFixtureCreated(true);
    try {
      console.log("JOURNAL_LINK_UI_READY "+origin);
      const deadline=Date.now()+15*60000;let complete=false;
      while(Date.now()<deadline) {try {await access(done);complete=true;break;} catch {} await delay(1000);}
      if(!complete) throw Error("Synthetic journal-link UI handoff timed out");
    } finally {await unlink(fixture).catch(()=>{});setLinkFixtureCreated(false);await unlink(done).catch(()=>{});}
  }
}
