import { memo, useState } from "react";
import {
  Check,
  CircleCheck,
  CircleDot,
  Pause,
  Play,
  Rocket,
  TriangleAlert,
  X,
} from "lucide-react";
import { useTranslations } from "@/common/hooks/use-translations";
import { formatTimeOfDay } from "@/common/lib/format";
import { CHART_PAD as PAD } from "@/features/metrics/components/chart-layout";
import {
  useChartEventSelection,
  useHoveredEventTime,
} from "@/features/metrics/hooks/use-chart-event-selection";
import { useChartZoom } from "@/features/metrics/hooks/use-chart-zoom";
import { clusterZoomWindow } from "@/features/metrics/lib/range";
import {
  chartEventLabel,
  type ChartEventIcon,
  type ChartEventKind,
  type ChartEventMarker,
  type MarkerCluster,
} from "@/features/metrics/lib/chart-events";

// The two halves of a chart's event-marker overlay (Render parity, captured
// live from dashboard.render.com): ChartEventLines draws a full-height dashed
// vertical line per cluster inside the SVG; ChartEventStrip renders the icon
// badges in an HTML strip above it (HTML so the badges can be buttons and
// carry a hover tooltip). Both position by the same viewBox x — the strip
// converts it to a percentage, which lines up because the SVG spans the full
// width.

/** The event lane's reserved height with no badges in it (w4/446). */
export function EventLaneSlot() {
  return <div className="h-6" aria-hidden="true" />;
}

/** A cluster by its first event, not its x, which a live window moves on every
 *  tick (w39/m2). */
function clusterKey(cluster: MarkerCluster): string {
  return cluster.markers[0].id;
}

/** Vertical dashed line per event cluster — rendered inside the chart SVG. */
export const ChartEventLines = memo(function ChartEventLines({
  clusters,
  height,
}: {
  clusters: MarkerCluster[];
  /** The chart's drawn height (its measured box). */
  height: number;
}) {
  return (
    <g>
      {clusters.map((c) => (
        <line
          key={clusterKey(c)}
          x1={c.x}
          x2={c.x}
          y1={PAD.top}
          y2={height - PAD.bottom}
          stroke="var(--muted-foreground)"
          strokeWidth={1}
          strokeDasharray="3 3"
          opacity={0.6}
        />
      ))}
    </g>
  );
});

const KIND_BADGE_CLASS: Record<ChartEventKind, string> = {
  start:
    "border-dashed border-muted-foreground/60 bg-background text-muted-foreground",
  success:
    "border-emerald-600/60 bg-emerald-500/15 text-emerald-600 dark:text-emerald-400",
  failure: "border-destructive/60 bg-destructive/10 text-destructive",
  info: "border-border bg-muted text-muted-foreground",
};

const DEPLOY_KINDS = new Set<ChartEventKind>(["start", "success", "failure"]);

// A badge holding the event a timeline row is hovered over (w37/m1007).
const HOVERED_CLASS = "ring-1 ring-ring opacity-100";

// Render's badge states while an event is selected: the badges holding it
// read active, every other one inactive.
const SELECTION_CLASS = {
  none: "",
  active: "ring-2 ring-ring ring-offset-1 ring-offset-background",
  inactive: "opacity-40",
} as const;

/**
 * The icon-badge strip above a chart: one badge per cluster, a count badge
 * when events collapse together. Hover and focus show the events' labels and
 * times. On a page whose charts zoom, a count badge is a button zooming the
 * page to the cluster's window, as Render's (w37/m925). On a page with an
 * event selection (a service's Metrics, w37/006, and a Postgres's,
 * w37/m1007), a single event's badge is a toggle selecting that event in the
 * page's event timeline, as Render's, and the badges holding the event a
 * timeline row is hovered over are highlighted. A strip with no selection
 * (none of bex's pages since w37/m1007) shows a single badge's tooltip.
 */
