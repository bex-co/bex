import { describe, expect, it } from "vitest";
import {
  MAX_STATIC_HEADERS,
  MAX_STATIC_ROUTES,
  RESERVED_STATIC_HEADERS,
  headerErrors,
  humanizeRuleError,
  routeErrors,
  unpairedWildcard,
} from "../static-rule-validation";

// w4/145: the rules bex-api enforces, checked in the row before Save.
describe("static-site rule validation", () => {
  it("accepts a redirect or a rewrite to a fixed external host (w8/184)", () => {
    expect(
      routeErrors({
        type: "redirect",
        source: "/old",
        destination: "https://example.org/landing",
      }),
    ).toEqual({});
    expect(
      routeErrors({
        type: "rewrite",
        source: "/old",
        destination: "https://example.org/landing",
      }),
    ).toEqual({});
    for (const destination of [
      "https://user@example.org/x",
      "https://*.example.org/x",
      "https:///x",
      "https://../target",
      "https://-/x",
      "https://a..b/x",
      "https://.example.com/x",
      "https://-example.com/x",
      "https://example-.com/x",
      "http://127.1/health",
      "http://0177.0.0.1/",
      "http://0x7f.0.0.1/",
      "http://127.0x1/",
      "http://2130706433/",
      "https://[fe80::1%25eth0]/x",
      "https://example.com:99999/x",
    ]) {
      expect(
        routeErrors({ type: "redirect", source: "/old", destination }),
      ).toEqual({ destination: "services.staticRuleExternalHost" });
    }
    for (const destination of [
      "https://203.0.114.7/x",
      "https://[2606:4700::1111]/x",
      "https://[2606:4700::1111]:8443/x",
    ]) {
      expect(
        routeErrors({ type: "redirect", source: "/old", destination }),
      ).toEqual({});
    }
  });

  it("marks a redirect destination that is not a site path", () => {
    expect(
      routeErrors({
        type: "redirect",
        source: "/old",
        destination: "//evil.test",
      }),
    ).toEqual({ destination: "services.staticRuleLocalPath" });
  });

  // w33/007: Render's own redwoodjs template ships this placeholder, so a
  // destination need not start with /. Another scheme stays refused.
  it("accepts a destination with no leading / and refuses another scheme", () => {
    for (const destination of [
      "replace_with_api_url/*",
      "index.html",
      " docs/:splat ",
      "v1/items:",
      "people?q=a:b",
    ]) {
      expect(
        routeErrors({ type: "rewrite", source: "/docs/*", destination }),
      ).toEqual({});
    }
    for (const destination of [
      "javascript:alert(1)",
      "mailto:ops@example.com",
      "ftp://host.example/x",
      "http:/host.example/x",
      "replace_with_api_url:8080/*",
      ":splat",
    ]) {
      expect(
        routeErrors({ type: "redirect", source: "/old/*", destination }),
      ).toEqual({ destination: "services.staticRuleDestinationPathOrUrl" });
    }
    for (const destination of ["%2F%2Fevil.test/x", "api\\x", "api%zz"]) {
      expect(
        routeErrors({ type: "redirect", source: "/old", destination }),
      ).toEqual({ destination: "services.staticRuleLocalPath" });
    }
  });

  it("accepts paths the server would accept after trimming", () => {
    expect(
      routeErrors({
        type: "rewrite",
        source: " /qa/* ",
        destination: " /:splat ",
      }),
    ).toEqual({});
    expect(
      headerErrors({ path: "/*", name: "X-Frame-Options", value: "" }),
    ).toEqual({});
  });

  it("requires every path and a header name", () => {
    expect(
      routeErrors({ type: "rewrite", source: "", destination: "" }),
    ).toEqual({
      source: "services.staticRuleRequired",
      destination: "services.staticRuleRequired",
    });
    expect(headerErrors({ path: "app/*", name: " ", value: "x" })).toEqual({
      path: "services.staticRulePathSlash",
      name: "services.staticRuleRequired",
    });
  });

  // w4/402: the row-local header rules bex-api also enforces, checked in the
  // row. The reserved list mirrors lego/types/v1alpha1/static_headers.go.
  it("pins the reserved header list against the Go list", () => {
    expect([...RESERVED_STATIC_HEADERS]).toEqual([
      "Content-Length",
      "Transfer-Encoding",
      "Connection",
      "Keep-Alive",
      "Upgrade",
      "Te",
      "Trailer",
      "Proxy-Connection",
    ]);
  });

  it.each(["Content-Length", "content-length", "TRANSFER-ENCODING"])(
    "marks the reserved header name %s in its row",
    (name) => {
      expect(headerErrors({ path: "/*", name, value: "5" })).toEqual({
        name: "services.staticRuleHeaderNameReserved",
      });
    },
  );

  it("marks a malformed header name and a control character in the value", () => {
    expect(headerErrors({ path: "/*", name: "Bad Name", value: "x" })).toEqual({
      name: "services.staticRuleHeaderNameInvalid",
    });
    expect(headerErrors({ path: "/*", name: "X-Test", value: "a\nb" })).toEqual(
      { value: "services.staticRuleHeaderValueInvalid" },
    );
    expect(headerErrors({ path: "/*", name: "X-Test", value: "a\tb" })).toEqual(
      {},
    );
    expect(
      headerErrors({ path: "/*", name: "X-Test", value: "a\u007fb" }),
    ).toEqual({ value: "services.staticRuleHeaderValueInvalid" });
  });

  it("accepts a header value in any script, as bex-api's byte-wise check does", () => {
    // httpguts.ValidHeaderFieldValue reads UTF-8 bytes: every byte at or
    // above 0x80 is obs-text, so codepoints past U+00FF (中文, €, emoji)
    // are valid values the server accepts and serves.
    for (const value of ["é", "ÿ", "Ā", "€", "中文标题", "🚀 launch"]) {
      expect(headerErrors({ path: "/*", name: "X-Test", value })).toEqual({});
    }
  });

  it("marks Set-Cookie with a Domain (including whitespace before =), and accepts host-only cookies", () => {
    for (const value of [
      "a=b; Domain=onbex.co",
      "qa=1; Domain = onbex.co",
      "qa=1; Domain\t=onbex.co",
      "qa=1; Domain\t= onbex.co",
      "qa=1; domain = .onbex.co",
      "qa=1; Path=/; Domain = onbex.co",
    ]) {
      expect(
        headerErrors({
          path: "/*",
          name: "Set-Cookie",
          value,
        }),
      ).toEqual({ value: "services.staticRuleCookieDomain" });
    }
    for (const value of [
      "a=b; Path=/",
      "a=1; Path=/; HttpOnly; SameSite=Lax",
      "domain=1; Path=/",
      "domain = 1",
      "a=1; Path=/domain=onbex.co",
      "a=1; X-Domain = onbex.co",
    ]) {
      expect(headerErrors({ path: "/*", name: "Set-Cookie", value })).toEqual(
        {},
      );
    }
  });

  it("marks over-long path, name and value", () => {
    expect(
      headerErrors({
        path: `/${"a".repeat(2048)}`,
        name: "X-Test",
        value: "x",
      }),
    ).toEqual({ path: "services.staticRulePathTooLong" });
    expect(
      headerErrors({ path: "/*", name: "X".repeat(257), value: "x" }),
    ).toEqual({ name: "services.staticRuleHeaderNameTooLong" });
    expect(
      headerErrors({ path: "/*", name: "X-Test", value: "x".repeat(4097) }),
    ).toEqual({ value: "services.staticRuleHeaderValueTooLong" });
  });

  it("names the server's zero-based wire index as the one-based row", () => {
    const row = (n: number) => `Row ${n}:`;
    expect(
      humanizeRuleError(
        "Routes[1].destination must be a path starting with /",
        row,
      ),
    ).toBe("Row 2: destination must be a path starting with /");
    expect(humanizeRuleError("headers[0].name is required", row)).toBe(
      "Row 1: name is required",
    );
    expect(
      humanizeRuleError(
        "Routes[5].destination references :nobody, which the rule's source does not declare",
        row,
      ),
    ).toBe(
      "Row 6: destination references :nobody, which the rule's source does not declare",
    );
    expect(humanizeRuleError("Could not save routes. Try again.", row)).toBe(
      "Could not save routes. Try again.",
    );
  });
});

