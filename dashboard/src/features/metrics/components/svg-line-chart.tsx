import { memo, useCallback, useContext, useId, useMemo, useState } from "react";
import { Clock, Maximize2, Minimize2 } from "lucide-react";
import { Button } from "@/common/components/ui/button";
import { cn } from "@/common/lib/utils/utils";
import { useTranslations } from "@/common/hooks/use-translations";
import { formatAxisTime, formatTimeOfDay } from "@/common/lib/format";
import {
  axisTickValues,
  formatAxisTickLabels,
} from "@/features/metrics/lib/format";
import { CHART_FRAME_STYLE } from "@/features/metrics/lib/chart-frame";
import {
  ChartEmptyContext,
  axisLeftPad,
  axisTimeTicks,
  chartFrameStyle,
  useChartBox,
  tickLabelX,
  CHART_PAD as PAD,
  groupPointsByTime,
  frameTooltipRows,
  type SeriesInput,
  type ChartFrame,
  type TimeTick,
  useEventLane,
} from "@/features/metrics/components/chart-layout";
import {
  AXIS_LABEL_CLASS,
  ChartTimeAxis,
} from "@/features/metrics/components/chart-time-axis";
import {
  ChartEventLines,
  ChartEventStrip,
  EventLaneSlot,
} from "@/features/metrics/components/chart-event-markers";
import {
  ChartInstanceMenu,
  type ChartInstanceActions,
} from "@/features/metrics/components/chart-instance-menu";
import { ChartZoomSelection } from "@/features/metrics/components/chart-zoom-selection";
import { useDragZoom } from "@/features/metrics/hooks/use-chart-zoom";
import {
  clusterMarkers,
  type ChartEventMarker,
  type MarkerCluster,
} from "@/features/metrics/lib/chart-events";

/** One line of a (possibly multi-series) chart — e.g. one App instance. */
export type LineSeriesInput = SeriesInput & { dashed?: boolean };

interface SvgLineChartProps {
  unit: string;
  /** One line per entry (e.g. one per instance); one entry = a plain chart. */
  series: LineSeriesInput[];
  emptyMessage?: string;
  /** Dashed horizontal reference (e.g. a resource limit), drawn when within ~2x the data max. */
  referenceValue?: number;
  /** Service events to mark on the chart (vertical line + badge strip). */
  markers?: ChartEventMarker[];
  /**
   * The service the markers' badges link into; without it they link nowhere.
   * Either this or markers draws the badge strip, reserving its lane.
   */
  markersServiceId?: string;
  /** Per-instance chart actions (w4/717: Render's click-a-series action card). */
  instanceActions?: ChartInstanceActions;
  /**
   * The selected range, [start, end] in ms, for x to span. The data's own
   * span still widens it, so an hourly sample stamped before the range's
   * start stays on the plot. Without it, or for a bound that is not a finite
   * number, x spans the data alone.
   */
  domain?: readonly [start: number, end: number];
  /**
   * An exact x-axis viewport, [start, end] in ms (with end > start), that
   * zooms the chart's own view without refetching (the Disk tab's Recent
   * Metrics chart, w37/018 — Render's uPlot `drag.setScale`). Unlike `domain`,
   * samples outside the span do not widen x and are clipped at the plot edges.
   */
  viewDomain?: readonly [start: number, end: number];
  /** Double-clicking the plot (e.g. resetting a view-only zoom, as uPlot does). */
  onDoubleClick?: () => void;
}

/** A lone sample's dot: about the 2px line's weight, under the 4px hover dot. */
const LONE_POINT_RADIUS = 3;

interface OpenInstanceMenu {
  instanceId: string;
  color: string;
  xPercent: number;
  yPx: number;
  flipLeft: boolean;
}

/**
 * A time-series line chart: 2px lines, hairline gridlines, and a crosshair+
 * tooltip that tracks the pointer (or ArrowLeft/ArrowRight when focused) and
 * snaps to the nearest sample time. Accepts one or many series; x is mapped by
 * timestamp (not index) so series that start late — a pod created mid-range —
 * still align. The area wash only draws for a single series (stacked washes
 * turn to mud). A series of one sample, which no line can stroke, draws as a
 * dot (w3-routine/237).
 */
