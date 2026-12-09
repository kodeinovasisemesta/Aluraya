#!/usr/bin/env node
// Internal posting method in a uniquely named synthetic database only.
process.env.T11_API_PORT ??= "8157";
process.env.T11_WEB_PORT ??= "3177";
if (!process.argv.includes("--native-posting-review")) process.argv.push("--native-posting-review");
await import("./t11-smoke.mjs");
