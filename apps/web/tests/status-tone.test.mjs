import { test } from "node:test";
import assert from "node:assert/strict";
import { statusTone } from "../src/features/emr/status-tone.ts";

test("status tidak dikenal tampil netral, bukan hijau", () => {
  assert.equal(statusTone("entered_in_error"), "neutral");
  assert.equal(statusTone("rejected"), "neutral");
  assert.equal(statusTone(""), "neutral");
});

test("status selesai hijau, bermasalah merah, menunggu kuning", () => {
  for (const v of ["final", "finalized", "completed", "resolved", "granted", "acknowledged", "reviewed_none", "none"]) assert.equal(statusTone(v), "success", v);
  for (const v of ["cancelled", "refused", "revoked", "escalated", "present"]) assert.equal(statusTone(v), "danger", v);
  for (const v of ["pending", "correction_requested", "unknown", "known"]) assert.equal(statusTone(v), "warning", v);
  for (const v of ["submitted", "in_progress", "accepted", "registered", "active"]) assert.equal(statusTone(v), "primary", v);
  assert.equal(statusTone("draft"), "neutral");
});
