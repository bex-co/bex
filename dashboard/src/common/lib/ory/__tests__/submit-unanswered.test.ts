import { beforeEach, describe, expect, it, vi } from "vitest";
import { withholdAnswers } from "@/test/withhold-answers";
import { sanitizedFlowFetch } from "../sanitize-flow-nodes";
import {
  SIGNED_IN_MEANWHILE_MESSAGE_ID,
  SUBMIT_UNANSWERED_MESSAGE_ID,
} from "../submit-unanswered";

// The pages' own forms are in features/auth/pages/__tests__/submit-unanswered.test.tsx,
// Account Settings' in features/auth/pages/settings-page/__tests__/unanswered-save.test.tsx.
const KRATOS = "https://auth.bex.co";
const CHALLENGE = "challenge-1";

const node = (group: string, name: string, value?: string) => ({
  type: "input",
  group,
  attributes: { node_type: "input", name, type: "text", value },
  messages: [],
});
const flow = (nodes: unknown[], rest: Record<string, unknown> = {}) => ({
  id: "f-1",
  type: "browser",
  state: "choose_method",
  ui: { nodes, messages: [] },
  ...rest,
});

type Answer = () => Response;
/** Kratos's answers by path; a path without one is a network that is down. */
let kratos: Record<string, Answer>;
const asked: string[] = [];

const json = (body: unknown, status = 200) => Response.json(body, { status });
/** Kratos v26.2.0 when it signed the browser in and Hydra refused connections. */
const noHydra = () =>
  json(
    {
      error: {
        code: 500,
        reason: "Unable to accept OAuth 2.0 Login Challenge.",
      },
    },
    500,
  );

beforeEach(() => {
  asked.length = 0;
  kratos = {};
  vi.stubGlobal("fetch", async (url: string) => {
    const { pathname } = new URL(url);
    asked.push(pathname);
    const answer = kratos[pathname];
    if (!answer) throw new TypeError("Failed to fetch");
    return answer();
  });
});

/** The page opens `form`, and the person submits it. */
async function submit(
  kind: string,
  form: Record<string, unknown>,
  body: Record<string, unknown> = { method: "password" },
) {
  kratos[`/self-service/${kind}/browser`] = () => json(form);
  await sanitizedFlowFetch(`${KRATOS}/self-service/${kind}/browser`);
  return sanitizedFlowFetch(`${KRATOS}/self-service/${kind}?flow=f-1`, {
    method: "POST",
    credentials: "include",
    body: JSON.stringify(body),
  });
}

async function expectUnanswered(response: Response) {
  expect(response.status).toBe(400);
  const body = (await response.json()) as ReturnType<typeof flow>;
  expect(body.id).toBe("f-1");
  expect(body.ui.messages).toMatchObject([
    { id: SUBMIT_UNANSWERED_MESSAGE_ID, type: "error" },
  ]);
  return body;
}

