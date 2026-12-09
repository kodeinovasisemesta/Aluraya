import assert from "node:assert/strict";
import test from "node:test";
import { validPeriodDate, validPeriodRange } from "../src/features/revenue/period-date.ts";

test("period dates use valid inclusive calendar dates with leap-year handling", () => {
  for (const value of ["2024-02-29", "2000-02-29", "2026-12-31"]) assert.equal(validPeriodDate(value), true);
  for (const value of ["2026-02-29", "1900-02-29", "2026-04-31", "2026-00-01", "2026-1-01", "0000-01-01", "1899-12-31", "9999-01-01"]) assert.equal(validPeriodDate(value), false);
  assert.equal(validPeriodRange("2026-12-31", "2026-12-31"), true);
  assert.equal(validPeriodRange("2027-01-01", "2026-12-31"), false);
});
