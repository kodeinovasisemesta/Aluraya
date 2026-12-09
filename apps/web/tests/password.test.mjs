import { test } from "node:test";
import assert from "node:assert/strict";
import { validInitialPassword } from "../src/lib/password.ts";

test("password length matches backend UTF-8 byte limits", () => {
  assert.equal(validInitialPassword("a".repeat(13)), false);
  assert.equal(validInitialPassword("a".repeat(14)), true);
  assert.equal(validInitialPassword("a".repeat(72)), true);
  assert.equal(validInitialPassword("a".repeat(73)), false);
  assert.equal(validInitialPassword("é".repeat(7)), true);
  assert.equal(validInitialPassword("é".repeat(6)), false);
  assert.equal(validInitialPassword("😀".repeat(18)), true);
  assert.equal(validInitialPassword("😀".repeat(19)), false);
});
