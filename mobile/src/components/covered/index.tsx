import { requireNativeView } from "expo";
import {
  createContext,
  useContext,
  type ComponentType,
  type ReactNode,
} from "react";
import { Platform, StyleSheet, View, type ViewProps } from "react-native";

/** Whether a cover lies over this part of the screen. */
export const CoveredContext = createContext(false);

/** On Android `covered` keeps the focus of a keyboard out (modules/bex-covered). */
const Page: ComponentType<ViewProps & { covered?: boolean }> =
  Platform.OS === "android" ? requireNativeView("BexCovered") : View;

/**
 * Keeps a page mounted, with everything typed and scrolled. While there is a
 * `by`, that covers the page, and nothing of the page is seen, read out, typed
 * into (see `TextInput`) or, on Android, reached with Tab. A `Modal` of the page
 * has a window of its own over the cover, and stays as it is.
 */
export function Covered({
  by,
  children,
}: {
  by: ReactNode;
  children: ReactNode;
}) {
  const covered = Boolean(by);
  const around = useContext(CoveredContext);
  return (
    <>
      {/* Not collapsable: to add this view later would move the native ones
          below it, which lose their state. Transparent too: on Android a
          reader may ask for what is not important, and gets only what shows. */}
      <Page
        covered={covered}
        collapsable={false}
        style={[styles.fill, covered && styles.unseen]}
        accessibilityElementsHidden={covered}
        importantForAccessibility={covered ? "no-hide-descendants" : "auto"}
      >
        <CoveredContext.Provider value={covered || around}>
          {children}
        </CoveredContext.Provider>
      </Page>
      {covered ? <View style={styles.cover}>{by}</View> : null}
    </>
  );
}

const styles = StyleSheet.create({
  fill: { flex: 1 },
  unseen: { opacity: 0 },
  cover: { position: "absolute", top: 0, right: 0, bottom: 0, left: 0 },
});
