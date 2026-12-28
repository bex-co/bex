import { useState } from "react";
import {
  ActivityIndicator,
  Pressable,
  StyleSheet,
  useWindowDimensions,
  View,
} from "react-native";
import { CARD_INSET, HEADER_SCALE, Label } from "@/components/label";
import { Text } from "@/components/text";
import { SafeAreaView } from "react-native-safe-area-context";
import Ionicons from "@expo/vector-icons/Ionicons";
import { Button } from "@/components/button";
import { DashboardCard } from "@/components/dashboard-card";
import { DashboardScrollView } from "@/components/dashboard-scroll-view";
import { TopBar } from "@/components/top-bar";
import {
  AccessBoundary,
  AccessRequiredCard,
} from "@/features/capabilities/access-required-screen";
import { useHeldAccess } from "@/features/capabilities/use-held-access";
import { openPage } from "@/features/navigation/open-page";
import { useWorkspace } from "@/features/workspaces/workspace-provider";
import { useTranslations } from "@/common/hooks/use-translations";
import { useScreenRecovery } from "@/common/hooks/use-recovery";
import { useLargeText } from "@/common/hooks/window-fit";
import { formatTimestamp } from "@/common/format-util";
import { fontSizes, fontWeights, space, useTheme } from "@/common/theme";
import { sessionPhaseView, type SessionTone } from "./lifecycle";
import { pullRequestText, sessionName } from "./session-text";
import { useAgentSessions } from "./use-agent-sessions";
import { SessionComposer } from "./composer/session-composer-screen";

const ICON = 36;
const CHEVRON = 16;
/** The widest a state gets beside its session, with the chevron after it. */
const STATE_COLUMN = 140;

// ADR087: the session list read is gated on confirmed can_operate — the query
// never mounts without it (a hidden destination issues no requests; this also
// guards a direct deep link while the tab is hidden). A direct link opened
// without it renders the generic unavailable state, with no session metadata
// and no distinguishing a forbidden destination from a nonexistent one.
export function SessionsListScreen() {
  const theme = useTheme().colorTheme;
  return (
    <AccessBoundary
      action="can_operate"
      fallback={
        <SafeAreaView
          edges={["top", "left", "right"]}
          style={[styles.safe, { backgroundColor: theme.background }]}
        >
          <DashboardScrollView
            header={<TopBar />}
            contentContainerStyle={styles.content}
          >
            <AccessRequiredCard action="can_operate" />
          </DashboardScrollView>
        </SafeAreaView>
      }
    >
      <SessionsList />
    </AccessBoundary>
  );
}

