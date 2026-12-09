#!/usr/bin/env node
process.env.T11_API_PORT ??= "8125";
process.env.T11_WEB_PORT ??= "3145";
if (!process.argv.includes("--invoice-void-review")) process.argv.push("--invoice-void-review");
await import("./t11-smoke.mjs");
