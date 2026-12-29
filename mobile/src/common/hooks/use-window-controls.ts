import { Dimensions, useWindowDimensions } from "react-native";
import { useSafeAreaInsets } from "react-native-safe-area-context";
import { gutter } from "@/common/theme";

/** What the controls take of a page, beyond its safe area. */
export type WindowControls = {
  /** Beside them, beyond the gutter too. */
  left: number;
  /** Below them. */
  top: number;
};

const NONE: WindowControls = { left: 0, top: 0 };

/**
 * iPadOS lays an app's window controls over the top left corner of its window,
 * and keeps each touch there for itself. UIKit counts them as a part of that
 * corner, and leaves them out of the plain safe area.
 *
 * It counts the rounded corners of a display too, on a phone as well, and our
 * pages leave no room for those. They end above the end of the safe area, or
 * within the gutter: what goes beyond both is the controls. A page below an
 * iPad's tab bar is below the controls.
 *
 * After a start in a window, the first change to full screen left UIKit with
 * the window's numbers (iPadOS 26.5 simulator), so an app as large as the
 * screen is taken for what it is: without controls.
 */
export function useWindowControls(): WindowControls {
  const { width, height } = useWindowDimensions();
  const screen = Dimensions.get("screen");
  const safe = useSafeAreaInsets();
  const beside = useSafeAreaInsets({ cornerAdaptation: "horizontal" });
  const below = useSafeAreaInsets({ cornerAdaptation: "vertical" });
  const left = beside.left - safe.left - gutter;
  const top = below.top - safe.top;
  const inWindow = width < screen.width || height < screen.height;
  return inWindow && left > 0 && top > 0 ? { left, top } : NONE;
}
