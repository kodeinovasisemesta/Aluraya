#!/usr/bin/env node
// Only run against a disposable fixture created by the synthetic test runner.
import assert from "node:assert/strict";
import { createHmac } from "node:crypto";
import { readFile, writeFile } from "node:fs/promises";
import path from "node:path";
import { fileURLToPath } from "node:url";
const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const fixture = JSON.parse(await readFile(path.join(root, "work/t19-bank-digital-ui-fixture.json"), "utf8"));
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
 await page.goto(origin.origin + "/revenue/cash-bank"); await page.getByLabel("Cari kode atau nama").fill(account.code); await page.getByRole("button", { name: "Cari", exact: true }).click(); await page.getByRole("row").filter({ hasText: account.code }).getByRole("button", { name: "Lihat rincian", exact: true }).click();
 await page.getByRole("heading", { name: "Penerimaan digital untuk ditelaah" }).waitFor(); return page;
}
async function candidate(page, pathName, heading, settlement) {
 const source = await page.evaluate(async ({ account, resource, id }) => { const r = await fetch(`/api/backend/finance/cash-bank-accounts/${account}/${resource}?limit=100&offset=0`); if (!r.ok) throw Error(`Candidate lookup: ${r.status}`); const item = (await r.json()).items.find(x => x.settlement_id === id); if (!item) throw Error("Synthetic candidate missing"); return item; }, { account: fixture.account_id, resource: pathName, id: settlement });
 const id = pathName === "receipts" ? source.payment_id : source.refund_id;
 return page.getByRole("heading", { name: heading }).locator("..").getByRole("row").filter({ hasText: id.slice(0, 8) });
}
try {
 step = "maker opens"; const maker = await login(fixture.email, fixture.totp_secret);
 step = "coverage and scope"; const coverage = maker.getByRole("heading", { name: "Pemeriksaan sumber bank" }).locator(".."); await coverage.getByText("Kesamaan COA tidak membuktikan rekening tujuan", { exact: false }).waitFor(); await coverage.getByText("Cutoff rekening bank belum tersedia.", { exact: false }).waitFor(); await coverage.getByText("Penerimaan invoice digital", { exact: false }).waitFor(); await coverage.getByLabel("Filter status sumber bank").selectOption("unlinked"); await coverage.getByText("Penerimaan invoice digital", { exact: false }).waitFor();
 const receipt = await candidate(maker, "receipts", "Penerimaan digital untuk ditelaah", fixture.receipt_settlement_id);
 step = "bind deposit receipt"; await receipt.getByText("Penerimaan invoice digital", { exact: false }).waitFor(); await receipt.getByText("Belum dikaitkan", { exact: true }).waitFor(); await receipt.getByRole("button", { name: "Kaitkan", exact: true }).click(); await maker.getByLabel("Referensi bukti penetapan rekening").fill("Bukti deposit tunai sintetis untuk pengujian"); await maker.locator('input[type="checkbox"]').last().check(); await maker.getByRole("button", { name: "Simpan kaitan", exact: true }).click(); await receipt.getByText("Terkait dengan rekening ini", { exact: true }).waitFor(); await maker.getByText("Penerimaan digital tertaut", { exact: false }).waitFor();
 const refund = await candidate(maker, "refunds", "Refund digital untuk ditelaah", fixture.refund_settlement_id);
 
 step = "bind deposit refund"; await refund.getByText("Refund invoice", { exact: false }).waitFor(); await refund.getByText("Belum dikaitkan", { exact: true }).waitFor(); await refund.getByRole("button", { name: "Kaitkan", exact: true }).click(); await maker.getByLabel("Referensi bukti rekening pengeluaran").fill("Bukti refund deposit sintetis untuk pengujian"); await maker.locator('input[type="checkbox"]').last().check(); await maker.getByRole("button", { name: "Simpan kaitan", exact: true }).click(); await refund.getByText("Terkait dengan rekening ini", { exact: true }).waitFor(); await maker.getByText("Refund tertaut", { exact: false }).waitFor();
 step = "reviewer cancels refund"; const reviewer = await login(fixture.reviewer_email, fixture.reviewer_totp_secret); const reviewRefund = await candidate(reviewer, "refunds", "Refund digital untuk ditelaah", fixture.refund_settlement_id); await reviewRefund.getByRole("button", { name: "Batalkan kaitan", exact: true }).click(); await reviewer.getByLabel("Alasan pembatalan kaitan").fill("Koreksi deposit sintetis untuk pengujian"); await reviewer.locator('input[type="checkbox"]').last().check(); await reviewer.getByRole("button", { name: "Konfirmasi pembatalan", exact: true }).click(); await reviewRefund.getByText("Belum dikaitkan", { exact: true }).waitFor(); await reviewer.getByText("Koreksi deposit sintetis untuk pengujian", { exact: false }).waitFor();
 step = "reviewer cancels receipt"; const reviewReceipt = await candidate(reviewer, "receipts", "Penerimaan digital untuk ditelaah", fixture.receipt_settlement_id); await reviewReceipt.getByRole("button", { name: "Batalkan kaitan", exact: true }).click(); await reviewer.getByLabel("Alasan pembatalan kaitan").fill("Koreksi penerimaan deposit untuk pengujian"); await reviewer.locator('input[type="checkbox"]').last().check(); await reviewer.getByRole("button", { name: "Konfirmasi pembatalan", exact: true }).click(); await reviewReceipt.getByText("Belum dikaitkan", { exact: true }).waitFor();
 step = "mobile"; await reviewer.setViewportSize({ width: 390, height: 844 }); assert.equal(await reviewer.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth), true, "mobile page has no horizontal overflow");
 console.log("PASS: digital receipt/refund attribution, coverage, activity, independent cancellation, history and mobile"); success = true;
} catch (error) { const secrets = [fixture.password, fixture.email, fixture.reviewer_email, fixture.totp_secret, fixture.reviewer_totp_secret].filter(Boolean); console.error("FAILED UI step:", step, secrets.reduce((m, s) => m.split(s).join("[redacted]"), String(error?.message ?? error))); process.exitCode = 1; }
finally { for (const context of contexts) await context.close(); await browser.close(); if (success) await writeFile(path.join(root, "work/t19-bank-digital-ui-done"), "ok\n", { mode: 0o600 }); }
