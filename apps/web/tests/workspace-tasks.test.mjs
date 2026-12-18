import assert from "node:assert/strict";
import { test } from "node:test";
import { taskSnapshot, tasksEnabled } from "../src/features/platform/tasks.ts";
import { permittedPath } from "../src/lib/api/proxy-policy.ts";

const id = "aaaabbbb-1111-2222-3333-0123456789ab";
const time = "2026-12-16T15:14:11.989751Z";
const task = (key, overrides) => ({ key, count: 1, updated_at: time, target_id: id, ...overrides });
const feed = (items, ...grants) => taskSnapshot({ as_of: time, items }, grants);

test("the workspace proxy exposes only the task list", () => {
  assert.equal(permittedPath(["workspace", "tasks"]), true);
  for (const suffix of [[], ["tasks", id], ["notifications"], ["tasks", "ack"], ["tasks", ".."], ["tasks/"]]) {
    assert.equal(permittedPath(["workspace", ...suffix]), false);
  }
});

test("the feed is scoped to the current session, including standalone Finance and Billing accounts", () => {
  const session = { permissions: ["billing.read"], user: {active:true}, csrf_token:"test", mfa_setup_required:false };
  assert.ok(tasksEnabled(session));
  assert.ok(tasksEnabled({...session, permissions:["finance.read"]}));
  for (const override of [{permissions:["scope.read"]}, {user:{active:false}}, {csrf_token:""}, {mfa_setup_required:true}]) {
    assert.equal(tasksEnabled({...session,...override}), false);
  }
});

test("check-in, queue, assessment, consultation and released results link to the appropriate workspace", () => {
  const rows = ["check_in", "queue", "assessment", "consultation", "lab_result", "radiology_result"].map(key => task(key));
  const links = grant => feed(rows, grant).items.map(row => row.href);
  assert.deepEqual(links("frontdesk.read"), [`/frontdesk/bookings/${id}/check-in`, `/frontdesk/encounters/${id}`]);
  assert.deepEqual(links("care.read"), [`/care/encounters/${id}`]);
  assert.deepEqual(links("emr.read"), [`/emr/encounters/${id}`, ...Array(2).fill(`/emr/encounters/${id}?tab=diagnostics`)]);
  assert.deepEqual(links("diagnostics.read"), []);
});

test("IGD and inpatient patients without an outcome reach only the doctor", () => {
  const rows = ["emergency_patient", "inpatient_patient"].map(key => task(key));
  assert.deepEqual(feed(rows, "emr.read").items.map(row => row.href), Array(2).fill(`/emr/encounters/${id}`));
  assert.deepEqual(feed(rows, "emr.read").items.map(row => row.title), ["Pasien IGD belum ada hasil akhir", "Pasien rawat inap dalam perawatan"]);
  for (const grant of ["care.read", "frontdesk.read", "billing.read"]) assert.equal(feed(rows, grant).total, 0);
});

test("clinical and pharmacy worklists separate new requests from accepted cases", () => {
  const rows = ["lab_order", "lab_case", "radiology_order", "radiology_case", "prescription", "dispensing_case"].map(key => task(key));
  for (const kind of ["lab","radiology"]) {
    assert.deepEqual(feed(rows, kind+".read").items.map(t=>t.href),
      ["/diagnostics?kind="+kind, `/diagnostics/cases/${id}?kind=${kind}&tab=cases`]);
  }
  assert.equal(feed(rows, "diagnostics.read").total, 4);
  assert.deepEqual(feed(rows, "pharmacy.dispensing.read").items.map(t=>t.href), ["/dispensing", `/dispensing/cases/${id}`]);
});

test("a group with several records opens a list instead of choosing one patient", () => {
  const rows = ["payment_due", "lab_result", "lab_case", "dispensing_case"].map(key => task(key, { count: 2 }));
  const result = feed(rows, "billing.read", "emr.read", "lab.read", "pharmacy.dispensing.read");
  assert.equal(result.total, 8);
  assert.deepEqual(result.items.map(row => row.href), ["/billing", "/emr", "/diagnostics?kind=lab&tab=cases", "/dispensing?tab=cases"]);
});

test("invoice and ledger links keep the correct filters for each handoff", () => {
  const rows = ["missing_tariff", "unbilled", "invoice_draft", "payment_due", "journal_prepare", "journal_review", "journal_post"].map(key => task(key));
  assert.deepEqual(feed(rows, "billing.read", "billing.procedure.charge").items.map(t=>t.href), [
    "/billing?tab=pending-procedures", "/billing?tab=sources", `/billing/invoices/${id}`, `/billing/invoices/${id}`
  ]);
  assert.equal(feed(rows, "billing.read").items.some(t=>t.key==="missing_tariff"), false);
  assert.deepEqual(feed(rows, "finance.read").items.map(t=>t.href),
    ["none","submitted","approved"].map(status => "/revenue/accounting?tab=reconciliation&status="+status));
});

test("only known groups and local URLs are used, with no server-supplied free text", () => {
  for (const badID of ["../x", id+"?test", "https://example.invalid/", [id], "", null, undefined]) {
    const row = task("queue", { title:"DO NOT DISPLAY", subject:"DO NOT DISPLAY", href:"DO NOT DISPLAY", target_id:badID });
    const value = feed([task("constructor"), task("unknown"), task("__proto__"), row, task("check_in",{count:0})], "frontdesk.read");
    assert.equal(value.items.length, 1);
    assert.equal(value.items[0].href, "/frontdesk/queue");
    assert.equal(JSON.stringify(value).includes("DO NOT DISPLAY"),false);
  }
});

