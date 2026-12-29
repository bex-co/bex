import { StyleSheet, View } from "react-native";
import { SafeAreaView } from "react-native-safe-area-context";
import { useTranslations } from "@/common/hooks/use-translations";
import { useWindowControls } from "@/common/hooks/use-window-controls";
import {
  fontSizes,
  fontWeights,
  gutter,
  space,
  useTheme,
} from "@/common/theme";
import { WorkspaceList } from "@/components/app-drawer/workspace-list";
import { Button } from "@/components/button";
import { Label } from "@/components/label";
import { useWorkspace } from "./workspace-provider";

/**
 * What follows when the open workspace is gone. The person chooses the next
 * one, never the app (ADR087). Everything scrolls with the list, so that large
 * text leaves the list its room.
 */
export function ChooseWorkspaceScreen({
  onSignOut,
}: {
  onSignOut: () => void;
}) {
  const theme = useTheme().colorTheme;
  const { t } = useTranslations();
  const { lost } = useWorkspace();
  const controls = useWindowControls().top;
  return (
    <SafeAreaView style={[styles.safe, { backgroundColor: theme.background }]}>
      <WorkspaceList
        onSelected={() => undefined}
        above={
          <View
            style={[styles.above, { paddingTop: Math.max(space.xl, controls) }]}
          >
            <Label
              accessibilityRole="header"
              inset={2 * gutter}
              style={[styles.title, { color: theme.foreground }]}
            >
              {t("workspace.choose")}
            </Label>
            {lost ? (
              <Label
                accessibilityLiveRegion="polite"
                inset={2 * gutter}
                style={[styles.lost, { color: theme.foreground }]}
              >
                {t("workspace.lost", { name: lost.name })}
              </Label>
            ) : null}
          </View>
        }
        below={
          <Button
            type="outline"
            style={styles.signOut}
            onPress={onSignOut}
            accessibilityLabel={t("auth.signOut")}
          >
            {t("auth.signOut")}
          </Button>
        }
      />
    </SafeAreaView>
  );
}

const styles = StyleSheet.create({
  safe: { flex: 1 },
  above: { paddingHorizontal: gutter, gap: space.sm },
  title: {
    fontSize: fontSizes.display,
    fontWeight: fontWeights.medium,
    lineHeight: fontSizes.display * 1.2,
  },
  lost: { fontSize: fontSizes.md, lineHeight: fontSizes.md * 1.5 },
  signOut: { marginHorizontal: gutter, marginTop: space.lg },
});
