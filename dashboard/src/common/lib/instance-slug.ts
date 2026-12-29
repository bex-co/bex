/**
 * An instance's slug: what every surface that names one instance shows (a log
 * row's tag, the metrics instance menu and selector, the Shell picker), and
 * what the SSH gateway takes as `ssh srv-…-<slug>@…` (w4/m733). Render's docs
 * (render.com/docs/ssh § Connecting to a specific instance) give a 5-character
 * slug, "visible in your service's logs and application metrics".
 *
 * Public instance ids are `<service-id>-<suffix>`, and since w4/m736 the
 * suffix is the slug: 5 base32-hex characters, or a few more when two
 * instances of one answer would otherwise share 5 (ids.ServiceInstanceIDs).
 * Such a suffix shows as it is. A 20-character suffix, the id bex issued
 * before and still keeps in old links and stored events, shows its first 5.
 * A 5-character suffix outside that alphabet (a raw pod name's random tail)
 * shows as it is too. Anything else is not a public instance id, so it shows
 * whole: the slug would name nothing.
 */
export function instanceSlug(instance: string): string {
  const suffix = instance.split("-").at(-1) ?? instance;
  if (LEGACY_SUFFIX.test(suffix)) {
    return suffix.slice(0, SLUG_LENGTH);
  }
  if (PUBLIC_SUFFIX.test(suffix) || suffix.length === SLUG_LENGTH) {
    return suffix;
  }
  return instance;
}

/**
 * The instance as Render writes its id, `<service-id>-<slug>`: the form the
 * metrics Instances selector lists and `ssh` takes as its user. A public id
 * already is that form; a 20-character legacy id is cut to its slug. An id
 * that is not a public instance id stays as it is.
 */
export function instanceSlugId(instance: string): string {
  const cut = instance.lastIndexOf("-");
  const suffix = instance.slice(cut + 1);
  if (cut < 0 || !LEGACY_SUFFIX.test(suffix)) {
    return instance;
  }
  return `${instance.slice(0, cut)}-${suffix.slice(0, SLUG_LENGTH)}`;
}

/**
 * The instance id a log search's typed `instance:` value names (w6/353).
 * Render's log reads take only an instance id, `srv-…-<slug>` or
 * `crn-…-<slug>`, and answer the bare slug a line shows with
 * `invalid instance ID`, so a typed slug is sent as the id it names: the one
 * known instance it is the slug of, else the slug on `resource`, the service
 * the explorer reads. Anything else is sent as typed: an id, or a `*` wildcard
 * or a `/regex/`, which the read refuses (w6/362).
 */
export function instanceIdForSlug(
  typed: string,
  { resource, known = [] }: { resource?: string; known?: readonly string[] },
): string {
  if (!BARE_SLUG.test(typed)) return typed;
  const named = known.filter((id) => instanceSlug(id) === typed);
  if (named.length === 1) return named[0];
  return resource ? `${resource}-${typed}` : typed;
}

const SLUG_LENGTH = 5;
// What a typed slug is made of: word characters, and no hyphen.
const BARE_SLUG = /^\w+$/;
// A public suffix: 5 characters, lengthened up to 19 only to tell two
// instances apart.
const PUBLIC_SUFFIX = /^[0-9a-v]{5,19}$/;
// The 20-character suffix bex issued before w4/m736.
const LEGACY_SUFFIX = /^[0-9a-v]{20}$/;
