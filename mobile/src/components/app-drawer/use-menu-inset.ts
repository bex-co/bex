import { useWindowDimensions } from "react-native";
import { useSafeAreaInsets } from "react-native-safe-area-context";
import { gutter } from "@/common/theme";
import { drawerWidthFor } from "./app-drawer-gestures";

/** How much narrower than the window a line across the menu is, for `Label`. */
export function useMenuInset(): number {
  const { width } = useWindowDimensions();
  const { left } = useSafeAreaInsets();
  return width - (drawerWidthFor(width, left) - left) + 2 * gutter;
}
