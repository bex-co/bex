import {
  // eslint-disable-next-line no-restricted-imports -- the one place that wraps it
  Modal as NativeModal,
  type ModalProps,
} from "react-native";
import { SafeAreaProvider } from "react-native-safe-area-context";

/**
 * React Native's `Modal`, in every orientation the app has and with the safe
 * area measured for its own window, which the app's provider does not reach.
 * On an iPhone React Native's own turns the whole app to portrait.
 */
export function Modal({ children, ...props }: ModalProps) {
  return (
    <NativeModal
      supportedOrientations={["portrait", "portrait-upside-down", "landscape"]}
      {...props}
    >
      <SafeAreaProvider>{children}</SafeAreaProvider>
    </NativeModal>
  );
}
