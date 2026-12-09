#!/usr/bin/env node
// Requires the isolated T07 fixture started with --ui-review.
import assert from "node:assert/strict";
import { createHmac, randomUUID } from "node:crypto";
import { readFile, writeFile } from "node:fs/promises";
import path from "node:path";
import { fileURLToPath } from "node:url";

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const fixture = JSON.parse(await readFile(path.join(root, "work/t07-ui-fixture.json"), "utf8"));
assert.match(fixture.database, /^aluraya_t07_\d+_[a-f0-9]+_test$/);
const origin = new URL(fixture.origin);
assert.ok(["127.0.0.1", "localhost"].includes(origin.hostname));
assert.ok(process.env.PLAYWRIGHT_MODULE_URL?.startsWith("file://"));
const { chromium } = await import(process.env.PLAYWRIGHT_MODULE_URL);
const browser = await chromium.launch({ headless: true, ...(process.env.PLAYWRIGHT_EXECUTABLE_PATH ? { executablePath: process.env.PLAYWRIGHT_EXECUTABLE_PATH } : {}) });
const page = await browser.newPage({ locale: "id-ID", timezoneId: "Asia/Jakarta", viewport: { width: 1440, height: 950 } });
page.setDefaultTimeout(25000);
const errors = [];
page.on("pageerror", e => errors.push(e.message));
const totp = secret => {
  const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567", bytes = [];
  let bits = 0, value = 0;
  for (const c of secret.replace(/=+$/, "")) {
    const digit = alphabet.indexOf(c); assert.ok(digit >= 0);
    value = (value << 5) | digit; bits += 5;
    if (bits >= 8) { bytes.push((value >>> (bits - 8)) & 255); bits -= 8; }
  }
  const counter = Buffer.alloc(8); counter.writeBigUInt64BE(BigInt(Math.floor(Date.now() / 30000)));
  const digest = createHmac("sha1", Buffer.from(bytes)).update(counter).digest(), offset = digest.at(-1) & 15;
  return ((digest.readUInt32BE(offset) & 0x7fffffff) % 1000000).toString().padStart(6, "0");
};
const visible = async locator => await locator.waitFor({ state: "visible" });

