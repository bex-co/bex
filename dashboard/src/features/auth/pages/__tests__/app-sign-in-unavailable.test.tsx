import { beforeEach, describe, expect, it, vi } from "vitest";
import { fireEvent, render, screen } from "@testing-library/react";
import { withholdAnswers } from "@/test/withhold-answers";

// Both pages with their real flow hook; only Kratos is the test's.
const navigate = vi.fn();
let session: object | null;
vi.mock("@tanstack/react-router", async (orig) => ({
  ...(await orig<typeof import("@tanstack/react-router")>()),
  useLoaderData: () => [],
  useNavigate: () => navigate,
  useRouteContext: () => ({ session }),
  useRouter: () => ({}),
  useSearch: () => ({ login_challenge: "challenge-1" }),
}));
vi.mock("@/features/invites/use-signed-out-invite", () => ({
  useSignedOutInviteName: () => null,
}));

import LoginPage from "@/features/auth/pages/login-page";
import RegisterPage from "@/features/auth/pages/register-page";

beforeEach(() => {
  session = null;
  navigate.mockReset();
});

describe.each([
  ["login", LoginPage],
  ["sign-up", RegisterPage],
])("the %s page of an app's sign-in", (_page, Page) => {
  it("offers it again when nobody answers for it", async () => {
    const reload = vi.fn();
    vi.stubGlobal("location", {
      href: "https://dashboard.bex.co/auth/login?login_challenge=challenge-1",
      origin: "https://dashboard.bex.co",
      reload,
    });
    vi.stubGlobal("fetch", async () => new Response("null"));
    withholdAnswers("login_challenge=");

    render(<Page />);

    expect(
      await screen.findByRole("heading", { name: "Authorization unavailable" }),
    ).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: "Try again" }));
    expect(reload).toHaveBeenCalledOnce();
  });

  // Kratos v26.2.0's answer once Hydra no longer takes the challenge. A live
  // session answers a flow for no app with `session_already_available`, which
  // took a new customer to the dashboard without a word (w42-routine/104).
  it.each([
    [
      "that the account is ready too, to someone signed in",
      {},
      "Your account is ready, but the app's request has ended. Start the connection again from the app that sent you here.",
    ],
    [
      "to someone signed out",
      null,
      "Start the connection again from the app that sent you here.",
    ],
  ])("says that it has ended, %s", async (_who, viewer, words) => {
    session = viewer;
    vi.stubGlobal("fetch", async (url: string) =>
      Response.json(
        {
          error: new URL(url).searchParams.has("login_challenge")
            ? { code: 400, reason: "Unable to get OAuth 2.0 Login Challenge." }
            : { code: 400, id: "session_already_available" },
        },
        { status: 400 },
      ),
    );

    render(<Page />);

    expect(
      await screen.findByRole("heading", { name: "Authorization expired" }),
    ).toBeInTheDocument();
    expect(screen.getByText(words)).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Go home" })).toHaveAttribute(
      "href",
      "/",
    );
    expect(navigate).not.toHaveBeenCalled();
  });
});
