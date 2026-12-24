import {
  forwardRef,
  useEffect,
  useImperativeHandle,
  useMemo,
  useRef,
  useState,
  type ReactNode,
} from "react";
import { NetworkStatus } from "@apollo/client";
import { useQuery } from "@apollo/client/react";
import { StyleSheet, View } from "react-native";
import { Label } from "@/components/label";
import { Text } from "@/components/text";
import { DashboardCard } from "@/components/dashboard-card";
import { refetchUnlessSkipped } from "@/common/apollo/refetch-unless-skipped";
import { useFreshness } from "@/common/hooks/freshness";
import { useForegroundPollInterval } from "@/common/hooks/use-recovery";
import { useLargeText } from "@/common/hooks/window-fit";
import { useTranslations } from "@/common/hooks/use-translations";
import { useHeldAccess } from "@/features/capabilities/use-held-access";
import { fonts, fontSizes, fontWeights, space, useTheme } from "@/common/theme";
import {
  MobilePostgresCapacityDocument,
  MobilePostgresSizesDocument,
  MobilePostgresTableScansDocument,
} from "@/generated-graphql";
import {
  adaptMetricSeries,
  formatMetricValue,
  newestMetricTimestamp,
} from "@/features/metrics/series";
import {
  compactPostgresTableInsights,
  isPostgresInsightBlock,
  isPostgresInsightFailure,
  mergePostgresInsightState,
  POSTGRES_INSIGHT_STALE_AFTER_MS,
  postgresInsightBlock,
  postgresInsightFailure,
  postgresInsightRefusal,
  postgresInsightState,
  type PostgresInsightBlock,
  type PostgresInsightState,
} from "./insights";

// The SQL process list is deliberately ABSENT (ADR087, w6/m138): it requires
// the sensitive OAuth scope the native token never holds, so the request
// could only ever be refused — capacity, sizes, and table-scan telemetry are
// the mobile-scope insight set.

export type PostgresInsightsCardHandle = { refresh: () => Promise<void> };

export const PostgresInsightsCard = forwardRef<
  PostgresInsightsCardHandle,
  {
    databaseId: string;
    status: string | null | undefined;
    suspended: boolean | string | null | undefined;
  }