export function SvgLineChart({
  unit,
  series,
  emptyMessage,
  referenceValue,
  markers,
  markersServiceId,
  instanceActions,
  domain,
  viewDomain,
  onDoubleClick,
}: SvgLineChartProps) {
  const { t, i18n } = useTranslations();
  const plotClipId = useId();
  const [activeFrame, setActiveFrame] = useState<number | null>(null);
  const [activeSeries, setActiveSeries] = useState<string | null>(null);
  const [openMenu, setOpenMenu] = useState<OpenInstanceMenu | null>(null);
  // The SVG draws in its own measured pixels (see useChartBox).
  const { ref: svgRef, box } = useChartBox<SVGSVGElement>();
  const { width: WIDTH, height: HEIGHT } = box;

  // Keyed by the bounds, not the tuple, so a caller's fresh array each
  // render does not re-lay the chart.
  const [domainStart, domainEnd] = domain ?? [];
  const [viewStart, viewEnd] = viewDomain ?? [];
  const geo = useMemo(
    () =>
      buildGeometry(
        series,
        referenceValue,
        unit,
        WIDTH,
        HEIGHT,
        domainStart,
        domainEnd,
        viewStart,
        viewEnd,
      ),
    [
      series,
      referenceValue,
      unit,
      WIDTH,
      HEIGHT,
      domainStart,
      domainEnd,
      viewStart,
      viewEnd,
    ],
  );

  const eventClusters = useMemo(
    () =>
      geo && markers?.length
        ? clusterMarkers(markers, geo.xForT, geo.left, WIDTH - PAD.right)
        : [],
    [geo, markers, WIDTH],
  );

  // The time axis only once measured: its labels read the browser's
  // timezone, so the server render must not carry them. Memoized, so the
  // crosshair's re-renders do not re-lay the axis.
  const xTicks = useMemo(
    () =>
      geo && box.measured
        ? axisTimeTicks(geo.minT, geo.maxT, geo.xForT, WIDTH, (t, step) =>
            formatAxisTime(t, geo.maxT - geo.minT, i18n.language, step),
          )
        : [],
    [geo, box.measured, WIDTH, i18n.language],
  );

  const closeMenu = useCallback(() => setOpenMenu(null), []);
  const drag = useDragZoom({
    width: WIDTH,
    minX: geo?.left ?? 0,
    maxX: WIDTH - PAD.right,
    timeForX: geo?.tForX ?? null,
  });

  if (!geo) {
    return <EmptyChart message={emptyMessage} />;
  }

  const { frames, xForT, yFor } = geo;

  function nearestPointForPointer(
    clientX: number,
    clientY: number,
    svg: SVGSVGElement,
  ): { frameIndex: number; rowIndex: number } {
    const rect = drag.rectOf(svg);
    const hasRect = rect.width > 0 && rect.height > 0;
    const relX = hasRect ? ((clientX - rect.left) / rect.width) * WIDTH : 0;
    const relY = hasRect ? ((clientY - rect.top) / rect.height) * HEIGHT : 0;
    let bestFrame = 0;
    if (hasRect) {
      let bestDist = Infinity;
      frames.forEach((f, i) => {
        const d = Math.abs(xForT(f.time) - relX);
        if (d < bestDist) {
          bestDist = d;
          bestFrame = i;
        }
      });
    }
    const frame = frames[bestFrame];
    let bestRow = 0;
    if (hasRect && frame.rows.length > 1) {
      let bestYDist = Infinity;
      frame.rows.forEach((row, i) => {
        const d = Math.abs(yFor(row.value) - relY);
        if (d < bestYDist) {
          bestYDist = d;
          bestRow = i;
        }
      });
    }
    return { frameIndex: bestFrame, rowIndex: bestRow };
  }

  function openMenuForRow(
    frame: ChartFrame,
    row: ChartFrame["rows"][number] | undefined,
  ) {
    if (!instanceActions || !row?.label) return;
    const x = xForT(frame.time);
    const y = yFor(row.value);
    const xPercent = WIDTH > 0 ? (x / WIDTH) * 100 : 0;
    setOpenMenu({
      instanceId: row.label,
      color: row.color,
      xPercent,
      yPx: Math.min(HEIGHT - 16, Math.max(4, y + 8)),
      flipLeft: x > WIDTH / 2,
    });
  }

  const active = activeFrame != null ? frames[activeFrame] : null;
  const visibleMenu =
    openMenu && series.some((s) => s.label === openMenu.instanceId)
      ? openMenu
      : null;
  const activeLabeledRow =
    active && instanceActions
      ? (active.rows.find((r) => r.label === activeSeries) ??
        active.rows.find((r) => Boolean(r.label)))
      : undefined;
  const hasInstanceSeries = Boolean(
    instanceActions &&
    series.some((s) => Boolean(s.label) && s.points.length > 0),
  );
  const tooltipHint =
    activeLabeledRow?.label && instanceActions
      ? t("metrics.viewActionsFor", {
          instance:
            instanceActions.formatLabel?.(activeLabeledRow.label) ??
            activeLabeledRow.label,
        })
      : undefined;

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
        className={cn(
          "block w-full",
          hasInstanceSeries && "cursor-pointer",
          drag.enabled && "select-none",
        )}
        style={CHART_FRAME_STYLE}
        role="img"
        aria-label={t("metrics.lineChartLabel", { count: frames.length })}
        tabIndex={0}
        {...drag.handlers}
        onDoubleClick={
          onDoubleClick
            ? () => {
                setActiveFrame(null);
                setActiveSeries(null);
                onDoubleClick();
              }
            : undefined
        }
        onPointerMove={(e) => {
          drag.handlers.onPointerMove(e);
          if (visibleMenu || frames.length === 0) return;
          const { frameIndex, rowIndex } = nearestPointForPointer(
            e.clientX,
            e.clientY,
            e.currentTarget,
          );
          setActiveFrame(frameIndex);
          setActiveSeries(frames[frameIndex]?.rows[rowIndex]?.label ?? null);
        }}
        onPointerLeave={() => {
          drag.handlers.onPointerLeave();
          if (visibleMenu) return;
          setActiveFrame(null);
          setActiveSeries(null);
        }}
        onClick={
          hasInstanceSeries
            ? (e) => {
                if (frames.length === 0) return;
                const useExisting =
                  e.clientX === 0 && e.clientY === 0 && active != null;
                if (useExisting) {
                  openMenuForRow(active, activeLabeledRow);
                  return;
                }
                const { frameIndex, rowIndex } = nearestPointForPointer(
                  e.clientX,
                  e.clientY,
                  e.currentTarget,
                );
                const frame = frames[frameIndex];
                if (!frame) return;
                const row =
                  frame.rows[rowIndex] ??
                  frame.rows.find((r) => Boolean(r.label));
                setActiveFrame(frameIndex);
                setActiveSeries(row?.label ?? null);
                openMenuForRow(frame, row);
              }
            : undefined
        }
        onKeyDown={(e) => {
          if (e.key === "ArrowRight") {
            if (frames.length === 0) return;
            const next = Math.min(frames.length - 1, (activeFrame ?? -1) + 1);
            setActiveFrame(next);
            const rows = frames[next]?.rows ?? [];
            if (!rows.some((r) => r.label === activeSeries)) {
              setActiveSeries(
                rows.find((r) => Boolean(r.label))?.label ?? null,
              );
            }
          } else if (e.key === "ArrowLeft") {
            if (frames.length === 0) return;
            const next = Math.max(0, (activeFrame ?? frames.length) - 1);
            setActiveFrame(next);
            const rows = frames[next]?.rows ?? [];
            if (!rows.some((r) => r.label === activeSeries)) {
              setActiveSeries(
                rows.find((r) => Boolean(r.label))?.label ?? null,
              );
            }
          } else if (
            hasInstanceSeries &&
            active &&
            (e.key === "ArrowDown" || e.key === "ArrowUp")
          ) {
            const labeled = active.rows
              .map((r) => r.label)
              .filter((l): l is string => Boolean(l));
            if (labeled.length > 1) {
              e.preventDefault();
              const cur = labeled.indexOf(activeLabeledRow?.label ?? "");
              const delta = e.key === "ArrowDown" ? 1 : -1;
              const next = (cur + delta + labeled.length) % labeled.length;
              setActiveSeries(labeled[next]);
            }
          } else if (
            hasInstanceSeries &&
            (e.key === "Enter" || e.key === " ")
          ) {
            const frame = active ?? frames[frames.length - 1];
            if (!frame) return;
            const row =
              (active ? activeLabeledRow : undefined) ??
              frame.rows.find((r) => Boolean(r.label));
            if (row?.label) {
              e.preventDefault();
              setActiveFrame(activeFrame ?? frames.length - 1);
              setActiveSeries(row.label);
              openMenuForRow(frame, row);
            }
          } else if (e.key === "Escape") {
            if (visibleMenu) {
              setOpenMenu(null);
            } else {
              setActiveFrame(null);
              setActiveSeries(null);
            }
          }
        }}
      >
        <LineChartLayers
          geo={geo}
          width={WIDTH}
          height={HEIGHT}
          xTicks={xTicks}
          eventClusters={eventClusters}
          clipId={plotClipId}
        />

        {/* Crosshair + active markers, one per series with a sample here. */}
        {active && (
          <g>
            <line
              x1={xForT(active.time)}
              x2={xForT(active.time)}
              y1={PAD.top}
              y2={HEIGHT - PAD.bottom}
              stroke="var(--border)"
              strokeWidth={1}
            />
            {active.rows.map((row, i) => (
              <circle
                key={i}
                cx={xForT(active.time)}
                cy={yFor(row.value)}
                r={
                  activeLabeledRow?.label &&
                  row.label === activeLabeledRow.label
                    ? 5
                    : 4
                }
                fill={row.color}
                stroke="var(--background)"
                strokeWidth={2}
              />
            ))}
          </g>
        )}

        <ChartZoomSelection
          selection={drag.selection}
          top={PAD.top}
          bottom={HEIGHT - PAD.bottom}
        />
      </svg>

      {visibleMenu && instanceActions ? (
        <ChartInstanceMenu
          instanceId={visibleMenu.instanceId}
          color={visibleMenu.color}
          xPercent={visibleMenu.xPercent}
          yPx={visibleMenu.yPx}
          flipLeft={visibleMenu.flipLeft}
          actions={instanceActions}
          onClose={closeMenu}
        />
      ) : active ? (
        <ChartTooltip
          label={formatTimeOfDay(active.time, i18n.language)}
          rows={frameTooltipRows(active, unit)}
          activeName={activeLabeledRow?.label}
          hint={tooltipHint}
        />
      ) : null}
    </div>
  );
}

