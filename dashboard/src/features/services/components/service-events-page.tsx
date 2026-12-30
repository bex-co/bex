import { SeparatedMeta } from "@/common/components/separated-meta";
import { STRETCHED_LINK_CLASS } from "@/common/lib/stretched-link";
import {
  aroundPlaceholder,
  PLACEHOLDER_SENTINEL,
} from "@/common/lib/i18n-placeholder";
import { CommitSha } from "@/features/deploys/components/commit-sha";
import { useId, useMemo, useRef, useState, type ReactNode } from "react";
import { Link, useNavigate } from "@tanstack/react-router";
import {
  Activity,
  AlertCircle,
  ChevronRight,
  History,
  ListFilter,
  RefreshCcw,
  type LucideIcon,
} from "lucide-react";
import {
  useTranslations,
  type Translate,
} from "@/common/hooks/use-translations";
import { isViewerEmail, useViewerEmail } from "@/common/hooks/use-viewer-email";
import { ActivityGate } from "@/features/capabilities/components/activity-gate";
import { useWorkspaceSubjectLabel } from "@/common/hooks/use-workspace-subject-label";
import { UserAvatar } from "@/features/avatars/components/avatar";
import { EventIcon } from "@/features/events/components/event-icon";
import { EventDeployTrigger } from "@/features/events/components/event-deploy-trigger";
import {
  eventIconClass,
  lifecycleStatusVariant,
} from "@/features/events/lib/event-presentation";
import { Card } from "@/common/components/ui/card";
import { Badge } from "@/common/components/ui/badge";
import { ClearFilters } from "@/common/components/clear-filters";
import { LoadMore } from "@/common/components/load-more";
import { Button } from "@/common/components/ui/button";
import { Skeleton } from "@/common/components/ui/skeleton";
import { useServer } from "@/features/services/hooks/use-server";
import { useServiceInstances } from "@/features/services/hooks/use-service-instances";
import { isStaticSite } from "@/features/services/lib/service-type";
import { useBuildSources } from "@/features/services/hooks/use-build-sources";
import { useInstanceTypes } from "@/features/services/hooks/use-instance-types";
import { useProjects } from "@/features/projects/hooks/use-projects";
import { useEnvironments } from "@/features/environments/hooks/use-environments";
import {
  useServiceBase,
  type ServiceBase,
} from "@/features/services/lib/service-base";
import { showsFreeSpinDownNotice } from "@/features/services/lib/auto-sleep";
import { FreeSpinDownNotice } from "@/features/services/components/free-service-notices";
import { RepoEmptyNotice } from "@/features/services/components/repo-empty-notice";
import { useLocalDateTime } from "@/common/hooks/use-local-date";
import { useIsHydrated } from "@/common/hooks/use-is-hydrated";
import {
  formatMediumDate,
  formatMediumDateTime,
  formatMonthDay,
  formatMonthDayTime,
  formatTimeAgo,
  formatTimeToMinute,
} from "@/common/lib/format";
import { useNow } from "@/common/hooks/use-now";
import { cn } from "@/common/lib/utils/utils";
import { quotedName } from "@/common/lib/utils/shown-name";
import {
  EVENT_ACTIONS_CELL,
  EVENT_BODY_CELL,
  EVENT_CHEVRON_CELL,
  EVENT_FOOTER_CLASS,
  EVENT_ICON_CELL,
  EVENT_ROW_CLASS,
  EVENT_TIME_CELL,
  EVENT_TITLE_CELL,
  EVENT_TOOLBAR_CLASS,
} from "@/features/events/lib/event-row-layout";
import {
  deployStatusVariant as statusVariant,
  deployFilterStatusKey as statusKey,
  deployEndedStatus,
  preDeployStatusKey as preDeployKey,
  isCancelableDeployStatus,
  offersDashboardRollback,
} from "@/features/deploys/lib/deploy-status";
import { DeployActions } from "@/features/deploys/components/deploy-actions";
import {
  deploySubject,
  formatDeployDuration,
} from "@/features/deploys/lib/deploy-presentation";
import { useGoneBuilds } from "@/features/deploys/hooks/use-gone-builds";
import {
  autoDeployDisabledReasonKey,
  eventReasonKey,
  evictionReason,
  healthCheckResult,
  redeployTriggerKey,
  restartExitKey,
} from "@/features/services/lib/event-reason";
import { formatInstanceMemory } from "@/features/services/lib/instance-type";
import { DeployCancelText } from "@/features/deploys/components/deploy-cancel-text";
import { DeployFailureReason } from "@/features/deploys/components/deploy-failure-reason";
import { toDeployUser } from "@/features/deploys/hooks/use-deploy";
import { toDeployReasonTemplate } from "@/features/deploys/lib/deploy-reason";
import {
  useServiceEvents,
  type ServiceEventView,
} from "@/features/events/hooks/use-service-events";
import { ServiceEventFilter } from "@/features/events/components/service-event-filter";
import { InstanceDebugMenu } from "@/features/events/components/instance-debug-menu";
import { debuggableFailedInstance } from "@/features/events/lib/instance-debug-links";
import {
  CATALOG_TYPES,
  eventTypesHiddenBy,
  eventTypesQueryFor,
  maintenanceModeTitleKey,
  SERVICE_EVENT_TYPES,
  serviceEventLabelKey,
} from "@/features/events/service-event-catalog";
import { ServiceEventRowsSkeleton } from "@/common/components/route-skeletons";
import { EmailText } from "@/common/components/email-address";

type EventDetails = ServiceEventView["details"];

const FIRST_TRIGGER_TITLES: Partial<Record<string, Parameters<Translate>[0]>> =
  {
    deploy_started: "services.eventsTypeFirstDeployStarted",
    build_started: "services.eventsTypeFirstBuildStarted",
    pipeline_minutes_exhausted: "services.eventsTypeFirstBuildBlocked",
  };