>(function PostgresInsightsCard({ databaseId, status, suspended }, ref) {
  const { t, language } = useTranslations();
  const theme = useTheme().colorTheme;
  // The disk and connection figures are metrics, Render's "View service
  // metrics" (w9/m621): requested and shown only once the capability read
  // allows can_view_activity (ADR087 Hide). Reachability, logical size and
  // tables come from the database itself and stay for every member.
  const metrics = useHeldAccess("can_view_activity");
  const showMetrics = metrics.open;
  const pollInterval = useForegroundPollInterval();
  const queryOptions = {
    variables: { id: databaseId },
    fetchPolicy: "cache-and-network" as const,
    errorPolicy: "all" as const,
    notifyOnNetworkStatusChange: true,
    pollInterval,
  };
  const capacity = useQuery(MobilePostgresCapacityDocument, {
    ...queryOptions,
    skip: !showMetrics,
    pollInterval: metrics.active ? pollInterval : 0,
  });
  const sizes = useQuery(MobilePostgresSizesDocument, queryOptions);
  const scans = useQuery(MobilePostgresTableScansDocument, queryOptions);
  const refresh = async () => {
    await Promise.all([
      refetchUnlessSkipped(!metrics.active, () =>
        capacity.refetch({ id: databaseId }),
      ),
      sizes.refetch({ id: databaseId }),
      scans.refetch({ id: databaseId }),
    ]);
  };
  const refreshRef = useRef(refresh);
  refreshRef.current = refresh;
  useImperativeHandle(ref, () => ({ refresh: () => refreshRef.current() }), []);

  // The page and these reads poll apart, so either can learn first that the
  // database stopped; the page can also learn first that it runs again.
  const pageBlock = postgresInsightBlock({ status, suspended });
  const sizesBlock = pageBlock ?? postgresInsightRefusal(sizes.error);
  const scansBlock = pageBlock ?? postgresInsightRefusal(scans.error);
  const wasBlocked = useRef(false);
  useEffect(() => {
    if (wasBlocked.current && !pageBlock)
      void refreshRef.current().catch(() => undefined);
    wasBlocked.current = pageBlock !== null;
  }, [pageBlock]);

  const capacityHasData = Boolean(
    capacity.data?.disk ||
    capacity.data?.capacity ||
    capacity.data?.connections,
  );
  const sizesState = usePostgresInsightState(
    sizes.data?.databaseSizes != null,
    sizes.error,
    sizes.networkStatus,
    sizesBlock,
  );
  const scansState = usePostgresInsightState(
    scans.data?.databaseTableScans != null,
    scans.error,
    scans.networkStatus,
    scansBlock,
  );

  const disk = useMemo(
    () => adaptMetricSeries(capacity.data?.disk),
    [capacity.data?.disk],
  );
  const diskCapacity = useMemo(
    () => adaptMetricSeries(capacity.data?.capacity),
    [capacity.data?.capacity],
  );
  const connections = useMemo(
    () => adaptMetricSeries(capacity.data?.connections),
    [capacity.data?.connections],
  );
  const capacityState = usePostgresInsightState(
    capacityHasData,
    capacity.error,
    capacity.networkStatus,
    sizesBlock,
    timestampMilliseconds(
      newestMetricTimestamp([disk, diskCapacity, connections]),
    ),
  );
  const tables = useMemo(
    () =>
      compactPostgresTableInsights(
        sizes.data?.databaseSizes?.tables,
        scans.data?.databaseTableScans,
      ),
    [sizes.data?.databaseSizes?.tables, scans.data?.databaseTableScans],
  );
  const capacitySectionState = showMetrics
    ? mergePostgresInsightState(capacityState, sizesState)
    : sizesState;
  const tablesState = mergePostgresInsightState(sizesState, scansState);
  const counter = (value: number | null) =>
    formatMetricValue("count", value, t, language);

  return (
    <DashboardCard title={t("postgresInsights.title")}>
      <InsightSection
        title={t("postgresInsights.connection")}
        state={sizesState}
      >
        <Label style={[styles.primaryValue, { color: theme.foreground }]}>
          {t(`postgresInsights.connectionState.${sizesState}`)}
        </Label>
      </InsightSection>

      <InsightSection
        title={t("postgresInsights.capacity")}
        state={capacitySectionState}
      >
        <InsightRow
          label={t("postgresInsights.logicalSize")}
          value={sizes.data?.databaseSizes?.database?.sizePretty ?? "—"}
        />
        {showMetrics ? (
          <>
            <InsightRow
              label={t("postgresInsights.diskUsed")}
              value={formatMetricValue(disk.unit, disk.current, t, language)}
            />
            <InsightRow
              label={t("postgresInsights.diskCapacity")}
              value={formatMetricValue(
                diskCapacity.unit,
                diskCapacity.current,
                t,
                language,
              )}
            />
            <InsightRow
              label={t("postgresInsights.connections")}
              value={formatMetricValue(
                connections.unit,
                connections.current,
                t,
                language,
              )}
            />
          </>
        ) : null}
      </InsightSection>

      <InsightSection title={t("postgresInsights.tables")} state={tablesState}>
        {isPostgresInsightBlock(tablesState) ? (
          <Text style={[styles.note, { color: theme.mutedForeground }]}>
            {t(`postgresInsights.blocked.${tablesState}`)}
          </Text>
        ) : tables.length ? (
          tables.map((table) => (
            <View
              key={table.key}
              style={[styles.tableRow, { borderTopColor: theme.border }]}
            >
              <Text
                numberOfLines={1}
                style={[styles.tableName, { color: theme.foreground }]}
              >
                {table.label}
              </Text>
              <Text
                style={[styles.tableMeta, { color: theme.mutedForeground }]}
              >
                {t("postgresInsights.tableSummary", {
                  size: table.sizePretty ?? "—",
                  sequential: counter(table.seqScans),
                  index: counter(table.indexScans),
                  dead: counter(table.deadRows),
                })}
              </Text>
            </View>
          ))
        ) : isPostgresInsightFailure(tablesState) ? null : (
          <Label style={[styles.note, { color: theme.mutedForeground }]}>
            {t("postgresInsights.noTableData")}
          </Label>
        )}
      </InsightSection>
    </DashboardCard>
  );
});

