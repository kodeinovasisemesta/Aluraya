import { test } from "node:test";
import assert from "node:assert/strict";
import { permittedPath, sessionCookieOnly, boundedBody, forwardedClientIP, trustedProxyHops } from "../src/lib/api/proxy-policy.ts";

test("inventory valuation allows only the worklist and scoped decisions or history", () => {
  const path = ["finance", "inventory-valuations"], id = "82fd8ab1-75be-454f-b49f-0249eb6517fb";
  assert.equal(permittedPath(path), true);
  for (const action of ["submit", "approve", "return", "history"]) assert.equal(permittedPath([...path, id, action]), true);
  for (const suffix of [[id], ["history"], ["invalid", "submit"], [id, "post"], [id, "approve", "extra"], ["..", "history"]]) {
    assert.equal(permittedPath([...path, ...suffix]), false);
  }
});

test("floor-stock proxy permits only the worklist and scoped classification decisions", () => {
  const path = ["finance", "floor-stock"], id = "82fd8ab1-75be-454f-b49f-0249eb6517fb";
  assert.equal(permittedPath(path), true);
  for (const action of ["submit", "approve", "return"]) assert.equal(permittedPath([...path, id, action]), true);
  for (const suffix of [[id], ["invalid", "submit"], [id, "bill"], [id, "approve", "extra"]]) {
    assert.equal(permittedPath([...path, ...suffix]), false);
  }
});

test("Care proxy exposes scoped notes, shift handover and evidence-backed plans",()=>{
  for(const route of ["care/worklist","care/assignments","care/assignments/id/revoke","care/references/nurse","care/encounters/id","care/encounters/id/notes","care/encounters/id/nursing-procedures","care/nursing-procedures/id/cancel","care/encounters/id/consumables","care/consumables/id/cancel","care/notes/id/finalize","care/notes/id/addenda","care/encounters/id/handovers","care/handovers/id/acknowledge","care/encounters/id/plans","care/tasks/id/record","care/plans/id/evaluate","care/encounters/id/critical","care/encounters/id/critical-records"])assert.equal(permittedPath(route.split("/")),true,route);
  for(const route of ["care/sql","care/nursing-procedures/id/delete","care/nursing-procedures/id","care/consumables/id","care/consumables/id/return","care/encounters/id/force-authorize","care/notes/id/overwrite-final","care/handovers/id/auto-acknowledge","care/assignments/id/delete","care/encounters/../notes"])assert.equal(permittedPath(route.split("/")),false,route);
});
test("eMAR proxy separates routine administration, emergency review and actual stock reconciliation",()=>{
  for(const route of ["care/mar/encounters/id","care/mar/encounters/id/sources","care/mar/encounters/id/reconcile","care/mar/prescriptions/id","care/mar/dispenses/id","care/mar/policies/id","care/mar/stock","care/mar/drug","care/mar/schedules","care/mar/schedules/id/verify","care/mar/schedules/id/events","care/mar/schedules/id/stop","care/mar/emergencies","care/mar/events/id/review-source","care/mar/events/id/reviews","care/mar/events/id/addenda","care/mar/events/id/stock","emr/orders/id/stop"])assert.equal(permittedPath(route.split("/")),true,route);
  for(const route of ["care/mar/schedules/id/auto-administer","care/mar/events/id/overwrite","care/mar/events/id/pretend-pharmacy-review","care/mar/stock/issue","care/mar/sql"])assert.equal(permittedPath(route.split("/")),false,route);
});

