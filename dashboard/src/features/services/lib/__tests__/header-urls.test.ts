import { describe, expect, it } from "vitest";
import { headerUrls } from "../header-urls";

const URL = "https://app.onbex.co";

// Render's resource header rule (page-templates-*.js, w4/827).
describe("headerUrls", () => {
  it.each([
    ["not read yet", undefined],
    ["empty", []],
    ["one domain", ["app.onbex.co"]],
    ["one domain other than the URL's", ["example.com"]],
  ])("is the service URL alone when the domains are %s", (_, domains) => {
    expect(headerUrls(URL, domains)).toEqual([{ href: URL, title: URL }]);
  });

  it("lists the domains as given when the others name one site", () => {
    expect(
      headerUrls(URL, ["app.onbex.co", "example.com", "www.example.com"]),
    ).toEqual([
      { href: "https://app.onbex.co", title: "app.onbex.co" },
      { href: "https://example.com", title: "example.com" },
      { href: "https://www.example.com", title: "www.example.com" },
    ]);
  });

  it("keeps the given order, platform domain included, wherever it is", () => {
    expect(headerUrls(URL, ["example.com", "app.onbex.co"])).toEqual([
      { href: "https://example.com", title: "example.com" },
      { href: "https://app.onbex.co", title: "app.onbex.co" },
    ]);
  });

  it("leads with the URL, then the other domains, when they name two sites", () => {
    expect(
      headerUrls(URL, ["app.onbex.co", "example.com", "example.org"]),
    ).toEqual([
      { href: URL, title: URL },
      { href: "https://example.com", title: "example.com" },
      { href: "https://example.org", title: "example.org" },
    ]);
  });

  it("matches the URL's host without its scheme or port", () => {
    expect(
      headerUrls("http://app.onbex.co:8443", [
        "app.onbex.co",
        "example.com",
        "example.org",
      ]).map(({ title }) => title),
    ).toEqual(["http://app.onbex.co:8443", "example.com", "example.org"]);
  });

  it("keeps a domain's own scheme in its href", () => {
    expect(headerUrls(URL, ["app.onbex.co", "http://example.com"])[1]).toEqual({
      href: "http://example.com",
      title: "http://example.com",
    });
  });
});
