import { describe, expect, it } from "vitest";
import {
  commitMatches,
  isLookupQuery,
  parseCommitQuery,
} from "@/features/services/lib/commit-query";

const SHA = "f3284af44e2f00fbfe2b2f10f04ae5243e1e2bdf";

// Render's picker reads its search box this way (w2/m861).
describe("parseCommitQuery", () => {
  it.each([
    ["", "empty", ""],
    ["   ", "empty", ""],
    ["F3284AF", "short_sha", "f3284af"],
    [` ${SHA.toUpperCase()} `, "long_sha", SHA],
    ["f3284a", "ref", "f3284a"],
    ["main", "ref", "main"],
    ["release/v1.2", "ref", "release/v1.2"],
    ["fix the header", "words", "fix the header"],
    [`https://github.com/bex-co/bex/commit/${SHA}`, "commit_url", SHA],
    [
      `github.com/bex-co/bex/commit/${SHA.slice(0, 7)}#diff`,
      "commit_url",
      "f3284af",
    ],
    [`https://bitbucket.org/o/r/commits/${SHA}?at=main`, "commit_url", SHA],
    [
      "https://github.com/bex-co/bex/pull/12",
      "url",
      "https://github.com/bex-co/bex/pull/12",
    ],
    [
      `https://github.com/bex-co/bex/commit/${SHA}x`,
      "url",
      `https://github.com/bex-co/bex/commit/${SHA}x`,
    ],
  ])("reads %j as %s", (raw, kind, value) => {
    expect(parseCommitQuery(raw)).toEqual({ kind, value });
  });
});

describe("commitMatches", () => {
  const commit = { id: SHA, message: "Fix the Header\n\nbody" };

  it("matches a SHA by its prefix only", () => {
    expect(commitMatches(commit, parseCommitQuery("F3284AF"))).toBe(true);
    expect(commitMatches(commit, parseCommitQuery("0000000"))).toBe(false);
  });

  it("matches words and refs in the message, whatever the case", () => {
    expect(commitMatches(commit, parseCommitQuery("the header"))).toBe(true);
    expect(commitMatches(commit, parseCommitQuery("BODY"))).toBe(true);
    expect(commitMatches(commit, parseCommitQuery("deploy"))).toBe(false);
  });

  it("never matches a link that is not this commit's", () => {
    expect(
      commitMatches(commit, parseCommitQuery("https://github.com/o/r/pull/1")),
    ).toBe(false);
    expect(
      commitMatches(
        commit,
        parseCommitQuery(`https://github.com/o/r/commit/${SHA}`),
      ),
    ).toBe(true);
  });
});

describe("isLookupQuery", () => {
  it("looks up SHAs, commit URLs and refs, never words or other links", () => {
    expect(isLookupQuery(parseCommitQuery("f3284af"))).toBe(true);
    expect(isLookupQuery(parseCommitQuery(SHA))).toBe(true);
    expect(
      isLookupQuery(parseCommitQuery(`https://github.com/o/r/commit/${SHA}`)),
    ).toBe(true);
    expect(isLookupQuery(parseCommitQuery("v1.2.0"))).toBe(true);
    expect(isLookupQuery(parseCommitQuery("two words"))).toBe(false);
    expect(isLookupQuery(parseCommitQuery("https://github.com/o/r"))).toBe(
      false,
    );
    expect(isLookupQuery(parseCommitQuery(""))).toBe(false);
  });
});
