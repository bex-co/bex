import { describe, it, expect, vi, afterEach } from "vitest";
import {
  listSessions,
  revokeSession,
} from "@/common/server-fn/kratos-sessions";
import { withholdAnswers } from "@/test/withhold-answers";

const DASHBOARD = "https://dashboard.bex.co";
const CURRENT_ID = "session-current";

function currentSession() {
  return {
    id: CURRENT_ID,
    active: true,
    authenticated_at: "2026-01-01T00:00:00.000Z",
    identity: { id: "identity-xyz", schema_id: "default", traits: {} },
  };
}

function otherSession(id = "session-other") {
  return {
    id,
    active: true,
    authenticated_at: "2026-01-02T00:00:00.000Z",
    devices: [{ id: "device-1", ip_address: "1.2.3.4", location: "SF, US" }],
  };
}

function mockUpstreams(opts: {
  whoamiOk?: boolean;
  whoamiStatus?: number;
  whoamiBody?: unknown;
  otherSessions?: unknown[];
  listOk?: boolean;
  /** What Kratos answers either revoke, instead of having done it. */
  disableStatus?: number;
}) {
  const calls: { url: string; init?: RequestInit }[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (url: string, init?: RequestInit) => {
      calls.push({ url, init });
      if (url.includes("/sessions/whoami")) {
        return new Response(
          JSON.stringify(opts.whoamiBody ?? currentSession()),
          {
            status: opts.whoamiStatus ?? (opts.whoamiOk === false ? 401 : 200),
          },
        );
      }
      const method = init?.method ?? "GET";
      if (url.endsWith("/sessions") && method === "GET") {
        return new Response(
          JSON.stringify(opts.otherSessions ?? [otherSession()]),
          { status: opts.listOk === false ? 500 : 200 },
        );
      }
      if (url.endsWith("/sessions") && method === "DELETE") {
        return new Response(JSON.stringify({ count: 3 }), {
          status: opts.disableStatus ?? 200,
        });
      }
      if (/\/sessions\/[^/]+$/.test(url) && method === "DELETE") {
        return new Response(null, {
          status: opts.disableStatus ?? 204,
        });
      }
      return new Response("{}", { status: 404 });
    }),
  );
  return calls;
}

/** Kratos says who is signed in, and answers nothing after that. */
function withholdAllButWhoami() {
  const upstream = globalThis.fetch;
  withholdAnswers("/sessions");
  const silent = globalThis.fetch;
  vi.stubGlobal("fetch", (url: string, init?: RequestInit) =>
    (url.includes("/sessions/whoami") ? upstream : silent)(url, init),
  );
}

const req = (cookie: string | null = "ory_kratos_session=live") =>
  new Request(`${DASHBOARD}/api/sessions`, {
    headers: cookie ? { cookie } : {},
  });

const postReq = (
  body: Record<string, unknown>,
  opts: { origin?: string | null; cookie?: string | null } = {},
) => {
  const origin = opts.origin === undefined ? DASHBOARD : opts.origin;
  const cookie =
    opts.cookie === undefined ? "ory_kratos_session=live" : opts.cookie;
  const headers: Record<string, string> = {
    "content-type": "application/json",
  };
  if (origin) headers.origin = origin;
  if (cookie) headers.cookie = cookie;
  return new Request(`${DASHBOARD}/api/sessions`, {
    method: "POST",
    headers,
    body: JSON.stringify(body),
  });
};

afterEach(() => {
  vi.unstubAllGlobals();
});

describe("listSessions", () => {
  it("returns an empty list with no session", async () => {
    mockUpstreams({ whoamiOk: false });
    const res = await listSessions(req(null));
    expect(await res.json()).toEqual([]);
  });

  it("lists the current session first, marked current, then every other session", async () => {
    mockUpstreams({});
    const res = await listSessions(req());
    const body = await res.json();
    expect(body).toEqual([
      {
        id: CURRENT_ID,
        current: true,
        ipAddress: undefined,
        location: undefined,
        userAgent: undefined,
        authenticatedAt: "2026-01-01T00:00:00.000Z",
      },
      {
        id: "session-other",
        current: false,
        ipAddress: "1.2.3.4",
        location: "SF, US",
        userAgent: undefined,
        authenticatedAt: "2026-01-02T00:00:00.000Z",
      },
    ]);
  });

  it("502s when the list call fails upstream", async () => {
    mockUpstreams({ listOk: false });
    const res = await listSessions(req());
    expect(res.status).toBe(502);
  });

  it("502s when the list never comes", async () => {
    mockUpstreams({});
    withholdAllButWhoami();
    expect((await listSessions(req())).status).toBe(502);
  });
});

