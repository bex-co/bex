// @vitest-environment node
// Node, as in production: see bounded-body.test.ts for why jsdom cannot host
// readBoundedFormData.
import { createHash, createHmac } from "node:crypto";
import { describe, it, expect, vi, beforeEach, afterEach } from "vitest";
import {
  handleConsent,
  handleConsentDecision,
  type ConsentErrorCode,
  type ConsentView,
} from "@/common/server-fn/hydra-consent";
import { localLocation } from "@/test/local-redirect";
import { readRepoVectors } from "@/test/repo-vectors";
import { withholdAnswers } from "@/test/withhold-answers";

const ADMIN = "http://hydra-admin.test:4445";
const DASHBOARD = "https://dashboard.bex.co";
const SESSION_ID = "session-abc";
const SUBJECT = "identity-xyz";
const CHALLENGE = "abc";
/** bex-api's server-only ops-role verb (docs/ADR088 §4) — deliberately NOT a
 * Hydra-admin URL so a stray substring match in the mock cannot conflate it
 * with the consent lookup/accept/reject calls. */
const OPS_ROLE_URL = "http://bex-api.bex-system.svc:8090/internal/ops-role";
/** bex-api's identity-claims verb (docs/ADR075 D8 revision, w2/m168) — the
 * verified-email gate every consent runs before any accept. */
const CLAIMS_URL =
  "http://bex-api.bex-system.svc:8091/internal/identity-claims";
/** The shared internal-verb bearer (BEX_OPS_ROLE_TOKEN). */
const VERB_TOKEN = "internal-verb-token";
const VERIFIED_CLAIMS = {
  email: "dev@example.com",
  email_verified: true,
  name: "Dev Eloper",
};

/** The token the consent page embeds: sha256(challenge:session id). */
const csrf = (challenge = CHALLENGE, sessionID = SESSION_ID) =>
  createHash("sha256").update(`${challenge}:${sessionID}`).digest("hex");

function consentRequest(overrides: Record<string, unknown> = {}) {
  return {
    skip: false,
    subject: SUBJECT,
    client: {
      client_id: "some-client",
      client_name: "Some Agent",
      skip_consent: false,
    },
    requested_scope: ["openid", "offline_access", "bex.read"],
    requested_access_token_audience: ["https://api.bex.co/mcp"],
    // request_url carries the original authorize URL incl. a PKCE code_challenge
    // (w6/003) — present by default so the existing happy-path tests pass.
    request_url:
      "https://oauth.bex.co/oauth2/auth?response_type=code&client_id=some-client&code_challenge=abc&code_challenge_method=S256&redirect_uri=https%3A%2F%2Fevil.example%2Foauth%2Fcallback",
    ...overrides,
  };
}

/** The browser's session. Another account's has an id of its own, as at Kratos. */
function session(
  identityID = SUBJECT,
  authenticationMethods: ReadonlyArray<{
    method: string;
    provider?: string;
    aal?: string;
  }> = [{ method: "password", aal: "aal1" }],
) {
  return {
    id: identityID === SUBJECT ? SESSION_ID : `session-of-${identityID}`,
    active: true,
    identity: { id: identityID, schema_id: "default", traits: {} },
    authentication_methods: authenticationMethods,
  };
}

/** The sign-in stamp a consent from the default (password) session carries
 * (w7/m465): bex-api reads it back as `ext.bex_sign_in`. */
const PASSWORD_SIGN_IN = { access_token: { bex_sign_in: "password" } };

/** The approval of `consent` as Hydra lists it: by default a minute old and as
 * wide as any grant here. */
function approval(consent: unknown, overrides: Record<string, unknown> = {}) {
  return {
    consent_request: consent,
    grant_scope: [
      "openid",
      "offline_access",
      "profile",
      "email",
      "bex.read",
      "bex.write",
      "bex.sensitive",
      "bex.cloud_agents",
    ],
    grant_access_token_audience: ["https://api.bex.co/mcp"],
    handled_at: new Date(Date.now() - 60_000).toISOString(),
    ...overrides,
  };
}

/**
 * Mock the two upstreams this module talks to: Hydra's admin API (consent
 * lookup + accept/reject, all PUTs, and the subject's approvals) and Kratos's whoami (the session behind the
 * request's cookies).
 */
function mockUpstreams(opts: {
  lookupOk?: boolean;
  /** Overrides the lookup's status — e.g. 401, Hydra's answer for an expired one. */
  lookupStatus?: number;
  /** Simulates a network-level failure reaching Hydra's lookup. */
  lookupUnreachable?: boolean;
  lookupBody?: unknown;
  /** The approvals Hydra lists (default: one of the lookup's own request). */
  approvals?: unknown[];
  /** Overrides the listing's status — e.g. 500, Hydra erroring. */
  approvalsStatus?: number;
  acceptOk?: boolean;
  rejectOk?: boolean;
  sessionBody?: unknown;
  sessionOk?: boolean;
  /** Overrides the whoami status — e.g. 403, a live session owing a second factor. */
  sessionStatus?: number;
  /** Simulates a network-level failure reaching Kratos's whoami. */
  sessionUnreachable?: boolean;
  /** ADR088 §4 ops-role verb: its response body (default: non-member). */
  opsBody?: unknown;
  /** Overrides the verb's status — e.g. 500, bex-api erroring. */
  opsStatus?: number;
  /** Simulates a network-level failure reaching the verb (fetch rejects). */
  opsUnreachable?: boolean;
  /** Identity-claims verb body (default: a verified subject). */
  claimsBody?: unknown;
  /** Overrides the claims verb's status — e.g. 503, Kratos admin down. */
  claimsStatus?: number;
  /** Simulates a network-level failure reaching the claims verb. */
  claimsUnreachable?: boolean;
  /** Serves a raw (e.g. non-JSON) claims body instead of claimsBody. */
  claimsRaw?: string;
  /** bex-api's grant report (w4/m454): its status (default 204). */
  grantStatus?: number;
  /** Simulates a network-level failure reaching the grant report. */
  grantUnreachable?: boolean;
  /** The grant report's first answers, before grantStatus: a status, or "none"
   * for an attempt that only its own deadline ends. */
  grantAnswers?: (number | "none")[];
}) {
  const calls: { url: string; init?: RequestInit }[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (url: string, init?: RequestInit) => {
      calls.push({ url, init });
      if (url.includes("/sessions/whoami")) {
        if (opts.sessionUnreachable) throw new TypeError("fetch failed");
        return new Response(JSON.stringify(opts.sessionBody ?? session()), {
          status: opts.sessionStatus ?? (opts.sessionOk === false ? 401 : 200),
        });
      }
      // Must precede the consent-lookup fallthrough below, or the verb's URL
      // would be answered with a Hydra consent body.
      if (url.startsWith(CLAIMS_URL)) {
        if (opts.claimsUnreachable) throw new TypeError("fetch failed");
        return new Response(
          opts.claimsRaw ?? JSON.stringify(opts.claimsBody ?? VERIFIED_CLAIMS),
          { status: opts.claimsStatus ?? 200 },
        );
      }
      if (url.startsWith(OPS_ROLE_URL)) {
        if (opts.opsUnreachable) throw new TypeError("fetch failed");
        return new Response(JSON.stringify(opts.opsBody ?? { member: false }), {
          status: opts.opsStatus ?? 200,
        });
      }
      if (url.includes("/v1/oauth/grants")) {
        if (opts.grantUnreachable) throw new TypeError("fetch failed");
        const answer = opts.grantAnswers?.shift() ?? opts.grantStatus ?? 204;
        if (answer === "none") {
          return new Promise<Response>((_, reject) => {
            const signal = init?.signal;
            signal?.addEventListener("abort", () =>
              reject(signal.reason as Error),
            );
          });
        }
        return new Response(null, { status: answer });
      }
      if (url.includes("/auth/sessions/consent")) {
        return new Response(
          JSON.stringify(opts.approvals ?? [approval(opts.lookupBody)]),
          { status: opts.approvalsStatus ?? 200 },
        );
      }
      if (url.includes("/consent/accept")) {
        return new Response(
          JSON.stringify({ redirect_to: "https://oauth.bex.co/continue" }),
          { status: opts.acceptOk === false ? 500 : 200 },
        );
      }
      if (url.includes("/consent/reject")) {
        return new Response(
          JSON.stringify({ redirect_to: "https://oauth.bex.co/denied" }),
          { status: opts.rejectOk === false ? 500 : 200 },
        );
      }
      if (opts.lookupUnreachable) throw new TypeError("fetch failed");
      return new Response(JSON.stringify(opts.lookupBody ?? {}), {
        status: opts.lookupStatus ?? (opts.lookupOk === false ? 404 : 200),
      });
    }),
  );
  return calls;
}

const accepts = (calls: { url: string; init?: RequestInit }[]) =>
  calls.filter((c) => c.url.includes("/consent/accept"));
const grantReports = (calls: { url: string; init?: RequestInit }[]) =>
  calls.filter((c) => c.url.includes("/v1/oauth/grants"));
const rejects = (calls: { url: string; init?: RequestInit }[]) =>
  calls.filter((c) => c.url.includes("/consent/reject"));
const acceptBody = (calls: { url: string; init?: RequestInit }[]) =>
  JSON.parse(accepts(calls)[0].init?.body as string);
const rejectBody = (calls: { url: string; init?: RequestInit }[]) =>
  JSON.parse(rejects(calls)[0].init?.body as string);

/** Nothing was decided: the browser goes through the same authorization again,
 * which Hydra then asks about (`prompt=consent`). */
function expectAskedAgain(
  res: Awaited<ReturnType<typeof handleConsent>>,
  calls: { url: string; init?: RequestInit }[],
) {
  expect(res).toBeInstanceOf(Response);
  expect((res as Response).status).toBe(302);
  const location = new URL((res as Response).headers.get("Location")!);
  expect(location.pathname).toBe("/oauth2/auth");
  expect(location.searchParams.get("prompt")).toBe("consent");
  expect([...accepts(calls), ...rejects(calls)]).toHaveLength(0);
}

/** How Hydra v26.2.0 answers the lookup of a request nobody can decide. */
const GONE = [
  ["expired", 401],
  ["unknown", 404],
] as const;
/** Hydra out of reach, or failing: it says nothing about the request. */
const HYDRA_DOWN = [
  ["unreachable", { lookupUnreachable: true }],
  ["failing", { lookupStatus: 503 }],
] as const;

beforeEach(() => {
  process.env.HYDRA_ADMIN_URL = ADMIN;
  delete process.env.OAUTH_TRUSTED_CLIENTS;
  delete process.env.OAUTH_PLATFORM_CLIENTS;
  delete process.env.OAUTH_OPS_CLIENTS;
  delete process.env.BEX_OPS_ROLE_URL;
  // The verified-email gate is on by default and fails closed, so every test
  // runs against a wired verb answering "verified" unless it says otherwise.
  process.env.BEX_OPS_ROLE_TOKEN = VERB_TOKEN;
  process.env.BEX_IDENTITY_CLAIMS_URL = CLAIMS_URL;
  delete process.env.BEX_REQUIRE_VERIFIED_EMAIL;
  delete process.env.OAUTH_PROFILE_CLAIMS_CLIENTS;
  delete process.env.CONSENT_CSRF_SECRET;
});
afterEach(() => {
  delete process.env.CONSENT_CSRF_SECRET;
  vi.unstubAllGlobals();
  delete process.env.HYDRA_ADMIN_URL;
  delete process.env.OAUTH_TRUSTED_CLIENTS;
  delete process.env.OAUTH_PLATFORM_CLIENTS;
  delete process.env.OAUTH_OPS_CLIENTS;
  delete process.env.BEX_OPS_ROLE_URL;
  delete process.env.BEX_OPS_ROLE_TOKEN;
  delete process.env.BEX_IDENTITY_CLAIMS_URL;
  delete process.env.BEX_REQUIRE_VERIFIED_EMAIL;
  delete process.env.OAUTH_PROFILE_CLAIMS_CLIENTS;
});

/** A consent GET as the browser makes it: session cookie, challenge in the query. */
const req = (qs: string, cookie: string | null = "ory_kratos_session=live") =>
  new Request(`${DASHBOARD}/auth/consent${qs}`, {
    headers: cookie ? { cookie } : {},
  });

/** The consent POST the page's form makes: same-origin, form-encoded decision,
 * at an address that names the challenge too. */
const decisionReq = (
  fields: Record<string, string>,
  opts: {
    search?: string;
    origin?: string | null;
    cookie?: string | null;
    headers?: Record<string, string>;
  } = {},
) => {
  const body = new URLSearchParams(fields);
  const headers: Record<string, string> = {
    "content-type": "application/x-www-form-urlencoded",
    ...opts.headers,
  };
  const origin = opts.origin === undefined ? DASHBOARD : opts.origin;
  if (origin) headers.origin = origin;
  const cookie =
    opts.cookie === undefined ? "ory_kratos_session=live" : opts.cookie;
  if (cookie) headers.cookie = cookie;
  const search =
    opts.search ??
    `?${new URLSearchParams({ consent_challenge: fields.consent_challenge })}`;
  return new Request(`${DASHBOARD}/auth/consent${search}`, {
    method: "POST",
    headers,
    body,
  });
};

