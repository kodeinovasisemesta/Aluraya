#!/usr/bin/env node
// Actual posted and reversed fixtures, isolated disposable database only.
process.env.T11_API_PORT ??= "8197";
process.env.T11_WEB_PORT ??= "3217";
if (!process.argv.includes("--native-reversal-review")) process.argv.push("--native-reversal-review");
if (!process.argv.includes("--reversal-proposals")) process.argv.push("--reversal-proposals");
await import("./t11-smoke.mjs");
