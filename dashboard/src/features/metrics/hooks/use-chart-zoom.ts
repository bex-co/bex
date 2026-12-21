import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useRef,
  useState,
  type MouseEvent,
  type PointerEvent,
} from "react";
import { zoomRange, type RangeSelection } from "@/features/metrics/lib/range";

// A Metrics chart zooms the page (w37/m925), as Render's do: a mouse drag
// across a chart, or a click on an event cluster's count badge, sets the
// page's range to that window (docs/render-artifacts/metrics-page.md, "Chart
// zoom"). Only a page that provides a zoom gets either: a service's (not a
// cron job's), a static site's, a Postgres's and a Key Value's Metrics, the
// pages whose charts Render's hand `onSelectRange`, and the Recent Metrics
// cards: the Scaling page's zooms its own range (w37/005), and the Disk
// tab's zooms only its chart's view without refetching or touching the URL
// (w37/018), both as Render's do.

/** Sets the page's range to the window [aMs, bMs], in either order. */
export type ChartZoom = (aMs: number, bMs: number) => void;

export const ChartZoomContext = createContext<ChartZoom | null>(null);

/** The zoom a page provides: `onRangeChange` with the window as its custom range. */
export function useZoomToRange(
  onRangeChange: (range: RangeSelection) => void,
): ChartZoom {
  return useCallback(
    (aMs, bMs) => {
      const range = zoomRange(aMs, bMs);
      if (range) onRangeChange(range);
    },
    [onRangeChange],
  );
}

/** The page's zoom, or null where the charts do not zoom. */
export function useChartZoom(): ChartZoom | null {
  return useContext(ChartZoomContext);
}

/** A drag in progress, in the chart's viewBox x. */
export interface DragSelection {
  x0: number;
  x1: number;
}

/**
 * Drag-to-zoom on a chart's SVG: a primary-button mouse drag that starts
 * inside the plot selects the span it crosses, clamped to the plot, and
 * releasing it zooms the page there. A click with no movement selects nothing
 * and reaches the chart as before (Render's uPlot zooms on a selection wider
 * than 0 pixels); a touch never drags, as uPlot binds mouse events only. The
 * click that ends a drag is swallowed, so it neither opens a series' menu nor
 * filters a bar.
 */
export function useDragZoom({
  width,
  minX,
  maxX,
  timeForX,
}: {
  /** The viewBox width the SVG is drawn in. */
  width: number;
  /** The plot's x extent in the viewBox. */
  minX: number;
  maxX: number;
  /** viewBox x → epoch ms; null when the chart has no span to zoom into. */
  timeForX: ((x: number) => number) | null;
}) {
  const zoom = useChartZoom();
  const enabled = zoom != null && timeForX != null;
  const origin = useRef<{ x: number; pointerId: number } | null>(null);
  const dragged = useRef(false);
  const [selection, setSelection] = useState<DragSelection | null>(null);

  // The SVG's box, read once per gesture instead of on every pointer move,
  // whose read after each re-render forces a layout. Read again after the
  // pointer leaves or is released, the page scrolls or resizes, or the
  // chart is re-measured; an unmeasured box (no layout yet) is not kept.
  const box = useRef<DOMRect | null>(null);
  const forgetRect = useCallback(() => {
    box.current = null;
  }, []);
  const rectOf = useCallback((svg: Element) => {
    if (box.current) return box.current;
    const rect = svg.getBoundingClientRect();
    if (rect.width > 0 && rect.height > 0) box.current = rect;
    return rect;
  }, []);
  useEffect(() => {
    window.addEventListener("resize", forgetRect);
    window.addEventListener("scroll", forgetRect, true);
    return () => {
      window.removeEventListener("resize", forgetRect);
      window.removeEventListener("scroll", forgetRect, true);
    };
  }, [forgetRect]);
  useEffect(() => {
    box.current = null;
  }, [width]);

  const xAt = (e: PointerEvent<SVGSVGElement>) => {
    const rect = rectOf(e.currentTarget);
    return rect.width > 0 ? ((e.clientX - rect.left) / rect.width) * width : 0;
  };
  const clamp = (x: number) => Math.min(maxX, Math.max(minX, x));
  const end = () => {
    origin.current = null;
    setSelection(null);
  };

  const onPointerDown = (e: PointerEvent<SVGSVGElement>) => {
    dragged.current = false;
    forgetRect();
    if (!enabled || e.button !== 0 || e.pointerType === "touch") return;
    const x = xAt(e);
    if (x < minX || x > maxX) return;
    origin.current = { x, pointerId: e.pointerId };
  };

  const onPointerMove = (e: PointerEvent<SVGSVGElement>) => {
    const start = origin.current;
    if (!start || start.pointerId !== e.pointerId) return;
    // A release the chart never saw (it happened off a window) ends it.
    if ((e.buttons & 1) === 0) return end();
    const x1 = clamp(xAt(e));
    if (selection ? selection.x1 === x1 : x1 === start.x) return;
    // Captured once it moves, so a plain click keeps its own target.
    if (!selection) e.currentTarget.setPointerCapture?.(e.pointerId);
    setSelection({ x0: start.x, x1 });
  };

  const onPointerUp = (e: PointerEvent<SVGSVGElement>) => {
    const start = origin.current;
    if (!start || start.pointerId !== e.pointerId) return;
    const x1 = clamp(xAt(e));
    end();
    forgetRect();
    if (x1 === start.x || !zoom || !timeForX) return;
    dragged.current = true;
    zoom(timeForX(start.x), timeForX(x1));
  };

  const onClickCapture = (e: MouseEvent<SVGSVGElement>) => {
    if (!dragged.current) return;
    dragged.current = false;
    e.stopPropagation();
    e.preventDefault();
  };

  return {
    enabled,
    selection,
    /** The SVG's box for a pointer event, read once per gesture. */
    rectOf,
    /** The SVG's handlers; inert unless the page zooms (no drag starts). */
    handlers: {
      onPointerDown,
      onPointerMove,
      onPointerUp,
      onPointerLeave: forgetRect,
      onPointerCancel: end,
      onLostPointerCapture: end,
      onClickCapture,
    },
  };
}
