import { useState } from "react";
import {
  // eslint-disable-next-line no-restricted-imports -- the one place that wraps it
  Modal as NativeModal,
  PanResponder,
  StyleSheet,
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
const createSwipeTaker = () =>
  PanResponder.create({
    onMoveShouldSetPanResponder: (_event, gesture) => isSwipe(gesture),
  });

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
 */
export function Modal({ children, ...props }: ModalProps) {
  const [swipeTaker] = useState(createSwipeTaker);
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
      >
        <SafeAreaProvider {...swipeTaker.panHandlers}>
          {children}
        </SafeAreaProvider>
      </NativeModal>
    </View>
  );
}