// w39/m3: a session check that failed is neither "no sessions" nor "signed out".
describe("when Kratos cannot say who is signed in", () => {
  it("answers 503 to the list and to a revoke, and revokes nothing", async () => {
    const calls = mockUpstreams({ whoamiStatus: 500 });
    expect((await listSessions(req())).status).toBe(503);
    expect(
      (await revokeSession(postReq({ action: "sign-out-others" }))).status,
    ).toBe(503);
    expect(calls.every(({ url }) => url.includes("/sessions/whoami"))).toBe(
      true,
    );
  });
});

describe("when the session's email is not verified", () => {
  it("answers 403 to the list and to a revoke, and revokes nothing", async () => {
    const calls = mockUpstreams({
      whoamiBody: {
        ...currentSession(),
        identity: {
          id: "identity-xyz",
          traits: { email: "dev@example.com" },
          verifiable_addresses: [{ value: "dev@example.com", verified: false }],
        },
      },
    });
    expect((await listSessions(req())).status).toBe(403);
    const revoke = await revokeSession(postReq({ action: "sign-out-others" }));
    expect(revoke.status).toBe(403);
    expect(calls.every((c) => c.url.includes("/sessions/whoami"))).toBe(true);
  });
});

describe("revokeSession", () => {
  it("refuses a cross-site request", async () => {
    mockUpstreams({});
    const res = await revokeSession(
      postReq(
        { action: "revoke", id: "session-other" },
        { origin: "https://evil.example" },
      ),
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
      body: JSON.stringify({ action: "revoke", id: "session-other" }),
    });
    const res = await revokeSession(req);
    expect(res.status).toBe(415);
    // The session lookup may run; nothing is revoked.
    expect(
      calls.filter(({ init }) => (init?.method ?? "GET") !== "GET"),
    ).toEqual([]);
  });

  it("refuses with no session", async () => {
    mockUpstreams({ whoamiOk: false });
    const res = await revokeSession(
      postReq({ action: "revoke", id: "session-other" }),
    );
    expect(res.status).toBe(401);
  });

  it("revokes one specific other session", async () => {
    const calls = mockUpstreams({});
    const res = await revokeSession(
      postReq({ action: "revoke", id: "session-other" }),
    );
    expect(res.status).toBe(204);
    expect(
      calls.some(
        (c) =>
          c.url.endsWith("/sessions/session-other") &&
          c.init?.method === "DELETE",
      ),
    ).toBe(true);
  });

  it("signs out every other session", async () => {
    const calls = mockUpstreams({});
    const res = await revokeSession(postReq({ action: "sign-out-others" }));
    expect(res.status).toBe(200);
    expect(await res.json()).toEqual({ count: 3 });
    expect(
      calls.some(
        (c) => c.url.endsWith("/sessions") && c.init?.method === "DELETE",
      ),
    ).toBe(true);
  });

  // 504: the sessions may have ended all the same.
  describe.each([
    [{ action: "revoke", id: "session-other" }],
    [{ action: "sign-out-others" }],
  ])("%j", (body) => {
    it.each([
      ["refuses it", 403, 502],
      ["could not finish it", 500, 504],
    ])("when Kratos %s (%i) answers %i", async (_, disableStatus, status) => {
      mockUpstreams({ disableStatus });
      expect((await revokeSession(postReq(body))).status).toBe(status);
    });

    it("answers 504 when Kratos never does, and asks once", async () => {
      const calls = mockUpstreams({});
      withholdAllButWhoami();
      expect((await revokeSession(postReq(body))).status).toBe(504);
      expect(calls.filter((c) => c.init?.method === "DELETE")).toHaveLength(1);
    });
  });

  it("400s on a malformed action", async () => {
    mockUpstreams({});
    const res = await revokeSession(postReq({ action: "bogus" }));
    expect(res.status).toBe(400);
  });
});
