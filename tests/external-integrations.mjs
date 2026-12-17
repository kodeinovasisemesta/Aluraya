// Exercise the actual Aluraya connectors and validators for
// BPJS, Kemenkes or a commercial bank. No external connection or operational DB.
import { spawnSync } from "node:child_process";
import { fileURLToPath } from "node:url";

const args = process.argv.slice(2);
if (args.some(arg => !["--check-config", "--json"].includes(arg))) {
  console.error("node tests/external-integrations.mjs [--check-config] [--json]");
  process.exit(2);
}

const groups = [
  {
    name: "BPJS · profil, dokumen dan serah terima manual",
    pkg: "modules/revenue",
    tests: ["TestBPJSManualProfile", "TestBPJSManualHandoff"],
  },
  {
    name: "SATUSEHAT · IHS, Encounter, Condition, rekonsiliasi dan koreksi",
    pkg: "platform/satusehat",
    tests: [
      "TestModesAndFacility", "TestLookupProtocolAndTokenReuse", "TestRedirectAndTokenRejection",
      "TestResultsAndErrors", "TestCancellationDuringTokenRefresh",
      "TestEncounterConfigurationAndScope", "TestEncounterCreateRegistration",
      "TestEncounterUncertainWrites", "TestEncounterLostAcknowledgementReconciliation",
      "TestEncounterReconciliationRejectsDuplicateResources", "TestEncounterRejectsUnsafePagingTargetBeforeSecondRequest",
      "TestProgressWriteLostThenRecoveredByExactRead", "TestProgressRefusesConflictingHistoryOrIdentity",
      "TestConditionCreatedAndRecoveredFromUncertainWrite", "TestConditionRejectsUncertainSourceAndReceipts",
      "TestFinishLostResponseReconcilesWithoutDuplicateWrite", "TestFinishRejectsDuplicateOrUnmatchedConditions",
      "TestDepartureCorrectionLostResponseAndReplay", "TestDepartureCorrectionRejectsStaleOrUnrelatedRemoteData",
    ],
  },
  {
    name: "Pembayaran · permintaan, konfirmasi, refund dan callback bertanda tangan",
    pkg: "app",
    tests: ["TestSignedBillingGatewayConfiguration", "TestSignedBillingGatewayProtocol", "TestGatewayCallbackReference"],
  },
  {
    name: "Kesiapan · validasi konfigurasi",
    pkg: "app",
    tests: ["TestOfflineConnectorConfiguration"],
  },
  {
    name: "Pilot · tolak konektor tanpa verifikasi mitra",
    pkg: "modules/governance",
    tests: ["TestPilotReadinessPolicy"],
  },
];

function subset(keys) {
  return Object.fromEntries(keys.filter(key => Object.hasOwn(process.env, key)).map(key => [key, process.env[key]]));
}

// Do not inherit TEST_DATABASE_URL, credentials, proxy settings or build hooks.
// Use only previously installed tooling and modules.
const env = {
  ...subset(["PATH", "HOME", "USERPROFILE", "TMPDIR", "TMP", "TEMP", "SystemRoot", "GOCACHE", "GOMODCACHE", "GOPATH"]),
  GOENV: "off", GOPROXY: "off", GOVCS: "*:off",
};
const cwd = fileURLToPath(new URL("../backend", import.meta.url));
const run = (args, extra = {}) => spawnSync("go", args, {
  cwd, env: { ...env, ...extra }, encoding: "utf8", timeout: 180000, maxBuffer: 16 * 1024 * 1024,
});
const required = groups.flatMap(g => g.tests);
const packages = [...new Set(groups.map(g => "./internal/" + g.pkg))];
const check = run(["test", "-mod=readonly", "-count=1", "-json", "-run", "^(" + required.join("|") + ")$", ...packages]);
const passed = new Set();
const buildFailures = new Set();
// A zero exit status alone is not sufficient. A renamed, skipped or missing
// required test must fail this run. Never forward raw output to the report.
for (const line of (check.stdout || "").split("\n")) {
  if (!line) continue;
  let ev;
  try { ev = JSON.parse(line); } catch { continue; }
  if (ev.Action === "build-fail" && /^aluraya\/backend\/[a-z0-9_/-]+$/.test(ev.ImportPath)) buildFailures.add(ev.ImportPath);
  if (ev.Action === "pass" && ev.Test) passed.add(ev.Package + "/" + ev.Test);
}
const contracts = groups.map(({ name, pkg, tests }) => {
  const missing = tests.filter(test => !passed.has("aluraya/backend/internal/" + pkg + "/" + test));
  return { name, passed: tests.length - missing.length, total: tests.length, missing };
});
const result = {
  mode: "offline", live_verified: false, bpjs: "manual_only",
  contracts_ok: check.status === 0 && contracts.every(group => !group.missing.length), contracts,
  build_failures: [...buildFailures],
};
let ok = result.contracts_ok;

