import { Fragment, useMemo, useState } from "react";
import { Link } from "@tanstack/react-router";
import { toast } from "sonner";
import { Button } from "@/common/components/ui/button";
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
} from "@/common/components/ui/sheet";
import {
  Tabs,
  TabsContent,
  TabsList,
  TabsTrigger,
} from "@/common/components/ui/tabs";
import { ConfirmDialog } from "@/common/components/confirm-dialog";
import { LocalDate, LocalDateTime } from "@/common/components/local-time";
import { dataCenterLabel } from "@/common/lib/data-center";
import { useIsHydrated } from "@/common/hooks/use-is-hydrated";
import { withSupport } from "@/common/lib/with-support";
import { useTranslations } from "@/common/hooks/use-translations";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import {
  useSandboxDetails,
  useSandboxEvents,
  useSuspendSandboxes,
  useTerminateSandboxes,
  type SandboxDetail,
  type SandboxRow,
} from "@/features/sandbox-group-pages/hooks/use-group-pages";
import { useSandboxGroupDetail } from "@/features/sandbox-group-pages/lib/group-detail";
import {
  formatSandboxCost,
  formatSeconds,
  isEndedSandbox,
  startedByLabel,
  timelineDayKey,
} from "@/features/sandbox-group-pages/lib/sandbox-view";
import {
  DetailRow,
  IdWithCopy,
  LoadError,
  SandboxActionsMenu,
  SandboxDuration,
} from "./parts";
import { SandboxStatus } from "./sandbox-status";
import {
  SuspendSandboxesDialog,
  type SuspendTarget,
} from "./suspend-sandboxes-dialog";
import { EventsFrame, SandboxDrawerSkeleton } from "./drawer-frames";
import {
  SANDBOX_DRAWER_TAB_LABEL,
  SANDBOX_DRAWER_TABS,
  type SandboxDrawerTab,
} from "@/features/sandbox-group-pages/lib/drawer-tabs";
import { sandboxLogRange } from "@/features/sandbox-group-pages/lib/sandbox-logs";
import { foldTimeline } from "@/features/sandbox-group-pages/lib/sandbox-timeline";
import { SandboxLogViewer } from "@/features/logs/components/datastore-log-viewer";
import {
  datastoreLogSearchProps,
  type DatastoreLogSearch,
} from "@/features/logs/lib/datastore-log-search";
import type { LogRange } from "@/features/logs/lib/log-range";
import { ExecutionEvent } from "./execution-event";
import { SandboxShellTab } from "./sandbox-shell-tab";
import { TIMELINE_LIST, TimelineDateDivider } from "./event-row";
import {
  SandboxLifecycleEventRow,
  SandboxSnapshotEventRow,
} from "./sandbox-event-details";

/** The open drawer's Logs tab state, the URL's log keys (w1/m757). */
export interface SandboxLogsState {
  search: DatastoreLogSearch;
  /** Merges a patch into the URL's log keys. */
  onChange: (patch: DatastoreLogSearch) => void;
  /** Opens the Logs tab on a range: an execution's View in logs. */
  onView: (range: LogRange) => void;
}

/**
 * Render's sandbox details drawer (w1/m658): the sandbox's name and id, its
 * status, Suspend sandbox (while it runs, w3/m749) and Terminate sandbox in
 * its menu, and Render's tabs in its order: Events, Logs (w1/m757), Shell
 * (w8-routine/m991), which an ended sandbox does not show, and Details. A
 * snapshot opens from the event that took it, as on Render (w8-routine/503).
 */
