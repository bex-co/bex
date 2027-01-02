import type { ReactNode } from "react";
import { ActivityIndicator, StyleSheet, View } from "react-native";
import { Text } from "@/components/text";
import { SafeAreaView } from "@/components/safe-area-view";
import { DashboardCard } from "@/components/dashboard-card";
import { DashboardScrollView } from "@/components/dashboard-scroll-view";
import { DetailHeader } from "@/components/detail-header";
import {
  SafeActionPanel,
  type MobileActionOption,
} from "@/components/safe-action";
import { useAnnounced } from "@/common/hooks/use-announced";
import { useTranslations } from "@/common/hooks/use-translations";
import { useHeldAccess } from "@/features/capabilities/use-held-access";
import { space, useTheme } from "@/common/theme";
import { OverviewCard, type OverviewDetail } from "./overview-card";

export function DatastoreDetailLayout({
  title,
  subtitle,
  status,
  details,
  loading,
  error,
  refreshing,
  onRefresh,
  options,
  actionsUnavailable,
  children,
}: {
  title: string;
  subtitle: string;
  status: string;
  details: OverviewDetail[];
  loading: boolean;
  error: boolean;
  refreshing: boolean;
  onRefresh: () => void;
  options: MobileActionOption[];
  /** The server could not say which actions are allowed. */
  actionsUnavailable: boolean;
  children?: ReactNode;
}) {
  const operate = useHeldAccess("can_operate");
  const { t } = useTranslations();
  const theme = useTheme().colorTheme;
  useAnnounced([error && t("datastores.loadError")]);
  return (
    <SafeAreaView
      edges={["top", "bottom", "left", "right"]}
      style={[styles.safe, { backgroundColor: theme.background }]}
    >
      <DetailHeader title={title} subtitle={subtitle} />
      <DashboardScrollView
        refreshing={refreshing}
        onRefresh={onRefresh}
        contentContainerStyle={styles.content}
      >
        {error ? (
          <View
            accessibilityRole="alert"
            style={[styles.notice, { borderColor: theme.warning }]}
          >
            <Text style={{ color: theme.warning }}>
              {t("datastores.loadError")}
            </Text>
          </View>
        ) : null}
        {loading ? (
          <DashboardCard>
            <ActivityIndicator color={theme.primary} style={styles.loading} />
          </DashboardCard>
        ) : (
          <>
            <OverviewCard
              title={t("datastores.overview")}
              status={status}
              details={details}
            />
            {children}
            {operate.open ? (
              <DashboardCard title={t("safeActions.cardTitle")}>
                <SafeActionPanel
                  options={options}
                  emptyMessage={
                    actionsUnavailable
                      ? t("resourceActions.blocked.unavailable")
                      : undefined
                  }
                />
              </DashboardCard>
            ) : null}
          </>
        )}
      </DashboardScrollView>
    </SafeAreaView>
  );
}

const styles = StyleSheet.create({
  safe: { flex: 1 },
  content: { gap: space.md },
  notice: { borderWidth: 1, borderRadius: space.sm, padding: space.md },
  loading: { minHeight: 120 },
});
