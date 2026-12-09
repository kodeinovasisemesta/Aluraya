import assert from "node:assert/strict";
import path from "node:path";
import { randomUUID } from "node:crypto";

// All sources, accounts and invoices are owner-composed in the isolated T11 database.
export async function exerciseDraftVoidReviewer({call,item,request,expect,sql,maker,checker,clinician,patient,patient2,encounter,facility,unitID,email,login,totp,password,origin,b,financial,date,invoiceRead,draftVoidReviewerSources,pass,delay,draftVoidReviewerUI,root,access,writeFile,unlink}) {
  const createStaff = async (name,role) => {
    const address=email(name);
    await call("POST","admin/users",maker,{email:address,name:"Synthetic "+name,password,role,facility_id:facility,unit_id:unitID},201);
    const session=await login(address), me=await call("GET","auth/me",session);
    assert.equal(me.mfa_setup_required,true);
    const locked=await request("GET",b+"invoices",{session});expect(locked,403,"MFA guard");assert.equal(locked.value.error.code,"MFA_REQUIRED");
    const setup=await call("POST","auth/mfa/setup",session,{}), confirmed=await call("POST","auth/mfa/confirm",session,{code:totp(setup.secret)});
    assert.equal(confirmed.recovery_codes.length,8);
    return {address,session,secret:setup.secret,recovery:confirmed.recovery_codes};
  };
  const relogin=async(staff,n)=>{
    const res=await request("POST","auth/login",{body:{email:staff.address,password,recovery_code:staff.recovery[n]}}), data=expect(res,200,"recovery login");
    const cookie=res.response.headers.getSetCookie().find(x=>x.startsWith("aluraya_session="));assert.ok(cookie);
    staff.session={cookie:cookie.split(";")[0],csrf:data.csrf_token,user:data.user};
  };
  const officer=await createStaff("draft-review-officer","billing_invoice_officer"), reviewer=await createStaff("draft-review-reviewer","billing_invoice_void_reviewer"), otherReviewer=await createStaff("draft-review-other","billing_invoice_void_reviewer");
  assert.deepEqual((await call("GET","auth/me",reviewer.session)).permissions,["billing.read","billing.invoice_void.review"]);
  const [approvedSource,rejectedSource,raceSource,selfSource,creatorSource,nonvoidSource,issuedSource,replaySource,uiSource]=draftVoidReviewerSources;
  const draft=async(source,actor=officer.session)=>item("POST",b+(actor.user.role === "billing_invoice_officer" ? "invoice-operations" : "invoices"),actor,financial({encounter_id:encounter.id,charge_ids:[source.charge_id],package_group_ids:[],due_date:date(7)}),201);
  const propose=async(invoice,actor=officer.session)=>item("POST",b+`invoice-operations/${invoice.id}/void`,actor,financial({version:invoice.version}),201);
  const review=(id,action)=>b+`draft-voids/${id}/${action}`;
  const binding=async(source)=>Number(String(await sql(`SELECT count(*) FROM revenue.billing_charge_bindings WHERE facility_id='${facility}'::uuid AND charge_id='${source.charge_id}'::uuid AND active;`)).trim());
  const financialCounts=async()=>String(await sql("SELECT (SELECT count(*) FROM revenue.billing_payments),(SELECT count(*) FROM revenue.billing_receipts),(SELECT count(*) FROM revenue.billing_allocations),(SELECT count(*) FROM finance.settlement_intents);")).trim();
  const initialCounts=await financialCounts();

  const a=await draft(approvedSource), pending=await propose(a), decision=financial({version:pending.version});
  for(const route of [b+"payments",b+"refunds",b+"adjustments",b+`adjustments/${pending.id}/approve`,b+`return-adjustments/${pending.id}/approve`,"admin/users"]) await call("POST",route,reviewer.session,{},403);
  for(const route of ["admin/users","mpi/patients/"+patient.id,"pharmacy/dispensing/cases","emr/worklist"]) await call("GET",route,reviewer.session,undefined,403);
  await call("POST",review(pending.id,"approve"),officer.session,decision,403);
  await call("POST",review(pending.id,"approve"),clinician,decision,403);
  expect(await request("POST",review(pending.id,"approve"),{session:reviewer.session,body:decision,csrf:"bad"}),403,"review csrf");
  expect(await request("POST",review(pending.id,"approve"),{session:reviewer.session,body:decision,originValue:"https://invalid.example"}),403,"review origin");
  await call("POST",review(pending.id,"approve"),reviewer.session,{...decision,idempotency_key:randomUUID(),version:pending.version+1},409);
  await call("POST",review(pending.id,"approve"),reviewer.session,{...decision,idempotency_key:randomUUID(),patient_id:patient2.id},409);
  const foreignID=randomUUID(),foreignFacility=randomUUID(),foreignAddress=email("draft-review-foreign");
  await sql(`INSERT INTO iam.users(id,email,name,password_hash,role,facility_id,unit_id,active) SELECT '${foreignID}'::uuid,'${foreignAddress}','Synthetic Foreign Reviewer',password_hash,'billing_invoice_void_reviewer','${foreignFacility}'::uuid,'${randomUUID()}'::uuid,true FROM iam.users WHERE id='${reviewer.session.user.id}'::uuid;`);
  const foreign=await login(foreignAddress), setup=await call("POST","auth/mfa/setup",foreign,{});await call("POST","auth/mfa/confirm",foreign,{code:totp(setup.secret)});
  const foreignDecision=await request("POST",review(pending.id,"approve"),{session:foreign,body:{...decision,patient_id:randomUUID(),idempotency_key:randomUUID()}});assert.ok([403,404,409,422].includes(foreignDecision.response.status));
  await sql(`CREATE FUNCTION audit.synthetic_block_draft_reviewer() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.action='billing.adjustment_approve' THEN RAISE EXCEPTION 'synthetic audit unavailable'; END IF; RETURN NEW; END $$; CREATE TRIGGER synthetic_block_draft_reviewer BEFORE INSERT ON audit.events FOR EACH ROW EXECUTE FUNCTION audit.synthetic_block_draft_reviewer();`);
  try {await call("POST",review(pending.id,"approve"),reviewer.session,decision,503);} finally {await sql("DROP TRIGGER synthetic_block_draft_reviewer ON audit.events; DROP FUNCTION audit.synthetic_block_draft_reviewer();");}
  assert.equal((await invoiceRead(a.id)).item.status,"draft");assert.equal(await binding(approvedSource),1);
  const decided=await item("POST",review(pending.id,"approve"),reviewer.session,decision,201);assert.equal(decided.status,"approved");
  assert.equal((await invoiceRead(a.id)).item.status,"void");assert.equal(await binding(approvedSource),0);
  assert.equal((await call("POST",review(pending.id,"approve"),reviewer.session,decision,200)).item.id,pending.id);
  // Same actor retried the exact restricted decision after promotion to admin.
  await call("PATCH","admin/users/"+reviewer.session.user.id,maker,{role:"admin"});await relogin(reviewer,0);
  assert.equal((await call("POST",b+`adjustments/${pending.id}/approve`,reviewer.session,decision,200)).item.id,pending.id);
  await call("PATCH","admin/users/"+reviewer.session.user.id,maker,{role:"billing_invoice_void_reviewer"});await relogin(reviewer,1);
  assert.equal(await financialCounts(),initialCounts);
  const replacement=await draft(approvedSource);assert.equal(replacement.status,"draft");assert.equal(await binding(approvedSource),1);
  pass("draft reviewer MFA, role/facility, CSRF, stale identity, rollback, scoped approval and replay");

  const rejected=await draft(rejectedSource), r=await propose(rejected);
  assert.equal((await item("POST",review(r.id,"reject"),reviewer.session,financial({version:r.version}),201)).status,"rejected");
  assert.equal(await binding(rejectedSource),1);assert.equal((await invoiceRead(rejected.id)).item.status,"draft");
  assert.equal((await item("POST",b+`invoice-operations/${rejected.id}/issue`,officer.session,financial({version:rejected.version}),201)).status,"issued");
  pass("draft void rejection retains binding and permits issuing the draft");

  const raceInvoice=await draft(raceSource), racePending=await propose(raceInvoice);
  const concurrent=await Promise.all(["approve","reject"].map(action=>request("POST",review(racePending.id,action),{session:reviewer.session,body:financial({version:racePending.version})})));
  assert.equal(concurrent.filter(x=>x.response.status===201).length,1);assert.equal(concurrent.filter(x=>x.response.status===409).length,1);
  pass("draft reviewer competing decisions serialize on one pending version");

  // Same person is requester and reviewer after permission change: still denied.
  const self=await draft(selfSource), selfProposal=await propose(self);
  await call("PATCH","admin/users/"+officer.session.user.id,maker,{role:"billing_invoice_void_reviewer"});await relogin(officer,0);
  await call("POST",review(selfProposal.id,"approve"),officer.session,financial({version:selfProposal.version}),403);
  await call("PATCH","admin/users/"+officer.session.user.id,maker,{role:"billing_invoice_officer"});await relogin(officer,1);
  await item("POST",review(selfProposal.id,"reject"),reviewer.session,financial({version:selfProposal.version}),201);
  // Reviewer is original invoice creator, while another admin requests the void.
  await call("PATCH","admin/users/"+otherReviewer.session.user.id,maker,{role:"admin"});await relogin(otherReviewer,0);
  const creator=await item("POST",b+"invoices",otherReviewer.session,financial({encounter_id:encounter.id,charge_ids:[creatorSource.charge_id],package_group_ids:[],due_date:date(7)}),201);
  const creatorProposal=await item("POST",b+`invoices/${creator.id}/void`,maker,financial({version:creator.version}),201);
  await call("PATCH","admin/users/"+otherReviewer.session.user.id,maker,{role:"billing_invoice_void_reviewer"});await relogin(otherReviewer,1);
  await call("POST",review(creatorProposal.id,"approve"),otherReviewer.session,financial({version:creatorProposal.version}),403);
  await item("POST",review(creatorProposal.id,"reject"),reviewer.session,financial({version:creatorProposal.version}),201);
  pass("reviewer differs from both cancellation requester and original invoice creator across role changes");

  const nonvoid=await draft(nonvoidSource);
  const issued=await item("POST",b+`invoice-operations/${nonvoid.id}/issue`,officer.session,financial({version:nonvoid.version}),201);
  const discount=await item("POST",b+"adjustments",maker,financial({invoice_id:issued.id,version:issued.version,kind:"discount",patient_amount:"1",payer_amount:"0"}),201);
  await call("POST",review(discount.id,"approve"),reviewer.session,financial({version:discount.version}),403);
  await item("POST",b+`adjustments/${discount.id}/reject`,checker,financial({version:discount.version}),201);
  const everIssued=await draft(issuedSource), issued2=await item("POST",b+`invoice-operations/${everIssued.id}/issue`,officer.session,financial({version:everIssued.version}),201);
  const issuedVoid=await item("POST",b+`invoices/${issued2.id}/void`,maker,financial({version:issued2.version}),201);
  await call("POST",review(issuedVoid.id,"approve"),reviewer.session,financial({version:issuedVoid.version}),403);
  const oldDecision=financial({version:issuedVoid.version});
  await call("PATCH","admin/users/"+otherReviewer.session.user.id,maker,{role:"admin"});await relogin(otherReviewer,2);
  await item("POST",b+`adjustments/${issuedVoid.id}/approve`,otherReviewer.session,oldDecision,201);
  await call("PATCH","admin/users/"+otherReviewer.session.user.id,maker,{role:"billing_invoice_void_reviewer"});await relogin(otherReviewer,3);
  await call("POST",review(issuedVoid.id,"approve"),otherReviewer.session,oldDecision,403);
  pass("restricted reviewer cannot decide non-void or ever-issued invoice, including legacy replay");

  // A prior general-route review for an eligible draft must replay under same user/key.
  await call("PATCH","admin/users/"+otherReviewer.session.user.id,maker,{role:"admin"});await relogin(otherReviewer,4);
  const replayInvoice=await draft(replaySource), replayProposal=await propose(replayInvoice), replayDecision=financial({version:replayProposal.version});
  await item("POST",b+`adjustments/${replayProposal.id}/approve`,otherReviewer.session,replayDecision,201);
  await call("PATCH","admin/users/"+otherReviewer.session.user.id,maker,{role:"billing_invoice_void_reviewer"});await relogin(otherReviewer,5);
  assert.equal((await call("POST",review(replayProposal.id,"approve"),otherReviewer.session,replayDecision,200)).item.id,replayProposal.id);
  pass("eligible draft review replays once across legacy and restricted routes after role change");

  if(draftVoidReviewerUI){
    const uiOfficer=await createStaff("draft-review-ui-officer","billing_invoice_officer"), uiReviewer=await createStaff("draft-review-ui-reviewer","billing_invoice_void_reviewer");
    const uiDraft=await draft(uiSource,uiOfficer.session),uiProposal=await propose(uiDraft,uiOfficer.session);
    const fixture=path.join(root,"work/t11-draft-void-reviewer-ui-fixture.json"),marker=path.join(root,"work/t11-draft-void-reviewer-ui-done");
    try {
      await writeFile(fixture,JSON.stringify({origin,officer_email:uiOfficer.address,officer_secret:uiOfficer.secret,reviewer_email:uiReviewer.address,reviewer_secret:uiReviewer.secret,password,invoice_id:uiDraft.id,adjustment_id:uiProposal.id,charge_id:uiSource.charge_id,patient_id:patient.id}),{mode:0o600,flag:"wx"});
      console.log("DRAFT_VOID_REVIEWER_UI_READY "+origin);
      const deadline=Date.now()+15*60000;let done=false;while(Date.now()<deadline){try{await access(marker);done=true;break;}catch{}await delay(1000);}if(!done)throw Error("Draft void reviewer browser handoff timed out");
    } finally {try{await unlink(fixture);}catch{}try{await unlink(marker);}catch{}}
  }
  return {reviewer};
}

export async function exerciseDraftVoidReviewerPackage({call,item,b,financial,date,group,maker,checker,draftVoidReviewerFixture,pass}) {
  const draft=await item("POST",b+"invoices",maker,financial({encounter_id:group.encounter_id,charge_ids:[],package_group_ids:[group.id],due_date:date(7)}),201);
  const proposal=await item("POST",b+`invoices/${draft.id}/void`,maker,financial({version:draft.version}),201);
  await call("POST",b+`draft-voids/${proposal.id}/approve`,draftVoidReviewerFixture.reviewer.session,financial({version:proposal.version}),403);
  await item("POST",b+`adjustments/${proposal.id}/approve`,checker,financial({version:proposal.version}),201);
  pass("restricted draft reviewer cannot decide invoice package");
}
