import { createContext, useContext, type ReactNode } from "react";
import {
  Platform,
  StyleSheet,
  // eslint-disable-next-line no-restricted-imports -- the one place that wraps it
  Text as NativeText,
  unstable_TextAncestorContext as TextAncestor,
  useWindowDimensions,
  type TextProps,
} from "react-native";

const FontScale = createContext(1);

export function FontScaleProvider({ children }: { children: ReactNode }) {
  const { fontScale } = useWindowDimensions();
  return <FontScale value={fontScale}>{children}</FontScale>;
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
 * React Native's `Text`, made anew when the phone's text size changes.
 *
 * React Native 0.86 measures every text again on that change, but React keeps
 * the nodes from before it. Its next update puts those back, with large letters
 * in boxes of the old size. A new node has no old box.
 */
export function Text(props: TextProps) {
  const fontScale = useContext(FontScale);
  const inText = useContext(TextAncestor);
  const { numberOfLines, style } = props;
  return (
    <NativeText
      key={fontScale}
      {...props}
      style={
        Platform.OS === "ios" && numberOfLines !== 1 && !inText
          ? [style, wholeLines(style, fontScale)]
          : style
      }
    />
  );
}
