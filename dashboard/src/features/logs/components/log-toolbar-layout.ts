/*
 * The Logs tab's filter bar geometry, shared by the bar and its loading
 * skeleton (route-skeletons), so the two keep one shape at every width. A
 * module of its own, so the skeleton chunk does not pull in the bar and its
 * popover, sheet and selects.
 */

/** The filter bar's rows, and on a phone its dock under the top bar: the
 *  page's own background behind it, out to the column's edges. A phone's
 *  rows are [type | search | Options] over the range's, or
 *  [search | Options] for a service with no type dropdown (w3/122). */
export const LOG_FILTER_BAR_CLASS =
  "flex flex-wrap items-center gap-3 max-sm:sticky max-sm:top-0 max-sm:z-20 max-sm:-mx-4 max-sm:gap-2 max-sm:bg-background max-sm:px-4 max-sm:py-2";

/** The type and range selects: as wide as their label, and no narrower than
 *  this, so on a phone the two rows share an edge until a longer label moves
 *  it (w3-routine/306, w3-routine/320). */
export const LOG_SELECT_WIDTH_CLASS = "min-w-40 sm:min-w-32 xl:min-w-40";

/** The search box: what its row's other controls leave it. Its minimum keeps
 *  the bar on one line beside the longest type name from 1024px, and on a
 *  phone as narrow as 360px. */
export const LOG_SEARCH_WIDTH_CLASS =
  "min-w-48 flex-1 max-sm:min-w-16 lg:min-w-36";

/** The range and Filters: in the bar's flow on a wide screen, a phone's
 *  second row, which wraps when a custom range adds its Edit button. */
export const LOG_RANGE_ROW_CLASS =
  "contents max-sm:order-last max-sm:flex max-sm:w-full max-sm:flex-wrap max-sm:gap-2";

/** The Filters button: what the range leaves of a phone's second row.
 *  `w-auto` lets the pending frame's fixed-width slot stretch there too. */
export const LOG_FILTERS_BUTTON_CLASS = "gap-1.5 max-sm:w-auto max-sm:flex-1";

/** An explorer's Maximize and Options buttons (w3/m509), side by side. */
export const LOG_ACTIONS_CLASS = "flex shrink-0 items-center gap-2";

/** A toolbar icon button's box: 32px, or the 44px touch target. */
export const LOG_ICON_BUTTON_CLASS =
  "size-8 max-lg:size-11 pointer-coarse:size-11";

/** A custom window's text is twice a preset's: past a phone it ends in an
 *  ellipsis, so the bar and its Edit button keep to one line at 1280. */
export const LOG_CUSTOM_RANGE_CLASS = "sm:max-w-40";

/**
 * A log explorer maximized (Render's Maximize, `M`, w3/m509): a full-screen
 * overlay, its last child (the log) filling everything under the controls.
 * `m-0`: the page's stack spacing would otherwise give the overlay a bottom
 * margin, stopping it short of the screen's bottom edge. `rounded-none
 * shadow-none` undo a themed frame's corners and bleed (below).
 */
export const LOG_MAXIMIZED_CLASS =
  "fixed inset-0 z-50 m-0 flex flex-col rounded-none bg-background p-4 shadow-none sm:p-6 [&>*:last-child]:min-h-0 [&>*:last-child]:flex-1";

/**
 * An explorer under a Log Explorer Theme of its own (w3/m531): its frame
 * paints the theme's page colour 12px past its edges with a spread shadow,
 * so the controls and the log sit on a panel of that theme while the frame
 * keeps the geometry an unthemed one has (no padding, so the log still ends
 * at the fold and nothing around it moves).
 */
export const LOG_THEMED_FRAME_CLASS =
  "rounded-md shadow-[0_0_0_0.75rem_var(--background)]";

/** A maximized explorer's body, around its lines: a column whose list slot
 *  (`LOG_MAXIMIZED_LIST_CLASS`) takes the height the notices leave. The slot
 *  is always rendered, so maximizing never remounts the list. */
export const LOG_MAXIMIZED_BODY_CLASS = "flex flex-col";
export const LOG_MAXIMIZED_LIST_CLASS = "min-h-0 flex-1";

/** A datastore log's Maximize and Options: at its toolbar's end, and on a
 *  phone at the end of the range's row (w3/m509). */
export const DATASTORE_LOG_ACTIONS_CLASS = `${LOG_ACTIONS_CLASS} max-sm:order-first max-sm:ml-auto`;
