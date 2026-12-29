import { fuzzySearch } from "@/common/lib/fuzzy-search";

/**
 * How the search palette picks and orders resources, as Render's does
 * (docs/render-artifacts/search-shortcuts.md § Resources, w39/m7).
 */

/** Render's headings that bex lists resources under, in Render's order. */
export const SEARCH_GROUPS = [
  "services",
  "projects",
  "environments",
  "envGroups",
  "blueprints",
  "webhooks",
  "sandboxGroups",
  "buildSources",
] as const;

export type SearchGroup = (typeof SEARCH_GROUPS)[number];

/**
 * Render's own types: Services holds four of them, and a kind word is cut to
 * the newest few of each type, not of each heading.
 */
export type SearchType =
  | "server"
  | "cronJob"
  | "database"
  | "keyValue"
  | Exclude<SearchGroup, "services">;

export interface SearchResource {
  group: SearchGroup;
  type: SearchType;
  id: string;
  name: string;
  /** Other names it answers to: a renamed service's original name and slug. */
  otherNames?: ReadonlyArray<string | null | undefined>;
  /** Found by any part of them, like the id: a build source's repository. */
  details?: ReadonlyArray<string | null | undefined>;
  /** The kind its row shows, in the user's language. */
  kind: string;
  /** Other words for its kind, in lower case: Render's, in English. */
  kindKeywords: readonly string[];
  /** When it last changed, as Render counts it for its kind. */
  changedAt: string | null | undefined;
}

/** Render keeps this many matches under a heading until Show all. */
const GROUP_LIMIT = 50;
/** Render lists this many of a type that only a kind word matched. */
export const KIND_WORD_LIMIT = 8;
/** Render matches the start of a kind word from this many characters. */
const KIND_PREFIX_MIN = 4;
/** An id or a build source's detail ranks as the weakest name match. */
const LITERAL_SCORE = 0.4;

function changedTime(resource: SearchResource): number {
  const time = Date.parse(resource.changedAt ?? "");
  return Number.isNaN(time) ? -Infinity : time;
}

function newestFirst(a: SearchResource, b: SearchResource): number {
  const [aTime, bTime] = [changedTime(a), changedTime(b)];
  // Compared, not subtracted: two undated resources are equal, not NaN.
  return aTime === bTime ? 0 : bTime > aTime ? 1 : -1;
}

/** The newest of the dates, for a project's members. */
export function newestDate(
  dates: ReadonlyArray<string | null | undefined>,
): string | null {
  let newest: string | null = null;
  for (const date of dates) {
    if (date && !(newest && Date.parse(newest) >= Date.parse(date)))
      newest = date;
  }
  return newest;
}

function matchesKind(resource: SearchResource, query: string): boolean {
  return (
    resource.kind.toLowerCase().includes(query) ||
    resource.kindKeywords.some(
      (keyword) =>
        keyword === query ||
        (query.length >= KIND_PREFIX_MIN && keyword.startsWith(query)),
    )
  );
}

/**
 * Each resource the query finds by name, id or detail, with its score. Every
 * name is scored alone and the best one counts: fuzzysort adds up the keys of
 * one item, so a slug equal to the name would inflate it. Ids are never scored:
 * a few letters scattered over a random id match nearly all of them (w6/m50).
 */
function scoreResources<R extends SearchResource>(
  resources: readonly R[],
  search: string,
): Map<R, number> {
  const scores = new Map<R, number>();
  const query = search.toLowerCase();
  for (const resource of resources) {
    if (
      [resource.id, ...(resource.details ?? [])].some((text) =>
        text?.toLowerCase().includes(query),
      )
    )
      scores.set(resource, LITERAL_SCORE);
  }
  const names = resources.flatMap((resource) =>
    [resource.name, ...(resource.otherNames ?? [])].flatMap((name) =>
      name ? [{ name, resource }] : [],
    ),
  );
  for (const { item, score } of fuzzySearch(search, names, ["name"])) {
    if (score > (scores.get(item.resource) ?? 0))
      scores.set(item.resource, score);
  }
  return scores;
}

/**
 * Best match first: an exact name keeps its score; when every other match
 * starts with the query those tie; and the newest wins a tie.
 */
function rankMatches<R extends SearchResource>(
  scores: ReadonlyMap<R, number>,
  query: string,
): R[] {
  const exact = new Set<R>();
  let allPrefixes = true;
  for (const r of scores.keys()) {
    // The query is trimmed, and a name may be padded.
    const name = r.name.trim().toLowerCase();
    if (name === query) exact.add(r);
    else allPrefixes &&= name.startsWith(query);
  }
  const rank = (r: R) =>
    allPrefixes && !exact.has(r) ? 0 : (scores.get(r) ?? 0);
  return [...scores.keys()].sort(
    (a, b) => rank(b) - rank(a) || newestFirst(a, b),
  );
}

/**
 * The resources a query finds, best match first, then those only a kind word
 * finds, newest first. `search` is trimmed and not empty.
 */
export function searchResources<R extends SearchResource>(
  resources: readonly R[],
  search: string,
): R[] {
  const query = search.toLowerCase();
  const scores = scoreResources(resources, search);
  const namedTypes = new Set([...scores.keys()].map((r) => r.type));
  const listed = new Map<SearchType, number>();
  const byKind = resources
    .filter((r) => !scores.has(r) && matchesKind(r, query))
    .sort(newestFirst)
    .filter((r) => {
      if (namedTypes.has(r.type)) return true;
      const count = (listed.get(r.type) ?? 0) + 1;
      listed.set(r.type, count);
      return count <= KIND_WORD_LIMIT;
    });
  return [...rankMatches(scores, query), ...byKind];
}

/**
 * One heading's rows, newest first: the best 50 of `ranked`, or all of them
 * once Show all was chosen.
 */
export function groupRows<R extends SearchResource>(
  ranked: readonly R[],
  group: SearchGroup,
  showAll: boolean,
): { rows: R[]; total: number } {
  const matches = ranked.filter((r) => r.group === group);
  const kept = showAll ? matches : matches.slice(0, GROUP_LIMIT);
  return { rows: [...kept].sort(newestFirst), total: matches.length };
}