it.each([
  "/bad%",
  "/ok?x=%zz",
  "/ok#bad%2",
  "/%2fhost",
  "/%5chost",
  "/nested/%5cfile",
  "/%00file",
  "/%1ffile",
  "/%7ffile",
  "/bad\tfile",
])("refuses unsafe or malformed destination %s", (destination) => {
  expect(routeErrors({ type: "rewrite", source: "/old", destination })).toEqual(
    { destination: "services.staticRuleLocalPath" },
  );
});

it.each([
  "/%72ender.yaml?from=rule#section",
  "/files/:splat?q=:splat#/*",
  "/files/*",
  "/a%252fb",
  "/ok?x=%00#%1f",
  "/nested/../file",
])("preserves valid configured destination %s", (destination) => {
  expect(
    routeErrors({ type: "rewrite", source: "/old/*", destination }),
  ).toEqual({});
});

// w21/043: the rules bex-api applies to a route's length and `:name`
// placeholders, checked in the row.
describe("static-site route length and placeholders (w21/043)", () => {
  const rule = (source: string, destination: string) =>
    routeErrors({ type: "redirect", source, destination });

  it("counts a rule path in UTF-8 bytes, as the server does", () => {
    // 2048 bytes saves; one more does not.
    expect(rule(`/${"a".repeat(2047)}`, "/index.html")).toEqual({});
    expect(rule(`/${"a".repeat(2048)}`, "/index.html")).toEqual({
      source: "services.staticRulePathTooLong",
    });
    expect(rule("/ok", `/${"b".repeat(2047)}`)).toEqual({});
    expect(rule("/ok", `/${"b".repeat(2048)}`)).toEqual({
      destination: "services.staticRulePathTooLong",
    });
    // 700 Chinese characters are 2100 bytes: 701 characters, over the budget.
    const chinese = `/${"中".repeat(700)}`;
    expect(chinese.length).toBe(701);
    expect(rule(chinese, "/index.html")).toEqual({
      source: "services.staticRulePathTooLong",
    });
    expect(headerErrors({ path: chinese, name: "X-Long", value: "1" })).toEqual(
      { path: "services.staticRulePathTooLong" },
    );
    // 682 Chinese characters are 2046 bytes plus the slash: 2047 bytes, fine.
    expect(
      headerErrors({
        path: `/${"中".repeat(682)}`,
        name: "X-Long",
        value: "1",
      }),
    ).toEqual({});
  });

  it("counts the length of an external destination too", () => {
    expect(rule("/ok", `https://example.org/${"c".repeat(2048)}`)).toEqual({
      destination: "services.staticRulePathTooLong",
    });
  });

  it("counts a header value in bytes, as the server does", () => {
    // U+00E9 is allowed in a value and is two bytes: 2049 of them are 4098.
    expect(
      headerErrors({ path: "/*", name: "X-Test", value: "é".repeat(2048) }),
    ).toEqual({});
    expect(
      headerErrors({ path: "/*", name: "X-Test", value: "é".repeat(2049) }),
    ).toEqual({ value: "services.staticRuleHeaderValueTooLong" });
  });

  it("marks a source that declares the same :name twice", () => {
    expect(rule("/a/:x/:x", "/b/:x")).toEqual({
      source: "services.staticRuleSourceRepeatsPlaceholder",
    });
    expect(rule("/a/:x/:y", "/b/:x/:y")).toEqual({});
  });

  it("marks a destination :name the source does not declare", () => {
    expect(rule("/blog/:slug", "/posts/:slg")).toEqual({
      destination: "services.staticRuleUndeclaredPlaceholder",
    });
    expect(rule("/blog/:slug", "/posts/:slug")).toEqual({});
    // :splat is always available, and a destination with no placeholder is fine.
    expect(rule("/files/*", "/dl/:splat")).toEqual({});
    expect(rule("/old", "/new")).toEqual({});
  });

  it("reads a placeholder anywhere in the destination path, not its query", () => {
    expect(rule("/blog/:slug", "/posts/x-:slg")).toEqual({
      destination: "services.staticRuleUndeclaredPlaceholder",
    });
    // A query or fragment is data, not a path selector.
    expect(rule("/blog/:slug", "/posts?q=:nobody#:also")).toEqual({});
    // Not a placeholder: a lone colon and a leading digit.
    expect(rule("/blog/:slug", "/v1/items:")).toEqual({});
    expect(rule("/blog/:slug", "/a/:1x")).toEqual({});
    // The percent-decoded path is what the server reads.
    expect(rule("/blog/:slug", "/posts/%3Aslg")).toEqual({
      destination: "services.staticRuleUndeclaredPlaceholder",
    });
  });

  it("applies the placeholder rule to an external destination's path", () => {
    expect(rule("/blog/:slug", "https://example.org/p/:slug")).toEqual({});
    expect(rule("/blog/:slug", "https://example.org/p/:slg")).toEqual({
      destination: "services.staticRuleUndeclaredPlaceholder",
    });
    // The host's port colon is not a placeholder.
    expect(rule("/old", "https://example.org:8443/x")).toEqual({});
  });
});

