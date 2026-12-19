import assert from "node:assert/strict";
import test from "node:test";
import { IGD_UNIT, missingCodes, NURSE_CODES } from "./seed-tindakan-perawat-igd.mjs";
import { DEMO_ACCOUNTS, missingAccounts } from "./seed-akun-coa-demo.mjs";

test("only privileges not already held on the IGD unit are added", () => {
  const held = [
    { staff_id: "s1", unit_id: IGD_UNIT, action_code: "IGD-INFUS", status: "approved" },
    { staff_id: "s1", unit_id: IGD_UNIT, action_code: "IGD-OKSIGEN", status: "submitted" },
    { staff_id: "s1", unit_id: IGD_UNIT, action_code: "IGD-INJEKSI", status: "revoked" },
    { staff_id: "s1", unit_id: "other", action_code: "IGD-NEBULISASI", status: "approved" },
    { staff_id: "s2", unit_id: IGD_UNIT, action_code: "IGD-GDS-STIK", status: "approved" },
  ];
  assert.deepEqual(missingCodes(held, "s1", IGD_UNIT), ["IGD-INJEKSI", "IGD-NEBULISASI", "IGD-GDS-STIK"]);
  assert.deepEqual(missingCodes([], "s1", IGD_UNIT), NURSE_CODES);
});

test("demo COA accounts are created only when the code is absent", () => {
  assert.deepEqual(missingAccounts([{ code: "demo_piutang_pasien", status: "draft" }]).map(a => a.code), ["DEMO_PIUTANG_PENJAMIN", "DEMO_PENDAPATAN_BELUM_DITAGIH"]);
  assert.equal(missingAccounts(DEMO_ACCOUNTS).length, 0);
});
