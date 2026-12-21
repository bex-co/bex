/** A side a tooltip opens on (Radix's `side`). */
export type TooltipSide = "top" | "right" | "bottom" | "left";

/** A box on screen, in viewport pixels (a `DOMRect`'s edges). */
export interface Box {
  left: number;
  top: number;
  right: number;
  bottom: number;
}

export interface Size {
  width: number;
  height: number;
}

/** floating-ui's order for `autoPlacement`, which settles a tie. */
const SIDES: readonly TooltipSide[] = ["top", "right", "bottom", "left"];

const OPPOSITE: Record<TooltipSide, TooltipSide> = {
  top: "bottom",
  right: "left",
  bottom: "top",
  left: "right",
};

/** Between a trigger and its tooltip: Radix adds `ui/tooltip`'s 10 px arrow
 *  to the side offset of 0. */
const GAP = 10;

/** Where a tooltip of `size` opens on `side` of `anchor`, centred on it. */
function boxOn(side: TooltipSide, anchor: Box, size: Size): Box {
  const left =
    side === "left"
      ? anchor.left - GAP - size.width
      : side === "right"
        ? anchor.right + GAP
        : (anchor.left + anchor.right - size.width) / 2;
  const top =
    side === "top"
      ? anchor.top - GAP - size.height
      : side === "bottom"
        ? anchor.bottom + GAP
        : (anchor.top + anchor.bottom - size.height) / 2;
  return { left, top, right: left + size.width, bottom: top + size.height };
}

/** How far `box` runs past each edge of the viewport; below 0 is room to
 *  spare. */
function overflow(box: Box, viewport: Size): Record<TooltipSide, number> {
  return {
    top: -box.top,
    right: box.right - viewport.width,
    bottom: box.bottom - viewport.height,
    left: -box.left,
  };
}

function overlaps(a: Box, b: Box): boolean {
  return (
    a.left < b.right && b.left < a.right && a.top < b.bottom && b.top < a.bottom
  );
}

/**
 * Render's tooltip at `position: "auto"` (its `LogLineFieldLabel`; its
 * `Button-*.js` hands that to floating-ui's `autoPlacement`): of the four
 * sides, the one where the tooltip, centred on its trigger, fits on screen
 * with the most room past it, or the one with the most room when none fits.
 * A side whose box would overlap `avoid` is not taken.
 */
export function sideWithMostRoom(
  anchor: Box,
  size: Size,
  viewport: Size,
  avoid: Box | null = null,
): TooltipSide {
  const options = SIDES.flatMap((side) => {
    const box = boxOn(side, anchor, size);
    if (avoid && overlaps(box, avoid)) return [];
    const over = overflow(box, viewport);
    const fits = SIDES.every(
      (edge) => edge === OPPOSITE[side] || over[edge] <= 0,
    );
    return [{ side, room: over[side], fits }];
  }).sort((a, b) => a.room - b.room);
  return (options.find((option) => option.fits) ?? options[0])?.side ?? "top";
}

/**
 * Where a log line's time card (`InstantTooltip`) opens over its `time`, as
 * Radix places it: above, unless only below fits or has more room, and slid
 * along the line to stay on screen.
 */
export function timeCardBox(time: Box, size: Size, viewport: Size): Box {
  const above = boxOn("top", time, size);
  const below = boxOn("bottom", time, size);
  const box =
    overflow(above, viewport).top <=
    Math.max(0, overflow(below, viewport).bottom)
      ? above
      : below;
  const left = Math.max(0, Math.min(box.left, viewport.width - size.width));
  return { ...box, left, right: left + size.width };
}
