import { useMemo } from "react";
import { Pressable, StyleSheet, View } from "react-native";
import { HEADER_SCALE, INITIALS_SCALE, Label } from "@/components/label";
import Ionicons from "@expo/vector-icons/Ionicons";
import { useTheme } from "@/common/theme";
import { fontSizes, fontWeights, gutter, space } from "@/common/theme";
import { useLargeText } from "@/common/hooks/window-fit";
import { useThemeStyle } from "@/common/hooks/use-theme-style";
import { useTranslations } from "@/common/hooks/use-translations";
import { identityDisplay } from "@/features/profile/current-user";
import { useCurrentUserState } from "@/features/profile/current-user-provider";
import type { ColorTheme } from "@/types/theme-props";
import { useMenuInset } from "./use-menu-inset";

const AVATAR = 40;
const CHEVRON = 20;

const getStyles = (theme: ColorTheme) =>
  StyleSheet.create({
    footer: {
      borderTopWidth: StyleSheet.hairlineWidth,
      borderTopColor: theme.border,
      paddingTop: space.sm,
    },
    identityRow: {
      flexDirection: "row",
      alignItems: "center",
      gap: space.md,
      paddingHorizontal: gutter,
      paddingVertical: space.md,
      minHeight: 52,
    },
    identityPressed: { backgroundColor: theme.primaryMuted },
    avatar: {
      width: AVATAR,
      height: AVATAR,
      borderRadius: AVATAR / 2,
      alignItems: "center",
      justifyContent: "center",
      backgroundColor: theme.primaryMuted,
    },
    avatarText: {
      color: theme.primary,
      fontSize: fontSizes.md,
      fontWeight: fontWeights.medium,
    },
    identityCopy: { flex: 1, minWidth: 0 },
    identityPrimary: {
      fontSize: fontSizes.lg,
      fontWeight: fontWeights.medium,
      color: theme.foreground,
    },
    identitySecondary: {
      marginTop: space.xxs,
      fontSize: fontSizes.sm,
      color: theme.mutedForeground,
    },
    // Retry is its own row (not nested in the settings pressable) so a tap
    // targets exactly one action; padded to line up under the identity text.
    retryRow: {
      paddingLeft: gutter + AVATAR + space.md,
      paddingRight: gutter,
      paddingBottom: space.md,
    },
    retryText: {
      fontSize: fontSizes.sm,
      color: theme.primary,
      fontWeight: fontWeights.medium,
    },
  });

/**
 * Personal section below the workspace list: the avatar/initials and signed-in
 * name/email (or an honest offline/unavailable/"Signed in" state with retry).
 * Tapping it opens the personal Settings — color scheme, language, and logout —
 * so the drawer stays a menu and the settings page owns the preferences and the
 * destructive sign-out.
 */
export function PersonalFooter({ onPress }: { onPress: () => void }) {
  const styles = useThemeStyle(getStyles);
  const theme = useTheme().colorTheme;
  const { t } = useTranslations();
  const current = useCurrentUserState();
  // The row stays on screen below the workspaces and must leave them room, so
  // its texts only double. Settings shows them at their full size.
  const text = {
    inset: useMenuInset() + (AVATAR + space.md) + (CHEVRON + space.md),
    maxScale: HEADER_SCALE,
    numberOfLines: useLargeText() ? undefined : 1,
  };

  const display = useMemo(
    () =>
      identityDisplay(
        current.status === "ready" ? current.user : null,
        t("drawer.signedIn"),
      ),
    [current, t],
  );

  const statusLine =
    current.status === "offline"
      ? t("drawer.identityOffline")
      : current.status === "unavailable"
        ? t("drawer.identityUnavailable")
        : current.status === "loading"
          ? t("drawer.identityLoading")
          : display.secondary;

  const canRetry =
    current.status === "offline" || current.status === "unavailable";

  return (
    <View style={styles.footer}>
      <Pressable
        accessibilityRole="button"
        accessibilityLabel={t("drawer.identityAccessibility", {
          primary: display.primary,
          secondary: statusLine ?? "",
        })}
        accessibilityHint={t("settings.open")}
        onPress={onPress}
        style={({ pressed }) => [
          styles.identityRow,
          pressed && styles.identityPressed,
        ]}
      >
        <View style={styles.avatar}>
          {display.initials ? (
            <Label maxScale={INITIALS_SCALE} style={styles.avatarText}>
              {display.initials}
            </Label>
          ) : (
            <Ionicons name="person" size={20} color={theme.primary} />
          )}
        </View>
        <View style={styles.identityCopy}>
          <Label {...text} style={styles.identityPrimary}>
            {display.primary}
          </Label>
          {statusLine ? (
            <Label {...text} style={styles.identitySecondary}>
              {statusLine}
            </Label>
          ) : null}
        </View>
        <Ionicons
          name="chevron-forward"
          size={CHEVRON}
          color={theme.mutedForeground}
        />
      </Pressable>

      {canRetry ? (
        <Pressable
          accessibilityRole="button"
          accessibilityLabel={t("drawer.identityRetry")}
          hitSlop={8}
          onPress={() => current.retry()}
          style={styles.retryRow}
        >
          <Label {...text} style={styles.retryText}>
            {t("drawer.identityRetry")}
          </Label>
        </Pressable>
      ) : null}
    </View>
  );
}
