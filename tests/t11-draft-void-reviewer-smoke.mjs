#!/usr/bin/env node
process.env.T11_API_PORT ??= "8126";
process.env.T11_WEB_PORT ??= "3146";
if (!process.argv.includes("--draft-void-reviewer-review")) process.argv.push("--draft-void-reviewer-review");
await import("./t11-smoke.mjs");
