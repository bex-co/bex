/**
 * A sandbox's events, newest first: the polled newest page and the earlier
 * pages the drawer read on reaching the top of its Events panel
 * (w8-routine/m996). Render's drawer merges each live event into one list
 * that holds every page, so a newer event never takes the earlier ones away.
 * bex polls the newest page instead, and a newer event moves its oldest row
 * up the list. So the earlier pages are kept as every row loaded when the
 * last of them landed, and join any newest page whose oldest row they hold.
 */
export interface EarlierEvents<Row> {
  /** The sandbox they were read for. */
  key: string;
  /** Every loaded row, newest first, when the last earlier page landed. */
  rows: Row[];
  /** Whether bex-api has events before the last earlier page. */
  hasMore: boolean;
}

export const NO_EARLIER_EVENTS: EarlierEvents<never> = {
  key: "",
  rows: [],
  hasMore: false,
};

/**
 * The rows to draw, newest first, and whether an earlier page may exist. A
 * newest page whose oldest row the earlier pages do not hold (more than a
 * page arrived since they loaded) stands alone, as it did before they loaded.
 */
export function joinEarlierEvents<Row extends { id: string }>(
  head: { events: Row[]; hasMore: boolean },
  earlier: EarlierEvents<Row>,
  key: string,
): { rows: Row[]; hasMore: boolean } {
  const oldest = head.events.at(-1);
  const at =
    oldest && earlier.key === key
      ? earlier.rows.findIndex((row) => row.id === oldest.id)
      : -1;
  if (at < 0) return { rows: head.events, hasMore: head.hasMore };
  const shown = new Set(head.events.map((row) => row.id));
  return {
    rows: [
      ...head.events,
      ...earlier.rows.slice(at + 1).filter((row) => !shown.has(row.id)),
    ],
    hasMore: earlier.hasMore,
  };
}

/** The earlier pages once `page` was read before the last of `rows`. */
export function withEarlierPage<Row extends { id: string }>(
  rows: Row[],
  page: { events: Row[]; hasMore: boolean },
  key: string,
): EarlierEvents<Row> {
  const loaded = new Set(rows.map((row) => row.id));
  return {
    key,
    rows: [...rows, ...page.events.filter((row) => !loaded.has(row.id))],
    hasMore: page.hasMore,
  };
}
