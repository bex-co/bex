import { useMemo } from "react";
import { useQuery } from "@apollo/client/react";
import { OtelIntegrationDocument } from "@/graphql/definitions";
import { useWorkspace } from "@/features/workspaces/context/hooks";

export interface MetricsStreamView {
  provider: string;
  url: string;
}

/**
 * The workspace's metrics stream from bex-api's `otelIntegrationForOwner`
 * (w6/m1003): null when none is set. The token is never read back.
 */
export function useMetricsStream(): {
  stream: MetricsStreamView | null;
  loading: boolean;
  error: Error | undefined;
} {
  const { currentWorkspaceId } = useWorkspace();
  const skip = currentWorkspaceId == null;
  const { data, loading, error } = useQuery(OtelIntegrationDocument, {
    variables: { ownerId: currentWorkspaceId },
    skip,
    fetchPolicy: "cache-and-network",
    errorPolicy: "all",
  });
  const raw = data?.otelIntegrationForOwner;
  return useMemo(
    () => ({
      stream: raw ? { provider: raw.provider ?? "", url: raw.url ?? "" } : null,
      loading: skip || loading,
      error,
    }),
    [raw, skip, loading, error],
  );
}