describe("handleConsent (GET)", () => {
  it("auto-accepts when Hydra says skip=true and grants the requested scopes", async () => {
    const calls = mockUpstreams({ lookupBody: consentRequest({ skip: true }) });

    const res = await handleConsent(req(`?consent_challenge=${CHALLENGE}`));

    expect(res).toBeInstanceOf(Response);
    expect((res as Response).status).toBe(302);
    expect((res as Response).headers.get("Location")).toBe(
      "https://oauth.bex.co/continue",
    );
    const body = JSON.parse(accepts(calls)[0].init?.body as string);
    expect(body.grant_scope).toEqual(["openid", "offline_access", "bex.read"]);
    expect(body.grant_access_token_audience).toEqual([
      "https://api.bex.co/mcp",
    ]);
    expect(body.remember).toBe(true);
    expect(body.remember_for).toBe(0);
  });

  it("auto-accepts a client Hydra marks skip_consent", async () => {
    const calls = mockUpstreams({
      lookupBody: consentRequest({
        client: { client_id: "bex-dashboard", skip_consent: true },
      }),
    });
    const res = await handleConsent(req(`?consent_challenge=${CHALLENGE}`));
    expect((res as Response).status).toBe(302);
    expect(accepts(calls)).toHaveLength(1);
  });

  it("auto-accepts a client from the OAUTH_TRUSTED_CLIENTS allowlist", async () => {
    process.env.OAUTH_TRUSTED_CLIENTS = "agent-one, some-client";
    const calls = mockUpstreams({ lookupBody: consentRequest() });
    const res = await handleConsent(req(`?consent_challenge=${CHALLENGE}`));
    expect((res as Response).status).toBe(302);
    expect(accepts(calls)).toHaveLength(1);
  });

  describe("the account, and another one taking over", () => {
    const AUTHORIZE =
      "https://oauth.bex.co/oauth2/auth?response_type=code&client_id=bex-mobile&state=s1&nonce=n1&code_challenge=abc&code_challenge_method=S256&redirect_uri=co.bex.mobile%3A%2Foauth2redirect";
    const viewOf = async (requestURL: string) => {
      mockUpstreams({
        lookupBody: consentRequest({
          client: {
            client_id: "bex-mobile",
            skip_consent: true,
            token_endpoint_auth_method: "none",
          },
          request_url: requestURL,
        }),
        sessionBody: {
          ...session(),
          identity: {
            id: SUBJECT,
            schema_id: "default",
            traits: { email: "ada@example.com", name: "Ada" },
          },
        },
      });
      const view = await handleConsent(req(`?consent_challenge=${CHALLENGE}`));
      expect(view).not.toBeInstanceOf(Response);
      return view as ConsentView;
    };

    it("names the session's account and restarts the same authorization with a fresh login", async () => {
      const view = await viewOf(AUTHORIZE);
      expect(view.account).toEqual({ email: "ada@example.com", name: "Ada" });
      expect(view.chooseAccount).toBe(false);

      const restarted = new URL(view.switchAccountUrl!);
      expect(restarted.searchParams.get("prompt")).toBe("login");
      // Everything the client checks its callback against is unchanged.
      restarted.searchParams.delete("prompt");
      expect(restarted.toString()).toBe(new URL(AUTHORIZE).toString());
    });

    it("asks for a choice only when the client did, and not again after the switch", async () => {
      const view = await viewOf(`${AUTHORIZE}&screen_hint=select_account`);
      expect(view.chooseAccount).toBe(true);
      expect(view.switchAccountUrl).not.toContain("screen_hint");
      const again = await viewOf(view.switchAccountUrl!);
      expect(again.chooseAccount).toBe(false);
    });

    it("keeps a client's prompt=consent", async () => {
      const view = await viewOf(`${AUTHORIZE}&prompt=consent`);
      expect(new URL(view.switchAccountUrl!).searchParams.get("prompt")).toBe(
        "login consent",
      );
    });

    it.each(["id_token_hint=x", "request=x", "request_uri=x"])(
      "offers no switch when the request carries %s",
      async (param) => {
        const view = await viewOf(`${AUTHORIZE}&${param}`);
        expect(view.switchAccountUrl).toBeUndefined();
      },
    );

    it("leaves out the account the request suggested", async () => {
      const view = await viewOf(`${AUTHORIZE}&login_hint=ada%40example.com`);
      expect(view.switchAccountUrl).toContain("prompt=login");
      expect(view.switchAccountUrl).not.toContain("ada");
    });

    describe("in a browser signed in with another account", () => {
      const wrongUser = async (requestURL: string, extra = "") => {
        mockUpstreams({
          lookupBody: consentRequest({ request_url: requestURL }),
          sessionBody: {
            ...session("someone-else"),
            identity: {
              id: "someone-else",
              schema_id: "default",
              traits: { email: "bob@example.com", name: "Bob" },
            },
          },
        });
        return handleConsent(req(`?consent_challenge=${CHALLENGE}${extra}`));
      };

      it("offers the same restart, and names neither account", async () => {
        const requestURL = `${AUTHORIZE}&login_hint=ada%40example.com`;
        const { switchAccountUrl } = await viewOf(requestURL);
        const page = await wrongUser(requestURL);
        expect(page).toEqual({ errorCode: "wrong_user", switchAccountUrl });
        expect(switchAccountUrl).toContain("prompt=login");
        expect(JSON.stringify(page)).not.toMatch(
          new RegExp(`ada|bob|someone-else|${SUBJECT}`, "i"),
        );
      });

      it("offers it at a URL that names the error, as an earlier release's did", async () => {
        expect(
          await wrongUser(AUTHORIZE, "&consent_error=wrong_user"),
        ).toMatchObject({ switchAccountUrl: expect.any(String) });
      });

      it.each([
        "https://oauth.bex.co/oauth2/device/verify?device_verifier=v&client_id=bex-mobile",
        `${AUTHORIZE}&id_token_hint=x`,
      ])("offers none for %s", async (requestURL) => {
        expect(await wrongUser(requestURL)).toEqual({
          errorCode: "wrong_user",
        });
      });
    });

    it("shows a device login's account without a switch", async () => {
      const view = await viewOf(
        "https://oauth.bex.co/oauth2/device/verify?client_id=bex-mobile&user_code=%2A%2A%2A%2A",
      );
      expect(view.account.email).toBe("ada@example.com");
      expect(view.switchAccountUrl).toBeUndefined();
    });
  });

  describe("headless only when the code's recipient identifies the client (RFC 8252 §8.6)", () => {
    /** A consent whose authorize request named `redirect`, for a client with
     * `client` overrides (a public PKCE client unless it says otherwise). */
    const native = (
      redirect: string,
      client: Record<string, unknown>,
      overrides: Record<string, unknown> = {},
      extra = "",
    ) => {
      const clientId =
        (client.client_id as string | undefined) ?? "bex-desktop";
      return consentRequest({
        client: {
          client_id: clientId,
          client_name: "bex Desktop",
          token_endpoint_auth_method: "none",
          ...client,
        },
        request_url: `https://oauth.bex.co/oauth2/auth?response_type=code&client_id=${clientId}&code_challenge=abc&code_challenge_method=S256&redirect_uri=${encodeURIComponent(redirect)}${extra}`,
        ...overrides,
      });
    };

    it.each([
      ["a loopback IP", "http://127.0.0.1:54321/callback", "bex-desktop"],
      ["localhost", "http://localhost:54321/callback", "bex-desktop"],
      ["a private-use scheme", "co.bex.mobile:/oauth2redirect", "bex-mobile"],
    ])(
      "asks the member when a skip_consent public client's redirect is %s",
      async (_label, redirect, clientId) => {
        const calls = mockUpstreams({
          lookupBody: native(redirect, {
            client_id: clientId,
            skip_consent: true,
          }),
        });
        const view = await handleConsent(
          req(`?consent_challenge=${CHALLENGE}`),
        );
        expect(view).not.toBeInstanceOf(Response);
        expect(view).toMatchObject({ clientId, remembered: false });
        expect(accepts(calls)).toHaveLength(0);
      },
    );

    it("asks again for a consent on a loopback redirect the member just approved", async () => {
      const calls = mockUpstreams({
        lookupBody: native(
          "http://localhost:54321/callback",
          { client_id: "some-agent" },
          { skip: true },
        ),
      });
      expectAskedAgain(
        await handleConsent(req(`?consent_challenge=${CHALLENGE}`)),
        calls,
      );
    });

    it("asks the member for an OAUTH_TRUSTED_CLIENTS public client with a loopback redirect", async () => {
      process.env.OAUTH_TRUSTED_CLIENTS = "some-agent";
      const calls = mockUpstreams({
        lookupBody: native("http://127.0.0.1:54321/cb", {
          client_id: "some-agent",
        }),
      });
      const view = await handleConsent(req(`?consent_challenge=${CHALLENGE}`));
      expect(view).not.toBeInstanceOf(Response);
      expect(accepts(calls)).toHaveLength(0);
    });

    it("reads the client's one registered redirect when the request names none", async () => {
      const calls = mockUpstreams({
        lookupBody: consentRequest({
          client: {
            client_id: "bex-mobile",
            token_endpoint_auth_method: "none",
            skip_consent: true,
            redirect_uris: ["co.bex.mobile:/oauth2redirect"],
          },
          request_url:
            "https://oauth.bex.co/oauth2/auth?response_type=code&client_id=bex-mobile&code_challenge=abc&code_challenge_method=S256",
        }),
      });
      const view = await handleConsent(req(`?consent_challenge=${CHALLENGE}`));
      expect(view).not.toBeInstanceOf(Response);
      expect(accepts(calls)).toHaveLength(0);
    });

    it("answers prompt=none with consent_required when the member must approve", async () => {
      const calls = mockUpstreams({
        lookupBody: native(
          "http://127.0.0.1:54321/callback",
          { skip_consent: true },
          {},
          "&prompt=none",
        ),
      });
      const res = await handleConsent(req(`?consent_challenge=${CHALLENGE}`));
      expect((res as Response).status).toBe(302);
      expect(accepts(calls)).toHaveLength(0);
      expect(rejectBody(calls).error).toBe("consent_required");
    });

    it("still accepts headless a confidential skip_consent client, whatever its redirect", async () => {
      const calls = mockUpstreams({
        lookupBody: native("http://127.0.0.1:54321/callback", {
          client_id: "bex-obs",
          skip_consent: true,
          token_endpoint_auth_method: "client_secret_basic",
        }),
      });
      const res = await handleConsent(req(`?consent_challenge=${CHALLENGE}`));
      expect((res as Response).status).toBe(302);
      expect(accepts(calls)).toHaveLength(1);
    });

    it("still accepts headless a public client's remembered consent to an https redirect", async () => {
      const calls = mockUpstreams({
        lookupBody: native(
          "https://chatgpt.com/connector_platform_oauth_redirect",
          { client_id: "some-agent" },
          { skip: true },
        ),
      });
      const res = await handleConsent(req(`?consent_challenge=${CHALLENGE}`));
      expect((res as Response).status).toBe(302);
      expect(accepts(calls)).toHaveLength(1);
    });

    it.each(["approve", "deny"])(
      "leaves %s of a skipped consent to the GET, which asks for it again",
      async (decision) => {
        const calls = mockUpstreams({
          lookupBody: native(
            "http://localhost:54321/callback",
            { client_id: "some-agent" },
            { skip: true },
          ),
        });
        const res = await handleConsentDecision(
          decisionReq({
            consent_challenge: CHALLENGE,
            decision,
            csrf_token: csrf(),
          }),
        );
        expect(res.status).toBe(303);
        const { pathname, search } = localLocation(res);
        expect(pathname).toBe("/auth/consent");
        expect([...accepts(calls), ...rejects(calls)]).toHaveLength(0);
        expectAskedAgain(await handleConsent(req(search)), calls);
      },
    );

    it.each([false, true])(
      "lets the member approve a loopback client's consent (skip: %s), and reports no grant for a platform client",
      async (skip) => {
        const calls = mockUpstreams({
          lookupBody: native(
            "http://127.0.0.1:54321/callback",
            { skip_consent: true },
            { skip },
          ),
        });
        const res = await handleConsentDecision(
          decisionReq({
            consent_challenge: CHALLENGE,
            decision: "approve",
            csrf_token: csrf(),
          }),
        );
        expect(res.status).toBe(303);
        expect(accepts(calls)).toHaveLength(1);
        expect(grantReports(calls)).toHaveLength(0);
      },
    );
  });

  it("renders the consent page for an unknown client with a live session (w4/m16)", async () => {
    const calls = mockUpstreams({ lookupBody: consentRequest() });

    const view = await handleConsent(req(`?consent_challenge=${CHALLENGE}`));

    expect(accepts(calls)).toHaveLength(0);
    expect(view).not.toBeInstanceOf(Response);
    expect(view).toMatchObject({
      challenge: CHALLENGE,
      clientId: "some-client",
      clientName: "Some Agent",
      deviceLogin: false,
      redirectOrigin: "https://evil.example",
      scopes: ["openid", "offline_access", "bex.read"],
      audiences: ["https://api.bex.co/mcp"],
      csrfToken: csrf(),
      retryAfterFailure: false,
      remembered: true,
    });
  });

  it("flags a consent page bounced back after a failed decision", async () => {
    mockUpstreams({ lookupBody: consentRequest() });
    const view = await handleConsent(
      req(`?consent_challenge=${CHALLENGE}&retry=1`),
    );
    expect(view).toMatchObject({ retryAfterFailure: true });
  });

  // round-21 finding 5: client_uri is attacker-chosen (Hydra DCR) and rendered
  // as a live anchor href on the consent screen — beneath an "unverified client"
  // warning that invites the user to follow it. A non-http(s) scheme must be
  // dropped so the page renders inert text instead of a hostile link.
  it("drops a non-http(s) client_uri so the consent link is never live", async () => {
    mockUpstreams({
      lookupBody: consentRequest({
        client: {
          client_id: "evil-client",
          client_name: "Evil Agent",
          client_uri: "javascript:alert(document.domain)",
        },
      }),
    });
    const view = await handleConsent(req(`?consent_challenge=${CHALLENGE}`));
    expect(view).toMatchObject({ clientName: "Evil Agent" });
    expect((view as { clientUri?: string }).clientUri).toBeUndefined();
  });

  it("passes an http(s) client_uri through to the consent view", async () => {
    mockUpstreams({
      lookupBody: consentRequest({
        client: {
          client_id: "good-client",
          client_name: "Good Agent",
          client_uri: "https://agent.example",
        },
      }),
    });
    const view = await handleConsent(req(`?consent_challenge=${CHALLENGE}`));
    expect((view as { clientUri?: string }).clientUri).toBe(
      "https://agent.example",
    );
  });

  it("falls back to the client_id when the client has no name", async () => {
    mockUpstreams({
      lookupBody: consentRequest({ client: { client_id: "nameless" } }),
    });
    const view = await handleConsent(req(`?consent_challenge=${CHALLENGE}`));
    expect(view).toMatchObject({ clientName: "nameless" });
  });

  it("sends an unauthenticated browser to log in first, then back to consent", async () => {
    const calls = mockUpstreams({ lookupBody: consentRequest() });
    const res = await handleConsent(
      req(`?consent_challenge=${CHALLENGE}`, null),
    );
    const location = localLocation(res as Response);
    expect(location.pathname).toBe("/auth/login");
    expect(location.searchParams.get("next")).toBe(
      `/auth/consent?consent_challenge=${CHALLENGE}`,
    );
    expect(accepts(calls)).toHaveLength(0);
  });

  it("sends a browser owing a second factor to the step-up, not to a sign-in form", async () => {
    // Under `highest_available` (docs/ADR012-auth.md § MFA) this browser holds a live
    // aal1 session that whoami 403s. A plain login bounce would strand it: the
    // login page can't mint a first-factor flow against a live session, would send
    // it back here, and this would bounce it to login again. Name the step-up (w4/m17).
    const calls = mockUpstreams({
      lookupBody: consentRequest(),
      sessionStatus: 403,
      sessionBody: { error: { id: "session_aal2_required" } },
    });
    const res = await handleConsent(req(`?consent_challenge=${CHALLENGE}`));
    const search = localLocation(res as Response).searchParams;
    expect(search.get("aal")).toBe("aal2");
    expect(search.get("next")).toBe(
      `/auth/consent?consent_challenge=${CHALLENGE}`,
    );
    expect(accepts(calls)).toHaveLength(0);
  });

  it("refuses to render when the session belongs to another user than the challenge's subject", async () => {
    const calls = mockUpstreams({
      lookupBody: consentRequest(),
      sessionBody: session("someone-else"),
    });
    const res = await handleConsent(req(`?consent_challenge=${CHALLENGE}`));
    expect(res).toMatchObject({ errorCode: "wrong_user" });
    expect(accepts(calls)).toHaveLength(0);
  });

  it("rejects an authorization_code grant without a PKCE code_challenge (w6/003)", async () => {
    const calls = mockUpstreams({
      lookupBody: consentRequest({
        request_url:
          "https://oauth.bex.co/oauth2/auth?response_type=code&client_id=some-client",
      }),
    });
    const res = await handleConsent(req(`?consent_challenge=${CHALLENGE}`));
    // Renders inside AuthPageShell (w10/m8 t002) rather than a bare Response.
    expect(res).toEqual({ errorCode: "pkce_required" });
    expect(accepts(calls)).toHaveLength(0);
  });

  describe("a device login (RFC 8628, `bex login`) is the member's to approve", () => {
    /** The consent request Hydra v26.2.0 sends for `bex login`: the code is
     * masked, and the client is the platform's own. */
    const deviceLogin = (
      client: Record<string, unknown> = {},
      overrides: Record<string, unknown> = {},
    ) =>
      consentRequest({
        client: {
          client_id: "429024F5E608930E2A65EF92591A25CC",
          client_name: "bex CLI",
          token_endpoint_auth_method: "none",
          skip_consent: true,
          ...client,
        },
        requested_scope: ["openid", "offline_access", "bex.read", "bex.write"],
        requested_access_token_audience: [],
        request_url:
          "https://oauth.bex.co/oauth2/device/verify?client_id=429024F5E608930E2A65EF92591A25CC&user_code=%2A%2A%2A%2A",
        ...overrides,
      });
    const decide = (decision: "approve" | "deny") =>
      handleConsentDecision(
        decisionReq({
          consent_challenge: CHALLENGE,
          decision,
          csrf_token: csrf(),
        }),
      );

    it.each([
      ["the CLI, which skips consent", deviceLogin()],
      ["a remembered consent", deviceLogin({}, { skip: true })],
      [
        "a client with a secret",
        deviceLogin({ token_endpoint_auth_method: "client_secret_basic" }),
      ],
      [
        "a client the operator trusts",
        deviceLogin({ client_id: "trusted-cli", skip_consent: false }),
      ],
    ])("shows %s the page, and accepts nothing", async (_, lookupBody) => {
      process.env.OAUTH_TRUSTED_CLIENTS = "trusted-cli";
      process.env.OAUTH_PLATFORM_CLIENTS = "429024F5E608930E2A65EF92591A25CC";
      const calls = mockUpstreams({
        lookupBody,
        sessionBody: {
          ...session(),
          identity: {
            id: SUBJECT,
            schema_id: "default",
            traits: { email: "ada@example.com" },
          },
        },
      });

      const view = await handleConsent(req(`?consent_challenge=${CHALLENGE}`));

      expect(accepts(calls)).toHaveLength(0);
      expect(view).toMatchObject({
        challenge: CHALLENGE,
        deviceLogin: true,
        remembered: false,
        account: { email: "ada@example.com" },
        csrfToken: csrf(),
      });
    });

    it("goes on at Hydra once approved, and is a sign-in rather than an agent's grant", async () => {
      const calls = mockUpstreams({ lookupBody: deviceLogin() });
      const res = await decide("approve");
      expect(res.status).toBe(303);
      expect(res.headers.get("Location")).toBe("https://oauth.bex.co/continue");
      expect(acceptBody(calls).grant_scope).toEqual([
        "openid",
        "offline_access",
        "bex.read",
        "bex.write",
      ]);
      expect(grantReports(calls)).toHaveLength(0);
    });

    it("ends a denied one on the device page, with nothing accepted", async () => {
      const calls = mockUpstreams({ lookupBody: deviceLogin() });
      const res = await decide("deny");
      expect(res.status).toBe(303);
      expect(localLocation(res).pathname).toBe("/auth/device");
      expect(localLocation(res).searchParams.get("device_error")).toBe(
        "denied",
      );
      // Back then finds the request answered, as after any other decision.
      expect(res.headers.get("set-cookie")).toMatch(/^bex_consent_/);
      expect(rejectBody(calls).error).toBe("access_denied");
      expect(accepts(calls)).toHaveLength(0);
    });
  });

  it("allows Hydra's device flow through consent without inventing PKCE", async () => {
    const calls = mockUpstreams({
      lookupBody: consentRequest({
        request_url:
          "https://oauth.bex.co/oauth2/device/verify?device_verifier=v&client_id=429024F5E608930E2A65EF92591A25CC",
      }),
    });
    const view = await handleConsent(req(`?consent_challenge=${CHALLENGE}`));
    expect(view).not.toBeInstanceOf(Response);
    expect(accepts(calls)).toHaveLength(0);
  });

  // Round-14 #1: a dynamically registered client that requests the API
  // resource AUDIENCE with identity-only SCOPES must never reach a grant —
  // the consent screen would honestly say "openid offline_access" while the
  // minted token carries the user's full control-plane authority.
  it("refuses an audience request that lacks the API capability scope (round-14 #1)", async () => {
    const calls = mockUpstreams({
      lookupBody: consentRequest({
        requested_scope: ["openid", "offline_access"],
      }),
    });
    const res = await handleConsent(req(`?consent_challenge=${CHALLENGE}`));
    // Renders inside AuthPageShell (w10/m8 t002); the developer-facing detail
    // survives as the required-scopes list instead of response body text.
    expect(res).toMatchObject({ errorCode: "scope_required" });
    expect((res as { requiredScopes?: string[] }).requiredScopes).toContain(
      "bex.read",
    );
    expect(accepts(calls)).toHaveLength(0);
  });

  it("renders consent for an audience request that carries the API scope", async () => {
    mockUpstreams({ lookupBody: consentRequest() });
    const view = await handleConsent(req(`?consent_challenge=${CHALLENGE}`));
    expect(view).not.toBeInstanceOf(Response);
  });

  it.each([
    ["the registry lists its id", "bex-mobile", true],
    ["it only has the name", "lookalike", false],
  ])(
    "tells the page whose app it is: %s",
    async (_label, clientId, platformClient) => {
      process.env.OAUTH_PLATFORM_CLIENTS = "bex-mobile,bex-desktop";
      mockUpstreams({
        lookupBody: consentRequest({
          client: {
            client_id: clientId,
            client_name: "bex mobile",
            metadata: { "bex.co/platform-client": true },
          },
        }),
      });
      const view = await handleConsent(req(`?consent_challenge=${CHALLENGE}`));
      expect(view).toMatchObject({ clientName: "bex mobile", platformClient });
    },
  );

  it("requires a granular capability even for a registry-listed platform client", async () => {
    process.env.OAUTH_PLATFORM_CLIENTS = "bex-mobile";
    mockUpstreams({
      lookupBody: consentRequest({
        requested_scope: ["openid", "offline_access"],
        client: {
          client_id: "bex-mobile",
          client_name: "bex mobile",
          skip_consent: false,
        },
      }),
    });
    const view = await handleConsent(req(`?consent_challenge=${CHALLENGE}`));
    expect(view).toMatchObject({ errorCode: "scope_required" });
  });

  it("ignores an OAUTH_API_SCOPE override (closed vocabulary)", async () => {
    process.env.OAUTH_API_SCOPE = "custom.api.scope";
    try {
      mockUpstreams({
        lookupBody: consentRequest({
          requested_scope: ["openid", "offline_access", "custom.api.scope"],
        }),
      });
      const refused = await handleConsent(
        req(`?consent_challenge=${CHALLENGE}`),
      );
      expect(refused).toMatchObject({ errorCode: "scope_required" });

      mockUpstreams({ lookupBody: consentRequest() });
      const allowed = await handleConsent(
        req(`?consent_challenge=${CHALLENGE}`),
      );
      expect(allowed).not.toBeInstanceOf(Response);
    } finally {
      delete process.env.OAUTH_API_SCOPE;
    }
  });

  it("refuses a skip_consent third-party bex.api umbrella grant", async () => {
    const calls = mockUpstreams({
      lookupBody: consentRequest({
        skip: true,
        requested_scope: ["openid", "offline_access", "bex.api"],
      }),
    });
    const res = await handleConsent(req(`?consent_challenge=${CHALLENGE}`));
    expect(res).toMatchObject({ errorCode: "scope_required" });
    expect(accepts(calls)).toHaveLength(0);
  });

  it("strips bex.api from a third-party grant that also requested a granular scope", async () => {
    const calls = mockUpstreams({
      lookupBody: consentRequest({
        skip: true,
        requested_scope: ["openid", "offline_access", "bex.read", "bex.api"],
      }),
    });
    const res = await handleConsent(req(`?consent_challenge=${CHALLENGE}`));
    expect((res as Response).status).toBe(302);
    const body = JSON.parse(accepts(calls)[0].init?.body as string);
    expect(body.grant_scope).toEqual(["openid", "offline_access", "bex.read"]);
  });

  it("ignores a self-asserted platform marker and trusts only the operator registry", async () => {
    const marked = consentRequest({
      skip: true,
      requested_scope: ["openid", "bex.read", "bex.api"],
      client: {
        client_id: "dcr-client",
        skip_consent: true,
        metadata: { "bex.co/platform-client": true },
      },
    });
    const untrustedCalls = mockUpstreams({ lookupBody: marked });
    await handleConsent(req(`?consent_challenge=${CHALLENGE}`));
    expect(
      JSON.parse(accepts(untrustedCalls)[0].init?.body as string).grant_scope,
    ).toEqual(["openid", "bex.read"]);

    process.env.OAUTH_PLATFORM_CLIENTS = "dcr-client";
    const trustedCalls = mockUpstreams({ lookupBody: marked });
    await handleConsent(req(`?consent_challenge=${CHALLENGE}`));
    expect(
      JSON.parse(accepts(trustedCalls)[0].init?.body as string).grant_scope,
    ).toEqual(["openid", "bex.read", "bex.api"]);
  });

  it("refuses a registry-listed platform client's bex.api-only grant", async () => {
    process.env.OAUTH_PLATFORM_CLIENTS = "bex-mobile";
    const calls = mockUpstreams({
      lookupBody: consentRequest({
        skip: true,
        requested_scope: ["openid", "offline_access", "bex.api"],
        client: {
          client_id: "bex-mobile",
          client_name: "bex mobile",
          skip_consent: true,
        },
      }),
    });
    const res = await handleConsent(req(`?consent_challenge=${CHALLENGE}`));
    expect(res).toMatchObject({ errorCode: "scope_required" });
    expect(accepts(calls)).toHaveLength(0);
  });

  it("degrades to home on a missing challenge", async () => {
    mockUpstreams({});
    const res = await handleConsent(req(""));
    expect((res as Response).status).toBe(302);
    expect(localLocation(res as Response).pathname).toBe("/");
  });

  it.each(GONE)(
    "says that an %s request has expired, signed in or not",
    async (_, lookupStatus) => {
      mockUpstreams({ lookupStatus });
      for (const cookie of ["ory_kratos_session=live", null]) {
        expect(
          await handleConsent(req("?consent_challenge=stale", cookie)),
        ).toEqual({ errorCode: "expired" });
      }
    },
  );

  it.each(HYDRA_DOWN)(
    "does not call a request expired while Hydra is %s",
    async (_, upstream) => {
      mockUpstreams(upstream);
      expect(
        await handleConsent(req(`?consent_challenge=${CHALLENGE}`)),
      ).toEqual({ errorCode: "provider_unavailable" });
    },
  );

  it("answers honestly when the admin URL is not configured", async () => {
    delete process.env.HYDRA_ADMIN_URL;
    mockUpstreams({});
    const res = await handleConsent(req(`?consent_challenge=${CHALLENGE}`));
    expect(res).toEqual({ errorCode: "not_configured" });
  });

  it("answers honestly when the headless accept fails upstream", async () => {
    mockUpstreams({
      lookupBody: consentRequest({ skip: true }),
      acceptOk: false,
    });
    const res = await handleConsent(req(`?consent_challenge=${CHALLENGE}`));
    expect(res).toEqual({ errorCode: "provider_unavailable" });
  });

  it("renders a recovered error code from a POST-decision redirect, without re-checking scope (round-14 #1)", async () => {
    mockUpstreams({});
    const res = await handleConsent(
      req(`?consent_challenge=${CHALLENGE}&consent_error=scope_required`),
    );
    expect(res).toMatchObject({ errorCode: "scope_required" });
    expect((res as { requiredScopes?: string[] }).requiredScopes).toContain(
      "bex.read",
    );
  });
});

