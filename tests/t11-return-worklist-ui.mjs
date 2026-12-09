#!/usr/bin/env node
// Synthetic fixture only. Reading the worklist and preview does not submit credit.
import assert from 'node:assert/strict';
import { createHmac } from 'node:crypto';
import { readFile, writeFile } from 'node:fs/promises';
import { setTimeout as delay } from 'node:timers/promises';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const fixture = JSON.parse(await readFile(path.join(root, 'work/t11-return-worklist-ui-fixture.json'), 'utf8'));
const origin = new URL(fixture.origin); assert.equal(origin.protocol,'http:'); assert.ok(['localhost','127.0.0.1'].includes(origin.hostname));
assert.ok(process.env.PLAYWRIGHT_MODULE_URL?.startsWith('file://'));
const { chromium } = await import(process.env.PLAYWRIGHT_MODULE_URL);
function totp(secret) { const alphabet='ABCDEFGHIJKLMNOPQRSTUVWXYZ234567'; let bits=0,n=0,bytes=[]; for(const c of secret.replace(/=+$/, '')) { n=(n<<5)|alphabet.indexOf(c); bits+=5; if(bits>=8){bytes.push((n >>> (bits-8))&255);bits-=8;} } const counter=Buffer.alloc(8); counter.writeBigUInt64BE(BigInt(Math.floor(Date.now()/30000))); const d=createHmac('sha1',Buffer.from(bytes)).update(counter).digest(),offset=d.at(-1)&15; return ((d.readUInt32BE(offset)&0x7fffffff)%1000000).toString().padStart(6,'0'); }
const safe = value => [fixture.email,fixture.password,fixture.totp_secret].reduce((s, v) => v ? s.split(v).join('[redacted]') : s,String(value));
const browser = await chromium.launch({headless:true}); let stage='', ok=false;
try {
 const page=await browser.newPage({locale:'id-ID',timezoneId:'Asia/Jakarta',viewport:{width:1440,height:1000}}); page.setDefaultTimeout(25000);
 await delay(30500-Date.now()%30000);
 stage='login'; await page.goto(origin.origin+'/login'); await page.getByLabel('Email staf',{exact:true}).fill(fixture.email); await page.getByLabel('Kata sandi',{exact:true}).fill(fixture.password); await page.locator('input[name="mfa_code"]').fill(totp(fixture.totp_secret));
 await Promise.all([page.waitForURL(/\/workspace$/),page.getByRole('button',{name:'Masuk ke Aluraya',exact:true}).click()]);
 stage='real queue'; await page.goto(origin.origin+'/billing'); const response=page.waitForResponse(r=>r.url().includes('/api/backend/revenue/billing/pharmacy-returns?') && r.status()===200); await page.getByRole('button',{name:'Retur farmasi',exact:true}).click(); const real=await (await response).json(); const row=real.items.find(x=>x.return_id===fixture.return_id); assert.ok(row,'return appears in real worklist'); assert.ok(row.patient_mrn,'canonical MRN present'); assert.ok(row.invoices.some(x=>x.id===fixture.invoice_id));
 const href=`/billing/invoices/${fixture.invoice_id}?return_id=${fixture.return_id}`; await page.locator(`a[href="${href}"]`).click(); await page.getByText('Referensi dari retur farmasi',{exact:true}).waitFor(); await page.getByRole('button',{name:'Tinjau kredit retur',exact:true}).click(); assert.equal(await page.getByLabel('ID retur farmasi (opsional)',{exact:true}).inputValue(),fixture.return_id); assert.equal(await page.getByRole('button',{name:'Ajukan untuk reviewer',exact:true}).isDisabled(),true);
 stage='pending and empty invoice'; await page.goto(origin.origin+'/billing'); await page.route('**/api/backend/revenue/billing/pharmacy-returns?*',route=>route.fulfill({status:200,contentType:'application/json',body:JSON.stringify({items:[{return_id:'11111111-1111-4111-8111-111111111111',patient_mrn:'TEST-1',returned_at:'2026-12-03T05:00:00Z',review_state:'credit_pending',invoices:[{id:'22222222-2222-4222-8222-222222222222',number:'TEST-INVOICE',status:'issued'}]},{return_id:'33333333-3333-4333-8333-333333333333',patient_mrn:'TEST-2',returned_at:'2026-12-03T05:00:00Z',review_state:'unreviewed',invoices:[]}],limit:20,offset:0,has_more:false})}));
 await page.getByRole('button',{name:'Retur farmasi',exact:true}).click(); await page.getByText('Kredit menunggu review',{exact:true}).waitFor(); assert.equal(await page.locator('a[href="/billing/invoices/22222222-2222-4222-8222-222222222222"]').count(),1); assert.equal(await page.locator('a[href*="22222222-2222-4222-8222-222222222222?return_id="]').count(),0); await page.getByText('Belum ada invoice terkait.',{exact:false}).waitFor(); await page.getByRole('button',{name:'Buka review koreksi',exact:true}).click(); await page.getByText('Review koreksi', {exact:true}).first().waitFor();
 stage='mobile'; await page.setViewportSize({width:390,height:844}); await page.getByRole('button',{name:'Retur farmasi',exact:true}).click(); await page.getByText('Kredit menunggu review',{exact:true}).waitFor(); const size=await page.evaluate(()=>({width:document.documentElement.scrollWidth,view:document.documentElement.clientWidth})); assert.ok(size.width<=size.view+1,'no page overflow on mobile');
 console.log('PASS: actual queue, invoice handoff and blocked submit, synthetic pending/empty and mobile; no credit submitted.'); ok=true;
} catch (error) { console.error('FAILED UI step:',stage,safe(error instanceof Error?error.message:'unknown')); process.exitCode=1; }
finally { await browser.close(); await writeFile(path.join(root,'work/t11-return-worklist-ui-done'),ok?'pass\n':'fail\n',{mode:0o600}); }