/**
 * A line chart's layers that hold still while the pointer moves: gridlines,
 * the time axis, the reference and event lines, and the series. Memoized on
 * the chart's geometry, so hovering redraws only the crosshair, its dots and
 * the tooltip.
 */
const LineChartLayers = memo(function LineChartLayers({
  geo,
  width: WIDTH,
  height: HEIGHT,
  xTicks,
  eventClusters,
  clipId: plotClipId,
}: {
  geo: LineGeometry;
  width: number;
  height: number;
  xTicks: TimeTick[];
  eventClusters: MarkerCluster[];
  clipId: string;
}) {
  const { yTicks, paths, referenceY, left, clipped } = geo;
  return (
    <>
      {/* Gridlines: hairline, recessive, one step off the surface. Keyed by
          position, not value — a flat series (all zero) repeats the same
          value across every tick. */}
      {yTicks.map((t, i) => (
        <g key={i}>
          <line
            x1={left}
            x2={WIDTH - PAD.right}
            y1={t.y}
            y2={t.y}
            stroke="var(--border)"
            strokeWidth={1}
          />
          <text
            x={tickLabelX(left)}
            y={t.y}
            textAnchor="end"
            dominantBaseline="middle"
            className={AXIS_LABEL_CLASS}
          >
            {t.label}
          </text>
        </g>
      ))}

      <ChartTimeAxis ticks={xTicks} height={HEIGHT} />

      {/* Reference (e.g. limit): dashed, recessive, above gridlines. */}
      {referenceY != null && (
        <line
          x1={left}
          x2={WIDTH - PAD.right}
          y1={referenceY}
          y2={referenceY}
          stroke="var(--muted-foreground)"
          strokeWidth={1}
          strokeDasharray="4 3"
        />
      )}

      {/* Event markers' vertical lines, under the data like the reference. */}
      {eventClusters.length > 0 && (
        <ChartEventLines clusters={eventClusters} height={HEIGHT} />
      )}

      {clipped && (
        <defs>
          <clipPath id={plotClipId}>
            <rect
              x={left}
              y={0}
              width={Math.max(0, WIDTH - left - PAD.right)}
              height={HEIGHT}
            />
          </clipPath>
        </defs>
      )}

      {/* Area wash (~10% opacity, single series only) then the 2px lines;
          a lone sample, which no line strokes, as a dot. */}
      <g clipPath={clipped ? `url(#${plotClipId})` : undefined}>
        {paths.map((p, i) =>
          p.dot ? (
            <circle
              key={i}
              cx={p.dot.x}
              cy={p.dot.y}
              r={LONE_POINT_RADIUS}
              fill={p.color}
            />
          ) : (
            <g key={i}>
              {p.areaPath && (
                <path
                  d={p.areaPath}
                  fill={p.color}
                  opacity={0.1}
                  stroke="none"
                />
              )}
              <path
                d={p.linePath}
                fill="none"
                stroke={p.color}
                strokeWidth={2}
                strokeDasharray={p.dashed ? "4 3" : undefined}
                strokeLinejoin="round"
                strokeLinecap="round"
              />
            </g>
          ),
        )}
      </g>
    </>
  );
});