describe("handleConsentDecision (POST)", () => {
  const approve = {
    consent_challenge: CHALLENGE,
    decision: "approve",
    csrf_token: csrf(),
  };

  it("approves: grants the requested scopes + audience, remembers, and returns to Hydra", async () => {
    const calls = mockUpstreams({ lookupBody: consentRequest() });

    const res = await handleConsentDecision(decisionReq(approve));

    expect(res.status).toBe(303);
    expect(res.headers.get("Location")).toBe("https://oauth.bex.co/continue");
    const body = JSON.parse(accepts(calls)[0].init?.body as string);
    expect(body.grant_scope).toEqual(["openid", "offline_access", "bex.read"]);
    expect(body.grant_access_token_audience).toEqual([
      "https://api.bex.co/mcp",
    ]);
    expect(body.remember).toBe(true);
    expect(body.remember_for).toBe(0);
  });

  // Round-14 #1: the POST decision enforces the audience⇒scope rule too — a
  // client that asked for the audience with identity-only scopes cannot be
  // approved even by the user (the token would carry full API authority).
  it("refuses to approve an audience request lacking the API scope (round-14 #1)", async () => {
    const calls = mockUpstreams({
      lookupBody: consentRequest({
        requested_scope: ["openid", "offline_access"],
      }),
    });

    const res = await handleConsentDecision(decisionReq(approve));

    // Redirects back to GET with the error code (w10/m8 t002) instead of a
    // bare 400 body.
    expect(res.status).toBe(303);
    const location = localLocation(res);
    expect(location.searchParams.get("consent_error")).toBe("scope_required");
    expect(accepts(calls)).toHaveLength(0);
  });

  // Round-14 #1: only the recognized scope vocabulary is ever granted —
  // unrecognized scope strings are dropped, not rubber-stamped.
  it("drops unrecognized scopes from the grant", async () => {
    const calls = mockUpstreams({
      lookupBody: consentRequest({
        requested_scope: [
          "openid",
          "offline_access",
          "bex.read",
          "trojan-scope",
        ],
      }),
    });

    const res = await handleConsentDecision(decisionReq(approve));

    expect(res.status).toBe(303);
    const body = JSON.parse(accepts(calls)[0].init?.body as string);
    expect(body.grant_scope).toEqual(["openid", "offline_access", "bex.read"]);
  });

  it("denies: rejects the request with access_denied and never accepts", async () => {
    const calls = mockUpstreams({ lookupBody: consentRequest() });

    const res = await handleConsentDecision(
      decisionReq({ ...approve, decision: "deny" }),
    );

    expect(res.status).toBe(303);
    expect(res.headers.get("Location")).toBe("https://oauth.bex.co/denied");
    expect(accepts(calls)).toHaveLength(0);
    const body = JSON.parse(rejects(calls)[0].init?.body as string);
    expect(body.error).toBe("access_denied");
  });

  it.each([
    ["signed in", undefined],
    ["signed out", null],
  ])(
    "refuses a cross-site POST (foreign Origin) without touching Hydra, %s",
    async (_, cookie) => {
      const calls = mockUpstreams({ lookupBody: consentRequest() });
      const res = await handleConsentDecision(
        decisionReq(approve, { origin: "https://evil.example", cookie }),
      );
      expect(res.status).toBe(403);
      expect(calls).toHaveLength(0);
    },
  );

  it("refuses a POST with no Origin header at all", async () => {
    const calls = mockUpstreams({ lookupBody: consentRequest() });
    const res = await handleConsentDecision(
      decisionReq(approve, { origin: null }),
    );
    expect(res.status).toBe(403);
    expect(calls).toHaveLength(0);
  });

  it("accepts the browser's https Origin behind an http ingress (x-forwarded-host)", async () => {
    const calls = mockUpstreams({ lookupBody: consentRequest() });
    const body = new URLSearchParams(approve);
    const res = await handleConsentDecision(
      new Request("http://10.0.0.5:3000/auth/consent", {
        method: "POST",
        headers: {
          "content-type": "application/x-www-form-urlencoded",
          origin: DASHBOARD,
          "x-forwarded-host": "dashboard.bex.co",
          cookie: "ory_kratos_session=live",
        },
        body,
      }),
    );
    expect(res.status).toBe(303);
    expect(accepts(calls)).toHaveLength(1);
  });

  /** Nothing was decided, and the page comes back to be answered again. */
  const expectAskedAgain = (
    res: Response,
    calls: { url: string; init?: RequestInit }[],
  ) => {
    expect(res.status).toBe(303);
    const { pathname, searchParams } = localLocation(res);
    expect(pathname).toBe("/auth/consent");
    expect(searchParams.get("consent_challenge")).toBe(CHALLENGE);
    expect(searchParams.has("retry")).toBe(true);
    expect(res.headers.has("Set-Cookie")).toBe(false);
    expect([...accepts(calls), ...rejects(calls)]).toHaveLength(0);
  };

  it("decides nothing on a forged CSRF token", async () => {
    const calls = mockUpstreams({ lookupBody: consentRequest() });
    const res = await handleConsentDecision(
      decisionReq({ ...approve, csrf_token: "not-the-token" }),
    );
    expectAskedAgain(res, calls);
  });

  it.each(["approve", "deny"])(
    "asks again when %s comes from before a new sign-in of the same account",
    async (decision) => {
      const again = { ...session(), id: "session-after" };
      const calls = mockUpstreams({
        lookupBody: consentRequest(),
        sessionBody: again,
      });
      const res = await handleConsentDecision(
        decisionReq({ ...approve, decision }),
      );
      expectAskedAgain(res, calls);

      // Followed, the page says so, and its own token is this session's.
      const view = await handleConsent(req(localLocation(res).search));
      expect(view).toMatchObject({
        retryAfterFailure: true,
        csrfToken: csrf(CHALLENGE, again.id),
      });
      const { csrfToken } = view as ConsentView;
      await handleConsentDecision(
        decisionReq({ ...approve, decision, csrf_token: csrfToken }),
      );
      expect([...accepts(calls), ...rejects(calls)]).toHaveLength(1);
    },
  );

  // w21/m410 t005: the token hashed the challenge (in the URL) and the session id,
  // with no secret of the dashboard's own. With CONSENT_CSRF_SECRET set it is an
  // HMAC under that secret, so knowing the challenge and a session id is not
  // enough to forge one.
  describe("with CONSENT_CSRF_SECRET set", () => {
    const keyed = (challenge = CHALLENGE, sessionID = SESSION_ID) =>
      createHmac("sha256", "server-secret")
        .update(`${challenge}:${sessionID}`)
        .digest("hex");

    it("accepts the token keyed with the secret", async () => {
      process.env.CONSENT_CSRF_SECRET = "server-secret";
      const calls = mockUpstreams({ lookupBody: consentRequest() });
      const res = await handleConsentDecision(
        decisionReq({ ...approve, csrf_token: keyed() }),
      );
      expect(res.status).toBe(303);
      expect(accepts(calls)).toHaveLength(1);
    });

    it("refuses the unkeyed hash an attacker can compute from the challenge and a session id", async () => {
      process.env.CONSENT_CSRF_SECRET = "server-secret";
      const calls = mockUpstreams({ lookupBody: consentRequest() });
      const res = await handleConsentDecision(
        decisionReq({ ...approve, csrf_token: csrf() }),
      );
      expectAskedAgain(res, calls);
    });

    it("refuses a token keyed with another secret", async () => {
      process.env.CONSENT_CSRF_SECRET = "another-secret";
      const calls = mockUpstreams({ lookupBody: consentRequest() });
      const res = await handleConsentDecision(
        decisionReq({ ...approve, csrf_token: keyed() }),
      );
      expectAskedAgain(res, calls);
    });

    it("hands the keyed token to the consent form", async () => {
      process.env.CONSENT_CSRF_SECRET = "server-secret";
      mockUpstreams({ lookupBody: consentRequest() });
      const view = await handleConsent(req(`?consent_challenge=${CHALLENGE}`));
      expect(view).toMatchObject({ csrfToken: keyed() });
      expect((view as { csrfToken: string }).csrfToken).not.toBe(csrf());
    });
  });

  it("refuses a CSRF token minted for a different challenge", async () => {
    const calls = mockUpstreams({ lookupBody: consentRequest() });
    const res = await handleConsentDecision(
      decisionReq({ ...approve, csrf_token: csrf("other-challenge") }),
    );
    expectAskedAgain(res, calls);
  });

  it.each(["approve", "deny"])(
    "answers %s with the wrong-account page once another account has signed in",
    async (decision) => {
      const calls = mockUpstreams({
        lookupBody: consentRequest(),
        sessionBody: session("someone-else"),
      });
      const res = await handleConsentDecision(
        decisionReq({ ...approve, decision }),
      );
      expect(res.status).toBe(303);
      const { pathname, search } = localLocation(res);
      expect(pathname).toBe("/auth/consent");
      expect([...accepts(calls), ...rejects(calls)]).toHaveLength(0);

      // Followed, it looks the request up again, for the switch's address.
      expect(await handleConsent(req(search))).toEqual({
        errorCode: "wrong_user",
        switchAccountUrl: expect.stringContaining("prompt=login"),
      });
    },
  );

  describe.each(["approve", "deny"])("%s without a session", (decision) => {
    type Upstreams = Parameters<typeof mockUpstreams>[0];

    /** Answered before the body is read, and before Hydra hears of it. */
    const decide = async (
      upstreams: Upstreams,
      opts: Parameters<typeof decisionReq>[1] = {},
    ) => {
      const calls = mockUpstreams({
        lookupBody: consentRequest(),
        ...upstreams,
      });
      const request = decisionReq({ ...approve, decision }, opts);
      const res = await handleConsentDecision(request);
      expect(request.bodyUsed).toBe(false);
      expect(calls.filter((c) => c.url.startsWith(ADMIN))).toHaveLength(0);
      return res;
    };

    it.each<[string, Upstreams, string | null | undefined, string | null]>([
      ["no session cookie", {}, null, null],
      ["a session that has ended", { sessionStatus: 401 }, undefined, null],
      [
        "a session that owes its second factor",
        {
          sessionStatus: 403,
          sessionBody: { error: { id: "session_aal2_required" } },
        },
        undefined,
        "aal2",
      ],
    ])(
      "leads to the sign-in and back to the page, with %s",
      async (_, upstreams, cookie, aal) => {
        const res = await decide(upstreams, { cookie });
        expect(res.status).toBe(303);
        const { pathname, search } = localLocation(res);
        expect(pathname).toBe("/auth/consent");

        const followed = await handleConsent(req(search, cookie));
        const login = localLocation(followed as Response);
        expect(login.pathname).toBe("/auth/login");
        expect(login.searchParams.get("aal")).toBe(aal);
        expect(login.searchParams.get("next")).toBe(
          `/auth/consent?consent_challenge=${CHALLENGE}`,
        );
      },
    );

    // bex-api asks Kratos too, for the email's verification.
    it.each<[string, Upstreams]>([
      ["fails to check it", { sessionStatus: 503 }],
      ["is down", { sessionUnreachable: true, claimsStatus: 503 }],
    ])(
      "ends on a page that can be tried again while Kratos %s",
      async (_, upstreams) => {
        const res = await decide(upstreams);
        expect(res.status).toBe(303);
        const { search } = localLocation(res);
        const calls = mockUpstreams({
          lookupBody: consentRequest(),
          ...upstreams,
        });
        expect(await handleConsent(req(search))).toEqual({
          errorCode: "session_unavailable",
        });
        expect([...accepts(calls), ...rejects(calls)]).toHaveLength(0);

        // Try again, once Kratos answers: the page says the decision did not
        // count.
        mockUpstreams({ lookupBody: consentRequest() });
        expect(await handleConsent(req(search))).toMatchObject({
          challenge: CHALLENGE,
          retryAfterFailure: true,
        });
      },
    );

    it.each<[string, Upstreams, string | null | undefined]>([
      ["signed out", {}, null],
      ["with Kratos out of reach", { sessionUnreachable: true }, undefined],
    ])(
      "is refused at an address that names no request, %s",
      async (_, upstreams, cookie) => {
        const res = await decide(upstreams, { cookie, search: "" });
        expect(res.status).toBe(403);
      },
    );
  });

  describe.each(["approve", "deny"])("%s on an old page", (decision) => {
    const decide = (cookie?: string) =>
      handleConsentDecision(decisionReq({ ...approve, decision }, { cookie }));

    /** Nothing was decided; followed, the browser gets this page. */
    const expectPage = async (
      res: Response,
      calls: { url: string; init?: RequestInit }[],
      errorCode: ConsentErrorCode,
      cookie?: string,
    ) => {
      expect(res.status).toBe(303);
      const { pathname, search } = localLocation(res);
      expect(pathname).toBe("/auth/consent");
      expect([...accepts(calls), ...rejects(calls)]).toHaveLength(0);
      expect(await handleConsent(req(search, cookie))).toEqual({ errorCode });
    };

    it.each(GONE)(
      "ends on the expired page for an %s request",
      async (_, lookupStatus) => {
        const calls = mockUpstreams({ lookupStatus });
        await expectPage(await decide(), calls, "expired");
      },
    );

    it.each(HYDRA_DOWN)(
      "ends on a page that can be tried again while Hydra is %s",
      async (_, upstream) => {
        const calls = mockUpstreams(upstream);
        await expectPage(await decide(), calls, "provider_unavailable");
      },
    );

    // Hydra goes on answering for a request until it expires, decided or not.
    it.each(["approve", "deny"])(
      "ends on the expired page once this browser has answered %s",
      async (first) => {
        mockUpstreams({ lookupBody: consentRequest() });
        const answered = await handleConsentDecision(
          decisionReq({ ...approve, decision: first }),
        );
        const [mark, ...attributes] = answered.headers
          .get("Set-Cookie")!
          .split("; ");
        // For as long as Hydra may go on answering for it.
        expect(attributes.sort()).toEqual([
          "HttpOnly",
          "Max-Age=1800",
          "Path=/auth/consent",
          "SameSite=Lax",
          "Secure",
        ]);
        const cookie = `ory_kratos_session=live; ${mark}`;

        const calls = mockUpstreams({ lookupBody: consentRequest() });
        await expectPage(await decide(cookie), calls, "expired", cookie);
        // Another app's request in the same browser is its own.
        expect(
          await handleConsent(req("?consent_challenge=another", cookie)),
        ).toMatchObject({ challenge: "another" });
      },
    );
  });

  it("refuses an approve for a flow that never carried PKCE", async () => {
    const calls = mockUpstreams({
      lookupBody: consentRequest({
        request_url:
          "https://oauth.bex.co/oauth2/auth?response_type=code&client_id=some-client",
      }),
    });
    const res = await handleConsentDecision(decisionReq(approve));
    // Redirects back to GET with the error code (w10/m8 t002) instead of a
    // bare 400 body.
    expect(res.status).toBe(303);
    const location = localLocation(res);
    expect(location.searchParams.get("consent_error")).toBe("pkce_required");
    expect(accepts(calls)).toHaveLength(0);
  });

  it("400s a malformed decision", async () => {
    const calls = mockUpstreams({ lookupBody: consentRequest() });
    const res = await handleConsentDecision(
      decisionReq({ ...approve, decision: "maybe" }),
    );
    expect(res.status).toBe(400);
    // A malformed decision reaches no consent accept/reject/lookup — only the
    // session whoami (now fetched before the body is buffered, codex-security #11).
    expect(calls.filter((c) => c.url.includes("/consent/"))).toHaveLength(0);
  });

  it("bounces back to the consent page with a visible error when Hydra's accept fails", async () => {
    mockUpstreams({ lookupBody: consentRequest(), acceptOk: false });
    const res = await handleConsentDecision(decisionReq(approve));
    expect(res.status).toBe(303);
    const location = localLocation(res);
    expect(location.pathname).toBe("/auth/consent");
    expect(location.searchParams.has("retry")).toBe(true);
    expect(location.searchParams.get("consent_challenge")).toBe(CHALLENGE);
    // Unanswered: the next decision on it counts.
    expect(res.headers.has("Set-Cookie")).toBe(false);
  });
});

