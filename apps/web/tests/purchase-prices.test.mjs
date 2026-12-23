import test from "node:test";
import assert from "node:assert/strict";
import { priceChange } from "../src/features/supply/price-rules.ts";
import { permittedPath } from "../src/lib/api/proxy-policy.ts";

test("H4: perubahan harga dibaca sebagai naik, turun, tetap atau pertama", () => {
  assert.deepEqual(priceChange("50.00"), { direction: "up", label: "Naik 50%" });
  assert.deepEqual(priceChange("-12.50"), { direction: "down", label: "Turun 12,5%" });
  assert.deepEqual(priceChange("100.00"), { direction: "up", label: "Naik 100%" });
  assert.deepEqual(priceChange("0.00"), { direction: "same", label: "Tetap" });
  assert.deepEqual(priceChange(null), { direction: "first", label: "Harga pertama" });
});

test("H4: proxy hanya meneruskan daftar dan rincian harga", () => {
  const id = "1a123456-789a-4abc-8123-456789abcdef";
  for (const path of ["purchase-prices", `purchase-prices/${id}/orders`, `purchase-prices/${id}/suppliers`])
    assert.equal(permittedPath(["supply", ...path.split("/")]), true, path);
  for (const path of [`purchase-prices/${id}`, "purchase-prices/x/orders", `purchase-prices/${id}/edit`])
    assert.equal(permittedPath(["supply", ...path.split("/")]), false, path);
});