describe("a submit nobody answered", () => {
  it.each(["login", "registration", "recovery", "verification", "settings"])(
    "says so on the %s form when the network is down",
    async (kind) => {
      await expectUnanswered(await submit(kind, flow([])));
    },
  );

  it.each([
    ["Kratos's 500", noHydra],
    [
      "the edge's 503",
      () => new Response("no available server", { status: 503 }),
    ],
  ])("says so for %s", async (_what, answer) => {
    kratos["/self-service/login"] = answer;
    await expectUnanswered(await submit("login", flow([])));
  });

  it("leaves the email step as the person sees it when the code was asked for", async () => {
    // Kratos answers the email with a choice of methods; the page asks for the
    // code by itself, and that second submit is the one without an answer.
    const answers = [
      () =>
        json(
          flow([
            node("default", "csrf_token", "c-2"),
            node("code", "method", "code"),
            node("password", "method", "password"),
          ]),
          400,
        ),
      noHydra,
    ];
    kratos["/self-service/registration"] = () => answers.shift()!();

    const body = await expectUnanswered(
      await submit(
        "registration",
        flow([
          node("default", "traits.email", ""),
          node("profile", "method", "profile"),
        ]),
        { method: "profile", traits: { email: "dev@example.com" } },
      ),
    );

    expect(answers).toHaveLength(0);
    expect(body.ui.nodes).toMatchObject([
      { attributes: { name: "traits.email", value: "dev@example.com" } },
      { group: "profile", attributes: { name: "method", value: "profile" } },
    ]);
  });

  it("ends a read-back that hangs as well", async () => {
    kratos["/self-service/login"] = () =>
      new Response("Too Many Requests", { status: 429 });
    kratos["/self-service/login/flows"] = () => json(flow([]));
    withholdAnswers("/self-service/login/flows");
    expect((await submit("login", flow([]))).status).toBe(429);
  });

  it("is the caller's to handle when the page shows another flow", async () => {
    await expect(submit("login", flow([], { id: "another" }))).rejects.toThrow(
      "Failed to fetch",
    );
  });
});

describe("a 500 for an app's sign-in", () => {
  const app = (rest: Record<string, unknown> = {}) =>
    flow([], { oauth2_login_challenge: CHALLENGE, ...rest });

  beforeEach(() => {
    kratos["/self-service/login"] = noHydra;
    kratos["/self-service/registration"] = noHydra;
  });

  it.each(["login", "registration"])(
    "goes on with the app's request when the %s signed the browser in",
    async (kind) => {
      kratos["/sessions/whoami"] = () => json({ id: "s-1", active: true });

      const response = await submit(kind, app());

      expect(response.status).toBe(422);
      expect(await response.json()).toEqual({
        error: { id: "browser_location_change_required" },
        redirect_browser_to: `/auth/login?login_challenge=${CHALLENGE}`,
      });
    },
  );

  it("is a submit nobody answered when the browser is not signed in", async () => {
    kratos["/sessions/whoami"] = () => json({ error: { code: 401 } }, 401);
    await expectUnanswered(await submit("login", app()));
    expect(asked).toContain("/sessions/whoami");
  });

  it("asks no session when the app wants the password again", async () => {
    kratos["/sessions/whoami"] = () => json({ id: "s-1", active: true });
    await expectUnanswered(await submit("login", app({ refresh: true })));
    expect(asked).not.toContain("/sessions/whoami");
  });
});

// Kratos v26.2.0 to a sign-up's code, however right, once another tab signed in.
it.each([
  ["a sign-up", {}],
  ["an app's sign-up", { oauth2_login_challenge: CHALLENGE }],
])(
  "says so on %s when the browser was signed in meanwhile",
  async (_w, app) => {
    kratos["/self-service/registration"] = () =>
      json({ error: { id: "session_already_available", code: 400 } }, 400);

    const response = await submit(
      "registration",
      flow([node("default", "traits.email", ""), node("code", "code")], app),
      { method: "code", code: "123456", traits: { email: "dev@example.com" } },
    );

    expect(response.status).toBe(400);
    expect(await response.json()).toMatchObject({
      id: "f-1",
      ui: {
        nodes: [
          { attributes: { name: "traits.email", value: "dev@example.com" } },
          { attributes: { name: "code" } },
        ],
        messages: [{ id: SIGNED_IN_MEANWHILE_MESSAGE_ID, type: "error" }],
      },
    });
  },
);

