// Shared SVG canvas dimensions for SvgLineChart and SvgBarChart — the two
// render side-by-side in the same card, so keeping these in one place (rather
// than duplicated per file) is what keeps them the same size.
export const CHART_WIDTH = 600;
export const CHART_HEIGHT = 180;
/** A chart never gets shorter than this, however narrow its card. */
const CHART_MIN_HEIGHT = 140;
/** Nor taller than this, however wide: stacked charts stay comparable on
 *  one screen instead of each filling it. */
const CHART_MAX_HEIGHT = 200;

/**
 * The populated chart is a width-100% SVG with a CHART_WIDTH×CHART_HEIGHT
 * viewBox, so it scales to that ratio (256px tall at 854px, 95px at 316px).
 * Every non-data frame — loading, empty, unavailable, error — takes the same
 * ratio, so a section never changes height when its data arrives (w4/m209).
 */
export const CHART_FRAME_STYLE = {
  aspectRatio: `${CHART_WIDTH} / ${CHART_HEIGHT}`,
  minHeight: CHART_MIN_HEIGHT,
  maxHeight: CHART_MAX_HEIGHT,
} as const;
