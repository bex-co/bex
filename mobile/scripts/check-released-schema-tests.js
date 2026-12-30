// Runs the released-app check on this repository, and in small repositories
// whose schema, release tags and accepted breaks the tests write.
const assert = require("node:assert/strict");
const { execFileSync, spawnSync } = require("node:child_process");
const fs = require("node:fs");
const os = require("node:os");
const path = require("node:path");
const { after, test } = require("node:test");
const { SCHEMA } = require("./check-production-schema");
const { env } = require("./git-test-env");

const SCRIPT = path.join(__dirname, "check-released-schema.js");
const REPO = path.join(__dirname, "../..");
const BREAKS = "mobile/scripts/released-schema-breaks.json";
const DOCUMENT = "mobile/src/metrics.graphql";
const TYPES =
  "type Label { field: String value: String } type Point { time: String value: Float }";
// Before and after metrics moved under series, as w2/m852 did.
const BARE = `type Query { metrics(name: String!): MetricsResult } type MetricsResult { unit: String labels: [Label!]! values: [Point!]! } ${TYPES}`;
const SERIES = `type Query { metrics(name: String!): MetricsResult } type MetricsResult { series: [Series!]! } type Series { unit: String labels: [Label!]! values: [Point!]! } ${TYPES}`;
const ASKS_BARE = `query MobileMetricSnapshot {
  metrics(name: "cpu") {
    unit
    labels { field value }
    values { time value }
  }
}`;
const ASKS_SERIES = `query MobileMetricSnapshot {
  metrics(name: "cpu") { series { unit labels { field value } values { time value } } }
}`;
const breaksOf = (tag, item = "w22/151") =>
  ["unit", "labels", "values"].map((field) => ({
    tag,
    document: "MobileMetricSnapshot",
    error: `Cannot query field "${field}" on type "MetricsResult".`,
    item,
  }));

const scratch = fs.mkdtempSync(path.join(os.tmpdir(), "bex-released-schema-"));
after(() => fs.rmSync(scratch, { recursive: true, force: true }));

/** A repository the check runs in: commits, release tags, and working files. */
function fixture() {
  const dir = fs.mkdtempSync(path.join(scratch, "case-"));
  const git = (...args) =>
    execFileSync("git", args, { cwd: dir, env, encoding: "utf8" }).trim();
  const write = (files) => {
    for (const [name, text] of Object.entries(files)) {
      const file = path.join(dir, name);
      fs.mkdirSync(path.dirname(file), { recursive: true });
      fs.writeFileSync(file, text);
    }
  };
  git("init", "-q", "-b", "main");
  return {
    dir,
    write,
    breaks: (entries) => write({ [BREAKS]: JSON.stringify(entries) }),
    commit(message, files = {}) {
      write(files);
      git("add", "-A");
      git("commit", "-q", "--allow-empty", "-m", message);
    },
    release(tag, files) {
      this.commit(tag, files);
      git("tag", "-a", "-m", tag, tag);
    },
  };
}

/** A clone of the tip of `origin` without history or tags, as CI checks out. */
function shallowClone(origin, name) {
  const clone = path.join(
    origin.dir,
    "..",
    `${path.basename(origin.dir)}-${name}`,
  );
  execFileSync(
    "git",
    ["clone", "-q", "--depth=1", "--no-tags", `file://${origin.dir}`, clone],
    { env },
  );
  return clone;
}

function check(cwd, environment = env) {
  const { status, stdout, stderr } = spawnSync(process.execPath, [SCRIPT], {
    cwd,
    env: environment,
    encoding: "utf8",
  });
  return { status, output: stdout + stderr };
}

test("the schema accepts the newest released app's documents, but for the breaks a board item owns", () => {
  // The caller's git, which may have to fetch the tags from origin.
  const { status, output } = check(REPO, process.env);
  assert.equal(status, 0, output);
});

