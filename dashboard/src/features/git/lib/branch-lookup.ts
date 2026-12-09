/**
 * What a Branch field's check found (w2/m863), as Render's forms tell them
 * apart: the branch in the repository's own spelling, a branch the
 * repository lacks, a lookup that failed, or a repository bex cannot read,
 * whose typed name is kept as before.
 */
export type BranchCheck =
  | { status: "found"; name: string }
  | { status: "missing" }
  | { status: "failed" }
  | { status: "unchecked" };

/** Render asks about a `…/tree/<ref>` link's first 20 segments at most. */
export const REF_BRANCH_PREFIX_LIMIT = 20;

/**
 * The other spellings Render tries for a typed branch: lower-case,
 * upper-case and capitalized, without the name as typed.
 */
export function branchSpellings(name: string): string[] {
  const capitalized =
    name.charAt(0).toUpperCase() + name.slice(1).toLowerCase();
  return [
    ...new Set([name.toLowerCase(), name.toUpperCase(), capitalized]),
  ].filter((spelling) => spelling !== name);
}

/**
 * The branch a typed name means among `branches`: the name itself, else the
 * one branch that differs from it only in case. Two such branches leave it
 * undecided, as on Render.
 */
export function matchBranch(
  branches: readonly string[],
  name: string,
): string | undefined {
  if (branches.includes(name)) return name;
  const lower = name.toLowerCase();
  const matches = branches.filter((branch) => branch.toLowerCase() === lower);
  return matches.length === 1 ? matches[0] : undefined;
}

/**
 * The prefixes of a `…/tree/<ref>` link's ref Render asks about, shortest
 * first: `a`, `a/b`, `a/b/c`, … over its first 20 segments.
 */
export function refBranchPrefixes(ref: string): string[] {
  const trimmed = ref.replace(/\/+$/, "");
  if (trimmed === "") return [];
  const segments = trimmed.split("/");
  return segments
    .slice(0, REF_BRANCH_PREFIX_LIMIT)
    .map((_, i) => segments.slice(0, i + 1).join("/"));
}

/** The longest prefix of `ref` among `branches`. */
export function longestRefBranch(
  ref: string,
  branches: readonly string[],
): string | undefined {
  const known = new Set(branches);
  return refBranchPrefixes(ref)
    .reverse()
    .find((prefix) => known.has(prefix));
}

/** `ref` split into `branch` and the folder after it. */
export function splitRef(
  ref: string,
  branch: string,
): { branch: string; rest: string } {
  const trimmed = ref.replace(/\/+$/, "");
  return {
    branch,
    rest: trimmed.startsWith(`${branch}/`)
      ? trimmed.slice(branch.length + 1)
      : "",
  };
}

/** A create form's Git source, as the new-service and New Build Source
 *  forms hold it. */
export interface BranchSourceDraft {
  tab: string;
  selectedRepo: { cloneUrl: string; defaultBranch: string } | null;
  gitUrl: string;
  branch: string;
}

/**
 * The repository and typed branch a create form checks before it submits, as
 * Render's does; null when it deploys the repository's default branch (an
 * empty field, or the picked repository's default typed) or has no Git
 * source.
 */
export function branchToCheck(
  draft: BranchSourceDraft,
): { repo: string; branch: string } | null {
  const branch = draft.branch.trim();
  if (branch === "") return null;
  if (draft.tab === "github") {
    const repo = draft.selectedRepo;
    return repo && branch !== repo.defaultBranch
      ? { repo: repo.cloneUrl, branch }
      : null;
  }
  const url = draft.gitUrl.trim();
  return draft.tab === "git" && url !== "" ? { repo: url, branch } : null;
}
