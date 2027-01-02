import { forwardRef, useImperativeHandle, useMemo, useRef } from "react";
import { NetworkStatus } from "@apollo/client";
import { useQuery } from "@apollo/client/react";
import { ActivityIndicator, StyleSheet, View } from "react-native";
import { CARD_INSET, Label } from "@/components/label";
import { Text } from "@/components/text";
import { refetchUnlessSkipped } from "@/common/apollo/refetch-unless-skipped";
import { useLastAnswer } from "@/common/apollo/use-last-answer";
import { CompactSparkline } from "@/common/d3/compact-sparkline";
import { useFreshness } from "@/common/hooks/freshness";
import { useForegroundPollInterval } from "@/common/hooks/use-recovery";
import type { Translate } from "@/common/vocabulary";
import { FILLS_ROW, useLargeText } from "@/common/hooks/window-fit";
import { useTranslations } from "@/common/hooks/use-translations";
import { fontSizes, fontWeights, space, useTheme } from "@/common/theme";
import { DashboardCard } from "@/components/dashboard-card";
import { useHeldAccess } from "@/features/capabilities/use-held-access";
import {
  formatMetricValue,
  metricRowLabel,
  newestMetricTimestamp,
  NO_VALUE,
} from "@/features/metrics/series";
import { degradedSourcesNote } from "@/features/usage/usage-glance";
import { MobileKeyValueInsightsDocument } from "@/generated-graphql";
import {
  buildKeyValueInsightSnapshot,
  keyValueAwaitsResume,
  keyValueConnectionHealth,
  keyValueRowFailure,
  type KeyValueInsightMetric,
  type KeyValueRowFailure,
} from "./insights";

const STALE_AFTER_MS = 65_000;

const FAILURE_NOTE = {
  unavailable: "metrics.unavailable",
  error: "metrics.error",
  stale: "metrics.refreshError",
} as const satisfies Record<NonNullable<KeyValueRowFailure>, string>;

export type KeyValueInsightsCardHandle = {
  /** `returning`: the screen is in view again, which shows no spinner. */
  refresh: (returning?: boolean) => Promise<void>;
};

export const KeyValueInsightsCard = forwardRef<
  KeyValueInsightsCardHandle,
  {
    resourceId: string;
    status: string | null | undefined;
    suspended: boolean | string | null | undefined;
    /** A store in memory has no disk. Null: not known. */
    inMemory?: boolean | null;
  }
