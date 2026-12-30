// @vitest-environment node
// Node, as in production: see bounded-body.test.ts for why jsdom cannot host
// readBoundedFormData.
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

// fetchSession is mocked so the device handler's session check is deterministic:
// by default no session (the signed-out login-bounce path the phish-regression
// cases exercise), overridden per-test for the confirmation gate
// (codex-security #9).
const fetchSessionMock = vi.fn();
vi.mock("@/common/server-fn/session", () => ({
  fetchSession: (...args: unknown[]) => fetchSessionMock(...args),
}));

import {
  DESKTOP_CLIENT_ID,
  handleDeviceConfirm,
  handleDeviceVerification,
  RENDER_CLI_CLIENT_ID,
} from "@/common/server-fn/hydra-device";
import { localLocation } from "@/test/local-redirect";
import { withholdAnswers } from "@/test/withhold-answers";

const DASHBOARD = "https://dashboard.bex.co";
const ADMIN = "http://hydra-admin.test:4445";
const PUBLIC = "https://oauth.bex.co";

beforeEach(() => {
  process.env.HYDRA_ADMIN_URL = ADMIN;
  process.env.HYDRA_PUBLIC_URL = PUBLIC;
  fetchSessionMock.mockReset();
  fetchSessionMock.mockResolvedValue({ session: null }); // unauthenticated by default
});

afterEach(() => {
  vi.unstubAllGlobals();
  delete process.env.HYDRA_ADMIN_URL;
  delete process.env.HYDRA_PUBLIC_URL;
});

describe("handleDeviceVerification", () => {
  it("starts at Hydra's public verifier with the CLI user code", async () => {
    const fetchMock = vi.fn();
    vi.stubGlobal("fetch", fetchMock);
    const result = await handleDeviceVerification(
      new Request(`${DASHBOARD}/auth/device?user_code=ABCDEF`),
    );
    expect(result).toBeInstanceOf(Response);
    const response = result as Response;
    expect(response.status).toBe(302);
    expect(response.headers.get("location")).toBe(
      `${PUBLIC}/oauth2/device/verify?user_code=ABCDEF`,
    );
    expect(fetchMock).not.toHaveBeenCalled();
  });

  it("answers honestly when device authorization is not configured", async () => {
    delete process.env.HYDRA_PUBLIC_URL;
    const unconfigured = await handleDeviceVerification(
      new Request(`${DASHBOARD}/auth/device?user_code=ABCDEF`),
    );
    // Renders inside AuthPageShell (w10/m8 t001) rather than a bare Response —
    // the route's GET handler turns this into loader context for the confirm
    // page's error branch.
    expect(unconfigured).not.toBeInstanceOf(Response);
    expect(unconfigured).toEqual({ errorCode: "unconfigured" });
  });

  it("answers honestly when the device code is missing", async () => {
    const missing = await handleDeviceVerification(
      new Request(`${DASHBOARD}/auth/device`),
    );
    expect(missing).not.toBeInstanceOf(Response);
    expect(missing).toEqual({ errorCode: "missing_code" });
  });

  it("renders a recovered error code from a POST-failure redirect, ignoring other params", async () => {
    const result = await handleDeviceVerification(
      new Request(
        `${DASHBOARD}/auth/device?device_error=invalid_code&user_code=STALE`,
      ),
    );
    expect(result).toEqual({ errorCode: "invalid_code" });
  });

  it("bounces a signed-out visitor through login, preserving the code + challenge in `next`, without pairing (device-code phish)", async () => {
    const fetchMock = vi.fn();
    vi.stubGlobal("fetch", fetchMock);
    const result = await handleDeviceVerification(
      new Request(
        `${DASHBOARD}/auth/device?user_code=ABCDEF&device_challenge=challenge-1`,
      ),
    );
    expect(result).toBeInstanceOf(Response);
    const response = result as Response;
    expect(response.status).toBe(302);
    const location = localLocation(response);
    expect(location.pathname).toBe("/auth/login");
    // The login page returns the browser to this very verification URL after
    // authenticating. Nobody is signed in to pair the code for yet, so no admin
    // accept call.
    expect(location.searchParams.get("next")).toBe(
      "/auth/device?user_code=ABCDEF&device_challenge=challenge-1",
    );
    expect(location.searchParams.get("aal")).toBeNull();
    expect(fetchMock).not.toHaveBeenCalled();
  });

  it("asks for the second factor when the visitor owes one, instead of looping", async () => {
    fetchSessionMock.mockResolvedValue({
      session: null,
      aal2Required: true,
    });
    const result = await handleDeviceVerification(
      new Request(
        `${DASHBOARD}/auth/device?user_code=ABCDEF&device_challenge=challenge-1`,
      ),
    );
    expect(result).toBeInstanceOf(Response);
    const response = result as Response;
    expect(response.status).toBe(302);
    const location = localLocation(response);
    expect(location.pathname).toBe("/auth/login");
    expect(location.searchParams.get("aal")).toBe("aal2");
    expect(location.searchParams.get("next")).toBe(
      "/auth/device?user_code=ABCDEF&device_challenge=challenge-1",
    );
  });

  it("hands a signed-in caller's page what it posts back, and pairs nothing on the GET", async () => {
    fetchSessionMock.mockResolvedValue({
      session: { id: "session-abc", active: true, identity: { id: "id-1" } },
    });
    const fetchMock = vi.fn();
    vi.stubGlobal("fetch", fetchMock);
    const result = await handleDeviceVerification(
      new Request(
        `${DASHBOARD}/auth/device?user_code=ABCDEF&device_challenge=challenge-1`,
      ),
    );
    // A DeviceView, not a Response: the route hands this to the device page
    // (AuthPageShell chrome) as deferred loader context — see auth.device.tsx.
    expect(result).not.toBeInstanceOf(Response);
    expect(result).toEqual({ userCode: "ABCDEF", challenge: "challenge-1" });
    expect(fetchMock).not.toHaveBeenCalled();
  });

  it("neither pairs nor asks for a sign-in while the session cannot be checked (w39/m3)", async () => {
    fetchSessionMock.mockResolvedValue("unknown");
    const fetchMock = vi.fn();
    vi.stubGlobal("fetch", fetchMock);
    expect(
      await handleDeviceVerification(
        new Request(
          `${DASHBOARD}/auth/device?user_code=ABCDEF&device_challenge=challenge-1`,
        ),
      ),
    ).toEqual({ errorCode: "session_unavailable" });
    expect(fetchMock).not.toHaveBeenCalled();
  });

  it("shows a device login the person denied as its own state", async () => {
    expect(
      await handleDeviceVerification(
        new Request(`${DASHBOARD}/auth/device?device_error=denied`),
      ),
    ).toEqual({ errorCode: "denied" });
  });
});

