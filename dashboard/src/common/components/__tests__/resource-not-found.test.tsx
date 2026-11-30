import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { act, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { toast } from "sonner";
import i18n, { switchLanguage } from "@/i18n/init";
import { PlainLink } from "@/test/mocks/router-link";
import {
  organization,
  scriptedClient,
} from "@/features/organizations/__tests__/org-fixtures";
import {
  AccessDenied,
  NotFoundForParentBody,
  PageNotFound,
  ResourceLoadFailed,
  ResourceNotFound,
} from "../resource-not-found";
import { useResourceNotFoundLinks } from "@/common/hooks/use-resource-state-links";

vi.mock("sonner", () => ({
  toast: { success: vi.fn(), error: vi.fn() },
}));

vi.mock("@tanstack/react-router", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@tanstack/react-router")>()),
  Link: PlainLink,
}));

// w3/m706: Render's ResourceNotFound, Error404, Error403 and load-error
// states (docs/render-artifacts/resource-not-found.md), drawn in place of a
// resource page whose id leads nowhere.

function buttons() {
  return screen
    .getAllByRole("link")
    .map((link) => [link.textContent, link.getAttribute("href")]);
}

function MissingService({
  projectId,
  name,
  first = [],
}: {
  projectId?: string | null;
  name?: string | null;
  first?: { label: string; to: string; params?: Record<string, string> }[];
}) {
  const links = useResourceNotFoundLinks(projectId, first);
  return (
    <ResourceNotFound kind="service" id="srv-gone" name={name} links={links} />
  );
}