export function SandboxDrawer({
  sandboxId,
  tab,
  onTabChange,
  onClose,
  onChanged,
  logs,
}: {
  sandboxId: string;
  tab: SandboxDrawerTab;
  onTabChange: (tab: SandboxDrawerTab) => void;
  onClose: () => void;
  /** The sandbox was suspended or terminated from here: the list re-reads. */
  onChanged: () => void;
  logs: SandboxLogsState;
}) {
  const { t } = useTranslations();
  const { group } = useSandboxGroupDetail();
  const { sandbox, loading, notFound, error, refetch } = useSandboxDetails(
    sandboxId,
    group.ownerId,
  );
  const { terminate, pending } = useTerminateSandboxes(group.ownerId);
  const { suspend, pending: suspendPending } = useSuspendSandboxes(
    group.ownerId,
  );
  // bex-api lets a caller with can_operate suspend; the item is absent for
  // anyone else, as on Render, and while the grant is unknown. It answers a
  // sandbox's cost to a caller with can_view_billing, so the Details frame
  // keeps the Cost row for them, and while the grant is unknown (w1/m759).
  const {
    canOperate,
    canViewBilling,
    loading: capabilitiesLoading,
    denied,
  } = useCapabilities();
  // A sandbox's output is logs: Render shows the Logs tab disabled to a
  // member without its logs permission (bex's can_view_logs), and a Logs
  // link opens Events for them.
  const logsDenied = denied("can_view_logs");
  // An ended sandbox has no Shell tab, and a Shell link opens its Events.
  const ended = sandbox ? isEndedSandbox(sandbox.status) : false;
  const tabs = ended
    ? SANDBOX_DRAWER_TABS.filter((key) => key !== "shell")
    : SANDBOX_DRAWER_TABS;
  const shownTab =
    (tab === "logs" && logsDenied) || (tab === "shell" && ended)
      ? "events"
      : tab;
  const [confirming, setConfirming] = useState(false);
  // The suspend confirmation and the sandbox it names, kept while it closes.
  const [suspendDialog, setSuspendDialog] = useState<{
    open: boolean;
    targets: SuspendTarget[];
  }>({ open: false, targets: [] });
  // The expanded entries in Events, kept while another tab shows, as
  // Render keeps them (w1/225).
  const [openEvents, setOpenEvents] = useState<ReadonlySet<string>>(
    () => new Set(),
  );
  const toggleEvent = (id: string) =>
    setOpenEvents((prev) => {
      const next = new Set(prev);
      if (!next.delete(id)) next.add(id);
      return next;
    });
  const inGroup = sandbox && sandbox.sandboxGroupId === group.id;

  const runTerminate = async () => {
    const failed = await terminate([sandboxId]);
    setConfirming(false);
    if (failed.length > 0) {
      toast.error(t("sandboxGroupPages.terminateFailed", { count: 1 }));
      return;
    }
    toast.success(t("sandboxGroupPages.terminateStarted", { count: 1 }));
    void refetch();
    onChanged();
  };

  return (
    <Sheet open onOpenChange={(open) => !open && onClose()}>
      <SheetContent
        side="right"
        className="w-full gap-0 overflow-y-auto sm:max-w-xl"
        data-route-skeleton={!sandbox ? "sandbox-drawer" : undefined}
      >
        {loading ? (
          <>
            <SheetTitle className="sr-only">{sandboxId}</SheetTitle>
            <SandboxDrawerSkeleton
              tab={shownTab}
              cost={canViewBilling || capabilitiesLoading}
            />
          </>
        ) : error ? (
          <div className="p-4 pr-12">
            <SheetTitle className="sr-only">{sandboxId}</SheetTitle>
            <LoadError
              title={t("sandboxGroupPages.loadSandboxError")}
              onRetry={() => void refetch()}
            />
          </div>
        ) : notFound || !inGroup ? (
          <SheetHeader>
            <SheetTitle>{t("sandboxGroupPages.sandboxGoneTitle")}</SheetTitle>
            <SheetDescription>
              {t("sandboxGroupPages.sandboxGoneDescription", { id: sandboxId })}
            </SheetDescription>
          </SheetHeader>
        ) : (
          <>
            <SheetHeader className="border-b pr-12">
              {/* The menu's 32 px whether or not the sandbox still has one,
                  so the header keeps its height when the sandbox ends. */}
              <div className="flex min-h-8 items-center gap-2">
                <SheetTitle className="truncate">
                  {sandbox.name ?? sandbox.id}
                </SheetTitle>
                <SandboxStatus sandbox={sandbox} />
                <SandboxActionsMenu
                  className="ml-auto"
                  status={sandbox.status}
                  canSuspend={canOperate}
                  onSuspend={() =>
                    setSuspendDialog({
                      open: true,
                      targets: [{ id: sandbox.id, name: sandbox.name }],
                    })
                  }
                  onTerminate={() => setConfirming(true)}
                />
              </div>
              <SheetDescription asChild>
                <div>
                  <IdWithCopy
                    id={sandbox.id}
                    label={t("sandboxGroupPages.copySandboxId")}
                  />
                </div>
              </SheetDescription>
            </SheetHeader>
            <Tabs
              value={shownTab}
              onValueChange={(value) => onTabChange(value as SandboxDrawerTab)}
              className="gap-0"
            >
              <TabsList variant="underline" className="justify-start px-2">
                {tabs.map((key) => (
                  <TabsTrigger
                    key={key}
                    value={key}
                    disabled={key === "logs" && logsDenied}
                    className="px-3 py-2 text-sm"
                  >
                    {t(SANDBOX_DRAWER_TAB_LABEL[key])}
                  </TabsTrigger>
                ))}
              </TabsList>
              <TabsContent value="events" className="p-4">
                <EventsTab
                  sandbox={sandbox}
                  ownerId={group.ownerId}
                  openEvents={openEvents}
                  onToggleEvent={toggleEvent}
                  onViewLogs={logsDenied ? undefined : logs.onView}
                />
              </TabsContent>
              <TabsContent value="logs" className="p-4">
                <LogsTab sandbox={sandbox} logs={logs} />
              </TabsContent>
              <TabsContent value="shell" className="p-4">
                <SandboxShellTab sandbox={sandbox} groupId={group.id} />
              </TabsContent>
              <TabsContent value="details" className="p-4">
                <DetailsTab sandbox={sandbox} />
              </TabsContent>
            </Tabs>
          </>
        )}
        <ConfirmDialog
          open={confirming}
          onOpenChange={setConfirming}
          title={t("sandboxGroupPages.terminateTitle", { count: 1 })}
          description={t("sandboxGroupPages.terminateDescription", {
            count: 1,
          })}
          confirmLabel={t("sandboxGroupPages.terminateConfirm")}
          destructive
          pending={pending}
          closeOnConfirm={false}
          onConfirm={() => void runTerminate()}
        />
        <SuspendSandboxesDialog
          open={suspendDialog.open}
          targets={suspendDialog.targets}
          suspend={suspend}
          pending={suspendPending}
          onOpenChange={(open) =>
            setSuspendDialog((prev) => ({ ...prev, open }))
          }
          onTargetsChange={(targets) =>
            setSuspendDialog((prev) => ({ ...prev, targets }))
          }
          onSettled={() => {
            // The drawer then reads Suspending, and the list behind it too.
            void refetch();
            onChanged();
          }}
        />
      </SheetContent>
    </Sheet>
  );
}

