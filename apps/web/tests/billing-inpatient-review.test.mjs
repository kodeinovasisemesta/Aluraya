import test from "node:test";
import assert from "node:assert/strict";
import {
  canMarkReviewed,
  chargeCategory,
  chargeName,
  groupCharges,
  reviewStatus
} from "../src/features/billing/inpatient-review-rules.ts";
import { billingAccess } from "../src/features/billing/access.ts";
import { permittedPath } from "../src/lib/api/proxy-policy.ts";

const charge = (id, source_domain, net_amount, service_kind = "") => ({
  id,
  source_domain,
  net_amount,
  price_snapshot: { service_kind }
});

test("F5: kategori biaya rawat inap", () => {
  assert.equal(chargeCategory(charge("a", "emr.visit", "1")), "visite");
  assert.equal(chargeCategory(charge("a", "pharmacy.dispensing", "1", "drug")), "obat");
  assert.equal(chargeCategory(charge("a", "care.consumable_use", "1")), "bhp");
  assert.equal(chargeCategory(charge("a", "care.nursing_procedure", "1", "procedure")), "tindakan");
  assert.equal(chargeCategory(charge("a", "diagnostics.lab", "1", "examination")), "lab");
  assert.equal(chargeCategory(charge("a", "diagnostics.radiology", "1", "radiology")), "radiologi");
  assert.equal(chargeCategory(charge("a", "frontdesk.adt.room", "1")), "kamar");
});

test("F5: total per kategori dihitung tepat", () => {
  const { groups, total } = groupCharges([
    charge("1", "emr.visit", "150000.0000"),
    charge("2", "adt.room", "300000.0000", "room"),
    charge("3", "emr.visit", "0.1000")
  ]);
  assert.deepEqual(
    groups.map(g => [g.category, g.total]),
    [
      ["kamar", "300000.0000"],
      ["visite", "150000.1000"]
    ]
  );
  assert.equal(total, "450000.1000");
});

test("F5: tanda diperiksa hanya bila semua biaya layak dan visite bertarif", () => {
  assert.equal(canMarkReviewed([{ eligible: true }], 0), true);
  assert.equal(canMarkReviewed([{ eligible: true }], 1), false);
  assert.equal(canMarkReviewed([{ eligible: false }], 0), false);
  assert.equal(canMarkReviewed([], 0), false);
  assert.equal(reviewStatus(null, false), "Belum diperiksa");
  assert.equal(reviewStatus({ reviewed_at: "2026-12-22T00:00:00Z" }, false), "Perlu diperiksa ulang (ada biaya baru)");
});

test("F5: tab rawat inap untuk petugas invoice dan kasir", () => {
  const officer = billingAccess("billing_invoice_officer", [
    "billing.read",
    "billing.invoice.write",
    "billing.procedure.charge"
  ]);
  assert.ok(officer.visible.some(([key]) => key === "inpatient"));
  const cashier = billingAccess("billing_cashier", ["billing.read", "billing.cashier.write"]);
  assert.ok(cashier.visible.some(([key]) => key === "inpatient"));
});

test("F5: alamat API diizinkan proxy", () => {
  for (const path of [
    "revenue/billing/episode-reviews",
    "revenue/billing/inpatient-bills",
    "emr/visits/pending",
    "emr/visits/v1/charge"
  ]) {
    assert.equal(permittedPath(path.split("/")), true, path);
  }
});

test("F5: baris biaya memuat nama layanan dan kodenya", () => {
  assert.equal(
    chargeName({
      source_domain: "emr.visit",
      price_snapshot: { service_code: "RI-VISITE-SP", service_snapshot: { name: "Visite spesialis" } }
    }),
    "Visite spesialis · RI-VISITE-SP"
  );
  assert.equal(chargeName({ source_domain: "emr.visit" }), "emr.visit");
});
