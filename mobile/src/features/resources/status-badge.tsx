import { StyleSheet, View } from "react-native";
import { CARD_INSET, Label } from "@/components/label";
import { useLargeText } from "@/common/hooks/window-fit";
import { tokenLabel } from "@/common/vocabulary";
import { useTranslations } from "@/common/hooks/use-translations";
import { fontSizes, fontWeights, space, useTheme } from "@/common/theme";
import { statusToneColor } from "./resource-groups";

const DOT = 10;

/**
 * Dot + label for a resource status: one place owns the tone color and the
 * enum-token presentation so screens can't show a raw token or drift on
 * styling. `compact` is the list-row variant, one line beside the name until
 * the text is large; the default suits detail cards. `inset` is how much
 * narrower than the window the badge's line is.
 */
export function StatusBadge({
  status,
  compact = false,
  inset = CARD_INSET,
}: {
  status: string;
  compact?: boolean;
  inset?: number;
}) {
  const largeText = useLargeText();
  const { t } = useTranslations();
  const theme = useTheme().colorTheme;
  const color = statusToneColor(status, theme);
  return (
    <View style={[styles.row, compact ? styles.rowCompact : null]}>
      <View
        style={[
          compact ? styles.dotCompact : styles.dot,
          { backgroundColor: color },
        ]}
      />
      <Label
        numberOfLines={compact && !largeText ? 1 : undefined}
        inset={inset + DOT + space.sm}
        style={[compact ? styles.textCompact : styles.text, { color }]}
      >
        {tokenLabel(t, "status", status)}
      </Label>
    </View>
  );
}

const styles = StyleSheet.create({
  row: { flexDirection: "row", alignItems: "center", gap: space.sm },
  rowCompact: { gap: space.xs, flexShrink: 1 },
  dot: { width: DOT, height: DOT, borderRadius: DOT / 2 },
  dotCompact: { width: 8, height: 8, borderRadius: 4 },
  text: {
    flexShrink: 1,
    fontSize: fontSizes.lg,
    fontWeight: fontWeights.medium,
  },
  textCompact: { fontSize: fontSizes.sm, flexShrink: 1 },
});
