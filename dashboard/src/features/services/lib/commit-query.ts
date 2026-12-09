/**
 * What the Deploy a specific commit picker's search box holds, read as
 * Render's picker reads it (w2/m861): nothing, a commit URL (its SHA is what
 * is looked up), another link, a short (7) or long SHA, words, or a ref such
 * as a branch or tag name.
 */
export type CommitQueryKind =
  | "empty"
  | "commit_url"
  | "url"
  | "short_sha"
  | "long_sha"
  | "words"
  | "ref";

export interface CommitQuery {
  kind: CommitQueryKind;
  /** The SHA a commit URL names, lowercased; the trimmed text otherwise. */
  value: string;
}

/** The fields of a commit the picker filters on. */
export interface PickerCommit {
  id: string;
  message: string;
}

const SHORT_SHA_LENGTH = 7;

/** A full or abbreviated Git commit SHA: what the typed-SHA field takes, for
 *  a repository whose commits bex cannot list. */
export const COMMIT_SHA = /^[0-9a-f]{7,40}$/i;
/** A commit page's path: GitHub's `/commit/<sha>`, Bitbucket's `/commits/<sha>`. */
const COMMIT_URL = /\/commits?\/([0-9a-f]{7,40})(?=[/?#]|$)/i;

function looksLikeLink(text: string): boolean {
  return /^https?:\/\//i.test(text) || /^[\w-]+(\.[\w-]+)+\/\S+$/.test(text);
}

export function parseCommitQuery(raw: string): CommitQuery {
  const text = raw.trim();
  if (text === "") return { kind: "empty", value: "" };
  if (looksLikeLink(text)) {
    const sha = COMMIT_URL.exec(text)?.[1];
    return sha
      ? { kind: "commit_url", value: sha.toLowerCase() }
      : { kind: "url", value: text };
  }
  if (/^[0-9a-f]+$/i.test(text) && text.length >= SHORT_SHA_LENGTH) {
    return {
      kind: text.length === SHORT_SHA_LENGTH ? "short_sha" : "long_sha",
      value: text.toLowerCase(),
    };
  }
  return { kind: /\s/.test(text) ? "words" : "ref", value: text };
}

/**
 * Whether a listed commit answers the query: its SHA starts with it, or, for
 * words and refs, its message contains it.
 */
export function commitMatches(
  commit: PickerCommit,
  query: CommitQuery,
): boolean {
  if (query.kind === "empty") return true;
  const needle = query.value.toLowerCase();
  if (commit.id.startsWith(needle)) return true;
  if (query.kind !== "words" && query.kind !== "ref") return false;
  return commit.message.toLowerCase().includes(needle);
}

/** Whether a query the list does not answer is looked up on the repository. */
export function isLookupQuery(query: CommitQuery): boolean {
  return (
    query.kind === "short_sha" ||
    query.kind === "long_sha" ||
    query.kind === "commit_url" ||
    query.kind === "ref"
  );
}
