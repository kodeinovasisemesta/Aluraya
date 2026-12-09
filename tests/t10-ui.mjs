#!/usr/bin/env node
// Optional local browser verification against the synthetic --ui-review fixture.
// Credentials stay in memory and are never included in screenshots or reports.
// PLAYWRIGHT_MODULE_URL must point to an installed local Playwright index.mjs.
import assert from "node:assert/strict";
import { createHmac } from "node:crypto";
import { mkdir, readFile, writeFile } from "node:fs/promises";
import path from "node:path";
import { fileURLToPath } from "node:url";

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const fixturePath = path.join(root, "work/t10-ui-fixture.json");
const donePath = path.join(root, "work/t10-ui-done");
const screenshot = process.env.T10_UI_SCREENSHOT ?? "/Users/rly/Documents/Codex/2026-11-23/bua/outputs/ALURAYA-FARMASI-T10.png";
const moduleURL = process.env.PLAYWRIGHT_MODULE_URL;
assert.ok(moduleURL?.startsWith("file://"), "Set PLAYWRIGHT_MODULE_URL to an installed local Playwright module.");
const fixture = JSON.parse(await readFile(fixturePath, "utf8"));
const origin = new URL(fixture.origin);
assert.equal(origin.protocol, "http:");
assert.ok(["127.0.0.1", "localhost"].includes(origin.hostname));
assert.match(fixture.sample_case_id, /^[a-f0-9-]{36}$/i);
assert.match(fixture.sample_completed_case_id, /^[a-f0-9-]{36}$/i);
const secrets = Object.entries(fixture).filter(([key]) => /password|secret|email/.test(key)).map(([, value]) => String(value));
const safe = value => secrets.reduce((text, secret) => secret ? text.split(secret).join("[redacted]") : text, String(value));
const { chromium } = await import(moduleURL);
const browser = await chromium.launch({ headless: true });
const context = await browser.newContext({ viewport: { width: 1440, height: 1100 }, locale: "id-ID", timezoneId: "Asia/Jakarta" });
const page = await context.newPage();
page.setDefaultTimeout(30000);
const runtimeErrors = [], failedRequests = [], results = [];
let step = "initialization", passed = false;
page.on("pageerror", error => runtimeErrors.push(safe(error.message)));
page.on("response", response => { if (response.url().includes("/api/backend/") && response.status() >= 400) failedRequests.push({ status: response.status(), path: new URL(response.url()).pathname }); });
function totp(secret) {
  const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567", bytes = []; let bits = 0, value = 0;
  for (const character of secret.replace(/=+$/, "")) { const digit = alphabet.indexOf(character); assert.ok(digit >= 0); value = (value << 5) | digit; bits += 5; if (bits >= 8) { bytes.push((value >>> (bits - 8)) & 255); bits -= 8; } }
  const counter = Buffer.alloc(8); counter.writeBigUInt64BE(BigInt(Math.floor(Date.now() / 30000)));
  const digest = createHmac("sha1", Buffer.from(bytes)).update(counter).digest(), offset = digest.at(-1) & 15;
  const code = ((digest.readUInt32BE(offset) & 0x7fffffff) % 1000000).toString().padStart(6, "0"); secrets.push(code); return code;
}
function pass(name) { results.push(name); console.log(`PASS ${name}`); }
async function visible(locator) { await locator.first().waitFor({ state: "visible" }); }
async function tab(name, heading) { await page.getByRole("button", { name, exact: true }).click(); await visible(page.getByRole("heading", { name: heading, exact: true })); }
async function noOverflow(label) {
  await page.evaluate(() => document.fonts.ready);
  const dimensions = await page.evaluate(() => ({ width: window.innerWidth, document: document.documentElement.scrollWidth, body: document.body.scrollWidth }));
  assert.ok(dimensions.document <= dimensions.width + 1 && dimensions.body <= dimensions.width + 1, `${label}: document overflows viewport (${JSON.stringify(dimensions)})`);
}
async function openCase(id) {
  await page.goto(`${origin.origin}/dispensing/cases/${id}`);
  await visible(page.getByRole("heading", { name: "Resep efektif dan status pelayanan", exact: true }));
  await visible(page.getByText("Synthetic EMR Patient One", { exact: true }));
}