function InsightSection({
  title,
  state,
  children,
}: {
  title: string;
  state: PostgresInsightState;
  children: ReactNode;
}) {
  const { t } = useTranslations();
  const theme = useTheme().colorTheme;
  const largeText = useLargeText();
  const stateColor = isPostgresInsightFailure(state)
    ? theme.error
    : state === "degraded" || state === "stale"
      ? theme.warning
      : theme.mutedForeground;
  return (
    <View style={[styles.section, { borderTopColor: theme.border }]}>
      <View style={[styles.sectionHeader, largeText && styles.stacked]}>
        <Label
          style={[
            styles.sectionTitle,
            !largeText && styles.shrink,
            { color: theme.foreground },
          ]}
        >
          {title}
        </Label>
        <Label style={[styles.state, { color: stateColor }]}>
          {t(`postgresInsights.state.${state}`)}
        </Label>
      </View>
      {isPostgresInsightFailure(state) ? (
        <Text
          accessibilityRole="alert"
          style={[styles.note, { color: stateColor }]}
        >
          {t(
            state === "source-unavailable"
              ? "postgresInsights.sourceUnavailable"
              : "postgresInsights.transportError",
          )}
        </Text>
      ) : (
        children
      )}
    </View>
  );
}

function InsightRow({ label, value }: { label: string; value: string }) {
  const theme = useTheme().colorTheme;
  const largeText = useLargeText();
  return (
    <View style={[styles.metricRow, largeText && styles.stacked]}>
      <Label
        style={[
          styles.metricLabel,
          !largeText && styles.metricLabelBeside,
          { color: theme.mutedForeground },
        ]}
      >
        {label}
      </Label>
      <Text style={[styles.metricValue, { color: theme.foreground }]}>
        {value}
      </Text>
    </View>
  );
}

function usePostgresInsightState(
  hasData: boolean,
  error: unknown,
  networkStatus: NetworkStatus,
  block: PostgresInsightBlock | null,
  sourceObservedAt?: number | null,
): PostgresInsightState {
  const failure = postgresInsightFailure(error, block);
  const [receivedAt, setReceivedAt] = useState<number | null>(null);
  useEffect(() => {
    if (
      sourceObservedAt === undefined &&
      hasData &&
      networkStatus === NetworkStatus.ready &&
      !failure
    ) {
      setReceivedAt(Date.now());
    }
  }, [failure, hasData, networkStatus, sourceObservedAt]);
  const observedAt =
    sourceObservedAt === undefined ? receivedAt : sourceObservedAt;
  const freshness = useFreshness(observedAt, {
    staleAfterMs: POSTGRES_INSIGHT_STALE_AFTER_MS,
  });
  if (
    sourceObservedAt === null &&
    hasData &&
    !failure &&
    !block &&
    networkStatus === NetworkStatus.ready
  ) {
    return "empty";
  }
  return postgresInsightState({
    hasData,
    failure,
    block,
    observedAt,
    now: observedAt == null ? undefined : observedAt + (freshness.ageMs ?? 0),
  });
}

function timestampMilliseconds(timestamp: string | null): number | null {
  if (!timestamp) return null;
  const milliseconds = Date.parse(timestamp);
  return Number.isFinite(milliseconds) ? milliseconds : null;
}

const styles = StyleSheet.create({
  section: {
    gap: space.sm,
    borderTopWidth: StyleSheet.hairlineWidth,
    paddingVertical: space.md,
  },
  sectionHeader: {
    flexDirection: "row",
    alignItems: "center",
    justifyContent: "space-between",
    gap: space.md,
  },
  stacked: {
    flexDirection: "column",
    alignItems: "flex-start",
    gap: space.xxs,
  },
  shrink: { flexShrink: 1 },
  sectionTitle: { fontSize: fontSizes.md, fontWeight: fontWeights.medium },
  state: { fontSize: fontSizes.xs },
  primaryValue: { fontSize: fontSizes.lg, fontWeight: "600" },
  metricRow: {
    flexDirection: "row",
    justifyContent: "space-between",
    gap: space.md,
  },
  metricLabel: { fontSize: fontSizes.sm },
  metricLabelBeside: { flex: 1 },
  metricValue: { fontSize: fontSizes.sm, fontWeight: fontWeights.medium },
  tableRow: {
    borderTopWidth: StyleSheet.hairlineWidth,
    paddingTop: space.sm,
    gap: space.xs,
  },
  tableName: { fontFamily: fonts.mono, fontSize: fontSizes.sm },
  tableMeta: { fontSize: fontSizes.xs },
  note: { fontSize: fontSizes.sm },
});
