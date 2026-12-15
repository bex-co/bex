import { serviceTabHead } from "@/features/services/lib/service-tab-head";
import { useCallback, useEffect, useMemo, useState } from "react";
import { createFileRoute, getRouteApi } from "@tanstack/react-router";
import { ApplicationMetricsCard } from "@/features/metrics/components/application-metrics-card";
import { FreeApplicationMetricsCard } from "@/features/metrics/components/free-application-metrics-card";
import { NetworkMetricsCard } from "@/features/metrics/components/network-metrics-card";
import { MetricsFilters } from "@/features/metrics/components/metrics-filters";
import {
  MetricsStreamBanner,
  MetricsStreamFooter,
} from "@/features/metrics/components/metrics-stream-prompt";
import { useLiveRange } from "@/features/metrics/hooks/use-live-range";
import {
  BANDWIDTH_ONLY_RANGE_PRESETS,
  DEFAULT_RANGE_PRESET,
  RANGE_PRESETS,
  rangeFromSearch,
  rangeToSearch,
  youngServiceRangePreset,
  type RangePreset,
} from "@/features/metrics/lib/range";
import {
  CLEARED_SERVICE_METRICS_SEARCH,
  appAggregateFromSearch,
  appAggregateToParam,
  filterValuesFromParam,
  groupByFromSearch,
  groupByToParam,
  instancesFromSearch,
  instancesToParam,
  mergeServiceMetricsSearch,
  parseHostParam,
  parsePathParam,
  parseServiceMetricsSearch,
  parseStatusCodeParam,
  percentageFromSearch,
  percentileFromSearch,
  percentileToParam,
  unitToParam,
  type ServiceMetricsSearch,
} from "@/features/metrics/lib/metrics-search";
import { Button } from "@/common/components/ui/button";
import { toChartEventMarkers } from "@/features/metrics/lib/chart-events";
import {
  DEFAULT_SERVICE_METRICS_EVENT_TYPES,
  serviceEventTypesFromParam,
  serviceEventTypesToParam,
  serviceEventsTypeFilter,
} from "@/features/metrics/lib/service-event-types";
import {
  hasBandwidthOnlyMetrics,
  serviceMetricsEmptyKind,
  showsFreeMetricsCard,
  showsRequestMetrics,
} from "@/features/metrics/lib/free-plan";
import {
  ChartEmptyContext,
  type ChartEmptyState,
} from "@/features/metrics/components/chart-layout";
import {
  ChartZoomContext,
  useZoomToRange,
} from "@/features/metrics/hooks/use-chart-zoom";
import { ChartEventSelectionContext } from "@/features/metrics/hooks/use-chart-event-selection";
import {
  eventTimelineFrameClass,
  useMetricsEventTimeline,
} from "@/features/metrics/hooks/use-event-timeline-state";
import { MAX_EVENT_TIMELINE_EVENTS } from "@/features/metrics/components/event-timeline-panel";
import { useIsHydrated } from "@/common/hooks/use-is-hydrated";
import { useViewerEmail } from "@/common/hooks/use-viewer-email";
import { formatTimeWindow } from "@/common/lib/format";
import { useTranslations } from "@/common/hooks/use-translations";
import { EventTimeline } from "@/features/events/components/event-timeline";
import { useServiceEvents } from "@/features/events/hooks/use-service-events";
import { useServer } from "@/features/services/hooks/use-server";
import {
  isCron,
  isCronType,
  isStaticSite,
  supportsScaling,
} from "@/features/services/lib/service-type";
import type { ServiceView } from "@/features/services/types";
import { serviceBaseForType } from "@/features/services/lib/service-base";
import {
  rawRunsInstances,
  runsInstances,
} from "@/features/services/lib/status";
import { ServiceMetricsSkeleton } from "@/common/components/route-skeletons";
import { ActivityGate } from "@/features/capabilities/components/activity-gate";

export const Route = createFileRoute("/services/$serviceId/metrics")({
  head: serviceTabHead("services.navMetrics", "/services/$serviceId"),
  component: RouteComponent,
  pendingComponent: ServiceMetricsPending,
  // Persists the time range (`range`, `rangeStart`/`rangeEnd` — w6/065) plus
  // Render's short Metrics keys (`i`, `u`, `a`, `r`, `l`, `s`, `h`, `p`, and
  // inbound `t` — w3/m707, w3/161), picked event types (`et` — w37/020) and
  // selected `event` (w37/006) so deep links and reloads open the same state.
  validateSearch: parseServiceMetricsSearch,
});