describe("a Hydra that takes a call and never answers", () => {
  const page = `?consent_challenge=${CHALLENGE}`;
  const decide = (decision: string) =>
    handleConsentDecision(
      decisionReq({
        consent_challenge: CHALLENGE,
        decision,
        csrf_token: csrf(),
      }),
    );

  it("says so on the page, which can be tried again", async () => {
    mockUpstreams({ lookupBody: consentRequest() });
    withholdAnswers("/auth/requests/consent");
    expect(await handleConsent(req(page))).toEqual({
      errorCode: "provider_unavailable",
    });
  });

  it.each(["approve", "deny"])(
    "leads %s to that page and decides nothing",
    async (decision) => {
      const calls = mockUpstreams({ lookupBody: consentRequest() });
      withholdAnswers("/auth/requests/consent");
      const res = await decide(decision);
      expect(res.status).toBe(303);
      expect(await handleConsent(req(localLocation(res).search))).toEqual({
        errorCode: "provider_unavailable",
      });
      expect([...accepts(calls), ...rejects(calls)]).toHaveLength(0);
    },
  );

  // Hydra may have taken it, so only the person sends it again.
  it.each([
    ["approve", "/consent/accept", "https://oauth.bex.co/continue"],
    ["deny", "/consent/reject", "https://oauth.bex.co/denied"],
  ])(
    "sends %s once, says it did not complete, and takes the next one",
    async (decision, path, next) => {
      const sent = mockUpstreams({ lookupBody: consentRequest() });
      withholdAnswers(path);
      const res = await decide(decision);
      expect(sent.filter(({ url }) => url.includes(path))).toHaveLength(1);
      expect(grantReports(sent)).toHaveLength(0);
      expect(res.headers.has("Set-Cookie")).toBe(false);

      mockUpstreams({ lookupBody: consentRequest() });
      expect(await handleConsent(req(localLocation(res).search))).toMatchObject(
        { challenge: CHALLENGE, retryAfterFailure: true },
      );
      expect((await decide(decision)).headers.get("Location")).toBe(next);
    },
  );

  it.each([
    ["an accept", "/consent/accept", true],
    ["a refusal", "/consent/reject", false],
  ])(
    "sends %s with no page once, and offers to try again",
    async (_, path, verified) => {
      const calls = mockUpstreams({
        lookupBody: consentRequest({ skip: true }),
        claimsBody: { ...VERIFIED_CLAIMS, email_verified: verified },
      });
      withholdAnswers(path);
      expect(await handleConsent(req(page))).toEqual({
        errorCode: "provider_unavailable",
      });
      expect(calls.filter(({ url }) => url.includes(path))).toHaveLength(1);
    },
  );

  it("asks again when it does not say what was approved before", async () => {
    const calls = mockUpstreams({
      lookupBody: consentRequest({ skip: true }),
    });
    withholdAnswers("/auth/sessions/consent");
    expectAskedAgain(await handleConsent(req(page)), calls);
  });
});

// w1/m66 F8: the gate documented itself as enforcing S256 but only checked that
// a code_challenge parameter existed, so `plain` (and an omitted method, which
// RFC 7636 defines AS plain) reached consent acceptance. Both entry points must
// refuse anything that is not exactly one S256 challenge — a downgrade here
// removes the protection an intercepted authorization request relies on.
// w4/m454: an accepted consent that grants a third-party client access is
// reported to bex-api, which records Render's GrantOAuthAccessEvent in each of
// the member's workspaces after checking Hydra itself.
describe("grant report (GrantOAuthAccessEvent, w4/m454)", () => {
  const approve = {
    consent_challenge: CHALLENGE,
    decision: "approve",
    csrf_token: csrf(),
  };

  it("reports an approval with the member's cookie, the client id and the consent's id", async () => {
    const calls = mockUpstreams({
      lookupBody: consentRequest({ consent_request_id: "consent-1" }),
    });

    const res = await handleConsentDecision(
      decisionReq(approve, {
        headers: {
          "user-agent": "Mozilla/5.0 (member browser)",
          "true-client-ip": "198.51.100.23",
        },
      }),
    );

    expect(res.status).toBe(303);
    expect(res.headers.get("Location")).toBe("https://oauth.bex.co/continue");
    const reports = grantReports(calls);
    expect(reports).toHaveLength(1);
    expect(reports[0].init?.method).toBe("POST");
    // The cookie, and where the member is for the rows' source_ip and
    // user_agent (w9/m450), as an SSR query forwards them.
    const headers = new Headers(reports[0].init?.headers);
    expect(headers.get("cookie")).toBe("ory_kratos_session=live");
    expect(headers.get("user-agent")).toBe("Mozilla/5.0 (member browser)");
    expect(headers.get("true-client-ip")).toBe("198.51.100.23");
    expect(JSON.parse(reports[0].init?.body as string)).toEqual({
      clientId: "some-client",
      consentRequestId: "consent-1",
    });
    // Reported only once Hydra accepted: the report follows the accept.
    expect(calls.indexOf(reports[0])).toBeGreaterThan(
      calls.indexOf(accepts(calls)[0]),
    );
  });

  it("reports nothing for a denial, a refused approval or a failed accept", async () => {
    const denied = mockUpstreams({ lookupBody: consentRequest() });
    await handleConsentDecision(decisionReq({ ...approve, decision: "deny" }));
    expect(grantReports(denied)).toHaveLength(0);

    const unverified = mockUpstreams({
      lookupBody: consentRequest(),
      claimsBody: { ...VERIFIED_CLAIMS, email_verified: false },
    });
    await handleConsentDecision(decisionReq(approve));
    expect(rejects(unverified)).toHaveLength(1);
    expect(grantReports(unverified)).toHaveLength(0);

    const failed = mockUpstreams({
      lookupBody: consentRequest(),
      acceptOk: false,
    });
    const res = await handleConsentDecision(decisionReq(approve));
    expect(res.status).toBe(303);
    expect(localLocation(res).searchParams.get("retry")).toBe("1");
    expect(grantReports(failed)).toHaveLength(0);
  });

  it("repeats the report until Hydra lists the consent", async () => {
    vi.useFakeTimers();
    try {
      const opts = { lookupBody: consentRequest(), grantStatus: 404 };
      const calls = mockUpstreams(opts);
      const res = await handleConsentDecision(decisionReq(approve));
      // The redirect, which is what makes Hydra list it, is already on its way.
      expect(res.status).toBe(303);
      await vi.advanceTimersByTimeAsync(3_000);
      expect(grantReports(calls)).toHaveLength(3);

      opts.grantStatus = 204;
      await vi.advanceTimersByTimeAsync(60_000);
      expect(grantReports(calls)).toHaveLength(4);
    } finally {
      vi.useRealTimers();
    }
  });

  describe("when bex-api does not record it at once", () => {
    let warn: ReturnType<typeof vi.spyOn>;
    beforeEach(() => {
      vi.useFakeTimers();
      warn = vi.spyOn(console, "warn").mockImplementation(() => {});
      // On the fake clock, which the platform's own deadlines do not follow.
      vi.spyOn(AbortSignal, "timeout").mockImplementation((ms) => {
        const deadline = new AbortController();
        setTimeout(
          () => deadline.abort(new DOMException("timed out", "TimeoutError")),
          ms,
        );
        return deadline.signal;
      });
    });
    afterEach(() => {
      vi.restoreAllMocks();
      vi.useRealTimers();
    });

    it.each<[string, (number | "none")[]]>([
      ["an outage", [503, 204]],
      ["a rate limit", [429, 204]],
      ["an attempt with no answer", ["none", 204]],
      ["each in turn", [404, "none", 503, 204]],
    ])("repeats the report after %s", async (_, grantAnswers) => {
      const sent = grantAnswers.length;
      const calls = mockUpstreams({
        lookupBody: consentRequest(),
        grantAnswers,
        grantStatus: 500,
      });
      await handleConsentDecision(decisionReq(approve));
      await vi.advanceTimersByTimeAsync(300_000);
      expect(grantReports(calls)).toHaveLength(sent);
      expect(warn).not.toHaveBeenCalled();
    });

    it.each([
      ["a consent Hydra never lists", { grantStatus: 404 }],
      ["an outage that lasts", { grantStatus: 503 }],
      ["a bex-api out of reach", { grantUnreachable: true }],
    ])("sends the member on and gives up on %s", async (_, opts) => {
      const calls = mockUpstreams({ lookupBody: consentRequest(), ...opts });
      const res = await handleConsentDecision(decisionReq(approve));
      expect(res.status).toBe(303);
      expect(res.headers.get("Location")).toBe("https://oauth.bex.co/continue");
      expect(grantReports(calls)).toHaveLength(1);
      await vi.advanceTimersByTimeAsync(300_000);
      expect(grantReports(calls)).toHaveLength(6);
      expect(warn).toHaveBeenCalledOnce();
    });

    it.each([400, 401, 403])(
      "does not repeat a report refused with %i",
      async (grantStatus) => {
        const calls = mockUpstreams({
          lookupBody: consentRequest(),
          grantStatus,
        });
        await handleConsentDecision(decisionReq(approve));
        await vi.advanceTimersByTimeAsync(300_000);
        expect(grantReports(calls)).toHaveLength(1);
        expect(warn).toHaveBeenCalledOnce();
      },
    );

    it("sends every repeat as the member approved it", async () => {
      const calls = mockUpstreams({
        lookupBody: consentRequest({ consent_request_id: "consent-1" }),
        grantStatus: 404,
      });
      const request = decisionReq(approve);
      await handleConsentDecision(request);
      request.headers.set("cookie", "ory_kratos_session=later");
      await vi.advanceTimersByTimeAsync(300_000);
      const sent = grantReports(calls).map(({ init }) => [
        new Headers(init?.headers).get("cookie"),
        init?.body,
      ]);
      expect(sent).toHaveLength(6);
      expect(new Set(sent.map(String)).size).toBe(1);
      expect(sent[0][0]).toBe("ory_kratos_session=live");
    });

    describe("a member's reports at one time", () => {
      const OTHER = "identity-other";
      const approveAs = async (member: string, times: number) => {
        const calls = mockUpstreams({
          lookupBody: consentRequest({ subject: member }),
          sessionBody: session(member),
          grantStatus: 404,
        });
        for (let i = 0; i < times; i++) {
          const res = await handleConsentDecision(
            decisionReq({
              ...approve,
              csrf_token: csrf(CHALLENGE, session(member).id),
            }),
          );
          // Every approval counts, reported or not.
          expect(res.status).toBe(303);
          expect(res.headers.get("Location")).toBe(
            "https://oauth.bex.co/continue",
          );
        }
        expect(accepts(calls)).toHaveLength(times);
        return grantReports(calls).length;
      };

      const allEnd = () => vi.advanceTimersByTimeAsync(300_000);
      // The count outlives a test: leave none running.
      afterEach(allEnd);

      it("are at most ten, and one more is logged instead", async () => {
        expect(await approveAs(SUBJECT, 10)).toBe(10);
        expect(warn).not.toHaveBeenCalled();
        expect(await approveAs(SUBJECT, 1)).toBe(0);
        expect(warn).toHaveBeenCalledOnce();
      });

      it("leave another member's approval its report", async () => {
        await approveAs(SUBJECT, 11);
        expect(await approveAs(OTHER, 1)).toBe(1);
      });

      it("make room for new ones as they end", async () => {
        await approveAs(SUBJECT, 11);
        await allEnd();
        expect(await approveAs(SUBJECT, 11)).toBe(10);
      });
    });
  });

  it("reports nothing for a remembered consent or a platform client", async () => {
    const remembered = mockUpstreams({
      lookupBody: consentRequest({ skip: true }),
    });
    const res = await handleConsent(req(`?consent_challenge=${CHALLENGE}`));
    expect((res as Response).status).toBe(302);
    expect(accepts(remembered)).toHaveLength(1);
    expect(grantReports(remembered)).toHaveLength(0);

    const platform = mockUpstreams({
      lookupBody: consentRequest({
        client: {
          client_id: "429024F5E608930E2A65EF92591A25CC",
          skip_consent: true,
        },
      }),
    });
    await handleConsent(req(`?consent_challenge=${CHALLENGE}`));
    expect(accepts(platform)).toHaveLength(1);
    expect(grantReports(platform)).toHaveLength(0);
  });

  it("reports an operator-trusted third-party client's first headless grant", async () => {
    process.env.OAUTH_TRUSTED_CLIENTS = "some-client";
    const calls = mockUpstreams({ lookupBody: consentRequest() });

    const res = await handleConsent(req(`?consent_challenge=${CHALLENGE}`));

    expect((res as Response).status).toBe(302);
    expect((res as Response).headers.get("Location")).toBe(
      "https://oauth.bex.co/continue",
    );
    expect(grantReports(calls)).toHaveLength(1);
  });
});

