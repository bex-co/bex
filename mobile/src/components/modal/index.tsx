import { useLayoutEffect, useRef, useState } from "react";
import {
  // eslint-disable-next-line no-restricted-imports -- the one place that wraps it
  Modal as NativeModal,
  PanResponder,
  Platform,
  StyleSheet,
  TextInput,
  View,
  type GestureResponderEvent,
  type ModalProps,
} from "react-native";
import { SafeAreaProvider } from "react-native-safe-area-context";
import { isSwipe } from "@/components/app-drawer/app-drawer-gestures";

const styles = StyleSheet.create({ outside: { position: "absolute" } });
const keepMove = (event: GestureResponderEvent) => {
  event.stopPropagation();
  return false;
};
const focusedField = () => TextInput.State.currentlyFocusedInput();
const createSwipeTaker = () =>
  PanResponder.create({
    onMoveShouldSetPanResponder: (_event, gesture) => isSwipe(gesture),
  });

/** Android gives a modal's window the focus within this time after `onShow`. */
const WINDOW_FOCUS_MS = 200;

/**
 * React Native's `Modal`, in every orientation the app has and with the safe
 * area measured for its own window, which the app's provider does not reach.
 * On an iPhone React Native's own turns the whole app to portrait.
 *
 * A sideways swipe in it does nothing. The view inside takes it from the row it
 * started on, which would count it as a press. It must not take a touch before
 * that: iOS scrolls no list in a view that has the touch. React offers each move
 * to the parents of what has the touch, past the modal, and the drawer among
 * them would take it. The view outside stops the offer.
 *
 * That view is empty on the page and must take no touch there. iOS builds it
 * from a used view, and React Native 0.86 leaves an empty one the size and place
 * of that view: it covered the account row from the menu's second opening on.
 *
 * A field in it with `autoFocus` opens the keyboard. Android opens none for a
 * field that takes the focus before the modal's window has it, so the field
 * takes it again a moment after `onShow`, which itself can come too early.
 */
export function Modal({ children, onShow, ...props }: ModalProps) {
  const [swipeTaker] = useState(createSwipeTaker);
  const { visible = true } = props;
  /** The field that had the focus before, on the page below. */
  const behind = useRef<ReturnType<typeof focusedField>>(null);
  useLayoutEffect(() => {
    if (visible) behind.current = focusedField();
  }, [visible]);
  const openKeyboard = () => {
    const field = focusedField();
    if (!field || field === behind.current) return;
    // React Native ignores a focus for the field that has it.
    field.blur();
    field.focus();
  };
  return (
    <View
      pointerEvents="box-none"
      style={styles.outside}
      onMoveShouldSetResponder={keepMove}
    >
      <NativeModal
        supportedOrientations={[
          "portrait",
          "portrait-upside-down",
          "landscape",
        ]}
        {...props}
        onShow={(event) => {
          if (Platform.OS === "android")
            setTimeout(openKeyboard, WINDOW_FOCUS_MS);
          onShow?.(event);
        }}
      >
        <SafeAreaProvider {...swipeTaker.panHandlers}>
          {children}
        </SafeAreaProvider>
      </NativeModal>
    </View>
  );
}
