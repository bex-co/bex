import { useEffect, useRef, useState } from "react";
import { useMutation, useQuery } from "@apollo/client/react";
import { Linking, StyleSheet, View } from "react-native";
import { Label } from "@/components/label";
import { Text } from "@/components/text";
import { SafeAreaView } from "@/components/safe-area-view";
import { DashboardCard } from "@/components/dashboard-card";
import { DashboardScrollView } from "@/components/dashboard-scroll-view";
import { DetailHeader } from "@/components/detail-header";
import { Button } from "@/components/button";
import {
  SafeActionPanel,
  defineSafeAction,
  type MobileActionOption,
} from "@/components/safe-action";
import { useAnnounced } from "@/common/hooks/use-announced";
import { useTranslations } from "@/common/hooks/use-translations";
import {
  useForegroundPollInterval,
  useScreenRecovery,
} from "@/common/hooks/use-recovery";
import { fontSizes, fontWeights, space, useTheme } from "@/common/theme";
import { dataBoundary } from "@/common/apollo/data-boundary";
import { useLastAnswer } from "@/common/apollo/use-last-answer";
import { AccessBoundary } from "@/features/capabilities/access-required-screen";
import { useCapabilities } from "@/features/capabilities/capabilities-provider";
import {
  MobileAgentSessionDocument,
  MobileCancelAgentSessionDocument,
} from "@/generated-graphql";
import {
  MissingResourceBoundary,
  useWorkspaceItem,
  type OnMissing,
} from "@/features/resources/missing-resource";
import { isCancelablePhase, sessionPhaseView } from "../lifecycle";
import { pullRequestText, sessionFailure, sessionName } from "../session-text";
import { isGitHubPrUrl } from "./github-links";
import { sessionDetailPollIntervalMs } from "./session-detail-refresh";

const cancelAgentSession = defineSafeAction(
  "cancel-agent-session",
  "agent-session",
);

// ADR087: the session read is gated on confirmed can_operate — a deep link
// without it renders the generic access state before any fetch, and never
// echoes whether the id exists.
export function SessionDetailScreen({ sessionId }: { sessionId: string }) {
  return (
    <AccessBoundary action="can_operate">
      <MissingResourceBoundary
        id={sessionId}
        titleKey="agentSessions.detail.notFoundTitle"
        bodyKey="agentSessions.detail.notFoundBody"
      >
        {(onMissing) => (
          <SessionDetail sessionId={sessionId} onMissing={onMissing} />
        )}
      </MissingResourceBoundary>
    </AccessBoundary>
  );
}

