import { useEffect, useEffectEvent, useMemo, useState } from "react";
import { useUrlEcho } from "@/common/hooks/use-url-echo";
import { STRUCTURED_FILTER_KEYS, type LogFilters } from "../types";

function filterKey(filters: Partial<LogFilters>) {
  return JSON.stringify([
    filters.text,
    ...STRUCTURED_FILTER_KEYS.map((key) => filters[key]),
  ]);
}

/** Keep the current search responsive while the router replaces the URL.
 * Adopt Back/Forward before history or live is read, discarding any draft.
 * Echoes of our own writes must leave more recent typing alone. */
export function useLogFilterState<T extends Partial<LogFilters>>(
  url: T,
  onChange?: (patch: Partial<T>, filters: T) => void,
) {
  const urlKey = useMemo(() => filterKey(url), [url]);
  const echo = useUrlEcho(urlKey);
  const [local, setLocal] = useState(url);
  const [searchVersion, setSearchVersion] = useState(0);
  const filters = echo.foreign ? url : local;
  if (echo.foreign) {
    setLocal(url);
    setSearchVersion(searchVersion + 1);
  }
  const currentKey = useMemo(() => filterKey(filters), [filters]);
  echo.showing(currentKey);

  // A delayed navigation can arrive after a second change restored the
  // original URL. Reassert the newer filters only on that stale echo.
  const reconcile = useEffectEvent(() => {
    if (urlKey !== currentKey) onChange?.(filters, filters);
  });
  useEffect(() => {
    reconcile();
  }, [urlKey]);

  function commit(patch: Partial<T>) {
    const next = { ...filters, ...patch };
    if (filterKey(next) === currentKey) return;
    setLocal(next);
    onChange?.(patch, next);
  }
  return { filters, searchVersion, commit };
}
