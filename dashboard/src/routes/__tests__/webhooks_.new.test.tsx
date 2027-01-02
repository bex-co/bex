import { describe, it, expect, vi, beforeEach } from "vitest";
import { fireEvent, render, screen } from "@testing-library/react";
import { createContext, useContext } from "react";
import { CombinedGraphQLErrors } from "@apollo/client/errors";
import userEvent from "@testing-library/user-event";
import {
  RouterProvider,
  createRouter,
  createRootRoute,
  createRoute,
  createMemoryHistory,
} from "@tanstack/react-router";
import { NewWebhookPage } from "@/features/webhooks/pages/new-webhook-page";
import {
  WebhookMutationError,
  toWebhookMutationError,
} from "@/features/webhooks/lib/errors";

const create = vi.fn();
let canManage = true;
let mutationError: Error | null = null;
let existingNames: string[] = [];
const AccessOverrides = createContext<{
  canManage?: boolean;
  loaded?: boolean;
  generation?: number;
  workspaceId?: string;
  liveGrant?: boolean;
  previousDenial?: boolean;
}>({});
const clearError = vi.fn();
vi.mock("@/features/webhooks/hooks/use-create-webhook", () => ({
  useCreateWebhook: () => ({
    create,
    busy: false,
    error: mutationError,
    clearError,
  }),
}));

vi.mock("@/features/webhooks/hooks/use-webhook-event-types", () => ({
  useWebhookEventTypes: () => ({
    eventTypes: ["deploy_started", "deploy_ended", "service_suspended"],
    loading: false,
    error: undefined,
    retry: vi.fn(),
  }),
}));

vi.mock("@/features/webhooks/hooks/use-webhooks", () => ({
  useWebhooks: () => ({
    endpoints: existingNames.map((name) => ({ name })),
    loading: false,
  }),
}));

vi.mock("@/features/capabilities/hooks/use-capabilities", () => ({
  useCapabilities() {
    const access = useContext(AccessOverrides);
    const allowed = access.canManage ?? canManage;
    return {
      canManage: allowed,
      loaded: access.loaded ?? true,
      generation: access.generation ?? 1,
      allows: () => access.liveGrant ?? allowed,
      denied: () => access.previousDenial ?? false,
      reasonKey: () => undefined,
    };
  },
}));

let workspacePlan = "pro";
vi.mock("@/features/workspaces/context", () => ({
  useWorkspace() {
    const id = useContext(AccessOverrides).workspaceId ?? "tea-1";
    return {
      currentWorkspaceId: id,
      currentWorkspace: { id, plan: workspacePlan },
    };
  },
}));

function renderPage() {
  const rootRoute = createRootRoute();
  const newRoute = createRoute({
    getParentRoute: () => rootRoute,
    path: "/",
    component: NewWebhookPage,
  });
  const detailRoute = createRoute({
    getParentRoute: () => rootRoute,
    path: "/webhook/$webhookId",
    component: () => <div data-testid="detail-page" />,
  });
  const router = createRouter({
    routeTree: rootRoute.addChildren([newRoute, detailRoute]),
    history: createMemoryHistory({ initialEntries: ["/"] }),
    context: { client: {} as never, session: null },
  });
  const page = (access: React.ContextType<typeof AccessOverrides>) => (
    <AccessOverrides.Provider value={access}>
      <RouterProvider router={router} />
    </AccessOverrides.Provider>
  );
  const view = render(page({}));
  return {
    ...view,
    setAccess(access: React.ContextType<typeof AccessOverrides>) {
      view.rerender(page(access));
    },
  };
}

beforeEach(() => {
  canManage = true;
  workspacePlan = "pro";
  mutationError = null;
  existingNames = [];
  clearError.mockReset();
  create.mockReset();
});

async function fillAndSubmit(user: ReturnType<typeof userEvent.setup>) {
  await user.type(screen.getByLabelText("Name"), "slack-bot");
  await user.type(
    screen.getByLabelText("Endpoint URL"),
    "https://example.com/hook",
  );
  await user.click(screen.getByRole("checkbox", { name: "Deploy Started" }));
  await user.click(screen.getByRole("button", { name: "Create webhook" }));
}