export interface TooltipRow {
  color: string;
  value: string;
  /** Series name; omitted on single-series charts. */
  name?: string;
}

export function ChartTooltip({
  label,
  rows,
  activeName,
  hint,
}: {
  label: string;
  rows: TooltipRow[];
  /** Highlighted series when hovering a multi-series interactive chart. */
  activeName?: string;
  /** Render's footer hint ("View actions for <instance>"). */
  hint?: string;
}) {
  return (
    <div className="pointer-events-none absolute top-1 right-1 rounded-md border bg-popover px-2 py-1 text-xs shadow-sm">
      {rows.map((row, i) => {
        const dimmed =
          rows.length > 1 &&
          activeName != null &&
          row.name != null &&
          row.name !== activeName;
        return (
          <div
            key={i}
            className={
              dimmed
                ? "flex items-center gap-1.5 opacity-60"
                : "flex items-center gap-1.5"
            }
          >
            <span
              className="inline-block h-0.5 w-3 rounded-full"
              style={{ backgroundColor: row.color }}
            />
            {row.name && (
              <span className="max-w-40 truncate text-muted-foreground">
                {row.name}
              </span>
            )}
            <span className="font-semibold text-popover-foreground">
              {row.value}
            </span>
          </div>
        );
      })}
      <div className="text-muted-foreground">{label}</div>
      {hint ? (
        <div className="mt-0.5 border-t pt-0.5 text-muted-foreground">
          {hint}
        </div>
      ) : null}
    </div>
  );
}

