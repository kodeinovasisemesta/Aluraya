#!/usr/bin/env node
// Actual internal posting and reversal, only within a disposable synthetic DB.
process.env.T11_API_PORT ??= "8167";
process.env.T11_WEB_PORT ??= "3187";
if (!process.argv.includes("--native-reversal-review")) process.argv.push("--native-reversal-review");
await import("./t11-smoke.mjs");
