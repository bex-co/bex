import { Platform, StyleSheet, View } from "react-native";
import {
  // eslint-disable-next-line no-restricted-imports -- the one place that wraps it
  SafeAreaView as NativeSafeAreaView,
  useSafeAreaInsets,
  type Edge,
  type SafeAreaViewProps,
} from "react-native-safe-area-context";

type Props = Omit<SafeAreaViewProps, "edges" | "mode"> & {
  /** Every edge, if left out. */
  edges?: readonly Edge[];
};

/**
 * Keeps a page clear of the system's bars and of the notch.
 *
 * On Android the library's own view is laid out without them, learns of them
 * only once it is on the screen, and has its page laid out again: the first page
 * after a start was drawn under the status bar and then jumped down. The
 * provider above it has measured the same by then, so the padding comes from
 * there. On an iPhone the view measures and lays out in one step.
 */
export function SafeAreaView(props: Props) {
  return Platform.OS === "android" ? (
    <PaddedView {...props} />
  ) : (
    <NativeSafeAreaView {...props} />
  );
}

const ALL_EDGES: readonly Edge[] = ["top", "right", "bottom", "left"];

/** Adds to the padding that `style` has, as the library's own view does. */
function PaddedView({ edges = ALL_EDGES, style, ...props }: Props) {
  const insets = useSafeAreaInsets();
  const own = StyleSheet.flatten(style) ?? {};
  const vertical = own.paddingVertical ?? own.padding;
  const horizontal = own.paddingHorizontal ?? own.padding;
  const padding = (edge: Edge, value: unknown) =>
    Number(value ?? 0) + (edges.includes(edge) ? insets[edge] : 0);
  return (
    <View
      {...props}
      style={[
        style,
        {
          paddingTop: padding("top", own.paddingTop ?? vertical),
          paddingRight: padding("right", own.paddingRight ?? horizontal),
          paddingBottom: padding("bottom", own.paddingBottom ?? vertical),
          paddingLeft: padding("left", own.paddingLeft ?? horizontal),
        },
      ]}
    />
  );
}