function SessionsList() {
  const { t, language } = useTranslations();
  const theme = useTheme().colorTheme;
  const largeText = useLargeText();
  const { width } = useWindowDimensions();
  const { selected } = useWorkspace();
  const [composing, setComposing] = useState(false);
  // The composer and its CTAs additionally require can_create: "view session"
  // must not imply "can delegate". It opens on a current grant, and an open one
  // keeps its text while access is checked again.
  const create = useHeldAccess("can_create");
  const list = useAgentSessions(selected?.id);
  const { sessions, loaded, error } = list;
  const recovery = useScreenRecovery({
    query: list,
    attempt: async () => void (await list.refetch()),
  });

  const toneColor = (tone: SessionTone): string => {
    switch (tone) {
      case "active":
        return theme.primary;
      case "danger":
        return theme.error;
      case "success":
        return theme.success;
      default:
        return theme.mutedForeground;
    }
  };

  const initialLoading = list.loading && !error && !loaded;

  return (
    <SafeAreaView
      edges={["top", "left", "right"]}
      style={[styles.safe, { backgroundColor: theme.background }]}
    >
      <DashboardScrollView
        header={
          <TopBar
            refreshing={
              list.loading && !initialLoading && recovery.reason !== "focus"
            }
            right={
              create.open ? (
                <Pressable
                  disabled={!create.active}
                  accessibilityRole="button"
                  testID="new-agent-session"
                  accessibilityLabel={t("agentSessions.composer.new")}
                  onPress={() => setComposing(true)}
                  hitSlop={4}
                  style={[
                    styles.newButton,
                    { backgroundColor: theme.primaryMuted },
                  ]}
                >
                  <Ionicons name="add" size={20} color={theme.primary} />
                  <Label
                    maxScale={HEADER_SCALE}
                    style={[styles.newLabel, { color: theme.primary }]}
                  >
                    {t("agentSessions.newShort")}
                  </Label>
                </Pressable>
              ) : null
            }
          />
        }
        refreshing={recovery.pulling}
        onRefresh={() => void recovery.manualRetry()}
        contentContainerStyle={styles.content}
      >
        <View style={styles.intro}>
          <Text
            accessibilityRole="header"
            style={[styles.introTitle, { color: theme.foreground }]}
          >
            {t("agentSessions.heading")}
          </Text>
          <Text style={[styles.emptyBody, { color: theme.mutedForeground }]}>
            {t("agentSessions.description")}
          </Text>
        </View>
        {error && loaded ? (
          <Text
            accessibilityRole="alert"
            style={[styles.notice, { color: theme.warning }]}
          >
            {t("agentSessions.refreshError")}
          </Text>
        ) : null}
        {initialLoading ? (
          <DashboardCard>
            <View style={styles.loading}>
              <ActivityIndicator
                accessibilityLabel={t("agentSessions.loading")}
                color={theme.primary}
              />
              <Text
                style={[styles.emptyBody, { color: theme.mutedForeground }]}
              >
                {t("agentSessions.loading")}
              </Text>
            </View>
          </DashboardCard>
        ) : error && !loaded ? (
          <DashboardCard>
            <Text
              accessibilityRole="alert"
              style={[styles.notice, { color: theme.mutedForeground }]}
            >
              {t("agentSessions.unavailable")}
            </Text>
            <Button
              type="outline"
              style={{ marginTop: space.lg }}
              onPress={() => void recovery.manualRetry()}
              loading={recovery.pulling}
            >
              {t("auth.retry")}
            </Button>
          </DashboardCard>
        ) : sessions.length === 0 ? (
          <DashboardCard>
            <View
              style={[
                styles.emptyIcon,
                { backgroundColor: theme.primaryMuted },
              ]}
            >
              <Ionicons
                name="sparkles-outline"
                size={28}
                color={theme.primary}
              />
            </View>
            <Text style={[styles.emptyTitle, { color: theme.foreground }]}>
              {t("agentSessions.emptyTitle")}
            </Text>
            <Text style={[styles.emptyBody, { color: theme.mutedForeground }]}>
              {t("agentSessions.emptyBody")}
            </Text>
            {create.open ? (
              <Button
                disabled={!create.active}
                style={{ marginTop: space.xl }}
                onPress={() => setComposing(true)}
              >
                {t("agentSessions.composer.new")}
              </Button>
            ) : null}
          </DashboardCard>
        ) : (
          <DashboardCard>
            {sessions.map((session, index) => {
              const phase = sessionPhaseView(session.phase);
              const state = (
                <Label
                  inset={
                    largeText
                      ? CARD_INSET + ICON + CHEVRON + 2 * space.sm
                      : width - (STATE_COLUMN - CHEVRON - space.xs)
                  }
                  style={[styles.phase, { color: toneColor(phase.tone) }]}
                >
                  {t(phase.labelKey)}
                </Label>
              );
              return (
                <Pressable
                  key={session.id}
                  accessibilityRole="button"
                  onPress={() => openPage(`/sessions/${session.id}`)}
                  style={({ pressed }) => [
                    styles.row,
                    { opacity: pressed ? 0.65 : 1 },
                    index > 0 && {
                      borderTopColor: theme.border,
                      borderTopWidth: StyleSheet.hairlineWidth,
                    },
                  ]}
                >
                  <View
                    style={[
                      styles.sessionIcon,
                      { backgroundColor: theme.primaryMuted },
                    ]}
                  >
                    <Ionicons
                      name="git-branch-outline"
                      size={20}
                      color={theme.primary}
                    />
                  </View>
                  <View style={styles.rowMain}>
                    <Text
                      // Two lines of the largest text hold two or three words.
                      numberOfLines={largeText ? 4 : 2}
                      style={[styles.name, { color: theme.foreground }]}
                    >
                      {sessionName(session)}
                    </Text>
                    {session.repo ? (
                      <Text
                        numberOfLines={1}
                        style={[styles.repo, { color: theme.mutedForeground }]}
                      >
                        {session.repo}
                      </Text>
                    ) : null}
                    <View style={styles.metaLine}>
                      {[
                        formatTimestamp(session.updatedAt, language),
                        pullRequestText(t, session),
                      ]
                        .filter(Boolean)
                        .map((text) => (
                          <Text
                            key={text}
                            style={[
                              styles.meta,
                              { color: theme.mutedForeground },
                            ]}
                          >
                            {text}
                          </Text>
                        ))}
                    </View>
                    {largeText ? state : null}
                  </View>
                  <View style={styles.rowRight}>
                    {largeText ? null : state}
                    <Ionicons
                      name="chevron-forward"
                      size={CHEVRON}
                      color={theme.mutedForeground}
                    />
                  </View>
                </Pressable>
              );
            })}
            {list.hasMore ? (
              <Button
                type="outline"
                style={styles.loadMore}
                loading={list.loadingMore}
                onPress={() => void list.loadMore().catch(() => undefined)}
                accessibilityLabel={t("agentSessions.loadMore")}
              >
                {t("agentSessions.loadMore")}
              </Button>
            ) : null}
          </DashboardCard>
        )}
      </DashboardScrollView>
      {composing && create.open ? (
        <SessionComposer onClose={() => setComposing(false)} />
      ) : null}
    </SafeAreaView>
  );
}

