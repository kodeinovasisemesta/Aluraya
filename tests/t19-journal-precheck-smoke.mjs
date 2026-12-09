#!/usr/bin/env node
// Synthetic, isolated owner-composed sources; no user data or external services.
process.env.T11_API_PORT ??= "8113";
process.env.T11_WEB_PORT ??= "3133";
if (!process.argv.includes("--precheck-review")) process.argv.push("--precheck-review");
await import("./t11-smoke.mjs");
