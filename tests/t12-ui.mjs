#!/usr/bin/env node
// Actual browser verification against an isolated synthetic T12 fixture.
import assert from "node:assert/strict";
import { createHash, createHmac } from "node:crypto";
import { mkdir, readFile, writeFile } from "node:fs/promises";
import path from "node:path";
import { fileURLToPath } from "node:url";

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const fixture = JSON.parse(await readFile(path.join(root, "work/t12-ui-fixture.json"), "utf8"));
const origin = new URL(fixture.origin);
assert.equal(origin.protocol, "http:"); assert.ok(["localhost", "127.0.0.1"].includes(origin.hostname));
for (const key of ["sample_release_id", "email", "password", "totp_secret", "reviewer_email", "reviewer_totp_secret"]) assert.ok(fixture[key], "Missing private fixture field: " + key);
const moduleURL = process.env.PLAYWRIGHT_MODULE_URL;
assert.ok(moduleURL?.startsWith("file://"), "Choose an installed local Playwright module with PLAYWRIGHT_MODULE_URL.");
const screenshot = process.env.T12_PILOT_SCREENSHOT ?? "/Users/rly/Documents/Codex/2026-11-23/bua/outputs/ALURAYA-PILOT-T12.png";
const secrets = Object.entries(fixture).filter(([key]) => /password|secret|email/.test(key)).map(([, value]) => String(value));
const safe = value => secrets.reduce((text, secret) => secret ? text.split(secret).join("[redacted]") : text, String(value));
const { chromium } = await import(moduleURL), browser = await chromium.launch({ headless: true });
const contexts = [], errors = [], failures = [], results = [];
const runID = Date.now().toString(36), base = "governance/pilot";
let step = "initialization", passed = false;
function totp(secret) {
  const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567", bytes = []; let bits = 0, value = 0;
  for (const ch of secret.replace(/=+$/, "")) { const n = alphabet.indexOf(ch); assert.ok(n >= 0); value = (value << 5) | n; bits += 5; if (bits >= 8) { bytes.push((value >>> (bits - 8)) & 255); bits -= 8; } }
  const counter = Buffer.alloc(8); counter.writeBigUInt64BE(BigInt(Math.floor(Date.now() / 30000)));
  const digest = createHmac("sha1", Buffer.from(bytes)).update(counter).digest(), offset = digest.at(-1) & 15;
  const code = ((digest.readUInt32BE(offset) & 0x7fffffff) % 1000000).toString().padStart(6, "0"); secrets.push(code); return code;
}
function pass(name) { results.push(name); console.log("PASS " + name); }
async function visible(locator) { await locator.first().waitFor({ state: "visible" }); }
async function overflow(page, label) { await page.evaluate(() => document.fonts.ready); const size = await page.evaluate(() => ({ width: innerWidth, document: document.documentElement.scrollWidth, body: document.body.scrollWidth })); assert.ok(size.document <= size.width + 1 && size.body <= size.width + 1, label + ": document overflow"); }
async function api(context, route) { const response = await context.request.get(origin.origin + "/api/backend/" + route); assert.equal(response.status(), 200, "read-only fixture evidence " + route); return response.json(); }
async function login(email, secret) {
  const context = await browser.newContext({ viewport: { width: 1440, height: 1100 }, locale: "id-ID", timezoneId: "Asia/Jakarta", acceptDownloads: true }); contexts.push(context);
  const page = await context.newPage(); page.setDefaultTimeout(30000);
  page.on("pageerror", e => errors.push(safe(e.message)));
  page.on("response", response => { if (response.url().includes("/api/backend/") && response.status() >= 400) failures.push({ path: new URL(response.url()).pathname, status: response.status() }); });
  await page.goto(origin.origin + "/login"); await page.getByLabel("Email staf", { exact: true }).fill(email); await page.getByLabel("Kata sandi", { exact: true }).fill(fixture.password); await page.locator('input[name="mfa_code"]').fill(totp(secret));
  await Promise.all([page.waitForURL(/\/workspace$/, { timeout: 60000 }), page.getByRole("button", { name: "Masuk ke Aluraya", exact: true }).click()]); return { context, page };
}
async function tab(page, name, heading) { await page.getByRole("button", { name, exact: true }).click(); await visible(page.getByRole("heading", { name: heading, exact: true })); }
async function actionEvidence(form, reason) { await form.locator('textarea[name="reason"]').fill(reason); await form.locator('input[name="evidence_ref"]').fill("SYN_UI_PRIVATE_PILOT_" + runID); await form.getByRole("checkbox").last().check(); }
async function submit(page, form, label, suffix, method = "POST") {
  const invalid = await form.locator("input,select,textarea").evaluateAll(elements => elements.filter(element => !element.checkValidity()).map(element => ({ field: element.name, message: element.validationMessage })));
  assert.deepEqual(invalid, [], label + ": valid form fields required before submission");
  const waiting = page.waitForResponse(response => response.request().method() === method && new URL(response.url()).pathname.endsWith(suffix));
  await form.getByRole("button", { name: label, exact: true }).click(); const response = await waiting; assert.ok([200, 201].includes(response.status()), label + ": " + response.status()); return response.json();
}
function formFor(page, button) { return page.locator("form").filter({ has: page.getByRole("button", { name: button, exact: true }) }); }