test("proxy only forwards approved platform endpoints without traversal", () => {
  assert.equal(permittedPath(["auth", "me"]), true);
  assert.equal(permittedPath(["admin", "users", "example-id"]), true);
  assert.equal(permittedPath(["platform", "metrics"]), true);
  for (const path of [["..", "auth"], ["auth", "../admin"], ["other"], ["auth", "bad\\path"], ["auth", "\u0000"]]) {
    assert.equal(permittedPath(path), false);
  }
});
test("only application session cookie crosses backend boundary", () => {
  assert.equal(sessionCookieOnly("tracking=secret; aluraya_session=opaque; other=x"), "aluraya_session=opaque");
  assert.equal(sessionCookieOnly(null), "");
});
test("Pilot proxy permits readiness evidence and review without deployment shortcuts",()=>{
  for(const route of ["governance/pilot/catalog","governance/pilot/releases","governance/pilot/releases/id","governance/pilot/releases/id/submit","governance/pilot/releases/id/evidence","governance/pilot/releases/id/evidence/proof/review","governance/pilot/releases/id/issues/issue/resolve","governance/pilot/releases/id/manifest","governance/pilot/releases/id/decisions","governance/pilot/releases/id/revisions"])assert.equal(permittedPath(route.split("/")),true,route);
  for(const route of ["governance/pilot/releases/id/deploy","governance/pilot/releases/id/force-go","governance/pilot/releases/id/delete","governance/pilot/releases/id/evidence/proof/approve-production","governance/pilot/sql","governance/pilot/releases/../manifest"])assert.equal(permittedPath(route.split("/")),false,route);
});
test("T03 routes pass through explicit module allowlist", () => {
  for (const path of [
    ["master","organization","units"], ["master","catalogs","id","approve"],
    ["pharmacy","formulary","id","revise"], ["people","credentials","id","revoke"],
    ["people","privilege-check"], ["governance","documents","id","snapshot"],
    ["quality","cases","id","assign"]
  ]) assert.equal(permittedPath(path),true,path.join("/"));
  for (const path of [["master","sql"],["people","payroll"],["quality","cases","id","delete"],["governance","documents","id","execute"]]) {
    assert.equal(permittedPath(path),false,path.join("/"));
  }
});
test("body buffering enforces limit even without Content-Length", async () => {
  const body = new ReadableStream({ start(c) { c.enqueue(new Uint8Array(8)); c.enqueue(new Uint8Array(8)); c.close(); } });
  await assert.rejects(boundedBody(body, 10), RangeError);
});
test("Acute episodes expose registration and final-source clinical references without force outcomes",()=>{
  for(const route of ["frontdesk/episodes","frontdesk/episodes/id/context","frontdesk/episodes/references","frontdesk/episodes/id/coverage","frontdesk/episodes/id/triage","frontdesk/episodes/id/outcome","frontdesk/episodes/id/physical-exit","frontdesk/episodes/id/administrative-completion","frontdesk/episodes/id/doctor-candidates","frontdesk/episodes/id/take-over","frontdesk/episodes/id/delegate","frontdesk/episodes/id/documents","frontdesk/episodes/id/documents/doc/download","frontdesk/episodes/id/documents/doc/withdraw"])assert.equal(permittedPath(route.split("/")),true,route);
  for(const route of ["frontdesk/episodes/id/documents/doc","frontdesk/episodes/id/documents/doc/delete","frontdesk/episodes/id/documents/doc/download/x"])assert.equal(permittedPath(route.split("/")),false,route);
  for(const route of ["frontdesk/episodes/id/force-discharge","frontdesk/episodes/id/delete","frontdesk/episodes/id/paid","frontdesk/episodes/../triage"])assert.equal(permittedPath(route.split("/")),false,route);
});
test("ADT routes keep bed movement, inspection and occupied-room billing explicit",()=>{
  for(const route of ["frontdesk/adt/board","frontdesk/adt/allocations/id/tariffs","frontdesk/adt/capacity","frontdesk/adt/beds/id/status","frontdesk/adt/admissions/id/reserve","frontdesk/adt/admissions/id/place","frontdesk/adt/allocations/id/expire","frontdesk/adt/allocations/id/exit","frontdesk/adt/transfers/id/receive","frontdesk/adt/transfers/id/cancel","frontdesk/adt/room-policies/id/approve","frontdesk/adt/allocations/id/room-charge"])assert.equal(permittedPath(route.split("/")),true,route);
  for(const route of ["frontdesk/adt/allocations/id/force","frontdesk/adt/beds/id/delete","frontdesk/adt/paid","frontdesk/adt/bpjs/publish-success","frontdesk/adt/../capacity"])assert.equal(permittedPath(route.split("/")),false,route);
});
test("MPI routes stay within explicit identity and review contracts",()=>{
  for(const path of [
    ["mpi","patients"],["mpi","patients","recent"],["mpi","patients","search"],["mpi","patients","matches"],
    ["mpi","patients","resolve"],["mpi","patients","id"],["mpi","patients","id","corrections"],
    ["mpi","patients","id","snapshots"],["mpi","patients","id","ihs"],["mpi","corrections"],["mpi","corrections","id","approve"],
    ["mpi","merges","id","recoveries"],["mpi","recoveries","id","reject"]
  ])assert.equal(permittedPath(path),true,path.join("/"));
  for(const path of [
    ["mpi","patients","id","ihs","force-match"],["mpi","patients","id","delete"],["mpi","patients","id","records"],
    ["mpi","patients","..","snapshots"],["mpi","merges","id","force"],["mpi","export"],
    ["mpi","recoveries","id","sql"]
  ])assert.equal(permittedPath(path),false,path.join("/"));
});
test("Revenue and Finance expose only pricing, charge and pending-intent routes",()=>{
  for(const path of [["revenue","guarantors"],["revenue","tariffs","id","approve"],["revenue","packages","id","revise"],["revenue","quotes"],["revenue","quotes","id"],["revenue","charges","test"],["revenue","charges","id","reverse"],["finance","mappings","id","submit"],["finance","intents","id"]])assert.equal(permittedPath(path),true,path.join("/"));
  for(const path of [["revenue","charges","id","delete"],["revenue","payments"],["finance","intents","id","post"],["finance","erp","send"],["finance","mappings","..","approve"]])assert.equal(permittedPath(path),false,path.join("/"));
});
test("Finance mapping COA review exposes only the intended read routes",()=>{
  for(const route of ["finance/mappings/id/coa-review","finance/cash-mappings/id/coa-review"])assert.equal(permittedPath(route.split("/")),true,route);
  for(const route of ["finance/mappings/id/coa-review/approve","finance/cash-mappings/id/coa-review/post","finance/mappings/../coa-review"])assert.equal(permittedPath(route.split("/")),false,route);
});
test("Finance COA proxy permits reviewed account lifecycle without posting shortcuts",()=>{
  for(const route of ["finance/accounts","finance/accounts/id","finance/accounts/id/submit","finance/accounts/id/approve","finance/accounts/id/return","finance/accounts/id/retire","finance/accounts/id/history"])assert.equal(permittedPath(route.split("/")),true,route);
  for(const route of ["finance/accounts/id/delete","finance/accounts/id/post","finance/accounts/id/revisions","finance/accounts/../approve","finance/accounts/id/approve/force"])assert.equal(permittedPath(route.split("/")),false,route);
});
test("Frontdesk routes limit actions to schedules, registration and queue",()=>{
  for(const path of [["frontdesk","schedules"],["frontdesk","schedules","id","affected-bookings"],["frontdesk","leaves","id","revoke"],["frontdesk","bookings","search"],["frontdesk","bookings","id","check-in"],["frontdesk","encounters","id","verification"],["frontdesk","encounters","id","satusehat"],["frontdesk","encounters","id","satusehat","in-progress"],["frontdesk","queue","display"],["frontdesk","queue","id","finish"]])assert.equal(permittedPath(path),true,path.join("/"));
  for(const path of [["frontdesk","patients"],["frontdesk","bookings","id","delete"],["frontdesk","encounters","id","clinical-discharge"],["frontdesk","encounters","id","satusehat","force"],["frontdesk","encounters","id","satusehat","in-progress","force"],["frontdesk","queue","id","force"],["frontdesk","bpjs","success"],["frontdesk","schedules","..","publish"]])assert.equal(permittedPath(path),false,path.join("/"));
});
test("EMR proxy exposes clinical context and document/order actions only",()=>{
  for(const route of ["emr/worklist","emr/encounters/id/context","emr/encounters/id/references","emr/encounters/id/documents","emr/encounters/id/completion","emr/documents/id/finalize","emr/documents/id/addenda","emr/documents/id/export","emr/encounters/id/safety","emr/encounters/id/consents","emr/consents/id/revoke","emr/orders/id/submit","emr/orders/id/procedure-tariffs","emr/orders/id/performed","emr/orders/id/corrections","emr/critical-results/id/acknowledge"])assert.equal(permittedPath(route.split("/")),true,route);
  for(const route of ["emr/patients/search","emr/documents/id/delete","emr/encounters/id/force","emr/orders/id/dispense","emr/critical-results/ingest","emr/tte/sign","emr/documents/../export"])assert.equal(permittedPath(route.split("/")),false,route);
});
test("Supply proxy exposes inventory workflow without simulated fulfillment",()=>{
  for(const route of ["supply/references","supply/items","supply/items/id","supply/locations/id","supply/batches/id/status","supply/balances","supply/movements","supply/reconciliation","supply/receipts","supply/transfers","supply/reservations","supply/reservations/id/release","supply/counts/03231a79-4543-4ffb-8acc-d24116a51802/approve","supply/reorder-rules"])assert.equal(permittedPath(route.split("/")),true,route);
  for(const route of ["supply/issue","supply/returns","supply/reservations/id/consume","supply/batches/id/delete","supply/ledger/sql","supply/counts/id/approve","supply/counts/03231a79-4543-4ffb-8acc-d24116a51802/force","supply/reorder-rules/delete","supply/items/../balances"])assert.equal(permittedPath(route.split("/")),false,route);
});
test("Diagnostics proxy limits specimen, study and released result workflows",()=>{
  for(const route of ["diagnostics/worklist","diagnostics/profiles/id/approve","diagnostics/cases/id/context","diagnostics/cases/id/label","diagnostics/cases/id/specimens","diagnostics/specimens/id/receive","diagnostics/specimens/id/recollect","diagnostics/cases/id/resolve-mismatch","diagnostics/cases/id/schedule","diagnostics/cases/id/viewer","diagnostics/results/id/release","diagnostics/cases/id/communications","emr/encounters/id/diagnostic-results"])assert.equal(permittedPath(route.split("/")),true,route);
  for(const route of ["diagnostics/patients/all","diagnostics/cases/id/force-release","diagnostics/results/id/delete","diagnostics/device/fake-success","diagnostics/pacs/proxy","diagnostics/cases/../results"])assert.equal(permittedPath(route.split("/")),false,route);
});
test("Dispensing proxy keeps pharmacist and prescriber workflows explicit",()=>{
  for(const route of ["pharmacy/dispensing/worklist","pharmacy/dispensing/policies/id/approve","pharmacy/dispensing/cases/id/context","pharmacy/dispensing/cases/id/reviews","pharmacy/dispensing/clarifications/id/approve","pharmacy/dispensing/cases/id/stock","pharmacy/dispensing/preparations/id/verify","pharmacy/dispensing/preparations/id/commit","pharmacy/dispensing/preparations/id/label","pharmacy/dispensing/cases/id/returns","pharmacy/dispensing/traces","pharmacy/dispensing/recalls","pharmacy/dispensing/disposals/id/approve"])assert.equal(permittedPath(route.split("/")),true,route);
  for(const route of ["pharmacy/dispensing/sql","pharmacy/dispensing/preparations/id/force","pharmacy/dispensing/preparations/id/administer","pharmacy/dispensing/returns/id/refund","pharmacy/dispensing/cases/../commit","supply/destroy"])assert.equal(permittedPath(route.split("/")),false,route);
});
test("Billing proxy exposes financial review and reconciliation without accepting provider events",()=>{
  for(const route of ["revenue/billing/worklist","revenue/billing/pending-procedures","revenue/billing/pending-care-items","revenue/billing/care-items/consumable/id/tariffs","revenue/billing/care-items/nursing_procedure/id/charge","revenue/billing/procedures/id/tariffs","revenue/billing/procedures/id/charge","revenue/billing/invoices/id/context","revenue/billing/invoices/id/issue","revenue/billing/package-groups/id/approve","revenue/billing/shifts/id/approve-close","revenue/billing/payments/id/dispatch","revenue/billing/payments/id/reconcile","revenue/billing/deposit-applications","revenue/billing/adjustments/id/reject","revenue/billing/refunds/id/execute","revenue/billing/refunds/id/dispatch","revenue/billing/refunds/id/reconcile","revenue/billing/reconciliation","finance/cash-mappings/id/revisions","finance/settlements/id"])assert.equal(permittedPath(route.split("/")),true,route);
  for(const route of ["revenue/billing/payments/id/force-paid","revenue/billing/care-items/other/id/charge","revenue/billing/care-items/consumable/id/delete","revenue/billing/provider-events/gateway","revenue/billing/refunds/id/force","revenue/billing/invoices/id/delete","revenue/billing/../payments","finance/settlements/id/post"])assert.equal(permittedPath(route.split("/")),false,route);
});
test("Claims proxy limits coding, immutable packet review and recorded manual handoff evidence",()=>{
  for(const route of ["revenue/claims/profiles/id","revenue/claims/profiles/id/revise","revenue/claims/cases/id/context","revenue/claims/cases/id/codings","revenue/claims/cases/id/deficiencies","revenue/claims/cases/id/grouper","revenue/claims/cases/id/packets","revenue/claims/cases/id/corrections","revenue/claims/packets/id/approve","revenue/claims/packets/id/export","revenue/claims/packets/id/handoffs","revenue/claims/handoffs/id/outcomes","revenue/claims/outcomes/id/approve","revenue/claims/cases/id/reconcile"])assert.equal(permittedPath(route.split("/")),true,route);
  for(const route of ["revenue/claims/sql","revenue/claims/cases/id/force-paid","revenue/claims/bpjs/live-success","revenue/claims/packets/id/delete","revenue/claims/handoffs/id/resend","revenue/claims/cases/../documents"])assert.equal(permittedPath(route.split("/")),false,route);
});

