import { surfaceOf } from "@/common/lib/dialog-openers";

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