// w33/m1112: 100-rule caps and ADR103 #4 canonical non-public external-rewrite
// host checks (strictly scoped to type === "rewrite" so redirects to local dev
// hosts remain allowed).
describe("a destination's final * needs one ending the source (w3-routine/317)", () => {
  it.each([
    ["/plain", "/target/*", true],
    ["/plain", "https://example.org/*", true],
    // Render reads only the last character of each side.
    ["/*/feed", "/rss/*", true],
    [" /old/* ", " /new/* ", false],
    ["/old-*", "/new-*", false],
    ["/*", "/*/index.html", false],
    ["/plain", "/a/*/b", false],
    ["/plain", "/target", false],
  ])("%s to %s: %s", (source, destination, unpaired) => {
    expect(unpairedWildcard({ type: "redirect", source, destination })).toBe(
      unpaired,
    );
    // bex-api accepts every one of these, so it is no `routeErrors` finding.
    expect(routeErrors({ type: "redirect", source, destination })).toEqual({});
  });
});

describe("static-site rule caps and external rewrite host validation (w33/m1112)", () => {
  it("exports the server's 100-rule caps", () => {
    expect(MAX_STATIC_ROUTES).toBe(100);
    expect(MAX_STATIC_HEADERS).toBe(100);
  });

  it.each([
    "http://127.0.0.1/api",
    "http://127.255.255.254:8080/api",
    "http://localhost:8080/api",
    "http://bex-api:8080/api",
    "http://10.0.0.5/api",
    "http://172.16.0.1/api",
    "http://172.31.255.255/api",
    "http://192.168.1.1/api",
    "http://169.254.169.254/latest",
    "http://0.0.0.0/api",
    "http://0.1.2.3/api",
    "http://100.64.0.1/api",
    "http://100.127.255.254/api",
    "http://192.0.0.1/api",
    "http://192.0.2.1/api",
    "http://192.88.99.1/api",
    "http://198.18.0.1/api",
    "http://198.51.100.1/api",
    "http://203.0.113.1/api",
    "http://224.0.0.1/api",
    "http://240.0.0.1/api",
    "http://255.255.255.255/api",
    "http://[::1]/api",
    "http://[::1]:8080/api",
    "http://[::]/api",
    "http://[fc00::1]/api",
    "http://[fd12:3456:789a::1]/api",
    "http://[fe80::1]/api",
    "http://[FE80::1%eth0]/api",
    "http://[ff02::1]/api",
    "http://[::ffff:127.0.0.1]/api",
    "http://[::ffff:10.0.0.1]/api",
    "http://[::ffff:7f00:1]/api",
    "http://[64:ff9b::10.0.0.1]/api",
    "http://[100::1]/api",
    "http://[2001::1]/api",
    "http://[2001:db8::1]/api",
    "http://[2002:7f00:1::1]/api",
    "http://[::10.0.0.1]/api",
    "http://[::ffff:0:10.0.0.1]/api",
    "http://[64:ff9b:1::10.0.0.1]/api",
    "http://[2001:2::1]/api",
    "http://[3fff::1]/api",
    "http://[5f00::1]/api",
    "http://[fec0::1]/api",
    "https://svc.cluster.local/api",
    "https://app.internal/api",
    "https://printer.LOCAL/api",
    "https://sub.localhost/api",
    "https://db.svc/api",
    "https://nas.lan/api",
    "https://router.home.arpa/api",
  ])(
    "rejects rewrite destination targeting non-public host %s",
    (destination) => {
      expect(
        routeErrors({ type: "rewrite", source: "/api/*", destination }),
      ).toEqual({ destination: "services.staticRuleRewritePublicHost" });
    },
  );

  it.each([
    "https://api.example.com/v1",
    "http://93.184.216.34/api",
    "http://1.1.1.1/api",
    "http://172.15.255.255/api",
    "http://172.32.0.1/api",
    "http://100.63.255.255/api",
    "http://100.128.0.1/api",
    "https://my-internal.example.com/api",
    "https://local.example.org/api",
    "https://[2606:4700::1111]:8443/api",
    "http://192.88.100.1/api",
    "http://[64:ff9b:2::1]/api",
    "http://[2001:2:1::1]/api",
    "http://[3fff:1000::1]/api",
    "http://[5f01::1]/api",
  ])("accepts rewrite destination targeting public host %s", (destination) => {
    expect(
      routeErrors({ type: "rewrite", source: "/api/*", destination }),
    ).toEqual({});
  });

  it.each([
    "http://localhost:3000/callback",
    "http://127.0.0.1:8080/auth",
    "http://10.0.0.5/path",
    "https://app.internal/docs",
  ])("still permits redirect destination %s", (destination) => {
    expect(
      routeErrors({ type: "redirect", source: "/cb", destination }),
    ).toEqual({});
  });

  it.each([
    "https://user@127.0.0.1/api",
    "https://*.local/api",
    "http://user@[::1]/api",
    "http://[::1]/bad\\path",
    "http://[not-ipv6]/api",
    // The server refuses a trailing root dot before it judges the host.
    "http://LOCALHOST./api",
    "https://API.INTERNAL./v1",
  ])(
    "keeps generic external-host syntax error for malformed rewrite URL %s",
    (destination) => {
      expect(
        routeErrors({ type: "rewrite", source: "/api/*", destination }),
      ).toEqual({ destination: "services.staticRuleExternalHost" });
    },
  );
});