test("outpatient diagnosis publication is scoped to the EMR encounter endpoint", () => {
  assert.equal(permittedPath("emr/encounters/id/satusehat/conditions".split("/")), true);
  assert.equal(permittedPath("emr/encounters/id/satusehat/finished".split("/")), true);
  assert.equal(permittedPath("emr/encounters/id/satusehat/departure".split("/")), true);
  assert.equal(permittedPath("emr/encounters/id/satusehat/departure/corrections".split("/")), true);
  assert.equal(permittedPath("emr/encounters/id/satusehat/departure/publication".split("/")), true);
  assert.equal(permittedPath("emr/encounters/id/satusehat/departure/publication/force".split("/")), false);
  assert.equal(permittedPath("emr/encounters/id/satusehat/departure/corrections/delete".split("/")), false);
  assert.equal(permittedPath("emr/encounters/id/satusehat/finished/bulk".split("/")), false);
  for (const route of ["emr/satusehat/conditions", "frontdesk/encounters/id/satusehat/conditions",
    "emr/encounters/id/satusehat", "emr/encounters/id/satusehat/conditions/bulk",
    "emr/encounters/../satusehat/conditions"]) {
    assert.equal(permittedPath(route.split("/")), false, route);
  }
});

test("finance period routes are narrowly allowed", () => {
  for(const route of ["finance/periods","finance/periods/id","finance/periods/id/submit","finance/periods/id/approve","finance/periods/id/return","finance/periods/id/cancel","finance/periods/id/history"]) assert.equal(permittedPath(route.split("/")),true,route);
  for(const route of ["finance/periods/id/close","finance/periods/id/post","finance/periods/id/delete","finance/periods/id/approve/force"]) assert.equal(permittedPath(route.split("/")),false,route);
});

