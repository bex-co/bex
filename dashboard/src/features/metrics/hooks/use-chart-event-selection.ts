import {
  createContext,
  useContext,
  useEffect,
  useMemo,
  useSyncExternalStore,
} from "react";
import type { ChartEventMarker } from "@/features/metrics/lib/chart-events";

// A single event's badge selects that event in the page's event timeline
// (w37/006), as Render's ServiceMetrics and DatabaseMetrics do: the click
// writes the event to the URL (`?event=<timestamp>`), opens the timeline if it
// is hidden and presses the badge, and a second click deselects it
// (docs/render-artifacts/metrics-page.md, "Chart event selection"). Only a
// page that provides a selection gets it: a service's Metrics and, since
// w37/m1007, a Postgres's.

/**
 * The epoch ms of the event a timeline row is hovered over (Render's
 * `hoveredEvent`), whose badges the charts then highlight (w37/m1007). A
 * store rather than state (w36/m1150): a hover re-renders the badge strips
 * that read it, not the page and its charts.
 */
export interface HoveredTime {
  get: () => number | undefined;
  subscribe: (onChange: () => void) => () => void;
}

export interface HoveredTimeStore extends HoveredTime {
  set: (time: number | undefined) => void;
}

export function createHoveredTimeStore(): HoveredTimeStore {
  let time: number | undefined;
  const listeners = new Set<() => void>();
  return {
    get: () => time,
    set: (next) => {
      if (next === time) return;
      time = next;
      for (const listener of listeners) listener();
    },
    subscribe: (onChange) => {
      listeners.add(onChange);
      return () => listeners.delete(onChange);
    },
  };
}

export interface ChartEventSelection {
  /** Epoch ms of the selected event; undefined while none is selected. */
  selectedTime: number | undefined;
  /** The hovered event, while the page highlights one. */
  hovered?: HoveredTime;
  /** Selects the marker's event, or deselects it when it is the selected one. */
  onToggle: (marker: ChartEventMarker) => void;
}

const subscribeNothing = () => () => {};
const noTime = () => undefined;

/** The hovered event's epoch ms, re-rendering only the caller as it changes. */
export function useHoveredEventTime(
  selection: ChartEventSelection | null,
): number | undefined {
  const store = selection?.hovered;
  return useSyncExternalStore(
    store?.subscribe ?? subscribeNothing,
    store?.get ?? noTime,
    noTime,
  );
}

export const ChartEventSelectionContext =
  createContext<ChartEventSelection | null>(null);

/** The page's event selection, or null where a badge selects nothing. */
export function useChartEventSelection(): ChartEventSelection | null {
  return useContext(ChartEventSelectionContext);
}

/**
 * The page's selected event: the marker at the URL's `event` timestamp. A
 * timestamp none of the markers has is cleared once every page of the
 * events is in (`settled`), as Render's pages drop it.
 */
export function useSelectedEventMarker(
  markers: readonly ChartEventMarker[] | undefined,
  event: string | undefined,
  settled: boolean,
  clear: () => void,
): ChartEventMarker | undefined {
  const selected = useMemo(() => {
    const time = Date.parse(event ?? "");
    return markers?.find((marker) => marker.time === time);
  }, [markers, event]);
  useEffect(() => {
    if (event !== undefined && settled && !selected) clear();
  }, [event, settled, selected, clear]);
  return selected;
}
