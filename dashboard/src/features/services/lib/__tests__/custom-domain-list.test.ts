import { describe, expect, it } from "vitest";
import type { CustomDomainView } from "@/features/services/types";
import {
  DEFAULT_DOMAIN_SORT,
  dnsDetailsPair,
  domainSortName,
  searchDomains,
  sortDomains,
} from "../custom-domain-list";

const domain = (
  name: string,
  over: Partial<CustomDomainView> = {},
): CustomDomainView => ({
  name,
  domainType: "subdomain",
  dnsVerified: false,
  verificationReason: null,
  certificateVerified: false,
  redirectForName: null,
  certificateReason: null,
  dnsRecord: null,
  ...over,
});

const names = (domains: readonly CustomDomainView[]) =>
  domains.map((d) => d.name);

describe("searchDomains", () => {
  const all = [domain("shop.example.com"), domain("api.example.org")];

  it("keeps the names holding the search, in any case", () => {
    expect(names(searchDomains(all, " EXAMPLE.COM "))).toEqual([
      "shop.example.com",
    ]);
  });

  it("keeps every domain for an empty search", () => {
    expect(searchDomains(all, "  ")).toBe(all);
  });

  it("keeps none for a search no name holds", () => {
    expect(searchDomains(all, "blog")).toEqual([]);
  });
});

describe("domainSortName", () => {
  it.each([
    ["www.example.com", "example.com"],
    ["WWW.example.com", "example.com"],
    ["example.com", "example.com"],
    ["api.www.example.com", "api.www.example.com"],
    ["wwwexample.com", "wwwexample.com"],
  ])("sorts %j as %j", (name, key) => {
    expect(domainSortName(name)).toBe(key);
  });
});

describe("sortDomains", () => {
  it("sorts by name without a leading www., ties in name order either way", () => {
    const list = [
      domain("www.b.com", { redirectForName: "b.com" }),
      domain("c.com"),
      domain("b.com"),
      domain("a10.com"),
      domain("a9.com"),
    ];
    expect(names(sortDomains(list, DEFAULT_DOMAIN_SORT, new Set()))).toEqual([
      "a9.com",
      "a10.com",
      "b.com",
      "www.b.com",
      "c.com",
    ]);
    expect(
      names(
        sortDomains(list, { key: "name", direction: "descending" }, new Set()),
      ),
    ).toEqual(["c.com", "b.com", "www.b.com", "a10.com", "a9.com"]);
  });

  it("sorts by Render's verified values, a check run on the page included", () => {
    const list = [
      domain("verified.com", { dnsVerified: true }),
      domain("waiting.com"),
      domain("checked.com"),
    ];
    expect(
      names(
        sortDomains(
          list,
          { key: "verified", direction: "ascending" },
          new Set(["checked.com"]),
        ),
      ),
    ).toEqual(["checked.com", "waiting.com", "verified.com"]);
  });

  it("sorts by Render's certificate values", () => {
    const list = [
      domain("waiting.com"),
      domain("issued.com", { dnsVerified: true, certificateVerified: true }),
      domain("pending.com", { dnsVerified: true }),
      domain("error.com", {
        dnsVerified: true,
        certificateReason: "Failed to finalize Order",
      }),
    ];
    expect(
      names(
        sortDomains(
          list,
          { key: "certificate", direction: "ascending" },
          new Set(),
        ),
      ),
    ).toEqual(["error.com", "issued.com", "pending.com", "waiting.com"]);
  });

  it("leaves its input alone", () => {
    const list = [domain("b.com"), domain("a.com")];
    sortDomains(list, DEFAULT_DOMAIN_SORT, new Set());
    expect(names(list)).toEqual(["b.com", "a.com"]);
  });
});

// Render's `root` and `apexOnly` kinds (w4/m989).
describe("dnsDetailsPair", () => {
  const apex = (name: string, redirectForName: string | null = null) =>
    domain(name, { domainType: "apex", redirectForName });

  it("pairs an apex with the www name redirecting to it, www first", () => {
    const root = apex("example.com");
    const www = domain("www.example.com", { redirectForName: "example.com" });
    const list = [root, www];
    expect(names(dnsDetailsPair(root, list)!)).toEqual([
      "www.example.com",
      "example.com",
    ]);
    expect(names(dnsDetailsPair(www, list)!)).toEqual([
      "www.example.com",
      "example.com",
    ]);
  });

  it("lists a www-canonical pair from the www name, and the redirecting apex alone", () => {
    const root = apex("example.com", "www.example.com");
    const www = domain("www.example.com");
    const list = [root, www];
    expect(names(dnsDetailsPair(www, list)!)).toEqual([
      "www.example.com",
      "example.com",
    ]);
    expect(dnsDetailsPair(root, list)).toBeNull();
  });

  it("pairs nothing else", () => {
    const root = apex("example.com");
    const list = [
      root,
      domain("api.example.com"),
      domain("www.api.example.com"),
      domain("www.other.com"),
    ];
    for (const d of list) {
      expect(dnsDetailsPair(d, list)).toBeNull();
    }
  });
});
