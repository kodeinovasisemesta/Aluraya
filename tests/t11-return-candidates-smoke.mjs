#!/usr/bin/env node
// Owner-composed synthetic scenario in an isolated T11 database.
process.env.T11_API_PORT ??= "8116";
process.env.T11_WEB_PORT ??= "3136";
if (!process.argv.includes("--return-candidates-review")) process.argv.push("--return-candidates-review");
await import("./t11-smoke.mjs");
