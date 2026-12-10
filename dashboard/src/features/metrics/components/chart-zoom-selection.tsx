import type { DragSelection } from "@/features/metrics/hooks/use-chart-zoom";

/** The dragged span, shaded across the plot's height like uPlot's `u-select`. */
export function ChartZoomSelection({
  selection,
  top,
  bottom,
}: {
  selection: DragSelection | null;
  /** The plot's top and bottom y in the viewBox. */
  top: number;
  bottom: number;
}) {
  if (!selection) return null;
  return (
    <rect
      data-testid="chart-zoom-selection"
      x={Math.min(selection.x0, selection.x1)}
      y={top}
      width={Math.abs(selection.x1 - selection.x0)}
      height={bottom - top}
      fill="var(--foreground)"
      opacity={0.08}
      pointerEvents="none"
    />
  );
}
