/** Render's whitespace rule for a phrase: trimmed, each run one space. */
export function collapseSpaces(value: string): string {
  return value.trim().replace(/\s+/g, " ");
}

/** What can be typed of a phrase: a name in it may hold a control or a
 *  zero-width character (w6/465), which no keyboard gives and nothing shows. */
function typeable(value: string): string {
  return collapseSpaces(
    value.replace(/[\p{Cc}\p{Cf}]/gu, (c) => (/\s/.test(c) ? " " : "")),
  );
}

/**
 * Whether `typed` is `phrase` as Render's ConfirmDeleteModal checks it
 * (w1/294): surrounding and repeated spaces aside, case kept, and what cannot
 * be typed left out. Every typed confirmation uses it, except where Render
 * draws its SudoCommand field. A request that carries the phrase sends
 * `phrase`, never what was typed: bex-api compares it exactly.
 */
export function sudoCommandMatches(typed: string, phrase: string): boolean {
  return typeable(typed) === typeable(phrase);
}

/**
 * The same check, case aside too, as Render's SudoCommand field on the
 * organization's Members and Settings pages makes it (w1/m792).
 */
export function sudoCommandMatchesAnyCase(
  typed: string,
  phrase: string,
): boolean {
  return sudoCommandMatches(typed.toLowerCase(), phrase.toLowerCase());
}
