// Snapshot tests run inside the same disposable facility as the complete visit.
import assert from "node:assert/strict";

export async function checkDashboard(phase, context) {
  const {request,desk,doctor,nurse,lab,radiology,pharmacy,invoiceUser,maker,reviewer,poster,cashier,eid,invoice}=context;
  const path="workspace/tasks";
  async function expectTasks(session, expected, destinations={}) {
    const {items,as_of}=await request(path,session);
    assert.ok(Number.isFinite(Date.parse(as_of)));
    const counts={};
    for (const row of items) {
      assert.ok(!Object.hasOwn(counts,row.key));
      assert.ok(Object.keys(row).every(k=>["key","updated_at","target_id","count"].includes(k)),
        "Notifications must not include personal or financial details");
      assert.ok(Number.isFinite(Date.parse(row.updated_at)));
      counts[row.key]=row.count;
      if (destinations[row.key]) assert.equal(row.target_id,destinations[row.key]);
    }
    assert.deepEqual(counts,expected,phase+" / "+session.user.role+" "+JSON.stringify(counts));
  }
  switch (phase) {
    case "check-in":
      await assert.rejects(request(path),{status:401});
      await assert.rejects(request(path,{...desk,csrf_token:doctor.csrf_token}),{status:403});
      await assert.rejects(request(path+"?unit_id="+desk.user.unit_id,desk),{status:400});
      await expectTasks(desk,{queue:1},{queue:eid});
      await expectTasks(nurse,{assessment:1},{assessment:eid});
      await expectTasks(doctor,{consultation:1},{consultation:eid});
      await expectTasks(cashier,{});
      break;
    case "orders":
      await expectTasks(nurse,{});
      await expectTasks(lab,{lab_order:1});
      await expectTasks(radiology,{radiology_order:1});
      await expectTasks(pharmacy,{prescription:1});
      await expectTasks(invoiceUser,{unbilled:1});
      break;
    case "results":
      for(const actor of [lab,radiology,pharmacy]) await expectTasks(actor,{});
      await expectTasks(doctor,{consultation:1,lab_result:1,radiology_result:1},{lab_result:eid,radiology_result:eid});
      await expectTasks(invoiceUser,{unbilled:4});
      break;
    case "draft":
      await expectTasks(invoiceUser,{invoice_draft:1},{invoice_draft:invoice.id});
      await expectTasks(cashier,{});
      break;
    case "invoice":
      await expectTasks(doctor,{});
      await expectTasks(desk,{});
      await expectTasks(invoiceUser,{});
      await expectTasks(cashier,{payment_due:1},{payment_due:invoice.id});
      break;
    case "payment":
      await expectTasks(cashier,{});
      await expectTasks(maker,{journal_prepare:5});
      await expectTasks(reviewer,{});
      break;
    case "submitted":
      await expectTasks(reviewer,{journal_review:1});
      await expectTasks(poster,{});
      break;
    case "approved":
      await expectTasks(reviewer,{});
      await expectTasks(poster,{journal_post:1});
      break;
    case "posted":
      for(const actor of [maker,reviewer,poster]) await expectTasks(actor,{});
      console.log("PASS role dashboard: desk, clinical assignments, orders, results, charges, cashier and journal handoffs");
      break;
    default: assert.fail("Unexpected task phase "+phase);
  }
}
