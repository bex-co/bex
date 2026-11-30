import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { useWorkspace } from "@/features/workspaces/context/hooks";
import {
  getPersistedWorkspaceShape,
  workspaceShape,
} from "@/features/workspaces/lib/selection";
import { inboundIpRulesPlan } from "@/features/workspaces/types";

/**
 * Render's page on inbound IP rules, which Network Access's "Read the docs"
 * opens (w3/155). bex.co/docs has no page on inbound IP rules yet; bex's
 * behavior is that page's (docs/ADR018/identity-workspaces-account.md).
 */
export const INBOUND_IP_RULES_DOCS_URL =
  "https://render.com/docs/inbound-ip-rules";

/**
 * Resolves which card variant the `/network-access` pending frame should draw
 * from what the shell already knows (the workspace list or persisted shape
 * beside the selection cookie, plus capabilities).
 */
export function useNetworkAccessSkeletonState(): {
  belowScale: boolean;
  canManage: boolean;
} {
  const { currentWorkspace, currentWorkspaceId, workspaces } = useWorkspace();
  const capabilities = useCapabilities();
  const shape = currentWorkspace
    ? workspaceShape(currentWorkspace, workspaces)
    : workspaces.length === 0
      ? getPersistedWorkspaceShape(currentWorkspaceId)
      : null;
  return {
    belowScale: shape != null && !inboundIpRulesPlan(shape.plan),
    canManage: capabilities.loading ? true : capabilities.canManage,
  };
}