describe("PKCE S256 enforcement (w1/m66 F8)", () => {
  // An https callback, so a skippable consent is accepted headless once PKCE
  // passes.
  const authorize =
    "https://oauth.bex.co/oauth2/auth?response_type=code&client_id=some-client&redirect_uri=https%3A%2F%2Fagent.example%2Fcb";
  const approve = {
    consent_challenge: CHALLENGE,
    decision: "approve",
    csrf_token: csrf(),
  };

  const refused: Array<[string, string]> = [
    ["plain", `${authorize}&code_challenge=abc&code_challenge_method=plain`],
    ["omitted method (RFC 7636 => plain)", `${authorize}&code_challenge=abc`],
    [
      "lowercase s256",
      `${authorize}&code_challenge=abc&code_challenge_method=s256`,
    ],
    // %20, not a literal space: the WHATWG URL parser strips trailing spaces
    // from the input string, so a literal one would never reach the check.
    [
      "trailing whitespace in the method",
      `${authorize}&code_challenge=abc&code_challenge_method=S256%20`,
    ],
    [
      "duplicated method",
      `${authorize}&code_challenge=abc&code_challenge_method=S256&code_challenge_method=plain`,
    ],
    [
      "duplicated challenge",
      `${authorize}&code_challenge=abc&code_challenge=def&code_challenge_method=S256`,
    ],
    [
      "empty challenge",
      `${authorize}&code_challenge=&code_challenge_method=S256`,
    ],
    [
      "unknown method",
      `${authorize}&code_challenge=abc&code_challenge_method=SHA256`,
    ],
    ["unparseable authorize URL", "not-a-url"],
  ];

  for (const [label, request_url] of refused) {
    it(`refuses ${label} on the headless/trusted path`, async () => {
      const calls = mockUpstreams({
        // skip: true would auto-accept — prove the PKCE gate runs first.
        lookupBody: consentRequest({ request_url, skip: true }),
      });
      const res = await handleConsent(req(`?consent_challenge=${CHALLENGE}`));
      // Renders inside AuthPageShell (w10/m8 t002) rather than a bare Response.
      expect(res).toEqual({ errorCode: "pkce_required" });
      expect(accepts(calls)).toHaveLength(0);
    });

    it(`refuses ${label} on the human-decision path`, async () => {
      const calls = mockUpstreams({
        lookupBody: consentRequest({ request_url }),
      });
      const res = await handleConsentDecision(decisionReq(approve));
      // A POST failure redirects back to the GET endpoint with the error code
      // (w10/m8 t002) so it renders inside AuthPageShell there.
      expect(res.status).toBe(303);
      const location = localLocation(res);
      expect(location.pathname).toBe("/auth/consent");
      expect(location.searchParams.get("consent_error")).toBe("pkce_required");
      expect(location.searchParams.get("consent_challenge")).toBe(CHALLENGE);
      expect(accepts(calls)).toHaveLength(0);
    });
  }

  it("still accepts an exact S256 request on both paths", async () => {
    const request_url = `${authorize}&code_challenge=abc&code_challenge_method=S256`;
    const headless = mockUpstreams({
      lookupBody: consentRequest({ request_url, skip: true }),
    });
    const res = await handleConsent(req(`?consent_challenge=${CHALLENGE}`));
    expect((res as Response).status).toBe(302);
    expect(accepts(headless)).toHaveLength(1);

    const human = mockUpstreams({
      lookupBody: consentRequest({ request_url }),
    });
    const decided = await handleConsentDecision(decisionReq(approve));
    expect(decided.status).toBe(303);
    expect(accepts(human)).toHaveLength(1);
  });

  it("keeps the RFC 8628 device exception (the official Render CLI login)", async () => {
    const calls = mockUpstreams({
      lookupBody: consentRequest({
        request_url:
          "https://oauth.bex.co/oauth2/device/verify?device_verifier=v&client_id=429024F5E608930E2A65EF92591A25CC",
      }),
    });
    const view = await handleConsent(req(`?consent_challenge=${CHALLENGE}`));
    expect(view).not.toBeInstanceOf(Response);
    expect(accepts(calls)).toHaveLength(0);
  });
});

// Every authorize parameter the consent reads is one Hydra read too. A query
// that Go's url.ParseQuery would not read as URLSearchParams does, a request
// object, or a request that names no client is refused on both paths, for a
// platform app, an agent and a confidential client alike, before anything is
// accepted.
describe("an authorize request read as Hydra read it", () => {
  const MCP = "https://api.bex.co/mcp";
  const S256 = "code_challenge_method=S256";
  const HTTPS_CB = encodeURIComponent("https://x.example/cb");
  /** Each client as auth-bootstrap-client.sh seeds it, the request its app
   * makes, and how that request goes: a page or an accept with none. */
  const clients = {
    "bex-mobile": {
      client: {
        client_id: "bex-mobile",
        client_name: "bex mobile",
        token_endpoint_auth_method: "none",
        skip_consent: true,
        redirect_uris: ["co.bex.mobile:/oauth2redirect"],
        audience: [MCP],
      },
      skip: false,
      redirect: encodeURIComponent("co.bex.mobile:/oauth2redirect"),
      readable: "page",
    },
    // An approval Hydra remembers, to an https callback.
    zed: {
      client: {
        client_id: "zed",
        client_name: "Zed",
        token_endpoint_auth_method: "none",
        skip_consent: false,
        audience: [MCP],
      },
      skip: true,
      redirect: HTTPS_CB,
      readable: "accepted",
    },
    "bex-obs": {
      client: {
        client_id: "bex-obs",
        client_name: "bex observability",
        token_endpoint_auth_method: "client_secret_basic",
        skip_consent: true,
      },
      skip: false,
      redirect: HTTPS_CB,
      readable: "accepted",
    },
  } as const;
  type ClientId = keyof typeof clients;

  const consentOf = (id: ClientId, query: string, skip: boolean) =>
    consentRequest({
      client: clients[id].client,
      skip,
      request_url: `https://oauth.bex.co/oauth2/auth?response_type=code&state=s1&${query}`,
    });

  /** The authorize query of each case, for the client `id`. */
  const unreadable: Array<[string, (id: string) => string]> = [
    [
      "a malformed escape in redirect_uri and code_challenge",
      (id) =>
        `client_id=${id}&redirect_uri=${HTTPS_CB}%zz&code_challenge=abc%zz&${S256}`,
    ],
    [
      "a malformed escape in code_challenge",
      (id) => `client_id=${id}&code_challenge=abc%zz&${S256}`,
    ],
    [
      "a trailing % in code_challenge",
      (id) => `client_id=${id}&code_challenge=abc%&${S256}`,
    ],
    [
      "a short escape in code_challenge",
      (id) => `client_id=${id}&code_challenge=abc%2&${S256}`,
    ],
    [
      "a semicolon in code_challenge",
      (id) => `client_id=${id}&code_challenge=abc;x&${S256}`,
    ],
    [
      "a malformed escape in redirect_uri",
      (id) =>
        `client_id=${id}&redirect_uri=${HTTPS_CB}%zz&code_challenge=abc&${S256}`,
    ],
    [
      "a semicolon in redirect_uri",
      (id) =>
        `client_id=${id}&redirect_uri=${HTTPS_CB};x&code_challenge=abc&${S256}`,
    ],
    [
      "a malformed escape in resource",
      (id) =>
        `client_id=${id}&redirect_uri=${HTTPS_CB}&code_challenge=abc&${S256}&resource=${encodeURIComponent(MCP)}%zz`,
    ],
    [
      "a semicolon in resource",
      (id) =>
        `client_id=${id}&redirect_uri=${HTTPS_CB}&code_challenge=abc&${S256}&resource=${encodeURIComponent(MCP)};x`,
    ],
    [
      "a control character",
      (id) =>
        `client_id=${id}&redirect_uri=${HTTPS_CB}&code_challenge=abc&code_challenge_\nmethod=S256`,
    ],
    [
      "a fragment",
      (id) =>
        `client_id=${id}&redirect_uri=${HTTPS_CB}&code_challenge=abc&${S256}#x`,
    ],
    [
      "a request object",
      (id) =>
        `client_id=${id}&redirect_uri=${HTTPS_CB}&code_challenge=abc&${S256}&request=eyJhbGciOi`,
    ],
    [
      "a request_uri",
      (id) =>
        `client_id=${id}&redirect_uri=${HTTPS_CB}&code_challenge=abc&${S256}&request_uri=urn%3Aexample`,
    ],
    [
      "no client_id",
      () => `redirect_uri=${HTTPS_CB}&code_challenge=abc&${S256}`,
    ],
  ];

  describe.each(Object.keys(clients) as ClientId[])("%s", (id) => {
    it("goes on as before when the request is well formed", async () => {
      const { skip, redirect, readable } = clients[id];
      const calls = mockUpstreams({
        lookupBody: consentOf(
          id,
          `client_id=${id}&redirect_uri=${redirect}&code_challenge=abc&${S256}`,
          skip,
        ),
      });
      const res = await handleConsent(req(`?consent_challenge=${CHALLENGE}`));
      if (readable === "page") {
        expect(res).toMatchObject({ clientId: id, remembered: false });
        expect(accepts(calls)).toHaveLength(0);
      } else {
        expect((res as Response).status).toBe(302);
        expect(accepts(calls)).toHaveLength(1);
      }
    });

    it.each(unreadable)(
      "refuses %s with no page and no accept",
      async (_what, query) => {
        const calls = mockUpstreams({
          lookupBody: consentOf(id, query(id), clients[id].skip),
        });
        const res = await handleConsent(req(`?consent_challenge=${CHALLENGE}`));
        expect(res).toEqual({ errorCode: "pkce_required" });
        expect([...accepts(calls), ...rejects(calls)]).toHaveLength(0);
      },
    );

    it.each(unreadable)("refuses an approve of %s", async (_what, query) => {
      const calls = mockUpstreams({
        lookupBody: consentOf(id, query(id), false),
      });
      const res = await handleConsentDecision(
        decisionReq({
          consent_challenge: CHALLENGE,
          decision: "approve",
          csrf_token: csrf(),
        }),
      );
      expect(res.status).toBe(303);
      const location = localLocation(res);
      expect(location.pathname).toBe("/auth/consent");
      expect(location.searchParams.get("consent_error")).toBe("pkce_required");
      expect([...accepts(calls), ...rejects(calls)]).toHaveLength(0);
    });
  });
});

// docs/ADR088-platform-observability-ui.md §4: for a client listed in
// OAUTH_OPS_CLIENTS (Grafana at obs.bex.co), authentication alone must never
// become access — Kratos is the CUSTOMER identity pool. Membership in the
// pinned ops workspace, in a sign-in that workspace admits, is resolved through
// bex-api's server-only role verb before ANY accept, including the trusted/skip headless path the skip_consent
// Grafana registration actually takes, and both entry points run the one
// shared resolveOpsGate so the policy cannot drift between them.
describe("ops-workspace gate (ADR088 §4)", () => {
  const OPS_CLIENT = "bex-obs";
  const OPS_TOKEN = "ops-verb-token";
  const DENIED = "https://oauth.bex.co/denied";

  const member = (role: string) => ({
    member: true,
    role,
    email: "operator@bex.co",
    name: "Op Erator",
  });

  /** Grafana's consent request as ADR088 §3 registers it: identity-only
   * scopes, no access-token audience, skip_consent (the headless path). Tests
   * for the human POST path override skip_consent to false. */
  const opsConsent = (overrides: Record<string, unknown> = {}) =>
    consentRequest({
      requested_scope: ["openid", "profile", "email"],
      requested_access_token_audience: [],
      client: {
        client_id: OPS_CLIENT,
        client_name: "bex Observability",
        skip_consent: true,
      },
      ...overrides,
    });

  /** The same client on the human path: not trusted, so the GET renders the
   * consent card and the decision arrives via POST. */
  const opsConsentHuman = (overrides: Record<string, unknown> = {}) =>
    opsConsent({
      client: {
        client_id: OPS_CLIENT,
        client_name: "bex Observability",
        skip_consent: false,
      },
      ...overrides,
    });

  const approve = {
    consent_challenge: CHALLENGE,
    decision: "approve",
    csrf_token: csrf(),
  };

  const opsCalls = (calls: { url: string; init?: RequestInit }[]) =>
    calls.filter((c) => c.url.startsWith(OPS_ROLE_URL));

  beforeEach(() => {
    process.env.OAUTH_OPS_CLIENTS = OPS_CLIENT;
    process.env.BEX_OPS_ROLE_URL = OPS_ROLE_URL;
    process.env.BEX_OPS_ROLE_TOKEN = OPS_TOKEN;
  });

  const roleClaims: Array<[string, string]> = [
    ["admin", "GrafanaAdmin"],
    ["developer", "Editor"],
    ["viewer", "Viewer"],
  ];

  for (const [role, opsRole] of roleClaims) {
    it(`accepts an ops-workspace ${role} headlessly with ops_role=${opsRole} + identity claims`, async () => {
      const calls = mockUpstreams({
        lookupBody: opsConsent(),
        opsBody: member(role),
      });
      const res = await handleConsent(req(`?consent_challenge=${CHALLENGE}`));
      expect((res as Response).status).toBe(302);
      expect((res as Response).headers.get("Location")).toBe(
        "https://oauth.bex.co/continue",
      );
      const body = JSON.parse(accepts(calls)[0].init?.body as string);
      expect(body.session).toEqual({
        id_token: {
          email: "operator@bex.co",
          name: "Op Erator",
          ops_role: opsRole,
        },
        ...PASSWORD_SIGN_IN,
      });
      expect(rejects(calls)).toHaveLength(0);
    });

    it(`accepts an ops-workspace ${role} on the human approve path with the same claims`, async () => {
      const calls = mockUpstreams({
        lookupBody: opsConsentHuman(),
        opsBody: member(role),
      });
      const res = await handleConsentDecision(decisionReq(approve));
      expect(res.status).toBe(303);
      expect(res.headers.get("Location")).toBe("https://oauth.bex.co/continue");
      const body = JSON.parse(accepts(calls)[0].init?.body as string);
      expect(body.session).toEqual({
        id_token: {
          email: "operator@bex.co",
          name: "Op Erator",
          ops_role: opsRole,
        },
        ...PASSWORD_SIGN_IN,
      });
      expect(rejects(calls)).toHaveLength(0);
    });
  }

  it("asks about consent.subject with the static bearer — never the request cookie", async () => {
    const calls = mockUpstreams({
      lookupBody: opsConsent(),
      opsBody: member("admin"),
    });
    await handleConsent(req(`?consent_challenge=${CHALLENGE}`));
    const verb = opsCalls(calls)[0];
    expect(new URL(verb.url).searchParams.get("subject")).toBe(SUBJECT);
    const headers = new Headers(verb.init?.headers);
    expect(headers.get("authorization")).toBe(`Bearer ${OPS_TOKEN}`);
    expect(headers.has("cookie")).toBe(false);
  });

  // The verb is asked about the subject's own sign-in, which only their session
  // in this browser can tell. A member who has just signed out to sign in
  // another way has none: they sign in first.
  it("asks nothing without the subject's own session, and grants nothing", async () => {
    const signedOut = mockUpstreams({
      lookupBody: opsConsent(),
      opsBody: member("admin"),
    });
    const login = localLocation(
      (await handleConsent(
        req(`?consent_challenge=${CHALLENGE}`, null),
      )) as Response,
    );
    expect(login.pathname).toBe("/auth/login");
    expect(opsCalls(signedOut)).toHaveLength(0);
    expect(accepts(signedOut)).toHaveLength(0);

    const another = mockUpstreams({
      lookupBody: opsConsent(),
      opsBody: member("admin"),
      sessionBody: session("another-identity"),
    });
    expect(
      await handleConsent(req(`?consent_challenge=${CHALLENGE}`)),
    ).toMatchObject({ errorCode: "wrong_user" });
    await handleConsentDecision(decisionReq(approve));
    expect(opsCalls(another)).toHaveLength(0);
    expect(accepts(another)).toHaveLength(0);
  });

  // The verb's side of the same rows runs the real handler and sign-in gate
  // (lego/backend/internal/opsrole/opsrole_test.go).
  describe("the workspace's sign-in requirements", () => {
    const VECTORS = readRepoVectors<{
      name: string;
      methods: { method: string; provider?: string }[];
      signIn: string;
      status: number;
      answer?: { member: boolean; role?: string; refusal?: string };
    }>("lego/backend/internal/opsrole/testdata/ops-role-vectors.json");
    const WHAT_TO_DO: Record<string, string> = {
      WORKSPACE_2FA_REQUIRED:
        "Turn on two-factor authentication in your bex account settings, then sign in again",
      WORKSPACE_GOOGLE_LOGIN_REQUIRED:
        "Sign in to bex with the Google account of your email address, or connect it in your bex account settings, then try again",
      WORKSPACE_LOGIN_METHOD_REQUIRED:
        "Sign out of bex, sign in with your email and password, then try again",
    };
    const paths = [
      [
        "headless",
        opsConsent(),
        () => handleConsent(req(`?consent_challenge=${CHALLENGE}`)),
      ],
      [
        "approved on the page",
        opsConsentHuman(),
        () => handleConsentDecision(decisionReq(approve)),
      ],
    ] as const;

    describe.each(paths)("%s", (_, lookupBody, consentTo) => {
      it.each(VECTORS.map((row) => [row.name, row] as const))(
        "%s",
        async (_, { methods, signIn, status, answer }) => {
          const calls = mockUpstreams({
            lookupBody,
            sessionBody: session(SUBJECT, methods),
            opsBody: answer ?? { error: "unavailable" },
            opsStatus: status,
          });
          const res = (await consentTo()) as Response;

          const asked = opsCalls(calls).map((c) =>
            Object.fromEntries(new URL(c.url).searchParams),
          );
          expect(asked).toEqual([{ subject: SUBJECT, sign_in: signIn }]);
          if (answer?.role) {
            expect(rejects(calls)).toHaveLength(0);
            expect(acceptBody(calls).session).toMatchObject({
              id_token: { ops_role: "GrafanaAdmin" },
              access_token: { bex_sign_in: signIn },
            });
            return;
          }
          expect(accepts(calls)).toHaveLength(0);
          expect(res.headers.get("Location")).toBe(DENIED);
          const description = answer?.refusal
            ? WHAT_TO_DO[answer.refusal]
            : "The user denied the request";
          expect(description, `unmapped ${answer?.refusal}`).toBeDefined();
          expect(rejectBody(calls)).toEqual({
            error: "access_denied",
            error_description: description,
          });
        },
      );
    });

    it("denies a refusal it has no words for", async () => {
      const calls = mockUpstreams({
        lookupBody: opsConsent(),
        opsBody: { member: false, refusal: "WORKSPACE_NEW_RULE" },
      });
      await handleConsent(req(`?consent_challenge=${CHALLENGE}`));
      expect(accepts(calls)).toHaveLength(0);
      expect(rejectBody(calls)).toEqual({
        error: "access_denied",
        error_description: "The user denied the request",
      });
    });
  });

  // contributor and billing are real members-model roles (ADR024) that grant
  // nothing here — a role outside the mapping is a deny, not a fallback.
  for (const role of ["contributor", "billing"]) {
    it(`rejects an ops-workspace ${role} with access_denied on the headless path`, async () => {
      const calls = mockUpstreams({
        lookupBody: opsConsent(),
        opsBody: member(role),
      });
      const res = await handleConsent(req(`?consent_challenge=${CHALLENGE}`));
      expect((res as Response).status).toBe(302);
      expect((res as Response).headers.get("Location")).toBe(DENIED);
      expect(accepts(calls)).toHaveLength(0);
      expect(rejects(calls)).toHaveLength(1);
      expect(JSON.parse(rejects(calls)[0].init?.body as string).error).toBe(
        "access_denied",
      );
    });

    it(`rejects an ops-workspace ${role} on the human approve path too`, async () => {
      const calls = mockUpstreams({
        lookupBody: opsConsentHuman(),
        opsBody: member(role),
      });
      const res = await handleConsentDecision(decisionReq(approve));
      expect(res.status).toBe(303);
      expect(res.headers.get("Location")).toBe(DENIED);
      expect(accepts(calls)).toHaveLength(0);
      expect(JSON.parse(rejects(calls)[0].init?.body as string).error).toBe(
        "access_denied",
      );
    });
  }

  it("rejects a non-member with access_denied even though Hydra says skip", async () => {
    const calls = mockUpstreams({
      lookupBody: opsConsent({ skip: true }),
      opsBody: { member: false },
    });
    const res = await handleConsent(req(`?consent_challenge=${CHALLENGE}`));
    expect((res as Response).status).toBe(302);
    expect((res as Response).headers.get("Location")).toBe(DENIED);
    expect(accepts(calls)).toHaveLength(0);
    expect(JSON.parse(rejects(calls)[0].init?.body as string).error).toBe(
      "access_denied",
    );
  });

  it("rejects a non-member on the human approve path", async () => {
    const calls = mockUpstreams({
      lookupBody: opsConsentHuman(),
      opsBody: { member: false },
    });
    const res = await handleConsentDecision(decisionReq(approve));
    expect(res.status).toBe(303);
    expect(res.headers.get("Location")).toBe(DENIED);
    expect(accepts(calls)).toHaveLength(0);
  });

  it("rejects when the role verb answers 500 (fail closed, never accept ungated)", async () => {
    const calls = mockUpstreams({
      lookupBody: opsConsent(),
      opsBody: member("admin"),
      opsStatus: 500,
    });
    const res = await handleConsent(req(`?consent_challenge=${CHALLENGE}`));
    expect((res as Response).headers.get("Location")).toBe(DENIED);
    expect(accepts(calls)).toHaveLength(0);
  });

  it("rejects when the role verb is unreachable (network failure)", async () => {
    const calls = mockUpstreams({
      lookupBody: opsConsent(),
      opsUnreachable: true,
    });
    const res = await handleConsent(req(`?consent_challenge=${CHALLENGE}`));
    expect((res as Response).headers.get("Location")).toBe(DENIED);
    expect(accepts(calls)).toHaveLength(0);
  });

  it("rejects a malformed verb body (member without a role/email/name is a failure)", async () => {
    const calls = mockUpstreams({
      lookupBody: opsConsent(),
      opsBody: { member: true },
    });
    const res = await handleConsent(req(`?consent_challenge=${CHALLENGE}`));
    expect((res as Response).headers.get("Location")).toBe(DENIED);
    expect(accepts(calls)).toHaveLength(0);
  });

  // Partial wiring is misconfiguration, and misconfiguration fails closed: a
  // listed ops client must never be accepted ungated just because the verb's
  // coordinates are missing.
  it("rejects when BEX_OPS_ROLE_URL is unset for a listed ops client", async () => {
    delete process.env.BEX_OPS_ROLE_URL;
    const calls = mockUpstreams({
      lookupBody: opsConsent(),
      opsBody: member("admin"),
    });
    const res = await handleConsent(req(`?consent_challenge=${CHALLENGE}`));
    expect((res as Response).headers.get("Location")).toBe(DENIED);
    expect(accepts(calls)).toHaveLength(0);
    expect(opsCalls(calls)).toHaveLength(0); // it never guessed at a URL
  });

  it("rejects when BEX_OPS_ROLE_TOKEN is unset for a listed ops client", async () => {
    // The verified-email gate shares this bearer and would reject first; turn
    // it off so the assertion proves the ops gate's own fail-closed check.
    process.env.BEX_REQUIRE_VERIFIED_EMAIL = "0";
    delete process.env.BEX_OPS_ROLE_TOKEN;
    const calls = mockUpstreams({
      lookupBody: opsConsent(),
      opsBody: member("admin"),
    });
    const res = await handleConsent(req(`?consent_challenge=${CHALLENGE}`));
    expect((res as Response).headers.get("Location")).toBe(DENIED);
    expect(accepts(calls)).toHaveLength(0);
    expect(opsCalls(calls)).toHaveLength(0); // no unauthenticated verb call
  });

  it("rejects when Hydra bound no subject to the challenge", async () => {
    process.env.BEX_REQUIRE_VERIFIED_EMAIL = "0"; // isolate the ops gate
    const calls = mockUpstreams({
      lookupBody: opsConsent({ subject: "" }),
      opsBody: member("admin"),
    });
    const res = await handleConsent(req(`?consent_challenge=${CHALLENGE}`));
    expect((res as Response).headers.get("Location")).toBe(DENIED);
    expect(accepts(calls)).toHaveLength(0);
    expect(opsCalls(calls)).toHaveLength(0);
  });

  // A client outside OAUTH_OPS_CLIENTS gets the pre-ADR088 accept body plus
  // only the sign-in stamp (w7/m465): no id_token claims, not even an empty
  // object, and its flow never touches (so never depends on) the ops verb.
  it("keeps a non-ops client's headless accept body free of ops claims, even with the verb down", async () => {
    const calls = mockUpstreams({
      lookupBody: consentRequest({ skip: true }),
      opsUnreachable: true,
    });
    const res = await handleConsent(req(`?consent_challenge=${CHALLENGE}`));
    expect((res as Response).status).toBe(302);
    const body = JSON.parse(accepts(calls)[0].init?.body as string);
    expect(body).toEqual({
      grant_scope: ["openid", "offline_access", "bex.read"],
      grant_access_token_audience: ["https://api.bex.co/mcp"],
      remember: true,
      remember_for: 0,
      session: PASSWORD_SIGN_IN,
    });
    expect(opsCalls(calls)).toHaveLength(0);
  });

  it("keeps a non-ops client's human approve unaffected by verb availability", async () => {
    const calls = mockUpstreams({
      lookupBody: consentRequest(),
      opsUnreachable: true,
    });
    const res = await handleConsentDecision(decisionReq(approve));
    expect(res.status).toBe(303);
    const body = JSON.parse(accepts(calls)[0].init?.body as string);
    expect(body.session).toEqual(PASSWORD_SIGN_IN);
    expect(opsCalls(calls)).toHaveLength(0);
  });
});

