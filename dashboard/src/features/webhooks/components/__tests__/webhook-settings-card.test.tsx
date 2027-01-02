import { useState } from "react";
import { describe, it, expect, vi, beforeEach, afterEach } from "vitest";
import { act, render, screen, waitFor, within } from "@testing-library/react";
import { ApolloLink } from "@apollo/client";
import { ApolloProvider } from "@apollo/client/react";
import { NEVER } from "rxjs";
import userEvent from "@testing-library/user-event";
import {
  RouterProvider,
  createRouter,
  createRootRoute,
  createRoute,
  createMemoryHistory,
} from "@tanstack/react-router";
import { WebhookSettingsCard } from "@/features/webhooks/components/webhook-settings-card";
import { WebhookSettingsSkeleton } from "@/common/components/route-skeletons";
import i18n from "@/i18n/init";
import { fakeBexApi, settle, type Answers } from "@/test/fake-bex-api";
import type { WebhookEndpointView } from "@/features/webhooks/types";
import { WebhookMutationError } from "@/features/webhooks/lib/errors";
import type {
  AcceptedWebhookFields,
  WebhookUpdate,
} from "@/features/webhooks/hooks/use-update-webhook";

const update = vi.fn();
let canManage = true;
// The refusal the hook holds after a failed save.
let mutationError: Error | null = null;
const clearError = vi.fn();
vi.mock("@/features/webhooks/hooks/use-update-webhook", () => ({
  useUpdateWebhook: () => ({
    update,
    busy: false,
    error: mutationError,
    clearError,
  }),
}));

const setEnabled = vi.fn();
vi.mock("@/features/webhooks/hooks/use-set-webhook-enabled", () => ({
  useSetWebhookEnabled: () => ({ setEnabled, toggling: null }),
}));

const remove = vi.fn();
vi.mock("@/features/webhooks/hooks/use-delete-webhook", () => ({
  useDeleteWebhook: () => ({ remove, deleting: null }),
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
  useWebhooks: () => ({ endpoints: [], loading: false }),
}));

vi.mock("@/features/capabilities/hooks/use-capabilities", () => ({
  useCapabilities: () => ({ canManage, loaded: true }),
}));

const ENDPOINT: WebhookEndpointView = {
  id: "whk-1",
  name: "slack-bot",
  url: "https://example.com/hook",
  eventTypes: ["deploy_started"],
  enabled: true,
  disabledReason: "",
  createdAt: "2026-07-17T00:00:00Z",
  createdBy: "user@example.com",
};

const SECRET = "whsec_test-signing-secret";
const MASK = "••••••••••••••••••••••••••••••••";
const secretAnswer = (secret: string | null): Answers => ({
  webhookEndpoint: { __typename: "WebhookEndpoint", id: "whk-1", secret },
});

// Stands in for the Apollo cache: an accepted update re-renders the card with
// the stored row, as the mutation's selection set does in the app.
let server: WebhookEndpointView = ENDPOINT;
let publishEndpoint: (endpoint: WebhookEndpointView) => void = () => {};

function CachedCard({ initial }: { initial: WebhookEndpointView }) {
  const [endpoint, setEndpoint] = useState(initial);
  publishEndpoint = setEndpoint;
  return <WebhookSettingsCard endpoint={endpoint} />;
}

/** service.Update: merge the patch, trim Name/URL, return what was stored. */
function storeAccepted(patch: WebhookUpdate) {
  server = {
    ...server,
    ...patch,
    name: (patch.name ?? server.name).trim(),
    url: (patch.url ?? server.url).trim(),
  };
  publishEndpoint(server);
  return { name: server.name, url: server.url };
}

function renderCard(
  endpoint: WebhookEndpointView = ENDPOINT,
  answers: Parameters<typeof fakeBexApi>[0] | "pending" = {
    WebhookSigningSecret: secretAnswer(SECRET),
  },
) {
  server = endpoint;
  const api = fakeBexApi(answers === "pending" ? {} : answers);
  if (answers === "pending") api.client.setLink(new ApolloLink(() => NEVER));
  const rootRoute = createRootRoute();
  const route = createRoute({
    getParentRoute: () => rootRoute,
    path: "/",
    component: () => <CachedCard initial={endpoint} />,
  });
  const listRoute = createRoute({
    getParentRoute: () => rootRoute,
    path: "/webhooks",
    component: () => <div data-testid="list-page" />,
  });
  const router = createRouter({
    routeTree: rootRoute.addChildren([route, listRoute]),
    history: createMemoryHistory({ initialEntries: ["/"] }),
    context: { client: {} as never, session: null },
  });
  const view = render(
    <ApolloProvider client={api.client}>
      <RouterProvider router={router} />
    </ApolloProvider>,
  );
  return { ...view, api };
}

