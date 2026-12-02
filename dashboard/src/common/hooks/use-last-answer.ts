import { useState } from "react";

/**
 * The current answer for `key`, or — while a refresh of it is pending or has
 * failed — the last answer that key gave. Never another key's: a resource or
 * label change starts with nothing. Adjusted during render, React's pattern
 * for state derived from props; an identical answer does not churn state.
 * `same` compares two values, such as objects read anew each time.
 */
export function useLastAnswer<T>(
  key: string,
  answered: T[] | null,
  same: (a: T, b: T) => boolean = Object.is,
): T[] | null {
  const [last, setLast] = useState<{ key: string; values: T[] } | null>(null);
  const kept = last?.key === key ? last.values : null;
  if (!answered) return kept;
  if (kept && sameValues(kept, answered, same)) return kept;
  setLast({ key, values: answered });
  return answered;
}

function sameValues<T>(a: T[], b: T[], same: (a: T, b: T) => boolean): boolean {
  return a.length === b.length && a.every((v, i) => same(v, b[i]!));
}
