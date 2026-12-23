import { useMemo } from "react";
import { useQuery } from "@apollo/client/react";
import { useKeptAnswer } from "@/common/hooks/use-last-answer";
import { BlueprintsDocument } from "@/graphql/definitions";
import type { BlueprintView } from "@/features/blueprints/types";
import { toBlueprintView } from "@/features/blueprints/lib/views";
import { nonNull } from "@/common/lib/non-null";
import {
  RESOURCE_POLL_INTERVAL_MS,
  skipPollWhenHidden,
} from "@/common/lib/polling";
import { PRIMED_FETCH_POLICY } from "@/common/lib/fetch-policy";
import { useWorkspace } from "@/features/workspaces/context/hooks";

export interface UseBlueprintsOptions {
  /**
   * Poll for out-of-band changes (default `true`). Pass `false` on a secondary
   * consumer (like the topbar breadcrumb) mounted outside the list page so it
   * reads Apollo's cache without spinning up a background poll timer.
   */
  poll?: boolean;
  /**
   * Read nothing while false (default `true`): the breadcrumb's switcher reads
   * the list once it is wanted (`useCachedBlueprints` names the crumb before).
   */
  enabled?: boolean;
}

export interface UseBlueprintsResult {
  blueprints: BlueprintView[];
  loading: boolean;
  error: Error | undefined;
  refetch: () => Promise<unknown>;
}

export function useBlueprints({
  poll = true,
  enabled = true,
}: UseBlueprintsOptions = {}): UseBlueprintsResult {
  const { currentWorkspaceId } = useWorkspace();
  const resolved = currentWorkspaceId != null;
  const { data, loading, error, refetch } = useKeptAnswer(
    useQuery(BlueprintsDocument, {
      variables: { ownerId: currentWorkspaceId },
      skip: !resolved || !enabled,
      // Read the route loader's warm cache on mount (w9/m68); freshness comes from
      // the poll below and the loader's network-only fetch on every entry.
      fetchPolicy: PRIMED_FETCH_POLICY,
      errorPolicy: "none",
      pollInterval: poll ? RESOURCE_POLL_INTERVAL_MS : 0,
      skipPollAttempt: skipPollWhenHidden,
    }),
  );

  const blueprints = useMemo(
    () => (data?.blueprints ?? []).filter(nonNull).map(toBlueprintView),
    [data],
  );

  return { blueprints, loading: !resolved || loading, error, refetch };
}
