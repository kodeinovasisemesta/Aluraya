import { spawnSync } from "node:child_process";
const testURL = process.env.TEST_DATABASE_URL;
if (!testURL || !new URL(testURL).pathname.endsWith("_test")) {
  console.error("TEST_DATABASE_URL must identify a dedicated _test database.");
  process.exit(1);
}
const result = spawnSync("go", ["test", "-race", "./...", "-count=1"], { cwd: "backend", env: process.env, stdio: "inherit" });
process.exit(result.status ?? 1);