async function reviewConditionPublication() {
  const region = page.getByRole("region", { name: "Diagnosis akhir SATUSEHAT", exact: true });
  const refresh = region.getByRole("button", { name: "Muat ulang status diagnosis" });
  await visible(region.getByText("Konektor sandbox SATUSEHAT belum aktif untuk fasilitas ini."));
  assert.equal(await region.getByRole("button", { name: "Tinjau diagnosis" }).count(), 0);
  console.log("PASS dokter melihat status lokal diagnosis dokumen akhir dengan konektor nonaktif");

  const target = origin.origin + "/api/backend/emr/encounters/" + fixture.sample_encounter_id + "/satusehat/conditions";
  const remoteEncounter = randomUUID(), remoteCondition = randomUUID();
  const key = randomUUID(), tokens = ["1", "2", "3"].map(digit => digit.repeat(64));
  const item = {
    diagnosis_key: key, code: "Z00.0", role: "primary", display: "Diagnosis uji",
    snomed_code: "185349003", snomed_display: "Terminologi uji", review_token: tokens[0],
    can_send: true, can_reconcile: false, status: "not_sent", blockers: [],
  };
  const second = { ...item, diagnosis_key: randomUUID(), role: "secondary", code: "R50.9", display: "Diagnosis pembanding",
    can_send: false, blockers: ["terminology_unmapped"] };
  let current = { ...item };
  const commands = [];
  await page.route(target, async route => {
    const req = route.request();
    if (req.method() === "POST") {
      const body = req.postDataJSON();
      commands.push({ body, hasCSRF: !!(await req.headerValue("X-CSRF-Token")) });
      current = body.action === "send"
        ? { ...item, can_send: false, can_reconcile: true, review_token: tokens[1], status: "unknown", result_code: "unknown" }
        : { ...item, can_send: false, can_reconcile: false, review_token: tokens[2], status: "accepted", result_code: "found", partner_id: remoteCondition, partner_version: "2" };
    }
    await route.fulfill({ json: {
      mode: "sandbox", document_id: fixture.sample_document_id, finalized_at: "2026-01-12T07:30:00Z",
      encounter_partner_id: remoteEncounter, blockers: [], items: [current, second],
    } });
  });
  try {
    await refresh.click();
    const primary = region.getByRole("region", { name: "Diagnosis utama Z00.0" });
    const secondary = region.getByRole("region", { name: "Diagnosis sekunder R50.9" });
    await visible(secondary.getByText("Pemetaan ICD-10 dan SNOMED CT pada diagnosis final perlu ditinjau."));
    assert.equal(await secondary.getByRole("button", { name: "Tinjau diagnosis" }).count(), 0);
    const review = primary.getByRole("button", { name: "Tinjau diagnosis" });
    await review.click();
    const dialog = page.getByRole("dialog", { name: "Tinjau pengiriman diagnosis" });
    await visible(dialog.getByText(remoteEncounter));
    await visible(dialog.getByText("Z00.0 · Diagnosis uji"));
    await visible(dialog.getByText("185349003 · Terminologi uji"));
    await dialog.getByRole("button", { name: "Batal" }).click();
    assert.deepEqual(commands, []);
    await review.click();
    await dialog.getByRole("button", { name: "Kirim diagnosis ke sandbox" }).click();
    await visible(primary.getByText("Penerimaan belum terkonfirmasi"));
    assert.equal(await review.count(), 0);
    await primary.getByRole("button", { name: "Periksa penerimaan diagnosis" }).click();
    await visible(primary.getByText("Diagnosis terkonfirmasi di sandbox"));
    await visible(primary.getByText(remoteCondition));
    assert.equal(await secondary.getByText(remoteCondition).count(), 0);
    assert.equal(await primary.getByRole("button").count(), 0);
    assert.deepEqual(commands, [
      { body: { action: "send", diagnosis_key: key, review_token: tokens[0] }, hasCSRF: true },
      { body: { action: "reconcile", diagnosis_key: key, review_token: tokens[1] }, hasCSRF: true },
    ]);
    await page.setViewportSize({ width: 390, height: 844 });
    assert.equal(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth), true);
    // Keep the title below the pinned patient context when capturing the panel.
    await region.evaluate(element => element.scrollIntoView({ block: "end", behavior: "instant" }));
    await region.screenshot({ path: path.join(root, "work/diagnosis-condition-sandbox-mobile.png") });
    await page.setViewportSize({ width: 1440, height: 950 });
    console.log("PASS dokter meninjau pasangan kode dan mengonfirmasi satu diagnosis melalui rekonsiliasi sandbox simulasi");
  } finally {
    await page.unroute(target);
  }
}

