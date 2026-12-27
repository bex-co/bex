import { parseSearchWithExactText } from "@/common/lib/search-params/exact-text";

const PARAM = "search";

/**
 * The query a link to `?search=api` opens the search with, or "". It leaves
 * the address at once, so that a reload or a copied link does not open the
 * search again. Only it: Render drops the whole query and the hash, which here
 * would lose a page's own, such as a Logs link's `q`.
 */
export function takeSearchFromURL(): string {
  const url = new URL(window.location.href);
  const written = url.searchParams.get(PARAM);
  if (!written) return "";
  // The router may have quoted a query that reads as a number.
  const parsed = parseSearchWithExactText(url.search)[PARAM];
  url.searchParams.delete(PARAM);
  window.history.replaceState(
    window.history.state,
    "",
    `${url.pathname}${url.search}${url.hash}`,
  );
  return typeof parsed === "string" ? parsed : written;
}
