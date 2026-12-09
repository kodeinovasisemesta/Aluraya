import assert from "node:assert/strict";
import { randomUUID } from "node:crypto";

// Only the ephemeral T11 database and synthetic accounts are touched.
export async function exerciseBillingViewer({call, request, expect, sql, maker, facility, unitID, email, login, totp, password, b, physicalReturn, invoiceA, patient, pass}) {
  const address = email("billing-viewer");
  const created = await call("POST", "admin/users", maker, {email:address,name:"Synthetic Billing Viewer",password,role:"billing_viewer",facility_id:facility,unit_id:unitID}, 201);
  const viewer = await login(address);
  assert.equal(viewer.user.role, "billing_viewer");
  let me = await call("GET", "auth/me", viewer);
  assert.equal(me.mfa_setup_required, true);
  assert.deepEqual(me.permissions, ["billing.read"]);
  const locked = await request("GET", b+"pharmacy-returns", {session:viewer});
  expect(locked,403,"viewer before MFA"); assert.equal(locked.value.error.code,"MFA_REQUIRED");
  const setup = await call("POST", "auth/mfa/setup", viewer, {});
  const usedCode = totp(setup.secret);
  const confirmed = await call("POST", "auth/mfa/confirm", viewer, {code:usedCode});
  assert.equal(confirmed.recovery_codes.length, 8);
  me = await call("GET", "auth/me", viewer); assert.equal(me.mfa_setup_required, false);
  const queue = await call("GET", b+"pharmacy-returns?limit=100", viewer);
  const row = queue.items.find(x => x.return_id === physicalReturn.id);
  assert.ok(row); assert.equal(row.patient_mrn, patient.mrn); assert.ok(row.invoices.some(x => x.id === invoiceA.id));
  const candidates = await call("GET",b+`pharmacy-returns/${physicalReturn.id}/invoices`,viewer);
  assert.ok(candidates.items.some(x=>x.id===invoiceA.id));
  await call("GET",b+`invoices/${invoiceA.id}`,viewer);
  await call("GET",b+`invoices/${invoiceA.id}/context`,viewer);
  await call("GET",b+`invoices/${invoiceA.id}/return-valuation?return_id=${physicalReturn.id}`,viewer);
  for (const route of [b+"adjustments", b+"payments", b+"refunds", b+`adjustments/${randomUUID()}/approve`, "admin/users", "pharmacy/dispensing/cases"]) {
    await call("POST", route, viewer, {}, 403);
  }
  for (const route of ["admin/users", "mpi/patients/"+patient.id, "pharmacy/dispensing/cases", "emr/worklist"]) await call("GET",route,viewer,undefined,403);
  await call("PATCH", "admin/users/"+viewer.user.id, viewer, {role:"admin"},403);
  const rawLogin = body => request("POST","auth/login",{body:{email:address,password,...body}});
  expect(await rawLogin({}),401,"viewer login without MFA");
  expect(await rawLogin({mfa_code:usedCode}),401,"viewer replayed TOTP");
  const recovered = await rawLogin({recovery_code:confirmed.recovery_codes[0]}); expect(recovered,200,"viewer recovery login");
  expect(await rawLogin({recovery_code:confirmed.recovery_codes[0]}),401,"viewer reused recovery");

  // A distinct facility's viewer cannot inspect another facility's return/invoice.
  const foreignFacility = randomUUID(), foreignUser = randomUUID(), foreignAddress=email("foreign-billing-viewer");
  await sql(`INSERT INTO iam.users(id,email,name,password_hash,role,facility_id,unit_id,active) SELECT '${foreignUser}'::uuid,'${foreignAddress}','Synthetic Foreign Viewer',password_hash,'billing_viewer','${foreignFacility}'::uuid,'${randomUUID()}'::uuid,true FROM iam.users WHERE id='${viewer.user.id}'::uuid;`);
  const foreign = await login(foreignAddress);
  const foreignSetup=await call("POST","auth/mfa/setup",foreign,{}); await call("POST","auth/mfa/confirm",foreign,{code:totp(foreignSetup.secret)});
  const foreignQueue=await call("GET",b+"pharmacy-returns",foreign); assert.ok(!foreignQueue.items.some(x=>x.return_id===physicalReturn.id));
  await call("GET",b+`pharmacy-returns/${physicalReturn.id}/invoices`,foreign,undefined,404);
  await call("GET",b+`invoices/${invoiceA.id}`,foreign,undefined,404);
  await call("GET",b+`invoices/${invoiceA.id}/return-valuation?return_id=${physicalReturn.id}`,foreign,undefined,404);
  pass("billing viewer requires MFA, reads only scoped return/invoice valuation and cannot mutate or access clinical/admin");
  return {viewer, secret:setup.secret, recoveryCodes:confirmed.recovery_codes, createdID:created.user.id};
}

export async function finishBillingViewer({call, request, expect, maker, email, password, b, pass, viewer, recoveryCodes, createdID}) {
  assert.equal(createdID,viewer.user.id);
  await call("PATCH","admin/users/"+createdID,maker,{role:"viewer"});
  await call("GET",b+"pharmacy-returns",viewer,undefined,401);
  const result=await request("POST","auth/login",{body:{email:email("billing-viewer"),password,recovery_code:recoveryCodes[1]}}); expect(result,200,"downgraded viewer login");
  assert.deepEqual(result.value.permissions,["scope.read"]);
  const cookie=result.response.headers.getSetCookie().find(x=>x.startsWith("aluraya_session=")); assert.ok(cookie);
  const downgraded={cookie:cookie.split(";")[0],csrf:result.value.csrf_token,user:result.value.user};
  await call("GET",b+"pharmacy-returns",downgraded,undefined,403);
  await call("PATCH","admin/users/"+createdID,maker,{active:false});
  await call("GET","auth/me",downgraded,undefined,401);
  expect(await request("POST","auth/login",{body:{email:email("billing-viewer"),password,recovery_code:recoveryCodes[2]}}),401,"deactivated viewer login");
  pass("billing viewer role change and deactivation revoke prior sessions and privilege");
}