/** The titles that name their group or domain, by event type. */
const NAMED_TITLES: Partial<
  Record<
    string,
    { key: string; name: (d: EventDetails) => string | null | undefined }
  >
> = {
  env_group_linked: {
    key: "services.eventsEnvGroupLinkedNamed",
    name: (d) => d?.envGroupName,
  },
  env_group_unlinked: {
    key: "services.eventsEnvGroupUnlinkedNamed",
    name: (d) => d?.envGroupName,
  },
  custom_domain_added: {
    key: "services.eventsCustomDomainAddedNamed",
    name: (d) => d?.domain,
  },
  custom_domain_removed: {
    key: "services.eventsCustomDomainRemovedNamed",
    name: (d) => d?.domain,
  },
  custom_domain_verified: {
    key: "services.eventsCustomDomainVerifiedNamed",
    name: (d) => d?.domain,
  },
};

interface ServiceEventsPageProps {
  serviceId: string;
  /** Render's `et`: the types the filter opens showing (parseEventsSearch). */
  eventTypes?: string;
}

/** The Events tab, behind the role's service-activity gate (w9/m621). */
export function ServiceEventsPage(props: ServiceEventsPageProps) {
  return (
    <ActivityGate>
      <ServiceEventsFeed {...props} />
    </ActivityGate>
  );
}