export const ChartEventStrip = memo(function ChartEventStrip({
  clusters,
  serviceId,
  width,
}: {
  clusters: MarkerCluster[];
  /** The service whose events these are; none on a Postgres's charts. */
  serviceId?: string;
  /** The chart's drawn width (its measured box) the cluster x is in. */
  width: number;
}) {
  const { t, i18n } = useTranslations();
  const [active, setActive] = useState<string | null>(null);
  const zoom = useChartZoom();
  const selection = useChartEventSelection();
  const selectedTime = selection?.selectedTime;
  const hoveredTime = useHoveredEventTime(selection);

  if (clusters.length === 0) return <EventLaneSlot />;

  return (
    <div
      className="relative h-6"
      role="list"
      aria-label={
        serviceId
          ? t("metrics.eventMarkersLabel")
          : t("metrics.databaseEventMarkersLabel")
      }
    >
      {clusters.map((cluster) => {
        const key = clusterKey(cluster);
        const single = cluster.markers.length === 1 ? cluster.markers[0] : null;
        const count = cluster.markers.length;
        const zoomsHere = !single && zoom != null;
        const selects = single != null && selection != null;
        const pressed =
          selectedTime !== undefined &&
          cluster.markers.some((m) => m.time === selectedTime);
        const selectionState =
          selectedTime === undefined ? "none" : pressed ? "active" : "inactive";
        const hovered =
          hoveredTime !== undefined &&
          cluster.markers.some((m) => m.time === hoveredTime);
        const focusProps = {
          className:
            "block rounded-sm focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring",
          onFocus: () => setActive(key),
          onBlur: () => setActive((cur) => (cur === key ? null : cur)),
        };
        const badge = (
          <span
            className={`flex h-5 w-5 items-center justify-center rounded-sm border text-[10px] font-medium ${badgeClass(cluster)} ${SELECTION_CLASS[selectionState]} ${hovered ? HOVERED_CLASS : ""}`}
            data-hovered={hovered || undefined}
          >
            {single ? <BadgeIcon marker={single} /> : count}
          </span>
        );
        const hint = zoomsHere
          ? t("metrics.eventMarkerClusterHint", { count })
          : selects
            ? t(
                pressed
                  ? "metrics.eventMarkerDeselectHint"
                  : "metrics.eventMarkerHint",
              )
            : null;
        return (
          <div
            key={key}
            role="listitem"
            className="absolute top-0 -translate-x-1/2"
            style={{ left: `${(cluster.x / width) * 100}%` }}
            onPointerEnter={() => setActive(key)}
            onPointerLeave={() =>
              setActive((cur) => (cur === key ? null : cur))
            }
          >
            {zoomsHere ? (
              <button
                type="button"
                aria-label={t("metrics.eventMarkerClusterZoom", { count })}
                {...focusProps}
                onClick={() =>
                  zoom(...clusterZoomWindow(cluster.markers.map((m) => m.time)))
                }
              >
                {badge}
              </button>
            ) : selects ? (
              <button
                type="button"
                aria-label={chartEventLabel(single, t)}
                aria-pressed={pressed}
                {...focusProps}
                onClick={() => selection.onToggle(single)}
              >
                {badge}
              </button>
            ) : (
              <span
                role="img"
                aria-label={
                  single
                    ? chartEventLabel(single, t)
                    : t("metrics.eventMarkerCluster", { count })
                }
                // eslint-disable-next-line jsx-a11y-x/no-noninteractive-tabindex -- focusable so keyboard users can read the event's tooltip
                tabIndex={0}
                {...focusProps}
              >
                {badge}
              </span>
            )}
            {active === key && (
              <div className="pointer-events-none absolute bottom-full left-1/2 z-10 mb-1 w-max max-w-64 -translate-x-1/2 rounded-md border bg-popover px-2 py-1.5 text-xs shadow-sm">
                {cluster.markers.map((marker) => (
                  <div key={marker.id} className="flex items-center gap-1.5">
                    <span className={tooltipDotClass(marker.kind)} />
                    <span className="truncate font-medium text-popover-foreground">
                      {chartEventLabel(marker, t)}
                    </span>
                    <span className="shrink-0 text-muted-foreground">
                      {formatTimeOfDay(marker.time, i18n.language)}
                    </span>
                  </div>
                ))}
                {hint && (
                  <div className="mt-0.5 text-muted-foreground">{hint}</div>
                )}
              </div>
            )}
          </div>
        );
      })}
    </div>
  );
});

const ICONS: Record<ChartEventIcon, typeof CircleDot> = {
  check: Check,
  warning: TriangleAlert,
  close: X,
  info: CircleDot,
  pause: Pause,
  resume: Play,
  allowed: CircleCheck,
};

const STATUS_ICON_CLASS: Partial<Record<ChartEventKind, string>> = {
  success: "text-emerald-600 dark:text-emerald-400",
  failure: "text-destructive",
};

/**
 * A success's or a failure's icon as its badge draws it, the status an event
 * timeline row shows at its right (Render's `success` and `critical`); none
 * for another kind.
 */
export function ChartEventStatusIcon({ marker }: { marker: ChartEventMarker }) {
  const color = STATUS_ICON_CLASS[marker.kind];
  return color ? (
    <span className={color} aria-hidden="true">
      <BadgeIcon marker={marker} />
    </span>
  ) : null;
}

/** A single badge's icon: the marker's own, else its kind's. */
function BadgeIcon({ marker }: { marker: ChartEventMarker }) {
  const Icon = marker.icon
    ? ICONS[marker.icon]
    : DEPLOY_KINDS.has(marker.kind)
      ? Rocket
      : CircleDot;
  return <Icon className="size-3" />;
}

/** A cluster badge inherits its most severe member's treatment. */
function badgeClass(cluster: MarkerCluster): string {
  const kinds = new Set(cluster.markers.map((m) => m.kind));
  if (kinds.has("failure")) return KIND_BADGE_CLASS.failure;
  if (kinds.has("success")) return KIND_BADGE_CLASS.success;
  if (kinds.has("start")) return KIND_BADGE_CLASS.start;
  return KIND_BADGE_CLASS.info;
}

const TOOLTIP_DOT: Record<ChartEventKind, string> = {
  start: "bg-muted-foreground",
  success: "bg-emerald-500",
  failure: "bg-destructive",
  info: "bg-muted-foreground",
};

function tooltipDotClass(kind: ChartEventKind): string {
  return `inline-block size-1.5 shrink-0 rounded-full ${TOOLTIP_DOT[kind]}`;
}
