import {
  useCallback,
  useEffect,
  useReducer,
  useRef,
  type RefObject,
} from "react";
import { surfaceOf } from "@/common/lib/dialog-openers";

/** Finds the control to focus: null while it is not on the page yet. */
export type FindControl = () => HTMLElement | null | undefined;

/** The dialog, popover or sheet a control is in. */
export const dialogOf = (control: Element) => control.closest("[role$=dialog]");

/** Safari focuses no button on a click, but the `main`, panel or dialog around
 *  it. This has the button under what got the focus in its place, and `body`
 *  there once the button has been off: in other browsers the focus is then on
 *  `body` (w3-routine/367). */
const clicked = new Map<Element, Element>();
let turnedOff: MutationObserver | undefined;

function noteClick({ type, target }: MouseEvent) {
  if (!(target instanceof Element)) return;
  // A dialog gives the focus back as it closes, so a press in one keeps what
  // got the focus in place of the button that opened it.
  if (!surfaceOf(target)) {
    clicked.clear();
    turnedOff?.disconnect();
  }
  // The browser moves the focus after the mousedown, before the click.
  if (type === "mousedown") return;
  const focused = document.activeElement;
  const control = target.closest(CONTROLS);
  if (!control || control === focused || !focused?.contains(control)) return;
  clicked.set(focused, control);
  turnedOff?.observe(document.body, {
    subtree: true,
    attributeFilter: ["disabled"],
  });
}
if (typeof document !== "undefined") {
  turnedOff = new MutationObserver(() => {
    for (const [standIn, control] of clicked) {
      if (control.matches(":disabled")) clicked.set(standIn, document.body);
    }
  });
  document.addEventListener("mousedown", noteClick, true);
  document.addEventListener("click", noteClick, true);
}

/** The control that has the focus, or the one that was clicked in Safari. */
export function focusedControl(): Element | null {
  const focused = document.activeElement;
  return (focused && clicked.get(focused)) ?? focused;
}

/** The focused control left the page or was turned off. A browser then has the
 *  focus on `body`, at once or by the next frame, and the `dialog` the control
 *  was in takes it on itself. */
export function focusLost(dialog: Element | null): boolean {
  const focused = focusedControl();
  return (
    !focused?.isConnected ||
    focused === document.body ||
    focused === dialog ||
    focused.matches(":disabled")
  );
}

/** Where Tab last took the keyboard, until the next press of a button or a
 *  link: that one says where the person goes on (w3-routine/378). */
let tabStop: EventTarget | null = null;
export const tabbedTo = () => tabStop;
if (typeof document !== "undefined") {
  let tabbing = false;
  const onKeyDown = ({ key }: KeyboardEvent) => {
    tabbing = key === "Tab";
  };
  const onFocusIn = ({ target }: FocusEvent) => {
    if (tabbing) tabStop = target;
  };
  const onClick = () => {
    tabbing = false;
    tabStop = null;
  };
  document.addEventListener("keydown", onKeyDown, true);
  document.addEventListener("focusin", onFocusIn);
  document.addEventListener("click", onClick, true);
}

/** What each hook on the page waits for. */
const awaited = new Set<RefObject<FindControl | null>>();

/** Whether a hook knows what comes next, and has the focus to move. */
export const isFocusAwaited = () => awaited.size > 0;

type FocusAfter = (next?: FindControl) => void;

/** FocusKeeper's, while it follows a press by keyboard. */
let follower: FocusAfter | null = null;
export const followPress = (goOn: FocusAfter | null) => {
  follower = goOn;
};

/**
 * For a button that stays off once its action has gone well, as a Save does
 * with all saved: FocusKeeper would wait for it to come on again. Call this as
 * the action starts, and what it returns once that has gone well, with the
 * control that comes next, or with none for the one after the button. It does
 * nothing after a press by mouse, a later press, or a move of the focus.
 */
export function focusAfterPress(): FocusAfter {
  const pressed = follower;
  return (next) => {
    if (pressed === follower) pressed?.(next);
  };
}

/** Ends every wait. A new press starts from where the keyboard is now, so an
 *  answer to the last one moves nothing. */
export function dropAwaited() {
  for (const next of awaited) next.current = null;
  awaited.clear();
}

