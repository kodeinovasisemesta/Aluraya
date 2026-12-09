#!/usr/bin/env node
// Builds real clinical and settlement sources in a fresh isolated database.
process.env.T11_API_PORT ??= "8129";
process.env.T11_WEB_PORT ??= "3149";
if (!process.argv.includes("--journal-link-review")) process.argv.push("--journal-link-review");
await import("./t11-smoke.mjs");