describe("ResourceNotFound", () => {
  it("reads not found with Render's body and Return home alone for an id it never saw", () => {
    render(<MissingService />);

    expect(
      screen.getByRole("heading", { name: "Service not found" }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("heading").closest("[data-resource-state]"),
    ).toHaveTextContent(
      "We couldn’t find srv-gone. It may have been deleted, or the link may be incorrect.",
    );
    expect(buttons()).toEqual([["Return home", "/"]]);
  });

  it("reads deleted with the cached name, and offers its project first", () => {
    render(<MissingService name="orders-api" projectId="prj-shop" />);

    expect(
      screen.getByRole("heading", { name: "Service deleted" }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("heading").closest("[data-resource-state]"),
    ).toHaveTextContent("orders-api (srv-gone) was deleted.");
    expect(buttons()).toEqual([
      ["Go to project", "/project/prj-shop"],
      ["Return home", "/"],
    ]);
  });

  it("offers Go to project only when the resource sat in one", () => {
    render(<MissingService name="orders-api" projectId={null} />);
    expect(screen.queryByRole("link", { name: "Go to project" })).toBeNull();
  });

  // Render draws at most two buttons: the first link, then Return home.
  it("keeps the caller's own link first and drops Go to project behind it", () => {
    render(
      <MissingService
        projectId="prj-shop"
        first={[{ label: "View deploys", to: "/services/srv-1/deploys" }]}
      />,
    );
    expect(buttons()).toEqual([
      ["View deploys", "/services/srv-1/deploys"],
      ["Return home", "/"],
    ]);
  });

  it("titles every kind whole, a deploy and a build never as deleted", () => {
    const { rerender } = render(
      <ResourceNotFound
        kind="cronJob"
        id="srv-cron"
        name="nightly"
        links={[]}
      />,
    );
    expect(screen.getByRole("heading")).toHaveTextContent("Cron job deleted");
    rerender(<ResourceNotFound kind="sandboxGroup" id="sbg-1" links={[]} />);
    expect(screen.getByRole("heading")).toHaveTextContent(
      "Sandbox group not found",
    );
    rerender(
      <ResourceNotFound kind="deploy" id="dep-1" name="ignored" links={[]} />,
    );
    expect(screen.getByRole("heading")).toHaveTextContent("Deploy not found");
    rerender(<ResourceNotFound kind="build" id="bld-1" links={[]} />);
    expect(screen.getByRole("heading")).toHaveTextContent("Build not found");
    for (const [kind, heading] of [
      ["database", "Database not found"],
      ["keyValue", "Key Value instance not found"],
      ["envGroup", "Environment group not found"],
      ["sandbox", "Sandbox not found"],
      ["sandboxSnapshot", "Sandbox snapshot not found"],
      ["blueprint", "Blueprint not found"],
      ["webhook", "Webhook not found"],
      ["resource", "Resource not found"],
    ] as const) {
      rerender(
        <ResourceNotFound kind={kind} id="res-1" name="ignored" links={[]} />,
      );
      expect(screen.getByRole("heading")).toHaveTextContent(heading);
    }
  });

  it("draws Render's deploy body naming the parent", () => {
    render(
      <ResourceNotFound
        kind="deploy"
        id="dep-gone"
        links={[]}
        body={(id) => <NotFoundForParentBody id={id} parent="orders-api" />}
      />,
    );
    expect(
      screen.getByRole("heading").closest("[data-resource-state]"),
    ).toHaveTextContent(
      "We couldn’t find dep-gone for orders-api. The link may be incorrect.",
    );
  });

  it("copies the id from its snippet", async () => {
    const writeText = vi.fn(async () => undefined);
    Object.defineProperty(navigator, "clipboard", {
      configurable: true,
      value: { writeText },
    });
    render(<MissingService />);
    await userEvent.click(screen.getByRole("button", { name: "Copy ID" }));
    expect(writeText).toHaveBeenCalledWith("srv-gone");
  });

  it("sets the tab's title to what it draws and gives the old one back", () => {
    document.title = "orders-api ・ Web Service ・ bex Dashboard";
    const { unmount } = render(<MissingService />);
    expect(document.title).toBe("Service not found ・ bex Dashboard");
    unmount();
    expect(document.title).toBe("orders-api ・ Web Service ・ bex Dashboard");
  });

  describe("beside the router's own <title>", () => {
    // The router renders the head's <title> as an element of its own and
    // swaps it whenever the route's head changes.
    function routerHeadTitle(text: string) {
      document.head.querySelectorAll("title").forEach((el) => el.remove());
      const el = document.createElement("title");
      el.textContent = text;
      document.head.append(el);
    }

    beforeEach(() => {
      window.history.pushState({}, "", "/services/srv-gone/deploys");
    });
    afterEach(() => {
      window.history.pushState({}, "", "/");
    });

    it("leaves the next page's title alone once the URL has moved on", () => {
      // Production 2026-11-28: Return home opened the home page with "Page
      // not found" in its tab, the title this state had replaced.
      routerHeadTitle("Page not found ・ bex Dashboard");
      const { unmount } = render(<MissingService />);
      expect(document.title).toBe("Service not found ・ bex Dashboard");

      window.history.pushState({}, "", "/");
      routerHeadTitle("Overview ・ bex Dashboard");
      unmount();

      expect(document.title).toBe("Overview ・ bex Dashboard");
    });

    it("takes the title back when the route's head commits after it on this page", async () => {
      // A return to a resource deleted elsewhere draws "deleted" from the
      // cache, then the loader's background re-read commits its own head.
      routerHeadTitle("orders-api ・ Web Service ・ bex Dashboard");
      render(<MissingService name="orders-api" />);
      expect(document.title).toBe("Service deleted ・ bex Dashboard");

      routerHeadTitle("Page not found ・ bex Dashboard");

      await vi.waitFor(() =>
        expect(document.title).toBe("Service deleted ・ bex Dashboard"),
      );
    });

    it("stops claiming the title once the URL has moved on", async () => {
      routerHeadTitle("Page not found ・ bex Dashboard");
      render(<MissingService />);

      window.history.pushState({}, "", "/");
      routerHeadTitle("Overview ・ bex Dashboard");
      await act(async () => {
        await new Promise((resolve) => setTimeout(resolve, 0));
      });

      expect(document.title).toBe("Overview ・ bex Dashboard");
    });
  });
});

describe("the other states", () => {
  it("PageNotFound is Render's Error404, with the page's own action when it has one", () => {
    const { rerender } = render(<PageNotFound id="dpg-gone" />);
    expect(
      screen.getByRole("heading", { name: "Page not found" }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("heading").closest("[data-resource-state]"),
    ).toHaveTextContent("dpg-gone doesn’t exist.");
    expect(buttons()).toEqual([["Return home", "/"]]);
    rerender(
      <PageNotFound
        id="whk-gone"
        action={{ label: "Go to Webhooks", to: "/webhooks" }}
      />,
    );
    expect(buttons()).toEqual([["Go to Webhooks", "/webhooks"]]);
  });

  it("AccessDenied names the id, or the resource when it has none", () => {
    const { rerender } = render(<AccessDenied id="dpg-theirs" />);
    expect(
      screen.getByRole("heading", { name: "Access denied" }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("heading").closest("[data-resource-state]"),
    ).toHaveTextContent("You don’t have access to dpg-theirs.");
    expect(buttons()).toEqual([["Return home", "/"]]);
    rerender(<AccessDenied />);
    expect(
      screen.getByText("You don’t have access to this resource."),
    ).toBeInTheDocument();
  });

  it("ResourceLoadFailed is Render's An error occurred with Return home", () => {
    render(<ResourceLoadFailed id="srv-1" />);
    expect(
      screen.getByRole("heading", { name: "An error occurred" }),
    ).toBeInTheDocument();
    const state = within(
      screen
        .getByRole("heading")
        .closest<HTMLElement>("[data-resource-state]")!,
    );
    expect(state.getByText(/could not be loaded\./)).toBeInTheDocument();
    expect(buttons()).toEqual([["Return home", "/"]]);
  });
});

describe("every locale", () => {
  beforeEach(async () => {
    await act(async () => {
      await switchLanguage("ja");
    });
  });
  afterEach(async () => {
    await act(async () => {
      await i18n.changeLanguage("en");
    });
  });

  // The nodes fall where the language puts them: Japanese names the id first.
  it("places the id and name where the translation puts them", () => {
    render(<MissingService name="orders-api" />);
    expect(screen.getByRole("heading")).toHaveTextContent(
      "サービスは削除されました",
    );
    expect(
      screen.getByRole("heading").closest("[data-resource-state]"),
    ).toHaveTextContent("orders-api（srv-gone）は削除されました。");
  });
});

// w3/158: Render's Error403 joinHint — public org workspace offers Join
// workspace (reloading on success, toasting Render's error on failure), private
// org workspace shows the invite-only wording with Return home, and a workspace
// outside the caller's organizations keeps the bare Access denied.
describe("AccessDenied joinHint (w3/158)", () => {
  beforeEach(() => {
    vi.mocked(toast.error).mockReset();
  });

  it("public org workspace: shows Render's paragraph and Join workspace, reloads on join", async () => {
    const onJoined = vi.fn();
    const script = scriptedClient({
      Organizations: () => ({ organizations: [organization("MEMBER")] }),
      JoinWorkspace: ({ workspaceId }) => ({
        joinWorkspace: {
          __typename: "JoinedWorkspace",
          workspaceId,
          role: "DEVELOPER",
          joined: true,
        },
      }),
    });
    const user = userEvent.setup();
    render(
      <AccessDenied
        id="srv-pub"
        joinHintWorkspaceId="tea-web"
        onJoined={onJoined}
      />,
      { wrapper: script.wrapper },
    );

    await waitFor(() =>
      expect(
        screen
          .getByRole("heading", { name: "Access denied" })
          .closest("[data-resource-state]"),
      ).toHaveTextContent(
        "It belongs to acme-web, a workspace in Acme that you can join.",
      ),
    );
    const joinBtn = screen.getByRole("button", { name: "Join workspace" });
    expect(screen.queryByRole("link", { name: "Return home" })).toBeNull();

    await user.click(joinBtn);
    await waitFor(() => expect(onJoined).toHaveBeenCalledTimes(1));
    expect(
      script.sent.find((op) => op.name === "JoinWorkspace")?.variables,
    ).toEqual({ workspaceId: "tea-web" });
    expect(toast.error).not.toHaveBeenCalled();
  });

  it("public org workspace: toasts Render's error and does not reload when join fails", async () => {
    const onJoined = vi.fn();
    const script = scriptedClient({
      Organizations: () => ({ organizations: [organization("MEMBER")] }),
    });
    const user = userEvent.setup();
    render(
      <AccessDenied
        id="srv-pub"
        joinHintWorkspaceId="tea-web"
        onJoined={onJoined}
      />,
      { wrapper: script.wrapper },
    );

    const joinBtn = await screen.findByRole("button", {
      name: "Join workspace",
    });
    await user.click(joinBtn);
    await waitFor(() =>
      expect(toast.error).toHaveBeenCalledWith(
        "We weren’t able to add you to this workspace. Try again?",
      ),
    );
    expect(onJoined).not.toHaveBeenCalled();
  });

  it("private org workspace: shows the invite-only wording with Return home", async () => {
    const script = scriptedClient({
      Organizations: () => ({ organizations: [organization("MEMBER")] }),
    });
    render(<AccessDenied id="dpg-priv" joinHintWorkspaceId="tea-ml" />, {
      wrapper: script.wrapper,
    });

    await waitFor(() =>
      expect(
        screen
          .getByRole("heading", { name: "Access denied" })
          .closest("[data-resource-state]"),
      ).toHaveTextContent(
        "It belongs to acme-ml, a private workspace in Acme. Ask an admin for an invite.",
      ),
    );
    expect(
      screen.queryByRole("button", { name: "Join workspace" }),
    ).toBeNull();
    expect(buttons()).toEqual([["Return home", "/"]]);
  });

  it("workspace outside the caller's organizations keeps the bare Access denied", async () => {
    const script = scriptedClient({
      Organizations: () => ({ organizations: [organization("MEMBER")] }),
    });
    render(<AccessDenied id="srv-other" joinHintWorkspaceId="tea-stranger" />, {
      wrapper: script.wrapper,
    });

    await waitFor(() =>
      expect(
        script.sent.some((op) => op.name === "Organizations"),
      ).toBe(true),
    );
    const state = screen
      .getByRole("heading", { name: "Access denied" })
      .closest("[data-resource-state]");
    expect(state).toHaveTextContent("You don’t have access to srv-other.");
    expect(state).not.toHaveTextContent(/It belongs to/);
    expect(
      screen.queryByRole("button", { name: "Join workspace" }),
    ).toBeNull();
    expect(buttons()).toEqual([["Return home", "/"]]);
  });
});
