import assert from "node:assert/strict";
import test from "node:test";
import { contrastRatio, palette } from "../src/theme/palette.ts";

test("text and fill pairs meet WCAG AA contrast", () => {
  assert.ok(contrastRatio("#FFFFFF", palette.primary) >= 4.5);
  assert.ok(contrastRatio(palette.textMuted, palette.page) >= 4.5);
  assert.ok(contrastRatio(palette.text, palette.card) >= 7);
  assert.ok(contrastRatio(palette.success, palette.successBg) >= 4.5);
  assert.ok(contrastRatio(palette.warning, palette.warningBg) >= 4.5);
  assert.ok(contrastRatio(palette.danger, palette.dangerBg) >= 4.5);
  assert.ok(contrastRatio(palette.sidebarFg, palette.sidebar) >= 4.5);
});

test("the cyan accent is decorative only on white", () => {
  assert.ok(contrastRatio("#FFFFFF", palette.accent) < 4.5);
  assert.ok(contrastRatio(palette.accent, palette.sidebar) >= 4.5);
});

test("contrast is symmetric and bounded", () => {
  assert.equal(contrastRatio("#000000", "#FFFFFF"), 21);
  assert.equal(contrastRatio("#0077A8", "#ffffff"), contrastRatio("#FFFFFF", "#0077a8"));
  assert.equal(contrastRatio("#123456", "#123456"), 1);
});
