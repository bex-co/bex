import type { ReactNode } from "react";
import { ActivityIndicator, StyleSheet } from "react-native";
import { fontSizes, fontWeights, space, useTheme } from "@/common/theme";
import { useTranslations } from "@/common/hooks/use-translations";
import { Button } from "@/components/button";
import { MessageScreen, MessageText } from "@/components/message-screen";

export function AuthStateScreen({
  titleKey,
  bodyKey,
  noticeKey,
  actionKey,
  busy = false,
  onAction,
  secondaryActionKey,
  onSecondaryAction,
  children,
}: {
  titleKey: string;
  bodyKey?: string;
  noticeKey?: string;
  actionKey?: string;
  busy?: boolean;
  onAction?: () => void;
  secondaryActionKey?: string;
  onSecondaryAction?: () => void;
  children?: ReactNode;
}) {
  const theme = useTheme().colorTheme;
  const { t } = useTranslations();
  return (
    <MessageScreen>
      {busy ? <ActivityIndicator color={theme.primary} size="large" /> : null}
      <MessageText
        accessibilityRole="header"
        style={[styles.title, { color: theme.foreground }]}
      >
        {t(titleKey)}
      </MessageText>
      {bodyKey ? (
        <MessageText style={[styles.body, { color: theme.mutedForeground }]}>
          {t(bodyKey)}
        </MessageText>
      ) : null}
      {noticeKey ? (
        <MessageText
          accessibilityLiveRegion="polite"
          style={[styles.body, { color: theme.foreground }]}
        >
          {t(noticeKey)}
        </MessageText>
      ) : null}
      {children}
      {actionKey && onAction ? (
        <Button
          style={styles.action}
          onPress={onAction}
          disabled={busy}
          loading={busy}
          accessibilityLabel={t(actionKey)}
        >
          {t(actionKey)}
        </Button>
      ) : null}
      {secondaryActionKey && onSecondaryAction ? (
        <Button
          type="outline"
          style={styles.action}
          onPress={onSecondaryAction}
          disabled={busy}
          accessibilityLabel={t(secondaryActionKey)}
        >
          {t(secondaryActionKey)}
        </Button>
      ) : null}
    </MessageScreen>
  );
}

/** The one screen from launch until there is something to show. */
export function OpeningScreen() {
  return (
    <AuthStateScreen
      titleKey="auth.loadingTitle"
      bodyKey="auth.loadingBody"
      busy
    />
  );
}

const styles = StyleSheet.create({
  title: {
    fontSize: fontSizes.display,
    fontWeight: fontWeights.medium,
    textAlign: "center",
    lineHeight: fontSizes.display * 1.2,
  },
  body: {
    fontSize: fontSizes.md,
    lineHeight: fontSizes.md * 1.5,
    textAlign: "center",
  },
  action: { alignSelf: "stretch", marginTop: space.sm },
});
