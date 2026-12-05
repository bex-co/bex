/**
 * The Shell's starting indicator's clock (w1/203, Render's `useSSHAddress`):
 * when the indicator first showed, shared by every copy of it, so the
 * loading frame's spinner and the terminal's go on as one, and "Still
 * connecting…" comes 6 s after the first copy showed. It starts afresh once
 * no copy is left, unless another took over in the same commit, as the
 * terminal takes over from the loading frame.
 */
let since: number | null = null;
let shown = 0;

/** A copy shows: the time its animations start from. */
export function joinStartingClock(): number {
  shown += 1;
  since ??= performance.now();
  return since;
}

/** A copy went. */
export function leaveStartingClock() {
  shown -= 1;
  setTimeout(() => {
    if (shown === 0) since = null;
  });
}

/** The next copy begins its animations afresh: a new start began. */
export function restartStartingClock() {
  since = null;
}
