import { useEffect, useMemo, useState } from "react";
import { NetworkStatus } from "@apollo/client";
import { useQuery } from "@apollo/client/react";
import {
  ActivityIndicator,
  Pressable,
  StyleSheet,
  useWindowDimensions,
  View,
} from "react-native";
import { CARD_INSET, Label, NAME_LINES } from "@/components/label";
import { Text } from "@/components/text";
import { TextInput } from "@/components/text-input";
import { SafeAreaView } from "@/components/safe-area-view";
import { Icon } from "@/components/icon";
import { Button } from "@/components/button";
import { DashboardCard } from "@/components/dashboard-card";
import { DashboardScrollView } from "@/components/dashboard-scroll-view";
import { TopBar } from "@/components/top-bar";
import { useWorkspace } from "@/features/workspaces/workspace-provider";
import { useHeldAccess } from "@/features/capabilities/use-held-access";
import { openPage } from "@/features/navigation/open-page";
import { FILLS_ROW, useLargeText } from "@/common/hooks/window-fit";
import { useAnnounced } from "@/common/hooks/use-announced";
import { useTranslations } from "@/common/hooks/use-translations";
import { useFreshness } from "@/common/hooks/freshness";
import {
  useForegroundPollInterval,
  useScreenRecovery,
} from "@/common/hooks/use-recovery";
import { refetchUnlessSkipped } from "@/common/apollo/refetch-unless-skipped";
import { useLastAnswer } from "@/common/apollo/use-last-answer";
import { shownName } from "@/common/shown-name";
import { tokenLabel } from "@/common/vocabulary";
import {
  fontSizes,
  fontWeights,
  gutter,
  space,
  useTheme,
} from "@/common/theme";
import { ReceivedInvites } from "@/features/invites/received-invites";
import {
  MobileResourceStatusDocument,
  MobileUsageGlanceDocument,
} from "@/generated-graphql";
import {
  UsageGlanceCard,
  type UsageGlanceCopy,
} from "@/features/usage/usage-glance-card";
import {
  degradedSourcesNote,
  formatUsageTotal,
  usageMeterLabel,
} from "@/features/usage/usage-glance";
import {
  buildResourceGroups,
  summarizeResources,
  filterResourceGroups,
  serviceStatus,
  type ResourceKind,
  type ResourceStatusItem,
} from "./resource-groups";
import { StatusBadge } from "./status-badge";

// Totals move by the hour, except sandbox and agent model usage.
const USAGE_POLL_MS = 5 * 60_000;
const USAGE_RETRY_MS = 60_000;

const FRESHNESS_ICON = 14;
const ICON = 36;
const CHEVRON = 18;
/**
 * The widest a state gets beside its resource, with the chevron after it: room
 * for the longest word of a state in any language, which is Russian.
 */
const STATUS_COLUMN = 152;
// A count grows to twice its size at most, which leaves its word room beside it.
const COUNT_SCALE = 2;

const filters: (ResourceKind | "all")[] = [
  "all",
  "service",
  "database",
  "keyValue",
];

