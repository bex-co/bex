/**
 * Whether `typed` is `phrase` as Render's SudoCommand checks it (w1/m792):
 * case, surrounding spaces and repeated spaces aside.
 */
export function sudoCommandMatches(typed: string, phrase: string): boolean {
  const normalize = (s: string) => s.trim().replace(/\s+/g, " ").toLowerCase();
  return normalize(typed) === normalize(phrase);
}