const statuses = {
  invalid_configuration: "Konfigurasi tidak valid",
  not_configured: "Nonaktif",
  sandbox_patient_only: "Konfigurasi sandbox IHS saja",
  sandbox_configured: "Konfigurasi sandbox termasuk pemetaan Encounter",
  configured_unverified: "Konfigurasi terbaca, penyedia belum diverifikasi",
};
if (args.includes("--check-config")) {
  // Only this process receives connector settings. No calls to a provider.
  const config = run(["run", "-mod=readonly", "./cmd/integration-check"], subset([
    "APP_ENV", "SATUSEHAT_MODE", "SATUSEHAT_SANDBOX_FACILITY_ID", "SATUSEHAT_SANDBOX_CLIENT_ID",
    "SATUSEHAT_SANDBOX_CLIENT_SECRET", "SATUSEHAT_SANDBOX_ORGANIZATION_ID", "SATUSEHAT_SANDBOX_UNIT_ID",
    "SATUSEHAT_SANDBOX_LOCATION_ID", "SATUSEHAT_SANDBOX_STAFF_ID", "SATUSEHAT_SANDBOX_PRACTITIONER_ID",
    "PAYMENT_GATEWAY_DRIVER", "PAYMENT_GATEWAY_PROVIDER", "PAYMENT_GATEWAY_URL",
    "PAYMENT_GATEWAY_TIMEOUT", "PAYMENT_GATEWAY_SECRET", "PAYMENT_CHECKOUT_ORIGIN",
  ]));
  let parsed;
  try { parsed = JSON.parse(config.stdout); } catch { /* Do not log the process output. */ }
  if (Object.hasOwn(statuses, parsed?.satusehat) && Object.hasOwn(statuses, parsed?.payment_gateway)) {
    result.config = { satusehat: parsed.satusehat, payment_gateway: parsed.payment_gateway };
  }
  result.config_ok = config.status === 0 && !!result.config;
  ok &&= result.config_ok;
}

if (args.includes("--json")) {
  console.log(JSON.stringify(result, null, 2));
} else {
  console.log("Uji lokal Aluraya · tidak menguji koneksi mitra");
  for (const { name, passed, total, missing } of contracts) {
    console.log("  " + passed + "/" + total + "  " + name);
    if (missing.length) console.error("  Belum lulus — " + missing.join(", "));
  }
  console.log("BPJS · Jalur manual. VClaim, Antrean JKN dan pengiriman E-Klaim belum terhubung.");
  if (result.config) {
    console.log("SATUSEHAT · " + statuses[result.config.satusehat]);
    console.log("Pembayaran · " + statuses[result.config.payment_gateway]);
  } else if ("config_ok" in result) {
    console.error("Periksa APP_ENV, toolchain Go dan dependensi lokal.");
  } else {
    console.log("Konfigurasi lingkungan tidak dibaca. Gunakan --check-config untuk memeriksanya.");
  }
  for (const pkg of buildFailures) console.error("Kompilasi gagal — " + pkg);
  if (!ok) console.error("Periksa panduan docs/PANDUAN-UJI-INTEGRASI-EKSTERNAL.md.");
}
if (!ok) process.exitCode = 1;
