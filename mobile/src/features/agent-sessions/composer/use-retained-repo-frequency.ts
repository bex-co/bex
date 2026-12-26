import { useEffect } from "react";
import { useAuth } from "@/features/auth/auth-provider";
import { useCapabilities } from "@/features/capabilities/capabilities-provider";
import { useWorkspace } from "@/features/workspaces/workspace-provider";
import { repoFrequencyKey, retainRepoFrequency } from "./repo-frequency";

/**
 * Repository suggestions last through a switch to another workspace and back.
 * They go with the membership, and with the permission to start a session.
 */
export function useRetainedRepoFrequency(): void {
  const { state: auth } = useAuth();
  const { status, workspaces, selected } = useWorkspace();
  const { denied } = useCapabilities();
  const sessionId = auth.status === "signedIn" ? auth.session.sessionId : null;
  // Until the first answer the list is empty, which says nothing.
  const known = status !== "loading" && status !== "error";
  const deniedId = denied("can_create") ? selected?.id : undefined;
  useEffect(() => {
    if (sessionId === null || !known) return;
    void retainRepoFrequency(
      workspaces
        .filter(({ id }) => id !== deniedId)
        .map(({ id }) => repoFrequencyKey(sessionId, id)),
    ).catch(() => undefined);
  }, [sessionId, known, workspaces, deniedId]);
}
