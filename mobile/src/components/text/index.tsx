import { createContext, useContext, useMemo, type ReactNode } from "react";
import {
  Platform,
  StyleSheet,
  // eslint-disable-next-line no-restricted-imports -- the one place that wraps it
  Text as NativeText,
  unstable_TextAncestorContext as TextAncestor,
  useWindowDimensions,
  type TextProps,
} from "react-native";

/** The phone's text size, and the pixels in a point: Android's display size. */
const TextSize = createContext({ fontScale: 1, scale: 1 });

export function TextSizeProvider({ children }: { children: ReactNode }) {
  const { fontScale, scale } = useWindowDimensions();
  const size = useMemo(() => ({ fontScale, scale }), [fontScale, scale]);
  return <TextSize value={size}>{children}</TextSize>;
}

/** The `key` of what draws letters: another one for each size they can have. */
export function useTextSizeKey(): string {
  const { fontScale, scale } = useContext(TextSize);
  return `${fontScale} ${scale}`;
}

// What a line of each font needs, in font sizes.
const LINE_HEIGHT = 1.2;
const MONO_LINE_HEIGHT = 1.32;
const HAIR = 0.01;

/**
 * Lines a hair lower than a whole number of points.
 *
 * iOS leaves out a text's last line when its box is a ten-thousandth of a point
 * too low, and cuts the line above it instead. React Native rounds the box to
 * pixels from where it starts on the page. That can take a pixel from one that
 * is not whole points high, and a ten-thousandth from any.
 */
function wholeLines(style: TextProps["style"], fontScale: number) {
  const {
    fontFamily,
    fontSize = 14,
    lineHeight,
  } = StyleSheet.flatten(style) ?? {};
  const needed =
    lineHeight ?? fontSize * (fontFamily ? MONO_LINE_HEIGHT : LINE_HEIGHT);
  const points = Math.ceil(needed * fontScale - HAIR);
  // React Native multiplies it by the phone's text size again.
  return { lineHeight: (points - HAIR) / fontScale };
}

/**
 * React Native's `Text`, made anew when the phone's text size changes, or on
 * Android its display size.
 *
 * React Native 0.86 measures every text again on a new text size, but React keeps
 * the nodes from before it. Its next update puts those back, with large letters
 * in boxes of the old size. A new node has no old box. For a new display size it
 * leaves some letters as large as they were.
 *
 * It also remembers how wide each text is in points, but not in which display
 * size. Rounded to the pixels of another one, a text can miss a fraction of a
 * point and end in "…". `minimumFontScale` parts the two: React Native compares
 * it, and on Android draws nothing by it.
 */
export function Text(props: TextProps) {
  const { fontScale, scale } = useContext(TextSize);
  const key = useTextSizeKey();
  const inText = useContext(TextAncestor);
  const { numberOfLines, style } = props;
  return (
    <NativeText
      key={key}
      minimumFontScale={Platform.OS === "android" ? scale : undefined}
      {...props}
      style={
        Platform.OS === "ios" && numberOfLines !== 1 && !inText
          ? [style, wholeLines(style, fontScale)]
          : style
      }
    />
  );
}
