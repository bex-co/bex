import { useState, type ReactNode } from "react";
import { ActivityIndicator, StyleSheet, View } from "react-native";
import { HEADER_SCALE, Label, NAME_LINES } from "@/components/label";
import {
  fontSizes,
  fontWeights,
  gutter,
  space,
  useTheme,
} from "@/common/theme";
import { AppDrawerButton } from "@/components/app-drawer";
import { useLargeText } from "@/common/hooks/window-fit";
import { useWindowControls } from "@/common/hooks/use-window-controls";
import { useTranslations } from "@/common/hooks/use-translations";
import { useWorkspace } from "@/features/workspaces/workspace-provider";

const MENU_BUTTON = 44;
const SPINNER = 20;

/** The workspace menu, current workspace, and page action in one compact row. */
export function TopBar({
  refreshing = false,
  right,
}: {
  refreshing?: boolean;
  right?: ReactNode;
}) {
  const theme = useTheme().colorTheme;
  const { t } = useTranslations();
  const { selected } = useWorkspace();
  const title = selected?.name || t("drawer.workspaces");
  const [rightWidth, setRightWidth] = useState(0);
  const largeText = useLargeText();
  const controls = useWindowControls().left;
  // A large name can take a second line. The spinner keeps its place beside it,
  // so that a refresh does not move the page.
  const spinner = refreshing || largeText;
  const inset =
    2 * gutter +
    controls +
    (MENU_BUTTON + space.sm) +
    (spinner ? SPINNER + space.sm : 0) +
    (right ? rightWidth + space.sm : 0);
  return (
    <View
      style={[
        styles.bar,
        { borderBottomColor: theme.border, paddingLeft: gutter + controls },
      ]}
    >
      <AppDrawerButton />
      <Label
        accessibilityRole="header"
        accessibilityLabel={title}
        numberOfLines={1}
        {...(largeText && NAME_LINES)}
        inset={inset}
        maxScale={HEADER_SCALE}
        style={[styles.title, { color: theme.foreground }]}
      >
        {title}
      </Label>
      {spinner ? (
        <ActivityIndicator animating={refreshing} color={theme.primary} />
      ) : null}
      {right ? (
        <View
          onLayout={({ nativeEvent }) =>
            setRightWidth(nativeEvent.layout.width)
          }
          style={styles.right}
        >
          {right}
        </View>
      ) : null}
    </View>
  );
}

const styles = StyleSheet.create({
  bar: {
    paddingHorizontal: gutter,
    paddingVertical: space.sm,
    minHeight: 60,
    gap: space.sm,
    borderBottomWidth: StyleSheet.hairlineWidth,
    flexDirection: "row",
    alignItems: "center",
  },
  title: {
    flex: 1,
    minWidth: 0,
    fontSize: fontSizes.title,
    fontWeight: fontWeights.semibold,
    letterSpacing: -0.3,
  },
  right: { flexShrink: 0, alignItems: "center", justifyContent: "center" },
});
