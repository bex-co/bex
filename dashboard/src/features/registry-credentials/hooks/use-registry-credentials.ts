import { useKeptAnswer } from "@/common/hooks/use-last-answer";
import { useWorkspace } from "@/features/workspaces/context/hooks";
import { useMemo } from "react";
import { useQuery } from "@apollo/client/react";
import {
  RegistryCredentialsDocument,
  RegistryCredentialsWithCreatorsDocument,
  type RegistryCredentialsWithCreatorsQuery,
} from "@/graphql/definitions";
import {
  RESOURCE_POLL_INTERVAL_MS,
  skipPollWhenHidden,
} from "@/common/lib/polling";
import {
  workspaceReadPolicy,
  type PrimedOption,
} from "@/common/lib/fetch-policy";
import type { RegistryCredentialView } from "@/features/registry-credentials/types";
import { isRenderRegistry } from "@/features/registry-credentials/lib/registries";

// A row of either list read; one that does not ask for its creator or its
// last change has neither.
type RawCredential = Omit<
  NonNullable<
    NonNullable<
      RegistryCredentialsWithCreatorsQuery["registryCredentials"]
    >[number]
  >,
  "createdByEmail" | "updatedAt"
> & { createdByEmail?: string | null; updatedAt?: string | null };

/** One GraphQL `RegistryCredential` row (list or detail read) as the view. */
export function toCredentialView(
  c: RawCredential & { id: string },
): RegistryCredentialView {
  return {
    id: c.id,
    name: c.name ?? c.host ?? "",
    registry: isRenderRegistry(c.registry) ? c.registry : null,
    host: c.host ?? "",
    username: c.username ?? "",
    expiresAt: c.expiresAt ?? null,
    status: c.status ?? "active",
    createdByEmail: c.createdByEmail ?? null,
    createdAt: c.createdAt ?? null,
    updatedAt: c.updatedAt ?? null,
  };
}

function toViews(
  raw: readonly (RawCredential | null)[] | null | undefined,
): RegistryCredentialView[] {
  return (raw ?? [])
    .filter((c): c is RawCredential & { id: string } => !!c?.id)
    .map(toCredentialView);
}

export interface UseRegistryCredentialsResult {
  credentials: RegistryCredentialView[];
  loading: boolean;
  error: Error | undefined;
  /** What is shown is older than a refresh that failed (`useKeptAnswer`). */
  stale: boolean;
  refetch: () => Promise<unknown>;
}

/**
 * Reads bex-api's `registryCredentials` — the workspace's stored external
 * image-registry credentials (w2/m14). Secrets are never requested (see the
 * feature's `.graphql` file); the server's read queries have no secret field
 * to return in the first place. `withCreators` asks who added each one
 * (Workspace Settings' Created by column, w1/m756) and when it last changed
 * (its Updated column, w1/222); every other reader leaves both null and costs
 * bex-api no lookup. `primed` on Workspace Settings, whose loader reads the
 * list with its creators (w36/m1149).
 */
export function useRegistryCredentials({
  withCreators = false,
  primed = false,
}: {
  withCreators?: boolean;
} & PrimedOption = {}): UseRegistryCredentialsResult {
  const { currentWorkspaceId } = useWorkspace();
  const resolved = currentWorkspaceId != null;
  const { data, loading, error, stale, refetch } = useKeptAnswer(
    useQuery(
      withCreators
        ? RegistryCredentialsWithCreatorsDocument
        : RegistryCredentialsDocument,
      {
        variables: { ownerId: currentWorkspaceId },
        skip: !resolved,
        ...workspaceReadPolicy(primed),
        errorPolicy: "none",
        pollInterval: RESOURCE_POLL_INTERVAL_MS,
        skipPollAttempt: skipPollWhenHidden,
      },
    ),
  );

  const credentials = useMemo(() => toViews(data?.registryCredentials), [data]);

  return { credentials, loading: !resolved || loading, error, stale, refetch };
}
