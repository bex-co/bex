import { useMemo } from "react";
import { useQuery } from "@apollo/client/react";
import { useKeptAnswer } from "@/common/hooks/use-last-answer";
import { BlueprintDocument } from "@/graphql/definitions";
import { toBlueprintView } from "@/features/blueprints/lib/views";
import {
  RESOURCE_POLL_INTERVAL_MS,
  skipPollWhenHidden,
} from "@/common/lib/polling";
import type { BlueprintView } from "@/features/blueprints/types";

export interface UseBlueprintResult {
  blueprint: BlueprintView | null;
  loading: boolean;
  error: Error | undefined;
  /** What is shown is older than a refresh that failed (`useKeptAnswer`). */
  stale: boolean;
  refetch: () => void;
}

export function useBlueprint(
  id: string,
  {
    poll = true,
  }: {
    /**
     * Pass `false` on a secondary consumer (the sidebar, the topbar
     * breadcrumb) mounted beside the layout that owns polling: it reads the
     * same cached query, and a second timer would drift into its own round
     * trips.
     */
    poll?: boolean;
  } = {},
): UseBlueprintResult {
  const { data, loading, error, stale, refetch } = useKeptAnswer(
    useQuery(BlueprintDocument, {
      // No ownerId: a Blueprint id resolves its own workspace server-side, so a
      // link to one in another of the caller's workspaces opens (w4/m169).
      variables: { id },
      fetchPolicy: "cache-first",
      errorPolicy: "none",
      pollInterval: poll ? RESOURCE_POLL_INTERVAL_MS : undefined,
      skipPollAttempt: skipPollWhenHidden,
    }),
  );

  // The Render-compatible adapter may encode a missing row as an empty object
  // instead of GraphQL null. Treat an absent id as not-found so the detail page
  // never renders blank headings, epoch dates, and an actionable Sync button.
  const blueprint = useMemo(
    () => (data?.blueprint?.id ? toBlueprintView(data.blueprint) : null),
    [data],
  );

  return {
    blueprint,
    loading,
    error,
    stale,
    refetch: () => {
      void refetch();
    },
  };
}
