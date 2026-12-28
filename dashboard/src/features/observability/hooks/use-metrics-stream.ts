import { useMemo } from "react";
import { useQuery } from "@apollo/client/react";
import { OtelIntegrationDocument } from "@/graphql/definitions";
import { useWorkspace } from "@/features/workspaces/context/hooks";
import { PRIMED_WORKSPACE_READ } from "@/common/lib/fetch-policy";

export interface MetricsStreamView {
  provider: string;
  url: string;
  /** Whether bex-api holds a token for this stream. */
  hasToken: boolean;
}

/**
 * The workspace's metrics stream from bex-api's `otelIntegrationForOwner`
 * (w6/m1003): null when none is set. The token is never read back: `hasToken`
 * says one is stored. Its one
 * reader is the Observability page, whose loader reads it on every entry.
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
    ...PRIMED_WORKSPACE_READ,
    errorPolicy: "all",
  });
  const raw = data?.otelIntegrationForOwner;
  return useMemo(
    () => ({
      stream: raw
        ? {
            provider: raw.provider ?? "",
            url: raw.url ?? "",
            hasToken: raw.hasToken,
          }
        : null,
      loading: skip || loading,
      error,
    }),
    [raw, skip, loading, error],
  );
}
