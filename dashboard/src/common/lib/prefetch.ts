/**
 * Warm a route's primary queries from its `loader` so `defaultPreload: "intent"`
 * (`router.tsx`) prefetches them on hover and the page — whose hooks read
 * `PRIMED_FETCH_POLICY` (`cache-first`, w9/m62) — renders from the warm cache on
 * mount instead of showing a post-navigation skeleton (w9/m68).
 *
 * Awaited in parallel: an intent-preload completes during the hover, before the
 * click; a direct navigation (no hover) still lands with data because the loader
 * blocks on it, exactly like the detail routes' title loader. Best-effort — a
 * failed prefetch is swallowed so it never blocks navigation; the component's
 * own hook re-runs and surfaces any error through its `errorPolicy`.
 *
 * For that, a thunk whose answer a cache-first hook reads asks with
 * `errorPolicy: "none"` (w36/m1149): a refused or failed read then caches
 * nothing, and the hook's own read finds the cache empty. Under `"all"`
 * Apollo caches the failed field's null without its error, which a
 * cache-first hook draws as an empty answer.
 */
export async function prefetchInParallel(
  thunks: Array<() => Promise<unknown>>,
): Promise<void> {
  await Promise.all(thunks.map((run) => run().catch(() => undefined)));
}
