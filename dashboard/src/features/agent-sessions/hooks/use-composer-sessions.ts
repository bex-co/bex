import { useMemo } from "react";
import { useQuery } from "@apollo/client/react";
import {
  AgentSessionPresenceDocument,
  AgentSessionsDocument,
} from "@/graphql/definitions";
import { useWorkspace } from "@/features/workspaces/context/hooks";
import { toAgentSessionViews } from "../lib/mapper";
import { agentSessionsVariables } from "./use-agent-sessions";
import { useSidebarSessions } from "./use-sidebar-sessions";

export function useComposerSessions(hasRepos: boolean) {
  const { currentWorkspaceId } = useWorkspace();
  const { sessions, ownerFilter, loading, error } = useSidebarSessions(false);
  const empty = hasRepos && !loading && !error && sessions.length === 0;
  const { data } = useQuery(AgentSessionPresenceDocument, {
    variables: { ownerId: currentWorkspaceId ?? "" },
    skip: !empty || ownerFilter !== "mine" || !currentWorkspaceId,
    fetchPolicy: "network-only",
  });
  const showExamples =
    empty && (ownerFilter === "all" || data?.agentSessions.length === 0);

  return { sessions, showExamples };
}

// Mounted only inside the open picker. Refresh workspace-wide matches once
// per opening, independent of the rail's owner filter and the typed query.
export function useMentionSessions(enabled: boolean) {
  const { currentWorkspaceId } = useWorkspace();
  const { data, loading } = useQuery(AgentSessionsDocument, {
    variables: agentSessionsVariables(currentWorkspaceId),
    skip: !enabled || !currentWorkspaceId,
    fetchPolicy: "cache-and-network",
    errorPolicy: "all",
  });
  const sessions = useMemo(
    () => data && toAgentSessionViews(data.agentSessions),
    [data],
  );
  return { sessions, loading };
}
