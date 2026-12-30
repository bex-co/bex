import { Skeleton, SkeletonSpan } from "@/common/components/ui/skeleton";
import {
  ReservedBadge,
  ReservedText,
} from "@/common/components/reserved-skeleton";
import { SheetHeader } from "@/common/components/ui/sheet";
import { Tabs, TabsList, TabsTrigger } from "@/common/components/ui/tabs";
import { useTranslations } from "@/common/hooks/use-translations";
import { TOUCH_TARGET_HEIGHT } from "@/common/lib/touch-target";
import { cn } from "@/common/lib/utils/utils";
import type { en } from "@/i18n";
import { LogPanelSkeleton } from "@/features/logs/components/log-panel-skeleton";
import {
  DATASTORE_LOG_ACTIONS_CLASS,
  LOG_ICON_BUTTON_CLASS,
} from "@/features/logs/components/log-toolbar-layout";
import {
  SANDBOX_DRAWER_TAB_LABEL,
  SANDBOX_DRAWER_TABS,
  type ImageDrawerTab,
  type SandboxDrawerTab,
} from "@/features/sandbox-group-pages/lib/drawer-tabs";
import {
  TIMELINE_LIST,
  TIMELINE_ROW,
  TIMELINE_SUMMARY,
  TIMELINE_TIME,
} from "./event-row";

type MessageKey = keyof typeof en;

/**
 * The loading frames of a sandbox group's drawers and of their lists (w1/m658
 * t009). Each is the ready markup with its copy laid out invisibly under a
 * bar, so a drawer keeps its header, tabs and rows where they will be when the
 * data lands. The production walk found one-line "Loading" texts there that
 * grew into lists, and drawer skeletons shorter than their ready headers.
 */

/**
 * A drawer's header: the title row (32 px when it holds a menu), then the id
 * with its 32 px copy button, or the image's one-line source reference.
 */
function HeaderFrame({
  titleRow,
  subtitle,
}: {
  titleRow: "menu" | "plain";
  subtitle: "id" | "source";
}) {
  return (
    <SheetHeader className="border-b pr-12">
      <div
        className={
          titleRow === "menu"
            ? "flex min-h-8 items-center gap-2"
            : "flex min-h-6 items-center gap-2"
        }
      >
        <Skeleton className="h-5 w-40" />
        <Skeleton className="h-[22px] w-16 rounded-md" />
      </div>
      <div
        className={
          subtitle === "id" ? "flex h-8 items-center" : "flex h-4 items-center"
        }
      >
        <Skeleton className="h-3 w-44" />
      </div>
    </SheetHeader>
  );
}

/** A drawer's tab bar as its ready one, its tabs not yet usable. */
function TabsFrame<T extends string>({
  value,
  tabs,
}: {
  value: T;
  tabs: readonly { key: T; label: MessageKey }[];
}) {
  const { t } = useTranslations();
  return (
    <Tabs value={value} className="gap-0">
      <TabsList variant="underline" className="justify-start px-2">
        {/* No panel is mounted while the drawer loads, so the tabs name none
            (an aria-controls to a missing id is invalid ARIA). */}
        {tabs.map(({ key, label }) => (
          <TabsTrigger
            key={key}
            value={key}
            disabled
            aria-controls={undefined}
            className="px-3 py-2 text-sm"
          >
            {t(label)}
          </TabsTrigger>
        ))}
      </TabsList>
    </Tabs>
  );
}

/** The screen reader's word while a list loads; the frame itself is hidden. */
function LoadingStatus({ label }: { label: MessageKey }) {
  const { t } = useTranslations();
  return (
    <span role="status" className="sr-only">
      {t(label)}
    </span>
  );
}

/** One DetailRowsFrame row: its label and the height of its value. */
type DetailRowFrame = { label: MessageKey; tall?: boolean; twoLine?: boolean };

/**
 * DetailRow's box for each label: `tall` is a value with a 32 px button (a
 * copy button, Make default), `twoLine` a value over a text-xs line (a
 * timeout over its deadline).
 */
export function DetailRowsFrame({ rows }: { rows: readonly DetailRowFrame[] }) {
  const { t } = useTranslations();
  return (
    <dl className="divide-y" aria-hidden="true">
      {rows.map(({ label, tall, twoLine }) => (
        <div
          key={label}
          className="flex flex-col gap-0.5 py-2 sm:flex-row sm:items-start sm:justify-between sm:gap-4"
        >
          <dt className="text-muted-foreground relative w-fit shrink-0 text-sm">
            <ReservedText>{t(label)}</ReservedText>
          </dt>
          <dd className="flex min-w-0 flex-col text-sm sm:items-end">
            <div
              className={
                tall ? "flex h-8 items-center" : "flex h-5 items-center"
              }
            >
              <Skeleton className={tall ? "h-3 w-44" : "h-3.5 w-28"} />
            </div>
            {twoLine ? (
              <div className="flex h-4 items-center">
                <Skeleton className="h-3 w-36" />
              </div>
            ) : null}
          </dd>
        </div>
      ))}
    </dl>
  );
}

