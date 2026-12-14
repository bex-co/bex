import { useMemo, type ReactNode } from "react";
import { useTranslations } from "@/common/hooks/use-translations";
import { useInstanceTypes } from "@/features/services/hooks/use-instance-types";
import { useServiceBase } from "@/features/services/lib/service-base";
import type { ServiceView } from "@/features/services/types";
import {
  useServiceEvents,
  type ServiceEventView,
  type UseServiceEventsResult,
} from "@/features/events/hooks/use-service-events";
import {
  EventTimelinePanel,
  MAX_EVENT_TIMELINE_EVENTS,
  type EventTimelineDetails,
} from "@/features/metrics/components/event-timeline-panel";
import { serviceEventDetails } from "@/features/metrics/components/service-event-details";
import { useSelectedDeploy } from "@/features/metrics/hooks/use-selected-deploy";
import { toChartEventMarkers } from "@/features/metrics/lib/chart-events";
import type { RangeSelection } from "@/features/metrics/lib/range";

export type EventTimelineFeed = Pick<
  UseServiceEventsResult,
  "events" | "loading" | "loadedFrom" | "error"
>;

export interface EventTimelineProps {
  serviceId: string;
  /** Host service for commit URLs, rollback eligibility, plan matching, and slug. */
  service?: Pick<ServiceView, "type" | "slug" | "plan" | "repo"> | null;
  /** Signed-in viewer's email, for "by you" attribution in titles and selected details. */
  viewerEmail?: string | null;
  startTime: string;
  endTime: string;
  /** Active range id for Render's quiet empty-state wording ("last 12 hours"). */
  rangeId?: RangeSelection["id"];
  /** Pre-fetched feed from the host page; fetched directly when omitted. */
  feed?: EventTimelineFeed;
  /** Shown under the empty state (e.g. Render's "Reset filters" when no type is picked). */
  emptyStateEnd?: ReactNode;
  /** Epoch ms of the page's selected event, if one is selected. */
  selectedTime?: number;
  /** Selects an event, or with none returns to the list. */
  onSelectEvent: (event: ServiceEventView | undefined) => void;
  /** Reports the hovered/focused row's timestamp (epoch ms) to highlight chart badges. */
  onHoverTime?: (time: number | undefined) => void;
  /** Shown as the small screen's right-side overlay with Collapse and Escape. */
  overlay?: boolean;
  onClose?: () => void;
}

/**
 * Service adapter over Render's shared `EventTimelinePanel` (w37/m1064,
 * w37/020): lists the service events the Metrics events picker read (the same
 * events marking the charts) and supplies Render's per-type actions and
 * details via `serviceEventDetails`.
 */
export function EventTimeline(props: EventTimelineProps) {
  if (props.feed) {
    return <ServiceEventTimeline {...props} feed={props.feed} />;
  }
  return <FetchingEventTimeline {...props} />;
}

function FetchingEventTimeline(props: Omit<EventTimelineProps, "feed">) {
  const feed = useServiceEvents(props.serviceId, {
    limit: 100,
    startTime: props.startTime,
    endTime: props.endTime,
    autoPaginate: true,
    maxEvents: MAX_EVENT_TIMELINE_EVENTS,
  });
  return <ServiceEventTimeline {...props} feed={feed} />;
}

function ServiceEventTimeline({
  serviceId,
  service,
  viewerEmail = null,
  startTime,
  endTime,
  rangeId = "custom",
  feed,
  emptyStateEnd,
  selectedTime,
  onSelectEvent,
  onHoverTime,
  overlay = false,
  onClose,
}: Omit<EventTimelineProps, "feed"> & { feed: EventTimelineFeed }) {
  const { t, i18n } = useTranslations();
  const base = useServiceBase();
  const { byID } = useInstanceTypes();
  const { events, loading, loadedFrom, error } = feed;

  const eventsById = useMemo(
    () => new Map(events.map((event) => [event.id, event])),
    [events],
  );
  const markers = useMemo(
    () => toChartEventMarkers(events, startTime, endTime, viewerEmail),
    [events, startTime, endTime, viewerEmail],
  );
  const selectedMarker = useMemo(
    () =>
      selectedTime === undefined
        ? undefined
        : markers.find((marker) => marker.time === selectedTime),
    [markers, selectedTime],
  );
  const selectedEvent = selectedMarker
    ? eventsById.get(selectedMarker.id)
    : undefined;
  const selectedDeployId =
    selectedEvent &&
    (selectedEvent.type === "deploy_started" ||
      selectedEvent.type === "deploy_ended")
      ? selectedEvent.details?.deployId
      : undefined;
  const deployState = useSelectedDeploy(serviceId, selectedDeployId);

  const detailsFor = (marker: { id: string }): EventTimelineDetails => {
    const event = eventsById.get(marker.id);
    if (!event) return {};
    return serviceEventDetails(event, {
      t,
      language: i18n.language,
      serviceId,
      base,
      service,
      viewerEmail,
      deployState,
      planName: (id) => byID(id)?.name ?? id,
    });
  };

  return (
    <EventTimelinePanel
      markers={markers}
      loading={loading && events.length === 0}
      error={Boolean(error)}
      loadedFrom={loadedFrom}
      quiet={t(`metrics.eventTimelineQuiet.${rangeId}`)}
      emptyStateEnd={emptyStateEnd}
      selectedTime={selectedTime}
      onSelect={(marker) =>
        onSelectEvent(marker ? eventsById.get(marker.id) : undefined)
      }
      onHover={onHoverTime ? (marker) => onHoverTime(marker?.time) : undefined}
      details={detailsFor}
      overlay={overlay}
      onClose={onClose}
    />
  );
}
