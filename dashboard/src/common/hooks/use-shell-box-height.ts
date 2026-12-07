import { useLayoutEffect, useState } from "react";
import { unscrolledTop, watchPageLayout } from "@/common/lib/page-layout";

/** Render's minimum for the Shell's terminal, and the Free sample's height. */
export const SHELL_MIN_HEIGHT = 300;
/** The maximized overlay's padding: Render's `p-4`. */
export const SHELL_OVERLAY_PADDING = 16;
/** Render's debounce on the window's `resize` and on a resize observed. */
export const SHELL_RESIZE_DEBOUNCE_MS = 100;
/** Render's room under the terminal in the page: `48 + 48` px (w1/235). */
const SHELL_PAGE_GAP = 96;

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
 * page the box ends 96 px above the window's bottom, as Render's terminal
 * does (w1/235); maximized, 16 px above it. Null until measured (the server
 * render, a test without layout), when the box keeps its CSS estimate. The
 * terminal in the box refits to each new height by itself.
 */
export function useShellBoxHeight<T extends HTMLElement>(size: ShellBoxSize) {
  const [el, ref] = useState<T | null>(null);
  const [height, setHeight] = useState<number | null>(null);
  useLayoutEffect(() => {
    if (!el || size === "sample") return;
    const measure = () => {
      const top = size === "maximized" ? overlayTop(el) : unscrolledTop(el);
      if (!(window.innerHeight > 0) || top <= 0) return;
      const gap = size === "maximized" ? SHELL_OVERLAY_PADDING : SHELL_PAGE_GAP;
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
