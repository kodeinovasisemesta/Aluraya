#!/usr/bin/env node
// Uses only a disposable fixture; never log credentials or patient information.
import assert from "node:assert/strict";
import { createHmac } from "node:crypto";
import { readFile, writeFile } from "node:fs/promises";
import path from "node:path";
import { fileURLToPath } from "node:url";
const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const fixture = JSON.parse(await readFile(path.join(root, "work/t19-cash-coverage-ui-fixture.json"), "utf8"));
const origin = new URL(fixture.origin); assert.equal(origin.protocol, "http:"); assert.ok(["localhost", "127.0.0.1"].includes(origin.hostname));
assert.ok(process.env.PLAYWRIGHT_MODULE_URL?.startsWith("file://"));
const { chromium } = await import(process.env.PLAYWRIGHT_MODULE_URL);
const browser = await chromium.launch({ headless: true, ...(process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE ? { executablePath: process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE } : {}) });
const context = await browser.newContext({ locale: "id-ID", timezoneId: "Asia/Jakarta", viewport: { width: 1440, height: 1000 } });
const page = await context.newPage(); page.setDefaultTimeout(20000);
let step = "login", success = false;
function totp(secret) { let bits = 0, n = 0; const bytes = [], alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567"; for (const c of secret.replace(/=+$/, "")) { const digit = alphabet.indexOf(c); assert.ok(digit >= 0); n = (n << 5) | digit; bits += 5; if (bits >= 8) { bytes.push((n >>> (bits - 8)) & 255); bits -= 8; } } const counter = Buffer.alloc(8); counter.writeBigUInt64BE(BigInt(Math.floor(Date.now() / 30000))); const digest = createHmac("sha1", Buffer.from(bytes)).update(counter).digest(), offset = digest.at(-1) & 15; return ((digest.readUInt32BE(offset) & 0x7fffffff) % 1000000).toString().padStart(6, "0"); }
try {
  await page.goto(origin.origin + "/login");
  await page.getByLabel("Email staf", { exact: true }).fill(fixture.email); await page.getByLabel("Kata sandi", { exact: true }).fill(fixture.password); await page.locator('input[name="mfa_code"]').fill(totp(fixture.totp_secret));
  await Promise.all([page.waitForURL(url => url.pathname !== "/login"), page.getByRole("button", { name: "Masuk ke Aluraya" }).click()]);
  const account = await page.evaluate(async id => { const r = await fetch(`/api/backend/finance/cash-bank-accounts/${id}`); if (!r.ok) throw Error(`Account status ${r.status}`); return (await r.json()).item; }, fixture.account_id);
  await page.goto(origin.origin + "/revenue/cash-bank"); await page.getByLabel("Cari kode atau nama").fill(account.code); await page.getByRole("button", { name: "Cari", exact: true }).click();
  await page.getByRole("row").filter({ hasText: account.code }).getByRole("button", { name: "Lihat rincian", exact: true }).click();
  const panel = page.getByRole("heading", { name: "Pemeriksaan sumber kas", exact: true }).locator("xpath=..");
  await panel.getByText("Seluruh sumber dalam cakupan saat diperiksa:", { exact: false }).waitFor();
  const data = await page.evaluate(async id => { const r = await fetch(`/api/backend/finance/cash-bank-accounts/${id}/coverage?limit=20&offset=0`); if (!r.ok) throw Error(`Coverage status ${r.status}`); return r.json(); }, fixture.account_id);
  assert.ok(data.cutoff); assert.ok(data.summary.total > 0); assert.ok((await panel.innerText()).includes(`saat diperiksa: ${data.summary.total}`));
  step = "filters and relation"; await panel.getByLabel("Filter status sumber kas").selectOption("unlinked"); await panel.getByText("Memeriksa sumber kas…").waitFor({state:"hidden"});
  const statusRows = await panel.locator("tbody tr").allInnerTexts(); assert.ok(statusRows.every(row => row.includes("Belum ditautkan"))); assert.ok((await panel.innerText()).includes(`saat diperiksa: ${data.summary.total}`), "summary remains across filters");
  await panel.getByLabel("Filter waktu terhadap cutoff").selectOption("before"); await panel.getByText("Memeriksa sumber kas…").waitFor({state:"hidden"});
  const beforeRows = await panel.locator("tbody tr").allInnerTexts(); assert.ok(beforeRows.every(row => row.includes("Sebelum cutoff")));
  step = "network failure and recovery"; await page.route("**/api/backend/finance/cash-bank-accounts/*/coverage?**", route => route.fulfill({status:503, contentType:"application/json", body:JSON.stringify({error:"Simulated failure"})}));
  await panel.getByRole("button", { name: "Perbarui pemeriksaan" }).click(); await panel.getByText(/Simulated failure|tidak dapat|kesalahan|error|gagal/i).first().waitFor(); assert.equal(await panel.locator("tbody tr").count(), 0);
  await page.unroute("**/api/backend/finance/cash-bank-accounts/*/coverage?**"); await panel.getByRole("button", { name: "Perbarui pemeriksaan" }).click(); await panel.getByText("Seluruh sumber dalam cakupan saat diperiksa:", { exact:false }).waitFor();
  step = "mobile"; await page.setViewportSize({ width:390, height:844 }); assert.equal(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth), true);
  console.log("PASS: coverage counts, cutoff filters, source statuses, failure recovery and mobile"); success = true;
} catch (error) { const secrets = [fixture.password, fixture.email, fixture.reviewer_email, fixture.totp_secret, fixture.reviewer_totp_secret].filter(Boolean); console.error("FAILED UI step:", step, secrets.reduce((m, s) => m.split(s).join("[redacted]"), String(error?.message ?? error))); process.exitCode = 1; }
finally { await context.close(); await browser.close(); if (success) await writeFile(path.join(root,"work/t19-cash-coverage-ui-done"), "ok\n", {mode:0o600}); }
