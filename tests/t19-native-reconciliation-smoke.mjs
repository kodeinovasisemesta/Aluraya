#!/usr/bin/env node
// Real internal posting and reversal fixtures in a newly created disposable DB.
process.env.T11_API_PORT ??= "8169";
process.env.T11_WEB_PORT ??= "3189";
if (!process.argv.includes("--native-reversal-review")) process.argv.push("--native-reversal-review");
if (!process.argv.includes("--native-reconciliation")) process.argv.push("--native-reconciliation");
await import("./t11-smoke.mjs");