function ServiceEventsFeed({ serviceId, eventTypes }: ServiceEventsPageProps) {
  const { t } = useTranslations();
  const viewerEmail = useViewerEmail();
  // The service's createdAt bounds the history and autoDeploy words the
  // auto-deploy events; a cron job's runs have their own Runs page (w2/m360).
  const { service } = useServer(serviceId, { poll: false });
  const rollbackOffered = offersDashboardRollback(service?.type);
  // Hidden, not selected (w6/m122): seeding from the catalog made the feed render
  // `events ∩ catalog`, so any type the backend emits that the catalog omits was
  // invisible AND — the option list being catalog-derived too — unselectable. An
  // empty exclusion set shows whatever the API returned. Render's `?et=` seeds
  // the filter and stays synced in the URL as it changes (w3/m707, w3/160).
  const [hiddenTypes, setHiddenTypes] = useState<Set<string>>(() =>
    eventTypesHiddenBy(eventTypes),
  );
  const [prevRoute, setPrevRoute] = useState({ serviceId, eventTypes });
  if (
    prevRoute.serviceId !== serviceId ||
    prevRoute.eventTypes !== eventTypes
  ) {
    setPrevRoute({ serviceId, eventTypes });
    // Re-seed on a service change or an external URL change; skip our own
    // writes so zero-selected (which deletes `et`, matching Render) stays put.
    if (
      prevRoute.serviceId !== serviceId ||
      eventTypesQueryFor(hiddenTypes) !== eventTypes
    ) {
      setHiddenTypes(eventTypesHiddenBy(eventTypes));
    }
  }
  const navigate = useNavigate();
  const changeHiddenTypes = (next: Set<string>) => {
    setHiddenTypes(next);
    const nextEt = eventTypesQueryFor(next);
    if (nextEt === eventTypes) return;
    void navigate({
      to: ".",
      search: (prev: Record<string, unknown>) => ({ ...prev, et: nextEt }),
      replace: true,
    });
  };
  const [historyWindow] = useState(() => {
    const end = Date.now();
    return {
      startTime: new Date(end - 720 * 60 * 60 * 1000).toISOString(),
      endTime: new Date(end).toISOString(),
    };
  });
  const goneBuilds = useGoneBuilds(serviceId);
  const rows = useRef<HTMLDivElement>(null);
  const filter = useRef<HTMLButtonElement>(null);
  const { events, loading, loadingMore, hasMore, error, refetch, loadMore } =
    useServiceEvents(serviceId, {
      limit: 20,
      live: true,
      ...historyWindow,
      historyStartTime: service?.createdAt ?? undefined,
      windowHours: 720,
    });

  const finishedDeployIds = new Set(
    events
      .filter((event) => event.type === "deploy_ended")
      .map((event) => event.details?.deployId)
      .filter((id): id is string => !!id),
  );
  const visibleEvents = events.filter(
    (event) => !hiddenTypes.has(event.type ?? ""),
  );
  // Running instances for Instance failed rows' Debug -> SSH item (w3/162).
  // Skipped on feeds with no visible per-instance failure or on static sites.
  const isStatic = service != null && isStaticSite(service);
  const hasInstanceFailure =
    !isStatic &&
    visibleEvents.some(
      (event) =>
        debuggableFailedInstance(
          event.type,
          event.details?.instanceId,
          serviceId,
        ) !== null,
    );
  const { instances: runningInstances } = useServiceInstances(serviceId, {
    skip: !hasInstanceFailure,
  });
  const runningInstanceSet = useMemo(
    () => new Set(runningInstances.map((instance) => instance.id)),
    [runningInstances],
  );
  // Types the feed carries that this build's catalog has no entry for. They
  // already render (the filter is fail-open and serviceEventLabelKey falls back
  // to the generic label); listing them here also makes them de-selectable. A
  // row with a missing/empty type stays permanently visible rather than becoming
  // a nameless checkbox — an absent type is not a vocabulary member to filter on.
  const uncataloguedTypes = useMemo(
    () =>
      [
        ...new Set(
          events
            .map((event) => event.type ?? "")
            .filter((type) => type !== "" && !CATALOG_TYPES.has(type)),
        ),
      ].sort(),
    [events],
  );

  const filtered = hiddenTypes.size > 0;
  // Every known type is hidden, which the filtered-to-nothing state names
  // rather than suggesting more types it has none of. Older history can still
  // bring a type nobody hid, so Load older stays.
  const noTypeSelected =
    filtered &&
    [...SERVICE_EVENT_TYPES, ...uncataloguedTypes].every((type) =>
      hiddenTypes.has(type),
    );
  // How much the feed holds: the loaded count, a floor ("20+") while older
  // events remain (w4/700), and how many of them a filter leaves showing.
  const loadedTotal = hasMore ? `${events.length}+` : String(events.length);
  const countText = filtered
    ? t("services.eventsShownOf", {
        shown: visibleEvents.length,
        total: loadedTotal,
      })
    : t(hasMore ? "services.eventsCountAtLeast" : "services.eventsCount", {
        count: events.length,
      });

  const firstLoad = loading && events.length === 0;
  const retryButton = (
    <Button variant="outline" size="sm" onClick={() => void refetch()}>
      <RefreshCcw className="size-3.5" aria-hidden="true" />
      {t("services.eventsRetry")}
    </Button>
  );

  const feed = (
    <Card className="gap-0 overflow-hidden py-0">
      {/* The tab's name is the heading above; the feed opens on what it
          holds and the filter, on one line at every width. An empty or
          unread feed has neither, so its state stands alone. */}
      {!firstLoad && events.length === 0 ? null : (
        <div className={EVENT_TOOLBAR_CLASS}>
          {loading && events.length === 0 ? (
            // The count's slot while the first page loads.
            <Skeleton className="h-4 w-36" />
          ) : (
            <p className="text-muted-foreground text-sm" aria-live="polite">
              {countText}
            </p>
          )}
          <ServiceEventFilter
            triggerRef={filter}
            hidden={hiddenTypes}
            onChange={changeHiddenTypes}
            extraTypes={uncataloguedTypes}
            // Nothing to filter until the first page lands.
            disabled={events.length === 0}
          />
        </div>
      )}
      {error && events.length > 0 ? (
        <div
          role="alert"
          className="flex items-center justify-between gap-3 border-b px-5 py-3 text-sm sm:px-6"
        >
          <span>{t("services.eventsErrorDescription")}</span>
          {retryButton}
        </div>
      ) : null}
      {firstLoad ? (
        <ServiceEventRowsSkeleton />
      ) : error && events.length === 0 ? (
        <FeedState
          role="alert"
          icon={AlertCircle}
          tone="destructive"
          title={t("services.eventsErrorTitle")}
          body={t("services.eventsErrorDescription")}
          action={retryButton}
        />
      ) : events.length === 0 ? (
        <FeedState
          icon={Activity}
          title={t("services.eventsEmptyTitle")}
          body={t("services.eventsEmpty")}
        />
      ) : (
        <>
          {visibleEvents.length === 0 ? (
            // Both ways forward the copy names, a click away: every type
            // back, or (below) older history.
            <FeedState
              icon={ListFilter}
              title={t(
                noTypeSelected
                  ? "services.eventsFilterNoneTitle"
                  : "services.eventsFilterEmptyTitle",
              )}
              body={t(
                noTypeSelected
                  ? "services.eventsFilterNone"
                  : "services.eventsFilterEmpty",
              )}
              action={
                <ClearFilters
                  first={() => filter.current}
                  onClear={() => changeHiddenTypes(new Set())}
                >
                  {t("services.eventsFilterShowAll")}
                </ClearFilters>
              }
            />
          ) : (
            <div ref={rows} className="divide-y">
              {visibleEvents.map((event) => {
                const details = event.details;
                const deployId = details?.deployId ?? "";
                // Render's deploy_started event intentionally has no terminal
                // status. deploy_ended badging lives in the shared deploy-status
                // helper so both surfaces read the same rule.
                const status =
                  event.type === "deploy_started"
                    ? finishedDeployIds.has(deployId)
                      ? ""
                      : "update_in_progress"
                    : deployEndedStatus(details);
                // Cancel an in-progress deploy, or roll back a PREVIOUS
                // (deactivated) one — never the current live deploy, which would
                // be a no-op restart (w4/051). Mirrors the deploys list's guard
                // so the events feed, list, and detail page all agree. A
                // previous deploy whose build the registry no longer holds
                // cannot be rolled back to, so it gets no action (w8/m156),
                // and a cron job's dashboard offers no Rollback (w1/157).
                const hasAction =
                  !!deployId &&
                  (isCancelableDeployStatus(status) ||
                    (rollbackOffered &&
                      status === "deactivated" &&
                      !goneBuilds.has(deployId)));
                const failedInstance = isStatic
                  ? null
                  : debuggableFailedInstance(
                      event.type,
                      details?.instanceId,
                      serviceId,
                    );

                return (
                  <EventRow
                    key={event.id}
                    event={event}
                    status={status}
                    serviceId={serviceId}
                    serverRollback={rollbackOffered && !isStatic}
                    viewerEmail={viewerEmail}
                    actions={
                      hasAction ? (
                        <DeployActions
                          serviceId={serviceId}
                          deployId={deployId}
                          status={status}
                          commitId={details?.commitId}
                          // The events feed carries the trigger as Render's
                          // flag object rather than the deploys list's string;
                          // firstBuild is the same cause as trigger "create"
                          // (w4/103).
                          trigger={
                            details?.trigger?.firstBuild ? "create" : undefined
                          }
                          onChanged={() => void refetch()}
                        />
                      ) : failedInstance ? (
                        <InstanceDebugMenu
                          serviceId={serviceId}
                          serviceSlug={service?.slug}
                          instanceId={failedInstance}
                          timestamp={event.timestamp}
                          runningInstances={runningInstanceSet}
                        />
                      ) : null
                    }
                  />
                );
              })}
            </div>
          )}
          <div className={EVENT_FOOTER_CLASS}>
            {hasMore ? (
              <LoadMore
                list={rows}
                loading={loadingMore}
                loadingLabel={t("services.eventsLoadingOlder")}
                onLoad={loadMore}
              >
                <History className="size-3.5" aria-hidden="true" />
                {t("services.eventsLoadOlder")}
              </LoadMore>
            ) : (
              <p className="text-muted-foreground text-center text-xs">
                {t("services.eventsHistoryEnd")}
              </p>
            )}
          </div>
        </>
      )}
    </Card>
  );
  // Render's spin-down notice opens a Free web service's feed (w4/m727), and
  // its empty-repository notice follows (w4/m995).
  const spinDown = showsFreeSpinDownNotice(service);
  const repoEmpty = service?.isGithubRepoEmpty ? service : null;
  return spinDown || repoEmpty ? (
    <div className="space-y-4">
      {spinDown ? <FreeSpinDownNotice serviceId={serviceId} /> : null}
      {repoEmpty ? <RepoEmptyNotice service={repoEmpty} /> : null}
      {feed}
    </div>
  ) : (
    feed
  );
}