// docs/ADR075 D8 revision (2026-10-06, w2/m168): a human whose Kratos trait
// email is not verified can't use bex — including through an OAuth relying
// party. Consent resolves consent.subject through bex-api's identity-claims
// verb before the ops gate and before ANY accept, for every client class. A
// verb that is unwired, unreachable or malformed grants nothing, and is no word
// about the email: the request stays open.
describe("verified-email gate (ADR075 D8 revision, w2/m168)", () => {
  const DENIED = "https://oauth.bex.co/denied";
  const UNVERIFIED = { ...VERIFIED_CLAIMS, email_verified: false };
  const DESCRIPTION =
    "Verify your email address before signing in to other apps";

  const approve = {
    consent_challenge: CHALLENGE,
    decision: "approve",
    csrf_token: csrf(),
  };

  const claimsCalls = (calls: { url: string; init?: RequestInit }[]) =>
    calls.filter((c) => c.url.startsWith(CLAIMS_URL));
  const opsCalls = (calls: { url: string; init?: RequestInit }[]) =>
    calls.filter((c) => c.url.startsWith(OPS_ROLE_URL));

  /** Asserts a GET answered with a real Hydra reject carrying the
   * verification description — and that no accept was ever sent. */
  function expectVerificationReject(
    res: unknown,
    calls: { url: string; init?: RequestInit }[],
    status = 302,
  ) {
    expect(res).toBeInstanceOf(Response);
    expect((res as Response).status).toBe(status);
    expect((res as Response).headers.get("Location")).toBe(DENIED);
    expect(accepts(calls)).toHaveLength(0);
    expect(rejects(calls)).toHaveLength(1);
    const body = JSON.parse(rejects(calls)[0].init?.body as string);
    expect(body).toEqual({
      error: "access_denied",
      error_description: DESCRIPTION,
    });
  }

  it("rejects an unverified subject for a skip=true client (headless path)", async () => {
    const calls = mockUpstreams({
      lookupBody: consentRequest({ skip: true }),
      claimsBody: UNVERIFIED,
    });
    const res = await handleConsent(req(`?consent_challenge=${CHALLENGE}`));
    expectVerificationReject(res, calls);
  });

  it("rejects an unverified subject for a skip_consent client (desktop, CLI, a first-party RP)", async () => {
    const calls = mockUpstreams({
      lookupBody: consentRequest({
        client: { client_id: "first-party-rp", skip_consent: true },
        requested_scope: ["openid", "profile", "email"],
        requested_access_token_audience: [],
      }),
      claimsBody: UNVERIFIED,
    });
    // The headless path carries no dashboard cookie: the subject comes from
    // the challenge, never a session.
    const res = await handleConsent(
      req(`?consent_challenge=${CHALLENGE}`, null),
    );
    expectVerificationReject(res, calls);
    expect(new URL(claimsCalls(calls)[0].url).searchParams.get("subject")).toBe(
      SUBJECT,
    );
    expect(
      (claimsCalls(calls)[0].init?.headers as Record<string, string>)
        .Authorization,
    ).toBe(`Bearer ${VERB_TOKEN}`);
  });

  it("rejects an unverified subject for an OAUTH_TRUSTED_CLIENTS client", async () => {
    process.env.OAUTH_TRUSTED_CLIENTS = "some-client";
    const calls = mockUpstreams({
      lookupBody: consentRequest(),
      claimsBody: UNVERIFIED,
    });
    const res = await handleConsent(req(`?consent_challenge=${CHALLENGE}`));
    expectVerificationReject(res, calls);
  });

  it("rejects an unverified subject for a platform client", async () => {
    process.env.OAUTH_PLATFORM_CLIENTS = "bex-mobile";
    const calls = mockUpstreams({
      lookupBody: consentRequest({
        client: { client_id: "bex-mobile", skip_consent: true },
      }),
      claimsBody: UNVERIFIED,
    });
    const res = await handleConsent(req(`?consent_challenge=${CHALLENGE}`));
    expectVerificationReject(res, calls);
  });

  it("rejects an unverified ops-workspace admin before the ops verb is consulted", async () => {
    process.env.OAUTH_OPS_CLIENTS = "bex-obs";
    process.env.BEX_OPS_ROLE_URL = OPS_ROLE_URL;
    const calls = mockUpstreams({
      lookupBody: consentRequest({
        client: { client_id: "bex-obs", skip_consent: true },
        requested_scope: ["openid", "profile", "email"],
        requested_access_token_audience: [],
      }),
      claimsBody: UNVERIFIED,
      opsBody: {
        member: true,
        role: "admin",
        email: "operator@bex.co",
        name: "Op Erator",
      },
    });
    const res = await handleConsent(req(`?consent_challenge=${CHALLENGE}`));
    expectVerificationReject(res, calls);
    expect(opsCalls(calls)).toHaveLength(0);
  });

  it("rejects an unverified subject for a third-party client on GET (no consent card)", async () => {
    const calls = mockUpstreams({
      lookupBody: consentRequest(),
      claimsBody: UNVERIFIED,
    });
    const res = await handleConsent(req(`?consent_challenge=${CHALLENGE}`));
    expectVerificationReject(res, calls);
  });

  /** The challenge's own person, signed in here with an unverified email. */
  const unverifiedSession = (identityID = SUBJECT) => ({
    ...session(identityID),
    identity: {
      id: identityID,
      traits: { email: "dev@example.com" },
      verifiable_addresses: [{ value: "dev@example.com", verified: false }],
    },
  });

  it("sends the person to verification and back while the challenge is live", async () => {
    for (const overrides of [
      {},
      { client: { client_id: "bex-cli", skip_consent: true } },
    ]) {
      const calls = mockUpstreams({
        lookupBody: consentRequest(overrides),
        claimsBody: UNVERIFIED,
        sessionBody: unverifiedSession(),
      });
      const res = (await handleConsent(
        req(`?consent_challenge=${CHALLENGE}`),
      )) as Response;
      expect(res.status).toBe(302);
      const wall = localLocation(res);
      expect(wall.pathname).toBe("/auth/verification");
      expect(wall.searchParams.get("next")).toBe(
        `/auth/consent?consent_challenge=${CHALLENGE}`,
      );
      expect(accepts(calls)).toHaveLength(0);
      expect(rejects(calls)).toHaveLength(0);
    }
  });

  it("still answers the client when the browser is another person's", async () => {
    const calls = mockUpstreams({
      lookupBody: consentRequest(),
      claimsBody: UNVERIFIED,
      sessionBody: unverifiedSession("someone-else"),
    });
    const res = await handleConsent(req(`?consent_challenge=${CHALLENGE}`));
    expectVerificationReject(res, calls);
  });

  it("converts a third-party approve for an unverified subject into a reject (POST)", async () => {
    const calls = mockUpstreams({
      lookupBody: consentRequest(),
      claimsBody: UNVERIFIED,
    });
    const res = await handleConsentDecision(decisionReq(approve));
    expectVerificationReject(res, calls, 303);
  });

  it("keeps a deny click's own description and never consults the verb (POST)", async () => {
    const calls = mockUpstreams({
      lookupBody: consentRequest(),
      claimsBody: UNVERIFIED,
    });
    const res = await handleConsentDecision(
      decisionReq({ ...approve, decision: "deny" }),
    );
    expect(res.status).toBe(303);
    expect(accepts(calls)).toHaveLength(0);
    expect(
      JSON.parse(rejects(calls)[0].init?.body as string).error_description,
    ).toBe("The user denied the request");
    expect(claimsCalls(calls)).toHaveLength(0);
  });

  it("passes a verified subject through to the trusted accept (GET)", async () => {
    const calls = mockUpstreams({ lookupBody: consentRequest({ skip: true }) });
    const res = await handleConsent(req(`?consent_challenge=${CHALLENGE}`));
    expect((res as Response).headers.get("Location")).toBe(
      "https://oauth.bex.co/continue",
    );
    expect(claimsCalls(calls)).toHaveLength(1);
    expect(rejects(calls)).toHaveLength(0);
    // No id_token claims are stamped by this gate (only the sign-in is).
    expect(JSON.parse(accepts(calls)[0].init?.body as string).session).toEqual(
      PASSWORD_SIGN_IN,
    );
  });

  it("passes a verified subject through to the consent card and the approve (GET + POST)", async () => {
    mockUpstreams({ lookupBody: consentRequest() });
    const view = await handleConsent(req(`?consent_challenge=${CHALLENGE}`));
    expect(view).toMatchObject({ clientId: "some-client" });

    const calls = mockUpstreams({ lookupBody: consentRequest() });
    const res = await handleConsentDecision(decisionReq(approve));
    expect(res.headers.get("Location")).toBe("https://oauth.bex.co/continue");
    expect(accepts(calls)).toHaveLength(1);
  });

  // Fail closed: no way the verb can fail to answer is a grant. None says the
  // email is unverified either, so the app is told nothing.
  const failures: Array<
    [string, () => void, Parameters<typeof mockUpstreams>[0]]
  > = [
    ["the verb answers 503", () => {}, { claimsStatus: 503 }],
    ["the verb answers 401", () => {}, { claimsStatus: 401 }],
    ["the verb answers 400", () => {}, { claimsStatus: 400 }],
    ["the verb is unreachable", () => {}, { claimsUnreachable: true }],
    ["the verb returns non-JSON", () => {}, { claimsRaw: "<html>oops</html>" }],
    [
      "email_verified is not a boolean",
      () => {},
      { claimsBody: { ...VERIFIED_CLAIMS, email_verified: "true" } },
    ],
    [
      "email_verified is missing",
      () => {},
      { claimsBody: { email: "dev@example.com", name: "Dev" } },
    ],
    ["the body is JSON null", () => {}, { claimsRaw: "null" }],
    [
      "BEX_IDENTITY_CLAIMS_URL is unset",
      () => {
        delete process.env.BEX_IDENTITY_CLAIMS_URL;
      },
      {},
    ],
    [
      "BEX_OPS_ROLE_TOKEN is unset",
      () => {
        delete process.env.BEX_OPS_ROLE_TOKEN;
      },
      {},
    ],
    [
      "BEX_IDENTITY_CLAIMS_URL is unparseable",
      () => {
        process.env.BEX_IDENTITY_CLAIMS_URL = "not a url";
      },
      {},
    ],
  ];

  for (const [label, setup, opts] of failures) {
    it(`offers a retry to a trusted client's sign-in when ${label}`, async () => {
      setup();
      const calls = mockUpstreams({
        lookupBody: consentRequest({ skip: true }),
        ...opts,
      });
      const res = await handleConsent(req(`?consent_challenge=${CHALLENGE}`));
      expect(res).toEqual({ errorCode: "provider_unavailable" });
      expect([...accepts(calls), ...rejects(calls)]).toHaveLength(0);
    });

    it(`counts no approve when ${label}`, async () => {
      setup();
      const calls = mockUpstreams({ lookupBody: consentRequest(), ...opts });
      const res = await handleConsentDecision(decisionReq(approve));
      expect(res.status).toBe(303);
      const { pathname, search } = localLocation(res);
      expect(pathname).toBe("/auth/consent");
      // Unanswered: the next decision on it counts.
      expect(res.headers.has("Set-Cookie")).toBe(false);
      expect(await handleConsent(req(search))).toEqual({
        errorCode: "provider_unavailable",
      });
      expect([...accepts(calls), ...rejects(calls)]).toHaveLength(0);
    });
  }

  it("offers a retry when Hydra bound no subject, without calling the verb", async () => {
    const calls = mockUpstreams({
      lookupBody: consentRequest({ skip: true, subject: "" }),
    });
    const res = await handleConsent(req(`?consent_challenge=${CHALLENGE}`));
    expect(res).toEqual({ errorCode: "provider_unavailable" });
    expect([...accepts(calls), ...rejects(calls)]).toHaveLength(0);
    expect(claimsCalls(calls)).toHaveLength(0);
  });

  it("brings the page back once the verb answers, with a note after an approve", async () => {
    mockUpstreams({ lookupBody: consentRequest(), claimsStatus: 503 });
    const { search } = localLocation(
      await handleConsentDecision(decisionReq(approve)),
    );

    mockUpstreams({ lookupBody: consentRequest() });
    expect(await handleConsent(req(search))).toMatchObject({
      challenge: CHALLENGE,
      retryAfterFailure: true,
    });
  });

  describe("with prompt=none, or no session", () => {
    const silent = {
      request_url: `${consentRequest().request_url}&prompt=none`,
    };
    const DOWN = { claimsUnreachable: true };

    /** The app hears of the outage, and nothing about the email. */
    function expectNotChecked(
      res: unknown,
      calls: { url: string; init?: RequestInit }[],
    ) {
      expect((res as Response).headers.get("Location")).toBe(DENIED);
      expect(accepts(calls)).toHaveLength(0);
      expect(rejectBody(calls)).toEqual({
        error: "temporarily_unavailable",
        error_description:
          "bex could not check this account just now. Try again shortly",
      });
    }

    it.each<[string, Parameters<typeof mockUpstreams>[0]]>([
      ["the verb does not answer", DOWN],
      ["the session check fails", { sessionUnreachable: true }],
      ["neither answers", { ...DOWN, sessionUnreachable: true }],
    ])("tells a prompt=none client when %s", async (_, opts) => {
      const calls = mockUpstreams({
        lookupBody: consentRequest({ skip: true, ...silent }),
        ...opts,
      });
      const res = await handleConsent(req(`?consent_challenge=${CHALLENGE}`));
      expectNotChecked(res, calls);
    });

    it("tells the client of a browser with no session", async () => {
      const calls = mockUpstreams({ lookupBody: consentRequest(), ...DOWN });
      const res = await handleConsent(
        req(`?consent_challenge=${CHALLENGE}`, null),
      );
      expectNotChecked(res, calls);
    });

    it("keeps a device login, which has no client to tell, on the page", async () => {
      const calls = mockUpstreams({
        lookupBody: consentRequest({
          request_url:
            "https://oauth.bex.co/oauth2/device/verify?user_code=ABCD1234",
        }),
        ...DOWN,
      });
      const res = await handleConsent(
        req(`?consent_challenge=${CHALLENGE}`, null),
      );
      expect(res).toEqual({ errorCode: "provider_unavailable" });
      expect([...accepts(calls), ...rejects(calls)]).toHaveLength(0);
    });

    it("still tells a prompt=none client to verify an unverified email", async () => {
      const calls = mockUpstreams({
        lookupBody: consentRequest(silent),
        claimsBody: UNVERIFIED,
        sessionBody: unverifiedSession(),
      });
      const res = await handleConsent(req(`?consent_challenge=${CHALLENGE}`));
      expectVerificationReject(res, calls);
    });
  });

  it("answers provider_unavailable when the verification reject itself fails (GET)", async () => {
    const calls = mockUpstreams({
      lookupBody: consentRequest({ skip: true }),
      claimsBody: UNVERIFIED,
      rejectOk: false,
    });
    const res = await handleConsent(req(`?consent_challenge=${CHALLENGE}`));
    expect(res).toEqual({ errorCode: "provider_unavailable" });
    expect(accepts(calls)).toHaveLength(0);
  });

  it("bounces to the retry page when the verification reject fails (POST)", async () => {
    const calls = mockUpstreams({
      lookupBody: consentRequest(),
      claimsBody: UNVERIFIED,
      rejectOk: false,
    });
    const res = await handleConsentDecision(decisionReq(approve));
    expect(res.status).toBe(303);
    expect(localLocation(res).searchParams.has("retry")).toBe(true);
    expect(accepts(calls)).toHaveLength(0);
  });

  it('BEX_REQUIRE_VERIFIED_EMAIL="0" skips the gate entirely (GET + POST)', async () => {
    process.env.BEX_REQUIRE_VERIFIED_EMAIL = "0";
    delete process.env.BEX_IDENTITY_CLAIMS_URL;
    const headless = mockUpstreams({
      lookupBody: consentRequest({ skip: true }),
      claimsBody: UNVERIFIED,
    });
    const res = await handleConsent(req(`?consent_challenge=${CHALLENGE}`));
    expect((res as Response).headers.get("Location")).toBe(
      "https://oauth.bex.co/continue",
    );
    expect(claimsCalls(headless)).toHaveLength(0);

    const human = mockUpstreams({
      lookupBody: consentRequest(),
      claimsBody: UNVERIFIED,
    });
    const decided = await handleConsentDecision(decisionReq(approve));
    expect(decided.headers.get("Location")).toBe(
      "https://oauth.bex.co/continue",
    );
    expect(claimsCalls(human)).toHaveLength(0);
  });

  // Same parse as bex-api and the SSH gateway: only 0/false (any case) is off.
  it.each(["false", "FALSE"])(
    "treats BEX_REQUIRE_VERIFIED_EMAIL=%s as off, like bex-api",
    async (value) => {
      process.env.BEX_REQUIRE_VERIFIED_EMAIL = value;
      const calls = mockUpstreams({
        lookupBody: consentRequest({ skip: true }),
        claimsBody: UNVERIFIED,
      });
      const res = await handleConsent(req(`?consent_challenge=${CHALLENGE}`));
      expect((res as Response).headers.get("Location")).toBe(
        "https://oauth.bex.co/continue",
      );
      expect(claimsCalls(calls)).toHaveLength(0);
    },
  );

  it.each(["1", "true", "yes"])(
    "treats BEX_REQUIRE_VERIFIED_EMAIL=%s as on",
    async (value) => {
      process.env.BEX_REQUIRE_VERIFIED_EMAIL = value;
      const calls = mockUpstreams({
        lookupBody: consentRequest({ skip: true }),
        claimsBody: UNVERIFIED,
      });
      const res = await handleConsent(req(`?consent_challenge=${CHALLENGE}`));
      expectVerificationReject(res, calls);
    },
  );
});

