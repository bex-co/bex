import { beforeAll, beforeEach, describe, expect, it, vi } from "vitest";
import {
  act,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { ApolloProvider } from "@apollo/client/react";
import {
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRouter,
} from "@tanstack/react-router";
import type { ReactNode } from "react";
import { EnvironmentsDocument } from "@/graphql/definitions";
import { EnvironmentsPanel } from "@/features/environments/components/environments-panel";
import type { ProjectResourceCatalog } from "@/features/projects/lib/resource-filter";
import {
  resourceSelectionKey,
  type ResourceRow,
} from "@/features/projects/types";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { useEnvironments } from "@/features/environments/hooks/use-environments";
import { codedGraphQLError } from "@/test/mocks/apollo";
import { a11yViolations } from "@/test/axe";
import {
  databaseViews,
  keyValueViews,
  placementServer,
  serviceViews,
} from "@/test/mocks/placement-server";

// Render's Move Services modal (w1/m685): the real panel, sections, modal and
// Apollo cache over a small server with bex-api's placement rules. Only the
// network, the tables' rows and the polling are stubbed.
const toast = vi.hoisted(() => ({
  success: vi.fn(),
  error: vi.fn(),
  warning: vi.fn(),
}));
vi.mock("sonner", () => ({ toast }));
vi.mock("@/common/lib/polling", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@/common/lib/polling")>()),
  RESOURCE_POLL_INTERVAL_MS: 0,
}));
vi.mock("@/features/workspaces/context", async () => {
  const { mockWorkspaceContext } = await import("@/test/mocks/workspace");
  return mockWorkspaceContext();
});
vi.mock("@/features/workspaces/context/hooks", async () => {
  const { mockWorkspaceContext } = await import("@/test/mocks/workspace");
  return mockWorkspaceContext();
});
vi.mock("@/features/environments/components/environment-menu", () => ({
  EnvironmentMenu: () => null,
}));
vi.mock("@/features/projects/components/resource-table", () => ({
  ResourceTable: ({
    rows,
    onSelectedKeysChange,
  }: {
    rows: ResourceRow[];
    onSelectedKeysChange?: (keys: Set<string>) => void;
  }) => (
    <>
      {onSelectedKeysChange ? (
        <button
          type="button"
          onClick={() =>
            onSelectedKeysChange(new Set(rows.map(resourceSelectionKey)))
          }
        >
          Select table resources
        </button>
      ) : null}
      <ul>
        {rows.map((row) => (
          <li key={row.id}>{row.id}</li>
        ))}
      </ul>
    </>
  ),
}));

beforeAll(() => {
  Element.prototype.hasPointerCapture ??= () => false;
});

let server: ReturnType<typeof placementServer>;
beforeEach(() => {
  for (const mock of Object.values(toast)) mock.mockReset();
  server = placementServer();
  server.project("shop", { keyValueIds: ["loose-kv"] });
  server.project("tools");
  server.environment("staging", "shop", { serviceIds: ["api"] });
  server.environment("production", "shop", {
    serviceIds: ["web"],
    databaseIds: ["main-db"],
  });
  server.environment("ops", "tools", {
    serviceIds: ["cron", "worker"],
    databaseIds: ["ops-db", "log-db"],
  });
  server.sandboxGroups.agents = null;
  server.ungrouped.serviceIds = ["site", "app 10", "app 9"];
});

async function renderProject(catalog?: ProjectResourceCatalog) {
  const client = server.client();
  function Page() {
    const tools = useEnvironments("tools");
    return (
      <>
        <EnvironmentsPanel
          projectId="shop"
          projectName="shop"
          services={serviceViews(
            "api",
            "web",
            "cron",
            "worker",
            "site",
            "app 10",
            "app 9",
          )}
          databases={databaseViews("main-db", "ops-db", "log-db")}
          keyValues={keyValueViews("loose-kv")}
          catalog={catalog}
          servicePending={null}
          onRunServiceAction={vi.fn()}
        />
        {/* The other project's page, as its own read shows it. */}
        <output aria-label="ops">
          {tools.environments
            .flatMap((e) => [...e.serviceIds, ...e.databaseIds])
            .join(" ")}
        </output>
      </>
    );
  }
  const router = createRouter({
    routeTree: createRootRoute({ component: Page }),
    history: createMemoryHistory({ initialEntries: ["/"] }),
  });
  render(
    <ApolloProvider client={client}>
      <RouterProvider router={router} />
    </ApolloProvider>,
  );
  await screen.findByRole("region", { name: "staging" });
  return client;
}