/** Opens a row's edit with its pencil. */
const editRow = (user: ReturnType<typeof userEvent.setup>, pencil: string) =>
  user.click(screen.getByRole("button", { name: pencil }));
const editName = (user: ReturnType<typeof userEvent.setup>) =>
  editRow(user, "Edit webhook name");
const editUrl = (user: ReturnType<typeof userEvent.setup>) =>
  editRow(user, "Edit endpoint URL");

beforeEach(() => {
  canManage = true;
  mutationError = null;
  clearError.mockReset();
  update.mockReset();
  update.mockImplementation(async (_id: string, patch: WebhookUpdate) =>
    storeAccepted(patch),
  );
  setEnabled.mockReset();
  remove.mockReset();
  remove.mockResolvedValue(true);
});

describe("WebhookSettingsCard (w1/m49/t005)", () => {
  it("Save stays disabled until something changes, then sends only the changed fields", async () => {
    const user = userEvent.setup();
    renderCard();
    const save = await screen.findByRole("button", { name: "Save changes" });
    expect(save).toBeDisabled();

    // Change the subscription only — name/url must be omitted from the patch.
    await user.click(screen.getByRole("checkbox", { name: "Deploy Ended" }));
    expect(save).toBeEnabled();
    await user.click(save);

    expect(update).toHaveBeenCalledTimes(1);
    const [id, patch] = update.mock.calls[0];
    expect(id).toBe("whk-1");
    expect(patch).toEqual({
      eventTypes: expect.arrayContaining(["deploy_started", "deploy_ended"]),
    });
    expect(patch.eventTypes).toHaveLength(2);
  });

  // w21/046: an unreachable destination is noted beside the URL, and still saves.
  it("notes an unreachable destination without blocking Save", async () => {
    const user = userEvent.setup();
    renderCard();
    const url = await screen.findByLabelText("Endpoint URL");
    const notice = /not reachable from the internet/;
    expect(screen.queryByText(notice)).toBeNull();

    await editUrl(user);
    // A phone opens its URL keyboard (w22/170).
    expect(url).toHaveAttribute("inputmode", "url");
    expect(url).toHaveAccessibleDescription(
      "bex sends each notification to this URL as a POST request.",
    );
    await user.clear(url);
    await user.type(url, "https://10.0.0.5/hook");
    expect(screen.getByText(notice)).toBeInTheDocument();
    // A screen reader reads the notice with the field, after its help.
    expect(url).toHaveAccessibleDescription(notice);
    expect(url).not.toHaveAttribute("aria-invalid", "true");
    await user.click(
      screen.getAllByRole("button", { name: "Save changes" })[0]!,
    );
    expect(update).toHaveBeenCalledWith("whk-1", {
      url: "https://10.0.0.5/hook",
    });
    // The saved destination keeps its note.
    expect(url).toBeDisabled();
    expect(screen.getByText(notice)).toBeInTheDocument();

    await editUrl(user);
    await user.clear(url);
    await user.type(url, "https://example.com/hook");
    expect(screen.queryByText(notice)).toBeNull();
  });

  // w22/162: Render's RowInput. Name and Endpoint URL read as the saved
  // values until Edit, and each saves alone.
  it("renaming sends the name alone; reverting an edit disables Save again", async () => {
    const user = userEvent.setup();
    renderCard();
    const name = await screen.findByLabelText("Name");
    expect(name).toBeDisabled();
    await editName(user);
    const save = screen.getAllByRole("button", { name: "Save changes" })[0]!;

    await user.type(name, "-2");
    expect(save).toBeEnabled();

    await user.type(name, "{backspace}{backspace}");
    expect(save).toBeDisabled(); // back to the server value → not dirty

    await user.type(name, "-two");
    await user.click(save);
    expect(update).toHaveBeenCalledWith("whk-1", { name: "slack-bot-two" });
    expect(name).toHaveValue("slack-bot-two");
    expect(name).toBeDisabled();
  });

  it("refuses a blank, taken or non-HTTPS value under its row without a request", async () => {
    const user = userEvent.setup();
    renderCard();
    const name = await screen.findByLabelText("Name");
    const url = screen.getByLabelText("Endpoint URL");

    await editName(user);
    await user.clear(name);
    expect(screen.getByRole("alert")).toHaveTextContent(
      "Enter a webhook name.",
    );
    await user.click(screen.getByRole("button", { name: "Cancel" }));

    await editUrl(user);
    await user.clear(url);
    expect(screen.getByRole("alert")).toHaveTextContent(
      "Enter an endpoint URL.",
    );
    await user.type(url, "http://example.com/hook");
    expect(screen.getByRole("alert")).toHaveTextContent(/HTTPS/);
    await user.click(
      screen.getAllByRole("button", { name: "Save changes" })[0]!,
    );
    expect(update).not.toHaveBeenCalled();
  });

  it("an empty event set renders an inline error and focuses it", async () => {
    const user = userEvent.setup();
    renderCard();
    const save = await screen.findByRole("button", { name: "Save changes" });
    // Unchecking the only subscribed event zeroes the set → blocked.
    await user.click(screen.getByRole("checkbox", { name: "Deploy Started" }));
    expect(save).toBeEnabled();
    await user.click(save);
    expect(screen.getByText("Select at least one event.")).toBeInTheDocument();
    expect(
      screen.getByText("Select at least one event.").previousElementSibling,
    ).toHaveFocus();
    expect(document.activeElement).toHaveAccessibleDescription(
      "Select at least one event.",
    );
    expect(update).not.toHaveBeenCalled();
  });

  // w22/162: a page left open follows a change saved elsewhere (another tab,
  // another member, the API), and nothing on it offers to write the old
  // webhook back.
  it("shows a webhook saved elsewhere and offers nothing to save", async () => {
    renderCard();
    const save = await screen.findByRole("button", { name: "Save changes" });
    act(() =>
      publishEndpoint({
        ...ENDPOINT,
        name: "pager",
        url: "https://example.com/pager",
        eventTypes: ["deploy_ended"],
      }),
    );
    expect(screen.getByLabelText("Name")).toHaveValue("pager");
    expect(screen.getByLabelText("Endpoint URL")).toHaveValue(
      "https://example.com/pager",
    );
    expect(
      screen.getByRole("checkbox", { name: "Deploy Ended" }),
    ).toBeChecked();
    expect(
      screen.getByRole("checkbox", { name: "Deploy Started" }),
    ).not.toBeChecked();
    expect(save).toBeDisabled();
    expect(screen.getAllByRole("button", { name: "Save changes" })).toEqual([
      save,
    ]);
  });

  it("keeps a picked event through a save of the name", async () => {
    const user = userEvent.setup();
    renderCard();
    await user.click(
      await screen.findByRole("checkbox", { name: "Deploy Ended" }),
    );
    await editName(user);
    await user.type(screen.getByLabelText("Name"), "-2");
    await user.click(
      screen.getAllByRole("button", { name: "Save changes" })[0]!,
    );
    expect(update).toHaveBeenLastCalledWith("whk-1", { name: "slack-bot-2" });

    expect(
      screen.getByRole("checkbox", { name: "Deploy Ended" }),
    ).toBeChecked();
    await user.click(screen.getByRole("button", { name: "Save changes" }));
    expect(update).toHaveBeenLastCalledWith("whk-1", {
      eventTypes: expect.arrayContaining(["deploy_started", "deploy_ended"]),
    });
  });

  it("shows a refused save under the row that made it, and Cancel clears it", async () => {
    const user = userEvent.setup();
    mutationError = new WebhookMutationError(
      "WEBHOOK_NAME_CONFLICT",
      "name taken",
      "name",
    );
    update.mockResolvedValue(null);
    renderCard();
    const name = await screen.findByLabelText("Name");
    expect(screen.queryByRole("alert")).toBeNull();
    await editName(user);
    await user.type(name, "-2");
    await user.click(
      screen.getAllByRole("button", { name: "Save changes" })[0]!,
    );
    expect(screen.getByRole("alert")).toHaveTextContent(
      "A webhook with this name already exists.",
    );
    expect(name).toHaveValue("slack-bot-2");
    // Not under the URL, nor under the events.
    await editUrl(user);
    expect(screen.getAllByRole("alert")).toHaveLength(1);
    await user.click(screen.getAllByRole("button", { name: "Cancel" })[0]!);
    expect(clearError).toHaveBeenCalled();
  });

  it("compacts All events to an empty future-inclusive filter and reloads it selected", async () => {
    const user = userEvent.setup();
    const first = renderCard();
    const save = await screen.findByRole("button", { name: "Save changes" });
    await user.click(screen.getByRole("checkbox", { name: "All events" }));
    await user.click(save);
    expect(update).toHaveBeenCalledWith("whk-1", { eventTypes: [] });

    first.unmount();
    renderCard({ ...ENDPOINT, eventTypes: [] });
    expect(
      await screen.findByRole("checkbox", { name: "All events" }),
    ).toBeChecked();
    expect(screen.getByRole("button", { name: "Save changes" })).toBeDisabled();
  });

  it("the status switch flips through setWebhookEndpointEnabled immediately", async () => {
    const user = userEvent.setup();
    renderCard();
    await user.click(await screen.findByRole("switch", { name: "Status" }));
    expect(setEnabled).toHaveBeenCalledWith("whk-1", "slack-bot", false);
    expect(update).not.toHaveBeenCalled();
  });

  // w6/522: Render's command for a webhook has no `sudo`.
  it("deletes once, and only after Render's command is typed", async () => {
    const user = userEvent.setup();
    renderCard();
    await user.click(
      await screen.findByRole("button", { name: "Delete Webhook" }),
    );
    const dialog = await screen.findByRole("alertdialog", {
      name: "Delete Webhook",
    });
    expect(dialog).toHaveTextContent(
      "Are you sure you want to delete this webhook? This action cannot be undone.No further events will be sent to this endpoint, and its delivery history will be removed.",
    );
    const confirm = within(dialog).getByRole("button", {
      name: "Delete Webhook",
    });
    expect(confirm).toBeDisabled();

    const input = within(dialog).getByLabelText(
      "To continue, type delete webhook slack-bot",
    );
    // The command bex asked for before, and a near miss.
    for (const typed of [
      "sudo delete webhook slack-bot",
      "delete webhook slack-bo",
    ]) {
      await user.clear(input);
      await user.type(input, `${typed}{Enter}`);
      expect(confirm).toBeDisabled();
    }
    expect(remove).not.toHaveBeenCalled();

    await user.type(input, "t"); // completes the exact command
    expect(confirm).toBeEnabled();
    await user.click(confirm);
    expect(remove).toHaveBeenCalledExactlyOnceWith("whk-1", "slack-bot");
    expect(await screen.findByTestId("list-page")).toBeInTheDocument();
  });

  // w3/m282: as on Render, an admin reveals and copies the signing secret.
  it("masks the signing secret until an admin reveals it, and never caches it", async () => {
    const user = userEvent.setup();
    const { api } = renderCard();
    const field = await screen.findByLabelText("Signing secret");
    const show = screen.getByRole("button", { name: "Show secret" });
    await waitFor(() => expect(show).toBeEnabled());
    expect(field).toHaveValue(MASK);
    await user.click(show);
    expect(field).toHaveValue(SECRET);
    await user.click(
      screen.getByRole("button", { name: "Copy signing secret" }),
    );
    expect(await navigator.clipboard.readText()).toBe(SECRET);
    expect(await screen.findByRole("tooltip")).toHaveTextContent("Copied!");
    await user.click(screen.getByRole("button", { name: "Hide secret" }));
    expect(field).toHaveValue(MASK);

    expect(api.names()).toEqual(["WebhookSigningSecret"]);
    expect(JSON.stringify(api.client.cache.extract())).not.toContain(SECRET);
  });

  it("keeps the secret row's shape but no controls when the API withholds it", async () => {
    renderCard(ENDPOINT, { WebhookSigningSecret: secretAnswer(null) });
    const field = await screen.findByLabelText("Signing secret");
    await settle();
    expect(field).toHaveValue(MASK);
    expect(screen.getByRole("button", { name: "Show secret" })).toBeDisabled();
    expect(
      screen.getByRole("button", { name: "Copy signing secret" }),
    ).toBeDisabled();
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
  });

  it("keeps the secret row's shape while the secret loads", async () => {
    renderCard(ENDPOINT, "pending");
    expect(await screen.findByLabelText("Signing secret")).toHaveValue(MASK);
    expect(screen.getByRole("button", { name: "Show secret" })).toBeDisabled();
    expect(
      screen.getByRole("button", { name: "Copy signing secret" }),
    ).toBeDisabled();
  });

  it("does not ask for the secret for a caller who cannot manage webhooks", async () => {
    canManage = false;
    const { api } = renderCard();
    expect(await screen.findByLabelText("Signing secret")).toHaveValue(MASK);
    await settle();
    expect(screen.getByRole("button", { name: "Show secret" })).toBeDisabled();
    expect(api.names()).toEqual([]);
  });

  it("says when the secret could not be read, and Try again reads it", async () => {
    const user = userEvent.setup();
    const answers: Parameters<typeof fakeBexApi>[0] = {
      WebhookSigningSecret: "fail",
    };
    renderCard(ENDPOINT, answers);
    const alert = await screen.findByRole("alert");
    expect(alert).toHaveTextContent("Couldn't load the signing secret.");
    const retry = within(alert).getByRole("button", { name: "Try again" });

    await user.click(retry);
    await settle();
    expect(alert).toBeInTheDocument();

    answers.WebhookSigningSecret = secretAnswer(SECRET);
    await user.click(retry);
    await waitFor(() =>
      expect(screen.getByRole("button", { name: "Show secret" })).toBeEnabled(),
    );
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
  });

  it("renders a read-only inspection surface without mutation controls", async () => {
    canManage = false;
    renderCard();
    expect(
      await screen.findByText(/only workspace managers/i),
    ).toBeInTheDocument();
    expect(screen.getByLabelText("Name")).toBeDisabled();
    expect(screen.getByLabelText("Endpoint URL")).toBeDisabled();
    expect(
      screen.queryByRole("button", {
        name: /^Edit (webhook name|endpoint URL)$/,
      }),
    ).toBeNull();
    expect(screen.getByRole("switch", { name: "Status" })).toBeDisabled();
    expect(
      screen.queryByRole("button", { name: "Save changes" }),
    ).not.toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: "Delete" }),
    ).not.toBeInTheDocument();
  });

  // w4/709: a webhook created with an unemitted Render event type shows that
  // type checked while editing and never drops it when other fields or events
  // are edited.
  it("shows a stored never-firing Render type as checked and preserves it on save", async () => {
    const user = userEvent.setup();
    renderCard({
      ...ENDPOINT,
      eventTypes: ["deploy_ended", "maintenance_started"],
    });

    const maintenance = await screen.findByRole("checkbox", {
      name: "Maintenance Started",
    });
    expect(maintenance).toBeChecked();
    expect(
      screen.queryByRole("checkbox", { name: "Maintenance Ended" }),
    ).not.toBeInTheDocument();
    expect(screen.getByTestId("event-count")).toHaveTextContent(
      "2 events selected",
    );

    // Checking a third event reaches eventTypes.length (3) while
    // service_suspended is still unchecked — must stay explicit and keep
    // maintenance_started rather than compacting to [].
    await user.click(screen.getByRole("checkbox", { name: "Deploy Started" }));
    const save = screen.getByRole("button", { name: "Save changes" });
    expect(save).toBeEnabled();
    await user.click(save);

    expect(update).toHaveBeenCalledTimes(1);
    const [, patch] = update.mock.calls[0];
    expect(patch.eventTypes).toEqual(
      expect.arrayContaining([
        "deploy_started",
        "deploy_ended",
        "maintenance_started",
      ]),
    );
    expect(patch.eventTypes).toHaveLength(3);
  });

  it("preserves a stored API-only event type when adding another event", async () => {
    const user = userEvent.setup();
    renderCard({
      ...ENDPOINT,
      eventTypes: ["deploy_ended", "edge_cache_enabled"],
    });

    expect(
      await screen.findByRole("checkbox", { name: "Deploy Ended" }),
    ).toBeChecked();
    expect(
      screen.queryByRole("checkbox", { name: "Edge Cache Enabled" }),
    ).not.toBeInTheDocument();

    await user.click(screen.getByRole("checkbox", { name: "Deploy Started" }));
    await user.click(screen.getByRole("button", { name: "Save changes" }));

    expect(update).toHaveBeenCalledTimes(1);
    const [, patch] = update.mock.calls[0];
    expect(patch.eventTypes).toEqual(
      expect.arrayContaining([
        "deploy_started",
        "deploy_ended",
        "edge_cache_enabled",
      ]),
    );
    expect(patch.eventTypes).toHaveLength(3);
  });
});