export function ResourceStatusScreen({
  activityOnly = false,
}: {
  activityOnly?: boolean;
}) {
  const { t, language, formatTime } = useTranslations();
  const theme = useTheme().colorTheme;
  const largeText = useLargeText();
  const { selected } = useWorkspace();
  const [filter, setFilter] = useState<ResourceKind | "all">(
    activityOnly ? "service" : "all",
  );
  const [search, setSearch] = useState("");
  const [freshAt, setFreshAt] = useState<Date | null>(null);
  const resourceQuery = useQuery(MobileResourceStatusDocument, {
    variables: { ownerId: selected?.id ?? "" },
    skip: !selected,
    fetchPolicy: "cache-and-network",
    errorPolicy: "all",
    notifyOnNetworkStatusChange: true,
    pollInterval: useForegroundPollInterval(),
  });
  const { loading, refetch, networkStatus } = resourceQuery;
  const { data, error } = useLastAnswer(resourceQuery);
  // The usage glance is billing details (w9/m620): shown, and requested,
  // only once the capability read allows can_view_billing (ADR087 Hide).
  const billing = useHeldAccess("can_view_billing");
  const seesActivity = useHeldAccess("can_view_activity").open;
  const seesLogs = useHeldAccess("can_view_logs").open;
  const showUsage = !activityOnly && billing.open;
  const [usageFailed, setUsageFailed] = useState(false);
  const usageEveryMs = usageFailed ? USAGE_RETRY_MS : USAGE_POLL_MS;
  const usagePollInterval = useForegroundPollInterval(usageEveryMs);
  const usageQuery = useQuery(MobileUsageGlanceDocument, {
    variables: { ownerId: selected?.id ?? "" },
    skip: !selected || !showUsage,
    fetchPolicy: "cache-and-network",
    errorPolicy: "all",
    notifyOnNetworkStatusChange: true,
    pollInterval: billing.active ? usagePollInterval : 0,
  });
  const { error: usageError } = useLastAnswer(usageQuery);
  useEffect(() => {
    if (!usageQuery.loading) setUsageFailed(Boolean(usageQuery.error));
  }, [usageQuery.error, usageQuery.loading]);
  const recovery = useScreenRecovery({
    query: resourceQuery,
    attempt: async () => void (await refetch()),
  });
  // Its own recovery: a return after a minute re-reads the resources alone.
  const usageRecovery = useScreenRecovery({
    query: usageQuery,
    everyMs: usageEveryMs,
    attempt: async () =>
      void (await refetchUnlessSkipped(
        !showUsage || !billing.active || !selected,
        () => usageQuery.refetch(),
      )),
  });
  const freshness = useFreshness(freshAt, { staleAfterMs: 65_000 });

  // The time of an answer. Another screen's read of one service also changes
  // `data`, and must not make the whole list look new.
  const answered =
    Boolean(data) && !error && networkStatus === NetworkStatus.ready;
  useEffect(() => {
    if (answered) setFreshAt(new Date());
  }, [answered]);

  const allGroups = useMemo(() => {
    const services: ResourceStatusItem[] = (data?.services ?? []).flatMap(
      (service) =>
        service?.id
          ? [
              {
                id: service.id,
                name: shownName(
                  service.displayName || service.name,
                  service.id,
                ),
                kind: "service" as const,
                type: service.type || service.runtime || t("resources.service"),
                status: serviceStatus(service, t("resources.unknownStatus")),
                projectId: service.projectId ?? null,
                updatedAt: service.updatedAt ?? null,
              },
            ]
          : [],
    );
    const databases: ResourceStatusItem[] = (data?.databases ?? []).flatMap(
      (database) =>
        database?.id
          ? [
              {
                id: database.id,
                name: shownName(database.name, database.id),
                kind: "database" as const,
                type: database.version
                  ? `PostgreSQL ${database.version}`
                  : "PostgreSQL",
                status:
                  database.suspended === "suspended"
                    ? "suspended"
                    : (database.status ?? t("resources.unknownStatus")),
                projectId: database.projectId ?? null,
                updatedAt: database.updatedAt ?? null,
              },
            ]
          : [],
    );
    const keyValues: ResourceStatusItem[] = (data?.keyValues ?? []).flatMap(
      (keyValue) =>
        keyValue?.id
          ? [
              {
                id: keyValue.id,
                name: shownName(keyValue.name, keyValue.id),
                kind: "keyValue" as const,
                type: keyValue.version
                  ? `Valkey ${keyValue.version}`
                  : "Valkey",
                status:
                  keyValue.suspended === "suspended"
                    ? "suspended"
                    : (keyValue.status ?? t("resources.unknownStatus")),
                projectId: keyValue.projectId ?? null,
                updatedAt: keyValue.updatedAt ?? null,
              },
            ]
          : [],
    );
    const projects = (data?.projects ?? []).flatMap((project) =>
      project?.id
        ? [
            {
              id: project.id,
              name: project.name || project.id,
              serviceIds: project.serviceIds,
              databaseIds: project.databaseIds,
              keyValueIds: project.keyValueIds,
            },
          ]
        : [],
    );
    return buildResourceGroups(projects, [
      ...services,
      ...databases,
      ...keyValues,
    ]);
  }, [data, t]);

  const grouped = useMemo(
    () => filterResourceGroups(allGroups, filter, search),
    [allGroups, filter, search],
  );
  const summary = useMemo(() => summarizeResources(allGroups), [allGroups]);

  const shownGroups = grouped.groups.filter((group) => group.resources.length);
  const resourceCount =
    shownGroups.reduce((sum, group) => sum + group.resources.length, 0) +
    grouped.ungrouped.length;
  const hasFilters =
    Boolean(search.trim()) || (!activityOnly && filter !== "all");
  const initialLoading = loading && !error && !data;
  const errorText =
    error && t(data ? "resources.partialError" : "resources.loadError");
  useAnnounced([errorText]);
  // Activity names only what the caller's role can open on a service's page.
  const [titleKey, bodyKey] = !activityOnly
    ? ["status.overview", "status.body"]
    : !seesActivity
      ? ["resources.filters.service", "activity.bodyState"]
      : [
          "activity.explore",
          seesLogs ? "activity.body" : "activity.bodyWithoutLogs",
        ];
  // Activity lists no databases, so it speaks of services alone.
  const [emptyTitleKey, emptyBodyKey] = hasFilters
    ? ["resources.noMatches", "resources.emptyFilter"]
    : activityOnly
      ? ["activity.noServices", "activity.noServicesBody"]
      : ["resources.emptyTitle", "resources.emptyBody"];
  const usageCopy = useMemo<UsageGlanceCopy>(
    () => ({
      title: t("usageGlance.title"),
      states: {
        complete: t("usageGlance.states.complete"),
        partial: t("usageGlance.states.partial"),
        unknown: t("usageGlance.states.unknown"),
        unavailable: t("usageGlance.states.unavailable"),
        "healthy-empty": t("usageGlance.states.healthy-empty"),
      },
      meter: (kind) => usageMeterLabel(t, kind),
      amount: (kind, total) => formatUsageTotal(kind, total, t, language),
      empty: t("usageGlance.empty"),
      noEvidence: t("usageGlance.noEvidence"),
      through: (timestamp) =>
        t("usageGlance.through", {
          time: formatTime(timestamp),
        }),
      degraded: (sources) => degradedSourcesNote(t, sources),
      refreshUnavailable: t("usageGlance.refreshUnavailable"),
    }),
    [formatTime, language, t],
  );

  return (
    <SafeAreaView
      edges={["top", "left", "right"]}
      style={[styles.safe, { backgroundColor: theme.background }]}
    >
      <DashboardScrollView
        header={
          <TopBar
            refreshing={
              loading && !initialLoading && recovery.reason !== "focus"
            }
          />
        }
        refreshing={recovery.pulling || usageRecovery.pulling}
        onRefresh={() => {
          void recovery.manualRetry();
          void usageRecovery.manualRetry();
        }}
        contentContainerStyle={styles.content}
      >
        <View style={styles.intro}>
          <Label
            accessibilityRole="header"
            inset={2 * gutter}
            style={[styles.sectionTitle, { color: theme.foreground }]}
          >
            {t(titleKey)}
          </Label>
          <Label
            inset={2 * gutter}
            style={[styles.activityHint, { color: theme.mutedForeground }]}
          >
            {t(bodyKey)}
          </Label>
        </View>
        {!activityOnly ? (
          <DashboardCard>
            <View style={largeText ? styles.summaryList : styles.summary}>
              {(["healthy", "review", "unknown"] as const).map((key) => {
                const count = data ? String(summary[key]) : "—";
                const word = t(`status.${key}`);
                return (
                  <View
                    key={key}
                    accessible
                    accessibilityLabel={`${count} ${word}`}
                    style={largeText ? styles.summaryLine : styles.summaryItem}
                  >
                    <Label
                      maxScale={COUNT_SCALE}
                      style={[
                        styles.summaryValue,
                        {
                          color:
                            key === "healthy"
                              ? theme.success
                              : key === "review" && summary[key] > 0
                                ? theme.warning
                                : theme.foreground,
                        },
                      ]}
                    >
                      {count}
                    </Label>
                    <Label
                      style={[
                        styles.summaryLabel,
                        { color: theme.mutedForeground },
                      ]}
                    >
                      {word}
                    </Label>
                  </View>
                );
              })}
            </View>
            <View
              style={[styles.summaryFooter, { borderTopColor: theme.border }]}
            >
              <Icon
                name={
                  error || freshness.status !== "fresh"
                    ? "time-outline"
                    : "sync-outline"
                }
                size={FRESHNESS_ICON}
                color={theme.mutedForeground}
              />
              <Label
                inset={CARD_INSET + FRESHNESS_ICON + space.sm}
                style={[styles.freshness, { color: theme.mutedForeground }]}
              >
                {errorText
                  ? errorText
                  : freshAt
                    ? `${t(freshness.label)} · ${t("resources.updatedAt", {
                        time: formatTime(freshAt),
                      })}`
                    : t(freshness.label)}
              </Label>
            </View>
          </DashboardCard>
        ) : null}
        {activityOnly ? null : <ReceivedInvites />}
        <View
          style={[
            styles.search,
            { backgroundColor: theme.card, borderColor: theme.border },
          ]}
        >
          <Icon name="search-outline" size={20} color={theme.mutedForeground} />
          <TextInput
            testID="resource-search"
            value={search}
            onChangeText={setSearch}
            accessibilityLabel={t("resources.search")}
            placeholder={t("resources.search")}
            placeholderTextColor={theme.mutedForeground}
            autoCapitalize="none"
            autoCorrect={false}
            returnKeyType="search"
            style={[styles.searchInput, { color: theme.foreground }]}
          />
          {search ? (
            <Pressable
              accessibilityRole="button"
              accessibilityLabel={t("resources.clearSearch")}
              onPress={() => setSearch("")}
              style={styles.clearSearch}
            >
              <Icon
                name="close-circle"
                size={20}
                color={theme.mutedForeground}
              />
            </Pressable>
          ) : null}
        </View>
        {!activityOnly ? (
          <View
            accessibilityRole="tablist"
            accessibilityLabel={t("resources.filterLabel")}
            style={styles.filters}
          >
            {filters.map((candidate) => {
              const selectedFilter = candidate === filter;
              return (
                <Pressable
                  key={candidate}
                  testID={`resource-filter-${candidate}`}
                  accessibilityRole="tab"
                  accessibilityState={{ selected: selectedFilter }}
                  accessibilityLabel={t(`resources.filters.${candidate}`)}
                  onPress={() => setFilter(candidate)}
                  style={[
                    styles.filter,
                    {
                      backgroundColor: selectedFilter
                        ? theme.primaryMuted
                        : theme.card,
                      borderColor: selectedFilter
                        ? theme.primary
                        : theme.border,
                    },
                  ]}
                >
                  <Text
                    style={{
                      color: selectedFilter
                        ? theme.primary
                        : theme.mutedForeground,
                      fontWeight: fontWeights.medium,
                    }}
                  >
                    {t(`resources.filters.${candidate}`)}
                  </Text>
                </Pressable>
              );
            })}
          </View>
        ) : null}

        {errorText ? (
          <View
            accessibilityRole="alert"
            style={[styles.notice, { borderColor: theme.warning }]}
          >
            <Label style={{ color: theme.warning }}>{errorText}</Label>
            <Button
              type="outline"
              onPress={() => void recovery.manualRetry()}
              loading={recovery.pulling}
            >
              {t("auth.retry")}
            </Button>
          </View>
        ) : null}

        {initialLoading ? (
          <DashboardCard>
            <View style={styles.loading}>
              <ActivityIndicator color={theme.primary} />
              <Label style={{ color: theme.mutedForeground }}>
                {t("resources.loading")}
              </Label>
            </View>
          </DashboardCard>
        ) : error && !data ? null : resourceCount === 0 ? (
          <DashboardCard>
            <Label
              accessibilityRole="header"
              style={[styles.emptyTitle, { color: theme.foreground }]}
            >
              {t(emptyTitleKey)}
            </Label>
            <Label style={{ color: theme.mutedForeground }}>
              {t(emptyBodyKey)}
            </Label>
            {hasFilters ? (
              <Button
                type="outline"
                style={{ marginTop: space.lg }}
                onPress={() => {
                  setSearch("");
                  setFilter(activityOnly ? "service" : "all");
                }}
              >
                {t("resources.resetFilters")}
              </Button>
            ) : null}
          </DashboardCard>
        ) : (
          <>
            {shownGroups.map((group) => (
              <ResourceGroupCard
                key={group.id}
                name={group.name}
                resources={group.resources}
              />
            ))}
            {grouped.ungrouped.length ? (
              <ResourceGroupCard
                name={t("resources.ungrouped")}
                resources={grouped.ungrouped}
              />
            ) : null}
          </>
        )}
        {showUsage ? (
          usageQuery.loading &&
          !usageError &&
          !usageQuery.data &&
          !usageQuery.previousData ? (
            <DashboardCard title={t("usageGlance.title")}>
              <ActivityIndicator
                accessibilityLabel={t("usageGlance.loading")}
                color={theme.primary}
              />
            </DashboardCard>
          ) : (
            <UsageGlanceCard
              summary={usageQuery.data?.usage ?? usageQuery.previousData?.usage}
              unavailable={Boolean(usageError)}
              copy={usageCopy}
            />
          )
        ) : null}
      </DashboardScrollView>
    </SafeAreaView>
  );
}

