import {
  useCallback,
  useEffect,
  useLayoutEffect,
  useRef,
  useState,
} from "react";

// Whether a Metrics page's event timeline shows, and how, as Render's
// DatabaseMetrics decides it (`_t` in `DatabaseMetrics-*.js`, read
// 2026-12-11; w37/m1007): a panel beside the charts that starts open while
// the page is at least 920 pixels wide and closed from 768, and below 768 an
// overlay at the screen's right that starts closed. Once the reader toggles
// it, a resize no longer opens or closes the panel; a page narrowed to the
// overlay forgets that.

/** Render's `small` and `large` breakpoints (`utils-*.js`). */
export const TIMELINE_OVERLAY_BELOW = 768;
export const TIMELINE_OPEN_FROM = 920;

export type EventTimelineState =
  "default-open" | "default-closed" | "mobile-open" | "mobile-closed";

const TOGGLED: Record<EventTimelineState, EventTimelineState> = {
  "default-open": "default-closed",
  "default-closed": "default-open",
  "mobile-open": "mobile-closed",
  "mobile-closed": "mobile-open",
};

export interface EventTimelineLayout {
  /** Measures the element whose width decides: the charts and timeline. */
  measure: (el: HTMLElement | null) => void;
  state: EventTimelineState;
  open: boolean;
  /** Below 768 pixels the timeline is an overlay at the screen's right. */
  overlay: boolean;
  /** The toolbar's toggle; a resize then leaves the panel as it is. */
  toggle: () => void;
  /** A badge's or a row's selection opens a closed timeline, as the toggle. */
  openForSelection: () => void;
  /** A link's selected event opens it, as an overlay on a small screen. */
  openForLink: () => void;
}

export function useEventTimelineState(
  /** Whether an event is selected: an open panel then stays open as an overlay. */
  selected = false,
): EventTimelineLayout {
  // Unmeasured (a server render, a test without layout), it is Render's
  // first state: open beside the charts.
  const [state, setState] = useState<EventTimelineState>("default-open");
  const toggled = useRef(false);
  const [el, measure] = useState<HTMLElement | null>(null);
  const selectedRef = useRef(selected);
  useEffect(() => {
    selectedRef.current = selected;
  }, [selected]);

  useLayoutEffect(() => {
    if (!el) return;
    const fit = (width: number) => {
      if (width <= 0) return;
      if (width >= TIMELINE_OPEN_FROM) {
        if (!toggled.current) setState("default-open");
      } else if (width >= TIMELINE_OVERLAY_BELOW) {
        if (!toggled.current) setState("default-closed");
      } else {
        toggled.current = false;
        setState((s) => (s.startsWith("default") ? "mobile-closed" : s));
      }
    };
    fit(el.getBoundingClientRect().width);
    if (typeof ResizeObserver === "undefined") return;
    const observer = new ResizeObserver((entries) => {
      const width = entries[0]?.contentRect.width;
      if (width !== undefined) fit(width);
    });
    observer.observe(el);
    return () => observer.disconnect();
  }, [el]);

  // A screen crossing 920 pixels moves an open or closed timeline between
  // the panel and the overlay, as Render's media query does.
  useEffect(() => {
    const query = window.matchMedia?.(`(max-width: ${TIMELINE_OPEN_FROM}px)`);
    if (!query) return;
    const onChange = (event: MediaQueryListEvent) =>
      setState((s) => {
        if (event.matches) {
          if (s === "default-open") {
            return selectedRef.current ? "mobile-open" : "mobile-closed";
          }
          return s === "default-closed" ? "mobile-closed" : s;
        }
        if (s === "mobile-open") return "default-open";
        return s === "mobile-closed" ? "default-closed" : s;
      });
    query.addEventListener?.("change", onChange);
    return () => query.removeEventListener?.("change", onChange);
  }, []);

  const toggle = useCallback(() => {
    toggled.current = true;
    setState((s) => TOGGLED[s]);
  }, []);
  const openForSelection = useCallback(() => {
    toggled.current = true;
    setState((s) => (s.endsWith("closed") ? TOGGLED[s] : s));
  }, []);
  // The link's event stays open as the page is first measured.
  const openForLink = useCallback(() => {
    toggled.current = true;
    setState(
      window.innerWidth < TIMELINE_OVERLAY_BELOW
        ? "mobile-open"
        : "default-open",
    );
  }, []);

  return {
    measure,
    state,
    open: state.endsWith("open"),
    overlay: state.startsWith("mobile"),
    toggle,
    openForSelection,
    openForLink,
  };
}