test("finance journal draft routes exclude unscoped posting and deletion", () => {
  for (const route of ["finance/journals", "finance/journals/id", "finance/journals/id/submit", "finance/journals/id/approve", "finance/journals/id/return", "finance/journals/id/cancel", "finance/journals/id/history", "finance/journals/id/precheck", "finance/journals/id/withdraw-request", "finance/journals/id/withdraw-approve", "finance/journals/id/withdraw-reject"]) assert.equal(permittedPath(route.split("/")), true, route);
  for (const route of ["finance/journals/id/precheck/approve", "finance/journals/id/post", "finance/journals/id/delete", "finance/journals/id/reverse", "finance/journals/id/approve/force", "finance/journals/id/withdraw", "finance/journals/id/withdraw-approve/force"]) assert.equal(permittedPath(route.split("/")), false, route);
});


test("Billing proxy permits return worklist and invoice lookup only", () => {
  assert.equal(permittedPath("revenue/billing/pharmacy-returns".split("/")), true);
  assert.equal(permittedPath("revenue/billing/pharmacy-returns/id/invoices".split("/")), true);
  for (const path of ["revenue/billing/pharmacy-returns/id/refund", "revenue/billing/pharmacy-returns/id", "revenue/billing/pharmacy-returns/id/invoices/delete", "revenue/billing/pharmacy-returns/../invoices"]) assert.equal(permittedPath(path.split("/")), false, path);
});

