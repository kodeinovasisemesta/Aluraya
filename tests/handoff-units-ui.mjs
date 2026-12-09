// Requires the isolated fixture from node tests/t13-smoke.mjs --ui-review.
import assert from "node:assert/strict";
import { createHmac } from "node:crypto";
import { readFile } from "node:fs/promises";
import { setTimeout as delay } from "node:timers/promises";

const fixture = JSON.parse(await readFile(new URL("../work/t13-ui-fixture.json", import.meta.url), "utf8"));
assert.match(fixture.database, /^aluraya_t13_[0-9]+_[a-f0-9]+_test$/);
assert.match(fixture.origin, /^http:\/\/127\.0\.0\.1:[0-9]+$/);
assert.ok(fixture.sample_emergency_episode_id && fixture.class_id, "Wait for UI_REVIEW_READY");
assert.ok(process.env.PLAYWRIGHT_MODULE_URL?.startsWith("file://"), "Use the installed Playwright module");
const { chromium } = await import(process.env.PLAYWRIGHT_MODULE_URL);

function totp(secret) {
  const bits = Array.from(secret.replace(/=+$/, ""), c => "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567".indexOf(c).toString(2).padStart(5, "0")).join("");
  const bytes = Buffer.from(bits.match(/.{8}/g).map(value => parseInt(value, 2)));
  const counter = Buffer.alloc(8);
  counter.writeBigUInt64BE(BigInt(Math.floor(Date.now() / 30000)));
  const digest = createHmac("sha1", bytes).update(counter).digest();
  return ((digest.readUInt32BE(digest.at(-1) & 15) & 0x7fffffff) % 1000000).toString().padStart(6, "0");
}

