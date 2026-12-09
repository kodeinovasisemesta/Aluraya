import assert from "node:assert/strict";
import path from "node:path";
import { randomUUID } from "node:crypto";

// Tests run only against the synthetic T11 database and owner-composed returns.
export async function exerciseReturnRoles({call, item, request, expect, sql, maker, checker, clinician, patient, patient2, facility, unitID, email, login, totp, password, origin, b, financial, invoiceRead, invoiceA, invoiceB, roleReturn, roleInvoice, roleUIReturn, roleUIInvoice, pass, delay, returnRolesUI, root, access, writeFile, unlink}) {
  async function createRole(name, role) {
    await call("POST", "admin/users", maker, {email:email(name),name:"Synthetic Return Billing "+name,password,role,facility_id:facility,unit_id:unitID}, 201);
    const session=await login(email(name));
    const me=await call("GET","auth/me",session); assert.equal(me.mfa_setup_required,true);
    const before=await request("GET",b+"pharmacy-returns",{session}); expect(before,403,"return role requires MFA"); assert.equal(before.value.error.code,"MFA_REQUIRED");
    const setup=await call("POST","auth/mfa/setup",session,{});
    const confirmed=await call("POST","auth/mfa/confirm",session,{code:totp(setup.secret)});
    assert.equal(confirmed.recovery_codes.length,8);
    const after=await call("GET","auth/me",session); assert.equal(after.mfa_setup_required,false);
    return {session,secret:setup.secret,recovery:confirmed.recovery_codes};
  }
  let operator=await createRole("return-operator","billing_return_maker");
  const reviewer=await createRole("return-reviewer","billing_return_reviewer");
  assert.deepEqual((await call("GET","auth/me",operator.session)).permissions,["billing.read","billing.return_credit.write"]);
  assert.deepEqual((await call("GET","auth/me",reviewer.session)).permissions,["billing.read","billing.return_credit.review"]);
  for(const staff of [operator.session,reviewer.session]) {
    await call("GET",b+"pharmacy-returns",staff);
    await call("GET",b+`invoices/${roleInvoice.id}`,staff);
    for(const route of ["admin/users","mpi/patients/"+patient.id,"pharmacy/dispensing/cases","emr/worklist"]) await call("GET",route,staff,undefined,403);
    for(const route of [b+"payments",b+"refunds",b+"invoices",b+"adjustments",b+`refunds/${randomUUID()}/execute`]) await call("POST",route,staff,{},403);
    await call("PATCH","admin/users/"+staff.user.id,staff,{role:"admin"},403);
  }
  const foreignFacility=randomUUID(),foreignID=randomUUID(),foreignEmail=email("return-foreign");
  await sql(`INSERT INTO iam.users(id,email,name,password_hash,role,facility_id,unit_id,active) SELECT '${foreignID}'::uuid,'${foreignEmail}','Synthetic Foreign Return Operator',password_hash,'billing_return_maker','${foreignFacility}'::uuid,'${randomUUID()}'::uuid,true FROM iam.users WHERE id='${operator.session.user.id}'::uuid;`);
  const foreign=await login(foreignEmail),foreignSetup=await call("POST","auth/mfa/setup",foreign,{}); await call("POST","auth/mfa/confirm",foreign,{code:totp(foreignSetup.secret)});
  await call("GET",b+`invoices/${roleInvoice.id}`,foreign,undefined,404);
  await call("GET",b+`invoices/${roleInvoice.id}/return-valuation?return_id=${roleReturn.id}`,foreign,undefined,404);
  await call("POST",b+"return-adjustments",foreign,financial({invoice_id:roleInvoice.id,kind:"credit",patient_amount:"1",payer_amount:"0",pharmacy_return_id:roleReturn.id,valuation_policy:"proportional_source"}),404);
  await call("POST",b+"return-adjustments",reviewer.session,{},403);
  const valuation=await call("GET",b+`invoices/${roleInvoice.id}/return-valuation?return_id=${roleReturn.id}`,operator.session);
  const version=(await invoiceRead(roleInvoice.id)).item.version;
  const body=financial({invoice_id:roleInvoice.id,version,kind:"credit",patient_amount:valuation.patient_amount,payer_amount:valuation.payer_amount,pharmacy_return_id:roleReturn.id,valuation_policy:valuation.valuation_policy});
  for(const input of [{...body,kind:"discount"},{...body,kind:"void"},{...body,pharmacy_return_id:null},{...body,pharmacy_return_id:randomUUID()}]) {
    const reply=await request("POST",b+"return-adjustments",{session:operator.session,body:{...input,idempotency_key:randomUUID()}});
    assert.ok([404,409,422].includes(reply.response.status),"invalid or unrelated return must be rejected");
  }
  await call("POST",b+"return-adjustments",operator.session,{...body,invoice_id:invoiceA.id,idempotency_key:randomUUID()},409);
  await call("POST",b+"return-adjustments",operator.session,{...body,patient_id:patient2.id,idempotency_key:randomUUID()},409);
  const csrf=await request("POST",b+"return-adjustments",{session:operator.session,csrf:"invalid",body}); expect(csrf,403,"return operator CSRF");
  const originFail=await request("POST",b+"return-adjustments",{session:operator.session,originValue:"https://invalid.example",body}); expect(originFail,403,"return operator Origin");
  const counts=async()=>String(await sql(`SELECT (SELECT count(*) FROM revenue.billing_adjustments),(SELECT count(*) FROM revenue.billing_refunds),(SELECT count(*) FROM revenue.billing_payments),(SELECT count(*) FROM pharmacy.return_financial_decisions);`)).trim();
  const before=await counts();
  await sql(`CREATE FUNCTION audit.synthetic_block_role_return() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.action='billing.adjustment_requested' THEN RAISE EXCEPTION 'synthetic audit unavailable'; END IF; RETURN NEW; END $$; CREATE TRIGGER synthetic_block_role_return BEFORE INSERT ON audit.events FOR EACH ROW EXECUTE FUNCTION audit.synthetic_block_role_return();`);
  try { const blocked=await request("POST",b+"return-adjustments",{session:operator.session,body}); assert.equal(blocked.response.status,503); }
  finally { await sql("DROP TRIGGER synthetic_block_role_return ON audit.events; DROP FUNCTION audit.synthetic_block_role_return();"); }
  assert.equal(await counts(),before);
  const parallel=await Promise.all(Array.from({length:3},()=>request("POST",b+"return-adjustments",{session:operator.session,body})));
  assert.equal(parallel.filter(x=>x.response.status===201).length,1); assert.ok(parallel.every(x=>[200,201].includes(x.response.status)));
  let credit=parallel.find(x=>x.response.status===201).value.item; assert.equal(credit.pharmacy_return_id,roleReturn.id); assert.equal(credit.status,"pending");
  await call("POST",b+"return-adjustments",operator.session,{...body,idempotency_key:randomUUID()},409);
  await call("POST",b+`return-adjustments/${credit.id}/approve`,operator.session,financial({version:credit.version}),403);
  await call("POST",b+`adjustments/${credit.id}/approve`,reviewer.session,financial({version:credit.version}),403);
  const nonReturn=await item("POST",b+"adjustments",maker,financial({invoice_id:roleInvoice.id,version,kind:"discount",patient_amount:"1",payer_amount:"0"}),201);
  await call("POST",b+`return-adjustments/${nonReturn.id}/reject`,reviewer.session,financial({version:nonReturn.version}),403);
  await item("POST",b+`adjustments/${nonReturn.id}/reject`,checker,financial({version:nonReturn.version}),201);
  pass("return roles require MFA and restrict writes, audit rollback, CSRF, source identity and isolated idempotent requests");

  // Change the creator into a reviewer and use a fresh session. The owner must
  // reject self-approval even though role permissions now permit the route.
  await call("PATCH","admin/users/"+operator.session.user.id,maker,{role:"billing_return_reviewer"});
  await call("GET",b+"pharmacy-returns",operator.session,undefined,401);
  async function recover(address,code) {
    const result=await request("POST","auth/login",{body:{email:address,password,recovery_code:code}}); const value=expect(result,200,"role recovery login");
    const cookie=result.response.headers.getSetCookie().find(x=>x.startsWith("aluraya_session=")); assert.ok(cookie);
    return {cookie:cookie.split(";")[0],csrf:value.csrf_token,user:value.user};
  }
  let formerOperator=await recover(email("return-operator"),operator.recovery[0]);
  await call("POST",b+`return-adjustments/${credit.id}/approve`,formerOperator,financial({version:credit.version}),403);
  await call("PATCH","admin/users/"+operator.session.user.id,maker,{role:"billing_return_maker"});
  await call("GET",b+"pharmacy-returns",formerOperator,undefined,401);
  operator.session=await recover(email("return-operator"),operator.recovery[1]);
  const rejectBody=financial({version:credit.version});
  const rejected=await item("POST",b+`return-adjustments/${credit.id}/reject`,reviewer.session,rejectBody,201); assert.equal(rejected.status,"rejected");
  const rejectReplay=await call("POST",b+`return-adjustments/${credit.id}/reject`,reviewer.session,rejectBody,200); assert.equal(rejectReplay.item.id,credit.id);
  const retryBody=financial({...body,idempotency_key:randomUUID()});
  const racingBody={...retryBody,idempotency_key:randomUUID()};
  const competing=await Promise.all([retryBody,racingBody].map(input=>request("POST",b+"return-adjustments",{session:operator.session,body:input})));
  assert.equal(competing.filter(x=>x.response.status===201).length,1); assert.equal(competing.filter(x=>x.response.status===409).length,1);
  credit=competing.find(x=>x.response.status===201).value.item;
  await call("POST",b+`return-adjustments/${credit.id}/approve`,reviewer.session,financial({version:credit.version+1}),409);
  const approval=financial({version:credit.version});
  const approved=await item("POST",b+`return-adjustments/${credit.id}/approve`,reviewer.session,approval,201); assert.equal(approved.status,"approved");
  await call("POST",b+`return-adjustments/${credit.id}/approve`,reviewer.session,approval,200);
  await call("POST",b+"return-adjustments",operator.session,{...retryBody,idempotency_key:randomUUID()},409);
  const ledger=String(await sql(`SELECT (SELECT count(*) FROM revenue.billing_refunds),(SELECT count(*) FROM revenue.billing_payments),(SELECT count(*) FROM pharmacy.return_financial_decisions WHERE facility_id='${facility}'::uuid AND return_id='${roleReturn.id}'::uuid);`)).trim().split("|");
  const base=before.split("|"); assert.deepEqual(ledger,[base[1],base[2],"1"]);
  pass("return creator cannot self-review after role change; reject, resubmit, independent approval and replay preserve one decision without cash/refund");

  if(returnRolesUI) {
    const fixture=path.join(root,"work/t11-return-roles-ui-fixture.json"),marker=path.join(root,"work/t11-return-roles-ui-done");
    try {
      await writeFile(fixture,JSON.stringify({origin,maker_email:email("return-operator"),maker_secret:operator.secret,reviewer_email:email("return-reviewer"),reviewer_secret:reviewer.secret,password,return_id:roleUIReturn.id,invoice_id:roleUIInvoice.id,patient_id:patient.id}),{mode:0o600,flag:"wx"});
      console.log("RETURN_ROLES_UI_READY "+origin);
      const deadline=Date.now()+15*60000;let done=false;while(Date.now()<deadline){try{await access(marker);done=true;break;}catch{}await delay(1000);}if(!done)throw Error("Return roles browser handoff timed out");
    } finally { try{await unlink(fixture);}catch{}try{await unlink(marker);}catch{} }
  }
  await call("PATCH","admin/users/"+reviewer.session.user.id,maker,{active:false});
  await call("GET","auth/me",reviewer.session,undefined,401);
  pass("disabled return reviewer session is revoked");
}
