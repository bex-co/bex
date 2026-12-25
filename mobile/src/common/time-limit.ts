import { combineAbortSignals } from "./apollo/boundary-link";

/**
 * How long a request may go without an answer; the platform itself never gives
 * up on one. In the week to 2026-12-25 no operation of the app took bex-api
 * over 10 s, which leaves as much again for a slow network. Less than the 30 s
 * between two polls, so a read that failed says so before the next one begins.
 */
export const REQUEST_LIMIT_MS = 20_000;

/**
 * No answer came in time. To a query this is a lost connection, a TypeError as
 * fetch throws; the name says that a mutation may have been committed.
 */
export class RequestTimeoutError extends TypeError {
  constructor() {
    super("Network request timed out");
    this.name = "TimeoutError";
  }
}

/**
 * Runs a request, up to the end of its body, and aborts it at the limit. What
 * cannot be aborted goes on, and nobody waits for it.
 */
export async function withinTimeLimit<T>(
  request: (signal: AbortSignal) => Promise<T>,
  {
    signal,
    limitMs = REQUEST_LIMIT_MS,
  }: { signal?: AbortSignal; limitMs?: number } = {},
): Promise<T> {
  const limit = new AbortController();
  const either = combineAbortSignals(signal, limit.signal);
  let timer: ReturnType<typeof setTimeout> | undefined;
  try {
    return await Promise.race([
      request(either.signal),
      new Promise<never>((_, reject) => {
        timer = setTimeout(() => {
          reject(new RequestTimeoutError());
          limit.abort();
        }, limitMs);
      }),
    ]);
  } finally {
    clearTimeout(timer);
    either.cleanup();
  }
}