// The frame takes the page's shape from the service the parent loaded: a cron
// job's range picker and Outbound Bandwidth (w3/103), Outbound Bandwidth
// alone for a type with no request charts (w4/613, w4/766), no instance
// filter while it is suspended or asleep (w3/124), and a Free service's
// upgrade card (w4/m728).
function ServiceMetricsPending() {
  const { serviceId } = Route.useParams();
  const parent = getRouteApi("/services/$serviceId").useLoaderData();
  const resource = parent?.state === "ready" ? parent.resource : null;
  const type = resource?.type ?? null;
  return (
    <ServiceMetricsSkeleton
      cronJob={type != null && isCronType(type)}
      servesRequests={showsRequestMetrics(
        type == null ? null : { type, plan: resource?.plan },
      )}
      runsInstances={rawRunsInstances(resource) ?? true}
      freeServiceId={
        type != null && showsFreeMetricsCard({ type, plan: resource?.plan })
          ? serviceId
          : undefined
      }
    />
  );
}

function RouteComponent() {
  const { serviceId } = Route.useParams();
  const search = Route.useSearch();
  const navigate = Route.useNavigate();
  const viewerEmail = useViewerEmail();
  const onSearchChange = useCallback(
    (patch: Partial<ServiceMetricsSearch>) => {
      // Functional form, deliberately: its return is committed verbatim, so
      // explicit undefineds actually clear stale custom bounds and cleared
      // filter keys (w7/m42, w3/161).
      void navigate({
        search: (prev) => mergeServiceMetricsSearch(prev, patch),
        replace: true,
      });
    },
    [navigate],
  );
  return (
    <ServiceMetricsPage
      serviceId={serviceId}
      viewerEmail={viewerEmail}
      search={search}
      onSearchChange={onSearchChange}
    />
  );
}

// The metrics tab. The service chrome (DashboardLayout + header + nav) and the
// content container come from the `services.$serviceId` layout route; this
// renders only the tab's own toolbar + charts into the shared `<Outlet/>`.
// Render's scoping (captured live 2026-07-17, w5/m42): the page level owns
// only time + the event-timeline controls; Percentage/Total, Status Code, and
// Percentile live on the cards they alter, synced with the route's URL search
// (w3/161). Exported taking `serviceId` as a prop (the ServiceScalingPage
// pattern) so a routing test can mount it without the file Route's param
// context; a host that doesn't persist `search` (unit tests) falls back to
// local state.
// Behind the role's service-activity gate (w9/m621): no chart, filter or
// event marker reads for a member who may not view metrics.
export function ServiceMetricsPage(props: ServiceMetricsPageProps) {
  return (
    <ActivityGate>
      {/* Keyed: the route component stays mounted when `serviceId`
          changes, and another service's page opens anew (w4/769). */}
      <ServiceMetrics key={props.serviceId} {...props} />
    </ActivityGate>
  );
}

interface ServiceMetricsPageProps {
  serviceId: string;
  viewerEmail?: string | null;
  search?: ServiceMetricsSearch;
  onSearchChange?: (patch: Partial<ServiceMetricsSearch>) => void;
}