test("repeat responses do not inflate totals and invalid snapshots never look like completed work", () => {
  const row = task("queue");
  const older = task("queue", {updated_at:"2026-12-16T13:14:11Z", count:4});
  assert.equal(feed([older,row,older,row],"frontdesk.read").total,1);
  assert.equal(feed([],"frontdesk.read").total,0);
  for (const value of [{count:"2"}, {count:-1}, {count:0.5}, {updated_at:"bad"}]) {
    assert.throws(()=>feed([{...row,...value}],"frontdesk.read"));
  }
  for (const invalid of [null, {}, {as_of:time,items:null}, {items:[]}]) {
    assert.throws(()=>taskSnapshot(invalid, ["frontdesk.read"]));
  }
});

test("closing, asset and supplier notifications keep duties separate and open the correct filters", () => {
  const rows = ["asset_review", "depreciation_due", "book_review", "supplier_review"].map(key => task(key));
  assert.equal(feed(rows, "finance.read").total, 0);
  assert.deepEqual(feed(rows, "finance.read", "finance.write").items.map(t => t.href), [
    "/revenue/accounting?tab=fixed-assets&status=due",
  ]);
  assert.deepEqual(feed(rows, "finance.read", "finance.review").items.map(t => t.href), [
    "/revenue/accounting?tab=fixed-assets&status=submitted",
    "/revenue/accounting?tab=book-closing&status=submitted",
    "/revenue/accounting?tab=supplier-documents&status=submitted",
  ]);
});

test("finance proxy allows only known report and book actions", () => {
  const allowed = path => permittedPath(["finance", ...path.split("/")]);
  for (const path of ["cash-flow", "supplier-aging", "fixed-assets", "fixed-assets/"+id+"/approve",
    "periods/"+id+"/book-check", "periods/"+id+"/close-approve", "periods/"+id+"/reopen-request"]) {
    assert.ok(allowed(path),path);
  }
  for (const path of ["fixed-assets/wrong/approve", "fixed-assets/"+id+"/delete", "periods/"+id+"/close-force",
    "periods/"+id+"/reopen", "periods/bad/close-request", "cash-flow/"+id, "supplier-aging/update"]) {
    assert.equal(allowed(path),false,path);
  }
});

test("IPSRS and scheduling alerts follow operator permissions and local route filters", () => {
  const rows = [task("equipment_review"), task("equipment_due", { count: 2 }), task("equipment_damaged"), task("equipment_blocked")];
  const links = (...grants) => feed(rows, ...grants).items.map(row => row.href);
  const read = ["supply.read", "supply.equipment.read"];
  assert.deepEqual(links("supply.read", "frontdesk.read"), []);
  assert.deepEqual(links("supply.equipment.read", "supply.equipment.review"), []);
  assert.deepEqual(links(...read, "supply.equipment.review"), [`/supply?tab=equipment&equipment=${id}`]);
  assert.deepEqual(links(...read, "supply.equipment.write"), ["/supply?tab=equipment&filter=due", `/supply?tab=equipment&equipment=${id}`]);
  assert.deepEqual(links("frontdesk.read", "frontdesk.schedule.write"), ["/frontdesk/schedules?equipment=blocked"]);
  assert.equal(permittedPath(["frontdesk","schedule-equipment"]),true);
  assert.equal(permittedPath(["frontdesk","schedule-equipment",id]),false);
});

test("warehouse custody, stock reviews and valuation tasks stay with the authorized team", () => {
  const rows=["transfer_dispatch","transfer_receive","stock_count_enter","stock_count_review","stock_disposal_review",
    "stock_reorder","stock_cost_prepare","stock_cost_review"].map(key=>task(key));
  const links=(...grants)=>feed(rows,...grants).items.map(row=>row.href);
  assert.deepEqual(links("supply.read","supply.equipment.review"),[]);
  assert.deepEqual(links("supply.read","supply.write"),[
    `/supply?tab=transfers&transfer=${id}`, `/supply?tab=counts&count=${id}`, `/supply?tab=reorder&rule=${id}`]);
  assert.deepEqual(links("supply.read","supply.review"),[
    `/supply?tab=transfers&transfer=${id}`, `/supply?tab=counts&count=${id}`, `/supply?tab=disposals&disposal=${id}`]);
  for(const grant of ["finance.write","finance.review"]) {
    assert.deepEqual(links("finance.read",grant),[`/revenue/accounting?tab=inventory-valuations&movement=${id}`]);
  }
  assert.equal(feed([task("stock_reorder",{count:3})],"supply.read","supply.write").items[0].href,"/supply?tab=reorder&filter=low");
  assert.equal(permittedPath(["supply","reorder-rules"]),true);
  assert.equal(permittedPath(["supply","reorder-rules",id]),false);
});

test("Attendance and payroll notifications keep salary details in People and bank actions in Finance", () => {
  const rows = ["attendance_enter","attendance_review","payroll_revise","payroll_review","payroll_finance_prepare","payroll_finance_review"].map(key => task(key));
  const links = (...grants) => feed(rows, ...grants).items.map(row => row.href);
  assert.deepEqual(links("people.read","people.review","finance.read"), []);
  for (const action of ["write", "review"]) {
    assert.deepEqual(links("people.attendance.read", "people.attendance."+action), [`/people/attendance?shift=${id}`]);
    assert.deepEqual(links("people.attendance.read", "people.payroll.read", "people.payroll."+action), [`/people/payroll?run=${id}`]);
    assert.deepEqual(links("finance.read", "finance."+action), [`/revenue/accounting?tab=payroll&run=${id}`]);
  }
});
