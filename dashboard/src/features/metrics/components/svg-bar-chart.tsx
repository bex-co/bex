import { useMemo, useState } from "react";
import { useTranslations } from "@/common/hooks/use-translations";
import { formatAxisTime, formatTimeOfDay } from "@/common/lib/format";
import {
  axisTickValues,
  formatAxisTickLabels,
  formatMetricShort,
} from "@/features/metrics/lib/format";
import {
  ChartTooltip,
  EmptyChart,
} from "@/features/metrics/components/svg-line-chart";
import {
  CHART_FRAME_STYLE,
  axisTimeTicks,
  useChartBox,
  CHART_PAD as PAD,
  axisLeftPad,
  tickLabelX,
  groupPointsByTime,
  frameTooltipRows,
  type SeriesInput,
} from "@/features/metrics/components/chart-layout";
import {
  AXIS_LABEL_CLASS,
  ChartTimeAxis,
} from "@/features/metrics/components/chart-time-axis";
import {
  ChartEventLines,
  ChartEventStrip,
} from "@/features/metrics/components/chart-event-markers";
import { ChartZoomSelection } from "@/features/metrics/components/chart-zoom-selection";
import { useDragZoom } from "@/features/metrics/hooks/use-chart-zoom";
import {
  clusterMarkers,
  type ChartEventMarker,
} from "@/features/metrics/lib/chart-events";

const MAX_BAR_WIDTH = 24;
const BAR_GAP = 2;

/** One stack segment source of a (possibly grouped) bar chart. */
export type BarSeriesInput = SeriesInput;

interface SvgBarChartProps {
  unit: string;
  /** Segments stack per time bucket (e.g. per status code); one entry = plain bars. */
  series: BarSeriesInput[];
  /** Service events to mark on the chart (vertical line + badge strip). */
  markers?: ChartEventMarker[];
  /**
   * The service the markers' badges link into; without it they link nowhere.
   * Either this or markers draws the badge strip, reserving its lane.
   */
  markersServiceId?: string;
  onFilterSeries?: (value: string) => void;
  onActiveSeriesChange?: (value?: string) => void;
}

/**
 * A bar chart: bars capped at 24px with a 4px rounded top and square baseline,
 * a 2px surface gap between neighbors, hairline gridlines, and a per-bar
 * hover/focus tooltip (the bar itself is the hit target — no crosshair, per
 * dataviz's bar-vs-line interaction split). With multiple series the segments
 * stack per time bucket (Render's grouped Total Requests), sharing one y scale
 * normalized to the tallest stack.
 */
