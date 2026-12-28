import {
  forwardRef,
  useEffect,
  useImperativeHandle,
  useMemo,
  useRef,
  useState,
} from "react";
import { useMutation, useQuery } from "@apollo/client/react";
import { ActivityIndicator, StyleSheet, View } from "react-native";
import { Label } from "@/components/label";
import { Text } from "@/components/text";
import { Button } from "@/components/button";
import { DashboardCard } from "@/components/dashboard-card";
import {
  SafeActionPanel,
  defineSafeAction,
  type MobileActionOption,
  type MobileActionRunResult,
} from "@/components/safe-action";
import { formatTimestamp } from "@/common/format-util";
import { dataBoundary } from "@/common/apollo/data-boundary";
import { hasAuthoritativeCurrentEvidence } from "@/common/apollo/authoritative-evidence";
import { useLastAnswer } from "@/common/apollo/use-last-answer";
import { useForegroundPollInterval } from "@/common/hooks/use-recovery";
import { useLargeText } from "@/common/hooks/window-fit";
import { useTranslations } from "@/common/hooks/use-translations";
import { useAccessReturn } from "@/features/capabilities/use-access-return";
import { useHeldAccess } from "@/features/capabilities/use-held-access";
import { fonts, fontSizes, fontWeights, space, useTheme } from "@/common/theme";
import {
  MobileCancelCronRunDocument,
  MobileCronRunsDocument,
  MobileRunCronJobDocument,
  type MobileCronRunsQuery,
} from "@/generated-graphql";
import { statusToneColor } from "@/features/resources/resource-groups";
import { isLifecycleSuspended } from "@/features/services/lifecycle";
import {
  executableSnapshot,
  useServerActions,
} from "@/features/capabilities/api/use-resource-actions";
import {
  blockedReasonKey,
  presentAction,
  resourceDecision,
  shownDecision,
} from "@/features/capabilities/resource-actions";
import { useWorkspace } from "@/features/workspaces/workspace-provider";
import {
  CronActionController,
  awaitCronActionObservation,
  type CronActionRequest,
} from "./cron-action-controller";
import {
  cronRunDuration,
  composeCronRunPages,
  currentCronRun,
  isActiveCronRun,
  mergeCronRuns,
  type CronRunSummary,
} from "./cron-history";

const PAGE_SIZE = 10;
const runCronNow = defineSafeAction("run-cron-job", "service");
const cancelCronRun = defineSafeAction("cancel-cron-run", "cron-run");

export type CronRunsCardHandle = {
  /** `keepPages`: earlier runs loaded by hand stay, unless a gap would show. */
  refresh: (keepPages?: boolean) => Promise<void>;
};

export const CronRunsCard = forwardRef<
  CronRunsCardHandle,
  {
    serviceId: string;
    serviceLabel: string;
    suspended: boolean | string | null;
    serviceEvidenceCurrent: boolean;
    onOpenLogs: () => void;
  }
