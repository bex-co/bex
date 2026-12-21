import { useEffect } from "react";

/**
 * Baseline cadence for keeping resource state fresh across the dashboard.
 * Resource lists and detail pages poll at this interval so state changed
 * elsewhere (the operator, a teammate, the CLI) shows up without a reload.
 * Hooks that track a fast transition (a provisioning database, a running
 * deploy) still poll faster while converging and fall back to this baseline
 * once settled.
 */
export const RESOURCE_POLL_INTERVAL_MS = 25_000;

/**
 * Chrome closes an idle QUIC (HTTP/3) session after 29s; a recurring request
 * near that boundary races the close and fails with ERR_CONNECTION_CLOSED
 * (Chrome does not retry the POST; w3/m244). Keep recurring intervals out of
 * that band: below it keeps the session alive, well above it (60s) opens a
 * fresh one. Guarded by `poll-cadence-invariant.test.ts`.
 */
export const QUIC_IDLE_TIMEOUT_MS = 29_000;

/**
 * Fast cadence for a resource that is still converging (a provisioning
 * database, an upgrading key-value store): poll at this interval until the
 * status settles, then fall back to `RESOURCE_POLL_INTERVAL_MS`.
 */
export const CONVERGING_POLL_INTERVAL_MS = 3_000;

/** Extra fast polling after a desired count changes, even if its phase stays Running. */
export const FAST_POLL_WINDOW_MS = 60_000;

/**
 * Refetch a resource after a lifecycle verb, entering the fast converging
 * cadence first. A successful lifecycle mutation updates desired state before
 * the operator necessarily exposes its first converging status, so polling
 * begins immediately — an eager refetch that still says "available" cannot
 * hide the subsequent Upgrading/Provisioning transition.
 */
export function eagerRefetch(
  startPolling: (intervalMs: number) => void,
  refetch: () => Promise<unknown>,
): void {
  startPolling(CONVERGING_POLL_INTERVAL_MS);
  void refetch();
}

/**
 * Poll a resource at the converging cadence while it is still moving, and at
 * the baseline once it settles — the shape every live-resource hook in the
 * dashboard wants, so it lives here once rather than being re-derived per
 * feature. Pass Apollo's `startPolling`/`stopPolling` straight through; both
 * are stable across renders, so the timer is only ever reset when `converging`
 * actually flips.
 *
 * `enabled: false` registers no timer at all — for a secondary consumer reading
 * the same document as a designated polling owner, where a second timer would
 * drift into its own round trips instead of deduplicating.
 */
export function useConvergingPoll(
  startPolling: (intervalMs: number) => void,
  stopPolling: () => void,
  converging: boolean,
  enabled = true,
  convergenceKey?: string,
): void {
  useEffect(() => {
    if (!enabled) return;
    startPolling(
      converging || convergenceKey !== undefined
        ? CONVERGING_POLL_INTERVAL_MS
        : RESOURCE_POLL_INTERVAL_MS,
    );
    const expiry =
      !converging && convergenceKey !== undefined
        ? setTimeout(
            () => startPolling(RESOURCE_POLL_INTERVAL_MS),
            FAST_POLL_WINDOW_MS,
          )
        : undefined;
    return () => {
      clearTimeout(expiry);
      stopPolling();
    };
  }, [enabled, converging, convergenceKey, startPolling, stopPolling]);
}

/**
 * Skip a poll tick while the tab is hidden — a backgrounded dashboard
 * shouldn't keep hitting bex-api every interval. Polling resumes on the next
 * tick after the tab becomes visible again.
 */
export function skipPollWhenHidden(): boolean {
  return typeof document !== "undefined" && document.hidden;
}

/**
 * Run `tick` every `intervalMs` while the tab is shown, for a clock whose
 * every tick asks bex-api a new question (a live window's bounds). A hidden
 * tab skips its ticks (w36/m1148). Showing it runs `tick` at once only when a
 * full interval has passed since the last run, so a brief alt-tab asks
 * nothing, and restarts the cadence from there. Returns an effect's cleanup.
 */
export function everyShownInterval(
  tick: () => void,
  intervalMs: number,
): () => void {
  let ranAt = Date.now();
  let id: ReturnType<typeof setInterval> | undefined;
  const run = () => {
    ranAt = Date.now();
    tick();
  };
  const arm = () => {
    clearInterval(id);
    id = setInterval(() => {
      if (!skipPollWhenHidden()) run();
    }, intervalMs);
  };
  const onVisibility = () => {
    if (skipPollWhenHidden() || Date.now() - ranAt < intervalMs) return;
    run();
    arm();
  };
  arm();
  document.addEventListener("visibilitychange", onVisibility);
  return () => {
    clearInterval(id);
    document.removeEventListener("visibilitychange", onVisibility);
  };
}
