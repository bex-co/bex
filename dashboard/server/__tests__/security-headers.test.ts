import { describe, expect, it, vi } from "vitest";

import { ASSETS_DIR } from "../assets-paths";
import assetsMiss from "../middleware/assets-miss";
import {
  buildRouteRules,
  buildSecurityHeaders,
  SECURITY_HEADER_NAMES,
  withScriptNonce,
} from "../security-headers";

const missStatus = (path: string) =>
  assetsMiss({ url: new URL(`https://dashboard.bex.co${path}`) })?.status;

function directive(
  headers: Record<string, string>,
  name: string,
  header = "Content-Security-Policy",
): string {
  const csp = headers[header] ?? "";
  return csp.split("; ").find((d) => d.startsWith(`${name} `)) ?? "";
}

describe("buildSecurityHeaders", () => {
  it("emits exactly the headers the response-header plugin copies", () => {
    vi.stubEnv("NODE_ENV", "production");
    const emitted = Object.keys(
      buildSecurityHeaders(
        "https://auth.bex.co",
        "https://auth.bex.co",
        undefined,
        { apiURL: "https://api.bex.co/graphql" },
      ),
    )
      .map((name) => name.toLowerCase())
      .sort();
    vi.unstubAllEnvs();
    expect(emitted).toEqual([...SECURITY_HEADER_NAMES].sort());
  });

  it("lets images load from the attachments bucket and Gravatar and nowhere new", () => {
    const img = directive(
      buildSecurityHeaders("https://auth.bex.co", "https://auth.bex.co"),
      "img-src",
    );
    expect(img).toBe(
      "img-src 'self' data: https://*.stripe.com https://s3.eu-central-2.wasabisys.com https://en.gravatar.com",
    );
  });

  // w1/m648: an uploaded avatar is served by bex-api and a default one by
  // Gravatar. Each is named by its exact origin: no wildcard, no scheme-wide
  // source, and a path on the API URL never widens to it.
  it("lets avatars load from the API origin and Gravatar, and nothing broader", () => {
    const img = directive(
      buildSecurityHeaders(
        "https://auth.bex.co",
        "https://auth.bex.co",
        undefined,
        {
          apiURL: "https://api.bex.co/graphql",
        },
      ),
      "img-src",
    );
    const sources = img.split(" ").slice(1);
    expect(sources).toContain("https://api.bex.co");
    expect(sources).toContain("https://en.gravatar.com");
    expect(sources).not.toContain("https:");
    expect(sources).not.toContain("*");
    expect(sources.filter((src) => src.includes("gravatar"))).toEqual([
      "https://en.gravatar.com",
    ]);
    expect(img).not.toContain("/graphql");

    // A relative API URL is the page's own origin: 'self' already covers it.
    const relative = directive(
      buildSecurityHeaders(
        "https://auth.bex.co",
        "https://auth.bex.co",
        undefined,
        {
          apiURL: "/graphql",
        },
      ),
      "img-src",
    );
    expect(relative).toBe(
      "img-src 'self' data: https://*.stripe.com https://s3.eu-central-2.wasabisys.com https://en.gravatar.com",
    );
  });

  it("uses an overridden attachments origin, reduced to its origin", () => {
    const img = directive(
      buildSecurityHeaders(
        "https://auth.bex.co",
        "https://auth.bex.co",
        "https://store.example.com/bucket/path",
      ),
      "img-src",
    );
    expect(img).toContain(" https://store.example.com");
    expect(img).not.toContain("wasabisys");
    expect(img).not.toContain("/bucket");
  });

  // A <base> injected into markup would re-root every relative URL on the page
  // (w21/m410 t003); the app uses none, so the policy forbids them.
  it("pins the document's base URL to its own origin", () => {
    const headers = buildSecurityHeaders(
      "https://auth.bex.co",
      "https://auth.bex.co",
    );
    expect(directive(headers, "base-uri")).toBe("base-uri 'self'");
  });

  it("does not widen the other directives", () => {
    const headers = buildSecurityHeaders(
      "https://auth.bex.co",
      "https://auth.bex.co",
    );
    expect(directive(headers, "default-src")).toBe("default-src 'self'");
    expect(directive(headers, "connect-src")).not.toContain("wasabisys");
    expect(directive(headers, "script-src")).not.toContain("wasabisys");
  });

  it("allows Google Analytics origins only when GA is configured", () => {
    const off = buildSecurityHeaders(
      "https://auth.bex.co",
      "https://auth.bex.co",
    );
    expect(directive(off, "script-src")).not.toContain("google");
    expect(directive(off, "img-src")).not.toContain("google");

    const on = buildSecurityHeaders(
      "https://auth.bex.co",
      "https://auth.bex.co",
      undefined,
      { googleAnalytics: true },
    );
    expect(directive(on, "script-src")).toContain(
      " https://*.googletagmanager.com",
    );
    expect(directive(on, "img-src")).toContain(
      " https://*.google-analytics.com https://*.googletagmanager.com",
    );
  });
});

