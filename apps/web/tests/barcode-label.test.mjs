import test from "node:test";
import assert from "node:assert/strict";
import { code128Bars, code128Patterns, code128Values } from "../src/components/print/barcode.ts";
import { labelBirth, labelCopies, labelSex } from "../src/features/mpi/label-rules.ts";

test("tabel Code 128: 107 pola unik, lebar 11 modul (stop 13)", () => {
  assert.equal(code128Patterns.length, 107);
  assert.equal(new Set(code128Patterns).size, 107);
  code128Patterns.forEach((p, i) => assert.equal([...p].reduce((s, w) => s + Number(w), 0), i === 106 ? 13 : 11, `pola ${i}`));
});

test("Code 128 B: start, data, checksum, stop", () => {
  assert.deepEqual(code128Values("A"), [104, 33, 34, 106]);
  // AR-1: A=33 R=50 -=13 1=17; (104 + 33 + 100 + 39 + 68) % 103 = 35
  assert.deepEqual(code128Values("AR-1"), [104, 33, 50, 13, 17, 35, 106]);
  assert.equal(code128Values(""), null);
  assert.equal(code128Values("Ä1"), null);
  const bars = code128Bars("AR-0000000010");
  // 13 karakter + start + checksum = 15 simbol x 11 + stop 13 + zona tenang 20
  assert.equal(bars.width, 15 * 11 + 13 + 20);
  assert.equal(bars.bars.length, 15 * 3 + 4);
});

test("label: jumlah, jenis kelamin, tanggal lahir", () => {
  assert.equal(labelCopies("2"), 2);
  assert.equal(labelCopies("20"), 20);
  for (const bad of ["0", "21", "", "2.5", "-1", "abc"]) assert.equal(labelCopies(bad), null, bad);
  assert.equal(labelSex("female"), "P");
  assert.equal(labelSex("unknown"), "-");
  assert.equal(labelBirth("1985-06-06"), "06-06-1985");
  assert.equal(labelBirth(null), "—");
});
