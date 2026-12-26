import { useCallback, useState } from "react";
import { toast } from "sonner";
import { useTranslations } from "@/common/hooks/use-translations";
import { outcomeUnknownMessage } from "@/common/lib/graphql-error";
import { useFetchedList } from "@/common/hooks/use-fetched-list";
import type {
  ConnectedAgentView,
  RevokeRequest,
} from "@/features/connected-agents/types";

export interface UseConnectedAgentsResult {
  agents: ConnectedAgentView[];
  loading: boolean;
  error: boolean;
  /** Fires the revoke call; resolves true on success (toasted either way). */
  revoke: (clientId: string, clientName: string) => Promise<boolean>;
  /** The clientId currently being revoked, or null (disables that row's control). */
  revoking: string | null;
  /** Ends every client's access, listed or not (toasted either way). */
  disconnectAll: () => Promise<void>;
  disconnectingAll: boolean;
  refetch: () => void;
}

/** A revoke that was neither refused nor confirmed: it may have gone through. */
class RevokeUnconfirmedError extends Error {}

/** What a failed revoke's toast says: `refused`, unless nobody knows. */
function revokeFailure(err: unknown, refused: string): string {
  return err instanceof RevokeUnconfirmedError
    ? outcomeUnknownMessage()
    : refused;
}

async function postRevoke(body: RevokeRequest) {
  const res = await fetch("/api/connected-agents", {
    method: "POST",
    headers: { "content-type": "application/json" },
    body: JSON.stringify(body),
  });
  if (res.status === 504) throw new RevokeUnconfirmedError();
  if (!res.ok) throw new Error("revoke failed");
}

/**
 * Reads `/api/connected-agents` — the dashboard SSR endpoint over Hydra's admin
 * consent-session API (w4/m18). Not GraphQL: Hydra is a dashboard-only
 * dependency, so this is a plain fetch against the dashboard's own server-fn
 * route, not bex-api. A successful revoke removes the row via `setData`
 * immediately (unlike `useRevokeApiKey`, there's no server-side list to
 * reconcile against — Hydra has just invalidated every one of that client's
 * tokens, so the optimistic filter already matches server truth). After a
 * failed one the list is read again, since it may have ended the access all the
 * same.
 */
export function useConnectedAgents(): UseConnectedAgentsResult {
  const { t } = useTranslations();
  const {
    data: agents,
    loading,
    error,
    setData: setAgents,
    refetch,
  } = useFetchedList<ConnectedAgentView>("/api/connected-agents");
  const [revoking, setRevoking] = useState<string | null>(null);
  const [disconnectingAll, setDisconnectingAll] = useState(false);

  const revoke = useCallback(
    async (clientId: string, clientName: string) => {
      setRevoking(clientId);
      try {
        await postRevoke({ clientId });
        setAgents((prev) => prev.filter((a) => a.clientId !== clientId));
        toast.success(t("connectedAgents.revokeSuccess", { name: clientName }));
        return true;
      } catch (err) {
        toast.error(
          revokeFailure(
            err,
            t("connectedAgents.revokeError", { name: clientName }),
          ),
        );
        refetch();
        return false;
      } finally {
        setRevoking(null);
      }
    },
    [refetch, setAgents, t],
  );

  const disconnectAll = useCallback(async () => {
    setDisconnectingAll(true);
    try {
      await postRevoke({ allClients: true });
      toast.success(t("connectedAgents.disconnectAllSuccess"));
    } catch (err) {
      toast.error(revokeFailure(err, t("connectedAgents.disconnectAllError")));
    } finally {
      // Not setAgents([]): the button also serves a list that is still loading
      // or failed to load.
      refetch();
      setDisconnectingAll(false);
    }
  }, [refetch, t]);

  return {
    agents,
    loading,
    error,
    revoke,
    revoking,
    disconnectAll,
    disconnectingAll,
    refetch,
  };
}
