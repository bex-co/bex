import { useState } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { act, fireEvent, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useAccountId } from "@/common/hooks/use-account-id";
import { a11yViolations } from "@/test/axe";
import { memoryStorage } from "@/test/mocks/storage";
import { GlobalSearchDialog } from "../global-search-dialog";
import type { PaletteResource } from "../use-search-resources";

// w39/003: before anything is typed the search offers the results opened last.
const navigate = vi.hoisted(() => vi.fn());
vi.mock("@tanstack/react-router", async () => ({
  Link: (await import("@/test/mocks/navigating-link")).linkThrough(navigate),
}));
vi.mock("@/features/capabilities/hooks/use-workspace-admin", () => ({
  useWorkspaceAdmin: () => true,
}));
vi.mock("@/features/documents/hooks/use-documents", () => ({
  useDocuments: () => ({ documents: [] }),
}));
vi.mock("@/config/use-growthbook", () => ({
  useAgentsFeatureEnabled: () => true,
}));
const workspace = vi.hoisted(() => ({ id: "tea-1" }));
vi.mock("@/features/workspaces/context/hooks", () => ({
  useWorkspace: () => ({ currentWorkspaceId: workspace.id }),
}));
const lists = vi.hoisted(() => ({
  names: [] as string[],
  loading: false,
  incomplete: false,
  /** Renders what reads the lists again, as an answer does. */
  answered: () => {},
}));
vi.mock("../use-search-resources", () => ({
  useSearchResources: () => {
    const [, setAnswers] = useState(0);
    lists.answered = () => setAnswers((n) => n + 1);
    return {
      resources: lists.names.map(
        (name, i): PaletteResource =>
          ({
            group: "services",
            type: "server",
            id: `srv-${i}`,
            name,
            kind: "Web Service",
            kindKeywords: [],
            changedAt: null,
            icon: () => null,
            target: {
              to: "/services/$serviceId",
              params: { serviceId: `srv-${i}` },
            },
          }) as unknown as PaletteResource,
      ),
      loading: () => lists.loading,
      incomplete: lists.incomplete,
    };
  },
}));

const KEY = "bex.recentSearches.usr-test.tea-1";
const store = (names: unknown, key = KEY) =>
  window.localStorage.setItem(key, JSON.stringify(names));
const stored = (key = KEY) =>
  JSON.parse(window.localStorage.getItem(key) ?? "null") as unknown;

const dialog = (open = true) => (
  <GlobalSearchDialog open={open} onOpenChange={vi.fn()} />
);
const field = () => screen.getByRole("combobox");
const type = (value: string) =>
  fireEvent.change(field(), { target: { value } });
const shown = () =>
  screen.queryAllByRole("listitem").map((li) => li.textContent);
const row = (name: string) => screen.getByText(name).closest("a, button")!;
const remove = (name: string) =>
  screen.getByRole("button", { name: `Remove ${name} from recent searches` });

/** Opens the search, searches for `name` and clicks its result. */
function openResult(name: string, init?: MouseEventInit) {
  const { unmount } = render(dialog());
  type(name);
  fireEvent.click(
    screen.getByRole("option", { name: new RegExp(`^${name}`) }),
    init,
  );
  unmount();
}

beforeEach(() => {
  vi.stubGlobal("localStorage", memoryStorage());
  navigate.mockReset();
  vi.mocked(useAccountId).mockReturnValue("usr-test");
  workspace.id = "tea-1";
  Object.assign(lists, { names: [], loading: false, incomplete: false });
});
afterEach(() => vi.unstubAllGlobals());

describe("what the search remembers", () => {
  it("keeps the last ten results opened, newest first, without repeats", () => {
    lists.names = Array.from({ length: 12 }, (_, i) => `shop${i + 10}`);
    for (const name of [...lists.names, "shop15"]) openResult(name);
    const expected = [15, 21, 20, 19, 18, 17, 16, 14, 13, 12].map(
      (n) => `shop${n}`,
    );
    expect(stored()).toEqual(expected);
    // As a reload finds them.
    render(dialog());
    expect(shown()).toEqual(expected);
  });

  it("remembers a shortcut, and a result opened in another tab", () => {
    lists.names = ["shop"];
    window.addEventListener("click", (e) => e.preventDefault(), { once: true });
    openResult("shop", { ctrlKey: true });
    openResult("Environment Groups");
    window.addEventListener("click", (e) => e.preventDefault(), { once: true });
    openResult("MCP Server");
    expect(stored()).toEqual(["MCP Server", "Environment Groups", "shop"]);
  });

  it("does not remember what was only typed", () => {
    render(dialog());
    type("nothing-opened");
    type("");
    expect(shown()).toEqual([]);
    expect(screen.getByText("Search for anything")).toBeInTheDocument();
    expect(screen.queryByRole("option")).toBeNull();
  });

  it("keeps each workspace's and each account's own", () => {
    store(["mine"]);
    store(["elsewhere"], "bex.recentSearches.usr-test.tea-2");
    const { rerender } = render(dialog());
    expect(shown()).toEqual(["mine"]);

    workspace.id = "tea-2";
    rerender(dialog(false));
    rerender(dialog());
    expect(shown()).toEqual(["elsewhere"]);

    vi.mocked(useAccountId).mockReturnValue("usr-other");
    rerender(dialog(false));
    rerender(dialog());
    expect(shown()).toEqual([]);
  });

  it("clears for good, and this workspace alone", async () => {
    store(["one", "two"]);
    store(["elsewhere"], "bex.recentSearches.usr-test.tea-2");
    const { unmount } = render(dialog());
    await userEvent.click(screen.getByRole("button", { name: "Clear recent" }));
    expect(screen.getByText("Search for anything")).toBeInTheDocument();
    expect(field()).toHaveFocus();
    unmount();
    render(dialog());
    expect(shown()).toEqual([]);
    expect(stored("bex.recentSearches.usr-test.tea-2")).toEqual(["elsewhere"]);
  });

  it("removes one for good, keeping what another tab added meanwhile", async () => {
    store(["one", "two"]);
    const { unmount } = render(dialog());
    store(["new", "one", "two"]);
    await userEvent.click(remove("one"));
    // The pointer left focus in the field.
    expect(field()).toHaveFocus();
    unmount();
    render(dialog());
    expect(shown()).toEqual(["new", "two"]);
  });

  it.each([
    ["not JSON", "{"],
    ["another shape", '{"one":1}'],
  ])("shows none when what is stored is %s, and starts over", (_, raw) => {
    window.localStorage.setItem(KEY, raw);
    lists.names = ["shop"];
    render(dialog());
    expect(shown()).toEqual([]);
    type("shop");
    fireEvent.click(screen.getByRole("option", { name: /^shop/ }));
    expect(stored()).toEqual(["shop"]);
  });

  it("drops stored entries that are no name", () => {
    store(["one", 2, "", null, "one", "two"]);
    render(dialog());
    expect(shown()).toEqual(["one", "two"]);
  });

  it("opens and searches with storage blocked", () => {
    const refuse = () => {
      throw new Error("blocked");
    };
    vi.stubGlobal("localStorage", { getItem: refuse, setItem: refuse });
    lists.names = ["shop"];
    openResult("shop");
    expect(navigate).toHaveBeenCalledOnce();
    render(dialog());
    expect(shown()).toEqual([]);
  });
});

