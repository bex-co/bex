import { describe, it, expect, vi, beforeEach, afterEach } from "vitest";
import {
  listConnectedAgents,
  revokeConnectedAgent,
} from "@/common/server-fn/hydra-connected-agents";

const ADMIN = "http://hydra-admin.test:4445";
const DASHBOARD = "https://dashboard.bex.co";
const SUBJECT = "identity-xyz";

function consentSession(overrides: Record<string, unknown> = {}) {
  return {
    consent_request: {
      client: {
        client_id: "some-client",
        client_name: "Some Agent",
        client_uri: "https://agent.example",
      },
    },
    grant_scope: ["openid", "offline_access"],
    handled_at: "2026-01-01T00:00:00.000Z",
    ...overrides,
  };
}

function session(identityID = SUBJECT) {
  return {
    id: "session-abc",
    active: true,
    identity: { id: identityID, schema_id: "default", traits: {} },
  };
}

/** Mock the two upstreams this module talks to: Kratos whoami + Hydra's admin consent-session API. */
function mockUpstreams(opts: {
  sessionBody?: unknown;
  sessionOk?: boolean;
  sessionStatus?: number;
  consentSessions?: unknown[];
  /** Later pages of the listing, each linked from the one before it. */
  nextPages?: unknown[][];
  /** Overrides the last page's status. */
  lastPageStatus?: number;
  listOk?: boolean;
  revokeOk?: boolean;
  /** Whether bex-api takes the report of the revocation. */
  reportOk?: boolean;
}) {
  const calls: { url: string; init?: RequestInit }[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (url: string, init?: RequestInit) => {
      calls.push({ url, init });
      if (url.includes("/sessions/whoami")) {
        return new Response(JSON.stringify(opts.sessionBody ?? session()), {
          status: opts.sessionStatus ?? (opts.sessionOk === false ? 401 : 200),
        });
      }
      if (url.includes("/admin/oauth2/auth/sessions/consent")) {
        if (init?.method === "DELETE") {
          return new Response(null, {
            status: opts.revokeOk === false ? 500 : 204,
          });
        }
        const pages = [
          opts.consentSessions ?? [consentSession()],
          ...(opts.nextPages ?? []),
        ];
        const token = new URL(url).searchParams.get("page_token");
        const page = token ? Number(token.slice(1)) : 0;
        const last = page === pages.length - 1;
        // Hydra's own header: relative URLs, and always a rel="first".
        const link = (rel: string, to: number) =>
          `</admin/oauth2/auth/sessions/consent?page_size=500&page_token=p${to}&subject=${SUBJECT}>; rel="${rel}"`;
        return new Response(JSON.stringify(pages[page]), {
          status:
            opts.listOk === false
              ? 500
              : last
                ? (opts.lastPageStatus ?? 200)
                : 200,
          headers: {
            link: [
              link("first", 0),
              ...(last ? [] : [link("next", page + 1)]),
            ].join(","),
          },
        });
      }
      if (url.includes("/v1/oauth/revocations")) {
        return new Response(null, {
          status: opts.reportOk === false ? 503 : 204,
        });
      }
      return new Response("{}", { status: 404 });
    }),
  );
  return calls;
}

const req = (cookie: string | null = "ory_kratos_session=live") =>
  new Request(`${DASHBOARD}/api/connected-agents`, {
    headers: cookie ? { cookie } : {},
  });

const postReq = (
  body: Record<string, unknown>,
  opts: {
    origin?: string | null;
    cookie?: string | null;
    headers?: Record<string, string>;
  } = {},
) => {
  const origin = opts.origin === undefined ? DASHBOARD : opts.origin;
  const cookie =
    opts.cookie === undefined ? "ory_kratos_session=live" : opts.cookie;
  const headers: Record<string, string> = {
    "content-type": "application/json",
    ...opts.headers,
  };
  if (origin) headers.origin = origin;
  if (cookie) headers.cookie = cookie;
  return new Request(`${DASHBOARD}/api/connected-agents`, {
    method: "POST",
    headers,
    body: JSON.stringify(body),
  });
};

