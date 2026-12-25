import type { ReactNode } from "react";
import { ReservedText } from "@/common/components/reserved-skeleton";
import { Region } from "@/common/components/skeleton-frame";
import { Skeleton } from "@/common/components/ui/skeleton";
import { useTranslations } from "@/common/hooks/use-translations";
import { cn } from "@/common/lib/utils/utils";

/** Render's event timeline on a Metrics page: its panel, headed by its title,
 *  while it lists the events. `EventTimelinePanel` and its loading frame lay
 *  themselves out in these. */
export const EVENT_TIMELINE_PANEL_CLASS =
  "flex w-[320px] flex-col overflow-hidden rounded-md border bg-background";
export const EVENT_TIMELINE_LIST_CLASS =
  "max-h-[calc(100vh-12rem)] min-h-[220px]";
export const EVENT_TIMELINE_HEADER_CLASS =
  "flex h-14 shrink-0 items-center justify-between border-b px-4";
export const EVENT_TIMELINE_TITLE_CLASS = "text-base font-semibold";

/** Where a loading frame draws the panel: beside the charts, in a page whose
 *  `@container/charts` is wide enough to open with it (`TIMELINE_OPEN_FROM`). */
export const EVENT_TIMELINE_PENDING_CLASS =
  "hidden self-start @min-[920px]/charts:block";

/** Render's skeleton of the list, until the window's events are read: a day
 *  over three events. */
export function EventTimelineRowsSkeleton() {
  return (
    <>
      <div className="flex h-9 items-center border-b px-4 py-2">
        <Skeleton className="h-4 w-32" />
      </div>
      {[0, 1, 2].map((i) => (
        <div key={i} className="flex items-center gap-4 border-b px-4 py-2.5">
          <Skeleton className="h-4 w-16" />
          <Skeleton className="h-4 w-full" />
        </div>
      ))}
    </>
  );
}

/** The panel in a page's loading frame. */
function EventTimelineSkeleton() {
  const { t } = useTranslations();
  return (
    <div className={cn(EVENT_TIMELINE_PANEL_CLASS, EVENT_TIMELINE_LIST_CLASS)}>
      <div className={EVENT_TIMELINE_HEADER_CLASS}>
        <span className={cn(EVENT_TIMELINE_TITLE_CLASS, "relative")}>
          <ReservedText>{t("metrics.eventsTitle")}</ReservedText>
        </span>
      </div>
      <EventTimelineRowsSkeleton />
    </div>
  );
}

/** A page's charts in its loading frame, with the event timeline beside them
 *  where the page opens it. */
export function ChartsRowSkeleton({
  timeline = true,
  children,
}: {
  /** Whether the page has a timeline at all. */
  timeline?: boolean;
  children: ReactNode;
}) {
  return (
    <div className="@container/charts">
      <div className="flex gap-6">
        <div className="min-w-0 flex-1 space-y-6">{children}</div>
        {timeline ? (
          <Region
            name="event-timeline"
            className={EVENT_TIMELINE_PENDING_CLASS}
          >
            <EventTimelineSkeleton />
          </Region>
        ) : null}
      </div>
    </div>
  );
}
