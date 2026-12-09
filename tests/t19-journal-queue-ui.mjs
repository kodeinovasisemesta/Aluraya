#!/usr/bin/env node
// Runs only against the isolated synthetic Finance fixture.
import assert from "node:assert/strict";
import { createHmac } from "node:crypto";
import { readFile, writeFile } from "node:fs/promises";
import path from "node:path";
import { fileURLToPath } from "node:url";
const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const fixture = JSON.parse(await readFile(path.join(root, "work/t19-journal-queue-ui-fixture.json"), "utf8"));
const origin = new URL(fixture.origin); assert.equal(origin.protocol, "http:"); assert.ok(["127.0.0.1", "localhost"].includes(origin.hostname));
assert.ok(process.env.PLAYWRIGHT_MODULE_URL?.startsWith("file://"));
const { chromium } = await import(process.env.PLAYWRIGHT_MODULE_URL);
function totp(secret) { let bits = 0, n = 0; const bytes = [], alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567"; for (const c of secret.replace(/=+$/, "")) { n = (n << 5) | alphabet.indexOf(c); bits += 5; if (bits >= 8) { bytes.push((n >>> (bits - 8)) & 255); bits -= 8; } } const counter = Buffer.alloc(8); counter.writeBigUInt64BE(BigInt(Math.floor(Date.now()/30000))); const d = createHmac("sha1", Buffer.from(bytes)).update(counter).digest(), offset = d.at(-1) & 15; return ((d.readUInt32BE(offset) & 0x7fffffff) % 1000000).toString().padStart(6,"0"); }
const browser = await chromium.launch({ headless: true, ...(process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE ? { executablePath: process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE } : {}) });
const context = await browser.newContext({ locale: "id-ID", timezoneId: "Asia/Jakarta", viewport: { width: 1440, height: 1000 } });
const page = await context.newPage(); page.setDefaultTimeout(20000); let step = "login", completed = false;
try {
  await page.goto(origin.origin + "/login"); await page.getByLabel("Email staf", { exact: true }).fill(fixture.email); await page.getByLabel("Kata sandi", { exact: true }).fill(fixture.password); await page.locator('input[name="mfa_code"]').fill(totp(fixture.totp_secret)); await Promise.all([page.waitForURL(/\/workspace$/), page.getByRole("button", { name: "Masuk ke Aluraya", exact: true }).click()]);
  step = "overview"; await page.goto(origin.origin + "/revenue/accounting");
  const [overviewResponse] = await Promise.all([page.waitForResponse(r => r.url().includes("/finance/source-journal-queue?") && r.status() === 200), page.getByRole("button", { name: "Rekonsiliasi jurnal", exact: true }).click()]);
  const overview = (await overviewResponse.json()).item; assert.ok(overview.checked_at); assert.ok(overview.counts.none > 0); assert.ok(overview.counts.draft > 0); assert.ok(overview.counts.submitted > 0);
  await page.getByText("Jumlah mencakup seluruh jenis sumber", { exact: false }).waitFor(); assert.equal(await page.getByText("Ini bukan saldo, bukti posting, atau laporan GL / ERP.", { exact: false }).count(), 1);
  step = "pagination"; assert.ok(overview.has_more); const [secondResponse] = await Promise.all([page.waitForResponse(r => r.url().includes("/finance/source-journal-queue?") && r.url().includes("offset=20") && r.status() === 200), page.getByRole("button", { name: "Berikutnya", exact: true }).click()]); assert.equal((await secondResponse.json()).item.offset, 20); await page.getByText("Halaman 2", { exact: true }).waitFor(); await page.getByRole("button", { name: "Sebelumnya", exact: true }).click(); await page.getByText("Halaman 1", { exact: true }).waitFor();
  step = "filter"; const [filteredResponse] = await Promise.all([page.waitForResponse(r => r.url().includes("/finance/source-journal-queue?") && r.url().includes("status=none") && r.status() === 200), page.getByLabel("Status jurnal").selectOption("none")]);
  const filtered = (await filteredResponse.json()).item; assert.deepEqual(filtered.counts, overview.counts); assert.ok(filtered.items.every(row => row.journal === null));
  await page.getByText("Belum ada jurnal aktif", { exact: false }).first().waitFor();
  step = "open source"; const freeRow = page.getByRole("row").filter({ has: page.getByRole("button", { name: "Buka sumber", exact: true }) }).first(); assert.equal(await freeRow.getByRole("button", { name: "Buka jurnal", exact: true }).count(), 0); await freeRow.getByRole("button", { name: "Buka sumber", exact: true }).click(); await page.getByText("Belum ada jurnal aktif untuk sumber ini.", { exact: true }).waitFor(); await page.getByRole("button", { name: "Rekonsiliasi jurnal", exact: true }).click();
  step = "journal navigation"; await page.getByLabel("Status jurnal").selectOption("draft"); await page.getByText("Diperiksa", { exact: false }).first().waitFor();
  let draftRow = page.getByRole("row").filter({ hasText: fixture.draft_id.slice(0,8) });
  await draftRow.getByRole("button", { name: "Buka sumber", exact: true }).click(); await page.getByRole("heading", { name: "Rincian intent charge", exact: true }).waitFor(); await page.getByText("Jurnal aktif", { exact: false }).waitFor();
  await page.getByRole("button", { name: "Rekonsiliasi jurnal", exact: true }).click(); await page.getByLabel("Status jurnal").selectOption("draft");
  draftRow = page.getByRole("row").filter({ hasText: fixture.draft_id.slice(0,8) });
  await draftRow.getByRole("button", { name: "Buka jurnal", exact: true }).click(); await page.getByRole("heading", { name: "Rincian jurnal draft", exact: true }).waitFor(); await page.getByRole("button", { name: "Kembali ke sumber intent", exact: true }).click(); await page.getByText("Jurnal aktif", { exact: false }).waitFor();
  step = "mobile"; await page.setViewportSize({ width: 390, height: 844 }); await page.getByRole("button", { name: "Rekonsiliasi jurnal", exact: true }).click(); await page.getByText("Jumlah mencakup seluruh jenis sumber", { exact: false }).waitFor();
  console.log("PASS: overview, filtering, exact source/journal navigation, and narrow viewport."); completed = true;
} catch (error) { const secrets = [fixture.email, fixture.password, fixture.totp_secret]; const message = secrets.reduce((v,s)=>s ? v.split(s).join("[redacted]") : v, String(error?.message ?? error)); console.error("FAILED UI step:", step, message); process.exitCode = 1; }
finally { await context.close(); await browser.close(); if (completed) await writeFile(path.join(root,"work/t19-journal-queue-ui-done"), "done\n", { mode: 0o600 }); }
