import { downloadTextFile } from "@/common/lib/download-file";

const KEY_ORDER = new Intl.Collator(undefined, { numeric: true });

/**
 * Formats a complete environment as Render's Export menu does: the variables
 * sorted by key with its comparator (an `Intl.Collator` with numeric ordering,
 * so `KEY_2` sorts before `KEY_10`), one `KEY=value` line each, written by
 * Render's formatter (`k` in its dashboard chunk `evcommon-*.js`, read
 * 2026-12-01). There is no trailing newline: Copy env vars copies exactly
 * this, and Download .env saves it with one.
 *
 * A value is bare unless it holds whitespace, a line break or one of
 * `# " ' ` = \`. Then it is double-quoted as is when it holds no `"` or `\`,
 * single-quoted when it holds no `'`, backtick-quoted when it holds no
 * backtick, and otherwise double-quoted with `\` and `"` escaped; a value
 * holding a carriage return is always double-quoted with `\`, `"` and the
 * return escaped. An empty value is `KEY=`. `parseDotenv` reads every such
 * line back to the same value, with one exception Render's own pair shares: a
 * value ending in a backslash, when the next value quoted the same way opens
 * with a line break (`__tests__/env-round-trip.test.ts`).
 *
 * Callers must supply freshly revealed values for every listed key; this
 * formatter has no masked placeholder or partial-export mode.
 */
export function formatEnvExport(
  entries: ReadonlyArray<{ key: string; value: string }>,
): string {
  return [...entries]
    .sort((a, b) => KEY_ORDER.compare(a.key, b.key))
    .filter(({ key }) => key !== "")
    .map(({ key, value }) => `${key}=${formatValue(value)}`)
    .join("\n");
}

function formatValue(value: string): string {
  if (value === "") return "";
  if (!/\s|[#"'`=\\]/.test(value)) return value;
  if (value.includes("\r")) {
    return `"${escapeDoubleQuoted(value).replace(/\r/g, "\\r")}"`;
  }
  if (!value.includes('"') && !value.includes("\\")) return `"${value}"`;
  if (!value.includes("'")) return `'${value}'`;
  if (!value.includes("`")) return `\`${value}\``;
  return `"${escapeDoubleQuoted(value)}"`;
}

function escapeDoubleQuoted(value: string): string {
  return value.replace(/\\/g, "\\\\").replace(/"/g, '\\"');
}

export function downloadEnvFile(filename: string, contents: string): void {
  downloadTextFile(filename, contents);
}