function ResourceGroupCard({
  name,
  resources,
}: {
  name: string;
  resources: ResourceStatusItem[];
}) {
  return (
    <DashboardCard title={name} bleed>
      {resources.map((resource) => (
        <ResourceRow
          key={`${resource.kind}:${resource.id}`}
          resource={resource}
        />
      ))}
    </DashboardCard>
  );
}

function ResourceRow({ resource }: { resource: ResourceStatusItem }) {
  const { t } = useTranslations();
  const theme = useTheme().colorTheme;
  const largeText = useLargeText();
  const { width } = useWindowDimensions();
  const copyInset = CARD_INSET + ICON + CHEVRON + 2 * space.md;
  const badge = (
    <StatusBadge
      status={resource.status}
      compact
      inset={
        largeText ? copyInset : width - (STATUS_COLUMN - CHEVRON - space.xs)
      }
    />
  );
  const type = tokenLabel(t, "serviceType", resource.type);
  const href =
    resource.kind === "service"
      ? `/services/${encodeURIComponent(resource.id)}`
      : resource.kind === "database"
        ? `/databases/${encodeURIComponent(resource.id)}`
        : `/key-values/${encodeURIComponent(resource.id)}`;
  return (
    <Pressable
      accessibilityRole="link"
      accessibilityLabel={t("resources.resourceAccessibility", {
        name: resource.name,
        type,
        status: tokenLabel(t, "status", resource.status),
      })}
      onPress={() => openPage(href)}
      style={({ pressed }) => [
        styles.resourceRow,
        { borderTopColor: theme.border, opacity: pressed ? 0.65 : 1 },
      ]}
    >
      <View style={[styles.kindIcon, { backgroundColor: theme.primaryMuted }]}>
        <Icon
          name={
            resource.kind === "service"
              ? "cube-outline"
              : resource.kind === "database"
                ? "server-outline"
                : "flash-outline"
          }
          size={20}
          color={theme.primary}
        />
      </View>
      <View style={styles.resourceCopy}>
        <Text
          {...NAME_LINES}
          style={[styles.resourceName, { color: theme.foreground }]}
        >
          {resource.name}
        </Text>
        <Label
          numberOfLines={largeText ? undefined : 1}
          inset={copyInset}
          style={[styles.meta, { color: theme.mutedForeground }]}
        >
          {type}
        </Label>
        {largeText ? badge : null}
      </View>
      <View style={styles.statusColumn}>
        {largeText ? null : badge}
        <Icon
          name="chevron-forward"
          size={CHEVRON}
          color={theme.mutedForeground}
        />
      </View>
    </Pressable>
  );
}

