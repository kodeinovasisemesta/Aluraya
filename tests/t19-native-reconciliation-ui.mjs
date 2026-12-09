#!/usr/bin/env node
// Browser checks run only against a disposable synthetic Finance fixture.
import assert from "node:assert/strict";
import { createHmac } from "node:crypto";
import { readFile, writeFile } from "node:fs/promises";
import path from "node:path";
import { fileURLToPath } from "node:url";
const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const fixture = JSON.parse(await readFile(path.join(root, "work/t19-native-reconciliation-ui-fixture.json"), "utf8"));
const origin = new URL(fixture.origin); assert.equal(origin.protocol, "http:"); assert.ok(["127.0.0.1", "localhost"].includes(origin.hostname));
assert.ok(process.env.PLAYWRIGHT_MODULE_URL?.startsWith("file://"));
const { chromium } = await import(process.env.PLAYWRIGHT_MODULE_URL);
function totp(secret) { let bits=0,n=0;const bytes=[],alphabet="ABCDEFGHIJKLMNOPQRSTUVWXYZ234567";for(const c of secret.replace(/=+$/, "")){n=(n<<5)|alphabet.indexOf(c);bits+=5;if(bits>=8){bytes.push((n>>>(bits-8))&255);bits-=8;}}const counter=Buffer.alloc(8);counter.writeBigUInt64BE(BigInt(Math.floor(Date.now()/30000)));const d=createHmac("sha1",Buffer.from(bytes)).update(counter).digest(),offset=d.at(-1)&15;return ((d.readUInt32BE(offset)&0x7fffffff)%1000000).toString().padStart(6,"0"); }
const browser=await chromium.launch({headless:true,...(process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE?{executablePath:process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE}:{})});
const context=await browser.newContext({locale:"id-ID",timezoneId:"Asia/Jakarta",viewport:{width:1440,height:1000}}),page=await context.newPage(); page.setDefaultTimeout(20000);let step="login",completed=false;
try {
  await page.goto(origin.origin+"/login");await page.getByLabel("Email staf",{exact:true}).fill(fixture.email);await page.getByLabel("Kata sandi",{exact:true}).fill(fixture.password);await page.locator('input[name="mfa_code"]').fill(totp(fixture.totp_secret));await Promise.all([page.waitForURL(/\/workspace$/),page.getByRole("button",{name:"Masuk ke Aluraya",exact:true}).click()]);
  step="list";await page.goto(origin.origin+"/revenue/accounting");const [response]=await Promise.all([page.waitForResponse(r=>r.url().includes("/finance/native-ledger?")&&r.status()===200),page.getByRole("button",{name:"Buku besar native",exact:true}).click()]);const {items}=await response.json();
  const normal=items.find(x=>x.id===fixture.entry_unreversed_id),reversed=items.find(x=>x.id===fixture.entry_reversed_id),bad=items.find(x=>x.id===fixture.entry_anomaly_id);assert.ok(normal&&reversed&&bad,"fixture entries must appear in the first page");
  const select=async row=>page.getByRole("row").filter({hasText:row.source_id.slice(0,8)}).first().getByRole("button",{name:"Lihat catatan",exact:true}).click();
  const run=async ()=>page.getByRole("button",{name:"Periksa rekonsiliasi",exact:true}).click();
  step="no reversal";await select(normal);await run();await page.getByText("Tidak ditemukan selisih pada pemeriksaan ini",{exact:true}).waitFor();await page.getByText("Tidak berlaku",{exact:false}).first().waitFor();
  step="reversed";await select(reversed);await run();await page.getByText("Tidak ditemukan selisih pada pemeriksaan ini",{exact:true}).waitFor();
  step="anomaly";await select(bad);await run();await page.getByText("Ada selisih yang perlu ditinjau",{exact:true}).waitFor();
  step="delayed response";let markStarted;const started=new Promise(resolve=>{markStarted=resolve;});const delayed=`**/finance/native-ledger/${bad.id}/reconciliation`;
  await page.route(delayed,async route=>{markStarted();try{const res=await route.fetch();await new Promise(resolve=>setTimeout(resolve,1500));await route.fulfill({response:res});}catch{try{await route.abort();}catch{}}});await run();await started;await select(normal);await run();await page.getByText("Tidak ditemukan selisih pada pemeriksaan ini",{exact:true}).waitFor();await page.waitForTimeout(1800);assert.equal(await page.getByText("Ada selisih yang perlu ditinjau",{exact:true}).count(),0);await page.unroute(delayed);
  step="failure";const failed=`**/finance/native-ledger/${normal.id}/reconciliation`;await page.route(failed,route=>route.fulfill({status:503,contentType:"application/json",body:JSON.stringify({error:{message:"Gangguan uji rekonsiliasi"}})}));await run();await page.getByText("Gangguan uji rekonsiliasi",{exact:true}).waitFor();assert.equal(await page.getByText("Tidak ditemukan selisih pada pemeriksaan ini",{exact:true}).count(),0);await page.unroute(failed);
  step="malformed";const required=["journal","source","owner_binding","entry_period","entry_balance","accounts","reversal","reversal_period"],checks=required.map(code=>({code,label:code,status:"pass",detail:"test"}));
  for(const invalidChecks of [checks.slice(0,-1),checks.map((c,i)=>i===7?{...c,code:"journal"}:c),checks.map((c,i)=>i===0?{...c,status:"not_applicable"}:c),checks.map((c,i)=>i===6?{...c,status:"not_applicable"}:c),checks.map((c,i)=>i===0?{...c,status:"fail"}:c)]){
    await page.route(failed,route=>route.fulfill({status:200,contentType:"application/json",body:JSON.stringify({item:{entry_id:normal.id,checked_at:new Date().toISOString(),has_discrepancy:false,checks:invalidChecks,limitations:[]}})}));await run();await page.getByText("Hasil pemeriksaan tidak sesuai atau belum dapat diverifikasi.",{exact:true}).waitFor();assert.equal(await page.getByText("Tidak ditemukan selisih pada pemeriksaan ini",{exact:true}).count(),0);await page.unroute(failed);
  }
  step="mobile";await page.setViewportSize({width:390,height:844});await run();await page.getByText("Tidak ditemukan selisih pada pemeriksaan ini",{exact:true}).waitFor();assert.ok(await page.getByText("Pemeriksaan ini hanya mencakup catatan yang dipilih",{exact:false}).isVisible());
  console.log("PASS: normal/reversed/anomaly reconciliation, stale response, errors, malformed result and mobile");completed=true;
} catch(error){const secrets=[fixture.email,fixture.password,fixture.totp_secret];const message=secrets.reduce((v,s)=>s?v.split(s).join("[redacted]"):v,String(error?.message??error));console.error("FAILED UI step:",step,message);process.exitCode=1;}
finally{await context.close();await browser.close();if(completed)await writeFile(path.join(root,"work/t19-native-reconciliation-ui-done"),"done\n",{mode:0o600});}