try {
  step = "staff login and authenticator";
  await page.goto(`${origin.origin}/login`);
  await page.getByLabel("Email staf", { exact: true }).fill(fixture.email);
  await page.getByLabel("Kata sandi", { exact: true }).fill(fixture.password);
  await page.locator('input[name="mfa_code"]').fill(totp(fixture.totp_secret));
  await Promise.all([page.waitForURL(/\/workspace$/, { timeout: 60000 }), page.getByRole("button", { name: "Masuk ke Aluraya", exact: true }).click()]);
  pass("staff login through actual UI with current TOTP");

  step = "prescription worklist";
  await page.goto(`${origin.origin}/dispensing`);
  await visible(page.getByRole("heading", { name: "Resep menunggu telaah", exact: true }));
  await visible(page.getByRole("button", { name: "Terima resep untuk telaah", exact: true }));
  await noOverflow("desktop worklist");
  await page.setViewportSize({ width: 390, height: 844 });
  await noOverflow("mobile worklist");
  pass("worklist renders without document overflow at 1440px and 390px");

  if (fixture.sample_pending_order_id) {
    step = "accept synthetic pending prescription through UI";
    const buttons = page.getByRole("button", { name: "Terima resep untuk telaah", exact: true });
    assert.equal(await buttons.count(), 1, "The UI fixture must contain one pending prescription to avoid selecting another order.");
    await buttons.click();
    const form = page.locator("form").filter({ has: page.getByRole("button", { name: "Konfirmasi penerimaan resep", exact: true }) });
    await visible(form);
    const policy = form.locator('select[name="policy_id"]');
    const values = await policy.locator("option").evaluateAll(options => options.map(option => option.value).filter(Boolean));
    assert.equal(values.length, 1, "Expected one approved synthetic pharmacy policy.");
    await policy.selectOption(values[0]);
    await form.getByRole("checkbox").check();
    await Promise.all([page.waitForURL(/\/dispensing\/cases\/[a-f0-9-]{36}$/i), form.getByRole("button", { name: "Konfirmasi penerimaan resep", exact: true }).click()]);
    await visible(page.getByRole("heading", { name: "Resep efektif dan status pelayanan", exact: true }));
    pass("synthetic pending prescription accepted with policy and identity confirmation through UI");
  }

  step = "approved compound recipe and current safety";
  await page.setViewportSize({ width: 1440, height: 1100 });
  await openCase(fixture.sample_case_id);
  await visible(page.getByText(/Komposisi total resep yang disetujui/));
  await noOverflow("desktop compound overview");
  await tab("Telaah keselamatan", "Keselamatan RME saat ini");
  await visible(page.getByText(/Perubahan versi keselamatan RME mengharuskan telaah farmasi ulang/));
  await visible(page.getByText("Jumlah riwayat yang dipertahankan RME", { exact: true }));
  assert.equal(await page.getByText(/Bukti riwayat RME belum lengkap/).count(), 0, "Current owner retained-safety proof must be present.");
  if (fixture.expect_retained_positive) await visible(page.getByText(/Riwayat alergi positif tetap tersimpan di RME/));
  await tab("Klarifikasi dokter", "Klarifikasi dan perubahan resep");
  assert.equal(await page.getByRole("button", { name: "Tinjau dan setujui usulan", exact: true }).count(), 0, "Unrelated technical administrator must not receive doctor-approval controls.");
  await tab("Persiapan & serah obat", "Daftar persiapan dan serah obat");
  const label = page.getByRole("link", { name: "Buka etiket persiapan", exact: true }).first();
  const popupPromise = context.waitForEvent("page"); await label.click(); const popup = await popupPromise;
  await visible(popup.getByRole("heading", { name: "Aluraya · Label pelayanan farmasi", exact: true }));
  await visible(popup.getByText(/Label bukan bukti pemberian obat/)); await popup.close();
  await page.getByRole("button", { name: "Siapkan penyerahan obat", exact: true }).click();
  const prepareForm = page.locator("form").filter({ has: page.getByRole("button", { name: "Simpan persiapan dan reservasi", exact: true }) });
  await prepareForm.locator('input[name="quantity"]').fill("1.0000");
  await visible(page.getByText("SYN_PH_A: 1.0000 BOX", { exact: true }));
  await visible(page.getByText("SYN_PH_B: 3.0000 UNIT", { exact: true }));
  const stockPager = prepareForm.getByRole("group", { name: "Halaman stok persiapan", exact: true });
  await prepareForm.locator('select[name="component_0"]').selectOption("SYN_PH_B");
  const allocationStock = prepareForm.locator('select[name="stock_0"]'), quantityInput = prepareForm.locator('input[name="allocation_quantity_0"]'), fefoInput = prepareForm.locator('input[name="fefo_0"]');
  const stockChoices = await allocationStock.locator("option").evaluateAll(options => options.map(option => option.value).filter(Boolean));
  assert.ok(stockChoices.length > 0, "Eligible drug B stock must be present on first page.");
  const selectedStock = stockChoices[0]; await allocationStock.selectOption(selectedStock);
  await quantityInput.fill("3.0000"); await fefoInput.fill("Synthetic UI retained allocation across stock pages");
  assert.equal(await stockPager.getByRole("button", { name: "Berikutnya", exact: true }).isEnabled(), true, "Synthetic UI fixture must contain more than20stock candidates.");
  await Promise.all([page.waitForResponse(response => { const url = new URL(response.url()); return url.pathname.endsWith("/stock") && url.searchParams.get("offset") === "20" && response.ok(); }), stockPager.getByRole("button", { name: "Berikutnya", exact: true }).click()]);
  await page.waitForFunction(() => document.querySelector('select[name="stock_0"] option:checked')?.textContent?.includes("Pilihan halaman lain"));
  assert.equal(await allocationStock.inputValue(), selectedStock); assert.equal(await quantityInput.inputValue(), "3.0000"); assert.equal(await fefoInput.inputValue(), "Synthetic UI retained allocation across stock pages"); assert.equal(await prepareForm.locator('input[name="quantity"]').inputValue(), "1.0000");
  await Promise.all([page.waitForResponse(response => { const url = new URL(response.url()); return url.pathname.endsWith("/stock") && url.searchParams.get("offset") === "0" && response.ok(); }), stockPager.getByRole("button", { name: "Sebelumnya", exact: true }).click()]);
  await page.waitForFunction(() => { const option = document.querySelector('select[name="stock_0"] option:checked'); return option && !option.textContent?.includes("Pilihan halaman lain"); });
  assert.equal(await allocationStock.inputValue(), selectedStock); assert.equal(await quantityInput.inputValue(), "3.0000"); assert.equal(await fefoInput.inputValue(), "Synthetic UI retained allocation across stock pages");
  await noOverflow("desktop paginated preparation form"); await page.setViewportSize({ width: 390, height: 844 }); await noOverflow("mobile paginated preparation form"); await page.setViewportSize({ width: 1440, height: 1100 });
  await prepareForm.getByRole("button", { name: "Batal", exact: true }).click();
  pass("stock Next/Previous preserves selected batch, quantity, FEFO evidence and output across pages");
  pass("approved two-ingredient recipe, current safety, independent workflow and protected label render correctly");

  step = "documentary reconciliation, quality and financial return status";
  await tab("Retur & mutu", "Retur, rekonsiliasi dan tindak lanjut mutu");
  await visible(page.getByText("Synthetic Pharmacovigilance Exercise", { exact: true }));
  await visible(page.getByText("Synthetic Documentary Medication", { exact: false }));
  await noOverflow("desktop follow-up");
  await openCase(fixture.sample_completed_case_id);
  await tab("Retur & mutu", "Retur, rekonsiliasi dan tindak lanjut mutu");
  await visible(page.getByText("Menunggu telaah finansial", { exact: true }));
  await visible(page.getByText(/Stok kembali sebagai karantina dan tidak langsung layak pakai/));
  pass("documentary reconciliation, linked Quality report and quarantined return awaiting financial review are visible");

  step = "mobile case tabs and screenshot";
  await openCase(fixture.sample_case_id);
  await page.setViewportSize({ width: 390, height: 844 });
  await noOverflow("mobile compound overview");
  for (const [name, heading] of [["Telaah keselamatan", "Keselamatan RME saat ini"], ["Klarifikasi dokter", "Klarifikasi dan perubahan resep"], ["Persiapan & serah obat", "Daftar persiapan dan serah obat"], ["Retur & mutu", "Retur, rekonsiliasi dan tindak lanjut mutu"], ["Batch & pengendalian", "Keterlacakan batch dan pengendalian stok"], ["Histori bukti", "Histori keputusan dan transaksi pelayanan"]]) {
    await tab(name, heading); await noOverflow(`mobile ${name}`);
  }
  await tab("Resep & status", "Resep efektif dan status pelayanan");
  await page.setViewportSize({ width: 1440, height: 1100 });
  await noOverflow("final desktop compound overview");
  await page.evaluate(() => window.scrollTo(0, 0));
  await mkdir(path.dirname(screenshot), { recursive: true });
  await page.screenshot({ path: screenshot, fullPage: true, animations: "disabled" });
  assert.deepEqual(failedRequests, [], "Browser requests must not fail.");
  assert.deepEqual(runtimeErrors, [], "Browser must not emit runtime errors.");
  pass("all case tabs fit 390px; desktop screenshot captured with no failed API request or runtime error");
  passed = true;
  console.log(JSON.stringify({ status: "passed", checks: results.length, viewport_widths: [1440, 390], screenshot, synthetic_data_only: true }));
} catch (error) {
  console.error(JSON.stringify({ status: "failed", step, error: safe(error instanceof Error ? error.message : "UI check failed"), runtime_errors: runtimeErrors, failed_requests: failedRequests }));
  process.exitCode = 1;
} finally {
  await context.close(); await browser.close();
  if (passed && process.argv.includes("--release")) await writeFile(donePath, "UI verification passed\n", { mode: 0o600 });
}
