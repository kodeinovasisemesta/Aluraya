#!/usr/bin/env node
process.env.T11_API_PORT ??= "8124";
process.env.T11_WEB_PORT ??= "3144";
if (!process.argv.includes("--invoice-officer-review")) process.argv.push("--invoice-officer-review");
await import("./t11-smoke.mjs");
