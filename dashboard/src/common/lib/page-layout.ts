/**
 * Measuring a panel that fills the window from where it sits on a resource
 * page: the logs' panel (`useLogPanelHeight`) and the service Shell's box
 * (`useShellBoxHeight`, w1/m763). A page's content scrolls in its
 * `[data-page-scroll]` element, not in the window.
 */

/** The page's scroller around `el`, if it is on one. */
export function pageScroller(el: Element): Element | null {
  return el.closest("[data-page-scroll]");
}

/**
 * Where `el` sits in the window with its page unscrolled, so a page already
 * scrolled (a phone's docked bar, a short desktop) measures the same.
 */
export function unscrolledTop(el: Element): number {
  return el.getBoundingClientRect().top + (pageScroller(el)?.scrollTop ?? 0);
}

/**
 * Calls `onChange` when the window resizes, and when the page's content (the
 * scroller's first child) changes size: what sits above `el` can settle into
 * more rows after it mounts, as a resource header or a description that
 * wraps anew in another language does. Returns what stops it.
 */
export function watchPageLayout(el: Element, onChange: () => void): () => void {
  window.addEventListener("resize", onChange);
  const content = pageScroller(el)?.firstElementChild;
  const observer =
    content && typeof ResizeObserver !== "undefined"
      ? new ResizeObserver(onChange)
      : null;
  if (content) observer?.observe(content);
  return () => {
    window.removeEventListener("resize", onChange);
    observer?.disconnect();
  };
}