describe("a session that still owes its password (docs/ADR012-auth.md §9e)", () => {
  const DEVICE_PAGE =
    "/auth/device?user_code=ABCD-EFGH&device_challenge=challenge%2F1%3D";
  const codeOnly = (verified = true) => ({
    session: {
      id: "session-abc",
      active: true,
      authentication_methods: [{ method: "code", aal: "aal1" }],
      identity: {
        id: "id-1",
        traits: { email: "dev@example.com" },
        verifiable_addresses: [{ value: "dev@example.com", verified }],
      },
    },
  });
  const confirm = () => {
    const form = new FormData();
    form.set("user_code", "ABCD-EFGH");
    form.set("device_challenge", "challenge/1=");
    return handleDeviceConfirm(
      new Request(`${DASHBOARD}/auth/device`, {
        method: "POST",
        body: form,
        headers: { origin: DASHBOARD },
      }),
    );
  };

  it.each([
    [
      "opens the device page",
      () => handleDeviceVerification(new Request(`${DASHBOARD}${DEVICE_PAGE}`)),
    ],
    ["posts the code", confirm],
  ])(
    "chooses it before any code is paired, and comes back: %s",
    async (_, ask) => {
      fetchSessionMock.mockResolvedValue(codeOnly());
      const fetchMock = vi.fn();
      vi.stubGlobal("fetch", fetchMock);

      const response = await ask();

      expect(response).toBeInstanceOf(Response);
      const location = localLocation(response as Response);
      expect(location.pathname).toBe("/setup/password");
      expect(location.searchParams.get("next")).toBe(DEVICE_PAGE);
      expect(fetchMock).not.toHaveBeenCalled();
    },
  );

  it("verifies its email first, which the root route's wall asks for", async () => {
    fetchSessionMock.mockResolvedValue(codeOnly(false));
    expect(
      await handleDeviceVerification(new Request(`${DASHBOARD}${DEVICE_PAGE}`)),
    ).toEqual({ userCode: "ABCD-EFGH", challenge: "challenge/1=" });
  });
});