/** The feed's empty, error and filtered-to-nothing states: one shape. */
function FeedState({
  role,
  icon: Icon,
  tone = "muted",
  title,
  body,
  action,
}: {
  /** `alert` for the load failure, so assistive technology announces it. */
  role?: "alert";
  icon: LucideIcon;
  tone?: "muted" | "destructive";
  title: string;
  body: string;
  action?: ReactNode;
}) {
  return (
    <div
      role={role}
      className="flex flex-col items-center px-6 py-14 text-center"
    >
      <div
        className={cn(
          "mb-4 flex size-10 items-center justify-center rounded-full",
          tone === "destructive"
            ? "bg-destructive/10 text-destructive"
            : "bg-muted text-muted-foreground",
        )}
      >
        <Icon className="size-5" aria-hidden="true" />
      </div>
      <p className="font-medium">{title}</p>
      <p className="text-muted-foreground mt-1 max-w-sm text-sm text-balance">
        {body}
      </p>
      {action ? <div className="mt-4">{action}</div> : null}
    </div>
  );
}

/**
 * Who acted on an event: the first user object the event names, with that
 * user's own email (w4/602), else a stored subject the roster resolves. A cron
 * run's `user` triggered it, unless its `reason` says someone canceled it: then
 * `user` is that person, whom EventOutcomeReasons names (w3-routine/300).
 */
function eventActor(details: EventDetails): {
  subject: string;
  email: string;
  avatarURL: string | null;
} {
  const user =
    [
      details?.suspendedByUser,
      details?.resumedByUser,
      details?.trigger?.user,
      details?.edgeCacheTrigger?.user,
      details?.reason ? null : details?.user,
    ].find((candidate) => candidate?.id) ?? null;
  if (user) {
    return {
      subject: user.id ?? "",
      email: user.email ?? "",
      avatarURL: user.avatarDownload?.url ?? null,
    };
  }
  const stored =
    (details?.actor && details.actor !== "user" ? details.actor : "") ||
    details?.triggeredByUser ||
    "";
  return { subject: stored, email: "", avatarURL: null };
}

function EventRow({
  event,
  status,
  serviceId,
  serverRollback,
  viewerEmail,
  actions,
}: {
  event: ServiceEventView;
  /** The deploy's status this row shows, worked out across the feed. */
  status: string;
  serviceId: string;
  serverRollback: boolean;
  viewerEmail: string | null;
  /** A deploy row's Cancel/Rollback, or an Instance failed row's Debug menu. */
  actions: ReactNode;
}) {
  const { t } = useTranslations();
  const base = useServiceBase();
  const bodyId = useId();
  const type = event.type ?? "";
  const timestamp = event.timestamp;
  const details = event.details;
  const factStatus = details?.status ?? "";
  const deployId = details?.deployId ?? "";
  const preDeployStatus = details?.preDeployStatus ?? "";
  const preDeploy = preDeployKey(preDeployStatus);
  // The deploy, or the step of it, that this row says was canceled.
  const canceled = status === "canceled" || factStatus === "canceled";
  // image_pull_failed's cause, one of Render's four with what to do, worded
  // by code in the dashboard's language when known (w4/m669).
  const pullCause =
    type === "image_pull_failed" ? details?.message || null : null;
  const isDeploy = type === "deploy_started" || type === "deploy_ended";

  return (
    <div
      className={cn(
        EVENT_ROW_CLASS,
        deployId && "transition-colors hover:bg-muted/40",
      )}
    >
      <div
        className={cn(
          EVENT_ICON_CELL,
          "flex items-center justify-center",
          eventIconClass(type, status, factStatus),
        )}
      >
        <EventIcon type={type} status={status} factStatus={factStatus} />
      </div>
      <EventTitleCell
        t={t}
        title={eventTitle(t, type, details)}
        base={base}
        serviceId={serviceId}
        deployId={deployId}
        bodyId={bodyId}
        isDeploy={isDeploy}
        status={status}
        factStatus={factStatus}
      />
      {timestamp ? <EventTime timestamp={timestamp} /> : null}
      <div id={bodyId} className={EVENT_BODY_CELL}>
        <EventOutcomeReasons
          details={details}
          canceled={canceled}
          pullCause={pullCause}
          serviceId={serviceId}
          base={base}
        />
        <EventAttribution
          t={t}
          type={type}
          details={details}
          deployId={deployId}
          serviceId={serviceId}
          serverRollback={serverRollback && base === "/services"}
          viewerEmail={viewerEmail}
        />
        {isDeploy ? <DeploySummaryLine details={details} /> : null}
        {preDeploy ? (
          <p
            className={
              preDeployStatus === "failed" ? "text-destructive" : undefined
            }
          >
            {t(preDeploy as Parameters<typeof t>[0])}
          </p>
        ) : null}
        <EventReasonLines
          t={t}
          type={type}
          details={details}
          factStatus={factStatus}
          canceled={canceled}
          pullCause={pullCause}
        />
        <CapacityChangeLines t={t} type={type} details={details} />
        <ConfigChangeLines t={t} type={type} details={details} />
      </div>
      {actions ? (
        <div className={cn(EVENT_ACTIONS_CELL, "relative z-10")}>{actions}</div>
      ) : null}
      {deployId ? (
        <ChevronRight
          aria-hidden="true"
          className={cn(EVENT_CHEVRON_CELL, "text-muted-foreground size-4")}
        />
      ) : null}
    </div>
  );
}

