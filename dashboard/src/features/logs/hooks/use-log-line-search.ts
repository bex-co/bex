import { useCallback, useState } from "react";
import {
  APP_LOG_LEVELS,
  hasLogSearch,
  EMPTY_LOG_FILTERS,
  type LogFilters,
  type LogLine,
  type StructuredFilterKey,
} from "../types";

/**
 * The box's Common filter values: the levels and instances the shown lines
 * carry. Once any line names a level, the levels are Render's eight and then
 * any other a line carries, as the Logs tab's are; with none, the box shows
 * Render's examples instead.
 */
function knownValues(
  lines: readonly LogLine[],
): Partial<Record<StructuredFilterKey, readonly string[]>> {
  const levels = new Set<string>();
  const instances = new Set<string>();
  for (const line of lines) {
    if (line.level) levels.add(line.level);
    if (line.instance) instances.add(line.instance);
  }
  const named: readonly string[] = APP_LOG_LEVELS;
  const others = [...levels].filter((level) => !named.includes(level)).sort();
  return {
    level: levels.size === 0 ? [] : [...named, ...others],
    instance: [...instances].sort(),
  };
}

/** Keep the committed query independent of the rows it returns. Only the
 * suggestions need those rows, and only while a chip is being edited. */
export function useLogLineSearch(fields: readonly StructuredFilterKey[]) {
  const [filters, setFilters] = useState(EMPTY_LOG_FILTERS);
  const setInstance = useCallback(
    (instance: string) => setFilters((previous) => ({ ...previous, instance })),
    [],
  );
  const [valueField, setValueField] = useState<StructuredFilterKey | null>(
    null,
  );
  return {
    filters,
    narrowed: hasLogSearch(filters),
    setInstance,
    box: (lines: LogLine[]) => ({
      onCommit: (patch: Partial<LogFilters>) =>
        setFilters((previous) => ({ ...previous, ...patch })),
      filters,
      fields,
      values: valueField ? knownValues(lines) : undefined,
      onEditField: setValueField,
    }),
  };
}
