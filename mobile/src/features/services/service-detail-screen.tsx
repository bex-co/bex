import { useRef } from "react";
import { NetworkStatus } from "@apollo/client";
import { useQuery } from "@apollo/client/react";
import { ActivityIndicator, Platform, StyleSheet, View } from "react-native";
import { CARD_INSET, Label, NAME_LINES } from "@/components/label";
import { Text } from "@/components/text";
import { SafeAreaView } from "@/components/safe-area-view";
import { Icon } from "@/components/icon";
import { DashboardCard } from "@/components/dashboard-card";
import { DashboardScrollView } from "@/components/dashboard-scroll-view";
import { DetailHeader } from "@/components/detail-header";
import { LoadMore } from "@/components/load-more";
import { Button } from "@/components/button";
import { useLargeText } from "@/common/hooks/window-fit";
import { useAnnounced } from "@/common/hooks/use-announced";
import { useTranslations } from "@/common/hooks/use-translations";
import { useLastAnswer } from "@/common/apollo/use-last-answer";
import { useHeldAccess } from "@/features/capabilities/use-held-access";
import { openPage } from "@/features/navigation/open-page";
import {
  useForegroundPollInterval,
  useScreenRecovery,
} from "@/common/hooks/use-recovery";
import { dataCenterName } from "@/common/data-center";
import { shownName } from "@/common/shown-name";
import { tokenLabel, type Translate } from "@/common/vocabulary";
import { fonts, fontSizes, fontWeights, space, useTheme } from "@/common/theme";
import {
  MobileServiceSupervisionDocument,
  type MobileServiceSupervisionQuery,
} from "@/generated-graphql";
import { logTypes } from "@/features/logs/log-types";
import { MetricSnapshots } from "@/features/metrics/metric-snapshots";
import {
  CronRunsCard,
  type CronRunsCardHandle,
} from "@/features/cron/cron-runs-card";
import { cronRunStatusKey } from "@/features/cron/cron-history";
import { deployFailure } from "@/features/deploys/reason";
import { eventReason } from "@/features/events/reason";
import {
  commitName,
  eventActor,
  knownEventType,
  type TimelineEvent,
  type TimelineItem,
} from "@/features/events/timeline";
import { isOwnEmail } from "@/features/profile/current-user";
import { useCurrentUserState } from "@/features/profile/current-user-provider";
import {
  serviceStatus,
  statusToneColor,
} from "@/features/resources/resource-groups";
import {
  MissingResourceBoundary,
  useWorkspaceItem,
  type OnMissing,
} from "@/features/resources/missing-resource";
import { OverviewCard } from "@/features/resources/overview-card";
import {
  ServiceActionsCard,
  type ServiceActionsCardHandle,
} from "./service-actions-card";
import { hasInstanceMetrics, hasInstances, instancesFact } from "./instances";
import type { ServiceLifecycleResource } from "./lifecycle";
import { useServiceActivity } from "./use-service-activity";

export function ServiceDetailScreen({ serviceId }: { serviceId: string }) {
  return (
    <MissingResourceBoundary
      id={serviceId}
      titleKey="service.notFoundTitle"
      bodyKey="service.notFoundBody"
    >
      {(onMissing) => (
        <ServiceDetail serviceId={serviceId} onMissing={onMissing} />
      )}
    </MissingResourceBoundary>
  );
}

