import { useLayoutEffect, useRef, useState } from "react";
import { NetworkStatus } from "@apollo/client";
import { useQuery } from "@apollo/client/react";
import { router } from "expo-router";
import { ActivityIndicator, StyleSheet, Text, View } from "react-native";
import { SafeAreaView } from "react-native-safe-area-context";
import { Ionicons } from "@expo/vector-icons";
import { DashboardCard } from "@/components/dashboard-card";
import { DashboardScrollView } from "@/components/dashboard-scroll-view";
import { DetailHeader } from "@/components/detail-header";
import { Button } from "@/components/button";
import { isNotFoundError } from "@/common/apollo/error-code";
import { useTranslations } from "@/common/hooks/use-translations";
import { AuthStateScreen } from "@/features/auth/auth-screen";
import { useHeldAccess } from "@/features/capabilities/use-held-access";
import {
  useForegroundPollInterval,
  useRecovery,
} from "@/common/hooks/use-recovery";
import { formatTimestamp } from "@/common/format-util";
import { tokenLabel, type Translate } from "@/common/vocabulary";
import { fonts, fontSizes, fontWeights, space, useTheme } from "@/common/theme";
import {
  MobileServiceSupervisionDocument,
  type MobileServiceSupervisionQuery,
} from "@/generated-graphql";
import { MetricSnapshots } from "@/features/metrics/metric-snapshots";
import {
  CronRunsCard,
  type CronRunsCardHandle,
} from "@/features/cron/cron-runs-card";
import {
  knownEventType,
  type TimelineEvent,
  type TimelineItem,
} from "@/features/events/timeline";
import {
  serviceStatus,
  statusToneColor,
} from "@/features/resources/resource-groups";
import { StatusBadge } from "@/features/resources/status-badge";
import {
  ServiceActionsCard,
  type ServiceActionsCardHandle,
} from "./service-actions-card";
import type { ServiceLifecycleResource } from "./lifecycle";
import { useServiceActivity } from "./use-service-activity";

export function ServiceDetailScreen({ serviceId }: { serviceId: string }) {
  const [missingId, setMissingId] = useState<string | null>(null);
  // Unmounting the page ends its polls, so the answer stays on screen.
  if (missingId === serviceId) {
    return (
      <AuthStateScreen
        titleKey="service.notFoundTitle"
        bodyKey="service.notFoundBody"
        actionKey="common.backToStatus"
        onAction={() => router.replace("/")}
      />
    );
  }
  return <ServiceDetail serviceId={serviceId} onMissing={setMissingId} />;
}

