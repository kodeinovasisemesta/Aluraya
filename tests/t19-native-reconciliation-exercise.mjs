import assert from "node:assert/strict";
import {randomUUID} from "node:crypto";
import path from "node:path";

// Invoked only by the disposable T11 native reversal test database.
export async function exerciseNativeReconciliation({call,item,request,expect,sql,maker,checker,clinician,facility,chargeIntent,pass,root,origin,email,password,makerSecret,access,writeFile,unlink,delay,login,enroll,entry_reversed_id,entry_unreversed_id,entry_anomaly_id,setReconciliationFixtureCreated}) {
  const route=id=>`finance/native-ledger/${id}/reconciliation`;
  const inspect=async id=>item("GET",route(id),maker);
  const status=(result, code)=>result.checks.find(c=>c.code===code)?.status;
  const expectedCodes=["journal","source","owner_binding","entry_period","entry_balance","accounts","reversal","reversal_period"].sort();
  const validate=(result,id)=>{
    assert.equal(result.entry_id,id);assert.ok(Number.isFinite(Date.parse(result.checked_at)));
    assert.deepEqual(result.checks.map(c=>c.code).sort(),expectedCodes);
    assert.ok(result.checks.every(c=>["pass","fail","not_applicable"].includes(c.status) && c.label && c.detail));
    assert.ok(Array.isArray(result.limitations) && result.limitations.length>=2);
    assert.equal(result.has_discrepancy,result.checks.some(c=>c.status==="fail"));
  };

  // All entries below were created through the real internal posting writer.
  const normal=await inspect(entry_anomaly_id);validate(normal,entry_anomaly_id);assert.equal(normal.has_discrepancy,false);assert.equal(status(normal,"entry_balance"),"pass");assert.equal(status(normal,"reversal"),"pass");assert.equal(status(normal,"reversal_period"),"pass");
  const unreversed=await inspect(entry_unreversed_id);validate(unreversed,entry_unreversed_id);assert.equal(unreversed.has_discrepancy,false);assert.equal(status(unreversed,"reversal"),"not_applicable");
  const reversed=await inspect(entry_reversed_id);validate(reversed,entry_reversed_id);assert.equal(reversed.has_discrepancy,false);assert.equal(status(reversed,"reversal"),"pass");assert.equal(status(reversed,"reversal_period"),"pass");
  const differentPeriod=(await sql(`SELECT (e.period_id<>r.period_id)::text FROM finance.native_ledger_entries e JOIN finance.native_ledger_reversals r ON r.original_entry_id=e.id WHERE e.id='${entry_reversed_id}'::uuid;`)).trim();assert.equal(differentPeriod,"true");
  pass("reconciliation checks real writer entries with absent and cross-period reversals");

  expect(await request("GET",route(entry_reversed_id)),401,"anonymous reconciliation");
  await call("GET",route(entry_reversed_id),clinician,undefined,403);
  await call("GET",route("not-a-uuid"),maker,undefined,404);
  await call("GET",route(randomUUID()),maker,undefined,404);
  const foreignID=randomUUID(),foreignFacility=randomUUID();
  await sql(`INSERT INTO iam.users(id,email,name,password_hash,role,facility_id,unit_id,active) SELECT '${foreignID}'::uuid,'${email("recon-foreign")}','Synthetic reconciliation foreign',password_hash,'admin','${foreignFacility}'::uuid,'${randomUUID()}'::uuid,true FROM iam.users WHERE id='${maker.user.id}'::uuid;`);
  const foreign=await login(email("recon-foreign"));await enroll(foreign);await call("GET",route(entry_reversed_id),foreign,undefined,404);
  const snapshot=()=>sql(`SELECT jsonb_build_object('entry',(SELECT to_jsonb(e) FROM finance.native_ledger_entries e WHERE id='${entry_reversed_id}'::uuid),'journal',(SELECT to_jsonb(j) FROM finance.journals j JOIN finance.native_ledger_entries e ON e.journal_id=j.id WHERE e.id='${entry_reversed_id}'::uuid),'binding',(SELECT to_jsonb(b) FROM finance.gl_owner_bindings b JOIN finance.native_ledger_entries e ON e.binding_id=b.id WHERE e.id='${entry_reversed_id}'::uuid),'source',(SELECT to_jsonb(i) FROM finance.posting_intents i JOIN finance.native_ledger_entries e ON e.source_id=i.id WHERE e.id='${entry_reversed_id}'::uuid),'reversal',(SELECT to_jsonb(r) FROM finance.native_ledger_reversals r WHERE r.original_entry_id='${entry_reversed_id}'::uuid),'requests',(SELECT jsonb_agg(to_jsonb(q) ORDER BY request_key) FROM finance.native_reversal_requests q WHERE original_entry_id='${entry_reversed_id}'::uuid))::text;`);
  const before=await snapshot();await inspect(entry_reversed_id);assert.equal(await snapshot(),before,"reconciliation must not change domain records");
  await sql(`CREATE FUNCTION audit.synthetic_block_recon() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.action='finance.native_ledger.reconciliation.read' THEN RAISE EXCEPTION 'synthetic audit unavailable'; END IF; RETURN NEW; END $$; CREATE TRIGGER synthetic_block_recon BEFORE INSERT ON audit.events FOR EACH ROW EXECUTE FUNCTION audit.synthetic_block_recon();`);
  try{const res=await request("GET",route(entry_reversed_id),{session:maker});expect(res,503,"reconciliation audit failure");assert.equal(res.value.item,undefined);}finally{await sql("DROP TRIGGER synthetic_block_recon ON audit.events; DROP FUNCTION audit.synthetic_block_recon();");}
  assert.equal(await snapshot(),before,"audit failure must not change domain records");
  const audits=JSON.parse(await sql(`SELECT coalesce(json_agg(json_build_object('actor',actor_id,'facility',facility_id,'object_id',object_id,'details',details)),'[]'::json)::text FROM audit.events WHERE action='finance.native_ledger.reconciliation.read' AND facility_id='${facility}'::uuid;`));
  assert.ok(audits.some(a=>a.actor===maker.user.id&&a.object_id===entry_reversed_id));assert.ok(audits.every(a=>JSON.stringify(a.details)==="{}"));
  pass("reconciliation enforces authentication, facility, mandatory audit and read-only domain state");

  // Backups and corruption are confined to this run's isolated synthetic DB.
  await sql(`CREATE TABLE public.synthetic_recon_backup_entry AS SELECT id,lines FROM finance.native_ledger_entries WHERE id IN ('${entry_reversed_id}'::uuid,'${entry_anomaly_id}'::uuid);
CREATE TABLE public.synthetic_recon_backup_journal AS SELECT j.id,j.lines FROM finance.journals j JOIN finance.native_ledger_entries e ON e.journal_id=j.id WHERE e.id='${entry_reversed_id}'::uuid;
CREATE TABLE public.synthetic_recon_backup_binding AS SELECT b.id,b.owner_version FROM finance.gl_owner_bindings b JOIN finance.native_ledger_entries e ON e.binding_id=b.id WHERE e.id='${entry_reversed_id}'::uuid;
CREATE TABLE public.synthetic_recon_backup_source AS SELECT id,payload_hash FROM finance.posting_intents WHERE id='${chargeIntent.id}'::uuid;
CREATE TABLE public.synthetic_recon_backup_reversal AS SELECT id,lines FROM finance.native_ledger_reversals WHERE original_entry_id='${entry_reversed_id}'::uuid;
CREATE TABLE public.synthetic_recon_backup_account AS SELECT a.id,a.code FROM finance.accounts a JOIN finance.native_ledger_entries e ON e.id='${entry_reversed_id}'::uuid AND a.id=(e.lines->0->>'account_id')::uuid;`);
  const modifyEntry=async id=>sql(`BEGIN; ALTER TABLE finance.native_ledger_entries DISABLE TRIGGER protect_native_ledger_entry; UPDATE finance.native_ledger_entries SET lines=jsonb_set(lines,'{0,dr}',to_jsonb('99999999.9999'::text),false) WHERE id='${id}'::uuid; ALTER TABLE finance.native_ledger_entries ENABLE TRIGGER protect_native_ledger_entry; COMMIT;`);
  const restoreEntry=async()=>sql(`BEGIN; ALTER TABLE finance.native_ledger_entries DISABLE TRIGGER protect_native_ledger_entry; UPDATE finance.native_ledger_entries e SET lines=b.lines FROM public.synthetic_recon_backup_entry b WHERE e.id=b.id; ALTER TABLE finance.native_ledger_entries ENABLE TRIGGER protect_native_ledger_entry; COMMIT;`);
  try {
    await modifyEntry(entry_reversed_id);
    let bad=await inspect(entry_reversed_id);assert.equal(bad.has_discrepancy,true);assert.equal(status(bad,"journal"),"fail");assert.equal(status(bad,"entry_balance"),"fail");
    await restoreEntry();
    await sql(`UPDATE finance.posting_intents SET payload_hash='synthetic-corrupt-hash' WHERE id='${chargeIntent.id}'::uuid;`);
    bad=await inspect(entry_reversed_id);assert.equal(status(bad,"source"),"fail");
    await sql(`UPDATE finance.posting_intents i SET payload_hash=b.payload_hash FROM public.synthetic_recon_backup_source b WHERE i.id=b.id;`);
    await sql(`BEGIN; ALTER TABLE finance.gl_owner_bindings DISABLE TRIGGER protect_gl_owner_binding; UPDATE finance.gl_owner_bindings SET owner_version=owner_version+1 WHERE id=(SELECT id FROM public.synthetic_recon_backup_binding); ALTER TABLE finance.gl_owner_bindings ENABLE TRIGGER protect_gl_owner_binding; COMMIT;`);
    bad=await inspect(entry_reversed_id);assert.equal(status(bad,"owner_binding"),"fail");
    await sql(`BEGIN; ALTER TABLE finance.gl_owner_bindings DISABLE TRIGGER protect_gl_owner_binding; UPDATE finance.gl_owner_bindings x SET owner_version=b.owner_version FROM public.synthetic_recon_backup_binding b WHERE x.id=b.id; ALTER TABLE finance.gl_owner_bindings ENABLE TRIGGER protect_gl_owner_binding; COMMIT;`);
    await sql(`BEGIN; ALTER TABLE finance.native_ledger_reversals DISABLE TRIGGER protect_native_reversal; UPDATE finance.native_ledger_reversals SET lines=jsonb_set(lines,'{0,dr}',to_jsonb('99999999.9999'::text),false) WHERE original_entry_id='${entry_reversed_id}'::uuid; ALTER TABLE finance.native_ledger_reversals ENABLE TRIGGER protect_native_reversal; COMMIT;`);
    bad=await inspect(entry_reversed_id);assert.equal(status(bad,"reversal"),"fail");
    await sql(`BEGIN; ALTER TABLE finance.native_ledger_reversals DISABLE TRIGGER protect_native_reversal; UPDATE finance.native_ledger_reversals x SET lines=b.lines FROM public.synthetic_recon_backup_reversal b WHERE x.id=b.id; ALTER TABLE finance.native_ledger_reversals ENABLE TRIGGER protect_native_reversal; COMMIT;`);
    await sql(`BEGIN; ALTER TABLE finance.accounts DISABLE TRIGGER protect_account; UPDATE finance.accounts SET code='SYN_RECON_BAD_CODE' WHERE id=(SELECT id FROM public.synthetic_recon_backup_account); ALTER TABLE finance.accounts ENABLE TRIGGER protect_account; COMMIT;`);
    bad=await inspect(entry_reversed_id);assert.equal(status(bad,"accounts"),"fail");
    await sql(`BEGIN; ALTER TABLE finance.accounts DISABLE TRIGGER protect_account; UPDATE finance.accounts x SET code=b.code FROM public.synthetic_recon_backup_account b WHERE x.id=b.id; ALTER TABLE finance.accounts ENABLE TRIGGER protect_account; COMMIT;`);
    assert.equal((await inspect(entry_reversed_id)).has_discrepancy,false);
    pass("reconciliation identifies corrupted entry, source, owner binding, reversal and historical account code");

    // A concurrent account-code update remains uncommitted until after the
    // endpoint has read the entry/journal and is waiting for the account table.
    // REPEATABLE READ must retain the original snapshot for that final lookup.
    const lockName=`synthetic_recon_${randomUUID().replaceAll("-","")}`, holderName=`${lockName}_holder`, advisory=4815791021;
    const holder=sql(`SET application_name='${holderName}'; SELECT pg_advisory_lock(${advisory}); SELECT pg_sleep(120);`).catch(()=>{});
    let writer;
    try {
      let holderReady=false;for(let i=0;i<80;i++){if(Number(await sql(`SELECT count(*) FROM pg_stat_activity a JOIN pg_locks l ON l.pid=a.pid WHERE a.application_name='${holderName}' AND l.locktype='advisory' AND l.granted;`))>0){holderReady=true;break;}await delay(100);}
      assert.ok(holderReady,"synthetic advisory holder did not acquire lock");
      writer=sql(`SET application_name='${lockName}'; BEGIN; LOCK TABLE finance.accounts IN ACCESS EXCLUSIVE MODE; ALTER TABLE finance.accounts DISABLE TRIGGER protect_account; UPDATE finance.accounts SET code='SYN_RECON_RACE_CODE' WHERE id=(SELECT id FROM public.synthetic_recon_backup_account); SELECT pg_advisory_xact_lock(${advisory}); ALTER TABLE finance.accounts ENABLE TRIGGER protect_account; COMMIT;`);
      let locked=false;for(let i=0;i<80;i++){if(Number(await sql(`SELECT count(*) FROM pg_stat_activity WHERE application_name='${lockName}' AND wait_event_type='Lock' AND wait_event='advisory';`))>0){locked=true;break;}await delay(100);}
      assert.ok(locked,"synthetic account writer did not acquire table lock");
      const pending=inspect(entry_reversed_id);
      let waiting=false;for(let i=0;i<120;i++){if(Number(await sql(`SELECT count(*) FROM pg_stat_activity WHERE datname=current_database() AND wait_event_type='Lock' AND query ILIKE '%accounts%' AND application_name NOT IN ('${lockName}','${holderName}');`))>0){waiting=true;break;}await delay(100);}
      assert.ok(waiting,"reconciliation did not wait for the synthetic lock");
      await sql(`SELECT pg_cancel_backend(pid) FROM pg_stat_activity WHERE application_name='${holderName}';`);await holder;
      await writer;const during=await pending;assert.equal(during.has_discrepancy,false,"read must use snapshot from before concurrent commit");
      const next=await inspect(entry_reversed_id);assert.equal(status(next,"accounts"),"fail","new read must see the committed change");
      assert.ok(Date.parse(during.checked_at)<=Date.parse(next.checked_at),"snapshot timestamp must precede the later read");
    } finally {
      await sql(`SELECT pg_cancel_backend(pid) FROM pg_stat_activity WHERE application_name='${holderName}';`).catch(()=>{});
      await holder; if(writer) await writer.catch(()=>{});
      await sql(`BEGIN; ALTER TABLE finance.accounts DISABLE TRIGGER protect_account; UPDATE finance.accounts a SET code=b.code FROM public.synthetic_recon_backup_account b WHERE a.id=b.id; ALTER TABLE finance.accounts ENABLE TRIGGER protect_account; COMMIT;`);
    }
    pass("reconciliation keeps one repeatable-read snapshot while a concurrent transaction changes account identity");

    const accountID=(await sql("SELECT id FROM public.synthetic_recon_backup_account;")).trim();
    const account=await item("GET",`finance/accounts/${accountID}`,maker);
    assert.equal(account.status,"retired","preceding synthetic reversal test must retire this account");
    const retired=await inspect(entry_reversed_id);assert.equal(retired.has_discrepancy,false);assert.equal(status(retired,"accounts"),"pass");
    pass("retired account remains valid historical identity and is not treated as a discrepancy");

    if(process.argv.includes("--native-reconciliation-ui")) {
      const fixture=path.join(root,"work/t19-native-reconciliation-ui-fixture.json"),done=path.join(root,"work/t19-native-reconciliation-ui-done");
      await modifyEntry(entry_anomaly_id);await unlink(done).catch(()=>{});
      await writeFile(fixture,JSON.stringify({origin,email:email("maker"),password,totp_secret:makerSecret,entry_reversed_id,entry_unreversed_id,entry_anomaly_id}),{mode:0o600,flag:"wx"});
      setReconciliationFixtureCreated(true);
      try {console.log(`NATIVE_RECONCILIATION_UI_READY ${origin}`);const deadline=Date.now()+15*60000;let complete=false;while(Date.now()<deadline){try{await access(done);complete=true;break;}catch{}await delay(1000);}if(!complete)throw Error("Synthetic reconciliation UI handoff timed out");}
      finally {await unlink(fixture).catch(()=>{});await unlink(done).catch(()=>{});setReconciliationFixtureCreated(false);await restoreEntry();}
    }
  } finally {
    await restoreEntry();
    await sql(`UPDATE finance.posting_intents i SET payload_hash=b.payload_hash FROM public.synthetic_recon_backup_source b WHERE i.id=b.id;
BEGIN; ALTER TABLE finance.gl_owner_bindings DISABLE TRIGGER protect_gl_owner_binding; UPDATE finance.gl_owner_bindings x SET owner_version=b.owner_version FROM public.synthetic_recon_backup_binding b WHERE x.id=b.id; ALTER TABLE finance.gl_owner_bindings ENABLE TRIGGER protect_gl_owner_binding; COMMIT;
BEGIN; ALTER TABLE finance.native_ledger_reversals DISABLE TRIGGER protect_native_reversal; UPDATE finance.native_ledger_reversals x SET lines=b.lines FROM public.synthetic_recon_backup_reversal b WHERE x.id=b.id; ALTER TABLE finance.native_ledger_reversals ENABLE TRIGGER protect_native_reversal; COMMIT;
BEGIN; ALTER TABLE finance.accounts DISABLE TRIGGER protect_account; UPDATE finance.accounts x SET code=b.code FROM public.synthetic_recon_backup_account b WHERE x.id=b.id; ALTER TABLE finance.accounts ENABLE TRIGGER protect_account; COMMIT;
DROP TABLE public.synthetic_recon_backup_entry,public.synthetic_recon_backup_journal,public.synthetic_recon_backup_binding,public.synthetic_recon_backup_source,public.synthetic_recon_backup_reversal,public.synthetic_recon_backup_account;`);
  }
}
