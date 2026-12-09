#!/usr/bin/env node
process.env.T11_API_PORT ??= "8117";
process.env.T11_WEB_PORT ??= "3137";
if (!process.argv.includes("--return-worklist-review")) process.argv.push("--return-worklist-review");
await import("./t11-smoke.mjs");
