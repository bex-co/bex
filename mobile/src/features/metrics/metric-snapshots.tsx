import { useMemo } from "react";
import { useQuery } from "@apollo/client/react";
import { ActivityIndicator, StyleSheet, View } from "react-native";
import { Label } from "@/components/label";
import { Text } from "@/components/text";
import { DashboardCard } from "@/components/dashboard-card";
import { CompactSparkline } from "@/common/d3/compact-sparkline";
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
import { useCurrentMetric } from "./current-metric";
import { adaptMetricSeries, formatMetricValue, metricRowLabel } from "./series";

type MetricName = "CPU" | "MEMORY" | "BANDWIDTH";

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
  const { t, language, formatTime } = useTranslations();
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
  const { current, lastSampleAt } = useCurrentMetric(snapshot, Boolean(error));
  const value = formatMetricValue(snapshot.unit, current, t, language);
  const unavailable = error?.message.includes("metrics source not configured");
  const firstLoad = loading && !error && !data;
  const { mutedForeground, warning } = theme;
  const noteBelow = (): [text: string, color: string] | null => {
    if (unavailable) return [t("metrics.unavailable"), mutedForeground];
    if (error)
      return current == null
        ? [t("metrics.error"), theme.error]
        : [t("metrics.refreshError"), warning];
    if (lastSampleAt)
      return [
        t("metrics.lastSample", { time: formatTime(lastSampleAt) }),
        mutedForeground,
      ];
    if (snapshot.partial) return [t("metrics.partial"), warning];
    const { degradedSources } = snapshot;
    if (degradedSources.length)
      return [
        degradedSourcesNote(t, degradedSources, "metrics.degraded"),
        warning,
      ];
    return current == null && data
      ? [t("metrics.noData"), mutedForeground]
      : null;
  };
  const [note, noteColor] = noteBelow() ?? [];

  return (
    <View
      accessible
      accessibilityLabel={metricRowLabel(t, {
        metric: title,
        value,
        points: snapshot.points.length,
        note,
        loading: firstLoad,
      })}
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
        {firstLoad ? (
          <ActivityIndicator color={theme.primary} style={styles.loader} />
        ) : (
          <Text style={[styles.value, { color: theme.foreground }]}>
            {value}
          </Text>
        )}
        {note ? (
          <Text style={[styles.note, { color: noteColor }]}>{note}</Text>
        ) : null}
      </View>
      {snapshot.points.length ? (
        <CompactSparkline points={snapshot.points} />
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
