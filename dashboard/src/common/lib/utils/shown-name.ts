// Something to see: not white space, a separator, a control character or a
// zero-width one.
const VISIBLE_RE = /[^\s\p{Z}\p{Cc}\p{Cf}]/u;

/**
 * What a list, a link or a heading shows for a service's, a Postgres's or a
 * Key Value's name. Render keeps any name as typed, one of spaces included
 * (w6/465), and nothing of that one shows, so its id stands in: there is
 * always something to read and to click. Text sent to bex-api or typed back to
 * confirm uses the name itself.
 */
export function shownName(
  name: string | null | undefined,
  id: string | null | undefined,
): string {
  return name && VISIBLE_RE.test(name) ? name : id || name || "";
}

/** {@link shownName} where there is no id beside the name, as in a Blueprint's
 *  plan or a rename's old name: a name that shows nothing is quoted. */
export function quotedName(name: string): string {
  return shownName(name, `"${name}"`);
}