// Radix can leave its modal `pointer-events: none` on jsdom's body after a test
// unmounts an open modal; in a browser closing restores it.
const setupUser = () => userEvent.setup({ pointerEventsCheck: 0 });

const rows = (name: string) =>
  within(screen.getByRole("region", { name, hidden: true }))
    .queryAllByRole("listitem", { hidden: true })
    .map((item) => item.textContent);

const modal = () => screen.getByRole("dialog", { name: "Move Services" });
const search = () => screen.getByRole("combobox", { name: "Services" });
const submit = () => within(modal()).getByRole("button", { name: /^Move/ });
const chips = () =>
  within(modal())
    .queryAllByRole("button", { name: /^Remove / })
    .map((chip) => chip.getAttribute("aria-label")!.slice("Remove ".length));
const options = () =>
  screen.queryAllByRole("option").map((option) => option.title);

/** Opens the modal from staging's New menu. */
async function open(user: ReturnType<typeof userEvent.setup>) {
  const staging = screen.getByRole("region", { name: "staging" });
  await user.click(within(staging).getByRole("button", { name: "New" }));
  await user.click(
    await screen.findByRole("menuitem", { name: "Move existing services" }),
  );
  await waitFor(() => expect(search()).toHaveFocus());
  await user.click(search());
  await screen.findAllByRole("option");
}

async function choose(
  user: ReturnType<typeof userEvent.setup>,
  ...names: string[]
) {
  for (const name of names) {
    await user.type(search(), name);
    await waitFor(() => expect(options()).toEqual([name]));
    await user.keyboard("{Enter}");
  }
}

/** The text of the last success toast, which holds links. */
function successText(index = 0) {
  const router = createRouter({
    routeTree: createRootRoute({
      component: () => toast.success.mock.calls[index][0] as ReactNode,
    }),
    history: createMemoryHistory({ initialEntries: ["/"] }),
  });
  return render(<RouterProvider router={router} />).container;
}