beforeEach(() => {
  process.env.HYDRA_ADMIN_URL = ADMIN;
});
afterEach(() => {
  vi.unstubAllGlobals();
  delete process.env.HYDRA_ADMIN_URL;
});

// w39/m3: a session check that failed is neither "no agents" nor "signed out".
describe("when Kratos cannot say who is signed in", () => {
  it("answers 503 to the list and to a revoke, and revokes nothing", async () => {
    const calls = mockUpstreams({ sessionStatus: 500 });
    expect((await listConnectedAgents(req())).status).toBe(503);
    expect(
      (await revokeConnectedAgent(postReq({ clientId: "some-client" }))).status,
    ).toBe(503);
    expect(calls.every(({ url }) => url.includes("/sessions/whoami"))).toBe(
      true,
    );
  });
});

describe("when the session's email is not verified", () => {
  it("answers 403 to the list and to a revoke, and revokes nothing", async () => {
    process.env.HYDRA_ADMIN_URL = ADMIN;
    const calls = mockUpstreams({
      sessionBody: {
        ...session(),
        identity: {
          id: "identity-xyz",
          traits: { email: "dev@example.com" },
          verifiable_addresses: [{ value: "dev@example.com", verified: false }],
        },
      },
    });
    expect((await listConnectedAgents(req())).status).toBe(403);
    const revoke = await revokeConnectedAgent(
      postReq({ clientId: "some-client" }),
    );
    expect(revoke.status).toBe(403);
    expect(calls.every((c) => c.url.includes("/sessions/whoami"))).toBe(true);
  });
});

describe("listConnectedAgents", () => {
  it("returns an empty list with no session", async () => {
    mockUpstreams({ sessionOk: false });
    const res = await listConnectedAgents(req(null));
    expect(await res.json()).toEqual([]);
  });

  it("503s when Hydra admin isn't configured", async () => {
    delete process.env.HYDRA_ADMIN_URL;
    mockUpstreams({});
    const res = await listConnectedAgents(req());
    expect(res.status).toBe(503);
  });

  it("lists one row per client, with its granted scopes and grant date", async () => {
    mockUpstreams({});
    const res = await listConnectedAgents(req());
    const body = await res.json();
    expect(body).toEqual([
      {
        clientId: "some-client",
        clientName: "Some Agent",
        clientUri: "https://agent.example",
        scopes: ["openid", "offline_access"],
        grantedAt: "2026-01-01T00:00:00.000Z",
      },
    ]);
  });

  // round-21 finding 5: client_uri is chosen by an unauthenticated DCR
  // registrant and rendered as a live anchor href on the settings row. A
  // non-http(s) scheme must be dropped so the row renders inert text.
  it("drops a non-http(s) client_uri so it never becomes a live href", async () => {
    mockUpstreams({
      consentSessions: [
        consentSession({
          consent_request: {
            client: {
              client_id: "evil-client",
              client_name: "Evil Agent",
              client_uri: "javascript:alert(document.domain)",
            },
          },
        }),
      ],
    });
    const res = await listConnectedAgents(req());
    const body = await res.json();
    expect(body[0].clientUri).toBeUndefined();
    expect(body[0].clientName).toBe("Evil Agent");
  });

  it("keeps an http(s) client_uri untouched", async () => {
    mockUpstreams({});
    const res = await listConnectedAgents(req());
    const body = await res.json();
    expect(body[0].clientUri).toBe("https://agent.example");
  });

  it("merges multiple consent sessions for the same client into one row", async () => {
    mockUpstreams({
      consentSessions: [
        consentSession({
          grant_scope: ["openid"],
          handled_at: "2026-01-01T00:00:00.000Z",
        }),
        consentSession({
          grant_scope: ["offline_access"],
          handled_at: "2026-02-01T00:00:00.000Z",
        }),
      ],
    });
    const res = await listConnectedAgents(req());
    const body = await res.json();
    expect(body).toHaveLength(1);
    expect(body[0].scopes.sort()).toEqual(["offline_access", "openid"]);
    expect(body[0].grantedAt).toBe("2026-02-01T00:00:00.000Z");
  });
});

