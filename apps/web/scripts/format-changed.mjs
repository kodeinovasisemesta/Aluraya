// Formats only the web files being changed (rule 7 of docs/RENCANA-INDUK.md):
// untouched files keep their current layout until someone edits them.
//
//   npm run format:changed                       uncommitted changes (staged, unstaged, new)
//   npm run format:changed -- --base origin/staging   plus commits since the branch left that ref
//   npm run format:check-changed [-- --base ...]       report only, exit 1 if unformatted
import { spawnSync } from "node:child_process";
import { createRequire } from "node:module";
import path from "node:path";
import { fileURLToPath } from "node:url";

const webDir = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const extensions = /\.(?:ts|tsx|js|jsx|mjs|cjs|json|css)$/;

export function parseArgs(argv) {
  const options = { check: false, base: undefined };
  for (let i = 0; i < argv.length; i++) {
    if (argv[i] === "--check") options.check = true;
    else if (argv[i] === "--base" && argv[i + 1] && !argv[i + 1].startsWith("-")) options.base = argv[++i];
    else throw new Error(`Argumen tidak dikenal: ${argv[i]}`);
  }
  return options;
}

/** Repo-relative paths (git output) -> web-relative paths Prettier should handle. */
export function selectWebFiles(repoPaths, webPrefix) {
  const prefix = webPrefix.endsWith("/") ? webPrefix : `${webPrefix}/`;
  return [...new Set(repoPaths.map(p => p.trim()).filter(Boolean))]
    .filter(p => p.startsWith(prefix) && extensions.test(p))
    .map(p => p.slice(prefix.length))
    .sort();
}

function git(args) {
  const result = spawnSync("git", args, { cwd: webDir, encoding: "utf8" });
  if (result.status !== 0) throw new Error(`git ${args.join(" ")} gagal: ${result.stderr.trim()}`);
  return result.stdout.split("\n");
}

function changedRepoPaths(base) {
  const paths = [
    ...git(["diff", "--name-only", "--diff-filter=ACMR", "HEAD"]),
    ...git(["ls-files", "--others", "--exclude-standard", "--full-name"])
  ];
  if (base) {
    const mergeBase = git(["merge-base", base, "HEAD"])[0].trim();
    paths.push(...git(["diff", "--name-only", "--diff-filter=ACMR", mergeBase, "HEAD"]));
  }
  return paths;
}

function main() {
  const options = parseArgs(process.argv.slice(2));
  const webPrefix = git(["rev-parse", "--show-prefix"])[0].trim();
  const files = selectWebFiles(changedRepoPaths(options.base), webPrefix);
  if (files.length === 0) {
    console.log("Tidak ada file web yang berubah untuk diformat.");
    return;
  }
  const prettier = createRequire(import.meta.url).resolve("prettier/bin/prettier.cjs");
  const result = spawnSync(
    process.execPath,
    [prettier, options.check ? "--check" : "--write", "--ignore-unknown", ...files],
    {
      cwd: webDir,
      stdio: "inherit"
    }
  );
  process.exitCode = result.status ?? 1;
}

if (process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)) main();
