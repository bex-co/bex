import { beforeEach, describe, expect, it, vi } from "vitest";
import { renderHook, waitFor } from "@testing-library/react";
import { withholdAnswers } from "@/test/withhold-answers";
import { createFrontendApi } from "@/common/lib/ory/frontend";
import {
  clearStoredOryFlow,
  useOryFlow,
  type UseOryFlowOptions,
} from "../use-ory-flow";

// An app's sign-in (a `login_challenge`), through the real Ory client: only
// Kratos's answers are the test's. use-ory-flow.test.tsx has the other flows.
const navigate = vi.fn();
vi.mock("@tanstack/react-router", () => ({ useNavigate: () => navigate }));

const json = (body: unknown, status = 200) =>
  new Response(JSON.stringify(body), {
    status,
    headers: { "content-type": "application/json" },
  });

/** Kratos v26.2.0's error when it cannot get the challenge from Hydra. */
const noChallenge = (code: number) =>
  json(
    { error: { code, reason: "Unable to get OAuth 2.0 Login Challenge." } },
    code,
  );

const FLOW = { id: "flow-1", ui: { nodes: [] } };
const kratos = vi.fn<(url: URL) => Response>();
const asked = () => kratos.mock.calls.map(([url]) => url);

beforeEach(() => {
  window.sessionStorage.clear();
  window.history.replaceState(null, "");
  navigate.mockReset();
  kratos.mockReset().mockImplementation(() => json(FLOW));
  vi.stubGlobal("fetch", async (url: string) => kratos(new URL(url)));
});

describe.each(["login", "registration"] as const)(
  "useOryFlow, a %s flow for an app",
  (kind) => {
    const open = () =>
      renderHook(() =>
        useOryFlow(kind, undefined, { loginChallenge: "challenge-1" }),
      ).result;

    it("is unavailable when Kratos never answers", async () => {
      withholdAnswers("login_challenge=");

      const result = open();

      await waitFor(() => expect(result.current).toBe("unavailable"));
      expect(asked()).toHaveLength(1);
    });

    it("is unavailable when Hydra did not answer Kratos", async () => {
      kratos.mockImplementation(() => noChallenge(500));

      const result = open();

      await waitFor(() => expect(result.current).toBe("unavailable"));
      expect(asked()).toHaveLength(1);
    });

    it("keeps the limit when it asks again without the return address", async () => {
      kratos.mockImplementationOnce(() =>
        json({ error: { id: "self_service_flow_return_to_forbidden" } }, 400),
      );
      withholdAnswers("/browser?login_challenge=");

      const result = open();

      await waitFor(() => expect(result.current).toBe("unavailable"));
      expect(asked()).toHaveLength(2);
    });

    it("has ended when Hydra refuses the challenge", async () => {
      kratos.mockImplementation(() => noChallenge(400));

      const result = open();

      await waitFor(() => expect(result.current).toBe("ended"));
      expect(asked()).toHaveLength(1);
    });

    it("has not ended when Kratos refuses the visit for its own reason", async () => {
      vi.stubGlobal("location", {
        href: "",
        origin: "https://dashboard.bex.co",
      });
      kratos.mockImplementation(() =>
        json({ error: { id: "security_csrf_violation" } }, 400),
      );

      const result = open();

      await waitFor(() =>
        expect(window.location.href).toContain("login_challenge=challenge-1"),
      );
      expect(result.current).toBeNull();
    });
  },
);