/**
 * Keeps the keyboard in a card whose buttons replace each other
 * (w3-routine/327). Edit, Cancel, Save and a row's own button leave the page or
 * turn off once pressed, and the next Tab would start at the top of the page.
 *
 * Call the returned function when the button is pressed, or when its save is
 * answered, with the control that follows it. That control gets the focus once
 * it is on the page and enabled, unless the person has moved the focus
 * elsewhere by then. Nothing else moves the focus: no load and no refresh. The
 * hook looks after each render of its own component, so call it in the one
 * whose state or props turn that control on. It looks once more when that
 * component leaves the page, for a button that goes with its own press.
 *
 * `opening` is for a component that a press put on the page: its first control.
 */
export function useFocusNext(opening?: FindControl) {
  const next = useRef<FindControl | null>(opening ?? null);
  const onPage = useRef(true);
  const [, renderAgain] = useReducer((renders: number) => renders + 1, 0);

  const look = useCallback(() => {
    const control = next.current?.();
    if (!control || control.matches(":disabled")) return;
    next.current = null;
    awaited.delete(next);
    if (focusLost(dialogOf(control))) control.focus();
  }, []);

  // After every render: the control may come with a later one than the press's.
  useEffect(look);
  useEffect(() => {
    onPage.current = true;
    if (next.current) awaited.add(next);
    return () => {
      onPage.current = false;
      look();
      awaited.delete(next);
    };
  }, [look]);

  return useCallback(
    (find: FindControl) => {
      next.current = find;
      if (!onPage.current) return look();
      awaited.add(next);
      renderAgain();
    },
    [look],
  );
}

/** The `data-row-button` of the row now at `index` in `list`, or of the last
 *  row: where the keyboard goes when the row that was there is gone. */
export function rowButton(
  list: HTMLElement | null,
  index: number,
): HTMLElement | undefined {
  const buttons = list?.querySelectorAll<HTMLElement>("[data-row-button]");
  return buttons?.[Math.min(index, buttons.length - 1)];
}

const CONTROLS =
  "a[href], button, input, select, textarea, [tabindex], [contenteditable=true]";

/** Whether an element is drawn. jsdom has no layout, so there everything is. */
export function isDrawn(element: Element): boolean {
  return element.checkVisibility?.({ visibilityProperty: true }) ?? true;
}

/** Whether Tab stops at a control: it is drawn, on, and not behind a dialog. */
export function isTabStop(control: HTMLElement): boolean {
  return (
    control.tabIndex >= 0 &&
    !control.matches(":disabled") &&
    !control.closest("[aria-hidden=true], [inert]") &&
    isDrawn(control)
  );
}

function controlsIn(root: ParentNode): HTMLElement[] {
  return [...root.querySelectorAll<HTMLElement>(CONTROLS)];
}

/** The controls in `root` that Tab stops at, in its order. */
export function tabStops(root: ParentNode): HTMLElement[] {
  return controlsIn(root).filter(isTabStop);
}

/** The first control in `root` that Tab stops at. */
export function firstControl(
  root: ParentNode | null | undefined,
): HTMLElement | undefined {
  return root ? controlsIn(root).find(isTabStop) : undefined;
}

/** Finds where Tab goes from `button`'s place once it has gone or is off: what
 *  follows it on the page, else what came before it. Not a toast, which goes by
 *  itself, and nothing once another page is open, which starts at its own top.
 *  Call it while the button is still there. */
export function controlAfter(button: HTMLElement): FindControl {
  const page = window.location.pathname;
  const controls = controlsIn(document);
  const before = controls.slice(0, controls.indexOf(button)).reverse();
  return () => {
    if (window.location.pathname !== page) return null;
    const previous = before.find(
      (control) => control.isConnected && isTabStop(control),
    );
    const now = controlsIn(document);
    const from = previous ? now.indexOf(previous) + 1 : 0;
    const isNext = (control: HTMLElement) =>
      isTabStop(control) && !control.closest("[data-sonner-toaster]");
    return now.slice(from).find(isNext) ?? previous;
  };
}

/** Finds what came in `button`'s place once it has gone, in the box it was in:
 *  the button made anew, or the one that replaced it. That may be off. Call it
 *  while the button is still there. */
export function controlInPlace(button: HTMLElement): FindControl {
  const box = button.parentElement;
  const controls = box ? controlsIn(box) : [];
  const at = controls.indexOf(button);
  const before = controls.slice(0, at).reverse();
  const after = controls.slice(at + 1);
  return () => {
    if (!box?.isConnected) return null;
    const now = controlsIn(box);
    const isStill = (control: HTMLElement) => box.contains(control);
    const from = now.indexOf(before.find(isStill)!) + 1;
    const next = after.find(isStill);
    const came = now
      .slice(from, next && now.indexOf(next))
      .filter((control) => isDrawn(control));
    return came.find(isTabStop) ?? came[0];
  };
}
