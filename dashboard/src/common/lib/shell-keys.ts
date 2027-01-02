import { tabbedTo, tabStops } from "@/common/hooks/use-focus-next";
import { surfaceOf } from "@/common/lib/dialog-openers";
import { TYPING } from "@/common/lib/shortcut-guards";

/**
 * For the `onEscapeKeyDown` of a sheet that holds a `ShellTerminal`: an Escape
 * typed into an open shell is the shell's, as `vi` needs, and keeps the sheet
 * open. Radix hears the key before xterm.js does. Before the shell opens, once
 * it has ended, and anywhere else in the sheet, Escape closes the sheet.
 */
export function leaveEscapeToShell(event: KeyboardEvent): void {
  if (
    event.target instanceof Element &&
    event.target.closest("[data-shell-open]")
  ) {
    event.preventDefault();
  }
}

/**
 * Ctrl+Shift+M, the keyboard's way out of an open shell, which gets every other
 * key. xterm.js sends nothing for it, so no program in the shell misses it.
 * `code` is for a layout with no M, such as a Russian one.
 */
export function leavesShell(event: KeyboardEvent): boolean {
  return (
    event.ctrlKey &&
    event.shiftKey &&
    !event.altKey &&
    !event.metaKey &&
    (event.key.toLowerCase() === "m" || event.code === "KeyM")
  );
}

/** Focuses the first button after a terminal in its sheet, which is Close. */
export function focusAfterShell(terminal: HTMLElement): void {
  const buttons = surfaceOf(terminal)?.querySelectorAll("button") ?? [];
  [...buttons]
    .find(
      (button) =>
        terminal.compareDocumentPosition(button) &
        Node.DOCUMENT_POSITION_FOLLOWING,
    )
    ?.focus();
}

/**
 * Focuses the control that Tab stops at before a terminal. On a service's Shell
 * page that is Maximize, or Minimize once the terminal is over the window.
 */
export function focusBeforeShell(terminal: HTMLElement): void {
  tabStops(document)
    .filter(
      (control) =>
        terminal.compareDocumentPosition(control) &
        Node.DOCUMENT_POSITION_PRECEDING,
    )
    .at(-1)
    ?.focus();
}

/**
 * Whether a shell may take the keyboard as it opens, as Render's does. It can
 * open long after it was asked for, so not from a field, from a control the
 * person has gone to meanwhile, or from a menu or a dialog over the terminal.
 */
export function mayFocusShell(terminal: HTMLElement): boolean {
  const focused = document.activeElement;
  if (!focused || focused.contains(terminal)) return true;
  if (focused === tabbedTo() || focused.matches(TYPING)) return false;
  const surface = surfaceOf(focused);
  // A list still fades out after the choice that asked for the shell.
  return (
    surface === surfaceOf(terminal) || !surface?.matches("[data-state=open]")
  );
}