/**
 * A row's title: the group or domain it names, a first build's own title,
 * which way a Maintenance Mode toggle went, else the type's catalog label.
 */
function eventTitle(t: Translate, type: string, details: EventDetails): string {
  // An env-group link names its group (w4/563) and a custom-domain row its
  // hostname (w4/m337); a row recorded before that keeps the bare type label.
  const named = NAMED_TITLES[type];
  const titleName = named?.name(details);
  if (named && titleName) return t(named.key, { name: titleName });
  const firstTitle = details?.trigger?.firstBuild
    ? FIRST_TRIGGER_TITLES[type]
    : undefined;
  // A Maintenance Mode toggle says which way it went, as the Metrics timeline
  // does (w3-routine/254); the filter keeps Render's "Config Changed".
  const maintenanceTitle =
    type === "maintenance_mode_enabled"
      ? maintenanceModeTitleKey(details?.maintenanceEnabled)
      : null;
  return t(
    firstTitle ??
      maintenanceTitle ??
      (serviceEventLabelKey(type) as Parameters<Translate>[0]),
  );
}

/**
 * A row's title, which opens the deploy when the row has one, then its
 * badges: a deploy row's status, and a lifecycle step's outcome.
 */
function EventTitleCell({
  t,
  title,
  base,
  serviceId,
  deployId,
  bodyId,
  isDeploy,
  status,
  factStatus,
}: {
  t: Translate;
  title: string;
  base: ServiceBase;
  serviceId: string;
  deployId: string;
  bodyId: string;
  isDeploy: boolean;
  status: string;
  factStatus: string;
}) {
  return (
    <div className={EVENT_TITLE_CELL}>
      {deployId ? (
        // The whole row opens the deploy; the row's details describe the
        // link.
        <Link
          to={`${base}/$serviceId/deploys/$deployId`}
          params={{ serviceId, deployId }}
          aria-describedby={bodyId}
          className={cn("text-sm leading-5 font-medium", STRETCHED_LINK_CLASS)}
        >
          {title}
        </Link>
      ) : (
        <p className="text-sm leading-5 font-medium">{title}</p>
      )}
      {isDeploy && status ? (
        <Badge variant={statusVariant(status)}>
          {t(statusKey(status) as Parameters<typeof t>[0])}
        </Badge>
      ) : null}
      {/* Lifecycle-step outcome (w7/m66): build/pre-deploy/job endings. */}
      {factStatus ? (
        <Badge variant={lifecycleStatusVariant(factStatus)}>
          {t(`services.eventsStatus.${factStatus}` as Parameters<typeof t>[0])}
        </Badge>
      ) : null}
    </div>
  );
}

/**
 * Why a deploy or its step ended as it did: its failure, who or what canceled
 * it, why an open rollout is stuck, and an image pull's cause.
 */
function EventOutcomeReasons({
  details,
  canceled,
  pullCause,
  serviceId,
  base,
}: {
  details: EventDetails;
  canceled: boolean;
  pullCause: string | null;
  serviceId: string;
  base: ServiceBase;
}) {
  return (
    <>
      <DeployFailureReason
        reason={details?.failureReason}
        template={toDeployReasonTemplate(details?.failureReasonTemplate)}
      />
      {/* Who or what canceled it, in the Deploys rows' words
          (w3-routine/266). A row that was not canceled itself ("Build
          started") carries its deploy's reason too, and says nothing of it
          (w3-routine/269). */}
      {canceled ? (
        <DeployCancelText
          serviceId={serviceId}
          base={base}
          canceledBy={toDeployUser(details?.reason?.canceledBy)}
          viaApi={details?.reason?.canceledWithApiKey ?? false}
          reason={details?.cancelReason ?? ""}
          template={toDeployReasonTemplate(details?.cancelReasonTemplate)}
        />
      ) : null}
      {/* w4/m112: the same stall_reason column the deploy detail page
          reads, so the feed and that page cannot disagree about why an
          open rollout is stuck. deploy_started rows only — the server
          leaves it empty everywhere else. */}
      <DeployFailureReason
        reason={details?.stallReason}
        template={toDeployReasonTemplate(details?.stallReasonTemplate)}
        tone="neutral"
      />
      <DeployFailureReason
        reason={pullCause}
        template={toDeployReasonTemplate(details?.messageTemplate)}
      />
    </>
  );
}

/**
 * Who or what started the event, on one line with the deploy or build it
 * names, then whether it cleared the build cache.
 */
