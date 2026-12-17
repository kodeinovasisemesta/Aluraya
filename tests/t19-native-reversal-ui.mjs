#!/usr/bin/env node
// Browser checks run only against the disposable synthetic reversal fixture.
import assert from "node:assert/strict";
import { createHmac } from "node:crypto";
import { readFile, writeFile } from "node:fs/promises";
import path from "node:path";
import { fileURLToPath } from "node:url";
const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const fixture = JSON.parse(await readFile(path.join(root, "work/t19-native-reversal-ui-fixture.json"), "utf8"));
const origin = new URL(fixture.origin);
assert.equal(origin.protocol, "http:"); assert.ok(["127.0.0.1", "localhost"].includes(origin.hostname));
assert.ok(process.env.PLAYWRIGHT_MODULE_URL?.startsWith("file://"));
const { chromium } = await import(process.env.PLAYWRIGHT_MODULE_URL);
function totp(secret) { let bits=0,n=0;const bytes=[],alphabet="ABCDEFGHIJKLMNOPQRSTUVWXYZ234567";for(const c of secret.replace(/=+$/, "")){n=(n<<5)|alphabet.indexOf(c);bits+=5;if(bits>=8){bytes.push((n>>>(bits-8))&255);bits-=8;}}const counter=Buffer.alloc(8);counter.writeBigUInt64BE(BigInt(Math.floor(Date.now()/30000)));const d=createHmac("sha1",Buffer.from(bytes)).update(counter).digest(),offset=d.at(-1)&15;return ((d.readUInt32BE(offset)&0x7fffffff)%1000000).toString().padStart(6,"0"); }
const browser = await chromium.launch({ headless: true, ...(process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE ? { executablePath: process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE } : {}) });
const context = await browser.newContext({ locale: "id-ID", timezoneId: "Asia/Jakarta", viewport: { width: 1440, height: 1000 } });
const page = await context.newPage(); page.setDefaultTimeout(20000); let step = "login", completed = false;
try {
  await page.goto(origin.origin+"/login"); await page.getByLabel("Email staf",{exact:true}).fill(fixture.email); await page.getByLabel("Kata sandi",{exact:true}).fill(fixture.password); await page.locator('input[name="mfa_code"]').fill(totp(fixture.totp_secret)); await Promise.all([page.waitForURL(/\/workspace$/),page.getByRole("button",{name:"Masuk ke Aluraya",exact:true}).click()]);
  step="list"; await page.goto(origin.origin+"/revenue/accounting"); const [response]=await Promise.all([page.waitForResponse(r=>r.url().includes("/finance/native-ledger?")&&r.status()===200),page.getByRole("button",{name:"Buku besar native",exact:true}).click()]); const {items}=await response.json();
  const reversed=items.find(x=>x.id===fixture.entry_reversed_id), plain=items.find(x=>x.id===fixture.entry_unreversed_id); assert.ok(reversed&&plain,"fixture entries must be visible");
  const select = async row => page.getByRole("row").filter({hasText:row.source_id.slice(0,8)}).first().getByRole("button",{name:"Lihat catatan",exact:true}).click();
  step="present"; await select(reversed); await page.getByRole("heading",{name:"Pembalikan terkait",exact:true}).waitFor();
  const data=await (await page.request.get(origin.origin+`/api/backend/finance/native-ledger/${reversed.id}/reversal`)).json(); assert.equal(data.item.original_entry_id,reversed.id); assert.ok(data.item.lines.length>0);
  await page.getByText(data.item.reason,{exact:true}).waitFor(); await page.getByText(data.item.evidence_ref,{exact:true}).waitFor();
  step="absent"; await select(plain); await page.getByText("Belum ada catatan pembalikan terkait saat diperiksa.",{exact:true}).waitFor(); assert.equal(await page.getByText(data.item.reason,{exact:true}).count(),0);
  step="delayed response"; let markStarted; const started=new Promise(resolve=>{markStarted=resolve;});
  const routePattern=`**/finance/native-ledger/${reversed.id}/reversal`;
  await page.route(routePattern,async route=>{markStarted();try{const res=await route.fetch();await new Promise(resolve=>setTimeout(resolve,1500));await route.fulfill({response:res});}catch{try{await route.abort();}catch{}}});
  await select(reversed); await started; await select(plain); await page.getByText("Belum ada catatan pembalikan terkait saat diperiksa.",{exact:true}).waitFor(); await page.waitForTimeout(1800); assert.equal(await page.getByText(data.item.reason,{exact:true}).count(),0); await page.unroute(routePattern);
  step="failure"; const failPattern=`**/finance/native-ledger/${plain.id}/reversal`; await page.route(failPattern,route=>route.fulfill({status:503,contentType:"application/json",body:JSON.stringify({error:{message:"Gangguan uji pembalikan"}})})); await page.getByRole("button",{name:"Perbarui pembalikan",exact:true}).click(); await page.getByText("Gangguan uji pembalikan",{exact:true}).waitFor(); assert.equal(await page.getByText("Belum ada catatan pembalikan terkait saat diperiksa.",{exact:true}).count(),0); await page.unroute(failPattern);
  step="mobile"; await page.setViewportSize({width:390,height:844}); await page.getByRole("button",{name:"Perbarui pembalikan",exact:true}).click(); await page.getByText("Belum ada catatan pembalikan terkait saat diperiksa.",{exact:true}).waitFor(); assert.ok(await page.getByText("Pembalikan memerlukan usulan yang disetujui dan petugas pembukuan terpisah.",{exact:false}).isVisible());
  console.log("PASS: present, absent, delayed response, error and mobile reversal display"); completed=true;
} catch(error) {const secrets=[fixture.email,fixture.password,fixture.totp_secret];const message=secrets.reduce((v,s)=>s?v.split(s).join("[redacted]"):v,String(error?.message??error));console.error("FAILED UI step:",step,message);process.exitCode=1;}
finally {await context.close();await browser.close();if(completed)await writeFile(path.join(root,"work/t19-native-reversal-ui-done"),"done\n",{mode:0o600});}
