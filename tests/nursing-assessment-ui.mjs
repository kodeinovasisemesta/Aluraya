#!/usr/bin/env node
import assert from "node:assert/strict";
import { createHmac } from "node:crypto";
import { readFile } from "node:fs/promises";
import path from "node:path";
import { setTimeout as delay } from "node:timers/promises";
import { fileURLToPath } from "node:url";

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const work = path.join(root, "work");
const fixture = JSON.parse(await readFile(path.join(work, "t07-ui-fixture.json"), "utf8"));
assert.match(fixture.database, /^aluraya_t07_\d+_[a-f0-9]+_test$/);
assert.ok(["localhost", "127.0.0.1"].includes(new URL(fixture.origin).hostname));
assert.ok(process.env.PLAYWRIGHT_MODULE_URL?.startsWith("file://"));
function totp(secret) {
  const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567";
  let bits = 0, value = 0;
  const bytes = [];
  for (const char of secret.replace(/=+$/, "")) {
    value = (value << 5) | alphabet.indexOf(char); bits += 5;
    if (bits >= 8) { bytes.push((value >>> (bits - 8)) & 255); bits -= 8; }
  }
  const counter = Buffer.alloc(8); counter.writeBigUInt64BE(BigInt(Math.floor(Date.now() / 30000)));
  const digest = createHmac("sha1", Buffer.from(bytes)).update(counter).digest(), offset = digest.at(-1) & 15;
  return ((digest.readUInt32BE(offset) & 0x7fffffff) % 1000000).toString().padStart(6, "0");
}
const { chromium } = await import(process.env.PLAYWRIGHT_MODULE_URL);
const browser = await chromium.launch({ headless: true, ...(process.env.PLAYWRIGHT_EXECUTABLE_PATH ? { executablePath: process.env.PLAYWRIGHT_EXECUTABLE_PATH } : {}) });
const page = await browser.newPage({ locale: "id-ID", timezoneId: "Asia/Jakarta", viewport: { width: 390, height: 844 } });
page.setDefaultTimeout(30000);
try {
  await delay(Math.max(0, new Date(fixture.mfa_reuse_after).getTime() - Date.now()) + 500);
  await page.goto(fixture.origin + "/login");
  await page.getByLabel("Email staf").fill(fixture.nurse_email);
  await page.getByLabel("Kata sandi").fill(fixture.password);
  await page.locator('input[name="mfa_code"]').fill(totp(fixture.nurse_totp_secret));
  await Promise.all([page.waitForURL("**/workspace"), page.getByRole("button", { name: "Masuk ke Aluraya" }).click()]);
  await page.goto(fixture.origin + "/care/encounters/" + fixture.sample_encounter_id);
  await page.getByRole("button", { name: "Buat asesmen awal" }).click();
  const form = page.locator("form").filter({ has: page.getByRole("button", { name: "Simpan draft asesmen" }) });
  await page.getByTestId("complaint-options").getByRole("button", { name: "Demam" }).click();
  await page.locator('[name="complaint_note_input"]').fill("Synthetic UI assessment complaint");
  await form.locator('[name="systolic"]').fill("120");
  await form.locator('[name="temperature"]').fill("36.5");
  await form.locator('[name="allergy_status"]').selectOption("present");
  await form.locator('[name="allergen"]').fill("Synthetic allergen");
  await form.locator('[name="reaction"]').fill("Synthetic reaction");
  await form.locator('[name="allergy_source"]').fill("Synthetic patient interview");
  await form.locator('[name="reason"]').fill("Synthetic initial assessment verification");
  await form.locator('[name="evidence_ref"]').fill("SYN_UI_ASSESSMENT");
  await form.locator('input[type="checkbox"]').check();
  const saveResponse = page.waitForResponse(response => response.request().method() === "POST" && response.url().endsWith("/notes"));
  await form.getByRole("button", { name: "Simpan draft asesmen" }).click();
  const saved = await saveResponse;
  assert.equal(saved.status(), 201);
  const note = (await saved.json()).item;
  assert.equal(note.assessment.allergy.status, "present");
  assert.deepEqual(note.assessment.complaint_options, ["Demam"]);
  assert.equal(note.assessment.complaint, "Demam. Catatan: Synthetic UI assessment complaint");
  assert.equal(note.assessment.vitals.find(row => row.code === "temperature").unit, "°C");
  const card = page.locator(`[data-record-id="${note.id}"]`);
  await card.getByText("Synthetic UI assessment complaint").first().waitFor();
  await card.getByRole("button", { name: "Telaah dan finalisasi catatan" }).click();
  const finalForm = page.locator("form").filter({ has: page.getByRole("button", { name: "Konfirmasi finalisasi asuhan" }) });
  await finalForm.locator('[name="reason"]').fill("Synthetic author review and finalization");
  await finalForm.locator('[name="evidence_ref"]').fill("SYN_UI_FINAL");
  await finalForm.locator('input[type="checkbox"]').check();
  const finalResponse = page.waitForResponse(response => response.request().method() === "POST" && response.url().endsWith("/finalize"));
  await finalForm.getByRole("button", { name: "Konfirmasi finalisasi asuhan" }).click();
  assert.equal((await finalResponse).status(), 201);
  await card.getByText("Final", { exact: true }).waitFor();
  await page.screenshot({ path: path.join(work, "nursing-assessment-mobile.png"), fullPage: true });
  console.log("PASS structured nursing assessment saved and finalized on mobile with validated units and allergy");
} finally {
  await browser.close();
}
