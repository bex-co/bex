import type { CustomDomainView } from "@/features/services/types";

/**
 * The address of a service's platform subdomain, or null when it is not known.
 *
 * A service's `url` is the address that serves: a verified custom domain, or
 * empty, once the platform subdomain is off (w3-routine/271). A custom domain's
 * DNS record always targets the platform host, so that names it in either
 * state; `url` stands in only while the subdomain is on.
 */
export function platformUrl({
  url,
  renderSubdomainPolicy,
  domains = [],
}: {
  url?: string | null;
  renderSubdomainPolicy?: string | null;
  domains?: Pick<CustomDomainView, "dnsRecord">[];
}): string | null {
  const host = domains.find((d) => d.dnsRecord?.value)?.dnsRecord?.value;
  if (host) return `https://${host}`;
  return renderSubdomainPolicy === "disabled" ? null : url || null;
}
