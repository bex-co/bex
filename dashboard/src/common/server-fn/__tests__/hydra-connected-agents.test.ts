import {
  describe,
  it,
  expect,
  vi,
  beforeEach,
  afterEach,
  onTestFinished,
} from "vitest";
import {
  listConnectedAgents,
  revokeConnectedAgent,
} from "@/common/server-fn/hydra-connected-agents";
import { withholdAnswers } from "@/test/withhold-answers";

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

/** Mock the upstreams this module talks to: Kratos whoami, the listing of
 * Hydra's admin consent-session API, and bex-api's revocation. Anything else,
 * a delete at Hydra included, answers 404. */
function mockUpstreams(opts: {
  sessionBody?: unknown;
  sessionOk?: boolean;
  sessionStatus?: number;
  consentSessions?: unknown[];
  /** Later pages of the listing, each linked from the one before it. */
  nextPages?: unknown[][];
  /** Overrides the last page's status. */
  lastPageStatus?: number;
  /** What bex-api answers a revocation; 0 is no answer at all. */
  revokeStatus?: number;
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
      if (
        url.includes("/admin/oauth2/auth/sessions/consent") &&
        (init?.method ?? "GET") === "GET"
      ) {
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
          status: last ? (opts.lastPageStatus ?? 200) : 200,
          headers: {
            link: [
              link("first", 0),
              ...(last ? [] : [link("next", page + 1)]),
            ].join(","),
          },
        });
      }
      if (url.includes("/v1/oauth/revocations")) {
        const status = opts.revokeStatus ?? 200;
        if (!status) throw new TypeError("fetch failed");
        return new Response(status === 204 ? null : "{}", { status });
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

  it.each([
    ["the first page", "/auth/sessions/consent"],
    ["a later one", "page_token="],
  ])("answers 502 when %s never comes", async (_, path) => {
    mockUpstreams({
      consentSessions: [client("a")],
      nextPages: [[client("b")]],
    });
    withholdAnswers(path);
    expect((await listConnectedAgents(req())).status).toBe(502);
  });
});

/** What was asked of bex-api, and any other write as its URL, in order. */
const writes = (calls: { url: string; init?: RequestInit }[]) =>
  calls
    .filter(({ init }) => (init?.method ?? "GET") !== "GET")
    .map(({ url, init }) =>
      url.includes("/v1/oauth/revocations")
        ? JSON.parse(init!.body as string)
        : url,
    );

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

  // bex-api ends the access, at Hydra too, and knows who asks by the cookie.
  // Where they are is for the revocation's audit rows (w4/m454 over w9/m450's
  // source_ip and user_agent).
  it.each([[{ clientId: "some-client" }], [{ allClients: true }]])(
    "hands %j to bex-api as the member, and nothing to Hydra",
    async (body) => {
      const calls = mockUpstreams({});
      const res = await revokeConnectedAgent(
        postReq(body, {
          headers: {
            "user-agent": "Mozilla/5.0 (member browser)",
            "true-client-ip": "198.51.100.23",
          },
        }),
      );
      expect(res.status).toBe(204);
      expect(writes(calls)).toEqual([body]);
      expect(calls.some(({ url }) => url.startsWith(ADMIN))).toBe(false);
      const headers = new Headers(calls.at(-1)?.init?.headers);
      expect(headers.get("content-type")).toBe("application/json");
      expect(headers.get("cookie")).toBe("ory_kratos_session=live");
      expect(headers.get("user-agent")).toBe("Mozilla/5.0 (member browser)");
      expect(headers.get("true-client-ip")).toBe("198.51.100.23");
    },
  );

  // 504: the access may have ended all the same.
  it.each([
    ["refuses it", 400, 502],
    ["does not know the member", 401, 502],
    ["could not finish it", 503, 504],
    ["does not say that access has ended", 204, 504],
    ["does not answer", 0, 504],
  ])("when bex-api %s (%i) answers %i", async (_, revokeStatus, status) => {
    for (const body of [{ clientId: "some-client" }, { allClients: true }]) {
      const calls = mockUpstreams({ revokeStatus });
      expect((await revokeConnectedAgent(postReq(body))).status).toBe(status);
      expect(writes(calls)).toEqual([body]);
    }
  });

  it("answers 504 when bex-api never does, and asks once", async () => {
    const calls = mockUpstreams({});
    withholdAnswers("/v1/oauth/revocations");
    const res = await revokeConnectedAgent(postReq({ allClients: true }));
    expect(res.status).toBe(504);
    expect(writes(calls)).toEqual([{ allClients: true }]);
  });

  it("gives bex-api longer than the 23 s it may take", async () => {
    mockUpstreams({});
    const deadline = vi.spyOn(AbortSignal, "timeout");
    onTestFinished(() => deadline.mockRestore());
    await revokeConnectedAgent(postReq({ allClients: true }));
    expect(deadline.mock.lastCall![0]).toBeGreaterThan(23_000);
  });

  it.each([
    [200, 204],
    [400, 502],
    [503, 504],
  ])(
    "gives back the connection of a %i, which stays %i if that fails",
    async (revokeStatus, status) => {
      mockUpstreams({});
      const upstream = globalThis.fetch;
      const cancel = vi.fn().mockRejectedValue(new Error("connection reset"));
      vi.stubGlobal("fetch", async (url: string, init?: RequestInit) =>
        url.includes("/v1/oauth/revocations")
          ? new Response(new ReadableStream({ cancel }), {
              status: revokeStatus,
            })
          : upstream(url, init),
      );
      const res = await revokeConnectedAgent(postReq({ allClients: true }));
      expect(res.status).toBe(status);
      expect(cancel).toHaveBeenCalledOnce();
    },
  );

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