const styles = StyleSheet.create({
  safe: { flex: 1 },
  content: { gap: space.lg },
  intro: { gap: space.xs },
  introTitle: { fontSize: fontSizes.xl, fontWeight: fontWeights.semibold },
  newButton: {
    flexDirection: "row",
    alignItems: "center",
    gap: space.xs,
    minHeight: 44,
    paddingHorizontal: space.md,
    borderRadius: space.md,
  },
  newLabel: { fontSize: fontSizes.md, fontWeight: fontWeights.semibold },
  emptyIcon: {
    width: 56,
    height: 56,
    borderRadius: space.lg,
    alignItems: "center",
    justifyContent: "center",
    marginBottom: space.lg,
  },
  sessionIcon: {
    width: ICON,
    height: ICON,
    borderRadius: space.sm,
    alignItems: "center",
    justifyContent: "center",
  },
  loading: {
    minHeight: 140,
    justifyContent: "center",
    alignItems: "center",
    gap: space.sm,
  },
  notice: { fontSize: fontSizes.sm, lineHeight: fontSizes.sm * 1.5 },
  emptyTitle: { fontSize: fontSizes.xl, fontWeight: fontWeights.semibold },
  emptyBody: {
    fontSize: fontSizes.sm,
    lineHeight: fontSizes.sm * 1.5,
    marginTop: space.xs,
  },
  row: {
    flexDirection: "row",
    alignItems: "center",
    justifyContent: "space-between",
    paddingVertical: space.md,
    gap: space.sm,
  },
  rowMain: { flex: 1, gap: 2 },
  name: { fontSize: fontSizes.lg, fontWeight: fontWeights.semibold },
  repo: { fontSize: fontSizes.sm },
  metaLine: { flexDirection: "row", flexWrap: "wrap", columnGap: space.sm },
  meta: { fontSize: fontSizes.xs },
  rowRight: {
    flexDirection: "row",
    alignItems: "center",
    gap: space.xs,
    maxWidth: STATE_COLUMN,
    flexShrink: 1,
  },
  loadMore: { marginTop: space.sm },
  phase: {
    flexShrink: 1,
    fontSize: fontSizes.sm,
    fontWeight: fontWeights.medium,
  },
});
