#!/usr/bin/env node
// Runs only against the disposable T19 synthetic database.
process.env.T11_API_PORT ??= '8198';
process.env.T11_WEB_PORT ??= '3218';
for (const flag of ['--native-reversal-review','--reversal-proposals','--proposal-execution']) if (!process.argv.includes(flag)) process.argv.push(flag);
await import('./t11-smoke.mjs');