function ServiceDetail({
  serviceId,
  onMissing,
}: {
  serviceId: string;
  onMissing: OnMissing;
}) {
  const { t } = useTranslations();
  const theme = useTheme().colorTheme;
  const actionsRef = useRef<ServiceActionsCardHandle>(null);
  const cronRunsRef = useRef<CronRunsCardHandle>(null);
  const pollInterval = useForegroundPollInterval();
  // Render's "View service events" and "View service metrics" (w9/m621): the
  // deploy and event timeline, cron run history and metrics are requested,
  // and shown, only once the capability read allows can_view_activity
  // (ADR087 Hide). A Billing member still sees the service, its overview and
  // actions.
  const activityAccess = useHeldAccess("can_view_activity");
  const logAccess = useHeldAccess("can_view_logs");
  const serviceQuery = useQuery(MobileServiceSupervisionDocument, {
    variables: { id: serviceId },
    fetchPolicy: "cache-and-network",
    errorPolicy: "all",
    notifyOnNetworkStatusChange: true,
    pollInterval,
  });
  const { error: serviceError } = useLastAnswer(serviceQuery);
  const {
    owned,
    shown: service,
    header,
  } = useWorkspaceItem({
    typename: "Service",
    id: serviceId,
    item: serviceQuery.data?.service,
    error: serviceQuery.error,
    onMissing,
  });
  const showActivity = owned && activityAccess.open;
  const activity = useServiceActivity({
    serviceId,
    access: { open: showActivity, active: activityAccess.active },
    pollInterval,
  });
  const recovery = useScreenRecovery({
    query: serviceQuery,
    attempt: async ({ reason }) => {
      await Promise.all([
        serviceQuery.refetch(),
        activity.refetch(),
        actionsRef.current?.refresh() ?? Promise.resolve(),
        cronRunsRef.current?.refresh(reason === "focus") ?? Promise.resolve(),
      ]);
    },
  });
  const { timeline } = activity;
  const serviceName = shownName(
    header?.displayName || header?.name,
    header && serviceId,
  );
  const anyError = serviceError || activity.error;
  const initialLoading =
    (serviceQuery.loading || activity.loading) &&
    !anyError &&
    !service &&
    timeline.length === 0;
  const errorText =
    anyError &&
    t(
      service || timeline.length ? "service.partialError" : "service.loadError",
    );
  useAnnounced([errorText]);

  return (
    <SafeAreaView
      edges={["top", "bottom", "left", "right"]}
      style={[styles.safe, { backgroundColor: theme.background }]}
    >
      <DetailHeader
        title={serviceName || t("service.title")}
        subtitle={tokenLabel(
          t,
          "serviceType",
          header?.type || header?.runtime || t("resources.service"),
        )}
      />
      <DashboardScrollView
        refreshing={recovery.pulling}
        onRefresh={() => void recovery.manualRetry()}
        contentContainerStyle={styles.content}
      >
        {errorText ? (
          <View
            accessibilityRole="alert"
            style={[styles.notice, { borderColor: theme.warning }]}
          >
            <Text style={{ color: theme.warning }}>{errorText}</Text>
          </View>
        ) : null}

        {initialLoading ? (
          <DashboardCard>
            <ActivityIndicator
              color={theme.primary}
              style={styles.initialLoader}
            />
          </DashboardCard>
        ) : service ? (
          <>
            <ServiceIdentityCard
              service={service}
              latestDeployId={
                showActivity ? activity.latestDeployId : undefined
              }
            />
            {service.id ? (
              <ServiceActionsCard
                ref={actionsRef}
                service={serviceLifecycleResource(service)}
                autoDeploy={service.autoDeploy === true}
                deploys={activity.deployTargets}
                refreshService={async () => {
                  const result = await serviceQuery.refetch();
                  const refreshed = result.data?.service;
                  return refreshed?.id
                    ? serviceLifecycleResource(refreshed)
                    : null;
                }}
                refreshDeploys={activity.refetchDeploys}
              />
            ) : null}
            {/* Render shows cron runs as service events: no run history
                without can_view_activity, and nothing else on the card works
                without it (run/cancel need current history evidence). */}
            {showActivity &&
            service.id &&
            service.type?.toLowerCase() === "cron_job" ? (
              <CronRunsCard
                key={service.id}
                ref={cronRunsRef}
                serviceId={service.id}
                serviceLabel={serviceName}
                suspended={service.suspended}
                serviceEvidenceCurrent={
                  serviceQuery.networkStatus === NetworkStatus.ready &&
                  !serviceQuery.error
                }
              />
            ) : null}
          </>
        ) : null}

        {showActivity ? (
          <MetricSnapshots
            resourceId={serviceId}
            instances={hasInstanceMetrics(service)}
          />
        ) : null}

        {owned && logAccess.open ? (
          <DashboardCard title={t("logs.title")}>
            <Text style={[styles.logBody, { color: theme.mutedForeground }]}>
              {t("logs.description", {
                types: logTypes(service?.type)
                  .map((type) => t(`logs.type.${type}`))
                  .join(", "),
              })}
            </Text>
            <Button
              onPress={() =>
                openPage(`/services/${encodeURIComponent(serviceId)}/logs`)
              }
              accessibilityLabel={t("logs.open")}
            >
              {t("logs.open")}
            </Button>
          </DashboardCard>
        ) : null}

        {showActivity ? (
          <DashboardCard title={t("activity.timelineTitle")} bleed>
            {timeline.length ? (
              timeline.map((item) => <TimelineRow key={item.key} item={item} />)
            ) : !initialLoading ? (
              <Text style={[styles.empty, { color: theme.mutedForeground }]}>
                {t("activity.empty")}
              </Text>
            ) : null}
            {activity.hasMore && timeline.length ? (
              <LoadMore
                label={t("activity.loadMore")}
                loading={activity.loadingMore}
                disabled={activity.loadingMore || !activityAccess.active}
                load={activity.loadMore}
                style={styles.loadMore}
              />
            ) : null}
          </DashboardCard>
        ) : null}
      </DashboardScrollView>
    </SafeAreaView>
  );
}

