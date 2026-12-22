import { isTerminalPhase } from "../lifecycle";

export const SESSION_DETAIL_POLL_MS = 30_000;

/**
 * Direct-entry session details must refresh on their own when the list is
 * unmounted. Poll only while the session is still live; a finished one is not
 * asked about again. The shared poll hook stops the rest: background, offline
 * and covered screens.
 */
export function sessionDetailPollIntervalMs(
  phase: string | null | undefined,
): number {
  return isTerminalPhase(phase) ? 0 : SESSION_DETAIL_POLL_MS;
}
