#!/usr/bin/env node
// Synthetic finance data in a disposable, automatically cleaned T11 database.
process.env.T11_API_PORT ??= "8171";
process.env.T11_WEB_PORT ??= "3191";
for (const flag of ["--native-reversal-review", "--native-reconciliation", "--facility-reconciliation"]) if (!process.argv.includes(flag)) process.argv.push(flag);
await import("./t11-smoke.mjs");