function EventAttribution({
  t,
  type,
  details,
  deployId,
  serviceId,
  serverRollback,
  viewerEmail,
}: {
  t: Translate;
  type: string;
  details: EventDetails;
  deployId: string;
  serviceId: string;
  serverRollback: boolean;
  viewerEmail: string | null;
}) {
  const trigger = details?.trigger;
  const actor = eventActor(details);
  const actorLabel = useWorkspaceSubjectLabel(actor.subject, actor.email);
  // A person's email, not a subject still loading or never resolved.
  const person = actorLabel.includes("@") ? actorLabel : null;
  // The viewer reads their own actions as "by you", as the trigger sentences
  // and Cron Runs do (w3-routine/246; Render's "Suspended by you").
  const actorIsViewer = isViewerEmail(person, viewerEmail);
  const artifactBuildId =
    type === "artifact_fetch_failed" ? details?.buildId || null : null;
  return (
    <>
      <SeparatedMeta>
        {trigger ? (
          <EventDeployTrigger
            trigger={trigger}
            serviceId={serviceId}
            serverRollback={serverRollback}
            usesLinkedBuild={
              type === "deploy_started" && Boolean(details?.buildId)
            }
            person={person}
            viewerEmail={viewerEmail}
            avatarURL={actor.avatarURL}
          />
        ) : null}
        {!trigger && actor.subject ? (
          actorIsViewer ? (
            <span>{t("services.eventsActorYou")}</span>
          ) : (
            <span className="inline-flex items-center gap-1">
              {/* Who acted, with their avatar, as Render's events feed
                  (w1/m648): a person's, never a subject's. */}
              {person ? (
                <UserAvatar
                  email={person}
                  imageURL={actor.avatarURL}
                  size="mini"
                />
              ) : null}
              <EmailText>
                {t("services.eventsActor", { actor: actorLabel })}
              </EmailText>
            </span>
          )
        ) : null}
        {deployId ? <DeployReference id={deployId} /> : null}
        {artifactBuildId ? <BuildReference id={artifactBuildId} /> : null}
      </SeparatedMeta>
      {trigger?.clearCache ? (
        <p>{t("services.eventsTriggerClearCache")}</p>
      ) : null}
    </>
  );
}

/**
 * Deploy enrichment (w1/m47): commit, message, image and duration on one
 * line, as a deploy row reads on the Deploys tab.
 */
function DeploySummaryLine({ details }: { details: EventDetails }) {
  const image = details?.image || null;
  const commitId = details?.commitId || null;
  const commitMessage = details?.commitMessage || null;
  // The Deploys list's own duration (w4/601), so one deploy reads the same on
  // both tabs.
  const deployDuration = formatDeployDuration(
    details?.startedAt || null,
    details?.finishedAt || null,
  );
  return commitId || commitMessage || image || deployDuration ? (
    <SeparatedMeta>
      {commitId ? <CommitSha commitId={commitId} url={null} /> : null}
      {commitMessage ? (
        <span className="min-w-0 truncate">{deploySubject(commitMessage)}</span>
      ) : null}
      {image ? <span className="min-w-0 truncate">{image}</span> : null}
      {deployDuration !== null ? <span>{deployDuration}</span> : null}
    </SeparatedMeta>
  ) : null;
}

/**
 * The reason code a row words: none on a job run that did not fail, nor on a
 * superseded row whose cancel text already says so.
 */
function eventReasonCode(
  type: string,
  factStatus: string,
  canceled: boolean,
  details: EventDetails,
): string | null {
  // A canceled row's cancel text already says a newer deploy replaced it
  // (w3-routine/266); without one, only the code says so.
  return (type === "job_run_ended" && factStatus !== "failed") ||
    (canceled &&
      details?.reasonCode === "superseded" &&
      Boolean(details.cancelReason))
    ? null
    : details?.reasonCode || null;
}

/**
 * Why the event happened, in words: an artifact fetch's own message, else the
 * reason code's sentence and the instance it names; then how an instance
 * restarted for its health check answered the restart.
 */
function EventReasonLines({
  t,
  type,
  details,
  factStatus,
  canceled,
  pullCause,
}: {
  t: Translate;
  type: string;
  details: EventDetails;
  factStatus: string;
  canceled: boolean;
  /** An image pull's cause, which the row already shows in its place. */
  pullCause: string | null;
}) {
  const reasonCode = eventReasonCode(type, factStatus, canceled, details);
  const memoryLimit = details?.memoryLimit || null;
  // w6/m634: what a failed health check got back, in Render's words; and
  // w10/m780, w38/m1052: why an instance or one-off job was evicted, in
  // Render's words.
  const checkResult =
    healthCheckResult(type, reasonCode, details?.unhealthy) ??
    evictionReason(type, reasonCode, details?.evictionReason);
  const exitCode = details?.exitCode ?? null;
  // w5/m816: how an instance restarted for its health check answered the
  // restart; 137 reads as Render explains it.
  const restartExit = restartExitKey(type, reasonCode, exitCode);
  const instanceId = details?.instanceId || null;
  const artifactMessage =
    type === "artifact_fetch_failed" ? details?.message || null : null;
  return (
    <>
      {artifactMessage ? (
        <p className="text-destructive">{artifactMessage}</p>
      ) : null}
      {reasonCode && !artifactMessage && !pullCause ? (
        <p>
          {t(eventReasonKey(type, reasonCode, memoryLimit, checkResult), {
            exitCode: exitCode ?? "",
            memory: memoryLimit ? formatInstanceMemory(memoryLimit) : "",
            result: checkResult ?? "",
          })}
          {instanceId
            ? ` · ${t("services.eventsInstanceReference", { id: instanceId })}`
            : ""}
        </p>
      ) : null}
      {restartExit ? (
        <p>{t(restartExit, { exitCode: exitCode ?? "" })}</p>
      ) : null}
    </>
  );
}

/**
 * What a scaling, plan or disk event says of the service's capacity: its
 * instance count, autoscaling and compute plan before and after, and a disk's
 * usage against its threshold.
 */
function CapacityChangeLines({
  t,
  type,
  details,
}: {
  t: Translate;
  type: string;
  details: EventDetails;
}) {
  // Render's REST/MCP field names (fromInstances/toInstances) unify
  // autoscaling_* and instance_count_changed; fromCount/toCount are the older
  // autoscaling names the released mobile app still reads.
  const fromCount = details?.fromInstances ?? details?.fromCount ?? null;
  const toCount = details?.toInstances ?? details?.toCount ?? null;
  const planTo = details?.planTo || null;
  const usagePercent = details?.usagePercent ?? null;
  const thresholdPercent = details?.thresholdPercent ?? null;
  return (
    <>
      {fromCount != null && toCount != null ? (
        <p>
          {t("services.eventsReplicaChange", {
            from: fromCount,
            to: toCount,
          })}
        </p>
      ) : null}
      {type === "autoscaling_config_changed" && details ? (
        <AutoscalingChange details={details} />
      ) : null}
      {type === "plan_changed" && planTo ? (
        <PlanChange from={details?.planFrom || null} to={planTo} />
      ) : null}
      {usagePercent != null && thresholdPercent != null ? (
        <p>
          {t("services.eventsDiskUsage", {
            disk: details?.diskName ?? "",
            mountPath: details?.mountPath ?? "",
            usage: usagePercent.toFixed(1),
            threshold: thresholdPercent.toFixed(0),
          })}
        </p>
      ) : null}
    </>
  );
}

