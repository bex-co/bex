import type { ClipboardEvent } from "react";

export const MAX_DOTENV_FILE_BYTES = 1024 * 1024;

export interface DotenvEntry {
  key: string;
  value: string;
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
 * appears. The editors add a row for each, as Render's do (its import `Z` and
 * the paste `N`), a key they already hold included, and their duplicate rule
 * then marks each repeat (w4/772). A line that is not an assignment is
 * skipped, and text with none parses to no entries, which the import dialog
 * reports as an invalid file.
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
 * Render's paste into a Key or File name field: when the clipboard holds at
 * least one assignment, the paste is cancelled and its variables are
 * returned, for the editor to add as rows and then delete the row pasted
 * into. Text with none (a plain key name) pastes as usual and returns no
 * entries.
 */
export function takeDotenvPaste(
  event: ClipboardEvent<HTMLInputElement>,
): DotenvEntry[] {
  const entries = parseDotenv(event.clipboardData.getData("text"));
  if (entries.length > 0) event.preventDefault();
  return entries;
}
