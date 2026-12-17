import assert from "node:assert/strict";
import path from "node:path";
import { randomUUID } from "node:crypto";

// All data, identities and transactions are synthetic on the isolated T11 database.
export async function exerciseInvoiceOfficer({call,item,request,expect,sql,maker,clinician,patient,patient2,encounter,facility,unitID,email,login,totp,password,origin,b,financial,date,invoiceRead,sourceA,invoiceOfficerSources,pass,delay,invoiceOfficerUI,root,access,writeFile,unlink}) {
  const createRole = async (label,role,permissions) => {
    const address=email(label);
    await call("POST","admin/users",maker,{email:address,name:"Synthetic "+label,password,role,facility_id:facility,unit_id:unitID},201);
    const session=await login(address);
    const me=await call("GET","auth/me",session);assert.equal(me.mfa_setup_required,true);assert.deepEqual(me.permissions,permissions);
    const blocked=await request("GET",b+"worklist",{session});expect(blocked,403,"invoice role requires MFA");assert.equal(blocked.value.error.code,"MFA_REQUIRED");
    const setup=await call("POST","auth/mfa/setup",session,{});
    const confirmed=await call("POST","auth/mfa/confirm",session,{code:totp(setup.secret)});assert.equal(confirmed.recovery_codes.length,8);
    return {session,address,secret:setup.secret,recovery:confirmed.recovery_codes};
  };
  const officer=await createRole("invoice-officer","billing_invoice_officer",["billing.read","billing.invoice.write","billing.invoice_void.write","billing.procedure.charge"]);
  const primary=invoiceOfficerSources[0],race=invoiceOfficerSources[1],auditSource=invoiceOfficerSources[2],cross=invoiceOfficerSources[3],browserSource=invoiceOfficerSources[4];
  const endpoint = id=>b+`invoice-sources/${id}/context`;
  const work=await call("GET",b+"worklist?limit=100",officer.session);
  assert.ok(work.items.some(x=>x.id===primary.charge_id&&x.eligible));
  const ctx=await call("GET",endpoint(primary.charge_id),officer.session);
  assert.equal(ctx.item.patient.id,patient.id);assert.equal(ctx.item.patient.mrn,patient.mrn);assert.equal(ctx.item.patient.version,patient.version);assert.equal(ctx.item.encounter_id,encounter.id);
  assert.deepEqual(Object.keys(ctx.item).sort(),["encounter_id","patient"]);
  assert.ok(!("nik" in ctx.item.patient));assert.ok(!("phone" in ctx.item.patient));assert.ok(!("diagnoses" in ctx.item));
  await sql(`CREATE FUNCTION audit.synthetic_block_invoice_context() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.action='billing.invoice_source_context_read' THEN RAISE EXCEPTION 'synthetic audit unavailable'; END IF; RETURN NEW; END $$; CREATE TRIGGER synthetic_block_invoice_context BEFORE INSERT ON audit.events FOR EACH ROW EXECUTE FUNCTION audit.synthetic_block_invoice_context();`);
  try { const result=await request("GET",endpoint(primary.charge_id),{session:officer.session});expect(result,503,"source context audit fail closed");assert.equal(result.value.item,undefined); }
  finally { await sql("DROP TRIGGER synthetic_block_invoice_context ON audit.events; DROP FUNCTION audit.synthetic_block_invoice_context();"); }
  await call("GET",endpoint(randomUUID()),officer.session,undefined,404);
  for(const route of ["admin/users","mpi/patients/"+patient.id,"pharmacy/dispensing/cases","emr/worklist"])await call("GET",route,officer.session,undefined,403);
  for(const route of [b+"invoices",b+"payments",b+"refunds",b+"shifts",b+"adjustments",b+"package-groups",b+"cashier/payments"])await call("POST",route,officer.session,{},403);
  await call("PATCH","admin/users/"+officer.session.user.id,officer.session,{role:"admin"},403);
  await call("POST",b+"invoice-operations",clinician,{},403);
  const base=financial({encounter_id:encounter.id,charge_ids:[primary.charge_id],package_group_ids:[],due_date:date(7)});
  expect(await request("POST",b+"invoice-operations",{session:officer.session,body:base,csrf:"bad"}),403,"officer csrf");
  expect(await request("POST",b+"invoice-operations",{session:officer.session,body:base,originValue:"https://invalid.example"}),403,"officer origin");
  await call("POST",b+"invoice-operations",officer.session,{...base,idempotency_key:randomUUID(),package_group_ids:[randomUUID()]},422);
  await call("POST",b+"invoice-operations",officer.session,{...base,idempotency_key:randomUUID(),charge_ids:[]},422);
  await call("POST",b+"invoice-operations",officer.session,{...base,idempotency_key:randomUUID(),patient_id:patient2.id},409);
  await call("POST",b+"invoice-operations",officer.session,{...base,idempotency_key:randomUUID(),patient_version:patient.version+1},409);
  await call("POST",b+"invoice-operations",officer.session,{...base,idempotency_key:randomUUID(),encounter_id:randomUUID()},409);
  await call("POST",b+"invoice-operations",officer.session,{...base,idempotency_key:randomUUID(),charge_ids:[primary.charge_id,primary.charge_id]},422);
  const foreignFacility=randomUUID(),foreignID=randomUUID(),foreignAddress=email("invoice-foreign");
  await sql(`INSERT INTO iam.users(id,email,name,password_hash,role,facility_id,unit_id,active) SELECT '${foreignID}'::uuid,'${foreignAddress}','Synthetic Foreign Invoice Staff',password_hash,'billing_invoice_officer','${foreignFacility}'::uuid,'${randomUUID()}'::uuid,true FROM iam.users WHERE id='${officer.session.user.id}'::uuid;`);
  const foreign=await login(foreignAddress);const fs=await call("POST","auth/mfa/setup",foreign,{});await call("POST","auth/mfa/confirm",foreign,{code:totp(fs.secret)});
  await call("GET",endpoint(primary.charge_id),foreign,undefined,404);
  const foreignBody={...base,patient_id:randomUUID(),idempotency_key:randomUUID()};
  const denied=await request("POST",b+"invoice-operations",{session:foreign,body:foreignBody});assert.ok([403,404,409,422].includes(denied.response.status));
  const auditInput={...base,charge_ids:[auditSource.charge_id],idempotency_key:randomUUID()};
  await sql(`CREATE FUNCTION audit.synthetic_block_invoice_officer() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.action='billing.invoice_created' THEN RAISE EXCEPTION 'synthetic audit unavailable'; END IF; RETURN NEW; END $$; CREATE TRIGGER synthetic_block_invoice_officer BEFORE INSERT ON audit.events FOR EACH ROW EXECUTE FUNCTION audit.synthetic_block_invoice_officer();`);
  try {await call("POST",b+"invoice-operations",officer.session,auditInput,503);} finally {await sql("DROP TRIGGER synthetic_block_invoice_officer ON audit.events; DROP FUNCTION audit.synthetic_block_invoice_officer();");}
  assert.equal(String(await sql(`SELECT count(*) FROM revenue.billing_charge_bindings WHERE facility_id='${facility}'::uuid AND charge_id='${auditSource.charge_id}'::uuid AND active;`)).trim(),"0");
  const created=await item("POST",b+"invoice-operations",officer.session,base,201);assert.equal(created.status,"draft");
  assert.equal((await call("POST",b+"invoice-operations",officer.session,base,200)).item.id,created.id);
  await call("POST",b+"invoice-operations",officer.session,{...base,due_date:date(8)},409);
  const detail=await invoiceRead(created.id);assert.equal(detail.item.status,"draft");assert.equal(detail.lines.length,1);
  const issue=financial({version:created.version});
  await call("POST",b+`invoice-operations/${created.id}/issue`,officer.session,{...issue,version:created.version+1,idempotency_key:randomUUID()},409);
  const issued=await item("POST",b+`invoice-operations/${created.id}/issue`,officer.session,issue,201);assert.equal(issued.status,"issued");
  assert.equal((await call("POST",b+`invoice-operations/${created.id}/issue`,officer.session,issue,200)).item.id,created.id);
  await call("GET",endpoint(primary.charge_id),officer.session,undefined,409);
  const competing={...base,charge_ids:[race.charge_id],idempotency_key:randomUUID()};const other={...competing,idempotency_key:randomUUID()};
  const candidates=await Promise.all([competing,other].map(body=>request("POST",b+"invoice-operations",{session:officer.session,body})));
  assert.equal(candidates.filter(x=>x.response.status===201).length,1);assert.equal(candidates.filter(x=>x.response.status===409).length,1);
  assert.equal(String(await sql(`SELECT count(*) FROM revenue.billing_charge_bindings WHERE facility_id='${facility}'::uuid AND charge_id='${race.charge_id}'::uuid AND active;`)).trim(),"1");
  const crossRole=await createRole("invoice-crossover","billing_invoice_officer",["billing.read","billing.invoice.write","billing.invoice_void.write","billing.procedure.charge"]);
  const crossInput={...base,charge_ids:[cross.charge_id],idempotency_key:randomUUID()};
  const crossDraft=await item("POST",b+"invoice-operations",crossRole.session,crossInput,201);
  const crossIssue=financial({version:crossDraft.version});await call("POST",b+`invoice-operations/${crossDraft.id}/issue`,crossRole.session,crossIssue,201);
  await call("PATCH","admin/users/"+crossRole.session.user.id,maker,{role:"admin"});
  await call("GET",b+"worklist",crossRole.session,undefined,401);
  const relogin=await request("POST","auth/login",{body:{email:crossRole.address,password,recovery_code:crossRole.recovery[0]}});expect(relogin,200,"invoice role crossover login");
  const cookie=relogin.response.headers.getSetCookie().find(x=>x.startsWith("aluraya_session="));assert.ok(cookie);
  crossRole.session={cookie:cookie.split(";")[0],csrf:relogin.value.csrf_token,user:relogin.value.user};
  assert.equal((await call("POST",b+"invoices",crossRole.session,crossInput,200)).item.id,crossDraft.id);
  assert.equal((await call("POST",b+`invoices/${crossDraft.id}/issue`,crossRole.session,crossIssue,200)).item.id,crossDraft.id);
  pass("invoice officer MFA, minimal source context, facility/identity isolation, audit rollback, concurrent binding and cross-route replay");

  return {officer,sourceA,crossRole,browserSource,patient};
}

