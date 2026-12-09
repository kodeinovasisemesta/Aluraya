#!/usr/bin/env node
process.env.T11_API_PORT ??= "8123";
process.env.T11_WEB_PORT ??= "3143";
if (!process.argv.includes("--shift-recount-review")) process.argv.push("--shift-recount-review");
await import("./t11-smoke.mjs");
