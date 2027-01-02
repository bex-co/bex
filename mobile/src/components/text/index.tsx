import { requireNativeModule } from "expo";
import {
  createContext,
  useContext,
  useEffect,
  useMemo,
  useRef,
  useSyncExternalStore,
  type ReactNode,
  type RefObject,
} from "react";
import {
  findNodeHandle,
  Platform,
  StyleSheet,
  // eslint-disable-next-line no-restricted-imports -- the one place that wraps it
  Text as NativeText,
  unstable_TextAncestorContext as TextAncestor,
  useWindowDimensions,
  type TextProps,
  type TextStyle,
} from "react-native";
import { fonts } from "@/common/theme";

/**
 * The phone's text size, the pixels in a point (Android's display size), and what
 * Android's bold text adds to each weight.
 */
const TextSize = createContext({ fontScale: 1, scale: 1, addedWeight: 0 });

// modules/bex-launcher
const boldText = () =>
  requireNativeModule<{
    addedWeight(): number;
    redraw(view: number | null): Promise<void>;
    addListener(event: "onChange", listener: () => void): { remove(): void };
  }>("BexBoldText");

const readAddedWeight = () =>
  Platform.OS === "android" ? boldText().addedWeight() : 0;

function onBoldText(listener: () => void) {
  if (Platform.OS !== "android") return () => undefined;
  const subscription = boldText().addListener("onChange", listener);
  return () => subscription.remove();
}

export function TextSizeProvider({ children }: { children: ReactNode }) {
  const { fontScale, scale } = useWindowDimensions();
  const addedWeight = useSyncExternalStore(onBoldText, readAddedWeight);
  const size = useMemo(
    () => ({ fontScale, scale, addedWeight }),
    [fontScale, scale, addedWeight],
  );
  return <TextSize value={size}>{children}</TextSize>;
}

/** The `key` of what draws letters: another one for each size they can have. */
export function useTextSizeKey(): string {
  const { fontScale, scale } = useContext(TextSize);
  return `${fontScale} ${scale}`;
}

/**
 * Draws a field's text in the phone's bold text, or no longer, with its page
 * under another one too. Android tells only the views in a window, and the page
 * is in none then.
 */
export function useBoldText(
  field: RefObject<Parameters<typeof findNodeHandle>[0]>,
) {
  const { addedWeight } = useContext(TextSize);
  const drawn = useRef(addedWeight);
  useEffect(() => {
    if (drawn.current === addedWeight) return;
    drawn.current = addedWeight;
    void boldText().redraw(findNodeHandle(field.current));
  }, [addedWeight, field]);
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
 * The weight that Android's bold text makes of a text's own.
 *
 * With bold text on, Android draws a text without a weight bolder by itself, and
 * React Native 0.86 measures it as if it did not: the text loses its last word.
 * One that has a weight is drawn as it was measured, and stays thin. So each gets
 * a weight here. The mono font has its bolder letters, as wide, under a name of
 * their own: for a weight from 700 on, React Native would take the phone's font.
 */
function bolder(style: TextProps["style"], addedWeight: number) {
  if (!addedWeight) return null;
  const { fontFamily, fontWeight } = StyleSheet.flatten(style) ?? {};
  if (fontFamily === fonts.mono) return { fontFamily: fonts.monoMedium };
  const weight = (Number(fontWeight) || 400) + addedWeight;
  // React Native knows whole hundreds only, and none above 900.
  const hundreds = Math.min(Math.max(Math.round(weight / 100), 1), 9);
  return { fontWeight: `${hundreds}00` as TextStyle["fontWeight"] };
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
  const { fontScale, scale, addedWeight } = useContext(TextSize);
  const key = useTextSizeKey();
  const inText = useContext(TextAncestor);
  const { numberOfLines, style } = props;
  let fit: TextStyle | null = null;
  // A text in another one has the line and the font of that one.
  if (!inText) {
    if (Platform.OS === "android") fit = bolder(style, addedWeight);
    else if (numberOfLines !== 1) fit = wholeLines(style, fontScale);
  }
  return (
    <NativeText
      key={key}
      minimumFontScale={Platform.OS === "android" ? scale : undefined}
      {...props}
      style={fit ? [style, fit] : style}
    />
  );
}