>(function KeyValueInsightsCard(
  { resourceId, status, suspended, inMemory },
  ref,
) {
  const { t, language } = useTranslations();
  const theme = useTheme().colorTheme;
  const pollInterval = useForegroundPollInterval();
  // Storage, memory and connections are metrics, Render's "View service
  // metrics" (w9/m621): requested and shown only once the capability read
  // allows can_view_activity (ADR087 Hide). Availability comes from the
  // instance's own status and stays for every member.
  const metrics = useHeldAccess("can_view_activity");
  const showMetrics = metrics.open;
  const query = useQuery(MobileKeyValueInsightsDocument, {
    variables: { id: resourceId },
    skip: !showMetrics,
    fetchPolicy: "cache-and-network",
    errorPolicy: "all",
    notifyOnNetworkStatusChange: true,
    pollInterval: metrics.active ? pollInterval : 0,
  });
  const quiet = useRef(false);
  useImperativeHandle(
    ref,
    () => ({
      refresh: async (returning = false) => {
        quiet.current = returning;
        await refetchUnlessSkipped(!metrics.active, () =>
          query.refetch({ id: resourceId }),
        );
      },
    }),
    [metrics.active, query, resourceId],
  );

  const { data, error, stale } = useLastAnswer(query);
  const snapshot = useMemo(() => buildKeyValueInsightSnapshot(data), [data]);
  const freshness = useFreshness(
    snapshot.latestAt ? Date.parse(snapshot.latestAt) : null,
    { staleAfterMs: STALE_AFTER_MS },
  );
  const health = keyValueConnectionHealth({ status, suspended });
  const awaitsResume = keyValueAwaitsResume(suspended, data, snapshot);
  const healthColor =
    health === "available"
      ? theme.success
      : health === "unavailable"
        ? theme.error
        : health === "creating" || health === "restarting"
          ? theme.warning
          : theme.mutedForeground;
  const refreshing =
    query.networkStatus === NetworkStatus.refetch && !quiet.current;
  const initialLoading = query.loading && !error && !data;
  const failureOf = (...metrics: KeyValueInsightMetric[]) =>
    keyValueRowFailure(error, snapshot, metrics);

  return (
    <DashboardCard
      title={t("keyValueInsights.title")}
      right={
        refreshing ? (
          <ActivityIndicator
            accessibilityLabel={t("keyValueInsights.refreshing")}
            color={theme.primary}
          />
        ) : undefined
      }
    >
      {showMetrics ? (
        <Text style={[styles.window, { color: theme.mutedForeground }]}>
          {awaitsResume
            ? t("keyValueInsights.suspended")
            : `${t("keyValueInsights.window")} · ${t(stale ? "freshness.stale" : freshness.label)}`}
        </Text>
      ) : null}
      <View style={[styles.health, { borderTopColor: theme.border }]}>
        <Label style={[styles.name, { color: theme.mutedForeground }]}>
          {t("keyValueInsights.connectionHealth")}
        </Label>
        <View style={styles.healthValue}>
          <View style={[styles.dot, { backgroundColor: healthColor }]} />
          <Label
            inset={CARD_INSET + 10 + space.sm}
            style={[styles.value, styles.healthText, { color: healthColor }]}
          >
            {t(`keyValueInsights.health.${health}`)}
          </Label>
        </View>
      </View>
      {showMetrics ? (
        <>
          {inMemory ? (
            <View style={[styles.noDisk, { borderTopColor: theme.border }]}>
              <Label style={[styles.name, { color: theme.mutedForeground }]}>
                {t("keyValueInsights.storage")}
              </Label>
              <Text style={[styles.note, { color: theme.mutedForeground }]}>
                {t("keyValueInsights.noDisk")}
              </Text>
            </View>
          ) : (
            <InsightRow
              title={t("keyValueInsights.storage")}
              snapshot={snapshot.disk}
              failure={failureOf("disk", "diskCapacity")}
              value={storageValue(snapshot, t, language)}
              freshnessAt={newestMetricTimestamp([
                snapshot.disk,
                snapshot.diskCapacity,
              ])}
              partial={snapshot.disk.partial || snapshot.diskCapacity.partial}
              loading={initialLoading}
              awaitsResume={awaitsResume}
            />
          )}
          <InsightRow
            title={t("keyValueInsights.memory")}
            snapshot={snapshot.memory}
            failure={failureOf("memory")}
            value={metricValue(snapshot.memory, t, language)}
            freshnessAt={newestMetricTimestamp([snapshot.memory])}
            loading={initialLoading}
            awaitsResume={awaitsResume}
          />
          <InsightRow
            title={t("keyValueInsights.connections")}
            snapshot={snapshot.connections}
            failure={failureOf("connections")}
            value={metricValue(snapshot.connections, t, language)}
            freshnessAt={newestMetricTimestamp([snapshot.connections])}
            loading={initialLoading}
            awaitsResume={awaitsResume}
          />
        </>
      ) : null}
    </DashboardCard>
  );
});

