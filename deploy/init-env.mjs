import { randomBytes } from "node:crypto";
import { existsSync, readFileSync, writeFileSync, chmodSync } from "node:fs";
import { fileURLToPath } from "node:url";

const root = new URL("../", import.meta.url);
const destination = new URL(".env", root);
const existed = existsSync(destination);
let contents = readFileSync(existed ? destination : new URL(".env.example", root), "utf8");
const match = contents.match(/^IDENTITY_ENCRYPTION_KEY=(.*)$/m);
if (match?.[1]?.trim()) {
  console.log(".env already has an identity key; leaving configuration unchanged.");
  process.exit(0);
}
const line = `IDENTITY_ENCRYPTION_KEY=${randomBytes(32).toString("base64")}`;
contents = match ? contents.replace(/^IDENTITY_ENCRYPTION_KEY=.*$/m, line) : `${contents.trimEnd()}\n${line}\n`;
writeFileSync(destination, contents, { mode: 0o600, flag: existed ? "w" : "wx" });
chmodSync(destination, 0o600);
console.log(`Prepared ${fileURLToPath(destination)} with a fresh local identity key. No secret was printed.`);

