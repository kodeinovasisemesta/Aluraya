import assert from "node:assert/strict";
import {randomUUID} from "node:crypto";
import path from "node:path";

// All generated sources and accounts belong to the disposable T11 test database.
export async function exerciseJournalQueue({call,item,request,expect,sql,maker,checker,clinician,facility,chargeIntent,receiptIntent,journalFixture,date,key,pass,email,login,enroll,origin,password,makerSecret,root,access,writeFile,unlink,delay,journalQueueUI,setQueueFixtureCreated}) {
  const route="finance/source-journal-queue";
  const get=async(query="",actor=maker)=>item("GET",route+query,actor);
  const ids=Array.from({length:25},()=>randomUUID());
  // Clone a balanced real intent into synthetic sources to exercise more than one page.
  const values=ids.map(id=>`('${id}'::uuid)`).join(",");
  await sql(`INSERT INTO finance.posting_intents SELECT (jsonb_populate_record(NULL::finance.posting_intents, to_jsonb(i) || jsonb_build_object('id',v.id,'source_key','queue-test:'||v.id::text,'created_at',now()))).* FROM finance.posting_intents i CROSS JOIN (VALUES ${values}) AS v(id) WHERE i.id='${chargeIntent.id}'::uuid;`);
  const create=async(id)=>item("POST","finance/journals",maker,{source_kind:"intent",source_id:id,period_id:journalFixture.journal_period_id,accounting_date:date(0),reason:"Synthetic queue verification reason",evidence_ref:"SYN-QUEUE",idempotency_key:key()},201);
  const draft=await create(ids[0]); let submitted=await create(ids[1]); submitted=await item("POST",`finance/journals/${submitted.id}/submit`,maker,{version:submitted.version});
  const snapshotSql=`SELECT row_to_json(t)::text FROM (SELECT (SELECT count(*) FROM finance.journals) journal_count,(SELECT count(*) FROM finance.journal_history) history_count,(SELECT count(*) FROM finance.posting_intents) intent_count,(SELECT count(*) FROM finance.settlement_intents) settlement_count) t;`;
  const before=await sql(snapshotSql);
  const base=await get(); assert.ok(Number.isFinite(Date.parse(base.checked_at))); assert.equal(base.limit,20); assert.equal(base.offset,0); assert.ok(base.has_more); assert.equal(base.items.length,20);
  assert.deepEqual(Object.keys(base.counts).sort(),["approved","draft","none","posted","reversed","submitted","withdraw_pending"]);
  for(const field of ["none","draft","submitted","approved","withdraw_pending"]) assert.ok(base.counts[field]>0,`missing ${field}`);
  const all=[]; let offset=0, page;
  do { page=await get(`?limit=20&offset=${offset}`); assert.deepEqual(page.counts,base.counts); all.push(...page.items); offset+=20; } while(page.has_more && offset < 200);
  assert.equal(new Set(all.map(x=>x.source_kind+":"+x.source_id)).size,all.length);
  assert.equal(all.length,Object.values(base.counts).reduce((a,b)=>a+b,0));
  for (const row of all) { assert.deepEqual(Object.keys(row).sort(),["journal","source_created_at","source_id","source_kind"]); assert.ok(Number.isFinite(Date.parse(row.source_created_at))); if(row.journal) assert.deepEqual(Object.keys(row.journal).sort(),["accounting_date","id","period_id","status","version"]); }
  const expected=new Map(all.map(x=>[x.source_kind+":"+x.source_id,x]));
  assert.equal(expected.get(`intent:${chargeIntent.id}`).journal.status,"approved");
  assert.equal(expected.get(`settlement:${receiptIntent.id}`).journal.status,"withdraw_pending");
  assert.equal(expected.get(`intent:${ids[0]}`).journal.status,"draft"); assert.equal(expected.get(`intent:${ids[1]}`).journal.status,"submitted");
  assert.equal(expected.get(`intent:${journalFixture.journal_spare_intent_id}`).journal,null); // historical cancelled and withdrawn do not bind the source
  for(const kind of ["all","intent","settlement"]) for(const status of ["all","none","draft","submitted","approved","withdraw_pending","posted","reversed"]) {
    const filtered=[]; let p=0; do { page=await get(`?kind=${kind}&status=${status}&limit=20&offset=${p}`); assert.deepEqual(page.counts,base.counts); filtered.push(...page.items);p+=20; } while(page.has_more && p<200);
    const wanted=all.filter(x=>(kind==="all"||x.source_kind===kind)&&(status==="all"||(x.journal?.status??"none")===status));
    assert.deepEqual(filtered.map(x=>x.source_kind+":"+x.source_id),wanted.map(x=>x.source_kind+":"+x.source_id),`${kind}/${status}`);
  }
  assert.equal(await sql(snapshotSql),before, "reading queue must not create or change domain rows");
  pass("source journal queue returns accurate counts, independent filters and complete pagination for both source types and all statuses");
  expect(await request("GET",route),401,"anonymous queue"); await call("GET",route,clinician,undefined,403);
  for(const query of ["?kind=wrong","?status=cancelled","?status=withdrawn","?limit=0","?offset=-1"]) await call("GET",route+query,maker,undefined,422);
  const foreignUser=randomUUID(),foreignFacility=randomUUID();
  await sql(`INSERT INTO iam.users(id,email,name,password_hash,role,facility_id,unit_id,active) SELECT '${foreignUser}'::uuid,'${email("queue-foreign")}','Synthetic Foreign Queue',password_hash,'admin','${foreignFacility}'::uuid,'${randomUUID()}'::uuid,true FROM iam.users WHERE id='${maker.user.id}'::uuid;`);
  const foreign=await login(email("queue-foreign")); await enroll(foreign); const empty=await get("",foreign); assert.equal(empty.items.length,0); assert.equal(Object.values(empty.counts).reduce((a,b)=>a+b,0),0);
  const auditRows=JSON.parse(await sql(`SELECT coalesce(json_agg(json_build_object('actor',actor_id,'facility',facility_id,'object_type',object_type,'request_id',request_id,'details',details)),'[]'::json)::text FROM audit.events WHERE action='finance.source_journal_queue.read' AND facility_id='${facility}'::uuid;`));
  assert.ok(auditRows.some(a=>a.actor===maker.user.id&&a.object_type==="finance_source_journal_queue"&&a.request_id)); assert.ok(auditRows.every(a=>a.actor!==clinician.user.id && JSON.stringify(a.details)==="{}"));
  await sql(`CREATE FUNCTION audit.synthetic_block_queue() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.action='finance.source_journal_queue.read' THEN RAISE EXCEPTION 'synthetic audit unavailable'; END IF; RETURN NEW; END $$; CREATE TRIGGER synthetic_block_queue BEFORE INSERT ON audit.events FOR EACH ROW EXECUTE FUNCTION audit.synthetic_block_queue();`);
  try {const result=await request("GET",route,{session:maker});expect(result,503,"queue audit failure");assert.equal(result.value.item,undefined);} finally {await sql("DROP TRIGGER synthetic_block_queue ON audit.events; DROP FUNCTION audit.synthetic_block_queue();");}
  pass("source journal queue enforces permissions, facility isolation, validation and audit fail-closed");
  if(journalQueueUI){
    const fixture=path.join(root,"work/t19-journal-queue-ui-fixture.json"), done=path.join(root,"work/t19-journal-queue-ui-done");
    await unlink(done).catch(()=>{});
    await writeFile(fixture,JSON.stringify({origin,email:email("maker"),password,totp_secret:makerSecret,intent_active_id:chargeIntent.id,settlement_active_id:receiptIntent.id,intent_free_id:journalFixture.journal_spare_intent_id,draft_id:ids[0],submitted_id:ids[1]}),{mode:0o600,flag:"wx"});
    setQueueFixtureCreated?.(true);
    try {console.log("JOURNAL_QUEUE_UI_READY "+origin);const deadline=Date.now()+15*60000;let complete=false;while(Date.now()<deadline){try{await access(done);complete=true;break;}catch{}await delay(1000);}if(!complete)throw Error("Synthetic queue UI handoff timed out");}
    finally {await unlink(fixture).catch(()=>{});setQueueFixtureCreated?.(false);await unlink(done).catch(()=>{});}
  }
}
