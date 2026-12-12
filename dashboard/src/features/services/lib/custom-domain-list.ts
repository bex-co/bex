import type { CustomDomainView } from "@/features/services/types";
import {
  compareText,
  type SortState,
} from "@/features/projects/lib/resource-sort";
import {
  domainCertificateStatus,
  domainDnsStatus,
} from "@/features/services/lib/custom-domain-status";

// A service's custom-domain list as Render's dashboard bundle has it
// (`index-DPzq91A4.js`, read signed out 2026-12-09; w4/m989): "Search domains"
// over the names, then Name, Verified Status and Certificate Status sortable,
// Name ascending first. GraphQL `customDomains` returns every domain of the
// service (at most 100), so this runs on the client, as Render's does.

export type DomainSortKey = "name" | "verified" | "certificate";

export const DEFAULT_DOMAIN_SORT: SortState<DomainSortKey> = {
  key: "name",
  direction: "ascending",
};

/** The domains whose name holds the search, any case; all of them for an
 *  empty one. */
export function searchDomains(
  domains: readonly CustomDomainView[],
  query: string,
): readonly CustomDomainView[] {
  const needle = query.trim().toLowerCase();
  if (!needle) return domains;
  return domains.filter((domain) => domain.name.toLowerCase().includes(needle));
}

/** Render's Name sort value: the name without a leading `www.`, so the two
 *  halves of a pair sit together. */
export function domainSortName(name: string): string {
  return name.replace(/^www\./i, "");
}

/**
 * The domains in the order the sort asks. A status column sorts by Render's
 * own values for it (`verified`, `error`, `pending`; `issued`, `error`,
 * `pending`, `waiting`) as text, as Render's table does. Ties keep name
 * order whatever the direction (Render's stable sort over its name-sorted
 * list), so `example.com` stays above `www.example.com`.
 */
export function sortDomains(
  domains: readonly CustomDomainView[],
  sort: SortState<DomainSortKey>,
  verifyAttempted: ReadonlySet<string>,
): CustomDomainView[] {
  const value = (domain: CustomDomainView): string => {
    switch (sort.key) {
      case "name":
        return domainSortName(domain.name);
      case "verified":
        return domainDnsStatus(domain, verifyAttempted.has(domain.name));
      case "certificate":
        return domainCertificateStatus(domain);
    }
  };
  return [...domains].sort((a, b) => {
    const diff = compareText(value(a), value(b));
    if (diff !== 0) return sort.direction === "ascending" ? diff : -diff;
    return compareText(a.name, b.name);
  });
}

/**
 * The www/apex pair whose two records Render's DNS details list together for
 * `domain`, `www.` first, or null for one record: Render's `root` kind, which
 * is a `www.` name directly under its apex, or an apex whose `www.` name
 * redirects to it. The redirecting apex of a `www`-canonical pair is Render's
 * `apexOnly`, its own record alone.
 */
export function dnsDetailsPair(
  domain: CustomDomainView,
  domains: readonly CustomDomainView[],
): [CustomDomainView, CustomDomainView] | null {
  const apex = domains.find(
    (d) => d.domainType === "apex" && `www.${d.name}` === domain.name,
  );
  if (apex) return [domain, apex];
  if (domain.domainType !== "apex") return null;
  const www = domains.find(
    (d) => d.name === `www.${domain.name}` && d.redirectForName === domain.name,
  );
  return www ? [www, domain] : null;
}
