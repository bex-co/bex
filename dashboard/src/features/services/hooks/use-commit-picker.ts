import { useState } from "react";
import { useDebounce } from "@/common/hooks/use-debounce";
import {
  useCommitLookup,
  useLatestCommits,
  type CommitSource,
  type RepoCommit,
} from "@/features/services/hooks/use-repo-commits";
import {
  COMMIT_SHA,
  commitMatches,
  isLookupQuery,
  parseCommitQuery,
  type CommitQuery,
} from "@/features/services/lib/commit-query";

/** How long typing rests before a SHA or ref is looked up, as on Render. */
const LOOKUP_DEBOUNCE_MS = 500;

/** Why the picker shows no commits, in Render's states. */
export type CommitPickerEmptyState =
  | { kind: "loadError" }
  | { kind: "noCommits" }
  | { kind: "lookupError"; ref: string }
  | { kind: "noMatch"; ref: string }
  | { kind: "notACommit" }
  | { kind: "noRecentMatch"; text: string };

export interface CommitPicker {
  branch: string;
  search: string;
  setSearch: (text: string) => void;
  query: CommitQuery;
  commits: RepoCommit[];
  loading: boolean;
  /** A SHA or ref is being looked up: the status names it. */
  lookingUp: boolean;
  emptyState: CommitPickerEmptyState | null;
  retry: () => void;
  selectedId: string | null;
  setSelectedId: (id: string | null) => void;
  /** The repository's host has no list bex reads: keep a typed SHA. */
  unlistable: boolean;
  /** The typed-SHA field an unlistable repository keeps instead. */
  typed: string;
  setTyped: (text: string) => void;
  /**
   * The commit to deploy or build: the chosen one while it is among the
   * commits shown, as on Render, or a well-formed typed SHA; null otherwise.
   */
  chosen: { id: string; shortId: string } | null;
}

/**
 * Render's Deploy a specific commit picker (w2/m861), which its Build a
 * specific commit shares (w2/m862): the branch's latest commits, filtered as
 * the user types, and a lookup of a SHA, commit URL or ref the list does not
 * hold. Its search, list, lookup and empty states follow Render's dashboard
 * bundle.
 */
export function useCommitPicker({
  source,
  branch,
}: {
  source: CommitSource;
  branch: string;
}): CommitPicker {
  const [search, setSearch] = useState("");
  const [selectedId, setSelectedId] = useState<string | null>(null);
  const [typed, setTyped] = useState("");
  const debounced = useDebounce(search, LOOKUP_DEBOUNCE_MS);
  // A cleared search clears at once; only typing waits.
  const settledText = search.trim() === "" ? "" : debounced;

  const latest = useLatestCommits(source, branch);
  const listed = latest.commits;
  const listLoading = latest.loading && listed === undefined;
  const answered = listed !== undefined || latest.error != null;
  const needsLookup = (q: CommitQuery) =>
    isLookupQuery(q) &&
    answered &&
    !(listed ?? []).some((commit) => commitMatches(commit, q));

  const query = parseCommitQuery(search);
  const settled = parseCommitQuery(settledText);
  const lookupRef = needsLookup(settled) ? settled.value : "";
  const lookup = useCommitLookup(source, lookupRef);

  const lookingUp = needsLookup(query);
  const lookupPending =
    lookingUp && (query.value !== settled.value || lookup.loading);
  const lookupFailed = lookingUp && !lookupPending && lookup.error != null;
  const commits =
    query.kind === "empty"
      ? (listed ?? [])
      : lookingUp
        ? !lookupPending && lookup.commit
          ? [lookup.commit]
          : []
        : (listed ?? []).filter((commit) => commitMatches(commit, query));
  const loading = listLoading || lookupPending;

  let emptyState: CommitPickerEmptyState | null = null;
  if (!loading && commits.length === 0) {
    if (query.kind === "empty") {
      emptyState = latest.error ? { kind: "loadError" } : { kind: "noCommits" };
    } else if (lookingUp) {
      emptyState = lookupFailed
        ? { kind: "lookupError", ref: query.value }
        : { kind: "noMatch", ref: query.value };
    } else if (query.kind === "url") {
      emptyState = { kind: "notACommit" };
    } else {
      emptyState = { kind: "noRecentMatch", text: query.value };
    }
  }

  return {
    branch,
    search,
    setSearch,
    query,
    commits,
    loading,
    lookingUp: lookupPending,
    emptyState,
    retry: query.kind === "empty" ? latest.refetch : lookup.refetch,
    selectedId,
    setSelectedId,
    unlistable: latest.unlistable,
    typed,
    setTyped,
    chosen: latest.unlistable
      ? typedCommit(typed)
      : loading
        ? null
        : (commits.find((commit) => commit.id === selectedId) ?? null),
  };
}

/** A typed full or abbreviated SHA as the commit it names; null otherwise. */
function typedCommit(text: string): CommitPicker["chosen"] {
  const sha = text.trim();
  return COMMIT_SHA.test(sha) ? { id: sha, shortId: sha.slice(0, 7) } : null;
}
