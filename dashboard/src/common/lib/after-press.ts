/**
 * Runs `then` once the click or the key that is under way is over. A line that
 * appears as a field loses the focus would otherwise move the page between the
 * mouse going down and coming up, and the click would miss (w3-routine/380).
 */
export function afterPress(then: () => void) {
  const over = new AbortController();
  for (const end of ["click", "keyup"]) {
    window.addEventListener(
      end,
      () => {
        over.abort();
        then();
      },
      { capture: true, signal: over.signal },
    );
  }
}
