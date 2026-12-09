import { createCipheriv, createDecipheriv, pbkdf2Sync, randomBytes } from "node:crypto";
import { createReadStream, createWriteStream } from "node:fs";
import { appendFile, open, unlink } from "node:fs/promises";
import { pipeline } from "node:stream/promises";

const magic = Buffer.from("ALURAYA-BACKUP-1\n");
const headerLength = magic.length + 16 + 12;
const tagLength = 16;
const [operation, source, destination] = process.argv.slice(2);
const passphrase = process.env.BACKUP_PASSPHRASE;
if (!["encrypt", "decrypt"].includes(operation) || !source || !destination || !passphrase || passphrase.length < 16) {
  console.error("Usage: backup-crypto.mjs encrypt|decrypt source destination; BACKUP_PASSPHRASE must contain at least 16 characters.");
  process.exit(1);
}
let created = false;
try {
  const input = await open(source, "r");
  let header, salt, nonce, tag, size;
  try {
    size = (await input.stat()).size;
    if (operation === "decrypt") {
      if (size < headerLength + tagLength) throw new Error("invalid backup");
      header = Buffer.alloc(headerLength);
      await input.read(header, 0, headerLength, 0);
      if (!header.subarray(0, magic.length).equals(magic)) throw new Error("invalid backup");
      salt = header.subarray(magic.length, magic.length + 16);
      nonce = header.subarray(magic.length + 16);
      tag = Buffer.alloc(tagLength);
      await input.read(tag, 0, tagLength, size - tagLength);
    } else {
      salt = randomBytes(16); nonce = randomBytes(12);
      header = Buffer.concat([magic, salt, nonce]);
    }
  } finally { await input.close(); }
  const key = pbkdf2Sync(passphrase, salt, 600000, 32, "sha256");
  const output = await open(destination, "wx", 0o600);
  created = true;
  await output.close();
  if (operation === "encrypt") {
    await appendFile(destination, header);
    const cipher = createCipheriv("aes-256-gcm", key, nonce);
    cipher.setAAD(header);
    await pipeline(createReadStream(source), cipher, createWriteStream(destination, { flags: "a", mode: 0o600 }));
    await appendFile(destination, cipher.getAuthTag());
  } else {
    const decipher = createDecipheriv("aes-256-gcm", key, nonce);
    decipher.setAAD(header); decipher.setAuthTag(tag);
    await pipeline(createReadStream(source, { start: headerLength, end: size - tagLength - 1 }), decipher, createWriteStream(destination, { flags: "r+", mode: 0o600 }));
  }
  key.fill(0);
} catch {
  if (created) await unlink(destination).catch(() => {});
  console.error("Backup encryption/decryption failed; verify the passphrase, archive, destination, and disk access. No secret was printed.");
  process.exitCode = 1;
}