describe("handleDeviceConfirm", () => {
  it("pairs the grant after a same-origin, session-bound POST", async () => {
    fetchSessionMock.mockResolvedValue({
      session: { id: "session-abc", active: true, identity: { id: "id-1" } },
    });
    const calls: { url: string; init?: RequestInit }[] = [];
    vi.stubGlobal(
      "fetch",
      vi.fn(async (input: URL | RequestInfo, init?: RequestInit) => {
        calls.push({ url: String(input), init });
        return new Response(
          JSON.stringify({
            redirect_to: `${PUBLIC}/oauth2/device/verify?device_verifier=v&client_id=${RENDER_CLI_CLIENT_ID}`,
          }),
          { status: 200 },
        );
      }),
    );
    const form = new FormData();
    form.set("user_code", "ABCDEF");
    form.set("device_challenge", "challenge-1");
    const response = await handleDeviceConfirm(
      new Request(`${DASHBOARD}/auth/device`, {
        method: "POST",
        body: form,
        headers: { origin: DASHBOARD },
      }),
    );
    expect(response.status).toBe(302);
    expect(response.headers.get("location")).toContain("device_verifier=v");
    // For the login page, which may have to start the device login over.
    expect(response.headers.get("set-cookie")).toBe(
      "bex_device_code=ABCDEF; Path=/auth/login; Max-Age=900; HttpOnly; Secure; SameSite=Lax",
    );
    expect(calls).toHaveLength(1);
    expect(calls[0].url).toContain(
      "/admin/oauth2/auth/requests/device/accept?device_challenge=challenge-1",
    );
    expect(calls[0].init?.method).toBe("PUT");
    expect(JSON.parse(String(calls[0].init?.body))).toEqual({
      user_code: "ABCDEF",
    });
  });

  it("pairs the grant for the first-party bex-desktop client", async () => {
    fetchSessionMock.mockResolvedValue({
      session: { id: "session-abc", active: true, identity: { id: "id-1" } },
    });
    vi.stubGlobal(
      "fetch",
      vi.fn(async () =>
        Response.json({
          redirect_to: `${PUBLIC}/oauth2/device/verify?device_verifier=v&client_id=${DESKTOP_CLIENT_ID}`,
        }),
      ),
    );
    const form = new FormData();
    form.set("user_code", "ABCDEF");
    form.set("device_challenge", "challenge-1");
    const response = await handleDeviceConfirm(
      new Request(`${DASHBOARD}/auth/device`, {
        method: "POST",
        body: form,
        headers: { origin: DASHBOARD },
      }),
    );
    expect(response.status).toBe(302);
    expect(response.headers.get("location")).toContain(
      `client_id=${DESKTOP_CLIENT_ID}`,
    );
  });

  it("fails closed for expired/replayed codes and foreign clients by redirecting into the shell error page (w10/m8 t001)", async () => {
    fetchSessionMock.mockResolvedValue({
      session: { id: "session-abc", active: true, identity: { id: "id-1" } },
    });
    const confirm = () => {
      const form = new FormData();
      form.set("user_code", "ABCDEF");
      form.set("device_challenge", "challenge-1");
      return handleDeviceConfirm(
        new Request(`${DASHBOARD}/auth/device`, {
          method: "POST",
          body: form,
          headers: { origin: DASHBOARD },
        }),
      );
    };

    vi.stubGlobal(
      "fetch",
      vi.fn(async () => new Response("expired", { status: 404 })),
    );
    const expired = await confirm();
    expect(expired.status).toBe(303);
    expect(localLocation(expired).searchParams.get("device_error")).toBe(
      "invalid_code",
    );

    vi.stubGlobal(
      "fetch",
      vi.fn(async () =>
        Response.json({
          redirect_to: `${PUBLIC}/oauth2/device/verify?device_verifier=v&client_id=foreign`,
        }),
      ),
    );
    const foreign = await confirm();
    expect(foreign.status).toBe(303);
    expect(localLocation(foreign).searchParams.get("device_error")).toBe(
      "unexpected_client",
    );
  });
});

