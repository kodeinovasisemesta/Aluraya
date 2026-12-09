#!/usr/bin/env node
// Browser checks use only an isolated synthetic fixture and mocked responses.
import assert from "node:assert/strict";
import { createHmac } from "node:crypto";
import { readFile, writeFile } from "node:fs/promises";
import path from "node:path";
import { fileURLToPath } from "node:url";
const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const fixture = JSON.parse(await readFile(path.join(root, "work/t19-proposal-execution-ui-fixture.json"), "utf8"));
const origin = new URL(fixture.origin); assert.equal(origin.protocol, "http:"); assert.ok(["127.0.0.1", "localhost"].includes(origin.hostname));
assert.ok(process.env.PLAYWRIGHT_MODULE_URL?.startsWith("file://"));
const { chromium } = await import(process.env.PLAYWRIGHT_MODULE_URL);
const browser = await chromium.launch({ headless: true, ...(process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE ? { executablePath: process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE } : {}) });
const context = await browser.newContext({locale:"id-ID", timezoneId:"Asia/Jakarta", viewport:{width:1440,height:1000}});
const page = await context.newPage(); page.setDefaultTimeout(25000); let phase = "normal", step = "login", success = false, reopenPosts = 0;
page.on("dialog", dialog => dialog.accept());
function totp(secret) { let bits=0,n=0; const bytes=[],alphabet="ABCDEFGHIJKLMNOPQRSTUVWXYZ234567"; for(const c of secret.replace(/=+$/, "")){const digit=alphabet.indexOf(c);assert.ok(digit>=0);n=(n<<5)|digit;bits+=5;if(bits>=8){bytes.push((n>>>(bits-8))&255);bits-=8;}}const counter=Buffer.alloc(8);counter.writeBigUInt64BE(BigInt(Math.floor(Date.now()/30000)));const digest=createHmac("sha1",Buffer.from(bytes)).update(counter).digest(),offset=digest.at(-1)&15;return ((digest.readUInt32BE(offset)&0x7fffffff)%1000000).toString().padStart(6,"0"); }
async function findRow(id) { for(let n=0;n<20;n++){await page.getByText("Memuat usulan…",{exact:true}).waitFor({state:"hidden"});const row=page.getByRole("row").filter({hasText:id.slice(0,8)});if(await row.count()){await row.first().getByRole("button",{name:"Lihat usulan",exact:true}).click();return;}const next=page.getByRole("button",{name:"Berikutnya",exact:true}).first();if(await next.isDisabled())break;await next.click();}throw new Error("Synthetic proposal not found"); }
const status = page.getByRole("region", {name:"Status pelaksanaan usulan"});
const reopen = page.getByRole("button", {name:"Buka kembali usulan", exact:true});
const refresh = page.getByRole("button", {name:"Perbarui status pelaksanaan", exact:true});
try {
  await new Promise(resolve => setTimeout(resolve, 30500 - (Date.now() % 30000)));
  await page.goto(origin.origin + "/login"); await page.getByLabel("Email staf",{exact:true}).fill(fixture.maker.email); await page.getByLabel("Kata sandi",{exact:true}).fill(fixture.password); await page.locator('input[name="mfa_code"]').fill(totp(fixture.maker.totp_secret));
  await Promise.all([page.waitForURL(url=>url.pathname==="/revenue/accounting"),page.getByRole("button",{name:"Masuk ke Aluraya"}).click()]);
  const receiptResponse = await page.request.get(`${origin.origin}/api/backend/finance/reversal-proposals/${fixture.executed.id}/execution`); assert.equal(receiptResponse.status(),200); const receipt = (await receiptResponse.json()).item; assert.equal(receipt.reversal_id,fixture.executed.reversal_id);
  await page.route(`**/api/backend/finance/reversal-proposals/${fixture.pending.id}/execution`, async route => {
    if (phase === "error") return route.fulfill({status:503,contentType:"application/json",body:"{}"});
    if (phase === "invalid") return route.fulfill({json:{item:{...receipt,proposal_id:fixture.executed.id}}});
    if (phase === "mismatch" || phase === "submit-stale") return route.fulfill({json:{item:{...receipt,proposal_id:fixture.pending.id}}});
    if (phase === "slow") await new Promise(resolve => setTimeout(resolve, 1200));
    return route.continue();
  });
  await page.route(`**/api/backend/finance/native-ledger/${fixture.pending.entry_id}/reversal`, async route => phase === "reversal-only" ? route.fulfill({json:{item:{id:fixture.executed.reversal_id,original_entry_id:fixture.pending.entry_id}}}) : route.continue());
  page.on("request", request => { if (request.method()==="POST" && request.url().endsWith(`/reversal-proposals/${fixture.pending.id}/reopen`)) reopenPosts++; });
  await page.getByRole("button",{name:"Usulan pembalikan",exact:true}).click(); await page.getByRole("heading",{name:"Usulan pembalikan ledger",exact:true}).waitFor();
  step="pending"; await findRow(fixture.pending.id); await status.getByText("belum ada catatan pelaksanaan atau pembalikan",{exact:false}).waitFor(); assert.equal(await reopen.isEnabled(),true);
  for (const [kind, text] of [["invalid","tidak dapat diverifikasi"],["error","tidak dapat diverifikasi"],["mismatch","tidak cocok atau tidak lengkap"],["reversal-only","tidak cocok atau tidak lengkap"]]) { step=kind; phase=kind; await refresh.click(); await status.getByText(text,{exact:false}).waitFor(); assert.equal(await reopen.isDisabled(),true); }
  step="loading and stale response"; phase="slow"; await refresh.click(); await status.getByText("Memeriksa status pelaksanaan",{exact:false}).waitFor(); assert.equal(await reopen.isDisabled(),true); await page.getByRole("button",{name:"Tutup rincian",exact:true}).click(); await page.waitForTimeout(1500); assert.equal(await status.count(),0);
  step="stale-at-submit"; phase="normal"; await findRow(fixture.pending.id); await status.getByText("belum ada catatan pelaksanaan",{exact:false}).waitFor(); await reopen.click(); await page.getByLabel("Alasan tindakan",{exact:true}).fill("Periksa status pelaksanaan sebelum perubahan"); await page.locator('form input[type="checkbox"]').check(); phase="submit-stale"; await page.getByRole("button",{name:"Konfirmasi buka kembali",exact:true}).click(); await page.getByText("Status pelaksanaan berubah atau tidak dapat diverifikasi",{exact:false}).waitFor(); assert.equal(reopenPosts,0); await page.getByRole("button",{name:"Batal",exact:true}).click();
  step="executed"; phase="normal"; await page.getByLabel("Status usulan",{exact:true}).selectOption("approved"); await findRow(fixture.executed.id); await status.getByText("Sudah ada catatan pelaksanaan",{exact:false}).waitFor(); assert.equal(await reopen.isDisabled(),true); await page.getByRole("button",{name:"Buka entri dan pembalikan",exact:true}).click(); await page.getByRole("heading",{name:"Pembalikan terkait",exact:true}).waitFor(); await page.getByText("Alasan pembalikan",{exact:true}).waitFor();
  step="mobile"; await page.setViewportSize({width:390,height:844}); await page.getByRole("heading",{name:"Pembalikan terkait",exact:true}).waitFor();
  console.log("PASS: receipt and actual reversal, null, mismatch, invalid, error, loading, stale submit, linked detail and mobile"); success=true;
} catch(error) { const secrets=[fixture.password,...[fixture.maker,fixture.reviewer,fixture.viewer,fixture.admin].filter(Boolean).flatMap(v=>[v.email,v.totp_secret])].filter(Boolean); console.error("FAILED UI step:",step,secrets.reduce((m,s)=>m.split(s).join("[redacted]"),String(error?.message??error))); process.exitCode=1; }
finally { await context.close(); await browser.close(); if(success) await writeFile(path.join(root,"work/t19-proposal-execution-ui-done"),"ok\n",{mode:0o600}); }
