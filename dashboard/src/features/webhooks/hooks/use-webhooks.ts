import { useMemo } from "react";
import { useQuery } from "@apollo/client/react";
import { useKeptAnswer } from "@/common/hooks/use-last-answer";
import {
  WebhookEndpointsDocument,
  type WebhookEndpointsQuery,
} from "@/graphql/definitions";
import {
  RESOURCE_POLL_INTERVAL_MS,
  skipPollWhenHidden,
} from "@/common/lib/polling";
import { listFetchPolicy, type RefreshOption } from "@/common/lib/fetch-policy";
import type {
  WebhookDeliveryStatus,
  WebhookEndpointView,
} from "@/features/webhooks/types";
import { useWorkspace } from "@/features/workspaces/context/hooks";

// Derived from the generated query so new fields can't drift from the schema.
type RawEndpoint = NonNullable<
  WebhookEndpointsQuery["webhookEndpoints"]
>[number];

function toDeliveryStatus(
  value: string | null | undefined,
): WebhookDeliveryStatus | "" {
  return value === "pending" || value === "delivered" || value === "failed"
    ? value
    : "";
}

function toViews(
  raw: WebhookEndpointsQuery["webhookEndpoints"] | undefined,
): WebhookEndpointView[] {
  return (raw ?? [])
    .filter((e): e is NonNullable<RawEndpoint> & { id: string } => !!e?.id)
    .map((e) => ({
      id: e.id,
      name: e.name ?? "",
      url: e.url ?? "",
      eventTypes: (e.eventTypes ?? []).filter((t): t is string => !!t),
      enabled: e.enabled ?? false,
      disabledReason: e.disabledReason ?? "",
      createdAt: e.createdAt,
      createdBy: "", // list rows never request the creator; the detail query does
      latestStatus: toDeliveryStatus(e.latestStatus),
      latestSentAt: e.latestSentAt,
      latestParentStatus: toDeliveryStatus(e.latestParentStatus),
    }));
}

export interface UseWebhooksResult {
  endpoints: WebhookEndpointView[];
  loading: boolean;
  error: Error | undefined;
  /** What is shown is older than a refresh that failed (`useKeptAnswer`). */
  stale: boolean;
  /** Re-run the list query (callers refresh after create/toggle/delete). */
  refetch: () => Promise<unknown>;
}

interface UseWebhooksOptions extends RefreshOption {
  /** Keep list status current while it is visible; forms only need one name snapshot. */
  poll?: boolean;
}

/**
 * Reads bex-api's `webhookEndpoints` — the workspace's outbound-webhook
 * destinations (w3/m11). Signing secrets are not requested here (see the
 * feature's `.graphql` file); useWebhookSigningSecret and the create mutation do.
 * Scoped to the switcher's selected workspace, mirroring useApiKeys.
 */
export function useWebhooks({
  poll = true,
  refresh = false,
}: UseWebhooksOptions = {}): UseWebhooksResult {
  const { currentWorkspaceId } = useWorkspace();
  const resolved = currentWorkspaceId != null;
  const { data, loading, error, stale, refetch } = useKeptAnswer(
    useQuery(WebhookEndpointsDocument, {
      variables: { ownerId: currentWorkspaceId },
      skip: !resolved,
      fetchPolicy: listFetchPolicy(refresh),
      errorPolicy: "none",
      pollInterval: poll ? RESOURCE_POLL_INTERVAL_MS : 0,
      skipPollAttempt: skipPollWhenHidden,
    }),
  );

  const endpoints = useMemo(() => toViews(data?.webhookEndpoints), [data]);

  return {
    endpoints,
    // A refresh keeps the rows it has: only the first read is loading.
    loading: !resolved || (loading && data === undefined),
    error,
    stale,
    refetch,
  };
}
