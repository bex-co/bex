// Compares two small sets of checklists, then runs the command in a clone of a
// repository with releases.
const assert = require("node:assert/strict");
const { execFileSync, spawnSync } = require("node:child_process");
const fs = require("node:fs");
const os = require("node:os");
const path = require("node:path");
const { after, test } = require("node:test");
const { env } = require("./git-test-env");
const { newChecks } = require("./new-device-checks");

const SCRIPT = path.join(__dirname, "new-device-checks.js");

/** What is new, as "file:line platforms name". */
const listed = (before, now) =>
  newChecks(before, now).map(
    ({ path: file, line, platforms, name }) =>
      `${file}:${line} ${platforms}: ${name}`,
  );

const LIST = `# m1 sign-in

Run this before a release.

## Matrix

1. **Cold start:** relaunch the app.
2. **Log out:** the app asks for a sign-in.
3. **Android backup:** restore the phone.

- Turn the phone
  both ways.
`;

const TABLE = `# m2 alerts

## Matrix

| Scenario | iOS evidence | Android evidence |
| --- | --- | --- |
| Denied | The app stays usable | Same |
| Revoked | The app says revoked | Same; the channel stays |
| Tapped | The page opens | Same |
`;

test("an added and an edited check are listed, and a moved one is not", () => {
  const now = `# m1 sign-in, on two phones

Run this before every release.

## Preparation

- Turn the phone both
  ways.

## Matrix

1. **Log out:** the app asks for a sign-in.
2. **Android backup:** restore the phone twice.
3. **Cold start:** relaunch the app.
4. **Second account:** sign in as someone else.

   Nothing of the first is left, on Android either.

On Android, the alerts stay.
`;
  assert.deepEqual(listed({ "a.md": LIST }, { "a.md": now }), [
    "a.md:13 Android: 2. Android backup: restore the phone twice.",
    "a.md:15 iOS and Android: 4. Second account: sign in as someone else. Nothing of the first is left, on Android either.",
    "a.md:19 Android: On Android, the alerts stay.",
  ]);
  // A check that moved to another file is not new either.
  assert.deepEqual(listed({ "a.md": LIST }, { "b.md": LIST }), []);
  assert.equal(listed({}, { "a.md": LIST }).length, 4);
});

test("a table is compared by its rows' words, for each platform", () => {
  const now = `# m2 alerts

## Matrix

| Scenario | iOS evidence                    | Android evidence        |
| -------- | ------------------------------- | ----------------------- |
| Tapped   | The page opens                  | Same, also when closed  |
| Denied   | The app stays usable            | Same                    |
| Revoked  | The app says **revoked** at once | Same; the channel stays |
| Muted    | Nothing sounds                  | Same                    |
`;
  assert.deepEqual(listed({ "a.md": TABLE }, { "a.md": now }), [
    "a.md:7 Android: Tapped: The page opens, also when closed",
    "a.md:9 iOS and Android: Revoked: The app says revoked at once",
    "a.md:10 iOS and Android: Muted: Nothing sounds",
  ]);
});

test("the record of a run and the lines of a code block are no checks", () => {
  const now = `${LIST}
\`\`\`bash
# not a heading

- not an item
\`\`\`

## 2026-08-02 simulator run

- Opened the app.
`;
  assert.deepEqual(listed({ "a.md": LIST }, { "a.md": now }), [
    "a.md:14 iOS and Android: bash # not a heading - not an item",
  ]);
});

test("the command compares a commit with the release before it", () => {
  const scratch = fs.mkdtempSync(path.join(os.tmpdir(), "bex-mobile-checks-"));
  after(() => fs.rmSync(scratch, { recursive: true, force: true }));
  const origin = path.join(scratch, "origin");
  const clone = path.join(scratch, "clone");
  const git = (cwd, ...args) => execFileSync("git", args, { cwd, env });
  const checklist = path.join(origin, "mobile/e2e/m1.md");
  const commit = (checks, ...tags) => {
    fs.writeFileSync(
      checklist,
      `# m1\n\n${checks.map((check) => `- ${check}\n`).join("")}`,
    );
    git(origin, "add", "-A");
    git(origin, "commit", "-q", "-m", "checks");
    for (const tag of tags) git(origin, "tag", tag);
  };
  const run = (...args) => {
    const { status, stdout, stderr } = spawnSync(
      process.execPath,
      [SCRIPT, ...args],
      { cwd: path.join(clone, "mobile"), env, encoding: "utf8" },
    );
    return { status, output: stdout + stderr };
  };

  fs.mkdirSync(path.dirname(checklist), { recursive: true });
  git(origin, "init", "-q", "-b", "main");
  commit(["one"]);
  git(scratch, "clone", "-q", origin, clone);
  const none = run();
  assert.equal(none.status, 1);
  assert.match(none.output, /^no earlier bex-mobile\/v\* tag/);

  // The clone has none of these tags yet, and v0.10.0 is newer than v0.9.0.
  // Two tags on one commit are one release.
  commit(["one", "two"], "bex-mobile/v0.9.0");
  commit(["one", "two", "three"], "bex-mobile/v0.10.0", "bex-mobile/v0.10.1");
  commit(["one", "two", "three", "four"]);
  git(clone, "pull", "-q", "--no-tags");

  const next = run();
  assert.equal(next.status, 0, next.output);
  assert.match(
    next.output,
    /since bex-mobile\/v0\.10\.1: 1\n\nmobile\/e2e\/m1\.md\n {2}iOS and Android\n {4}line 6: four\n$/,
  );
  // A release is compared with the one before it, not with itself.
  const released = run("bex-mobile/v0.10.0");
  assert.match(
    released.output,
    /since bex-mobile\/v0\.9\.0: 1\n[^]*: three\n$/,
  );
  assert.equal(run("bex-mobile/v0.9.0").status, 1);
  const longer = run("--since", "bex-mobile/v0.9.0");
  assert.match(longer.output, /: three\n.*: four\n$/);
  assert.match(
    run("HEAD", "--since", "HEAD").output,
    /^No device check is new or changed at \w{12} since HEAD\.\n$/,
  );
});