describe("NewWebhookPage — /webhooks/new (w1/m49/t003)", () => {
  it("reports every missing field inline and focuses the first failure", async () => {
    const user = userEvent.setup();
    renderPage();
    const submit = await screen.findByRole("button", {
      name: "Create webhook",
    });
    expect(submit).toBeEnabled();
    await user.click(submit);
    expect(screen.getByText("Enter a webhook name.")).toBeInTheDocument();
    expect(screen.getByText("Enter an endpoint URL.")).toBeInTheDocument();
    expect(
      screen.getByText("Select at least one event.").parentElement,
    ).toHaveAccessibleDescription("Select at least one event.");
    expect(screen.getByLabelText("Name")).toHaveFocus();
    expect(create).not.toHaveBeenCalled();
  });

  it("reports malformed and non-HTTPS destinations beside the URL", async () => {
    const user = userEvent.setup();
    renderPage();
    await screen.findByRole("button", { name: "Create webhook" });
    await user.type(screen.getByLabelText("Name"), "deploy-hook");
    await user.type(screen.getByLabelText("Endpoint URL"), "http://bad");
    await user.click(screen.getByRole("checkbox", { name: "Deploy Ended" }));
    await user.click(screen.getByRole("button", { name: "Create webhook" }));
    expect(
      screen.getByText(
        "Enter an absolute HTTPS URL without embedded credentials.",
      ),
    ).toBeInTheDocument();
    expect(screen.getByLabelText("Endpoint URL")).toHaveFocus();
  });

  // w21/046: Render accepts any URL, so a destination bex can never deliver to
  // (a loopback, private or cluster-internal address) is noted, not refused.
  it("notes an unreachable destination beside the URL without blocking Create", async () => {
    const user = userEvent.setup();
    renderPage();
    await screen.findByRole("button", { name: "Create webhook" });
    const url = screen.getByLabelText("Endpoint URL");
    const notice = /not reachable from the internet/;

    await user.type(url, "https://example.com/hook");
    expect(screen.queryByText(notice)).toBeNull();

    await user.clear(url);
    await user.type(url, "https://localhost:3000/hook");
    expect(screen.getByText(notice)).toBeInTheDocument();
    expect(url).not.toHaveAttribute("aria-invalid", "true");
    expect(url).toHaveAccessibleDescription(
      expect.stringContaining("not reachable from the internet"),
    );

    await user.type(screen.getByLabelText("Name"), "local-hook");
    await user.click(screen.getByRole("checkbox", { name: "Deploy Ended" }));
    await user.click(screen.getByRole("button", { name: "Create webhook" }));
    expect(create).toHaveBeenCalledTimes(1);
  });

  it("preflights duplicate names and anchors an authoritative server race to Name", async () => {
    existingNames = ["Existing Hook"];
    const user = userEvent.setup();
    const first = renderPage();
    await screen.findByRole("button", { name: "Create webhook" });
    await user.type(screen.getByLabelText("Name"), " existing hook ");
    await user.type(
      screen.getByLabelText("Endpoint URL"),
      "https://example.com/hook",
    );
    await user.click(screen.getByRole("checkbox", { name: "Deploy Ended" }));
    await user.click(screen.getByRole("button", { name: "Create webhook" }));
    expect(
      screen.getByText("A webhook with this name already exists."),
    ).toBeInTheDocument();
    expect(create).not.toHaveBeenCalled();

    first.unmount();
    existingNames = [];
    mutationError = new WebhookMutationError(
      "WEBHOOK_NAME_CONFLICT",
      "server prose",
      "name",
    );
    renderPage();
    expect(
      await screen.findByText("A webhook with this name already exists."),
    ).toBeInTheDocument();
    expect(screen.getByLabelText("Name")).toHaveFocus();
  });

  it("a successful create lands on the webhook's detail page with no secret step, as on Render", async () => {
    create.mockResolvedValue({
      id: "whk-1",
      name: "slack-bot",
      secret: "whsec_s3cret",
    });
    const user = userEvent.setup();
    renderPage();
    await screen.findByRole("button", { name: "Create webhook" });

    await fillAndSubmit(user);

    expect(create).toHaveBeenCalledWith(
      "slack-bot",
      "https://example.com/hook",
      ["deploy_started"],
      true,
    );
    expect(await screen.findByTestId("detail-page")).toBeInTheDocument();
    expect(screen.queryByText("whsec_s3cret")).not.toBeInTheDocument();
  });

  it("a create failure (null from the hook) stays on the form", async () => {
    create.mockResolvedValue(null);
    const user = userEvent.setup();
    renderPage();
    await screen.findByRole("button", { name: "Create webhook" });

    await fillAndSubmit(user);

    expect(screen.getByLabelText("Endpoint URL")).toBeInTheDocument();
    expect(screen.queryByTestId("detail-page")).not.toBeInTheDocument();
  });

  it("does not expose the create form to a read-only member", async () => {
    canManage = false;
    renderPage();
    expect(
      await screen.findByText(/only workspace managers/i),
    ).toBeInTheDocument();
    expect(screen.queryByLabelText("Name")).not.toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: "Create webhook" }),
    ).not.toBeInTheDocument();
  });

  it("keeps the focused draft through a refresh and blocks a stale submission", async () => {
    const user = userEvent.setup();
    const { setAccess } = renderPage();
    const name = await screen.findByLabelText("Name");
    const submit = screen.getByRole("button", { name: "Create webhook" });
    await user.type(name, "deploy-hook");
    await user.type(
      screen.getByLabelText("Endpoint URL"),
      "https://example.com/hook",
    );
    const event = screen.getByRole("checkbox", { name: "Deploy Started" });
    await user.click(event);
    await user.click(name);
    const form = submit.closest("form")!;

    setAccess({ canManage: false, loaded: false });

    expect(screen.getByLabelText("Name")).toBe(name);
    expect(name).toHaveValue("deploy-hook");
    expect(name).toHaveFocus();
    expect(event).toBeChecked();
    expect(submit).toBeDisabled();
    fireEvent.submit(form);
    expect(create).not.toHaveBeenCalled();

    setAccess({ canManage: true, liveGrant: false });
    expect(submit).toBeEnabled();
    fireEvent.submit(form);
    expect(create).not.toHaveBeenCalled();

    setAccess({ canManage: true });
    expect(name).toHaveFocus();
    await user.click(submit);
    expect(create).toHaveBeenCalledWith(
      "deploy-hook",
      "https://example.com/hook",
      ["deploy_started"],
      true,
    );
  });

  it("keeps the refusal through a refresh after a confirmed denial", async () => {
    const { setAccess } = renderPage();
    await screen.findByLabelText("Name");

    setAccess({ canManage: false, loaded: true });

    expect(screen.getByText(/only workspace managers/i)).toBeInTheDocument();
    expect(screen.queryByLabelText("Name")).not.toBeInTheDocument();
    setAccess({ canManage: false, loaded: false, previousDenial: true });
    expect(screen.getByText(/only workspace managers/i)).toBeInTheDocument();
    expect(screen.queryByLabelText("Name")).not.toBeInTheDocument();
  });

  it.each([{ generation: 2 }, { workspaceId: "tea-2" }])(
    "requires a fresh grant after a scope change %j",
    async (scope) => {
      const { setAccess } = renderPage();
      await screen.findByLabelText("Name");

      setAccess({ ...scope, canManage: false, loaded: false });

      expect(screen.queryByLabelText("Name")).not.toBeInTheDocument();
      expect(
        screen.queryByRole("button", { name: "Create webhook" }),
      ).not.toBeInTheDocument();
      setAccess({ ...scope, canManage: true, loaded: true });
      expect(
        screen.getByRole("button", { name: "Create webhook" }),
      ).toBeEnabled();
    },
  );

  // w4/425: the server's plan refusal names the plan in its own focused alert,
  // never "Fix the highlighted fields" with nothing highlighted.
  it("names the plan for WEBHOOK_PLAN_LIMIT, without the field summary", async () => {
    mutationError = new WebhookMutationError(
      "WEBHOOK_PLAN_LIMIT",
      "webhooks require the Pro plan or higher; this workspace is on Hobby",
      "form",
    );
    renderPage();
    const alert = await screen.findByText(
      /available on the Pro plan and higher/,
    );
    expect(alert).toHaveFocus();
    expect(
      screen.queryByText("Fix the highlighted fields and try again."),
    ).not.toBeInTheDocument();
  });

  it("says a destination must be reachable over the public internet when the server refuses its host", async () => {
    const refusal = toWebhookMutationError(
      new CombinedGraphQLErrors({
        data: null,
        errors: [
          {
            message: "server prose",
            extensions: {
              errorCode: "WEBHOOK_URL_INVALID",
              field: "url",
              reason: "not_public",
            },
          },
        ],
      }),
    );
    if (!(refusal instanceof WebhookMutationError)) throw refusal;
    mutationError = refusal;
    renderPage();
    expect(
      await screen.findByText(
        "Enter a URL that's reachable over the public internet. Private, loopback and link-local addresses can't receive webhooks.",
      ),
    ).toBeInTheDocument();
    expect(screen.getByLabelText("Endpoint URL")).toHaveFocus();
    expect(
      screen.queryByText(
        "Enter an absolute HTTPS URL without embedded credentials.",
      ),
    ).not.toBeInTheDocument();
  });

  it("keeps the HTTPS message for a malformed destination", async () => {
    const refusal = toWebhookMutationError(
      new CombinedGraphQLErrors({
        data: null,
        errors: [
          {
            message: "server prose",
            extensions: { errorCode: "WEBHOOK_URL_INVALID", field: "url" },
          },
        ],
      }),
    );
    if (!(refusal instanceof WebhookMutationError)) throw refusal;
    mutationError = refusal;
    renderPage();
    expect(
      await screen.findByText(
        "Enter an absolute HTTPS URL without embedded credentials.",
      ),
    ).toBeInTheDocument();
  });

  it("keeps the field summary for a field refusal", async () => {
    mutationError = new WebhookMutationError(
      "WEBHOOK_NAME_CONFLICT",
      "server prose",
      "name",
    );
    renderPage();
    expect(
      await screen.findByText("Fix the highlighted fields and try again."),
    ).toBeInTheDocument();
  });

  it.each([
    ["pro", "Pro", 1],
    ["scale", "Scale", 100],
    ["enterprise", "Enterprise", 100],
  ] as const)(
    "shows the server's %s limit when the last slot was taken",
    async (plan, label, limit) => {
      const refusal = toWebhookMutationError(
        new CombinedGraphQLErrors({
          data: null,
          errors: [
            {
              message: "server prose",
              extensions: { errorCode: "WEBHOOK_PLAN_LIMIT", plan, limit },
            },
          ],
        }),
      );
      if (!(refusal instanceof WebhookMutationError)) throw refusal;
      mutationError = refusal;
      renderPage();
      expect(
        await screen.findByText(
          `This workspace has reached the webhook limit for ${label} (${limit}). Delete an endpoint to add another.`,
        ),
      ).toHaveFocus();
      expect(screen.queryByText(/Hobby/)).not.toBeInTheDocument();
    },
  );

  it("shows a Hobby workspace the plan notice instead of the form", async () => {
    workspacePlan = "hobby";
    renderPage();
    expect(
      await screen.findByText(/Upgrade this workspace to add an endpoint/),
    ).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Open Billing" })).toHaveAttribute(
      "href",
      "/billing",
    );
    expect(
      screen.queryByRole("button", { name: "Create webhook" }),
    ).not.toBeInTheDocument();
  });
});