/**
 * A service_moved event's placement pair (w6/m134), or null when it moved
 * neither. A dimension renders only when it actually changed; an absent side
 * reads as the placement-none placeholder.
 */
function placementMove(type: string, details: EventDetails) {
  const projectFrom = details?.projectFrom ?? null;
  const projectTo = details?.projectTo ?? null;
  const environmentFrom = details?.environmentFrom ?? null;
  const environmentTo = details?.environmentTo ?? null;
  const projectChanged = type === "service_moved" && projectFrom !== projectTo;
  const environmentChanged =
    type === "service_moved" && environmentFrom !== environmentTo;
  return projectChanged || environmentChanged
    ? { projectFrom, projectTo, environmentFrom, environmentTo }
    : null;
}

/**
 * What a configuration or repository event changed, and why: the service's
 * name, auto-deploy, a zero-downtime redeploy's cause, the build source, the
 * branch, the placement, and the commit it ignored.
 */
function ConfigChangeLines({
  t,
  type,
  details,
}: {
  t: Translate;
  type: string;
  details: EventDetails;
}) {
  const autoDeployReason =
    type === "auto_deploy_disabled"
      ? autoDeployDisabledReasonKey(details?.autoDeployDisabledReason)
      : null;
  const redeployTrigger =
    type === "zero_downtime_redeploy_started"
      ? redeployTriggerKey(details?.redeployTrigger)
      : null;
  const fromBuildSourceId = details?.fromBuildSourceId || null;
  const toBuildSourceId = details?.toBuildSourceId || null;
  const branchFrom = details?.branchFrom || null;
  const branchTo = details?.branchTo || null;
  const move = placementMove(type, details);
  const commitId = details?.commitId || null;
  return (
    <>
      {type === "display_name_changed" && details?.displayNameTo ? (
        <p>
          {t("services.eventsDisplayNameChange", {
            from: quotedName(details.displayNameFrom ?? ""),
            to: quotedName(details.displayNameTo),
          })}
        </p>
      ) : null}
      {autoDeployReason ? (
        <p>{t(autoDeployReason as Parameters<typeof t>[0])}</p>
      ) : null}
      {redeployTrigger ? (
        <p>{t(redeployTrigger as Parameters<typeof t>[0])}</p>
      ) : null}
      {type === "artifact_source_changed" &&
      (fromBuildSourceId || toBuildSourceId) ? (
        <ArtifactSourceChange from={fromBuildSourceId} to={toBuildSourceId} />
      ) : null}
      {branchFrom && branchTo ? (
        <p>
          {t("services.eventsBranchChange", {
            from: branchFrom,
            to: branchTo,
          })}
        </p>
      ) : null}
      {move ? <PlacementChange {...move} /> : null}
      {type === "branch_deleted" && branchFrom ? (
        <p>{t("services.eventsBranchDeleted", { branch: branchFrom })}</p>
      ) : null}
      {type === "commit_ignored" && commitId ? (
        <p>
          <CommitSha
            commitId={commitId}
            url={details?.commitUrl || null}
            className="z-10"
          />
        </p>
      ) : null}
    </>
  );
}

/**
 * When an event happened, in the viewer's zone (deferred past hydration,
 * w6/m107): the date and clock reading, then how long ago — said as "ago", so
 * it never reads as how long the event took. This year's events leave the year
 * off, which repeated on every row. Its own component, so the minute tick that
 * moves "23 hours ago" redraws only this, not the row.
 */
function EventTime({ timestamp }: { timestamp: string }) {
  const { t, i18n } = useTranslations();
  const hydrated = useIsHydrated();
  const now = useNow();
  const exact = useLocalDateTime(timestamp);
  const local = hydrated ? timestamp : null;
  const language = i18n.language;
  const thisYear =
    !!local && new Date(local).getFullYear() === new Date(now).getFullYear();
  const ago = local
    ? ` · ${formatTimeAgo(local, { now, language, justNow: t("common.justNow") })}`
    : null;
  return (
    <time
      dateTime={timestamp}
      title={exact ?? undefined}
      className={EVENT_TIME_CELL}
    >
      {/* A phone's line under the title, then the wide layout's column: one
          is always display:none, so each is read once. */}
      <span className="block @2xl/page:hidden">
        {local
          ? (thisYear ? formatMonthDayTime : formatMediumDateTime)(
              local,
              language,
            )
          : null}
        {ago}
      </span>
      <span className="hidden @2xl/page:block">
        {local
          ? (thisYear ? formatMonthDay : formatMediumDate)(local, language)
          : null}
      </span>
      <span className="hidden whitespace-nowrap @2xl/page:block">
        {local ? formatTimeToMinute(local, language) : null}
        {ago}
      </span>
    </time>
  );
}

/**
 * "Deploy dep-live-001": the word in the UI font, as the line's other labels
 * are, and only the id in mono, as the commit hash beside it is. The id goes
 * wherever the language's own phrase puts it.
 */
function DeployReference({ id }: { id: string }) {
  const { t } = useTranslations();
  const [before, after] = aroundPlaceholder(
    t("services.eventsDeployReference", { id: PLACEHOLDER_SENTINEL }),
  );
  return (
    <span>
      {before}
      <span className="font-mono">{id}</span>
      {after}
    </span>
  );
}

