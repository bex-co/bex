import { createWorkspaceLocalStore } from "@/features/onboarding/lib/workspace-local-store";
import { useWorkspace } from "@/features/workspaces/context/hooks";
import { agentSessionsVariables, useAgentSessions } from "./use-agent-sessions";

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

/** The rail's page: its first 20 sessions, the viewer's own unless Everyone. */
const railPage = (ownerFilter: OwnerFilter) => ({
  limit: 20,
  mine: ownerFilter === "mine",
});

/**
 * The variables of the rail's read for `/agents`' loader to warm (w36/m1149):
 * the filter remembered for the workspace in the browser, and "mine" on the
 * server, which is what SSR and hydration render.
 */
export function sidebarSessionsVariables(workspaceId: string) {
  return agentSessionsVariables(
    workspaceId,
    railPage(ownerFilterStore.read(workspaceId)),
  );
}

/** The rail is the only poller. The composer subscribes to the same page. */
export function useSidebarSessions(poll = true) {
  const { currentWorkspaceId } = useWorkspace();
  const ownerFilter = ownerFilterStore.useValue(currentWorkspaceId);
  const { sessions, loading, error } = useAgentSessions({
    ...railPage(ownerFilter),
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