test("proxy permits only return credit proposal and independent decisions", () => {
  for (const path of ["revenue/billing/return-adjustments", "revenue/billing/return-adjustments/id/approve", "revenue/billing/return-adjustments/id/reject"]) assert.equal(permittedPath(path.split("/")), true, path);
  for (const path of ["revenue/billing/return-adjustments/id", "revenue/billing/return-adjustments/id/void", "revenue/billing/return-adjustments/id/refund", "revenue/billing/return-adjustments/../approve"]) assert.equal(permittedPath(path.split("/")), false, path);
});

test("cashier exposes only bounded shift and payment routes", () => {
  for (const path of ["revenue/billing/cashier/shifts", "revenue/billing/cashier/shifts/id/close", "revenue/billing/cashier/shifts/id/approve-close", "revenue/billing/cashier/payments"]) assert.equal(permittedPath(path.split("/")), true, path);
  for (const path of ["revenue/billing/cashier/refunds", "revenue/billing/cashier/payments/id", "revenue/billing/cashier/payments/execute", "revenue/billing/cashier/shifts/id/approve", "revenue/billing/cashier/shifts/id/close/force"]) assert.equal(permittedPath(path.split("/")), false, path);
});


test("cash shift return, recount and history are limited to explicit routes", () => {
  for (const path of ["revenue/billing/shifts/id/history", "revenue/billing/shifts/id/return-close", "revenue/billing/shifts/id/recount", "revenue/billing/cashier/shifts/id/return-close", "revenue/billing/cashier/shifts/id/recount"]) assert.equal(permittedPath(path.split("/")), true, path);
  for (const path of ["revenue/billing/shifts/id/history/delete", "revenue/billing/cashier/shifts/id/recount/force", "revenue/billing/cashier/shifts/id/reopen", "revenue/billing/shifts/../recount"]) assert.equal(permittedPath(path.split("/")), false, path);
});

test("Billing proxy permits invoice officer routes without extra actions", () => {
  for (const path of ["revenue/billing/invoice-sources/id/context", "revenue/billing/invoice-operations", "revenue/billing/invoice-operations/id/issue", "revenue/billing/invoice-operations/id/void"]) assert.equal(permittedPath(path.split("/")), true, path);
  for (const path of ["revenue/billing/invoice-sources/id", "revenue/billing/invoice-sources/id/context/delete", "revenue/billing/invoice-operations/id/refund", "revenue/billing/invoice-operations/../issue"]) assert.equal(permittedPath(path.split("/")), false, path);
});

test("draft void reviewer proxy permits only independent decisions", () => {
  for (const path of ["revenue/billing/draft-voids", "revenue/billing/draft-voids/id/approve", "revenue/billing/draft-voids/id/reject"]) assert.equal(permittedPath(path.split("/")), true, path);
  for (const path of ["revenue/billing/draft-voids/id", "revenue/billing/draft-voids/id/refund", "revenue/billing/draft-voids/id/approve/force", "revenue/billing/draft-voids/../approve"]) assert.equal(permittedPath(path.split("/")), false, path);
});


test("Billing patient lookup permits only the dedicated endpoints", () => {
  for (const path of ["revenue/billing/invoice-patient-lookup", "revenue/billing/cashier-patient-lookup"]) assert.equal(permittedPath(path.split("/")), true, path);
  for (const path of ["revenue/billing/invoice-patient-lookup/id", "revenue/billing/cashier-patient-lookup/search", "revenue/billing/invoice-patient-lookup/../id"]) assert.equal(permittedPath(path.split("/")), false, path);
});

test("finance source journal lookup permits only its read endpoint", () => {
  for (const route of ["finance/sources/intent/id/journal", "finance/sources/settlement/id/journal"]) assert.equal(permittedPath(route.split("/")), true, route);
  for (const route of ["finance/sources/other/id/journal", "finance/sources/intent/id/journal/post", "finance/sources/intent/../journal"]) assert.equal(permittedPath(route.split("/")), false, route);
});


test("finance reconciliation queue permits only its endpoint", () => {
  assert.equal(permittedPath("finance/source-journal-queue".split("/")), true);
  for (const route of ["finance/source-journal-queue/post", "finance/source-journal-queue/id", "finance/source-journal-queue/../journals"]) assert.equal(permittedPath(route.split("/")), false, route);
});

