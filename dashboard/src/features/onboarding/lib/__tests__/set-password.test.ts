import { ResponseError } from "@ory/client-fetch";
import { beforeEach, describe, expect, it, onTestFinished, vi } from "vitest";
import { SUBMIT_UNANSWERED_MESSAGE_ID } from "@/common/lib/ory/submit-unanswered";
import { confirmEmailAgain, setPassword } from "../set-password";

const kratos = vi.hoisted(() => ({
  createBrowserSettingsFlow: vi.fn(),
  updateSettingsFlow: vi.fn(),
  createBrowserLoginFlow: vi.fn(),
  updateLoginFlow: vi.fn(),
  createBrowserRecoveryFlow: vi.fn(),
  updateRecoveryFlow: vi.fn(),
}));
const endBrowserSession = vi.hoisted(() => vi.fn());
vi.mock("@/common/lib/ory/frontend", () => ({
  createFrontendApi: () => kratos,
}));
vi.mock("@/common/lib/ory/logout", () => ({ endBrowserSession }));

const EMAIL = "a@acme.example";
const flow = (id: string) => ({
  id,
  ui: {
    nodes: [
      {
        attributes: {
          node_type: "input",
          name: "csrf_token",
          value: `csrf-${id}`,
        },
      },
    ],
  },
});
const refused = (status: number, body: unknown) =>
  new ResponseError(new Response(JSON.stringify(body), { status }));
const fieldError = (id: number) =>
  refused(400, {
    ui: {
      nodes: [{ messages: [{ id, type: "error", text: "no" }] }],
      messages: [],
    },
  });

beforeEach(() => {
  vi.resetAllMocks();
  sessionStorage.clear();
  kratos.createBrowserSettingsFlow.mockResolvedValue(flow("set"));
  kratos.createBrowserLoginFlow.mockResolvedValue(flow("login"));
  kratos.createBrowserRecoveryFlow.mockResolvedValue(flow("rec"));
});

describe("setPassword", () => {
  it("saves the password, then signs the same session in with it", async () => {
    expect(await setPassword(EMAIL, "pw-1")).toEqual({ status: "done" });
    expect(kratos.updateSettingsFlow).toHaveBeenCalledWith({
      flow: "set",
      updateSettingsFlowBody: {
        method: "password",
        password: "pw-1",
        csrf_token: "csrf-set",
      },
    });
    expect(kratos.createBrowserLoginFlow).toHaveBeenCalledWith({
      refresh: true,
    });
    expect(kratos.updateLoginFlow).toHaveBeenCalledWith({
      flow: "login",
      updateLoginFlowBody: {
        method: "password",
        identifier: EMAIL,
        password: "pw-1",
        csrf_token: "csrf-login",
      },
    });
  });

  it("gives Kratos's reason for refusing the password, and signs in with nothing", async () => {
    kratos.updateSettingsFlow.mockRejectedValue(fieldError(4000032));
    expect(await setPassword(EMAIL, "pw")).toMatchObject({
      status: "refused",
      message: { id: 4000032 },
    });
    expect(kratos.updateLoginFlow).not.toHaveBeenCalled();
  });

  it("finishes a try that saved the password but did not sign in", async () => {
    kratos.updateLoginFlow.mockRejectedValueOnce(new TypeError("offline"));
    expect(await setPassword(EMAIL, "pw-1")).toEqual({
      status: "refused",
      message: null,
    });
    kratos.updateSettingsFlow.mockRejectedValue(fieldError(4000039));
    expect(await setPassword(EMAIL, "pw-1")).toEqual({ status: "done" });
  });

  it("says that no answer came when the password may have been saved", async () => {
    const { createFrontendApi } = await vi.importActual<
      typeof import("@/common/lib/ory/frontend")
    >("@/common/lib/ory/frontend");
    const api = createFrontendApi();
    kratos.createBrowserSettingsFlow.mockImplementation(() =>
      api.createBrowserSettingsFlow(),
    );
    kratos.updateSettingsFlow.mockImplementation(
      (request: Parameters<typeof api.updateSettingsFlow>[0]) =>
        api.updateSettingsFlow(request),
    );
    vi.stubGlobal("fetch", async (_url: string, init?: RequestInit) => {
      if (init?.method === "POST") throw new TypeError("Failed to fetch");
      return Response.json({ id: "set", type: "browser", ui: { nodes: [] } });
    });
    onTestFinished(() => void vi.unstubAllGlobals());

    expect(await setPassword(EMAIL, "pw-1")).toMatchObject({
      status: "refused",
      message: { id: SUBMIT_UNANSWERED_MESSAGE_ID },
    });
  });

  it("asks for the email again when the session is too old", async () => {
    kratos.updateSettingsFlow.mockRejectedValue(
      refused(403, { error: { id: "session_refresh_required" } }),
    );
    expect(await setPassword(EMAIL, "pw-1")).toEqual({ status: "expired" });
  });
});

describe("confirmEmailAgain", () => {
  const stored = () => sessionStorage.getItem("bex.ory-flow.recovery");

  it("signs out, mails a recovery code and hands the flow to forgot-password", async () => {
    await confirmEmailAgain(EMAIL);
    expect(endBrowserSession.mock.invocationCallOrder[0]).toBeLessThan(
      kratos.createBrowserRecoveryFlow.mock.invocationCallOrder[0]!,
    );
    expect(kratos.updateRecoveryFlow).toHaveBeenCalledWith({
      flow: "rec",
      updateRecoveryFlowBody: {
        method: "code",
        email: EMAIL,
        csrf_token: "csrf-rec",
      },
    });
    expect(stored()).toBe("rec");
  });

  it("leaves forgot-password to start at the email when the code is not sent", async () => {
    kratos.updateRecoveryFlow.mockRejectedValue(new TypeError("offline"));
    await confirmEmailAgain(EMAIL);
    expect(stored()).toBeNull();
  });

  it("fails when the browser is still signed in", async () => {
    endBrowserSession.mockRejectedValue(new Error("logout failed"));
    await expect(confirmEmailAgain(EMAIL)).rejects.toThrow();
    expect(kratos.createBrowserRecoveryFlow).not.toHaveBeenCalled();
  });
});
