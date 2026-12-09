#!/usr/bin/env node
// Uses a fresh isolated database; never accesses local production data.
process.env.T11_API_PORT ??= "8130";
process.env.T11_WEB_PORT ??= "3150";
if (!process.argv.includes("--journal-queue-review")) process.argv.push("--journal-queue-review");
await import("./t11-smoke.mjs");
