import { useApolloClient, useQuery } from "@apollo/client/react";
import { useDebounce } from "@/common/hooks/use-debounce";
import { RepoRuntimeDetectionDocument } from "@/graphql/definitions";
import { useWorkspace } from "@/features/workspaces/context/hooks";
import { RUNTIME_DEFS, type GitRuntime } from "@/features/services/lib/runtime";

const TYPED_DEBOUNCE_MS = 400;
const RUNTIMES = new Set<GitRuntime>(RUNTIME_DEFS.map(({ id }) => id));

function gitRuntime(value: string | null | undefined): GitRuntime | null {
  return value && RUNTIMES.has(value as GitRuntime)
    ? (value as GitRuntime)
    : null;
}

/**
 * Best-effort runtime inference for one folder of a repository: a connected
 * one, or a public one on GitHub, GitLab or Bitbucket. An empty branch is its
 * default one.
 *
 * A repository picked from the list is asked about at once (`picked`), and
 * anything typed once it has settled: each question is a read of the
 * repository. While an input is unsettled or a request is in flight, there is
 * no `runtime`, so stale Apollo data can never rewrite the form; `answer` then
 * waits for the one under way, and is null otherwise. Expected backend and
 * transport failures are intentionally silent.
 */
export function useRepoRuntimeDetection({
  repo,
  branch,
  rootDir,
  picked,
}: {
  /** Empty while the form has none to ask about. */
  repo: string;
  branch: string;
  rootDir: string;
  /** Nothing of this was typed. */
  picked: boolean;
}): {
  runtime: GitRuntime | null;
  answer: (() => Promise<GitRuntime | null>) | null;
} {
  const client = useApolloClient();
  const { currentWorkspaceId } = useWorkspace();
  // Nothing to wait for has no timer, whose render would come 400 ms late.
  const typed = repo && !picked ? JSON.stringify([repo, branch, rootDir]) : "";
  const debounced = useDebounce(typed, TYPED_DEBOUNCE_MS);
  const settled = typed === "" || typed === debounced;
  const unasked = !repo || currentWorkspaceId == null;
  const options = {
    variables: {
      repo,
      branch: branch.trim() || null,
      rootDir: rootDir.trim() || null,
      ownerId: currentWorkspaceId,
    },
    fetchPolicy: "network-only",
    errorPolicy: "all",
  } as const;
  const { data, loading } = useQuery(RepoRuntimeDetectionDocument, {
    ...options,
    skip: unasked || !settled,
  });
  const answered = settled && !loading;
  return {
    runtime:
      !unasked && answered
        ? gitRuntime(data?.repoRuntimeDetection?.runtime)
        : null,
    answer:
      unasked || answered
        ? null
        : () =>
            // Apollo sends a question already in flight once.
            client
              .query({ query: RepoRuntimeDetectionDocument, ...options })
              .then(
                ({ data }) => gitRuntime(data?.repoRuntimeDetection?.runtime),
                () => null,
              ),
  };
}
