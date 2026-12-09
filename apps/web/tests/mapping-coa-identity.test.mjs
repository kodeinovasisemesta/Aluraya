import assert from "node:assert/strict";
import test from "node:test";
import { reviewMatchesMapping } from "../src/features/revenue/mapping-coa-identity.ts";

test("COA review is displayed only for the selected mapping, kind and version", () => {
  const expected = { id: "mapping-a", kind: "ar", version: 3 };
  assert.equal(reviewMatchesMapping(expected, expected), true);
  assert.equal(reviewMatchesMapping(null, expected), false);
  assert.equal(reviewMatchesMapping({ ...expected, id: "mapping-b" }, expected), false);
  assert.equal(reviewMatchesMapping({ ...expected, kind: "cash" }, expected), false);
  assert.equal(reviewMatchesMapping({ ...expected, version: 2 }, expected), false);
});
