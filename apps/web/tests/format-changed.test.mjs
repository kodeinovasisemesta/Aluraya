import { test } from "node:test";
import assert from "node:assert/strict";
import { parseArgs, selectWebFiles } from "../scripts/format-changed.mjs";

test("only changed web source files are handed to Prettier, relative to the web app", () => {
  const changed = [
    "apps/web/src/app/layout.tsx",
    "apps/web/src/lib/api/proxy-policy.ts",
    "apps/web/tests/proxy-policy.test.mjs",
    "apps/web/package.json",
    "apps/web/src/app/globals.css",
    "apps/web/src/app/fonts/InterVariable.woff2",
    "apps/web/AGENTS.md",
    "apps/website/src/page.tsx",
    "backend/internal/modules/identity/service.go",
    "deploy/backup-crypto.test.mjs",
    "apps/web/src/app/layout.tsx",
    ""
  ];
  assert.deepEqual(selectWebFiles(changed, "apps/web/"), [
    "package.json",
    "src/app/globals.css",
    "src/app/layout.tsx",
    "src/lib/api/proxy-policy.ts",
    "tests/proxy-policy.test.mjs"
  ]);
  assert.deepEqual(selectWebFiles(["apps/web/src/a.ts"], "apps/web"), ["src/a.ts"], "prefix without trailing slash");
});

test("format options accept only --check and --base <ref>", () => {
  assert.deepEqual(parseArgs([]), { check: false, base: undefined });
  assert.deepEqual(parseArgs(["--check", "--base", "origin/staging"]), { check: true, base: "origin/staging" });
  for (const bad of [["--write"], ["--base"], ["--base", "--check"], ["src/app/layout.tsx"]]) {
    assert.throws(() => parseArgs(bad), /Argumen tidak dikenal/, bad.join(" "));
  }
});