// Kratos v26.2.0 to any sign-in from a browser that another tab signed in: the
// form, under the id of every refusal that has none of its own.
describe("a sign-in refused with Kratos's general message", () => {
  const RETURN_TO = "https://dashboard.bex.co/billing?tab=plan";
  const signIn = (rest: Record<string, unknown> = {}) =>
    flow([node("default", "identifier", "")], {
      refresh: false,
      requested_aal: "aal1",
      return_to: RETURN_TO,
      ...rest,
    });
  const refusal = { id: 4000001, type: "error", text: "Kratos's own words" };
  const whoami = (answer: Answer) => (kratos["/sessions/whoami"] = answer);
  const signedInAs = (email: string) =>
    whoami(() => json({ id: "s-1", identity: { traits: { email } } }));
  const typed = { method: "password", identifier: " Dev@Example.com" };

  /** Kratos's answer to a sign-in on `form`, which is the same form. */
  function send(form: Record<string, unknown>, body: Record<string, unknown>) {
    const { nodes } = form.ui as { nodes: unknown[] };
    kratos["/self-service/login"] = () =>
      json({ ...form, ui: { nodes, messages: [refusal] } }, 400);
    return submit("login", form, body);
  }

  beforeEach(() => signedInAs("ada@example.com"));

  const messageOf = async (response: Response) =>
    ((await response.json()) as { ui: { messages: { id: number }[] } }).ui
      .messages[0].id;

  it.each([
    ["the page the sign-in was for", {}, RETURN_TO],
    ["the dashboard when it names no page", { return_to: undefined }, "/"],
    [
      "the app's request",
      { oauth2_login_challenge: CHALLENGE },
      `/auth/login?login_challenge=${CHALLENGE}`,
    ],
  ])(
    "goes on to %s when that account is the one signed in",
    async (_to, form, href) => {
      signedInAs("dev@example.com");
      const response = await send(signIn(form), typed);
      expect(response.status).toBe(422);
      expect(await response.json()).toMatchObject({
        redirect_browser_to: href,
      });
    },
  );

  it.each([
    ["another account is signed in", signIn(), typed],
    [
      "an app asked and another account is signed in",
      signIn({ oauth2_login_challenge: CHALLENGE }),
      typed,
    ],
    [
      "a provider was picked, beside an email typed before",
      signIn(),
      { method: "oidc", provider: "github", identifier: "ada@example.com" },
    ],
    [
      "another tab passed the second factor first",
      signIn({ requested_aal: "aal2" }),
      { method: "totp", totp_code: "123456" },
    ],
  ])("says so when %s", async (_what, form, body) => {
    const response = await send(form, body);
    expect(response.status).toBe(400);
    expect(await messageOf(response)).toBe(SIGNED_IN_MEANWHILE_MESSAGE_ID);
  });

  it("says so when the account still owes its second factor", async () => {
    whoami(() => json({ error: { id: "session_aal2_required" } }, 403));
    const response = await send(signIn(), typed);
    expect(await messageOf(response)).toBe(SIGNED_IN_MEANWHILE_MESSAGE_ID);
  });

  it.each([
    [
      "nobody is signed in",
      signIn(),
      () => json({ error: { code: 401 } }, 401),
    ],
    [
      "the second factor itself was refused",
      signIn({ requested_aal: "aal2" }),
      () => json({ error: { id: "session_aal2_required" } }, 403),
    ],
    [
      "someone signed in was asked for the password again",
      signIn({ refresh: true }),
      () => json({ id: "s-1" }),
    ],
  ])("keeps Kratos's answer when %s", async (_what, form, answer) => {
    whoami(answer);
    expect(await messageOf(await send(form, typed))).toBe(refusal.id);
  });
});

describe("an app's request that Hydra no longer takes", () => {
  /** Kratos v26.2.0's error, with the status that Hydra answered it. */
  const error = (code: number, hydra: number) => () =>
    json({ error: { code, details: { status_code: hydra } } }, code);
  const app = flow([], { oauth2_login_challenge: CHALLENGE });

  it.each([
    ["a wrong code", "registration", app, error(400, 401)],
    ["a wrong password", "login", app, error(400, 401)],
    ["a request Hydra forgot", "login", app, error(400, 404)],
    [
      "the right password, asked for again",
      "login",
      { ...app, refresh: true },
      error(500, 401),
    ],
  ])(
    "goes to the page that says so after %s",
    async (_what, kind, form, no) => {
      kratos[`/self-service/${kind}`] = no;

      const response = await submit(kind, form);

      expect(response.status).toBe(422);
      expect(await response.json()).toMatchObject({
        redirect_browser_to: `/auth/login?login_challenge=${CHALLENGE}`,
      });
    },
  );

  it("is not over when Hydra itself fails", async () => {
    kratos["/self-service/login"] = error(500, 503);
    await expectUnanswered(await submit("login", app));
  });
});