// w4/526: signed-in pages carried no Cache-Control at all.
describe("buildRouteRules", () => {
  const security = buildSecurityHeaders(
    "https://auth.bex.co",
    "https://auth.bex.co",
  );
  const rules = buildRouteRules(security);

  it("keeps pages out of shared caches and revalidated", () => {
    expect(rules["/**"].headers["Cache-Control"]).toBe("private, no-cache");
    expect(rules["/**"].headers["X-Frame-Options"]).toBe("DENY");
  });

  it("caches hashed assets and keeps the association documents' own policy", () => {
    expect(rules[`/${ASSETS_DIR}/**`].headers["Cache-Control"]).toBe(
      "public, max-age=31536000, immutable",
    );
    expect(rules[`/${ASSETS_DIR}/**`].headers["X-Frame-Options"]).toBe("DENY");
    for (const path of [
      "/.well-known/apple-app-site-association",
      "/.well-known/assetlinks.json",
    ]) {
      expect(rules[path].headers["Cache-Control"]).toBe("public, max-age=300");
      expect(rules[path].headers["Content-Type"]).toBe(
        "application/json; charset=utf-8",
      );
      expect(rules[path].headers["X-Content-Type-Options"]).toBe("nosniff");
    }
  });

  // w4/m348: a route rule's headers land on whatever answers the path, so an
  // immutable rule over a path whose miss falls through to the SSR shell
  // caches HTML under a script URL for a year. Each immutable path needs the
  // 404 no-store miss middleware (scripts/check-built-server.mjs checks the
  // build).
  it("puts immutable only on paths whose misses answer 404", () => {
    const immutable = Object.entries(rules)
      .filter(([, rule]) =>
        rule.headers["Cache-Control"]?.includes("immutable"),
      )
      .map(([path]) => path);
    expect(immutable).toEqual([`/${ASSETS_DIR}/**`]);
    for (const path of immutable) {
      expect(missStatus(path.replace("/**", "/missing-Xy12Ab.js"))).toBe(404);
    }
  });

  it("answers the retired asset directory as a miss", () => {
    expect(missStatus("/assets/vendor-react-v-sG7it2.js")).toBe(404);
    expect(rules["/assets/**"]).toBeUndefined();
  });
});

// Production enforces a connect-src that names the origins the app reaches
// (w21/083, after a QA sweep of every flow against the real origins showed no
// refusal); every other environment, and a build that cannot name its API
// origin, keeps the wide list.
describe("the enforced connect-src", () => {
  const build = (
    connect: Parameters<typeof buildSecurityHeaders>[3] = {
      apiURL: "https://api.bex.co/graphql",
    },
    attachmentsOrigin?: string,
  ) =>
    buildSecurityHeaders(
      "https://auth.bex.co",
      "https://auth.bex.co",
      attachmentsOrigin,
      connect,
    );
  const production = <T>(run: () => T): T => {
    vi.stubEnv("NODE_ENV", "production");
    try {
      return run();
    } finally {
      vi.unstubAllEnvs();
    }
  };
  const origins = (headers: Record<string, string>) =>
    directive(headers, "connect-src").split(" ").slice(1).sort();

  it("names the first-party, Stripe and Cloudflare origins in production", () => {
    const headers = production(() =>
      build({
        apiURL: "https://api.bex.co/graphql",
        agentStreamURL: "https://ssh.bex.co/agent",
      }),
    );
    expect(origins(headers)).toEqual(
      [
        "'self'",
        "https://api.bex.co",
        "https://auth.bex.co",
        "https://ssh.bex.co",
        "wss://ssh.bex.co",
        "https://api.stripe.com",
        "https://cloudflareinsights.com",
        "https://api.ipify.org",
      ].sort(),
    );
    // The scheme-wide sources are what narrowing removed.
    expect(directive(headers, "connect-src")).not.toMatch(/ (https|wss):( |$)/);
  });

  // The browser uploads an attachment through bex-api, downloads by navigating
  // to the presigned URL and shows a thumbnail as an image, so the bucket is
  // an img-src origin only, whatever it is called.
  it("keeps the attachments bucket out of connect-src and in img-src", () => {
    const headers = production(() =>
      build(
        { apiURL: "https://api.bex.co/graphql" },
        "https://store.example.com",
      ),
    );
    expect(directive(headers, "connect-src")).not.toContain(
      "store.example.com",
    );
    expect(directive(headers, "connect-src")).not.toContain("wasabisys");
    expect(directive(headers, "img-src")).toContain(
      " https://store.example.com",
    );
  });

  it("changes only connect-src and the avatar img-src origins against the policy production sent before", () => {
    const headers = production(() => build());
    expect(
      headers["Content-Security-Policy"]
        .split("; ")
        .filter((d) => !d.startsWith("connect-src ")),
    ).toEqual([
      "default-src 'self'",
      "script-src 'self' 'unsafe-inline' https://js.stripe.com https://auth.bex.co https://static.cloudflareinsights.com",
      "style-src 'self' 'unsafe-inline'",
      "img-src 'self' data: https://*.stripe.com https://s3.eu-central-2.wasabisys.com https://en.gravatar.com https://api.bex.co",
      "font-src 'self'",
      "frame-src https://js.stripe.com https://hooks.stripe.com",
      "frame-ancestors 'none'",
      "base-uri 'self'",
    ]);
  });

  it("names the Web Shell WebSocket from its override", () => {
    const headers = production(() =>
      build({
        apiURL: "https://api.bex.co/graphql",
        shellWsURL: "wss://shell.example.com/shell",
      }),
    );
    expect(origins(headers)).toContain("wss://shell.example.com");
    expect(origins(headers)).not.toContain("wss://ssh.bex.co");
  });

  it("names GA4's collect origins when GA is configured", () => {
    const on = production(() =>
      build({ apiURL: "https://api.bex.co/graphql", googleAnalytics: true }),
    );
    const onSources = origins(on);
    expect(directive(on, "connect-src")).toContain(
      " https://*.google-analytics.com https://*.analytics.google.com https://*.googletagmanager.com https://www.google.com/g/collect",
    );
    expect(onSources).toContain("https://www.google.com/g/collect");
    expect(onSources).not.toContain("https://www.google.com");
    expect(onSources).not.toContain("https://*.google.com");
    expect(directive(on, "script-src")).not.toContain("www.google.com");
    expect(directive(on, "img-src")).not.toContain("www.google.com");
    expect(
      directive(
        production(() => build()),
        "connect-src",
      ),
    ).not.toContain("google");
  });

  it("keeps the wide list when the build cannot name its API origin", () => {
    for (const connect of [{}, { apiURL: "/graphql" }]) {
      expect(
        directive(
          production(() => build(connect)),
          "connect-src",
        ),
      ).toBe("connect-src 'self' https: wss:");
    }
  });

  it("keeps the wide list, plus localhost, outside production", () => {
    expect(directive(build(), "connect-src")).toBe(
      "connect-src 'self' https: wss: http://localhost:* http://127.0.0.1:* ws://localhost:* ws://127.0.0.1:*",
    );
  });
});

