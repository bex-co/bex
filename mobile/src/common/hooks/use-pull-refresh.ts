import { useState } from "react";

/**
 * Pull-to-refresh state for a screen that also re-reads on its own: the
 * spinner follows the person's pull, never a poll or an action's re-read.
 */
export function usePullRefresh(refresh: () => Promise<unknown>) {
  const [refreshing, setRefreshing] = useState(false);
  const onRefresh = () => {
    setRefreshing(true);
    void refresh()
      .catch(() => undefined)
      .finally(() => setRefreshing(false));
  };
  return { refreshing, onRefresh };
}
