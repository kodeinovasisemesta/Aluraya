#!/usr/bin/env node
// Populated synthetic rehearsal only: never targets the application's main DB
// or file volume, never stops unrelated processes, and never overwrites a DB.
import { spawn } from "node:child_process";
import { createHash, randomBytes } from "node:crypto";
import { createReadStream } from "node:fs";
import { access, chmod, copyFile, lstat, mkdir, mkdtemp, open, readFile, readdir, realpath, rm, stat, writeFile } from "node:fs/promises";
import path from "node:path";
import { fileURLToPath } from "node:url";

const ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "../..");
const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[1-5][0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/i;
const SOURCE = /^aluraya_(?:t[0-9]+|e2e|pilot)_[0-9]+_[a-f0-9]+_test$/;
const RESTORE = /^aluraya_restore_t12_[0-9]+_[a-f0-9]+_test$/;
const compose = ["compose", "--env-file", path.join(ROOT, ".env"), "-f", path.join(ROOT, "deploy/compose.yaml")];
const digest = v => createHash("sha256").update(v).digest("hex");
const ident = s => '"' + s.replaceAll('"', '""') + '"';
const literal = s => "'" + s.replaceAll("'", "''") + "'";

export function validateDrillArguments(args) {
  const values = {}; let acknowledged = false;
  for (let i = 0; i < args.length; i++) {
    const name = args[i];
    if (name === "--writers-quiesced") { if (acknowledged) throw Error("duplicate"); acknowledged = true; continue; }
    if (!["--source-db", "--files-dir", "--output", "--restore-db"].includes(name) || values[name] || !args[i + 1] || args[i + 1].startsWith("--")) throw Error("arguments");
    values[name] = args[++i];
  }
  if (!acknowledged || !SOURCE.test(values["--source-db"] ?? "") || values["--source-db"].length > 63 || !path.isAbsolute(values["--files-dir"] ?? "") || !values["--output"]) throw Error("guard");
  const restore = values["--restore-db"] ?? `aluraya_restore_t12_${Date.now()}_${randomBytes(4).toString("hex")}_test`;
  if (!RESTORE.test(restore) || restore.length > 63 || restore === values["--source-db"]) throw Error("restore_guard");
  return { source: values["--source-db"], files: values["--files-dir"], output: path.resolve(values["--output"]), restore };
}

async function run(command, args, options = {}) {
  return new Promise((resolve, reject) => {
    const child = spawn(command, args, { cwd: ROOT, env: options.env ?? process.env, stdio: ["pipe", options.output ?? "pipe", "pipe"] });
    let stdout = "", size = 0, stderrSize = 0;
    child.stdout?.on("data", data => { size += data.length; if (size > 32 * 1024 * 1024) child.kill("SIGTERM"); else stdout += data; });
    child.stderr.on("data", data => { stderrSize += data.length; if (stderrSize > 32 * 1024 * 1024) child.kill("SIGTERM"); });
    child.on("error", () => reject(Error("process_failed")));
    child.stdin.on("error", () => {});
    child.on("close", code => code === 0 ? resolve(stdout.trim()) : reject(Error("process_failed")));
    child.stdin.end(options.input ?? "");
  });
}
const docker = (args, options) => run("docker", [...compose, ...args], options);
const sql = (db, query) => docker(["exec", "-T", "db", "psql", "--username=postgres", "--dbname=" + db, "--no-psqlrc", "--quiet", "--tuples-only", "--no-align", "--set=ON_ERROR_STOP=1", "--command", "SET TIME ZONE 'UTC'; SET default_transaction_read_only=on; " + query]);
const jsonSQL = async (db, query) => JSON.parse(await sql(db, query));
async function fileHash(file) {
  const hash = createHash("sha256");
  for await (const chunk of createReadStream(file)) hash.update(chunk);
  return hash.digest("hex");
}
async function filesManifest(folder) {
  const rows = [];
  for (const name of (await readdir(folder)).sort()) {
    if (!["ready", "quarantine"].includes(name)) throw Error("unexpected_file_directory");
    const sub = path.join(folder, name), meta = await lstat(sub);
    if (!meta.isDirectory() || meta.isSymbolicLink()) throw Error("unsafe_file_directory");
    for (const key of (await readdir(sub)).sort()) {
      if (!UUID.test(key)) throw Error("unsafe_file_name");
      const file = path.join(sub, key), info = await lstat(file);
      if (!info.isFile() || info.isSymbolicLink() || info.size > 16 * 1024 * 1024 || rows.length >= 10_000) throw Error("file_limit");
      rows.push({ relative: `${name}/${key}`, size: info.size, sha256: await fileHash(file) });
    }
  }
  return rows;
}
async function tableManifest(db) {
  const tables = await jsonSQL(db, "SELECT COALESCE(json_agg(json_build_object('schema',n.nspname,'table',c.relname) ORDER BY n.nspname,c.relname),'[]'::json) FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace WHERE c.relkind IN('r','p') AND n.nspname NOT LIKE 'pg_%' AND n.nspname<>'information_schema'");
  if (!tables.length || tables.length > 500) throw Error("table_limit");
  const query = tables.map(t => `SELECT json_build_object('table',${literal(t.schema + "." + t.table)},'count',count(*)::text,'sha256',encode(sha256(convert_to(COALESCE(string_agg(row_hash,'' ORDER BY row_hash),''),'UTF8')),'hex'))::text AS result FROM (SELECT encode(sha256(convert_to(to_jsonb(t)::text,'UTF8')),'hex') AS row_hash FROM ${ident(t.schema)}.${ident(t.table)} t) hashes`).join(" UNION ALL ") + " ORDER BY result";
  return (await sql(db, query)).split("\n").map(v => JSON.parse(v)).sort((a,b) => a.table.localeCompare(b.table));
}
const sequences = db => jsonSQL(db, "SELECT COALESCE(json_agg(json_build_object('schema',schemaname,'name',sequencename,'value',last_value::text) ORDER BY schemaname,sequencename),'[]'::json) FROM pg_sequences WHERE schemaname NOT LIKE 'pg_%'");
const fileMetadata = db => jsonSQL(db, "SELECT COALESCE(json_agg(json_build_object('storage_key',storage_key,'status',status,'sha256',sha256,'byte_size',byte_size::text) ORDER BY storage_key),'[]'::json) FROM private_files.files");
async function noConnections(source) {
  const count = await sql("postgres", `SELECT count(*) FROM pg_stat_activity WHERE datname=${literal(source)} AND backend_type='client backend'`);
  if (count !== "0") throw Error("source_writers_not_quiesced");
}
function verifyFiles(manifest, metadata) {
  const byPath = new Map(manifest.map(row => [row.relative, row]));
  let clean = 0;
  for (const row of metadata) {
    if (!UUID.test(row.storage_key) || !/^[a-f0-9]{64}$/.test(row.sha256)) throw Error("invalid_file_metadata");
    const location = `${row.status === "clean" ? "ready" : "quarantine"}/${row.storage_key}`;
    const file = byPath.get(location);
    if (!file || file.sha256 !== row.sha256 || BigInt(file.size) !== BigInt(row.byte_size)) throw Error("file_integrity_mismatch");
    byPath.delete(location); if (row.status === "clean") clean++;
  }
  if (byPath.size || clean === 0) throw Error("populated_files_required");
  return { files: manifest.length, clean, other: metadata.length - clean, metadata_and_bytes_match: true };
}
async function privateCopy(source, destination) {
  await mkdir(destination, { mode: 0o700 });
  for (const name of ["ready", "quarantine"]) {
    await mkdir(path.join(destination, name), { mode: 0o700 });
    let children = []; try { children = await readdir(path.join(source, name)); } catch (e) { if (e.code !== "ENOENT") throw e; }
    for (const child of children) { const target = path.join(destination,name,child); await copyFile(path.join(source,name,child),target); await chmod(target,0o600); }
  }
}

async function main() {
  const input = validateDrillArguments(process.argv.slice(2));
  process.loadEnvFile(path.join(ROOT, ".env"));
  if (!process.env.IDENTITY_ENCRYPTION_KEY) throw Error("recovery_key_required");
  const work = await realpath(path.join(ROOT, "work")), sourceFiles = await realpath(input.files);
  if (!(await lstat(input.files)).isDirectory() || (await lstat(input.files)).isSymbolicLink() || !sourceFiles.startsWith(work + path.sep) || !/^t(?:11|12)-[A-Za-z0-9_.-]*files-/.test(path.basename(sourceFiles))) throw Error("isolated_files_required");
  if (!input.output.startsWith(work + path.sep)) throw Error("private_report_required");
  const outputParent=await realpath(path.dirname(input.output));
  if(outputParent!==work && !outputParent.startsWith(work+path.sep))throw Error("private_report_required");
  try { await access(input.output); throw Error("report_exists"); } catch(e) { if(e.code!=="ENOENT")throw e; }
  await noConnections(input.source);
  if ((await sql("postgres",`SELECT count(*) FROM pg_database WHERE datname=${literal(input.restore)}`)) !== "0") throw Error("destination_exists");
  const startedAt = new Date().toISOString(), started = performance.now();
  const before = await tableManifest(input.source), beforeSequences = await sequences(input.source);
  const populated = ["mpi.patients","emr.documents","pharmacy.rx_lines","supply.movements","revenue.billing_invoices","finance.settlement_intents","audit.events"];
  if (populated.some(name => !before.some(row => row.table === name && BigInt(row.count) > 0n))) throw Error("populated_clinical_financial_source_required");
  const sourceManifest = await filesManifest(sourceFiles), metadata = await fileMetadata(input.source);
  const fileChecks = verifyFiles(sourceManifest, metadata);
  const destination = await mkdtemp(path.join(work, "t12-recovery-")); await chmod(destination,0o700);
  const scratch = await mkdtemp(path.join(work, "t12-recovery-private-")); await chmod(scratch,0o700);
  const secretEnv = {...process.env,BACKUP_PASSPHRASE:randomBytes(32).toString("base64url")};
  let plainConfig;
  try {
    const dump = await open(path.join(scratch,"database.dump"),"wx",0o600);
    const dumpStart=performance.now();
    try { await docker(["exec","-T","db","pg_dump","--username=postgres","--dbname="+input.source,"--format=custom","--no-owner"],{output:dump.fd}); } finally { await dump.close(); }
    if((await stat(path.join(scratch,"database.dump"))).size>512*1024*1024)throw Error("local_drill_dump_limit");
    const dumpMs=Math.round(performance.now()-dumpStart);
    await privateCopy(sourceFiles,path.join(scratch,"private-files"));
    plainConfig=Buffer.from(JSON.stringify({schema_version:"ALURAYA_RECOVERY_CONFIG_V1",identity_encryption_key:process.env.IDENTITY_ENCRYPTION_KEY}));
    await writeFile(path.join(scratch,"recovery-config.json"),plainConfig,{mode:0o600,flag:"wx"});
    await run("tar",["-C",scratch,"-cf",path.join(scratch,"bundle.tar"),"database.dump","private-files","recovery-config.json"]);
    await run(process.execPath,["deploy/backup-crypto.mjs","encrypt",path.join(scratch,"bundle.tar"),path.join(destination,"backup.tar.enc")],{env:secretEnv});
    const encryptedHash=await fileHash(path.join(destination,"backup.tar.enc"));
    await writeFile(path.join(destination,"backup.sha256"),encryptedHash+"\n",{mode:0o600,flag:"wx"});
    await run(process.execPath,["deploy/backup-crypto.mjs","decrypt",path.join(destination,"backup.tar.enc"),path.join(scratch,"recovered.tar")],{env:secretEnv});
    secretEnv.BACKUP_PASSPHRASE="";
    const recovered=path.join(scratch,"recovered");await mkdir(recovered,{mode:0o700});
    const members=(await run("tar",["-tf",path.join(scratch,"recovered.tar")])).split("\n");
    if(members.some(name=>!(/^(?:database\.dump|recovery-config\.json|private-files\/?|private-files\/(?:ready|quarantine)\/?|private-files\/(?:ready|quarantine)\/[0-9a-f-]{36})$/.test(name))))throw Error("unsafe_archive_members");
    await run("tar",["-C",recovered,"-xf",path.join(scratch,"recovered.tar")]);
    const recoveredConfig=await readFile(path.join(recovered,"recovery-config.json"));
    if(!recoveredConfig.equals(plainConfig))throw Error("recovery_config_mismatch");
    recoveredConfig.fill(0);
    if(await fileHash(path.join(recovered,"database.dump"))!==await fileHash(path.join(scratch,"database.dump")))throw Error("database_archive_mismatch");
    const restoredFiles=path.join(destination,"restored-files");
    await privateCopy(path.join(recovered,"private-files"),restoredFiles);
    if(JSON.stringify(sourceManifest)!==JSON.stringify(await filesManifest(restoredFiles)))throw Error("restored_files_mismatch");
    const after=await tableManifest(input.source),afterSequences=await sequences(input.source);
    if(JSON.stringify(before)!==JSON.stringify(after)||JSON.stringify(beforeSequences)!==JSON.stringify(afterSequences)||JSON.stringify(sourceManifest)!==JSON.stringify(await filesManifest(sourceFiles)))throw Error("source_changed_during_checkpoint");
    await noConnections(input.source);
    await docker(["exec","-T","db","createdb","--username=postgres","--owner=aluraya_migrator",input.restore]);
    const restoreStart=performance.now();
    await docker(["exec","-T","db","pg_restore","--username=postgres","--role=aluraya_migrator","--dbname="+input.restore,"--no-owner","--exit-on-error"],{input:await readFile(path.join(recovered,"database.dump"))});
    const restoreMs=Math.round(performance.now()-restoreStart);
    await docker(["exec","-T","db","psql","--username=postgres","--dbname=postgres","--no-psqlrc","--set=ON_ERROR_STOP=1","--command",`REVOKE ALL ON DATABASE ${ident(input.restore)} FROM PUBLIC; GRANT CONNECT,CREATE ON DATABASE ${ident(input.restore)} TO aluraya_migrator; GRANT CONNECT ON DATABASE ${ident(input.restore)} TO aluraya_runtime;`]);
    const restored=await tableManifest(input.restore),restoredSequences=await sequences(input.restore);
    if(JSON.stringify(before)!==JSON.stringify(restored)||JSON.stringify(beforeSequences)!==JSON.stringify(restoredSequences))throw Error("restored_database_mismatch");
    verifyFiles(await filesManifest(restoredFiles),await fileMetadata(input.restore));
    await docker(["exec","-T","db","sh","-c",'PGPASSWORD="$POSTGRES_RUNTIME_PASSWORD" psql --host=127.0.0.1 --username=aluraya_runtime --dbname="$1" --set=ON_ERROR_STOP=1',"_",input.restore],{input:await readFile(path.join(ROOT,"deploy/postgres/check-runtime.sql"))});
    const report={schema_version:"ALURAYA_PILOT_RECOVERY_V1",report_kind:"populated_recovery_drill",status:"passed",tool_sha256:digest(await readFile(fileURLToPath(import.meta.url))),synthetic_data_only:true,source_database:input.source,restored_database:input.restore,restored_files_dir:restoredFiles,started_at:startedAt,completed_at:new Date().toISOString(),elapsed_ms:Math.round(performance.now()-started),dump_ms:dumpMs,restore_ms:restoreMs,source_unchanged:true,source_writers_quiesced:true,table_count:before.length,tables:before,sequences_match:true,recovery_config_matches:true,encrypted_archive_sha256:encryptedHash,archive_path:path.join(destination,"backup.tar.enc"),archive_test_passphrase_discarded:true,files:{...fileChecks,manifest_sha256:digest(JSON.stringify(sourceManifest))},runtime_role_checks_passed:true,app_access_verified:false,production_rpo_rto_verified:false,active_database_or_file_volume_overwritten:false};
    const reportBytes=JSON.stringify(report,null,2)+"\n";const reportFile=await open(input.output,"wx",0o600);try{await reportFile.writeFile(reportBytes);}finally{await reportFile.close();}
    console.log(JSON.stringify({status:report.status,report_kind:report.report_kind,report_sha256:digest(reportBytes),source_database:input.source,restored_database:input.restore,restored_files_dir:restoredFiles,table_count:before.length,file_count:sourceManifest.length,app_access_verified:false}));
  } finally { plainConfig?.fill(0);secretEnv.BACKUP_PASSPHRASE="";await rm(scratch,{recursive:true,force:true}); }
}
if (process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)) main().catch(() => {
  console.error("Populated recovery drill refused or failed. Check synthetic source/destination guards, stopped source writers, private file integrity and local database availability. No credentials, clinical rows or file contents were printed; existing databases and active volumes were not overwritten.");
  process.exitCode=1;
});
