import { useEffect, useMemo, useRef, useState } from "react";
import { parseSearchOperators } from "../lib/log-search-operators";
import {
  APP_LOG_LEVELS,
  hasLogSearch,
  EMPTY_LOG_FILTERS,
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
  // `text` is the box's as typed; `committedText` is what filters.
  const [text, setText] = useState("");
  const [committedText, setCommittedText] = useState("");
  const [level, setLevel] = useState("");
  const [instance, setInstance] = useState("");
  const pendingText = useRef<ReturnType<typeof setTimeout>>(undefined);
  useEffect(() => () => clearTimeout(pendingText.current), []);
  const onTextChange = (value: string) => {
    setText(value);
    clearTimeout(pendingText.current);
    pendingText.current = setTimeout(() => {
      const typed = parseSearchOperators(value, fields);
      const { level: typedLevel, instance: typedInstance } = typed.filters;
      const next = typedLevel || typedInstance ? typed.text : value;
      if (next !== value) setText(next);
      setCommittedText(next);
      if (typedLevel) setLevel(typedLevel);
      if (typedInstance) setInstance(typedInstance);
    }, 300);
  };

  const filters = useMemo(
    () => ({ ...EMPTY_LOG_FILTERS, text: committedText, level, instance }),
    [committedText, level, instance],
  );
  const [valueField, setValueField] = useState<StructuredFilterKey | null>(
    null,
  );
  return {
    filters,
    narrowed: hasLogSearch(filters),
    setInstance,
    box: (lines: LogLine[]) => ({
      text,
      onTextChange,
      filters,
      onFilterChange: (key: StructuredFilterKey, value: string) =>
        key === "instance" ? setInstance(value) : setLevel(value),
      fields,
      values: valueField ? knownValues(lines) : undefined,
      onEditField: setValueField,
    }),
  };
}
