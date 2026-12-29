import { describe, expect, it, vi } from "vitest";

import ownResponse from "../middleware/own-response";
import securityHeadersOnEveryResponse from "../plugins/security-headers-on-every-response";
import {
  buildRouteRules,
  buildSecurityHeaders,
  CSP_NONCE_HEADER,
} from "../security-headers";

// The route rules set the security headers on `event.res`, which h3 does not
// merge into a Response a handler returns itself: a redirect, a 401, a 404 left
// the server without CSP or X-Frame-Options (w21/m410 t003). The plugin's Nitro
// "response" hook adds them from the rules the event matched.
const rules = buildRouteRules(
  buildSecurityHeaders("https://auth.bex.co", "https://auth.bex.co"),
)["/**"].headers;

// Nitro's own lookup reads the rules compiled into the build.
vi.mock("nitro/app", () => ({
  getRouteRules: (_method: string, path: string) => ({
    routeRules: path === "/" ? matched : undefined,
  }),
}));

const SECURITY = [
  "x-content-type-options",
  "x-frame-options",
  "content-security-policy",
  "strict-transport-security",
];

// The shape Nitro hands a response hook for a matched `headers` rule, checked
// against the built server: the header map sits under `options`.
type RouteRules = {
  headers?: { name: string; route: string; options: Record<string, string> };
} | null;
const matched: RouteRules = {
  headers: { name: "headers", route: "/**", options: rules },
};

function respond(
  init: ResponseInit & { headers?: Record<string, string> },
  routeRules: RouteRules = matched,
): Response {
  return finish(new Response(null, init), routeRules);
}

function finish(
  res: Response,
  routeRules: RouteRules = matched,
  path = "/anything",
): Response {
  let hook:
    | ((res: Response, event: { url: URL; context: unknown }) => void)
    | undefined;
  securityHeadersOnEveryResponse({
    hooks: {
      hook: (name: string, fn: typeof hook) => {
        if (name === "response") hook = fn;
      },
    },
  } as never);
  if (!hook) throw new Error("the plugin registered no response hook");
  hook(res, {
    url: new URL(path, "https://dashboard.bex.co"),
    context: { routeRules: routeRules ?? undefined },
  });
  return res;
}

describe("the security headers on every response", () => {
  it.each([
    [307, { location: "/auth/login" }],
    [401, {}],
    [403, {}],
    [404, {}],
    [500, {}],
  ])(
    "a %i response gets the route rules' security headers",
    (status, headers) => {
      const res = respond({ status, headers });
      const expected = Object.entries(rules).filter(([name]) =>
        SECURITY.includes(name.toLowerCase()),
      );
      // CSP, X-Frame-Options and X-Content-Type-Options in every environment;
      // Strict-Transport-Security too in production.
      expect(expected.length).toBeGreaterThanOrEqual(3);
      for (const [name, value] of expected) {
        expect(res.headers.get(name), name).toBe(value);
      }
    },
  );

  it("does not overwrite a header the response already carries", () => {
    const res = respond({
      status: 404,
      headers: { "x-frame-options": "SAMEORIGIN" },
    });
    expect(res.headers.get("x-frame-options")).toBe("SAMEORIGIN");
    expect(res.headers.get("content-security-policy")).toContain(
      "default-src 'self'",
    );
  });

  // Not the matched rule's policy, which is for the path's ok answer.
  it.each([302, 303, 307, 401, 403, 404, 500, 503])(
    "a %i response that names no cache policy is never stored",
    (status) => {
      const res = respond({ status, headers: { location: "/auth/login" } });
      expect(res.headers.get("cache-control")).toBe("private, no-store");
    },
  );

  it.each([
    [200, "private, no-cache"],
    [200, "public, max-age=31536000, immutable"],
    [302, "no-store"],
  ])("a %i response keeps its own %s", (status, policy) => {
    const res = respond({ status, headers: { "cache-control": policy } });
    expect(res.headers.get("cache-control")).toBe(policy);
  });

  // In any case, as the router matches a path.
  it.each([
    ["/API/sessions", "private, no-store"],
    ["/Api/connected-agents/", "private, no-store"],
    ["/API", "private, no-store"],
    ["/apix", "private, no-cache"],
    ["/services/api/logs", "private, no-cache"],
  ])("an ok answer at %s leaves with %s", (path, policy) => {
    const page = { headers: { "cache-control": "private, no-cache" } };
    const res = finish(new Response(null, page), matched, path);
    expect(res.headers.get("cache-control")).toBe(policy);
  });

  it("gives a request refused before any rule matched the rules of /", () => {
    const res = respond({ status: 400 }, null);
    for (const name of SECURITY) {
      const [, value] =
        Object.entries(rules).find(([key]) => key.toLowerCase() === name) ?? [];
      expect(res.headers.get(name), name).toBe(value ?? null);
    }
    expect(res.headers.get("cache-control")).toBe("private, no-store");
  });
});

