import { describe, it, expect, vi, beforeEach } from "vitest";
import { renderToString } from "react-dom/server";
import { fireEvent, render, renderHook, screen } from "@testing-library/react";
import type {
  DeviceErrorCode,
  DeviceView,
} from "@/common/server-fn/hydra-device";

// The page is a pure render of the loader data the route's GET handler
// produced (mirrors consent-page.test.tsx) — mock the route accessor so the
// test drives that data directly, with no router mount and no Hydra.
const routeData = vi.hoisted(() => ({
  device: null as DeviceView | null,
  deviceErrorCode: null as DeviceErrorCode | null,
  userCode: undefined as string | undefined,
  challenge: undefined as string | undefined,
}));
vi.mock("@tanstack/react-router", async (orig) => ({
  ...(await orig<typeof import("@tanstack/react-router")>()),
  getRouteApi: () => ({
    useLoaderData: () => ({
      device: routeData.device,
      deviceErrorCode: routeData.deviceErrorCode,
    }),
    useSearch: () => ({
      user_code: routeData.userCode,
      device_challenge: routeData.challenge,
    }),
  }),
}));

import DeviceConfirmPage from "@/features/auth/pages/device-confirm-page";
import { useDeviceCode } from "@/features/auth/lib/device-code";

const view = (overrides: Partial<DeviceView> = {}): DeviceView => ({
  userCode: "ABCD-EFGH",
  challenge: "challenge-1",
  ...overrides,
});

const replace = vi.fn();
const reload = vi.fn();
const submit = vi.spyOn(HTMLFormElement.prototype, "submit");

beforeEach(() => {
  routeData.device = null;
  routeData.deviceErrorCode = null;
  routeData.userCode = undefined;
  routeData.challenge = undefined;
  replace.mockClear();
  reload.mockClear();
  submit.mockReset().mockImplementation(() => {});
  sessionStorage.clear();
  vi.stubGlobal("location", {
    href: "https://dashboard.bex.co/auth/device?user_code=ABCD-EFGH&device_challenge=challenge-1",
    replace,
    reload,
  });
});

describe("DeviceConfirmPage", () => {
  it("posts the code at once, with no click, and leaves it in the tab for the consent page", () => {
    routeData.device = view();

    const { container, rerender } = render(<DeviceConfirmPage />);
    rerender(<DeviceConfirmPage />);

    expect(submit).toHaveBeenCalledTimes(1);
    const form = container.querySelector("form")!;
    expect(submit.mock.contexts[0]).toBe(form);
    expect(form.getAttribute("method")).toBe("POST");
    expect(form.getAttribute("action")).toBe("/auth/device");
    expect(Object.fromEntries(new FormData(form))).toEqual({
      user_code: "ABCD-EFGH",
      device_challenge: "challenge-1",
    });
    const { result } = renderHook(() => useDeviceCode());
    expect(result.current).toBe("ABCD-EFGH");
  });

  it("posts nothing for a page with no code to pair", () => {
    routeData.deviceErrorCode = "invalid_code";

    render(<DeviceConfirmPage />);

    expect(submit).not.toHaveBeenCalled();
  });

  it("can be sent on by hand when its script does not post", () => {
    routeData.device = view();

    const html = renderToString(<DeviceConfirmPage />);

    expect(html).toMatch(/<button[^>]*type="submit"[^>]*>Continue<\/button>/);
  });

  it("reloads as a document when it arrives by client-side navigation with a code + challenge", () => {
    // The login-first bounce returns here via the router, which never runs
    // the GET server handler — so there is no device view to render.
    // Reloading is what makes the handler answer.
    routeData.device = null;
    routeData.userCode = "ABCD-EFGH";
    routeData.challenge = "challenge-1";

    render(<DeviceConfirmPage />);

    expect(replace).toHaveBeenCalledWith(
      "https://dashboard.bex.co/auth/device?user_code=ABCD-EFGH&device_challenge=challenge-1",
    );
  });

  it("shows the expired state — not a reload loop — when there is no code/challenge at all", () => {
    routeData.device = null;
    routeData.userCode = undefined;
    routeData.challenge = undefined;

    render(<DeviceConfirmPage />);

    expect(replace).not.toHaveBeenCalled();
    expect(screen.getByRole("link")).toHaveAttribute("href", "/");
  });

  // w10/m8 t001: a recoverable GET/POST failure renders inside AuthPageShell
  // with error-specific copy instead of the bare text body handleDeviceVerification
  // used to return directly.
  it.each([
    ["missing_code", "Device code expired"],
    ["invalid_code", "Device code expired"],
    ["unconfigured", "Device authorization unavailable"],
    ["unexpected_client", "Authorization refused"],
    ["denied", "Sign-in not approved"],
  ] satisfies [DeviceErrorCode, string][])(
    "renders the %s error state with its own copy",
    (code, expectedTitle) => {
      routeData.device = null;
      routeData.deviceErrorCode = code;
      routeData.userCode = "ABCD-EFGH";
      routeData.challenge = "challenge-1";

      render(<DeviceConfirmPage />);

      expect(screen.getByText(expectedTitle)).toBeInTheDocument();
    },
  );

  it("offers a retry of the same URL when the session could not be checked (w39/m3)", () => {
    routeData.deviceErrorCode = "session_unavailable";
    routeData.challenge = "challenge-1";

    render(<DeviceConfirmPage />);

    expect(
      screen.getByText("Device authorization unavailable"),
    ).toBeInTheDocument();
    expect(reload).not.toHaveBeenCalled();
    fireEvent.click(screen.getByRole("button", { name: "Try again" }));
    expect(reload).toHaveBeenCalledOnce();
  });

  it("never reloads a recovered error code — the handler already answered", () => {
    routeData.device = null;
    routeData.deviceErrorCode = "invalid_code";
    routeData.userCode = "ABCD-EFGH";
    routeData.challenge = "challenge-1";

    render(<DeviceConfirmPage />);

    expect(replace).not.toHaveBeenCalled();
    expect(screen.getByRole("link")).toHaveAttribute("href", "/");
  });
});