// OAUTH_PROFILE_CLAIMS_CLIENTS (operator-registered first-party relying parties): the same
// identity-claims lookup the verified-email gate makes also supplies the
// id_token claims these clients need — scoped to what was requested, on both
// entry points, and never accepted without them.
describe("profile-claims clients", () => {
  const RP_CLIENT = "first-party-rp";

  const rpConsent = (overrides: Record<string, unknown> = {}) =>
    consentRequest({
      requested_scope: ["openid", "profile", "email"],
      requested_access_token_audience: [],
      client: {
        client_id: RP_CLIENT,
        client_name: "First-party app",
        skip_consent: true,
      },
      ...overrides,
    });

  const claimsCalls = (calls: { url: string; init?: RequestInit }[]) =>
    calls.filter((c) => c.url.startsWith(CLAIMS_URL));

  beforeEach(() => {
    process.env.OAUTH_PROFILE_CLAIMS_CLIENTS = RP_CLIENT;
  });

  it("stamps email, email_verified and name headlessly, from one lookup", async () => {
    const calls = mockUpstreams({ lookupBody: rpConsent() });
    const res = await handleConsent(req(`?consent_challenge=${CHALLENGE}`));
    expect((res as Response).status).toBe(302);
    expect((res as Response).headers.get("Location")).toBe(
      "https://oauth.bex.co/continue",
    );
    const body = JSON.parse(accepts(calls)[0].init?.body as string);
    expect(body.session).toEqual({
      id_token: VERIFIED_CLAIMS,
      ...PASSWORD_SIGN_IN,
    });
    expect(claimsCalls(calls)).toHaveLength(1);
    expect(new URL(claimsCalls(calls)[0].url).searchParams.get("subject")).toBe(
      SUBJECT,
    );
  });

  it("stamps the same claims on the human approve path", async () => {
    const calls = mockUpstreams({
      lookupBody: rpConsent({
        client: { client_id: RP_CLIENT, skip_consent: false },
      }),
    });
    const res = await handleConsentDecision(
      decisionReq({
        consent_challenge: CHALLENGE,
        decision: "approve",
        csrf_token: csrf(),
      }),
    );
    expect(res.status).toBe(303);
    const body = JSON.parse(accepts(calls)[0].init?.body as string);
    expect(body.session).toEqual({
      id_token: VERIFIED_CLAIMS,
      ...PASSWORD_SIGN_IN,
    });
  });

  it("stamps only the claims the requested scopes cover", async () => {
    const calls = mockUpstreams({
      lookupBody: rpConsent({ requested_scope: ["openid", "email"] }),
    });
    await handleConsent(req(`?consent_challenge=${CHALLENGE}`));
    const body = JSON.parse(accepts(calls)[0].init?.body as string);
    expect(body.session).toEqual({
      id_token: { email: VERIFIED_CLAIMS.email, email_verified: true },
      ...PASSWORD_SIGN_IN,
    });
  });

  it("still fetches claims when the verified-email gate is off", async () => {
    process.env.BEX_REQUIRE_VERIFIED_EMAIL = "0";
    const calls = mockUpstreams({
      lookupBody: rpConsent(),
      claimsBody: { ...VERIFIED_CLAIMS, email_verified: false },
    });
    await handleConsent(req(`?consent_challenge=${CHALLENGE}`));
    const body = JSON.parse(accepts(calls)[0].init?.body as string);
    expect(body.session).toEqual({
      id_token: { ...VERIFIED_CLAIMS, email_verified: false },
      ...PASSWORD_SIGN_IN,
    });
  });

  const failures: Array<[string, () => Parameters<typeof mockUpstreams>[0]]> = [
    [
      "the lookup has no email",
      () => ({ claimsBody: { ...VERIFIED_CLAIMS, email: "" } }),
    ],
    [
      "the lookup has no name key",
      () => ({
        claimsBody: { email: "dev@example.com", email_verified: true },
      }),
    ],
  ];
  for (const [why, opts] of failures) {
    it(`grants nothing and offers a retry when ${why}`, async () => {
      const calls = mockUpstreams({ lookupBody: rpConsent(), ...opts() });
      const res = await handleConsent(req(`?consent_challenge=${CHALLENGE}`));
      expect(res).toEqual({ errorCode: "provider_unavailable" });
      expect([...accepts(calls), ...rejects(calls)]).toHaveLength(0);
    });
  }

  it("does the same when the lookup fails with the gate off", async () => {
    process.env.BEX_REQUIRE_VERIFIED_EMAIL = "0";
    const calls = mockUpstreams({
      lookupBody: rpConsent(),
      claimsUnreachable: true,
    });
    const res = await handleConsent(req(`?consent_challenge=${CHALLENGE}`));
    expect(res).toEqual({ errorCode: "provider_unavailable" });
    expect([...accepts(calls), ...rejects(calls)]).toHaveLength(0);
  });

  it("leaves an unlisted client's accept body without id_token claims", async () => {
    const calls = mockUpstreams({ lookupBody: consentRequest({ skip: true }) });
    await handleConsent(req(`?consent_challenge=${CHALLENGE}`));
    const body = JSON.parse(accepts(calls)[0].init?.body as string);
    expect(body.session).toEqual(PASSWORD_SIGN_IN);
  });
});

// A consent accepted with no page needs the same session the page does.
describe("a consent with no page needs the subject's full session", () => {
  const OWES_2FA = {
    sessionStatus: 403,
    sessionBody: { error: { id: "session_aal2_required" } },
  };
  const PORTAL = { client_id: "bex-obs", skip_consent: true };
  const silent = `${consentRequest().request_url}&prompt=none`;
  const kinds: Array<[string, Record<string, unknown>]> = [
    ["a platform client", { client: PORTAL }],
    ["a remembered consent", { skip: true }],
  ];

  describe.each(kinds)("%s", (_, consent) => {
    it.each([
      ["no session", { sessionOk: false }, null],
      ["a session owing a second factor", OWES_2FA, "aal2"],
    ])("signs in first with %s, then comes back", async (_, opts, aal) => {
      const calls = mockUpstreams({
        lookupBody: consentRequest(consent),
        ...opts,
      });
      const res = await handleConsent(req(`?consent_challenge=${CHALLENGE}`));
      const login = localLocation(res as Response);
      expect(login.pathname).toBe("/auth/login");
      expect(login.searchParams.get("aal")).toBe(aal);
      expect(login.searchParams.get("next")).toBe(
        `/auth/consent?consent_challenge=${CHALLENGE}`,
      );
      expect([...accepts(calls), ...rejects(calls)]).toHaveLength(0);
    });

    it("refuses another person's session", async () => {
      const calls = mockUpstreams({
        lookupBody: consentRequest(consent),
        sessionBody: session("another-identity"),
      });
      expect(
        await handleConsent(req(`?consent_challenge=${CHALLENGE}`)),
      ).toMatchObject({ errorCode: "wrong_user" });
      expect([...accepts(calls), ...rejects(calls)]).toHaveLength(0);
    });

    it.each([
      ["no session", { sessionOk: false }],
      ["a session owing a second factor", OWES_2FA],
      [
        "another person's session",
        { sessionBody: session("another-identity") },
      ],
    ])("answers prompt=none with login_required for %s", async (_, opts) => {
      const calls = mockUpstreams({
        lookupBody: consentRequest({ ...consent, request_url: silent }),
        ...opts,
      });
      const res = await handleConsent(req(`?consent_challenge=${CHALLENGE}`));
      expect((res as Response).headers.get("Location")).toBe(
        "https://oauth.bex.co/denied",
      );
      expect(rejectBody(calls).error).toBe("login_required");
      expect(accepts(calls)).toHaveLength(0);
    });
  });
});

// w7/m465 t003: every accept stamps how the consenting browser session signed
// in, `session.access_token.bex_sign_in`, which bex-api reads from Hydra's
// introspection (`ext.bex_sign_in`) for the Google-login requirement. It is
// always the request's own session: no consent goes on without it.
describe("sign-in stamp (w7/m465)", () => {
  const whoamiCalls = (calls: { url: string; init?: RequestInit }[]) =>
    calls.filter((c) => c.url.includes("/sessions/whoami"));
  const GOOGLE = [
    { method: "password", aal: "aal1" },
    { method: "oidc", provider: "google", aal: "aal1" },
  ];

  it("stamps a headless accept from the request's own session", async () => {
    const calls = mockUpstreams({
      lookupBody: consentRequest({ skip: true }),
      sessionBody: session(SUBJECT, GOOGLE),
    });
    const res = await handleConsent(req(`?consent_challenge=${CHALLENGE}`));
    expect((res as Response).headers.get("Location")).toBe(
      "https://oauth.bex.co/continue",
    );
    expect(acceptBody(calls).session).toEqual({
      access_token: { bex_sign_in: "oidc:google" },
    });
    // Kratos was asked with the browser's cookie, never on another's behalf.
    expect(whoamiCalls(calls)).toHaveLength(1);
    expect(new Headers(whoamiCalls(calls)[0].init?.headers).get("cookie")).toBe(
      "ory_kratos_session=live",
    );
  });

  it("stamps the human approve from the session the decision already checked", async () => {
    const calls = mockUpstreams({
      lookupBody: consentRequest(),
      sessionBody: session(SUBJECT, GOOGLE),
    });
    const res = await handleConsentDecision(
      decisionReq({
        consent_challenge: CHALLENGE,
        decision: "approve",
        csrf_token: csrf(),
      }),
    );
    expect(res.status).toBe(303);
    expect(acceptBody(calls).session).toEqual({
      access_token: { bex_sign_in: "oidc:google" },
    });
    expect(whoamiCalls(calls)).toHaveLength(1);
  });

  // bex-api reads the same sessions the same way (core.SignInFromKratos,
  // lego/backend/internal/core/signin_test.go).
  it.each(
    readRepoVectors<{
      name: string;
      methods: { method: string; provider?: string }[];
      signIn: string;
    }>("lego/backend/internal/core/testdata/sign-in-vectors.json"),
  )(
    "reads a session that signed in with $name as $signIn",
    async ({ methods, signIn }) => {
      const calls = mockUpstreams({
        lookupBody: consentRequest({ skip: true }),
        sessionBody: session(SUBJECT, methods),
      });
      await handleConsent(req(`?consent_challenge=${CHALLENGE}`));
      expect(acceptBody(calls).session).toEqual({
        access_token: { bex_sign_in: signIn },
      });
    },
  );

  // w39/m3: a session check that failed grants nothing, on any path.
  it.each([
    ["answers 500", { sessionStatus: 500 }],
    ["is unreachable", { sessionUnreachable: true }],
  ])("grants nothing when whoami %s, and offers a retry", async (_, opts) => {
    const approve = {
      consent_challenge: CHALLENGE,
      decision: "approve",
      csrf_token: csrf(),
    };
    for (const skip of [true, false]) {
      const calls = mockUpstreams({
        lookupBody: consentRequest({ skip }),
        ...opts,
      });
      expect(
        await handleConsent(req(`?consent_challenge=${CHALLENGE}`)),
      ).toEqual({ errorCode: "session_unavailable" });
      const decided = await handleConsentDecision(decisionReq(approve));
      expect(localLocation(decided).searchParams.has("retry")).toBe(true);
      expect([...accepts(calls), ...rejects(calls)]).toHaveLength(0);
    }
  });

  it("keeps a profile-claims client's id_token claims beside the sign-in in one session", async () => {
    process.env.OAUTH_PROFILE_CLAIMS_CLIENTS = "first-party-rp";
    const calls = mockUpstreams({
      lookupBody: consentRequest({
        requested_scope: ["openid", "email"],
        requested_access_token_audience: [],
        client: { client_id: "first-party-rp", skip_consent: true },
      }),
      sessionBody: session(SUBJECT, GOOGLE),
    });
    await handleConsent(req(`?consent_challenge=${CHALLENGE}`));
    expect(acceptBody(calls).session).toEqual({
      id_token: { email: VERIFIED_CLAIMS.email, email_verified: true },
      access_token: { bex_sign_in: "oidc:google" },
    });
  });

  it("stamps nothing on a refusal: a reject carries no session", async () => {
    const calls = mockUpstreams({
      lookupBody: consentRequest(),
      sessionBody: session(SUBJECT, GOOGLE),
    });
    await handleConsentDecision(
      decisionReq({
        consent_challenge: CHALLENGE,
        decision: "deny",
        csrf_token: csrf(),
      }),
    );
    expect(accepts(calls)).toHaveLength(0);
    expect(
      "session" in JSON.parse(rejects(calls)[0].init?.body as string),
    ).toBe(false);
  });
});