// w4/271: a row shows the Name/URL the server stored (trimmed) once a save is
// accepted.
describe("WebhookSettingsCard — accepted save (w4/271)", () => {
  type Accepted = AcceptedWebhookFields | null;
  function deferredUpdate() {
    let settle: (accepted: Accepted) => void = () => {};
    update.mockImplementation(
      () =>
        new Promise((resolve) => {
          settle = resolve;
        }),
    );
    return (respond: () => Accepted) => act(async () => settle(respond()));
  }

  it("closes each row on the stored value after a padded save", async () => {
    const user = userEvent.setup();
    renderCard();
    const name = await screen.findByLabelText("Name");
    const url = screen.getByLabelText("Endpoint URL");

    await editName(user);
    await user.clear(name);
    await user.type(name, "  renamed  ");
    await user.click(
      screen.getAllByRole("button", { name: "Save changes" })[0]!,
    );
    expect(update).toHaveBeenLastCalledWith("whk-1", { name: "renamed" });
    expect(name).toHaveValue("renamed");
    expect(name).toBeDisabled();

    await editUrl(user);
    await user.clear(url);
    await user.type(url, "  https://example.com/trimmed  ");
    await user.click(
      screen.getAllByRole("button", { name: "Save changes" })[0]!,
    );
    expect(update).toHaveBeenLastCalledWith("whk-1", {
      url: "https://example.com/trimmed",
    });
    expect(url).toHaveValue("https://example.com/trimmed");
    expect(url).toBeDisabled();
    expect(update).toHaveBeenCalledTimes(2);
  });

  it("holds the draft while the save is in flight, then shows what was stored", async () => {
    const user = userEvent.setup();
    const settle = deferredUpdate();
    renderCard();
    const name = await screen.findByLabelText("Name");

    await editName(user);
    await user.type(name, "-next");
    await user.click(
      screen.getAllByRole("button", { name: "Save changes" })[0]!,
    );
    expect(name).toHaveValue("slack-bot-next");
    await settle(() => storeAccepted({ name: "slack-bot-next" }));

    expect(name).toHaveValue("slack-bot-next");
    expect(name).toBeDisabled();
  });

  it("a failed save keeps the row open with its draft", async () => {
    const user = userEvent.setup();
    const settle = deferredUpdate();
    renderCard();
    const url = await screen.findByLabelText("Endpoint URL");

    await editUrl(user);
    await user.type(url, "/v2");
    const save = screen.getAllByRole("button", { name: "Save changes" })[0]!;
    await user.click(save);
    await settle(() => null);

    expect(url).toHaveValue(`${ENDPOINT.url}/v2`);
    expect(url).toBeEnabled();
    expect(save).toBeEnabled();
  });

  it("an event-only save leaves Name/URL as they were and goes clean", async () => {
    const user = userEvent.setup();
    renderCard();
    const save = await screen.findByRole("button", { name: "Save changes" });
    await user.click(screen.getByRole("checkbox", { name: "All events" }));
    await user.click(save);

    expect(update).toHaveBeenCalledWith("whk-1", { eventTypes: [] });
    expect(screen.getByLabelText("Name")).toHaveValue("slack-bot");
    expect(screen.getByLabelText("Endpoint URL")).toHaveValue(ENDPOINT.url);
    expect(screen.getByRole("checkbox", { name: "All events" })).toBeChecked();
    expect(save).toBeDisabled();
  });
});

