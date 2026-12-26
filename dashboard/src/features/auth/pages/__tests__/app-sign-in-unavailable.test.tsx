import { expect, it, vi } from "vitest";
import { fireEvent, render, screen } from "@testing-library/react";
import { withholdAnswers } from "@/test/withhold-answers";

// Both pages with their real flow hook; only Kratos is the test's.
const navigate = vi.fn();
vi.mock("@tanstack/react-router", async (orig) => ({
  ...(await orig<typeof import("@tanstack/react-router")>()),
  useLoaderData: () => [],
  useNavigate: () => navigate,
  useRouter: () => ({}),
  useSearch: () => ({ login_challenge: "challenge-1" }),
}));
vi.mock("@/features/invites/use-signed-out-invite", () => ({
  useSignedOutInviteName: () => null,
}));

import LoginPage from "@/features/auth/pages/login-page";
import RegisterPage from "@/features/auth/pages/register-page";

it.each([
  ["login", LoginPage],
  ["sign-up", RegisterPage],
])(
  "the %s page offers an app's sign-in again when nobody answers for it",
  async (_page, Page) => {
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
  },
);
