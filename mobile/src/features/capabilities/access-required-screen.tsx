import { StyleSheet } from "react-native";
import { Text } from "@/components/text";
import { Fragment, useRef, type ReactNode } from "react";
import { SafeAreaView } from "@/components/safe-area-view";
import { Button } from "@/components/button";
import { Covered } from "@/components/covered";
import { DashboardCard } from "@/components/dashboard-card";
import { DashboardScrollView } from "@/components/dashboard-scroll-view";
import { DetailHeader } from "@/components/detail-header";
import { useAnnounced } from "@/common/hooks/use-announced";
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
  const { t } = useTranslations();
  const { generation, rechecking, state, offline } = useCapabilities();
  const { open, active } = useHeldAccess(action);
  // Once covered it stays covered until a grant: a retry must not flash it.
  const covered = useRef(false);
  covered.current = open && !active && (covered.current || !rechecking);
  // Nothing else says that the page is gone: the focus moves to the first button.
  useAnnounced(
    open
      ? covered.current
        ? [
            `${t("access.unconfirmedTitle")},`,
            t(accessMessage(state, offline, false)),
          ]
        : []
      : null,
  );
  if (!open) return fallback;
  return (
    <Fragment key={generation}>
      <RecoveryHoldContext.Provider value={!active}>
        <Covered by={covered.current && fallback}>{children}</Covered>
      </RecoveryHoldContext.Provider>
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
        <Button
          type="outline"
          style={styles.action}
          onPress={() => void capabilities.retry()}
        >
          {t("auth.retry")}
        </Button>
      ) : null}
      <Button type="outline" style={styles.action} onPress={backToStatus}>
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
  const { opening, denied } = useCapabilities();
  if (opening) return <OpeningScreen />;
  // Only an answer restricts: an outage must not read as a lost access.
  const titleKey = denied(action)
    ? "access.restrictedTitle"
    : "access.unconfirmedTitle";
  return (
    <SafeAreaView
      edges={["top", "bottom", "left", "right"]}
      style={[styles.safe, { backgroundColor: theme.background }]}
    >
      <DetailHeader title={t(titleKey)} subtitle="" />
      <DashboardScrollView contentContainerStyle={styles.content}>
        <AccessRequiredCard action={action} />
      </DashboardScrollView>
    </SafeAreaView>
  );
}

const styles = StyleSheet.create({
  safe: { flex: 1 },
  content: { gap: space.lg },
  body: { fontSize: fontSizes.sm, lineHeight: fontSizes.sm * 1.5 },
  action: { marginTop: space.lg },
});
