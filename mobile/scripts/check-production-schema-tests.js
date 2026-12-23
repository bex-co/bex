// Runs the release check in a clone of a small repository, with a gh that
// answers from a file, and holds the app's own documents to main's schema.
const assert = require("node:assert/strict");
const { execFileSync, spawnSync } = require("node:child_process");
const fs = require("node:fs");
const os = require("node:os");
const path = require("node:path");
const { after, test } = require("node:test");
const { SCHEMA, schemaErrors } = require("./check-production-schema");

const SCRIPT = path.join(__dirname, "check-production-schema.js");
const REPO = path.join(__dirname, "../..");
const OLD_SCHEMA = "type Query { deploy: Deploy } type Deploy { id: ID! }";
const NEW_SCHEMA =
  "type Query { deploy: Deploy } type Deploy { id: ID! runtimeChanged: Boolean }";
// The query and its fragment are in two files, as in the app.
const QUERY = "query Deploy { deploy { ...DeployFields } }";
const ASKS_OLD = "fragment DeployFields on Deploy { id }";
const ASKS_NEW = "fragment DeployFields on Deploy { id runtimeChanged }";
const ROLLED_OUT = [{ name: "deploy", conclusion: "success" }];

const scratch = fs.mkdtempSync(path.join(os.tmpdir(), "bex-mobile-schema-"));
after(() => fs.rmSync(scratch, { recursive: true, force: true }));

// Neither the caller's git hooks nor its configuration reach the fixtures.
const env = Object.fromEntries(
  Object.entries(process.env).filter(([name]) => !name.startsWith("GIT_")),
);
Object.assign(env, {
  GIT_CONFIG_GLOBAL: os.devNull,
  GIT_CONFIG_SYSTEM: os.devNull,
  GIT_AUTHOR_NAME: "t",
  GIT_AUTHOR_EMAIL: "t@example.com",
  GIT_COMMITTER_NAME: "t",
  GIT_COMMITTER_EMAIL: "t@example.com",
});

/** An origin whose history the test writes, and a clone the check runs in. */
function fixture() {
  const dir = fs.mkdtempSync(path.join(scratch, "case-"));
  const origin = path.join(dir, "origin");
  const clone = path.join(dir, "clone");
  const bin = path.join(dir, "bin");
  const git = (cwd, ...args) =>
    execFileSync("git", args, { cwd, env, encoding: "utf8" }).trim();
  fs.mkdirSync(origin);
  fs.mkdirSync(bin);
  git(origin, "init", "-q", "-b", "main");
  const jobs = {};
  fs.writeFileSync(
    path.join(bin, "gh"),
    `#!${process.execPath}
const jobs = JSON.parse(require("node:fs").readFileSync(${JSON.stringify(path.join(dir, "jobs.json"))}, "utf8"));
const url = process.argv[3];
const sha = /head_sha=([0-9a-f]{40})&/.exec(url)?.[1];
const id = /runs\\/([0-9a-f]{40})\\/jobs/.exec(url)?.[1];
console.log(JSON.stringify(sha
  ? { workflow_runs: jobs[sha] ? [{ id: sha }] : [] }
  : { jobs: jobs[id] }));
`,
    { mode: 0o755 },
  );
  return {
    commit(subject, files = {}) {
      for (const [name, text] of Object.entries(files)) {
        const file = path.join(origin, name);
        fs.mkdirSync(path.dirname(file), { recursive: true });
        fs.writeFileSync(file, text);
      }
      git(origin, "add", "-A");
      git(origin, "commit", "-q", "--allow-empty", "-m", subject);
      return git(origin, "rev-parse", "HEAD");
    },
    pin(sha, deployJobs = ROLLED_OUT) {
      jobs[sha] = deployJobs;
      return this.commit(
        `chore(deploy): pin platform images to ${sha.slice(0, 12)} [skip ci]`,
      );
    },
    clone: () => git(dir, "clone", "-q", origin, clone),
    check(...args) {
      fs.writeFileSync(path.join(dir, "jobs.json"), JSON.stringify(jobs));
      const { status, stdout, stderr } = spawnSync(
        process.execPath,
        [SCRIPT, ...args],
        {
          cwd: clone,
          env: { ...env, PATH: `${bin}${path.delimiter}${env.PATH}` },
          encoding: "utf8",
        },
      );
      return { status, output: stdout + stderr };
    },
  };
}

