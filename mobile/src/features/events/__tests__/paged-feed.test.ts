import {
  appendPage,
  completeFrom,
  emptyFeed,
  feedOf,
  mergeHead,
  type FeedShape,
} from "../paged-feed";

type Row = { id: string; time: string; state?: string };
const shape: FeedShape<Row> = {
  pageSize: 3,
  id: (row) => row.id,
  time: (row) => row.time,
};
const row = (minute: number, state?: string): Row => ({
  id: `r${minute}`,
  time: `2026-01-01T10:0${minute}:00Z`,
  state,
});
const rows = (...minutes: number[]) => minutes.map((minute) => row(minute));
const ids = (feed: { rows: readonly Row[] } | null) =>
  feed?.rows.map(({ id }) => id);

describe("paged feed", () => {
  it("knows from the first page whether anything is older", () => {
    expect(feedOf(shape, rows(3, 2, 1)).hasMore).toBe(false);
    expect(feedOf(shape, rows(4, 3, 2, 1)).hasMore).toBe(true);
    expect(ids(feedOf(shape, rows(4, 3, 2, 1)))).toEqual(["r4", "r3", "r2"]);
  });

  it("keeps the rows a poll pushes off the first page", () => {
    const loaded = appendPage(
      shape,
      feedOf(shape, rows(6, 5, 4, 3)),
      rows(3, 2),
    );
    // Two new rows: r5 and r4 are on neither the new page nor the old second one.
    const next = mergeHead(shape, loaded, feedOf(shape, rows(8, 7, 6, 5)));
    expect(ids(next)).toEqual(["r8", "r7", "r6", "r5", "r4", "r3", "r2"]);
    expect(next?.hasMore).toBe(false);
  });

  it("takes a known row's new state and drops one the server removed", () => {
    const loaded = feedOf(shape, rows(6, 5, 4, 3));
    const next = mergeHead(
      shape,
      loaded,
      feedOf(shape, [row(6, "ended"), row(4), row(3), row(2)]),
    );
    expect(ids(next)).toEqual(["r6", "r4", "r3"]);
    expect(next?.rows[0].state).toBe("ended");
  });

  it("asks for more when a full page meets no known row", () => {
    const loaded = feedOf(shape, rows(3, 2, 1, 0));
    const head = feedOf(shape, rows(9, 8, 7, 6));
    expect(mergeHead(shape, loaded, head)).toBe(null);
    expect(
      ids(mergeHead(shape, loaded, appendPage(shape, head, rows(6, 5, 3, 2)))),
    ).toEqual(["r9", "r8", "r7", "r6", "r5", "r3", "r2", "r1"]);
    // A list that ends before a known row lost it.
    expect(ids(mergeHead(shape, loaded, feedOf(shape, rows(9))))).toEqual([
      "r9",
    ]);
  });

  it("is complete back to its oldest row while more is left", () => {
    expect(completeFrom(shape, feedOf(shape, rows(3, 2, 1, 0)))).toBe(
      Date.parse("2026-01-01T10:01:00Z"),
    );
    expect(completeFrom(shape, feedOf(shape, rows(2, 1)))).toBe(-Infinity);
    expect(completeFrom(shape, emptyFeed)).toBe(-Infinity);
  });
});
