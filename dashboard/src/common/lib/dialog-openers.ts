/** What opens from a control and takes the focus until it closes. Radix gives a
 *  popover and a sheet the role of a dialog, and a Select that of a listbox. */
const SURFACE =
  "[role=menu], [role=listbox], [role=dialog], [role=alertdialog]";

/** The menu, list, dialog, popover or sheet a control is in. */
export const surfaceOf = (control: Element) => control.closest(SURFACE);

/** The focused control, then what opened each surface it is in, innermost
 *  first. */
let path: HTMLElement[] = [];

/** The path to the control that had the focus before each surface took it. */
const openers = new WeakMap<Element, HTMLElement[]>();

/** The button of a menu, which Radix names the menu after. A mouse press opens
 *  the menu without focusing the button, so the path may not have it. */
function menuButton(surface: Element): HTMLElement[] {
  const id = surface.matches("[role=menu]")
    ? surface.getAttribute("aria-labelledby")
    : null;
  const button = id ? document.getElementById(id) : null;
  return button ? [button] : [];
}

function follow({ target }: FocusEvent) {
  if (!(target instanceof HTMLElement) || target === document.body) return;
  const innermost = surfaceOf(target);
  for (
    let surface = innermost;
    surface;
    surface = surface.parentElement?.closest(SURFACE) ?? null
  ) {
    if (!openers.has(surface)) {
      openers.set(surface, [...menuButton(surface), ...path]);
    }
  }
  path = [target, ...((innermost && openers.get(innermost)) ?? [])];
}
if (typeof document !== "undefined") {
  document.addEventListener("focusin", follow);
}

/** What opened `surface`, then what opened the surface that is in, and so on.
 *  Some may have left the page. */
export function openersOf(surface: Element | null): HTMLElement[] {
  return (surface && openers.get(surface)) ?? [];
}

/**
 * Where the focus goes as a dialog closes: the control that opened it, or, once
 * a menu item or another dialog's button is gone, what opened that menu or
 * dialog. Undefined when the action removed them all, so that the page it left
 * keeps the focus where it is.
 *
 * Most dialogs are opened by their caller's state, with no Radix Trigger, and
 * Radix then has nothing to give the focus back to. The opener is known from
 * the first focus inside, so a dialog that its page mounts already open has one
 * too (w6/523). `dialog` is the target of Radix's close-autofocus event.
 */
export function openerOf(dialog: EventTarget | null): HTMLElement | undefined {
  return dialog instanceof Element
    ? openersOf(dialog).find((opener) => opener.isConnected)
    : undefined;
}

/** What a dialog and a sheet do on Radix's close-autofocus event: the focus goes
 *  back to what opened them, unless their caller has prevented the event. */
export function focusOpener(event: Event) {
  if (event.defaultPrevented) return;
  const opener = openerOf(event.target);
  if (!opener) return;
  event.preventDefault();
  opener.focus();
}
