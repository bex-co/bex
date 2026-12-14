import { describe, expect, it, vi } from "vitest";
import {
  Configuration,
  FrontendApi,
  ResponseError,
  type UiNode,
  type UiText,
} from "@ory/client-fetch";
import {
  SUBMIT_THROTTLED_MESSAGE_ID,
  createSubmitThrottleFetch,
} from "../submit-throttle";

const AUTH = "https://auth.bex.co";

function input(
  name: string,
  type: string,
  value?: unknown,
  messages: UiText[] = [],
): UiNode {
  return {
    group: "default",
    type: "input",
    attributes: { node_type: "input", name, type, value, disabled: false },
    messages,
    meta: {},
  } as unknown as UiNode;
}

const WRONG_PASSWORD: UiText = {
  id: 4000006,
  type: "error",
  text: "The provided credentials are invalid, check for spelling mistakes in your password or username, email address, or phone number.",
};

/** A flow as Kratos holds it: an earlier refusal's messages still on it. */
function storedFlow(id: string, nodes: UiNode[]) {
  return {
    id,
    type: "browser",
    state: "choose_method",
    ui: {
      action: `${AUTH}/self-service/login?flow=${id}`,
      method: "POST",
      nodes,
      messages: [WRONG_PASSWORD],
    },
  };
}

/** What Traefik's RateLimit answers: 429, Retry-After, plain text, no Content-Type. */
const edge429 = () =>
  new Response("Too Many Requests", {
    status: 429,
    headers: { "Retry-After": "28" },
  });

const json = (body: unknown, status = 200) =>
  new Response(JSON.stringify(body), {
    status,
    headers: { "content-type": "application/json; charset=utf-8" },
  });

/** A fake network: the submit answers `submit`, a flow read answers `read`. */
function network(submit: () => Response, read: () => Response) {
  return vi.fn(async (url: RequestInfo | URL, init?: RequestInit) => {
    const href = String(url);
    if ((init?.method ?? "GET") === "POST") return submit();
    if (href.includes("/flows?id=")) return read();
    throw new Error(`unexpected request ${href}`);
  });
}

const submitInit = (body: unknown): RequestInit => ({
  method: "POST",
  credentials: "include",
  headers: { "Content-Type": "application/json", Accept: "application/json" },
  body: JSON.stringify(body),
});

