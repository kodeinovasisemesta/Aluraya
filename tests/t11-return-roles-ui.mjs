#!/usr/bin/env node
// Uses isolated synthetic cases and two independently authenticated users.
import assert from 'node:assert/strict';
import { createHmac } from 'node:crypto';
import { readFile, writeFile } from 'node:fs/promises';
import { setTimeout as delay } from 'node:timers/promises';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const fixture = JSON.parse(await readFile(path.join(root, 'work/t11-return-roles-ui-fixture.json'), 'utf8'));
const origin = new URL(fixture.origin); assert.equal(origin.protocol,'http:'); assert.ok(['localhost','127.0.0.1'].includes(origin.hostname));
assert.ok(process.env.PLAYWRIGHT_MODULE_URL?.startsWith('file://'));
const {chromium} = await import(process.env.PLAYWRIGHT_MODULE_URL);
function totp(secret){const alphabet='ABCDEFGHIJKLMNOPQRSTUVWXYZ234567';let bits=0,n=0,bytes=[];for(const c of secret.replace(/=+$/,'')){n=(n<<5)|alphabet.indexOf(c);bits+=5;if(bits>=8){bytes.push((n>>>(bits-8))&255);bits-=8;}}const counter=Buffer.alloc(8);counter.writeBigUInt64BE(BigInt(Math.floor(Date.now()/30000)));const d=createHmac('sha1',Buffer.from(bytes)).update(counter).digest(),offset=d.at(-1)&15;return ((d.readUInt32BE(offset)&0x7fffffff)%1000000).toString().padStart(6,'0');}
const safe = value => [fixture.maker_email,fixture.maker_secret,fixture.reviewer_email,fixture.reviewer_secret,fixture.password].reduce((s,v)=>v?s.split(v).join('[redacted]'):s,String(value));
const browser=await chromium.launch({headless:true}); let stage='',ok=false;
async function login(page,email,secret){await page.goto(origin.origin+'/login');await page.getByLabel('Email staf',{exact:true}).fill(email);await page.getByLabel('Kata sandi',{exact:true}).fill(fixture.password);await page.locator('input[name="mfa_code"]').fill(totp(secret));await Promise.all([page.waitForURL(/\/billing$/),page.getByRole('button',{name:'Masuk ke Aluraya',exact:true}).click()]);}
async function fillEvidence(page){await page.locator('textarea[name="reason"]').fill('Uji sintetis penelaahan retur obat sesuai sumber.');await page.locator('input[name="evidence_ref"]').fill('SYNTHETIC-EVIDENCE');await page.locator('form input[type="checkbox"]').check();}
try {
 const maker=await browser.newPage({locale:'id-ID',timezoneId:'Asia/Jakarta',viewport:{width:1440,height:1000}});maker.setDefaultTimeout(25000);
 await delay(30500-Date.now()%30000);
 stage='login maker';await login(maker,fixture.maker_email,fixture.maker_secret);
 const nav=maker.getByRole('navigation',{name:'Navigasi utama'}).first();assert.equal(await nav.getByRole('link',{name:'Pelayanan farmasi'}).count(),0);assert.equal(await maker.getByRole('button',{name:'Finance',exact:true}).count(),0);
 stage='open return';await maker.getByRole('button',{name:'Retur farmasi',exact:true}).click();const href=`/billing/invoices/${fixture.invoice_id}?return_id=${fixture.return_id}`;await maker.locator(`a[href="${href}"]`).click();await maker.getByText('Referensi dari retur farmasi',{exact:true}).waitFor();await maker.getByRole('button',{name:'Tinjau kredit retur',exact:true}).click();
 stage='explicit valuation';assert.equal(await maker.getByRole('button',{name:'Ajukan untuk reviewer',exact:true}).isDisabled(),true);const vr=maker.waitForResponse(r=>r.url().includes('/return-valuation?')&&r.status()===200);await maker.getByRole('button',{name:'Periksa valuasi retur',exact:true}).click();await vr;await maker.getByText('Kredit pasien dari proporsi sumber',{exact:true}).waitFor();await fillEvidence(maker);
 stage='maker submit';const pr=maker.waitForResponse(r=>r.url().includes('/return-adjustments')&&r.request().method()==='POST');await maker.getByRole('button',{name:'Ajukan untuk reviewer',exact:true}).click();const proposal=await pr;assert.equal(proposal.status(),201);const body=await proposal.json();const id=body.item?.id ?? body.id;assert.ok(id,'proposal id');
 await maker.goto(origin.origin+'/billing');await maker.getByRole('button',{name:'Review koreksi',exact:true}).click();const makerRow=maker.locator(`[data-record-id="${id}"]`);await makerRow.waitFor();assert.equal(await makerRow.getByRole('button',{name:'Telaah keputusan koreksi'}).count(),0);
 stage='login reviewer';const reviewer=await browser.newPage({locale:'id-ID',timezoneId:'Asia/Jakarta',viewport:{width:1440,height:1000}});reviewer.setDefaultTimeout(25000);await login(reviewer,fixture.reviewer_email,fixture.reviewer_secret);await reviewer.getByRole('button',{name:'Review koreksi',exact:true}).click();const row=reviewer.locator(`[data-record-id="${id}"]`);await row.waitFor();await row.getByRole('button',{name:'Telaah keputusan koreksi'}).click();await fillEvidence(reviewer);
 stage='reviewer approve';const dr=reviewer.waitForResponse(r=>r.url().includes(`/return-adjustments/${id}/approve`)&&r.request().method()==='POST');await reviewer.getByRole('button',{name:'Catat keputusan reviewer',exact:true}).click();const decision=await dr;assert.equal(decision.status(),201);
 stage='reviewer queue refresh';await reviewer.getByRole('button',{name:'Retur farmasi',exact:true}).click();await reviewer.getByText('Retur farmasi menunggu keputusan finansial',{exact:true}).waitFor();await reviewer.waitForTimeout(1000);assert.equal(await reviewer.getByText(`Retur ${fixture.return_id}`,{exact:false}).count(),0);
 stage='mobile';await reviewer.setViewportSize({width:390,height:844});const size=await reviewer.evaluate(()=>({width:document.documentElement.scrollWidth,view:document.documentElement.clientWidth}));assert.ok(size.width<=size.view+1,'mobile layout overflows');
 console.log('PASS: separated MFA roles, real return proposal and reviewer approval, permissions, queue and mobile.');ok=true;
} catch(e){console.error('FAILED UI step:',stage,safe(e instanceof Error?e.message:'unknown'));process.exitCode=1;}
finally{await browser.close();await writeFile(path.join(root,'work/t11-return-roles-ui-done'),ok?'pass\n':'fail\n',{mode:0o600});}
