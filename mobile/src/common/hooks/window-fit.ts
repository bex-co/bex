import { useWindowDimensions } from "react-native";

/**
 * The phone's text size is set so large that two texts no longer fit side by
 * side: put the second one below the first.
 */
export function useLargeText(): boolean {
  return useWindowDimensions().fontScale > 1.3;
}

/**
 * `flex: 1` for a view in a row that is a column at large text sizes.
 *
 * React Native 0.86 works out just once where a `flex: 1` starts from. After a
 * change of the text size the view would start its width from the height it had
 * in the column, and push what stands beside it off the screen. A `width` is
 * read again each time.
 */
export const FILLS_ROW = { flexGrow: 1, width: 0 } as const;

/** A turned phone: under an open keyboard two rows of a screen are left. */
export function useShortWindow(): boolean {
  return useWindowDimensions().height < 480;
}