describe("a post whose code is not paired", () => {
  const PAGE = "/auth/device?user_code=ABCD-EFGH&device_challenge=dc%2F1%3D";
  const CODE = { user_code: "ABCD-EFGH", device_challenge: "dc/1=" };
  const signedIn = (verified = true) => ({
    session: {
      id: "session-abc",
      active: true,
      identity: {
        id: "id-1",
        traits: { email: "dev@example.com" },
        verifiable_addresses: [{ value: "dev@example.com", verified }],
      },
    },
  });

  /** The post the page's form makes, at the address that names the code too. */
  const post = (path = PAGE, origin = DASHBOARD) =>
    new Request(`${DASHBOARD}${path}`, {
      method: "POST",
      body: new URLSearchParams(CODE),
      headers: { origin },
    });
  /** What the browser gets where the answer to a post leads. */
  const followed = (answer: Response) => {
    expect(answer.status).toBe(303);
    const { pathname, search } = localLocation(answer);
    expect(pathname).toBe("/auth/device");
    return handleDeviceVerification(
      new Request(`${DASHBOARD}${pathname}${search}`),
    );
  };
  const stubHydra = (answer: () => Promise<Response>) => {
    const fetchMock = vi.fn(answer);
    vi.stubGlobal("fetch", fetchMock);
    return fetchMock;
  };

  describe("because the session does not allow it yet", () => {
    /** Answered before the body is read, and before Hydra hears of it. */
    const confirm = async (path?: string, origin?: string) => {
      const hydra = stubHydra(() => Promise.reject(new Error("not asked")));
      const request = post(path, origin);
      const answer = await handleDeviceConfirm(request);
      expect(request.bodyUsed).toBe(false);
      expect(hydra).not.toHaveBeenCalled();
      return answer;
    };

    it.each([
      ["no session", { session: null, aal2Required: false }, null],
      [
        "a session that owes its second factor",
        { session: null, aal2Required: true },
        "aal2",
      ],
    ])(
      "leads to the sign-in and back to the page, with %s",
      async (_, state, aal) => {
        fetchSessionMock.mockResolvedValue(state);
        const login = localLocation(
          (await followed(await confirm())) as Response,
        );
        expect(login.pathname).toBe("/auth/login");
        expect(login.searchParams.get("aal")).toBe(aal);
        expect(login.searchParams.get("next")).toBe(PAGE);
      },
    );

    // The root route's wall stands before that address (email-verification-wall
    // .test.ts) and comes back to it.
    it("leads back to the page while the email is not verified", async () => {
      fetchSessionMock.mockResolvedValue(signedIn(false));
      const { pathname, search } = localLocation(await confirm());
      expect(pathname + search).toBe(PAGE);
    });

    it("ends on a page that keeps the code while the session cannot be checked", async () => {
      fetchSessionMock.mockResolvedValue("unknown");
      const answer = await confirm();
      expect(
        Object.fromEntries(localLocation(answer).searchParams),
      ).toMatchObject(CODE);
      // Kratos answers again: the page still waits for its Try again, because
      // it would post by itself.
      fetchSessionMock.mockResolvedValue(signedIn());
      expect(await followed(answer)).toEqual({
        errorCode: "session_unavailable",
      });
    });

    it.each([
      ["signed in", signedIn()],
      ["signed out", { session: null }],
      ["with Kratos out of reach", "unknown"],
    ])("refuses a cross-site post first, %s", async (_, state) => {
      fetchSessionMock.mockResolvedValue(state);
      const answer = await confirm(PAGE, "https://evil.example");
      expect(answer.status).toBe(403);
      expect(answer.headers.get("location")).toBeNull();
      expect(fetchSessionMock).not.toHaveBeenCalled();
    });

    it.each([
      ["signed out", { session: null }],
      ["with an unverified email", signedIn(false)],
      ["with Kratos out of reach", "unknown"],
    ])("refuses one at an address that names no code, %s", async (_, state) => {
      fetchSessionMock.mockResolvedValue(state);
      for (const path of ["/auth/device", "/auth/device?user_code=ABCD"]) {
        expect((await confirm(path)).status).toBe(403);
      }
    });
  });

  it.each<[string, (() => Promise<Response>) | null]>([
    ["is down", () => Promise.reject(new TypeError("fetch failed"))],
    [
      "fails",
      async () => Response.json({ error: "server_error" }, { status: 503 }),
    ],
    ["answers nonsense", async () => new Response("<html>")],
    ["names no next step", async () => Response.json({})],
    ["never answers", null],
  ])("ends on a page that keeps the code when Hydra %s", async (_, answer) => {
    fetchSessionMock.mockResolvedValue(signedIn());
    const hydra = stubHydra(answer ?? (async () => Response.json({})));
    if (!answer) withholdAnswers("/auth/requests/device/accept");

    const response = await handleDeviceConfirm(post());
    expect(
      Object.fromEntries(localLocation(response).searchParams),
    ).toMatchObject(CODE);
    expect(await followed(response)).toEqual({
      errorCode: "provider_unavailable",
    });
    expect(hydra).toHaveBeenCalledOnce();
  });
});

