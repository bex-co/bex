import { useMemo } from "react";
import { useQuery } from "@apollo/client/react";
import { useKeptAnswer } from "@/common/hooks/use-last-answer";
import { PRIMED_FETCH_POLICY } from "@/common/lib/fetch-policy";
import {
  ProjectsDocument,
  type ProjectQuery,
  type ProjectsQuery,
} from "@/graphql/definitions";
import {
  RESOURCE_POLL_INTERVAL_MS,
  skipPollWhenHidden,
} from "@/common/lib/polling";
import { useWorkspace } from "@/features/workspaces/context/hooks";
import { nonNull } from "@/common/lib/non-null";

export interface ProjectView {
  id: string;
  name: string;
  ownerId: string;
  environmentIds?: string[];
  serviceIds: string[];
  databaseIds: string[];
  keyValueIds: string[];
}

export interface UseProjectsOptions {
  /**
   * Poll for out-of-band changes (default `true`). Pass `false` on a secondary
   * consumer mounted alongside a polling one: every `useQuery` gets its own
   * timer, and two timers reschedule off their own responses, so they drift
   * apart into separate round trips instead of deduplicating.
   */
  poll?: boolean;
  /**
   * Read nothing while false (default `true`): a breadcrumb for a resource in
   * no project names none.
   */
  enabled?: boolean;
}

export interface UseProjectsResult {
  projects: ProjectView[];
  loading: boolean;
  error: Error | undefined;
  /** What is shown is older than a refresh that failed (`useKeptAnswer`). */
  stale: boolean;
  /** Re-run the query (fire-and-forget; callers refresh after a create/rename/move). */
  refetch: () => Promise<unknown>;
}

/** Normalize one project row (list item or single-project read) onto the
 * non-null ProjectView. The list rows structurally satisfy the single-read
 * shape (they select a superset of its fields). */
type ProjectQueryRow = NonNullable<ProjectQuery["project"]>;

export function mapProject(
  project: Omit<ProjectQueryRow, "environmentIds"> & {
    environmentIds?: ProjectQueryRow["environmentIds"];
  },
  ownerFallback = "",
): ProjectView {
  return {
    id: project.id ?? "",
    name: project.name ?? "",
    ownerId: project.ownerId ?? ownerFallback,
    ...(project.environmentIds && {
      environmentIds: project.environmentIds.filter(nonNull),
    }),
    serviceIds: (project.serviceIds ?? []).filter(nonNull),
    databaseIds: (project.databaseIds ?? []).filter(nonNull),
    keyValueIds: (project.keyValueIds ?? []).filter(nonNull),
  };
}

export function mapProjects(
  raw: ProjectsQuery["projects"] | undefined,
  ownerFallback = "",
): ProjectView[] {
  return (raw ?? [])
    .filter(nonNull)
    .map((project) => mapProject(project, ownerFallback));
}

/**
 * Reads the projects for the current workspace. Returns an empty list when
 * the workspace hasn't resolved yet or when the store isn't configured.
 */
export function useProjects({
  poll = true,
  enabled = true,
}: UseProjectsOptions = {}): UseProjectsResult {
  const { currentWorkspaceId } = useWorkspace();
  const resolved = currentWorkspaceId != null;
  const { data, loading, error, stale, refetch } = useKeptAnswer(
    useQuery(ProjectsDocument, {
      variables: { ownerId: currentWorkspaceId! },
      skip: !resolved || !enabled,
      fetchPolicy: PRIMED_FETCH_POLICY,
      errorPolicy: "none",
      pollInterval: poll ? RESOURCE_POLL_INTERVAL_MS : 0,
      skipPollAttempt: skipPollWhenHidden,
    }),
  );

  const projects = useMemo(() => mapProjects(data?.projects), [data]);

  return { projects, loading: !resolved || loading, error, stale, refetch };
}
