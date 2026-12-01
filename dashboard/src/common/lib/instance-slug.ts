/**
 * An instance's slug: what every surface that names one instance shows (a log
 * row's tag, the metrics instance menu and selector, the Shell picker), and
 * what the SSH gateway takes as `ssh srv-…-<slug>@…` (w4/m733). Render's docs
 * (render.com/docs/ssh § Connecting to a specific instance) give a 5-character
 * slug, "visible in your service's logs and application metrics".
 *
 * Public instance ids are `<service-id>-<20-character base32-hex suffix>`, and
 * the slug is the suffix's first 5 characters. A suffix that is already 5
 * characters is its own slug. Anything else is not a public instance id, so it
 * shows whole: the slug would name nothing.
 */
export function instanceSlug(instance: string): string {
  const suffix = instance.split("-").at(-1) ?? instance;
  if (CANONICAL_SUFFIX.test(suffix)) {
    return suffix.slice(0, SLUG_LENGTH);
  }
  return suffix.length === SLUG_LENGTH ? suffix : instance;
}

/**
 * The instance as Render writes its id, `<service-id>-<slug>`: the form the
 * metrics Instances selector lists and `ssh` takes as its user. An id that is
 * not a public instance id stays as it is.
 */
export function instanceSlugId(instance: string): string {
  const cut = instance.lastIndexOf("-");
  const suffix = instance.slice(cut + 1);
  if (cut < 0 || !CANONICAL_SUFFIX.test(suffix)) {
    return instance;
  }
  return `${instance.slice(0, cut)}-${suffix.slice(0, SLUG_LENGTH)}`;
}

const SLUG_LENGTH = 5;
const CANONICAL_SUFFIX = /^[0-9a-v]{20}$/;