async function reviewEncounterFinish() {
  const region = page.getByRole("region", { name: "Penutupan kunjungan SATUSEHAT", exact: true });
  const refresh = region.getByRole("button", { name: "Muat ulang status penutupan" });
  await visible(region.getByText("Konektor sandbox SATUSEHAT belum aktif untuk fasilitas ini."));
  assert.equal(await region.getByRole("button", { name: "Tinjau penutupan" }).count(), 0);
  const target = origin.origin + "/api/backend/emr/encounters/" + fixture.sample_encounter_id + "/satusehat/finished";
  const departureTarget = origin.origin + "/api/backend/emr/encounters/" + fixture.sample_encounter_id + "/satusehat/departure";
  const correctionTarget = departureTarget + "/corrections";
  const publicationTarget = departureTarget + "/publication";
  const partnerID = randomUUID(), conditionID = randomUUID();
  const tokens = ["4", "5", "6"].map(value => value.repeat(64));
  const commands = [];
  let current = { mode: "sandbox", status: "not_sent", blockers: ["departure_missing"], can_send: false, can_reconcile: false, can_record_departure: true,
    review_token: tokens[0], partner_id: partnerID, completed_at: "2026-01-12T07:30:00Z",
    diagnoses: [{ code: "Z00.0", role: "primary", partner_id: conditionID }] };
  let departureCommand;
  let correctionCommand;
  const remoteCommands = [];
  const preflightFailures = [
    { status: 422, code: "SATUSEHAT_PREFLIGHT_REVIEW", message: "Data Encounter atau durasi di sandbox perlu ditelaah sebelum koreksi dapat dikirim." },
    { status: 503, code: "SATUSEHAT_PREFLIGHT_UNAVAILABLE", message: "Pemeriksaan Encounter di sandbox belum tersedia. Coba lagi setelah koneksi tersedia." },
  ];
  const remoteTokens = ["8", "9", "a"].map(value => value.repeat(64));
  let remote = { mode: "sandbox", status: "not_sent", blockers: ["no_change"], can_send: false, can_reconcile: false,
    review_token: remoteTokens[0], partner_id: partnerID, partner_version: "4", remote_departed_at: "2026-01-12T08:00:00Z",
    local_departed_at: "2026-01-12T08:00:00Z" };
  const actorID = randomUUID();
  await page.route(departureTarget, async route => {
    departureCommand = route.request().postDataJSON();
    current = { ...current, blockers: [], can_record_departure: false, can_send: true, departed_at: departureCommand.departed_at };
    await route.fulfill({ json: current });
  });
  await page.route(target, async route => {
    if (route.request().method() === "POST") {
      const body = route.request().postDataJSON();
      commands.push({ body, hasCSRF: !!(await route.request().headerValue("X-CSRF-Token")) });
      current = body.action === "send"
        ? { ...current, status: "unknown", can_send: false, can_reconcile: true, review_token: tokens[1] }
        : { ...current, status: "accepted", can_reconcile: false, can_correct_departure: true, review_token: tokens[2], partner_version: "4" };
    }
    await route.fulfill({ json: current });
  });
  await page.route(correctionTarget, async route => {
    if (route.request().method() === "POST") {
      correctionCommand = route.request().postDataJSON();
      current = { ...current, departed_at: correctionCommand.departed_at, departure_revision: 2,
        blockers: ["partner_correction_required"], can_send: false, review_token: "7".repeat(64) };
      remote = { ...remote, blockers: [], can_send: true, local_departed_at: correctionCommand.departed_at };
      await route.fulfill({ json: current });
      return;
    }
    await route.fulfill({ json: { items: [
      { revision: 1, departed_at: "2026-01-12T08:00:00Z", recorded_by: actorID, recorded_at: "2026-01-12T09:00:00Z", reason: "" },
      { revision: 2, departed_at: "2026-01-12T08:15:00Z", recorded_by: actorID, recorded_at: "2026-01-12T09:30:00Z", reason: "Koreksi waktu berdasarkan catatan unit" },
    ] } });
  });
  await page.route(publicationTarget, async route => {
    if (route.request().method() === "POST") {
      const body = route.request().postDataJSON();
      remoteCommands.push({ body, hasCSRF: !!(await route.request().headerValue("X-CSRF-Token")) });
      if (body.action === "send") {
        if (preflightFailures.length) {
          const failure = preflightFailures.shift();
          await route.fulfill({ status: failure.status, json: { error: { code: failure.code, message: failure.message } } });
          return;
        }
        remote = { ...remote, status: "unknown", can_send: false, can_reconcile: true, review_token: remoteTokens[1] };
      } else {
        remote = { ...remote, status: "accepted", can_send: false, can_reconcile: false,
          remote_departed_at: remote.local_departed_at, partner_version: "5", review_token: remoteTokens[2] };
        current = { ...current, blockers: [], partner_version: "5" };
      }
    }
    await route.fulfill({ json: remote });
  });
  try {
    await refresh.click();
    const button = region.getByRole("button", { name: "Tinjau penutupan" });
    await region.getByLabel("Waktu pasien meninggalkan fasilitas").fill("2026-01-12T15:00");
    await region.getByRole("checkbox").check();
    await region.getByRole("button", { name: "Simpan waktu pasien keluar" }).click();
    await visible(region.getByText("Waktu pasien meninggalkan fasilitas", { exact: true }));
    assert.equal(departureCommand.review_token, tokens[0]);
    assert.equal(departureCommand.departed_at, "2026-01-12T08:00:00.000Z");
    await button.click();
    const dialog = page.getByRole("dialog", { name: "Tinjau penutupan kunjungan" });
    await visible(dialog.getByText(partnerID));
    await visible(dialog.getByText("Diagnosis utama · Z00.0"));
    await visible(dialog.getByText("ID Condition " + conditionID));
    await visible(dialog.getByText("Waktu pasien meninggalkan fasilitas"));
    await dialog.getByRole("button", { name: "Batal" }).click();
    assert.deepEqual(commands, []);
    await button.click();
    await dialog.getByRole("button", { name: "Kirim penutupan ke sandbox" }).click();
    await visible(region.getByText("Penerimaan belum terkonfirmasi. Periksa status Encounter di sandbox."));
    assert.equal(await button.count(), 0);
    await region.getByRole("button", { name: "Periksa penutupan di sandbox" }).click();
    await visible(region.getByText("Penutupan Encounter terkonfirmasi di sandbox."));
    assert.deepEqual(commands, [
      { body: { action: "send", review_token: tokens[0] }, hasCSRF: true },
      { body: { action: "reconcile", review_token: tokens[1] }, hasCSRF: true },
    ]);
    await region.getByRole("button", { name: "Koreksi waktu kepulangan" }).click();
    await region.getByLabel("Waktu kepulangan yang benar", { exact: true }).fill("2026-01-12T15:15");
    await region.getByLabel("Alasan koreksi").fill("Koreksi waktu berdasarkan catatan unit");
    await region.getByRole("checkbox").check();
    await region.getByRole("button", { name: "Simpan koreksi waktu" }).click();
    await visible(region.getByText("Koreksi waktu kepulangan tersimpan."));
    await visible(region.getByText(/Waktu kepulangan telah berubah setelah penutupan dikirim/));
    assert.deepEqual(correctionCommand, { departed_at: "2026-01-12T08:15:00.000Z", reason: "Koreksi waktu berdasarkan catatan unit", review_token: tokens[2] });
    await region.getByRole("button", { name: "Lihat riwayat kepulangan" }).click();
    const history = region.getByRole("region", { name: "Riwayat waktu kepulangan" });
    await visible(history.getByText("Koreksi waktu berdasarkan catatan unit"));
    assert.equal(await history.getByText(new RegExp(actorID)).count(), 2);
    const publication = region.getByRole("region", { name: "Koreksi kepulangan SATUSEHAT" });
    await publication.getByRole("button", { name: "Tinjau koreksi ke sandbox" }).click();
    const correctionDialog = page.getByRole("dialog", { name: "Tinjau koreksi kepulangan" });
    await visible(correctionDialog.getByText(partnerID));
    await visible(correctionDialog.getByText("Waktu pada bukti mitra"));
    await visible(correctionDialog.getByText("Waktu kepulangan terkini"));
    await correctionDialog.getByRole("button", { name: "Batal" }).click();
    assert.deepEqual(remoteCommands, []);
    for (const message of [
      "Data Encounter atau durasi di sandbox perlu ditelaah sebelum koreksi dapat dikirim.",
      "Pemeriksaan Encounter di sandbox belum tersedia. Coba lagi setelah koneksi tersedia.",
    ]) {
      await publication.getByRole("button", { name: "Tinjau koreksi ke sandbox" }).click();
      await correctionDialog.getByRole("button", { name: "Kirim koreksi ke sandbox" }).click();
      await visible(publication.getByText(message, { exact: true }));
      await visible(publication.getByRole("button", { name: "Tinjau koreksi ke sandbox" }));
      assert.equal(await publication.getByRole("button", { name: "Periksa koreksi di sandbox" }).count(), 0);
    }
    await publication.getByRole("button", { name: "Tinjau koreksi ke sandbox" }).click();
    await correctionDialog.getByRole("button", { name: "Kirim koreksi ke sandbox" }).click();
    await visible(publication.getByText("Penerimaan koreksi belum terkonfirmasi."));
    assert.equal(await publication.getByRole("button", { name: "Tinjau koreksi ke sandbox" }).count(), 0);
    await publication.getByRole("button", { name: "Periksa koreksi di sandbox" }).click();
    await visible(publication.getByText("Koreksi waktu kepulangan terkonfirmasi di sandbox."));
    assert.deepEqual(remoteCommands, [
      { body: { action: "send", review_token: remoteTokens[0] }, hasCSRF: true },
      { body: { action: "send", review_token: remoteTokens[0] }, hasCSRF: true },
      { body: { action: "send", review_token: remoteTokens[0] }, hasCSRF: true },
      { body: { action: "reconcile", review_token: remoteTokens[1] }, hasCSRF: true },
    ]);
    remote = { ...remote, status: "needs_review", can_send: false, can_reconcile: true, review_token: "b".repeat(64) };
    await publication.getByRole("button", { name: "Muat ulang status koreksi" }).click();
    await visible(publication.getByText("Hasil mitra memerlukan telaah petugas integrasi."));
    await visible(publication.getByText("Petugas integrasi dapat memeriksa versi Encounter, durasi, serta waktu akhir lokasi dan kelas pada data mitra."));
    assert.equal(await publication.getByRole("button", { name: "Tinjau koreksi ke sandbox" }).count(), 0);
    remote = { ...remote, status: "accepted", can_reconcile: false };
    await publication.getByRole("button", { name: "Muat ulang status koreksi" }).click();
    await visible(publication.getByText("Koreksi waktu kepulangan terkonfirmasi di sandbox."));
    await page.setViewportSize({ width: 390, height: 844 });
    assert.equal(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth), true);
    await region.evaluate(element => element.scrollIntoView({ block: "end", behavior: "instant" }));
    await region.screenshot({ path: path.join(root, "work/penutupan-encounter-sandbox-mobile.png") });
    await page.setViewportSize({ width: 1440, height: 950 });
    console.log("PASS dokter meninjau penutupan dan memeriksa respons tertunda pada Encounter sandbox simulasi");
  } finally {
    await page.unroute(target);
    await page.unroute(departureTarget);
    await page.unroute(correctionTarget);
    await page.unroute(publicationTarget);
  }
}

