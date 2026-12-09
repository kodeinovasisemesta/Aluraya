import assert from "node:assert/strict";
import { createHmac } from "node:crypto";
import { readFile, writeFile } from "node:fs/promises";
import path from "node:path";
import { fileURLToPath } from "node:url";

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
assert.ok(process.env.PLAYWRIGHT_MODULE_URL?.startsWith("file://"), "Set PLAYWRIGHT_MODULE_URL to a local Playwright module.");
const { chromium } = await import(process.env.PLAYWRIGHT_MODULE_URL);

const fixture = JSON.parse(await readFile(path.join(root, "work/t09-ui-fixture.json"), "utf8"));
assert.match(fixture.database, /^aluraya_t09_[0-9]+_[a-f0-9]+_test$/);
const browser = await chromium.launch({ headless: true, ...(process.env.CHROMIUM_PATH ? { executablePath: process.env.CHROMIUM_PATH } : {}) });
const page = await browser.newPage({ viewport:{ width:1440, height:1000 }, locale:"id-ID", timezoneId:"Asia/Jakarta" });
const failures = [];
page.on("pageerror", error => failures.push(error.message));
function totp(secret) {
  let bits=0, code=0;
  const bytes=[];
  for (const char of secret.replace(/=+$/,"")) {
    const digit="ABCDEFGHIJKLMNOPQRSTUVWXYZ234567".indexOf(char);
    assert.ok(digit>=0);code=(code<<5)|digit;bits+=5;
    if(bits>=8){bytes.push((code>>>(bits-8))&255);bits-=8;}
  }
  const counter=Buffer.alloc(8);counter.writeBigUInt64BE(BigInt(Math.floor(Date.now()/30000)));
  const digest=createHmac("sha1",Buffer.from(bytes)).update(counter).digest();
  return String((digest.readUInt32BE(digest.at(-1)&15)&0x7fffffff)%1000000).padStart(6,"0");
}
try {
  await page.goto(fixture.origin + "/login");
  await page.getByLabel("Email staf", { exact:true }).fill(fixture.clinician_email);
  await page.locator('input[name="password"]').fill(fixture.password);
  // Wait for a fresh MFA interval so an enrollment code cannot be replayed.
  await new Promise(resolve => setTimeout(resolve, 30500 - Date.now() % 30000));
  await page.locator('input[name="mfa_code"]').fill(totp(fixture.clinician_totp_secret));
  await page.getByRole("button", { name:"Masuk ke Aluraya", exact:true }).click();
  await page.waitForURL(url => !url.pathname.includes("/login"), { timeout:30000 });
  await page.goto(fixture.origin + "/emr/encounters/" + fixture.sample_encounter_id);
  await page.getByText("Selesai klinis", { exact:false }).waitFor({ timeout:30000 });
  await page.getByText("Ada 3 hasil atau revisi hasil setelah kunjungan diselesaikan.", { exact:false }).waitFor();
  await page.getByRole("button", { name:"Hasil penunjang", exact:true }).click();
  await page.getByText("7.1250", { exact:false }).first().waitFor();
  await page.getByText("7.2500", { exact:false }).first().waitFor();
  assert.deepEqual(failures, []);
  console.log("PASS browser RME shows late-result notice and both laboratory revisions for completed encounter");
  await writeFile(path.join(root, "work/t09-ui-done"), fixture.database + "\n", { mode:0o600 });
} catch (error) {
  console.error("FAIL browser late-result verification", error instanceof Error ? error.message.replaceAll(fixture.password, "[redacted]").replaceAll(fixture.clinician_email, "[redacted]") : "unknown");
  process.exitCode=1;
} finally {
  await browser.close();
}