function InsightRow({
  title,
  snapshot,
  failure,
  value,
  freshnessAt,
  partial = snapshot.partial,
  loading,
  awaitsResume,
}: {
  title: string;
  snapshot: ReturnType<typeof buildKeyValueInsightSnapshot>["disk"];
  failure: KeyValueRowFailure;
  value: string;
  freshnessAt: string | null;
  partial?: boolean;
  loading: boolean;
  /** The card says above the rows why they are empty. */
  awaitsResume: boolean;
}) {
  const { t } = useTranslations();
  const theme = useTheme().colorTheme;
  const largeText = useLargeText();
  const freshness = useFreshness(freshnessAt ? Date.parse(freshnessAt) : null, {
    staleAfterMs: STALE_AFTER_MS,
  });
  const note = loading
    ? t("metrics.loading", { metric: title })
    : failure
      ? t(FAILURE_NOTE[failure])
      : partial
        ? t("metrics.partial")
        : snapshot.degradedSources.length
          ? degradedSourcesNote(t, snapshot.degradedSources, "metrics.degraded")
          : freshness.status === "stale" && snapshot.current != null
            ? t("freshness.stale")
            : snapshot.current == null && !awaitsResume
              ? t("metrics.noData")
              : null;
  return (
    <View
      accessible
      accessibilityLabel={metricRowLabel(t, {
        metric: title,
        value,
        points: snapshot.points.length,
        // A screen reader can stop here without passing the card's own line.
        note: note ?? (awaitsResume ? t("keyValueInsights.suspended") : null),
        loading,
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
        <Text style={[styles.value, { color: theme.foreground }]}>{value}</Text>
        {note ? (
          <Text
            style={[
              styles.note,
              {
                color:
                  failure === "error"
                    ? theme.error
                    : failure === "stale" ||
                        partial ||
                        snapshot.degradedSources.length ||
                        freshness.status === "stale"
                      ? theme.warning
                      : theme.mutedForeground,
              },
            ]}
          >
            {note}
          </Text>
        ) : null}
      </View>
      {snapshot.points.length ? (
        <CompactSparkline points={snapshot.points} />
      ) : null}
    </View>
  );
}

function metricValue(
  snapshot: { unit: string; current: number | null },
  t: Translate,
  language: string,
): string {
  return formatMetricValue(snapshot.unit, snapshot.current, t, language);
}

function storageValue(
  snapshot: ReturnType<typeof buildKeyValueInsightSnapshot>,
  t: Translate,
  language: string,
): string {
  const used = metricValue(snapshot.disk, t, language);
  const capacity = metricValue(snapshot.diskCapacity, t, language);
  if (snapshot.disk.current == null && snapshot.diskCapacity.current == null) {
    return NO_VALUE;
  }
  if (snapshot.diskCapacity.current == null) return used;
  const percent =
    snapshot.diskUsedPercent == null
      ? ""
      : ` (${formatMetricValue("percentage", snapshot.diskUsedPercent, t, language)})`;
  return `${used} / ${capacity}${percent}`;
}

const styles = StyleSheet.create({
  window: { fontSize: fontSizes.sm, marginBottom: space.sm },
  health: {
    minHeight: 70,
    borderTopWidth: StyleSheet.hairlineWidth,
    paddingVertical: space.md,
  },
  healthValue: {
    flexDirection: "row",
    alignItems: "center",
    gap: space.sm,
    marginTop: space.xs,
  },
  healthText: { flexShrink: 1 },
  dot: { width: 10, height: 10, borderRadius: 5 },
  row: {
    minHeight: 94,
    flexDirection: "row",
    alignItems: "center",
    justifyContent: "space-between",
    gap: space.md,
    borderTopWidth: StyleSheet.hairlineWidth,
    paddingVertical: space.md,
  },
  noDisk: {
    borderTopWidth: StyleSheet.hairlineWidth,
    paddingVertical: space.md,
  },
  stacked: { flexDirection: "column", alignItems: "flex-start" },
  copy: { ...FILLS_ROW, minWidth: 110 },
  name: { fontSize: fontSizes.sm, fontWeight: fontWeights.medium },
  value: { fontSize: fontSizes.lg, fontWeight: "600", marginTop: space.xs },
  note: { fontSize: fontSizes.xs, marginTop: space.xs },
});
