/**
 * Render's reconnect rule for a service's Shell (w1/m692,
 * docs/render-artifacts/shell-page.md § Reconnecting): a dropped session tries
 * again by itself, a few times and further apart each time, and ends for good
 * only for the reasons Render's ends.
 */

/** How many tries a dropped session makes before it gives up. */
export const RECONNECT_TRIES = 5;

/** The wait before try `n`, counted from 0: 1 s, doubling, at most 30 s. */
export function reconnectDelay(n: number): number {
  return Math.min(1000 * 2 ** n, 30_000);
}

/** A shell a signal ended (SIGKILL, SIGTERM), as its container stopping does. */
const SIGNAL_EXITS: ReadonlySet<number> = new Set([137, 143]);

/**
 * The gateway's reason for an image with no /bin/sh (w1/174). As on Render,
 * it ends the session whatever the socket does.
 */
export const NO_SHELL = "no_shell";

/**
 * The gateway's reason for an exec that failed before the shell wrote
 * anything (w1/174), or an ephemeral shell instance that failed to start
 * (w38/m1053). On a regular service shell it tries again, as any close before
 * output does; when the last try fails this way, the session ends as one that
 * couldn't start. On an ephemeral cron shell it ends immediately in 1 try.
 * A stream lost after output (`stream_lost`) tries again like any drop.
 */
export const START_FAILED = "start_failed";

/**
 * The gateway's reason when an ephemeral cron shell's temporary instance did
 * not reach Running within its 90-second startup ceiling (w38/m1053).
 */
export const START_TIMEOUT = "start_timeout";

/** Whether a gateway end reason indicates the shell failed or timed out starting. */
export function isStartFailureReason(reason: string | undefined): boolean {
  return reason === START_FAILED || reason === START_TIMEOUT;
}

/** Options governing reconnect policy for a shell surface. */
export interface ShellReconnectOptions {
  /**
   * An ephemeral shell (a cron job's temporary instance, w38/m1053): each
   * ticket mint starts a new billed AppJob pod, so any startup failure,
   * startup timeout, or close before the shell writes output ends the attempt
   * immediately instead of auto-retrying five times.
   */
  ephemeral?: boolean;
}

/** How a session's socket closed: after the gateway's `exit` or `error`
 *  frame, or with neither. */
export type ShellClose =
  | { kind: "exit"; code: number }
  | { kind: "error"; reason?: string }
  | { kind: "close"; code: number };

/**
 * Whether a session that closed this way has ended for good. Every other
 * close tries again, as on Render: one before the shell wrote anything, a
 * dropped connection, the instance stopping (an exit of 137 or 143), and any
 * error frame but `NO_SHELL`, unless the surface names its reason as final.
 *
 * - An exit of a shell that wrote output, other than 137 or 143.
 * - A clean close (1000) with no frame, after output: Render's exit with no
 *   code.
 * - `NO_SHELL`, before or after output: a try would fail the same way.
 * - On an ephemeral shell (`options.ephemeral`), any close before output, or
 *   `START_FAILED` / `START_TIMEOUT`: never auto-re-mint a temporary pod.
 */
export function endsSession(
  close: ShellClose,
  hasOutput: boolean,
  options?: ShellReconnectOptions,
): boolean {
  if (options?.ephemeral) {
    if (!hasOutput) return true;
    if (close.kind === "error" && isStartFailureReason(close.reason)) {
      return true;
    }
  }
  switch (close.kind) {
    case "exit":
      return hasOutput && !SIGNAL_EXITS.has(close.code);
    case "close":
      return hasOutput && close.code === 1000;
    case "error":
      return close.reason === NO_SHELL;
  }
}
