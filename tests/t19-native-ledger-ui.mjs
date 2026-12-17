#!/usr/bin/env node
// Runs against the disposable T19 native-ledger fixture only.
import assert from "node:assert/strict";
import { createHmac } from "node:crypto";
import { readFile, writeFile } from "node:fs/promises";
import path from "node:path";
import { fileURLToPath } from "node:url";
const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const fixture = JSON.parse(await readFile(path.join(root, "work/t19-native-ledger-ui-fixture.json"), "utf8"));
const origin = new URL(fixture.origin); assert.equal(origin.protocol, "http:"); assert.ok(["localhost", "127.0.0.1"].includes(origin.hostname));
assert.ok(process.env.PLAYWRIGHT_MODULE_URL?.startsWith("file://"));
const { chromium } = await import(process.env.PLAYWRIGHT_MODULE_URL);
function totp(secret) { let bits=0,n=0;const bytes=[],alphabet="ABCDEFGHIJKLMNOPQRSTUVWXYZ234567";for(const c of secret.replace(/=+$/, "")){n=(n<<5)|alphabet.indexOf(c);bits+=5;if(bits>=8){bytes.push((n>>>(bits-8))&255);bits-=8;}}const counter=Buffer.alloc(8);counter.writeBigUInt64BE(BigInt(Math.floor(Date.now()/30000)));const digest=createHmac("sha1",Buffer.from(bytes)).update(counter).digest(), offset=digest.at(-1)&15;return ((digest.readUInt32BE(offset)&0x7fffffff)%1000000).toString().padStart(6,"0"); }
const browser = await chromium.launch({ headless: true, ...(process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE ? { executablePath: process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE } : {}) });
const context = await browser.newContext({ locale: "id-ID", timezoneId: "Asia/Jakarta", viewport: { width: 1440, height: 1000 } });
const page = await context.newPage(); page.setDefaultTimeout(20000); let step = "login", completed = false;
try {
  await page.goto(origin.origin+"/login"); await page.getByLabel("Email staf",{exact:true}).fill(fixture.email); await page.getByLabel("Kata sandi",{exact:true}).fill(fixture.password); await page.locator('input[name="mfa_code"]').fill(totp(fixture.totp_secret)); await Promise.all([page.waitForURL(/\/workspace$/),page.getByRole("button",{name:"Masuk ke Aluraya",exact:true}).click()]);
  step="list"; await page.goto(origin.origin+"/revenue/accounting"); const [response] = await Promise.all([page.waitForResponse(r=>r.url().includes("/finance/native-ledger?")&&r.status()===200),page.getByRole("button",{name:"Buku besar native",exact:true}).click()]); const list = await response.json(); assert.ok(list.items.some(row=>row.id===fixture.ledger_id));
  await page.getByText("Jurnal yang disetujui baru muncul di sini setelah dibukukan oleh petugas pembukuan.",{exact:false}).waitFor();
  const listRow = page.getByRole("row").filter({hasText:fixture.source_id.slice(0,8)}).first(); await listRow.getByRole("button",{name:"Lihat catatan",exact:true}).click();
  step="detail"; await page.getByRole("heading",{name:"Rincian catatan buku besar",exact:true}).waitFor(); const detail = await (await page.request.get(origin.origin+`/api/backend/finance/native-ledger/${fixture.ledger_id}`)).json(); assert.equal(detail.item.journal_id,fixture.journal_id); assert.ok(detail.item.lines.length>0); await page.getByText(detail.item.lines[0].account_code,{exact:false}).first().waitFor();
  step="journal"; await page.getByRole("button",{name:"Buka jurnal",exact:true}).click(); await page.getByRole("heading",{name:"Rincian jurnal draft",exact:true}).waitFor(); await page.getByRole("button",{name:"Buku besar native",exact:true}).click(); await page.getByRole("row").filter({hasText:fixture.source_id.slice(0,8)}).first().getByRole("button",{name:"Lihat catatan",exact:true}).click();
  step="source"; await page.getByRole("button",{name:"Buka sumber",exact:true}).click(); await page.getByRole("heading",{name:fixture.source_kind === "intent" ? "Rincian intent charge" : "Baris akun dan sumber intent",exact:true}).waitFor();
  step="mobile"; await page.setViewportSize({width:390,height:844}); await page.getByRole("button",{name:"Buku besar native",exact:true}).click(); await page.getByText("Jurnal yang disetujui baru muncul di sini setelah dibukukan oleh petugas pembukuan.",{exact:false}).waitFor();
  console.log("PASS: ledger list, details, navigation, and mobile display"); completed=true;
} catch(error) { const secrets=[fixture.email,fixture.password,fixture.totp_secret];const message=secrets.reduce((v,s)=>s?v.split(s).join("[redacted]"):v,String(error?.message??error));console.error("FAILED UI step:",step,message);process.exitCode=1; }
finally { await context.close(); await browser.close(); if(completed)await writeFile(path.join(root,"work/t19-native-ledger-ui-done"),"done\n",{mode:0o600}); }
