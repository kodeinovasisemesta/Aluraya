#!/usr/bin/env node
// Browser review runs only against the isolated synthetic fixture.
import assert from "node:assert/strict";
import { createHmac } from "node:crypto";
import { readFile, writeFile } from "node:fs/promises";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { setTimeout as delay } from "node:timers/promises";
const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const fixture = JSON.parse(await readFile(path.join(root, "work/t19_withdraw-ui-fixture.json"), "utf8"));
const url = new URL(fixture.origin);
assert.equal(url.protocol, "http:"); assert.ok(["127.0.0.1", "localhost"].includes(url.hostname));
assert.ok(process.env.PLAYWRIGHT_MODULE_URL?.startsWith("file://"));
const { chromium } = await import(process.env.PLAYWRIGHT_MODULE_URL);
const secrets = [fixture.email, fixture.password, fixture.totp_secret, fixture.reviewer_email, fixture.reviewer_totp_secret];
const safe = value => secrets.reduce((text, secret) => secret ? text.split(secret).join("[redacted]") : text, String(value));
function totp(secret) {
  const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567"; let bits = 0, n = 0, bytes = [];
  for (const c of secret.replace(/=+$/, "")) { n = (n << 5) | alphabet.indexOf(c); bits += 5; if (bits >= 8) { bytes.push((n >>> (bits - 8)) & 255); bits -= 8; } }
  const counter = Buffer.alloc(8); counter.writeBigUInt64BE(BigInt(Math.floor(Date.now() / 30000)));
  const d = createHmac("sha1", Buffer.from(bytes)).update(counter).digest(), offset = d.at(-1) & 15;
  return ((d.readUInt32BE(offset) & 0x7fffffff) % 1000000).toString().padStart(6, "0");
}
const browser = await chromium.launch({ headless: true }), contexts = [];
let step = "", completed = false;
async function login(email, secret) {
  const context = await browser.newContext({ locale: "id-ID", timezoneId: "Asia/Jakarta", viewport: { width: 1440, height: 1000 } }); contexts.push(context);
  const page = await context.newPage(); page.setDefaultTimeout(20000);
  await page.goto(url.origin + "/login"); await page.getByLabel("Email staf", { exact: true }).fill(email);
  await page.getByLabel("Kata sandi", { exact: true }).fill(fixture.password);
  await page.locator('input[name="mfa_code"]').fill(totp(secret));
  await Promise.all([page.waitForURL(/\/workspace$/), page.getByRole("button", { name: "Masuk ke Aluraya", exact: true }).click()]); return page;
}
async function enter(page) {
  await page.goto(url.origin + "/revenue/accounting");
  await page.getByRole("button", { name: "Jurnal draft", exact: true }).click();
  await page.getByRole("heading", { name: "Jurnal draft dari intent Finance", exact: true }).waitFor();
}
const form = (page, button) => page.locator("form").filter({ has: page.getByRole("button", { name: button, exact: true }) });
async function post(page, name, path) {
  const f = form(page, name); const [response] = await Promise.all([page.waitForResponse(r => r.request().method() === "POST" && r.url().includes(path)), f.getByRole("button", { name, exact: true }).click()]);
  assert.ok([200, 201].includes(response.status()), step + " HTTP " + response.status()); return response.json();
}
async function findJournal(page, id) {
  await enter(page); const list = page.getByRole("heading", { name: "Jurnal draft dari intent Finance", exact: true }).locator("..");
  for (let i = 0; i < 12; i++) {
    await list.getByText("Memuat jurnal…", { exact: true }).waitFor({ state: "hidden" });
    const row = list.locator(`[data-journal-id="${id}"]`);
    if (await row.count()) { await row.getByRole("button", { name: "Lihat jurnal", exact: true }).click(); await page.getByRole("heading", { name: "Rincian jurnal draft", exact: true }).waitFor(); return; }
    const next = list.getByRole("button", { name: "Berikutnya", exact: true }); if (await next.isDisabled()) break;
    await next.click(); await list.getByText("Memuat jurnal…", { exact: true }).waitFor({ state: "hidden" });
  }
  throw new Error("Synthetic journal not found on available pages");
}
try {
  await delay(30500 - Date.now() % 30000);
  step = "login and examine approved journal";
  const page = await login(fixture.email, fixture.totp_secret);
  await findJournal(page, fixture.journal_withdraw_approved_id);
  let resp = await Promise.all([page.waitForResponse(r => r.url().endsWith("/precheck")), page.getByRole("button", { name: "Periksa kondisi saat ini", exact: true }).click()]);
  assert.equal(resp[0].status(), 200); let body = (await resp[0].json()).item;
  assert.equal(body.journal_id, fixture.journal_withdraw_approved_id);
  assert.equal(body.eligible_for_preparation, true);
  await page.getByText("Pemeriksaan awal lulus", { exact: true }).waitFor();
  assert.ok(await page.getByText("Kondisi dapat berubah setelah pemeriksaan.", { exact: false }).count());
  step = "inspect pending withdrawal and failed checks";
  await findJournal(page, fixture.journal_withdraw_pending_id);
  assert.equal(await page.getByText("Pemeriksaan awal lulus", { exact: true }).count(), 0);
  resp = await Promise.all([page.waitForResponse(r => r.url().endsWith("/precheck")), page.getByRole("button", { name: "Periksa kondisi saat ini", exact: true }).click()]);
  assert.equal(resp[0].status(), 200); body = (await resp[0].json()).item;
  assert.equal(body.eligible_for_preparation, false);
  await page.getByText("Pemeriksaan awal perlu ditindaklanjuti", { exact: true }).waitFor();
  assert.ok(await page.getByText("Perlu tindak lanjut", { exact: false }).count());
  step = "stale version blocks results";
  await page.route("**/precheck", async route => { const reply = await route.fetch(); const result = await reply.json(); result.item.journal_version++; await route.fulfill({ response: reply, json: result }); });
  await page.getByRole("button", { name: "Periksa kondisi saat ini", exact: true }).click();
  await page.getByText("Versi jurnal berubah saat pemeriksaan. Muat ulang jurnal dan periksa kembali.", { exact: true }).waitFor();
  assert.equal(await page.getByText("Pemeriksaan awal perlu ditindaklanjuti", { exact: true }).count(), 0);
  await page.unroute("**/precheck");
  step = "late response ignored after switching journal";
  let release; const gate = new Promise(resolve => { release = resolve; }); let start; const started = new Promise(resolve => { start = resolve; });
  await page.route("**/precheck", async route => { start(); await gate; await route.fulfill({ status: 200, json: { item: body } }).catch(() => {}); });
  await page.getByRole("button", { name: "Periksa kondisi saat ini", exact: true }).click(); await started;
  await findJournal(page, fixture.journal_withdraw_approved_id);
  release(); await delay(300);
  assert.equal(await page.getByText("Pemeriksaan awal perlu ditindaklanjuti", { exact: true }).count(), 0);
  assert.equal(await page.getByText("Pemeriksaan awal lulus", { exact: true }).count(), 0);
  await page.unroute("**/precheck");
  step = "mobile";
  await page.getByRole("button", { name: "Periksa kondisi saat ini", exact: true }).click();
  await page.getByText("Pemeriksaan awal lulus", { exact: true }).waitFor();
  await page.setViewportSize({ width: 390, height: 844 });
  const size = await page.evaluate(() => ({ width: document.documentElement.scrollWidth, view: document.documentElement.clientWidth }));
  assert.ok(size.width <= size.view + 1, "No page overflow on mobile");
  console.log("PASS: browser checks passed and failed results, stale version, late response, and mobile390."); completed = true;
} catch (error) { console.error("FAILED UI step:", step, safe(error instanceof Error ? error.message : "unknown")); process.exitCode = 1; }
finally { await Promise.all(contexts.map(c => c.close())); await browser.close(); if (completed) await writeFile(path.join(root, "work/t19_withdraw-ui-done"), fixture.database + "\n", { mode: 0o600 }); }
