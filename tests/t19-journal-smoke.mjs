#!/usr/bin/env node
// Reuse the T11 composed synthetic clinical/finance scenario, adding T19 checks.
// Source charges and receipts are created through their real owning services.
process.env.T11_API_PORT ??= "8104";
process.env.T11_WEB_PORT ??= "3124";
if (!process.argv.includes("--journal-review")) process.argv.push("--journal-review");
await import("./t11-smoke.mjs");
