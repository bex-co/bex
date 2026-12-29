#!/usr/bin/env node
// List the device checks that are new or reworded since the last mobile release.
// Usage: node scripts/new-device-checks.js [commit] [--since <tag or commit>]
//   commit   what is being released, or a tag already released (default: HEAD)
//   --since  compare with this instead of the release before it, such as the
//            last version the checks were run on
// A check is a list item, a table row or a section's paragraph in e2e/*.md at
// that commit. It is compared by its text, so one that moved, got another number
// or sits in a reformatted table is not listed. A section whose heading starts
// with a date records a run and holds no check. Needs git; without --since also
// origin, for its release tags.
const { execFileSync } = require("node:child_process");
const { parseArgs } = require("node:util");

const FOLDER = "mobile/e2e/";
const TAGS = "refs/tags/bex-mobile/*";
const RELEASE = /^bex-mobile\/v\d+\.\d+\.\d+$/;
const PLATFORMS = ["iOS", "Android"];
const NAMES = { iOS: /\b(iOS|iPhone|iPad)\b/, Android: /\bAndroid\b/ };

const git = (...args) =>
  execFileSync("git", args, {
    encoding: "utf8",
    stdio: ["ignore", "pipe", "pipe"],
  }).trimEnd();

const plain = (text) =>
  text
    .replace(/\*\*|`/g, "")
    .replace(/\s+/g, " ")
    .trim();

/** The check's text for each platform it is for. */
function proseTexts(text) {
  // "Android backup/restore: …" and "On Android, …" are for one platform.
  const opening = /^[^,:;]*/.exec(text)[0];
  const named = PLATFORMS.filter((name) => NAMES[name].test(opening));
  return (named.length === 1 ? named : PLATFORMS).map((platform) => ({
    platform,
    text,
  }));
}

/** The same for a table row, whose table may have a column for each platform. */
function rowTexts(header, cells) {
  const columns = PLATFORMS.map((name) =>
    header.findIndex((title) => NAMES[name].test(title)),
  );
  if (columns.includes(-1)) return proseTexts(cells.join(": "));
  const shared = cells.filter((_, column) => !columns.includes(column));
  return PLATFORMS.map((platform, i) => {
    // "Same" repeats the other platform's cell, so it changes with that one.
    const cell = cells[columns[i]].replace(
      /^Same\b/,
      () => cells[columns[1 - i]],
    );
    return { platform, text: [...shared, cell].join(": ") };
  });
}

/** Every check of a checklist, with its line, section, number and texts. */
function parseChecks(markdown) {
  const blocks = [];
  let section = "";
  let header; // the column titles of the table being read
  let open; // the list item or paragraph being read
  let gap = false; // whether a blank line follows it
  let fenced = false;
  const start = (index, block) => {
    blocks.push({ line: index + 1, section, number: "", ...block });
    return blocks.at(-1);
  };
  markdown.split("\n").forEach((line, index) => {
    if (/^\s*```/.test(line)) fenced = !fenced;
    if (line.trim() === "") {
      gap ||= !fenced;
      header = undefined;
      return;
    }
    const [, level, title] = (!fenced && /^(#+) (.*)/.exec(line)) || [];
    const [, number, item] =
      (!fenced && /^(?:[-*+]|(\d+\.)) +(.*)/.exec(line)) || [];
    if (level) {
      section = level === "#" ? "" : plain(title);
      open = undefined;
    } else if (!fenced && line.startsWith("|")) {
      const cells = line
        .trim()
        .slice(1, -1)
        .split(/(?<!\\)\|/)
        .map(plain);
      if (!header) header = cells;
      else if (!cells.every((cell) => /^:?-+:?$/.test(cell))) {
        start(index, { texts: rowTexts(header, cells) });
      }
      open = undefined;
    } else if (item) {
      open = start(index, { number, item: true, raw: item });
    } else if (open && (!gap || (open.item && line.startsWith(" ")))) {
      // After a blank line, only an indented line still belongs to an item.
      open.raw += ` ${line}`;
    } else {
      open = start(index, { raw: line });
    }
    gap = false;
  });
  return blocks
    .filter(
      (block) =>
        !/^\d{4}-\d{2}-\d{2}\b/.test(block.section) &&
        // A paragraph above the first section introduces the checklist.
        (block.section || block.item || block.texts),
    )
    .map((block) => ({
      ...block,
      texts: block.texts ?? proseTexts(plain(block.raw)),
    }));
}

/** The checks of `after` that `before` lacks. Both map a path to its text. */
function newChecks(before, after) {
  const key = ({ platform, text }) => `${platform} ${text}`;
  const known = new Set(
    Object.values(before)
      .flatMap(parseChecks)
      .flatMap(({ texts }) => texts.map(key)),
  );
  return Object.entries(after).flatMap(([path, markdown]) =>
    parseChecks(markdown).flatMap(({ line, section, number, texts }) => {
      const fresh = texts.filter((entry) => !known.has(key(entry)));
      if (fresh.length === 0) return [];
      const platforms = fresh.map(({ platform }) => platform).join(" and ");
      const name = [number, fresh[0].text].filter(Boolean).join(" ");
      return [{ path, line, platforms, section, name }];
    }),
  );
}

const shorten = (text) =>
  text.length > 100 ? `${text.slice(0, 100).replace(/\s+\S*$/, "")}…` : text;

/** The checks by file and platform, each with its line and opening words. */
function report(checks) {
  const lines = [];
  for (const path of new Set(checks.map((check) => check.path))) {
    const inFile = checks.filter((check) => check.path === path);
    lines.push("", path);
    for (const platforms of new Set(inFile.map((check) => check.platforms))) {
      lines.push(`  ${platforms}`);
      for (const { line, section, name } of inFile.filter(
        (check) => check.platforms === platforms,
      )) {
        const place = section && `${section} > `;
        lines.push(`    line ${line}: ${place}${shorten(name)}`);
      }
    }
  }
  return lines.join("\n");
}

const commitOf = (revision) =>
  git("rev-parse", "--verify", `${revision}^{commit}`);

function checklists(commit) {
  const names = git("ls-tree", "--full-tree", "--name-only", commit, FOLDER)
    .split("\n")
    .filter((name) => name.endsWith(".md"));
  return Object.fromEntries(
    names.map((name) => [name, git("show", `${commit}:${name}`)]),
  );
}

/** The newest release tag, or for a released commit the one before it. */
function releaseBefore(commit) {
  git("fetch", "--quiet", "--no-tags", "origin", `${TAGS}:${TAGS}`);
  const tags = git("tag", "--list", "bex-mobile/v*", "--sort=-v:refname")
    .split("\n")
    .filter((tag) => RELEASE.test(tag));
  const commits = tags.map(commitOf);
  const own = commits.indexOf(commit);
  const before = tags.find((_, i) => i > own && commits[i] !== commit);
  if (!before) {
    throw new Error("no earlier bex-mobile/v* tag: name a commit with --since");
  }
  return before;
}

function main() {
  const { values, positionals } = parseArgs({
    allowPositionals: true,
    options: { since: { type: "string" } },
  });
  if (positionals.length > 1) throw new Error("name one commit");
  const commit = commitOf(positionals[0] ?? "HEAD");
  const since = values.since ?? releaseBefore(commit);
  const checks = newChecks(checklists(commitOf(since)), checklists(commit));
  const range = `at ${commit.slice(0, 12)} since ${since}`;
  console.log(
    checks.length === 0
      ? `No device check is new or changed ${range}.`
      : `Device checks new or changed ${range}: ${checks.length}\n${report(checks)}`,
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

module.exports = { RELEASE, TAGS, newChecks };
