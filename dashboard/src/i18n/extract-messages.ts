import type { TranslationEntry } from "./config";

/**
 * A feature catalog's `{ key: message }`. The source files author each entry
 * as `{ message, description }`, which dev and tests read; the production
 * build flattens every entry to its bare message and drops the calls
 * (server/locale-catalogs.ts), so a catalog chunk imports nothing.
 */
export function extractMessages(
  obj: Record<string, TranslationEntry | string>,
): Record<string, string> {
  return Object.fromEntries(
    Object.entries(obj).map(([key, entry]) => [
      key,
      typeof entry === "string" ? entry : entry.message,
    ]),
  );
}
