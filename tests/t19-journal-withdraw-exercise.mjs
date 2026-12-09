// Runs against owner-composed synthetic revenue sources in an isolated database.
import assert from "node:assert/strict";
import {randomUUID} from "node:crypto";

export async function exerciseWithdrawal({call,item,request,expect,sql,maker,checker,clinician,chargeIntent,journalFixture,date,key,pass,email,login,enroll}) {
  const base="finance/journals", why="Synthetic request to withdraw an unposted journal", review="Synthetic independent withdrawal review";
  const action=(id,name,session,version,reason=why)=>item("POST",`${base}/${id}/${name}`,session,(name==="submit" || name==="approve")?{version}:{version,reason});
  const create=(source,period,when=date(0))=>({source_kind:"intent",source_id:source,period_id:period,accounting_date:when,reason:why,evidence_ref:"SYN-WITHDRAW",idempotency_key:key()});
  const preserved=j=>({source_id:j.source_id,source_kind:j.source_kind,source_snapshot:j.source_snapshot,period_id:j.period_id,period_snapshot:j.period_snapshot,accounting_date:j.accounting_date,lines:j.lines,total_dr:j.total_dr,total_cr:j.total_cr,reviewed_by:j.reviewed_by,reviewed_at:j.reviewed_at});
  let j=await item("GET",`${base}/${journalFixture.journal_approved_id}`,maker);
  const original=preserved(j),period=await item("GET",`finance/periods/${j.period_id}`,maker);
  expect(await request("POST",`${base}/${j.id}/withdraw-request`,{body:{version:j.version,reason:why}}),401,"anonymous withdrawal");
  expect(await request("POST",`${base}/${j.id}/withdraw-request`,{session:maker,csrf:"bad",body:{version:j.version,reason:why}}),403,"withdrawal CSRF");
  await call("POST",`${base}/${j.id}/withdraw-request`,clinician,{version:j.version,reason:why},403);
  await call("POST",`${base}/${journalFixture.journal_draft_id}/withdraw-request`,maker,{version:1,reason:why},409);
  await call("POST",`${base}/${j.id}/withdraw-request`,maker,{version:j.version,reason:"short"},422);
  await call("POST",`${base}/${j.id}/withdraw-request`,maker,{version:j.version,reason:"x".repeat(1001)},422);
  await call("POST",`${base}/${j.id}/withdraw-request`,maker,{version:j.version-1,reason:why},409);
  const foreignUser=randomUUID(),foreignFacility=randomUUID();
  await sql(`INSERT INTO iam.users(id,email,name,password_hash,role,facility_id,unit_id,active) SELECT '${foreignUser}'::uuid,'${email("withdraw-foreign")}','Synthetic Foreign Withdrawal Admin',password_hash,'admin','${foreignFacility}'::uuid,'${randomUUID()}'::uuid,true FROM iam.users WHERE id='${maker.user.id}'::uuid;`);
  const foreign=await login(email("withdraw-foreign")); await enroll(foreign);
  await call("POST",`${base}/${j.id}/withdraw-request`,foreign,{version:j.version,reason:why},404);
  const reqs=await Promise.all(Array.from({length:2},()=>request("POST",`${base}/${j.id}/withdraw-request`,{session:maker,body:{version:j.version,reason:why}})));
  assert.deepEqual(reqs.map(r=>r.response.status).sort(),[200,409]);
  j=reqs.find(r=>r.response.status===200).value.item; assert.equal(j.status,"withdraw_pending");
  await call("POST",`${base}/${j.id}/withdraw-request`,maker,{version:j.version-1,reason:why},409);
  await call("POST",base,maker,create(chargeIntent.id,period.id),409);
  await call("POST",`finance/periods/${period.id}/cancel`,checker,{version:period.version,reason:why},409);
  await call("POST",`${base}/${j.id}/withdraw-approve`,maker,{version:j.version,reason:review},403);
  await call("POST",`${base}/${j.id}/withdraw-reject`,maker,{version:j.version,reason:review},403);
  let changed=false; try {await sql(`SET ROLE aluraya_runtime; UPDATE finance.journals SET source_snapshot='{}'::jsonb,version=version+1 WHERE id='${j.id}'::uuid;`);changed=true;} catch {}
  assert.equal(changed,false,"Pending withdrawal cannot rewrite source evidence");
  let posted=false; try {await sql(`SET ROLE aluraya_runtime; UPDATE finance.journals SET status='posted',version=version+1 WHERE id='${j.id}'::uuid;`);posted=true;} catch {}
  assert.equal(posted,false,"Pending withdrawal cannot claim a posted journal");
  pass("withdrawal request is versioned, facility scoped and retains source and period until independent review");

  const rejectedVersion=j.version;
  j=await action(j.id,"withdraw-reject",checker,j.version,review); assert.equal(j.status,"approved");
  assert.deepEqual(preserved(j),original);
  assert.ok(!j.withdrawal_requested_by && !j.withdrawal_requested_at && !j.withdrawal_reason);
  await call("POST",`${base}/${j.id}/withdraw-reject`,checker,{version:rejectedVersion,reason:review},409);
  let history=(await call("GET",`${base}/${j.id}/history`,maker)).items;
  assert.ok(history.some(h=>h.action==="withdraw_request" && h.reason===why));
  assert.ok(history.some(h=>h.action==="withdraw_reject" && h.reason===review));
  j=await action(j.id,"withdraw-request",maker,j.version);
  const decisions=await Promise.all(Array.from({length:2},()=>request("POST",`${base}/${j.id}/withdraw-approve`,{session:checker,body:{version:j.version,reason:review}})));
  assert.deepEqual(decisions.map(r=>r.response.status).sort(),[200,409]);
  j=decisions.find(r=>r.response.status===200).value.item; assert.equal(j.status,"withdrawn"); assert.deepEqual(preserved(j),original);
  history=(await call("GET",`${base}/${j.id}/history`,maker)).items;
  assert.equal(history.filter(h=>h.action==="withdraw_request").length,2);
  assert.ok(history.some(h=>h.action==="withdraw_approve" && h.actor_id===checker.user.id && h.reason===review));
  assert.equal((await item("GET",`finance/intents/${chargeIntent.id}`,maker)).status,"native_pending");
  let edited=false;try {await sql(`SET ROLE aluraya_runtime; UPDATE finance.journal_history SET reason='Synthetic tampering' WHERE id='${history[0].id}'::uuid;`);edited=true;} catch {}
  assert.equal(edited,false,"Withdrawal history remains immutable");
  pass("rejection retains approval and immutable history; independent approval withdraws once without posting");

  let replacement=await item("POST",base,maker,create(chargeIntent.id,period.id),201);
  assert.notEqual(replacement.id,j.id);
  replacement=await action(replacement.id,"submit",maker,replacement.version);
  replacement=await action(replacement.id,"approve",checker,replacement.version);
  const beforeHistory=(await call("GET",`${base}/${replacement.id}/history`,maker)).items.length;
  await sql(`CREATE FUNCTION audit.synthetic_block_withdraw() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.action LIKE 'finance.journal.withdraw%' THEN RAISE EXCEPTION 'synthetic audit unavailable'; END IF; RETURN NEW; END $$; CREATE TRIGGER synthetic_block_withdraw BEFORE INSERT ON audit.events FOR EACH ROW EXECUTE FUNCTION audit.synthetic_block_withdraw();`);
  try {await call("POST",`${base}/${replacement.id}/withdraw-request`,maker,{version:replacement.version,reason:why},503);}
  finally {await sql("DROP TRIGGER synthetic_block_withdraw ON audit.events; DROP FUNCTION audit.synthetic_block_withdraw();");}
  const after=await item("GET",`${base}/${replacement.id}`,maker);
  assert.equal(after.status,"approved"); assert.equal(after.version,replacement.version);
  assert.equal((await call("GET",`${base}/${replacement.id}/history`,maker)).items.length,beforeHistory);
  pass("audit failure rolls back withdrawal state and history");

  let p=await item("POST","finance/periods",maker,{code:"SYN_WITHDRAW_RACE",name:"Synthetic withdrawal race",start_date:date(10),end_date:date(11)},201);
  p=await item("POST",`finance/periods/${p.id}/submit`,maker,{version:p.version});
  p=await item("POST",`finance/periods/${p.id}/approve`,checker,{version:p.version});
  let scratch=await item("POST",base,maker,create(journalFixture.journal_spare_intent_id,p.id,date(10)),201);
  scratch=await action(scratch.id,"submit",maker,scratch.version);
  scratch=await action(scratch.id,"approve",checker,scratch.version);
  scratch=await action(scratch.id,"withdraw-request",maker,scratch.version);
  await call("POST",`finance/periods/${p.id}/cancel`,checker,{version:p.version,reason:why},409);
  const [approval,cancel]=await Promise.all([
    request("POST",`${base}/${scratch.id}/withdraw-approve`,{session:checker,body:{version:scratch.version,reason:review}}),
    request("POST",`finance/periods/${p.id}/cancel`,{session:checker,body:{version:p.version,reason:why}}),
  ]);
  assert.equal(approval.response.status,200); assert.ok([200,409].includes(cancel.response.status));
  if(cancel.response.status===409) p=await item("POST",`finance/periods/${p.id}/cancel`,checker,{version:p.version,reason:why});
  else p=cancel.value.item;
  assert.equal(p.status,"cancelled"); assert.equal((await item("GET",`${base}/${scratch.id}`,maker)).status,"withdrawn");
  assert.equal((await item("GET",`finance/intents/${journalFixture.journal_spare_intent_id}`,maker)).status,"native_pending");
  pass("period cancellation and concurrent withdrawal approval cannot leave a live journal in a cancelled period");

  let pending=await item("GET",`${base}/${journalFixture.journal_draft_id}`,maker);
  pending=await action(pending.id,"submit",maker,pending.version);
  pending=await action(pending.id,"approve",checker,pending.version);
  pending=await action(pending.id,"withdraw-request",maker,pending.version);
  return {journal_withdraw_approved_id:replacement.id,journal_withdraw_pending_id:pending.id};
}