describe("a listing Hydra pages", () => {
  const client = (id: string) =>
    consentSession({
      consent_request: { client: { client_id: id, client_name: id } },
    });

  it("lists the clients of every page", async () => {
    mockUpstreams({
      consentSessions: [client("a")],
      nextPages: [[client("b")], [client("c")]],
    });
    const body: { clientId: string }[] = await (
      await listConnectedAgents(req())
    ).json();
    expect(body.map((a) => a.clientId).sort()).toEqual(["a", "b", "c"]);
  });

  it("answers 502 when a later page fails, never a short list", async () => {
    mockUpstreams({
      consentSessions: [client("a")],
      nextPages: [[client("b")]],
      lastPageStatus: 500,
    });
    expect((await listConnectedAgents(req())).status).toBe(502);
  });
});

describe("revokeConnectedAgent", () => {
  it("refuses a cross-site request", async () => {
    mockUpstreams({});
    const res = await revokeConnectedAgent(
      postReq({ clientId: "some-client" }, { origin: "https://evil.example" }),
    );
    expect(res.status).toBe(403);
  });

  it("refuses a body that is not declared as JSON with 415 and revokes nothing", async () => {
    const calls = mockUpstreams({});
    const req = new Request("https://dashboard.bex.co/api/x", {
      method: "POST",
      headers: {
        "content-type": "text/plain",
        origin: "https://dashboard.bex.co",
        cookie: "ory_kratos_session=live",
      },
      body: JSON.stringify({ clientId: "some-client" }),
    });
    const res = await revokeConnectedAgent(req);
    expect(res.status).toBe(415);
    // The session lookup may run; nothing is revoked.
    expect(
      calls.filter(({ init }) => (init?.method ?? "GET") !== "GET"),
    ).toEqual([]);
  });

  it("refuses with no session", async () => {
    mockUpstreams({ sessionOk: false });
    const res = await revokeConnectedAgent(
      postReq({ clientId: "some-client" }),
    );
    expect(res.status).toBe(401);
  });

  it("revokes the subject's consent sessions for the given client", async () => {
    const calls = mockUpstreams({});
    const res = await revokeConnectedAgent(
      postReq(
        { clientId: "some-client" },
        {
          headers: {
            "user-agent": "Mozilla/5.0 (member browser)",
            "true-client-ip": "198.51.100.23",
          },
        },
      ),
    );
    expect(res.status).toBe(204);
    const revoke = calls.find(
      (c) =>
        c.url.includes("/admin/oauth2/auth/sessions/consent") &&
        c.init?.method === "DELETE",
    );
    expect(revoke?.url).toContain(`subject=${SUBJECT}`);
    expect(revoke?.url).toContain("client=some-client");
    const marker = calls.find((c) => c.url.includes("/v1/oauth/revocations"));
    expect(marker?.init?.method).toBe("POST");
    // The member's cookie, and where they are for the revocation's audit
    // rows (w4/m454 over w9/m450's source_ip and user_agent).
    const headers = new Headers(marker?.init?.headers);
    expect(headers.get("content-type")).toBe("application/json");
    expect(headers.get("cookie")).toBe("ory_kratos_session=live");
    expect(headers.get("user-agent")).toBe("Mozilla/5.0 (member browser)");
    expect(headers.get("true-client-ip")).toBe("198.51.100.23");
    expect(marker?.init?.body).toBe(
      JSON.stringify({ clientId: "some-client" }),
    );
  });

  it("502s when the revoke call fails upstream", async () => {
    mockUpstreams({ revokeOk: false });
    const res = await revokeConnectedAgent(
      postReq({ clientId: "some-client" }),
    );
    expect(res.status).toBe(502);
  });
});

