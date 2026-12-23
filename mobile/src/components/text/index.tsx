import { createContext, useContext, type ReactNode } from "react";
import {
  // eslint-disable-next-line no-restricted-imports -- the one place that wraps it
  Text as NativeText,
  useWindowDimensions,
  type TextProps,
} from "react-native";

const FontScale = createContext(1);

export function FontScaleProvider({ children }: { children: ReactNode }) {
  const { fontScale } = useWindowDimensions();
  return <FontScale value={fontScale}>{children}</FontScale>;
}

/**
 * React Native's `Text`, made anew when the phone's text size changes.
 *
 * React Native 0.86 measures every text again on that change, but React keeps
 * the nodes from before it. Its next update puts those back, with large letters
 * in boxes of the old size. A new node has no old box.
 */
export function Text(props: TextProps) {
  return <NativeText key={useContext(FontScale)} {...props} />;
}
