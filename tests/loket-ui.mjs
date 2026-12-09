#!/usr/bin/env node
// Run against node tests/t06-smoke.mjs --loket-review and a local Playwright installation.
import assert from "node:assert/strict";
import { createHmac, randomInt, randomUUID } from "node:crypto";
import { readFile, writeFile } from "node:fs/promises";
import path from "node:path";
import { setTimeout as delay } from "node:timers/promises";
import { fileURLToPath } from "node:url";

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const work = path.join(root, "work");
const fixture = JSON.parse(await readFile(path.join(work, "loket-ui-fixture.json"), "utf8"));
const url = new URL(fixture.origin);
assert.equal(url.protocol, "http:");
assert.ok(["127.0.0.1", "localhost"].includes(url.hostname));
assert.match(fixture.database, /^aluraya_t06_\d+_[a-f0-9]+_test$/);
assert.match(fixture.loket_schedule_id, /^[a-f0-9-]{36}$/);
assert.ok(process.env.PLAYWRIGHT_MODULE_URL?.startsWith("file://"), "Use a local Playwright module.");
const { chromium } = await import(process.env.PLAYWRIGHT_MODULE_URL);
const browser = await chromium.launch({ headless: true });
const context = await browser.newContext({ locale: "id-ID", timezoneId: "Asia/Jakarta", viewport: { width: 1440, height: 1040 } });
const page = await context.newPage();
page.setDefaultTimeout(25000);
const origin = url.origin;
const results = [], runtimeErrors = [], failedRequests = [];
const droppedResponses = [];
const cancelledReads = { get: 0, bookingSearch: 0 };
let intendedLoss;
const suffix = randomUUID().slice(0, 8);
const birthDate = "1987-06-19", newBirthDate = "1994-04-12";
const identifier = () => "9999" + String(randomInt(0, 1e12)).padStart(12, "0");
const lookupNIK = identifier(), newNIK = identifier(), noMatchNIK = identifier();
let csrf, step = "login";
const secrets = [fixture.password, fixture.totp_secret, fixture.email, lookupNIK, newNIK, noMatchNIK];
function safe(message) {
  let out = String(message);
  for (const value of secrets) if (value) out = out.split(value).join("[redacted]");
  return out;
}
function pass(name) { results.push(name); console.log("PASS " + name); }
page.on("pageerror", error => runtimeErrors.push(safe(error.message)));
page.on("request", request => {
  if ([lookupNIK, newNIK, noMatchNIK].some(nik => request.url().includes(nik))) runtimeErrors.push("Identity search value leaked to URL");
});
page.on("response", response => {
  if (response.url().includes("/api/backend/") && response.status() >= 400) {
    failedRequests.push({ path: new URL(response.url()).pathname, status: response.status() });
  }
});
page.on("requestfailed", request => {
  if (!request.url().includes("/api/backend/")) return;
  const failure = { path: new URL(request.url()).pathname, method: request.method(), error: request.failure()?.errorText };
  // Only the exact intercepted POST has an intentional transport failure.
  if (request === intendedLoss) {
    droppedResponses.push(failure);
    return;
  }
  // React cleans up superseded reads on navigation and during dev StrictMode remounts.
  // Booking search is a read-only POST so patient identifiers stay outside the URL.
  if (failure.error === "net::ERR_ABORTED") {
    if (failure.method === "GET") { cancelledReads.get++; return; }
    if (failure.method === "POST" && failure.path === "/api/backend/frontdesk/bookings/search") {
      cancelledReads.bookingSearch++; return;
    }
  }
  failedRequests.push(failure);
});
function totp() {
  let bits = 0, code = 0;
  const key = [];
  for (const char of fixture.totp_secret.replace(/=+$/, "")) {
    const digit = "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567".indexOf(char);
    assert.ok(digit >= 0);
    code = (code << 5) | digit; bits += 5;
    if (bits >= 8) { key.push((code >>> (bits - 8)) & 255); bits -= 8; }
  }
  const counter = Buffer.alloc(8); counter.writeBigUInt64BE(BigInt(Math.floor(Date.now() / 30000)));
  const digest = createHmac("sha1", Buffer.from(key)).update(counter).digest();
  const result = String((digest.readUInt32BE(digest.at(-1) & 15) & 0x7fffffff) % 1000000).padStart(6, "0");
  secrets.push(result); return result;
}
async function api(route, data) {
  const endpoint = origin + "/api/backend/" + route;
  const response = data === undefined ? await context.request.get(endpoint) :
    await context.request.post(endpoint, { headers: { Origin: origin, "X-CSRF-Token": csrf }, data });
  assert.ok(response.ok(), route.split("?")[0] + " returned " + response.status());
  return response.json();
}
const field = name => page.locator('[name="' + name + '"]');
const button = name => page.getByRole("button", { name, exact: true });
const link = name => page.getByRole("link", { name, exact: true });
async function noOverflow() {
  await page.evaluate(() => document.fonts.ready);
  const overflow = await page.evaluate(() => Math.max(document.documentElement.scrollWidth, document.body.scrollWidth) - innerWidth);
  assert.ok(overflow <= 1, step + " overflows viewport by " + overflow);
}
async function submitted(pathname, action) {
  const [response] = await Promise.all([page.waitForResponse(r => r.request().method() === "POST" && new URL(r.url()).pathname === "/api/backend/" + pathname), action()]);
  assert.ok(response.ok(), pathname + " returned " + response.status());
  return response.json();
}
async function desk() {
  await page.goto(origin + "/frontdesk");
  await page.getByRole("heading", { name: "Loket hari ini", exact: true }).waitFor();
}
async function register() {
  await desk();
  await link("Daftarkan pasien").click();
  await field("lookup_mode").waitFor();
}
async function lookup(mode, value) {
  await field("lookup_mode").selectOption(mode);
  await field("identity_lookup").fill(value);
  return submitted("mpi/patients/search", () => button("Cari pasien").click());
}
async function selectSchedule() {
  await field("schedule_id").selectOption(fixture.loket_schedule_id);
}
async function finishBooking(bpjs) {
  await button("Lanjut ke penjamin").click();
  if (bpjs) {
    await field("payer_kind").selectOption("bpjs");
    const option = field("guarantor_id").locator("option").filter({ hasText: "Synthetic BPJS Reference" });
    await option.waitFor({ state: "attached" });
    await field("guarantor_id").selectOption(await option.getAttribute("value"));
  }
  await button("Periksa pendaftaran").click();
  await page.getByRole("checkbox", { name: /Saya telah mencocokkan/ }).check();
  const result = await submitted("frontdesk/bookings", () => button("Simpan booking dan lanjut ke check-in").click());
  await page.waitForURL("**/frontdesk/bookings/" + result.item.id + "/check-in");
  return result.item;
}
async function checkIn(bookingID, options = {}) {
  const route = "frontdesk/bookings/" + bookingID + "/check-in";
  const confirm = button("Konfirmasi check-in");
  await page.getByRole("checkbox", { name: /Saya telah mencocokkan dua pengenal pasien/ }).check();
  const [res] = await Promise.all([page.waitForResponse(r => r.request().method() === "POST" && new URL(r.url()).pathname === "/api/backend/" + route), confirm.click()]);
  assert.ok(res.ok(), "Check-in HTTP " + res.status());
  const encounter = (await res.json()).item;
  await page.waitForURL("**/frontdesk/encounters/" + encounter.id + "/tiket");
  const ticket = page.getByTestId("queue-number"); await ticket.waitFor();
  const number = (await ticket.innerText()).trim();
  assert.ok(number);
  const detail = await api("frontdesk/encounters/" + encounter.id);
  const first = detail.queue.filter(row => row.stage === "registration");
  assert.equal(first.length, 1);
  assert.equal(first[0].number, number);
  assert.equal(encounter.booking_id, bookingID);
  if (options.replay) {
    const replay = await api(route, res.request().postDataJSON());
    assert.equal(replay.item.id, encounter.id);
    const after = await api("frontdesk/encounters/" + encounter.id);
    assert.deepEqual(after.queue.map(row => row.id), detail.queue.map(row => row.id));
    const visits = await api("frontdesk/encounters/search", { patient_id: encounter.canonical_patient_id });
    assert.equal(visits.items.filter(item => item.booking_id === bookingID).length, 1);
    await page.reload(); await ticket.waitFor();
    assert.equal((await ticket.innerText()).trim(), number);
  }
  assert.equal((await api("frontdesk/bookings/" + bookingID)).item.encounter_id, encounter.id);
  return { encounter, number };
}
async function seedPatient(name, nik) {
  const payload = { name, birth_date: birthDate, sex: "unknown", identity_status: "unverified", identity_kind: "known", verification_source: "patient_statement", evidence_note: "Synthetic outpatient registration test only", identifiers: nik ? [{ system: "nik", value: nik }] : [] };
  return (await api("mpi/patients", payload)).patient;
}
async function reserve(patient) {
  return (await api("frontdesk/bookings", {
    idempotency_key: randomUUID(), schedule_id: fixture.loket_schedule_id, patient_id: patient.id, expected_patient_version: patient.version,
    identity_confirmed: true, priority: "normal", priority_reason: "", referral: { kind: "self", source: "", reference: "" },
    verification: { status: "pending", source: "staff_intake", reference: "", reason: "" }
  })).item;
}
async function reviewSandboxIHS(patient, other) {
  const endpoint = origin + "/api/backend/mpi/patients/" + patient.id + "/ihs";
  const panel = page.getByRole("region", { name: "Pencocokan IHS SATUSEHAT" });
  const match = panel.getByRole("button", { name: "Cari IHS di sandbox", exact: true });
  const refresh = panel.getByRole("button", { name: "Muat ulang status IHS", exact: true });
  await panel.getByText("Sandbox nonaktif", { exact: true }).waitFor();
  assert.equal(await match.count(), 0);
  pass("Tanpa konfigurasi mitra, loket menampilkan status sandbox dari API lokal dan menyembunyikan perintah pencarian");

  // Only this synthetic patient's browser contract is simulated. The adapter tests
  // exercise the real OAuth/FHIR client against a separate fake upstream service.
  let state = { mode: "sandbox", status: "unchecked", patient_version: patient.version, revision: 0, can_lookup: true };
  const commands = [];
  const syntheticIHS = "P00000000001";
  await page.route(endpoint, async route => {
    const req = route.request();
    if (req.method() === "POST") {
      commands.push({ body: req.postDataJSON(), csrf: await req.headerValue("x-csrf-token") === csrf });
      const checked_at = new Date().toISOString();
      if (commands.length === 1) state = { ...state, revision: 1, status: "unavailable", checked_at };
      else state = { ...state, revision: 2, status: "matched", ihs_id: syntheticIHS, checked_at };
    }
    await route.fulfill({ json: state });
  });
  try {
    await refresh.click();
    await match.waitFor();
    assert.equal(commands.length, 0);
    await match.click();
    await panel.getByText(/Pencarian sandbox belum berhasil/).waitFor();
    await match.click();
    await panel.getByText(syntheticIHS, { exact: true }).waitFor();
    assert.deepEqual(commands.map(c => c.body), [
      { patient_version: patient.version, revision: 0 }, { patient_version: patient.version, revision: 1 },
    ]);
    assert.ok(commands.every(c => c.csrf));
    await page.setViewportSize({ width: 390, height: 844 });
    await noOverflow();
    await page.screenshot({ path: path.join(work, "loket-ihs-sandbox-mobile.png"), fullPage: true });
    state = { ...state, patient_version: patient.version + 1 };
    await refresh.click();
    await panel.getByText(/Identitas MPI sudah berubah/).waitFor();
    assert.equal(await panel.getByText(syntheticIHS, { exact: true }).count(), 0);
    assert.equal(await match.count(), 0);
    await button("Ganti pasien").click();
    await lookup("mrn", other.mrn);
    await button("Pilih pasien").click();
    await panel.getByText("Sandbox nonaktif", { exact: true }).waitFor();
    assert.equal(await page.getByText(syntheticIHS, { exact: true }).count(), 0);
    await button("Ganti pasien").click();
  } finally {
    await page.unroute(endpoint);
  }
  await lookup("mrn", patient.mrn);
  await button("Pilih pasien").click();
  await panel.getByText("Sandbox nonaktif", { exact: true }).waitFor();
  pass("Dengan respons sandbox sintetis, petugas mengulang pencarian sesuai revisi dan melihat ID hasil cocok. Mengganti pasien pada layar 390px menghapus hasil pasien sebelumnya");
}
async function reviewSandboxEncounter(visit, otherEncounterID) {
  const endpoint = origin + "/api/backend/frontdesk/encounters/" + visit.id + "/satusehat";
  const panel = page.getByRole("region", { name: "Registrasi rawat jalan SATUSEHAT" });
  const send = panel.getByRole("button", { name: "Tinjau pengiriman" });
  const reconcile = panel.getByRole("button", { name: "Periksa registrasi di SATUSEHAT" });
  const refresh = panel.getByRole("button", { name: "Muat ulang status pengiriman" });
  const disabled = panel.getByText("Konektor pengiriman sandbox belum aktif untuk fasilitas ini.");
  await disabled.waitFor();
  assert.equal(await send.count(), 0);
  assert.equal(await reconcile.count(), 0);
  pass("Status pengiriman registrasi di ringkasan kunjungan dibaca dari API lokal. Alur loket tetap berjalan dengan konektor nonaktif");

  // The API above and the rest of check-in use the real local server. Simulate
  // partner outcomes for this one synthetic encounter and capture every command.
  const externalID = randomUUID();
  const submitToken = "1".repeat(64), checkToken = "2".repeat(64), repeatToken = "3".repeat(64);
  let state = { mode: "sandbox", status: "not_sent", blockers: ["mapping_missing", "ihs_missing"], can_send: false,
    can_reconcile: false, review_token: submitToken, source_changed: false };
  const commands = [];
  await page.route(endpoint, async route => {
    const req = route.request();
    if (req.method() === "POST") {
      const body = req.postDataJSON();
      commands.push({ body, csrf: await req.headerValue("x-csrf-token") === csrf });
      const common = { ...state, can_send: false, updated_at: new Date().toISOString() };
      if (body.action === "send") state = { ...common, status: "unknown", result_code: "unknown", can_reconcile: true, review_token: checkToken };
      else if (commands.length === 2) state = { ...common, status: "unknown", result_code: "not_found", can_reconcile: true, review_token: repeatToken };
      else state = { ...common, status: "accepted", result_code: "found", can_reconcile: false,
        review_token: "4".repeat(64), partner_id: externalID, partner_version: "1" };
    }
    await route.fulfill({ json: state });
  });
  try {
    await refresh.click();
    await panel.getByText(/Periksa pencocokan IHS pasien uji/).waitFor();
    await panel.getByText(/melengkapi pemetaan/).waitFor();
    assert.equal(await send.count(), 0);
    state = { ...state, status: "rejected", result_code: "rejected", blockers: [], can_send: true };
    await refresh.click();
    await panel.getByText(/Pengiriman registrasi gagal/).waitFor();
    await send.click();
    const dialog = page.getByRole("dialog", { name: "Tinjau registrasi rawat jalan" });
    await dialog.getByText(/tercatat saat check-in/).waitFor();
    await dialog.getByText("Tanggal lahir", { exact: true }).waitFor();
    await dialog.getByText(visit.name, { exact: true }).waitFor();
    await dialog.getByText(visit.mrn, { exact: true }).waitFor();
    await dialog.getByRole("button", { name: "Batal", exact: true }).click();
    assert.equal(commands.length, 0);
    await send.click();
    await dialog.getByRole("button", { name: "Kirim registrasi ke sandbox", exact: true }).click();
    await panel.getByText(/Penerimaan belum terkonfirmasi/).waitFor();
    assert.equal(await send.count(), 0);
    await reconcile.click();
    await panel.getByText(/Pemeriksaan terakhir belum menemukan registrasi/).waitFor();
    assert.equal(await send.count(), 0);
    await reconcile.click();
    await panel.getByText("Registrasi diterima di sandbox SATUSEHAT.", { exact: true }).waitFor();
    await panel.getByText(externalID, { exact: true }).waitFor();
    assert.equal(await reconcile.count(), 0);
    assert.equal(await send.count(), 0);
    assert.deepEqual(commands.map(c => c.body), [
      { action: "send", review_token: submitToken },
      { action: "reconcile", review_token: checkToken },
      { action: "reconcile", review_token: repeatToken },
    ]);
    assert.ok(commands.every(c => c.csrf));
    await page.setViewportSize({ width: 390, height: 844 });
    await noOverflow();
    await panel.screenshot({ path: path.join(work, "loket-registrasi-satusehat-mobile.png") });
    state = { ...state, source_changed: true };
    await refresh.click();
    await panel.getByText(/Data sumber berubah sejak pengiriman/).waitFor();
    await panel.getByText(externalID, { exact: true }).waitFor();
    await page.goto(origin + "/frontdesk/encounters/" + otherEncounterID);
    await disabled.waitFor();
    assert.equal(await panel.getByText(externalID, { exact: true }).count(), 0);
  } finally {
    await page.unroute(endpoint);
  }
  await page.goto(origin + "/frontdesk/encounters/" + visit.id);
  await disabled.waitFor();
  pass("Dalam simulasi sandbox, petugas meninjau registrasi lalu memeriksa respons yang tertunda hingga menemukan satu Encounter. Bukti penerimaan tetap terikat pada kunjungan yang dikirim");
}

