/**
 * Pure gesture/animation math for the reveal drawer. Kept free of React and
 * react-native so the interaction rules — edge-only open, horizontal
 * dominance, owner deference, snap thresholds, reduced-motion timing — can be
 * unit-tested without rendering the drawer.
 */

/** Slide-open animation length (ms) at full motion. */
export const OPEN_DURATION_MS = 240;
/** Slide-closed animation length (ms) at full motion. */
export const CLOSE_DURATION_MS = 200;
/** Snap-back length (ms) when a drag is released without crossing threshold. */
export const SNAP_BACK_DURATION_MS = 150;
/**
 * Rightward swipes only open the drawer when they begin in this strip along the
 * content's left edge, so horizontal carousels, chips and pagers keep working.
 */
export const EDGE_HIT_WIDTH = 32;
/**
 * A sideways drag on a page or in a modal longer than this is a swipe, not a
 * tap that slipped. A list takes its touch to scroll well before.
 */
export const PAGE_SWIPE_DISTANCE = 24;
/** Upper bound for the width of the menu's rows on wide/rotated screens. */
export const MAX_DRAWER_WIDTH = 340;
/** Fraction of the window the menu occupies below the upper bound. */
export const DRAWER_WIDTH_FRACTION = 0.85;

export const clamp = (value: number, min: number, max: number): number =>
  Math.min(max, Math.max(min, value));

/**
 * Responsive menu width: a fraction of the window, capped so it never spans a
 * tablet/landscape screen, and beside that the notch of a turned phone, which
 * the rows start after. Recomputed on rotation by passing the live values.
 */
export function drawerWidthFor(windowWidth: number, leftInset: number): number {
  return (
    leftInset +
    Math.min(
      MAX_DRAWER_WIDTH,
      (windowWidth - leftInset) * DRAWER_WIDTH_FRACTION,
    )
  );
}

/** A pan gesture, reduced to the fields the drawer negotiates on. */
export type DrawerGesture = {
  /** Total horizontal travel from the touch origin. */
  dx: number;
  /** Total vertical travel from the touch origin. */
  dy: number;
  /** Where the finger is now, across the window. */
  moveX: number;
  /** Release horizontal velocity. */
  vx: number;
};

const isSideways = ({ dx, dy }: DrawerGesture, distance: number): boolean =>
  Math.abs(dx) > distance && Math.abs(dx) > Math.abs(dy) * 1.5;

/** Whether a drag on a page or in a modal is a sideways swipe. */
export const isSwipe = (gesture: DrawerGesture): boolean =>
  isSideways(gesture, PAGE_SWIPE_DISTANCE);

/**
 * What a drag is taken for: to move the drawer, or only to keep the row it
 * started on from counting it as a press.
 */
export type DrawerDrag = "drawer" | "nothing";

/**
 * Decide whether the drawer takes a drag as the pan responder, and what for.
 * Vertical scrolls and taps are never taken. When open, every sideways drag
 * moves the drawer, also one to the right that leaves it open. When closed,
 * only a rightward drag that starts in the edge strip does; any other swipe on
 * the page does nothing. A horizontal-swipe owner keeps its own.
 */
export function dragToCapture(
  open: boolean,
  gesture: DrawerGesture,
  hasOwnerTouch: boolean,
): DrawerDrag | null {
  if (!isSideways(gesture, 8)) return null;
  if (open) return "drawer";
  if (hasOwnerTouch) return null;
  // PanResponder's own `x0` stays 0 until the drawer has the touch.
  const startX = gesture.moveX - gesture.dx;
  if (gesture.dx > 0 && startX <= EDGE_HIT_WIDTH) return "drawer";
  return isSwipe(gesture) ? "nothing" : null;
}

export type ReleaseOutcome = "open" | "close" | "snap-open" | "snap-closed";

/**
 * Resolve a released drag into a terminal drawer action. A flick (velocity) or
 * crossing a third of the drawer width commits; otherwise it snaps back to the
 * state it started in.
 */
export function resolveRelease(
  open: boolean,
  gesture: DrawerGesture,
  drawerWidth: number,
): ReleaseOutcome {
  if (open) {
    const shouldClose = gesture.vx < -0.3 || gesture.dx < -drawerWidth / 3;
    return shouldClose ? "close" : "snap-open";
  }
  const shouldOpen = gesture.vx > 0.3 || gesture.dx > drawerWidth / 3;
  return shouldOpen ? "open" : "snap-closed";
}

/**
 * Animation duration honoring the reduce-motion preference: reduced motion
 * collapses every transition to an instant (0ms) state change.
 */
export function animationDuration(
  base: number,
  reducedMotion: boolean,
): number {
  return reducedMotion ? 0 : base;
}
