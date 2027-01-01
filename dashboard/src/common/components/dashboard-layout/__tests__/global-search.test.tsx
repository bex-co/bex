import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import {
  configure,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import { GlobalSearch } from "../global-search";

// w4/265: the mounted palette kept its last query after a result selection or
// a Cmd/Ctrl+K close, because both flip the parent's `open` directly instead
// of going through Radix's onOpenChange (which only Escape/Close use). These
// drive the real parent + lazy dialog + Radix/cmdk; the resource hooks are
// mocked only as data sources.
const navigate = vi.hoisted(() => vi.fn());
const toastError = vi.hoisted(() => vi.fn());
vi.mock("sonner", () => ({ toast: { error: toastError } }));
// The dialog is a lazy chunk (a dynamic import plus Radix/cmdk mounting), so on
// a loaded CI host the default 1s wait for it to appear was flaky; every wait
// here is for that mount, never a negative-timing assertion.
configure({ asyncUtilTimeout: 8000 });
vi.mock("@tanstack/react-router", async (importOriginal) => ({
  ...(await importOriginal<object>()),
  Link: (await import("@/test/mocks/navigating-link")).linkThrough(navigate),
}));
vi.mock("@/features/environments/hooks/use-workspace-placement", () => ({
  useWorkspacePlacement: () => ({
    placement: { projects: [], environments: [] },
    error: undefined,
  }),
}));
vi.mock("@/features/services/hooks/use-services", () => ({
  useServices: () => ({ services: [], loading: false }),
}));
vi.mock("@/features/databases/hooks/use-databases", () => ({
  useDatabases: () => ({ databases: [], loading: false }),
}));
vi.mock("@/features/keyvalue/hooks/use-key-values", () => ({
  useKeyValues: () => ({ keyValues: [], loading: false }),
}));
vi.mock("@/features/projects/hooks/use-projects", () => ({
  useProjects: () => ({
    projects: [
      {
        id: "prj-a254",
        name: "qa-a254-search-雪",
        serviceIds: [],
        databaseIds: [],
        keyValueIds: [],
      },
    ],
    loading: false,
  }),
}));
vi.mock("@/features/webhooks/hooks/use-webhooks", () => ({
  useWebhooks: () => ({ endpoints: [], loading: false }),
}));
vi.mock("@/features/sandbox-groups/hooks/use-sandbox-groups", () => ({
  useSandboxGroups: () => ({ groups: [], loading: false }),
}));
vi.mock("@/features/documents/hooks/use-documents", () => ({
  useDocuments: () => ({ documents: [] }),
}));
vi.mock("@/features/env-groups/hooks/use-env-groups", () => ({
  useEnvGroups: () => ({ groups: [], loading: false }),
}));
vi.mock("@/features/blueprints/hooks/use-blueprints", () => ({
  useBlueprints: () => ({ blueprints: [], loading: false }),
}));
vi.mock("@/features/build-sources/hooks/use-build-sources-list", () => ({
  useBuildSourcesList: () => ({ buildSources: [], loading: false }),
}));

function pressCtrlK() {
  fireEvent.keyDown(document, { key: "k", ctrlKey: true });
}

async function openWithKeyboard() {
  pressCtrlK();
  return screen.findByRole("combobox");
}

function type(value: string) {
  const input = screen.getByRole("combobox");
  fireEvent.change(input, { target: { value } });
  return input;
}

async function waitClosed() {
  await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
}

/** Nothing typed: no result, and nothing opened before to offer. */
function expectNoQuery() {
  const input = screen.getByRole("combobox");
  expect(input).toHaveValue("");
  expect(screen.queryByRole("option")).toBeNull();
  expect(screen.getByText("Search for anything")).toBeInTheDocument();
}

beforeEach(() => {
  navigate.mockReset();
  toastError.mockReset();
});

// w39/m4: the dialog's chunk went with an older deploy. Its failure used to
// reload the page, or take it to the error page, with what was typed on it.
describe("GlobalSearch when its dialog will not load", () => {
  it("says so on hover never, on opening once, and opens once it can", async () => {
    const chunk = vi.fn(() => {
      throw new TypeError("Failed to fetch dynamically imported module: x");
    });
    vi.resetModules();
    vi.doMock("../global-search-dialog", chunk);
    const { GlobalSearch } = await import("../global-search");
    try {
      render(<GlobalSearch />);
      const button = screen.getByRole("button", { name: "Search" });
      fireEvent.pointerEnter(button);
      await waitFor(() => expect(chunk).toHaveBeenCalled());
      expect(toastError).not.toHaveBeenCalled();

      fireEvent.click(button);
      await waitFor(() =>
        expect(toastError).toHaveBeenCalledExactlyOnceWith(
          "Something went wrong while loading. Refresh the page to try again.",
        ),
      );
      expect(screen.queryByRole("dialog")).toBeNull();
      expect(button).toBeInTheDocument();

      vi.doUnmock("../global-search-dialog");
      vi.resetModules();
      fireEvent.click(button);
      expect(await screen.findByRole("combobox")).toBeInTheDocument();
    } finally {
      vi.doUnmock("../global-search-dialog");
    }
  });
});

describe("GlobalSearch close/reopen", () => {
  it("stays open with its query after a Ctrl-click, and Escape still returns focus (w39/m8)", async () => {
    render(<GlobalSearch />);
    const button = screen.getByRole("button", { name: "Search" });
    fireEvent.click(button);
    await screen.findByRole("combobox");
    const input = type("a254-search");
    // The browser opens the tab; jsdom would only log that it cannot.
    const leave = vi.fn((event: Event) => event.preventDefault());
    window.addEventListener("click", leave);
    fireEvent.click(screen.getByRole("option", { name: /qa-a254-search-雪/ }), {
      ctrlKey: true,
    });
    window.removeEventListener("click", leave);
    expect(leave).toHaveBeenCalledOnce();
    expect(navigate).not.toHaveBeenCalled();
    expect(input).toHaveValue("a254-search");

    fireEvent.keyDown(input, { key: "Escape" });
    await waitClosed();
    await waitFor(() => expect(button).toHaveFocus());
  });

  it("starts empty after a project is selected by click", async () => {
    render(<GlobalSearch />);
    await openWithKeyboard();
    type("a254-search");
    fireEvent.click(screen.getByRole("option", { name: /qa-a254-search-雪/ }));
    expect(navigate).toHaveBeenCalledWith({
      to: "/project/$projectId",
      params: { projectId: "prj-a254" },
    });
    await waitClosed();

    await openWithKeyboard();
    expectNoQuery();
  });

  it("starts empty after a Shortcuts result is selected with Enter, reopened from the topbar", async () => {
    render(<GlobalSearch />);
    const input = await openWithKeyboard();
    type("Environment Groups");
    fireEvent.keyDown(input, { key: "Enter" });
    expect(navigate).toHaveBeenCalledWith({ to: "/env-groups" });
    await waitClosed();

    fireEvent.click(screen.getByRole("button", { name: "Search" }));
    await screen.findByRole("combobox");
    expectNoQuery();
  });

  it("starts empty after Ctrl+K closes it", async () => {
    render(<GlobalSearch />);
    await openWithKeyboard();
    type("Environment Groups");
    pressCtrlK();
    await waitClosed();

    await openWithKeyboard();
    expectNoQuery();
  });

  it("still starts empty after Escape (control)", async () => {
    render(<GlobalSearch />);
    const input = await openWithKeyboard();
    type("QA_NO_MATCH");
    fireEvent.keyDown(input, { key: "Escape" });
    await waitClosed();

    await openWithKeyboard();
    expectNoQuery();
  });

  it("keeps the typed query while the dialog stays open", async () => {
    render(<GlobalSearch />);
    await openWithKeyboard();
    const input = type("Webhooks");
    expect(input).toHaveValue("Webhooks");
    expect(
      screen.queryByRole("option", { name: /Environment Groups/ }),
    ).toBeNull();
  });
});

// w4/291: the Search button is not the dialog's Radix trigger, so dismissing
// the palette restored focus to nothing: it fell to <body>, and Enter could
// not reopen the control just used.
describe("GlobalSearch returns focus when dismissed (w4/291)", () => {
  const searchButton = () => screen.getByRole("button", { name: "Search" });
  async function openFromButton() {
    searchButton().focus();
    fireEvent.click(searchButton());
    return screen.findByRole("combobox");
  }

  it("returns to the Search button after Escape, and Enter opens it again", async () => {
    render(<GlobalSearch />);
    const input = await openFromButton();
    expect(input).toHaveFocus();
    fireEvent.keyDown(input, { key: "Escape" });
    await waitClosed();
    await waitFor(() => expect(searchButton()).toHaveFocus());

    fireEvent.click(document.activeElement!); // Enter on a focused button
    expect(await screen.findByRole("combobox")).toHaveFocus();
  });

  it("returns to the Search button after Ctrl+K closes a button-opened palette", async () => {
    render(<GlobalSearch />);
    await openFromButton();
    pressCtrlK();
    await waitClosed();
    await waitFor(() => expect(searchButton()).toHaveFocus());
  });

  it("returns to whatever held focus when the shortcut opened it", async () => {
    render(
      <>
        <button>elsewhere</button>
        <GlobalSearch />
      </>,
    );
    const elsewhere = screen.getByRole("button", { name: "elsewhere" });
    elsewhere.focus();
    const input = await openWithKeyboard();
    fireEvent.keyDown(input, { key: "Escape" });
    await waitClosed();
    await waitFor(() => expect(elsewhere).toHaveFocus());
  });

  it("falls back to the Search button when the shortcut's opener is gone or was the page itself", async () => {
    // GlobalSearch keeps its place in the tree; only the opener comes and goes.
    const page = (withOpener: boolean) => (
      <>
        {withOpener ? <button>elsewhere</button> : null}
        <GlobalSearch />
      </>
    );
    const { rerender } = render(page(true));
    screen.getByRole("button", { name: "elsewhere" }).focus();
    await openWithKeyboard();
    rerender(page(false));
    let input = screen.getByRole("combobox");
    fireEvent.keyDown(input, { key: "Escape" });
    await waitClosed();
    await waitFor(() => expect(searchButton()).toHaveFocus());

    // Opened with nothing focused: the button is the logical place to land.
    searchButton().blur();
    input = await openWithKeyboard();
    fireEvent.keyDown(input, { key: "Escape" });
    await waitClosed();
    await waitFor(() => expect(searchButton()).toHaveFocus());
  });

  it("leaves focus to the destination when a result is chosen", async () => {
    render(<GlobalSearch />);
    const input = await openFromButton();
    type("Environment Groups");
    fireEvent.keyDown(input, { key: "Enter" });
    expect(navigate).toHaveBeenCalledWith({ to: "/env-groups" });
    await waitClosed();
    await new Promise((resolve) => setTimeout(resolve, 50));
    expect(searchButton()).not.toHaveFocus();

    // The next dismissal is a dismissal again.
    const reopened = await openFromButton();
    fireEvent.keyDown(reopened, { key: "Escape" });
    await waitClosed();
    await waitFor(() => expect(searchButton()).toHaveFocus());
  });
});

// w39/003: Render's `?search=` opens the search filled in, once.
describe("GlobalSearch opened by ?search=", () => {
  afterEach(() => window.history.replaceState(null, "", "/"));

  it.each([
    ["?search=api", "api", ""],
    [
      "?q=9007199254740993&search=404&range=1h#end",
      "404",
      "?q=9007199254740993&range=1h#end",
    ],
    // The router writes a text that reads as a number in quotes.
    ["?search=%22007%22", "007", ""],
    ["?search=007", "007", ""],
  ])("opens %s for %s and leaves %s", async (address, query, left) => {
    window.history.replaceState({ key: "kept" }, "", `/logs${address}`);
    render(<GlobalSearch />);
    expect(await screen.findByRole("combobox")).toHaveValue(query);
    expect(window.location.href).toBe(`${window.location.origin}/logs${left}`);
    expect(window.history.state).toEqual({ key: "kept" });

    fireEvent.keyDown(screen.getByRole("combobox"), { key: "Escape" });
    await waitClosed();
    await openWithKeyboard();
    expectNoQuery();
  });

  it("leaves an address without one, or with an empty one, alone", async () => {
    window.history.replaceState(null, "", "/logs?q=api&search=#end");
    render(<GlobalSearch />);
    await openWithKeyboard();
    expectNoQuery();
    expect(window.location.search).toBe("?q=api&search=");
  });
});
