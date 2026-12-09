import assert from "node:assert/strict";

// This exercise is invoked only inside the disposable synthetic database.
// The migrator simulates future trusted binding writers; the runtime never gains
// write access, and no binding represents a real posting or delivery.
export async function exerciseGLOwnerGuard({call,item,sql,maker,checker,facility,owner,randomUUID,email,login,enroll,pass,delay}) {
  const route = "finance/gl-owner";
  owner = await item("POST", `${route}/submit`, maker, {version:owner.version});
  owner = await item("POST", `${route}/approve`, checker, {version:owner.version});
  const before = await call("GET",route,maker);
  assert.equal(before.guard.locked,false); assert.equal(before.guard.binding_count,0); assert.ok(Number.isFinite(Date.parse(before.guard.checked_at)));
  function binding(o, {fid=o.facility_id, ownerID=o.id, version=o.version, mode=o.mode, kind=mode === "native" ? "native_posting" : "erp_delivery", id=randomUUID(), source=randomUUID()} = {}) {
    return `INSERT INTO finance.gl_owner_bindings(id,facility_id,owner_id,owner_version,mode,binding_kind,source_kind,source_id,created_at) VALUES('${id}'::uuid,'${fid}'::uuid,'${ownerID}'::uuid,${version},'${mode}','${kind}','synthetic.guard','${source}'::uuid,now());`;
  }
  async function fails(input, description) { let ok=false; try { await sql(input); ok=true; } catch {} assert.equal(ok,false,description); }
  await fails(`SET ROLE aluraya_runtime; ${binding(owner)}`,"runtime may not invent a GL binding");
  await fails(`SET ROLE aluraya_migrator; ${binding(owner,{version:owner.version-1})}`,"old owner version must be rejected");
  await fails(`SET ROLE aluraya_migrator; ${binding(owner,{mode:"erp",kind:"erp_delivery"})}`,"incorrect owner mode must be rejected");
  await fails(`SET ROLE aluraya_migrator; ${binding(owner,{fid:randomUUID()})}`,"foreign facility must be rejected");
  const appName=`gl_guard_bind_${randomUUID().replaceAll("-","")}`;
  const bindFirst = sql(`SET application_name='${appName}'; BEGIN; SET LOCAL ROLE aluraya_migrator; ${binding(owner)} SELECT pg_sleep(2); COMMIT;`);
  let sleeping=false;
  for(let i=0;i<100;i++){ if(Number(await sql(`SELECT count(*) FROM pg_stat_activity WHERE application_name='${appName}' AND wait_event='PgSleep';`))===1){sleeping=true;break;} await delay(30); }
  assert.ok(sleeping,"binding transaction must hold owner lock before racing direct update");
  const updateSQL = `BEGIN; SET LOCAL ROLE aluraya_runtime; UPDATE finance.gl_owner_decisions SET status='draft',submitted_by=NULL,reviewed_by=NULL,reviewed_at=NULL,last_edited_by='${maker.user.id}'::uuid,version=version+1,updated_at=now() WHERE id='${owner.id}'::uuid; COMMIT;`;
  const [bound, blocked] = await Promise.allSettled([bindFirst,sql(updateSQL)]);
  assert.equal(bound.status,"fulfilled"); assert.equal(blocked.status,"rejected","direct runtime UPDATE begun before binding commit must be rejected");
  const checked=await call("GET",route,maker); assert.equal(checked.item.status,"approved"); assert.equal(checked.guard.locked,true); assert.equal(checked.guard.binding_count,1);
  await call("POST",`${route}/reopen`,maker,{version:owner.version,reason:"Synthetic stale snapshot owner reopen"},409);
  await fails(`SET ROLE aluraya_migrator; UPDATE finance.gl_owner_bindings SET source_kind='synthetic.modified' WHERE owner_id='${owner.id}'::uuid;`,"binding update must be rejected");
  await fails(`SET ROLE aluraya_migrator; DELETE FROM finance.gl_owner_bindings WHERE owner_id='${owner.id}'::uuid;`,"binding delete must be rejected");
  pass("binding first blocks stale API reopen and direct runtime update; privileged bindings are immutable");

  const otherFacility=randomUUID(), otherMakerID=randomUUID(), otherCheckerID=randomUUID(), otherUnit=randomUUID();
  await sql(`INSERT INTO iam.users(id,email,name,password_hash,role,facility_id,unit_id,active) SELECT '${otherMakerID}'::uuid,'${email("guard-maker")}','Synthetic Guard Maker',password_hash,'admin','${otherFacility}'::uuid,'${otherUnit}'::uuid,true FROM iam.users WHERE id='${maker.user.id}'::uuid; INSERT INTO iam.users(id,email,name,password_hash,role,facility_id,unit_id,active) SELECT '${otherCheckerID}'::uuid,'${email("guard-checker")}','Synthetic Guard Reviewer',password_hash,'admin','${otherFacility}'::uuid,'${otherUnit}'::uuid,true FROM iam.users WHERE id='${maker.user.id}'::uuid;`);
  const otherMaker=await login(email("guard-maker")), otherChecker=await login(email("guard-checker")); await enroll(otherMaker); await enroll(otherChecker);
  let other=await item("POST",route,otherMaker,{mode:"erp",reason:"Synthetic isolated ERP owner decision",evidence_ref:"SYN-ERP-GUARD"},201);
  other=await item("POST",`${route}/submit`,otherMaker,{version:other.version}); other=await item("POST",`${route}/approve`,otherChecker,{version:other.version});
  const isolated=await call("GET",route,otherMaker); assert.equal(isolated.guard.locked,false); assert.equal(isolated.guard.binding_count,0);
  await sql(`CREATE FUNCTION audit.synthetic_block_guard_reopen() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.action='finance.gl_owner.reopen' THEN RAISE EXCEPTION 'synthetic audit unavailable'; END IF; RETURN NEW; END $$; CREATE TRIGGER synthetic_block_guard_reopen BEFORE INSERT ON audit.events FOR EACH ROW EXECUTE FUNCTION audit.synthetic_block_guard_reopen();`);
  try { await call("POST",`${route}/reopen`,otherMaker,{version:other.version,reason:"Synthetic audit rollback guard check"},503); }
  finally {await sql("DROP TRIGGER synthetic_block_guard_reopen ON audit.events; DROP FUNCTION audit.synthetic_block_guard_reopen();");}
  assert.equal((await item("GET",route,otherMaker)).status,"approved");
  const appName2=`gl_guard_reopen_${randomUUID().replaceAll("-","")}`;
  const reopenFirst=sql(`SET application_name='${appName2}'; BEGIN; SET LOCAL ROLE aluraya_runtime; UPDATE finance.gl_owner_decisions SET status='draft',submitted_by=NULL,reviewed_by=NULL,reviewed_at=NULL,last_edited_by='${otherMaker.user.id}'::uuid,version=version+1,updated_at=now() WHERE id='${other.id}'::uuid; SELECT pg_sleep(2); COMMIT;`);
  sleeping=false;
  for(let i=0;i<100;i++){ if(Number(await sql(`SELECT count(*) FROM pg_stat_activity WHERE application_name='${appName2}' AND wait_event='PgSleep';`))===1){sleeping=true;break;} await delay(30); }
  assert.ok(sleeping,"reopen transaction must hold owner lock before racing binding");
  const [reopened, rejectedBinding]=await Promise.allSettled([reopenFirst,sql(`SET ROLE aluraya_migrator; ${binding(other)}`)]);
  assert.equal(reopened.status,"fulfilled"); assert.equal(rejectedBinding.status,"rejected","binding begun before reopen commit must not bind a draft");
  const state=await call("GET",route,otherMaker); assert.equal(state.item.status,"draft"); assert.equal(state.guard.locked,false);
  pass("other facility is isolated; audit failure rolls back reopen; reopen first prevents stale ERP binding");

  // Direct runtime SQL must fail closed under REPEATABLE READ even if its
  // statement snapshot was established before a new binding was committed.
  const rrFacility=randomUUID(), rrOwner=randomUUID(), rrMaker=randomUUID(), rrChecker=randomUUID(), rrUnit=randomUUID();
  await sql(`INSERT INTO iam.users(id,email,name,password_hash,role,facility_id,unit_id,active) SELECT '${rrMaker}'::uuid,'${email("guard-rr-maker")}','Synthetic RR Maker',password_hash,'admin','${rrFacility}'::uuid,'${rrUnit}'::uuid,true FROM iam.users WHERE id='${maker.user.id}'::uuid; INSERT INTO iam.users(id,email,name,password_hash,role,facility_id,unit_id,active) SELECT '${rrChecker}'::uuid,'${email("guard-rr-checker")}','Synthetic RR Reviewer',password_hash,'admin','${rrFacility}'::uuid,'${rrUnit}'::uuid,true FROM iam.users WHERE id='${maker.user.id}'::uuid; INSERT INTO finance.gl_owner_decisions(id,facility_id,mode,reason,evidence_ref,status,version,created_by,last_edited_by,created_at,updated_at) VALUES('${rrOwner}'::uuid,'${rrFacility}'::uuid,'native','Synthetic stale snapshot owner decision','SYN-RR','draft',1,'${rrMaker}'::uuid,'${rrMaker}'::uuid,now(),now()); UPDATE finance.gl_owner_decisions SET status='submitted',version=2,submitted_by='${rrMaker}'::uuid,updated_at=now() WHERE id='${rrOwner}'::uuid; UPDATE finance.gl_owner_decisions SET status='approved',version=3,reviewed_by='${rrChecker}'::uuid,reviewed_at=now(),updated_at=now() WHERE id='${rrOwner}'::uuid;`);
  const rr={id:rrOwner,facility_id:rrFacility,version:3,mode:"native"};
  const appName3=`gl_guard_rr_${randomUUID().replaceAll("-","")}`;
  const staleReopen=sql(`SET application_name='${appName3}'; BEGIN ISOLATION LEVEL REPEATABLE READ; SET LOCAL ROLE aluraya_runtime; SELECT count(*) FROM finance.gl_owner_bindings WHERE facility_id='${rrFacility}'::uuid; SELECT pg_sleep(2); UPDATE finance.gl_owner_decisions SET status='draft',submitted_by=NULL,reviewed_by=NULL,reviewed_at=NULL,last_edited_by='${rrMaker}'::uuid,version=version+1,updated_at=now() WHERE id='${rrOwner}'::uuid; COMMIT;`);
  sleeping=false;
  for(let i=0;i<100;i++){ if(Number(await sql(`SELECT count(*) FROM pg_stat_activity WHERE application_name='${appName3}' AND wait_event='PgSleep';`))===1){sleeping=true;break;} await delay(30); }
  assert.ok(sleeping,"repeatable-read transaction must establish snapshot before binding");
  await sql(`SET ROLE aluraya_migrator; ${binding(rr)}`);
  const rrResult=await Promise.allSettled([staleReopen]);
  assert.equal(rrResult[0].status,"rejected","repeatable-read reopen with stale snapshot must fail closed");
  assert.equal((await sql(`SELECT status FROM finance.gl_owner_decisions WHERE id='${rrOwner}'::uuid;`)).trim(),"approved");
  pass("repeatable-read runtime SQL with an older snapshot cannot reopen after binding");
}
