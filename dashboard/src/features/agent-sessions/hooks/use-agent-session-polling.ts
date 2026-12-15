import { useEffect } from "react";

/** Stop the previous Apollo timer whenever the cadence changes or the reader unmounts. */
export function useAgentSessionPolling(
  startPolling: (ms: number) => void,
  stopPolling: () => void,
  interval: number,
) {
  useEffect(() => {
    if (!interval) return;
    startPolling(interval);
    return stopPolling;
  }, [interval, startPolling, stopPolling]);
}
