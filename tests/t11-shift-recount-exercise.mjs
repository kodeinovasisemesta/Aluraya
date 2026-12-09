import assert from "node:assert/strict";
import path from "node:path";
import { randomUUID } from "node:crypto";

// Owner-composed data lives exclusively in the fresh T11 test database.
export async function exerciseShiftRecount({call,item,request,expect,sql,maker,checker,clinician,patient,facility,unitID,email,login,totp,password,origin,b,financial,invoiceRead,recountInvoice,recountUIInvoice,pass,delay,shiftRecountUI,root,access,writeFile,unlink}) {
  async function createRole(name,role,perms) {
    const address=email(name);
    await call("POST","admin/users",maker,{email:address,name:"Synthetic "+name,password,role,facility_id:facility,unit_id:unitID},201);
    const session=await login(address),me=await call("GET","auth/me",session);
    assert.equal(me.mfa_setup_required,true);assert.deepEqual(me.permissions,perms);
    const blocked=await request("GET",b+"shifts",{session});assert.equal(blocked.response.status,403);assert.equal(blocked.value.error.code,"MFA_REQUIRED");
    const setup=await call("POST","auth/mfa/setup",session,{}),confirmed=await call("POST","auth/mfa/confirm",session,{code:totp(setup.secret)});
    return {address,session,secret:setup.secret,recovery:confirmed.recovery_codes};
  }
  async function recover(account,index) {
    const response=await request("POST","auth/login",{body:{email:account.address,password,recovery_code:account.recovery[index]}});
    const result=expect(response,200,"synthetic recovery login"),cookie=response.response.headers.getSetCookie().find(x=>x.startsWith("aluraya_session="));
    assert.ok(cookie);account.session={cookie:cookie.split(";")[0],csrf:result.csrf_token,user:result.user};
  }
  const cashier=await createRole("recount-cashier","billing_cashier",["billing.read","billing.cashier.write"]);
  const reviewer=await createRole("recount-reviewer","billing_shift_reviewer",["billing.read","billing.shift.review"]);
  const openInput={idempotency_key:randomUUID(),opening_cash:"100",reason:"Synthetic opening cash verified",evidence_ref:"SYN_RECOUNT_OPEN"};
  let shift=await item("POST",b+"cashier/shifts",cashier.session,openInput,201);
  const payment=await call("POST",b+"cashier/payments",cashier.session,financial({invoice_id:recountInvoice.id,kind:"invoice",party:"patient",method:"cash",amount:"1",shift_id:shift.id,received_at:new Date().toISOString(),external_reference:"SYN_RECOUNT_CASH"}),201);
  assert.ok(payment.receipt.id);const initialPaid=await invoiceRead(recountInvoice.id);
  const balances=async()=>String(await sql(`SELECT (SELECT count(*) FROM revenue.billing_payments WHERE shift_id='${shift.id}'::uuid),(SELECT count(*) FROM revenue.billing_receipts WHERE payment_id='${payment.item.id}'::uuid),(SELECT count(*) FROM revenue.billing_allocations WHERE payment_id='${payment.item.id}'::uuid),(SELECT count(*) FROM finance.settlement_intents WHERE payment_id='${payment.item.id}'::uuid);`)).trim();
  const initialCounts=await balances();assert.equal(initialCounts,"1|1|1|1");
  const closingInput={idempotency_key:randomUUID(),version:shift.version,counted_cash:"100",reason:"Synthetic first counted amount",evidence_ref:"SYN_FIRST_COUNT"};
  shift=await item("POST",b+`cashier/shifts/${shift.id}/close`,cashier.session,closingInput,201);assert.equal(shift.status,"closing");assert.equal(shift.expected_cash,"101.0000");assert.equal(shift.counted_cash,"100.0000");assert.equal(shift.difference,"-1.0000");
  const ret={idempotency_key:randomUUID(),version:shift.version,reason:"Synthetic request to recount",evidence_ref:"SYN_RETURN_EVIDENCE"};
  expect(await request("POST",b+`cashier/shifts/${shift.id}/return-close`,{session:reviewer.session,body:ret,csrf:"invalid"}),403,"review CSRF");
  expect(await request("POST",b+`cashier/shifts/${shift.id}/return-close`,{session:reviewer.session,body:ret,originValue:"https://invalid.example"}),403,"review Origin");
  await call("POST",b+`cashier/shifts/${shift.id}/return-close`,cashier.session,ret,403);
  await call("POST",b+`cashier/shifts/${shift.id}/recount`,reviewer.session,{...ret,counted_cash:"101"},403);
  await call("POST",b+`cashier/shifts/${shift.id}/return-close`,reviewer.session,{...ret,idempotency_key:randomUUID(),version:shift.version+1},409);
  await call("GET",b+`shifts/${shift.id}/history`,clinician,undefined,403);
  const foreignFacility=randomUUID(),foreignID=randomUUID(),foreignAddress=email("recount-foreign");
  await sql(`INSERT INTO iam.users(id,email,name,password_hash,role,facility_id,unit_id,active) SELECT '${foreignID}'::uuid,'${foreignAddress}','Synthetic Foreign Recount',password_hash,'billing_shift_reviewer','${foreignFacility}'::uuid,'${randomUUID()}'::uuid,true FROM iam.users WHERE id='${reviewer.session.user.id}'::uuid;`);
  const foreign=await login(foreignAddress),fs=await call("POST","auth/mfa/setup",foreign,{});await call("POST","auth/mfa/confirm",foreign,{code:totp(fs.secret)});
  await call("GET",b+`shifts/${shift.id}/history`,foreign,undefined,404);
  await call("POST",b+`cashier/shifts/${shift.id}/return-close`,foreign,{...ret,idempotency_key:randomUUID()},404);
  const snap=JSON.stringify((await call("GET",b+`shifts/${shift.id}`,cashier.session)).item);
  await sql(`CREATE FUNCTION audit.synthetic_block_shift_return() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.action='billing.shift_return_close' THEN RAISE EXCEPTION 'synthetic audit unavailable'; END IF; RETURN NEW; END $$; CREATE TRIGGER synthetic_block_shift_return BEFORE INSERT ON audit.events FOR EACH ROW EXECUTE FUNCTION audit.synthetic_block_shift_return();`);
  try {const result=await request("POST",b+`cashier/shifts/${shift.id}/return-close`,{session:reviewer.session,body:ret});assert.equal(result.response.status,503);} finally {await sql("DROP TRIGGER synthetic_block_shift_return ON audit.events; DROP FUNCTION audit.synthetic_block_shift_return();");}
  assert.equal(JSON.stringify((await call("GET",b+`shifts/${shift.id}`,cashier.session)).item),snap);
  shift=await item("POST",b+`cashier/shifts/${shift.id}/return-close`,reviewer.session,ret,201);assert.equal(shift.status,"recount_pending");assert.equal(shift.counted_cash,"100.0000");assert.equal(shift.expected_cash,"101.0000");
  assert.equal((await call("POST",b+`cashier/shifts/${shift.id}/return-close`,reviewer.session,ret,200)).item.version,shift.version);
  // The same actor, after promotion, must replay the original response on the legacy route.
  await call("PATCH","admin/users/"+reviewer.session.user.id,maker,{role:"admin"});
  await call("GET",b+"shifts",reviewer.session,undefined,401);await recover(reviewer,0);
  assert.equal((await call("POST",b+`shifts/${shift.id}/return-close`,reviewer.session,ret,200)).item.version,shift.version);
  await call("POST",b+"cashier/shifts",cashier.session,{...openInput,idempotency_key:randomUUID()},409);
  const whileFrozen=financial({invoice_id:recountInvoice.id,kind:"invoice",party:"patient",method:"cash",amount:"1",shift_id:shift.id,received_at:new Date().toISOString()});
  await call("POST",b+"cashier/payments",cashier.session,whileFrozen,403);
  assert.equal(await balances(),initialCounts);assert.deepEqual((await invoiceRead(recountInvoice.id)).balance,initialPaid.balance);
  // Prepare a legitimate refundable balance, then prove the owner cannot use
  // the frozen shift for cash out even after a temporary admin role change.
  let credit=await item("POST",b+"adjustments",maker,financial({invoice_id:recountInvoice.id,kind:"credit",patient_amount:recountInvoice.patient_amount,payer_amount:"0"}),201);
  credit=await item("POST",b+`adjustments/${credit.id}/approve`,checker,financial({version:credit.version}),201);
  let refund=await item("POST",b+"refunds",maker,financial({payment_id:payment.item.id,invoice_id:recountInvoice.id,amount:"1",method:"cash"}),201);
  refund=await item("POST",b+`refunds/${refund.id}/approve`,checker,financial({version:refund.version}),201);
  await call("PATCH","admin/users/"+cashier.session.user.id,maker,{role:"admin"});await recover(cashier,0);
  await call("POST",b+`refunds/${refund.id}/execute`,cashier.session,financial({version:refund.version,shift_id:shift.id,refunded_at:new Date().toISOString(),recipient_ref:"SYN_FROZEN_REFUND"}),403);
  assert.equal((await call("GET",b+`refunds/${refund.id}`,maker)).item.status,"approved");
  await call("PATCH","admin/users/"+cashier.session.user.id,maker,{role:"billing_cashier"});await recover(cashier,1);
  const afterCredit=await invoiceRead(recountInvoice.id);
  // Runtime lifecycle guard must reject a direct reopening and changing the frozen expected cash.
  await sql(`DO $$ BEGIN BEGIN UPDATE revenue.billing_shifts SET status='open',version=version+1 WHERE id='${shift.id}'::uuid; RAISE EXCEPTION 'reopening was accepted'; EXCEPTION WHEN check_violation THEN NULL; END; BEGIN UPDATE revenue.billing_shifts SET expected_cash=999,difference=counted_cash-999,status='closing',version=version+1 WHERE id='${shift.id}'::uuid; RAISE EXCEPTION 'changing expected cash was accepted'; EXCEPTION WHEN check_violation THEN NULL; END; END $$;`);
  await sql(`CREATE FUNCTION audit.synthetic_block_shift_history() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.action='billing.shift_history_read' THEN RAISE EXCEPTION 'synthetic audit unavailable'; END IF; RETURN NEW; END $$; CREATE TRIGGER synthetic_block_shift_history BEFORE INSERT ON audit.events FOR EACH ROW EXECUTE FUNCTION audit.synthetic_block_shift_history();`);
  try {const blocked=await request("GET",b+`shifts/${shift.id}/history`,{session:cashier.session});assert.equal(blocked.response.status,503);assert.equal(blocked.value.items,undefined);} finally {await sql("DROP TRIGGER synthetic_block_shift_history ON audit.events; DROP FUNCTION audit.synthetic_block_shift_history();");}
  const hist=(await call("GET",b+`shifts/${shift.id}/history?limit=20`,cashier.session)).items;
  const returned=hist.find(x=>x.action==="shift_return_close"),first=hist.find(x=>x.action==="shift_close");
  assert.ok(returned && first);assert.equal(returned.snapshot.reason,ret.reason);assert.equal(returned.snapshot.evidence_ref,ret.evidence_ref);assert.equal(first.snapshot.counted_cash,"100.0000");assert.equal(returned.snapshot.counted_cash,"100.0000");
  const recount={idempotency_key:randomUUID(),version:shift.version,counted_cash:"101",reason:"Synthetic physical cash recounted",evidence_ref:"SYN_RECOUNT_EVIDENCE"};
  await call("POST",b+`cashier/shifts/${shift.id}/recount`,cashier.session,{...recount,version:shift.version+1},409);
  shift=await item("POST",b+`cashier/shifts/${shift.id}/recount`,cashier.session,recount,201);assert.equal(shift.status,"closing");assert.equal(shift.expected_cash,"101.0000");assert.equal(shift.counted_cash,"101.0000");assert.equal(shift.difference,"0.0000");
  assert.equal((await call("POST",b+`cashier/shifts/${shift.id}/recount`,cashier.session,recount,200)).item.version,shift.version);
  const revised=(await call("GET",b+`shifts/${shift.id}/history`,cashier.session)).items;assert.equal(revised.find(x=>x.action==="shift_recount").snapshot.counted_cash,"101.0000");assert.equal(revised.find(x=>x.action==="shift_return_close").snapshot.reason,ret.reason);
  const approve={idempotency_key:randomUUID(),version:shift.version,reason:"Synthetic reviewed reconciliation",evidence_ref:"SYN_REVIEWED"};
  shift=await item("POST",b+`shifts/${shift.id}/approve-close`,reviewer.session,approve,201);assert.equal(shift.status,"closed");
  assert.equal(await balances(),initialCounts);assert.deepEqual((await invoiceRead(recountInvoice.id)).balance,afterCredit.balance);
  pass("returned shift stays frozen, recount preserves old/new history, audit rollback and cross-route replay");

  // Review decisions racing for one closing version may not both succeed.
  let race=await item("POST",b+"cashier/shifts",cashier.session,{...openInput,idempotency_key:randomUUID()},201);
  race=await item("POST",b+`cashier/shifts/${race.id}/close`,cashier.session,{...closingInput,idempotency_key:randomUUID(),version:race.version},201);
  // An actor cannot become their own reviewer by changing role.
  await call("PATCH","admin/users/"+cashier.session.user.id,maker,{role:"billing_shift_reviewer"});await recover(cashier,2);
  await call("POST",b+`cashier/shifts/${race.id}/return-close`,cashier.session,{...ret,idempotency_key:randomUUID(),version:race.version},403);
  await call("PATCH","admin/users/"+cashier.session.user.id,maker,{role:"billing_cashier"});await recover(cashier,3);
  const intent={...ret,idempotency_key:randomUUID(),version:race.version};
  const concurrent=await Promise.all(["return-close","approve-close"].map(a=>request("POST",b+`shifts/${race.id}/${a}`,{session:reviewer.session,body:{...intent,idempotency_key:randomUUID()}})));
  assert.equal(concurrent.filter(x=>x.response.status===201).length,1);assert.equal(concurrent.filter(x=>x.response.status===409).length,1);
  pass("concurrent return and approve serialize, and stale shift version loses");

  if(shiftRecountUI) {
    const uiCashier=await createRole("recount-ui-cashier","billing_cashier",["billing.read","billing.cashier.write"]),uiReviewer=await createRole("recount-ui-reviewer","billing_shift_reviewer",["billing.read","billing.shift.review"]);
    const fixture=path.join(root,"work/t11-shift-recount-ui-fixture.json"),marker=path.join(root,"work/t11-shift-recount-ui-done");
    try {
      await writeFile(fixture,JSON.stringify({origin,cashier_email:uiCashier.address,cashier_secret:uiCashier.secret,reviewer_email:uiReviewer.address,reviewer_secret:uiReviewer.secret,password,invoice_id:recountUIInvoice.id}),{mode:0o600,flag:"wx"});
      console.log("SHIFT_RECOUNT_UI_READY "+origin);
      const deadline=Date.now()+15*60000;let done=false;while(Date.now()<deadline){try{await access(marker);done=true;break;}catch{}await delay(1000);}if(!done)throw Error("Shift recount browser handoff timed out");
    } finally {try{await unlink(fixture);}catch{}try{await unlink(marker);}catch{}}
  }
}
