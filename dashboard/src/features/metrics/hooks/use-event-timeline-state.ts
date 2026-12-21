import {
  useCallback,
  useEffect,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
} from "react";
import {
  createHoveredTimeStore,
  useSelectedEventMarker,
  type ChartEventSelection,
} from "@/features/metrics/hooks/use-chart-event-selection";
import type { ChartEventMarker } from "@/features/metrics/lib/chart-events";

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

/** Positioning classes for the timeline slot beside the charts or as a mobile overlay. */
export function eventTimelineFrameClass(overlay: boolean): string {
  return overlay
    ? "fixed -top-px right-0 z-50 h-[calc(100vh+2px)] w-full max-w-[calc(100%-2.75rem)]"
    : "sticky top-4 self-start";
}

/**
 * Shared selection, link-open, hover-highlight, and responsive-panel wiring
 * for a Metrics page's event timeline (`ServiceMetricsCharts` and
 * `DatastoreMetricsPanel`).
 */
export function useMetricsEventTimeline({
  markers,
  eventParam,
  settled,
  onEventChange,
  timestampOf,
}: {
  markers: readonly ChartEventMarker[] | undefined;
  eventParam: string | undefined;
  settled: boolean;
  onEventChange: (timestamp: string | undefined) => void;
  /** Resolves the URL `?event=` timestamp for a marker (defaults to its event timestamp). */
  timestampOf: (marker: ChartEventMarker) => string | null | undefined;
}) {
  const clearEvent = useCallback(
    () => onEventChange(undefined),
    [onEventChange],
  );
  const selectedMarker = useSelectedEventMarker(
    markers,
    eventParam,
    settled,
    clearEvent,
  );
  const layout = useEventTimelineState(selectedMarker !== undefined);
  const { open, openForLink, openForSelection } = layout;

  // A selection made on the page opens the timeline itself; one a link made
  // opens it as Render's does once the event loads.
  const selectedOnPage = useRef(false);
  const selectedId = selectedMarker?.id;
  useEffect(() => {
    if (selectedId === undefined) return;
    if (selectedOnPage.current) selectedOnPage.current = false;
    else openForLink();
  }, [selectedId, openForLink]);

  const selectTimestamp = useCallback(
    (timestamp: string | null | undefined) => {
      selectedOnPage.current = timestamp != null;
      onEventChange(timestamp ?? undefined);
    },
    [onEventChange],
  );
  const selectMarker = useCallback(
    (marker: ChartEventMarker | undefined) => {
      selectTimestamp(marker ? timestampOf(marker) : undefined);
    },
    [selectTimestamp, timestampOf],
  );

  const [hovered] = useState(createHoveredTimeStore);
  const selection = useMemo<ChartEventSelection>(
    () => ({
      selectedTime: selectedMarker?.time,
      hovered: open && !selectedMarker ? hovered : undefined,
      onToggle: (marker) => {
        if (marker.id === selectedMarker?.id) {
          selectTimestamp(undefined);
          return;
        }
        selectMarker(marker);
        openForSelection();
      },
    }),
    [
      hovered,
      open,
      openForSelection,
      selectMarker,
      selectTimestamp,
      selectedMarker,
    ],
  );

  return {
    ...layout,
    selectedMarker,
    selectMarker,
    selectTimestamp,
    setHoveredTime: hovered.set,
    selection,
  };
}
