#!/usr/bin/env node
// Read-only UI exercise against the isolated T11 fixture; no credit is submitted.
import assert from 'node:assert/strict';
import { createHmac } from 'node:crypto';
import { readFile, writeFile } from 'node:fs/promises';
import { setTimeout as delay } from 'node:timers/promises';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const fixture = JSON.parse(await readFile(path.join(root, 'work/t11-return-candidates-ui-fixture.json'), 'utf8'));
const origin = new URL(fixture.origin); assert.equal(origin.protocol, 'http:'); assert.ok(['localhost','127.0.0.1'].includes(origin.hostname));
assert.ok(process.env.PLAYWRIGHT_MODULE_URL?.startsWith('file://'));
const { chromium } = await import(process.env.PLAYWRIGHT_MODULE_URL);
function totp(secret) { const alphabet='ABCDEFGHIJKLMNOPQRSTUVWXYZ234567'; let bits=0,n=0,bytes=[]; for(const c of secret.replace(/=+$/, '')) { n=(n<<5)|alphabet.indexOf(c); bits+=5; if(bits>=8){bytes.push((n >>> (bits-8))&255);bits-=8;} } const counter=Buffer.alloc(8); counter.writeBigUInt64BE(BigInt(Math.floor(Date.now()/30000))); const d=createHmac('sha1',Buffer.from(bytes)).update(counter).digest(),offset=d.at(-1)&15; return ((d.readUInt32BE(offset)&0x7fffffff)%1000000).toString().padStart(6,'0'); }
const safe = value => [fixture.email,fixture.password,fixture.totp_secret].reduce((s, v) => v ? s.split(v).join('[redacted]') : s,String(value));
const browser = await chromium.launch({headless:true}); let stage='', ok=false;
try {
  const page=await browser.newPage({locale:'id-ID',timezoneId:'Asia/Jakarta',viewport:{width:1440,height:1000}}); page.setDefaultTimeout(25000);
  await delay(30500 - Date.now()%30000);
  stage='login'; await page.goto(origin.origin+'/login'); await page.getByLabel('Email staf',{exact:true}).fill(fixture.email); await page.getByLabel('Kata sandi',{exact:true}).fill(fixture.password); await page.locator('input[name="mfa_code"]').fill(totp(fixture.totp_secret));
  await Promise.all([page.waitForURL(/\/workspace$/),page.getByRole('button',{name:'Masuk ke Aluraya',exact:true}).click()]);
  stage='dispensing case and lookup'; await page.goto(`${origin.origin}/dispensing/cases/${fixture.pharmacy_case_id}`); await page.getByRole('button',{name:'Retur & mutu',exact:true}).click();
  await page.getByText(fixture.return_id,{exact:true}).waitFor();
  const responsePromise=page.waitForResponse(r=>r.url().includes(`/pharmacy-returns/${fixture.return_id}/invoices`));
  await page.getByRole('button',{name:'Cari invoice terkait',exact:true}).click();
  const response=await responsePromise; assert.equal(response.status(),200); const found=await response.json(); assert.equal(found.return_id,fixture.return_id); assert.ok(found.items.some(x=>x.id===fixture.invoice_id && x.status==='issued'));
  const link=page.getByRole('link',{name:'Buka invoice terkait',exact:true}).filter({has:page.locator(`xpath=ancestor::div[contains(., '${found.items.find(x=>x.id===fixture.invoice_id).number}')]`)});
  const href=`/billing/invoices/${fixture.invoice_id}?return_id=${fixture.return_id}`;
  const desired=page.locator(`a[href="${href}"]`); assert.equal(await desired.count(),1); await desired.click();
  stage='invoice handoff'; await page.waitForURL(url=>url.pathname===`/billing/invoices/${fixture.invoice_id}` && url.searchParams.get('return_id')===fixture.return_id);
  await page.getByText('Referensi dari retur farmasi',{exact:true}).waitFor();
  await page.getByRole('button',{name:'Tinjau kredit retur',exact:true}).click();
  const returnInput=page.getByLabel('ID retur farmasi (opsional)',{exact:true}); await returnInput.waitFor(); assert.equal(await returnInput.inputValue(),fixture.return_id); assert.equal(await returnInput.isDisabled(),true);
  assert.equal(await page.getByRole('button',{name:'Ajukan untuk reviewer',exact:true}).isDisabled(),true);
  stage='valuation'; const valPromise=page.waitForResponse(r=>r.url().includes('/return-valuation?return_id=')); await page.getByRole('button',{name:'Periksa valuasi retur',exact:true}).click(); const val=await valPromise; assert.equal(val.status(),200); await page.getByText('Kebijakan valuasi',{exact:true}).waitFor();
  // Rechecking must make a new request; data can change between checks.
  const recheck=page.waitForResponse(r=>r.url().includes('/return-valuation?return_id=')); await page.getByRole('button',{name:'Periksa valuasi retur',exact:true}).click(); assert.equal((await recheck).status(),200);
  stage='invalid query'; await page.goto(`${origin.origin}/billing/invoices/${fixture.invoice_id}?return_id=not-a-valid-id`); await page.getByText('Referensi retur pada tautan tidak valid.',{exact:false}).waitFor(); assert.equal(await page.getByRole('button',{name:'Tinjau kredit retur',exact:true}).count(),0);
  stage='mobile'; await page.setViewportSize({width:390,height:844}); await page.goto(`${origin.origin}/dispensing/cases/${fixture.pharmacy_case_id}`); await page.getByRole('button',{name:'Retur & mutu',exact:true}).click(); await page.getByRole('button',{name:'Cari invoice terkait',exact:true}).click(); await page.locator(`a[href="${href}"]`).waitFor(); const size=await page.evaluate(()=>({width:document.documentElement.scrollWidth,view:document.documentElement.clientWidth})); assert.ok(size.width<=size.view+1,'no page overflow on mobile');
  console.log('PASS: return lookup, invoice handoff, explicit fresh valuation, invalid link and mobile; no credit submitted.'); ok=true;
} catch (error) { console.error('FAILED UI step:',stage,safe(error instanceof Error?error.message:'unknown')); process.exitCode=1; }
finally { await browser.close(); await writeFile(path.join(root,'work/t11-return-candidates-ui-done'),ok?'pass\n':'fail\n',{mode:0o600}); }
