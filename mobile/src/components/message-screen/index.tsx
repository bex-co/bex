import type { ComponentProps, ReactNode } from "react";
import {
  ScrollView,
  StyleSheet,
  useWindowDimensions,
  View,
} from "react-native";
import { SafeAreaView } from "react-native-safe-area-context";
import { useWindowControls } from "@/common/hooks/use-window-controls";
import { Label } from "@/components/label";
import { gutter, space, useTheme } from "@/common/theme";

/** How wide a message gets, on a turned phone or a tablet. */
const MAX_WIDTH = 560;

/**
 * A full-screen message: centered while it fits, scrolled when it does not, so
 * large text never puts a line or a button out of reach.
 */
export function MessageScreen({ children }: { children: ReactNode }) {
  const theme = useTheme().colorTheme;
  const controls = useWindowControls().top;
  return (
    <SafeAreaView style={[styles.safe, { backgroundColor: theme.background }]}>
      <ScrollView
        alwaysBounceVertical={false}
        contentContainerStyle={[
          styles.container,
          { paddingVertical: controls },
        ]}
        indicatorStyle={theme.isDark ? "white" : "default"}
      >
        <View accessibilityRole="summary" style={styles.content}>
          {children}
        </View>
      </ScrollView>
    </SafeAreaView>
  );
}

/** A text of the message, with every word whole on the message's line. */
export function MessageText(
  props: Omit<ComponentProps<typeof Label>, "inset">,
) {
  const { width } = useWindowDimensions();
  const line = Math.min(width, MAX_WIDTH) - 2 * gutter;
  return <Label {...props} inset={width - line} />;
}

const styles = StyleSheet.create({
  safe: { flex: 1 },
  container: { flexGrow: 1, justifyContent: "center" },
  content: {
    paddingHorizontal: gutter,
    gap: space.md,
    maxWidth: MAX_WIDTH,
    width: "100%",
    alignSelf: "center",
  },
});
