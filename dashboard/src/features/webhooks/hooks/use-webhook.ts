import { useMemo } from "react";
import { useQuery } from "@apollo/client/react";
import { useKeptAnswer } from "@/common/hooks/use-last-answer";
import {
  WebhookEndpointDocument,
  type WebhookEndpointQuery,
} from "@/graphql/definitions";
import {
  RESOURCE_POLL_INTERVAL_MS,
  skipPollWhenHidden,
} from "@/common/lib/polling";
import type { WebhookEndpointView } from "@/features/webhooks/types";

function toView(
  raw: WebhookEndpointQuery["webhookEndpoint"] | undefined,
): WebhookEndpointView | null {
  if (!raw?.id) return null;
  return {
    id: raw.id,
    name: raw.name ?? "",
    ownerId: raw.ownerId || null,
    url: raw.url ?? "",
    eventTypes: (raw.eventTypes ?? []).filter((t): t is string => !!t),
    enabled: raw.enabled ?? false,
    disabledReason: raw.disabledReason ?? "",
    secret: raw.secret ?? "",
    createdAt: raw.createdAt,
    createdBy: raw.createdBy ?? "",
    latestStatus: "",
    latestSentAt: null,
    latestParentStatus: "",
  };
}

export interface UseWebhookResult {
  endpoint: WebhookEndpointView | null;
  loading: boolean;
  error: Error | undefined;
  /** What is shown is older than a refresh that failed (`useKeptAnswer`). */
  stale: boolean;
  refetch: () => Promise<unknown>;
}

export interface UseWebhookOptions {
  /**
   * Pass `false` on a secondary consumer (such as `WebhookBreadcrumbs`) mounted
   * beside the layout that owns polling: it reads the same cached query without
   * opening a second polling timer (w3-routine/213).
   */
  poll?: boolean;
}

/**
 * One endpoint by id for the `/webhook/$webhookId` detail page (w1/m49).
 * Resolved by id in its own workspace, with the signing secret bex-api
 * returns to workspace admins (w3/m282). An unknown or foreign id settles
 * empty, and the page draws its state for the read (`resourceReadState`,
 * w3/m706) — never a crash.
 */
export function useWebhook(
  id: string,
  { poll = true }: UseWebhookOptions = {},
): UseWebhookResult {
  const { data, loading, error, stale, refetch } = useKeptAnswer(
    useQuery(WebhookEndpointDocument, {
      // No ownerId: a webhook id resolves its own workspace server-side, so a
      // link to one in another of the caller's workspaces opens (w4/443, as
      // w4/m169 did for Blueprints).
      variables: { id },
      // The parent route's network-only loader fills this exact query for the
      // SSR title and shell. Consume that normalized result instead of issuing a
      // second request solely because both the head and page need the endpoint.
      fetchPolicy: "cache-first",
      errorPolicy: "none",
      pollInterval: poll ? RESOURCE_POLL_INTERVAL_MS : 0,
      skipPollAttempt: skipPollWhenHidden,
    }),
  );

  const endpoint = useMemo(() => toView(data?.webhookEndpoint), [data]);

  // The webhook layout hands this to every page through its context.
  return useMemo(
    () => ({ endpoint, loading, error, stale, refetch }),
    [endpoint, loading, error, stale, refetch],
  );
}
