#!/usr/bin/env node
// Browser review runs only against the isolated synthetic fixture.
import assert from "node:assert/strict";
import { createHmac } from "node:crypto";
import { readFile, writeFile } from "node:fs/promises";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { setTimeout as delay } from "node:timers/promises";
const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const fixture = JSON.parse(await readFile(path.join(root, "work/t19_journal-ui-fixture.json"), "utf8"));
const url = new URL(fixture.origin);
assert.equal(url.protocol, "http:"); assert.ok(["127.0.0.1", "localhost"].includes(url.hostname));
assert.ok(process.env.PLAYWRIGHT_MODULE_URL?.startsWith("file://"));
const { chromium } = await import(process.env.PLAYWRIGHT_MODULE_URL);
const secrets = [fixture.email, fixture.password, fixture.totp_secret, fixture.reviewer_email, fixture.reviewer_totp_secret];
const safe = value => secrets.reduce((text, secret) => secret ? text.split(secret).join("[redacted]") : text, String(value));
function totp(secret) {
  const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567"; let bits = 0, n = 0, bytes = [];
  for (const c of secret.replace(/=+$/, "")) { n = (n << 5) | alphabet.indexOf(c); bits += 5; if (bits >= 8) { bytes.push((n >>> (bits - 8)) & 255); bits -= 8; } }
  const counter = Buffer.alloc(8); counter.writeBigUInt64BE(BigInt(Math.floor(Date.now() / 30000)));
  const d = createHmac("sha1", Buffer.from(bytes)).update(counter).digest(), offset = d.at(-1) & 15;
  return ((d.readUInt32BE(offset) & 0x7fffffff) % 1000000).toString().padStart(6, "0");
}
const browser = await chromium.launch({ headless: true }), contexts = [];
let step = "", completed = false;
async function login(email, secret) {
  const context = await browser.newContext({ locale: "id-ID", timezoneId: "Asia/Jakarta", viewport: { width: 1440, height: 1000 } }); contexts.push(context);
  const page = await context.newPage(); page.setDefaultTimeout(20000);
  await page.goto(url.origin + "/login"); await page.getByLabel("Email staf", { exact: true }).fill(email);
  await page.getByLabel("Kata sandi", { exact: true }).fill(fixture.password);
  await page.locator('input[name="mfa_code"]').fill(totp(secret));
  await Promise.all([page.waitForURL(/\/workspace$/), page.getByRole("button", { name: "Masuk ke Aluraya", exact: true }).click()]); return page;
}
async function enter(page) {
  await page.goto(url.origin + "/revenue/accounting");
  await page.getByRole("button", { name: "Jurnal draft", exact: true }).click();
  await page.getByRole("heading", { name: "Jurnal draft dari intent Finance", exact: true }).waitFor();
}
const form = (page, button) => page.locator("form").filter({ has: page.getByRole("button", { name: button, exact: true }) });
async function post(page, name, path) {
  const f = form(page, name); const [response] = await Promise.all([page.waitForResponse(r => r.request().method() === "POST" && r.url().includes(path)), f.getByRole("button", { name, exact: true }).click()]);
  assert.ok([200, 201].includes(response.status()), step + " HTTP " + response.status()); return response.json();
}
async function findJournal(page, id) {
  await enter(page); const list = page.getByRole("heading", { name: "Jurnal draft dari intent Finance", exact: true }).locator("..");
  for (let i = 0; i < 12; i++) {
    await list.getByText("Memuat jurnal…", { exact: true }).waitFor({ state: "hidden" });
    const row = list.locator(`[data-journal-id="${id}"]`);
    if (await row.count()) { await row.getByRole("button", { name: "Lihat jurnal", exact: true }).click(); await page.getByRole("heading", { name: "Rincian jurnal draft", exact: true }).waitFor(); return; }
    const next = list.getByRole("button", { name: "Berikutnya", exact: true }); if (await next.isDisabled()) break;
    await next.click(); await list.getByText("Memuat jurnal…", { exact: true }).waitFor({ state: "hidden" });
  }
  throw new Error("Synthetic journal not found on available pages");
}
async function chooseSource(page) {
  const panel = page.getByRole("heading", { name: "Siapkan draft jurnal", exact: true }).locator("..");
  for (let i = 0; i < 12; i++) {
    await panel.getByText("Memuat sumber…", { exact: true }).waitFor({ state: "hidden" });
    const item = panel.locator(`[data-source-id="${fixture.journal_spare_intent_id}"]`);
    if (await item.count()) { await item.getByRole("button", { name: "Pilih sumber", exact: true }).click(); return panel; }
    const next = panel.getByRole("button", { name: "Berikutnya", exact: true }).first(); if (await next.isDisabled()) break;
    await next.click(); await panel.getByText("Memuat sumber…", { exact: true }).waitFor({ state: "hidden" });
  }
  throw new Error("Synthetic intent not found on available pages");
}
async function createDraft(page, guard) {
  await page.getByRole("button", { name: "Siapkan jurnal dari intent", exact: true }).click();
  const panel = await chooseSource(page);
  await panel.getByText("Sumber terpilih", { exact: false }).waitFor();
  const f = form(page, "Simpan draft jurnal"), period = f.locator('select[name="period_id"]');
  await period.locator(`option[value="${fixture.journal_period_id}"]`).waitFor({ state: "attached" }); await period.selectOption(fixture.journal_period_id);
  await f.locator('input[name="accounting_date"]').fill(fixture.journal_accounting_date);
  await f.locator('input[name="evidence_ref"]').fill("SYN-UI-EVIDENCE");
  await f.locator('textarea[name="reason"]').fill("Pemeriksaan jurnal sintetis tanpa transaksi nyata.");
  if (guard) {
    page.once("dialog", dialog => dialog.dismiss()); await page.getByRole("button", { name: "Periode akuntansi", exact: true }).click();
    assert.equal(await f.locator('input[name="evidence_ref"]').inputValue(), "SYN-UI-EVIDENCE");
    page.once("dialog", dialog => dialog.dismiss()); await panel.getByRole("button", { name: "Penerimaan & koreksi", exact: true }).click();
    assert.ok(await panel.locator(`[data-source-id="${fixture.journal_spare_intent_id}"]`).count());
  }
  const saved = await post(page, "Simpan draft jurnal", "/finance/journals");
  await page.getByText("Draft jurnal tersimpan; belum diposting ke buku besar.", { exact: true }).waitFor(); return saved.item.id;
}
try {
  await delay(30500 - Date.now() % 30000);
  step = "login maker and reviewer"; const maker = await login(fixture.email, fixture.totp_secret), reviewer = await login(fixture.reviewer_email, fixture.reviewer_totp_secret);
  // A prior interrupted test may have committed a draft. Complete its safe
  // return/cancel before recreating the same synthetic source; never delete it.
  const priorResponse = await maker.context().request.get(url.origin + `/api/backend/finance/journals?source_kind=intent&source_id=${fixture.journal_spare_intent_id}`);
  assert.equal(priorResponse.status(), 200); const prior = (await priorResponse.json()).items.filter(item => item.status !== "cancelled");
  for (const item of prior) {
    if (item.status === "submitted") {
      await findJournal(reviewer, item.id); await reviewer.getByRole("button", { name: "Kembalikan untuk perbaikan", exact: true }).click();
      const ret = form(reviewer, "Konfirmasi pengembalian"); await ret.locator('textarea[name="reason"]').fill("Pemulihan pengujian sintetis yang terhenti."); await ret.locator('input[type="checkbox"]').check();
      await post(reviewer, "Konfirmasi pengembalian", "/return");
    } else assert.equal(item.status, "draft", "Previously approved fixture cannot be reset");
    await findJournal(maker, item.id); await maker.getByRole("button", { name: "Batalkan draft", exact: true }).click();
    const cancel = form(maker, "Konfirmasi pembatalan draft"); await cancel.locator('textarea[name="reason"]').fill("Pemulihan draft sintetis pengujian yang terhenti."); await cancel.locator('input[type="checkbox"]').check();
    await post(maker, "Konfirmasi pembatalan draft", "/cancel");
  }
  await enter(maker);
  step = "create and guard"; let id = await createDraft(maker, true);
  step = "cancel draft"; await maker.getByRole("button", { name: "Batalkan draft", exact: true }).click();
  const cancel = form(maker, "Konfirmasi pembatalan draft"); await cancel.locator('textarea[name="reason"]').fill("Pembatalan draft sintetis untuk uji ulang sumber."); await cancel.locator('input[type="checkbox"]').check();
  await post(maker, "Konfirmasi pembatalan draft", "/cancel"); await maker.getByText("Draft dibatalkan; ini bukan pembalikan buku besar.", { exact: true }).waitFor();
  step = "recreate same source"; id = await createDraft(maker, false);
  step = "submit"; await maker.getByRole("button", { name: "Ajukan review", exact: true }).click(); await form(maker, "Konfirmasi pengajuan").locator('input[type="checkbox"]').check();
  await post(maker, "Konfirmasi pengajuan", "/submit"); await maker.getByText("Draft diajukan untuk review independen.", { exact: true }).waitFor();
  assert.equal(await maker.getByRole("button", { name: "Tinjau persetujuan", exact: true }).isDisabled(), true);
  step = "reviewer examines journal"; await findJournal(reviewer, id);
  step = "return"; await reviewer.getByRole("button", { name: "Kembalikan untuk perbaikan", exact: true }).click(); const ret = form(reviewer, "Konfirmasi pengembalian");
  await ret.locator('textarea[name="reason"]').fill("Simulasi koreksi bukti jurnal oleh reviewer."); await ret.locator('input[type="checkbox"]').check();
  await post(reviewer, "Konfirmasi pengembalian", "/return"); await reviewer.getByText("Jurnal dikembalikan ke draft.", { exact: true }).waitFor();
  step = "edit and resubmit"; await findJournal(maker, id); await maker.getByRole("button", { name: "Ubah draft", exact: true }).click();
  const edit = form(maker, "Simpan perubahan draft"); await edit.locator('input[name="evidence_ref"]').fill("SYN-UI-REVISED");
  const [edited] = await Promise.all([maker.waitForResponse(r => r.request().method() === "PATCH" && r.url().includes("/finance/journals/")), edit.getByRole("button", { name: "Simpan perubahan draft", exact: true }).click()]); assert.equal(edited.status(), 200);
  await maker.getByText("Draft jurnal diperbarui.", { exact: true }).waitFor(); await maker.getByRole("button", { name: "Ajukan review", exact: true }).click();
  await form(maker, "Konfirmasi pengajuan").locator('input[type="checkbox"]').check(); await post(maker, "Konfirmasi pengajuan", "/submit");
  step = "approve"; await findJournal(reviewer, id); await reviewer.getByRole("button", { name: "Tinjau persetujuan", exact: true }).click();
  await form(reviewer, "Konfirmasi persetujuan").locator('input[type="checkbox"]').check(); await post(reviewer, "Konfirmasi persetujuan", "/approve");
  await reviewer.getByText("Draft disetujui; belum diposting ke buku besar.", { exact: true }).waitFor();
  step = "history and mobile"; await reviewer.getByRole("heading", { name: "Riwayat jurnal", exact: true }).waitFor();
  await reviewer.getByText("Dikembalikan untuk perbaikan", { exact: false }).first().waitFor();
  await reviewer.setViewportSize({ width: 390, height: 844 }); const size = await reviewer.evaluate(() => ({ width: document.documentElement.scrollWidth, view: document.documentElement.clientWidth })); assert.ok(size.width <= size.view + 1, "No page overflow on mobile");
  console.log("PASS: browser journal source, guard, cancellation/recreate, independent return, correction, approval, history and mobile390."); completed = true;
} catch (error) { console.error("FAILED UI step:", step, safe(error instanceof Error ? error.message : "unknown")); process.exitCode = 1; }
finally { await Promise.all(contexts.map(c => c.close())); await browser.close(); if (completed) await writeFile(path.join(root, "work/t19_journal-ui-done"), fixture.database + "\n", { mode: 0o600 }); }
