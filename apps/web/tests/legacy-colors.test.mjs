import assert from "node:assert/strict";
import test from "node:test";
import { readdirSync, readFileSync } from "node:fs";
import { join } from "node:path";
import { hsl, KEEP, legacyHexMap } from "../scripts/legacy-colors.mjs";

function files(dir) {
  return readdirSync(dir, { withFileTypes: true }).flatMap(entry => entry.isDirectory() ? files(join(dir, entry.name)) : entry.name.endsWith(".tsx") ? [join(dir, entry.name)] : []);
}

test("no legacy green or warm-gray hex remains in the UI source", () => {
  const offenders = [];
  for (const file of files(new URL("../src", import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, "$1"))) {
    for (const [hex] of readFileSync(file, "utf8").matchAll(/#[0-9a-fA-F]{6}\b/g)) {
      if (KEEP.has(hex.toLowerCase())) continue;
      const { h, s } = hsl(hex);
      if (h >= 60 && h <= 170 && s > 8) offenders.push(`${file}: ${hex}`);
    }
  }
  assert.deepEqual(offenders, []);
});

test("legacy neutrals map to a cool blue-gray of the same lightness", () => {
  const before = hsl("#e1e7dc"), after = hsl(legacyHexMap("#e1e7dc"));
  assert.ok(Math.abs(after.l - before.l) <= 3);
  assert.ok(after.h >= 195 && after.h <= 215);
  assert.ok(after.s <= 22);
});

test("brand greens become the blue brand ramp and danger colors are left alone", () => {
  assert.equal(legacyHexMap("#164b38"), "#005A80");
  assert.equal(legacyHexMap("#b42318"), null);
  assert.equal(legacyHexMap("#4caf6a"), null);
});
