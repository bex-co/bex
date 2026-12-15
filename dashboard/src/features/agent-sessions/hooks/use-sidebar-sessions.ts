import { createWorkspaceLocalStore } from "@/features/onboarding/lib/workspace-local-store";
import { useWorkspace } from "@/features/workspaces/context/hooks";
import { useAgentSessions } from "./use-agent-sessions";

/**
 * Whose sessions the rail lists (w7/m296). Devin's sidebar defaults to "the
 * non-archived sessions that you started"; Everyone widens it to every
 * member's. Remembered per workspace; SSR and hydration render "mine".
 */
type OwnerFilter = "mine" | "all";
const ownerFilterStore = createWorkspaceLocalStore<OwnerFilter>(
  "bex.agentSessions.sidebarOwner",
  "mine",
  (raw) => (raw === "all" ? "all" : "mine"),
);

/** The rail is the only poller. The composer subscribes to the same page. */
export function useSidebarSessions(poll = true) {
  const { currentWorkspaceId } = useWorkspace();
  const ownerFilter = ownerFilterStore.useValue(currentWorkspaceId);
  const { sessions, loading, error } = useAgentSessions({
    limit: 20,
    mine: ownerFilter === "mine",
    poll,
  });
  return {
    sessions,
    loading,
    error,
    ownerFilter,
    setOwnerFilter: (value: OwnerFilter) =>
      ownerFilterStore.write(currentWorkspaceId, value),
  };
}
