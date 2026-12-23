import { useMemo } from "react";
import { useQuery } from "@apollo/client/react";
import { useKeptAnswer } from "@/common/hooks/use-last-answer";
import {
  EnvironmentsDocument,
  type EnvironmentsQuery,
} from "@/graphql/definitions";
import {
  RESOURCE_POLL_INTERVAL_MS,
  skipPollWhenHidden,
} from "@/common/lib/polling";
import { PRIMED_FETCH_POLICY } from "@/common/lib/fetch-policy";

export interface EnvironmentIPAllowListEntry {
  cidrBlock: string;
  description: string;
}

export interface EnvironmentView {
  id: string;
  projectId: string;
  name: string;
  ownerId: string;
  createdAt: string | null;
  serviceIds: string[];
  databaseIds: string[];
  keyValueIds: string[];
  envGroupIds: string[];
  /** Render's protectedStatus (w6/m19): "protected" or "unprotected". */
  protectedStatus: string;
  networkIsolationEnabled: boolean;
  ipAllowListEntries: EnvironmentIPAllowListEntry[];
  /**
   * Member services' Cloudflare-proxied custom domains, on which this
   * allowlist sees Cloudflare's address instead of the client's (w1/m171).
   * Always set by `mapEnvironments`; optional so hand-built views may omit it.
   */
  ipAllowListProxiedDomains?: string[];
}

export interface UseEnvironmentsOptions {
  /**
   * Poll for out-of-band changes (default `true`). Pass `false` on a secondary
   * consumer mounted alongside a polling one: every `useQuery` gets its own
   * timer, and two timers reschedule off their own responses, so they drift
   * apart into separate round trips instead of deduplicating.
   */
  poll?: boolean;
}

export interface UseEnvironmentsResult {
  environments: EnvironmentView[];
  loading: boolean;
  error: Error | undefined;
  /** What is shown is older than a refresh that failed (`useKeptAnswer`). */
  stale: boolean;
  /** Re-run the query (fire-and-forget; callers refresh after a create/rename/delete/assign). */
  refetch: () => Promise<unknown>;
}

export function mapEnvironments(
  raw: EnvironmentsQuery["environments"] | undefined,
): EnvironmentView[] {
  return (raw ?? [])
    .filter(
      (environment): environment is NonNullable<typeof environment> =>
        environment != null,
    )
    .map((environment) => ({
      id: environment.id ?? "",
      projectId: environment.projectId ?? "",
      name: environment.name ?? "",
      ownerId: environment.ownerId ?? "",
      createdAt: environment.createdAt ?? null,
      serviceIds: (environment.serviceIds ?? []).filter(
        (id): id is string => id != null,
      ),
      databaseIds: (environment.databaseIds ?? []).filter(
        (id): id is string => id != null,
      ),
      keyValueIds: (environment.keyValueIds ?? []).filter(
        (id): id is string => id != null,
      ),
      envGroupIds: (environment.envGroupIds ?? []).filter(
        (id): id is string => id != null,
      ),
      protectedStatus: environment.protectedStatus ?? "unprotected",
      networkIsolationEnabled: environment.networkIsolationEnabled ?? false,
      ipAllowListEntries:
        environment.ipAllowListEntries != null
          ? environment.ipAllowListEntries
              .filter((entry): entry is NonNullable<typeof entry> => {
                return entry != null && entry.cidrBlock !== "";
              })
              .map((entry) => ({
                cidrBlock: entry.cidrBlock,
                description: entry.description ?? "",
              }))
          : (environment.ipAllowList ?? [])
              .filter((cidr): cidr is string => cidr != null && cidr !== "")
              .map((cidrBlock) => ({ cidrBlock, description: "" })),
      ipAllowListProxiedDomains: (
        environment.ipAllowListProxiedDomains ?? []
      ).filter((host): host is string => host != null && host !== ""),
    }));
}

/**
 * Reads the environments under one project (docs/ADR032-environments.md — bex
 * extension, w1/m32). Environments are project-scoped, so this takes a
 * `projectId` rather than a workspace id and skips the query until it resolves.
 */
export function useEnvironments(
  projectId: string | null,
  { poll = true }: UseEnvironmentsOptions = {},
): UseEnvironmentsResult {
  const resolved = projectId != null && projectId !== "";
  const { data, loading, error, stale, refetch } = useKeptAnswer(
    useQuery(EnvironmentsDocument, {
      variables: { projectId: projectId! },
      skip: !resolved,
      // Chrome consumers pass `poll: false` and rely on a warm cache (service
      // detail loader / prior list visit). Polling list pages keep background
      // freshness via pollInterval either way.
      fetchPolicy: poll ? "cache-and-network" : PRIMED_FETCH_POLICY,
      errorPolicy: "none",
      pollInterval: poll ? RESOURCE_POLL_INTERVAL_MS : 0,
      skipPollAttempt: skipPollWhenHidden,
    }),
  );

  const environments = useMemo(
    () => mapEnvironments(data?.environments),
    [data],
  );

  // First-load only (w1/m153): a mount over a warm cache still reports loading
  // with data present, and the project card must not swap to its skeleton then.
  return {
    environments,
    loading: !resolved || (loading && data === undefined),
    error,
    stale,
    refetch,
  };
}
