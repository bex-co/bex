import { useEffect, useMemo, useRef, useState } from "react";
import {
  appendPage,
  emptyFeed,
  feedOf,
  mergeHead,
  type FeedShape,
  type PagedFeed,
} from "./paged-feed";

// More new rows than this since the last poll start the list over.
const MAX_CATCH_UP_PAGES = 5;

/**
 * The rows of a polled list, kept by id from one poll to the next. `firstPage`
 * is the polled query's own data (keep its identity while it is unchanged),
 * `readAfter` reads the page after a row, and another `listId` starts over.
 */
export function usePagedFeed<T>({
  shape,
  listId,
  firstPage,
  readAfter,
}: {
  shape: FeedShape<T>;
  listId: string;
  firstPage: readonly T[] | null;
  readAfter: (row: T) => Promise<readonly T[]>;
}): { feed: PagedFeed<T>; loadMore: () => Promise<void> } {
  const [kept, setKept] = useState<{ listId: string; feed: PagedFeed<T> }>({
    listId,
    feed: emptyFeed,
  });
  const latest = useRef({ listId, readAfter, kept });
  latest.current.listId = listId;
  latest.current.readAfter = readAfter;
  const ofThisList = (state: typeof kept): PagedFeed<T> =>
    state.listId === listId ? state.feed : emptyFeed;
  const known = ofThisList(kept);
  const knownNow = () => ofThisList(latest.current.kept);
  const keep = (feed: PagedFeed<T>) => {
    latest.current.kept = { listId, feed };
    setKept(latest.current.kept);
  };

  useEffect(() => {
    if (!firstPage) return;
    let canceled = false;
    const catchUp = async () => {
      let head = feedOf(shape, firstPage);
      for (let pages = 1; ; pages += 1) {
        const merged = mergeHead(shape, knownNow(), head);
        if (merged) return keep(merged);
        try {
          if (pages >= MAX_CATCH_UP_PAGES) return keep(head);
          const page = await latest.current.readAfter(head.rows.at(-1)!);
          if (canceled) return;
          head = appendPage(shape, head, page);
        } catch {
          // The rows in between cannot be read: show the newest ones alone.
          if (!canceled) keep(head);
          return;
        }
      }
    };
    void catchUp();
    return () => {
      canceled = true;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [firstPage, listId, shape]);

  // Merged here too, so a new page shows in the render that received it.
  const feed = useMemo(
    () =>
      (firstPage && mergeHead(shape, known, feedOf(shape, firstPage))) || known,
    [firstPage, known, shape],
  );

  async function loadMore() {
    const last = feed.rows.at(-1);
    if (!feed.hasMore || last === undefined) return;
    const page = await readAfter(last);
    const current = knownNow();
    // Another list, or one that started over, does not end at this row.
    const end = current.rows.at(-1);
    if (
      latest.current.listId === listId &&
      end !== undefined &&
      shape.id(end) === shape.id(last)
    )
      keep(appendPage(shape, current, page));
  }

  return { feed, loadMore };
}