describe("the edge's 429 on a self-service submit (w7/m1091)", () => {
  it("answers as Kratos answers a refused submit: 400 with the flow and only Render's words", async () => {
    const flow = storedFlow("f1", [
      input("csrf_token", "hidden", "tok"),
      input("identifier", "text", "", [WRONG_PASSWORD]),
      input("password", "password"),
      input("method", "submit", "password"),
    ]);
    const fetchFn = network(edge429, () => json(flow));

    const res = await createSubmitThrottleFetch(fetchFn)(
      `${AUTH}/self-service/login?flow=f1`,
      submitInit({
        method: "password",
        csrf_token: "tok",
        identifier: "dev@example.com",
        password: "hunter2",
      }),
    );

    expect(res.status).toBe(400);
    expect(res.headers.get("content-type")).toContain("application/json");
    const body = await res.json();
    expect(body.id).toBe("f1");
    expect(body.ui.messages).toEqual([
      {
        id: SUBMIT_THROTTLED_MESSAGE_ID,
        type: "error",
        text: "Too many attempts. Please try again in a few minutes.",
      },
    ]);
    const byName = (name: string) =>
      body.ui.nodes.find(
        (n: UiNode) => (n.attributes as { name: string }).name === name,
      );
    // The address stays in its field; the password is never copied back.
    expect(byName("identifier").attributes.value).toBe("dev@example.com");
    expect(byName("password").attributes.value).toBeUndefined();
    expect(byName("csrf_token").attributes.value).toBe("tok");
    // The earlier refusal's field error would read as this submit's.
    expect(byName("identifier").messages).toEqual([]);

    // The flow was read back from Kratos, with the browser's cookies.
    const [readUrl, readInit] = fetchFn.mock.calls[1];
    expect(String(readUrl)).toBe(`${AUTH}/self-service/login/flows?id=f1`);
    expect(readInit).toMatchObject({
      method: "GET",
      credentials: "include",
      headers: { Accept: "application/json" },
    });
  });

  it.each([
    [
      "registration",
      "traits.email",
      { method: "profile", traits: { email: "new@example.com" } },
    ],
    ["recovery", "email", { method: "code", email: "dev@example.com" }],
    ["verification", "email", { method: "code", email: "dev@example.com" }],
  ])("does the same for %s, keeping %s", async (kind, field, submitted) => {
    const flow = storedFlow("f2", [
      input(field, "email", ""),
      input("csrf_token", "hidden", "tok"),
    ]);
    const fetchFn = network(edge429, () => json(flow));

    const res = await createSubmitThrottleFetch(fetchFn)(
      `${AUTH}/self-service/${kind}?flow=f2`,
      submitInit(submitted),
    );

    expect(res.status).toBe(400);
    const body = await res.json();
    expect(body.ui.messages.map((m: UiText) => m.id)).toEqual([
      SUBMIT_THROTTLED_MESSAGE_ID,
    ]);
    expect(body.ui.nodes[0].attributes.value).toMatch(/@example\.com$/);
    expect(String(fetchFn.mock.calls[1][0])).toBe(
      `${AUTH}/self-service/${kind}/flows?id=f2`,
    );
  });

  it("never copies a code back", async () => {
    const flow = storedFlow("f3", [
      input("code", "text", ""),
      input("email", "email", "dev@example.com"),
    ]);
    const res = await createSubmitThrottleFetch(
      network(edge429, () => json(flow)),
    )(
      `${AUTH}/self-service/recovery?flow=f3`,
      submitInit({ method: "code", code: "123456" }),
    );
    const body = await res.json();
    expect(body.ui.nodes[0].attributes.value).toBe("");
    expect(body.ui.nodes[1].attributes.value).toBe("dev@example.com");
  });

  it("leaves the 429 alone when the flow cannot be read back", async () => {
    for (const read of [
      () => json({ error: { id: "self_service_flow_expired" } }, 410),
      () => {
        throw new TypeError("Failed to fetch");
      },
      () => json({ not: "a flow" }),
    ]) {
      const res = await createSubmitThrottleFetch(network(edge429, read))(
        `${AUTH}/self-service/login?flow=f1`,
        submitInit({ method: "password" }),
      );
      expect(res.status).toBe(429);
      expect(await res.text()).toBe("Too Many Requests");
    }
  });

  it("touches nothing but the edge's 429 on one of the four submits", async () => {
    const cases: Array<[string, RequestInit, () => Response]> = [
      // A submit Kratos answered itself.
      [
        `${AUTH}/self-service/login?flow=f1`,
        submitInit({}),
        () => json(storedFlow("f1", []), 400),
      ],
      // A JSON 429 is not the edge's.
      [
        `${AUTH}/self-service/login?flow=f1`,
        submitInit({}),
        () => json({ error: { code: 429 } }, 429),
      ],
      // Not a submit: a read, settings, a submit with no flow.
      [`${AUTH}/self-service/login/browser`, { method: "GET" }, edge429],
      [`${AUTH}/self-service/settings?flow=f1`, submitInit({}), edge429],
      [`${AUTH}/self-service/login`, submitInit({}), edge429],
    ];
    for (const [url, init, answer] of cases) {
      const original = answer();
      const fetchFn = vi.fn(async () => original);
      const res = await createSubmitThrottleFetch(fetchFn)(url, init);
      expect(res).toBe(original);
      expect(fetchFn).toHaveBeenCalledTimes(1);
    }
  });

  it("reaches Ory's client as the 400 it handles, and the next submit goes out as usual", async () => {
    const flow = storedFlow("f1", [input("identifier", "text", "")]);
    let throttled = true;
    const fetchFn = network(
      () => (throttled ? edge429() : json({ session: { id: "ses-1" } })),
      () => json(flow),
    );
    const api = new FrontendApi(
      new Configuration({
        basePath: AUTH,
        credentials: "include",
        fetchApi: createSubmitThrottleFetch(fetchFn),
      }),
    );
    const submit = () =>
      api.updateLoginFlow({
        flow: "f1",
        updateLoginFlowBody: {
          method: "password",
          identifier: "dev@example.com",
          password: "x",
        },
      });

    const refused = await submit().catch((e: unknown) => e);
    expect(refused).toBeInstanceOf(ResponseError);
    const response = (refused as ResponseError).response;
    expect(response.status).toBe(400);
    expect((await response.json()).ui.messages[0].id).toBe(
      SUBMIT_THROTTLED_MESSAGE_ID,
    );

    throttled = false;
    await expect(submit()).resolves.toMatchObject({ session: { id: "ses-1" } });
    const posts = fetchFn.mock.calls.filter(
      ([, init]) => init?.method === "POST",
    );
    expect(posts).toHaveLength(2);
  });
});
