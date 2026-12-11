import { createContext, useContext } from "react";
import type { ChartEventMarker } from "@/features/metrics/lib/chart-events";

// A single event's badge selects that event in the page's event timeline
// (w37/006), as Render's ServiceMetrics does: the click writes the event to
// the URL (`?event=<timestamp>`), opens the timeline if it is hidden and
// presses the badge, and a second click deselects it
// (docs/render-artifacts/metrics-page.md, "Chart event selection"). Only a
// page that provides a selection gets it: a service's Metrics. A Postgres's
// single badge shows its tooltip and selects nothing until it has a timeline
// to open (w37/014).

export interface ChartEventSelection {
  /** Epoch ms of the selected event; undefined while none is selected. */
  selectedTime: number | undefined;
  /** Selects the marker's event, or deselects it when it is the selected one. */
  onToggle: (marker: ChartEventMarker) => void;
}

export const ChartEventSelectionContext =
  createContext<ChartEventSelection | null>(null);

/** The page's event selection, or null where a badge selects nothing. */
export function useChartEventSelection(): ChartEventSelection | null {
  return useContext(ChartEventSelectionContext);
}