describe("what the device page takes as a code", () => {
  const signedIn = {
    session: { id: "session-abc", active: true, identity: { id: "id-1" } },
  };
  const address = (code: string, challenge = "challenge-1") =>
    `${DASHBOARD}/auth/device?${new URLSearchParams({ user_code: code, device_challenge: challenge })}`;
  const post = (url: string, code: string) =>
    new Request(url, {
      method: "POST",
      body: new URLSearchParams({
        user_code: code,
        device_challenge: "challenge-1",
      }),
      headers: { origin: DASHBOARD },
    });
  const stubHydra = () => {
    const fetchMock = vi.fn(async () =>
      Response.json({
        redirect_to: `${PUBLIC}/oauth2/device/verify?device_verifier=v&client_id=${RENDER_CLI_CLIENT_ID}`,
      }),
    );
    vi.stubGlobal("fetch", fetchMock);
    return fetchMock;
  };

  it.each([
    ["Hydra's default", "aC3kPq7x"],
    ["its medium preset", "QWERTYUI"],
    ["its low preset", "012345678"],
    ["one written in groups", "ABCD-EFGH"],
    ["the longest", "A".repeat(32)],
  ])("pairs %s: %s", async (_, code) => {
    fetchSessionMock.mockResolvedValue(signedIn);
    stubHydra();
    expect(await handleDeviceVerification(new Request(address(code)))).toEqual({
      userCode: code,
      challenge: "challenge-1",
    });
    const paired = await handleDeviceConfirm(post(address(code), code));
    expect(paired.headers.get("location")).toContain("device_verifier=v");
  });

  describe.each([
    ["words", "not a code"],
    ["punctuation", "ABCD.EFGH"],
    ["a line break", "ABCD\nEFGH"],
    ["another alphabet", "\u0410BCDEFGH"],
    ["more than 32 characters", "A".repeat(33)],
  ])("answers %s as an invalid code", (_, code) => {
    it.each([
      ["signed in", signedIn],
      ["signed out", { session: null }],
      ["with Kratos out of reach", "unknown"],
    ])("before anything is asked of Hydra, %s", async (_state, state) => {
      fetchSessionMock.mockResolvedValue(state);
      const hydra = stubHydra();

      for (const url of [address(code), address(code, "")]) {
        expect(await handleDeviceVerification(new Request(url))).toEqual({
          errorCode: "invalid_code",
        });
      }
      const answer = await handleDeviceConfirm(post(address(code), code));
      expect(answer.status).toBe(303);
      expect(answer.headers.get("location")).toBe(
        "/auth/device?device_error=invalid_code",
      );
      expect(hydra).not.toHaveBeenCalled();
    });

    it("also when only the posted form names it", async () => {
      fetchSessionMock.mockResolvedValue(signedIn);
      const hydra = stubHydra();
      const answer = await handleDeviceConfirm(
        post(address("ABCD-EFGH"), code),
      );
      expect(answer.status).toBe(303);
      expect(answer.headers.get("location")).toBe(
        "/auth/device?device_error=invalid_code",
      );
      expect(hydra).not.toHaveBeenCalled();
    });
  });
});
