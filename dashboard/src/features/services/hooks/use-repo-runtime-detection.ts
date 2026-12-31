import { useQuery } from "@apollo/client/react";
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
 * Best-effort runtime inference for one folder of a GitHub repository, a
 * connected or a public one; an empty branch is its default one.
 *
 * A repository picked from the list is asked about at once (`picked`), and
 * anything typed once it has settled: each question is a read of the
 * repository. While an input is unsettled or a request is in flight, the hook
 * returns no verdict so stale Apollo data can never rewrite the form. Expected
 * backend and transport failures are intentionally silent.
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
}): GitRuntime | null {
  const { currentWorkspaceId } = useWorkspace();
  // Nothing to wait for has no timer, whose render would come 400 ms late.
  const typed = repo && !picked ? JSON.stringify([repo, branch, rootDir]) : "";
  const debounced = useDebounce(typed, TYPED_DEBOUNCE_MS);
  const settled = typed === "" || typed === debounced;
  const skip = !repo || !settled || currentWorkspaceId == null;
  const { data, loading } = useQuery(RepoRuntimeDetectionDocument, {
    variables: {
      repo,
      branch: branch.trim() || null,
      rootDir: rootDir.trim() || null,
      ownerId: currentWorkspaceId,
    },
    skip,
    fetchPolicy: "network-only",
    errorPolicy: "all",
  });
  return !skip && !loading
    ? gitRuntime(data?.repoRuntimeDetection?.runtime)
    : null;
}
