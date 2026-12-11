import { useEffect, useMemo, useRef, useState } from "react";
import { logLineMatcher } from "../lib/log-line-match";
import { parseSearchOperators } from "../lib/log-search-operators";
import {
  APP_LOG_LEVELS,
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

/**
 * Render's search box over lines a panel has already read: a deploy's merged
 * log (w4/825) and a Build Source build's (w4/834). `fields` are the ones Add
 * a filter offers; the `level:` and `instance:` chips and the text filter
 * `lines` in the browser by the rules bex-api's read applies
 * (`logLineMatcher`). A typed or pasted `level:error` (or `instance:…` where
 * `fields` offers it) becomes its chip after the 300 ms pause a Logs tab's
 * search takes, and only the remaining words search (w4/538).
 *
 * `box` spreads onto `LogSearchBox`; `filtered` is the lines that pass, and
 * `narrowed` whether anything filters them.
 */
export function useLogLineSearch(
  lines: LogLine[],
  fields: readonly StructuredFilterKey[],
) {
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

  const matches = useMemo(
    () => logLineMatcher({ text: committedText, level, instance }),
    [committedText, level, instance],
  );
  const filtered = useMemo(
    () => (matches ? lines.filter(matches) : lines),
    [lines, matches],
  );
  // Common filter values, read from the lines only while a chip is typed.
  const [valueField, setValueField] = useState<StructuredFilterKey | null>(
    null,
  );
  const values = useMemo(
    () => (valueField ? knownValues(lines) : undefined),
    [valueField, lines],
  );

  return {
    filtered,
    narrowed: matches !== null,
    /** Makes a clicked line's instance its `instance:` chip. */
    setInstance,
    box: {
      text,
      onTextChange,
      filters: { ...EMPTY_LOG_FILTERS, level, instance },
      onFilterChange: (key: StructuredFilterKey, value: string) =>
        key === "instance" ? setInstance(value) : setLevel(value),
      fields,
      values,
      onEditField: setValueField,
    },
  };
}
