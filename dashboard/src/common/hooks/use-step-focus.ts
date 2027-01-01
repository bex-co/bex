import { useRef } from "react";
import { focusedControl, useFocusNext } from "@/common/hooks/use-focus-next";

/**
 * For a Previous and Next. The one pressed turns off at its end, or both are
 * away while a page loads: the keyboard then goes on to the one that is on
 * (w3-routine/343). Give the first to the element that holds the two, and run
 * what either does in the second.
 */
export function useStepFocus<Holder extends HTMLElement = HTMLDivElement>() {
  const steps = useRef<Holder>(null);
  const focusNext = useFocusNext();
  const step = (go: () => void) => {
    go();
    focusNext(() => {
      const focused = focusedControl();
      if (focused?.matches(":enabled") && steps.current?.contains(focused)) {
        return null;
      }
      return steps.current?.querySelector<HTMLElement>("button:enabled");
    });
  };
  return [steps, step] as const;
}
