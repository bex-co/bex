import { describe, expect, it } from "vitest";
import {
  REF_BRANCH_PREFIX_LIMIT,
  branchSpellings,
  branchToCheck,
  longestRefBranch,
  matchBranch,
  refBranchPrefixes,
  splitRef,
} from "@/features/git/lib/branch-lookup";

// The pure half of Render's Branch fields (w2/m863).

describe("branchSpellings", () => {
  it("tries Render's lower-case, upper-case and capitalized spellings, not the name as typed", () => {
    expect(branchSpellings("Main")).toEqual(["main", "MAIN"]);
    expect(branchSpellings("feature/X")).toEqual([
      "feature/x",
      "FEATURE/X",
      "Feature/x",
    ]);
    expect(branchSpellings("main")).toEqual(["MAIN", "Main"]);
  });
});

describe("matchBranch", () => {
  it("takes the name itself, else the one branch that differs only in case", () => {
    expect(matchBranch(["main", "Main"], "Main")).toBe("Main");
    expect(matchBranch(["main", "dev"], "MAIN")).toBe("main");
    expect(matchBranch(["main"], "mian")).toBeUndefined();
  });

  it("leaves two branches that differ only in case undecided, as Render does", () => {
    expect(matchBranch(["main", "Main"], "MAIN")).toBeUndefined();
  });
});

describe("refBranchPrefixes", () => {
  it("asks about every start of the ref, shortest first", () => {
    expect(refBranchPrefixes("feature/x/dir/")).toEqual([
      "feature",
      "feature/x",
      "feature/x/dir",
    ]);
    expect(refBranchPrefixes("")).toEqual([]);
  });

  it("asks about the first 20 segments at most", () => {
    const ref = Array.from({ length: 25 }, (_, i) => `s${i}`).join("/");
    const prefixes = refBranchPrefixes(ref);
    expect(prefixes).toHaveLength(REF_BRANCH_PREFIX_LIMIT);
    expect(prefixes.at(-1)).toBe(
      Array.from({ length: 20 }, (_, i) => `s${i}`).join("/"),
    );
  });
});

describe("longestRefBranch and splitRef", () => {
  it("takes the longest start that is a branch, the rest its folder", () => {
    const ref = "feature/x/dir/sub";
    expect(longestRefBranch(ref, ["feature", "feature/x"])).toBe("feature/x");
    expect(longestRefBranch(ref, ["feature"])).toBe("feature");
    expect(longestRefBranch(ref, ["main"])).toBeUndefined();
    expect(splitRef(ref, "feature/x")).toEqual({
      branch: "feature/x",
      rest: "dir/sub",
    });
    expect(splitRef("feature/x", "feature/x")).toEqual({
      branch: "feature/x",
      rest: "",
    });
  });
});

describe("branchToCheck", () => {
  const repo = {
    cloneUrl: "https://github.com/acme/app.git",
    defaultBranch: "main",
  };

  it("checks a typed branch of the picked repository or the typed URL", () => {
    expect(
      branchToCheck({
        tab: "github",
        selectedRepo: repo,
        gitUrl: "",
        branch: " dev ",
      }),
    ).toEqual({ repo: repo.cloneUrl, branch: "dev" });
    expect(
      branchToCheck({
        tab: "git",
        selectedRepo: null,
        gitUrl: " https://gitlab.com/acme/app ",
        branch: "dev",
      }),
    ).toEqual({ repo: "https://gitlab.com/acme/app", branch: "dev" });
  });

  it("checks nothing that deploys the default branch or has no Git source", () => {
    for (const draft of [
      { tab: "github", selectedRepo: repo, gitUrl: "", branch: "" },
      { tab: "github", selectedRepo: repo, gitUrl: "", branch: "main" },
      { tab: "github", selectedRepo: null, gitUrl: "", branch: "dev" },
      { tab: "image", selectedRepo: null, gitUrl: "x", branch: "dev" },
      { tab: "git", selectedRepo: null, gitUrl: " ", branch: "dev" },
    ]) {
      expect(branchToCheck(draft)).toBeNull();
    }
  });
});