describe("the own-response middleware", () => {
  const REQUEST = { req: { url: "http://dashboard.bex.co/auth/device" } };
  const run = (answer: unknown) => ownResponse(REQUEST, async () => answer);

  it("lets the hook finish a Response.redirect(), whose headers are immutable", async () => {
    const redirect = Response.redirect("https://oauth.bex.co/next?a=b", 302);
    expect(() => finish(redirect)).toThrow(TypeError);

    const res = finish((await run(redirect)) as Response);
    expect(res.status).toBe(302);
    expect(res.headers.get("location")).toBe("https://oauth.bex.co/next?a=b");
    expect(res.headers.get("cache-control")).toBe("private, no-store");
    expect(res.headers.get("x-frame-options")).toBe("DENY");
    expect(res.headers.get("content-security-policy")).toContain(
      "frame-ancestors 'none'",
    );
  });

  it.each([
    ["http://dashboard.bex.co/auth/login?a=b#c", "/auth/login?a=b#c"],
    ["http://dashboard.bex.co//other.example/x", "/other.example/x"],
    ["/services", "/services"],
    // Another scheme or port is another origin.
    ["https://dashboard.bex.co/x", "https://dashboard.bex.co/x"],
    ["http://dashboard.bex.co:4444/x", "http://dashboard.bex.co:4444/x"],
  ])("sends a redirect to %s to %s", async (location, sent) => {
    const res = (await run(
      new Response(null, { status: 308, headers: { location } }),
    )) as Response;
    expect(res.status).toBe(308);
    expect(res.headers.get("location")).toBe(sent);
  });

  it("passes on, uncopied, a writable response and an answer that is none", async () => {
    const page = new Response("page");
    expect(await run(page)).toBe(page);
    expect(await run(undefined)).toBeUndefined();
  });
});

// A rendered document names the nonce its scripts carry; the plugin writes it
// into the policy, whatever the status, and the nonce header itself never
// leaves the server.
describe("a document's script nonce", () => {
  const NONCE = "bm9uY2Vub25jZW5vbmNlbg==";
  const policy = rules["Content-Security-Policy"];
  const scriptSrc = (csp: string | null) =>
    csp?.split("; ").find((d) => d.startsWith("script-src ")) ?? "";

  it.each([200, 404, 500])(
    "a %i document's policy takes its nonce",
    (status) => {
      // An ok page arrives with the route rules' headers merged in by h3; an
      // error page with none of them.
      const merged = status === 200 ? rules : {};
      const res = respond({
        status,
        headers: {
          ...merged,
          "content-type": "text/html",
          [CSP_NONCE_HEADER]: NONCE,
        },
      });
      expect(res.headers.has(CSP_NONCE_HEADER)).toBe(false);
      expect(scriptSrc(res.headers.get("content-security-policy"))).toBe(
        scriptSrc(policy).replace(
          "script-src ",
          `script-src 'nonce-${NONCE}' `,
        ),
      );
    },
  );

  it("leaves a response without a nonce a policy that names none", () => {
    const res = respond({
      status: 200,
      headers: { "content-type": "text/html" },
    });
    expect(res.headers.get("content-security-policy")).toBe(policy);
    expect(policy).not.toContain("'nonce-");
  });

  it("writes in nothing but a nonce it minted", () => {
    for (const nonce of ["abc", `${NONCE}' https:`, `${NONCE};script-src *`]) {
      const res = respond({
        status: 200,
        headers: { "content-type": "text/html", [CSP_NONCE_HEADER]: nonce },
      });
      expect(res.headers.has(CSP_NONCE_HEADER)).toBe(false);
      expect(res.headers.get("content-security-policy")).toBe(policy);
    }
  });
});
