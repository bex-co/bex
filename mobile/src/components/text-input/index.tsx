import { requireNativeModule } from "expo";
import { useContext, useEffect, useRef } from "react";
import {
  findNodeHandle,
  Platform,
  // eslint-disable-next-line no-restricted-imports -- the one place that wraps it
  TextInput as NativeTextInput,
  useWindowDimensions,
  type TextInputProps,
} from "react-native";
import { CoveredContext } from "@/components/covered";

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

/**
 * React Native's `TextInput`, which follows the phone's text size out of sight
 * too.
 *
 * On iOS React Native 0.86 sizes a field's text and placeholder when one of the
 * text's properties changes, and otherwise only when iOS reports a new text
 * size. iOS does not report it to a page out of sight that comes back with the
 * size it had. A color that changed in between left the field at the size of
 * that moment. Here one property changes with every text size, and nothing is
 * drawn differently for it. A new `key`, as in `Text`, would close the keyboard,
 * and would not help: React Native builds the new field from the old one's
 * view, and leaves that its size when no property differs.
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
  const { fontScale } = useWindowDimensions();
  const covered = useContext(CoveredContext);
  const field = useRef<NativeTextInput>(null);
  useEffect(() => {
    // Does nothing when another field has the keyboard.
    if (covered) field.current?.blur();
  }, [covered]);
  const staysAtEnter = Platform.OS === "android" && !props.multiline;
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
      maxFontSizeMultiplier={NO_LIMIT + fontScale}
    />
  );
}
