import { createContext, useContext, type ReactNode } from "react";
import { StyleSheet, View } from "react-native";

/** Whether a cover lies over this part of the screen. */
export const CoveredContext = createContext(false);

/**
 * Keeps a page mounted, with everything typed and scrolled. While there is a
 * `by`, that covers the page, and nothing of the page is seen, read out or typed
 * into (see `TextInput`). A `Modal` of the page has a window of its own over the
 * cover, and stays as it is.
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
      <View
        collapsable={false}
        style={[styles.fill, covered && styles.unseen]}
        accessibilityElementsHidden={covered}
        importantForAccessibility={covered ? "no-hide-descendants" : "auto"}
      >
        <CoveredContext.Provider value={covered || around}>
          {children}
        </CoveredContext.Provider>
      </View>
      {covered ? <View style={styles.cover}>{by}</View> : null}
    </>
  );
}

const styles = StyleSheet.create({
  fill: { flex: 1 },
  unseen: { opacity: 0 },
  cover: { position: "absolute", top: 0, right: 0, bottom: 0, left: 0 },
});