test("a break the newest release meets fails until a board item owns it, and its entry fails once the break is gone", () => {
  const repo = fixture();
  repo.release("bex-mobile/v0.3.1", {
    [SCHEMA]: BARE,
    [DOCUMENT]: ASKS_BARE,
    [BREAKS]: "[]",
  });
  repo.commit("after the release");
  repo.write({ [SCHEMA]: SERIES });

  const refused = check(repo.dir);
  assert.equal(refused.status, 1);
  for (const field of ["unit", "labels", "values"]) {
    assert.match(
      refused.output,
      new RegExp(
        `${DOCUMENT}:\\d+:\\d+ MobileMetricSnapshot: Cannot query field "${field}" on type "MetricsResult"`,
      ),
    );
  }
  assert.match(refused.output, /bex-mobile\/v0\.3\.1, the newest app/);

  repo.breaks(breaksOf("bex-mobile/v0.3.1"));
  const owned = check(repo.dir);
  assert.equal(owned.status, 0, owned.output);
  assert.match(owned.output, /but for 3 breaks owned by w22\/151/);

  // An entry for an error the release does not have.
  repo.write({ [SCHEMA]: BARE });
  const stale = check(repo.dir);
  assert.equal(stale.status, 1);
  assert.match(
    stale.output,
    /owns breaks that bex-mobile\/v0\.3\.1 does not have:\n {2}bex-mobile\/v0\.3\.1 MobileMetricSnapshot: Cannot query field "unit" on type "MetricsResult"\. \(w22\/151\)/,
  );
  // The release that fixes them. Its own commit, which its release workflow
  // tests, answers for the release before it, whose entries it still carries.
  repo.write({ [SCHEMA]: SERIES });
  repo.release("bex-mobile/v0.3.2", { [DOCUMENT]: ASKS_SERIES });
  const releasing = check(repo.dir);
  assert.equal(releasing.status, 0, releasing.output);
  assert.match(
    releasing.output,
    /documents of bex-mobile\/v0\.3\.1, but for 3 breaks owned by w22\/151/,
  );
  // An entry for a release that is no longer the newest.
  repo.commit("after the release");
  const released = check(repo.dir);
  assert.equal(released.status, 1);
  assert.match(released.output, /owns breaks that bex-mobile\/v0\.3\.2/);
  assert.equal((released.output.match(/\(w22\/151\)/g) ?? []).length, 3);

  repo.breaks([]);
  assert.equal(check(repo.dir).status, 0);
});

test("the newest release is the highest version, not the last name", () => {
  const repo = fixture();
  repo.release("bex-mobile/v0.10.0", {
    [SCHEMA]: SERIES,
    [DOCUMENT]: ASKS_SERIES,
    [BREAKS]: "[]",
  });
  // Older by version, and a tag no release workflow builds.
  repo.release("bex-mobile/v0.9.0", { [DOCUMENT]: ASKS_BARE });
  repo.release("bex-mobile/v1.0.0-rc.1", { [DOCUMENT]: ASKS_BARE });
  const { status, output } = check(repo.dir);
  assert.equal(status, 0, output);
  assert.match(output, /documents of bex-mobile\/v0\.10\.0$/m);
});

test("a shallow checkout without the release tags fetches them", () => {
  const origin = fixture();
  origin.release("bex-mobile/v0.3.1", {
    [SCHEMA]: SERIES,
    [DOCUMENT]: ASKS_BARE,
    [BREAKS]: "[]",
  });
  // A later commit, so the tag's commit is not the clone's own.
  origin.release("bex-mobile/v0.3.2-rc.1", { [DOCUMENT]: ASKS_SERIES });
  const { status, output } = check(shallowClone(origin, "ci"));
  assert.equal(status, 1);
  assert.match(output, /what bex-mobile\/v0\.3\.1, the newest app/);
  assert.match(output, /MobileMetricSnapshot: Cannot query field "unit"/);
});

test("a shallow checkout of a release's own commit answers for the release before it", () => {
  const origin = fixture();
  origin.release("bex-mobile/v0.3.1", {
    [SCHEMA]: SERIES,
    [DOCUMENT]: ASKS_BARE,
    [BREAKS]: JSON.stringify(breaksOf("bex-mobile/v0.3.1")),
  });
  origin.release("bex-mobile/v0.3.2", { [DOCUMENT]: ASKS_SERIES });
  // Without tags, and with only the release's own, as a tag's checkout may be.
  for (const [name, own] of [
    ["ci", null],
    ["tag", "+refs/tags/bex-mobile/v0.3.2:refs/tags/bex-mobile/v0.3.2"],
  ]) {
    const clone = shallowClone(origin, name);
    if (own) {
      execFileSync(
        "git",
        ["fetch", "-q", "--no-tags", "--depth=1", "origin", own],
        {
          cwd: clone,
          env,
        },
      );
    }
    const { status, output } = check(clone);
    assert.equal(status, 0, output);
    assert.match(
      output,
      /documents of bex-mobile\/v0\.3\.1, but for 3 breaks owned by w22\/151/,
    );
  }
});

test("an entry must name the board item that owns its break", () => {
  const repo = fixture();
  repo.release("bex-mobile/v0.3.1", {
    [SCHEMA]: SERIES,
    [DOCUMENT]: ASKS_BARE,
  });
  repo.commit("after the release");
  for (const entries of [
    breaksOf("bex-mobile/v0.3.1", ""),
    breaksOf("bex-mobile/v0.3.1", "the metrics fix"),
    breaksOf("bex-mobile/v0.3.1").map(({ item: _, ...entry }) => entry),
  ]) {
    repo.breaks(entries);
    const { status, output } = check(repo.dir);
    assert.equal(status, 1);
    assert.match(output, /entry 1 must name exactly the tag, document/);
  }
});
