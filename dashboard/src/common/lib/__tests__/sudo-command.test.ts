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