function serviceLifecycleResource(
  service: NonNullable<MobileServiceSupervisionQuery["service"]>,
): ServiceLifecycleResource {
  return {
    id: service.id ?? "",
    name:
      shownName(service.displayName || service.name, service.id) || "Service",
    type: service.type || service.runtime || "unknown",
    phase: service.phase || "unknown",
    suspended: service.suspended,
    updatedAt: service.updatedAt,
    revision: service.revision,
  };
}

function ServiceIdentityCard({
  service,
  latestDeployId,
}: {
  service: NonNullable<MobileServiceSupervisionQuery["service"]>;
  /** Undefined hides the row: the viewer cannot read deploy history. */
  latestDeployId: string | null | undefined;
}) {
  const { t } = useTranslations();
  return (
    <OverviewCard
      title={t("service.overview")}
      status={serviceStatus(service, t("resources.unknownStatus"))}
      details={[
        {
          label: t("dataCenter.label"),
          value: dataCenterName(t, service.dataCenter),
        },
        ...(hasInstances(service.type)
          ? [{ label: t("service.replicas"), value: instancesFact(service, t) }]
          : []),
        { label: t("service.revision"), value: service.revision, mono: true },
        ...(latestDeployId === undefined
          ? []
          : [
              {
                label: t("service.latestDeploy"),
                value: latestDeployId,
                mono: true,
              },
            ]),
      ]}
    />
  );
}

const TIMELINE_ICON = 34;
const TIMELINE_INSET = CARD_INSET + TIMELINE_ICON + space.md;