describe("the Move Services modal", () => {
  it("lists every resource outside the environment under Render's headings", async () => {
    const user = setupUser();
    await renderProject();
    await open(user);

    expect(
      screen.getByText(
        (_, element) =>
          element?.getAttribute("data-slot") === "dialog-description" &&
          element.textContent ===
            "Move the following services into my staging environment.",
      ),
    ).toBeInTheDocument();
    expect(
      within(modal()).getByRole("link", { name: "staging" }),
    ).toHaveAttribute("href", "/project/shop/environment/staging");
    expect(
      screen
        .getAllByRole("group")
        .filter((group) => group.closest("[role=listbox]"))
        .map((group) => [
          group.firstElementChild?.textContent,
          ...within(group)
            .getAllByRole("option")
            .map((option) => option.textContent),
        ]),
    ).toEqual([
      // A resource a read returns in its project but in none of its
      // environments (none is left since w1/m764) is offered as ungrouped,
      // with no Unassigned label: moving it here places it.
      ["Ungrouped services", "agents", "app 9", "app 10", "loose-kv", "site"],
      ["shop", "main-dbproduction", "webproduction"],
      ["tools", "cronops", "log-dbops", "ops-dbops", "workerops"],
    ]);
    expect(screen.queryByText(/Unassigned/)).toBeNull();
    expect(await a11yViolations(document.body)).toEqual([]);
  });

  it("counts the selection in the button, and each chip says where it is from", async () => {
    const user = setupUser();
    await renderProject();
    await open(user);

    expect(submit()).toHaveTextContent(/^Move service$/);
    expect(submit()).toBeDisabled();
    await choose(user, "site");
    expect(submit()).toHaveTextContent(/^Move service$/);
    expect(submit()).toBeEnabled();
    await choose(user, "cron", "loose-kv");
    expect(submit()).toHaveTextContent(/^Move 3 services$/);
    expect(chips()).toEqual(["site", "cron", "loose-kv"]);
    // A chosen resource leaves the list, which stays open.
    expect(options()).not.toContain("cron");
    expect(options()).toContain("worker");

    await user.keyboard("{Escape}");
    for (const [name, where] of [
      ["site", "Ungrouped"],
      ["cron", "From tools / ops"],
      ["loose-kv", "Ungrouped"],
    ]) {
      act(() => {
        within(modal())
          .getByRole("button", { name: `Remove ${name}` })
          .focus();
      });
      await waitFor(() =>
        expect(screen.getByRole("tooltip")).toHaveTextContent(where),
      );
    }
  });

  it("is worked from the keyboard, and Escape closes only its list", async () => {
    const user = setupUser();
    await renderProject();
    await open(user);

    const active = () =>
      document.getElementById(search().getAttribute("aria-activedescendant")!)
        ?.title;
    expect(active()).toBe("agents");
    await user.keyboard("{ArrowDown}");
    expect(active()).toBe("app 9");
    await user.keyboard("{ArrowUp}{ArrowUp}");
    expect(active()).toBe("worker");
    // The keys draw the focus ring on their option; the pointer's has none.
    const worker = screen.getByRole("option", { name: /^worker/ });
    expect(worker).toHaveClass("outline-ring");
    const cron = screen.getByRole("option", { name: /^cron/ });
    fireEvent.mouseMove(cron);
    expect(active()).toBe("cron");
    expect(cron).not.toHaveClass("outline-ring");
    fireEvent.mouseMove(worker);
    await user.keyboard("{Enter}{Enter}");
    expect(chips()).toEqual(["worker", "ops-db"]);
    await user.keyboard("{Backspace}");
    expect(chips()).toEqual(["worker"]);

    await user.type(search(), "zzz");
    expect(await screen.findByText('No services matching "zzz"')).toBeVisible();
    await user.keyboard("{Escape}");
    await waitFor(() =>
      expect(search()).toHaveAttribute("aria-expanded", "false"),
    );
    expect(search()).toHaveValue("");
    expect(modal()).toBeInTheDocument();

    // As on Render, a click outside does not close the modal either.
    fireEvent.pointerDown(document.body);
    fireEvent.click(document.body);
    expect(modal()).toBeInTheDocument();
  });

  it("gives the focus back to the search when a chip is removed", async () => {
    const user = setupUser();
    await renderProject();
    await open(user);
    await choose(user, "site");
    await user.click(
      within(modal()).getByRole("button", { name: "Remove site" }),
    );
    expect(chips()).toEqual([]);
    expect(search()).toHaveFocus();
  });

  it("says there is nothing left to choose", async () => {
    server = placementServer();
    server.project("shop");
    const all = ["api", "web", "cron", "worker", "site", "app 10", "app 9"];
    server.environment("staging", "shop", {
      serviceIds: all.slice(1),
      databaseIds: ["main-db", "ops-db", "log-db"],
      keyValueIds: ["loose-kv"],
    });
    const user = setupUser();
    await renderProject();
    await open(user);
    await choose(user, "api");
    expect(await screen.findByText("No available services")).toBeVisible();
  });

  it("renders the open list in-flow above the footer and submits on the first click without blur-jump", async () => {
    const user = setupUser();
    await renderProject();
    await open(user);
    await choose(user, "site");

    // Choosing a service keeps the list open inside the dialog's form, ahead
    // of the footer buttons, never in a floating Radix Popover over them.
    expect(search()).toHaveAttribute("aria-expanded", "true");
    const listbox = within(modal()).getByRole("listbox", { name: "Services" });
    expect(listbox.closest("fieldset")).not.toBeNull();
    expect(
      document.querySelector("[data-radix-popper-content-wrapper]"),
    ).toBeNull();
    expect(document.querySelector('[data-slot="popover-content"]')).toBeNull();
    expect(
      listbox.compareDocumentPosition(submit()) &
        Node.DOCUMENT_POSITION_FOLLOWING,
    ).not.toBe(0);

    // Pressing Move service must not collapse the in-flow list on mousedown /
    // input blur before mouseup (the blur-jump trap).
    fireEvent.mouseDown(submit());
    act(() => {
      submit().focus();
    });
    expect(search()).toHaveAttribute("aria-expanded", "true");
    expect(within(modal()).getByRole("listbox")).toBeInTheDocument();

    // Completing the first click submits directly with no prior Escape.
    fireEvent.mouseUp(submit());
    fireEvent.click(submit());
    await waitFor(() =>
      expect(screen.queryByRole("dialog")).not.toBeInTheDocument(),
    );
    expect(rows("staging")).toEqual(["api", "site"]);
  });

  it("closes on the first Cancel click while the list is open, and closes on the second Escape", async () => {
    const user = setupUser();
    await renderProject();
    await open(user);
    await choose(user, "site");
    expect(search()).toHaveAttribute("aria-expanded", "true");

    const cancel = within(modal()).getByRole("button", { name: "Cancel" });
    fireEvent.mouseDown(cancel);
    act(() => {
      cancel.focus();
    });
    expect(search()).toHaveAttribute("aria-expanded", "true");
    fireEvent.mouseUp(cancel);
    fireEvent.click(cancel);
    await waitFor(() =>
      expect(screen.queryByRole("dialog")).not.toBeInTheDocument(),
    );
    expect(server.writes()).toEqual([]);

    // Reopen: first Escape closes only the list (clearing the query), second
    // Escape closes the modal.
    await open(user);
    await user.type(search(), "site");
    expect(search()).toHaveAttribute("aria-expanded", "true");
    await user.keyboard("{Escape}");
    await waitFor(() =>
      expect(search()).toHaveAttribute("aria-expanded", "false"),
    );
    expect(search()).toHaveValue("");
    expect(modal()).toBeInTheDocument();

    await user.keyboard("{Escape}");
    await waitFor(() =>
      expect(screen.queryByRole("dialog")).not.toBeInTheDocument(),
    );
  });

  it("closes the list when clicking the dialog header or submitting a refused move", async () => {
    const user = setupUser();
    server.environments.production.protectedStatus = "protected";
    await renderProject();
    await open(user);
    await choose(user, "web");
    expect(search()).toHaveAttribute("aria-expanded", "true");

    // Clicking inert dialog chrome dismisses the list without closing the modal.
    await user.click(
      within(modal()).getByRole("heading", { name: "Move Services" }),
    );
    expect(search()).toHaveAttribute("aria-expanded", "false");
    expect(modal()).toBeInTheDocument();

    // Reopen, trigger a refused move directly while open: submit closes the
    // list so the refusal alert and footer stay immediately visible.
    await user.click(search());
    expect(search()).toHaveAttribute("aria-expanded", "true");
    server.intercept = (_op, vars) =>
      (vars.serviceIds as string[] | undefined)?.includes("web")
        ? { error: codedGraphQLError("PROTECTED_ENVIRONMENT_ADMIN_REQUIRED") }
        : undefined;
    await user.click(submit());
    await within(modal()).findByRole("alert");
    expect(search()).toHaveAttribute("aria-expanded", "false");
    expect(within(modal()).queryByRole("listbox")).not.toBeInTheDocument();
  });
});

