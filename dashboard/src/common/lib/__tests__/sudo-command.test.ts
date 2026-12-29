import { describe, expect, it } from "vitest";
import {
  sudoCommandMatches,
  sudoCommandMatchesAnyCase,
} from "@/common/lib/sudo-command";

const PHRASE = "sudo delete web service Customer API";

describe("sudoCommandMatches", () => {
  it.each([
    ["the phrase", PHRASE, true],
    ["surrounding spaces", `  ${PHRASE}\t`, true],
    ["repeated spaces", PHRASE.replaceAll(" ", " \u00a0 "), true],
    ["another case", PHRASE.toLowerCase(), false],
    ["a missing space", PHRASE.replace("web service", "webservice"), false],
    ["a missing word", "sudo delete web service Customer", false],
    ["nothing", "", false],
  ])("compares %s", (_, typed, matches) => {
    expect(sudoCommandMatches(typed, PHRASE)).toBe(matches);
  });

  it("collapses the spaces of a name in the phrase too", () => {
    expect(
      sudoCommandMatches("sudo delete my db", "sudo delete my   db "),
    ).toBe(true);
  });

  // Any text is a name (w6/465), and nobody can type an escape sequence.
  it.each([
    ["spaces alone", "sudo delete database  ", "sudo delete database"],
    ["a line break", "sudo delete database a\nb", "sudo delete database a b"],
    [
      "a control character",
      "sudo delete database a\u0007b\u001b[0m",
      "sudo delete database ab[0m",
    ],
    [
      "a zero-width space",
      "sudo delete database a\u200bb",
      "sudo delete database ab",
    ],
  ])("can be typed for a name with %s", (_, phrase, typed) => {
    expect(sudoCommandMatches(typed, phrase)).toBe(true);
    expect(sudoCommandMatches(phrase, phrase)).toBe(true);
    expect(sudoCommandMatches(`${typed}x`, phrase)).toBe(false);
  });
});

describe("sudoCommandMatchesAnyCase", () => {
  it("sets case aside as well as spaces, and nothing else", () => {
    const phrase = "sudo remove Dev@example.com";
    expect(
      sudoCommandMatchesAnyCase(" SUDO  remove dev@example.com ", phrase),
    ).toBe(true);
    expect(sudoCommandMatchesAnyCase("sudo remove dev", phrase)).toBe(false);
  });
});
