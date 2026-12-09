import assert from "node:assert/strict";
import path from "node:path";
import { randomUUID } from "node:crypto";

// Data, accounts and privileges below exist only in the isolated synthetic T11 database.
export async function exerciseDraftVoidQueue({call,item,request,expect,sql,maker,checker,clinician,patient,encounter,facility,unitID,email,login,totp,password,origin,b,financial,date,invoiceRead,draftVoidQueueSources,pass,delay,draftVoidQueueUI,root,access,writeFile,unlink}) {
  const createStaff = async (name,role) => {
    const address=email(name);
    await call("POST","admin/users",maker,{email:address,name:`Synthetic ${name}`,password,role,facility_id:facility,unit_id:unitID},201);
    const session=await login(address), me=await call("GET","auth/me",session);
    assert.equal(me.mfa_setup_required,true);
    const locked=await request("GET",b+"draft-voids",{session});
    expect(locked,403,"queue MFA gate");assert.equal(locked.value.error.code,"MFA_REQUIRED");
    const setup=await call("POST","auth/mfa/setup",session,{}), confirmation=await call("POST","auth/mfa/confirm",session,{code:totp(setup.secret)});
    return {address,session,secret:setup.secret,recovery:confirmation.recovery_codes};
  };
  const relogin=async(staff,n)=>{
    const res=await request("POST","auth/login",{body:{email:staff.address,password,recovery_code:staff.recovery[n]}}), data=expect(res,200,"recovery login");
    const cookie=res.response.headers.getSetCookie().find(x=>x.startsWith("aluraya_session="));assert.ok(cookie);
    staff.session={cookie:cookie.split(";")[0],csrf:data.csrf_token,user:data.user};
  };
  const officer=await createStaff("draft-queue-officer","billing_invoice_officer"), reviewer=await createStaff("draft-queue-reviewer","billing_invoice_void_reviewer");
  assert.deepEqual((await call("GET","auth/me",reviewer.session)).permissions,["billing.read","billing.invoice_void.review"]);
  const [firstSource,secondSource,selfSource,creatorSource,issuedSource,legacySource,discountSource,uiSource]=draftVoidQueueSources;
  const draft=async(source,actor=officer.session)=>item("POST",b+(actor.user.role === "billing_invoice_officer" ? "invoice-operations" : "invoices"),actor,financial({encounter_id:encounter.id,charge_ids:[source.charge_id],package_group_ids:[],due_date:date(7)}),201);
  const propose=async(inv,actor=officer.session)=>item("POST",b+(actor.user.role === "billing_invoice_officer" ? `invoice-operations/${inv.id}/void` : `invoices/${inv.id}/void`),actor,financial({version:inv.version}),201);
  const queue=(actor,query="")=>call("GET",b+"draft-voids"+query,actor);
  const beforeCounts=async()=>String(await sql("SELECT (SELECT count(*) FROM revenue.billing_invoices),(SELECT count(*) FROM revenue.billing_charge_bindings),(SELECT count(*) FROM revenue.billing_adjustments),(SELECT count(*) FROM revenue.billing_payments),(SELECT count(*) FROM revenue.billing_receipts),(SELECT count(*) FROM finance.settlement_intents); ")).trim();
  expect(await request("GET",b+"draft-voids"),401,"queue anonymous");
  await call("GET",b+"draft-voids",officer.session,undefined,403);
  await call("GET",b+"draft-voids",clinician,undefined,403);
  const [first,second]=await Promise.all([draft(firstSource),draft(secondSource)]);
  const [firstPending,secondPending]=await Promise.all([propose(first),propose(second)]);
  const targetIssued=await draft(issuedSource),issued=await item("POST",b+`invoice-operations/${targetIssued.id}/issue`,officer.session,financial({version:targetIssued.version}),201);
  const issuedPending=await propose(issued,maker);
  const discountDraft=await draft(discountSource),discountInvoice=await item("POST",b+`invoice-operations/${discountDraft.id}/issue`,officer.session,financial({version:discountDraft.version}),201);
  const discount=await item("POST",b+"adjustments",maker,financial({invoice_id:discountInvoice.id,version:discountInvoice.version,kind:"discount",patient_amount:"1",payer_amount:"0"}),201);
  // Simulate a pre-existing duplicate void with an owner-only insert; the application now prohibits creating these.
  const legacy=await draft(legacySource),legacyFirst=await propose(legacy),legacyID=randomUUID();
  await sql(`INSERT INTO revenue.billing_adjustments(id,facility_id,invoice_id,kind,patient_amount,payer_amount,pharmacy_return_id,return_snapshot,status,version,reason,evidence_ref,decision_reason,decision_evidence,finance_snapshot,created_by,reviewed_by,reviewed_at,created_at) SELECT '${legacyID}'::uuid,facility_id,invoice_id,kind,patient_amount,payer_amount,pharmacy_return_id,return_snapshot,status,version,reason,evidence_ref,decision_reason,decision_evidence,finance_snapshot,created_by,reviewed_by,reviewed_at,created_at FROM revenue.billing_adjustments WHERE id='${legacyFirst.id}'::uuid AND facility_id='${facility}'::uuid;`);
  await item("POST",b+`adjustments/${legacyFirst.id}/approve`,checker,financial({version:legacyFirst.version}),201);
  const requester=await createStaff("queue-self-request","admin"), requesterInvoice=await draft(selfSource,requester.session),requesterPending=await propose(requesterInvoice,requester.session);
  await call("PATCH","admin/users/"+requester.session.user.id,maker,{role:"billing_invoice_void_reviewer"});await relogin(requester,0);
  const creator=await createStaff("queue-self-creator","admin"),creatorInvoice=await draft(creatorSource,creator.session),creatorPending=await propose(creatorInvoice,maker);
  await call("PATCH","admin/users/"+creator.session.user.id,maker,{role:"billing_invoice_void_reviewer"});await relogin(creator,0);
  const counts=await beforeCounts(), all=await queue(reviewer.session,"?limit=100&offset=0");
  assert.equal(await beforeCounts(),counts); assert.equal(all.limit,100); assert.equal(all.offset,0);assert.equal(all.has_more,false);
  const byID=new Map(all.items.map(x=>[x.id,x]));
  for(const id of [firstPending.id,secondPending.id,requesterPending.id,creatorPending.id]) assert.equal(byID.get(id)?.reviewability,"ready");
  assert.equal(byID.get(issuedPending.id)?.reviewability,"not_draft");assert.equal(byID.get(legacyID)?.reviewability,"not_draft");
  assert.equal(byID.has(legacyFirst.id),false);assert.equal(byID.has(discount.id),false);
  assert.equal((await queue(requester.session,"?limit=100")).items.find(x=>x.id===requesterPending.id)?.reviewability,"self_request");
  assert.equal((await queue(creator.session,"?limit=100")).items.find(x=>x.id===creatorPending.id)?.reviewability,"self_creator");
  for(const row of all.items){assert.equal(row.kind,"void");assert.equal(row.status,"pending");assert.ok(["ready","self_request","self_creator","not_draft","non_direct"].includes(row.reviewability));for(const sensitive of ["patient_snapshot","national_id","nik","date_of_birth","return_snapshot"])assert.equal(Object.hasOwn(row,sensitive),false);}
  const pages=[];let offset=0;for(let i=0;i<20;i++){const page=await queue(reviewer.session,`?limit=2&offset=${offset}`);assert.equal(page.offset,offset);assert.equal(page.limit,2);pages.push(...page.items);if(!page.has_more)break;assert.equal(page.items.length,2);offset+=2;}
  assert.deepEqual(pages.map(x=>x.id),all.items.map(x=>x.id));assert.equal(new Set(pages.map(x=>x.id)).size,pages.length);
  assert.deepEqual((await queue(reviewer.session,"?limit=2&offset=10000")).items,[]);
  for(const q of ["?limit=0","?limit=101","?offset=-1"]) await call("GET",b+"draft-voids"+q,reviewer.session,undefined,422);
  const foreignFacility=randomUUID(),foreignID=randomUUID(),foreignAddress=email("queue-foreign");
  await sql(`INSERT INTO iam.users(id,email,name,password_hash,role,facility_id,unit_id,active) SELECT '${foreignID}'::uuid,'${foreignAddress}','Synthetic Foreign Queue Reviewer',password_hash,'billing_invoice_void_reviewer','${foreignFacility}'::uuid,'${randomUUID()}'::uuid,true FROM iam.users WHERE id='${reviewer.session.user.id}'::uuid;`);
  const foreign=await login(foreignAddress),setup=await call("POST","auth/mfa/setup",foreign,{});await call("POST","auth/mfa/confirm",foreign,{code:totp(setup.secret)});
  assert.deepEqual((await queue(foreign,"?limit=100")).items,[]);
  const audit=JSON.parse(await sql(`SELECT COALESCE(json_agg(json_build_object('actor',actor_id,'facility',facility_id,'details',details)),'[]'::json)::text FROM audit.events WHERE facility_id='${facility}'::uuid AND action='billing.draft_void_queue_read';`));
  assert.ok(audit.some(x=>x.actor===reviewer.session.user.id && x.facility===facility && JSON.stringify(x.details)==="{}"));
  await sql(`CREATE FUNCTION audit.synthetic_block_draft_queue() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.action='billing.draft_void_queue_read' THEN RAISE EXCEPTION 'synthetic audit unavailable'; END IF; RETURN NEW; END $$; CREATE TRIGGER synthetic_block_draft_queue BEFORE INSERT ON audit.events FOR EACH ROW EXECUTE FUNCTION audit.synthetic_block_draft_queue();`);
  try{const blocked=await request("GET",b+"draft-voids",{session:reviewer.session});assert.equal(blocked.response.status,503);assert.equal(blocked.value.items,undefined);}finally{await sql("DROP TRIGGER synthetic_block_draft_queue ON audit.events; DROP FUNCTION audit.synthetic_block_draft_queue();");}
  assert.equal(await beforeCounts(),counts);
  pass("draft void queue scopes MFA, facility, decision classes, privacy, pagination and fail-closed audit without financial mutation");
  // Decisions may change after queue read: stale candidates must be rechecked by the owner.
  await item("POST",b+`draft-voids/${secondPending.id}/reject`,reviewer.session,financial({version:secondPending.version}),201);
  assert.equal((await queue(reviewer.session,"?limit=100")).items.some(x=>x.id===secondPending.id),false);
  await call("POST",b+`draft-voids/${secondPending.id}/approve`,reviewer.session,financial({version:secondPending.version}),409);
  assert.equal((await invoiceRead(second.id)).item.status,"draft");
  pass("queue loses rejected item and stale decisions are rejected by owner");
  if(draftVoidQueueUI){
    const uiInvoice=await draft(uiSource),uiPending=await propose(uiInvoice);
    const fixture=path.join(root,"work/t11-draft-void-queue-ui-fixture.json"),marker=path.join(root,"work/t11-draft-void-queue-ui-done");
    try{await writeFile(fixture,JSON.stringify({origin,officer_email:officer.address,officer_secret:officer.secret,reviewer_email:reviewer.address,reviewer_secret:reviewer.secret,password,invoice_id:uiInvoice.id,adjustment_id:uiPending.id,charge_id:uiSource.charge_id,patient_id:patient.id}),{mode:0o600,flag:"wx"});console.log("DRAFT_VOID_QUEUE_UI_READY "+origin);const deadline=Date.now()+15*60000;let done=false;while(Date.now()<deadline){try{await access(marker);done=true;break;}catch{}await delay(1000);}if(!done)throw Error("Draft void queue browser handoff timed out");}finally{try{await unlink(fixture);}catch{}try{await unlink(marker);}catch{}}
  }
  return {reviewer};
}

export async function exerciseDraftVoidQueuePackage({call,item,b,financial,date,group,maker,checker,draftVoidQueueFixture,pass}){
  const draft=await item("POST",b+"invoices",maker,financial({encounter_id:group.encounter_id,charge_ids:[],package_group_ids:[group.id],due_date:date(7)}),201);
  const pending=await item("POST",b+`invoices/${draft.id}/void`,maker,financial({version:draft.version}),201);
  const queue=await call("GET",b+"draft-voids?limit=100",draftVoidQueueFixture.reviewer.session);
  assert.equal(queue.items.find(x=>x.id===pending.id)?.reviewability,"non_direct");
  await call("POST",b+`draft-voids/${pending.id}/approve`,draftVoidQueueFixture.reviewer.session,financial({version:pending.version}),403);
  await item("POST",b+`adjustments/${pending.id}/approve`,checker,financial({version:pending.version}),201);
  pass("package void is visible for escalation but is not actionable by restricted reviewer");
}