export async function runInvoiceOfficerUI({call,expect,maker,facility,unitID,email,login,totp,password,origin,b,invoiceOfficerFixture,delay,root,access,writeFile,unlink}) {
  const createRole = async (label,role,permissions) => {
    const address=email(label);
    await call("POST","admin/users",maker,{email:address,name:"Synthetic "+label,password,role,facility_id:facility,unit_id:unitID},201);
    const session=await login(address);
    const me=await call("GET","auth/me",session);assert.equal(me.mfa_setup_required,true);assert.deepEqual(me.permissions,permissions);
    const setup=await call("POST","auth/mfa/setup",session,{});
    const confirmed=await call("POST","auth/mfa/confirm",session,{code:totp(setup.secret)});assert.equal(confirmed.recovery_codes.length,8);
    return {session,address,secret:setup.secret};
  };
  const uiOfficer=await createRole("invoice-officer-ui","billing_invoice_officer",["billing.read","billing.invoice.write","billing.invoice_void.write","billing.procedure.charge"]);
  const uiCashier=await createRole("invoice-cashier-ui","billing_cashier",["billing.read","billing.cashier.write"]);
  const fixture=path.join(root,"work/t11-invoice-officer-ui-fixture.json"),marker=path.join(root,"work/t11-invoice-officer-ui-done");
  try {
    await writeFile(fixture,JSON.stringify({origin,officer_email:uiOfficer.address,officer_secret:uiOfficer.secret,cashier_email:uiCashier.address,cashier_secret:uiCashier.secret,password,charge_id:invoiceOfficerFixture.browserSource.charge_id,patient_id:invoiceOfficerFixture.patient.id,patient_mrn:invoiceOfficerFixture.patient.mrn}),{mode:0o600,flag:"wx"});
    console.log("INVOICE_OFFICER_UI_READY "+origin);
    const deadline=Date.now()+15*60000;let done=false;while(Date.now()<deadline){try{await access(marker);done=true;break;}catch{}await delay(1000);}if(!done)throw Error("Invoice officer browser handoff timed out");
  } finally {try{await unlink(fixture);}catch{}try{await unlink(marker);}catch{}}
}