function ServiceMetrics({
  serviceId,
  viewerEmail = null,
  search: searchProp,
  onSearchChange,
}: ServiceMetricsPageProps) {
  const [localSearch, setLocalSearch] = useState<ServiceMetricsSearch>(
    CLEARED_SERVICE_METRICS_SEARCH,
  );
  const search = searchProp ?? localSearch;
  const updateSearch = useCallback(
    (patch: Partial<ServiceMetricsSearch>) => {
      if (onSearchChange) {
        onSearchChange(patch);
      } else {
        setLocalSearch((prev) => mergeServiceMetricsSearch(prev, patch));
      }
    },
    [onSearchChange],
  );
  const { service } = useServer(serviceId, { poll: false });
  // A bandwidth-only page (Free, static site) offers no range under 12
  // hours, and a link naming one opens on the default, as Render's does
  // (w4/766).
  const bandwidthOnly = hasBandwidthOnlyMetrics(service);
  const presets = bandwidthOnly ? BANDWIDTH_ONLY_RANGE_PRESETS : RANGE_PRESETS;
  // With no range in its URL, a service under 12 hours old opens on the
  // shortest range that covers its age when the page opened, as Render's
  // ServiceMetrics does (w4/769). Not a bandwidth-only page, and not a cron
  // job's: Render's CronJobMetrics opens on Last 12 hours.
  const [openedAtMs] = useState(() => Date.now());
  const youngRange =
    service != null && !bandwidthOnly && !isCron(service)
      ? youngServiceRangePreset(service.createdAt, openedAtMs)
      : null;
  const range = rangeFromSearch(
    search,
    youngRange ?? DEFAULT_RANGE_PRESET,
    presets,
  );
  // Render then writes that range into its URL (`?t=`), so a reload or a
  // copied link opens on it whatever the service's age by then. A host with
  // no URL (local state) goes on reading it from the age.
  const openedOnAge = search.range === undefined ? youngRange : null;
  useEffect(() => {
    if (openedOnAge) onSearchChange?.(rangeToSearch(openedOnAge));
  }, [openedOnAge, onSearchChange]);
  const setRange = useCallback(
    (next: typeof range) => updateSearch(rangeToSearch(next)),
    [updateSearch],
  );
  // ONE live window for the whole page (a single tick timer; both cards'
  // x-axes stay in sync). pollIntervalMs: 0 — the window's own tick already
  // forces a refetch by changing startTime/endTime; Apollo's poll timer would
  // just be a second, redundant schedule.
  const window = { ...useLiveRange(range), pollIntervalMs: 0 };
  const { t, i18n } = useTranslations();
  const hydrated = useIsHydrated();
  const customWindow =
    hydrated && range.id === "custom"
      ? formatTimeWindow(range.startTime, range.endTime, i18n.language)
      : null;
  // The Custom picker's Open in logs, as Render's Metrics offers it (w4/818):
  // the service's Logs, a static site's under `/static` (w4/828).
  const logsPath =
    service != null
      ? `${serviceBaseForType(service.type)}/${serviceId}/logs`
      : undefined;
  const emptyKind = serviceMetricsEmptyKind(service, openedAtMs);
  const chartEmpty: ChartEmptyState =
    emptyKind === "new"
      ? {
          title: t("metrics.emptyNewServiceTitle"),
          body: t("metrics.emptyNewServiceBody"),
        }
      : emptyKind === "suspended"
        ? { title: t("metrics.emptySuspended") }
        : {
            title:
              range.id === "custom"
                ? customWindow
                  ? t("metrics.chartEmptyRange.custom", { range: customWindow })
                  : t("metrics.chartEmpty")
                : t(`metrics.chartEmptyRange.${range.id}`),
            showClock: true,
          };

  // Render's cron job Metrics page (`CronJobMetrics`, read from its public
  // bundle 2026-11-25) is the range picker and Network Metrics → Outbound
  // Bandwidth: no Application card, no event timeline or its toggle, and no
  // event markers on the chart, so no event read either (w3/103). Its chart
  // does not zoom either (w37/m925). Above and under them, Render's metrics
  // stream banner and footer (w6/m1100), as on a service's page.
  return (
    <ChartEmptyContext value={chartEmpty}>
      {service != null && isCron(service) ? (
        <>
          <MetricsStreamBanner />
          <MetricsFilters
            resource={serviceId}
            range={range}
            onRangeChange={setRange}
            logsPath={logsPath}
          />
          <NetworkMetricsCard
            key={`network:${serviceId}`}
            resource={serviceId}
            window={window}
            servesRequests={false}
          />
          <MetricsStreamFooter />
        </>
      ) : (
        <ServiceMetricsCharts
          serviceId={serviceId}
          service={service}
          viewerEmail={viewerEmail}
          range={range}
          onRangeChange={setRange}
          presets={presets}
          logsPath={logsPath}
          search={search}
          onSearchChange={updateSearch}
          window={window}
        />
      )}
    </ChartEmptyContext>
  );
}

