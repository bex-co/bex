import { expect, it } from "vitest";
import { render, screen } from "@testing-library/react";
import {
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRouter,
} from "@tanstack/react-router";
import { OryIntl } from "@/common/lib/ory/ory-intl";
import { oryRegistrationFormOverrides } from "@/common/lib/ory/registration-form-overrides";

const Content = oryRegistrationFormOverrides.Message!.Content!;

function renderMessage(id: number, at = "/") {
  const root = createRootRoute({
    component: () => (
      <OryIntl>
        <Content message={{ id, type: "error", text: "Kratos's text" }} />
      </OryIntl>
    ),
  });
  const router = createRouter({
    routeTree: root,
    history: createMemoryHistory({ initialEntries: [at] }),
  });
  render(<RouterProvider router={router} />);
}

it("an email that has an account gets the ways into it", async () => {
  renderMessage(4000007);
  expect(await screen.findByRole("link", { name: "Sign in" })).toHaveAttribute(
    "href",
    "/auth/login",
  );
  expect(
    screen.getByRole("link", { name: "Reset or set a password" }),
  ).toHaveAttribute("href", "/auth/forgot-password");
});

it("the ways into it go on to what the sign-up was for", async () => {
  renderMessage(4000007, "/?login_challenge=challenge-1&next=%2Fbilling");
  expect(await screen.findByRole("link", { name: "Sign in" })).toHaveAttribute(
    "href",
    "/auth/login?next=%2Fbilling&login_challenge=challenge-1",
  );
  expect(
    screen.getByRole("link", { name: "Reset or set a password" }),
  ).toHaveAttribute(
    "href",
    "/auth/forgot-password?login_challenge=challenge-1&next=%2Fbilling",
  );
});

it("a provider that has not verified the email is worded by the dashboard", async () => {
  renderMessage(4100007);
  expect(
    await screen.findByText(/That account's email address isn't verified/),
  ).toBeInTheDocument();
  expect(screen.queryByRole("link")).not.toBeInTheDocument();
});
