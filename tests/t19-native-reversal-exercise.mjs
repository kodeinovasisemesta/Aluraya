import { removeLegacyIdentity } from "./t19-legacy-identity-fixture.mjs";
import assert from "node:assert/strict";
import {randomUUID} from "node:crypto";
import {spawn} from "node:child_process";
import path from "node:path";
import os from "node:os";
import { mkdtemp, readdir, copyFile, rm } from "node:fs/promises";

// Real charge and settlement owner data in a disposable T11 database only.
export async function exerciseNativeReversal({call,item,request,expect,sql,maker,checker,clinician,facility,chargeIntent,receiptIntent,journalFixture,date,key,pass,env,dbURL,root,origin,email,password,makerSecret,access,writeFile,unlink,delay,nativeReversalUI,login,enroll,command,setReversalFixtureCreated,setReconciliationFixtureCreated,setMovementFixtureCreated,setProposalFixtureCreated}) {
  const base="finance/journals";
  let settlement=await item("GET",`${base}/${journalFixture.journal_draft_id}`,maker);
  settlement=await item("POST",`${base}/${settlement.id}/submit`,maker,{version:settlement.version});
  settlement=await item("POST",`${base}/${settlement.id}/approve`,checker,{version:settlement.version});
  assert.equal(settlement.source_id,receiptIntent.id);
  const labels=["audit","race_cancel","race_reversal","retire","snapshot"];
  const clones=Object.fromEntries(labels.map(label=>[label,randomUUID()]));
  const values=Object.values(clones).map(id=>`('${id}'::uuid)`).join(",");
  await sql(`INSERT INTO finance.posting_intents SELECT (jsonb_populate_record(NULL::finance.posting_intents,to_jsonb(i)||jsonb_build_object('id',v.id,'source_key','synthetic.reversal:'||v.id::text,'created_at',now()))).* FROM finance.posting_intents i CROSS JOIN (VALUES ${values}) v(id) WHERE i.id='${chargeIntent.id}'::uuid;`);
  const journals={charge:journalFixture.journal_approved_id,settlement:settlement.id};
  for(const label of labels){
    let j=await item("POST",base,maker,{source_kind:"intent",source_id:clones[label],period_id:journalFixture.journal_period_id,accounting_date:date(0),reason:"Synthetic reversal journal fixture",evidence_ref:"SYN-REVERSAL-TEST",idempotency_key:key()},201);
    j=await item("POST",`${base}/${j.id}/submit`,maker,{version:j.version});j=await item("POST",`${base}/${j.id}/approve`,checker,{version:j.version});journals[label]=j.id;
  }
  const periods={};
  for(const [label,days] of [["normal",10],["cancel",20],["race_cancel",30],["race_reversal",40],["snapshot",50]]){
    let p=await item("POST","finance/periods",maker,{code:`SYN_REV_${label.toUpperCase()}`,name:`Synthetic reversal ${label}`,start_date:date(days),end_date:date(days+1)},201);
    p=await item("POST",`finance/periods/${p.id}/submit`,maker,{version:p.version});p=await item("POST",`finance/periods/${p.id}/approve`,checker,{version:p.version});periods[label]={id:p.id,date:date(days)};
  }
  const fixture={facility,maker:maker.user.id,checker:checker.user.id,clinician:clinician.user.id,journals,periods};
  const commandEnv={...env,TEST_DATABASE_URL:dbURL(process.env.MIGRATOR_DATABASE_URL),ALURAYA_SYNTHETIC_REVERSAL_FIXTURE:JSON.stringify(fixture),ALURAYA_NATIVE_REVERSAL_TEST:"1",ALURAYA_SYNTHETIC_RUNTIME_DSN:dbURL(process.env.DATABASE_URL)};
  const selector=process.argv.includes("--reversal-proposals") ? "^TestNativeReversalIntegration/atomic_exact_inversion_and_idempotency$" : "^TestNativeReversalIntegration$";
  const args=["test","-tags","aluraya_testfixture","./internal/modules/finance","-run",selector,"-count=1","-v"];
  await new Promise((resolve,reject)=>{
    const child=spawn("go",args,{cwd:path.join(root,"backend"),env:commandEnv,stdio:["ignore","pipe","pipe"]});
    let output=""; child.stdout.on("data",v=>{output=(output+v).slice(-30000)});child.stderr.on("data",v=>{output=(output+v).slice(-30000)});
    child.once("error",()=>reject(Error("Synthetic Go reversal integration test could not start")));child.once("close",code=>{if(code===0){console.log(output);resolve();}else reject(Error("Synthetic native reversal Go integration failed:\n"+output));});
  });
  const entryID=async id=>(await sql(`SELECT id FROM finance.native_ledger_entries WHERE journal_id='${id}'::uuid;`)).trim();
  const entry_reversed_id=await entryID(journals.charge),entry_unreversed_id=await entryID(journals.settlement);
  assert.match(entry_reversed_id,/^[0-9a-f-]{36}$/);assert.match(entry_unreversed_id,/^[0-9a-f-]{36}$/);
  // Upgrade a populated v68 database so existing reversal and idempotency
  // records are verified byte-for-byte, not just an empty migration.
  assert.equal((await sql("SELECT max(version) FROM platform.schema_migrations;")).trim(),"68");
  const persisted=()=>sql(`SELECT jsonb_build_object('entries',coalesce((SELECT jsonb_agg(to_jsonb(e) ORDER BY id) FROM finance.native_ledger_entries e),'[]'::jsonb),'reversals',coalesce((SELECT jsonb_agg(to_jsonb(r) ORDER BY id) FROM finance.native_ledger_reversals r),'[]'::jsonb),'requests',coalesce((SELECT jsonb_agg(to_jsonb(q) ORDER BY request_key) FROM finance.native_reversal_requests q),'[]'::jsonb))::text;`);
  const beforeUpgrade=await persisted();
  // Return the synthetic database to the unmodified pre-85 identity schema.
  if (!process.argv.includes("--proposal-execution")) await removeLegacyIdentity(sql);
  if(process.argv.includes("--reversal-proposals")) {
    const directory=await mkdtemp(path.join(os.tmpdir(),"aluraya-proposal-migrations-"));
    try {
      for(const file of await readdir(env.MIGRATIONS_DIR)) if(/^0*\d+_.*\.up\.sql$/.test(file) && Number(file.split("_")[0])<=71) await copyFile(path.join(env.MIGRATIONS_DIR,file),path.join(directory,file));
      await command("go",["run","./cmd/migrate"],{commandEnv:{...env,MIGRATIONS_DIR:directory,DATABASE_URL:dbURL(process.env.MIGRATOR_DATABASE_URL)},cwd:path.join(root,"backend")});
      assert.equal((await sql("SELECT max(version) FROM platform.schema_migrations;")).trim(),"71"); assert.equal(await persisted(),beforeUpgrade,"upgrade through 71 preserves recorded ledger");
      const principals=()=>sql("SELECT md5(coalesce((SELECT jsonb_agg(jsonb_build_object('id',id,'role',role,'facility_id',facility_id,'active',active) ORDER BY id)::text FROM iam.users),'[]'));");
      const priorPrincipals=await principals();
      if(process.argv.includes("--proposal-execution")) {
        for(const file of await readdir(env.MIGRATIONS_DIR)) if(/^0*72_.*\.up\.sql$/.test(file)) await copyFile(path.join(env.MIGRATIONS_DIR,file),path.join(directory,file));
      }
      await command("go",["run","./cmd/migrate"],{commandEnv:{...env,...(process.argv.includes("--proposal-execution")?{MIGRATIONS_DIR:directory}:{}),DATABASE_URL:dbURL(process.env.MIGRATOR_DATABASE_URL)},cwd:path.join(root,"backend")});
      assert.equal((await sql("SELECT count(*) FROM platform.schema_migrations WHERE version=72;")).trim(),"1"); assert.equal(await persisted(),beforeUpgrade,"upgrade 71→72 preserves ledger"); assert.equal(await principals(),priorPrincipals,"upgrade 71→72 preserves users and roles");
      assert.equal((await sql("SELECT count(*) FROM finance.reversal_proposals;")).trim(),"0");
      pass("migration 71 to 72 preserves populated ledger and reversal");
    } finally {await rm(directory,{recursive:true,force:true});}
  } else if(process.argv.includes("--native-movements")) {
    const directory=await mkdtemp(path.join(os.tmpdir(),"aluraya-movement-migrations-"));
    try {
      for(const file of await readdir(env.MIGRATIONS_DIR)) if(/^0*\d+_.*\.up\.sql$/.test(file) && Number(file.split("_")[0])<=69) await copyFile(path.join(env.MIGRATIONS_DIR,file),path.join(directory,file));
      await command("go",["run","./cmd/migrate"],{commandEnv:{...env,MIGRATIONS_DIR:directory,DATABASE_URL:dbURL(process.env.MIGRATOR_DATABASE_URL)},cwd:path.join(root,"backend")});
      assert.equal((await sql("SELECT max(version) FROM platform.schema_migrations;")).trim(),"69");assert.equal(await persisted(),beforeUpgrade,"upgrade 68→69 preserves populated ledger");
      await command("go",["run","./cmd/migrate"],{commandEnv:{...env,DATABASE_URL:dbURL(process.env.MIGRATOR_DATABASE_URL)},cwd:path.join(root,"backend")});
      assert.equal((await sql("SELECT count(*) FROM platform.schema_migrations WHERE version=70;")).trim(),"1");assert.equal(await persisted(),beforeUpgrade,"upgrade 69→70 preserves populated ledger");
      pass("migration 69 to 70 preserves recorded native entries and reversals");
    } finally {await rm(directory,{recursive:true,force:true});}
  } else {
    await command("go",["run","./cmd/migrate"],{commandEnv:{...env,DATABASE_URL:dbURL(process.env.MIGRATOR_DATABASE_URL)},cwd:path.join(root,"backend")});
  }
  assert.equal((await sql("SELECT count(*) FROM platform.schema_migrations WHERE version=69;")).trim(),"1");
  assert.equal(await persisted(),beforeUpgrade,"upgrade 68→69 must preserve ledger, reversal and requests");
  const badKey=randomUUID(),validKey=randomUUID();
  await sql(`DO $$ BEGIN INSERT INTO finance.native_reversal_requests(facility_id,actor_id,request_key,payload_hash,original_entry_id,reversal_id,created_at) SELECT facility_id,'${checker.user.id}'::uuid,'${badKey}'::uuid,payload_hash,original_entry_id,reversal_id,now() FROM finance.native_reversal_requests WHERE original_entry_id='${entry_reversed_id}'::uuid LIMIT 1; RAISE EXCEPTION 'actor mismatch accepted'; EXCEPTION WHEN check_violation THEN NULL; END $$;`);
  assert.equal((await sql(`SELECT count(*) FROM finance.native_reversal_requests WHERE request_key='${badKey}'::uuid;`)).trim(),"0");
  await sql(`INSERT INTO finance.native_reversal_requests(facility_id,actor_id,request_key,payload_hash,original_entry_id,reversal_id,created_at) SELECT facility_id,actor_id,'${validKey}'::uuid,payload_hash,original_entry_id,reversal_id,now() FROM finance.native_reversal_requests WHERE original_entry_id='${entry_reversed_id}'::uuid LIMIT 1;`);
  assert.equal((await sql(`SELECT count(*) FROM finance.native_reversal_requests WHERE request_key='${validKey}'::uuid;`)).trim(),"1");
  pass("migration 68 to 69 preserves recorded entries and rejects mismatched reversal request actor");
  const route=id=>`finance/native-ledger/${id}/reversal`;
  expect(await request("GET",route(entry_reversed_id)),401,"anonymous reversal");
  await call("GET",route(entry_reversed_id),clinician,undefined,403);
  assert.equal((await call("GET",route(entry_unreversed_id),maker)).item,null);
  const reversal=(await call("GET",route(entry_reversed_id),maker)).item;
  assert.equal(reversal.original_entry_id,entry_reversed_id);assert.ok(reversal.lines.length>0);
  await call("GET",route(randomUUID()),maker,undefined,404);
  const foreignID=randomUUID(),foreignFacility=randomUUID();
  await sql(`INSERT INTO iam.users(id,email,name,password_hash,role,facility_id,unit_id,active) SELECT '${foreignID}'::uuid,'${email("rev-foreign")}','Synthetic reversal foreign',password_hash,'admin','${foreignFacility}'::uuid,'${randomUUID()}'::uuid,true FROM iam.users WHERE id='${maker.user.id}'::uuid;`);
  const foreign=await login(email("rev-foreign")); await enroll(foreign);
  await call("GET",route(entry_reversed_id),foreign,undefined,404);
  await sql(`CREATE FUNCTION audit.synthetic_block_reversal_read() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.action='finance.native_ledger.reversal.read' THEN RAISE EXCEPTION 'synthetic audit unavailable'; END IF; RETURN NEW; END $$; CREATE TRIGGER synthetic_block_reversal_read BEFORE INSERT ON audit.events FOR EACH ROW EXECUTE FUNCTION audit.synthetic_block_reversal_read();`);
  try{const res=await request("GET",route(entry_reversed_id),{session:maker});expect(res,503,"reversal audit failure");assert.equal(res.value.item,undefined);}finally{await sql("DROP TRIGGER synthetic_block_reversal_read ON audit.events; DROP FUNCTION audit.synthetic_block_reversal_read();");}
  const auditRows=await sql(`SELECT coalesce(jsonb_agg(details)::text,'[]') FROM audit.events WHERE action LIKE 'finance.native_ledger.reversal%';`);
  assert.ok(!auditRows.includes("Synthetic reversal correction reason") && !auditRows.includes("SYN-REV-EVIDENCE"),"generic audit must not expose reversal narratives");
  pass("reversal reads, facility isolation, audit fail-closed and minimal audit metadata");
  if(process.argv.includes("--native-reconciliation")) {
    const {exerciseNativeReconciliation} = await import("./t19-native-reconciliation-exercise.mjs");
    const entry_anomaly_id=await entryID(journals.snapshot);
    assert.match(entry_anomaly_id,/^[0-9a-f-]{36}$/);
    await exerciseNativeReconciliation({call,item,request,expect,sql,maker,checker,clinician,facility,chargeIntent,pass,root,origin,email,password,makerSecret,access,writeFile,unlink,delay,login,enroll,entry_reversed_id,entry_unreversed_id,entry_anomaly_id,setReconciliationFixtureCreated});
    if(process.argv.includes("--facility-reconciliation")) {
      const {exerciseFacilityReconciliation}=await import("./t19-facility-reconciliation-exercise.mjs");
      await exerciseFacilityReconciliation({call,item,request,expect,sql,maker,checker,clinician,facility,chargeIntent,receiptIntent,pass,root,origin,email,password,makerSecret,access,writeFile,unlink,delay,login,enroll,entry_reversed_id,entry_unreversed_id,entry_anomaly_id,setReconciliationFixtureCreated});
    }
  }
  if(process.argv.includes("--native-movements")) {
    const {exerciseNativeMovements}=await import("./t19-native-movements-exercise.mjs");
    await exerciseNativeMovements({call,item,request,expect,sql,maker,checker,clinician,facility,chargeIntent,pass,root,origin,email,password,makerSecret,access,writeFile,unlink,delay,login,enroll,entry_reversed_id,entry_unreversed_id,original_period_id:journalFixture.journal_period_id,reversal_period_id:periods.normal.id,setMovementFixtureCreated});
  }
  if(process.argv.includes("--reversal-proposals")){
    const {exerciseReversalProposals}=await import("./t19-reversal-proposals-exercise.mjs");
    const entry_ui_id=await entryID(journals.snapshot);
    const executionFixtures={cancelEntry:await entryID(journals.race_cancel),cancelPeriod:periods.cancel,reopenEntry:await entryID(journals.race_reversal),reopenPeriod:periods.race_reversal,periodRaceEntry:await entryID(journals.audit),periodRacePeriod:periods.race_cancel,retireEntry:await entryID(journals.retire)};
    await exerciseReversalProposals({call,item,request,expect,sql,maker,checker,clinician,facility,pass,root,origin,email,password,makerSecret,access,writeFile,unlink,delay,login,enroll,key,date,entry_reversed_id,entry_unreversed_id,entry_ui_id,period:periods.normal,setProposalFixtureCreated,command,env,dbURL,executionFixtures});
  }
  if(nativeReversalUI){
    const fixturePath=path.join(root,"work/t19-native-reversal-ui-fixture.json"),done=path.join(root,"work/t19-native-reversal-ui-done");
    await unlink(done).catch(()=>{}); await writeFile(fixturePath,JSON.stringify({origin,email:email("maker"),password,totp_secret:makerSecret,entry_reversed_id,entry_unreversed_id}),{mode:0o600,flag:"wx"});
    setReversalFixtureCreated(true);
    try{console.log("NATIVE_REVERSAL_UI_READY "+origin); const deadline=Date.now()+15*60000;let complete=false;while(Date.now()<deadline){try{await access(done);complete=true;break;}catch{}await delay(1000);}if(!complete)throw Error("Synthetic reversal UI handoff timed out");}
    finally{await unlink(fixturePath).catch(()=>{});await unlink(done).catch(()=>{});setReversalFixtureCreated(false);}
  }
}