describe("moving", () => {
  it("the bulk toolbar keeps a refused batch selected and submits one write on each attempt", async () => {
    const user = setupUser();
    await renderProject();
    const source = within(screen.getByRole("region", { name: "production" }));
    await user.click(
      source.getByRole("button", { name: "Select table resources" }),
    );
    const submitFromToolbar = async () => {
      await user.click(source.getByRole("button", { name: "Move" }));
      await user.click(await screen.findByRole("button", { name: "shop" }));
      await user.click(screen.getByRole("button", { name: "staging" }));
      await user.click(screen.getByRole("button", { name: "Move 2 services" }));
    };
    server.intercept = (op) =>
      op === "MoveEnvironmentResources"
        ? { error: codedGraphQLError("PROTECTED_ENVIRONMENT_ADMIN_REQUIRED") }
        : undefined;
    await submitFromToolbar();
    await waitFor(() => expect(toast.error).toHaveBeenCalledOnce());
    expect(source.getByText("Selected: 2")).toBeVisible();
    expect(rows("staging")).toEqual(["api"]);
    expect(rows("production")).toEqual(["web", "main-db"]);
    expect(server.writes()).toEqual([
      ["MoveEnvironmentResources", ["web", "main-db"]],
    ]);

    server.intercept = () => undefined;
    await submitFromToolbar();
    await waitFor(() =>
      expect(rows("staging")).toEqual(["api", "web", "main-db"]),
    );
    expect(rows("production")).toEqual([]);
    expect(server.writes()).toHaveLength(2);
    expect(toast.success).toHaveBeenCalledOnce();
  });

  it("lands resources of two projects here and takes them out of their sections", async () => {
    const user = setupUser();
    await renderProject();
    await waitFor(() => expect(rows("production")).toEqual(["web", "main-db"]));
    await waitFor(() =>
      expect(screen.getByLabelText("ops")).toHaveTextContent("cron worker"),
    );
    await open(user);
    await choose(user, "web", "cron", "ops-db", "agents", "loose-kv");
    const before = server.log.length;
    await user.click(submit());

    await waitFor(() =>
      expect(screen.queryByRole("dialog")).not.toBeInTheDocument(),
    );
    expect(rows("staging")).toEqual([
      "api",
      "web",
      "cron",
      "ops-db",
      "loose-kv",
      "agents",
    ]);
    expect(rows("production")).toEqual(["main-db"]);
    expect(screen.getByLabelText("ops")).toHaveTextContent("worker log-db");
    expect(server.log[before]).toEqual({
      op: "MoveEnvironmentResources",
      vars: {
        environmentId: "staging",
        resourceIds: ["web", "cron", "ops-db", "agents", "loose-kv"],
      },
    });
    expect(server.writes()).toHaveLength(1);

    expect(toast.success).toHaveBeenCalledOnce();
    const said = successText();
    await waitFor(() =>
      expect(said).toHaveTextContent(
        "Moved 5 services into the staging environment of shop.",
      ),
    );
    expect(
      [...said.querySelectorAll("a")].map((a) => a.getAttribute("href")),
    ).toEqual(["/project/shop"]);
  });

  it("names and links a lone resource", async () => {
    const user = setupUser();
    await renderProject();
    await open(user);
    await choose(user, "ops-db");
    await user.click(submit());
    await waitFor(() => expect(toast.success).toHaveBeenCalledOnce());
    const said = successText();
    await waitFor(() =>
      expect(said).toHaveTextContent(
        "Moved ops-db into the staging environment of shop.",
      ),
    );
    expect(
      [...said.querySelectorAll("a")].map((a) => a.getAttribute("href")),
    ).toEqual(["/databases/ops-db", "/project/shop"]);
  });

  // A poll can read the old placement just before the write lands and answer
  // after it. It must not be what the sections end up showing.
  it("is not undone by a read that started before the write landed", async () => {
    const user = setupUser();
    const client = await renderProject();
    await open(user);
    await choose(user, "web");
    server.hold.add("SetEnvironmentServices");
    await user.click(submit());
    await waitFor(() =>
      expect(server.waiting("SetEnvironmentServices")).toBe(1),
    );
    server.hold.add("Environments");
    void client.refetchQueries({ include: [EnvironmentsDocument] });
    // Both projects' lists, as they were.
    await waitFor(() => expect(server.waiting("Environments")).toBe(2));

    await act(async () => server.release("SetEnvironmentServices"));
    expect(toast.success).not.toHaveBeenCalled();
    await act(async () => server.release("Environments"));
    await waitFor(() => expect(toast.success).toHaveBeenCalledOnce());
    expect(rows("staging")).toEqual(["api", "web"]);
    expect(rows("production")).toEqual(["main-db"]);
  });

  it("cannot be closed, or sent twice, until it has finished", async () => {
    const user = setupUser();
    await renderProject();
    await open(user);
    await choose(user, "web");
    server.hold.add("SetEnvironmentServices");
    await user.click(submit());
    await waitFor(() =>
      expect(server.waiting("SetEnvironmentServices")).toBe(1),
    );
    expect(submit()).toBeDisabled();
    await user.keyboard("{Escape}");
    await user.click(within(modal()).getByRole("button", { name: "Close" }));
    expect(chips()).toEqual(["web"]);

    await act(async () => server.release("SetEnvironmentServices"));
    await waitFor(() =>
      expect(screen.queryByRole("dialog")).not.toBeInTheDocument(),
    );
    expect(server.writes()).toHaveLength(1);
  });

  it("keeps what another session placed here since the page read it", async () => {
    const user = setupUser();
    await renderProject();
    await open(user);
    await choose(user, "cron");
    server.environments.staging.serviceIds.push("placed-by-them");
    await user.click(submit());
    await waitFor(() => expect(toast.success).toHaveBeenCalledOnce());
    expect(server.environments.staging.serviceIds).toEqual([
      "api",
      "placed-by-them",
      "cron",
    ]);
  });
});

