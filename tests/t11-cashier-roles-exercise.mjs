import assert from "node:assert/strict";
import path from "node:path";
import { randomUUID } from "node:crypto";

// Isolated owner-composed synthetic data only. No production/local users or payments.
export async function exerciseCashierRoles({call,item,request,expect,sql,maker,clinician,patient,patient2,facility,unitID,email,login,totp,password,origin,b,financial,invoiceRead,adminShift,cashierInvoice,cashierUIInvoice,pass,delay,cashierRolesUI,root,access,writeFile,unlink}) {
  async function createRole(name,role,expected) {
    const address=email(name);
    await call("POST","admin/users",maker,{email:address,name:"Synthetic "+name,password,role,facility_id:facility,unit_id:unitID},201);
    const session=await login(address);
    const before=await call("GET","auth/me",session);
    assert.equal(before.mfa_setup_required,true);
    assert.deepEqual(before.permissions,expected);
    const locked=await request("GET",b+"invoices",{session});expect(locked,403,"role MFA required");assert.equal(locked.value.error.code,"MFA_REQUIRED");
    const setup=await call("POST","auth/mfa/setup",session,{});
    const confirm=await call("POST","auth/mfa/confirm",session,{code:totp(setup.secret)}); assert.equal(confirm.recovery_codes.length,8);
    assert.equal((await call("GET","auth/me",session)).mfa_setup_required,false);
    return {session,secret:setup.secret,recovery:confirm.recovery_codes,address};
  }
  const cp=["billing.read","billing.cashier.write"], rp=["billing.read","billing.shift.review"];
  const cashier=await createRole("cashier","billing_cashier",cp);
  const reviewer=await createRole("cash-reviewer","billing_shift_reviewer",rp);
  let crossover=await createRole("cash-crossover","admin",(await call("GET","auth/me",maker)).permissions);
  for(const staff of [cashier.session,reviewer.session]) {
    await call("GET",b+"invoices",staff);
    for(const route of ["admin/users","mpi/patients/"+patient.id,"pharmacy/dispensing/cases","emr/worklist"]) await call("GET",route,staff,undefined,403);
    for(const route of [b+"payments",b+"shifts",b+"refunds",b+"invoices",b+"adjustments",b+`refunds/${randomUUID()}/execute`]) await call("POST",route,staff,{},403);
    await call("PATCH","admin/users/"+staff.user.id,staff,{role:"admin"},403);
  }
  await call("POST",b+"cashier/shifts",reviewer.session,{},403);
  await call("POST",b+"cashier/payments",reviewer.session,{},403);
  const shiftInput={idempotency_key:randomUUID(),opening_cash:"100",reason:"Synthetic opening cash evidence",evidence_ref:"SYN_CASH_OPEN"};
  const shift=await item("POST",b+"cashier/shifts",cashier.session,shiftInput,201);
  assert.equal(shift.opened_by,cashier.session.user.id);assert.equal(shift.status,"open");
  assert.equal((await call("POST",b+"cashier/shifts",cashier.session,shiftInput,200)).item.id,shift.id);
  await call("POST",b+`cashier/shifts/${adminShift.id}/close`,cashier.session,{...shiftInput,idempotency_key:randomUUID(),version:adminShift.version,counted_cash:"100"},403);
  const mine=await call("GET",b+"shifts?status=open&mine=true&limit=100",cashier.session);
  assert.ok(mine.items.some(x=>x.id===shift.id));assert.ok(mine.items.every(x=>x.opened_by===cashier.session.user.id));
  const invalidFilter=await request("GET",b+"shifts?mine=invalid",{session:cashier.session});assert.ok([400,422].includes(invalidFilter.response.status));
  const receivedAt=new Date().toISOString();
  const input=financial({invoice_id:cashierInvoice.id,kind:"invoice",party:"patient",method:"cash",amount:"1",shift_id:shift.id,received_at:receivedAt,external_reference:"SYN_CASH_ONLY"});
  for(const wrong of [{...input,kind:"deposit",invoice_id:null},{...input,party:"payer"},{...input,method:"digital"},{...input,invoice_id:null},{...input,shift_id:null}]) {
    const result=await request("POST",b+"cashier/payments",{session:cashier.session,body:{...wrong,idempotency_key:randomUUID()}});
    assert.equal(result.response.status,422,"cashier must reject non-patient/cash invoice payload");
  }
  await call("POST",b+"cashier/payments",cashier.session,{...input,shift_id:adminShift.id,idempotency_key:randomUUID()},403);
  await call("POST",b+"cashier/payments",cashier.session,{...input,patient_id:patient2.id,idempotency_key:randomUUID()},409);
  expect(await request("POST",b+"cashier/payments",{session:cashier.session,body:input,csrf:"invalid"}),403,"cashier CSRF");
  expect(await request("POST",b+"cashier/payments",{session:cashier.session,body:input,originValue:"https://invalid.example"}),403,"cashier Origin");
  const foreignFacility=randomUUID(),foreignID=randomUUID(),foreignAddress=email("cash-foreign");
  await sql(`INSERT INTO iam.users(id,email,name,password_hash,role,facility_id,unit_id,active) SELECT '${foreignID}'::uuid,'${foreignAddress}','Synthetic Foreign Cashier',password_hash,'billing_cashier','${foreignFacility}'::uuid,'${randomUUID()}'::uuid,true FROM iam.users WHERE id='${cashier.session.user.id}'::uuid;`);
  const foreign=await login(foreignAddress),fs=await call("POST","auth/mfa/setup",foreign,{});await call("POST","auth/mfa/confirm",foreign,{code:totp(fs.secret)});
  await call("GET",b+`invoices/${cashierInvoice.id}`,foreign,undefined,404);
  await call("POST",b+"cashier/payments",foreign,{...input,idempotency_key:randomUUID()},404);
  const counts=async()=>String(await sql(`SELECT (SELECT count(*) FROM revenue.billing_payments),(SELECT count(*) FROM revenue.billing_receipts),(SELECT count(*) FROM revenue.billing_allocations),(SELECT count(*) FROM finance.settlement_intents),(SELECT count(*) FROM revenue.billing_refunds);`)).trim();
  const baseline=await counts();
  await sql(`CREATE FUNCTION audit.synthetic_block_cashier() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.action='billing.payment_confirmed' THEN RAISE EXCEPTION 'synthetic audit unavailable'; END IF; RETURN NEW; END $$; CREATE TRIGGER synthetic_block_cashier BEFORE INSERT ON audit.events FOR EACH ROW EXECUTE FUNCTION audit.synthetic_block_cashier();`);
  try {const blocked=await request("POST",b+"cashier/payments",{session:cashier.session,body:input});assert.equal(blocked.response.status,503);} finally {await sql("DROP TRIGGER synthetic_block_cashier ON audit.events; DROP FUNCTION audit.synthetic_block_cashier();");}
  assert.equal(await counts(),baseline);assert.equal((await invoiceRead(cashierInvoice.id)).balance.patient_paid,"0.0000");

  // The same actor uses admin and restricted paths across a role change; an
  // identical idempotency key must replay the first result, never record twice.
  const crossShift=await item("POST",b+"shifts",crossover.session,{...shiftInput,idempotency_key:randomUUID()},201);
  const crossInput=financial({invoice_id:cashierInvoice.id,kind:"invoice",party:"patient",method:"cash",amount:"1",shift_id:crossShift.id,received_at:new Date().toISOString(),external_reference:"SYN_ROLE_TRANSITION"});
  const original=await call("POST",b+"payments",crossover.session,crossInput,201);
  await call("PATCH","admin/users/"+crossover.session.user.id,maker,{role:"billing_cashier"});
  await call("GET",b+"invoices",crossover.session,undefined,401);
  async function recovery(address,code) {
    const result=await request("POST","auth/login",{body:{email:address,password,recovery_code:code}});const value=expect(result,200,"recovery login");
    const cookie=result.response.headers.getSetCookie().find(x=>x.startsWith("aluraya_session="));assert.ok(cookie);
    return {cookie:cookie.split(";")[0],csrf:value.csrf_token,user:value.user};
  }
  crossover.session=await recovery(crossover.address,crossover.recovery[0]);
  const replay=await call("POST",b+"cashier/payments",crossover.session,crossInput,200);assert.equal(replay.item.id,original.item.id);
  await call("POST",b+"cashier/payments",crossover.session,{...crossInput,amount:"2"},409);
  await call("POST",b+"cashier/payments",crossover.session,{...crossInput,party:"payer"},422);
  assert.equal((await invoiceRead(cashierInvoice.id)).balance.patient_paid,"1.0000");
  pass("cashier and reviewer require MFA and restrict scope, own shifts, payment payload, CSRF, audit rollback and cross-route idempotency");

  const available=(await invoiceRead(cashierInvoice.id)).balance.patient_due;
  assert.ok(Number(available)>0);
  const racing={...input,amount:available,idempotency_key:randomUUID(),received_at:new Date().toISOString()};
  const other={...racing,idempotency_key:randomUUID()};
  const competing=await Promise.all([racing,other].map(body=>request("POST",b+"cashier/payments",{session:cashier.session,body})));
  assert.equal(competing.filter(x=>x.response.status===201).length,1);assert.equal(competing.filter(x=>x.response.status===409).length,1);
  const winner=competing.find(x=>x.response.status===201).value;
  assert.equal(winner.item.status,"confirmed");assert.ok(winner.receipt?.id);
  const duplicate=await call("POST",b+"cashier/payments",cashier.session,competing[0].response.status===201?racing:other,200);
  assert.equal(duplicate.item.id,winner.item.id);
  const proof=String(await sql(`SELECT (SELECT count(*) FROM revenue.billing_receipts WHERE payment_id='${winner.item.id}'::uuid),(SELECT count(*) FROM revenue.billing_allocations WHERE payment_id='${winner.item.id}'::uuid),(SELECT count(*) FROM finance.settlement_intents WHERE payment_id='${winner.item.id}'::uuid AND kind='cash_receipt' AND status='native_pending'),(SELECT count(*) FROM revenue.billing_refunds);`)).trim().split("|");
  assert.deepEqual(proof.slice(0,3),["1","1","1"]);assert.equal(proof[3],baseline.split("|")[4]);
  assert.equal((await invoiceRead(cashierInvoice.id)).balance.patient_due,"0.0000");
  await call("GET",b+`receipts/${winner.receipt.id}`,cashier.session);
  await call("POST",b+`cashier/shifts/${shift.id}/approve-close`,cashier.session,{idempotency_key:randomUUID(),version:shift.version,reason:"Synthetic approval",evidence_ref:"SYN_REVIEW"},403);
  const close={idempotency_key:randomUUID(),version:shift.version,counted_cash:String(100+Number(available)),reason:"Synthetic counted cash",evidence_ref:"SYN_CLOSE"};
  const closed=await item("POST",b+`cashier/shifts/${shift.id}/close`,cashier.session,close,201);assert.equal(closed.status,"closing");
  await call("POST",b+`cashier/shifts/${shift.id}/close`,reviewer.session,close,403);
  await call("POST",b+`cashier/shifts/${shift.id}/approve-close`,reviewer.session,{...close,idempotency_key:randomUUID(),version:closed.version+1},409);
  await call("PATCH","admin/users/"+cashier.session.user.id,maker,{role:"billing_shift_reviewer"});
  await call("GET",b+"invoices",cashier.session,undefined,401);
  const former=await recovery(cashier.address,cashier.recovery[0]);
  await call("POST",b+`cashier/shifts/${shift.id}/approve-close`,former,{...close,idempotency_key:randomUUID(),version:closed.version},403);
  const approval={...close,idempotency_key:randomUUID(),version:closed.version};
  const reviewed=await item("POST",b+`cashier/shifts/${shift.id}/approve-close`,reviewer.session,approval,201);assert.equal(reviewed.status,"closed");
  assert.equal((await call("POST",b+`cashier/shifts/${shift.id}/approve-close`,reviewer.session,approval,200)).item.id,shift.id);
  pass("competing patient cash payments create one receipt, allocation and Finance intent; independent shift review remains enforced across role changes");

  if(cashierRolesUI) {
    const uiCashier=await createRole("cashier-ui","billing_cashier",cp),uiReviewer=await createRole("cash-reviewer-ui","billing_shift_reviewer",rp);
    const fixture=path.join(root,"work/t11-cashier-roles-ui-fixture.json"),marker=path.join(root,"work/t11-cashier-roles-ui-done");
    try {
      await writeFile(fixture,JSON.stringify({origin,cashier_email:uiCashier.address,cashier_secret:uiCashier.secret,reviewer_email:uiReviewer.address,reviewer_secret:uiReviewer.secret,password,invoice_id:cashierUIInvoice.id,patient_id:patient.id}),{mode:0o600,flag:"wx"});
      console.log("CASHIER_ROLES_UI_READY "+origin);
      const deadline=Date.now()+15*60000;let done=false;while(Date.now()<deadline){try{await access(marker);done=true;break;}catch{}await delay(1000);}if(!done)throw Error("Cashier browser handoff timed out");
    } finally {try{await unlink(fixture);}catch{}try{await unlink(marker);}catch{}}
  }
  await call("PATCH","admin/users/"+reviewer.session.user.id,maker,{active:false});
  await call("GET","auth/me",reviewer.session,undefined,401);
  pass("disabled cash shift reviewer session is revoked");
}
