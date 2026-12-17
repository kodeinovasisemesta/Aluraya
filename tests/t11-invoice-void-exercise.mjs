import assert from "node:assert/strict";
import path from "node:path";
import { randomUUID } from "node:crypto";

// Owner-composed sources and identities are confined to T11's synthetic database.
export async function exerciseInvoiceVoid({call,item,request,expect,sql,maker,checker,clinician,patient,patient2,encounter,facility,unitID,email,login,totp,password,origin,b,financial,date,invoiceRead,invoiceVoidSources,pass,delay,invoiceVoidUI,root,access,writeFile,unlink,makerSecret}) {
  const makeOfficer=async name=>{
    const address=email(name);
    await call("POST","admin/users",maker,{email:address,name:"Synthetic "+name,password,role:"billing_invoice_officer",facility_id:facility,unit_id:unitID},201);
    const session=await login(address), me=await call("GET","auth/me",session);
    assert.equal(me.mfa_setup_required,true);
    assert.deepEqual(me.permissions,["billing.read","billing.invoice.write","billing.invoice_void.write","billing.procedure.charge"]);
    expect(await request("GET",b+"invoices",{session}),403,"officer MFA");
    const setup=await call("POST","auth/mfa/setup",session,{}), confirmation=await call("POST","auth/mfa/confirm",session,{code:totp(setup.secret)});
    assert.equal(confirmation.recovery_codes.length,8);
    return {address,session,secret:setup.secret,recovery:confirmation.recovery_codes};
  };
  const relogin=async (staff,code)=>{
    const result=await request("POST","auth/login",{body:{email:staff.address,password,recovery_code:code}}), value=expect(result,200,"recovery login");
    const cookie=result.response.headers.getSetCookie().find(x=>x.startsWith("aluraya_session="));assert.ok(cookie);
    staff.session={cookie:cookie.split(";")[0],csrf:value.csrf_token,user:value.user};
  };
  const officer=await makeOfficer("invoice-void-officer");
  const [first,rejected,issueRace,auditSource,otherCreator,issuedSource,crossSource,browserSource]=invoiceVoidSources;
  const draft=async (source,actor=officer.session)=>item("POST",b+"invoice-operations",actor,financial({encounter_id:encounter.id,charge_ids:[source.charge_id],package_group_ids:[],due_date:date(7)}),201);
  const voidPath=id=>b+`invoice-operations/${id}/void`, issuePath=id=>b+`invoice-operations/${id}/issue`;
  const liveBinding=async source=>Number(String(await sql(`SELECT count(*) FROM revenue.billing_charge_bindings WHERE facility_id='${facility}'::uuid AND charge_id='${source.charge_id}'::uuid AND active;`)).trim());
  const financialCounts=async()=>String(await sql("SELECT (SELECT count(*) FROM revenue.billing_payments),(SELECT count(*) FROM revenue.billing_receipts),(SELECT count(*) FROM revenue.billing_allocations),(SELECT count(*) FROM finance.settlement_intents); ")).trim();
  const before=await financialCounts();
  const a=await draft(first), req=financial({version:a.version});
  for(const route of [b+"payments",b+"refunds",b+"adjustments",b+`invoices/${a.id}/void`,b+"shifts"]) await call("POST",route,officer.session,{},403);
  await call("POST",voidPath(a.id),clinician,req,403);
  expect(await request("POST",voidPath(a.id),{session:officer.session,body:req,csrf:"bad"}),403,"invoice void csrf");
  expect(await request("POST",voidPath(a.id),{session:officer.session,body:req,originValue:"https://invalid.example"}),403,"invoice void origin");
  await call("POST",voidPath(a.id),officer.session,{...req,idempotency_key:randomUUID(),version:0},422);
  await call("POST",voidPath(a.id),officer.session,{...req,idempotency_key:randomUUID(),version:a.version+1},409);
  await call("POST",voidPath(a.id),officer.session,{...req,idempotency_key:randomUUID(),patient_id:patient2.id},409);
  await call("POST",voidPath(a.id),officer.session,{...req,idempotency_key:randomUUID(),patient_version:patient.version+1},409);
  const foreignFacility=randomUUID(),foreignID=randomUUID(),foreignAddress=email("invoice-void-foreign");
  await sql(`INSERT INTO iam.users(id,email,name,password_hash,role,facility_id,unit_id,active) SELECT '${foreignID}'::uuid,'${foreignAddress}','Synthetic Foreign Invoice Officer',password_hash,'billing_invoice_officer','${foreignFacility}'::uuid,'${randomUUID()}'::uuid,true FROM iam.users WHERE id='${officer.session.user.id}'::uuid;`);
  const foreign=await login(foreignAddress), fs=await call("POST","auth/mfa/setup",foreign,{});await call("POST","auth/mfa/confirm",foreign,{code:totp(fs.secret)});
  const notFound=await request("POST",voidPath(a.id),{session:foreign,body:{...req,patient_id:randomUUID(),idempotency_key:randomUUID()}});assert.ok([403,404,409,422].includes(notFound.response.status));
  const c=await draft(auditSource), auditReq=financial({version:c.version});
  await sql(`CREATE FUNCTION audit.synthetic_block_invoice_void() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.action='billing.adjustment_requested' THEN RAISE EXCEPTION 'synthetic audit unavailable'; END IF; RETURN NEW; END $$; CREATE TRIGGER synthetic_block_invoice_void BEFORE INSERT ON audit.events FOR EACH ROW EXECUTE FUNCTION audit.synthetic_block_invoice_void();`);
  try {await call("POST",voidPath(c.id),officer.session,auditReq,503);} finally {await sql("DROP TRIGGER synthetic_block_invoice_void ON audit.events; DROP FUNCTION audit.synthetic_block_invoice_void();");}
  assert.equal(await liveBinding(auditSource),1);assert.equal(String(await sql(`SELECT count(*) FROM revenue.billing_adjustments WHERE facility_id='${facility}'::uuid AND invoice_id='${c.id}'::uuid AND kind='void' AND status='pending';`)).trim(),"0");
  const other=await item("POST",b+"invoices",maker,financial({encounter_id:encounter.id,charge_ids:[otherCreator.charge_id],package_group_ids:[],due_date:date(7)}),201);
  await call("POST",voidPath(other.id),officer.session,financial({version:other.version}),403);
  const alreadyIssued=await draft(issuedSource);
  await call("POST",issuePath(alreadyIssued.id),officer.session,financial({version:alreadyIssued.version}),201);
  await call("POST",voidPath(alreadyIssued.id),officer.session,financial({version:alreadyIssued.version+1}),403);
  pass("draft void officer MFA, scope, tenant, stale/zero version and audit rollback");

  const submitted=await item("POST",voidPath(a.id),officer.session,req,201);assert.equal(submitted.kind,"void");assert.equal(submitted.status,"pending");
  assert.equal((await call("POST",voidPath(a.id),officer.session,req,200)).item.id,submitted.id);
  await call("POST",voidPath(a.id),officer.session,{...req,idempotency_key:randomUUID()},409);
  await call("POST",b+`invoices/${a.id}/void`,maker,financial({version:a.version}),409);
  await call("POST",issuePath(a.id),officer.session,financial({version:a.version}),409);
  await call("POST",b+`invoices/${a.id}/issue`,maker,financial({version:a.version}),409);
  assert.equal((await invoiceRead(a.id)).item.status,"draft");assert.equal(await liveBinding(first),1);
  // Same user gains general review authority, but the original proposer remains forbidden.
  await call("PATCH","admin/users/"+officer.session.user.id,maker,{role:"admin"});await relogin(officer,officer.recovery[0]);
  await call("POST",b+`adjustments/${submitted.id}/approve`,officer.session,financial({version:submitted.version}),403);
  await call("PATCH","admin/users/"+officer.session.user.id,maker,{role:"billing_invoice_officer"});await relogin(officer,officer.recovery[1]);
  await sql(`CREATE FUNCTION audit.synthetic_block_invoice_void_approval() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.action='billing.adjustment_approve' THEN RAISE EXCEPTION 'synthetic audit unavailable'; END IF; RETURN NEW; END $$; CREATE TRIGGER synthetic_block_invoice_void_approval BEFORE INSERT ON audit.events FOR EACH ROW EXECUTE FUNCTION audit.synthetic_block_invoice_void_approval();`);
  try {await call("POST",b+`adjustments/${submitted.id}/approve`,checker,financial({version:submitted.version}),503);} finally {await sql("DROP TRIGGER synthetic_block_invoice_void_approval ON audit.events; DROP FUNCTION audit.synthetic_block_invoice_void_approval();");}
  assert.equal((await invoiceRead(a.id)).item.status,"draft");assert.equal(await liveBinding(first),1);
  const approved=await item("POST",b+`adjustments/${submitted.id}/approve`,checker,financial({version:submitted.version}),201);assert.equal(approved.status,"approved");
  assert.equal((await invoiceRead(a.id)).item.status,"void");assert.equal(await liveBinding(first),0);
  assert.equal((await call("POST",voidPath(a.id),officer.session,req,200)).item.id,submitted.id);
  assert.equal(await financialCounts(),before);
  const replacement=await draft(first);assert.equal(replacement.status,"draft");assert.equal(await liveBinding(first),1);
  pass("pending void blocks issue and duplicates; independent approval releases binding with replay and audit rollback");

  const r=await draft(rejected), rejectReq=financial({version:r.version}), proposal=await item("POST",voidPath(r.id),officer.session,rejectReq,201);
  await item("POST",b+`adjustments/${proposal.id}/reject`,checker,financial({version:proposal.version}),201);
  assert.equal((await invoiceRead(r.id)).item.status,"draft");assert.equal(await liveBinding(rejected),1);
  assert.equal((await call("POST",issuePath(r.id),officer.session,financial({version:r.version}),201)).item.status,"issued");
  pass("rejected void preserves source binding and allows issuance");

  const racing=await draft(issueRace), issueReq=financial({version:racing.version}), racingVoid=financial({version:racing.version});
  const results=await Promise.all([request("POST",issuePath(racing.id),{session:officer.session,body:issueReq}),request("POST",voidPath(racing.id),{session:officer.session,body:racingVoid})]);
  assert.equal(results.filter(x=>x.response.status===201).length,1);assert.ok([403,409].includes(results.find(x=>x.response.status!==201).response.status));
  assert.equal(await liveBinding(issueRace),1);
  pass("invoice issuance and void request serialize under race");

  // Different actors racing through legacy and restricted routes must not
  // create two pending void proposals for the same draft.
  const duplicateRace=await Promise.all([
    request("POST",voidPath(c.id),{session:officer.session,body:financial({version:c.version})}),
    request("POST",b+`invoices/${c.id}/void`,{session:maker,body:financial({version:c.version})}),
  ]);
  assert.equal(duplicateRace.filter(x=>x.response.status===201).length,1);
  assert.equal(duplicateRace.filter(x=>x.response.status===409).length,1);
  const duplicateWinner=duplicateRace.find(x=>x.response.status===201).value.item;
  assert.equal(String(await sql(`SELECT count(*) FROM revenue.billing_adjustments WHERE facility_id='${facility}'::uuid AND invoice_id='${c.id}'::uuid AND kind='void' AND status='pending';`)).trim(),"1");
  await item("POST",b+`adjustments/${duplicateWinner.id}/reject`,checker,financial({version:duplicateWinner.version}),201);
  assert.equal(await liveBinding(auditSource),1);
  pass("concurrent legacy and scoped void requests allow one pending proposal");

  // Replay an identical legacy request after the same actor loses generic write.
  const crossover=await makeOfficer("invoice-void-crossover");
  await call("PATCH","admin/users/"+crossover.session.user.id,maker,{role:"admin"});await relogin(crossover,crossover.recovery[0]);
  const x=await item("POST",b+"invoices",crossover.session,financial({encounter_id:encounter.id,charge_ids:[crossSource.charge_id],package_group_ids:[],due_date:date(7)}),201);
  const crossReq=financial({version:x.version}), legacy=await item("POST",b+`invoices/${x.id}/void`,crossover.session,crossReq,201);
  await call("PATCH","admin/users/"+crossover.session.user.id,maker,{role:"billing_invoice_officer"});await relogin(crossover,crossover.recovery[1]);
  assert.equal((await call("POST",voidPath(x.id),crossover.session,crossReq,200)).item.id,legacy.id);
  await item("POST",b+`adjustments/${legacy.id}/reject`,checker,financial({version:legacy.version}),201);
  pass("same actor replays legacy void through scoped route after role change");

  if(invoiceVoidUI){
    const ui=await makeOfficer("invoice-void-ui"), uiDraft=await draft(browserSource,ui.session);
    const fixture=path.join(root,"work/t11-invoice-void-ui-fixture.json"), marker=path.join(root,"work/t11-invoice-void-ui-done");
    try {
      await writeFile(fixture,JSON.stringify({origin,officer_email:ui.address,officer_secret:ui.secret,reviewer_email:email("maker"),reviewer_secret:makerSecret,password,invoice_id:uiDraft.id,charge_id:browserSource.charge_id,patient_id:patient.id}),{mode:0o600,flag:"wx"});
      console.log("INVOICE_VOID_UI_READY "+origin);
      const deadline=Date.now()+15*60000;let done=false;while(Date.now()<deadline){try{await access(marker);done=true;break;}catch{}await delay(1000);}if(!done)throw Error("Invoice void browser handoff timed out");
    } finally {try{await unlink(fixture);}catch{}try{await unlink(marker);}catch{}}
  }
  return {officer};
}

export async function exerciseInvoiceVoidPackage({call,item,b,financial,date,invoiceRead,group,maker,checker,invoiceVoidFixture,pass}) {
  const draft=await item("POST",b+"invoices",maker,financial({encounter_id:group.encounter_id,charge_ids:[],package_group_ids:[group.id],due_date:date(7)}),201);
  await call("POST",b+`invoice-operations/${draft.id}/void`,invoiceVoidFixture.officer.session,financial({version:draft.version}),403);
  const proposal=await item("POST",b+`invoices/${draft.id}/void`,maker,financial({version:draft.version}),201);
  await item("POST",b+`adjustments/${proposal.id}/approve`,checker,financial({version:proposal.version}),201);
  assert.equal((await invoiceRead(draft.id)).item.status,"void");
  pass("invoice officer cannot request void for a package draft");
}