async function reviewSandboxDoctorStart(visit, ticket, otherEncounterID) {
  const resource = "frontdesk/encounters/" + visit.id + "/satusehat/in-progress";
  const endpoint = origin + "/api/backend/" + resource;
  const panel = page.getByRole("region", { name: "Pemeriksaan dokter SATUSEHAT" });
  const refresh = panel.getByRole("button", { name: "Muat ulang status pemeriksaan", exact: true });
  const review = panel.getByRole("button", { name: "Tinjau pembaruan", exact: true });
  const reconcile = panel.getByRole("button", { name: "Periksa status Encounter di sandbox", exact: true });
  const local = await api(resource);
  assert.equal(local.mode, "disabled");
  assert.equal(local.can_send, false);
  const { history } = await api("frontdesk/queue/" + ticket.id);
  const starts = history.filter(event => event.action === "start" && event.from_status === "called" && event.to_status === "serving");
  assert.equal(starts.length, 1);
  assert.equal(new Date(local.doctor_started_at).getTime(), new Date(starts[0].occurred_at).getTime());
  assert.ok(local.blockers.includes("registration_unconfirmed"));
  await refresh.click();
  await panel.getByText("Mulai layanan pada antrean dokter", { exact: true }).waitFor();
  await panel.getByText(/Konektor pengiriman sandbox belum aktif/).waitFor();
  assert.equal(await review.count(), 0);
  pass("Ringkasan membaca waktu mulai dari tiket dokter yang dilayani di API lokal dan menunggu bukti penerimaan registrasi sandbox");

  const partnerID = randomUUID(), commands = [];
  const tokens = ["6", "7", "8", "9"].map(digit => digit.repeat(64));
  let simulated = { ...local, mode: "sandbox", blockers: [], partner_id: partnerID, partner_version: "1",
    can_send: true, can_reconcile: false, review_token: tokens[0] };
  await page.route(endpoint, async route => {
    const req = route.request();
    if (req.method() === "POST") {
      const body = req.postDataJSON();
      commands.push({ body, csrf: await req.headerValue("x-csrf-token") === csrf });
      const common = { ...simulated, can_send: false, review_token: tokens[commands.length] };
      if (body.action === "send") simulated = { ...common, status: "unknown", can_reconcile: true, result_code: "unknown" };
      else if (commands.length === 2) simulated = { ...common, status: "unknown", can_reconcile: true, result_code: "not_found" };
      else simulated = { ...common, status: "accepted", can_reconcile: false, result_code: "found", partner_version: "2" };
    }
    await route.fulfill({ json: simulated });
  });
  try {
    await refresh.click();
    await review.click();
    const dialog = page.getByRole("dialog", { name: "Tinjau waktu mulai pemeriksaan" });
    await dialog.getByText(visit.name, { exact: true }).waitFor();
    await dialog.getByText(visit.mrn, { exact: true }).waitFor();
    await dialog.getByText(partnerID, { exact: true }).waitFor();
    await dialog.getByText("Mulai layanan pada antrean dokter", { exact: true }).waitFor();
    await dialog.getByRole("button", { name: "Batal", exact: true }).click();
    assert.deepEqual(commands, []);
    await review.click();
    await dialog.getByRole("button", { name: "Kirim pembaruan ke sandbox", exact: true }).click();
    await panel.getByText(/Pembaruan belum terkonfirmasi/).waitFor();
    assert.equal(await review.count(), 0);
    await reconcile.click();
    await panel.getByText(/Riwayat Encounter belum menunjukkan waktu mulai/).waitFor();
    assert.equal(await review.count(), 0);
    await reconcile.click();
    await panel.getByText("Waktu mulai pemeriksaan dokter terkonfirmasi di sandbox SATUSEHAT.", { exact: true }).waitFor();
    await panel.getByText(partnerID, { exact: true }).waitFor();
    await panel.getByText("Versi di SATUSEHAT", { exact: true }).locator("..").getByText("2", { exact: true }).waitFor();
    assert.equal(await review.count(), 0);
    assert.equal(await reconcile.count(), 0);
    assert.deepEqual(commands.map(c => c.body), [
      { action: "send", review_token: tokens[0] },
      { action: "reconcile", review_token: tokens[1] },
      { action: "reconcile", review_token: tokens[2] },
    ]);
    assert.ok(commands.every(c => c.csrf));
    await page.setViewportSize({ width: 390, height: 844 });
    await noOverflow();
    await panel.screenshot({ path: path.join(work, "loket-pemeriksaan-satusehat-mobile.png") });
    await page.goto(origin + "/frontdesk/encounters/" + otherEncounterID);
    await panel.getByText(/Konektor pengiriman sandbox belum aktif/).waitFor();
    await panel.getByText(/Waktu mulai belum tercatat/).waitFor();
    assert.equal(await panel.getByText(partnerID, { exact: true }).count(), 0);
    assert.equal(await review.count(), 0);
  } finally {
    await page.unroute(endpoint);
  }
  await page.goto(origin + "/frontdesk/encounters/" + visit.id);
  await panel.getByText(/Konektor pengiriman sandbox belum aktif/).waitFor();
  pass("Dalam simulasi sandbox, petugas meninjau pasien dan Encounter sebelum mengirim waktu mulai dokter. Hasil tertunda hanya dapat diperiksa hingga versi mitra terkonfirmasi");
}