test("finance GL owner permits decision lifecycle without posting or extra paths", () => {
  for (const route of ["finance/gl-owner", "finance/gl-owner/history", "finance/gl-owner/submit", "finance/gl-owner/approve", "finance/gl-owner/return", "finance/gl-owner/reopen"]) assert.equal(permittedPath(route.split("/")), true, route);
  for (const route of ["finance/gl-owner/post", "finance/gl-owner/delete", "finance/gl-owner/activate", "finance/gl-owner/approve/force", "finance/gl-owner/../journals"]) assert.equal(permittedPath(route.split("/")), false, route);
});


test("native ledger proxy allows list, UUID detail and read-only reconciliation paths", () => {
  for (const route of ["finance/native-ledger", "finance/native-ledger/1a123456-789a-4abc-8123-456789abcdef", "finance/native-ledger/1a123456-789a-4abc-8123-456789abcdef/reversal", "finance/native-ledger/1a123456-789a-4abc-8123-456789abcdef/reconciliation"]) assert.equal(permittedPath(route.split("/")), true, route);
  for (const route of ["finance/native-ledger/post", "finance/native-ledger/id", "finance/native-ledger/reversal", "finance/native-ledger/id/reversal", "finance/native-ledger/id/reconciliation", "finance/native-ledger/1a123456-789a-4abc-8123-456789abcdef/reconciliation/extra", "finance/native-ledger/1a123456-789a-4abc-8123-456789abcdef/reversal/extra", "finance/native-ledger/1a123456-789a-4abc-8123-456789abcdef/delete", "finance/native-ledger/../journals"]) assert.equal(permittedPath(route.split("/")), false, route);
});

test("facility ledger reconciliation allows only the exact endpoint", () => {
  assert.equal(permittedPath("finance/ledger-reconciliation".split("/")), true);
  for (const route of ["finance/ledger-reconciliation/post", "finance/ledger-reconciliation/id", "finance/ledger-reconciliation/../journals"]) assert.equal(permittedPath(route.split("/")), false, route);
});


test("Native movement proxy exposes only summary and UUID account detail", () => {
  const id = "00000000-0000-0000-0000-000000000001";
  assert.equal(permittedPath("finance/native-ledger-movements".split("/")), true);
  assert.equal(permittedPath(`finance/native-ledger-movements/${id}`.split("/")), true);
  for (const path of ["finance/native-ledger-movements/all", `finance/native-ledger-movements/${id}/post`, "finance/native-ledger-movements/../journals"]) assert.equal(permittedPath(path.split("/")), false, path);
});

test("finance reversal proposal proxy only exposes approved routes", () => {
  const id = "1a123456-789a-4abc-8123-456789abcdef";
  for (const path of ["finance/reversal-proposals", `finance/reversal-proposals/${id}`, ...["history", "execution", "submit", "return", "approve", "reopen", "cancel"].map(action => `finance/reversal-proposals/${id}/${action}`)]) assert.equal(permittedPath(path.split("/")), true, path);
  for (const path of ["finance/reversal-proposals/id", `finance/reversal-proposals/${id}/post`, `finance/reversal-proposals/${id}/history/extra`, "finance/reversal-proposals/../journals"]) assert.equal(permittedPath(path.split("/")), false, path);
});

test("Cash & Bank proxy exposes only the reviewed master workflow", () => {
  const id = "123e4567-e89b-12d3-a456-426614174000";
  for (const path of ["finance/cash-bank-accounts", `finance/cash-bank-accounts/${id}`, ...["history", "submit", "approve", "return"].map(action => `finance/cash-bank-accounts/${id}/${action}`)]) assert.equal(permittedPath(path.split("/")), true, path);
  for (const path of ["finance/cash-bank-accounts/not-a-uuid", `finance/cash-bank-accounts/${id}/post`, `finance/cash-bank-accounts/${id}/transfer`, `finance/cash-bank-accounts/${id}/delete`]) assert.equal(permittedPath(path.split("/")), false, path);
});


test("Cash & Bank proxy restricts receipt bindings to exact paths and UUIDs", () => {
  const a = "123e4567-e89b-12d3-a456-426614174000", b = "123e4567-e89b-12d3-a456-426614174001";
  for (const path of [`finance/cash-bank-accounts/${a}/receipts`, `finance/cash-bank-accounts/${a}/bindings`, `finance/cash-bank-accounts/${a}/receipts/${b}/bind`, `finance/cash-bank-accounts/${a}/bindings/${b}/cancel`]) assert.equal(permittedPath(path.split("/")), true, path);
  for (const path of [`finance/cash-bank-accounts/${a}/receipts/not-uuid/bind`, `finance/cash-bank-accounts/${a}/bindings/${b}/bind`, `finance/cash-bank-accounts/${a}/receipts/${b}/cancel`, `finance/cash-bank-accounts/${a}/bindings/${b}/cancel/extra`]) assert.equal(permittedPath(path.split("/")), false, path);
});