export function EmptyChart({
  height,
  message,
}: {
  /** Overrides the chart's responsive ratio with a fixed height. */
  height?: number;
  /**
   * Defaults to the page's ChartEmptyContext, else the localized "no data in
   * range" copy.
   */
  message?: string;
}) {
  const { t } = useTranslations();
  const lane = useEventLane();
  const pageEmpty = useContext(ChartEmptyContext);
  const empty =
    message !== undefined
      ? { title: message }
      : (pageEmpty ?? { title: t("metrics.chartEmpty") });
  return (
    <>
      {lane && <EventLaneSlot />}
      <div
        className="flex w-full items-center justify-center rounded-md border border-dashed text-sm text-muted-foreground"
        style={chartFrameStyle(height)}
      >
        {empty.body || empty.showClock ? (
          <div className="flex flex-col items-center gap-1 px-4 text-center">
            {empty.showClock && <Clock className="size-4" aria-hidden />}
            <span>{empty.title}</span>
            {empty.body && <span className="text-xs">{empty.body}</span>}
          </div>
        ) : (
          empty.title
        )}
      </div>
    </>
  );
}

/** Render's legend shows this many entries before its "Show N more" link. */
const LEGEND_MAX_ENTRIES = 25;

/**
 * The legend under a stacked bar chart, Render's `ChartLegend`: a dot in each
 * series' hue, and its name when it has one, however many series the chart
 * draws (w2/100). Render's line charts draw none and name a series in the
 * tooltip alone (w2/089). As Render's, it lists the top of the stack first
 * (the bar chart stacks the first series at the bottom) and shows 25 entries,
 * then a link that shows the rest and hides them again (w2/103).
 */
