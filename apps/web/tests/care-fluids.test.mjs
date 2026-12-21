import test from "node:test";
import assert from "node:assert/strict";
import { balanceLabel, fluidDayOf, routeLabel, shiftHours, volumeValid } from "../src/features/care/fluid-rules.ts";
import { permittedPath } from "../src/lib/api/proxy-policy.ts";

test("F2: volume cairan", () => {
  for (const v of ["250", "12.5", "0.1", "10000"]) assert.equal(volumeValid(v), true, v);
  for (const v of ["0", "10000.1", "1.25", "-5", "1,5", "", "abc"]) assert.equal(volumeValid(v), false, v);
});

test("F2: balance dan jam shift", () => {
  assert.equal(balanceLabel("349.5"), "+349,5 ml");
  assert.equal(balanceLabel("-150.5"), "−150,5 ml");
  assert.equal(balanceLabel("0"), "0 ml");
  assert.equal(shiftHours({ code: "malam", label: "Malam", start_hour: 21, end_hour: 7 }), "21.00–07.00");
  assert.equal(
    routeLabel({ intake: { iv: "Infus (IV)" }, output: {} }, { direction: "intake", route: "iv" }),
    "Infus (IV)"
  );
});

test("F2: hari cairan mulai 07.00 WIB", () => {
  assert.equal(fluidDayOf(new Date("2026-12-21T23:30:00Z")), "2026-12-21", "06.30 WIB tanggal 22 masih hari 21");
  assert.equal(fluidDayOf(new Date("2026-12-22T00:00:00Z")), "2026-12-22", "07.00 WIB mulai hari baru");
});

test("F2: alamat API cairan diizinkan proxy", () => {
  assert.equal(permittedPath(["care", "encounters", "e1", "fluids"]), true);
  assert.equal(permittedPath(["care", "fluids", "f1", "cancel"]), true);
  assert.equal(permittedPath(["care", "fluids", "f1"]), false);
});
