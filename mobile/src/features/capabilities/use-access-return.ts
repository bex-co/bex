import { useEffect, useRef } from "react";
import type { HeldAccess } from "./use-held-access";

/**
 * Reads once when a permission this component holds is confirmed again by
 * itself. When the whole screen was held (`inView` false), its own recovery
 * reads instead. `inView`: the screen may ask, as useForegroundPollInterval
 * says.
 */
export function useAccessReturn(
  { open, active }: HeldAccess,
  inView: boolean,
  read: () => Promise<unknown>,
) {
  const readRef = useRef(read);
  readRef.current = read;
  // Unconfirmed at some moment while in view, and not read since.
  const missed = useRef(false);
  useEffect(() => {
    if (!open || !inView) missed.current = false;
    else if (!active) missed.current = true;
    else if (missed.current) {
      missed.current = false;
      void readRef.current().catch(() => undefined);
    }
  }, [open, active, inView]);
}