// The person reads the code in another app, and the browser loads the page again
// when they come back.
describe("useOryFlow, a page that waits for a code", () => {
  const EXPIRED = "The interaction expired. Please try again.";
  const waiting = {
    id: "sign-up-1",
    state: "sent_email",
    oauth2_login_challenge: "challenge-1",
    ui: { nodes: [] },
  };
  const gone = () => json({ error: { id: "self_service_flow_expired" } }, 410);

  /** Kratos: `read` for a flow read back, and a new flow for its app. */
  const answers = (read: () => Response) =>
    kratos.mockImplementation((url) =>
      url.pathname.endsWith("/flows")
        ? read()
        : json({
            ...FLOW,
            oauth2_login_challenge: url.searchParams.get("login_challenge"),
          }),
    );

  /** Kratos has just sent the code: the answer to the page's submit. */
  async function sendCode(flow: object = waiting) {
    kratos.mockImplementationOnce(() => json({ ...FLOW, ...flow }, 400));
    await createFrontendApi()
      .updateRegistrationFlow({
        flow: "sign-up-1",
        updateRegistrationFlowBody: {
          method: "code",
          traits: { email: "dev@example.com" },
        },
      })
      .catch(() => undefined);
    kratos.mockClear();
  }

  const load = (loginChallenge?: string) =>
    renderHook(() => useOryFlow("registration", undefined, { loginChallenge }))
      .result;

  type Shown = { current: ReturnType<typeof load>["current"] };
  /** What the form shows above its fields. */
  const words = ({ current }: Shown) =>
    current && typeof current !== "string"
      ? current.ui.messages?.map(({ text }) => text)
      : null;

  const read = () =>
    asked()
      .filter((url) => url.pathname.endsWith("/flows"))
      .map((url) => url.searchParams.get("id"));

  it("goes on when the page is loaded again", async () => {
    answers(() => json(waiting));
    await sendCode();

    const result = load("challenge-1");

    await waitFor(() => expect(result.current).toMatchObject(waiting));
    expect(asked()).toHaveLength(1);
    expect(read()).toEqual(["sign-up-1"]);
    // The tab's next ordinary visit must not find it.
    expect(window.sessionStorage).toHaveLength(0);
  });

  it("starts anew on another app's request", async () => {
    answers(() => json(waiting));
    await sendCode();
    window.history.pushState(null, "");

    const result = load("challenge-2");

    await waitFor(() =>
      expect(result.current).toMatchObject({
        ...FLOW,
        oauth2_login_challenge: "challenge-2",
      }),
    );
    expect(read()).toEqual([]);
  });

  it("starts anew when Kratos has the flow for another request", async () => {
    answers(() => json(waiting));
    await sendCode();

    const result = load("challenge-2");

    await waitFor(() => expect(words(result)).toEqual([EXPIRED]));
    expect(result.current).toMatchObject({
      id: FLOW.id,
      oauth2_login_challenge: "challenge-2",
    });
  });

  it.each([
    ["is over", gone],
    [
      "belongs to another browser",
      () => json({ error: { id: "security_csrf_violation" } }, 403),
    ],
    [
      "has had its code taken",
      () => json({ ...waiting, state: "passed_challenge" }),
    ],
  ])("starts anew and says so when the flow %s", async (_, answer) => {
    answers(answer);
    await sendCode();

    const result = load("challenge-1");

    await waitFor(() => expect(words(result)).toEqual([EXPIRED]));
    expect(result.current).toMatchObject({
      id: FLOW.id,
      oauth2_login_challenge: "challenge-1",
    });

    // Once: the next load has nothing to go on with.
    kratos.mockClear();
    const next = load("challenge-1");
    await waitFor(() => expect(next.current).toMatchObject(FLOW));
    expect(words(next)).toBeUndefined();
    expect(asked()).toHaveLength(1);
  });

  it("keeps the flow while nobody answers for it", async () => {
    answers(() => noChallenge(500));
    await sendCode();

    const result = load("challenge-1");
    await waitFor(() => expect(result.current).toBe("unavailable"));

    answers(() => json(waiting));
    const again = load("challenge-1");
    await waitFor(() => expect(again.current).toMatchObject(waiting));
  });

  it("has ended when Hydra's time for the app's request is over", async () => {
    answers(() => noChallenge(400));
    await sendCode();
    kratos.mockImplementation(() => noChallenge(400));

    const result = load("challenge-1");

    await waitFor(() => expect(result.current).toBe("ended"));
  });

  it("stops waiting for a Hydra that never answers", async () => {
    await sendCode();
    withholdAnswers("/flows?id=");

    const result = load("challenge-1");

    await waitFor(() => expect(result.current).toBe("unavailable"));
    expect(asked()).toHaveLength(1);
  });

  it("does not come back once it is finished, or before the code is sent", async () => {
    answers(() => json(waiting));
    await sendCode();
    clearStoredOryFlow("registration");
    await sendCode({ state: "choose_method" });

    const result = load("challenge-1");

    await waitFor(() => expect(result.current).toMatchObject(FLOW));
    expect(read()).toEqual([]);
  });

  // The address that a form which is over sends the page to
  // (submit-unanswered.ts).
  it.each<[string, "login" | "registration", UseOryFlowOptions]>([
    ["an app's sign-up", "registration", { loginChallenge: "challenge-1" }],
    ["a sign-up", "registration", {}],
    [
      "an app's second factor",
      "login",
      { loginChallenge: "challenge-1", aal: "aal2" },
    ],
  ])("starts %s anew when its form is over", async (_what, kind, options) => {
    answers(() => json(waiting));
    const open = (flow?: string) =>
      renderHook(() => useOryFlow(kind, flow, options)).result;
    window.sessionStorage.setItem(`bex.ory-flow.${kind}`, "sign-up-1");
    open("expired");
    expect(window.sessionStorage).toHaveLength(0);
    const [{ state }] = navigate.mock.calls[0] as [{ state: unknown }];
    window.history.replaceState(state, "");

    const result = open();

    await waitFor(() => expect(words(result)).toEqual([EXPIRED]));
    expect(result.current).toMatchObject({
      id: FLOW.id,
      oauth2_login_challenge: options.loginChallenge,
    });
    expect(asked()).toHaveLength(1);
    expect(asked()[0].searchParams.get("aal")).toBe(options.aal ?? null);

    // Once: the next load has nothing to say.
    const next = open();
    await waitFor(() => expect(next.current).not.toBeNull());
    expect(words(next)).toBeUndefined();
  });

  describe("that no app began", () => {
    const own = { ...waiting, oauth2_login_challenge: undefined };

    it("goes on in a browser that lost its sessionStorage", async () => {
      answers(() => json(own));
      await sendCode(own);

      const result = load();

      await waitFor(() => expect(result.current).toMatchObject(own));
      expect(read()).toEqual(["sign-up-1"]);
    });

    it("says that it is over, and a form nobody filled in does not", async () => {
      answers(gone);
      window.sessionStorage.setItem("bex.ory-flow.registration", "untouched");
      const untouched = load();
      await waitFor(() => expect(untouched.current).toMatchObject(FLOW));
      expect(words(untouched)).toBeUndefined();

      window.sessionStorage.setItem("bex.ory-flow.registration", "sign-up-1");
      await sendCode(own);
      const result = load();
      await waitFor(() => expect(words(result)).toEqual([EXPIRED]));
    });
  });

  // Kratos sends the browser to the login page for it, without the challenge in
  // the address: the flow holds it.
  it("goes on at an authenticator's code too", async () => {
    const factor = {
      ...waiting,
      state: "choose_method",
      requested_aal: "aal2",
    };
    answers(() => json(factor));
    window.sessionStorage.setItem("bex.ory-flow.login", "sign-up-1");
    const login = () => renderHook(() => useOryFlow("login", undefined)).result;
    const before = login();
    await waitFor(() => expect(before.current).toMatchObject(factor));
    window.sessionStorage.clear();

    const result = login();

    await waitFor(() => expect(result.current).toMatchObject(factor));
    expect(read()).toEqual(["sign-up-1", "sign-up-1"]);
  });
});
