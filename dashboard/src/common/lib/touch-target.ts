/**
 * The size a control takes inside a `data-touch-region` (style.css): below
 * 64rem or on a coarse pointer, 44px tall, and an icon button 44px square.
 * The region grows a real control by rule; a loading frame's bar standing in
 * for one carries these classes, so the swap to the ready control holds.
 */
export const TOUCH_TARGET_HEIGHT = "max-lg:h-11 pointer-coarse:h-11";
/** The same floor for a bar whose ready control may grow past it, such as a
 *  button whose words wrap. */
export const TOUCH_TARGET_MIN_HEIGHT =
  "max-lg:min-h-11 pointer-coarse:min-h-11";
export const TOUCH_TARGET_SIZE = "max-lg:size-11 pointer-coarse:size-11";