export function ChartLegend({
  entries,
  activeFilterValue,
  onFilterSeries,
}: {
  entries: Pick<
    SeriesInput,
    "color" | "label" | "legendLabel" | "filterValue"
  >[];
  activeFilterValue?: string;
  onFilterSeries?: (value: string) => void;
}) {
  const { t } = useTranslations();
  const [expanded, setExpanded] = useState(false);
  const id = useId();
  if (entries.length === 0) return null;
  const topFirst = [...entries].reverse();
  const hidden = topFirst.length - LEGEND_MAX_ENTRIES;
  const shown = expanded ? topFirst : topFirst.slice(0, LEGEND_MAX_ENTRIES);
  return (
    <div
      id={id}
      aria-live="polite"
      className="mt-1 flex flex-wrap items-center gap-x-4 gap-y-1"
    >
      {shown.map((entry, i) => {
        const value = entry.filterValue;
        const dimmed =
          activeFilterValue !== undefined && value !== activeFilterValue;
        const classes = `flex items-center gap-1.5 text-xs text-muted-foreground${dimmed ? " opacity-60" : ""}`;
        const content = (
          <>
            <span
              className="inline-block h-2 w-2 rounded-full"
              style={{ backgroundColor: entry.color }}
            />
            {entry.legendLabel ?? entry.label}
          </>
        );
        return onFilterSeries && value !== undefined ? (
          <button
            key={i}
            type="button"
            className={`${classes} cursor-pointer`}
            onClick={() => onFilterSeries(value)}
          >
            {content}
          </button>
        ) : (
          <span key={i} className={classes}>
            {content}
          </span>
        );
      })}
      {hidden > 0 && (
        <Button
          type="button"
          variant="link"
          className="h-auto gap-1.5 p-0 text-xs font-normal has-[>svg]:px-0"
          aria-expanded={expanded}
          aria-controls={id}
          onClick={() => setExpanded((open) => !open)}
        >
          {expanded ? (
            <Minimize2 aria-hidden="true" className="size-3" />
          ) : (
            <Maximize2 aria-hidden="true" className="size-3" />
          )}
          {expanded
            ? t("metrics.legendShowLess")
            : t("metrics.legendShowMore", { count: hidden })}
        </Button>
      )}
    </div>
  );
}

interface LineGeometry {
  frames: ChartFrame[];
  xForT: (t: number) => number;
  yFor: (v: number) => number;
  yTicks: { value: number; label: string; y: number }[];
  paths: {
    linePath: string;
    areaPath: string;
    color: string;
    dashed?: boolean;
    /** A one-sample series' point, drawn as a dot instead of its path. */
    dot: { x: number; y: number } | null;
  }[];
  /** y of the reference line, when one is drawn. */
  referenceY: number | null;
  /** The plot's left gutter, sized for its tick labels. */
  left: number;
  /** The time domain the x axis spans. */
  minT: number;
  maxT: number;
  /** xForT's inverse; null when the domain is a single instant. */
  tForX: ((x: number) => number) | null;
  /** True while `viewDomain` clips the plot to a zoomed x viewport. */
  clipped: boolean;
}

/**
 * Time-mapped geometry shared by every series: x from the union time domain
 * (widened to the caller's [domainStart, domainEnd] when given, or zoomed to
 * [viewStart, viewEnd] when set), y from the union value domain (plus the
 * reference value when it's close enough to the data to draw without
 * flattening it). Null when there is nothing to draw.
 */