>(function CronRunsCard(
  { serviceId, serviceLabel, suspended, serviceEvidenceCurrent, onOpenLogs },
  ref,
) {
  const { t, language } = useTranslations();
  const theme = useTheme().colorTheme;
  const { selected } = useWorkspace();
  const workspaceId = selected?.id ?? null;
  const canOperate = useHeldAccess("can_operate").open;
  const canViewLogs = useHeldAccess("can_view_logs").open;
  const [extraRuns, setExtraRuns] = useState<CronRunSummary[]>([]);
  const [hasMore, setHasMore] = useState(true);
  const [loadingMore, setLoadingMore] = useState(false);
  const [refreshRequired, setRefreshRequired] = useState(false);
  const [refreshing, setRefreshing] = useState(false);
  const [timeoutKind, setTimeoutKind] = useState<
    "ambiguous" | "convergence" | null
  >(null);
  const [panelEpoch, setPanelEpoch] = useState(0);
  const boundaryRef = useRef(0);
  const serviceIdRef = useRef(serviceId);
  serviceIdRef.current = serviceId;
  const access = useHeldAccess("can_view_activity");
  const mayRead = useRef(access.active);
  mayRead.current = access.active;
  const pollInterval = useForegroundPollInterval();
  const query = useQuery(MobileCronRunsDocument, {
    variables: { serviceId, limit: PAGE_SIZE },
    skip: !access.open,
    fetchPolicy: "cache-and-network",
    errorPolicy: "all",
    notifyOnNetworkStatusChange: true,
    pollInterval: access.active ? pollInterval : 0,
  });
  const history = useLastAnswer(query);
  const [runNow] = useMutation(MobileRunCronJobDocument);
  const [cancelRun] = useMutation(MobileCancelCronRunDocument);

  const firstPage = useMemo(
    () => cronRuns(history.data?.cronJobRuns),
    [history.data?.cronJobRuns],
  );
  const runs = useMemo(
    () => composeCronRunPages(firstPage, extraRuns),
    [extraRuns, firstPage],
  );
  // Authoritative cron eligibility (serverActions): the server's suspended,
  // billing, and active-run preconditions replace the card's local
  // suspended/active-run presentation predicates. History still selects the
  // concrete cancel target row.
  const serverState = useServerActions(
    serviceId,
    suspended,
    runs[0]?.id,
    runs[0]?.status,
  );
  const serverSnapshot =
    serverState.status === "ready" ? serverState.snapshot : null;
  const executable = executableSnapshot(serverState);
  const runDecision = serverSnapshot
    ? shownDecision(serverSnapshot, workspaceId, serviceId, "cron_run_now")
    : null;
  const cancelDecision = serverSnapshot
    ? shownDecision(serverSnapshot, workspaceId, serviceId, "cron_cancel_run")
    : null;
  const cronBlockedCopy = (
    decision: typeof runDecision,
  ): string | undefined => {
    const presentation = presentAction(decision);
    return decision && presentation.kind === "blocked"
      ? t(blockedReasonKey(presentation.precondition, decision.action))
      : undefined;
  };
  // Confirm-time gate reads, mirroring the service card: the run closures
  // below execute when the user confirms, so they re-read the CURRENT
  // projection snapshot instead of silently reusing render-time eligibility.
  const serverSnapshotRef = useRef(executable);
  serverSnapshotRef.current = executable;
  const workspaceIdRef = useRef(workspaceId);
  workspaceIdRef.current = workspaceId;
  function cronGateFor(action: "cron_run_now" | "cron_cancel_run") {
    const snapshot = serverSnapshotRef.current;
    if (!snapshot) return null;
    const decision = resourceDecision(
      snapshot,
      workspaceIdRef.current,
      serviceIdRef.current,
      action,
    );
    return decision
      ? { outcome: decision.outcome, precondition: decision.precondition }
      : null;
  }

  const controllerRef = useRef<CronActionController | null>(null);
  const mutationsRef = useRef({ runNow, cancelRun });
  mutationsRef.current = { runNow, cancelRun };
  if (!controllerRef.current) {
    controllerRef.current = new CronActionController({
      run: async (id, signal) => {
        const result = await mutationsRef.current.runNow({
          variables: { id },
          context: { fetchOptions: { signal } },
        });
        return { run: result.data?.runCronJob };
      },
      cancel: async (id, runId, signal) => {
        const result = await mutationsRef.current.cancelRun({
          variables: { serviceId: id, runId },
          context: { fetchOptions: { signal } },
        });
        return { run: result.data?.cancelCronJobRun };
      },
    });
  }

  useEffect(() => {
    boundaryRef.current += 1;
    setExtraRuns([]);
    setHasMore(true);
    setRefreshRequired(false);
    setTimeoutKind(null);
    return () => {
      boundaryRef.current += 1;
      controllerRef.current?.clear();
    };
  }, [serviceId]);

  useEffect(
    () =>
      dataBoundary.registerResetHandler(() => {
        boundaryRef.current += 1;
        controllerRef.current?.clear();
        setExtraRuns([]);
        setHasMore(true);
        setLoadingMore(false);
        // Fail closed until the new identity/workspace proves current history.
        setRefreshRequired(true);
        setRefreshing(false);
        setTimeoutKind(null);
        setPanelEpoch((current) => current + 1);
      }),
    [],
  );

  useEffect(() => {
    if (!query.loading && extraRuns.length === 0) {
      setHasMore(firstPage.length === PAGE_SIZE);
    }
  }, [extraRuns.length, firstPage.length, query.loading]);

  async function refreshHistory(
    expectedBoundary = boundaryRef.current,
    expectedService = serviceId,
    keepPages = false,
  ): Promise<CronRunSummary[] | null> {
    if (!mayRead.current) throw new Error("cron history access unconfirmed");
    const result = await query.refetch({
      serviceId: expectedService,
      limit: PAGE_SIZE,
    });
    if (
      boundaryRef.current !== expectedBoundary ||
      serviceIdRef.current !== expectedService
    ) {
      throw new Error("cron data boundary changed");
    }
    // A read that failed is not an empty history.
    if (result.error || !result.data) return null;
    const refreshed = cronRuns(result.data.cronJobRuns);
    const known = new Set(runs.map((run) => run.id));
    if (
      keepPages &&
      extraRuns.length > 0 &&
      refreshed.some((run) => known.has(run.id))
    ) {
      setExtraRuns(runs);
      return refreshed;
    }
    setExtraRuns([]);
    setHasMore(refreshed.length === PAGE_SIZE);
    return refreshed;
  }

  async function authoritativeRefresh(keepPages = false) {
    if (!mayRead.current) return;
    const boundary = boundaryRef.current;
    const requestedService = serviceId;
    setRefreshing(true);
    try {
      const refreshed = await refreshHistory(
        boundary,
        requestedService,
        keepPages,
      );
      if (
        !refreshed ||
        boundaryRef.current !== boundary ||
        serviceIdRef.current !== requestedService
      ) {
        return;
      }
      setRefreshRequired(false);
      setTimeoutKind(null);
      controllerRef.current?.markAuthoritativelyRefreshed(requestedService);
      // Run history changed, so cron preconditions may have flipped.
      void serverState.refresh().catch(() => undefined);
    } finally {
      if (
        boundaryRef.current === boundary &&
        serviceIdRef.current === requestedService
      ) {
        setRefreshing(false);
      }
    }
  }

  useImperativeHandle(ref, () => ({ refresh: authoritativeRefresh }));
  useAccessReturn(access, pollInterval > 0, () => authoritativeRefresh(true));

  async function loadMore() {
    const boundary = boundaryRef.current;
    const requestedService = serviceId;
    const cursor = runs.at(-1)?.id;
    if (!cursor || !hasMore || loadingMore || !mayRead.current) return;
    setLoadingMore(true);
    try {
      const result = await query.fetchMore({
        variables: { serviceId: requestedService, cursor, limit: PAGE_SIZE },
      });
      if (
        boundaryRef.current !== boundary ||
        serviceIdRef.current !== requestedService
      ) {
        return;
      }
      const page = cronRuns(result.data?.cronJobRuns);
      setExtraRuns((current) => mergeCronRuns(current, page));
      setHasMore(page.length === PAGE_SIZE);
    } finally {
      if (
        boundaryRef.current === boundary &&
        serviceIdRef.current === requestedService
      ) {
        setLoadingMore(false);
      }
    }
  }

  async function execute(
    request: CronActionRequest,
    onAccepted?: () => void,
  ): Promise<MobileActionRunResult> {
    const boundary = boundaryRef.current;
    const result = await controllerRef.current!.execute(request);
    if (boundaryRef.current !== boundary) return { status: "not_allowed" };
    if (result.outcome === "rejected") {
      if (result.refreshRequired) setRefreshRequired(true);
      return { status: "error", error: result.error };
    }
    if (result.outcome === "accepted") onAccepted?.();
    try {
      const observation = await awaitCronActionObservation({
        request,
        result,
        refresh: async () => {
          if (boundaryRef.current !== boundary) {
            throw new Error("cron data boundary changed");
          }
          const refreshed = await refreshHistory(boundary, request.serviceId);
          if (boundaryRef.current !== boundary) {
            throw new Error("cron data boundary changed");
          }
          return refreshed ?? [];
        },
      });
      if (boundaryRef.current !== boundary) return { status: "not_allowed" };
      if (observation.observed) {
        setRefreshRequired(false);
        setTimeoutKind(null);
        controllerRef.current?.markAuthoritativelyRefreshed(request.serviceId);
        void serverState.refresh().catch(() => undefined);
        return { status: "success" };
      }
    } catch {
      // A failed authoritative read cannot make an uncertain mutation safe to
      // repeat. The explicit refresh control below is the recovery boundary.
    }
    if (boundaryRef.current !== boundary) return { status: "not_allowed" };
    controllerRef.current?.requireAuthoritativeRefresh(request.serviceId);
    setRefreshRequired(true);
    setTimeoutKind(result.outcome === "unknown" ? "ambiguous" : "convergence");
    return { status: "timeout" };
  }

  const activeRun = currentCronRun(runs);
  const actionOptions: MobileActionOption[] = [];
  const historyEvidenceCurrent = hasAuthoritativeCurrentEvidence({
    networkStatus: query.networkStatus,
    error: query.error,
    hasData: query.data !== undefined,
  });
  const checking =
    !historyEvidenceCurrent || !serviceEvidenceCurrent || !executable;
  // Fail closed: without the projection for this exact service, neither
  // option can claim server eligibility. While either is being re-read, the
  // options stay as they were and cannot run.
  if (
    !refreshRequired &&
    query.data !== undefined &&
    !query.error &&
    serverSnapshot !== null
  ) {
    if (presentAction(runDecision).kind !== "hidden") {
      actionOptions.push({
        key: "cron:run",
        definition: runCronNow,
        target: { kind: "service", id: serviceId, label: serviceLabel },
        label: t("cron.runNow"),
        disabledReason: cronBlockedCopy(runDecision),
        checking,
        run: (_confirmation, retryIdentity, accepted) =>
          execute(
            {
              requestId: retryIdentity!,
              action: "run",
              serviceId,
              server: cronGateFor("cron_run_now"),
            },
            accepted,
          ),
      });
    }
    // Cancel names the concrete active row; the server answers only whether
    // one exists. Blocked-without-target (no_active_run) stays absent — the
    // empty history itself is the explanation.
    if (
      cancelDecision !== null &&
      presentAction(cancelDecision).kind === "ready" &&
      activeRun
    ) {
      actionOptions.push({
        key: `cron:cancel:${activeRun.id}`,
        definition: cancelCronRun,
        target: { kind: "cron-run", id: activeRun.id, label: activeRun.id },
        label: t("cron.cancelCurrent"),
        checking,
        run: (_confirmation, retryIdentity, accepted) =>
          execute(
            {
              requestId: retryIdentity!,
              action: "cancel",
              serviceId,
              server: cronGateFor("cron_cancel_run"),
              target: activeRun,
            },
            accepted,
          ),
      });
    }
  }

  const initialLoading =
    (query.loading || !access.open) && !history.error && !history.data;
  return (
    <DashboardCard title={t("cron.title")}>
      <Text style={[styles.description, { color: theme.mutedForeground }]}>
        {t("cron.description")}
      </Text>

      {isLifecycleSuspended(suspended) ? (
        <Text style={[styles.notice, { color: theme.warning }]}>
          {t("cron.suspended")}
        </Text>
      ) : null}
      {refreshRequired ? (
        <View style={styles.refreshBoundary} accessibilityRole="alert">
          <Text style={{ color: theme.warning }}>
            {t("cron.refreshRequired")}
          </Text>
          <Button
            type="outline"
            loading={refreshing}
            disabled={refreshing}
            onPress={() => void authoritativeRefresh().catch(() => undefined)}
            accessibilityLabel={t("cron.refresh")}
          >
            {refreshing ? t("cron.refreshing") : t("cron.refresh")}
          </Button>
        </View>
      ) : null}

      {canOperate ? (
        <SafeActionPanel
          key={`${serviceId}:${panelEpoch}`}
          options={actionOptions}
          feedbackMessages={
            timeoutKind
              ? {
                  "timeout-unknown":
                    timeoutKind === "ambiguous"
                      ? t("cron.feedback.ambiguous")
                      : t("cron.feedback.convergenceTimeout"),
                }
              : undefined
          }
        />
      ) : null}

      <View style={[styles.divider, { borderTopColor: theme.border }]} />
      {history.error && runs.length ? (
        <Text
          accessibilityRole="alert"
          style={[styles.refreshError, { color: theme.warning }]}
        >
          {t("cron.refreshError")}
        </Text>
      ) : null}
      {initialLoading ? (
        <ActivityIndicator color={theme.primary} style={styles.loader} />
      ) : history.error && runs.length === 0 ? (
        <Text style={{ color: theme.error }}>{t("cron.loadError")}</Text>
      ) : runs.length === 0 ? (
        <Text style={{ color: theme.mutedForeground }}>{t("cron.empty")}</Text>
      ) : (
        <View>
          {runs.map((run) => (
            <CronRunRow key={run.id} run={run} language={language} />
          ))}
          {hasMore ? (
            <Button
              type="outline"
              style={styles.loadMore}
              loading={loadingMore}
              disabled={loadingMore}
              onPress={() => void loadMore().catch(() => undefined)}
              accessibilityLabel={t("cron.loadMore")}
            >
              {t("cron.loadMore")}
            </Button>
          ) : null}
        </View>
      )}

      {canViewLogs ? (
        <Button
          type="outline"
          style={styles.logs}
          onPress={onOpenLogs}
          accessibilityLabel={t("cron.openLogs")}
        >
          {t("cron.openLogs")}
        </Button>
      ) : null}
    </DashboardCard>
  );
});

