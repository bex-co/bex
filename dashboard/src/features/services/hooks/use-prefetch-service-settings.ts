import { useEffect } from "react";
import { useApolloClient } from "@apollo/client/react";
import { prefetchServiceSettings } from "@/features/services/lib/service-settings-prefetch";

/**
 * Reads, once, the decisions a static site's Settings frame draws Networking's
 * no-permission card from (w1/302), so a frame drawn before the Settings
 * route's own read answers draws the same card as the page. A web service's
 * header leaves them in the cache with its Restart check; a static site's pages
 * ask nothing, and since w22/135 neither does the service list's row until its
 * menu opens. A null id asks nothing.
 */
export function usePrefetchServiceSettings(serviceId: string | null) {
  const client = useApolloClient();
  useEffect(() => {
    if (serviceId) void prefetchServiceSettings(client, serviceId);
  }, [client, serviceId]);
}