function buildGeometry(
  seriesList: LineSeriesInput[],
  referenceValue: number | undefined,
  unit: string,
  WIDTH: number,
  HEIGHT: number,
  domainStart: number | undefined,
  domainEnd: number | undefined,
  viewStart: number | undefined,
  viewEnd: number | undefined,
): LineGeometry | null {
  const drawn = seriesList.filter((s) => s.points.length > 0);
  if (drawn.length === 0) {
    return null;
  }

  const clipped =
    viewStart != null &&
    viewEnd != null &&
    Number.isFinite(viewStart) &&
    Number.isFinite(viewEnd) &&
    viewEnd > viewStart;

  let minT = clipped
    ? viewStart
    : domainStart != null && Number.isFinite(domainStart)
      ? domainStart
      : Infinity;
  let maxT = clipped
    ? viewEnd
    : domainEnd != null && Number.isFinite(domainEnd)
      ? domainEnd
      : -Infinity;
  let allMax = 0;
  let allMin = 0;
  let viewMax = 0;
  let viewMin = 0;
  let hasInView = false;
  for (const { points } of drawn) {
    for (const { timestamp, value } of points) {
      const time = Date.parse(timestamp);
      if (!clipped) {
        minT = Math.min(minT, time);
        maxT = Math.max(maxT, time);
      }
      allMax = Math.max(allMax, value);
      allMin = Math.min(allMin, value);
      if (clipped && time >= viewStart && time <= viewEnd) {
        hasInView = true;
        viewMax = Math.max(viewMax, value);
        viewMin = Math.min(viewMin, value);
      }
    }
  }
  const dataMax = clipped && hasInView ? viewMax : allMax;
  const minVal = clipped && hasInView ? viewMin : allMin;
  // Include a nearby reference (limit) in the domain; a far-away one (usage
  // at 1% of limit) would flatten the data to a hairline, so it's dropped.
  const showReference =
    referenceValue != null && referenceValue <= dataMax * 2.5;
  const maxVal =
    showReference && referenceValue != null
      ? Math.max(dataMax, referenceValue)
      : dataMax;
  const span = maxVal - minVal || 1;

  // Round ticks: min, midpoint, max — enough for a compact PoC axis. Their
  // formatted widths size the left gutter every x below is measured from.
  const tickValues = axisTickValues(unit, minVal, maxVal);
  // One shared precision per axis so differing ticks never share a label
  // (w4/381); the final strings size the gutter.
  const tickLabels = formatAxisTickLabels(unit, tickValues);
  const left = axisLeftPad(tickLabels);
  const innerWidth = WIDTH - left - PAD.right;
  const innerHeight = HEIGHT - PAD.top - PAD.bottom;

  const xForT = (t: number) =>
    maxT === minT
      ? left + innerWidth / 2
      : left + ((t - minT) / (maxT - minT)) * innerWidth;
  const yFor = (v: number) =>
    PAD.top + innerHeight - ((v - minVal) / span) * innerHeight;

  const paths = drawn.map((s) => {
    const line = s.points
      .map(
        (p, i) =>
          `${i === 0 ? "M" : "L"}${xForT(Date.parse(p.timestamp))},${yFor(p.value)}`,
      )
      .join(" ");
    const first = s.points[0];
    const last = s.points[s.points.length - 1];
    const area =
      drawn.length === 1 && !s.dashed
        ? `${line} L${xForT(Date.parse(last.timestamp))},${PAD.top + innerHeight} L${xForT(Date.parse(first.timestamp))},${PAD.top + innerHeight} Z`
        : "";
    // SVG never strokes a lone moveto, so a one-sample series is a dot.
    const dot =
      s.points.length === 1
        ? { x: xForT(Date.parse(first.timestamp)), y: yFor(first.value) }
        : null;
    return {
      linePath: line,
      areaPath: area,
      color: s.color,
      dashed: s.dashed,
      dot,
    };
  });

  const yTicks = tickValues.map((v, i) => ({
    value: v,
    label: tickLabels[i],
    y: yFor(v),
  }));

  const allFrames = groupPointsByTime(drawn);
  const frames = clipped
    ? allFrames.filter((f) => f.time >= viewStart && f.time <= viewEnd)
    : allFrames;

  return {
    frames,
    xForT,
    yFor,
    yTicks,
    paths,
    referenceY:
      showReference && referenceValue != null ? yFor(referenceValue) : null,
    left,
    minT,
    maxT,
    tForX:
      maxT === minT
        ? null
        : (x: number) => minT + ((x - left) / innerWidth) * (maxT - minT),
    clipped,
  };
}
