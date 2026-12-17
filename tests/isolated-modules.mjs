// Each rehearsal creates a new local PostgreSQL database. Never reset the application DB.
import { execFileSync } from "node:child_process";
import { randomBytes } from "node:crypto";
import assert from "node:assert/strict";

export function isolatedTests(suite, modules, pattern) {
  assert.match(suite, /^[a-z]+$/);
  const name = "aluraya_" + suite + "_" + randomBytes(9).toString("hex") + "_test";
  const local = key => {
    const url = new URL(process.env[key]);
    assert.ok(["127.0.0.1", "localhost"].includes(url.hostname), "Pengujian hanya untuk PostgreSQL lokal.");
    url.pathname = "/" + name;
    return url.href;
  };
  assert.ok(["development", "test"].includes(process.env.APP_ENV), "Gunakan lingkungan pengembangan atau uji.");
  const env = { ...process.env, APP_ENV: "test", TEST_DATABASE_NAME: name,
    TEST_DATABASE_URL: local("DATABASE_URL"), TEST_MIGRATOR_DATABASE_URL: local("MIGRATOR_DATABASE_URL") };
  const pg = ["compose", "--env-file", ".env", "-f", "deploy/compose.yaml", "exec", "-T", "db"];
  execFileSync("docker", [...pg, "createdb", "-U", "postgres", name]);
  try {
    execFileSync("bash", ["deploy/test-db.sh"], { env, stdio: ["ignore", "ignore", "inherit"] });

    execFileSync("go", ["test", "-count=1", "-race", ...modules.map(name => "./internal/modules/" + name), "-run", pattern],
      { cwd: "backend", env, stdio: "inherit" });
  } finally {
    execFileSync("docker", [...pg, "dropdb", "-U", "postgres", name]);
  }
}
