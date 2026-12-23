import { useWorkspace } from "@/features/workspaces/context/hooks";
import { useQuery } from "@apollo/client/react";
import { useKeptAnswer } from "@/common/hooks/use-last-answer";
import { RegistryCredentialDocument } from "@/graphql/definitions";
import {
  RESOURCE_POLL_INTERVAL_MS,
  skipPollWhenHidden,
} from "@/common/lib/polling";
import type { RegistryCredentialView } from "@/features/registry-credentials/types";
import { toCredentialView } from "@/features/registry-credentials/hooks/use-registry-credentials";

export interface UseRegistryCredentialResult {
  credential: RegistryCredentialView | null;
  loading: boolean;
  error: boolean;
}

/**
 * A single credential's detail via the dedicated `registryCredential(id)` read
 * (w5/m60) — the edit dialog's readback source. Mount it only when the detail is
 * actually needed (the edit dialog mounts it on open); the secret is never part
 * of the read (structurally absent), so a prefill can only ever carry
 * name/registry/host/username/expiry, never the stored token.
 */
export function useRegistryCredential(id: string): UseRegistryCredentialResult {
  const { currentWorkspaceId } = useWorkspace();
  const resolved = currentWorkspaceId != null;
  const { data, loading, error } = useKeptAnswer(
    useQuery(RegistryCredentialDocument, {
      variables: { id, ownerId: currentWorkspaceId },
      skip: !resolved,
      fetchPolicy: "cache-and-network",
      pollInterval: RESOURCE_POLL_INTERVAL_MS,
      skipPollAttempt: skipPollWhenHidden,
    }),
  );
  const raw = data?.registryCredential;
  const credential: RegistryCredentialView | null =
    raw && raw.id ? toCredentialView({ ...raw, id: raw.id }) : null;
  return { credential, loading: !resolved || loading, error: !!error };
}
