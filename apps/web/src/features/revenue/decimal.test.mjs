import assert from "node:assert/strict";
import test from "node:test";
import { formatIDR, isDecimal, isWholeIDR } from "./decimal.ts";

test("IDR display preserves exact decimal digits beyond safe integer range", () => {
  assert.equal(formatIDR("9007199254740993.0123"), "Rp 9.007.199.254.740.993,0123");
  assert.equal(formatIDR("1234.9999"), "Rp 1.234,9999");
  assert.equal(formatIDR("-100.0000"), "-Rp 100");
  assert.equal(formatIDR("0.0001"), "Rp 0,0001");
  assert.equal(formatIDR("0001000.5000"), "Rp 1.000,5");
  assert.equal(formatIDR("1e4"), "—");
  assert.equal(formatIDR(undefined), "—");
});

test("whole-IDR policy caps accept decimal zero scale without fractional money", () => {
  for (const value of ["0", "1000", "1000.0000"]) assert.equal(isWholeIDR(value), true);
  for (const value of ["1000.0001", "0.5", "1e3", "-1"]) assert.equal(isWholeIDR(value), false);
});

test("decimal text rejects exponents, locale separators and excess precision", () => {
  for (const value of ["0", "1", "100.1234"]) assert.equal(isDecimal(value), true);
  for (const value of ["1e3", "1,5", "1.23456", "-1", "", "NaN"]) assert.equal(isDecimal(value), false);
});
