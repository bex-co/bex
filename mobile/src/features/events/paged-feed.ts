// A list the server pages newest first, kept whole while its first page is
// re-read. Every row between the newest and the oldest one is present: a feed
// never holds two pages with a hole between them.

export type FeedShape<T> = {
  /** Rows of a page to show. Reads ask for `pageLimit`, one more than this:
   * the extra row only says that there is a next page. */
  pageSize: number;
  id: (row: T) => string | null;
  time: (row: T) => string | null;
};

export type PagedFeed<T> = {
  rows: readonly T[];
  /** The server has rows older than the last one. */
  hasMore: boolean;
};

export function pageLimit(pageSize: number): number {
  return pageSize + 1;
}

export const emptyFeed: PagedFeed<never> = { rows: [], hasMore: false };

/** The feed as one page answers it, before anything else is known. */
export function feedOf<T>(
  shape: FeedShape<T>,
  page: readonly T[],
): PagedFeed<T> {
  return {
    rows: page.slice(0, shape.pageSize),
    hasMore: page.length > shape.pageSize,
  };
}

/**
 * The feed with its newest rows re-read: `head` is the start of the list as the
 * server has it now. Null when `head` stops before the rows already known, so
 * there may be more rows in between.
 */
export function mergeHead<T>(
  shape: FeedShape<T>,
  feed: PagedFeed<T>,
  head: PagedFeed<T>,
): PagedFeed<T> | null {
  if (!head.hasMore || feed.rows.length === 0) return head;
  const read = new Set(head.rows.map(shape.id));
  if (!feed.rows.some((row) => read.has(shape.id(row)))) return null;
  // A row inside the re-read range that the server no longer lists is gone.
  const oldest = oldestTime(shape, head);
  const older = feed.rows.filter(
    (row) => !read.has(shape.id(row)) && !(timeOf(shape, row) > oldest),
  );
  return { rows: [...head.rows, ...older], hasMore: feed.hasMore };
}

/** The feed with the page after its last row. */
export function appendPage<T>(
  shape: FeedShape<T>,
  feed: PagedFeed<T>,
  page: readonly T[],
): PagedFeed<T> {
  const known = new Set(feed.rows.map(shape.id));
  const next = feedOf(shape, page);
  return {
    rows: [
      ...feed.rows,
      ...next.rows.filter((row) => !known.has(shape.id(row))),
    ],
    hasMore: next.hasMore,
  };
}

/** How far back the feed is complete: -Infinity once everything is loaded. */
export function completeFrom<T>(
  shape: FeedShape<T>,
  feed: PagedFeed<T>,
): number {
  return feed.hasMore ? oldestTime(shape, feed) : -Infinity;
}

function timeOf<T>(shape: FeedShape<T>, row: T): number {
  return Date.parse(shape.time(row) ?? "");
}

function oldestTime<T>(shape: FeedShape<T>, feed: PagedFeed<T>): number {
  const last = feed.rows.at(-1);
  const time = last === undefined ? NaN : timeOf(shape, last);
  return Number.isNaN(time) ? -Infinity : time;
}