describe("a move that does not all go through", () => {
  /** Refuses any write that takes one of `members` out of where it is. */
  function refuse(members: string[], code: string) {
    server.intercept = (_op, vars) =>
      [vars.resourceIds, vars.serviceIds, vars.databaseIds]
        .flat()
        .some((id) => members.includes(id as string))
        ? { error: codedGraphQLError(code) }
        : undefined;
  }

  it("keeps the entire selection in place when a protected source refuses the batch", async () => {
    const user = setupUser();
    server.environments.production.protectedStatus = "protected";
    await renderProject();
    await open(user);
    refuse(["web", "main-db"], "PROTECTED_ENVIRONMENT_ADMIN_REQUIRED");
    await choose(user, "web", "cron", "main-db", "site");
    await user.click(submit());

    const alert = await within(modal()).findByRole("alert");
    expect(within(alert).getByText("An error occurred.")).toBeVisible();
    const reason =
      "Only an admin can create resources in a protected environment or move them into or out of it.";
    expect(
      [...alert.querySelectorAll("p")].map((line) => line.textContent),
    ).toEqual([`Error: ${reason}`]);
    expect(chips()).toEqual(["web", "cron", "main-db", "site"]);
    expect(submit()).toHaveTextContent("Move 4 services");
    expect(search()).toHaveAccessibleDescription(/Only an admin/);
    expect(search()).toHaveFocus();
    expect(rows("staging")).toEqual(["api"]);
    expect(rows("production")).toEqual(["web", "main-db"]);
    expect(server.environments.ops.serviceIds).toEqual(["cron", "worker"]);
    expect(server.writes()).toEqual([
      ["MoveEnvironmentResources", ["web", "cron", "main-db", "site"]],
    ]);
    expect(toast.success).not.toHaveBeenCalled();

    // An explicit change to the selection allows the remaining batch to be retried.
    await user.click(
      within(modal()).getByRole("button", { name: "Remove web" }),
    );
    await user.click(
      within(modal()).getByRole("button", { name: "Remove main-db" }),
    );
    expect(within(modal()).queryByRole("alert")).not.toBeInTheDocument();
    expect(search()).toBeValid();
    await user.click(submit());
    await waitFor(() =>
      expect(screen.queryByRole("dialog")).not.toBeInTheDocument(),
    );
    expect(rows("staging")).toEqual(["api", "cron", "site"]);
    expect(server.writes().at(-1)).toEqual([
      "MoveEnvironmentResources",
      ["cron", "site"],
    ]);
  });

  it("shows bex-api's words when the group chosen is the workspace's default sandbox group", async () => {
    const user = setupUser();
    await renderProject();
    await open(user);
    const refusal =
      "The resources include the workspace's default sandbox group, which can't be in an environment. Set another group as the default first.";
    server.intercept = (op) =>
      op === "SetSandboxGroupEnvironment"
        ? {
            error: codedGraphQLError(
              "default_sandbox_group_not_allowed_in_environment",
              {},
              refusal,
            ),
          }
        : undefined;
    await choose(user, "agents");
    await user.click(submit());

    const alert = await within(modal()).findByRole("alert");
    expect(
      [...alert.querySelectorAll("p")].map((line) => line.textContent),
    ).toEqual([`agents: ${refusal}`]);
    expect(chips()).toEqual(["agents"]);
    expect(server.sandboxGroups.agents).toBeNull();
    expect(toast.success).not.toHaveBeenCalled();
  });

  it("tells a non-Admin that an isolated environment needs one, and an Admin what bex-api said", async () => {
    const user = setupUser();
    server.environments.ops.networkIsolationEnabled = true;
    const admin = vi.mocked(useCapabilities)();
    vi.mocked(useCapabilities).mockReturnValue({
      ...admin,
      denied: (action) => action === "can_manage",
    });
    await renderProject();
    await open(user);
    refuse(["cron"], "FORBIDDEN");
    await choose(user, "cron");
    await user.click(submit());
    expect(
      await within(modal()).findByText(
        "cron: Only an admin can move it out of ops.",
      ),
    ).toBeVisible();

    vi.mocked(useCapabilities).mockReturnValue(admin);
    // A new opening reads the role again.
    await user.keyboard("{Escape}{Escape}");
    await waitFor(() =>
      expect(screen.queryByRole("dialog")).not.toBeInTheDocument(),
    );
    await open(user);
    await choose(user, "cron");
    await user.click(submit());
    expect(
      await within(modal()).findByText("cron: Reworded by the server"),
    ).toBeVisible();
  });

  it("writes nothing when it cannot read where everything is", async () => {
    const user = setupUser();
    await renderProject();
    await open(user);
    await choose(user, "cron");
    server.intercept = (op) =>
      op === "EnvGroupScopeIndex"
        ? { error: new Error("Failed to fetch") }
        : undefined;
    await user.click(submit());
    expect(
      await within(modal()).findByText(
        "Error: Couldn't move service. Please try again in a bit. Sorry!",
      ),
    ).toBeVisible();
    expect(server.writes()).toEqual([]);
    expect(chips()).toEqual(["cron"]);
    expect(toast.success).not.toHaveBeenCalled();
  });

  it("counts a move whose answer was lost, once it reads that it landed", async () => {
    const user = setupUser();
    await renderProject();
    await open(user);
    await choose(user, "cron");
    server.intercept = (op) =>
      op === "SetEnvironmentServices" ? { lost: true } : undefined;
    await user.click(submit());
    await waitFor(() => expect(toast.success).toHaveBeenCalledOnce());
    await waitFor(() =>
      expect(screen.queryByRole("dialog")).not.toBeInTheDocument(),
    );
    expect(rows("staging")).toEqual(["api", "cron"]);
  });

  it("completes a batch whose answer was lost when the refresh confirms every placement", async () => {
    const user = setupUser();
    await renderProject();
    await open(user);
    await choose(user, "cron", "main-db");
    server.intercept = (op) =>
      op === "MoveEnvironmentResources" ? { lost: true } : undefined;
    await user.click(submit());

    await waitFor(() => expect(screen.queryByRole("dialog")).not.toBeInTheDocument());
    expect(rows("staging")).toEqual(["api", "cron", "main-db"]);
    expect(server.writes()).toEqual([["MoveEnvironmentResources", ["cron", "main-db"]]]);
    expect(toast.success).toHaveBeenCalledOnce();
  });

  it("refreshes actual placement after a partial write and only keeps unmoved rows chosen", async () => {
    const user = setupUser();
    await renderProject();
    await open(user);
    await choose(user, "ops-db", "log-db", "main-db");
    server.intercept = (op) =>
      op === "MoveEnvironmentResources"
        ? {
            after: 1,
            reply: codedGraphQLError(
              "ENVIRONMENT_MEMBERSHIP_PARTIAL",
              { changedIds: ["ops-db"], failedId: "log-db" },
              "Only part of this change was applied before it failed. Reload to see the current placement before trying again.",
            ),
          }
        : undefined;
    await user.click(submit());
    expect(
      await within(modal()).findByText(
        "Error: Only part of this change was applied before it failed. Reload to see the current placement before trying again.",
      ),
    ).toBeVisible();
    expect(chips()).toEqual(["log-db", "main-db"]);
    expect(rows("staging")).toEqual(["api", "ops-db"]);
    expect(server.environments.staging.databaseIds).toEqual(["ops-db"]);
    expect(server.environments.ops.databaseIds).toEqual(["log-db"]);
    expect(server.environments.production.databaseIds).toEqual(["main-db"]);
    expect(server.writes()).toHaveLength(1);
    expect(toast.success).not.toHaveBeenCalled();
  });

  it("warns when it cannot read the result, and Try again only reads", async () => {
    const user = setupUser();
    await renderProject();
    await open(user);
    await choose(user, "cron");
    let wrote = false;
    server.intercept = (op) => {
      wrote ||= op === "SetEnvironmentServices";
      return wrote && op === "EnvGroupScopeIndex"
        ? { error: new Error("Failed to fetch") }
        : undefined;
    };
    await user.click(submit());
    await waitFor(() => expect(toast.warning).toHaveBeenCalledOnce());
    expect(toast.warning.mock.calls[0][0]).toBe(
      "Couldn't refresh where the services are now. Try again or reload before moving them again.",
    );
    // The write was answered, so the move still counts.
    await waitFor(() => expect(toast.success).toHaveBeenCalledOnce());

    server.intercept = () => undefined;
    const writes = server.writes().length;
    await act(async () =>
      toast.warning.mock.calls[0][1].action.onClick(undefined),
    );
    await waitFor(() =>
      expect(screen.getByLabelText("ops")).not.toHaveTextContent("cron"),
    );
    expect(server.writes()).toHaveLength(writes);
  });
});

