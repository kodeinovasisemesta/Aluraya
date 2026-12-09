#!/usr/bin/env node
process.env.T11_API_PORT ??= "8110";
process.env.T11_WEB_PORT ??= "3130";
if (!process.argv.includes("--withdraw-review")) process.argv.push("--withdraw-review");
await import("./t11-smoke.mjs");
