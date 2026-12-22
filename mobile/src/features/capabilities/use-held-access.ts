import { useRef } from "react";
import { useCapabilities } from "./capabilities-provider";
import type { CapabilityAction } from "./capability-policy";

/**
 * Two answers for one permission. `active`: confirmed right now, so work may
 * run and data may be read. `open`: it was confirmed while this component was
 * mounted, and nothing has taken it back, so what is on screen may stay.
 */
export function useHeldAccess(action: CapabilityAction): {
  open: boolean;
  active: boolean;
} {
  const { allows, retains, generation } = useCapabilities();
  const active = allows(action);
  const confirmedIn = useRef<number | null>(null);
  if (active) confirmedIn.current = generation;
  const open =
    active || (confirmedIn.current === generation && retains(action));
  if (!open) confirmedIn.current = null;
  return { open, active };
}
