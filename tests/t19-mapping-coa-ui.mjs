#!/usr/bin/env node
// Read-only browser review against the isolated --ui-review fixture. Secrets stay in memory.
import assert from "node:assert/strict";
import { createHmac } from "node:crypto";
import { readFile, writeFile } from "node:fs/promises";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { setTimeout as delay } from "node:timers/promises";

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const fixture = JSON.parse(await readFile(path.join(root, "work/t19_mapping_coa-ui-fixture.json"), "utf8"));
const url = new URL(fixture.origin);
assert.equal(url.protocol, "http:"); assert.ok(["127.0.0.1", "localhost"].includes(url.hostname));
assert.ok(process.env.PLAYWRIGHT_MODULE_URL?.startsWith("file://"));
const { chromium } = await import(process.env.PLAYWRIGHT_MODULE_URL);
const secrets = [fixture.email, fixture.password, fixture.totp_secret];
const safe = value => secrets.reduce((text, secret) => secret ? text.split(secret).join("[redacted]") : text, String(value));
function totp(secret) {
  const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567"; let bits = 0, buffer = 0; const bytes = [];
  for (const char of secret.replace(/=+$/, "")) { buffer = (buffer << 5) | alphabet.indexOf(char); bits += 5; if (bits >= 8) { bytes.push((buffer >>> (bits - 8)) & 255); bits -= 8; } }
  const counter = Buffer.alloc(8); counter.writeBigUInt64BE(BigInt(Math.floor(Date.now() / 30000)));
  const digest = createHmac("sha1", Buffer.from(bytes)).update(counter).digest(), offset = digest.at(-1) & 15;
  return ((digest.readUInt32BE(offset) & 0x7fffffff) % 1000000).toString().padStart(6, "0");
}

const browser = await chromium.launch({ headless: true }); let completed = false;
try {
  const context = await browser.newContext({ locale: "id-ID", timezoneId: "Asia/Jakarta", viewport: { width: 1440, height: 1000 } });
  const page = await context.newPage(); page.setDefaultTimeout(25000);
  await delay(30500 - Date.now() % 30000);
  await page.goto(url.origin + "/login");
  await page.getByLabel("Email staf", { exact: true }).fill(fixture.email);
  await page.getByLabel("Kata sandi", { exact: true }).fill(fixture.password);
  await page.locator('input[name="mfa_code"]').fill(totp(fixture.totp_secret));
  await Promise.all([page.waitForURL(/\/workspace$/), page.getByRole("button", { name: "Masuk ke Aluraya", exact: true }).click()]);

  await page.goto(url.origin + "/revenue/accounting");
  const arRow = page.getByRole("row").filter({ hasText: fixture.ar_mapping_code });
  await arRow.getByRole("button", { name: "Detail / review", exact: true }).click();
  await page.getByRole("button", { name: "Periksa COA", exact: true }).click();
  await page.getByText("Kode belum ditemukan di COA", { exact: true }).waitFor();
  assert.ok(await page.getByText("Akun aktif", { exact: true }).count() > 0);
  console.log("PASS: AR review shows current active and missing accounts from the selected mapping.");

  await page.getByRole("button", { name: "Tutup pemeriksaan", exact: true }).click();
  let release; const blocked = new Promise(resolve => { release = resolve; });
  let intercepted; const received = new Promise(resolve => { intercepted = resolve; });
  const arPattern = "**/api/backend/finance/mappings/" + fixture.ar_mapping_id + "/coa-review";
  const waitRoute = async route => { intercepted(); await blocked; await route.continue(); };
  await page.route(arPattern, waitRoute);
  await page.getByRole("button", { name: "Periksa COA", exact: true }).click();
  await received;
  await page.getByText("Memeriksa akun pada COA…", { exact: true }).waitFor();
  assert.equal(await page.getByText("Kode belum ditemukan di COA", { exact: true }).count(), 0, "Old results must remain hidden while reopening.");
  release(); await page.getByText("Kode belum ditemukan di COA", { exact: true }).waitFor();
  await page.unroute(arPattern, waitRoute);
  console.log("PASS: reopening with a delayed response never presents cached results as current.");

  const staleRoute = async route => {
    const response = await route.fetch(); const body = await response.json(); body.mapping.version += 1;
    await route.fulfill({ response, json: body });
  };
  await page.route(arPattern, staleRoute);
  await page.getByRole("button", { name: "Perbarui pemeriksaan", exact: true }).click();
  await page.getByText("Versi mapping berubah sejak dibuka. Tutup rincian mapping dan buka kembali sebelum memeriksa COA.", { exact: true }).waitFor();
  assert.equal(await page.getByText("Kode belum ditemukan di COA", { exact: true }).count(), 0, "Stale mapping review must not display account results.");
  await page.unroute(arPattern, staleRoute);
  console.log("PASS: a changed mapping version hides review details until the operator reopens it.");

  await page.goto(url.origin + "/billing");
  await page.getByRole("button", { name: "Finance", exact: true }).click();
  const cashCard = page.locator("div").filter({ hasText: fixture.cash_mapping_code }).filter({ has: page.getByRole("button", { name: "Telaah mapping kas", exact: true }) }).last();
  await cashCard.getByRole("button", { name: "Telaah mapping kas", exact: true }).click();
  await page.getByRole("button", { name: "Periksa COA", exact: true }).click();
  await page.getByText("Akun masih draft", { exact: true }).waitFor();
  await page.getByText("Akun dinonaktifkan", { exact: true }).waitFor();
  await page.getByText("Kode belum ditemukan di COA", { exact: true }).waitFor();
  await page.setViewportSize({ width: 390, height: 844 });
  assert.equal(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth + 1), true, "No document horizontal overflow on mobile.");
  console.log("PASS: cash review distinguishes draft, retired and missing accounts and fits mobile.");
  completed = true; await context.close();
} catch (error) { console.error(safe(error?.stack ?? error)); process.exitCode = 1; }
finally { await browser.close(); if (completed) await writeFile(path.join(root, "work/t19_mapping_coa-ui-done"), fixture.database + "\n", { mode: 0o600 }); }
