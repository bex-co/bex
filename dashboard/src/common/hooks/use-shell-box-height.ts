import { useLayoutEffect, useState } from "react";
import { unscrolledTop, watchPageLayout } from "@/common/lib/page-layout";

/** Render's minimum for the Shell's terminal, and the Free sample's height. */
export const SHELL_MIN_HEIGHT = 300;
/** The maximized overlay's padding: Render's `p-4`. */
export const SHELL_OVERLAY_PADDING = 16;
/** Render's debounce on the window's `resize` and on a resize observed. */
export const SHELL_RESIZE_DEBOUNCE_MS = 100;
// The page's bottom padding (`p-4 sm:p-6`): 16 px below 640 px, else 24.
const PAGE_PADDING_SM = 24;
const PAGE_PADDING_PHONE = 16;
const SM_MEDIA = "(min-width: 40rem)";

/**
 * Where the Shell's box sits (w1/m763): in the page, maximized over the
 * whole window, or the Free sample's fixed 300 px (w1/m693).
 */
export type ShellBoxSize = "page" | "maximized" | "sample";

/**
 * Render's terminal height (`useSSHAddress`, docs/render-artifacts/
 * shell-page.md § Size and Maximize): the room from the box's top to the
 * window's bottom, less `gap`, never under 300 px.
 */
export function shellBoxHeight({
  top,
  windowHeight,
  gap,
}: {
  top: number;
  windowHeight: number;
  gap: number;
}): number {
  return Math.max(SHELL_MIN_HEIGHT, Math.round(windowHeight - top - gap));
}

/**
 * What sits under the box in the page: the rest of its card (the SSH line
 * and the card's padding, `data-shell-card`), then the page's bottom
 * padding. The card is not sliced at the fold; what follows it starts there.
 */
function pageGap(el: HTMLElement): number {
  const card = el.closest("[data-shell-card]");
  const tail = card
    ? card.getBoundingClientRect().bottom - el.getBoundingClientRect().bottom
    : 0;
  const padding =
    window.matchMedia?.(SM_MEDIA)?.matches === false
      ? PAGE_PADDING_PHONE
      : PAGE_PADDING_SM;
  return tail + padding;
}

/** The box's top in the maximized overlay, however far it is scrolled. */
function overlayTop(el: HTMLElement): number {
  return (
    el.getBoundingClientRect().top +
    (el.closest("[data-shell-overlay]")?.scrollTop ?? 0)
  );
}

/**
 * The Shell box's height once mounted, by Render's rule: measured before the
 * first paint, then again 100 ms after the window resizes or the page's
 * content does (a description wrapping anew, a header above settling). In the
 * page the box ends where its card leaves the page's padding at the window's
 * bottom; maximized, 16 px above it. Null until measured (the server render,
 * a test without layout), when the box keeps its CSS estimate. The terminal
 * in the box refits to each new height by itself.
 */
export function useShellBoxHeight<T extends HTMLElement>(size: ShellBoxSize) {
  const [el, ref] = useState<T | null>(null);
  const [height, setHeight] = useState<number | null>(null);
  useLayoutEffect(() => {
    if (!el || size === "sample") return;
    const measure = () => {
      const top = size === "maximized" ? overlayTop(el) : unscrolledTop(el);
      if (!(window.innerHeight > 0) || top <= 0) return;
      const gap = size === "maximized" ? SHELL_OVERLAY_PADDING : pageGap(el);
      setHeight(shellBoxHeight({ top, windowHeight: window.innerHeight, gap }));
    };
    // A box that moves into or out of the overlay is measured at once, so a
    // toggle never draws the other place's height.
    measure();
    let timer: ReturnType<typeof setTimeout> | undefined;
    const later = () => {
      clearTimeout(timer);
      timer = setTimeout(measure, SHELL_RESIZE_DEBOUNCE_MS);
    };
    const unwatch = watchPageLayout(el, later);
    return () => {
      clearTimeout(timer);
      unwatch();
    };
  }, [el, size]);
  return { ref, height: size === "sample" ? null : height };
}