/**
 * A service_moved event's placement pair by name, as the project page and the
 * breadcrumbs name it (w4/561). The event carries ids, the stable contract on
 * every API; a side that no longer exists, or one still loading, reads as its
 * id so the row never goes blank. Mounted only on a move event, so other rows
 * read no lists.
 */
function PlacementChange({
  projectFrom,
  projectTo,
  environmentFrom,
  environmentTo,
}: {
  projectFrom: string | null;
  projectTo: string | null;
  environmentFrom: string | null;
  environmentTo: string | null;
}) {
  const { t } = useTranslations();
  const projectChanged = projectFrom !== projectTo;
  const environmentChanged = environmentFrom !== environmentTo;
  const { projects } = useProjects({ poll: false });
  // Each side's environment is in its own project's list.
  const { environments: fromEnvironments } = useEnvironments(
    environmentChanged ? projectFrom : null,
    { poll: false },
  );
  const { environments: toEnvironments } = useEnvironments(
    environmentChanged && projectTo !== projectFrom ? projectTo : null,
    { poll: false },
  );
  const label = (
    id: string | null,
    named: readonly { id: string; name: string }[],
  ) =>
    id
      ? (named.find((item) => item.id === id)?.name ?? id)
      : t("services.eventsPlacementNone");
  const environments = [...fromEnvironments, ...toEnvironments];
  return (
    <div className="space-y-1">
      {projectChanged ? (
        <p>
          {t("services.eventsProjectChange", {
            from: label(projectFrom, projects),
            to: label(projectTo, projects),
          })}
        </p>
      ) : null}
      {environmentChanged ? (
        <p>
          {t("services.eventsEnvironmentChange", {
            from: label(environmentFrom, environments),
            to: label(environmentTo, environments),
          })}
        </p>
      ) : null}
    </div>
  );
}

/**
 * An autoscaling configuration change, each side Off or a range with its CPU
 * and memory targets (w4/568, w4/m335), so a change to a target alone reads as
 * one. Settings a disable kept read as Off until they run again (w4/597). A row
 * recorded before the values were keeps its bare title, and one recorded before
 * the targets were shows the range alone.
 */
function AutoscalingChange({
  details,
}: {
  details: NonNullable<ServiceEventView["details"]>;
}) {
  const { t } = useTranslations();
  const { autoscalingMinFrom, autoscalingMaxFrom } = details;
  const { autoscalingMinTo, autoscalingMaxTo } = details;
  const fromOff = details.autoscalingEnabledFrom === false;
  if (
    autoscalingMinFrom == null &&
    autoscalingMaxFrom == null &&
    autoscalingMinTo == null &&
    autoscalingMaxTo == null
  ) {
    return null;
  }
  const side = (
    min?: number | null,
    max?: number | null,
    cpu?: number | null,
    memory?: number | null,
  ) => {
    if (min == null || max == null) {
      return t("services.eventsAutoscalingOff");
    }
    if (cpu != null && memory != null) {
      return t("services.eventsAutoscalingRangeCPUMemory", {
        min,
        max,
        cpu,
        memory,
      });
    }
    if (cpu != null) {
      return t("services.eventsAutoscalingRangeCPU", { min, max, cpu });
    }
    if (memory != null) {
      return t("services.eventsAutoscalingRangeMemory", { min, max, memory });
    }
    return t("services.eventsAutoscalingRange", { min, max });
  };
  return (
    <p>
      {t("services.eventsAutoscalingChange", {
        from: fromOff
          ? t("services.eventsAutoscalingOff")
          : side(
              autoscalingMinFrom,
              autoscalingMaxFrom,
              details.autoscalingCPUFrom,
              details.autoscalingMemoryFrom,
            ),
        to: side(
          autoscalingMinTo,
          autoscalingMaxTo,
          details.autoscalingCPUTo,
          details.autoscalingMemoryTo,
        ),
      })}
    </p>
  );
}

/** A plan change by its instance types' names, as the plan picker names them (w4/568). */
function PlanChange({ from, to }: { from: string | null; to: string }) {
  const { t } = useTranslations();
  const { byID } = useInstanceTypes();
  return (
    <p>
      {t("services.eventsPlanChange", {
        from: from
          ? (byID(from)?.name ?? from)
          : t("services.eventsPlacementNone"),
        to: byID(to)?.name ?? to,
      })}
    </p>
  );
}

/** "Build bld-…": mirrors DeployReference for artifact_fetch_failed (w4/m510). */
function BuildReference({ id }: { id: string }) {
  const { t } = useTranslations();
  const [before, after] = aroundPlaceholder(
    t("services.eventsBuildReference", { id: PLACEHOLDER_SENTINEL }),
  );
  return (
    <span>
      {before}
      <span className="font-mono">{id}</span>
      {after}
    </span>
  );
}

/**
 * An artifact_source_changed event's build-source link sides (w4/m510).
 * Resolves bds-… ids to their build source names when still present, falling
 * back to the id when deleted or loading. Mounted only on build-source link
 * rows so other events do not fetch the build-source list.
 */
function ArtifactSourceChange({
  from,
  to,
}: {
  from: string | null;
  to: string | null;
}) {
  const { t } = useTranslations();
  const { sources } = useBuildSources(true);
  const label = (id: string) =>
    sources.find((item) => item.id === id)?.name ?? id;
  if (from && to) {
    return (
      <p>
        {t("services.eventsArtifactSourceChanged", {
          from: label(from),
          to: label(to),
        })}
      </p>
    );
  }
  if (to) {
    return <p>{t("services.eventsArtifactSourceLinked", { to: label(to) })}</p>;
  }
  if (from) {
    return (
      <p>{t("services.eventsArtifactSourceUnlinked", { from: label(from) })}</p>
    );
  }
  return null;
}
