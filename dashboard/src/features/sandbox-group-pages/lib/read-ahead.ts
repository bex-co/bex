/**
 * How the drawer's Events panel reads earlier events ahead of a reader
 * scrolling toward its top, and how large it asks for each page, as
 * Render's does (w8-routine/514). Render's hook `Ape` imports these from its
 * log viewer's chunk (`Logs-*.js`: `fm`, `dm`, `um`, `pm` and `mf`, bundle of
 * 2026-12-25; docs/render-artifacts/sandbox-groups.md § Lifecycle events:
 * the fold).
 */

/** The row height Render's panel reckons distances in, px (`zV`). */
export const ROW_PX = 44;

/** Where the reader last scrolled to, when, and how fast, in px per ms
 *  (negative toward the top). */
export interface ScrollMotion {
  top: number;
  time: number;
  velocity: number;
}

/** A pause this long, in ms, leaves the reader at rest. */
const REST_MS = 500;

/**
 * The motion once the reader scrolled to `top` at `now` (`fm`): smoothed
 * over the last few moves, with a turn dropping the old speed, and from rest
 * after a pause.
 */
export function scrolledTo(
  motion: ScrollMotion,
  top: number,
  now: number,
): ScrollMotion {
  const elapsed = now - motion.time;
  if (elapsed <= 0) return motion;
  if (elapsed > REST_MS) return { top, time: now, velocity: 0 };
  const speed = (top - motion.top) / elapsed;
  const kept = speed * motion.velocity < 0 ? 0 : motion.velocity;
  return { top, time: now, velocity: kept * 0.6 + speed * 0.4 };
}

/** The reader's velocity at `now`, fading to rest over the 500 ms after
 *  their last move (`dm`). */
export const velocityAt = (motion: ScrollMotion, now: number) =>
  motion.velocity * Math.max(0, 1 - (now - motion.time) / REST_MS);

/** The latency, in ms, Render's panel plans with before its first page. */
export const FIRST_LATENCY_MS = 500;

/**
 * The latency to plan with once a page took `ms` (`um`): a slower page
 * counts at once, a faster one a tenth at a time, and none over 3 s.
 */
export function nextLatency(latency: number, ms: number) {
  const sample = Math.min(ms, 3000);
  return Math.max(sample, latency * 0.9 + sample * 0.1);
}

/**
 * How far from the top, in px, the panel asks for the earlier page (`pm`,
 * which `Ape` calls with no burst): one panel height at rest, two while the
 * reader moves toward the top, or as far as their speed carries them in
 * twice the latency, up to 150 rows.
 */
export function readAheadPx(
  speedTowardTop: number,
  latencyMs: number,
  clientHeight: number,
) {
  const least = Math.max(clientHeight * (speedTowardTop > 0 ? 2 : 1), 20);
  const most = Math.max(least, ROW_PX * 150);
  return Math.min(Math.max(speedTowardTop * latencyMs * 2, least), most);
}

/**
 * Render's page sizes (`mf`). A page is 50 events, and grows to 100 once a
 * reader moving one way has covered three quarters of a page's rows within
 * 2 s (in two moves 100 ms apart at least), then to 150 the same way; a
 * turn, or a second with no move, starts again at 50. A grown page is asked
 * only of a reader last moving toward the top, 150 within 100 rows of it and
 * 100 within 150.
 */
export function pageSizer() {
  let size = 50;
  let towardTop: boolean | undefined;
  let lastMove = -Infinity;
  let windowStart = 0;
  let rows = 0;
  let moves = 0;
  const restart = () => {
    size = 50;
    towardTop = undefined;
    lastMove = -Infinity;
    rows = 0;
    moves = 0;
  };
  return {
    /** The reader moved `delta` rows (negative toward the top) at `now`. */
    noteScroll(delta: number, now: number) {
      if (!Number.isFinite(delta) || delta === 0) return;
      const up = delta < 0;
      if (
        now - lastMove > 1000 ||
        (towardTop !== undefined && up !== towardTop)
      )
        restart();
      towardTop = up;
      lastMove = now;
      if (moves === 0 || now - windowStart > 2000) {
        rows = 0;
        moves = 0;
        windowStart = now;
      }
      rows += Math.abs(delta);
      moves += 1;
      if (moves >= 2 && now - windowStart >= 100 && rows >= size * 0.75) {
        size = size === 50 ? 100 : 150;
        rows = 0;
        moves = 0;
      }
    },
    /** The next earlier page's size, `rowsFromTop` rows from the top. */
    pageSize(rowsFromTop: number, now: number) {
      if (now - lastMove > 1000) restart();
      const learned = towardTop ? size : 50;
      const room = 250 - Math.max(0, rowsFromTop);
      if (room >= 150 && learned === 150) return 150;
      if (room >= 100 && learned >= 100) return 100;
      return 50;
    },
  };
}
