#!/usr/bin/env node
// Real UI, isolated synthetic database only; no credentials are printed.
import assert from "node:assert/strict";
import { createHmac } from "node:crypto";
import { readFile, writeFile } from "node:fs/promises";
import path from "node:path";
import { fileURLToPath } from "node:url";
const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const fixture = JSON.parse(await readFile(path.join(root, "work/t19-finance-roles-ui-fixture.json"), "utf8"));
const origin = new URL(fixture.origin);
assert.equal(origin.protocol, "http:"); assert.ok(["127.0.0.1", "localhost"].includes(origin.hostname));
assert.ok(process.env.PLAYWRIGHT_MODULE_URL?.startsWith("file://"));
const { chromium } = await import(process.env.PLAYWRIGHT_MODULE_URL);
const browser = await chromium.launch({ headless: true, ...(process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE ? { executablePath: process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE } : {}) });
let step = "start", success = false;
const contexts = [];
function totp(secret) { let bits = 0, n = 0; const bytes = [], alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567"; for (const c of secret.replace(/=+$/, "")) { const digit = alphabet.indexOf(c); assert.ok(digit >= 0); n = (n << 5) | digit; bits += 5; if (bits >= 8) { bytes.push((n >>> (bits - 8)) & 255); bits -= 8; } } const counter = Buffer.alloc(8); counter.writeBigUInt64BE(BigInt(Math.floor(Date.now()/30000))); const digest = createHmac("sha1", Buffer.from(bytes)).update(counter).digest(), offset = digest.at(-1) & 15; return ((digest.readUInt32BE(offset) & 0x7fffffff) % 1000000).toString().padStart(6,"0"); }
async function login(user, expected = "/revenue/accounting") {
  const context = await browser.newContext({ locale: "id-ID", timezoneId: "Asia/Jakarta", viewport: { width: 1440, height: 900 } }); contexts.push(context);
  const page = await context.newPage(); page.setDefaultTimeout(20000);
  await page.goto(origin.origin + "/login");
  await page.getByLabel("Email staf", { exact: true }).fill(user.email);
  await page.getByLabel("Kata sandi", { exact: true }).fill(fixture.password);
  if (user.recovery_code) { await page.locator("summary").filter({hasText:"Gunakan kode pemulihan"}).click(); await page.locator('input[name="recovery_code"]').fill(user.recovery_code); }
  else if (user.totp_secret) await page.locator('input[name="mfa_code"]').fill(totp(user.totp_secret));
  await Promise.all([page.waitForURL(url => url.pathname === expected), page.getByRole("button", { name: "Masuk ke Aluraya" }).click()]);
  return page;
}
async function accounts(page) { await page.getByRole("button", { name: "Daftar akun / COA", exact: true }).click(); await page.getByRole("heading", { name: "Daftar akun / COA", exact: true }).waitFor(); }
async function findAccount(page, code) {
  await page.locator('input[name="account_search"]').fill(code);
  await page.getByRole("button", { name: "Cari akun", exact: true }).click();
  const row = page.getByRole("row").filter({hasText:code}); await row.getByRole("button", {name:"Lihat akun",exact:true}).click();
  await page.getByRole("heading", {name:"Rincian akun",exact:true}).waitFor();
}
try {
  step = "viewer";
  const viewer = await login(fixture.viewer);
  const nav = viewer.getByRole("navigation", {name:"Navigasi utama"}).first();
  assert.deepEqual((await nav.locator("a").allTextContents()).map(s=>s.trim()), ["Finance & akuntansi", "Keamanan akun"]);
  await accounts(viewer); assert.equal(await viewer.getByRole("button",{name:"Tambah akun",exact:true}).count(),0);
  await viewer.goto(origin.origin + "/revenue"); await viewer.getByText("Akses Revenue / Finance belum diberikan untuk akun ini.").waitFor();
  await viewer.goto(origin.origin + "/revenue/accounting"); await viewer.getByRole("button",{name:"Daftar akun / COA",exact:true}).waitFor();
  step = "maker";
  const maker = await login(fixture.maker); await accounts(maker);
  await maker.getByRole("button",{name:"Tambah akun",exact:true}).click();
  await maker.locator('input[name="code"]').fill("SYN-ROLE-COA"); await maker.locator('input[name="name"]').fill("Akun sintetis role Finance");
  await maker.locator('select[name="category"]').selectOption("asset"); await maker.locator('select[name="normal_balance"]').selectOption("debit");
  await maker.getByRole("button",{name:"Simpan draft akun",exact:true}).click(); await maker.getByText("Draft akun tersimpan.").waitFor();
  assert.equal(await maker.getByRole("button",{name:"Tinjau persetujuan",exact:true}).count(),0);
  await maker.getByRole("button",{name:"Ajukan review",exact:true}).click(); await maker.locator('form').filter({hasText:"Saya telah memeriksa akun"}).locator('input[type="checkbox"]').check();
  await maker.getByRole("button",{name:"Konfirmasi pengajuan",exact:true}).click(); await maker.getByText("Akun diajukan untuk review independen.").waitFor();
  step = "reviewer";
  const reviewer = await login(fixture.reviewer); await accounts(reviewer); assert.equal(await reviewer.getByRole("button",{name:"Tambah akun",exact:true}).count(),0);
  await findAccount(reviewer,"SYN-ROLE-COA"); await reviewer.getByRole("button",{name:"Tinjau persetujuan",exact:true}).click();
  await reviewer.locator('form').filter({hasText:"Saya telah memeriksa akun"}).locator('input[type="checkbox"]').check();
  await reviewer.getByRole("button",{name:"Konfirmasi persetujuan",exact:true}).click(); await reviewer.getByText("Akun disetujui dan aktif.").waitFor();
  await reviewer.getByRole("button",{name:"Tinjau penonaktifan",exact:true}).waitFor();
  await maker.getByRole("button",{name:"Muat ulang daftar",exact:true}).click(); await findAccount(maker,"SYN-ROLE-COA");
  assert.equal(await maker.getByRole("button",{name:"Tinjau penonaktifan",exact:true}).count(),0);
  await accounts(viewer); await findAccount(viewer,"SYN-ROLE-COA");
  assert.equal(await viewer.getByRole("button",{name:"Tinjau penonaktifan",exact:true}).count(),0); assert.equal(await viewer.getByRole("button",{name:"Ubah draft",exact:true}).count(),0);
  step = "MFA enrollment";
  if (fixture.unconfigured) {
    const initial = await login(fixture.unconfigured, "/security");
    const pendingNav = initial.getByRole("navigation",{name:"Navigasi utama"}).first();
    assert.deepEqual((await pendingNav.locator("a").allTextContents()).map(s=>s.trim()),["Keamanan akun"]);
    await initial.getByRole("button",{name:"Aktifkan dua langkah",exact:true}).click();
    const secret = (await initial.locator("main code").innerText()).trim();
    await initial.locator('input[name="code"]').fill(totp(secret)); await initial.getByRole("button",{name:"Verifikasi & aktifkan",exact:true}).click();
    await initial.getByRole("button",{name:"Saya sudah menyimpan kode"}).waitFor();
    await Promise.all([initial.waitForURL(url=>url.pathname === "/revenue/accounting"),initial.getByRole("button",{name:"Saya sudah menyimpan kode"}).click()]);
  }
  console.log("PASS: scoped navigation, three-role account lifecycle, retirement boundaries, and MFA onboarding"); success = true;
} catch (error) {
  const secrets = [fixture.password, ...[fixture.viewer,fixture.maker,fixture.reviewer,fixture.unconfigured].filter(Boolean).flatMap(x=>[x.email,x.totp_secret,x.recovery_code])].filter(Boolean);
  console.error("FAILED UI step:", step, secrets.reduce((v,s)=>v.split(s).join("[redacted]"),String(error?.message ?? error))); process.exitCode = 1;
} finally {
  for (const context of contexts) await context.close(); await browser.close();
  if (success) await writeFile(path.join(root,"work/t19-finance-roles-ui-done"),"ok\n",{mode:0o600});
}
