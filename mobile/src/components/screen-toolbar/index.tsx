import type { ReactNode } from "react";
import { StyleSheet, View } from "react-native";
import { Label, NAME_LINES } from "@/components/label";
import {
  fontSizes,
  fontWeights,
  gutter,
  space,
  useTheme,
} from "@/common/theme";

const SIDE = 44;
export const TEXT_SIDE = 96;

// It stays on screen above what it names, and must leave it room.
const MAX_SCALE = 2;

/** Equal action slots keep detail and sheet titles centered, even with one action. */
export function ScreenToolbar({
  title,
  subtitle,
  left,
  right,
  textActions = false,
}: {
  title?: string;
  subtitle?: string;
  left?: ReactNode;
  right?: ReactNode;
  textActions?: boolean;
}) {
  const theme = useTheme().colorTheme;
  const line = {
    inset: 2 * (gutter + space.sm + (textActions ? TEXT_SIDE : SIDE)),
    maxScale: MAX_SCALE,
  };
  return (
    <View style={[styles.bar, { borderBottomColor: theme.border }]}>
      <View style={[styles.side, textActions && styles.textSide]}>{left}</View>
      <View style={styles.copy}>
        {title ? (
          <Label
            accessibilityRole="header"
            {...NAME_LINES}
            {...line}
            style={[styles.title, { color: theme.foreground }]}
          >
            {title}
          </Label>
        ) : null}
        {subtitle ? (
          <Label
            numberOfLines={1}
            {...line}
            style={[styles.subtitle, { color: theme.mutedForeground }]}
          >
            {subtitle}
          </Label>
        ) : null}
      </View>
      <View style={[styles.side, styles.right, textActions && styles.textSide]}>
        {right}
      </View>
    </View>
  );
}

const styles = StyleSheet.create({
  bar: {
    flexDirection: "row",
    alignItems: "center",
    minHeight: 60,
    paddingHorizontal: gutter,
    paddingVertical: space.sm,
    gap: space.sm,
    borderBottomWidth: StyleSheet.hairlineWidth,
  },
  side: {
    width: SIDE,
    minHeight: 44,
    justifyContent: "center",
    alignItems: "flex-start",
  },
  textSide: { width: TEXT_SIDE },
  right: { alignItems: "flex-end" },
  copy: { flex: 1, minWidth: 0, gap: space.xxs },
  title: {
    fontSize: fontSizes.xl,
    fontWeight: fontWeights.semibold,
    textAlign: "center",
  },
  subtitle: { fontSize: fontSizes.sm, textAlign: "center" },
});