// Kratos v26.2.0's errors for a form that it takes nothing from any more, for
// which Ory Elements opens the page's plain address, or shows nothing.
describe("a form that is over", () => {
  const ORIGIN = "https://dashboard.bex.co";
  const signedInElsewhere = () =>
    json({ error: { id: "security_csrf_violation", code: 403 } }, 403);
  const signedOutElsewhere = () =>
    json({ error: { id: "session_aal1_required", code: 401 } }, 401);
  const deleted = () => json({ error: { code: 404 } }, 404);
  const late = () =>
    json(
      {
        error: { id: "self_service_flow_expired", code: 410 },
        use_flow_id: "without-the-request",
      },
      410,
    );

  const openAt = (path: string) => {
    const { pathname, search } = new URL(path, ORIGIN);
    vi.stubGlobal("location", { origin: ORIGIN, pathname, search });
  };

  /** Where the page opens again; the submit itself was sent once. */
  async function startsOverAt(response: Response, kind: string) {
    expect(response.status).toBe(422);
    const { redirect_browser_to: to } = (await response.json()) as {
      redirect_browser_to: string;
    };
    const submits = asked.filter((path) => path === `/self-service/${kind}`);
    expect(submits).toHaveLength(1);
    const { pathname, searchParams } = new URL(to, ORIGIN);
    return { pathname, ...Object.fromEntries(searchParams) };
  }

  const app = { login_challenge: CHALLENGE };
  const next = { next: "/billing?tab=plan" };
  const page = (path: string, search: Record<string, string>) =>
    `${path}?${new URLSearchParams(search)}`;

  it.each([
    ["an app's sign-in", "login", "/auth/login", app, signedInElsewhere],
    ["a sign-in", "login", "/auth/login", next, signedInElsewhere],
    ["an app's sign-up", "registration", "/auth/sign-up", app, late],
    ["a sign-up", "registration", "/auth/sign-up", next, deleted],
    ["a reset", "recovery", "/auth/forgot-password", {}, signedInElsewhere],
    ["a verification", "verification", "/auth/verification", next, late],
    ["Account Settings", "settings", "/settings", {}, deleted],
  ])(
    "starts over at %s's own address",
    async (_what, kind, pathname, search, answer) => {
      openAt(page(pathname, search));
      kratos[`/self-service/${kind}`] = answer;

      const response = await submit(
        kind,
        flow([], {
          return_to: `${ORIGIN}${kind === "settings" ? pathname : "/"}`,
        }),
      );

      expect(await startsOverAt(response, kind)).toEqual({
        pathname,
        ...search,
        flow: "expired",
      });
    },
  );

  // Kratos v26.2.0 after too many wrong codes: another reset, which goes on to
  // the dashboard.
  describe("a reset that Kratos began anew", () => {
    const again = flow([], {
      id: "f-2",
      return_to: `${ORIGIN}/`,
      ui: { nodes: [], messages: [{ id: 4060001 }] },
    });
    const send = (path: string, kind = "recovery") => {
      openAt("/auth/forgot-password");
      kratos[`/self-service/${kind}`] = () => json(again);
      return submit(kind, flow([], { return_to: ORIGIN + path }), {
        method: "code",
        code: "000000",
      });
    };

    it.each([
      ["app", `/auth/login?login_challenge=${CHALLENGE}`, app],
      ["page", next.next, next],
    ])(
      "starts over for the %s that the first one was for",
      async (_what, path, purpose) => {
        const response = await send(path);
        expect(await startsOverAt(response, "recovery")).toEqual({
          pathname: "/auth/forgot-password",
          ...purpose,
          flow: "expired",
        });
      },
    );

    it.each([
      ["the first one was for neither", "/", "recovery"],
      ["it is a verification", next.next, "verification"],
    ])("is Kratos's to word when %s", async (_when, path, kind) => {
      const response = await send(path, kind);
      expect(response.status).toBe(200);
      expect(await response.json()).toMatchObject(again);
    });
  });

  // Kratos sends the browser on to it with nothing but the flow in the address.
  describe("at a second factor", () => {
    const factor = (rest: Record<string, unknown> = {}) =>
      flow([], {
        requested_aal: "aal2",
        return_to: `${ORIGIN}/billing?tab=plan`,
        ...rest,
      });
    const code = { method: "totp", totp_code: "123456" };

    beforeEach(() => {
      openAt("/auth/login");
      kratos["/sessions/whoami"] = () =>
        json({ error: { id: "session_aal2_required" } }, 403);
    });

    it.each([
      ["another tab signed out", signedOutElsewhere],
      ["another tab signed out and in", signedInElsewhere],
    ])("keeps what the sign-in was for when %s", async (_what, answer) => {
      kratos["/self-service/login"] = answer;

      const response = await submit(
        "login",
        factor({ oauth2_login_challenge: CHALLENGE }),
        code,
      );

      expect(await startsOverAt(response, "login")).toEqual({
        pathname: "/auth/login",
        ...app,
        ...next,
        aal: "aal2",
        flow: "expired",
      });
    });

    it.each([
      ["another site", "https://evil.example/billing"],
      ["an address that is none", "//evil.example"],
    ])("goes to no page of %s", async (_what, return_to) => {
      kratos["/self-service/login"] = signedOutElsewhere;
      const response = await submit("login", factor({ return_to }), code);
      expect(await startsOverAt(response, "login")).toEqual({
        pathname: "/auth/login",
        aal: "aal2",
        flow: "expired",
      });
    });

    // Kratos's general refusal is all that it says once the hour is over.
    it.each([
      ["starts over after its hour", -1000, 422],
      ["keeps Kratos's answer before that", 60_000, 400],
    ])("%s", async (_what, left, status) => {
      const form = factor({
        expires_at: new Date(Date.now() + left).toISOString(),
      });
      kratos["/self-service/login"] = () =>
        json({ ...form, ui: { nodes: [], messages: [{ id: 4000001 }] } }, 400);
      expect((await submit("login", form, code)).status).toBe(status);
    });

    it("says that someone is signed in, and goes on as nobody by itself", async () => {
      kratos["/self-service/login"] = signedInElsewhere;
      kratos["/sessions/whoami"] = () => json({ id: "s-2", active: true });

      const response = await submit("login", factor(), code);

      expect(response.status).toBe(400);
      expect(await response.json()).toMatchObject({
        ui: { messages: [{ id: SIGNED_IN_MEANWHILE_MESSAGE_ID }] },
      });
    });
  });

  it.each([
    [
      "Kratos sends the browser on itself",
      "/settings",
      () =>
        json(
          {
            error: { id: "session_refresh_required", code: 403 },
            redirect_browser_to: `${KRATOS}/self-service/login/browser`,
          },
          403,
        ),
      403,
    ],
    [
      "the answer is not Kratos's",
      "/settings",
      () => new Response("404 page not found", { status: 404 }),
      404,
    ],
    ["the page draws no form of Kratos's", "/setup/password", deleted, 404],
  ])(
    "is the caller's to handle when %s",
    async (_what, path, answer, status) => {
      openAt(path);
      kratos["/self-service/settings"] = answer;
      expect((await submit("settings", flow([]))).status).toBe(status);
    },
  );
});
