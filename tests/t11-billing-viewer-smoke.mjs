#!/usr/bin/env node
// Opt-in isolated T11 owner workflow exercising the minimum billing role.
process.env.T11_API_PORT ??= "8118";
process.env.T11_WEB_PORT ??= "3138";
if (!process.argv.includes("--billing-viewer-review")) process.argv.push("--billing-viewer-review");
await import("./t11-smoke.mjs");
