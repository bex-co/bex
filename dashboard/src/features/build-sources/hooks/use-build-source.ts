import { useCallback, useMemo } from "react";
import { useQuery } from "@apollo/client/react";
import { BuildSourceDocument } from "@/graphql/definitions";
import {
  PRIMED_FETCH_POLICY,
  type PrimedOption,
} from "@/common/lib/fetch-policy";
import {
  mapBuildSource,
  type BuildSourceView,
} from "@/features/build-sources/types";

export interface UseBuildSourceResult {
  buildSource: BuildSourceView | null;
  loading: boolean;
  error: Error | undefined;
  refetch: () => Promise<BuildSourceView | null>;
}

/**
 * Reads a single Build Source by id (null/empty skips). `primed` on the Build
 * Source's own pages, whose layout loader reads it on every entry, so they
 * mount from that read; a service's pages read it afresh.
 */
export function useBuildSource(
  id: string | null,
  { primed = false }: PrimedOption = {},
): UseBuildSourceResult {
  const { data, loading, error, refetch } = useQuery(BuildSourceDocument, {
    variables: { id: id ?? "" },
    skip: !id,
    fetchPolicy: primed ? PRIMED_FETCH_POLICY : "cache-and-network",
    nextFetchPolicy: "cache-first",
    errorPolicy: "all",
  });

  const buildSource = useMemo(
    () => mapBuildSource(data?.buildSource),
    [data],
  );

  const refetchOne = useCallback(async () => {
    if (!id) return null;
    const res = await refetch();
    return mapBuildSource(res.data?.buildSource);
  }, [id, refetch]);

  return {
    buildSource,
    loading: Boolean(id) && loading && data === undefined,
    error,
    refetch: refetchOne,
  };
}
