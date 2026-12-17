import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { resolveDemoPassword } from "./demo-password.mjs";

test("memakai DEMO_PASSWORD bila diisi", () => {
  assert.deepEqual(resolveDemoPassword({ DEMO_PASSWORD: "sandi-pilihan-sendiri" }), { password: "sandi-pilihan-sendiri", generated: false });
});

test("tanpa DEMO_PASSWORD, sandi dibuat acak, panjang dan berbeda tiap kali", () => {
  const a = resolveDemoPassword({}), b = resolveDemoPassword({ DEMO_PASSWORD: "  " });
  assert.equal(a.generated, true);
  assert.ok(a.password.length >= 20);
  assert.notEqual(a.password, b.password);
});

test("seed-demo tidak lagi memuat sandi bawaan tetap", () => {
  const source = readFileSync(new URL("./seed-demo.mjs", import.meta.url), "utf8");
  assert.doesNotMatch(source, /DEMO_PASSWORD\s*\?\?\s*["']/);
  assert.doesNotMatch(source, /bawaan [a-z]+\d{3,}/i);
});
