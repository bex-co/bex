import { useMemo } from "react";
import { useQuery } from "@apollo/client/react";
import { ProjectDocument } from "@/graphql/definitions";
import { mapProject, type ProjectView } from "./use-projects";

export interface UseProjectResult {
  project: ProjectView | null;
  loading: boolean;
  error: Error | undefined;
}

export interface UseProjectOptions {
  /**
   * Answer from Apollo's cache alone, never issuing the read (default
   * `false`): the topbar's project crumb names the project from the read a
   * page's loader made, and makes none of its own (w1/188).
   */
  cacheOnly?: boolean;
}

/**
 * Reads bex-api's `project(id)` query (`ProjectDocument`) cache-first — the
 * same document and variables `/project/$projectId`'s route loader fetches, so
 * Apollo serves it with no extra request and the sidebar agrees with the route
 * on whether the project exists (w3/172).
 */
export function useProject(
  id: string,
  { cacheOnly = false }: UseProjectOptions = {},
): UseProjectResult {
  const { data, loading, error } = useQuery(ProjectDocument, {
    variables: { id },
    skip: !id,
    fetchPolicy: cacheOnly ? "cache-only" : "cache-first",
    errorPolicy: "all",
  });

  const project = useMemo(
    () => (data?.project?.name?.trim() ? mapProject(data.project) : null),
    [data],
  );

  return {
    project,
    loading: Boolean(id) && loading && data === undefined,
    error,
  };
}
