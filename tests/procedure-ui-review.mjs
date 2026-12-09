#!/usr/bin/env node
// Requires the isolated T07 fixture started with --ui-review.
import assert from "node:assert/strict";
import { createHmac } from "node:crypto";
import { readFile, writeFile } from "node:fs/promises";
import path from "node:path";
import { fileURLToPath } from "node:url";

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const fixture = JSON.parse(await readFile(path.join(root, "work/t07-ui-fixture.json"), "utf8"));
assert.match(fixture.database, /^aluraya_t07_\d+_[a-f0-9]+_test$/);
const origin = new URL(fixture.origin);
assert.ok(["127.0.0.1", "localhost"].includes(origin.hostname));
assert.ok(process.env.PLAYWRIGHT_MODULE_URL?.startsWith("file://"));
const { chromium } = await import(process.env.PLAYWRIGHT_MODULE_URL);
const browser = await chromium.launch({ headless: true, ...(process.env.PLAYWRIGHT_EXECUTABLE_PATH ? { executablePath: process.env.PLAYWRIGHT_EXECUTABLE_PATH } : {}) });
const page = await browser.newPage({ locale: "id-ID", timezoneId: "Asia/Jakarta", viewport: { width: 1440, height: 950 } });
page.setDefaultTimeout(25000);
const errors = [];
page.on("pageerror", e => errors.push(e.message));
const totp = secret => {
  const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567", bytes = [];
  let bits = 0, value = 0;
  for (const c of secret.replace(/=+$/, "")) {
    const digit = alphabet.indexOf(c); assert.ok(digit >= 0);
    value = (value << 5) | digit; bits += 5;
    if (bits >= 8) { bytes.push((value >>> (bits - 8)) & 255); bits -= 8; }
  }
  const counter = Buffer.alloc(8); counter.writeBigUInt64BE(BigInt(Math.floor(Date.now() / 30000)));
  const digest = createHmac("sha1", Buffer.from(bytes)).update(counter).digest(), offset = digest.at(-1) & 15;
  return ((digest.readUInt32BE(offset) & 0x7fffffff) % 1000000).toString().padStart(6, "0");
};
const visible = async locator => await locator.waitFor({ state: "visible" });
try {
  const wait = Math.max(0, new Date(fixture.mfa_reuse_after).getTime() - Date.now() + 100);
  if (wait) await new Promise(resolve => setTimeout(resolve, wait));
  await new Promise(resolve => setTimeout(resolve, 30100 - Date.now() % 30000));
  await page.goto(origin.origin + "/login");
  await page.getByLabel("Email staf", { exact: true }).fill(fixture.email);
  await page.getByLabel("Kata sandi", { exact: true }).fill(fixture.password);
  await page.locator('input[name="mfa_code"]').fill(totp(fixture.totp_secret));
  await Promise.all([page.waitForURL(/\/workspace$/), page.getByRole("button", { name: "Masuk ke Aluraya", exact: true }).click()]);
  assert.ok(fixture.sample_procedure_order_id, "Fixture must contain a submitted procedure order");
  await page.goto(origin.origin + "/emr/encounters/" + fixture.sample_encounter_id);
  await visible(page.getByRole("heading", { name: "Asesmen awal perawat" }));
  await page.getByRole("button", { name: "Order & e-resep", exact: true }).click();
  const row = page.getByRole("row").filter({ hasText: "Synthetic Consultation Reference" }).first();
  const detailPending = page.waitForResponse(r => r.url().includes("/emr/orders/" + fixture.sample_procedure_order_id) && r.request().method() === "GET");
  await row.getByRole("button", { name: "Rincian order", exact: true }).click();
  const detail = await (await detailPending).json();
  assert.equal(detail.item.id, fixture.sample_procedure_order_id);
  assert.equal(detail.task.status, "pending");
  await page.getByRole("button", { name: "Catat tindakan terlaksana", exact: true }).click();
  const dialog = page.getByRole("dialog", { name: "Konfirmasi tindakan terlaksana" });
  await visible(dialog);
  await dialog.getByLabel("Bukti pelaksanaan").fill("Synthetic procedure performed and reviewed via user interface");
  await dialog.locator('input[type="checkbox"]').check();
  await page.screenshot({ path: path.join(root, "work/procedure-modal.png"), fullPage: true });
  const performed = page.waitForResponse(r => r.url().includes("/emr/orders/"+fixture.sample_procedure_order_id+"/performed") && r.request().method()==="POST");
  await dialog.getByRole("button", { name: "Simpan pelaksanaan", exact: true }).click();
  const response = await performed; assert.equal(response.status(), 201);
  const result = await response.json(); assert.equal(result.item.charge_id,null); assert.ok(result.item.id);
  await dialog.waitFor({state:"hidden"});
  await page.waitForFunction(async ({id}) => {
    const response=await fetch("/api/backend/emr/orders/"+id, {credentials:"same-origin"});
    if (!response.ok) return false; const data=await response.json(); return data.task?.status==="completed";
  }, {id: fixture.sample_procedure_order_id});
  const billingPage = await browser.newPage({ locale: "id-ID", timezoneId: "Asia/Jakarta", viewport: { width: 1440, height: 950 } });
  billingPage.setDefaultTimeout(25000); billingPage.on("pageerror", e => errors.push(e.message));
  await billingPage.goto(origin.origin + "/login");
  await billingPage.getByLabel("Email staf", { exact:true }).fill(fixture.maker_email);
  await billingPage.getByLabel("Kata sandi", { exact:true }).fill(fixture.password);
  await billingPage.locator('input[name="mfa_code"]').fill(totp(fixture.maker_totp_secret));
  await Promise.all([billingPage.waitForURL(/\/workspace$/), billingPage.getByRole("button", {name:"Masuk ke Aluraya",exact:true}).click()]);
  await billingPage.goto(origin.origin + "/billing");
  await billingPage.getByRole("button", {name:"Tindakan tertunda",exact:true}).click();
  await billingPage.getByRole("button",{name:"Lengkapi biaya",exact:true}).first().click();
  const billingDialog = billingPage.getByRole("dialog",{name:"Lengkapi biaya tindakan"});
  await visible(billingDialog);
  const tariffSelect=billingDialog.getByLabel("Tarif tindakan");
  await tariffSelect.locator("option").filter({hasText:"SYN_T07_PROC_PRICE"}).waitFor({state:"attached"});
  const tariffId=await tariffSelect.locator("option").filter({hasText:"SYN_T07_PROC_PRICE"}).getAttribute("value");
  assert.ok(tariffId);await tariffSelect.selectOption(tariffId);
  await billingDialog.locator('input[type="checkbox"]').check();
  const charge=billingPage.waitForResponse(r=>r.url().includes("/revenue/billing/procedures/"+result.item.id+"/charge")&&r.request().method()==="POST");
  await billingDialog.getByRole("button",{name:"Catat biaya",exact:true}).click();
  const chargeResponse=await charge;assert.equal(chargeResponse.status(),201);
  const receipt=await chargeResponse.json();assert.ok(receipt.item.charge_id);
  await billingDialog.waitFor({state:"hidden"});
  await billingPage.screenshot({path:path.join(root,"work/procedure-billing.png"),fullPage:true});
  await billingPage.close();
  assert.deepEqual(errors, []);
  console.log("PASS form klinis mencatat tindakan tanpa tarif, lalu Billing mencatat charge dari bukti yang sama");
  await writeFile(path.join(root, "work/t07-ui-done"), fixture.database + "\n", { mode: 0o600 });
} finally { await browser.close(); }