try {
  const wait = Math.max(0, new Date(fixture.mfa_reuse_after).getTime() - Date.now() + 100);
  if (wait) await new Promise(resolve => setTimeout(resolve, wait));
  await new Promise(resolve => setTimeout(resolve, 30100 - Date.now() % 30000));
  await page.goto(origin.origin + "/login");
  await page.getByLabel("Email staf", { exact: true }).fill(fixture.email);
  await page.getByLabel("Kata sandi", { exact: true }).fill(fixture.password);
  await page.locator('input[name="mfa_code"]').fill(totp(fixture.totp_secret));
  await Promise.all([page.waitForURL(/\/workspace$/), page.getByRole("button", { name: "Masuk ke Aluraya", exact: true }).click()]);
  await page.goto(origin.origin + "/emr/encounters/" + fixture.sample_encounter_id);
  await visible(page.getByRole("heading", { name: "Asesmen awal perawat" }));
  await visible(page.getByText("SYN_STRUCTURED_COMPLAINT"));
  await visible(page.getByText("SYN_ALLERGEN"));
  await visible(page.getByText("SYN_STRUCTURED_CORRECTION"));
  await visible(page.getByText("120 mmHg", { exact: false }).first());
  await page.screenshot({ path: path.join(root, "work/doctor-assessment-review.png"), fullPage: true });
  console.log("PASS dokter melihat asesmen final, TTV, alergi dan addendum");
  await reviewConditionPublication();
  await reviewEncounterFinish();
  await page.getByRole("button", { name: "Pesan laboratorium", exact: true }).click();
  await visible(page.getByRole("heading", { name: "Order baru" }));
  assert.equal(await page.locator('select[name="kind"]').inputValue(), "lab");
  await page.getByRole("button", { name: "Timeline", exact: true }).click();
  await page.getByRole("button", { name: "Pesan radiologi", exact: true }).click();
  await visible(page.getByRole("heading", { name: "Order baru" }));
  assert.equal(await page.locator('select[name="kind"]').inputValue(), "radiology");
  await page.getByRole("button", { name: "Timeline", exact: true }).click();
  await page.getByRole("button", { name: "Buat e-resep", exact: true }).click();
  await visible(page.getByRole("heading", { name: "Order baru" }));
  assert.equal(await page.locator('select[name="kind"]').inputValue(), "prescription");
  await page.getByRole("button", { name: "Timeline", exact: true }).click();
  await page.getByRole("button", { name: "Catat pemeriksaan SOAP", exact: true }).click();
  await visible(page.getByRole("heading", { name: "Dokumen klinis baru" }));
  assert.equal(await page.locator('select[name="kind"]').inputValue(), "soap");
  await page.setViewportSize({ width: 390, height: 844 });
  assert.equal(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth), true);
  assert.deepEqual(errors, []);
  console.log("PASS pintasan SOAP, lab, radiologi dan e-resep menggunakan jenis form sesuai pilihan pada desktop dan ponsel");
  await writeFile(path.join(root, "work/t07-ui-done"), fixture.database + "\n", { mode: 0o600 });
} finally {
  await browser.close();
}
