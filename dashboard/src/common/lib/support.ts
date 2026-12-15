/** Where a customer writes to bex's support, as Render's dashboard links its
 *  own on every "contact support" line (w2/m1124). Plan pages' Enterprise
 *  "Get in touch" is a sales contact and stays `hello@bex.co`. */
export const SUPPORT_CONTACT_URL = "mailto:support@bex.co";

/** A `mailto:` to bex's support, with an encoded subject and body when given.
 *  `encodeURIComponent` writes a space as %20 and a newline as %0A, which
 *  every mail client reads (URLSearchParams would write `+`, which some show
 *  literally). */
export function supportMailto(fields?: {
  subject?: string;
  body?: string;
}): string {
  const query = [
    ["subject", fields?.subject],
    ["body", fields?.body],
  ]
    .filter((pair): pair is [string, string] => Boolean(pair[1]))
    .map(([name, value]) => `${name}=${encodeURIComponent(value)}`)
    .join("&");
  return query ? `${SUPPORT_CONTACT_URL}?${query}` : SUPPORT_CONTACT_URL;
}
