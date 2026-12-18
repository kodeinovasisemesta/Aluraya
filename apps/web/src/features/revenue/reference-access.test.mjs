import assert from "node:assert/strict";
import test from "node:test";
import { loadRevenueReferences, revenueReferenceAccess } from "./reference-access.ts";

const revenue = ["revenue/guarantors", "revenue/contracts", "revenue/tariffs", "revenue/packages"];
const organization = ["master/organization/service-classes", "master/organization/rooms"];
const catalogs = ["master/catalogs?kind=procedure", "master/catalogs?kind=examination"];

for (const [role, permissions, expected] of [
  ["casemix", ["revenue.read", "master.read"], [...revenue, ...organization]],
  ["manajemen", ["revenue.read", "master.read", "catalog.read"], [...revenue, ...catalogs, ...organization]],
  ["quote only", ["revenue.quote"], []],
  ["formulary only", ["pharmacy.read"], ["pharmacy/formulary"]],
]) {
  test(`revenue skips unauthorized references for ${role} without a load warning`, async () => {
    const paths = [];
    const { failed } = await loadRevenueReferences(permissions, async path => {
      paths.push(path.replace(/[?&]limit=100&offset=0$/, ""));
      return { items: [] };
    });
    assert.equal(failed, false);
    assert.deepEqual(paths.sort(), expected.sort());
    const access = revenueReferenceAccess(permissions);
    assert.equal(access.service("room"), expected.includes(organization[1]));
    assert.equal(access.service("drug"), expected.includes("pharmacy/formulary"));
    for (const kind of ["support", "procedure", "examination"]) {
      assert.equal(access.service(kind), expected.includes(catalogs[0]));
    }
  });
}

test("an allowed reference failure keeps the remaining lists and the warning", async () => {
  const { references, failed } = await loadRevenueReferences(["pharmacy.read", "master.read"], async path => {
    if (path.startsWith("master/organization/service-classes")) throw new Error("unavailable");
    return { items: [{ id: "example" }] };
  });
  assert.equal(failed, true);
  assert.deepEqual(references.classes, []);
  assert.deepEqual(references.services.map(row => row.kind), ["drug", "room"]);
});