/** Classes a reservation adds to position its bar, not to size the box. */
function stripReserve(classes: string) {
  return classes
    .split(" ")
    .filter((name) => !["relative", "w-fit", "invisible"].includes(name))
    .join(" ");
}

/** A form part's kind and static copy, ready element or reserved slot alike. */
function part(element: Element): (string | null)[] | null {
  // An editable row's label line is a div (w22/162).
  if (
    element.matches(
      '[data-slot="label"], .leading-none.font-medium, div.text-sm.font-medium',
    )
  )
    return ["label", element.textContent];
  if (element.matches("div.mt-1.text-muted-foreground"))
    return ["help", element.textContent];
  // A reserved help line is a positioned <div>: a <p> would eject its bar.
  if (
    element.matches(
      "p.text-muted-foreground, div.relative.text-muted-foreground",
    )
  )
    return ["help", element.textContent];
  if (element.matches('input, [data-slot="skeleton"].h-9')) return ["input"];
  if (element.matches("button:has(svg.lucide-pencil)")) return ["edit"];
  if (element.matches('[data-slot="switch"], [data-slot="skeleton"].w-9'))
    return ["switch"];
  return null;
}

function parts(element: Element): (string | null)[][] {
  const own = part(element);
  return own ? [own] : [...element.children].flatMap(parts);
}

