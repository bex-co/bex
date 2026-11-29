import type { BlueprintValidationError } from "@/features/blueprints/types";

const FULL_FILE_LINE_THRESHOLD = 200;
const CONTEXT_LINES = 5;

export interface BlueprintErrorFileLine {
  kind: "line";
  /** 1-based line number. */
  lineNumber: number;
  text: string;
  errors: BlueprintValidationError[];
}

export interface BlueprintErrorFileGap {
  kind: "gap";
  fromLine: number;
  toLine: number;
}

export type BlueprintErrorFileRow =
  | BlueprintErrorFileLine
  | BlueprintErrorFileGap;

/**
 * Partition errors into unlocated/out-of-range errors (for the list above) and
 * 1-based YAML lines with inline errors attached (Render's `rL` +
 * `MultiLineCodeSnippet`, w3/m719). Short manifests render in full; very large
 * files (>200 lines) window ±5 context lines around each erroring line with
 * ellipsis separators.
 */
export function buildBlueprintErrorFileRows(
  manifest: string,
  errors: readonly BlueprintValidationError[],
): {
  unlocated: BlueprintValidationError[];
  rows: BlueprintErrorFileRow[];
} {
  const lines = manifest.split(/\r?\n/);
  const byLine = new Map<number, BlueprintValidationError[]>();
  const unlocated: BlueprintValidationError[] = [];

  for (const err of errors) {
    if (err.line >= 1 && err.line <= lines.length) {
      const list = byLine.get(err.line);
      if (list) {
        list.push(err);
      } else {
        byLine.set(err.line, [err]);
      }
    } else {
      unlocated.push(err);
    }
  }

  if (byLine.size === 0) {
    return { unlocated: [...errors], rows: [] };
  }

  if (lines.length <= FULL_FILE_LINE_THRESHOLD) {
    return {
      unlocated,
      rows: lines.map((text, index) => ({
        kind: "line",
        lineNumber: index + 1,
        text,
        errors: byLine.get(index + 1) ?? [],
      })),
    };
  }

  const included = new Set<number>();
  for (const lineNum of byLine.keys()) {
    const start = Math.max(1, lineNum - CONTEXT_LINES);
    const end = Math.min(lines.length, lineNum + CONTEXT_LINES);
    for (let n = start; n <= end; n++) {
      included.add(n);
    }
  }

  const rows: BlueprintErrorFileRow[] = [];
  let lineNum = 1;
  while (lineNum <= lines.length) {
    if (included.has(lineNum)) {
      rows.push({
        kind: "line",
        lineNumber: lineNum,
        text: lines[lineNum - 1],
        errors: byLine.get(lineNum) ?? [],
      });
      lineNum++;
    } else {
      const gapStart = lineNum;
      while (lineNum <= lines.length && !included.has(lineNum)) {
        lineNum++;
      }
      rows.push({
        kind: "gap",
        fromLine: gapStart,
        toLine: lineNum - 1,
      });
    }
  }

  return { unlocated, rows };
}
