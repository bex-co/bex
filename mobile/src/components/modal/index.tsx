import {
  // eslint-disable-next-line no-restricted-imports -- the one place that wraps it
  Modal as NativeModal,
  StyleSheet,
  View,
  type GestureResponderEvent,
  type ModalProps,
} from "react-native";
import { SafeAreaProvider } from "react-native-safe-area-context";

const styles = StyleSheet.create({ content: { flex: 1 } });
const takeTouch = () => true;
const keepMove = (event: GestureResponderEvent) => {
  event.stopPropagation();
  return false;
};

/**
 * React Native's `Modal`, in every orientation the app has and with the safe
 * area measured for its own window, which the app's provider does not reach.
 * On an iPhone React Native's own turns the whole app to portrait.
 *
 * A swipe in it stays in it. React offers each move to the parents of what has
 * the touch, past the modal, and the drawer among them would take it. The outer
 * view stops the offer. The inner one takes a touch on nothing in particular,
 * which React Native's own would take above the outer view.
 */
export function Modal({ children, ...props }: ModalProps) {
  return (
    <NativeModal
      supportedOrientations={["portrait", "portrait-upside-down", "landscape"]}
      {...props}
    >
      <SafeAreaProvider onMoveShouldSetResponder={keepMove}>
        <View style={styles.content} onStartShouldSetResponder={takeTouch}>
          {children}
        </View>
      </SafeAreaProvider>
    </NativeModal>
  );
}
