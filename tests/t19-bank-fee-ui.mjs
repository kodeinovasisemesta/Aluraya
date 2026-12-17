#!/usr/bin/env node
// Runs only against a disposable synthetic fixture. Do not print credentials.
import assert from "node:assert/strict";
import { createHmac } from "node:crypto";
import { readFile, writeFile } from "node:fs/promises";
import path from "node:path";
import { fileURLToPath } from "node:url";
const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const fixture = JSON.parse(await readFile(path.join(root, "work/t19-bank-fee-ui-fixture.json"), "utf8"));
const origin = new URL(fixture.origin); assert.equal(origin.protocol, "http:"); assert.ok(["127.0.0.1", "localhost"].includes(origin.hostname));
assert.ok(process.env.PLAYWRIGHT_MODULE_URL?.startsWith("file://"));
const { chromium } = await import(process.env.PLAYWRIGHT_MODULE_URL);
const browser = await chromium.launch({ headless: true, ...(process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE ? { executablePath: process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE } : {}) });
const contexts = []; let step = "start", success = false;
function totp(secret) { let bits = 0, n = 0; const bytes = [], alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567"; for (const c of secret.replace(/=+$/, "")) { const digit = alphabet.indexOf(c); assert.ok(digit >= 0); n = (n << 5) | digit; bits += 5; if (bits >= 8) { bytes.push((n >>> (bits - 8)) & 255); bits -= 8; } } const counter = Buffer.alloc(8); counter.writeBigUInt64BE(BigInt(Math.floor(Date.now() / 30000))); const digest = createHmac("sha1", Buffer.from(bytes)).update(counter).digest(), offset = digest.at(-1) & 15; return ((digest.readUInt32BE(offset) & 0x7fffffff) % 1000000).toString().padStart(6, "0"); }
const panel = (page, name) => page.getByRole("heading", { name, exact: true }).locator("xpath=..");
async function login(email, secret) {
  const context = await browser.newContext({ locale: "id-ID", timezoneId: "Asia/Jakarta", viewport: { width: 1440, height: 1000 } }); contexts.push(context);
  const page = await context.newPage(); page.setDefaultTimeout(25000); await page.goto(origin.origin + "/login");
  await page.getByLabel("Email staf", { exact: true }).fill(email); await page.getByLabel("Kata sandi", { exact: true }).fill(fixture.password); await page.locator('input[name="mfa_code"]').fill(totp(secret));
  await Promise.all([page.waitForURL(url => url.pathname !== "/login"), page.getByRole("button", { name: "Masuk ke Aluraya" }).click()]);
  await page.goto(origin.origin + "/revenue/cash-bank"); await page.getByLabel("Cari kode atau nama").fill(fixture.account_code); await page.getByRole("button", { name: "Cari", exact: true }).click();
  await page.getByRole("row").filter({ hasText: fixture.account_code }).getByRole("button", { name: "Lihat rincian", exact: true }).click();
  const lines = panel(page, "Bukti mutasi rekening koran"); await lines.getByRole("row").filter({ hasText: fixture.statement_reference }).getByRole("button", { name: "Lihat bukti", exact: true }).click();
  await page.getByRole("heading", { name: "Pencocokan beberapa transaksi", exact: true }).waitFor(); return page;
}
try {
  step = "maker selects sources"; const maker = await login(fixture.email, fixture.totp_secret);
  const available = await maker.evaluate(async ({id, ids}) => { const res = await fetch(`/api/backend/finance/cash-bank-accounts/${id}/receipts?limit=100&offset=0`); if (!res.ok) throw Error(`Receipt list: ${res.status}`); const rows = (await res.json()).items; return ids.map(binding => rows.find(row => row.binding_id === binding)); }, { id: fixture.account_id, ids: fixture.receipt_binding_ids });
  assert.ok(available.length >= 2 && available.every(Boolean));
  const groups = panel(maker, "Pencocokan beberapa transaksi"); await groups.getByRole("button", { name: "Buat grup pencocokan", exact: true }).click();
  const groupForm = groups.locator("form"); await groupForm.getByText("Pilih sumber untuk grup", { exact: true }).waitFor();
  await groupForm.getByText("Memuat sumber…").waitFor({ state: "hidden" });
  for (const [index, row] of available.entries()) { const text = `Penerimaan · ${row.payment_id.slice(0, 8)}`; let found = false; for (let page = 0; page < 10; page++) { const candidate = groupForm.getByText(text, { exact: false }); if (await candidate.count()) { await candidate.first().locator("xpath=..").getByRole("button", { name: "Pilih sumber", exact: true }).click(); found = true; break; } const next = groupForm.getByRole("button", { name: "Berikutnya", exact: true }); if (await next.isDisabled()) break; await next.click(); await groupForm.getByText("Memuat sumber…").waitFor({ state: "hidden" }); } assert.ok(found, "expected bound source present in candidate list"); if (index === 0) assert.equal(await groupForm.getByRole("button", { name: "Konfirmasi grup", exact: true }).isDisabled(), true, "single source or unequal total cannot be submitted"); }
  await groupForm.getByText(`Terpilih ${available.length} sumber`, { exact: false }).waitFor();
  assert.equal(await groupForm.getByRole("button", { name: "Konfirmasi grup", exact: true }).isDisabled(), true, "gross differs from bank evidence");
  await groupForm.getByText("Catat biaya provider", { exact: true }).click();
  await groupForm.getByLabel("Biaya provider", { exact: true }).fill("1.25");
  await groupForm.getByLabel("Referensi bukti biaya", { exact: true }).fill("Bukti biaya provider sintetis yang ditinjau");
  assert.equal(await groupForm.getByRole("button", { name: "Konfirmasi grup", exact: true }).isDisabled(), true, "fee account must be selected");
  await groupForm.getByLabel("Cari akun beban", { exact: true }).fill(fixture.fee_account_code);
  await groupForm.getByRole("button", { name: "Cari akun", exact: true }).click();
  await groupForm.getByText("Memuat akun…").waitFor({ state: "hidden" });
  await groupForm.getByText(fixture.fee_account_code, { exact: false }).last().locator("xpath=..").getByRole("button", { name: "Pilih akun beban", exact: true }).click();
  await groupForm.getByText(fixture.fee_account_code, { exact: false }).first().waitFor();
  const submit = groupForm.getByRole("button", { name: "Konfirmasi grup", exact: true }); await submit.waitFor({ state: "visible" });
  await assert.doesNotReject(async () => { await submit.waitFor({ state: "visible" }); for (let retry = 0; retry < 100 && await submit.isDisabled(); retry++) await new Promise(resolve => setTimeout(resolve, 50)); assert.equal(await submit.isEnabled(), true, "matching fee and expense account enable submission"); });
  await submit.click();
  await groups.getByText("Tindakan grup tersimpan.", { exact: false }).waitFor(); await groups.getByText("Draft · v1", { exact: false }).last().waitFor();
  await groups.getByText("Biaya provider:", { exact: false }).waitFor(); await groups.getByText("Bukti biaya provider sintetis yang ditinjau", { exact: false }).waitFor();
  step = "maker submits group"; await groups.getByRole("button", { name: "Ajukan grup", exact: true }).click(); await groups.locator("form input[type=checkbox]").check(); await groups.getByRole("button", { name: "Konfirmasi grup", exact: true }).click(); await groups.getByText("Menunggu review · v2", { exact: false }).last().waitFor();
  step = "reviewer approves group"; const reviewer = await login(fixture.reviewer_email, fixture.reviewer_totp_secret); const reviewGroups = panel(reviewer, "Pencocokan beberapa transaksi"); await reviewGroups.getByRole("button", { name: "Lihat grup", exact: true }).first().click(); await reviewGroups.getByText(fixture.fee_account_code, { exact: false }).first().waitFor(); await reviewGroups.getByText("Bukti biaya provider sintetis yang ditinjau", { exact: false }).waitFor(); await reviewGroups.getByRole("button", { name: "Tinjau grup", exact: true }).click(); await reviewGroups.locator("form input[type=checkbox]").check(); await reviewGroups.getByRole("button", { name: "Konfirmasi grup", exact: true }).click(); await reviewGroups.getByText("Disetujui internal · v3", { exact: false }).last().waitFor();
  step = "approved fee links to its accounting source";
  const feeLink = reviewGroups.getByRole("link", { name: "Tinjau sumber biaya", exact: true });
  await feeLink.waitFor();
  assert.match(await feeLink.getAttribute("href"), /^\/revenue\/accounting\?source_kind=settlement&source_id=[a-f0-9-]{36}$/i);
  await reviewGroups.getByText("Kredit bank", { exact: false }).waitFor();
  step = "worklist shows group"; await panel(reviewer, "Antrean pemeriksaan rekening").getByText("Grup beberapa transaksi · disetujui internal", { exact: false }).first().waitFor();
  step = "independent reviewer voids group"; const third = await login(fixture.third_email, fixture.third_totp_secret); const thirdGroups = panel(third, "Pencocokan beberapa transaksi"); await thirdGroups.getByRole("button", { name: "Lihat grup", exact: true }).first().click(); await thirdGroups.getByRole("button", { name: "Cabut grup disetujui", exact: true }).click(); await thirdGroups.getByLabel("Alasan tindakan").fill("Bukti grup sintetis perlu diperiksa ulang"); await thirdGroups.locator("form input[type=checkbox]").check(); await thirdGroups.getByRole("button", { name: "Konfirmasi grup", exact: true }).click(); await thirdGroups.getByText("Dicabut · v4", { exact: false }).last().waitFor(); await thirdGroups.getByText("Bukti grup sintetis perlu diperiksa ulang", { exact: true }).waitFor();
  await thirdGroups.getByText("Grup dicabut. Biaya tidak dapat dibukukan.", { exact: true }).waitFor();
  assert.equal(await thirdGroups.getByRole("link", { name: "Tinjau sumber biaya", exact: true }).count(), 0);
  step = "mobile layout"; await reviewer.setViewportSize({ width: 390, height: 844 }); assert.equal(await reviewer.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth), true, "mobile page must not overflow horizontally");
  console.log("PASS: provider fee evidence, expense account, multi-source review, void and mobile"); success = true;
} catch (error) { const secrets = [fixture.password, fixture.email, fixture.reviewer_email, fixture.totp_secret, fixture.reviewer_totp_secret, fixture.third_email, fixture.third_totp_secret].filter(Boolean); console.error("FAILED UI step:", step, secrets.reduce((m, s) => m.split(s).join("[redacted]"), String(error?.message ?? error))); process.exitCode = 1; }
finally { for (const context of contexts) await context.close(); await browser.close(); if (success) await writeFile(path.join(root, "work/t19-bank-fee-ui-done"), "ok\n", { mode: 0o600 }); }