function TimelineRow({ item }: { item: TimelineItem }) {
  const { t, formatTime } = useTranslations();
  const largeText = useLargeText();
  const theme = useTheme().colorTheme;
  const viewer = useCurrentUserState();
  const isDeploy = item.kind === "deploy";
  // "||" not "??": the API returns empty strings for what an event leaves out.
  const status = isDeploy
    ? item.deploy.status
    : item.event.details?.deployStatus || item.event.details?.status;
  const eventType = isDeploy ? "deploy" : item.event.type;
  const title = isDeploy
    ? t("activity.deploy")
    : knownEventType(eventType)
      ? t(`events.types.${eventType}`)
      : t("events.unknown", { type: eventType || t("events.noType") });
  const actor = isDeploy ? null : eventActor(item.event.details);
  const commit = commitName(isDeploy ? item.deploy : item.event.details);
  const image = isDeploy ? item.deploy.image : item.event.details?.image;
  const transition = isDeploy
    ? item.deploy.rollbackOf &&
      t("activity.rollbackTo", { deploy: item.deploy.rollbackOf })
    : eventTransition(item.event, t);
  const failure = deployFailure(isDeploy ? item.deploy : item.event.details, t);
  return (
    <View style={[styles.timelineRow, { borderTopColor: theme.border }]}>
      <View
        style={[styles.timelineIcon, { backgroundColor: theme.primaryMuted }]}
      >
        <Icon
          name={isDeploy ? "rocket-outline" : "pulse-outline"}
          size={18}
          color={theme.primary}
        />
      </View>
      <View style={styles.timelineCopy}>
        <View
          style={[
            styles.timelineTitleRow,
            largeText && styles.timelineTitleStacked,
          ]}
        >
          <Label
            inset={TIMELINE_INSET}
            style={[
              styles.timelineTitle,
              !largeText && styles.timelineTitleBeside,
              { color: theme.foreground },
            ]}
          >
            {title}
          </Label>
          {status ? (
            <Label
              inset={TIMELINE_INSET}
              style={[
                styles.timelineStatus,
                { color: statusToneColor(status, theme) },
              ]}
            >
              {eventType === "cron_job_run_ended"
                ? t(`cron.status.${cronRunStatusKey(status)}`)
                : tokenLabel(t, "status", status)}
            </Label>
          ) : null}
        </View>
        <Text style={[styles.timelineTime, { color: theme.mutedForeground }]}>
          {formatTime(item.timestamp)}
        </Text>
        {actor ? (
          <Text style={[styles.timelineTime, { color: theme.mutedForeground }]}>
            {viewer.status === "ready" && isOwnEmail(viewer.user, actor)
              ? t("events.byYou")
              : t("events.by", { person: actor })}
          </Text>
        ) : null}
        {transition ? (
          <Text style={[styles.timelineMeta, { color: theme.mutedForeground }]}>
            {transition}
          </Text>
        ) : null}
        {commit ? (
          <Text
            numberOfLines={2}
            style={[styles.timelineMeta, { color: theme.foreground }]}
          >
            {commit}
          </Text>
        ) : null}
        {image ? (
          // The tag, at the end, is what tells two deploys apart: it stays
          // whole where the middle cannot be cut or two lines hold too little.
          <Text
            {...(Platform.OS === "ios" && !largeText && NAME_LINES)}
            style={[styles.timelineMono, { color: theme.mutedForeground }]}
          >
            {image}
          </Text>
        ) : null}
        {failure ? (
          <Text style={[styles.timelineMeta, { color: theme.error }]}>
            {failure}
          </Text>
        ) : null}
      </View>
    </View>
  );
}

function eventTransition(event: TimelineEvent, t: Translate): string | null {
  const details = event.details;
  if (!details) return null;
  if (details.branchFrom || details.branchTo) {
    return t("events.branchTransition", {
      from: details.branchFrom || "—",
      to: details.branchTo || "—",
    });
  }
  if (details.fromCount != null || details.toCount != null) {
    return t("events.countTransition", {
      from: details.fromCount ?? "—",
      to: details.toCount ?? "—",
    });
  }
  return eventReason(event, t);
}

const styles = StyleSheet.create({
  safe: { flex: 1 },
  content: { gap: space.md },
  notice: { borderWidth: 1, borderRadius: space.sm, padding: space.md },
  initialLoader: { minHeight: 120 },
  empty: {
    paddingHorizontal: space.lg,
    paddingVertical: space.xl,
    textAlign: "center",
  },
  timelineRow: {
    flexDirection: "row",
    gap: space.md,
    borderTopWidth: StyleSheet.hairlineWidth,
    paddingHorizontal: space.lg,
    paddingVertical: space.md,
  },
  timelineIcon: {
    width: TIMELINE_ICON,
    height: TIMELINE_ICON,
    borderRadius: TIMELINE_ICON / 2,
    alignItems: "center",
    justifyContent: "center",
  },
  timelineCopy: { flex: 1, minWidth: 0 },
  timelineTitleRow: {
    flexDirection: "row",
    alignItems: "center",
    gap: space.sm,
  },
  timelineTitleStacked: {
    flexDirection: "column",
    alignItems: "flex-start",
    gap: space.xxs,
  },
  timelineTitleBeside: { flex: 1 },
  timelineTitle: {
    fontSize: fontSizes.md,
    fontWeight: fontWeights.medium,
  },
  timelineStatus: { fontSize: fontSizes.xs },
  timelineTime: { fontSize: fontSizes.xs, marginTop: space.xxs },
  timelineMeta: { fontSize: fontSizes.sm, marginTop: space.xs },
  timelineMono: {
    fontFamily: fonts.mono,
    fontSize: fontSizes.xs,
    marginTop: space.xs,
  },
  loadMore: { padding: space.lg },
  logBody: { marginBottom: space.md, lineHeight: 22 },
});