function CronRunRow({
  run,
  language,
}: {
  run: CronRunSummary;
  language: string;
}) {
  const { t } = useTranslations();
  const theme = useTheme().colorTheme;
  const largeText = useLargeText();
  const duration = cronRunDuration(run);
  // Not the green of "running", which is a healthy service's status.
  const statusColor = isActiveCronRun(run.status)
    ? theme.warning
    : statusToneColor(run.status, theme);
  return (
    <View
      style={[
        styles.row,
        largeText && styles.rowStacked,
        { borderTopColor: theme.border },
      ]}
    >
      <View style={!largeText && styles.rowCopy}>
        <Text
          style={[styles.runId, { color: theme.foreground }]}
          numberOfLines={1}
        >
          {run.id}
        </Text>
        <Text style={[styles.timing, { color: theme.mutedForeground }]}>
          {t("cron.started", {
            time: run.startedAt
              ? formatTimestamp(run.startedAt, language)
              : t("cron.notStarted"),
          })}
        </Text>
        {run.finishedAt ? (
          <Text style={[styles.timing, { color: theme.mutedForeground }]}>
            {t("cron.finished", {
              time: formatTimestamp(run.finishedAt, language),
            })}
          </Text>
        ) : null}
        {duration ? (
          <Text style={[styles.timing, { color: theme.mutedForeground }]}>
            {t("cron.duration", { duration })}
          </Text>
        ) : null}
      </View>
      <Label style={[styles.status, { color: statusColor }]}>
        {t(`cron.status.${cronStatusKey(run.status)}`)}
      </Label>
    </View>
  );
}

