import type { ReactNode } from "react";
import { StyleSheet, useWindowDimensions, View } from "react-native";
import { useWindowControls } from "@/common/hooks/use-window-controls";
import { HEADER_SCALE, Label, NAME_LINES } from "@/components/label";
import {
  fontSizes,
  fontWeights,
  gutter,
  space,
  useTheme,
} from "@/common/theme";

const SIDE = 44;
export const TEXT_SIDE = 96;

/**
 * Equal action slots keep detail and sheet titles centered, even with one action.
 *
 * Beside the controls of an iPad's window the title stays in the middle of the
 * window while it fits there, and a longer one takes the room at the right.
 */
export function ScreenToolbar({
  title,
  subtitle,
  left,
  right,
  textActions = false,
  inSheet = false,
}: {
  title?: string;
  subtitle?: string;
  left?: ReactNode;
  right?: ReactNode;
  textActions?: boolean;
  /** At the top of a bottom sheet, which stays below the window's controls. */
  inSheet?: boolean;
}) {
  const theme = useTheme().colorTheme;
  const { width } = useWindowDimensions();
  const { left: besideControls } = useWindowControls();
  const controls = inSheet ? 0 : besideControls;
  const side = textActions ? TEXT_SIDE : SIDE;
  const line = {
    inset: controls + 2 * (gutter + space.sm + side),
    maxScale: HEADER_SCALE,
  };
  return (
    <View style={[styles.bar, { borderBottomColor: theme.border }]}>
      <View style={[styles.side, { width: side, marginLeft: controls }]}>
        {left}
      </View>
      <View
        style={[
          styles.copy,
          controls > 0 && [styles.beside, { maxWidth: width - line.inset }],
        ]}
      >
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
            {...NAME_LINES}
            {...line}
            style={[styles.subtitle, { color: theme.mutedForeground }]}
          >
            {subtitle}
          </Label>
        ) : null}
      </View>
      <View
        style={[
          styles.side,
          styles.right,
          { width: side + controls, minWidth: side },
        ]}
      >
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
    minHeight: 44,
    justifyContent: "center",
    alignItems: "flex-start",
  },
  right: { flexShrink: 1, alignItems: "flex-end" },
  // `flex: 1` in parts: Yoga gives no other `flexBasis` a say beside that.
  copy: {
    flexGrow: 1,
    flexShrink: 1,
    flexBasis: 0,
    minWidth: 0,
    gap: space.xxs,
  },
  // As wide as its texts, up to `maxWidth`: only the room at the right shrinks.
  beside: { flexBasis: "auto", flexShrink: 0 },
  title: {
    fontSize: fontSizes.xl,
    fontWeight: fontWeights.semibold,
    textAlign: "center",
  },
  subtitle: { fontSize: fontSizes.sm, textAlign: "center" },
});
