#!/usr/bin/env node
// Refuse a mobile release while production's API lacks something the app asks for.
// Usage: node scripts/check-production-schema.js [commit]   (default: HEAD)
// bex-api rejects a whole query over one unknown field. This validates every
// .graphql document of the commit against the schema at the commit production is
// pinned to, and requires that pin's deploy to have finished: the pin reaches
// main minutes before production runs it. REST calls, variable values and what
// the resolvers do are not checked. Needs git and a signed-in gh.
const { execFileSync } = require("node:child_process");
const { buildSchema, concatAST, parse, Source, validate } = require("graphql");

const SCHEMA = "lego/backend/internal/api/testdata/schema.graphql";
// The subject deploy.yml gives its image write-back.
const PIN = /^chore\(deploy\): pin platform images to ([0-9a-f]{7,40})\b/;

function run(command, ...args) {
  try {
    return execFileSync(command, args, {
      encoding: "utf8",
      maxBuffer: 64 * 1024 * 1024,
      stdio: ["ignore", "pipe", "pipe"],
    });
  } catch (error) {
    const detail = (error.stderr || error.message).trim();
    throw new Error(`${command} ${args.join(" ")} failed: ${detail}`);
  }
}

const git = (...args) => run("git", ...args);

/**
 * What the schema refuses in the documents: the file and place, the operation
 * or fragment (the file for an anonymous one), and the message.
 */
function schemaViolations(sdl, documents) {
  // Merged, because a query and the fragments it uses can be in two files.
  const merged = concatAST(
    documents.map(({ name, text }) => parse(new Source(text, name))),
  );
  return validate(buildSchema(sdl), merged, undefined, {
    maxErrors: Infinity,
  }).map((error) => {
    const at = error.locations?.[0];
    const loc = error.nodes?.[0]?.loc;
    const definition =
      loc &&
      merged.definitions.find(
        ({ loc: outer }) =>
          outer.source === loc.source &&
          outer.start <= loc.start &&
          loc.end <= outer.end,
      );
    return {
      file: loc?.source.name,
      line: at?.line,
      column: at?.column,
      document: definition?.name?.value ?? loc?.source.name,
      message: error.message,
    };
  });
}

/** What the schema refuses in the documents, one line each. */
function schemaErrors(sdl, documents) {
  return schemaViolations(sdl, documents).map(
    ({ file, line, column, message }) => `${file}:${line}:${column} ${message}`,
  );
}

function mobileDocuments(commit) {
  const tree = git("ls-tree", "-rz", "--name-only", "--full-tree", commit);
  const names = tree
    .split("\0")
    .filter((name) => /^mobile\/.*\.graphql$/.test(name));
  if (names.length === 0) {
    throw new Error(`${commit} has no mobile .graphql document`);
  }
  return names.map((name) => ({
    name,
    text: git("show", `${commit}:${name}`),
  }));
}

function productionPin() {
  const main = "refs/remotes/origin/main";
  git("fetch", "--no-tags", "origin", `+refs/heads/main:${main}`);
  // --grep also matches a line of a commit's body, so read the subjects too.
  const grep = "--grep=^chore\\(deploy\\): pin platform images to ";
  const pin = git("log", main, "-E", grep, "--format=%s")
    .split("\n")
    .map((subject) => PIN.exec(subject)?.[1])
    .find(Boolean);
  if (!pin) {
    throw new Error("origin/main has no `pin platform images` commit");
  }
  return git("rev-parse", "--verify", `${pin}^{commit}`).trim();
}

/** Whether a deploy.yml run of the commit rolled it out. */
function deployed(commit) {
  const api = (path) =>
    JSON.parse(run("gh", "api", `repos/{owner}/{repo}/actions/${path}`));
  // Read the job, not the run: a batched run deploys nothing and succeeds.
  return api(
    `workflows/deploy.yml/runs?head_sha=${commit}&per_page=100`,
  ).workflow_runs.some(({ id }) =>
    api(`runs/${id}/jobs?per_page=100`).jobs.some(
      ({ name, conclusion }) => name === "deploy" && conclusion === "success",
    ),
  );
}

function main(revision = "HEAD") {
  const commit = git("rev-parse", "--verify", `${revision}^{commit}`).trim();
  const documents = mobileDocuments(commit);
  const pin = productionPin();
  const errors = schemaErrors(git("show", `${pin}:${SCHEMA}`), documents);
  if (errors.length > 0) {
    throw new Error(
      `production (${pin.slice(0, 12)}) would reject what the app at ${commit.slice(0, 12)} asks for:\n  ${errors.join("\n  ")}\nRelease after a deploy that carries it.`,
    );
  }
  if (!deployed(pin)) {
    throw new Error(
      `main pins production to ${pin.slice(0, 12)}, but no deploy of that commit has succeeded yet. Check again once it has.`,
    );
  }
  console.log(
    `ok: production (${pin.slice(0, 12)}) accepts all ${documents.length} GraphQL documents of ${commit.slice(0, 12)}`,
  );
}

if (require.main === module) {
  try {
    main(process.argv[2]);
  } catch (error) {
    console.error(error.message);
    process.exit(1);
  }
}

module.exports = {
  SCHEMA,
  git,
  mobileDocuments,
  schemaErrors,
  schemaViolations,
};
