#!/usr/bin/env node
// skills-lock-validate.mjs — a vendored skill pinned to an upstream commit is
// that commit's tree, unedited.
//
// skills-lock.json is the lock file of the `skills` CLI (vercel-labs/skills).
// An entry that names the upstream `commit` it was copied from is a vendored
// copy: bex's own text goes beside it, never into it (the security-audit
// skill's accepted postures live in .security-audit/context.md). This
// recomputes each such entry's `computedHash` over .claude/skills/<name>/ as the
// skills CLI does for the lock's version and fails on a mismatch, so an edit to
// a vendored file, or a push that tampers with one, turns scripts.yml red.
//
//   node scripts/skills-lock-validate.mjs [ROOT]   # ROOT: this checkout
//
// To re-vendor, copy the upstream folder at the new commit over the old one,
// set `commit`, run this, and put the hash it prints in `computedHash`.
import { createHash } from "node:crypto";
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath, pathToFileURL } from "node:url";

/** Every file below `dir` as { rel, content }; throws on anything but a regular file or a directory. */
function collect(dir, skipDirs, skipFiles = new Set()) {
  const files = [];
  const walk = (sub) => {
    for (const entry of fs.readdirSync(path.join(dir, sub), { withFileTypes: true })) {
      const rel = sub ? `${sub}/${entry.name}` : entry.name;
      if (entry.isDirectory()) {
        if (!skipDirs.has(entry.name)) walk(rel);
      } else if (!entry.isFile()) {
        throw new Error(`${rel} is not a regular file: a vendored skill holds only files and directories`);
      } else if (!skipFiles.has(entry.name)) {
        files.push({ rel, content: fs.readFileSync(path.join(dir, rel)) });
      }
    }
  };
  walk("");
  return files;
}

/**
 * The skills CLI's `computedHash` of a skill folder for lock `version`:
 * 1, its legacy hash: files sorted by `localeCompare` of their path (the CLI
 *    uses the host's locale; "en" is pinned here, the order en, zh and the
 *    root locale give ASCII paths), then path and content of each, unframed;
 * 2, its portable hash (its README, "Lock File Content Hash"): files sorted by
 *    path bytes, CRLF as LF in a file without NUL, then path, NUL, length, NUL
 *    and content of each.
 */
export function folderHash(dir, version) {
  const hash = createHash("sha256");
  if (version === 1) {
    const files = collect(dir, new Set([".git", "node_modules"]));
    files.sort((a, b) => a.rel.localeCompare(b.rel, "en"));
    for (const f of files) hash.update(f.rel).update(f.content);
  } else if (version === 2) {
    const files = collect(dir, new Set([".git", "__pycache__", "__pypackages__"]), new Set(["metadata.json"]));
    files.sort((a, b) => Buffer.compare(Buffer.from(a.rel), Buffer.from(b.rel)));
    for (const { rel, content } of files) {
      const text = content.includes(0) ? content : Buffer.from(content.toString("latin1").replaceAll("\r\n", "\n"), "latin1");
      hash.update(rel).update("\0").update(String(text.length)).update("\0").update(text);
    }
  } else {
    throw new Error(`skills-lock.json version ${version} is not one this check knows (1 or 2)`);
  }
  return hash.digest("hex");
}

/** The problems of the vendored skills of `root`, and the names checked. */
export function validate(root) {
  const lock = JSON.parse(fs.readFileSync(path.join(root, "skills-lock.json"), "utf8"));
  const problems = [];
  const checked = [];
  for (const [name, entry] of Object.entries(lock.skills || {})) {
    if (!entry.commit) continue;
    const dir = path.join(".claude", "skills", name);
    try {
      const actual = folderHash(path.join(root, dir), lock.version);
      if (actual !== entry.computedHash) {
        problems.push(`${dir} is not ${entry.source}@${entry.commit}: skills-lock.json says ${entry.computedHash}, the folder hashes to ${actual}. Undo the edit and put bex's own text beside the skill, or, after re-vendoring, set commit and computedHash`);
      }
    } catch (error) {
      problems.push(`${dir}: ${error.message}`);
    }
    checked.push(`${name} (${entry.source}@${String(entry.commit).slice(0, 12)})`);
  }
  return { problems, checked };
}

if (process.argv[1] && import.meta.url === pathToFileURL(path.resolve(process.argv[1])).href) {
  let result;
  try {
    result = validate(path.resolve(process.argv[2] || fileURLToPath(new URL("..", import.meta.url))));
  } catch (error) {
    console.error(`FAIL: ${error.message}`);
    process.exit(1);
  }
  for (const p of result.problems) console.error(`FAIL: ${p}`);
  if (result.problems.length) process.exit(1);
  console.log(`PASS: the vendored skills match skills-lock.json: ${result.checked.join(", ") || "none pinned to a commit"}`);
}
