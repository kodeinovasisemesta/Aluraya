import assert from "node:assert/strict";
import path from "node:path";
import { randomUUID } from "node:crypto";

// Only synthetic records in the isolated T11 database; no external services.
export async function exerciseBillingMrn({call,item,request,expect,sql,maker,checker,clinician,patient,patient2,patient3,encounter,facility,unitID,email,login,totp,password,origin,b,financial,date,createPatient,billingMrnSources,billingMrnOtherSources,billingMrnOtherEncounter,pass,delay,billingMrnUI,root,access,writeFile,unlink}) {
  const routes = {officer:b+"invoice-patient-lookup",cashier:b+"cashier-patient-lookup"};
  async function role(label, roleName, route) {
    const address=email(label);
    await call("POST","admin/users",maker,{email:address,name:"Synthetic "+label,password,role:roleName,facility_id:facility,unit_id:unitID},201);
    const session=await login(address);
    expect(await request("POST",route,{session,body:{mrn:patient.mrn}}),403,"lookup requires MFA");
    const setup=await call("POST","auth/mfa/setup",session,{});
    await call("POST","auth/mfa/confirm",session,{code:totp(setup.secret)});
    return {session,address,secret:setup.secret};
  }
  const officer=await role("mrn-officer","billing_invoice_officer",routes.officer);
  const cashier=await role("mrn-cashier","billing_cashier",routes.cashier);
  await call("POST",routes.cashier,officer.session,{mrn:patient.mrn},403);
  await call("POST",routes.officer,cashier.session,{mrn:patient.mrn},403);
  await call("POST",routes.officer,clinician,{mrn:patient.mrn},403);
  expect(await request("POST",routes.officer,{session:officer.session,csrf:"invalid",body:{mrn:patient.mrn}}),403,"lookup CSRF");
  for(const actor of [officer,cashier]) {
    await call("GET","mpi/patients/"+patient.id,actor.session,undefined,403);
    await call("GET","emr/worklist",actor.session,undefined,403);
  }
  const foreignFacility=randomUUID(),foreignID=randomUUID(),foreignAddress=email("mrn-foreign");
  await sql(`INSERT INTO iam.users(id,email,name,password_hash,role,facility_id,unit_id,active) SELECT '${foreignID}'::uuid,'${foreignAddress}','Synthetic Foreign Billing Staff',password_hash,'billing_invoice_officer','${foreignFacility}'::uuid,'${randomUUID()}'::uuid,true FROM iam.users WHERE id='${officer.session.user.id}'::uuid;`);
  const foreign=await login(foreignAddress), fs=await call("POST","auth/mfa/setup",foreign,{});await call("POST","auth/mfa/confirm",foreign,{code:totp(fs.secret)});
  await call("POST",routes.officer,foreign,{mrn:patient.mrn},404);
  const lookup=async(actor,route,mrn,status=200)=>call("POST",route,actor.session,{mrn},status);
  const counts=()=>sql(`SELECT (SELECT count(*) FROM revenue.billing_invoices),(SELECT count(*) FROM revenue.billing_payments),(SELECT count(*) FROM revenue.billing_charge_bindings);`);
  const before=await counts();
  for(const [actor,route] of [[officer,routes.officer],[cashier,routes.cashier]]) {
    const got=await lookup(actor,route,`  ${patient.mrn.toLowerCase()}  `);
    assert.equal(got.item.patient.id,patient.id);assert.equal(got.item.matched_alias,false);
    assert.deepEqual(Object.keys(got.item.patient).sort(),["birth_date","id","mrn","name","sex","version"]);
    for(const mrn of ["","x","x".repeat(81),"abc\n"])await lookup(actor,route,mrn,422);
    await lookup(actor,route,"SYN-UNKNOWN-"+randomUUID(),404);
  }
  assert.equal(await counts(),before,"lookups must not create financial records");
  await sql(`CREATE FUNCTION audit.synthetic_block_mrn_lookup() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.action='billing.patient_lookup_read' THEN RAISE EXCEPTION 'synthetic audit unavailable'; END IF; RETURN NEW; END $$; CREATE TRIGGER synthetic_block_mrn_lookup BEFORE INSERT ON audit.events FOR EACH ROW EXECUTE FUNCTION audit.synthetic_block_mrn_lookup();`);
  try {const result=await request("POST",routes.officer,{session:officer.session,body:{mrn:patient.mrn}});expect(result,503,"lookup audit failure closes");assert.equal(result.value.item,undefined);}
  finally {await sql("DROP TRIGGER synthetic_block_mrn_lookup ON audit.events; DROP FUNCTION audit.synthetic_block_mrn_lookup();");}
  const a=await createPatient("Synthetic Ambiguous One"),z=await createPatient("Synthetic Ambiguous Two"),duplicate="SYNCASE"+randomUUID().replaceAll("-","");
  await sql(`UPDATE mpi.patients SET mrn='${duplicate.toLowerCase()}' WHERE id='${a.id}'::uuid; UPDATE mpi.patients SET mrn='${duplicate.toUpperCase()}' WHERE id='${z.id}'::uuid;`);
  const ambiguous=await lookup(officer,routes.officer,duplicate,409);assert.equal(ambiguous.item,undefined);assert.ok(!JSON.stringify(ambiguous).includes("Synthetic Ambiguous"));
  const otherBody=financial({patient_id:patient2.id,patient_version:patient2.version,encounter_id:billingMrnOtherEncounter.id,charge_ids:[billingMrnOtherSources[0].charge_id],package_group_ids:[],due_date:date(7)});
  const otherDraft=await item("POST",b+"invoice-operations",officer.session,otherBody,201);
  const otherInvoice=await item("POST",b+`invoice-operations/${otherDraft.id}/issue`,officer.session,financial({patient_id:patient2.id,patient_version:patient2.version,version:otherDraft.version}),201);
  const source=(await call("GET","mpi/patients/"+patient.id,maker)).patient;
  const target=(await call("GET","mpi/patients/"+patient3.id,maker)).patient;
  const stale=(await lookup(officer,routes.officer,source.mrn)).item.patient;
  let merge=await item("POST","mpi/merges",maker,{source_id:source.id,target_id:target.id,source_version:source.version,target_version:target.version,reason:"Synthetic explicit duplicate",evidence:"Synthetic identity review evidence"},201);
  const [approval,racing]=await Promise.all([
    item("POST",`mpi/merges/${merge.id}/approve`,checker,{version:merge.version,decision_note:"Synthetic independent review"}),
    request("POST",routes.officer,{session:officer.session,body:{mrn:source.mrn}}),
  ]);
  merge=approval;
  assert.ok([200,409].includes(racing.response.status),"lookup and merge must resolve consistently or reject the race");
  if(racing.response.status===200) {
    const resolved=racing.value.item;
    assert.ok((resolved.patient.id===source.id && resolved.matched_alias===false) || (resolved.patient.id===target.id && resolved.matched_alias===true));
  }
  const canonical=(await call("GET","mpi/patients/"+source.id,maker)).canonical_patient;
  for(const [actor,route] of [[officer,routes.officer],[cashier,routes.cashier]]) {
    const alias=await lookup(actor,route,source.mrn),current=await lookup(actor,route,canonical.mrn);
    assert.equal(alias.item.patient.id,canonical.id);assert.equal(alias.item.patient.version,canonical.version);assert.equal(alias.item.matched_alias,true);
    assert.equal(current.item.patient.id,canonical.id);assert.equal(current.item.matched_alias,false);
  }
  const body=financial({patient_id:stale.id,patient_version:stale.version,encounter_id:encounter.id,charge_ids:[billingMrnSources[0].charge_id],package_group_ids:[],due_date:date(7)});
  await call("POST",b+"invoice-operations",officer.session,body,409);
  const context=(await call("GET",b+`invoice-sources/${billingMrnSources[0].charge_id}/context`,officer.session)).item;
  assert.equal(context.patient.id,canonical.id);assert.equal(context.patient.version,canonical.version);
  const currentBody={...body,idempotency_key:randomUUID(),patient_id:canonical.id,patient_version:canonical.version};
  const draft=await item("POST",b+"invoice-operations",officer.session,currentBody,201);
  assert.equal(draft.status,"draft");
  const issued=await item("POST",b+`invoice-operations/${draft.id}/issue`,officer.session,financial({patient_id:canonical.id,patient_version:canonical.version,version:draft.version}),201);
  assert.equal(issued.status,"issued");
  async function pages(route,actor) {
    const all=[];
    for(let offset=0;offset<100;offset++) {
      const page=await call("GET",`${route}${route.includes("?")?"&":"?"}limit=1&offset=${offset}`,actor.session);
      all.push(...page.items);if(!page.has_more) return all;
    }
    throw Error("pagination did not terminate");
  }
  const work=await pages(b+`worklist?patient_id=${canonical.id}`,officer);
  assert.ok(work.some(x=>x.id===billingMrnSources[1].charge_id),"merged source must remain visible through canonical patient");
  const invoices=await pages(b+`invoices?patient_id=${canonical.id}`,cashier);
  assert.ok(invoices.some(x=>x.id===issued.id),"merged invoice must remain visible through canonical patient");
  const otherWork=await pages(b+`worklist?patient_id=${patient2.id}`,officer);
  assert.ok(otherWork.some(x=>x.id===billingMrnOtherSources[1].charge_id));
  const allWork=await pages(b+"worklist",officer);
  const positions=[billingMrnSources[1].charge_id,billingMrnOtherSources[1].charge_id,billingMrnSources[2].charge_id].map(id=>allWork.findIndex(x=>x.id===id));
  assert.ok(positions[0]>=0 && positions[0]<positions[1] && positions[1]<positions[2],"unfiltered charges must interleave across patients");
  const otherInvoices=await pages(b+`invoices?patient_id=${patient2.id}`,cashier);
  assert.deepEqual(otherInvoices.map(x=>x.id),[otherInvoice.id]);
  const allInvoices=await pages(b+"invoices",cashier);
  assert.ok(allInvoices.findIndex(x=>x.id===issued.id)<allInvoices.findIndex(x=>x.id===otherInvoice.id));
  assert.ok(allInvoices.findIndex(x=>x.id===otherInvoice.id)<allInvoices.length-1,"other-patient invoice must separate matching invoices");
  const audit=await sql(`SELECT coalesce(jsonb_agg(jsonb_build_object('id',object_id,'details',details))::text,'[]') FROM audit.events WHERE action='billing.patient_lookup_read' AND facility_id='${facility}'::uuid;`);
  assert.ok(!audit.includes(source.mrn));assert.ok(!audit.includes(canonical.mrn));assert.ok(!audit.includes(source.name));
  pass("exact MRN lookup is role-scoped, private, audited, facility-isolated, and preserves merged identity through billing and paging");
  if (billingMrnUI) {
    const fixture=path.join(root,"work/t11-billing-mrn-ui-fixture.json"),marker=path.join(root,"work/t11-billing-mrn-ui-done");
    try {
      await writeFile(fixture,JSON.stringify({origin,officer_email:officer.address,officer_secret:officer.secret,cashier_email:cashier.address,cashier_secret:cashier.secret,password,canonical_mrn:canonical.mrn,alias_mrn:source.mrn,charge_id:billingMrnSources[1].charge_id,invoice_id:issued.id,canonical_patient_id:canonical.id}),{mode:0o600,flag:"wx"});
      console.log("BILLING_MRN_UI_READY "+origin);
      const deadline=Date.now()+15*60000;let done=false;while(Date.now()<deadline){try{await access(marker);done=true;break;}catch{}await delay(1000);}if(!done)throw Error("Billing MRN browser handoff timed out");
    } finally {try{await unlink(fixture);}catch{}try{await unlink(marker);}catch{}}
  }
}
