import { useCallback, useEffect, useRef } from "react";
import { useQuery } from "@apollo/client/react";
import { useRefetchOnFocus } from "@/common/hooks/use-refetch-on-focus";
import {
  QueryServerRepoCommitDocument,
  QueryServerRepoCommitsDocument,
} from "@/graphql/definitions";
import { hasGraphQLErrorCode } from "@/common/lib/graphql-error";

/** A commit as Render's picker reads it (its `commitFields`). */
export interface RepoCommit {
  id: string;
  shortId: string;
  message: string;
  url: string;
}

/** How many commits Render's Deploy a specific commit picker opens on. */
export const LATEST_COMMITS = 10;

/** Render's picker reads the list again when the tab regains focus, at most
 *  this often. */
export const FOCUS_REFETCH_COOLDOWN_MS = 15_000;

/** bex-api's refusal for a repository whose host it cannot list. */
const UNLISTABLE = "REPO_COMMITS_UNLISTABLE";

export interface LatestCommits {
  /** undefined until the first answer, and after a failed first read. */
  commits: RepoCommit[] | undefined;
  loading: boolean;
  error: unknown;
  /** The repository's host has no list bex reads: keep a typed SHA. */
  unlistable: boolean;
  refetch: () => void;
}

/**
 * The branch's latest commits for the Deploy a specific commit picker
 * (w2/m861, Render's `queryServerRepoCommits`). Like Render's, an open
 * picker shows the list it holds while it reads a fresher one, and reads it
 * again when the tab regains focus, so a push made meanwhile shows.
 */
export function useLatestCommits(
  serviceId: string,
  branch: string,
): LatestCommits {
  const query = useQuery(QueryServerRepoCommitsDocument, {
    variables: { id: serviceId, branch, num: LATEST_COMMITS },
    fetchPolicy: "cache-and-network",
  });
  const { refetch } = query;
  const lastRead = useRef(0);
  useEffect(() => {
    lastRead.current = Date.now();
  }, []);
  useRefetchOnFocus(
    useCallback(() => {
      const now = Date.now();
      if (now - lastRead.current < FOCUS_REFETCH_COOLDOWN_MS) return;
      lastRead.current = now;
      void refetch();
    }, [refetch]),
  );
  const data = query.data ?? query.previousData;
  const unlistable = hasGraphQLErrorCode(query.error, UNLISTABLE);
  return {
    commits: data?.server?.repoCommits ?? undefined,
    loading: query.loading,
    error: unlistable ? undefined : query.error,
    unlistable,
    refetch: () => void refetch(),
  };
}

export interface CommitLookup {
  /** null: the repository has no such ref; undefined: not answered yet. */
  commit: RepoCommit | null | undefined;
  loading: boolean;
  error: unknown;
  refetch: () => void;
}

/**
 * One commit the list does not hold, by SHA or ref (Render's
 * `queryServerRepoCommit`), read afresh every time as Render's is. An empty
 * ref reads nothing.
 */
export function useCommitLookup(serviceId: string, ref: string): CommitLookup {
  const query = useQuery(QueryServerRepoCommitDocument, {
    variables: { id: serviceId, ref },
    skip: ref === "",
    fetchPolicy: "no-cache",
  });
  return {
    commit: query.data ? (query.data.server?.repoCommit ?? null) : undefined,
    loading: query.loading,
    error: query.error,
    refetch: () => void query.refetch(),
  };
}