const app = (fragment) => ({
  "mobile/src/deploy.graphql": QUERY,
  "mobile/src/fields.graphql": fragment,
});

test("main's schema accepts every document of the app", () => {
  const documents = fs
    .readdirSync(path.join(REPO, "mobile/src"), { recursive: true })
    .filter((name) => name.endsWith(".graphql"))
    .map((name) => ({
      name,
      text: fs.readFileSync(path.join(REPO, "mobile/src", name), "utf8"),
    }));
  assert.ok(documents.length > 0);
  const sdl = fs.readFileSync(path.join(REPO, SCHEMA), "utf8");
  assert.deepEqual(schemaErrors(sdl, documents), []);
});

test("a release passes once production accepts all it asks for", () => {
  const repo = fixture();
  repo.pin(
    repo.commit("feat: app", { [SCHEMA]: OLD_SCHEMA, ...app(ASKS_OLD) }),
  );
  repo.clone();
  const { status, output } = repo.check();
  assert.equal(status, 0, output);
  assert.match(output, /^ok: .* all 2 GraphQL documents/);
});

test("a field production lacks refuses the release until a deploy carries it", () => {
  const repo = fixture();
  repo.pin(
    repo.commit("feat: api", { [SCHEMA]: OLD_SCHEMA, ...app(ASKS_OLD) }),
  );
  const release = repo.commit("feat: app", {
    [SCHEMA]: NEW_SCHEMA,
    ...app(ASKS_NEW),
  });
  repo.clone();
  const refused = repo.check();
  assert.equal(refused.status, 1);
  assert.match(
    refused.output,
    /mobile\/src\/fields\.graphql:1:\d+ Cannot query field "runtimeChanged"/,
  );
  // The app before that change can still be released.
  assert.equal(repo.check("HEAD~1").status, 0);

  // The same commit passes later: the check fetches main itself.
  repo.pin(release);
  const passed = repo.check(release);
  assert.equal(passed.status, 0, passed.output);
});

test("a pin counts only once its own deploy job has succeeded", () => {
  const repo = fixture();
  const release = repo.commit("feat: app", {
    [SCHEMA]: OLD_SCHEMA,
    ...app(ASKS_OLD),
  });
  repo.clone();
  for (const deployJobs of [
    null, // no run yet
    [{ name: "deploy", conclusion: null }],
    [{ name: "deploy", conclusion: "failure" }],
    // A batched run: it succeeds and deploys nothing.
    [
      { name: "changes", conclusion: "success" },
      { name: "deploy", conclusion: "skipped" },
    ],
  ]) {
    repo.pin(release, deployJobs);
    const { status, output } = repo.check();
    assert.equal(status, 1);
    assert.match(output, /no deploy of that commit has succeeded yet/);
  }
});

test("a missing pin refuses the release", () => {
  const repo = fixture();
  repo.commit("feat: app", { [SCHEMA]: OLD_SCHEMA, ...app(ASKS_OLD) });
  // A body that quotes a pin's subject is not a pin.
  repo.commit(
    "docs: note\n\nchore(deploy): pin platform images to 0123456789ab",
  );
  repo.clone();
  const { status, output } = repo.check();
  assert.equal(status, 1);
  assert.match(output, /no `pin platform images` commit/);
});

test("a pin without the schema file refuses the release", () => {
  const repo = fixture();
  repo.pin(repo.commit("feat: app", app(ASKS_OLD)));
  repo.clone();
  const { status, output } = repo.check();
  assert.equal(status, 1);
  assert.match(output, /schema\.graphql.* failed/);
});
