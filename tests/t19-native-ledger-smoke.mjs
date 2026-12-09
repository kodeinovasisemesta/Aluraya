#!/usr/bin/env node
// Real owner-composed synthetic finance sources in a uniquely isolated database.
process.env.T11_API_PORT ??= "8148";
process.env.T11_WEB_PORT ??= "3168";
if (!process.argv.includes("--native-ledger-review")) process.argv.push("--native-ledger-review");
await import("./t11-smoke.mjs");
