import type { WatchQueryFetchPolicy } from "@apollo/client";

/**
 * The mount fetch policy for a query a navigation LANDS on and whose cache is
 * primed ahead of it — by SSR dehydration (`router.tsx` extracts/restores the
 * Apollo cache) or a route-loader `intent` prefetch (w9/m68). `cache-first`
 * reads that warm cache on mount **without** an immediate duplicate network
 * request, so the prefetch/SSR work isn't thrown away; a cold cache still
 * fetches (cache miss), background freshness still arrives on the query's
 * `pollInterval`, and mutations still refresh via `refetchQueries`.
 *
 * Use this on the primary list/detail query of a primed route instead of the
 * default `cache-and-network` (which always refires on mount). w9/m62 t004.
 */
export const PRIMED_FETCH_POLICY: WatchQueryFetchPolicy = "cache-first";

/**
 * How a list mounts that most readers take from a primed cache. `refresh` is
 * for the search, which nothing primes: it shows what is cached and reads the
 * list once more, so a status is as of opening it (w39/m8).
 */
export function listFetchPolicy(refresh: boolean): WatchQueryFetchPolicy {
  return refresh ? "cache-and-network" : PRIMED_FETCH_POLICY;
}

/** The option of a list hook that passes it to `listFetchPolicy`. */
export interface RefreshOption {
  /** Read the list again on mount while showing the cached one. */
  refresh?: boolean;
}

interface ReadPolicy {
  fetchPolicy: WatchQueryFetchPolicy;
  nextFetchPolicy?:
    | WatchQueryFetchPolicy
    | ((
        current: WatchQueryFetchPolicy,
        context: { reason: "after-fetch" | "variables-changed" },
      ) => WatchQueryFetchPolicy);
}

/**
 * A primed read of the selected workspace's data (keyed by its id), as its
 * route's page mounts it (w36/m1149): `PRIMED_FETCH_POLICY` on mount, so the
 * loader's request is not sent twice, then `cache-and-network` whenever its
 * variables change. Switching workspace in place re-runs the loader as a
 * retained match (`stay`), which answers from the cache, so without this a
 * workspace already read this session would show its old answer.
 */
export const PRIMED_WORKSPACE_READ: ReadPolicy = {
  fetchPolicy: PRIMED_FETCH_POLICY,
  nextFetchPolicy: (_current, { reason }) =>
    reason === "variables-changed" ? "cache-and-network" : PRIMED_FETCH_POLICY,
};

const UNPRIMED_WORKSPACE_READ: ReadPolicy = {
  fetchPolicy: "cache-and-network",
};

/**
 * The option of a hook whose read some callers' routes prime and others' do
 * not (w36/m1149): `primed` where the caller's route loader reads the same
 * document and variables on every entry, so the hook mounts from that read.
 * Every other caller leaves it unset and reads afresh on mount, since nothing
 * else would.
 */
export interface PrimedOption {
  primed?: boolean;
}

/**
 * The mount policy of a workspace read that some callers' routes prime and
 * others' do not (w36/m1149). A primed caller (its page's route loader fetches
 * the same document and variables on every entry) reads that warm cache:
 * `PRIMED_WORKSPACE_READ`. Every other caller refreshes on mount with
 * `cache-and-network`, as the read did before, since nothing else would.
 */
export function workspaceReadPolicy(primed: boolean): ReadPolicy {
  return primed ? PRIMED_WORKSPACE_READ : UNPRIMED_WORKSPACE_READ;
}

/**
 * The queries every deploy-changing verb must refetch by name.
 *
 * A manual deploy, restart, cancel, or rollback all change three things at
 * once: the deploy history (`Deploys` — the history tab and the header's
 * latest-deploy chip), the events feed (`ServiceEvents`), and the service's own
 * state (`Server` — the header's status pill). `Server` is easy to forget and
 * expensive to omit: it is otherwise only polled every
 * RESOURCE_POLL_INTERVAL_MS, so leaving it out let the header claim "Building"
 * for up to 30s next to a "Canceled" latest-deploy chip on the same page until
 * a reload (w6/m45 t003). Naming the set once is what keeps the verbs from
 * drifting apart again.
 *
 * Named queries match only MOUNTED instances, so nothing inactive is refetched,
 * and Apollo's query deduplication collapses the several mounted `Server`
 * watchers into one request.
 */
export const DEPLOY_REFETCH_QUERIES = ["Server", "Deploys", "ServiceEvents"];