try {
  step = "MFA and pilot list";
  const maker = await login(fixture.email, fixture.totp_secret), page = maker.page;
  await page.goto(origin.origin + "/pilot"); await visible(page.getByRole("heading", { name: "Paket pilot rawat jalan", exact: true }));
  await overflow(page, "desktop pilot list"); await page.setViewportSize({ width: 390, height: 844 }); await overflow(page, "mobile pilot list"); await page.setViewportSize({ width: 1440, height: 1100 });
  pass("MFA login and actual pilot list fit desktop1440 and mobile390");

  let releaseID = fixture.sample_release_id, releasePath = `${base}/releases/${releaseID}`;
  let current = await api(maker.context, releasePath);
  await page.goto(origin.origin + "/pilot/releases/" + releaseID); await visible(page.getByRole("heading", { name: "Kesiapan yang harus ditelaah", exact: true }));
  if (current.item.status === "closed") {
    await tab(page, "Cakupan & SOP", "Matriks kapabilitas pilot"); await page.getByRole("button", { name: "Buat revisi dari paket ini", exact: true }).click();
    const form = formFor(page, "Buat draft revisi"); await actionEvidence(form, "Synthetic UI fresh rehearsal revision retains prior decision history");
    const created = await submit(page, form, "Buat draft revisi", `/releases/${releaseID}/revisions`); releaseID = created.item.id; releasePath = `${base}/releases/${releaseID}`;
    await page.waitForURL(origin.origin + "/pilot/releases/" + releaseID); current = await api(maker.context, releasePath);
  }
  assert.equal(current.item.status, "draft", "UI fixture must provide an editable synthetic release"); assert.equal(current.item.purpose, "engineering_rehearsal"); assert.equal(current.readiness.ready, false, "UI fixture must retain missing engineering gates");

  step = "scope change navigation guard";
  await tab(page, "Cakupan & SOP", "Matriks kapabilitas pilot"); await page.getByRole("button", { name: "Ubah cakupan draft", exact: true }).click();
  await visible(page.getByRole("heading", { name: "Ubah cakupan draft", exact: true }));
  const edit = formFor(page, "Simpan cakupan draft"), originalName = await edit.locator('input[name="name"]').inputValue(), originalCapabilities = await edit.locator("[data-capability-index]").count();
  assert.ok(originalCapabilities > 0);
  await edit.getByRole("button", { name: "Hapus kapabilitas dari draft", exact: true }).first().click();
  let dialogSeen = false; page.once("dialog", async dialog => { dialogSeen = true; await dialog.dismiss(); });
  await page.getByRole("button", { name: "Periksa ulang kesiapan", exact: true }).click();
  assert.equal(dialogSeen, true, "Refresh must confirm before discarding a capability removal"); assert.equal(await edit.locator("[data-capability-index]").count(), originalCapabilities - 1);
  await edit.getByRole("button", { name: "Batal", exact: true }).click(); assert.equal((await api(maker.context, releasePath)).item.capabilities.length, originalCapabilities);
  pass("capability-only removal triggers unsaved refresh guard and cancel preserves server scope");

  step = "scope edit with requirement list";
  await page.getByRole("button", { name: "Ubah cakupan draft", exact: true }).click(); const scopeForm = formFor(page, "Simpan cakupan draft");
  await scopeForm.locator('input[name="name"]').fill(originalName + " UI rehearsal");
  const initialRequirements = current.item.capabilities[0].requirement_ids, extraRequirement = initialRequirements.includes("FR-CORE-02") ? "FR-CORE-03" : "FR-CORE-02";
  await scopeForm.locator('input[name="capability_0_requirements"]').fill([...new Set([...initialRequirements, extraRequirement])].join(", "));
  await actionEvidence(scopeForm, "Synthetic UI scope review preserves explicit requirement list and all source controls");
  const updated = await submit(page, scopeForm, "Simpan cakupan draft", `/releases/${releaseID}`, "PATCH"); assert.equal(updated.item.name, originalName + " UI rehearsal"); assert.ok(updated.item.capabilities[0].requirement_ids.includes(extraRequirement));
  await visible(page.getByRole("heading", { name: "Matriks kapabilitas pilot", exact: true }));
  pass("draft scope saves through UI with exact capability requirement list and latest source version");

  step = "issue and independent resolution";
  await tab(page, "Masalah", "Masalah dan tindak lanjut"); await page.getByRole("button", { name: "Catat masalah baru", exact: true }).click();
  const issueForm = formFor(page, "Simpan catatan pilot"); await issueForm.locator('input[name="title"]').fill("Synthetic UI patient identity blocker " + runID); await issueForm.locator('select[name="severity"]').selectOption("blocker"); await issueForm.locator('select[name="risk_class"]').selectOption("patient_identity"); await issueForm.locator('textarea[name="description"]').fill("Synthetic rehearsal issue used to verify independent investigation and immutable resolution evidence."); await actionEvidence(issueForm, "Synthetic UI issue reported from actual rehearsal review");
  const issue = (await submit(page, issueForm, "Simpan catatan pilot", `/releases/${releaseID}/issues`)).item;
  await visible(page.locator(`[data-record-id="${issue.id}"]`)); assert.equal(await page.locator(`[data-record-id="${issue.id}"]`).getByRole("button", { name: "Telaah penyelesaian masalah", exact: true }).isDisabled(), true);
  const reviewer = await login(fixture.reviewer_email, fixture.reviewer_totp_secret); await reviewer.page.goto(origin.origin + "/pilot/releases/" + releaseID); await visible(reviewer.page.getByRole("heading", { name: "Kesiapan yang harus ditelaah", exact: true })); await tab(reviewer.page, "Masalah", "Masalah dan tindak lanjut");
  await reviewer.page.locator(`[data-record-id="${issue.id}"]`).getByRole("button", { name: "Telaah penyelesaian masalah", exact: true }).click(); const resolution = formFor(reviewer.page, "Simpan penyelesaian masalah"); await actionEvidence(resolution, "Synthetic UI independent resolver confirms identity rehearsal correction");
  await submit(reviewer.page, resolution, "Simpan penyelesaian masalah", `/issues/${issue.id}/resolve`); assert.ok((await api(maker.context, releasePath)).issues.find(row => row.id === issue.id).resolution?.id);
  pass("issue reporter cannot resolve own blocker and independent reviewer records source resolution");

  step = "engineering evidence and independent review";
  await page.goto(origin.origin + "/pilot/releases/" + releaseID); await visible(page.getByRole("heading", { name: "Kesiapan yang harus ditelaah", exact: true })); await tab(page, "Bukti gate", "Bukti dan penelaahan gate"); await page.getByRole("button", { name: "Tambahkan bukti gate", exact: true }).click();
  const evidenceForm = formFor(page, "Simpan catatan pilot"), source = "Synthetic engineering UI rehearsal evidence\n";
  await writeFile(path.join(root, "work/t12-ui-evidence.txt"), source, { mode: 0o600 }); const hash = createHash("sha256").update(source).digest("hex");
  await evidenceForm.locator('select[name="gate_code"]').selectOption("e2e"); await evidenceForm.locator('select[name="origin"]').selectOption("engineering"); await evidenceForm.locator('input[name="reference"]').fill("SYN_UI_ENGINEERING_SOURCE_" + runID); await evidenceForm.locator('input[name="content_sha256"]').fill(hash); await evidenceForm.locator('textarea[name="summary"]').fill("Synthetic engineering source checks browser rehearsal only; no RS or external partner attestation."); await actionEvidence(evidenceForm, "Synthetic UI source evidence records engineering origin explicitly");
  const evidence = (await submit(page, evidenceForm, "Simpan catatan pilot", `/releases/${releaseID}/evidence`)).item; await visible(page.locator(`[data-record-id="${evidence.id}"]`)); assert.equal(await page.locator(`[data-record-id="${evidence.id}"]`).getByRole("button", { name: "Telaah bukti gate", exact: true }).isDisabled(), true);
  await reviewer.page.goto(origin.origin + "/pilot/releases/" + releaseID); await visible(reviewer.page.getByRole("heading", { name: "Kesiapan yang harus ditelaah", exact: true })); await tab(reviewer.page, "Bukti gate", "Bukti dan penelaahan gate"); await reviewer.page.locator(`[data-record-id="${evidence.id}"]`).getByRole("button", { name: "Telaah bukti gate", exact: true }).click();
  const review = formFor(reviewer.page, "Simpan penelaahan bukti"); await review.locator('select[name="review_outcome"]').selectOption("accepted"); await actionEvidence(review, "Synthetic UI independent review accepts engineering evidence for its bounded scope"); await submit(reviewer.page, review, "Simpan penelaahan bukti", `/evidence/${evidence.id}/review`);
  current = await api(maker.context, releasePath); assert.equal(current.evidence.find(row => row.id === evidence.id).review.outcome, "accepted"); assert.equal(current.evidence.find(row => row.id === evidence.id).origin, "engineering"); assert.equal(current.readiness.ready, false);
  pass("engineering gate evidence retains source hash and requires independent review without granting RS acceptance");

  step = "submitted no-go and immutable manifest";
  await page.goto(origin.origin + "/pilot/releases/" + releaseID); await visible(page.getByRole("heading", { name: "Kesiapan yang harus ditelaah", exact: true })); await tab(page, "Keputusan & manifest", "Penelaahan paket dan manifest"); await page.getByRole("button", { name: "Ajukan paket untuk keputusan", exact: true }).click();
  const submission = formFor(page, "Ajukan paket untuk reviewer"); await actionEvidence(submission, "Synthetic UI bounded scope submitted with missing gates still explicit"); await submit(page, submission, "Ajukan paket untuk reviewer", `/releases/${releaseID}/submit`);
  await visible(page.getByRole("heading", { name: "Penelaahan paket dan manifest", exact: true })); assert.equal(await page.getByRole("button", { name: "Telaah keputusan go/no-go", exact: true }).isDisabled(), true);
  await reviewer.page.goto(origin.origin + "/pilot/releases/" + releaseID); await visible(reviewer.page.getByRole("heading", { name: "Kesiapan yang harus ditelaah", exact: true })); await tab(reviewer.page, "Keputusan & manifest", "Penelaahan paket dan manifest"); await reviewer.page.getByRole("button", { name: "Telaah keputusan go/no-go", exact: true }).click();
  const decisionForm = formFor(reviewer.page, "Simpan keputusan pilot"); assert.equal(await decisionForm.locator('select[name="decision_outcome"] option[value="go"]').count(), 0, "GO must not be offered while required gates are missing"); await actionEvidence(decisionForm, "Synthetic UI reviewer records no-go because required gates remain unsatisfied");
  const decided = await submit(reviewer.page, decisionForm, "Simpan keputusan pilot", `/releases/${releaseID}/decisions`); assert.equal(decided.item.outcome, "no_go"); assert.equal(decided.item.acknowledgement, "no_go_review_only");
  await visible(reviewer.page.getByRole("heading", { name: "Keputusan yang tersimpan", exact: true })); await reviewer.page.getByText("Telaah snapshot keputusan", { exact: true }).click(); await visible(reviewer.page.getByRole("heading", { name: "Kesiapan pada waktu keputusan", exact: true }));
  const manifest = await api(reviewer.context, releasePath + "/manifest"); assert.equal(manifest.historical, true); assert.equal(manifest.deployment_executed, false); assert.equal(manifest.external_delivery_verified, false); assert.equal(manifest.snapshot_hash, decided.item.snapshot_hash); assert.ok(manifest.snapshot.issues.some(row => row.id === issue.id));
  const downloadWaiting = reviewer.page.waitForEvent("download"); await reviewer.page.getByRole("button", { name: "Unduh manifest pilot", exact: true }).click(); const downloaded = await downloadWaiting; assert.match(downloaded.suggestedFilename(), /^ALURAYA-PILOT-.*\.json$/);
  pass("missing gates permit independent NO-GO only, with immutable decision snapshot and protected manifest download");

  step = "mobile tabs and screenshot";
  await page.goto(origin.origin + "/pilot/releases/" + releaseID); await visible(page.getByRole("heading", { name: "Kesiapan yang harus ditelaah", exact: true })); await page.setViewportSize({ width: 390, height: 844 });
  for (const [name, heading] of [["Cakupan & SOP", "Matriks kapabilitas pilot"], ["Bukti gate", "Bukti dan penelaahan gate"], ["Masalah", "Masalah dan tindak lanjut"], ["Keputusan & manifest", "Keputusan yang tersimpan"], ["Histori", "Histori paket pilot"], ["Kesiapan", "Kesiapan yang harus ditelaah"]]) { await tab(page, name, heading); await overflow(page, "mobile pilot " + name); }
  pass("all pilot detail tabs fit390px and preserve scope, evidence, expiry, issues and history");
  await page.setViewportSize({ width: 1440, height: 1100 }); await page.evaluate(() => scrollTo(0, 0)); await overflow(page, "final desktop pilot"); await mkdir(path.dirname(screenshot), { recursive: true }); await page.screenshot({ path: screenshot, fullPage: true, animations: "disabled" }); assert.deepEqual(errors, [], "No browser runtime errors"); assert.deepEqual(failures, [], "No failed browser API requests");
  pass("desktop pilot screenshot captured without runtime or API error"); passed = true;
  console.log(JSON.stringify({ status: "passed", checks: results.length, viewport_widths: [1440, 390], screenshot, synthetic_data_only: true, operational_activation: false }));
} catch (error) { console.error(JSON.stringify({ status: "failed", step, error: safe(error instanceof Error ? error.message : "UI verification failed"), runtime_errors: errors, failed_requests: failures })); process.exitCode = 1; }
finally { for (const context of contexts) await context.close(); await browser.close(); if (passed && process.argv.includes("--release")) await writeFile(path.join(root, "work/t12-ui-done"), "UI verification passed\n", { mode: 0o600 }); }