const styles = StyleSheet.create({
  safe: { flex: 1 },
  content: { gap: space.lg },
  intro: { gap: space.xs },
  sectionTitle: { fontSize: fontSizes.xl, fontWeight: fontWeights.semibold },
  summary: { flexDirection: "row", gap: space.sm },
  summaryItem: { ...FILLS_ROW, gap: space.xs },
  summaryList: { gap: space.xs },
  // A word that does not fit beside its count goes below it.
  summaryLine: {
    flexDirection: "row",
    flexWrap: "wrap",
    alignItems: "baseline",
    columnGap: space.sm,
  },
  summaryValue: {
    fontSize: fontSizes.display,
    fontWeight: fontWeights.semibold,
    fontVariant: ["tabular-nums"],
  },
  summaryLabel: { fontSize: fontSizes.sm },
  summaryFooter: {
    flexDirection: "row",
    alignItems: "center",
    gap: space.sm,
    borderTopWidth: StyleSheet.hairlineWidth,
    marginTop: space.lg,
    paddingTop: space.md,
  },
  search: {
    flexDirection: "row",
    alignItems: "center",
    borderWidth: StyleSheet.hairlineWidth,
    borderRadius: space.md,
    paddingLeft: space.md,
    minHeight: 48,
    gap: space.sm,
  },
  searchInput: {
    flex: 1,
    minWidth: 0,
    fontSize: fontSizes.lg,
    paddingVertical: space.md,
  },
  clearSearch: {
    minWidth: 44,
    minHeight: 44,
    alignItems: "center",
    justifyContent: "center",
  },
  freshness: { flex: 1, fontSize: fontSizes.xs, lineHeight: 18 },
  activityHint: {
    fontSize: fontSizes.md,
    lineHeight: fontSizes.md * 1.5,
    color: undefined,
  },
  filters: { flexDirection: "row", flexWrap: "wrap", gap: space.sm },
  filter: {
    minHeight: 44,
    justifyContent: "center",
    borderWidth: 1,
    borderRadius: 999,
    paddingHorizontal: space.md,
    paddingVertical: space.xs,
  },
  notice: {
    gap: space.md,
    borderWidth: 1,
    borderRadius: space.sm,
    padding: space.md,
  },
  loading: {
    minHeight: 140,
    alignItems: "center",
    justifyContent: "center",
    gap: space.sm,
  },
  emptyTitle: {
    fontSize: fontSizes.lg,
    fontWeight: fontWeights.medium,
    marginBottom: space.xs,
  },
  resourceRow: {
    minHeight: 72,
    flexDirection: "row",
    alignItems: "center",
    paddingHorizontal: gutter,
    paddingVertical: space.md,
    borderTopWidth: StyleSheet.hairlineWidth,
    gap: space.md,
  },
  kindIcon: {
    width: ICON,
    height: ICON,
    borderRadius: 10,
    alignItems: "center",
    justifyContent: "center",
  },
  resourceCopy: { flex: 1, minWidth: 0 },
  resourceName: { fontSize: fontSizes.lg, fontWeight: fontWeights.semibold },
  meta: { fontSize: fontSizes.sm, marginTop: 2 },
  statusColumn: {
    flexShrink: 1,
    maxWidth: STATUS_COLUMN,
    flexDirection: "row",
    alignItems: "center",
    justifyContent: "flex-end",
    gap: space.xs,
  },
});