test("finance cash refund paths are narrowly permitted", () => {
  const a = "11111111-1111-4111-8111-111111111111", b = "22222222-2222-4222-8222-222222222222";
  for (const path of [`finance/cash-bank-accounts/${a}/refunds`, `finance/cash-bank-accounts/${a}/refund-bindings`, `finance/cash-bank-accounts/${a}/activity`, `finance/cash-bank-accounts/${a}/refunds/${b}/bind`, `finance/cash-bank-accounts/${a}/refund-bindings/${b}/cancel`]) assert.equal(permittedPath(path.split("/")), true, path);
  for (const path of [`finance/cash-bank-accounts/${a}/activity/${b}/bind`, `finance/cash-bank-accounts/${a}/refunds/not-uuid/bind`, `finance/cash-bank-accounts/${a}/refunds/${b}/cancel`, `finance/cash-bank-accounts/${a}/refund-bindings/${b}/bind`, `finance/cash-bank-accounts/${a}/refund-bindings/${b}/cancel/extra`]) assert.equal(permittedPath(path.split("/")), false, path);
});

test("cash cutoff proxy permits only account-scoped workflow paths", () => {
  const account = "11111111-1111-4111-8111-111111111111";
  for (const tail of ["cutoff", "cutoff/history", "cutoff/submit", "cutoff/approve", "cutoff/return", "cutoff/cancel"]) assert.equal(permittedPath(`finance/cash-bank-accounts/${account}/${tail}`.split("/")), true, tail);
  for (const path of ["finance/cash-bank-accounts/not-a-uuid/cutoff", `finance/cash-bank-accounts/${account}/cutoff/delete`, `finance/cash-bank-accounts/${account}/cutoff/history/extra`]) assert.equal(permittedPath(path.split("/")), false, path);
});


test("cash coverage proxy permits only the account-scoped read path", () => {
  const account = "11111111-1111-4111-8111-111111111111";
  assert.equal(permittedPath(`finance/cash-bank-accounts/${account}/coverage`.split("/")), true);
  for (const path of ["finance/cash-bank-accounts/not-a-uuid/coverage", `finance/cash-bank-accounts/${account}/coverage/extra`, `finance/cash-bank-accounts/${account}/coverage/delete`]) assert.equal(permittedPath(path.split("/")), false, path);
});


test("bank statement proxy permits only account-scoped workflow", () => {
  const a = "11111111-1111-4111-8111-111111111111", b = "22222222-2222-4222-8222-222222222222";
  for (const tail of ["", `/${b}`, `/${b}/history`, `/${b}/submit`, `/${b}/approve`, `/${b}/return`, `/${b}/cancel`, `/${b}/void`]) assert.equal(permittedPath(`finance/cash-bank-accounts/${a}/statement-lines${tail}`.split("/")), true, tail);
  for (const path of [`finance/cash-bank-accounts/not-a-uuid/statement-lines`, `finance/cash-bank-accounts/${a}/statement-lines/not-uuid`, `finance/cash-bank-accounts/${a}/statement-lines/${b}/delete`, `finance/cash-bank-accounts/${a}/statement-lines/${b}/void/extra`]) assert.equal(permittedPath(path.split("/")), false, path);
});

test("finance bank reconciliation worklist is narrowly allowed", () => {
  const account = "11111111-1111-4111-8111-111111111111";
  assert.equal(permittedPath(`finance/cash-bank-accounts/${account}/reconciliation-worklist`.split("/")), true);
  for (const path of ["finance/cash-bank-accounts/not-a-uuid/reconciliation-worklist", `finance/cash-bank-accounts/${account}/reconciliation-worklist/extra`]) assert.equal(permittedPath(path.split("/")), false, path);
});

test("bank statement group proxy exposes only reviewed nested workflow", () => {
  const account = "11111111-1111-4111-8111-111111111111", line = "22222222-2222-4222-8222-222222222222", group = "33333333-3333-4333-8333-333333333333";
  const base = `finance/cash-bank-accounts/${account}/statement-lines/${line}/groups`;
  for (const tail of ["", `/${group}`, `/${group}/history`, `/${group}/submit`, `/${group}/approve`, `/${group}/return`, `/${group}/cancel`, `/${group}/void`]) assert.equal(permittedPath(`${base}${tail}`.split("/")), true, tail);
  for (const tail of ["/bad-id", `/${group}/delete`, `/${group}/approve/extra`]) assert.equal(permittedPath(`${base}${tail}`.split("/")), false, tail);
});

test("ledger commands accept only a journal or approved-proposal identifier", () => {
  const id = "1a123456-789a-4abc-8123-456789abcdef";
  for (const path of ["trial-balance", "receivable-aging", `cash-bank-accounts/${id}/statement-lines/${id}/payer-remittance-preview`, `journals/${id}/post`, `reversal-proposals/${id}/execute`, `mappings/${id}/return`, `cash-mappings/${id}/return`]) {
    assert.equal(permittedPath(["finance", ...path.split("/")]), true, path);
  }
  for (const path of ["trial-balance/update", `cash-bank-accounts/${id}/statement-lines/${id}/payer-remittance-preview/submit`, "receivable-aging/edit", "reversal-proposals/id/execute", `native-ledger/${id}/reverse`, `journals/${id}/execute`, `journals/${id}/post/force`]) {
    assert.equal(permittedPath(["finance", ...path.split("/")]), false, path);
  }
});

