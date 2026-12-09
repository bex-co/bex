import { useCallback, useEffect, useRef } from "react";
import { useQuery } from "@apollo/client/react";
import type { TypedDocumentNode } from "@graphql-typed-document-node/core";
import { useRefetchOnFocus } from "@/common/hooks/use-refetch-on-focus";
import {
  ArtifactSourceRepoCommitDocument,
  ArtifactSourceRepoCommitsDocument,
  QueryServerRepoCommitDocument,
  QueryServerRepoCommitsDocument,
  type ArtifactSourceRepoCommitQuery,
  type ArtifactSourceRepoCommitsQuery,
  type QueryServerRepoCommitQuery,
  type QueryServerRepoCommitQueryVariables,
  type QueryServerRepoCommitsQuery,
  type QueryServerRepoCommitsQueryVariables,
} from "@/graphql/definitions";
import { hasGraphQLErrorCode } from "@/common/lib/graphql-error";

/** A commit as Render's picker reads it (its `commitFields`), with the
 *  time a build's Commits shows when the read asks for it. */
export interface RepoCommit {
  id: string;
  shortId: string;
  message: string;
  url: string;
  createdAt?: string | null;
}

/**
 * Whose repository a picker reads: a service's, for Deploy a specific commit
 * (w2/m861), or a git Build Source's, for Build a specific commit (w2/m862).
 * Render reads the two through `server.repo` and
 * `artifactSource.buildConfig.repoNode.repo`.
 */
export interface CommitSource {
  kind: "service" | "buildSource";
  id: string;
}

const LATEST_DOCUMENT: Record<
  CommitSource["kind"],
  TypedDocumentNode<
    QueryServerRepoCommitsQuery | ArtifactSourceRepoCommitsQuery,
    QueryServerRepoCommitsQueryVariables
  >
> = {
  service: QueryServerRepoCommitsDocument,
  buildSource: ArtifactSourceRepoCommitsDocument,
};

const LOOKUP_DOCUMENT: Record<
  CommitSource["kind"],
  TypedDocumentNode<
    QueryServerRepoCommitQuery | ArtifactSourceRepoCommitQuery,
    QueryServerRepoCommitQueryVariables
  >
> = {
  service: QueryServerRepoCommitDocument,
  buildSource: ArtifactSourceRepoCommitDocument,
};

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
 * (w2/m861, Render's `queryServerRepoCommits`) and Build a specific commit's
 * (w2/m862, its `artifactSourceRepoCommits`). Like Render's, an open picker
 * shows the list it holds while it reads a fresher one, and reads it again
 * when the tab regains focus, so a push made meanwhile shows.
 */
export function useLatestCommits(
  source: CommitSource,
  branch: string,
  num = LATEST_COMMITS,
): LatestCommits {
  const query = useQuery(LATEST_DOCUMENT[source.kind], {
    variables: { id: source.id, branch, num },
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
  const holder = data && ("server" in data ? data.server : data.buildSource);
  return {
    commits: holder?.repoCommits ?? undefined,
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
 * `queryServerRepoCommit` and `artifactSourceRepoCommit`), read afresh every
 * time as Render's is. An empty ref reads nothing.
 */
export function useCommitLookup(
  source: CommitSource,
  ref: string,
): CommitLookup {
  const query = useQuery(LOOKUP_DOCUMENT[source.kind], {
    variables: { id: source.id, ref },
    skip: ref === "",
    fetchPolicy: "no-cache",
  });
  const data = query.data;
  const holder = data && ("server" in data ? data.server : data.buildSource);
  return {
    commit: data ? (holder?.repoCommit ?? null) : undefined,
    loading: query.loading,
    error: query.error,
    refetch: () => void query.refetch(),
  };
}