/**
 * The sandbox's command output (w1/m757): Render's log explorer over the
 * sandbox's group narrowed to the sandbox, on Live tail while the sandbox
 * has not ended and on its run once it has, unless the URL names a range.
 */
function LogsTab({
  sandbox,
  logs,
}: {
  sandbox: SandboxRow;
  logs: SandboxLogsState;
}) {
  const { group } = useSandboxGroupDetail();
  const props = datastoreLogSearchProps(logs.search, logs.onChange);
  return (
    <SandboxLogViewer
      group={group.id}
      sandbox={sandbox.id}
      range={logs.search.range ? props.range : sandboxLogRange(sandbox)}
      onRangeChange={props.onRangeChange}
      // A sandbox line has no instance: a Render link's INSTANCE is dropped.
      filters={{ ...props.filters, instance: "" }}
      onFiltersChange={props.onFiltersChange}
    />
  );
}

function EventsTab({
  sandbox,
  ownerId,
  openEvents,
  onToggleEvent,
  onViewLogs,
}: {
  sandbox: SandboxRow;
  ownerId: string;
  /** Expanded event ids. */
  openEvents: ReadonlySet<string>;
  onToggleEvent: (id: string) => void;
  /** Opens the Logs tab on a command's run; absent without logs access. */
  onViewLogs?: (range: LogRange) => void;
}) {
  const { t } = useTranslations();
  const hydrated = useIsHydrated();
  const { group } = useSandboxGroupDetail();
  const events = useSandboxEvents(sandbox.id, ownerId, sandbox.status);
  const startedAt = sandbox.createdAt ?? sandbox.startedAt;
  // Every loaded page at once, so a start that Load earlier events brings
  // folds into the end already shown (w8-routine/m994).
  const cards = useMemo(
    () => foldTimeline(events.events, sandbox.createdAt),
    [events.events, sandbox.createdAt],
  );
  if (events.loading) return <EventsFrame />;
  if (events.error) {
    return <p className="text-sm">{t("sandboxGroupPages.loadEventsError")}</p>;
  }
  if (events.events.length === 0) {
    return (
      <p className="text-muted-foreground text-sm">
        {t("sandboxGroupPages.noEvents")}
      </p>
    );
  }
  return (
    <div className="space-y-3">
      <ol className={TIMELINE_LIST}>
        {cards.map(({ event, lifecycle }, index) => {
          const previous = cards[index - 1]?.event;
          const newDay =
            !previous ||
            timelineDayKey(previous.timestamp, hydrated) !==
              timelineDayKey(event.timestamp, hydrated);
          const row = {
            startedAt,
            open: openEvents.has(event.id),
            onToggle: () => onToggleEvent(event.id),
          };
          return (
            <Fragment key={event.id}>
              {newDay && (
                <TimelineDateDivider>
                  <LocalDate value={event.timestamp} />
                </TimelineDateDivider>
              )}
              {event.__typename === "SandboxExecutionEvent" && (
                <ExecutionEvent
                  {...row}
                  event={event}
                  onViewLogs={onViewLogs}
                />
              )}
              {event.__typename === "SandboxLifecycleEvent" && lifecycle && (
                <SandboxLifecycleEventRow
                  {...row}
                  event={event}
                  card={lifecycle}
                />
              )}
              {event.__typename === "SandboxSnapshotEvent" && (
                <SandboxSnapshotEventRow
                  {...row}
                  event={event}
                  groupId={group.id}
                />
              )}
            </Fragment>
          );
        })}
      </ol>
      {events.hasMore ? (
        <Button
          size="sm"
          variant="outline"
          disabled={events.loadingEarlier}
          onClick={() => void events.loadEarlier()}
        >
          {events.loadingEarlier
            ? t("sandboxGroupPages.loadingEarlierEvents")
            : t("sandboxGroupPages.loadEarlierEvents")}
        </Button>
      ) : null}
      {events.earlierError ? (
        <p className="text-sm">{t("sandboxGroupPages.loadEventsError")}</p>
      ) : null}
    </div>
  );
}