const browser = await chromium.launch();
try {
  const context = await browser.newContext({ baseURL: fixture.origin, locale: "id-ID", timezoneId: "Asia/Jakarta" });
  const login = () => context.request.post("/api/backend/auth/login", {
    headers: { Origin: fixture.origin },
    data: { email: fixture.email, password: fixture.password, mfa_code: totp(fixture.totp_secret) },
  });
  let session = await login();
  if (session.status() === 401) {
    await delay(30200 - Date.now() % 30000);
    session = await login();
  }
  assert.equal(session.status(), 200);
  const { csrf_token } = await session.json();
  const page = await context.newPage();
  page.setDefaultTimeout(30000);
  const errors = [];
  page.on("pageerror", error => errors.push(error.message));
  const originID = fixture.sample_emergency_episode_id;
  const originPath = `/acute/episodes/${originID}`;
  const owner = await (await context.request.get("/api/backend/frontdesk/episodes/" + originID)).json();
  assert.equal(owner.item.kind, "emergency");

  async function evidence(form) {
    await form.locator('[name="reason"]').fill("Permintaan admisi untuk serah terima pasien sintetis");
    await form.locator('[name="evidence_ref"]').fill("SYN-IGD-ADMISI-REVIEW");
    await form.getByRole("checkbox").check();
  }
  async function submit(label, suffix) {
    const response = page.waitForResponse(r => r.request().method() === "POST" && new URL(r.url()).pathname.endsWith(suffix));
    await page.getByRole("button", { name: label, exact: true }).click();
    const result = await response;
    assert.equal(result.status(), 201, label);
    return (await result.json()).item;
  }

  await page.goto(originPath);
  let child = owner.linked_inpatient;
  if (!child) {
    await page.getByRole("link", { name: "Ajukan rawat inap", exact: true }).click();
    const form = page.locator("form").filter({ has: page.getByRole("button", { name: "Buat episode rawat inap" }) });
    assert.equal(await form.locator('[name="parent_encounter_id"],[name="patient_id"],[name="kind"]').count(), 0);
    await page.getByText(owner.patient.canonical.mrn, { exact: false }).first().waitFor();
    await form.locator('[name="unit_id"]').selectOption(fixture.unit_a_id);
    await form.locator('[name="doctor_staff_id"]').selectOption(fixture.doctor_staff_id);
    await form.locator('[name="action_code"]').selectOption(fixture.action_code);
    await evidence(form);

    // A stale form cannot create an inpatient episode even when all other fields match.
    const stale = await context.request.post("/api/backend/frontdesk/episodes", {
      headers: { Origin: fixture.origin, "X-CSRF-Token": csrf_token },
      data: {
        kind: "inpatient", patient_id: owner.patient.canonical.id, patient_version: owner.patient.canonical.version,
        identity_confirmed: true, parent_encounter_id: originID, parent_version: owner.item.version + 1,
        unit_id: fixture.unit_a_id, doctor_staff_id: fixture.doctor_staff_id, action_code: fixture.action_code,
        registered_at: new Date().toISOString(), idempotency_key: crypto.randomUUID(), reason: "Stale origin in synthetic handoff", evidence_ref: "SYN-STALE-HANDOFF",
      },
    });
    assert.equal(stale.status(), 409);
    child = await submit("Buat episode rawat inap", "/frontdesk/episodes");
    assert.equal(child.parent_encounter_id, originID);
    assert.equal(child.canonical_patient_id, owner.patient.canonical.id);
    assert.equal(child.status, "waiting");
    await page.waitForURL(`**/acute/episodes/${child.id}`);
  } else {
    await page.getByRole("link", { name: "Buka episode rawat inap", exact: true }).click();
  }
  assert.equal(await page.getByRole("link", { name: "Kembali ke episode IGD asal" }).getAttribute("href"), originPath);

  await page.getByRole("link", { name: "Buka admisi episode ini" }).click();
  await page.getByRole("heading", { name: "Episode tujuan admisi" }).waitFor();
  assert.equal(new URL(page.url()).searchParams.get("episode"), child.id);
  const existing = await (await context.request.get(`/api/backend/frontdesk/adt/admissions?episode_id=${child.id}`)).json();
  if (!existing.items.length) {
    await page.getByRole("button", { name: "Buat permintaan admisi" }).click();
    const form = page.locator("form").filter({ has: page.getByRole("button", { name: "Catat permintaan admisi" }) });
    assert.equal(await page.locator('[name="episode_lookup"],[name="episode_from_worklist"]').count(), 0);
    await form.locator('[name="service_class_id"]').selectOption(fixture.class_id);
    await evidence(form);
    const admission = await submit("Catat permintaan admisi", "/adt/admissions");
    assert.equal(admission.episode_id, child.id);
    assert.equal(admission.status, "waiting");
  }
  await page.reload();
  await page.getByRole("button", { name: "Buka admisi dan identitas", exact: true }).click();
  await page.getByRole("button", { name: "Reservasi bed", exact: true }).waitFor();
  await page.goto(originPath + "/admisi");
  const reopen = page.getByRole("link", { name: "Buka episode rawat inap" });
  assert.equal(await reopen.getAttribute("href"), `/acute/episodes/${child.id}`);
  assert.equal(await page.getByRole("button", { name: "Buat episode rawat inap" }).count(), 0);
  console.log("PASS IGD → episode pasien → daftar tunggu ADT, konflik versi dan buka ulang");

  await page.goto("/diagnostics");
  const services = page.getByRole("navigation", { name: "Layanan diagnostik" });
  for (const [kind, title] of [["radiology", "Radiologi"], ["lab", "Laboratorium"]]) {
    const ready = page.waitForResponse(r => r.url().includes("/diagnostics/worklist?") && new URL(r.url()).searchParams.get("kind") === kind && r.ok());
    if (new URL(page.url()).searchParams.get("tab") === "cases") {
      await page.getByRole("button", { name: "Order menunggu", exact: true }).click();
      await page.waitForURL(url => !url.searchParams.has("tab"));
    }
    await services.getByRole("link", { name: title, exact: true }).click();
    await ready;
    await page.getByRole("heading", { name: title, exact: true }).waitFor();
    assert.equal(await services.getByRole("link", { name: title, exact: true }).getAttribute("aria-current"), "page");
    await page.getByRole("button", { name: "Kasus penunjang", exact: true }).click();
    await page.waitForURL(`**/diagnostics?kind=${kind}&tab=cases`);
    await page.reload();
    await page.getByRole("heading", { name: "Kasus penunjang", exact: true }).waitFor();
    assert.equal(await services.getByRole("link", { name: title, exact: true }).getAttribute("aria-current"), "page");
    if (kind === "lab") {
      await page.getByRole("link", { name: "Buka kasus penunjang" }).first().click();
      const back = page.getByRole("link", { name: "Kembali ke daftar kasus laboratorium" });
      await back.click();
      await page.waitForURL("**/diagnostics?kind=lab&tab=cases");
    }
  }
  assert.deepEqual(errors, []);
  console.log("PASS worklist Lab dan Radiologi, muat ulang dan kembali dari kasus");
} finally {
  await browser.close();
}
