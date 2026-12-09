#!/usr/bin/env node
process.env.T11_API_PORT ??= "8122";
process.env.T11_WEB_PORT ??= "3142";
if (!process.argv.includes("--cashier-roles-review")) process.argv.push("--cashier-roles-review");
await import("./t11-smoke.mjs");
