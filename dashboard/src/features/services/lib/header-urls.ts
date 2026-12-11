/** One link in a service header's URL line. */
export interface HeaderUrl {
  href: string;
  title: string;
}

/**
 * The links a service header shows for its public URL, by Render's rule (its
 * resource header in `page-templates-*.js`, read 2026-12-10; w4/827). With
 * one verified domain or none, the service's URL alone. With more, each
 * domain as `verifiedDomains` lists them, or the URL followed by the other
 * domains when those name more than one site once a leading `www.` is
 * ignored. A domain links over `https://`. The header shows the first link
 * and lists the rest under "Show more URLs".
 */
export function headerUrls(
  url: string,
  verifiedDomains: readonly string[] | undefined,
): HeaderUrl[] {
  if (!verifiedDomains || verifiedDomains.length <= 1) {
    return [{ href: url, title: url }];
  }
  const host = url.replace(/^https?:\/\//, "").replace(/:\d+$/, "");
  const others = verifiedDomains.filter((domain) => domain !== host);
  const sites = new Set(others.map((domain) => domain.replace(/^www\./, "")));
  const listed = sites.size > 1 ? [url, ...others] : verifiedDomains;
  return listed.map((title) => ({ href: withScheme(title), title }));
}

function withScheme(domain: string): string {
  return domain.startsWith("http://") || domain.startsWith("https://")
    ? domain
    : `https://${domain}`;
}