export async function exerciseInvoicePackageGuard({call,item,request,expect,b,financial,date,group,maker,email,password,invoiceOfficerFixture,pass}) {
  const actor=invoiceOfficerFixture.crossRole;
  const created=await item("POST",b+"invoices",actor.session,financial({encounter_id:group.encounter_id,charge_ids:[],package_group_ids:[group.id],due_date:date(7)}),201);
  const issue=financial({version:created.version});
  const issued=await item("POST",b+`invoices/${created.id}/issue`,actor.session,issue,201);
  // Same actor and exact request after loss of general billing.write: replay guard
  // must still reject issuing package invoices through the narrower role.
  await call("PATCH","admin/users/"+actor.session.user.id,maker,{role:"billing_invoice_officer"});
  await call("GET",b+"worklist",actor.session,undefined,401);
  const relogin=await request("POST","auth/login",{body:{email:actor.address,password,recovery_code:actor.recovery[1]}});expect(relogin,200,"package guard crossover login");
  const cookie=relogin.response.headers.getSetCookie().find(x=>x.startsWith("aluraya_session="));assert.ok(cookie);
  actor.session={cookie:cookie.split(";")[0],csrf:relogin.value.csrf_token,user:relogin.value.user};
  await call("POST",b+`invoice-operations/${issued.id}/issue`,actor.session,issue,403);
  await call("POST",b+`invoice-operations/${issued.id}/issue`,invoiceOfficerFixture.officer.session,financial({version:issued.version}),403);
  pass("invoice officer cannot issue package invoice or replay package issue after losing general authority");
  return issued;
}
