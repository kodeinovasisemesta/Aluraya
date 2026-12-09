#!/usr/bin/env node
// Only synthetic fixture. This test does not submit a financial mutation.
import assert from 'node:assert/strict';
import { createHmac } from 'node:crypto';
import { readFile, writeFile } from 'node:fs/promises';
import { setTimeout as delay } from 'node:timers/promises';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const fixture = JSON.parse(await readFile(path.join(root, 'work/t11-billing-viewer-ui-fixture.json'), 'utf8'));
const origin = new URL(fixture.origin); assert.equal(origin.protocol, 'http:'); assert.ok(['localhost', '127.0.0.1'].includes(origin.hostname));
assert.ok(process.env.PLAYWRIGHT_MODULE_URL?.startsWith('file://'));
const { chromium } = await import(process.env.PLAYWRIGHT_MODULE_URL);
function totp(secret) { const alphabet='ABCDEFGHIJKLMNOPQRSTUVWXYZ234567'; let bits=0,n=0,bytes=[]; for(const c of secret.replace(/=+$/, '')) { n=(n<<5)|alphabet.indexOf(c); bits+=5; if(bits>=8){bytes.push((n >>> (bits-8))&255);bits-=8;} } const counter=Buffer.alloc(8); counter.writeBigUInt64BE(BigInt(Math.floor(Date.now()/30000))); const d=createHmac('sha1',Buffer.from(bytes)).update(counter).digest(),offset=d.at(-1)&15; return ((d.readUInt32BE(offset)&0x7fffffff)%1000000).toString().padStart(6,'0'); }
const safe = value => [fixture.email,fixture.password,fixture.totp_secret].reduce((s,v)=>v?s.split(v).join('[redacted]'):s,String(value));
const browser=await chromium.launch({headless:true}); let stage='',ok=false;
try {
 const page=await browser.newPage({locale:'id-ID',timezoneId:'Asia/Jakarta',viewport:{width:1440,height:1000}});page.setDefaultTimeout(25000);
 await delay(30500-Date.now()%30000);
 stage='login viewer'; await page.goto(origin.origin+'/login'); await page.getByLabel('Email staf',{exact:true}).fill(fixture.email); await page.getByLabel('Kata sandi',{exact:true}).fill(fixture.password); await page.locator('input[name="mfa_code"]').fill(totp(fixture.totp_secret));
 await Promise.all([page.waitForURL(/\/billing$/),page.getByRole('button',{name:'Masuk ke Aluraya',exact:true}).click()]);
 stage='role menu'; const nav=page.getByRole('navigation',{name:'Navigasi utama'}).first(); await nav.getByRole('link',{name:'Billing & kasir',exact:true}).waitFor(); await nav.getByRole('link',{name:'Keamanan akun',exact:true}).waitFor(); assert.equal(await nav.getByRole('link',{name:'Pelayanan farmasi'}).count(),0); assert.equal(await nav.getByRole('link',{name:'Pengguna & akses'}).count(),0); assert.equal(await page.getByRole('button',{name:'Finance',exact:true}).count(),0);
 stage='actual queue'; const response=page.waitForResponse(r=>r.url().includes('/api/backend/revenue/billing/pharmacy-returns?')&&r.status()===200); await page.getByRole('button',{name:'Retur farmasi',exact:true}).click(); const data=await (await response).json(),row=data.items.find(x=>x.return_id===fixture.return_id); assert.ok(row,'return appears'); const href=`/billing/invoices/${fixture.invoice_id}?return_id=${fixture.return_id}`; await page.locator(`a[href="${href}"]`).click(); await page.getByText('Referensi dari retur farmasi',{exact:true}).waitFor(); assert.equal(await page.getByRole('button',{name:'Tinjau kredit retur',exact:true}).isDisabled(),true);
 stage='explicit preview'; const val=page.waitForResponse(r=>r.url().includes('/return-valuation?')&&r.status()===200); await page.getByRole('button',{name:'Periksa valuasi retur',exact:true}).click(); await val; await page.getByText('Pemeriksaan tidak membuat kredit atau refund.',{exact:true}).waitFor(); assert.equal(await page.getByRole('button',{name:'Ajukan untuk reviewer',exact:true}).count(),0);
 stage='mobile'; await page.setViewportSize({width:390,height:844}); await page.goto(origin.origin+'/billing'); await page.getByRole('button',{name:'Retur farmasi',exact:true}).click(); await page.getByText(`No. RM ${row.patient_mrn}`,{exact:true}).waitFor(); const size=await page.evaluate(()=>({width:document.documentElement.scrollWidth,view:document.documentElement.clientWidth})); assert.ok(size.width<=size.view+1,'no page overflow on mobile');
 console.log('PASS: billing viewer login, limited navigation, real queue and explicit read-only valuation, mobile; no financial mutations.');ok=true;
} catch(e) { console.error('FAILED UI step:',stage,safe(e instanceof Error?e.message:'unknown'));process.exitCode=1; }
finally { await browser.close(); await writeFile(path.join(root,'work/t11-billing-viewer-ui-done'),ok?'pass\n':'fail\n',{mode:0o600}); }
