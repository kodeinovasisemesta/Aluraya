#!/usr/bin/env node
// UI review on the isolated T19 fixture. No real finance state is modified.
import assert from "node:assert/strict";
import { createHmac } from "node:crypto";
import { readFile, writeFile } from "node:fs/promises";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { setTimeout as delay } from "node:timers/promises";
const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const fixture = JSON.parse(await readFile(path.join(root, "work/t19_period-ui-fixture.json"), "utf8"));
const url = new URL(fixture.origin);
assert.equal(url.protocol, "http:"); assert.ok(["127.0.0.1","localhost"].includes(url.hostname));
assert.ok(process.env.PLAYWRIGHT_MODULE_URL?.startsWith("file://"));
const { chromium } = await import(process.env.PLAYWRIGHT_MODULE_URL);
const secrets=[fixture.email,fixture.password,fixture.totp_secret,fixture.reviewer_email,fixture.reviewer_totp_secret];
const safe=value=>secrets.reduce((text,secret)=>secret?text.split(secret).join("[redacted]"):text,String(value));
function totp(secret) {
  const alphabet="ABCDEFGHIJKLMNOPQRSTUVWXYZ234567"; let bits=0, n=0, bytes=[];
  for(const c of secret.replace(/=+$/,"")) { n=(n<<5)|alphabet.indexOf(c); bits+=5; if(bits>=8){bytes.push((n>>>(bits-8))&255);bits-=8;} }
  const counter=Buffer.alloc(8); counter.writeBigUInt64BE(BigInt(Math.floor(Date.now()/30000)));
  const d=createHmac("sha1",Buffer.from(bytes)).update(counter).digest(),offset=d.at(-1)&15;
  return ((d.readUInt32BE(offset)&0x7fffffff)%1000000).toString().padStart(6,"0");
}
const browser=await chromium.launch({headless:true}), contexts=[];
let step="", completed=false;
async function login(email, secret) {
  const context=await browser.newContext({locale:"id-ID",timezoneId:"Asia/Jakarta",viewport:{width:1440,height:1000}});contexts.push(context);
  const page=await context.newPage();page.setDefaultTimeout(20000);
  await page.goto(url.origin+"/login"); await page.getByLabel("Email staf",{exact:true}).fill(email);
  await page.getByLabel("Kata sandi",{exact:true}).fill(fixture.password);
  await page.locator('input[name="mfa_code"]').fill(totp(secret));
  await Promise.all([page.waitForURL(/\/workspace$/),page.getByRole("button",{name:"Masuk ke Aluraya",exact:true}).click()]); return page;
}
async function enter(page) {
  await page.goto(url.origin+"/revenue/accounting");
  await page.getByRole("button",{name:"Periode akuntansi",exact:true}).click();
  await page.getByRole("heading",{name:"Periode akuntansi",exact:true}).waitFor();
}
async function find(page,code) {
  await page.locator('input[name="period_search"]').fill(code);await page.getByRole("button",{name:"Cari periode",exact:true}).click();
  await page.getByRole("row").filter({hasText:code}).getByRole("button",{name:"Lihat periode",exact:true}).click();
  await page.getByRole("heading",{name:"Rincian periode",exact:true}).waitFor();
}
function form(page,button){return page.locator("form").filter({has:page.getByRole("button",{name:button,exact:true})});}
async function post(page,name,path) {
  const f=form(page,name);const [response]=await Promise.all([page.waitForResponse(r=>r.request().method()==="POST"&&r.url().includes(path)),f.getByRole("button",{name,exact:true}).click()]);
  assert.ok([200,201].includes(response.status()),step+" HTTP "+response.status());
}
const code="SYN_UI_PERIOD_"+Date.now();
try {
  await delay(30500-Date.now()%30000);
  step="login maker"; const maker=await login(fixture.email,fixture.totp_secret);await enter(maker);
  step="date validation and guard";await maker.getByRole("button",{name:"Tambah periode",exact:true}).click();
  const editor=form(maker,"Simpan draft periode");await editor.locator('input[name="code"]').fill(code);
  await editor.locator('input[name="name"]').fill("Periode simulasi UI");
  await editor.locator('input[name="start_date"]').fill("2040-02-29");await editor.locator('input[name="end_date"]').fill("2040-02-28");
  await editor.getByRole("button",{name:"Simpan draft periode",exact:true}).click();
  await maker.getByText("Periksa kode, nama, tanggal mulai dan tanggal akhir periode. Akhir tidak boleh sebelum awal.",{exact:true}).waitFor();
  await editor.locator('input[name="end_date"]').fill("2040-02-29");
  maker.once("dialog",dialog=>dialog.dismiss());await maker.getByRole("button",{name:"Antrean posting",exact:true}).click();
  assert.equal(await editor.locator('input[name="code"]').inputValue(),code);
  await post(maker,"Simpan draft periode","/finance/periods"); await maker.getByText("Draft periode tersimpan.",{exact:true}).waitFor();
  step="submit";await maker.getByRole("button",{name:"Ajukan review",exact:true}).click();await form(maker,"Konfirmasi pengajuan").locator('input[type="checkbox"]').check();
  await post(maker,"Konfirmasi pengajuan","/submit");await maker.getByText("Periode diajukan untuk review independen.",{exact:true}).waitFor();
  assert.equal(await maker.getByRole("button",{name:"Tinjau persetujuan",exact:true}).isDisabled(),true);
  step="reviewer";const reviewer=await login(fixture.reviewer_email,fixture.reviewer_totp_secret);await enter(reviewer);await find(reviewer,code);
  step="return";await reviewer.getByRole("button",{name:"Kembalikan untuk perbaikan",exact:true}).click();
  const ret=form(reviewer,"Konfirmasi pengembalian");await ret.locator('textarea[name="reason"]').fill("Simulasi perbaikan nama dan tanggal periode.");await ret.locator('input[type="checkbox"]').check();
  await post(reviewer,"Konfirmasi pengembalian","/return");await reviewer.getByText("Periode dikembalikan ke draft untuk diperbaiki.",{exact:true}).waitFor();
  step="revise resubmit";await enter(maker);await find(maker,code);await maker.getByRole("button",{name:"Ubah draft",exact:true}).click();
  const edit=form(maker,"Simpan draft periode");await edit.locator('input[name="name"]').fill("Periode simulasi UI diperbaiki");
  const [patch]=await Promise.all([maker.waitForResponse(r=>r.request().method()==="PATCH"&&r.url().includes("/finance/periods/")),edit.getByRole("button",{name:"Simpan draft periode",exact:true}).click()]);assert.equal(patch.status(),200);
  await maker.getByText("Draft periode diperbarui.",{exact:true}).waitFor();await maker.getByRole("button",{name:"Ajukan review",exact:true}).click();
  await form(maker,"Konfirmasi pengajuan").locator('input[type="checkbox"]').check();await post(maker,"Konfirmasi pengajuan","/submit");
  step="approve";await enter(reviewer);await find(reviewer,code);await reviewer.getByRole("button",{name:"Tinjau persetujuan",exact:true}).click();
  await form(reviewer,"Konfirmasi persetujuan").locator('input[type="checkbox"]').check();await post(reviewer,"Konfirmasi persetujuan","/approve");
  await reviewer.getByText("Periode disetujui dan terbuka sebagai metadata.",{exact:true}).waitFor();
  step="cancel";await reviewer.getByRole("button",{name:"Tinjau pembatalan penetapan",exact:true}).click();const cancel=form(reviewer,"Konfirmasi pembatalan penetapan");
  await cancel.locator('textarea[name="reason"]').fill("Simulasi pembatalan penetapan periode.");await cancel.locator('input[type="checkbox"]').check();
  await post(reviewer,"Konfirmasi pembatalan penetapan","/cancel");await reviewer.getByText("Penetapan periode dibatalkan dengan alasan dan riwayat.",{exact:true}).waitFor();
  step="history mobile";await reviewer.getByRole("heading",{name:"Riwayat periode",exact:true}).waitFor();
  await reviewer.getByText("Dikembalikan untuk perbaikan",{exact:false}).first().waitFor();
  await reviewer.getByText("v7 · Penetapan dibatalkan",{exact:false}).first().waitFor();
  await reviewer.setViewportSize({width:390,height:844});const size=await reviewer.evaluate(()=>({width:document.documentElement.scrollWidth,view:document.documentElement.clientWidth}));assert.ok(size.width<=size.view+1,"No page overflow on mobile");
  console.log("PASS: browser periods date validation, guard, review, return, revise, approve, cancellation, history and mobile390.");completed=true;
} catch(error){console.error("FAILED UI step:",step,safe(error instanceof Error?error.message:"unknown"));process.exitCode=1;}
finally{await Promise.all(contexts.map(c=>c.close()));await browser.close();if(completed)await writeFile(path.join(root,"work/t19_period-ui-done"),fixture.database+"\n",{mode:0o600});}