/** A card's final action: the ready button, or a reserved button box. */
function actionBox(content: Element): string | undefined {
  const ready = [...content.querySelectorAll("button:not([role])")].at(-1);
  if (ready) return ready.className;
  const reserved = [
    ...content.querySelectorAll("span.invisible.inline-flex"),
  ].at(-1);
  return reserved && stripReserve(reserved.className);
}

/**
 * Webhook Settings' geometry-bearing anatomy: every card's header slots and
 * static copy, the General card's rows in order (label → help → input, the
 * plain status row beside its switch, the secret note), and each later card's
 * action box. jsdom cannot measure pixels; this pins what decides them.
 */
function settingsAnatomy(root: Element) {
  return [...root.querySelectorAll('[data-slot="card"]')].map((card, index) => {
    const header = card.querySelector('[data-slot="card-header"]')!;
    const content = card.querySelector('[data-slot="card-content"]')!;
    return {
      card: card.className,
      header: [...header.children].map((slot) => [
        slot.getAttribute("data-slot"),
        stripReserve(slot.className),
        slot.textContent,
      ]),
      content: content.className,
      rows:
        index === 0
          ? [...content.children].map((row) => ({
              layout: row.className,
              parts: parts(row),
            }))
          : undefined,
      action: index === 0 ? undefined : actionBox(content),
    };
  });
}

