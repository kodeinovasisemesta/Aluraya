import assert from "node:assert/strict";
import { randomUUID } from "node:crypto";

let foreignSession;

// Exercises the composed Pharmacy -> Billing owners only in the ephemeral T11 DB.
export async function exerciseReturnWorklist({ phase, call, item, request, expect, sql, maker, clinician, facility, schedule,
  email, login, enroll, patient, patient2, invoiceA, packageInvoice, physicalReturn, packagePhysicalReturn, b, pass }) {
  const path = b + "pharmacy-returns";
  const read = (q = "") => call("GET", path + q, maker);
  const find = async id => (await read("?limit=100&offset=0")).items.find(x => x.return_id === id);
  const counts = async () => (await sql(`SELECT (SELECT count(*) FROM revenue.billing_adjustments), (SELECT count(*) FROM revenue.billing_refunds), (SELECT count(*) FROM revenue.billing_payments), (SELECT count(*) FROM revenue.billing_charge_bindings);`)).trim();
  if (phase === "empty") {
    expect(await request("GET", path), 401, "anonymous return worklist");
    await call("GET", path, clinician, undefined, 403);
    await call("GET", path+"?limit=0", maker, undefined, 422);
    await call("GET", path+"?offset=-1", maker, undefined, 422);
    const list=await read(); assert.deepEqual(list.items, []); assert.equal(list.has_more, false);
    const foreignFacility = randomUUID(), foreignUser = randomUUID();
    await sql(`INSERT INTO iam.users(id,email,name,password_hash,role,facility_id,unit_id,active) SELECT '${foreignUser}'::uuid,'${email("worklist-foreign")}','Synthetic Foreign Billing Admin',password_hash,'admin','${foreignFacility}'::uuid,'${randomUUID()}'::uuid,true FROM iam.users WHERE id='${maker.user.id}'::uuid;`);
    const foreign=await login(email("worklist-foreign")); await enroll(foreign); foreignSession=foreign;
    assert.deepEqual((await call("GET",path,foreign)).items,[]);
    pass("return worklist requires billing read, validates pagination and starts empty per facility");
  } else if (phase === "package_without_invoice") {
    const row=await find(packagePhysicalReturn.id);
    assert.ok(row); assert.equal(row.review_state,"unreviewed"); assert.deepEqual(row.invoices,[]); assert.equal(row.patient_mrn,patient.mrn);
    pass("unreviewed Pharmacy return remains visible without an invoice");
  } else if (phase === "package_invoice") {
    const row=await find(packagePhysicalReturn.id);
    assert.ok(row); assert.deepEqual(row.invoices.map(x=>x.id),[packageInvoice.id]); assert.equal(row.invoices[0].status,"issued");
    pass("return worklist follows the active package charge binding");
  } else if (phase === "package_void") {
    const row=await find(packagePhysicalReturn.id);
    assert.ok(row); assert.deepEqual(row.invoices,[]);
    pass("return worklist retains an unreviewed return after invoice void without a stale candidate");
  } else if (phase === "unreviewed") {
    const before=await counts();
    assert.deepEqual((await call("GET",path,foreignSession)).items,[]);
    const result=await read("?limit=100&offset=0"), row=result.items.find(x=>x.return_id===physicalReturn.id);
    assert.ok(row); assert.equal(row.review_state,"unreviewed"); assert.equal(row.patient_mrn,patient.mrn);
    assert.deepEqual(row.invoices.map(x=>x.id),[invoiceA.id]); assert.equal(row.invoices[0].status,"issued");
    assert.deepEqual(Object.keys(row).sort(),["invoices","patient_mrn","return_id","returned_at","review_state"]);
    assert.deepEqual(Object.keys(row.invoices[0]).sort(),["id","number","status"]);
    assert.ok(!JSON.stringify(result).includes("Synthetic EMR Patient"));
    const page1=await read("?limit=1&offset=0"), page2=await read("?limit=1&offset=1"), page3=await read("?limit=1&offset=2");
    assert.equal(page1.items.length,1); assert.equal(page1.has_more,true); assert.equal(page2.items.length,1); assert.equal(page2.has_more,false); assert.equal(page3.items.length,0);
    assert.deepEqual(new Set([page1.items[0].return_id,page2.items[0].return_id]),new Set([physicalReturn.id,packagePhysicalReturn.id]));
    assert.equal(await counts(),before);
    const audit=JSON.parse(await sql(`SELECT coalesce(json_agg(json_build_object('actor',actor_id,'facility',facility_id,'action',action,'object_id',object_id,'details',details)),'[]'::json)::text FROM audit.events WHERE facility_id='${facility}'::uuid AND action='billing.pharmacy_returns_read';`));
    assert.ok(audit.some(x=>x.actor===maker.user.id && x.facility===facility && x.object_id==="" && JSON.stringify(x.details)==="{}"));
    assert.ok(audit.every(x=>x.actor!==clinician.user.id));
    await sql(`CREATE FUNCTION audit.synthetic_block_return_worklist() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.action='billing.pharmacy_returns_read' THEN RAISE EXCEPTION 'synthetic audit unavailable'; END IF; RETURN NEW; END $$; CREATE TRIGGER synthetic_block_return_worklist BEFORE INSERT ON audit.events FOR EACH ROW EXECUTE FUNCTION audit.synthetic_block_return_worklist();`);
    try { const failed=await request("GET",path,{session:maker}); assert.equal(failed.response.status,503); assert.equal(failed.value.items,undefined); }
    finally { await sql("DROP TRIGGER synthetic_block_return_worklist ON audit.events; DROP FUNCTION audit.synthetic_block_return_worklist();"); }
    assert.equal(await counts(),before);
    const oldPatient=(await sql(`SELECT original_patient_id FROM revenue.billing_invoices WHERE id='${invoiceA.id}'::uuid;`)).trim();
    await sql(`ALTER TABLE revenue.billing_invoices DISABLE TRIGGER billing_invoice_guard; UPDATE revenue.billing_invoices SET original_patient_id='${patient2.id}'::uuid WHERE id='${invoiceA.id}'::uuid; ALTER TABLE revenue.billing_invoices ENABLE TRIGGER billing_invoice_guard;`);
    try { const mismatch=await find(physicalReturn.id); assert.ok(mismatch); assert.deepEqual(mismatch.invoices,[]); }
    finally { await sql(`ALTER TABLE revenue.billing_invoices DISABLE TRIGGER billing_invoice_guard; UPDATE revenue.billing_invoices SET original_patient_id='${oldPatient}'::uuid WHERE id='${invoiceA.id}'::uuid; ALTER TABLE revenue.billing_invoices ENABLE TRIGGER billing_invoice_guard;`); }
    const booking=await item("POST","frontdesk/bookings",maker,{idempotency_key:randomUUID(),schedule_id:schedule.id,patient_id:patient2.id,expected_patient_version:patient2.version,identity_confirmed:true,referral:{kind:"self",source:"",reference:""},verification:{status:"pending",source:"synthetic_intake",reference:"",reason:"No external partner configured"},priority:"normal",priority_reason:""},201);
    const otherEncounter=await item("POST",`frontdesk/bookings/${booking.id}/check-in`,maker,{version:booking.version,idempotency_key:randomUUID(),patient_id:patient2.id,expected_patient_version:patient2.version,identity_confirmed:true},201);
    const oldEncounter=(await sql(`SELECT encounter_id FROM revenue.billing_invoices WHERE id='${invoiceA.id}'::uuid;`)).trim();
    await sql(`ALTER TABLE revenue.billing_invoices DISABLE TRIGGER billing_invoice_guard; UPDATE revenue.billing_invoices SET encounter_id='${otherEncounter.id}'::uuid WHERE id='${invoiceA.id}'::uuid; ALTER TABLE revenue.billing_invoices ENABLE TRIGGER billing_invoice_guard;`);
    try { const mismatch=await find(physicalReturn.id); assert.ok(mismatch); assert.deepEqual(mismatch.invoices,[]); }
    finally { await sql(`ALTER TABLE revenue.billing_invoices DISABLE TRIGGER billing_invoice_guard; UPDATE revenue.billing_invoices SET encounter_id='${oldEncounter}'::uuid WHERE id='${invoiceA.id}'::uuid; ALTER TABLE revenue.billing_invoices ENABLE TRIGGER billing_invoice_guard;`); }
    pass("return worklist has minimal data, stable paging, audit fail-closed and filters wrong-patient/encounter invoice without financial mutation");
  } else if (phase === "pending") {
    const row=await find(physicalReturn.id); assert.ok(row); assert.equal(row.review_state,"credit_pending");
    pass("pending credit appears as pending review without falsely marking return completed");
  } else if (phase === "rejected") {
    const row=await find(physicalReturn.id); assert.ok(row); assert.equal(row.review_state,"unreviewed");
    pass("rejected credit becomes actionable again without treating rejection as a financial decision");
  } else if (phase === "approved") {
    assert.equal(await find(physicalReturn.id),undefined);
    pass("approved credit creates owner decision and leaves the unreviewed worklist");
  } else throw new Error(`Unknown worklist phase ${phase}`);
}