function SessionDetail({
  sessionId,
  onMissing,
}: {
  sessionId: string;
  onMissing: OnMissing;
}) {
  const { t, formatTime } = useTranslations();
  const theme = useTheme().colorTheme;
  const capabilities = useCapabilities();
  const generation = capabilities.generation;
  const observedSessionId = useRef(sessionId);
  observedSessionId.current = sessionId;
  // Until the first response lands, treat the session as active so a direct
  // deep link into a running session still polls. Terminal phases stop it.
  const [knownPhase, setKnownPhase] = useState<string | null | undefined>(
    undefined,
  );

  useEffect(() => {
    setKnownPhase(undefined);
  }, [sessionId]);

  // Bound cadence for active sessions only. Direct deep links cannot rely on
  // the list's poll to advance phase.
  const everyMs = sessionDetailPollIntervalMs(knownPhase);
  const query = useQuery(MobileAgentSessionDocument, {
    variables: { id: sessionId },
    fetchPolicy: "cache-and-network",
    errorPolicy: "all",
    notifyOnNetworkStatusChange: true,
    pollInterval: useForegroundPollInterval(everyMs),
  });
  const { data, loading, refetch } = query;
  const { error } = useLastAnswer(query);
  const { shown: session } = useWorkspaceItem({
    typename: "AgentSession",
    id: sessionId,
    item: data?.agentSession,
    error: query.error,
    onMissing,
  });

  useEffect(() => {
    setKnownPhase(data?.agentSession?.phase);
  }, [data?.agentSession?.phase]);

  const recovery = useScreenRecovery({
    query,
    everyMs,
    attempt: async ({ signal }) => {
      if (signal.aborted || observedSessionId.current !== sessionId) return;
      const lease = dataBoundary.begin();
      try {
        if (!lease.isCurrent() || lease.signal.aborted) return;
        await refetch();
      } finally {
        lease.finish();
      }
    },
  });

  useEffect(() => {
    // Session / access generation changes must not leave a prior detail's
    // in-flight recovery writing into the new destination.
    recovery.cancel();
  }, [sessionId, generation, recovery.cancel]);

  const [cancelSession] = useMutation(MobileCancelAgentSessionDocument);

  const phase = sessionPhaseView(session?.phase);
  const refreshFailed = Boolean(error && session);
  const staleCached =
    recovery.phase === "failed" && session != null && !refreshFailed;

  const notice = refreshFailed
    ? t("agentSessions.detail.refreshError")
    : staleCached
      ? t("agentSessions.detail.stale")
      : null;
  const unavailable =
    !session && (error || !loading)
      ? t("agentSessions.detail.unavailable")
      : null;
  useAnnounced([notice, unavailable]);
  const failure =
    session?.phase === "failed" && session.failureReason
      ? sessionFailure(t, session)
      : null;
  // A session that had failed before it was opened has nothing new to say.
  useAnnounced(session ? [failure] : null);

  const options: MobileActionOption[] =
    session && isCancelablePhase(session.phase)
      ? [
          {
            key: `agent:cancel:${session.id}`,
            definition: cancelAgentSession,
            target: {
              kind: "agent-session",
              id: session.id,
              label: sessionName(session),
            },
            label: t("agentSessions.detail.cancel"),
            run: async () => {
              try {
                await cancelSession({ variables: { id: session.id } });
                return { status: "accepted_unverified" };
              } catch (cancelError) {
                return { status: "error", error: cancelError };
              }
            },
          },
        ]
      : [];

  return (
    <SafeAreaView
      edges={["top", "bottom", "left", "right"]}
      style={[styles.safe, { backgroundColor: theme.background }]}
    >
      <DetailHeader title={t("agentSessions.detail.title")} subtitle="" />
      <DashboardScrollView
        refreshing={recovery.pulling}
        onRefresh={() => void recovery.manualRetry()}
        contentContainerStyle={styles.content}
      >
        {notice ? (
          <Text
            accessibilityRole="alert"
            style={[styles.notice, { color: theme.warning }]}
          >
            {notice}
          </Text>
        ) : null}
        {unavailable ? (
          <DashboardCard>
            <Text
              accessibilityRole="alert"
              style={[styles.body, { color: theme.mutedForeground }]}
            >
              {unavailable}
            </Text>
          </DashboardCard>
        ) : session ? (
          <>
            <View style={styles.intro}>
              <Text
                accessibilityRole="header"
                style={[styles.name, { color: theme.foreground }]}
              >
                {sessionName(session)}
              </Text>
              {[session.repo, session.branch].filter(Boolean).map((place) => (
                <Text
                  key={place}
                  style={[styles.body, { color: theme.mutedForeground }]}
                >
                  {place}
                </Text>
              ))}
            </View>

            <DashboardCard title={t("agentSessions.detail.overview")}>
              <View style={styles.row}>
                <Text style={[styles.body, { color: theme.mutedForeground }]}>
                  {t("agentSessions.detail.phase")}
                </Text>
                <Label style={[styles.phase, { color: theme[phase.color] }]}>
                  {t(phase.labelKey)}
                </Label>
              </View>
              <Text style={[styles.meta, { color: theme.mutedForeground }]}>
                {t("agentSessions.detail.updated", {
                  time: formatTime(session.updatedAt),
                })}
              </Text>
            </DashboardCard>

            {failure ? (
              <DashboardCard title={t("agentSessions.detail.failure")}>
                <Text
                  accessibilityRole="alert"
                  style={[styles.body, { color: theme.error }]}
                >
                  {failure}
                </Text>
              </DashboardCard>
            ) : null}

            {session.phase !== "failed" && session.deliveryNote ? (
              <DashboardCard title={t("agentSessions.detail.deliveryNote")}>
                <Text style={[styles.body, { color: theme.warning }]}>
                  {session.deliveryNote}
                </Text>
              </DashboardCard>
            ) : null}

            {isGitHubPrUrl(session.prUrl) ? (
              <DashboardCard title={t("agentSessions.detail.pullRequest")}>
                <Text
                  style={[
                    styles.body,
                    styles.pullRequest,
                    { color: theme.mutedForeground },
                  ]}
                >
                  {pullRequestText(t, session) ??
                    t("agentSessions.detail.draftPr")}
                </Text>
                <Button
                  type="outline"
                  onPress={() => void Linking.openURL(session.prUrl!)}
                  accessibilityLabel={t("agentSessions.detail.openPr")}
                >
                  {t("agentSessions.detail.openPr")}
                </Button>
              </DashboardCard>
            ) : null}

            <SafeActionPanel options={options} />
          </>
        ) : null}
      </DashboardScrollView>
    </SafeAreaView>
  );
}

const styles = StyleSheet.create({
  safe: { flex: 1 },
  content: { gap: space.md },
  intro: { gap: space.xs },
  name: { fontSize: fontSizes.xl, fontWeight: fontWeights.semibold },
  // A state that does not fit beside its name goes below it.
  row: {
    flexDirection: "row",
    flexWrap: "wrap",
    alignItems: "center",
    justifyContent: "space-between",
    columnGap: space.md,
  },
  body: { fontSize: fontSizes.sm, lineHeight: fontSizes.sm * 1.5 },
  pullRequest: { marginBottom: space.md },
  meta: { fontSize: fontSizes.xs, marginTop: space.xs },
  phase: { fontSize: fontSizes.sm, fontWeight: fontWeights.medium },
  notice: { fontSize: fontSizes.sm, lineHeight: fontSizes.sm * 1.4 },
});