describe("WebhookSettingsSkeleton (w4/295)", () => {
  afterEach(async () => {
    await i18n.changeLanguage("en");
  });

  it.each(["en", "zh"])(
    "previews the ready General form's row order, copy and following cards (%s)",
    async (language) => {
      await i18n.changeLanguage(language);
      const ready = renderCard({ ...ENDPOINT, enabled: false });
      await screen.findByRole("switch");
      const pending = render(<WebhookSettingsSkeleton />);

      const readyAnatomy = settingsAnatomy(ready.container);
      expect(readyAnatomy).toHaveLength(3);
      expect(settingsAnatomy(pending.container)).toEqual(readyAnatomy);
      // What w4/295 measured: help sits between the label and the input,
      // and the row's pencil follows it (w22/162).
      expect(readyAnatomy[0].rows?.[1].parts.map(([kind]) => kind)).toEqual([
        "label",
        "help",
        "input",
        "edit",
      ]);

      const frame = pending.container.querySelector("[data-skeleton-frame]")!;
      expect(frame).toHaveAttribute("aria-hidden", "true");
      // The rows' previews draw their input and pencil, never usable.
      const controls = [...frame.querySelectorAll("button, input")];
      expect(controls).toHaveLength(4);
      for (const control of controls) expect(control).toBeDisabled();
      expect(frame.textContent).not.toContain(ENDPOINT.name);
      expect(frame.textContent).not.toContain(ENDPOINT.url);
    },
  );

  // w4/445: the events card ran 4px short because the count line's bar was
  // h-4 while the ready count is a text-sm paragraph (a 20px line box).
  it("reserves the event count's text-sm line box", async () => {
    const ready = renderCard();
    const count = await screen.findByTestId("event-count");
    expect(count.tagName).toBe("P");
    expect(count).toHaveClass("text-sm");
    expect(ready.container.querySelector("[data-event-count]")).toBeNull();

    const pending = render(<WebhookSettingsSkeleton />);
    const bar = pending.container.querySelector(
      '[data-skeleton-region="settings-events"] [data-event-count]',
    );
    expect(bar).toHaveClass("h-5");
  });
});
