import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { useKnownWorkspacePlan } from "@/features/workspaces/hooks/use-known-workspace-plan";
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
  const plan = useKnownWorkspacePlan();
  const capabilities = useCapabilities();
  return {
    belowScale: plan != null && !inboundIpRulesPlan(plan),
    canManage: capabilities.loading ? true : capabilities.canManage,
  };
}
