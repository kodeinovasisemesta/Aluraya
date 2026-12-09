import assert from "node:assert/strict";
import { randomUUID } from "node:crypto";

// The real return, invoice, charge, and identity are owner-composed in the isolated T11 fixture.
export async function exerciseReturnCandidates({call, request, expect, sql, maker, clinician, facility,
  email, login, enroll, invoiceRead, physicalReturn, invoiceA, invoiceB, patient2, packageInvoice, packagePhysicalReturn, b, pass}) {
  const path = id => b + `pharmacy-returns/${id}/invoices`;
  const before = await invoiceRead(invoiceA.id);
  const counts = async () => (await sql(`SELECT (SELECT count(*) FROM revenue.billing_adjustments), (SELECT count(*) FROM revenue.billing_refunds), (SELECT count(*) FROM revenue.billing_payments), (SELECT count(*) FROM revenue.billing_charge_bindings);`)).trim();
  const countsBefore = await counts();
  expect(await request("GET", path(physicalReturn.id)), 401, "anonymous return candidate read");
  await call("GET", path(physicalReturn.id), clinician, undefined, 403);
  const foreignFacility = randomUUID(), foreignUser = randomUUID();
  await sql(`INSERT INTO iam.users(id,email,name,password_hash,role,facility_id,unit_id,active) SELECT '${foreignUser}'::uuid,'${email("return-foreign")}','Synthetic Foreign Return Admin',password_hash,'admin','${foreignFacility}'::uuid,'${randomUUID()}'::uuid,true FROM iam.users WHERE id='${maker.user.id}'::uuid;`);
  const foreign = await login(email("return-foreign")); await enroll(foreign);
  await call("GET", path(physicalReturn.id), foreign, undefined, 404);
  await call("GET", path(randomUUID()), maker, undefined, 404);
  const candidates = await call("GET", path(physicalReturn.id), maker);
  assert.equal(candidates.return_id, physicalReturn.id);
  assert.deepEqual(candidates.items.map(x => x.id), [invoiceA.id]);
  assert.deepEqual(Object.keys(candidates.items[0]).sort(), ["id", "number", "status"]);
  assert.equal(candidates.items[0].number, invoiceA.number);
  assert.equal(candidates.items[0].status, invoiceA.status);
  await call("GET", b+`invoices/${invoiceB.id}/return-valuation?return_id=${physicalReturn.id}`, maker, undefined, 409);
  await call("GET", b+`invoices/${invoiceA.id}/return-valuation?return_id=${physicalReturn.id}`, maker);
  assert.deepEqual(await invoiceRead(invoiceA.id), before);
  assert.equal(await counts(), countsBefore);
  // Simulate corrupt cross-patient association only under isolated database owner;
  // runtime cannot update immutable invoice identity. Restore before continuing.
  const originalPatient = (await sql(`SELECT original_patient_id FROM revenue.billing_invoices WHERE id='${invoiceA.id}'::uuid;`)).trim();
  await sql(`ALTER TABLE revenue.billing_invoices DISABLE TRIGGER billing_invoice_guard; UPDATE revenue.billing_invoices SET original_patient_id='${patient2.id}'::uuid WHERE id='${invoiceA.id}'::uuid; ALTER TABLE revenue.billing_invoices ENABLE TRIGGER billing_invoice_guard;`);
  try { assert.deepEqual((await call("GET", path(physicalReturn.id), maker)).items, []); }
  finally { await sql(`ALTER TABLE revenue.billing_invoices DISABLE TRIGGER billing_invoice_guard; UPDATE revenue.billing_invoices SET original_patient_id='${originalPatient}'::uuid WHERE id='${invoiceA.id}'::uuid; ALTER TABLE revenue.billing_invoices ENABLE TRIGGER billing_invoice_guard;`); }
  assert.deepEqual(await invoiceRead(invoiceA.id), before);
  pass("return candidate lookup is facility/role scoped, filters mismatched patient, matches owner invoice and does not create credit or refund");

  const audits = JSON.parse(await sql(`SELECT coalesce(json_agg(json_build_object('actor',actor_id,'facility',facility_id,'action',action,'object_id',object_id,'details',details)),'[]'::json)::text FROM audit.events WHERE facility_id='${facility}'::uuid AND action='billing.return_invoice_candidates_read' AND object_id='${physicalReturn.id}';`));
  assert.ok(audits.some(row => row.actor === maker.user.id && row.facility === facility && JSON.stringify(row.details) === '{}'));
  assert.ok(audits.every(row => row.actor !== clinician.user.id));
  await sql(`CREATE FUNCTION audit.synthetic_block_return_candidates() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.action='billing.return_invoice_candidates_read' THEN RAISE EXCEPTION 'synthetic audit unavailable'; END IF; RETURN NEW; END $$; CREATE TRIGGER synthetic_block_return_candidates BEFORE INSERT ON audit.events FOR EACH ROW EXECUTE FUNCTION audit.synthetic_block_return_candidates();`);
  try { const blocked = await request("GET", path(physicalReturn.id), {session:maker}); assert.equal(blocked.response.status, 503); assert.equal(blocked.value.items, undefined); }
  finally { await sql("DROP TRIGGER synthetic_block_return_candidates ON audit.events; DROP FUNCTION audit.synthetic_block_return_candidates();"); }
  assert.equal(await counts(), countsBefore);
  pass("return candidate lookup records minimal audit and fails closed without financial mutation");

  const released=await call("GET",path(packagePhysicalReturn.id),maker);
  assert.deepEqual(released.items, []);
  assert.equal((await invoiceRead(packageInvoice.id)).item.status,"void");
  pass("void package invoice does not appear as candidate for returned source");
}