/**
 * The Events tab while its first page loads: Render's three skeleton rows
 * (`qB`, bundle `index-D8BgFBVb.js` of 2026-12-25, w8-routine/515) rather
 * than a ready card, each a card's height with its marker on the rail, a bar
 * for its title and one for its time, in a list named "Loading events" and
 * marked busy, as Render's is.
 */
export function EventsFrame() {
  const { t } = useTranslations();
  return (
    // Under the panel's top inset, where the loaded cards start.
    <div className="pt-6" data-skeleton-region="events-list">
      <ol
        className={TIMELINE_LIST}
        aria-busy="true"
        aria-label={t("sandboxGroupPages.loadingEvents")}
      >
        {[0, 1, 2].map((row) => (
          <li key={row} className={TIMELINE_ROW}>
            <div aria-hidden="true" className={TIMELINE_SUMMARY}>
              {/* Opaque under the pulsing marker, so the rail never shows
                  through it. */}
              <span className="bg-background flex size-2 shrink-0">
                <Skeleton className="size-2 rounded-full" />
              </span>
              <Skeleton className="h-3.5 w-20" />
            </div>
            <div
              aria-hidden="true"
              className={cn(TIMELINE_TIME, "flex h-5 items-center")}
            >
              <Skeleton className="h-3.5 w-16" />
            </div>
          </li>
        ))}
      </ol>
    </div>
  );
}

/** One of StartedSandboxesList's rows: a sandbox's name and its status. */
export function StartedRowsFrame() {
  const { t } = useTranslations();
  return (
    <div data-skeleton-region="started-rows">
      <LoadingStatus label="sandboxGroupPages.loading" />
      <ul className="divide-y rounded-lg border" aria-hidden="true">
        <li className="flex items-center justify-between gap-2 p-2">
          <span className="relative truncate text-sm">
            <ReservedText>{t("sandboxGroupPages.colSandbox")}</ReservedText>
          </span>
          <ReservedBadge variant="secondary">
            {t("sandboxGroupPages.statusRunning")}
          </ReservedBadge>
        </li>
      </ul>
    </div>
  );
}

/** One of the image drawer's version rows: id and status, then its source. */
function VersionRowsFrame() {
  return (
    <ul className="divide-y rounded-lg border" aria-hidden="true">
      <li className="space-y-1 p-3">
        <div className="flex items-center justify-between gap-2">
          <span className="relative font-mono text-xs">
            <span className="invisible">sbb-00000000000000000000</span>
            <SkeletonSpan />
          </span>
          <Skeleton className="h-[22px] w-16 rounded-md" />
        </div>
        <div className="text-muted-foreground flex flex-wrap gap-x-3 text-xs">
          <span className="relative">
            <span className="invisible">0000000</span>
            <SkeletonSpan />
          </span>
          <span className="relative">
            <span className="invisible">00000000000000000000</span>
            <SkeletonSpan />
          </span>
        </div>
      </li>
    </ul>
  );
}

const SANDBOX_TABS = SANDBOX_DRAWER_TABS.map((key) => ({
  key,
  label: SANDBOX_DRAWER_TAB_LABEL[key],
}));

const SANDBOX_DETAIL_ROWS = [
  { label: "sandboxGroupPages.detailSandboxId", tall: true },
  { label: "sandboxGroupPages.detailGroup" },
  { label: "sandboxGroupPages.detailPlan" },
  { label: "sandboxGroupPages.detailCreated" },
  { label: "sandboxGroupPages.detailDuration" },
  // A running sandbox's timeout sits over its deadline.
  { label: "sandboxGroupPages.detailTimeout", twoLine: true },
  { label: "sandboxGroupPages.detailIdleTimeout" },
  { label: "sandboxGroupPages.detailNetwork" },
  { label: "common.dataCenterLabel" },
  { label: "sandboxGroupPages.detailSource" },
  { label: "sandboxGroupPages.detailTrigger" },
  { label: "sandboxGroupPages.detailUser" },
] as const satisfies readonly DetailRowFrame[];

/**
 * The Details rows, with Cost directly above Duration for a caller bex-api
 * answers a sandbox's cost to (w1/m759).
 */
function sandboxDetailRows(cost: boolean) {
  return SANDBOX_DETAIL_ROWS.flatMap<DetailRowFrame>((row) =>
    cost && row.label === "sandboxGroupPages.detailDuration"
      ? [{ label: "sandboxGroupPages.detailCost" }, row]
      : [row],
  );
}

/**
 * The sandbox drawer while the sandbox loads: header, tabs, the open tab.
 * `cost` is whether the Details tab will show the sandbox's Cost.
 */
