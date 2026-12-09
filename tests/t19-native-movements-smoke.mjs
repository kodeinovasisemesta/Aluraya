#!/usr/bin/env node
// Real native postings/reversals in a disposable, automatically cleaned database.
process.env.T11_API_PORT ??= "8175";
process.env.T11_WEB_PORT ??= "3195";
for (const flag of ["--native-reversal-review", "--native-movements"]) if (!process.argv.includes(flag)) process.argv.push(flag);
await import("./t11-smoke.mjs");