describe("revokeConnectedAgent for every client", () => {
  /** What was sent to Hydra's delete and to bex-api, in order. */
  const writes = (calls: { url: string; init?: RequestInit }[]) =>
    calls
      .filter(({ init }) => (init?.method ?? "GET") !== "GET")
      .map(({ url, init }) =>
        url.includes("/v1/oauth/revocations")
          ? JSON.parse(init!.body as string)
          : Object.fromEntries(new URL(url).searchParams),
      );

  it("deletes all of the subject's consent sessions, then reports the listed clients", async () => {
    const named = (id: string) =>
      consentSession({ consent_request: { client: { client_id: id } } });
    const calls = mockUpstreams({
      consentSessions: [named("claude"), named("codex")],
      nextPages: [[named("claude"), named("bex-mobile")]],
    });
    const res = await revokeConnectedAgent(postReq({ allClients: true }));
    expect(res.status).toBe(204);
    const [deletion, report, ...rest] = writes(calls);
    expect(deletion).toEqual({ subject: SUBJECT, all: "true" });
    expect(report.allClients).toBe(true);
    expect(report.clientIds.sort()).toEqual(["bex-mobile", "claude", "codex"]);
    expect(rest).toEqual([]);
  });

  it.each([
    ["Hydra lists no client", { consentSessions: [] }],
    ["the listing fails", { listOk: false }],
  ])("still ends all access when %s", async (_, upstreams) => {
    const calls = mockUpstreams(upstreams);
    const res = await revokeConnectedAgent(postReq({ allClients: true }));
    expect(res.status).toBe(204);
    expect(writes(calls)).toEqual([
      { subject: SUBJECT, all: "true" },
      { allClients: true, clientIds: [] },
    ]);
  });

  it("does not wait on a listing that stalls", async () => {
    vi.useFakeTimers();
    try {
      const calls = mockUpstreams({});
      const answer = globalThis.fetch;
      vi.stubGlobal(
        "fetch",
        vi.fn((url: string, init?: RequestInit) =>
          url.includes("page_size")
            ? new Promise((_, reject) => {
                init!.signal!.addEventListener("abort", () =>
                  reject(init!.signal!.reason),
                );
              })
            : answer(url, init),
        ),
      );
      const timeout = new AbortController();
      vi.spyOn(AbortSignal, "timeout").mockReturnValue(timeout.signal);
      const res = revokeConnectedAgent(postReq({ allClients: true }));
      await vi.advanceTimersByTimeAsync(0);
      expect(writes(calls)).toEqual([]);
      timeout.abort();
      expect((await res).status).toBe(204);
      expect(writes(calls)).toEqual([
        { subject: SUBJECT, all: "true" },
        { allClients: true, clientIds: [] },
      ]);
    } finally {
      vi.useRealTimers();
      vi.restoreAllMocks();
    }
  });

  it("answers 502 and reports nothing when Hydra refuses the delete", async () => {
    const calls = mockUpstreams({ revokeOk: false });
    const res = await revokeConnectedAgent(postReq({ allClients: true }));
    expect(res.status).toBe(502);
    expect(calls.some((c) => c.url.includes("/v1/oauth/revocations"))).toBe(
      false,
    );
  });

  it("answers 502 when bex-api does not take the report", async () => {
    mockUpstreams({ reportOk: false });
    const res = await revokeConnectedAgent(postReq({ allClients: true }));
    expect(res.status).toBe(502);
  });

  it.each([
    ["a cross-site request", 403, { origin: "https://evil.example" }, {}],
    ["a request with no origin", 403, { origin: null }, {}],
    ["a signed-out request", 401, { cookie: null }, { sessionOk: false }],
    ["an unreadable session", 503, {}, { sessionStatus: 500 }],
  ])(
    "refuses %s with %i and ends nothing",
    async (_, status, from, upstreams) => {
      const calls = mockUpstreams(upstreams);
      const res = await revokeConnectedAgent(
        postReq({ allClients: true }, from),
      );
      expect(res.status).toBe(status);
      expect(writes(calls)).toEqual([]);
    },
  );

  it.each([
    [{}],
    [{ allClients: false }],
    [{ allClients: "true" }],
    [{ clientId: "claude", allClients: true }],
  ])(
    "refuses the ambiguous body %j with 400 and ends nothing",
    async (body) => {
      const calls = mockUpstreams({});
      expect((await revokeConnectedAgent(postReq(body))).status).toBe(400);
      expect(writes(calls)).toEqual([]);
    },
  );
});
