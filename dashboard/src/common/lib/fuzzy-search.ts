import fuzzysort from "fuzzysort";

/**
 * Render's shared search helper over fuzzysort 3.1.0, the version its bundle
 * carries (`ee` in its `utils` chunk, read 2026-12-26): the query's spaces and
 * slashes collapse to one space, and an item is kept when its keys score 0.4
 * or more together. A query with nothing left after that matches nothing.
 */
export function fuzzySearch<T>(
  query: string,
  items: readonly T[],
  keys: ReadonlyArray<keyof T & string>,
): ReadonlyArray<{ readonly item: T; readonly score: number }> {
  const search = query.replace(/[\s/]+/g, " ").trim();
  if (!search) return [];
  return fuzzysort
    .go(search, items, { keys, threshold: 0.4, limit: items.length })
    .map((result) => ({ item: result.obj, score: result.score }));
}