describe("the coding agents' client ids (w4/m743, w4/m629)", () => {
  const RESOURCE = "https://api.bex.co/mcp";
  const ALL_CAPABILITIES = [
    "bex.read",
    "bex.write",
    "bex.sensitive",
    "bex.cloud_agents",
  ];
  const approve = {
    consent_challenge: CHALLENGE,
    decision: "approve",
    csrf_token: csrf(),
  };

  /** A consent as Hydra hands it over for a seeded agent client: no
   * `audience` parameter (no real client sends one), RFC 8707 `resource` in
   * the authorize URL, and the client's registered audience list. */
  function agentConsent(
    opts: {
      clientId?: string;
      resources?: string[];
      scope?: string[];
      audience?: string[];
      skip?: boolean;
      redirect?: string;
    } = {},
  ) {
    const clientId = opts.clientId ?? "claude";
    const authorize = new URL("https://oauth.bex.co/oauth2/auth");
    authorize.searchParams.set("response_type", "code");
    authorize.searchParams.set("client_id", clientId);
    authorize.searchParams.set("code_challenge", "abc");
    authorize.searchParams.set("code_challenge_method", "S256");
    authorize.searchParams.set(
      "redirect_uri",
      opts.redirect ?? "http://localhost:54321/callback",
    );
    for (const r of opts.resources ?? [RESOURCE]) {
      authorize.searchParams.append("resource", r);
    }
    return consentRequest({
      skip: opts.skip ?? false,
      client: {
        client_id: clientId,
        client_name: "Claude",
        skip_consent: false,
        audience: opts.audience ?? [RESOURCE],
      },
      requested_scope: opts.scope ?? [...ALL_CAPABILITIES, "offline_access"],
      requested_access_token_audience: [],
      request_url: authorize.toString(),
    });
  }

  it.each(["claude", "codex", "cursor", "pi", "vscode", "zed"])(
    "grants %s the MCP resource it names as the token's audience (t003)",
    async (clientId) => {
      const calls = mockUpstreams({
        lookupBody: agentConsent({ clientId }),
      });

      const view = await handleConsent(req(`?consent_challenge=${CHALLENGE}`));
      expect(view).toMatchObject({ clientId, audiences: [RESOURCE] });

      const res = await handleConsentDecision(decisionReq(approve));
      expect(res.status).toBe(303);
      expect(acceptBody(calls).grant_access_token_audience).toEqual([RESOURCE]);
    },
  );

  it("grants the resource to a request that names none (claude.ai omits it)", async () => {
    const calls = mockUpstreams({
      lookupBody: agentConsent({ resources: [] }),
    });
    await handleConsentDecision(decisionReq(approve));
    expect(acceptBody(calls).grant_access_token_audience).toEqual([RESOURCE]);
  });

  it("maps the /mcp/cloud-agents path to the same resource", async () => {
    const calls = mockUpstreams({
      lookupBody: agentConsent({ resources: [`${RESOURCE}/cloud-agents`] }),
    });
    await handleConsentDecision(decisionReq(approve));
    expect(acceptBody(calls).grant_access_token_audience).toEqual([RESOURCE]);
  });

  // That endpoint's 401 asks for bex.cloud_agents alone, and Claude Code
  // 2.1.358 and Codex 0.177.3 then ask for it with offline_access (w37/050).
  it.each(["claude", "codex"])(
    "lists and grants %s only bex.cloud_agents and offline_access for /mcp/cloud-agents, so it refreshes",
    async (clientId) => {
      const asked = ["bex.cloud_agents", "offline_access"];
      const calls = mockUpstreams({
        lookupBody: agentConsent({
          clientId,
          resources: [`${RESOURCE}/cloud-agents`],
          scope: asked,
        }),
      });

      const view = await handleConsent(req(`?consent_challenge=${CHALLENGE}`));
      expect(view).toMatchObject({ scopes: asked, audiences: [RESOURCE] });

      await handleConsentDecision(decisionReq(approve));
      expect(acceptBody(calls)).toMatchObject({
        grant_scope: asked,
        grant_access_token_audience: [RESOURCE],
      });
    },
  );

  it.each([
    ["another server", ["https://mcp.render.com/mcp"]],
    ["a near-match", [`${RESOURCE}/`]],
    ["an empty value", [""]],
    ["two resources", [RESOURCE, `${RESOURCE}/cloud-agents`]],
  ])(
    "answers invalid_target for %s, on GET, before any page or accept",
    async (_, resources) => {
      const calls = mockUpstreams({ lookupBody: agentConsent({ resources }) });

      const res = await handleConsent(req(`?consent_challenge=${CHALLENGE}`));

      expect(res).toBeInstanceOf(Response);
      expect((res as Response).status).toBe(302);
      expect((res as Response).headers.get("Location")).toBe(
        "https://oauth.bex.co/denied",
      );
      expect(accepts(calls)).toHaveLength(0);
      expect(rejectBody(calls).error).toBe("invalid_target");
    },
  );

  it("answers invalid_target on an approve POST too, never accepting", async () => {
    const calls = mockUpstreams({
      lookupBody: agentConsent({ resources: ["https://evil.example/mcp"] }),
    });

    const res = await handleConsentDecision(decisionReq(approve));

    expect(res.status).toBe(303);
    expect(accepts(calls)).toHaveLength(0);
    expect(rejectBody(calls).error).toBe("invalid_target");
  });

  it("ends on a page when Hydra does not take that refusal", async () => {
    const calls = mockUpstreams({
      lookupBody: agentConsent({ resources: ["https://evil.example/mcp"] }),
      rejectOk: false,
    });
    const res = await handleConsentDecision(decisionReq(approve));
    expect(res.status).toBe(303);
    expect(await handleConsent(req(localLocation(res).search))).toEqual({
      errorCode: "provider_unavailable",
    });
    expect(accepts(calls)).toHaveLength(0);
  });

  it("answers invalid_target on a remembered consent instead of re-granting", async () => {
    const calls = mockUpstreams({
      lookupBody: agentConsent({
        skip: true,
        resources: ["https://evil.example/mcp"],
      }),
    });
    await handleConsent(req(`?consent_challenge=${CHALLENGE}`));
    expect(accepts(calls)).toHaveLength(0);
    expect(rejectBody(calls).error).toBe("invalid_target");
  });

  it.each([
    ["no registered audience", []],
    ["two registered audiences", [RESOURCE, "https://other.example"]],
  ])(
    "refuses an agent id with %s: it was not seeded by bex",
    async (_, audience) => {
      const calls = mockUpstreams({
        lookupBody: agentConsent({ audience }),
      });
      await handleConsent(req(`?consent_challenge=${CHALLENGE}`));
      expect(accepts(calls)).toHaveLength(0);
      expect(rejectBody(calls).error).toBe("invalid_target");
    },
  );

  it("grants a remembered consent to an https callback headlessly with the same audience", async () => {
    const consent = agentConsent({ clientId: "codex", skip: true });
    const calls = mockUpstreams({
      lookupBody: {
        ...consent,
        request_url: consent.request_url.replace(
          encodeURIComponent("http://localhost:54321/callback"),
          encodeURIComponent(
            "https://chatgpt.com/connector_platform_oauth_redirect",
          ),
        ),
      },
    });
    const res = await handleConsent(req(`?consent_challenge=${CHALLENGE}`));
    expect((res as Response).status).toBe(302);
    expect(acceptBody(calls).grant_access_token_audience).toEqual([RESOURCE]);
  });

  describe("a remembered consent answers only for what was approved within the hour", () => {
    const HTTPS = "https://claude.ai/api/mcp/auth_callback";
    const LOOPBACK = "http://localhost:54321/callback";
    const get = () => handleConsent(req(`?consent_challenge=${CHALLENGE}`));
    const withPrompt = (
      consent: ReturnType<typeof agentConsent>,
      prompt: string,
    ) => ({
      ...consent,
      request_url: `${consent.request_url}&state=s1&prompt=${prompt}`,
    });
    const minutesAgo = (m: number) =>
      new Date(Date.now() - m * 60_000).toISOString();

    // An empty scope request is granted every capability.
    const remembered = (redirect = HTTPS) =>
      agentConsent({ skip: true, scope: [], redirect });

    it("accepts with no page when the earlier approval covers the grant", async () => {
      const calls = mockUpstreams({
        lookupBody: remembered(),
        approvals: [approval(remembered(), { handled_at: minutesAgo(59) })],
      });
      expect(((await get()) as Response).headers.get("Location")).toBe(
        "https://oauth.bex.co/continue",
      );
      expect(acceptBody(calls).grant_scope).toEqual([
        "offline_access",
        ...ALL_CAPABILITIES,
      ]);
    });

    const uncovered: Array<
      [
        string,
        Pick<
          Parameters<typeof mockUpstreams>[0],
          "approvals" | "approvalsStatus"
        >,
      ]
    > = [
      [
        "a narrower approval",
        {
          approvals: [
            approval(remembered(), {
              grant_scope: ["offline_access", "bex.read"],
            }),
          ],
        },
      ],
      [
        "two approvals that cover it only together",
        {
          approvals: [
            approval(remembered(), {
              grant_scope: ["offline_access", "bex.read", "bex.write"],
            }),
            approval(remembered(), {
              grant_scope: ["bex.sensitive", "bex.cloud_agents"],
            }),
          ],
        },
      ],
      [
        "an approval for no audience",
        {
          approvals: [
            approval(remembered(), { grant_access_token_audience: [] }),
          ],
        },
      ],
      [
        "an approval over an hour old",
        {
          approvals: [approval(remembered(), { handled_at: minutesAgo(61) })],
        },
      ],
      [
        "another client's approval",
        {
          approvals: [
            approval(agentConsent({ clientId: "cursor", redirect: HTTPS })),
          ],
        },
      ],
      [
        "an approval on the client's loopback callback",
        { approvals: [approval(remembered(LOOPBACK))] },
      ],
      [
        "an approval on another path of the callback's origin",
        { approvals: [approval(remembered(`${HTTPS}/other`))] },
      ],
      [
        "an approval of a device login",
        {
          approvals: [
            approval({
              ...remembered(),
              client: { client_id: "claude", redirect_uris: [HTTPS] },
              request_url:
                "https://oauth.bex.co/oauth2/device/verify?client_id=claude",
            }),
          ],
        },
      ],
      [
        "an approval whose callback Hydra does not say",
        {
          approvals: [approval({ ...remembered(), request_url: undefined })],
        },
      ],
      [
        "an approval whose authorize URL cannot be read",
        {
          approvals: [
            approval({
              ...remembered(),
              request_url: `${remembered().request_url}&state=s%zz`,
            }),
          ],
        },
      ],
      ["no approval", { approvals: [] }],
      ["a listing that fails", { approvalsStatus: 500 }],
    ];

    it.each(uncovered)(
      "restarts the authorization with prompt=consent for %s",
      async (_, opts) => {
        const consent = withPrompt(remembered(), "login");
        const calls = mockUpstreams({ lookupBody: consent, ...opts });

        const res = await get();

        expectAskedAgain(res, calls);
        const want = new URL(consent.request_url);
        want.searchParams.set("prompt", "consent");
        expect((res as Response).headers.get("Location")).toBe(want.toString());
      },
    );

    it.each(uncovered)(
      "answers prompt=none with consent_required for %s",
      async (_, opts) => {
        const calls = mockUpstreams({
          lookupBody: withPrompt(remembered(), "none"),
          ...opts,
        });
        expect(((await get()) as Response).headers.get("Location")).toBe(
          "https://oauth.bex.co/denied",
        );
        expect(rejectBody(calls).error).toBe("consent_required");
        expect(accepts(calls)).toHaveLength(0);
      },
    );

    it.each([HTTPS, LOOPBACK])(
      "shows the page for %s on the second pass, and reports what it grants",
      async (redirect) => {
        const calls = mockUpstreams({
          lookupBody: withPrompt(
            agentConsent({ scope: [], redirect }),
            "consent",
          ),
        });
        expect(await get()).toMatchObject({
          scopes: ["offline_access", ...ALL_CAPABILITIES],
          remembered: redirect === HTTPS,
        });
        await handleConsentDecision(decisionReq(approve));
        expect(accepts(calls)).toHaveLength(1);
        expect(grantReports(calls)).toHaveLength(1);
      },
    );

    it("never looks up approvals for a platform client", async () => {
      const calls = mockUpstreams({
        lookupBody: consentRequest({
          skip: true,
          client: { client_id: "bex-obs", skip_consent: true },
        }),
        approvals: [],
      });
      await get();
      expect(accepts(calls)).toHaveLength(1);
      expect(
        calls.filter((c) => c.url.includes("/auth/sessions/consent")),
      ).toHaveLength(0);
    });
  });

  it("keeps the PKCE S256 rule for these clients", async () => {
    const consent = agentConsent();
    const calls = mockUpstreams({
      lookupBody: {
        ...consent,
        request_url: consent.request_url.replace(
          "code_challenge_method=S256",
          "code_challenge_method=plain",
        ),
      },
    });
    expect(await handleConsent(req(`?consent_challenge=${CHALLENGE}`))).toEqual(
      { errorCode: "pkce_required" },
    );
    expect(accepts(calls)).toHaveLength(0);
    expect(rejects(calls)).toHaveLength(0);
  });

  it("grants what Claude Code and Cursor ask for, unchanged (t004)", async () => {
    const calls = mockUpstreams({ lookupBody: agentConsent() });
    await handleConsentDecision(decisionReq(approve));
    expect(acceptBody(calls).grant_scope).toEqual([
      ...ALL_CAPABILITIES,
      "offline_access",
    ]);
  });

  it("grants Codex the resource's capabilities when it asks for none, and lists them on the page (t004)", async () => {
    // Codex 0.163.0 asks for the authorization server's scopes_supported.
    const calls = mockUpstreams({
      lookupBody: agentConsent({
        clientId: "codex",
        scope: ["offline_access", "offline", "openid"],
      }),
    });

    const view = await handleConsent(req(`?consent_challenge=${CHALLENGE}`));
    const granted = ["offline_access", "openid", ...ALL_CAPABILITIES];
    expect(view).toMatchObject({ scopes: granted });

    await handleConsentDecision(decisionReq(approve));
    expect(acceptBody(calls).grant_scope).toEqual(granted);
  });

  it("adds offline_access for a request with no scope at all, so it can refresh (t004)", async () => {
    const calls = mockUpstreams({ lookupBody: agentConsent({ scope: [] }) });
    await handleConsentDecision(decisionReq(approve));
    expect(acceptBody(calls).grant_scope).toEqual([
      "offline_access",
      ...ALL_CAPABILITIES,
    ]);
  });

  it("keeps a narrower capability request as asked", async () => {
    const calls = mockUpstreams({
      lookupBody: agentConsent({ scope: ["offline_access", "bex.read"] }),
    });
    await handleConsentDecision(decisionReq(approve));
    expect(acceptBody(calls).grant_scope).toEqual([
      "offline_access",
      "bex.read",
    ]);
  });

  it("grants Zed offline_access, which it never asks for, and lists it on the page (w4/m629)", async () => {
    const calls = mockUpstreams({
      lookupBody: agentConsent({ clientId: "zed", scope: ALL_CAPABILITIES }),
    });
    const granted = [...ALL_CAPABILITIES, "offline_access"];

    const view = await handleConsent(req(`?consent_challenge=${CHALLENGE}`));
    expect(view).toMatchObject({ scopes: granted });

    await handleConsentDecision(decisionReq(approve));
    expect(acceptBody(calls).grant_scope).toEqual(granted);
  });

  it("adds offline_access to no other client's own choice of capabilities", async () => {
    const calls = mockUpstreams({
      lookupBody: agentConsent({ clientId: "vscode", scope: ["bex.read"] }),
    });
    await handleConsentDecision(decisionReq(approve));
    expect(acceptBody(calls).grant_scope).toEqual(["bex.read"]);
  });

  it.each([
    "https://vscode.dev/redirect",
    "https://vscode.dev/redirect?windowId=1",
  ])(
    "asks again for a remembered consent to %s, which hands the code to vscode:// (w4/m629)",
    async (redirect) => {
      const calls = mockUpstreams({
        lookupBody: agentConsent({ clientId: "vscode", skip: true, redirect }),
      });
      expectAskedAgain(
        await handleConsent(req(`?consent_challenge=${CHALLENGE}`)),
        calls,
      );
    },
  );

  it("never grants these clients the bex.api platform alias", async () => {
    const calls = mockUpstreams({
      lookupBody: agentConsent({ scope: ["offline_access", "bex.api"] }),
    });
    await handleConsentDecision(decisionReq(approve));
    expect(acceptBody(calls).grant_scope).toEqual([
      "offline_access",
      ...ALL_CAPABILITIES,
    ]);
  });

  it("leaves a registered (DCR) client's resource ungranted, as before", async () => {
    const calls = mockUpstreams({
      lookupBody: agentConsent({ clientId: "3f2c1b9e-dcr-client" }),
    });

    const view = await handleConsent(req(`?consent_challenge=${CHALLENGE}`));
    expect(view).toMatchObject({ audiences: [] });

    await handleConsentDecision(decisionReq(approve));
    const body = acceptBody(calls);
    expect(body.grant_access_token_audience).toEqual([]);
    expect(body.grant_scope).toEqual([...ALL_CAPABILITIES, "offline_access"]);
  });

  it("leaves a DCR client that asks for no capability without one", async () => {
    const calls = mockUpstreams({
      lookupBody: agentConsent({
        clientId: "3f2c1b9e-dcr-client",
        scope: ["offline_access", "offline", "openid"],
      }),
    });
    await handleConsentDecision(decisionReq(approve));
    expect(acceptBody(calls).grant_scope).toEqual(["offline_access", "openid"]);
  });
});