export function SandboxDrawerSkeleton({
  tab,
  cost,
}: {
  tab: SandboxDrawerTab;
  cost: boolean;
}) {
  return (
    <div data-skeleton-region="drawer-body">
      <div aria-hidden="true">
        <HeaderFrame titleRow="menu" subtitle="id" />
        <TabsFrame value={tab} tabs={SANDBOX_TABS} />
      </div>
      {/* The Events panel's own inset (EventsTab), or the tab's p-4. */}
      <div className={tab === "events" ? "px-4" : "p-4"}>
        {tab === "events" ? (
          <EventsFrame />
        ) : tab === "logs" ? (
          <SandboxLogsFrame />
        ) : tab === "shell" ? (
          <LoadingStatus label="sandboxGroupPages.shellConnecting" />
        ) : (
          <>
            <LoadingStatus label="sandboxGroupPages.loading" />
            <DetailRowsFrame rows={sandboxDetailRows(cost)} />
          </>
        )}
      </div>
    </div>
  );
}

/**
 * The Logs tab's frame (w1/m757): the explorer's toolbar (search, range, then
 * Maximize and Options, which a phone puts on the range's row above the
 * search) and the log panel at the height its lines take, status line included.
 */
function SandboxLogsFrame() {
  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center gap-3">
        <Skeleton
          className={cn(
            "h-8 min-w-56 flex-1 max-sm:basis-full",
            TOUCH_TARGET_HEIGHT,
          )}
        />
        <Skeleton
          className={cn("h-8 w-40 max-sm:order-first", TOUCH_TARGET_HEIGHT)}
        />
        <div className={DATASTORE_LOG_ACTIONS_CLASS}>
          <Skeleton className={LOG_ICON_BUTTON_CLASS} />
          <Skeleton className={LOG_ICON_BUTTON_CLASS} />
        </div>
      </div>
      <LogPanelSkeleton />
    </div>
  );
}

/** The snapshot drawer while a snapshot outside the list loads. */
export function SnapshotDrawerSkeleton() {
  const { t } = useTranslations();
  return (
    <div data-skeleton-region="drawer-body">
      <div aria-hidden="true">
        <HeaderFrame titleRow="plain" subtitle="id" />
      </div>
      <div className="space-y-6 p-4">
        <section className="space-y-2">
          <h3
            className="relative w-fit text-sm font-semibold"
            aria-hidden="true"
          >
            <ReservedText>{t("sandboxGroupPages.tabDetails")}</ReservedText>
          </h3>
          <DetailRowsFrame
            rows={[
              { label: "sandboxGroupPages.detailType" },
              { label: "sandboxGroupPages.detailResourceConstraint" },
              { label: "sandboxGroupPages.colSourceSandbox" },
              { label: "sandboxGroupPages.colSize" },
              { label: "sandboxGroupPages.colCaptured" },
              { label: "sandboxGroupPages.detailLifecycle" },
              { label: "sandboxGroupPages.colExpires" },
            ]}
          />
        </section>
        <section className="space-y-2">
          <h3
            className="relative w-fit text-sm font-semibold"
            aria-hidden="true"
          >
            <ReservedText>{t("sandboxGroupPages.navSandboxes")}</ReservedText>
          </h3>
          <StartedRowsFrame />
        </section>
      </div>
    </div>
  );
}

const IMAGE_TABS = [
  { key: "versions", label: "sandboxGroupPages.tabVersions" },
  { key: "details", label: "sandboxGroupPages.tabDetails" },
  { key: "sandboxes", label: "sandboxGroupPages.navSandboxes" },
] as const satisfies readonly { key: ImageDrawerTab; label: MessageKey }[];

/** The image drawer while its versions load: header, tabs, the open tab. */
export function ImageDrawerSkeleton({ tab }: { tab: ImageDrawerTab }) {
  return (
    <div data-skeleton-region="drawer-body">
      <div aria-hidden="true">
        <HeaderFrame titleRow="menu" subtitle="source" />
        <TabsFrame value={tab} tabs={IMAGE_TABS} />
      </div>
      <div className="p-4">
        {tab !== "sandboxes" ? (
          <LoadingStatus label="sandboxGroupPages.loading" />
        ) : null}
        {tab === "versions" ? (
          <VersionRowsFrame />
        ) : tab === "details" ? (
          <DetailRowsFrame
            rows={[
              { label: "sandboxGroupPages.detailLatestAvailable" },
              { label: "sandboxGroupPages.detailImageSource" },
              { label: "sandboxGroupPages.detailImage" },
              { label: "sandboxGroupPages.detailDigest" },
              { label: "sandboxGroupPages.detailVersionId" },
            ]}
          />
        ) : (
          <StartedRowsFrame />
        )}
      </div>
    </div>
  );
}