function ServiceDetail({
  serviceId,
  onMissing,
}: {
  serviceId: string;
  onMissing: (serviceId: string) => void;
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
  const showActivity = activityAccess.open;
  const logAccess = useHeldAccess("can_view_logs");
  const serviceQuery = useQuery(MobileServiceSupervisionDocument, {
    variables: { id: serviceId },
    fetchPolicy: "cache-and-network",
    errorPolicy: "all",
    notifyOnNetworkStatusChange: true,
    pollInterval,
  });
  const missing = isNotFoundError(serviceQuery.error);
  useLayoutEffect(() => {
    if (missing) onMissing(serviceId);
  }, [missing, onMissing, serviceId]);
  const activity = useServiceActivity({
    serviceId,
    enabled: showActivity,
    pollInterval: activityAccess.active ? pollInterval : 0,
  });
  const recovery = useRecovery({
    attempt: async () => {
      await Promise.all([
        serviceQuery.refetch(),
        activity.refetch(),
        actionsRef.current?.refresh() ?? Promise.resolve(),
        cronRunsRef.current?.refresh() ?? Promise.resolve(),
      ]);
    },
  });
  const { timeline } = activity;
  const service = serviceQuery.data?.service;
  const serviceName = service?.displayName || service?.name;
  const initialLoading =
    (serviceQuery.loading || activity.loading) &&
    !service &&
    timeline.length === 0;
  const anyError = serviceQuery.error || activity.error;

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
          service?.type || service?.runtime || t("resources.service"),
        )}
      />
      <DashboardScrollView
        refreshing={recovery.pulling}
        onRefresh={() => void recovery.manualRetry()}
        contentContainerStyle={styles.content}
      >
        {anyError ? (
          <View
            accessibilityRole="alert"
            style={[styles.notice, { borderColor: theme.warning }]}
          >
            <Text style={{ color: theme.warning }}>
              {service || timeline.length
                ? t("service.partialError")
                : t("service.loadError")}
            </Text>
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
                without it (run/cancel need current history evidence, and no
                role opens logs without viewing events). */}
            {showActivity &&
            service.id &&
            service.type?.toLowerCase() === "cron_job" ? (
              <CronRunsCard
                key={service.id}
                ref={cronRunsRef}
                serviceId={service.id}
                serviceLabel={serviceName || service.id}
                suspended={service.suspended}
                serviceEvidenceCurrent={
                  serviceQuery.networkStatus === NetworkStatus.ready &&
                  !serviceQuery.error
                }
                onOpenLogs={() =>
                  router.push(
                    `/services/${encodeURIComponent(service.id!)}/logs`,
                  )
                }
              />
            ) : null}
          </>
        ) : null}

        {showActivity ? <MetricSnapshots resourceId={serviceId} /> : null}

        {logAccess.open ? (
          <DashboardCard title={t("logs.title")}>
            <Text style={[styles.logBody, { color: theme.mutedForeground }]}>
              {t("logs.description")}
            </Text>
            <Button
              onPress={() =>
                router.push(`/services/${encodeURIComponent(serviceId)}/logs`)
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
              <View style={styles.loadMore}>
                <Button
                  type="outline"
                  loading={activity.loadingMore}
                  disabled={activity.loadingMore}
                  onPress={() =>
                    void activity.loadMore().catch(() => undefined)
                  }
                  accessibilityLabel={t("activity.loadMore")}
                >
                  {t("activity.loadMore")}
                </Button>
              </View>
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
    name: service.displayName || service.name || service.id || "Service",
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
  const status = serviceStatus(service, t("resources.unknownStatus"));
  return (
    <DashboardCard title={t("service.overview")}>
      <View style={styles.identityStatus}>
        <StatusBadge status={status} />
      </View>
      <Detail label={t("service.region")} value={service.region} />
      <Detail
        label={t("service.replicas")}
        value={service.replicas == null ? null : String(service.replicas)}
      />
      <Detail label={t("service.revision")} value={service.revision} mono />
      {latestDeployId !== undefined ? (
        <Detail label={t("service.latestDeploy")} value={latestDeployId} mono />
      ) : null}
    </DashboardCard>
  );
}

function Detail({
  label,
  value,
  mono = false,
}: {
  label: string;
  value: string | null | undefined;
  mono?: boolean;
}) {
  const theme = useTheme().colorTheme;
  return (
    <View style={[styles.detail, { borderTopColor: theme.border }]}>
      <Text style={[styles.detailLabel, { color: theme.mutedForeground }]}>
        {label}
      </Text>
      <Text
        numberOfLines={2}
        style={[
          styles.detailValue,
          { color: theme.foreground },
          mono ? { fontFamily: fonts.mono } : null,
        ]}
      >
        {value || "—"}
      </Text>
    </View>
  );
}

function TimelineRow({ item }: { item: TimelineItem }) {
  const { t, language } = useTranslations();
  const theme = useTheme().colorTheme;
  const isDeploy = item.kind === "deploy";
  const status = isDeploy
    ? item.deploy.status
    : (item.event.details?.deployStatus ?? item.event.details?.status);
  const eventType = isDeploy ? "deploy" : item.event.type;
  const title = isDeploy
    ? t("activity.deploy")
    : knownEventType(eventType)
      ? t(`events.types.${eventType}`)
      : t("events.unknown", { type: eventType || t("events.noType") });
  const commit = isDeploy
    ? item.deploy.commitMessage || item.deploy.commitId
    : item.event.details?.commitMessage || item.event.details?.commitId;
  const image = isDeploy ? item.deploy.image : item.event.details?.image;
  const transition = isDeploy ? null : eventTransition(item.event, t);
  return (
    <View style={[styles.timelineRow, { borderTopColor: theme.border }]}>
      <View
        style={[styles.timelineIcon, { backgroundColor: theme.primaryMuted }]}
      >
        <Ionicons
          name={isDeploy ? "rocket-outline" : "pulse-outline"}
          size={18}
          color={theme.primary}
        />
      </View>
      <View style={styles.timelineCopy}>
        <View style={styles.timelineTitleRow}>
          <Text style={[styles.timelineTitle, { color: theme.foreground }]}>
            {title}
          </Text>
          {status ? (
            <Text
              style={[
                styles.timelineStatus,
                { color: statusToneColor(status, theme) },
              ]}
            >
              {tokenLabel(t, "status", status)}
            </Text>
          ) : null}
        </View>
        <Text style={[styles.timelineTime, { color: theme.mutedForeground }]}>
          {formatTimestamp(item.timestamp, language)}
        </Text>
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
          <Text
            numberOfLines={1}
            style={[styles.timelineMono, { color: theme.mutedForeground }]}
          >
            {image}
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
      from: details.branchFrom ?? "—",
      to: details.branchTo ?? "—",
    });
  }
  if (details.fromCount != null || details.toCount != null) {
    return t("events.countTransition", {
      from: details.fromCount ?? "—",
      to: details.toCount ?? "—",
    });
  }
  if (details.reasonCode) {
    return t("events.reason", {
      reason: tokenLabel(t, "reason", details.reasonCode),
    });
  }
  return null;
}

const styles = StyleSheet.create({
  safe: { flex: 1 },
  content: { gap: space.md },
  notice: { borderWidth: 1, borderRadius: space.sm, padding: space.md },
  initialLoader: { minHeight: 120 },
  identityStatus: { paddingBottom: space.md },
  detail: {
    flexDirection: "row",
    gap: space.md,
    borderTopWidth: StyleSheet.hairlineWidth,
    paddingVertical: space.sm,
  },
  detailLabel: { width: 100, fontSize: fontSizes.sm },
  detailValue: { flex: 1, textAlign: "right", fontSize: fontSizes.sm },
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
    width: 34,
    height: 34,
    borderRadius: 17,
    alignItems: "center",
    justifyContent: "center",
  },
  timelineCopy: { flex: 1, minWidth: 0 },
  timelineTitleRow: {
    flexDirection: "row",
    alignItems: "center",
    gap: space.sm,
  },
  timelineTitle: {
    flex: 1,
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
