import { test } from "node:test";
import assert from "node:assert/strict";
import { firstDepreciation, canDepreciate } from "./fixed-asset.ts";

test("asset preview keeps four decimals including residual and maximum precision", () => {
  assert.equal(firstDepreciation("1200000", "120000", "12"), "90000.0000");
  assert.equal(firstDepreciation("1000", "90", "3"), "303.3333");
  assert.equal(firstDepreciation("9999999999999999.9999", "9999999999999999.9998", "1"), "0.0001");
  for (const [cost, residual, life] of [["1", "1", "1"], ["1","0","601"],["1","-1","1"], ["1","0","0"],
    ["0.0001","0","2"], ["0.00001","0","1"],["1","0","1.5"],["1e5","0","3"]]) {
    assert.equal(firstDepreciation(cost, residual, life), null);
  }
});

test("only a posted balance with an outstanding due installment enables the action", () => {
  const ready = {kind:"asset_opening", status:"approved", journal_status:"posted", due:true,
    posted_count:1, life_months:2, next_due:"2026-11-01", next_amount:"100.0000"};
  assert.ok(canDepreciate(ready));
  for (const change of [{kind:"asset_depreciation"},{status:"submitted"},{journal_status:"approved"},
    {due:false},{posted_count:2},{next_due:""},{next_amount:"0.0000"}]) assert.equal(canDepreciate({...ready,...change}),false);
});