describe("a service an env group in its environment links (w1/191)", () => {
  // bex-api refuses the write that takes cron out of ops, naming cron alone,
  // as Render's server refuses moving it.
  beforeEach(() => {
    server.intercept = (_op, vars) =>
      ((vars.resourceIds ?? vars.serviceIds) as string[] | undefined)?.includes(
        "cron",
      )
        ? {
            error: codedGraphQLError("SERVICE_MOVE_LINKED_ENV_GROUPS", {
              serviceIds: ["cron"],
              envGroupIds: ["evg-ops"],
            }),
          }
        : undefined;
  });

  it("uses Render's linked-group message and keeps the full selection without retrying", async () => {
    const user = setupUser();
    await renderProject();
    await open(user);
    await choose(user, "cron", "worker");
    await user.click(submit());

    const alert = await within(modal()).findByRole("alert");
    expect(
      [...alert.querySelectorAll("p")].map((line) => line.textContent),
    ).toEqual([
      "Error: Cannot move service with linked environment groups. Consider creating a new service instead.",
    ]);
    expect(screen.queryByRole("alertdialog")).not.toBeInTheDocument();
    expect(chips()).toEqual(["cron", "worker"]);
    expect(rows("staging")).toEqual(["api"]);
    expect(screen.getByLabelText("ops")).toHaveTextContent(
      /^cron worker ops-db log-db$/,
    );
    expect(server.writes()).toHaveLength(1);
  });
});

