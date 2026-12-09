#!/usr/bin/env node
// Opt-in isolated synthetic end-to-end test; the ordinary T11 runner is unchanged.
process.env.T11_API_PORT ??= "8128";
process.env.T11_WEB_PORT ??= "3148";
if (!process.argv.includes("--billing-mrn-ui")) process.argv.push("--billing-mrn-review");
await import("./t11-smoke.mjs");
