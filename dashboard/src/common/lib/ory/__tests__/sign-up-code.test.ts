import { beforeEach, describe, expect, it, vi } from "vitest";
import type { UiNode } from "@ory/client-fetch";
import { createSignUpCodeFetch } from "@/common/lib/ory/sign-up-code";
import {
  rememberOAuthContinue,
  takeOAuthContinue,
} from "@/features/onboarding/lib/password-setup";

const KRATOS = "https://auth.bex.co/self-service";
const SUBMIT = `${KRATOS}/registration?flow=f-1`;

function node(
  group: string,
  name: string,
  value?: unknown,
  type = "submit",
): UiNode {
  return {
    type: "input",
    group,
    attributes: { node_type: "input", name, type, value, disabled: false },
    messages: [],
    meta: {},
  } as unknown as UiNode;
}
const csrf = (value: string) => node("default", "csrf_token", value, "hidden");
const emailStep = [
  csrf("c-1"),
  node("default", "traits.email", "a@acme.example", "email"),
  node("profile", "method", "profile"),
];
const passwordChoice = [
  node("password", "password", undefined, "password"),
  node("password", "method", "password"),
];
/** Kratos's answer to the email step: how to go on. */
const choice = (...methods: UiNode[]) => [
  csrf("c-2"),
  node("default", "traits.email", "a@acme.example", "hidden"),
  ...methods,
  node("profile", "screen", "previous"),
];
/** Kratos's code step, whose "back" goes to that choice. */
const codeStep = [
  csrf("c-3"),
  node("code", "code", undefined, "text"),
  node("code", "method", "code"),
  node("profile", "screen", "credential-selection"),
];

const json = (status: number, body: unknown) =>
  new Response(JSON.stringify(body), {
    status,
    headers: { "content-type": "application/json" },
  });
const flow = (nodes: UiNode[], rest: Record<string, unknown> = {}) => ({
  id: "f-1",
  ui: { nodes, messages: [] },
  ...rest,
});

/** The wrapped fetch over a Kratos that gives these answers in turn. */
function kratos(...answers: Response[]) {
  const fetchFn = vi.fn<typeof fetch>();
  for (const answer of answers) fetchFn.mockResolvedValueOnce(answer);
  return {
    fetchFn,
    fetch: createSignUpCodeFetch(fetchFn),
    sent: (call: number) =>
      JSON.parse(fetchFn.mock.calls[call]?.[1]?.body as string) as Record<
        string,
        unknown
      >,
  };
}
const post = (body: Record<string, unknown>) => ({
  method: "POST",
  body: JSON.stringify(body),
});
const emailSubmit = post({
  method: "profile",
  csrf_token: "c-1",
  traits: { email: "a@acme.example" },
});
type Body = {
  active?: string;
  ui: { nodes: UiNode[] };
  continue_with: { action: string; redirect_browser_to: string }[];
};
const read = async (response: Response) => (await response.json()) as Body;
const names = (body: Body) =>
  body.ui.nodes.map(({ group, attributes }) => {
    const { name, value } = attributes as { name: string; value?: unknown };
    return `${group}:${name}=${String(value ?? "")}`;
  });

beforeEach(() => sessionStorage.clear());

describe("the email step", () => {
  it("asks for the code at once when Kratos offers one", async () => {
    const k = kratos(
      json(
        400,
        flow(choice(node("code", "method", "code"), ...passwordChoice)),
      ),
      json(400, flow(codeStep, { active: "code" })),
    );
    const body = await read(await k.fetch(SUBMIT, emailSubmit));
    expect(k.fetchFn).toHaveBeenCalledTimes(2);
    expect(k.sent(1)).toEqual({
      method: "code",
      csrf_token: "c-2",
      traits: { email: "a@acme.example" },
    });
    expect(body.active).toBe("code");
    expect(names(body)).toContain("code:method=code");
  });

  it("leaves a Kratos that offers no code to its password step", async () => {
    const answer = json(400, flow(choice(...passwordChoice)));
    const k = kratos(answer);
    expect(await k.fetch(SUBMIT, emailSubmit)).toBe(answer);
    expect(k.fetchFn).toHaveBeenCalledTimes(1);
  });

  it("asks for no code while the email is refused", async () => {
    const k = kratos(json(400, flow(emailStep)));
    await k.fetch(SUBMIT, emailSubmit);
    expect(k.fetchFn).toHaveBeenCalledTimes(1);
  });
});

