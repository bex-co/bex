import { beforeEach, describe, expect, it, vi } from "vitest";
import { renderHook, waitFor } from "@testing-library/react";
import { withholdAnswers } from "@/test/withhold-answers";
import { useOryFlow } from "../use-ory-flow";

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

    it("is the dashboard's own when Hydra refuses the challenge", async () => {
      kratos.mockImplementation((url) =>
        url.searchParams.has("login_challenge") ? noChallenge(400) : json(FLOW),
      );

      const result = open();

      await waitFor(() => expect(result.current).toMatchObject(FLOW));
      expect(asked()).toHaveLength(2);
    });
  },
);
