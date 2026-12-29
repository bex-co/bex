// Nothing to see: white space, control characters and zero-width ones, by
// range because Hermes has not always read \p{…}.
const INVISIBLE_RE =
  // eslint-disable-next-line no-control-regex
  /^[\s\u0000-\u001f\u007f-\u009f\u00ad\u061c\u180e\u200b-\u200f\u2028-\u202e\u2060-\u206f\ufeff]*$/;

/**
 * What a screen shows for a service's, a Postgres's or a Key Value's name.
 * Render keeps any name as typed, one of spaces included (w6/465); nothing of
 * that one shows, so its id stands in, as in the dashboard.
 */
export function shownName(
  name: string | null | undefined,
  id: string | null | undefined,
): string {
  return name && !INVISIBLE_RE.test(name) ? name : id || name || "";
}
