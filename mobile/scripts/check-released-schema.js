#!/usr/bin/env node
// Refuse a schema change that the newest released app's queries no longer
// validate against, unless a board item owns the break.
// Usage: node scripts/check-released-schema.js
// Installed apps send the .graphql documents of the tag they were built from
// until their users update, and bex-api rejects a whole query over one unknown
// field. This validates the documents of the newest bex-mobile/vX.Y.Z tag
// against the checked-in schema of the working tree. A break that Render parity
// needs still ships: released-schema-breaks.json names it with the board item
// whose mobile release fixes it. An entry that no longer fails is an error
// too, so the list empties once that release is tagged. A release's own commit,
// which its release workflow tests, answers for the release before it: users
// run that one until this one reaches them, and the entries it owns are still
// there. Without a local release tag (a shallow CI checkout) it fetches them
// from origin. `yarn test:unit` runs it, so the ship gate and CI do whenever
// the schema changes.
const fs = require("node:fs");
const path = require("node:path");
const {
  SCHEMA,
  git,
  mobileDocuments,
  schemaViolations,
} = require("./check-production-schema");
const { RELEASE, TAGS } = require("./new-device-checks");

const BREAKS = "mobile/scripts/released-schema-breaks.json";
const FIELDS = ["tag", "document", "error", "item"];
const ITEM = /^w\d+[\w-]*\/m?\d+(\/t\d+)?$/;

function releases() {
  const own = new Set(
    git("tag", "--points-at", "HEAD", "--list", "bex-mobile/v*").split("\n"),
  );
  return git("tag", "--list", "bex-mobile/v*", "--sort=-v:refname")
    .split("\n")
    .filter((tag) => RELEASE.test(tag) && !own.has(tag));
}

function newestRelease() {
  let tags = releases();
  if (tags.length === 0) {
    // Without --depth a shallow clone would fetch the history behind each tag.
    const shallow =
      git("rev-parse", "--is-shallow-repository").trim() === "true";
    git(
      "fetch",
      "--quiet",
      "--no-tags",
      ...(shallow ? ["--depth=1"] : []),
      "origin",
      `+${TAGS}:${TAGS}`,
    );
    tags = releases();
  }
  if (tags.length === 0) {
    throw new Error(
      "no bex-mobile/vX.Y.Z tag but this commit's own, here or on origin",
    );
  }
  return tags[0];
}

function readBreaks(file) {
  const breaks = JSON.parse(fs.readFileSync(file, "utf8"));
  if (!Array.isArray(breaks)) throw new Error(`${BREAKS} is not a list`);
  breaks.forEach((entry, index) => {
    const named =
      typeof entry === "object" &&
      Object.keys(entry ?? {}).length === FIELDS.length &&
      FIELDS.every((key) => typeof entry[key] === "string" && entry[key]) &&
      ITEM.test(entry.item);
    if (!named) {
      throw new Error(
        `${BREAKS} entry ${index + 1} must name exactly the ${FIELDS.join(", ")}, the item as a board id such as w22/151`,
      );
    }
  });
  return breaks;
}

const key = (tag, document, error) => JSON.stringify([tag, document, error]);

/** The breaks no entry owns, and the entries that own no break. */
function compare(tag, violations, breaks) {
  const found = new Set(
    violations.map(({ document, message }) => key(tag, document, message)),
  );
  const owned = new Set(
    breaks.map(({ tag, document, error }) => key(tag, document, error)),
  );
  return {
    unowned: violations.filter(
      ({ document, message }) => !owned.has(key(tag, document, message)),
    ),
    stale: breaks.filter(
      ({ tag, document, error }) => !found.has(key(tag, document, error)),
    ),
  };
}

function main() {
  const root = git("rev-parse", "--show-toplevel").trim();
  const tag = newestRelease();
  const breaks = readBreaks(path.join(root, BREAKS));
  const sdl = fs.readFileSync(path.join(root, SCHEMA), "utf8");
  const documents = mobileDocuments(tag);
  const { unowned, stale } = compare(
    tag,
    schemaViolations(sdl, documents),
    breaks,
  );
  const problems = [];
  if (unowned.length > 0) {
    problems.push(
      `${SCHEMA} refuses what ${tag}, the newest app users have installed, asks for:`,
      ...unowned.map(
        ({ file, line, column, document, message }) =>
          `  ${file}:${line}:${column} ${document}: ${message}`,
      ),
      `Installed apps send these until their users update. Keep what they ask for, or, when Render parity needs the break, add each to ${BREAKS} as {"tag": "${tag}", "document", "error", "item"}, the item being the board item whose mobile release fixes it.`,
    );
  }
  if (stale.length > 0) {
    problems.push(
      `${BREAKS} owns breaks that ${tag} does not have:`,
      ...stale.map(
        ({ tag, document, error, item }) =>
          `  ${tag} ${document}: ${error} (${item})`,
      ),
      `Delete those entries; each item says what verifies the release that fixed its break.`,
    );
  }
  if (problems.length > 0) throw new Error(problems.join("\n"));
  const owners = [...new Set(breaks.map(({ item }) => item))];
  console.log(
    `ok: ${SCHEMA} accepts all ${documents.length} GraphQL documents of ${tag}` +
      (owners.length > 0
        ? `, but for ${breaks.length} breaks owned by ${owners.join(", ")}`
        : ""),
  );
}

if (require.main === module) {
  try {
    main();
  } catch (error) {
    console.error(error.message);
    process.exit(1);
  }
}
