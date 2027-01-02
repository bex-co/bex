import { useMemo } from "react";
import { useQuery } from "@apollo/client/react";
import { useLocalSearchParams } from "expo-router";
import { DetailHeader } from "@/components/detail-header";
import {
  ActivityIndicator,
  KeyboardAvoidingView,
  StyleSheet,
  View,
} from "react-native";
import { Text } from "@/components/text";
import { SafeAreaView } from "@/components/safe-area-view";
import { mobileConfig } from "@/features/auth/config";
import { authManager } from "@/features/auth/auth-provider";
import { AccessBoundary } from "@/features/capabilities/access-required-screen";
import { InvalidDeepLinkScreen } from "@/features/navigation/invalid-deep-link-screen";
import { validServiceDeepLink } from "@/features/navigation/deep-link";
import {
  hasRequestLines,
  LogSession,
  LogViewer,
  logTypes,
  RestLogTransport,
} from "@/features/logs";
import { useAnnounced } from "@/common/hooks/use-announced";
import { useTranslations } from "@/common/hooks/use-translations";
import { shownName } from "@/common/shown-name";
import { fontSizes, space, useTheme } from "@/common/theme";
import { refetchUnlessSkipped } from "@/common/apollo/refetch-unless-skipped";
import { useScreenRecovery } from "@/common/hooks/use-recovery";
import { Button } from "@/components/button";
import {
  MissingResourceBoundary,
  useWorkspaceItem,
  type OnMissing,
} from "@/features/resources/missing-resource";
import { MobileServiceSupervisionDocument } from "@/generated-graphql";
import { useWorkspace } from "@/features/workspaces/workspace-provider";

export default function ServiceLogsScreen() {
  const { serviceId } = useLocalSearchParams<{
    serviceId?: string | string[];
  }>();
  const { selected } = useWorkspace();
  if (!validServiceDeepLink(serviceId)) return <InvalidDeepLinkScreen />;
  // ADR087: logs require confirmed can_view_logs. The gate sits ABOVE the
  // session construction, so neither the history request nor the SSE stream
  // ever mounts for a Viewer/Billing caller (or before access resolves).
  return (
    <AccessBoundary action="can_view_logs">
      {selected ? (
        <MissingResourceBoundary
          id={serviceId}
          titleKey="service.notFoundTitle"
          bodyKey="service.notFoundBody"
        >
          {(onMissing) => (
            <ServiceLogs
              serviceId={serviceId}
              ownerId={selected.id}
              plan={selected.plan}
              onMissing={onMissing}
            />
          )}
        </MissingResourceBoundary>
      ) : null}
    </AccessBoundary>
  );
}

function ServiceLogs({
  serviceId,
  ownerId,
  plan,
  onMissing,
}: {
  serviceId: string;
  ownerId: string;
  plan: string | null;
  onMissing: OnMissing;
}) {
  const { t } = useTranslations();
  const theme = useTheme().colorTheme;
  // Whose service it is comes first. The service's page, which leads here, has
  // read it already; only a link straight to the logs asks.
  const query = useQuery(MobileServiceSupervisionDocument, {
    variables: { id: serviceId },
    fetchPolicy: "cache-first",
    errorPolicy: "all",
    notifyOnNetworkStatusChange: true,
  });
  const { owned, shown, header } = useWorkspaceItem({
    typename: "Service",
    id: serviceId,
    item: query.data?.service,
    error: query.error,
    onMissing,
  });
  const recovery = useScreenRecovery({
    query,
    everyMs: 0,
    attempt: async () =>
      void (await refetchUnlessSkipped(owned, () => query.refetch())),
  });
  const session = useMemo(
    () =>
      new LogSession(
        new RestLogTransport(mobileConfig.apiOrigin, ownerId, authManager),
        500,
      ),
    [ownerId],
  );
  const offered = logTypes(shown?.type);
  const unread = !owned && !query.loading;
  useAnnounced([unread && t("logs.unavailable")]);
  return (
    <SafeAreaView
      edges={["top", "bottom", "left", "right"]}
      style={[styles.safe, { backgroundColor: theme.background }]}
    >
      <DetailHeader
        title={t("logs.title")}
        subtitle={shownName(header?.displayName || header?.name, serviceId)}
      />
      {owned ? (
        <KeyboardAvoidingView behavior="padding" style={styles.viewer}>
          <LogViewer
            resource={serviceId}
            session={session}
            initialType={offered[0]}
            offered={offered}
            requests={hasRequestLines(shown?.type, plan)}
            instances={shown?.type !== "cron_job"}
            onMissing={onMissing}
          />
        </KeyboardAvoidingView>
      ) : query.loading ? (
        <ActivityIndicator color={theme.primary} style={styles.pending} />
      ) : (
        <View style={styles.pending}>
          <Text
            accessibilityRole="alert"
            style={[styles.message, { color: theme.mutedForeground }]}
          >
            {t("logs.unavailable")}
          </Text>
          <Button type="outline" onPress={() => void recovery.manualRetry()}>
            {t("auth.retry")}
          </Button>
        </View>
      )}
    </SafeAreaView>
  );
}

const styles = StyleSheet.create({
  safe: { flex: 1 },
  viewer: { flex: 1 },
  pending: { padding: space.lg, gap: space.md },
  message: { fontSize: fontSizes.sm, lineHeight: fontSizes.sm * 1.5 },
});
