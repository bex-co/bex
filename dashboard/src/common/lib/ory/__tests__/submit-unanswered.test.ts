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