async function findBooking(patient, date) {
  await link("Check-in booking").click();
  await field("lookup_mode").waitFor();
  assert.equal(await button("Buat identitas pasien baru").count(), 0);
  await lookup("mrn", patient.mrn);
  const rows = await submitted("frontdesk/bookings/search", () => button("Pilih pasien").click());
  assert.ok((rows.items ?? []).every(row => row.canonical_patient_id === patient.id &&
    new Date(row.schedule_snapshot.starts_at).toLocaleDateString("en-CA", { timeZone: "Asia/Jakarta" }) === date));
  await button("Tampilkan semua pasien").waitFor();
  return rows.items ?? [];
}
try {
  await page.goto(origin + "/login");
  await page.getByLabel("Email staf", { exact: true }).fill(fixture.email);
  await field("password").fill(fixture.password);
  await delay(30500 - Date.now() % 30000);
  await field("mfa_code").fill(totp());
  await Promise.all([page.waitForURL("**/workspace", { timeout: 60000 }), button("Masuk ke Aluraya").click()]);
  csrf = (await api("auth/me")).csrf_token;
  pass("Petugas sintetis masuk dengan MFA melalui browser");

  step = "existing booking";
  const arrived = await seedPatient("Kedatangan Loket " + suffix);
  const reserved = await reserve(arrived);
  const prior = await seedPatient("Pasien Lama Loket " + suffix, lookupNIK);
  const today = new Date().toLocaleDateString("en-CA", { timeZone: "Asia/Jakarta" });
  const list = await api("frontdesk/bookings?date=" + today + "&limit=100");
  assert.ok(list.items.some(row => row.id === reserved.id));
  assert.ok(!list.items.some(row => row.id === fixture.sample_booking_id), "Tomorrow's booking must stay off today's list");
  await desk();
  const rowLink = page.locator('a[href="/frontdesk/bookings/' + reserved.id + '/check-in"]');
  await rowLink.waitFor();
  await noOverflow();
  await page.screenshot({ path: path.join(work, "loket-desktop.png") });
  // Push the target beyond page one in the actual dated, facility-scoped booking list.
  for (let index = 1; index <= 20; index++) {
    await reserve(await seedPatient("Antrean Pembanding " + index + " " + suffix));
  }
  const pageOne = await api("frontdesk/bookings?date=" + today + "&limit=20&offset=0");
  assert.equal(pageOne.items.length, 20);
  assert.ok(!pageOne.items.some(row => row.id === reserved.id));
  const noBooking = await findBooking(prior, today);
  assert.equal(noBooking.length, 0);
  await page.getByText(/Pasien ini belum memiliki booking/).waitFor();
  await button("Tampilkan semua pasien").click();
  await page.getByRole("table", { name: "Booking rawat jalan hari ini" }).waitFor();
  const filtered = await findBooking(arrived, today);
  assert.deepEqual(filtered.map(row => row.id), [reserved.id]);
  await rowLink.waitFor();
  pass("Pencarian check-in tanpa form MPI baru menemukan booking di luar halaman pertama, menangani hasil kosong, dan dapat menghapus filter");
  await rowLink.click();
  const first = await checkIn(reserved.id, { replay: true });
  assert.equal(first.encounter.canonical_patient_id, arrived.id);
  await noOverflow();
  pass("Booking hari ini dibuka langsung, pengulangan check-in dan reload mempertahankan satu kunjungan dan nomor antrean");

  step = "old patient search and new booking";
  await link("Kembali ke loket").click();
  await link("Daftarkan pasien").click();
  const nikResult = await lookup("nik", lookupNIK);
  assert.equal(nikResult.items[0].id, prior.id);
  const mrnResult = await lookup("mrn", prior.mrn);
  assert.equal(mrnResult.items[0].id, prior.id);
  await button("Pilih pasien").click();
  await reviewSandboxIHS(prior, arrived);
  await selectSchedule();
  const booked = await finishBooking(true);
  const old = await checkIn(booked.id);
  assert.equal(old.encounter.canonical_patient_id, prior.id);
  assert.equal(old.encounter.coverage_snapshot.guarantor.kind, "bpjs");
  assert.notEqual(first.number, old.number);
  pass("Pasien lama ditemukan lewat NIK dan nomor RM, pendaftaran BPJS lokal menghasilkan tiket berbeda");

  step = "new patient inline on mobile";
  await page.setViewportSize({ width: 390, height: 844 });
  await register();
  const noMatch = await lookup("nik", noMatchNIK);
  assert.equal((noMatch.items || []).length, 0);
  await button("Buat identitas pasien baru").click();
  const newName = "Pasien Baru Loket " + suffix;
  await field("name").fill(newName); await field("birth_date").fill(newBirthDate);
  await field("identifier.0.value").fill(newNIK);
  await button("Periksa kandidat duplikat").click();
  await page.getByRole("checkbox", { name: /Saya telah memeriksa/ }).check();
  const created = (await submitted("mpi/patients", () => button("Konfirmasi pendaftaran pasien baru").click())).patient;
  await selectSchedule(); await noOverflow();
  const newBooking = await finishBooking(false), walkin = await checkIn(newBooking.id);
  assert.equal(walkin.encounter.canonical_patient_id, created.id);
  assert.equal(walkin.encounter.patient_snapshot.canonical.name, newName);
  assert.notEqual(walkin.number, old.number); await noOverflow();
  await page.screenshot({ path: path.join(work, "loket-tiket-mobile.png"), fullPage: true });
  pass("MPI baru kembali ke wizard tanpa pencarian kedua dan menghasilkan tiket rawat jalan umum pada layar 390px");

  step = "duplicate candidate";
  await register();
  await button("Buat identitas pasien baru").click();
  await field("name").fill(prior.name); await field("birth_date").fill(birthDate);
  await field("identifier.0.value").fill(lookupNIK);
  await button("Periksa kandidat duplikat").click();
  await button("Gunakan pasien ini").first().click();
  await page.getByText(prior.mrn, { exact: false }).first().waitFor();
  const exactMatch = await api("mpi/patients/search", { identifier: { system: "nik", value: lookupNIK } });
  assert.equal(exactMatch.items.length, 1); assert.equal(exactMatch.items[0].id, prior.id);
  await selectSchedule();
  assert.ok(await button("Lanjut ke penjamin").isDisabled());
  await button("Lihat nomor antrean").click();
  await page.getByTestId("queue-number").waitFor();
  assert.equal((await page.getByTestId("queue-number").innerText()).trim(), old.number);
  pass("Kandidat MPI yang sama dan booking yang sudah check-in digunakan kembali tanpa membuat pasien atau tiket kedua");

  step = "committed check-in with lost HTTP response";
  const recoveryPatient = await seedPatient("Pemulihan Loket " + suffix);
  const recoveryBooking = await reserve(recoveryPatient);
  const bookingPath = "/api/backend/frontdesk/bookings/" + recoveryBooking.id;
  const checkInURL = origin + bookingPath + "/check-in";
  await page.goto(origin + "/frontdesk/bookings/" + recoveryBooking.id + "/check-in");
  await page.getByRole("checkbox", { name: /Saya telah mencocokkan dua pengenal pasien/ }).check();
  let committed, deliveryCount = 0;
  await page.route(checkInURL, async route => {
    if (route.request().method() !== "POST") return route.continue();
    deliveryCount++;
    const upstream = await route.fetch();
    if (upstream.status() !== 201) return route.fulfill({ response: upstream });
    committed = (await upstream.json()).item;
    intendedLoss = route.request();
    await route.abort("failed");
  });
  const [reread] = await Promise.all([
    page.waitForResponse(r => committed && r.request().method() === "GET" && new URL(r.url()).pathname === bookingPath),
    button("Konfirmasi check-in").click()
  ]);
  assert.equal(reread.status(), 200);
  assert.equal((await reread.json()).item.encounter_id, committed.id);
  await page.waitForURL("**/frontdesk/encounters/" + committed.id + "/tiket");
  const recoveredNumber = page.getByTestId("queue-number");
  await recoveredNumber.waitFor();
  await page.unroute(checkInURL);
  const recovered = await api("frontdesk/encounters/" + committed.id);
  const visits = await api("frontdesk/encounters/search", { patient_id: recoveryPatient.id });
  assert.equal(deliveryCount, 1); assert.equal(droppedResponses.length, 1);
  assert.deepEqual(visits.items.map(row => row.id), [committed.id]);
  assert.equal(recovered.queue.length, 1); assert.equal(recovered.queue[0].stage, "registration");
  assert.equal(recovered.queue[0].number, (await recoveredNumber.innerText()).trim());
  pass("Respons check-in sengaja diputus setelah commit 201, browser membaca ulang booking dan membuka tiket asli tanpa check-in kedua");

  step = "ticket links to the same encounter summary";
  const summaryPath = "/frontdesk/encounters/" + committed.id;
  const summaryHeading = page.getByRole("heading", { name: "Ringkasan kunjungan", exact: true, level: 1 });
  const stagePanel = stage => page.getByTestId("visit-queue-" + stage);
  await link("Ringkasan kunjungan").click();
  await page.waitForURL(origin + summaryPath);
  await summaryHeading.waitFor();
  await stagePanel("registration").getByText(recovered.queue[0].number, { exact: true }).waitFor();
  await stagePanel("clinic").getByText("Belum diterbitkan", { exact: true }).waitFor();
  await stagePanel("doctor").getByText("Belum diterbitkan", { exact: true }).waitFor();
  await noOverflow();
  const envelope = await api("frontdesk/encounters/" + committed.id + "/summary");
  assert.equal(envelope.id, committed.id);
  assert.equal(envelope.mrn, recoveryPatient.mrn);
  assert.equal(envelope.name, recoveryPatient.name);
  assert.equal(envelope.administrative.status, "registered");
  assert.equal(Object.hasOwn(envelope, "care"), false);
  assert.equal(Object.hasOwn(envelope, "emr"), false);
  const clinicalLinks = page.locator('a[href^="/care/"], a[href^="/emr/"]');
  const clinicalTargets = await clinicalLinks.evaluateAll(links => links.map(a => a.getAttribute("href")));
  assert.ok(clinicalTargets.every(href => !href.includes(committed.id)));
  pass("Tiket loket membuka ringkasan kunjungan yang sama pada layar 390px, dengan tahap poli dan dokter belum diterbitkan. Admin tanpa penugasan klinis tidak menerima ringkasan atau tautan klinis pasien");

  async function transition(ticket, action, label, status, displayed, replay = false) {
    const panel = stagePanel(ticket.stage);
    const route = "frontdesk/queue/" + ticket.id + "/" + action;
    await panel.getByText(ticket.number, { exact: true }).waitFor();
    await panel.getByRole("button", { name: label, exact: true }).click();
    await panel.getByRole("checkbox").check();
    const [response] = await Promise.all([
      page.waitForResponse(r => r.request().method() === "POST" && new URL(r.url()).pathname === "/api/backend/" + route),
      panel.getByRole("button", { name: "Konfirmasi " + label.toLowerCase(), exact: true }).click(),
    ]);
    assert.ok(response.ok(), route + " returned " + response.status());
    const { item } = await response.json();
    assert.equal(item.encounter_id, committed.id);
    assert.equal(item.id, ticket.id); assert.equal(item.version, ticket.version + 1);
    assert.equal(item.status, status);
    if (replay) {
      const repeated = await api(route, response.request().postDataJSON());
      assert.equal(repeated.item.id, item.id);
      assert.equal(repeated.item.version, item.version);
    }
    await panel.getByText(displayed, { exact: true }).waitFor();
    return item;
  }

  async function recoverCalledTicket(ticket) {
    const routeURL = origin + "/api/backend/frontdesk/queue/" + ticket.id;
    const callURL = routeURL + "/call";
    let latest, deliveries = 0;
    const panel = stagePanel(ticket.stage);
    await page.route(callURL, async route => {
      const upstream = await route.fetch();
      if (!upstream.ok()) return route.fulfill({ response: upstream });
      latest = (await upstream.json()).item;
      deliveries++;
      intendedLoss = route.request();
      await route.abort("failed");
    });
    try {
      await panel.getByRole("button", { name: "Panggil", exact: true }).click();
      await panel.getByRole("checkbox").check();
      const [reread] = await Promise.all([
        page.waitForResponse(r => r.request().method() === "GET" && r.url() === routeURL),
        panel.getByRole("button", { name: "Konfirmasi panggil", exact: true }).click(),
      ]);
      assert.ok(reread.ok()); assert.equal((await reread.json()).item.version, latest.version);
      await panel.getByText("Dipanggil", { exact: true }).waitFor();
      assert.equal(deliveries, 1); assert.equal(latest.id, ticket.id);
      assert.equal(latest.encounter_id, committed.id); assert.equal(latest.version, ticket.version + 1);
      assert.equal(droppedResponses.length, 2);
      return latest;
    } finally {
      await page.unroute(callURL);
    }
  }

  await page.setViewportSize({ width: 1440, height: 1040 });
  step = "diagnostics navigation and partner status";
  const navigation = page.getByRole("navigation", { name: "Navigasi utama", exact: true });
  for (const [label, kind] of [["Laboratorium", "lab"], ["Radiologi", "radiology"]]) {
    const target = navigation.getByRole("link", { name: label, exact: true });
    await target.waitFor({ state: "visible" });
    assert.equal(await target.getAttribute("href"), "/diagnostics?kind=" + kind);
  }
  const partnersPanel = page.getByRole("heading", { name: "Integrasi mitra", exact: true }).locator("..");
  const partnerStatus = { not_configured: "Belum terhubung", configured_unverified: "Terkonfigurasi, menunggu verifikasi" };
  for (const [label, field] of [["BPJS · VClaim", "vclaim"], ["BPJS · Antrean JKN", "antrean_jkn"]]) {
    const status = envelope.integrations[field];
    assert.ok(Object.hasOwn(partnerStatus, status), "Unexpected adapter status for " + field);
    const partner = partnersPanel.getByText(label, { exact: true }).locator("..");
    await partner.getByText(partnerStatus[status], { exact: true }).waitFor();
  }
  pass("Petugas melihat pintasan Laboratorium dan Radiologi serta status VClaim dan Antrean JKN sesuai respons API");
  step = "sandbox visit publication";
  await reviewSandboxEncounter(envelope, first.encounter.id);
  const stages = [["registration", /^R\d+$/], ["clinic", /^C\d+$/], ["doctor", /^D\d+$/]];
  const numbers = {};
  for (const [idx, [stage, prefix]] of stages.entries()) {
    step = "queue handoff " + stage;
    const before = await api("frontdesk/encounters/" + committed.id);
    assert.equal(before.queue.length, idx + 1);
    let ticket = before.queue.find(t => t.stage === stage);
    assert.ok(ticket); assert.match(ticket.number, prefix); assert.equal(ticket.status, "waiting");
    numbers[stage] = ticket.number;
    ticket = idx === 0 ? await recoverCalledTicket(ticket) : await transition(ticket, "call", "Panggil", "called", "Dipanggil");
    ticket = await transition(ticket, "start", "Mulai layani", "serving", "Dilayani");
    if (stage === "doctor") {
      step = "sandbox doctor start";
      await reviewSandboxDoctorStart(envelope, ticket, first.encounter.id);
    }
    await transition(ticket, "finish", "Selesaikan tahap", "finished", "Selesai", true);
    if (idx === 0) {
      await stagePanel("clinic").getByText("Menunggu", { exact: true }).waitFor();
      await noOverflow();
      await page.screenshot({ path: path.join(work, "handoff-ringkasan-kunjungan.png"), fullPage: true });
    }
  }
  const finalVisit = await api("frontdesk/encounters/" + committed.id);
  assert.equal(finalVisit.item.administrative_status, "registered");
  assert.deepEqual(finalVisit.queue.map(t => [t.stage, t.number, t.status]),
    stages.map(([stage]) => [stage, numbers[stage], "finished"]));
  assert.equal(new Set(finalVisit.queue.map(t => t.id)).size, 3);
  await page.reload();
  await stagePanel("doctor").getByText("Selesai", { exact: true }).waitFor();
  assert.equal(await stagePanel("doctor").getByRole("button").count(), 0);
  pass("Loket, poli, dan dokter dipanggil, dilayani, dan diselesaikan dari satu ringkasan. Pengulangan tiap penyelesaian mempertahankan tiga tiket dan kunjungan tetap terdaftar");

  step = "queue worklist deep link and original receipt";
  await page.goto(origin + "/frontdesk/queue");
  await field("stage_filter").selectOption("doctor");
  const doctorRow = page.getByRole("row").filter({ has: page.getByText(numbers.doctor, { exact: true }) });
  await doctorRow.getByRole("link", { name: "Ringkasan kunjungan", exact: true }).click();
  await page.waitForURL(origin + summaryPath);
  await stagePanel("doctor").getByText(numbers.doctor, { exact: true }).waitFor();
  await link("Lihat tiket loket").click();
  await page.waitForURL(origin + summaryPath + "/tiket");
  await recoveredNumber.waitFor();
  assert.equal((await recoveredNumber.innerText()).trim(), numbers.registration);
  pass("Daftar antrean dokter membuka kunjungan terkait dan tiket asal tetap menampilkan nomor loket yang sama");

  assert.deepEqual(runtimeErrors, []); assert.deepEqual(failedRequests, []);
  await writeFile(path.join(work, "loket-ui-report.json"), JSON.stringify({ status: "passed", database: fixture.database, results, viewports: [1440, 390], intentionalCommittedResponseLosses: droppedResponses.length, cancelledReads, runtimeErrors, failedRequests }, null, 2));
  await writeFile(path.join(work, "loket-ui-done"), fixture.database + "\n", { mode: 0o600 });
} catch (error) {
  // An assertion may include form content. Keep the private login fixture out of diagnostics.
  console.error("FAIL " + step + " · " + safe(error.message).slice(0, 1600));
  console.error("Path " + new URL(page.url()).pathname + " · responses " + JSON.stringify(failedRequests) + " · runtime " + JSON.stringify(runtimeErrors));
  process.exitCode = 1;
} finally {
  await browser.close();
}
