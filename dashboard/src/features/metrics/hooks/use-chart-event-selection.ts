import { createContext, useContext, useEffect, useMemo } from "react";
import type { ChartEventMarker } from "@/features/metrics/lib/chart-events";

// A single event's badge selects that event in the page's event timeline
// (w37/006), as Render's ServiceMetrics and DatabaseMetrics do: the click
// writes the event to the URL (`?event=<timestamp>`), opens the timeline if it
// is hidden and presses the badge, and a second click deselects it
// (docs/render-artifacts/metrics-page.md, "Chart event selection"). Only a
// page that provides a selection gets it: a service's Metrics and, since
// w37/m1007, a Postgres's.

export interface ChartEventSelection {
  /** Epoch ms of the selected event; undefined while none is selected. */
  selectedTime: number | undefined;
  /**
   * Epoch ms of the event a timeline row is hovered over (Render's
   * `hoveredEvent`), whose badges the charts then highlight; a Postgres's
   * page sets it (w37/m1007).
   */
  hoveredTime?: number;
  /** Selects the marker's event, or deselects it when it is the selected one. */
  onToggle: (marker: ChartEventMarker) => void;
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
