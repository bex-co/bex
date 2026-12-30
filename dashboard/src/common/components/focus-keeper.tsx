import { useEffect } from "react";
import {
  controlAfter,
  dialogOf,
  dropAwaited,
  focusLost,
  isFocusAwaited,
  isTabStop,
} from "@/common/hooks/use-focus-next";

/** Time for the press's own code, or a dialog that closes, to move the focus. */
const GRACE_MS = 100;

/** Follows a pressed button until the focus is on another control. Returns the
 *  function that ends it. */
function keepFocusFrom(button: HTMLElement): () => void {
  const following = controlAfter(button);
  const dialog = dialogOf(button);
  let grace: number | undefined;

  const look = () => {
    grace = undefined;
    // A dialog that closed gives the focus back itself.
    if (dialog?.isConnected === false) return stop();
    if (!focusLost(dialog) || isFocusAwaited()) return;
    const next = button.isConnected ? button : following();
    if (next && !isTabStop(next)) return;
    stop();
    next?.focus();
  };
  const onFocusIn = (event: FocusEvent) => {
    if (event.target !== button && !focusLost(dialog)) stop();
  };
  const changes = new MutationObserver(() => {
    grace ??= window.setTimeout(look, GRACE_MS);
  });
  function stop() {
    changes.disconnect();
    window.clearTimeout(grace);
    document.removeEventListener("focusin", onFocusIn);
    document.removeEventListener("pointerdown", stop, true);
  }
  changes.observe(document.body, {
    childList: true,
    subtree: true,
    attributeFilter: ["disabled"],
  });
  document.addEventListener("focusin", onFocusIn);
  document.addEventListener("pointerdown", stop, true);
  return stop;
}

/**
 * Keeps the keyboard on the page when a button pressed by keyboard goes, or is
 * off for a while, and nothing else takes the focus (w3-routine/343): a
 * Dismiss, a removed row, a switch that is off while it saves. A button that
 * comes back on has the focus again; one that has gone hands it to the control
 * after it. Without it the focus is on no element, and a screen reader is at
 * the top of the page.
 *
 * Mounted once, at the root. `useFocusNext` goes first, for a button whose
 * successor is not the control after it or that stays off once pressed.
 */
export function FocusKeeper() {
  useEffect(() => {
    let stop: (() => void) | undefined;
    const onClick = (event: MouseEvent) => {
      stop?.();
      stop = undefined;
      dropAwaited();
      const button = document.activeElement;
      // A press by keyboard or a screen reader has no click count. One in a
      // text field clicks its form's button, which does not have the focus.
      if (
        event.detail === 0 &&
        button instanceof HTMLElement &&
        button.matches("button, [role=button]") &&
        event.target instanceof Node &&
        button.contains(event.target)
      ) {
        stop = keepFocusFrom(button);
      }
    };
    document.addEventListener("click", onClick, true);
    return () => {
      document.removeEventListener("click", onClick, true);
      stop?.();
    };
  }, []);
  return null;
}
