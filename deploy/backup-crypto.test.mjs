import assert from "node:assert/strict";
import { mkdtemp, readFile, writeFile, rm, access } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { spawnSync } from "node:child_process";
import { test } from "node:test";
import { fileURLToPath } from "node:url";

test("development backups round-trip and reject tampering/wrong passphrases without overwriting files", async () => {
  const dir = await mkdtemp(join(tmpdir(), "aluraya-crypto-test-"));
  const script = new URL("backup-crypto.mjs", import.meta.url);
  const run = (operation, source, destination, passphrase = "synthetic-test-passphrase-only") => spawnSync(process.execPath, [fileURLToPath(script), operation, source, destination], { env: { ...process.env, BACKUP_PASSPHRASE: passphrase }, stdio: "pipe" });
  try {
    const source = join(dir, "source"), encrypted = join(dir, "encrypted"), restored = join(dir, "restored");
    const bytes = Buffer.from("Aluraya synthetic backup fixture.\n".repeat(1000));
    await writeFile(source, bytes);
    assert.equal(run("encrypt", source, encrypted).status, 0);
    assert.equal(run("decrypt", encrypted, restored).status, 0);
    assert.deepEqual(await readFile(restored), bytes);
    assert.notEqual(run("decrypt", encrypted, restored).status, 0);
    assert.deepEqual(await readFile(restored), bytes, "existing destination must be preserved");
    const bad = join(dir, "wrong-password");
    assert.notEqual(run("decrypt", encrypted, bad, "different-long-test-passphrase").status, 0);
    await assert.rejects(access(bad));
    const tampered = await readFile(encrypted); tampered[tampered.length - 20] ^= 1;
    await writeFile(encrypted, tampered);
    assert.notEqual(run("decrypt", encrypted, bad).status, 0);
    await assert.rejects(access(bad));
  } finally { await rm(dir, { recursive: true, force: true }); }
});