// The strict script policy: a script runs with its document's per-request
// nonce, or when a script that has one added it ('strict-dynamic'). It is
// reported beside the enforced policy until a browser sweep shows no page
// needs anything else.
describe("the strict script policy", () => {
  const STRICT = "Content-Security-Policy-Report-Only";
  const headers = (() => {
    vi.stubEnv("NODE_ENV", "production");
    try {
      return buildSecurityHeaders(
        "https://auth.bex.co",
        "https://auth.bex.co",
        undefined,
        {
          apiURL: "https://api.bex.co/graphql",
          googleAnalytics: true,
        },
      );
    } finally {
      vi.unstubAllEnvs();
    }
  })();
  const sources = (policy: string) =>
    (policy.split("; ").find((d) => d.startsWith("script-src ")) ?? "")
      .split(" ")
      .slice(1);

  it("runs no inline script on its own: no 'unsafe-inline', no hash, 'strict-dynamic'", () => {
    const script = sources(headers[STRICT]);
    expect(script[0]).toBe("'strict-dynamic'");
    expect(script).not.toContain("'unsafe-inline'");
    expect(script).not.toContain("'unsafe-eval'");
    expect(script).not.toContain("'unsafe-hashes'");
    expect(script.filter((s) => /^'(nonce|sha\d+)-/.test(s))).toEqual([]);
    // A browser without 'strict-dynamic' falls back to the enforced host list.
    expect(script.slice(1)).toEqual(
      sources(headers["Content-Security-Policy"]).filter(
        (s) => s !== "'unsafe-inline'",
      ),
    );
  });

  it("refuses plugins and keeps every other directive of the enforced policy", () => {
    const enforced = headers["Content-Security-Policy"].split("; ");
    const strict = headers[STRICT].split("; ");
    expect(strict.filter((d) => !enforced.includes(d))).toEqual([
      expect.stringMatching(/^script-src /),
      "object-src 'none'",
    ]);
    expect(enforced.filter((d) => !strict.includes(d))).toEqual([
      expect.stringMatching(/^script-src /),
    ]);
  });

  it("takes a document's nonce first among its script sources", () => {
    const nonced = withScriptNonce(headers[STRICT], "bm9uY2Vub25jZW5vbmNlbg==");
    expect(sources(nonced)).toEqual([
      "'nonce-bm9uY2Vub25jZW5vbmNlbg=='",
      ...sources(headers[STRICT]),
    ]);
    expect(
      nonced.split("; ").filter((d) => !d.startsWith("script-src ")),
    ).toEqual(
      headers[STRICT].split("; ").filter((d) => !d.startsWith("script-src ")),
    );
  });

  // A nonce in a policy that allows 'unsafe-inline' would switch that off.
  it("leaves a policy without 'strict-dynamic' as it is", () => {
    const enforced = headers["Content-Security-Policy"];
    expect(withScriptNonce(enforced, "bm9uY2Vub25jZW5vbmNlbg==")).toBe(
      enforced,
    );
    expect(
      withScriptNonce(
        "default-src 'self'; style-src 'strict-dynamic'",
        "bm9uY2Vub25jZW5vbmNlbg==",
      ),
    ).toBe("default-src 'self'; style-src 'strict-dynamic'");
  });
});
