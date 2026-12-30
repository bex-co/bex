import type { Ref } from "react";
import { PanelRight } from "lucide-react";
import { Button } from "@/common/components/ui/button.tsx";
import { EventsPicker } from "@/features/metrics/components/events-picker";
import { RangeSelect } from "@/features/metrics/components/range-select";
import { useMetricsRetentionBound } from "@/features/metrics/hooks/use-metrics-retention";
import type { RangePreset, RangeSelection } from "@/features/metrics/lib/range";
import { SERVICE_METRICS_EVENT_TYPES } from "@/features/metrics/lib/service-event-types";
import { useTranslations } from "@/common/hooks/use-translations";

/** The event picker and the show-timeline toggle, which travel together. */
interface MetricsEventControls {
  pickedTypes: readonly string[];
  onPickedTypesChange: (picked: string[]) => void;
  timelineShown: boolean;
  onTimelineShownChange: (shown: boolean) => void;
}

interface MetricsFiltersProps {
  /** The service whose charts the toolbar ranges over. */
  resource: string;
  range: RangeSelection;
  onRangeChange: (range: RangeSelection) => void;
  /** Omitted for a cron job, whose Render page has no event timeline. */
  events?: MetricsEventControls;
  /** The event picker's button. */
  eventsRef?: Ref<HTMLButtonElement>;
  /** The ranges offered, the full ladder unless the page is bandwidth-only
   *  (`BANDWIDTH_ONLY_RANGE_PRESETS`, w4/766). */
  presets?: RangePreset[];
  /** The service's Logs page, which the Custom picker offers as Render's
   *  Open in logs (w4/818); omitted where the service has none. */
  logsPath?: string;
}

/**
 * Render's Metrics toolbar (`ServiceMetrics`, w37/020):
 * `[time range ▾] … [Filter events N] [show-timeline toggle]`. Time is the
 * only page-level dimension — every chart reads the same range so the numbers
 * always agree; the per-card controls (Percentage/Total, Status Code,
 * Percentile) live on the cards they alter, exactly where Render puts them.
 * The range reaches back only as far as the workspace plan keeps metrics
 * (w7/m427): wider presets are disabled and the picker says which plans keep
 * more. Without `events` the toolbar is the range picker alone, as Render's
 * cron job Metrics page draws it (w3/103).
 */
export function MetricsFilters({
  resource,
  range,
  onRangeChange,
  events,
  eventsRef,
  presets,
  logsPath,
}: MetricsFiltersProps) {
  const { t } = useTranslations();
  const rangeBound = useMetricsRetentionBound(resource);
  const customLink = logsPath
    ? { label: t("metrics.openInLogs"), path: logsPath }
    : undefined;

  const timelineToggleLabel = t(
    events?.timelineShown
      ? "metrics.eventTimelineHide"
      : "metrics.eventTimelineShow",
  );

  return (
    // A preset keeps one row on a phone too: the range picker takes the left
    // and Render's events picker (icon-only on phones) and timeline toggle sit
    // at the right. A custom window has its own row there, the rest under it.
    <div className="flex flex-wrap items-center gap-3 max-sm:gap-2">
      <RangeSelect
        range={range}
        onRangeChange={onRangeChange}
        bound={rangeBound}
        presets={presets}
        customLink={customLink}
        triggerClassName={events && "max-sm:min-w-0 max-sm:flex-1"}
      />

      {events ? (
        <div className="ml-auto flex shrink-0 items-center gap-3 max-sm:gap-2">
          <EventsPicker
            items={SERVICE_METRICS_EVENT_TYPES}
            picked={events.pickedTypes}
            onChange={events.onPickedTypesChange}
            groupLabel={(group) => t(`metrics.serviceEventGroup.${group}`)}
            label={t("metrics.eventsFilterLabel")}
            triggerRef={eventsRef}
          />

          <Button
            size="sm"
            variant={events.timelineShown ? "default" : "outline"}
            className="max-lg:min-w-11 pointer-coarse:min-w-11"
            aria-pressed={events.timelineShown}
            aria-label={timelineToggleLabel}
            title={timelineToggleLabel}
            onClick={() => events.onTimelineShownChange(!events.timelineShown)}
          >
            <PanelRight aria-hidden="true" />
          </Button>
        </div>
      ) : null}
    </div>
  );
}
