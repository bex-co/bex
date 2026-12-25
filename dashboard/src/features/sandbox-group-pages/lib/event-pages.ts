/**
 * A sandbox's events, newest first: the polled newest page and the earlier
 * pages the drawer read near the top of its Events panel (w8-routine/m996,
 * w8-routine/514). Render's drawer merges each live event into one list that
 * holds every page, and cuts that list to the most it has loaded, the oldest
 * events dropped (`lC`, w8-routine/519). bex polls the newest page instead,
 * and a newer event moves its oldest row up the list. So the panel keeps the
 * rows it held when it opened or an earlier page last landed, which join any
 * newest page whose oldest row they hold, and a newest page holding a row
 * they do not is Render's live event.
 */

/** Render's first page, and the fewest rows its list keeps (`RV`, `lC(50)`). */
export const FIRST_EVENT_PAGE = 50;

export interface LoadedEvents<Row> {
  /** The sandbox they were read for. */
  key: string;
  /** The list's rows, newest first, as the panel opened on its newest page
   *  or an earlier page last landed. */
  rows: Row[];
  /** Whether bex-api has events before the last of them. */
  hasMore: boolean;
  /** Render's count: the most rows the list keeps as newer events arrive. */
  most: number;
}

export const NO_LOADED_EVENTS: LoadedEvents<never> = {
  key: "",
  rows: [],
  hasMore: false,
  most: FIRST_EVENT_PAGE,
};

/** The list as the panel opened on the newest page. */
export function openedOn<Row>(
  page: { events: Row[]; hasMore: boolean },
  key: string,
): LoadedEvents<Row> {
  return {
    key,
    rows: page.events,
    hasMore: page.hasMore,
    most: Math.max(page.events.length, FIRST_EVENT_PAGE),
  };
}

export interface JoinedEvents<Row> {
  /** The rows to draw, newest first. */
  rows: Row[];
  /** Whether an earlier page may exist. */
  hasMore: boolean;
  /** Whether newer events cut the list since it loaded, so the page that
   *  lands next leaves Render's count where it is. */
  cut: boolean;
}

/**
 * The newest page joined to the loaded rows under it. A newer or changed
 * event cuts the list to the most it keeps, as each live event does in
 * Render's `cap`, and sets `hasMore`. A newest page whose rows are all the
 * list's own (Apollo answers an unchanged row with the same object), as on
 * a poll with no news or right after a page landed, cuts nothing. A newest
 * page that does not reach the loaded rows (more than a page arrived
 * between two polls) stands alone, as does one holding every event.
 */
export function joinLoadedEvents<Row extends { id: string }>(
  head: { events: Row[]; hasMore: boolean },
  loaded: LoadedEvents<Row>,
  key: string,
): JoinedEvents<Row> {
  if (loaded.key !== key)
    return { rows: head.events, hasMore: head.hasMore, cut: false };
  const oldest = head.events.at(-1);
  const at = oldest ? loaded.rows.findIndex((row) => row.id === oldest.id) : -1;
  if (at < 0)
    return { rows: head.events, hasMore: head.hasMore, cut: head.hasMore };
  const shown = new Set(head.events.map((row) => row.id));
  const rows = [
    ...head.events,
    ...loaded.rows.slice(at + 1).filter((row) => !shown.has(row.id)),
  ];
  const held = new Set(loaded.rows);
  if (rows.length <= loaded.most || head.events.every((row) => held.has(row)))
    return { rows, hasMore: loaded.hasMore, cut: false };
  return { rows: rows.slice(0, loaded.most), hasMore: true, cut: true };
}

/** The list once `page` landed before the last of `joined`'s rows. As on
 *  Render (`pageLoaded`), it keeps as many rows as it now holds, unless
 *  newer events cut it since the last page landed. */
export function withEarlierPage<Row extends { id: string }>(
  joined: JoinedEvents<Row>,
  loaded: LoadedEvents<Row>,
  page: { events: Row[]; hasMore: boolean },
  key: string,
): LoadedEvents<Row> {
  const have = new Set(joined.rows.map((row) => row.id));
  const rows = [
    ...joined.rows,
    ...page.events.filter((row) => !have.has(row.id)),
  ];
  const most = loaded.key === key ? loaded.most : FIRST_EVENT_PAGE;
  return {
    key,
    rows,
    hasMore: page.hasMore,
    most: joined.cut ? most : Math.max(most, rows.length),
  };
}