describe("lists that have not been read", () => {
  it("offers nothing, and a way to try again, while the placement cannot be read", async () => {
    const user = setupUser();
    // Never read before: the page's own read of it failed too.
    server.intercept = (op) =>
      op === "EnvGroupScopeIndex"
        ? { error: new Error("Failed to fetch") }
        : undefined;
    await renderProject();
    const staging = screen.getByRole("region", { name: "staging" });
    await user.click(within(staging).getByRole("button", { name: "New" }));
    await user.click(
      await screen.findByRole("menuitem", { name: "Move existing services" }),
    );
    expect(
      await within(modal()).findByText(
        "Some resources couldn't load, so they can't be moved right now.",
      ),
    ).toBeVisible();
    expect(search()).toBeDisabled();

    server.intercept = () => undefined;
    await user.click(
      within(modal()).getByRole("button", { name: "Try again" }),
    );
    await waitFor(() => expect(search()).toBeEnabled());
    // The env group check reads the placement itself, so it recovers too.
    await choose(user, "cron");
    await user.click(submit());
    await waitFor(() => expect(rows("staging")).toEqual(["api", "cron"]));
  });

  it("offers the rest, and a way to try again, when one list failed", async () => {
    const retry = vi.fn(async () => undefined);
    const user = setupUser();
    await renderProject({ pending: [], failed: ["databases"], retry });
    await open(user);
    expect(options()).toContain("cron");
    await user.keyboard("{Escape}");
    await user.click(
      within(modal()).getByRole("button", { name: "Try again" }),
    );
    expect(retry).toHaveBeenCalledOnce();
  });

  it("shows placeholders, not an empty list, while a list loads", async () => {
    const user = setupUser();
    await renderProject({
      pending: ["services"],
      failed: [],
      retry: async () => undefined,
    });
    const staging = screen.getByRole("region", { name: "staging" });
    await user.click(within(staging).getByRole("button", { name: "New" }));
    await user.click(
      await screen.findByRole("menuitem", { name: "Move existing services" }),
    );
    await waitFor(() => expect(search()).toHaveFocus());
    await user.click(search());
    expect(
      await screen.findByRole("status", { name: "Loading resources…" }),
    ).toBeInTheDocument();
    expect(options()).toEqual([]);
    expect(screen.queryByText("No available services")).toBeNull();
    // Enter cannot choose what the list does not show yet.
    expect(search()).not.toHaveAttribute("aria-activedescendant");
    await user.keyboard("{Enter}");
    expect(chips()).toEqual([]);
  });
});