describe("the code step", () => {
  it("goes back to the email, not to a choice of methods", async () => {
    const k = kratos(json(200, flow(codeStep, { active: "code" })));
    const body = await read(
      await k.fetch(`${KRATOS}/registration/flows?id=f-1`),
    );
    expect(names(body)).toContain("profile:screen=previous");
    expect(names(body)).not.toContain("profile:screen=credential-selection");
  });

  it("is over once the email step is back, though Kratos still calls it active", async () => {
    const k = kratos(json(400, flow(emailStep, { active: "code" })));
    const body = await read(
      await k.fetch(SUBMIT, post({ screen: "previous", method: "profile" })),
    );
    expect(k.fetchFn).toHaveBeenCalledTimes(1);
    expect(body.active).toBeUndefined();
  });

  it("never offers a password in its place", async () => {
    const k = kratos(
      json(200, flow([...codeStep, ...passwordChoice], { active: "code" })),
    );
    const body = await read(
      await k.fetch(`${KRATOS}/registration/flows?id=f-1`),
    );
    expect(names(body).filter((n) => n.startsWith("password:"))).toEqual([]);
  });
});

it.each([
  ["passed_challenge", 4010003, 4000007],
  // Refused for another reason, or not after a code: Kratos's own answer.
  ["passed_challenge", 4000028, 4000028],
  ["choose_method", 4010003, 4010003],
])("a refusal in state %s with message %i says %i", async (state, id, says) => {
  const refused = flow(codeStep, { active: "code", state });
  const k = kratos(
    json(400, {
      ...refused,
      ui: { ...refused.ui, messages: [{ id, type: "error", text: "" }] },
    }),
  );
  const body = await read(
    await k.fetch(SUBMIT, post({ method: "code", code: "123456" })),
  );
  expect(body.ui).toMatchObject({ messages: [{ id: says, type: "error" }] });
});

describe("an accepted code", () => {
  const accepted = (to: string, method = "code") =>
    json(200, {
      session: { id: "s-1", authentication_methods: [{ method, aal: "aal1" }] },
      continue_with: [
        { action: "redirect_browser_to", redirect_browser_to: to },
      ],
    });
  const codeSubmit = post({ method: "code", code: "123456" });

  it("goes to the password step, keeping where the person was headed", async () => {
    const k = kratos(
      accepted(`${window.location.origin}/services/new?type=web`),
    );
    const body = await read(await k.fetch(SUBMIT, codeSubmit));
    expect(body.continue_with).toEqual([
      {
        action: "redirect_browser_to",
        redirect_browser_to: `${window.location.origin}/setup/password?next=%2Fservices%2Fnew%3Ftype%3Dweb`,
      },
    ]);
    expect(takeOAuthContinue("s-1")).toBeUndefined();
  });

  it("keeps the authorization a client began until the password is set", async () => {
    const hydra = "https://oauth.bex.co/oauth2/auth?login_verifier=v";
    const k = kratos(accepted(hydra));
    const body = await read(await k.fetch(SUBMIT, codeSubmit));
    expect(body.continue_with[0]?.redirect_browser_to).toBe(
      `${window.location.origin}/setup/password`,
    );
    expect(takeOAuthContinue("s-1")).toBe(hydra);
  });

  it("forgets the authorization of an earlier sign-up in the tab", async () => {
    rememberOAuthContinue(
      "https://oauth.bex.co/oauth2/auth?login_verifier=a",
      "s-1",
    );
    const k = kratos(accepted(`${window.location.origin}/`));
    await k.fetch(SUBMIT, codeSubmit);
    expect(takeOAuthContinue("s-1")).toBeUndefined();
  });

  it("leaves a sign-up of another kind to Kratos's destination", async () => {
    const to = "https://dashboard.bex.co/auth/verification?flow=v-1";
    const k = kratos(accepted(to, "password"));
    const body = await read(await k.fetch(SUBMIT, codeSubmit));
    expect(body.continue_with[0]?.redirect_browser_to).toBe(to);
  });
});

it("a provider's refusal is the email step again, still with its reason", async () => {
  const messages = [{ id: 4100007, type: "error", text: "not verified" }];
  const k = kratos(
    json(200, {
      ...flow([], { active: "oidc" }),
      ui: {
        nodes: [emailStep[1], node("oidc", "provider", "github")],
        messages,
      },
    }),
  );
  const body = await read(await k.fetch(`${KRATOS}/registration/flows?id=f-1`));
  expect(body.active).toBeUndefined();
  expect(names(body)).toContain("profile:method=profile");
  expect(body.ui).toMatchObject({ messages });
});

describe("sign-in", () => {
  it("never offers an emailed code", async () => {
    const nodes = [
      node("default", "identifier", "", "text"),
      node("code", "method", "code"),
      ...passwordChoice,
    ];
    const k = kratos(json(200, flow(nodes)));
    const body = await read(
      await k.fetch(`${KRATOS}/login/browser?refresh=true`),
    );
    expect(names(body)).toEqual([
      "default:identifier=",
      "password:password=",
      "password:method=password",
    ]);
  });
});

it("recovery keeps its emailed code", async () => {
  const answer = json(200, flow(codeStep, { active: "code" }));
  const k = kratos(answer);
  expect(await k.fetch(`${KRATOS}/recovery?flow=f-1`)).toBe(answer);
});
