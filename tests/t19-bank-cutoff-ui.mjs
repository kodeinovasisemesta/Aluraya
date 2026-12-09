#!/usr/bin/env node
// Only a disposable test fixture; never print credentials.
import assert from "node:assert/strict";
import { createHmac } from "node:crypto";
import { readFile, writeFile } from "node:fs/promises";
import path from "node:path";
import { fileURLToPath } from "node:url";
const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const fixture = JSON.parse(await readFile(path.join(root, "work/t19-bank-cutoff-ui-fixture.json"), "utf8"));
const origin = new URL(fixture.origin); assert.equal(origin.protocol, "http:"); assert.ok(["127.0.0.1", "localhost"].includes(origin.hostname));
assert.ok(process.env.PLAYWRIGHT_MODULE_URL?.startsWith("file://"));
const { chromium } = await import(process.env.PLAYWRIGHT_MODULE_URL);
const browser = await chromium.launch({ headless: true, ...(process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE ? { executablePath: process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE } : {}) });
const contexts = []; let step = "start", success = false;
function totp(secret) { let bits = 0, n = 0; const bytes = [], alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567"; for (const c of secret.replace(/=+$/, "")) { const digit = alphabet.indexOf(c); assert.ok(digit >= 0); n = (n << 5) | digit; bits += 5; if (bits >= 8) { bytes.push((n >>> (bits - 8)) & 255); bits -= 8; } } const counter = Buffer.alloc(8); counter.writeBigUInt64BE(BigInt(Math.floor(Date.now() / 30000))); const digest = createHmac("sha1", Buffer.from(bytes)).update(counter).digest(), offset = digest.at(-1) & 15; return ((digest.readUInt32BE(offset) & 0x7fffffff) % 1000000).toString().padStart(6, "0"); }
async function login(email, secret) {
  const context = await browser.newContext({ locale: "id-ID", timezoneId: "Asia/Jakarta", viewport: { width: 1440, height: 1000 } }); contexts.push(context);
  const page = await context.newPage(); page.setDefaultTimeout(25000); await page.goto(origin.origin + "/login");
  await page.getByLabel("Email staf", { exact: true }).fill(email); await page.getByLabel("Kata sandi", { exact: true }).fill(fixture.password); await page.locator('input[name="mfa_code"]').fill(totp(secret));
  await Promise.all([page.waitForURL(url => url.pathname !== "/login"), page.getByRole("button", { name: "Masuk ke Aluraya" }).click()]);
  const account = await page.evaluate(async id => { const r = await fetch(`/api/backend/finance/cash-bank-accounts/${id}`); if (!r.ok) throw Error(`Account lookup: ${r.status}`); return (await r.json()).item; }, fixture.account_id);
  await page.goto(origin.origin + "/revenue/cash-bank"); await page.getByLabel("Cari kode atau nama").fill(account.code); await page.getByRole("button", { name: "Cari", exact: true }).click();
  await page.getByRole("row").filter({ hasText: account.code }).getByRole("button", { name: "Lihat rincian", exact: true }).click(); await page.getByRole("heading", { name: "Cutoff saldo awal rekening bank" }).waitFor(); return page;
}
const panel = page => page.getByRole("heading", { name: "Cutoff saldo awal rekening bank" }).locator("xpath=..");
try {
  step = "maker creates cutoff"; const maker = await login(fixture.email, fixture.totp_secret);
  const current = await maker.evaluate(async id => { const r = await fetch(`/api/backend/finance/cash-bank-accounts/${id}/cutoff`); if (!r.ok) throw Error(`Cutoff lookup: ${r.status}`); return (await r.json()).item; }, fixture.account_id);
  if (!current) {
    await maker.getByRole("button", { name: "Tetapkan cutoff", exact: true }).click();
    await maker.getByLabel(/^Jam cutoff pada/).fill("12:00:00.123456"); await maker.getByLabel("Referensi bukti cutoff").fill("Bukti cutoff sintetis untuk pengujian"); await maker.getByRole("button", { name: "Konfirmasi", exact: true }).click();
    await maker.getByText("Tindakan cutoff tersimpan.", { exact: false }).waitFor();
  }
  if (!current || current.status === "draft") {
    await maker.getByRole("button", { name: "Ajukan cutoff", exact: true }).click(); await panel(maker).locator('input[type="checkbox"]').check(); await maker.getByRole("button", { name: "Konfirmasi", exact: true }).click();
  }
  await panel(maker).getByText("Menunggu review", { exact: false }).waitFor();
  step = "reviewer approves"; const reviewer = await login(fixture.reviewer_email, fixture.reviewer_totp_secret); await reviewer.getByRole("button", { name: "Tinjau cutoff", exact: true }).click(); await panel(reviewer).locator('input[type="checkbox"]').check(); await reviewer.getByRole("button", { name: "Konfirmasi", exact: true }).click();
  await reviewer.getByText("Cutoff yang disetujui belum dapat diubah", { exact: false }).waitFor(); await reviewer.getByText("12:00:00.123456", { exact: false }).first().waitFor(); await reviewer.getByText("Cutoff disetujui:", { exact: false }).first().waitFor();
  step = "bank activity and coverage";
  const activity = reviewer.getByRole("heading", { name: "Pergerakan tertaut (belum lengkap)" }).locator("xpath=..");
  const coverage = reviewer.getByRole("heading", { name: "Pemeriksaan sumber bank" }).locator("xpath=..");
  await activity.getByText("Cutoff disetujui:", { exact: false }).waitFor();
  await activity.getByText("waktu kejadian atau konfirmasi sumber provider", { exact: false }).waitFor();
  await coverage.getByText("waktu kejadian atau konfirmasi sumber provider", { exact: false }).waitFor();
  await coverage.getByText("Cutoff disetujui:", { exact: false }).waitFor();
  assert.equal(await coverage.getByRole("columnheader", { name: "Terhadap cutoff" }).count(), 1);
  assert.equal(await activity.getByRole("columnheader", { name: "Terhadap cutoff" }).count(), 1);
  const result = await reviewer.evaluate(async id => { const r = await fetch(`/api/backend/finance/cash-bank-accounts/${id}/activity?limit=20&offset=0`); if (!r.ok) throw Error(`Activity lookup: ${r.status}`); return await r.json(); }, fixture.account_id);
  assert.ok(result.cutoff && result.items.length > 0);
  const row = result.items.find(v => v.settlement_id === fixture.settlement_id); assert.ok(row);
  const expected = row.cutoff_relation === "before" ? "Sebelum cutoff" : "Pada/setelah cutoff";
  await activity.getByText(expected, { exact: true }).first().waitFor();
  await coverage.getByLabel("Filter waktu terhadap cutoff").selectOption(row.cutoff_relation);
  await coverage.locator("tbody").getByText(expected, { exact: true }).first().waitFor();
  step = "history and mobile"; await reviewer.getByText("Riwayat cutoff", { exact: true }).waitFor(); await reviewer.setViewportSize({ width: 390, height: 844 }); assert.equal(await reviewer.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth), true, "mobile page has no horizontal overflow");
  console.log("PASS: bank cutoff creation, independent review, microsecond precision, activity, coverage and mobile"); success = true;
} catch (error) { const secrets = [fixture.password, fixture.email, fixture.reviewer_email, fixture.totp_secret, fixture.reviewer_totp_secret].filter(Boolean); console.error("FAILED UI step:", step, secrets.reduce((m, s) => m.split(s).join("[redacted]"), String(error?.message ?? error))); process.exitCode = 1; }
finally { for (const context of contexts) await context.close(); await browser.close(); if (success) await writeFile(path.join(root, "work/t19-bank-cutoff-ui-done"), "ok\n", { mode: 0o600 }); }
