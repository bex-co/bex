import { requireNativeModule } from "expo";
import { useContext, useEffect, useRef } from "react";
import {
  findNodeHandle,
  Platform,
  StyleSheet,
  // eslint-disable-next-line no-restricted-imports -- the one place that wraps it
  TextInput as NativeTextInput,
  useWindowDimensions,
  type TextInputProps,
} from "react-native";
import { CoveredContext } from "@/components/covered";
import { useBoldText } from "@/components/text";

/** The field that has the keyboard. */
export const focusedField = () => NativeTextInput.State.currentlyFocusedInput();

/** Takes the focus from a field unless a key was pressed (modules/bex-covered). */
async function blurAfterTouch(field: NativeTextInput | null) {
  if (!field) return;
  const covered = requireNativeModule<{
    isInTouchMode(view: number | null): Promise<boolean>;
  }>("BexCovered");
  if (await covered.isInTouchMode(findNodeHandle(field))) field.blur();
}

/** A limit for the text's growth that no text size reaches. */
const NO_LIMIT = 100;

/** What Android's own theme leaves beside the text of a field. */
const THEME_PADDING = 4;

/**
 * The style's padding, which Android gets anew for each display size.
 *
 * React Native 0.86 sends Android the padding of all four sides in pixels, and
 * again only when one of them has changed in points. A new display size changes
 * the pixels alone: a field kept those of the old one, which cut its text. So
 * one side is a hair wider here, another one for each size. Yoga takes two that
 * are closer than a ten-thousandth of a point for the same.
 */
function sentPadding(style: TextInputProps["style"], scale: number) {
  const {
    padding,
    paddingHorizontal = padding,
    paddingRight = paddingHorizontal ?? THEME_PADDING,
  } = StyleSheet.flatten(style) ?? {};
  return { paddingRight: Number(paddingRight) + scale / 1000 };
}

/**
 * React Native's `TextInput`, which follows the phone's text size and, on
 * Android, its display size and bold text, out of sight too.
 *
 * On iOS React Native 0.86 sizes a field's text and placeholder when one of the
 * text's properties changes, and otherwise only when iOS reports a new text
 * size. iOS does not report it to a page out of sight that comes back with the
 * size it had. A color that changed in between left the field at the size of
 * that moment. Here one property changes with every text size, and nothing is
 * drawn differently for it. It changes with the display size too, which Android
 * tells only the fields in sight. A new `key`, as in `Text`, would close the
 * keyboard, and would not help on iOS: React Native builds the new field from
 * the old one's view, and leaves that its size when no property differs.
 *
 * Under a cover it keeps its text and gives up the keyboard, which would type
 * into a field that nobody sees and suggest words from it. On Android that does
 * not stop a hardware keyboard: its first key gives the focus back to any
 * editable field, and its letters go through the keyboard app, which stays
 * connected to the last field, focused or not. A change of `autoCorrect` makes
 * the field connect again, and it cannot while it is not editable.
 *
 * On Android, Enter on a hardware keyboard leaves the focus in a field of one
 * line. React Native would take it away, Android would give it to the first
 * button of the page, and the next Enter would press that. The Done key on the
 * screen takes the focus as ever: a field that kept it would open the keyboard
 * again by itself, for example when the person comes back to the app.
 */
export function TextInput(props: TextInputProps) {
  const { fontScale, scale } = useWindowDimensions();
  const covered = useContext(CoveredContext);
  const field = useRef<NativeTextInput>(null);
  useEffect(() => {
    // Does nothing when another field has the keyboard.
    if (covered) field.current?.blur();
  }, [covered]);
  useBoldText(field);
  const android = Platform.OS === "android";
  const staysAtEnter = android && !props.multiline;
  return (
    <NativeTextInput
      {...(staysAtEnter && {
        submitBehavior: "submit",
        onSubmitEditing: () => void blurAfterTouch(field.current),
      })}
      {...props}
      ref={field}
      editable={covered ? false : props.editable}
      autoCorrect={covered ? props.autoCorrect === false : props.autoCorrect}
      maxFontSizeMultiplier={NO_LIMIT * scale + fontScale}
      style={
        android ? [props.style, sentPadding(props.style, scale)] : props.style
      }
    />
  );
}
