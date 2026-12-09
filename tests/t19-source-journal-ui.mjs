#!/usr/bin/env node
// Runs only against the isolated synthetic finance fixture.
import assert from "node:assert/strict";
import { createHmac } from "node:crypto";
import { readFile, writeFile } from "node:fs/promises";
import path from "node:path";
import { fileURLToPath } from "node:url";
const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const fixture = JSON.parse(await readFile(path.join(root, "work/t19-journal-link-ui-fixture.json"), "utf8"));
const origin = new URL(fixture.origin); assert.equal(origin.protocol, "http:"); assert.ok(["127.0.0.1", "localhost"].includes(origin.hostname));
assert.ok(process.env.PLAYWRIGHT_MODULE_URL?.startsWith("file://"));
const { chromium } = await import(process.env.PLAYWRIGHT_MODULE_URL);
function totp(secret) { let bits = 0, n = 0; const bytes = [], alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567"; for (const c of secret.replace(/=+$/, "")) { n = (n << 5) | alphabet.indexOf(c); bits += 5; if (bits >= 8) { bytes.push((n >>> (bits - 8)) & 255); bits -= 8; } } const counter = Buffer.alloc(8); counter.writeBigUInt64BE(BigInt(Math.floor(Date.now()/30000))); const d = createHmac("sha1", Buffer.from(bytes)).update(counter).digest(), offset = d.at(-1) & 15; return ((d.readUInt32BE(offset) & 0x7fffffff) % 1000000).toString().padStart(6,"0"); }
const browser = await chromium.launch({ headless: true, ...(process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE ? { executablePath: process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE } : {}) }), context = await browser.newContext({ locale: "id-ID", timezoneId: "Asia/Jakarta", viewport: { width: 1440, height: 1000 } }), page = await context.newPage();
page.setDefaultTimeout(20000); let step = "login", completed = false;
try {
  await page.goto(origin.origin + "/login"); await page.getByLabel("Email staf", { exact: true }).fill(fixture.email); await page.getByLabel("Kata sandi", { exact: true }).fill(fixture.password); await page.locator('input[name="mfa_code"]').fill(totp(fixture.totp_secret)); await Promise.all([page.waitForURL(/\/workspace$/), page.getByRole("button", { name: "Masuk ke Aluraya", exact: true }).click()]);
  async function openSource(kind, id, journal) { await page.goto(`${origin.origin}/revenue/accounting?source_kind=${kind}&source_id=${id}${journal ? `&journal_id=${journal}` : ""}`); await page.getByRole("button", { name: "Kembali ke sumber intent", exact: true }).click(); }
  async function checkActive(kind, id, journal) { await openSource(kind, id, journal); await page.getByText("Jurnal aktif", { exact: false }).waitFor(); const requests = []; page.on("request", req => { if (req.url().includes(`/finance/sources/${kind}/${id}/journal`)) requests.push(req); }); await page.getByRole("button", { name: "Buka jurnal", exact: true }).click(); await page.getByRole("heading", { name: "Rincian jurnal draft", exact: true }).waitFor(); assert.ok(requests.length > 0, "status checked again before opening"); assert.equal(await page.locator('form').filter({ hasText: "Pilih sumber Finance" }).count(), 0, "opening journal does not open create form"); }
  step = "active intent"; await checkActive("intent", fixture.intent_active_id, fixture.journal_active_id);
  step = "active settlement"; await checkActive("settlement", fixture.settlement_active_id, fixture.settlement_journal_id);
  step = "free source and changed state"; await openSource("intent", fixture.intent_free_id); await page.getByText("Belum ada jurnal aktif untuk sumber ini.", { exact: true }).waitFor();
  await page.route(`**/finance/sources/intent/${fixture.intent_free_id}/journal`, async route => { const response = await route.fetch(); const body = await response.json(); body.item.active_journal = { id: fixture.journal_active_id, status: "draft", version: 1, accounting_date: fixture.accounting_date, period_id: fixture.period_id }; await route.fulfill({ response, json: body }); });
  await page.getByRole("button", { name: "Siapkan draft jurnal", exact: true }).click(); await page.getByText("Status jurnal berubah. Periksa hasil terbaru sebelum melanjutkan.", { exact: true }).waitFor(); assert.equal(await page.getByRole("heading", { name: "Jurnal draft dari intent Finance", exact: true }).count(), 0);
  await page.unrouteAll(); await page.getByRole("button", { name: "Perbarui status jurnal", exact: true }).click(); await page.getByText("Belum ada jurnal aktif untuk sumber ini.", { exact: true }).waitFor(); await page.getByRole("button", { name: "Siapkan draft jurnal", exact: true }).click(); await page.getByRole("heading", { name: "Jurnal draft dari intent Finance", exact: true }).waitFor();
  step = "wrong source journal"; await page.goto(`${origin.origin}/revenue/accounting?source_kind=intent&source_id=${fixture.intent_free_id}&journal_id=${fixture.journal_active_id}`); await page.getByText("Jurnal tidak cocok dengan sumber yang dipilih. Kembali ke sumber dan periksa ulang.", { exact: true }).waitFor(); assert.equal(await page.getByRole("heading", { name: "Rincian jurnal draft", exact: true }).count(), 0);
  step = "billing standalone"; await page.goto(origin.origin + "/billing"); await page.getByRole("button", { name: "Finance", exact: true }).click();
  const [settlements] = await Promise.all([page.waitForResponse(r => r.request().method() === "GET" && /\/finance\/settlements\?/.test(r.url())), page.getByRole("button", { name: "Intent Finance", exact: true }).click()]);
  const list = await settlements.json(); const index = list.items.findIndex(item => item.id === fixture.settlement_active_id); assert.ok(index >= 0, "settlement fixture is present in the Billing worklist");
  await page.getByRole("button", { name: "Periksa baris intent", exact: true }).nth(index).click(); await page.getByText("Jurnal aktif", { exact: false }).waitFor();
  const [lookup] = await Promise.all([page.waitForResponse(r => r.request().method() === "GET" && r.url().includes(`/finance/sources/settlement/${fixture.settlement_active_id}/journal`)), page.getByRole("button", { name: "Buka jurnal", exact: true }).click()]); assert.equal(lookup.status(), 200);
  await page.waitForURL(url => url.pathname === "/revenue/accounting" && url.searchParams.get("source_id") === fixture.settlement_active_id && url.searchParams.get("journal_id") === fixture.settlement_journal_id); await page.getByRole("heading", { name: "Rincian jurnal draft", exact: true }).waitFor();
  await page.getByRole("button", { name: "Kembali ke sumber intent", exact: true }).click(); await page.getByText("Jurnal aktif", { exact: false }).waitFor();
  console.log("PASS: active intent and settlement, exact journal, return to source, stale status guard, no active draft handoff, mismatched source rejection, standalone Billing handoff."); completed = true;
} catch (error) { const secrets = [fixture.email, fixture.password, fixture.totp_secret]; const message = secrets.reduce((v,s)=>s ? v.split(s).join("[redacted]") : v, String(error?.message ?? error)); console.error("FAILED UI step:", step, message); process.exitCode = 1; }
finally { await context.close(); await browser.close(); if (completed) await writeFile(path.join(root,"work/t19-journal-link-ui-done"), "done\n", { mode: 0o600 }); }
