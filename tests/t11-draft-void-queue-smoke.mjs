#!/usr/bin/env node
process.env.T11_API_PORT ??= "8127";
process.env.T11_WEB_PORT ??= "3147";
if (!process.argv.includes("--draft-void-queue-review")) process.argv.push("--draft-void-queue-review");
await import("./t11-smoke.mjs");
