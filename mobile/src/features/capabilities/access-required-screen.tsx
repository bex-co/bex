import { StyleSheet, View } from "react-native";
import { Text } from "@/components/text";
import { Fragment, useRef, type ReactNode } from "react";
import { SafeAreaView } from "react-native-safe-area-context";
import { Button } from "@/components/button";
import { DashboardCard } from "@/components/dashboard-card";
import { DashboardScrollView } from "@/components/dashboard-scroll-view";
import { DetailHeader } from "@/components/detail-header";
import { useTranslations } from "@/common/hooks/use-translations";
import { fontSizes, space, useTheme } from "@/common/theme";
import { RecoveryHoldContext } from "@/common/hooks/use-recovery";
import { OpeningScreen } from "@/features/auth/auth-screen";
import { backToStatus } from "@/features/navigation/open-page";
import { useCapabilities } from "./capabilities-provider";
import { useHeldAccess } from "./use-held-access";
import { accessMessage, type CapabilityAction } from "./capability-policy";

/**
 * Mounts a screen on a confirmed grant and keeps it, with everything typed and
 * scrolled, while access is checked again. During the check nothing below runs
 * a poll or a stream; when it fails, `fallback` covers the screen. A confirmed
 * denial and another identity or workspace remove it (ADR087).
 */
export function AccessBoundary({
  children,
  action = "can_view",
  fallback = <AccessRequiredScreen action={action} />,
}: {
  children: ReactNode;
  action?: CapabilityAction;
  fallback?: ReactNode;
}) {
  const { generation, rechecking } = useCapabilities();
  const { open, active } = useHeldAccess(action);
  // Once covered it stays covered until a grant: a retry must not flash it.
  const covered = useRef(false);
  covered.current = open && !active && (covered.current || !rechecking);
  if (!open) return fallback;
  return (
    <Fragment key={generation}>
      <RecoveryHoldContext.Provider value={!active}>
        <View
          style={styles.fill}
          accessibilityElementsHidden={covered.current}
          importantForAccessibility={
            covered.current ? "no-hide-descendants" : "auto"
          }
        >
          {children}
        </View>
      </RecoveryHoldContext.Provider>
      {covered.current ? <View style={styles.cover}>{fallback}</View> : null}
    </Fragment>
  );
}

// ADR087: the generic presentation for a destination the caller cannot open,
// shared by every gated surface so the copy cannot fork: a confirmed denial
// reads as "not available with your access", an unresolved check as the
// neutral checking/unavailable states — never an echo of the resource name,
// and never a distinction between a foreign id and a nonexistent one.
export function AccessRequiredCard({ action }: { action: CapabilityAction }) {
  const { t } = useTranslations();
  const theme = useTheme().colorTheme;
  const capabilities = useCapabilities();
  const bodyKey = accessMessage(
    capabilities.state,
    capabilities.offline,
    capabilities.denied(action),
  );
  return (
    <DashboardCard>
      <Text
        accessibilityRole="alert"
        style={[styles.body, { color: theme.mutedForeground }]}
      >
        {t(bodyKey)}
      </Text>
      {!capabilities.denied(action) && !capabilities.offline ? (
        <Button type="outline" onPress={() => void capabilities.retry()}>
          {t("auth.retry")}
        </Button>
      ) : null}
      <Button
        type="outline"
        style={{ marginTop: space.lg }}
        onPress={backToStatus}
      >
        {t("access.backToStatus")}
      </Button>
    </DashboardCard>
  );
}

// AccessRequiredScreen is the pushed-detail-route shell around the card
// (session detail, logs); tab screens with their own chrome embed
// AccessRequiredCard directly.
export function AccessRequiredScreen({ action }: { action: CapabilityAction }) {
  const { t } = useTranslations();
  const theme = useTheme().colorTheme;
  const { opening } = useCapabilities();
  // Nothing is restricted before the first answer.
  if (opening) return <OpeningScreen />;
  return (
    <SafeAreaView
      edges={["top", "bottom", "left", "right"]}
      style={[styles.safe, { backgroundColor: theme.background }]}
    >
      <DetailHeader title={t("access.restrictedTitle")} subtitle="" />
      <DashboardScrollView contentContainerStyle={styles.content}>
        <AccessRequiredCard action={action} />
      </DashboardScrollView>
    </SafeAreaView>
  );
}

const styles = StyleSheet.create({
  safe: { flex: 1 },
  fill: { flex: 1 },
  cover: { position: "absolute", top: 0, right: 0, bottom: 0, left: 0 },
  content: { gap: space.lg },
  body: { fontSize: fontSizes.sm, lineHeight: fontSizes.sm * 1.5 },
});
