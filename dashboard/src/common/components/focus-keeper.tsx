import { useEffect } from "react";
import {
  controlAfter,
  controlInPlace,
  dropAwaited,
  focusLost,
  followPress,
  isFocusAwaited,
  isTabStop,
  type FindControl,
} from "@/common/hooks/use-focus-next";
import { openersOf, surfaceOf } from "@/common/lib/dialog-openers";

/** Time for the press's own code, or a dialog that closes, to move the focus. */
const GRACE_MS = 100;

/** How often to look past the box that says why the button in it is off
 *  (PermissionTooltip): it also stands there while access is checked. */
const BOX_LOOKS = 10;

/** A control, and what to look for once it has gone. */
const placeOf = (control: HTMLElement) => ({
  control,
  surface: surfaceOf(control),
  inPlace: controlInPlace(control),
  after: controlAfter(control),
});

/** Whether a click is the end of the press that chose an option. Radix chooses
 *  as the mouse button comes up, so the list has closed by then, and what the
 *  choice waits for is not an earlier press's (w3-routine/368). */
const endsChoice = (target: EventTarget | null) =>
  target instanceof Element &&
  target.closest("[role=listbox][data-state=closed]") !== null;

/** Follows a pressed control, and what opened the dialog or menu it is in once
 *  that has closed, until the focus is moved elsewhere. Returns the function
 *  that ends it. */
function keepFocusFrom(pressed: HTMLElement): () => void {
  const page = window.location.pathname;
  const places = [pressed, ...openersOf(surfaceOf(pressed))]
    .filter((control) => control.isConnected)
    .map(placeOf);
  const placeNow = () =>
    places.find(({ surface }) => surface?.isConnected ?? true);
  let given: HTMLElement | undefined;
  let named: FindControl | undefined;
  let boxLooks = BOX_LOOKS;
  let timer: number | undefined;

  const look = () => {
    timer = undefined;
    const place = placeNow();
    // Another page starts at its own top.
    if (!place || window.location.pathname !== page) return stop();
    const { control, surface } = place;
    // It is fading out, and what opened it is still behind it.
    if (surface?.matches("[data-state=closed]")) return;
    if (!focusLost(surface) || isFocusAwaited()) return;
    const next = named
      ? (named() ?? place.after())
      : control.isConnected
        ? control
        : (place.inPlace() ?? place.after());
    if (!next) return stop();
    if (!isTabStop(next)) return;
    if (next.querySelector(":disabled") && boxLooks-- > 0) return lookSoon();
    given = next;
    boxLooks = BOX_LOOKS;
    next.focus();
  };
  const lookSoon = () => {
    timer ??= window.setTimeout(look, GRACE_MS);
  };
  const onFocusIn = ({ target }: FocusEvent) => {
    if (target === given || places.some((place) => place.control === target)) {
      return;
    }
    if (!focusLost(placeNow()?.surface ?? null)) stop();
  };
  followPress((next = () => null) => {
    named = next;
    lookSoon();
  });
  const changes = new MutationObserver(lookSoon);
  function stop() {
    followPress(null);
    changes.disconnect();
    window.clearTimeout(timer);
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
 * comes back on has the focus again; one that has gone hands it to what came in
 * its place, or to the control after it. Without it the focus is on no element,
 * and a screen reader is at the top of the page.
 *
 * After a press in a dialog or a menu it does the same for the button that
 * opened it (w3-routine/353). The action has turned that button off, made it
 * anew or taken its row away by the time the dialog gives the focus back.
 *
 * Mounted once, at the root. `useFocusNext` goes first, for a button whose
 * successor is not the control after it, and `focusAfterPress` tells it of a
 * button that stays off.
 */
export function FocusKeeper() {
  useEffect(() => {
    let stop: (() => void) | undefined;
    const onClick = ({ detail, target }: MouseEvent) => {
      stop?.();
      stop = undefined;
      if (!endsChoice(target)) dropAwaited();
      const focused = document.activeElement;
      // A press by keyboard or a screen reader has no click count.
      if (
        detail !== 0 ||
        !(focused instanceof HTMLElement) ||
        !(target instanceof Node)
      ) {
        return;
      }
      // Enter in a text field clicks a button that does not have the focus. In
      // a dialog that closes it too; on a page the form says what comes next.
      const pressed =
        surfaceOf(focused) ??
        (focused.matches("button, [role=button]") ? focused : null);
      if (pressed?.contains(target)) stop = keepFocusFrom(focused);
    };
    document.addEventListener("click", onClick, true);
    return () => {
      document.removeEventListener("click", onClick, true);
      stop?.();
    };
  }, []);
  return null;
}
