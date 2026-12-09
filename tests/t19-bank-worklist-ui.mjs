#!/usr/bin/env node
// Uses only an isolated fixture. Never print fixture credentials.
import assert from "node:assert/strict";
import { createHmac } from "node:crypto";
import { readFile, writeFile } from "node:fs/promises";
import path from "node:path";
import { fileURLToPath } from "node:url";
const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const fixture = JSON.parse(await readFile(path.join(root, "work/t19-bank-worklist-ui-fixture.json"), "utf8"));
const origin = new URL(fixture.origin); assert.equal(origin.protocol, "http:"); assert.ok(["127.0.0.1", "localhost"].includes(origin.hostname));
assert.ok(process.env.PLAYWRIGHT_MODULE_URL?.startsWith("file://"));
const { chromium } = await import(process.env.PLAYWRIGHT_MODULE_URL);
const browser = await chromium.launch({ headless: true, ...(process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE ? { executablePath: process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE } : {}) });
let step = "start", success = false; const context = await browser.newContext({ locale: "id-ID", timezoneId: "Asia/Jakarta", viewport: { width: 1440, height: 1000 } });
function totp(secret) { let bits = 0, n = 0; const bytes = [], alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567"; for (const c of secret.replace(/=+$/, "")) { const digit = alphabet.indexOf(c); assert.ok(digit >= 0); n = (n << 5) | digit; bits += 5; if (bits >= 8) { bytes.push((n >>> (bits - 8)) & 255); bits -= 8; } } const counter = Buffer.alloc(8); counter.writeBigUInt64BE(BigInt(Math.floor(Date.now() / 30000))); const digest = createHmac("sha1", Buffer.from(bytes)).update(counter).digest(), offset = digest.at(-1) & 15; return ((digest.readUInt32BE(offset) & 0x7fffffff) % 1000000).toString().padStart(6, "0"); }
try {
  const page = await context.newPage(); page.setDefaultTimeout(25000); step = "login"; await page.goto(origin.origin + "/login");
  await page.getByLabel("Email staf", { exact: true }).fill(fixture.email); await page.getByLabel("Kata sandi", { exact: true }).fill(fixture.password); await page.locator('input[name="mfa_code"]').fill(totp(fixture.totp_secret));
  await Promise.all([page.waitForURL(url => url.pathname !== "/login"), page.getByRole("button", { name: "Masuk ke Aluraya" }).click()]);
  step = "open bank"; await page.goto(origin.origin + "/revenue/cash-bank"); await page.getByLabel("Cari kode atau nama").fill(fixture.account_code); await page.getByRole("button", { name: "Cari", exact: true }).click(); await page.getByRole("row").filter({ hasText: fixture.account_code }).getByRole("button", { name: "Lihat rincian", exact: true }).click();
  const panel = page.getByRole("heading", { name: "Antrean pemeriksaan rekening", exact: true }).locator("xpath=..");
  step = "summary and scope"; await panel.getByText("Jumlah mencakup seluruh status", { exact: false }).waitFor(); assert.ok((await panel.textContent()).includes("bukan verifikasi langsung bank")); assert.ok((await panel.textContent()).includes("Bukti belum dicocokkan · disetujui internal")); assert.ok((await panel.textContent()).includes("Sumber tidak cocok atau tidak tersedia"));
  step = "filter unmatched approved"; await panel.getByLabel("Filter antrean rekening").selectOption("statement_unmatched_approved"); await panel.getByRole("cell", { name: "Bukti belum dicocokkan · disetujui internal", exact: true }).first().waitFor();
  step = "jump to evidence"; await panel.getByRole("button", { name: "Buka panel bukti" }).first().click(); assert.equal(await page.locator("#bank-statement-panel").count(), 1);
  step = "filter unmatched binding"; await panel.getByLabel("Filter antrean rekening").selectOption("binding_unmatched"); await panel.getByRole("cell", { name: "Transaksi belum punya bukti mutasi", exact: true }).first().waitFor();
  step = "empty anomaly filter"; await panel.getByLabel("Filter antrean rekening").selectOption("source_inconsistent"); await panel.getByText("Tidak ada item untuk filter", { exact: false }).waitFor();
  step = "failed request and recovery"; await page.route("**/reconciliation-worklist?**", route => route.fulfill({ status: 503, contentType: "application/json", body: JSON.stringify({ message: "Gangguan sementara" }) })); await panel.getByRole("button", { name: "Perbarui antrean" }).click(); await panel.getByText(/Gangguan sementara|tidak tersedia|gagal/i).first().waitFor(); await page.unroute("**/reconciliation-worklist?**"); await panel.getByRole("button", { name: "Perbarui antrean" }).click(); await panel.getByText("Tidak ada item untuk filter", { exact: false }).waitFor();
  step = "mobile"; await page.setViewportSize({ width: 390, height: 844 }); assert.equal(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth), true, "mobile page has no horizontal overflow");
  console.log("PASS: worklist counts, filters, follow-up panel, error recovery and mobile"); success = true;
} catch (error) { const secrets = [fixture.password, fixture.email, fixture.totp_secret].filter(Boolean); console.error("FAILED UI step:", step, secrets.reduce((m, s) => m.split(s).join("[redacted]"), String(error?.message ?? error))); process.exitCode = 1; }
finally { await context.close(); await browser.close(); if (success) await writeFile(path.join(root, "work/t19-bank-worklist-ui-done"), "ok\n", { mode: 0o600 }); }
