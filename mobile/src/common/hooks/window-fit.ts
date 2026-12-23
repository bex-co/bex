import { useWindowDimensions } from "react-native";

/**
 * The phone's text size is set so large that two texts no longer fit side by
 * side: put the second one below the first.
 */
export function useLargeText(): boolean {
  return useWindowDimensions().fontScale > 1.3;
}

/** A turned phone: under an open keyboard two rows of a screen are left. */
export function useShortWindow(): boolean {
  return useWindowDimensions().height < 480;
}
