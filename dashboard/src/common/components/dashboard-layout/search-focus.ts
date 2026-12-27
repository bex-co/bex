import type { KeyboardEvent } from "react";

/** Puts focus back in the search field of the palette `within` is in. */
export function focusSearchField(within: Element) {
  within
    .closest("[cmdk-root]")
    ?.querySelector<HTMLElement>("[cmdk-input]")
    ?.focus();
}

/** cmdk takes these keys from anything inside it: Enter would open the
 *  highlighted result instead of pressing the control that has focus. */
export function keepKeysFromPalette(event: KeyboardEvent) {
  if (["Enter", "Home", "End"].includes(event.key)) event.stopPropagation();
}

/** The link or button of each recent search, in the palette `within` is in. */
export function recentRows(within: Element): HTMLElement[] {
  return [
    ...(within
      .closest("[cmdk-root]")
      ?.querySelectorAll<HTMLElement>("[data-recent-search]") ?? []),
  ];
}

/**
 * Up and Down move focus through the recent searches, wrapping, as on Render:
 * from the search field Down goes to the first and Up to the last.
 */
export function moveThroughRecent(event: KeyboardEvent<HTMLElement>) {
  if (event.key !== "ArrowDown" && event.key !== "ArrowUp") return;
  const rows = recentRows(event.currentTarget);
  if (rows.length === 0) return;
  event.preventDefault();
  const at = rows.findIndex((row) =>
    row.closest("li")?.contains(event.target as Node),
  );
  const next =
    event.key === "ArrowDown" ? at + 1 : at === -1 ? rows.length - 1 : at - 1;
  rows.at(next % rows.length)?.focus();
}

/** The keys of a control among the recent searches. */
export function recentKeys(event: KeyboardEvent<HTMLElement>) {
  keepKeysFromPalette(event);
  moveThroughRecent(event);
}
