import {
  Platform,
  StyleSheet,
  useWindowDimensions,
  type TextProps,
} from "react-native";
import { Text } from "@/components/text";
import { fontSizes, gutter } from "@/common/theme";
import { wordScale } from "./word-scale";

/** What a card on a screen leaves on both sides of its content. */
export const CARD_INSET = 4 * gutter;

/**
 * How far the texts of a header grow: it stays on screen above what it names,
 * and must leave it room.
 */
export const HEADER_SCALE = 2;

/** How far initials grow: they repeat a name, and must fit their circle. */
export const INITIALS_SCALE = 1.3;

/**
 * How a resource's name is cut when two lines do not hold it. Names often
 * differ only at the end, so the middle goes; Android can only do that on a
 * single line, and drops the end.
 */
export const NAME_LINES: Pick<TextProps, "numberOfLines" | "ellipsizeMode"> = {
  numberOfLines: 2,
  ellipsizeMode: Platform.OS === "ios" ? "middle" : "tail",
};

/**
 * A short text that names something: a heading, a field, a state, a button.
 *
 * It grows with the phone's text size only until its longest word fills the
 * line, because React Native breaks a longer one in the middle. The limit is
 * not a `maxFontSizeMultiplier`: React Native 0.86 leaves that out of the key
 * it remembers a text's size by, and cuts the text when the limit changes.
 */
export function Label({
  children,
  inset = CARD_INSET,
  maxScale = Infinity,
  style,
  ...props
}: Omit<TextProps, "children"> & {
  children: string;
  /** How much narrower than the window its line is. */
  inset?: number;
  maxScale?: number;
}) {
  const { width, fontScale } = useWindowDimensions();
  const { fontSize = fontSizes.md, lineHeight } =
    StyleSheet.flatten(style) ?? {};
  const scale = Math.min(
    fontScale,
    maxScale,
    wordScale(children, fontSize, width - inset),
  );
  // React Native multiplies both by the phone's text size again.
  const sized = (size: number) => (size * scale) / fontScale;
  return (
    <Text
      {...props}
      style={[
        style,
        { fontSize: sized(fontSize) },
        lineHeight ? { lineHeight: sized(lineHeight) } : null,
      ]}
    >
      {children}
    </Text>
  );
}
