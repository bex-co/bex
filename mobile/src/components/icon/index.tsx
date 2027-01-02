import type { ComponentProps } from "react";
// Its own path: the package root ships the font of every icon set.
// eslint-disable-next-line no-restricted-imports -- the one place that wraps it
import Ionicons from "@expo/vector-icons/Ionicons";
import { useTextSizeKey } from "@/components/text";

// An icon takes no room until its font is there, and then moves what is beside
// it. Asked for as the app starts, the font is there before the first page.
void Ionicons.loadFont().catch(() => undefined);

type IoniconsProps = ComponentProps<typeof Ionicons>;
export type IconName = IoniconsProps["name"];

/**
 * An icon that a screen reader skips. It is a letter of a font, which reads as
 * a stop with nothing to hear, or as part of the name of the button around it.
 * A button that shows only an icon needs an `accessibilityLabel` of its own.
 */
export function Icon(
  props: Pick<IoniconsProps, "name" | "size" | "color">,
): React.ReactElement {
  return <Ionicons key={useTextSizeKey()} {...props} aria-hidden />;
}
