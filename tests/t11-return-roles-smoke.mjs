#!/usr/bin/env node
// Synthetic owner integration, opt-in; never targets the primary database.
process.env.T11_API_PORT ??= "8119";
process.env.T11_WEB_PORT ??= "3139";
if (!process.argv.includes("--return-roles-review")) process.argv.push("--return-roles-review");
await import("./t11-smoke.mjs");