function cronRuns(
  values: MobileCronRunsQuery["cronJobRuns"] | undefined,
): CronRunSummary[] {
  return (values ?? []).flatMap((run) =>
    run?.id?.trim()
      ? [
          {
            id: run.id.trim(),
            status: run.status?.trim() || "unknown",
            startedAt: run.startedAt ?? null,
            finishedAt: run.finishedAt ?? null,
          },
        ]
      : [],
  );
}

function cronStatusKey(
  status: string,
): "pending" | "running" | "successful" | "failed" | "canceled" | "unknown" {
  switch (status.toLowerCase()) {
    case "pending":
      return "pending";
    case "running":
      return "running";
    case "successful":
    case "succeeded":
      return "successful";
    case "failed":
    case "unsuccessful":
      return "failed";
    case "canceled":
      return "canceled";
    default:
      return "unknown";
  }
}

const styles = StyleSheet.create({
  description: { lineHeight: 21, marginBottom: space.md },
  notice: { marginBottom: space.md },
  refreshBoundary: { gap: space.sm, marginBottom: space.md },
  divider: {
    borderTopWidth: StyleSheet.hairlineWidth,
    marginTop: space.md,
  },
  refreshError: { marginVertical: space.md },
  loader: { minHeight: 88 },
  row: {
    flexDirection: "row",
    alignItems: "flex-start",
    gap: space.md,
    borderTopWidth: StyleSheet.hairlineWidth,
    paddingVertical: space.md,
  },
  rowStacked: { flexDirection: "column", gap: space.xs },
  rowCopy: { flex: 1, minWidth: 0 },
  runId: {
    fontFamily: fonts.mono,
    fontSize: fontSizes.xs,
    fontWeight: fontWeights.medium,
  },
  timing: { fontSize: fontSizes.xs, marginTop: space.xxs },
  status: { fontSize: fontSizes.sm },
  loadMore: { marginTop: space.sm },
  logs: { marginTop: space.md },
});