describe("where a recent search leads", () => {
  it("links to the one resource of that name, and closes the search", () => {
    store(["other", "shop"]);
    lists.names = ["shop"];
    const onOpenChange = vi.fn();
    render(<GlobalSearchDialog open onOpenChange={onOpenChange} />);
    fireEvent.click(row("shop"));
    expect(navigate).toHaveBeenCalledWith({
      to: "/services/$serviceId",
      params: { serviceId: "srv-0" },
    });
    expect(onOpenChange).toHaveBeenCalledWith(false);
    expect(stored()).toEqual(["shop", "other"]);
  });

  it.each([
    ["shared", { names: ["shop", "shop"] }],
    ["gone", { names: ["shopping"] }],
    ["in a list still loading", { names: ["shop"], loading: true }],
    ["in a list that failed", { names: ["shop"], incomplete: true }],
  ])("searches again for a name that is %s", async (_, state) => {
    Object.assign(lists, state);
    store(["other", "shop"]);
    render(dialog());
    await userEvent.click(row("shop"));
    expect(field()).toHaveValue("shop");
    expect(field()).toHaveFocus();
    expect(navigate).not.toHaveBeenCalled();
    expect(screen.getAllByRole("option")[0]).toHaveAttribute(
      "aria-selected",
      "true",
    );
    expect(stored()).toEqual(["shop", "other"]);
  });
});

describe("the keyboard among the recent searches", () => {
  beforeEach(() => {
    store(["one", "two", "three"]);
    lists.names = ["two"];
  });

  it("goes Down to the first and Up to the last, and wraps", async () => {
    const user = userEvent.setup();
    const { unmount } = render(dialog());
    expect(field()).toHaveFocus();
    await user.keyboard("{Enter}");
    expect(navigate).not.toHaveBeenCalled();
    for (const name of ["one", "two", "three", "one"]) {
      await user.keyboard("{ArrowDown}");
      expect(row(name)).toHaveFocus();
    }
    await user.keyboard("{ArrowUp}");
    expect(row("three")).toHaveFocus();
    unmount();

    render(dialog());
    await user.keyboard("{ArrowUp}");
    expect(row("three")).toHaveFocus();
    await user.keyboard("{ArrowUp}{Enter}");
    expect(navigate).toHaveBeenCalledOnce();
  });

  it("removes with Tab and Enter, and focus goes on to the next, then the field", async () => {
    const user = userEvent.setup();
    render(dialog());
    await user.keyboard("{ArrowUp}{ArrowUp}{Tab}");
    expect(remove("two")).toHaveFocus();
    await user.keyboard("{Enter}");
    expect(remove("three")).toHaveFocus();
    await user.keyboard("{Enter}");
    expect(remove("one")).toHaveFocus();
    await user.keyboard("{Enter}");
    expect(field()).toHaveFocus();
    expect(stored()).toEqual([]);
  });

  it("keeps focus on a row that becomes a link once the lists are read", () => {
    lists.loading = true;
    render(dialog());
    act(() => (row("two") as HTMLElement).focus());
    expect(row("two").tagName).toBe("BUTTON");
    lists.loading = false;
    act(() => lists.answered());
    expect(row("two").tagName).toBe("A");
    expect(row("two")).toHaveFocus();
  });

  it("has no accessibility violation, with recent searches or none", async () => {
    const { unmount } = render(dialog());
    expect(await a11yViolations(document.body)).toEqual([]);
    unmount();
    window.localStorage.clear();
    render(dialog());
    expect(await a11yViolations(document.body)).toEqual([]);
  });
});