test("payer transfer routes accept only scoped identifiers and explicit decisions", () => {
  const id = "1a123456-789a-4abc-8123-456789abcdef";
  const base = ["finance", "cash-bank-accounts", id, "payer-remittances"];
  assert.equal(permittedPath(base), true);
  for (const action of ["approve", "reject"]) {
    assert.equal(permittedPath([...base, id, action]), true);
    assert.equal(permittedPath([...base, "unknown", action]), false);
    assert.equal(permittedPath([...base, id, action, "force"]), false);
  }
  assert.equal(permittedPath([...base, id, "post"]), false);
  assert.equal(permittedPath(["finance", "cash-bank-accounts", "all", "payer-remittances"]), false);
});

test("supplier documents allow only worklists, receipts, funds and scoped review", () => {
  const base = ["finance", "supplier-documents"], id = "82fd8ab1-75be-454f-b49f-0249eb6517fb";
  for (const path of [[], ["receipts"], ["funds"], [id,"approve"], [id,"return"]]) {
    assert.equal(permittedPath([...base, ...path]), true);
  }
  for (const path of [[id], [id, "post"], [id,"return","extra"], ["funds", "approve"],
      ["receipts",id], ["unknown", "approve"], [".."], ["approve"], ["preview"]]) {
    assert.equal(permittedPath([...base, ...path]), false);
  }
});

test("fondasi cetak: kop RS dan catatan cetak bukti pendaftaran", () => {
  for (const route of ["master/letterhead", "frontdesk/encounters/id/prints"]) assert.equal(permittedPath(route.split("/")), true, route);
  for (const route of ["master/letterhead/x", "frontdesk/encounters/id/prints/1", "frontdesk/encounters/id/print"]) assert.equal(permittedPath(route.split("/")), false, route);
});

test("label pasien dan tiket antrean: hanya catatan cetak", () => {
  for (const route of ["mpi/patients/id/prints", "frontdesk/queue/id/prints"]) assert.equal(permittedPath(route.split("/")), true, route);
  for (const route of ["mpi/patients/id/prints/1", "frontdesk/queue/id/prints/x"]) assert.equal(permittedPath(route.split("/")), false, route);
});

test("invoice dan kuitansi: hanya catatan cetak", () => {
  for (const route of ["revenue/billing/invoices/id/prints", "revenue/billing/receipts/id/prints", "revenue/billing/receipts/id"]) assert.equal(permittedPath(route.split("/")), true, route);
  for (const route of ["revenue/billing/invoices/id/prints/1", "revenue/billing/receipts/id/prints/x", "revenue/billing/payments/id/prints"]) assert.equal(permittedPath(route.split("/")), false, route);
});

test("hasil penunjang: hanya catatan cetak", () => {
  assert.equal(permittedPath("diagnostics/results/id/prints".split("/")), true);
  for (const route of ["diagnostics/results/id/prints/1", "diagnostics/cases/id/prints"]) assert.equal(permittedPath(route.split("/")), false, route);
});

test("kasir: cara bayar dan pembayaran gabungan", () => {
  for (const route of ["revenue/billing/payment-methods", "revenue/billing/payment-methods/id", "revenue/billing/payment-splits", "revenue/billing/cashier/payment-splits"]) assert.equal(permittedPath(route.split("/")), true, route);
  for (const route of ["revenue/billing/payment-methods/id/x", "revenue/billing/payment-splits/id"]) assert.equal(permittedPath(route.split("/")), false, route);
});

test("billing: daftar siap ditagih", () => {
  assert.equal(permittedPath("revenue/billing/ready-to-bill".split("/")), true);
  assert.equal(permittedPath("revenue/billing/ready-to-bill/x".split("/")), false);
});

test("client address is taken only from the configured number of trusted proxies", () => {
  // No reverse proxy configured: forwarded headers are never trusted.
  assert.equal(forwardedClientIP("203.0.113.7", 0), undefined);
  assert.equal(forwardedClientIP("203.0.113.7", Number.NaN), undefined);
  // One proxy (Caddy) in front of Next: it sets or appends the browser address last.
  assert.equal(forwardedClientIP("203.0.113.7", 1), "203.0.113.7");
  assert.equal(forwardedClientIP("198.51.100.66, 203.0.113.7", 1), "203.0.113.7", "a browser-supplied entry is ignored");
  assert.equal(forwardedClientIP(" 2001:db8::1 ", 1), "2001:db8::1");
  // Two proxies: the second-to-last entry was written by the outer proxy.
  assert.equal(forwardedClientIP("198.51.100.66, 203.0.113.7, 10.0.0.2", 2), "203.0.113.7");
  for (const bad of [null, "", "rumahsakit.local", "203.0.113.7:443", "<script>"]) assert.equal(forwardedClientIP(bad, 1), undefined, String(bad));
  assert.equal(forwardedClientIP("203.0.113.7", 2), undefined, "fewer entries than proxies");
  assert.equal(trustedProxyHops(undefined), 0);
  assert.equal(trustedProxyHops("1"), 1);
  for (const bad of ["", "-1", "1.5", "abc", "9"]) assert.equal(trustedProxyHops(bad), 0, bad);
});