function ServiceMetricsCharts({
  serviceId,
  service,
  viewerEmail,
  range,
  onRangeChange,
  presets,
  logsPath,
  search,
  onSearchChange,
  window,
}: {
  serviceId: string;
  /** Null until the service loads. */
  service: ServiceView | null;
  viewerEmail: string | null;
  range: ReturnType<typeof rangeFromSearch>;
  onRangeChange: (range: ReturnType<typeof rangeFromSearch>) => void;
  presets: RangePreset[];
  logsPath?: string;
  search: ServiceMetricsSearch;
  onSearchChange: (patch: Partial<ServiceMetricsSearch>) => void;
  window: ReturnType<typeof useLiveRange> & { pollIntervalMs: number };
}) {
  const { t } = useTranslations();

  // Render's service events picker (w37/020): starts on Render's four default
  // types (DeployStarted, DeployEnded, ServerFailed, DiskSnapshotRestored),
  // mirrors non-default picks to `et` with `replace: true`, and re-syncs when
  // navigation changes `et`.
  const [pickedTypes, setPickedTypes] = useState(() =>
    serviceEventTypesFromParam(search.et),
  );
  const [seenEventTypes, setSeenEventTypes] = useState(search.et);
  if (search.et !== seenEventTypes) {
    setSeenEventTypes(search.et);
    if (search.et !== serviceEventTypesToParam(pickedTypes)) {
      setPickedTypes(serviceEventTypesFromParam(search.et));
    }
  }
  const pickTypes = useCallback(
    (next: readonly string[]) => {
      setPickedTypes(next);
      onSearchChange({ et: serviceEventTypesToParam(next) });
    },
    [onSearchChange],
  );
  const { skip: noEventTypes, type: eventTypeFilter } = useMemo(
    () => serviceEventsTypeFilter(pickedTypes),
    [pickedTypes],
  );

  // Chart event markers and timeline feed (Render parity, w37/m1064, w37/020):
  // one bounded 2,000-event read narrowed to the picked event types feeds both
  // every chart's markers and the side timeline panel.
  const eventsFeed = useServiceEvents(serviceId, {
    limit: 100,
    startTime: window.startTime,
    endTime: window.endTime,
    type: eventTypeFilter,
    skip: noEventTypes,
    autoPaginate: true,
    maxEvents: MAX_EVENT_TIMELINE_EVENTS,
  });
  const {
    events,
    loading: eventsLoading,
    loadingMore: eventsLoadingMore,
    hasMore: eventsHaveMore,
    settled: eventsSettledProp,
    error: eventsError,
  } = eventsFeed;
  const eventsSettled =
    eventsSettledProp ??
    (!eventsLoading && !eventsLoadingMore && !eventsHaveMore && !eventsError);
  const markers = useMemo(
    () =>
      toChartEventMarkers(
        events,
        window.startTime,
        window.endTime,
        viewerEmail,
      ),
    [events, window.startTime, window.endTime, viewerEmail],
  );
  const eventsById = useMemo(
    () => new Map(events.map((event) => [event.id, event])),
    [events],
  );

  const onEventChange = useCallback(
    (event: string | undefined) => onSearchChange({ event }),
    [onSearchChange],
  );
  const timestampOf = useCallback(
    (marker: { id: string }) => eventsById.get(marker.id)?.timestamp,
    [eventsById],
  );
  const {
    measure: measureTimeline,
    open: timelineOpen,
    overlay: timelineOverlay,
    toggle: toggleTimeline,
    selectedMarker,
    selectTimestamp,
    setHoveredTime,
    selection,
  } = useMetricsEventTimeline({
    markers,
    eventParam: search.event,
    settled: eventsSettled,
    onEventChange,
    timestampOf,
  });
  const selectEvent = useCallback(
    (event: { timestamp?: string | null } | undefined) =>
      selectTimestamp(event?.timestamp),
    [selectTimestamp],
  );
  const selectedInstances = useMemo(
    () => instancesFromSearch(search.i, serviceId),
    [search.i, serviceId],
  );
  const serviceSlug = service?.slug;
  const handleInstancesChange = useCallback(
    (instances: string[]) =>
      onSearchChange({
        i: instancesToParam(instances, serviceId, serviceSlug),
      }),
    [onSearchChange, serviceId, serviceSlug],
  );

  // A static_site has no pods — it serves from the object store via the shared
  // static-server (docs/ADR029-static-sites.md) — so the Application card's
  // CPU/memory/instance-count charts would render empty forever. Render's
  // static Metrics page is Outbound Bandwidth alone (its request charts are
  // web-only, w4/766); keep only the Network card. Gated on the loaded
  // service so a static site never fires the pod-metrics queries.
  // Render's Free page (w4/m728): no CPU, memory or instance reads and no
  // request charts, only Outbound Bandwidth and, under it, the greyed
  // Application Metrics card with its upgrade banner.
  const free = showsFreeMetricsCard(service);
  // Render's metrics stream banner and footer (w6/m1100) are on a web
  // service's, private service's and worker's page, Free ones included, and
  // not on a static site's, whose Metrics page is not among Render's.
  const streamPrompt = service != null && !isStaticSite(service);
  const showApplicationCard = streamPrompt && !free;
  const shellEligible = Boolean(service?.sshAddress);
  // Every chart zooms the page on a drag, and an event cluster's badge to
  // the cluster's window, as Render's ServiceMetrics (w37/m925); a single
  // event's badge selects its event (w37/006).
  const zoom = useZoomToRange(onRangeChange);

  return (
    <ChartZoomContext value={zoom}>
      <ChartEventSelectionContext value={selection}>
        {streamPrompt && <MetricsStreamBanner />}
        <MetricsFilters
          resource={serviceId}
          range={range}
          onRangeChange={onRangeChange}
          presets={presets}
          logsPath={logsPath}
          events={{
            pickedTypes,
            onPickedTypesChange: pickTypes,
            timelineShown: timelineOpen,
            onTimelineShownChange: toggleTimeline,
          }}
        />

        <div ref={measureTimeline} className="flex gap-6">
          <div className="min-w-0 flex-1 space-y-6">
            {showApplicationCard && (
              <ApplicationMetricsCard
                // Distinct from the Network card's key: siblings sharing
                // key={serviceId} made react-dom's keyed reconciliation overwrite
                // one fiber with the other, leaving the loser's DOM mounted and
                // frozen beside its replacement (w4/m236 t007). Each card still
                // remounts when serviceId changes (w5/m91, w4/m224).
                key={`application:${serviceId}`}
                resource={serviceId}
                window={window}
                markers={markers}
                runsInstances={runsInstances(service)}
                scalable={supportsScaling(service)}
                shellEligible={shellEligible}
                diskSizeGB={service?.diskSizeGB}
                percentage={percentageFromSearch(search.u)}
                onPercentageChange={(percentage) =>
                  onSearchChange({ u: unitToParam(percentage) })
                }
                aggregateMethod={appAggregateFromSearch(search.a)}
                onAggregateMethodChange={(method) =>
                  onSearchChange({ a: appAggregateToParam(method) })
                }
                selectedInstances={selectedInstances}
                onSelectedInstancesChange={handleInstancesChange}
              />
            )}
            <NetworkMetricsCard
              key={`network:${serviceId}`}
              resource={serviceId}
              window={window}
              markers={markers}
              // Request views only for a web service (w4/613, w4/766), and never
              // on Free (w4/m728). The layout mounts this tab once the service is
              // loaded.
              servesRequests={showsRequestMetrics(service)}
              groupBy={groupByFromSearch(search.r)}
              onGroupByChange={(groupBy) =>
                onSearchChange({ r: groupByToParam(groupBy) })
              }
              percentile={percentileFromSearch(search.l)}
              onPercentileChange={(percentile) =>
                onSearchChange({ l: percentileToParam(percentile) })
              }
              // Render's comma lists, read as each filter's values (w6/m870).
              statusCodes={filterValuesFromParam(search.s)}
              onStatusCodesChange={(codes) =>
                onSearchChange({ s: parseStatusCodeParam(codes.join(",")) })
              }
              hosts={filterValuesFromParam(search.h)}
              onHostsChange={(next) =>
                onSearchChange({ h: parseHostParam(next.join(",")) })
              }
              paths={filterValuesFromParam(search.p)}
              onPathsChange={(next) =>
                onSearchChange({ p: parsePathParam(next.join(",")) })
              }
            />
            {free && <FreeApplicationMetricsCard serviceId={serviceId} />}
            {streamPrompt && <MetricsStreamFooter />}
          </div>
          {timelineOpen && (
            <div className={eventTimelineFrameClass(timelineOverlay)}>
              <EventTimeline
                serviceId={serviceId}
                service={service}
                viewerEmail={viewerEmail}
                startTime={window.startTime}
                endTime={window.endTime}
                rangeId={range.id}
                feed={eventsFeed}
                emptyStateEnd={
                  pickedTypes.length === 0 ? (
                    <Button
                      variant="link"
                      size="sm"
                      className="mt-2 h-auto p-0"
                      onClick={() =>
                        pickTypes(DEFAULT_SERVICE_METRICS_EVENT_TYPES)
                      }
                    >
                      {t("metrics.eventTimelineResetFilters")}
                    </Button>
                  ) : undefined
                }
                selectedTime={selectedMarker?.time}
                onSelectEvent={selectEvent}
                onHoverTime={setHoveredTime}
                overlay={timelineOverlay}
                onClose={toggleTimeline}
              />
            </div>
          )}
        </div>
      </ChartEventSelectionContext>
    </ChartZoomContext>
  );
}
