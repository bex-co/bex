import type { ReactNode } from "react";
import { ScrollView, StyleSheet, View } from "react-native";
import { SafeAreaView } from "react-native-safe-area-context";
import { gutter, space, useTheme } from "@/common/theme";

/**
 * A full-screen message: centered while it fits, scrolled when it does not, so
 * large text never puts a line or a button out of reach.
 */
export function MessageScreen({ children }: { children: ReactNode }) {
  const theme = useTheme().colorTheme;
  return (
    <SafeAreaView style={[styles.safe, { backgroundColor: theme.background }]}>
      <ScrollView
        alwaysBounceVertical={false}
        contentContainerStyle={styles.container}
        indicatorStyle={theme.isDark ? "white" : "default"}
      >
        <View accessibilityRole="summary" style={styles.content}>
          {children}
        </View>
      </ScrollView>
    </SafeAreaView>
  );
}

const styles = StyleSheet.create({
  safe: { flex: 1 },
  container: { flexGrow: 1, justifyContent: "center" },
  content: {
    paddingHorizontal: gutter,
    gap: space.md,
    maxWidth: 560,
    width: "100%",
    alignSelf: "center",
  },
});
