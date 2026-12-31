import { memo, useCallback, useMemo, useState } from "react";
import { useStableHandler } from "@/common/hooks/use-stable-handler";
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
import { CHART_FRAME_STYLE } from "@/features/metrics/lib/chart-frame";
import {
  axisTimeTicks,
  useChartBox,
  CHART_PAD as PAD,
  axisLeftPad,
  tickLabelX,
  groupPointsByTime,
  frameTooltipRows,
  type ChartFrame,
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
  // Stable, so a hover re-renders only the bars it enters and leaves.
  const activate = useCallback(
    (frame: number, row?: number, value?: string) => {
      setActivePoint({ frame, row });
      onActiveSeriesChange?.(value);
    },
    [onActiveSeriesChange],
  );
  const deactivate = useCallback(() => {
    setActivePoint(null);
    onActiveSeriesChange?.();
  }, [onActiveSeriesChange]);
  // A caller's filter is often a fresh closure each render; the bars get one
  // that keeps its identity, so a re-render above them redraws no bar.
  const filterSeries = useStableHandler((value: string) =>
    onFilterSeries?.(value),
  );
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

  // Every bar's path, label and time, laid out once per data or size
  // change: a hover then formats nothing and draws no path again.
  const filterable = onFilterSeries !== undefined;
  const bars = useMemo(
    () =>
      layoutBars(frames, {
        maxVal,
        left,
        width: WIDTH,
        height: HEIGHT,
        filterable,
        label: (value, time) =>
          t("metrics.barValueAt", {
            value: formatMetricShort(unit, value),
            time,
          }),
        formatTime: (ms) => formatTimeOfDay(ms, i18n.language),
      }),
    [frames, maxVal, left, WIDTH, HEIGHT, filterable, unit, t, i18n.language],
  );

  if (frames.length === 0) {
    return <EmptyChart />;
  }

  const innerHeight = HEIGHT - PAD.top - PAD.bottom;
  const baseline = PAD.top + innerHeight;

  const active = activePoint ? frames[activePoint.frame] : undefined;
  const activeTime = activePoint ? bars[activePoint.frame]?.time : undefined;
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

        {bars.map((bar, i) => (
          <BarFrame
            key={bar.key}
            bar={bar}
            index={i}
            active={activePoint?.frame === i}
            onActivate={activate}
            onDeactivate={deactivate}
            onFilterSeries={filterable ? filterSeries : undefined}
          />
        ))}

        <ChartZoomSelection
          selection={drag.selection}
          top={PAD.top}
          bottom={baseline}
        />
      </svg>

      {active && (
        <ChartTooltip
          label={activeTime ?? ""}
          rows={frameTooltipRows(active, unit)}
          activeName={activeSegment?.label}
          hint={activeSegment ? t("metrics.chartClickToFilter") : undefined}
        />
      )}
    </div>
  );
}

interface BarSegment {
  d: string;
  color: string;
  /** Set only on a segment a click filters to. */
  filterValue?: string;
  ariaLabel?: string;
}

interface BarLayout {
  key: number;
  /** The frame's time of day, for its label and the tooltip. */
  time: string;
  ariaLabel: string;
  /** Whether its segments are the hit targets (they filter), not the frame. */
  selectable: boolean;
  segments: BarSegment[];
}

function layoutBars(
  frames: ChartFrame[],
  {
    maxVal,
    left,
    width,
    height,
    filterable,
    label,
    formatTime,
  }: {
    maxVal: number;
    left: number;
    width: number;
    height: number;
    filterable: boolean;
    label: (value: number, time: string) => string;
    formatTime: (ms: number) => string;
  },
): BarLayout[] {
  if (frames.length === 0) return [];
  const innerWidth = width - left - PAD.right;
  const innerHeight = height - PAD.top - PAD.bottom;
  const baseline = PAD.top + innerHeight;
  const slot = innerWidth / frames.length;
  const barWidth = Math.max(1, Math.min(MAX_BAR_WIDTH, slot - BAR_GAP));
  return frames.map((frame, i) => {
    const x = left + i * slot + (slot - barWidth) / 2;
    const stackH = maxVal === 0 ? 0 : (frame.total / maxVal) * innerHeight;
    const time = formatTime(frame.time);
    let yCursor = baseline;
    return {
      key: frame.time,
      time,
      ariaLabel: label(frame.total, time),
      selectable:
        filterable &&
        frame.rows.some(
          (row) => row.value > 0 && row.filterValue !== undefined,
        ),
      segments: frame.rows.map((row) => {
        const h = maxVal === 0 ? 0 : (row.value / maxVal) * innerHeight;
        yCursor -= h;
        const isTop = yCursor - (baseline - stackH) < 0.5;
        const filters = filterable && row.filterValue !== undefined && h > 0;
        return {
          d: roundedTopBarPath(x, yCursor, barWidth, h, isTop ? 4 : 0),
          color: row.color,
          ...(filters && {
            filterValue: row.filterValue,
            ariaLabel: `${row.label}: ${label(row.value, time)}`,
          }),
        };
      }),
    };
  });
}

/**
 * One time bucket's bar. Memoized on its layout and whether it is the
 * hovered one, so moving across a dense chart re-renders the two bars the
 * pointer leaves and enters, not the thousands of segments between them.
 */
const BarFrame = memo(function BarFrame({
  bar,
  index,
  active,
  onActivate,
  onDeactivate,
  onFilterSeries,
}: {
  bar: BarLayout;
  index: number;
  active: boolean;
  onActivate: (frame: number, row?: number, value?: string) => void;
  onDeactivate: () => void;
  onFilterSeries?: (value: string) => void;
}) {
  const frameTarget = !bar.selectable;
  const activateFrame = frameTarget ? () => onActivate(index) : undefined;
  return (
    <g
      tabIndex={frameTarget ? 0 : undefined}
      role={frameTarget ? "graphics-symbol" : undefined}
      aria-label={bar.ariaLabel}
      onPointerEnter={activateFrame}
      onFocus={activateFrame}
      onPointerLeave={frameTarget ? onDeactivate : undefined}
      onBlur={frameTarget ? onDeactivate : undefined}
    >
      {bar.segments.map((segment, j) => {
        const value = segment.filterValue;
        const filter =
          onFilterSeries && value !== undefined
            ? () => onFilterSeries(value)
            : undefined;
        return (
          <path
            key={j}
            d={segment.d}
            fill={segment.color}
            opacity={active ? 1 : 0.85}
            {...(filter && {
              role: "button",
              tabIndex: 0,
              className: "cursor-pointer",
              "aria-label": segment.ariaLabel,
              onPointerEnter: () => onActivate(index, j, value),
              onPointerLeave: onDeactivate,
              onFocus: () => onActivate(index, j, value),
              onBlur: onDeactivate,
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
});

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
