import { useRef } from "react";
import { dataBoundary } from "@/common/apollo/data-boundary";
import { useAuth } from "@/features/auth/auth-provider";
import { openSession } from "@/features/auth/types";
import { useWorkspace } from "@/features/workspaces/workspace-provider";
import { useCapabilities } from "@/features/capabilities/capabilities-provider";
import { accessMessage } from "@/features/capabilities/capability-policy";
import type { MobileSafeActionId } from "./registry";

/** Bind a device confirmation to the identity and access that displayed it. */
export function useActionAccess() {
  const { state } = useAuth();
  const { selected } = useWorkspace();
  const capabilities = useCapabilities();
  const key = JSON.stringify([
    openSession(state)?.sessionId ?? null,
    selected?.id ?? null,
    capabilities.generation,
  ]);
  const latest = useRef({ key, capabilities });
  latest.current = { key, capabilities };
  // Still the identity, workspace and access generation that `binding` named.
  const isBound = (binding: string) =>
    binding === latest.current.key &&
    latest.current.capabilities.generation === dataBoundary.getGeneration();
  return {
    key,
    workspace: selected?.name ?? "",
    isBound,
    /** Why the action is blocked. Null during a re-check: it ends in a moment,
     * and a line that comes and goes would move the buttons. */
    reason: (action: MobileSafeActionId) =>
      capabilities.rechecking
        ? null
        : accessMessage(
            capabilities.state,
            capabilities.offline,
            capabilities.denied("can_operate") ||
              (action === "create-agent-session" &&
                capabilities.denied("can_create")),
          ),
    isCurrent: (binding: string, action: MobileSafeActionId) => {
      const current = latest.current;
      return (
        isBound(binding) &&
        current.capabilities.allows("can_operate") &&
        (action !== "create-agent-session" ||
          current.capabilities.allows("can_create"))
      );
    },
  };
}