export function SvgBarChart({
  unit,
  series,
  markers,
  markersServiceId,
  onFilterSeries,
  onActiveSeriesChange,
}: SvgBarChartProps) {
  const { t, i18n } = useTranslations();
  const [activePoint, setActivePoint] = useState<{
    frame: number;
    row?: number;
  } | null>(null);
  const activate = (frame: number, row?: number, value?: string) => {
    setActivePoint({ frame, row });
    onActiveSeriesChange?.(value);
  };
  const deactivate = () => {
    setActivePoint(null);
    onActiveSeriesChange?.();
  };
  // The SVG draws in its own measured pixels (see useChartBox).
  const { ref: svgRef, box } = useChartBox<SVGSVGElement>();
  const { width: WIDTH, height: HEIGHT } = box;

  const frames = useMemo(() => groupPointsByTime(series), [series]);
  // The tick labels' widths size the gutter every slot is measured from.
  const { maxVal, yTicks, left } = useMemo(() => {
    const max = Math.max(...frames.map((f) => f.total), 0);
    const ticks = axisTickValues(unit, 0, max);
    // One shared precision per axis so differing ticks never share a label
    // (w4/381); the final strings size the gutter.
    const labels = formatAxisTickLabels(unit, ticks);
    return {
      maxVal: max,
      yTicks: ticks.map((value, i) => ({ value, label: labels[i] })),
      left: axisLeftPad(labels),
    };
  }, [frames, unit]);

  // Bars are slot-positioned by index, so a time's x interpolates a
  // fractional index from the frame times (frames share one query step, so
  // index is linear in time) and lands on that slot's center — for event
  // markers and time ticks alike. tForX is its inverse, for a drag's span; a
  // single bar spans no time.
  const { xForT, tForX } = useMemo(() => {
    if (frames.length === 0) return { xForT: null, tForX: null };
    const innerWidth = WIDTH - left - PAD.right;
    const slot = innerWidth / frames.length;
    const t0 = frames[0].time;
    const tN = frames[frames.length - 1].time;
    const steps = frames.length - 1;
    return {
      xForT: (t: number) =>
        tN === t0
          ? left + innerWidth / 2
          : left + (((t - t0) / (tN - t0)) * steps + 0.5) * slot,
      tForX:
        tN === t0
          ? null
          : (x: number) => t0 + (((x - left) / slot - 0.5) / steps) * (tN - t0),
    };
  }, [frames, left, WIDTH]);
  const drag = useDragZoom({
    width: WIDTH,
    minX: left,
    maxX: WIDTH - PAD.right,
    timeForX: tForX,
  });

  const eventClusters = useMemo(
    () =>
      markers?.length && xForT
        ? clusterMarkers(markers, xForT, left, WIDTH - PAD.right)
        : [],
    [markers, xForT, left, WIDTH],
  );

  // Only once measured: the labels read the browser's timezone. Memoized,
  // so hovering a bar does not re-lay the axis.
  const xTicks = useMemo(() => {
    if (!xForT || !box.measured) return [];
    const t0 = frames[0].time;
    const tN = frames[frames.length - 1].time;
    return axisTimeTicks(t0, tN, xForT, WIDTH, (t, step) =>
      formatAxisTime(t, tN - t0, i18n.language, step),
    );
  }, [xForT, box.measured, frames, WIDTH, i18n.language]);

  if (frames.length === 0) {
    return <EmptyChart />;
  }

  const innerWidth = WIDTH - left - PAD.right;
  const innerHeight = HEIGHT - PAD.top - PAD.bottom;
  const baseline = PAD.top + innerHeight;

  const slot = innerWidth / frames.length;
  const barWidth = Math.max(1, Math.min(MAX_BAR_WIDTH, slot - BAR_GAP));

  const active = activePoint ? frames[activePoint.frame] : undefined;
  const activeRow = activePoint?.row;
  const activeSegment =
    activeRow === undefined ? undefined : active?.rows[activeRow];

  return (
    <div className="relative">
      {(markers || markersServiceId) && (
        <ChartEventStrip
          clusters={eventClusters}
          serviceId={markersServiceId}
          width={WIDTH}
        />
      )}
      <svg
        ref={svgRef}
        viewBox={`0 0 ${WIDTH} ${HEIGHT}`}
        className={drag.enabled ? "block w-full select-none" : "block w-full"}
        style={CHART_FRAME_STYLE}
        role={onFilterSeries ? "group" : "img"}
        aria-label={t("metrics.barChartLabel", { count: frames.length })}
        {...drag.handlers}
      >
        {/* Keyed by position, not value — an all-zero series repeats 0 at every tick. */}
        {yTicks.map((tick, i) => {
          const v = tick.value;
          const y = baseline - (maxVal === 0 ? 0 : (v / maxVal) * innerHeight);
          return (
            <g key={i}>
              <line
                x1={left}
                x2={WIDTH - PAD.right}
                y1={y}
                y2={y}
                stroke="var(--border)"
                strokeWidth={1}
              />
              <text
                x={tickLabelX(left)}
                y={y}
                textAnchor="end"
                dominantBaseline="middle"
                className={AXIS_LABEL_CLASS}
              >
                {tick.label}
              </text>
            </g>
          );
        })}

        <ChartTimeAxis ticks={xTicks} height={HEIGHT} />

        {/* Event markers' vertical lines, under the bars. */}
        {eventClusters.length > 0 && (
          <ChartEventLines clusters={eventClusters} height={HEIGHT} />
        )}

        {frames.map((frame, i) => {
          const x = left + i * slot + (slot - barWidth) / 2;
          const isActive = activePoint?.frame === i;
          const frameSelectable =
            onFilterSeries &&
            frame.rows.some(
              (row) => row.value > 0 && row.filterValue !== undefined,
            );
          const stackH =
            maxVal === 0 ? 0 : (frame.total / maxVal) * innerHeight;
          let yCursor = baseline;
          return (
            <g
              key={frame.time + i}
              tabIndex={frameSelectable ? undefined : 0}
              role={frameSelectable ? undefined : "graphics-symbol"}
              aria-label={t("metrics.barValueAt", {
                value: formatMetricShort(unit, frame.total),
                time: formatTimeOfDay(frame.time, i18n.language),
              })}
              onPointerEnter={frameSelectable ? undefined : () => activate(i)}
              onFocus={frameSelectable ? undefined : () => activate(i)}
              onPointerLeave={frameSelectable ? undefined : deactivate}
              onBlur={frameSelectable ? undefined : deactivate}
            >
              {frame.rows.map((row, j) => {
                const h = maxVal === 0 ? 0 : (row.value / maxVal) * innerHeight;
                yCursor -= h;
                const isTop = yCursor - (baseline - stackH) < 0.5;
                const value = row.filterValue;
                const filter =
                  onFilterSeries && value !== undefined && h > 0
                    ? () => onFilterSeries(value)
                    : undefined;
                return (
                  <path
                    key={j}
                    d={roundedTopBarPath(
                      x,
                      yCursor,
                      barWidth,
                      h,
                      isTop ? 4 : 0,
                    )}
                    fill={row.color}
                    opacity={isActive ? 1 : 0.85}
                    {...(filter && {
                      role: "button",
                      tabIndex: 0,
                      className: "cursor-pointer",
                      "aria-label": `${row.label}: ${t("metrics.barValueAt", {
                        value: formatMetricShort(unit, row.value),
                        time: formatTimeOfDay(frame.time, i18n.language),
                      })}`,
                      onPointerEnter: () => activate(i, j, value),
                      onPointerLeave: deactivate,
                      onFocus: () => activate(i, j, value),
                      onBlur: deactivate,
                      onClick: filter,
                      onKeyDown: (event) => {
                        if (event.key === "Enter" || event.key === " ") {
                          event.preventDefault();
                          filter();
                        }
                      },
                    })}
                  />
                );
              })}
            </g>
          );
        })}

        <ChartZoomSelection
          selection={drag.selection}
          top={PAD.top}
          bottom={baseline}
        />
      </svg>

      {active && (
        <ChartTooltip
          label={formatTimeOfDay(active.time, i18n.language)}
          rows={frameTooltipRows(active, unit)}
          activeName={activeSegment?.label}
          hint={activeSegment ? t("metrics.chartClickToFilter") : undefined}
        />
      )}
    </div>
  );
}

/** A bar path with rounded top corners and a square baseline (data-end vs. baseline). */
function roundedTopBarPath(
  x: number,
  y: number,
  width: number,
  height: number,
  radius: number,
): string {
  const r = Math.min(radius, width / 2, height);
  if (height <= 0 || r <= 0) {
    return `M${x},${y + height} h${width} v${-height} h${-width} Z`;
  }
  return [
    `M${x},${y + height}`,
    `V${y + r}`,
    `Q${x},${y} ${x + r},${y}`,
    `H${x + width - r}`,
    `Q${x + width},${y} ${x + width},${y + r}`,
    `V${y + height}`,
    "Z",
  ].join(" ");
}
