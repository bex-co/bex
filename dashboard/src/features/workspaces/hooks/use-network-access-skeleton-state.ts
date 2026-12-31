import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { useKnownWorkspacePlan } from "@/features/workspaces/hooks/use-known-workspace-plan";
import { inboundIpRulesPlan } from "@/features/workspaces/types";

/**
 * bex's page on inbound IP rules, which Network Access's "Read the docs" opens
 * where Render's opens Render's own (w3/155, w3-routine/363).
 */
export const INBOUND_IP_RULES_DOCS_URL =
  "https://bex.co/docs/platform/network-controls#inbound-ip-rules";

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
