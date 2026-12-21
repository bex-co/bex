// Self-test of skills-lock-validate.mjs: node --test scripts/skills-lock-validate.test.mjs
import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { test } from "node:test";
import { fileURLToPath } from "node:url";
import { folderHash, validate } from "./skills-lock-validate.mjs";

const here = path.dirname(fileURLToPath(import.meta.url));
const repo = path.resolve(here, "..");
const script = path.join(here, "skills-lock-validate.mjs");

function tmpRoot(t) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), "skills-lock-"));
  t.after(() => fs.rmSync(dir, { recursive: true, force: true }));
  return dir;
}

function writeTree(dir, files) {
  for (const [rel, content] of Object.entries(files)) {
    fs.mkdirSync(path.dirname(path.join(dir, rel)), { recursive: true });
    fs.writeFileSync(path.join(dir, rel), content);
  }
}

function writeLock(root, version, skills) {
  fs.writeFileSync(path.join(root, "skills-lock.json"), JSON.stringify({ version, skills }));
}

test("version 2 is the skills CLI's portable hash: its README test vectors", (t) => {
  const vectors = [
    [{}, "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"],
    [{ "SKILL.md": "# hi\n" }, "93c36952d8843b33e68ae970ebabcc03e1687c9bb0dd1ecaf357060318952f55"],
    [{ "SKILL.md": "a\n", "docs/b.md": "b\n" }, "b22c4d22aa319d2924312fa18fcbfedc88fa89c74dbd8f298c683e1caf7b7f24"],
    // CRLF counts as LF in a text file, and metadata.json is left out.
    [{ "SKILL.md": "a\r\n", "docs/b.md": "b\n", "metadata.json": "{}" }, "b22c4d22aa319d2924312fa18fcbfedc88fa89c74dbd8f298c683e1caf7b7f24"],
  ];
  for (const [files, expected] of vectors) {
    const dir = tmpRoot(t);
    writeTree(dir, files);
    assert.equal(folderHash(dir, 2), expected, JSON.stringify(files));
  }
});

test("version 1 is the legacy hash: locale order (docs/ before SKILL.md), path and content unframed", (t) => {
  const dir = tmpRoot(t);
  writeTree(dir, { "SKILL.md": "a\n", "docs/b.md": "b\n", "node_modules/x.js": "x" });
  // printf 'docs/b.mdb\nSKILL.mda\n' | sha256sum; byte order would put SKILL.md first.
  assert.equal(folderHash(dir, 1), "59279881347c373361b51a147dd681a5e894790527241091ed35419d52cd7bf5");
  assert.throws(() => folderHash(dir, 3), /version 3 is not one this check knows/);
});

test("the real vendored skills pass, and a one-byte change to a vendored file fails", (t) => {
  const root = tmpRoot(t);
  fs.copyFileSync(path.join(repo, "skills-lock.json"), path.join(root, "skills-lock.json"));
  const lock = JSON.parse(fs.readFileSync(path.join(root, "skills-lock.json"), "utf8"));
  const pinned = Object.keys(lock.skills).filter((name) => lock.skills[name].commit);
  assert.ok(pinned.includes("security-audit"), "security-audit names its upstream commit");
  for (const name of pinned) fs.cpSync(path.join(repo, ".claude/skills", name), path.join(root, ".claude/skills", name), { recursive: true });
  const ok = spawnSync(process.execPath, [script, root], { encoding: "utf8" });
  assert.equal(ok.status, 0, ok.stderr);
  assert.match(ok.stdout, /PASS: .*security-audit \(cloudflare\/security-audit-skill@ff8913ca9000\)/);

  const file = path.join(root, ".claude/skills/security-audit/SKILL.md");
  const bytes = fs.readFileSync(file);
  bytes[bytes.length - 1] ^= 1;
  fs.writeFileSync(file, bytes);
  const bad = spawnSync(process.execPath, [script, root], { encoding: "utf8" });
  assert.equal(bad.status, 1);
  assert.match(bad.stderr, /FAIL: \.claude\/skills\/security-audit is not cloudflare\/security-audit-skill@ff8913ca9\S+: skills-lock\.json says 4ec58488\S+, the folder hashes to [0-9a-f]{64}/);
});

test("only entries that name a commit are checked; an added file, a link or a missing folder fails", (t) => {
  const root = tmpRoot(t);
  const skill = path.join(root, ".claude/skills/pinned");
  writeTree(skill, { "SKILL.md": "a\n", "docs/b.md": "b\n" });
  const skills = {
    pinned: { source: "o/r", sourceType: "github", commit: "c0ffee", computedHash: folderHash(skill, 1) },
    edited: { source: "docs.example", sourceType: "well-known", computedHash: "0".repeat(64) },
  };
  writeLock(root, 1, skills);
  assert.deepEqual(validate(root), { problems: [], checked: ["pinned (o/r@c0ffee)"] });

  fs.writeFileSync(path.join(skill, "docs/local.md"), "bex's own note\n");
  assert.match(validate(root).problems.join("\n"), /\.claude\/skills\/pinned is not o\/r@c0ffee/);
  fs.rmSync(path.join(skill, "docs/local.md"));

  fs.symlinkSync("SKILL.md", path.join(skill, "link.md"));
  assert.match(validate(root).problems.join("\n"), /link\.md is not a regular file/);
  fs.rmSync(path.join(skill, "link.md"));

  writeLock(root, 1, { ...skills, gone: { source: "o/g", commit: "abc", computedHash: "x" } });
  assert.match(validate(root).problems.join("\n"), /\.claude\/skills\/gone: ENOENT/);
});

test("a missing or unknown lock fails closed", (t) => {
  const root = tmpRoot(t);
  const none = spawnSync(process.execPath, [script, root], { encoding: "utf8" });
  assert.equal(none.status, 1);
  assert.match(none.stderr, /FAIL: ENOENT.*skills-lock\.json/);
  writeTree(path.join(root, ".claude/skills/s"), { "SKILL.md": "a\n" });
  writeLock(root, 7, { s: { source: "o/r", commit: "c", computedHash: "x" } });
  assert.match(validate(root).problems.join("\n"), /version 7 is not one this check knows/);
});