function DetailsTab({ sandbox }: { sandbox: SandboxDetail }) {
  const { t, i18n } = useTranslations();
  const { group } = useSandboxGroupDetail();
  const off = t("sandboxGroupPages.off");
  const policy = sandbox.networkPolicy?.type;
  const policyKey =
    policy === "deny-all"
      ? "sandboxGroupPages.networkDenyAll"
      : policy === "allow-list"
        ? "sandboxGroupPages.networkAllowList"
        : "sandboxGroupPages.networkAllowAll";
  const trigger = startedByLabel(sandbox.trigger);
  return (
    <dl className="divide-y">
      <DetailRow label={t("sandboxGroupPages.detailSandboxId")}>
        <IdWithCopy
          id={sandbox.id}
          label={t("sandboxGroupPages.copySandboxId")}
        />
      </DetailRow>
      <DetailRow label={t("sandboxGroupPages.detailGroup")}>
        {group.name}
      </DetailRow>
      <DetailRow label={t("sandboxGroupPages.detailPlan")}>
        {sandbox.planSpec
          ? t("sandboxGroupPages.planSize", {
              plan: sandbox.planSpec.name,
              cpus: sandbox.planSpec.cpus ?? "—",
              memory: sandbox.planSpec.memoryGb ?? "—",
            })
          : (sandbox.plan ?? "—")}
      </DetailRow>
      <DetailRow label={t("sandboxGroupPages.detailCreated")}>
        <LocalDateTime value={sandbox.createdAt} />
      </DetailRow>
      {sandbox.endedAt ? (
        <DetailRow label={t("sandboxGroupPages.detailEnded")}>
          <LocalDateTime value={sandbox.endedAt} />
        </DetailRow>
      ) : null}
      {sandbox.cost ? (
        // What the bill charges the sandbox so far, where Render's drawer
        // puts its Cost: after Plan, above Duration (w1/m759). bex-api
        // answers null to a caller who cannot read billing.
        <DetailRow label={t("sandboxGroupPages.detailCost")}>
          {formatSandboxCost(sandbox.cost, i18n.language)}
        </DetailRow>
      ) : null}
      <DetailRow label={t("sandboxGroupPages.detailDuration")}>
        <SandboxDuration sandbox={sandbox} />
      </DetailRow>
      <DetailRow label={t("sandboxGroupPages.detailTimeout")}>
        {formatSeconds(sandbox.timeoutSeconds, off)}
        {sandbox.timeoutAt ? (
          <span className="text-muted-foreground block text-xs">
            <LocalDateTime value={sandbox.timeoutAt} />
          </span>
        ) : null}
      </DetailRow>
      <DetailRow label={t("sandboxGroupPages.detailIdleTimeout")}>
        {formatSeconds(sandbox.idleTimeoutSeconds, off)}
      </DetailRow>
      <DetailRow label={t("sandboxGroupPages.detailNetwork")}>
        {t(policyKey)}
        {policy === "allow-list" && sandbox.networkPolicy?.rules?.length ? (
          <span className="text-muted-foreground block font-mono text-xs">
            {sandbox.networkPolicy.rules.map((r) => r.domain).join(", ")}
          </span>
        ) : null}
      </DetailRow>
      {/* Where it runs, in place of Render's Region (ADR128, w10/m1021). */}
      <DetailRow label={t("common.dataCenterLabel")}>
        {sandbox.dataCenter ? dataCenterLabel(sandbox.dataCenter, t) : "—"}
      </DetailRow>
      <DetailRow label={t("sandboxGroupPages.detailSource")}>
        {sandbox.sourceSnapshotId ? (
          <Link
            to="/sandbox-groups/$sandboxGroupId/snapshots"
            params={{ sandboxGroupId: group.id }}
            search={{ snapshot: sandbox.sourceSnapshotId }}
            className="text-primary hover:underline"
          >
            {t("sandboxGroupPages.goToSnapshot")}
          </Link>
        ) : sandbox.sourceBuildId ? (
          <span>
            {t("sandboxGroupPages.importedImage")}{" "}
            {sandbox.sourceBuild?.name ? (
              <Link
                to="/sandbox-groups/$sandboxGroupId/images"
                params={{ sandboxGroupId: group.id }}
                search={{ image: sandbox.sourceBuild.name }}
                className="text-primary hover:underline"
              >
                {t("sandboxGroupPages.goToImage")}
              </Link>
            ) : (
              <span className="font-mono text-xs">{sandbox.sourceBuildId}</span>
            )}
          </span>
        ) : (
          t("sandboxGroupPages.baseImage")
        )}
      </DetailRow>
      <DetailRow label={t("sandboxGroupPages.detailTrigger")}>
        {trigger ? t(trigger) : "—"}
      </DetailRow>
      {sandbox.source?.__typename === "SandboxEmailSource" ? (
        <DetailRow label={t("sandboxGroupPages.detailUser")}>
          {sandbox.source.email}
        </DetailRow>
      ) : null}
      {sandbox.errorReason ? (
        // bex reports UNKNOWN alone: it does not record why a sandbox errored.
        <DetailRow label={t("sandboxGroupPages.detailError")}>
          {withSupport((values) => t("sandboxGroupPages.errorUnknown", values))}
        </DetailRow>
      ) : null}
    </dl>
  );
}
