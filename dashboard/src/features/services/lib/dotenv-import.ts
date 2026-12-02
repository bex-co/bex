import type { ClipboardEvent } from "react";

export const MAX_DOTENV_FILE_BYTES = 1024 * 1024;

export interface DotenvEntry {
  key: string;
  value: string;
}

/** Apply parsed assignments in order, updating an existing key or appending it. */
export function upsertDotenvEntries<Row>(
  source: readonly Row[],
  entries: readonly DotenvEntry[],
  keyOf: (row: Row) => string | null,
  update: (row: Row, entry: DotenvEntry) => Row,
  create: (entry: DotenvEntry) => Row,
): Row[] {
  const rows = [...source];
  for (const entry of entries) {
    const index = rows.findIndex((row) => keyOf(row)?.trim() === entry.key);
    if (index >= 0) rows[index] = update(rows[index], entry);
    else rows.push(create(entry));
  }
  return rows;
}

// Render's editor parser, ported from its dashboard chunk `evcommon-*.js` (the
// regex `T`, the quote strip `E`, the escape map `D` and the parser `O`, read
// 2026-12-01; docs/render-artifacts/service-environment-page.md quotes them).
// A line is an optional `export ` or `set `, a key, then `=` or `: `, then a
// single-, double- or backtick-quoted value (which may span lines) or an
// unquoted one that ends at the first `#`. Matching starts only at a line's
// start, so a line that is none of these is skipped.
const ASSIGNMENT =
  /(?:^|^)\s*(?:(?:export|set)\s+)?([^\s=#][^\s=]*)(?:\s*=\s*?|:\s+?)(\s*'(?:\\'|[^'])*'|\s*"(?:\\"|[^"])*"|\s*`(?:\\`|[^`])*`|[^#\r\n]+)?\s*(?:#.*)?(?:$|$)/gm;
const QUOTED = /^(['"`])([\s\S]*)\1$/gm;
const ESCAPES: Readonly<Record<string, string>> = {
  n: "\n",
  r: "\r",
  '"': '"',
  "\\": "\\",
};

/**
 * Parse dotenv text as Render's editor does, as data only: there is no shell
 * expansion, interpolation or command substitution.
 *
 * Every assignment comes back in file order, a repeated key as often as it
 * appears; the editors apply them in order, so the last one wins. A line that
 * is not an assignment is skipped, and text with none parses to no entries,
 * which the import dialog reports as an invalid file.
 *
 * Inside double quotes only `\n`, `\r`, `\"` and `\\` are escapes, and every
 * other backslash stays, so `"C:\Users\me"` keeps its backslashes. Single- and
 * backtick-quoted values, and unquoted ones, are taken verbatim.
 */
export function parseDotenv(text: string): DotenvEntry[] {
  const normalized = text.replace(/\r\n?/g, "\n");
  return [...normalized.matchAll(ASSIGNMENT)].map(([, key, raw = ""]) => {
    const trimmed = raw.trim();
    let value = trimmed.replace(QUOTED, "$2");
    if (trimmed.startsWith('"')) {
      value = value.replace(
        /\\(n|r|"|\\)/g,
        (_escape, marker: string) => ESCAPES[marker],
      );
    }
    return { key, value };
  });
}

/**
 * Render's paste into a Key field: when the clipboard holds at least one
 * assignment, the paste is cancelled and its variables are returned, for the
 * editor to add as rows in place of the row pasted into. Text with none (a
 * plain key name) pastes as usual and returns no entries.
 */
export function takeDotenvPaste(
  event: ClipboardEvent<HTMLInputElement>,
): DotenvEntry[] {
  const entries = parseDotenv(event.clipboardData.getData("text"));
  if (entries.length > 0) event.preventDefault();
  return entries;
}
