import { useMemo } from "react";
import { useQuery } from "@apollo/client/react";
import { ActivityIndicator, StyleSheet, View } from "react-native";
import { Label } from "@/components/label";
import { Text } from "@/components/text";
import { DashboardCard } from "@/components/dashboard-card";
import { CompactSparkline } from "@/common/d3/compact-sparkline";
import { formatTimestamp } from "@/common/format-util";
import { useFreshness } from "@/common/hooks/freshness";
import { FILLS_ROW, useLargeText } from "@/common/hooks/window-fit";
import { useTranslations } from "@/common/hooks/use-translations";
import {
  useForegroundPollInterval,
  useScreenRecovery,
} from "@/common/hooks/use-recovery";
import { fontSizes, fontWeights, space, useTheme } from "@/common/theme";
import { MobileMetricSnapshotDocument } from "@/generated-graphql";
import { refetchUnlessSkipped } from "@/common/apollo/refetch-unless-skipped";
import { useLastAnswer } from "@/common/apollo/use-last-answer";
import { useAccessReturn } from "@/features/capabilities/use-access-return";
import { useHeldAccess } from "@/features/capabilities/use-held-access";
import { degradedSourcesNote } from "@/features/usage/usage-glance";
import {
  adaptMetricSeries,
  formatMetricValue,
  newestMetricTimestamp,
} from "./series";

type MetricName = "CPU" | "MEMORY" | "BANDWIDTH";

/** Two and a half of the query's 120-second steps. A service that runs has a
 * sample at each one, and Outbound network has one even when nothing was sent.
 * At a read the newest sample is a whole number of steps old: a limit on one of
 * them would let the value come and go with each read. */
const STALE_AFTER_MS = 2.5 * 120_000;

export function MetricSnapshots({
  resourceId,
  instances,
}: {
  resourceId: string;
  /** Whether it has instances whose CPU and memory are shown. */
  instances: boolean;
}) {
  const { t } = useTranslations();
  return (
    <DashboardCard title={t("metrics.title")}>
      <Text
        style={[
          styles.window,
          { color: useTheme().colorTheme.mutedForeground },
        ]}
      >
        {t("metrics.window")}
      </Text>
      {instances ? (
        <>
          <MetricSnapshotRow
            resourceId={resourceId}
            metric="CPU"
            title={t("metrics.cpu")}
          />
          <MetricSnapshotRow
            resourceId={resourceId}
            metric="MEMORY"
            title={t("metrics.memory")}
          />
        </>
      ) : null}
      <MetricSnapshotRow
        resourceId={resourceId}
        metric="BANDWIDTH"
        title={t("metrics.network")}
      />
    </DashboardCard>
  );
}

function MetricSnapshotRow({
  resourceId,
  metric,
  title,
}: {
  resourceId: string;
  metric: MetricName;
  title: string;
}) {
  const { t, language } = useTranslations();
  const theme = useTheme().colorTheme;
  const largeText = useLargeText();
  const access = useHeldAccess("can_view_activity");
  const pollInterval = useForegroundPollInterval();
  const query = useQuery(MobileMetricSnapshotDocument, {
    variables: {
      resourceId,
      name: metric,
    },
    skip: !access.open,
    fetchPolicy: "cache-and-network",
    errorPolicy: "all",
    pollInterval: access.active ? pollInterval : 0,
  });
  const { refetch } = query;
  const { data, error } = useLastAnswer(query);
  const loading = query.loading || !access.open;
  const refresh = () => refetchUnlessSkipped(!access.active, () => refetch());
  useScreenRecovery({
    query,
    attempt: async () => void (await refresh()),
  });
  useAccessReturn(access, pollInterval > 0, refresh);
  const snapshot = useMemo(
    () => adaptMetricSeries(data?.metrics?.series),
    [data],
  );
  const newestAt = newestMetricTimestamp([snapshot]);
  const freshness = useFreshness(newestAt ? Date.parse(newestAt) : null, {
    staleAfterMs: STALE_AFTER_MS,
  });
  // A read that failed keeps the last values, and says so itself.
  const stopped = !error && freshness.status === "stale";
  const current = stopped ? null : snapshot.current;
  const value = formatMetricValue(snapshot.unit, current, t, language);
  const unavailable = error?.message.includes("metrics source not configured");
  const accessibility = t("metrics.accessibilitySummary", {
    metric: title,
    value,
    points: snapshot.points.length,
  });

  return (
    <View
      style={[
        styles.row,
        largeText && styles.stacked,
        { borderTopColor: theme.border },
      ]}
    >
      <View style={!largeText && styles.copy}>
        <Label style={[styles.name, { color: theme.mutedForeground }]}>
          {title}
        </Label>
        {loading && !error && !data ? (
          <ActivityIndicator
            accessibilityLabel={t("metrics.loading", { metric: title })}
            color={theme.primary}
            style={styles.loader}
          />
        ) : (
          <Text style={[styles.value, { color: theme.foreground }]}>
            {value}
          </Text>
        )}
        {unavailable ? (
          <Text style={[styles.note, { color: theme.mutedForeground }]}>
            {t("metrics.unavailable")}
          </Text>
        ) : error && current == null ? (
          <Text style={[styles.note, { color: theme.error }]}>
            {t("metrics.error")}
          </Text>
        ) : error ? (
          <Text style={[styles.note, { color: theme.warning }]}>
            {t("metrics.refreshError")}
          </Text>
        ) : stopped && newestAt ? (
          <Text style={[styles.note, { color: theme.mutedForeground }]}>
            {t("metrics.lastSample", {
              time: formatTimestamp(newestAt, language),
            })}
          </Text>
        ) : snapshot.partial ? (
          <Text style={[styles.note, { color: theme.warning }]}>
            {t("metrics.partial")}
          </Text>
        ) : snapshot.degradedSources.length ? (
          <Text style={[styles.note, { color: theme.warning }]}>
            {degradedSourcesNote(
              t,
              snapshot.degradedSources,
              "metrics.degraded",
            )}
          </Text>
        ) : current == null && data ? (
          <Text style={[styles.note, { color: theme.mutedForeground }]}>
            {t("metrics.noData")}
          </Text>
        ) : null}
      </View>
      {snapshot.points.length ? (
        <CompactSparkline
          points={snapshot.points}
          accessibilityLabel={accessibility}
        />
      ) : null}
    </View>
  );
}

const styles = StyleSheet.create({
  window: { fontSize: fontSizes.sm, marginBottom: space.sm },
  row: {
    minHeight: 94,
    flexDirection: "row",
    alignItems: "center",
    justifyContent: "space-between",
    gap: space.md,
    borderTopWidth: StyleSheet.hairlineWidth,
    paddingVertical: space.md,
  },
  stacked: { flexDirection: "column", alignItems: "flex-start" },
  copy: { ...FILLS_ROW, minWidth: 110 },
  name: { fontSize: fontSizes.sm, fontWeight: fontWeights.medium },
  value: { fontSize: fontSizes.xl, fontWeight: "600", marginTop: space.xs },
  note: { fontSize: fontSizes.xs, marginTop: space.xs },
  loader: { alignSelf: "flex-start", marginTop: space.md },
});
