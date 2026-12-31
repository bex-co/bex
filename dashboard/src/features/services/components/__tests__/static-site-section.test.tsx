import { describe, it, expect, vi } from "vitest";
import {
  act,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import i18n from "@/i18n/init";
import { FocusKeeper } from "@/common/components/focus-keeper";
import {
  UnsavedChangesContext,
  type UnsavedField,
} from "@/common/providers/unsaved-changes-context";
import {
  RoutesEditor,
  HeadersEditor,
  PublishDirectoryRow,
} from "@/features/services/components/static-site-section";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { CREATE_REASON, mockCapabilities } from "@/test/mocks/capabilities";
import { press } from "@/test/press";
import type {
  ServiceView,
  StaticHeaderView,
  StaticRouteView,
} from "@/features/services/types";

const setPublishPath = vi.fn(async () => true);
vi.mock("@/features/services/hooks/use-static-site", () => ({
  useStaticSiteMutations: () => ({ setPublishPath, busy: false }),
}));
vi.mock("@/features/services/lib/service-base", () => ({
  useServiceBase: () => "/static",
}));
vi.mock("@tanstack/react-router", () => ({
  Link: ({ children, ...props }: React.ComponentProps<"a">) => (
    <a {...props}>{children}</a>
  ),
}));

// w6/059: every row control in the Redirects and Headers editors must carry a
// real accessible name (the translated column-heading vocabulary) — the <th>s
// label cells, not the inputs inside them, and a hardcoded English placeholder
// must never double as the name.
describe("RoutesEditor accessibility", () => {
  // Each control is named by its column and row, as its Remove button is
  // (w4/541): three rows must not all read "Source, Destination".
  it("names the row controls by column and row, keeping placeholders as examples", () => {
    render(
      <RoutesEditor
        routes={[{ type: "redirect", source: "/old", destination: "/new" }]}
        onSave={vi.fn(async () => ({ ok: true }))}
        busy={false}
      />,
    );

    expect(
      screen.getByRole("combobox", { name: "Rule 1 action" }),
    ).toBeInTheDocument();
    const source = screen.getByRole("textbox", { name: "Rule 1 source" });
    expect(source).toHaveValue("/old");
    const destination = screen.getByRole("textbox", {
      name: "Rule 1 destination",
    });
    expect(destination).toHaveValue("/new");
    // Placeholders stay literal path-syntax examples, not names.
    expect(source).toHaveAttribute("placeholder", "/:bar/foo");
    expect(destination).toHaveAttribute("placeholder", "/foo/:bar");
    expect(
      screen.getByRole("button", { name: "Move rule 1 up" }),
    ).toBeDisabled();
    expect(
      screen.getByRole("button", { name: "Move rule 1 down" }),
    ).toBeDisabled();
    expect(
      screen.getByRole("button", { name: "Remove rule 1" }),
    ).toBeInTheDocument();
  });
});

describe("edge-rule rows are told apart by name (w4/541)", () => {
  it("names the second row's controls as row 2", () => {
    render(
      <RoutesEditor
        routes={[
          { type: "redirect", source: "/a", destination: "/b" },
          { type: "rewrite", source: "/app/*", destination: "/index.html" },
        ]}
        onSave={vi.fn(async () => ({ ok: true }))}
        busy={false}
      />,
    );
    expect(screen.getByRole("textbox", { name: "Rule 2 source" })).toHaveValue(
      "/app/*",
    );
    expect(
      screen.getByRole("textbox", { name: "Rule 2 destination" }),
    ).toHaveValue("/index.html");
    expect(
      screen.getByRole("combobox", { name: "Rule 2 action" }),
    ).toBeInTheDocument();
  });
});

describe("HeadersEditor accessibility", () => {
  it("names the row controls by column and row, keeping placeholders as examples", () => {
    render(
      <HeadersEditor
        headers={[{ path: "/*", name: "X-QA", value: "on" }]}
        onSave={vi.fn(async () => ({ ok: true }))}
        busy={false}
      />,
    );

    const path = screen.getByRole("textbox", { name: "Header 1 path" });
    expect(path).toHaveValue("/*");
    const name = screen.getByRole("textbox", { name: "Header 1 name" });
    expect(name).toHaveValue("X-QA");
    const value = screen.getByRole("textbox", { name: "Header 1 value" });
    expect(value).toHaveValue("on");
    // Placeholders stay literal header examples, not names.
    expect(name).toHaveAttribute("placeholder", "X-Frame-Options");
    expect(value).toHaveAttribute("placeholder", "DENY");
    expect(
      screen.getByRole("button", { name: "Remove header 1" }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("columnheader", { name: "Actions" }),
    ).toBeInTheDocument();
  });
});

// w9/143: bex-api decides the edge rules on can_create (w9/m619), so a
// Contributor or Viewer reads every write control held with the role's reason
// instead of editing rules that answer 403 on save.
describe("edge-rule editors follow the role (w9/143)", () => {
  const route = { type: "redirect", source: "/old", destination: "/new" };
  const header = { path: "/*", name: "X-QA", value: "on" };

  function renderRoutes() {
    const onSave = vi.fn(async (rows: StaticRouteView[]) => ({
      ok: true,
      saved: rows,
    }));
    render(<RoutesEditor routes={[route]} onSave={onSave} busy={false} />);
    return onSave;
  }
  function renderHeaders() {
    const onSave = vi.fn(async (rows: StaticHeaderView[]) => ({
      ok: true,
      saved: rows,
    }));
    render(<HeadersEditor headers={[header]} onSave={onSave} busy={false} />);
    return onSave;
  }
  function routeControls() {
    return [
      screen.getByRole("button", { name: "Add rule" }),
      screen.getByRole("combobox", { name: "Rule 1 action" }),
      screen.getByRole("textbox", { name: "Rule 1 source" }),
      screen.getByRole("textbox", { name: "Rule 1 destination" }),
      screen.getByRole("button", { name: "Move rule 1 up" }),
      screen.getByRole("button", { name: "Move rule 1 down" }),
      screen.getByRole("button", { name: "Remove rule 1" }),
      screen.getByRole("button", { name: "Save routes" }),
    ];
  }
  function headerControls() {
    return [
      screen.getByRole("button", { name: "Add header" }),
      screen.getByRole("textbox", { name: "Header 1 path" }),
      screen.getByRole("textbox", { name: "Header 1 name" }),
      screen.getByRole("textbox", { name: "Header 1 value" }),
      screen.getByRole("button", { name: "Remove header 1" }),
      screen.getByRole("button", { name: "Save headers" }),
    ];
  }

  it("holds every Redirects/Rewrites control for a contributor, with the reason", async () => {
    vi.mocked(useCapabilities).mockReturnValue(
      mockCapabilities({ role: "CONTRIBUTOR", canCreate: false }),
    );
    const user = userEvent.setup();
    const onSave = renderRoutes();
    for (const control of routeControls()) expect(control).toBeDisabled();
    expect(screen.getByText(CREATE_REASON)).toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: "Add rule" }));
    await user.type(
      screen.getByRole("textbox", { name: "Rule 1 source" }),
      "/x",
    );
    expect(screen.queryByRole("textbox", { name: "Rule 2 source" })).toBeNull();
    expect(screen.getByRole("textbox", { name: "Rule 1 source" })).toHaveValue(
      "/old",
    );
    expect(onSave).not.toHaveBeenCalled();
  });

  it("holds every Headers control for a viewer, with the same reason", async () => {
    vi.mocked(useCapabilities).mockReturnValue(
      mockCapabilities({ role: "VIEWER", canCreate: false, canOperate: false }),
    );
    const user = userEvent.setup();
    const onSave = renderHeaders();
    for (const control of headerControls()) expect(control).toBeDisabled();
    expect(screen.getByText(CREATE_REASON)).toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: "Remove header 1" }));
    expect(
      screen.getByRole("textbox", { name: "Header 1 name" }),
    ).toBeInTheDocument();
    expect(onSave).not.toHaveBeenCalled();
  });

  it("holds the editors while the role is still checking, without claiming one", () => {
    vi.mocked(useCapabilities).mockReturnValue(
      mockCapabilities({ canCreate: false, loaded: false, loading: true }),
    );
    renderRoutes();
    for (const control of routeControls()) expect(control).toBeDisabled();
    expect(screen.queryByText(CREATE_REASON)).toBeNull();
  });

  it("leaves both editors unchanged for a developer", async () => {
    vi.mocked(useCapabilities).mockReturnValue(
      mockCapabilities({ role: "DEVELOPER", canManage: false }),
    );
    const user = userEvent.setup();
    const saveRoutes = renderRoutes();
    const [add, action, source, destination, moveUp, moveDown, remove] =
      routeControls();
    for (const control of [add, action, source, destination, remove]) {
      expect(control).toBeEnabled();
    }
    // Single-row list keeps both end-of-list move buttons disabled.
    expect(moveUp).toBeDisabled();
    expect(moveDown).toBeDisabled();
    expect(screen.queryByText(CREATE_REASON)).toBeNull();
    await user.type(source, "/*");
    await user.click(screen.getByRole("button", { name: "Save routes" }));
    expect(saveRoutes).toHaveBeenCalledWith([{ ...route, source: "/old/*" }]);
  });

  it("leaves the Headers editor writable for a developer", async () => {
    vi.mocked(useCapabilities).mockReturnValue(
      mockCapabilities({ role: "DEVELOPER", canManage: false }),
    );
    const user = userEvent.setup();
    const saveHeaders = renderHeaders();
    const controls = headerControls();
    for (const control of controls.slice(0, 5)) expect(control).toBeEnabled();
    expect(screen.queryByText(CREATE_REASON)).toBeNull();
    await user.click(screen.getByRole("button", { name: "Add header" }));
    await user.type(
      screen.getByRole("textbox", { name: "Header 2 name" }),
      "X-Frame-Options",
    );
    await user.type(
      screen.getByRole("textbox", { name: "Header 2 value" }),
      "DENY",
    );
    await user.click(screen.getByRole("button", { name: "Save headers" }));
    expect(saveHeaders).toHaveBeenCalledWith([
      header,
      { path: "/*", name: "X-Frame-Options", value: "DENY" },
    ]);
  });
});

// w4/136: the clean-state half, asserted where the saved-rows PROP can be
// controlled. The editors seed their draft on mount and compute dirty against
// that prop, so after an accepted normalized save the padded draft never
// matched the canonical props again: Save stayed enabled and Cancel stayed
// present for a change that had already persisted.
describe("edge-rule editors adopt the accepted rows (w4/136)", () => {
  it("RoutesEditor returns to a clean state on a normalized save", async () => {
    const user = userEvent.setup();
    const canonical = [
      { type: "rewrite", source: "/qa-alias/*", destination: "/:splat" },
    ];
    const onSave = vi.fn(async () => ({ ok: true, saved: canonical }));

    const { rerender } = render(
      <RoutesEditor
        routes={[{ type: "rewrite", source: "/*", destination: "/index.html" }]}
        onSave={onSave}
        busy={false}
      />,
    );

    const source = screen.getByRole("textbox", { name: /^Rule \d+ source$/ });
    await user.clear(source);
    await user.type(source, " /qa-alias/* ");
    const destination = screen.getByRole("textbox", {
      name: /^Rule \d+ destination$/,
    });
    await user.clear(destination);
    await user.type(destination, " /:splat ");
    expect(screen.getByRole("button", { name: "Save routes" })).toBeEnabled();

    await user.click(screen.getByRole("button", { name: "Save routes" }));
    // The refetch the save awaited lands, so the props are canonical too.
    rerender(<RoutesEditor routes={canonical} onSave={onSave} busy={false} />);

    expect(
      screen.getByRole("textbox", { name: /^Rule \d+ source$/ }),
    ).toHaveValue("/qa-alias/*");
    expect(screen.getByRole("button", { name: "Save routes" })).toBeDisabled();
    expect(screen.queryByRole("button", { name: "Cancel" })).toBeNull();
  });

  it("HeadersEditor returns to a clean state and never trims the value", async () => {
    const user = userEvent.setup();
    // Path is trimmed by the backend; the VALUE is preserved byte for byte.
    const canonical = [{ path: "/qa/*", name: "X-QA-Overlap", value: " on " }];
    const onSave = vi.fn(async (_rows: StaticHeaderView[]) => ({
      ok: true,
      saved: canonical,
    }));

    const { rerender } = render(
      <HeadersEditor
        headers={[{ path: "/*", name: "X-QA-Overlap", value: " on " }]}
        onSave={onSave}
        busy={false}
      />,
    );

    const path = screen.getByRole("textbox", { name: /^Header \d+ path$/ });
    await user.clear(path);
    await user.type(path, " /qa/* ");
    await user.click(screen.getByRole("button", { name: "Save headers" }));
    rerender(
      <HeadersEditor headers={canonical} onSave={onSave} busy={false} />,
    );

    expect(
      screen.getByRole("textbox", { name: /^Header \d+ path$/ }),
    ).toHaveValue("/qa/*");
    expect(
      screen.getByRole("textbox", { name: /^Header \d+ value$/ }),
    ).toHaveValue(" on ");
    expect(screen.getByRole("button", { name: "Save headers" })).toBeDisabled();
    expect(screen.queryByRole("button", { name: "Cancel" })).toBeNull();
    // What was submitted carried the untrimmed value too.
    expect(onSave.mock.lastCall?.[0]).toEqual([
      { path: " /qa/* ", name: "X-QA-Overlap", value: " on " },
    ]);
  });

  it("Cancel still restores the accepted rows, and add/remove order survives", async () => {
    const user = userEvent.setup();
    const routes = [
      { type: "rewrite", source: "/a/*", destination: "/1" },
      { type: "redirect", source: "/b/*", destination: "/2" },
    ];
    const onSave = vi.fn(async (rows: StaticRouteView[]) => ({
      ok: true,
      saved: rows,
    }));
    render(<RoutesEditor routes={routes} onSave={onSave} busy={false} />);

    await user.click(screen.getByRole("button", { name: "Add rule" }));
    // w4/436: each row's Remove button names its own rule.
    for (const n of [1, 2, 3]) {
      expect(
        screen.getByRole("button", { name: `Remove rule ${n}` }),
      ).toBeInTheDocument();
    }
    const sources = screen.getAllByRole("textbox", {
      name: /^Rule \d+ source$/,
    });
    await user.type(sources[sources.length - 1]!, "/c/*");
    const destinations = screen.getAllByRole("textbox", {
      name: /^Rule \d+ destination$/,
    });
    await user.type(destinations[destinations.length - 1]!, "/3");
    await user.click(screen.getByRole("button", { name: "Save routes" }));

    expect(onSave).toHaveBeenCalledWith([
      { type: "rewrite", source: "/a/*", destination: "/1" },
      { type: "redirect", source: "/b/*", destination: "/2" },
      { type: "redirect", source: "/c/*", destination: "/3" },
    ]);

    // A further edit, then Cancel, still restores the saved-props baseline.
    const first = screen.getAllByRole("textbox", {
      name: /^Rule \d+ source$/,
    })[0]!;
    await user.clear(first);
    await user.type(first, "/changed/*");
    await user.click(screen.getByRole("button", { name: "Cancel" }));
    expect(
      screen.getAllByRole("textbox", { name: /^Rule \d+ source$/ })[0],
    ).toHaveValue("/a/*");
  });
});

// w4/145: an invalid rule is marked in its row before Save, instead of a toast
// naming it by its zero-based wire index after the round trip.
describe("edge-rule row validation (w4/145)", () => {
  // A full http(s) URL is a valid redirect or rewrite destination since
  // w8/162 and w8/184, and so is a path with no leading / since w33/007, so
  // the invalid case is a destination with another scheme.
  it("marks the second rule's mailto: destination in its row and holds Save", async () => {
    const user = userEvent.setup();
    const onSave = vi.fn(async () => ({ ok: true }));
    render(
      <RoutesEditor
        routes={[
          { type: "redirect", source: "/blog/*", destination: "/posts/*" },
        ]}
        onSave={onSave}
        busy={false}
      />,
    );

    await user.click(screen.getByRole("button", { name: /Add rule/ }));
    const sources = screen.getAllByRole("textbox", {
      name: /^Rule \d+ source$/,
    });
    const destinations = screen.getAllByRole("textbox", {
      name: /^Rule \d+ destination$/,
    });
    await user.type(sources[1], "/old");
    await user.type(destinations[1], "mailto:ops@example.com");

    expect(destinations[1]).toHaveAttribute("aria-invalid", "true");
    expect(destinations[1]).toHaveAccessibleDescription(
      "Must be a path or an http(s) URL",
    );
    expect(destinations[0]).not.toHaveAttribute("aria-invalid");
    expect(screen.getByRole("button", { name: "Save routes" })).toBeDisabled();
    expect(
      screen.getByText("Fix the marked rows to save."),
    ).toBeInTheDocument();
    expect(onSave).not.toHaveBeenCalled();
  });

  it("does not shout at a freshly added empty row, but says why Save waits", async () => {
    const user = userEvent.setup();
    render(
      <HeadersEditor
        headers={[]}
        onSave={vi.fn(async () => ({ ok: true }))}
        busy={false}
      />,
    );

    await user.click(screen.getByRole("button", { name: /Add header/ }));
    expect(
      screen.getByRole("textbox", { name: /^Header \d+ name$/ }),
    ).not.toHaveAttribute("aria-invalid");
    expect(screen.getByRole("button", { name: "Save headers" })).toBeDisabled();
    expect(
      screen.getByText("Fill in or remove the empty row to save."),
    ).toBeInTheDocument();
  });
});

it("blocks malformed URL destinations without saving and preserves a corrected encoded URL", async () => {
  const user = userEvent.setup();
  const onSave = vi.fn(async () => ({ ok: true }));
  render(
    <RoutesEditor
      routes={[{ type: "rewrite", source: "/old", destination: "/index.html" }]}
      onSave={onSave}
      busy={false}
    />,
  );
  const destination = screen.getByRole("textbox", {
    name: /^Rule \d+ destination$/,
  });
  await user.clear(destination);
  await user.type(destination, "/render.yaml?source=%zz");
  expect(screen.getByRole("button", { name: "Save routes" })).toBeDisabled();
  expect(onSave).not.toHaveBeenCalled();
  const corrected = "/%72ender.yaml?source=rule#section";
  await user.clear(destination);
  await user.type(destination, corrected);
  await user.click(screen.getByRole("button", { name: "Save routes" }));
  expect(onSave).toHaveBeenCalledWith([
    { type: "rewrite", source: "/old", destination: corrected },
  ]);
});

// On a 390px screen the full-width rule tables split what was left after the
// fixed Path/Type and action columns, crushing Name/Value and Source/
// Destination to ~40-55px. Each table keeps a 40rem floor and scrolls inside
// its own container instead (the shared Table primitive stays unbounded).
describe("edge-rule tables keep readable fields on narrow screens", () => {
  it.each([
    [
      "RoutesEditor",
      <RoutesEditor
        key="routes"
        routes={[{ type: "redirect", source: "/old", destination: "/new" }]}
        onSave={vi.fn(async () => ({ ok: true }))}
        busy={false}
      />,
      /^Rule \d+ source$/,
    ],
    [
      "HeadersEditor",
      <HeadersEditor
        key="headers"
        headers={[{ path: "/*", name: "X-QA", value: "on" }]}
        onSave={vi.fn(async () => ({ ok: true }))}
        busy={false}
      />,
      /^Header \d+ name$/,
    ],
  ])("%s sets a minimum width inside a scrolling container", (_, ui, field) => {
    render(ui);
    const table = screen.getByRole("textbox", { name: field }).closest("table");
    expect(table).toHaveClass("min-w-[40rem]", "w-full");
    expect(table!.parentElement).toHaveAttribute(
      "data-slot",
      "table-container",
    );
    expect(table!.parentElement).toHaveClass("overflow-x-auto");
  });
});

// w21/043: the length and `:name` rules bex-api applies to a rule are marked in
// the row too, so Save is held with no request, and the byte budget is the
// server's (a Chinese character is three bytes).
describe("edge-rule length and placeholder rows (w21/043)", () => {
  async function addedRow() {
    const user = userEvent.setup();
    const onSave = vi.fn(async () => ({ ok: true }));
    render(<RoutesEditor routes={[]} onSave={onSave} busy={false} />);
    await user.click(screen.getByRole("button", { name: /Add rule/ }));
    return {
      user,
      onSave,
      source: screen.getByRole("textbox", { name: /^Rule \d+ source$/ }),
      destination: screen.getByRole("textbox", {
        name: /^Rule \d+ destination$/,
      }),
    };
  }

  it("marks a repeated :name in the source", async () => {
    const { user, onSave, source, destination } = await addedRow();
    await user.type(source, "/a/:x/:x");
    await user.type(destination, "/b/:x");
    expect(source).toHaveAttribute("aria-invalid", "true");
    expect(source).toHaveAccessibleDescription(
      "Each :name can appear only once in the source",
    );
    expect(screen.getByRole("button", { name: "Save routes" })).toBeDisabled();
    expect(onSave).not.toHaveBeenCalled();
  });

  it("marks a destination :name the source does not declare", async () => {
    const { user, source, destination } = await addedRow();
    await user.type(source, "/blog/:slug");
    await user.type(destination, "/posts/:slg");
    expect(destination).toHaveAttribute("aria-invalid", "true");
    expect(destination).toHaveAccessibleDescription(
      "Uses a :name the source does not declare",
    );
    expect(source).not.toHaveAttribute("aria-invalid");
    expect(screen.getByRole("button", { name: "Save routes" })).toBeDisabled();
  });

  it("marks a source over 2048 bytes though it is under 2048 characters", async () => {
    const { source, destination, user } = await addedRow();
    fireEvent.change(source, { target: { value: `/${"中".repeat(700)}` } });
    await user.type(destination, "/index.html");
    expect(source).toHaveAttribute("aria-invalid", "true");
    expect(source).toHaveAccessibleDescription("At most 2048 bytes");
    expect(screen.getByRole("button", { name: "Save routes" })).toBeDisabled();
  });

  it("saves rules at the budget and with declared placeholders", async () => {
    const { user, onSave, source, destination } = await addedRow();
    fireEvent.change(source, { target: { value: `/${"a".repeat(2047)}` } });
    await user.type(destination, "/index.html");
    expect(source).not.toHaveAttribute("aria-invalid");
    await user.click(screen.getByRole("button", { name: "Save routes" }));
    expect(onSave).toHaveBeenCalledTimes(1);
  });

  it("marks a headers path over 2048 bytes in the same words", async () => {
    const user = userEvent.setup();
    render(
      <HeadersEditor
        headers={[]}
        onSave={vi.fn(async () => ({ ok: true }))}
        busy={false}
      />,
    );
    await user.click(screen.getByRole("button", { name: /Add header/ }));
    const path = screen.getByRole("textbox", { name: /^Header \d+ path$/ });
    fireEvent.change(path, { target: { value: `/${"中".repeat(700)}` } });
    await user.type(
      screen.getByRole("textbox", { name: /^Header \d+ name$/ }),
      "X-Long",
    );
    await user.type(
      screen.getByRole("textbox", { name: /^Header \d+ value$/ }),
      "1",
    );
    expect(path).toHaveAttribute("aria-invalid", "true");
    expect(path).toHaveAccessibleDescription("At most 2048 bytes");
    expect(screen.getByRole("button", { name: "Save headers" })).toBeDisabled();
  });
});

// w3-routine/317: Render's form adds a rule as a 301 Redirect, lists Redirect
// before Rewrite, and refuses a destination ending in `*` under a source that
// does not.
describe("a new rule and its wildcard follow Render (w3-routine/317)", () => {
  function renderRules(routes: StaticRouteView[]) {
    const onSave = vi.fn(async () => ({ ok: true }));
    render(<RoutesEditor routes={routes} onSave={onSave} busy={false} />);
    return {
      user: userEvent.setup(),
      onSave,
      save: screen.getByRole("button", { name: "Save routes" }),
      field: (n: number, name: "source" | "destination") =>
        screen.getByRole("textbox", { name: `Rule ${n} ${name}` }),
    };
  }
  const WILDCARD_MESSAGE = "Ends in * but the source does not";
  const unpaired = {
    id: "rte-saved",
    type: "redirect",
    source: "/plain",
    destination: "/target/*",
  };

  it("saves a rule whose action was left alone as a redirect", async () => {
    const { user, onSave, save, field } = renderRules([]);
    await user.click(screen.getByRole("button", { name: "Add rule" }));
    await user.type(field(1, "source"), "/old/:id");
    await user.type(field(1, "destination"), "/new/:id");
    await user.click(save);
    expect(onSave).toHaveBeenCalledWith([
      { type: "redirect", source: "/old/:id", destination: "/new/:id" },
    ]);
  });

  it("lists Redirect, then Rewrite", async () => {
    const { user } = renderRules([]);
    await user.click(screen.getByRole("button", { name: "Add rule" }));
    await user.click(screen.getByRole("combobox", { name: "Rule 1 action" }));
    expect(
      screen.getAllByRole("option").map((option) => option.textContent),
    ).toEqual(["Redirect", "Rewrite"]);
  });

  it("marks an unpaired * in the destination and holds Save until the source has one", async () => {
    const { user, onSave, save, field } = renderRules([]);
    await user.click(screen.getByRole("button", { name: "Add rule" }));
    await user.type(field(1, "source"), "/plain");
    await user.type(field(1, "destination"), "/target/*");
    expect(field(1, "destination")).toHaveAttribute("aria-invalid", "true");
    expect(field(1, "destination")).toHaveAccessibleDescription(
      WILDCARD_MESSAGE,
    );
    expect(field(1, "source")).not.toHaveAttribute("aria-invalid");
    expect(save).toBeDisabled();

    await user.type(field(1, "source"), "/*");
    expect(field(1, "destination")).not.toHaveAttribute("aria-invalid");
    await user.click(save);
    expect(onSave).toHaveBeenCalledWith([
      { type: "redirect", source: "/plain/*", destination: "/target/*" },
    ]);
  });

  it("keeps a saved unpaired rule marked without holding the other rows' save", async () => {
    const { user, onSave, save, field } = renderRules([
      unpaired,
      { type: "redirect", source: "/a", destination: "/b" },
    ]);
    expect(field(1, "destination")).toHaveAccessibleDescription(
      WILDCARD_MESSAGE,
    );
    await user.type(field(2, "destination"), "2");
    expect(screen.queryByText("Fix the marked rows to save.")).toBeNull();
    await user.click(save);
    expect(onSave).toHaveBeenCalledWith([
      { type: "redirect", source: "/plain", destination: "/target/*" },
      { type: "redirect", source: "/a", destination: "/b2" },
    ]);

    // Another row's own error still holds it.
    await user.type(field(2, "destination"), "/*");
    expect(save).toBeDisabled();
  });

  it("holds Save once a saved unpaired rule is edited, and lets it be removed", async () => {
    const { user, onSave, save, field } = renderRules([unpaired]);
    await user.type(field(1, "source"), "er");
    expect(save).toBeDisabled();
    expect(
      screen.getByText("Fix the marked rows to save."),
    ).toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: "Remove rule 1" }));
    await user.click(save);
    expect(onSave).toHaveBeenCalledWith([]);
  });
});

// w21/050: a repo-backed static site's publish directory is resolved from its
// Root Directory, so a `..` that leaves the checkout can never publish. The row
// marks it before Save instead of a deploy that fails with the platform's
// internal "rootDir/publishPath ... escapes" text.
describe("publish directory row (w21/050)", () => {
  const service = (over: Partial<ServiceView>) =>
    ({
      id: "srv-1",
      type: "static_site",
      publishPath: "dist",
      rootDir: "examples/hello-node",
      repo: "https://github.com/bex-co/bex",
      ...over,
    }) as ServiceView;

  async function editTo(
    user: ReturnType<typeof userEvent.setup>,
    value: string,
  ) {
    await user.click(
      screen.getByRole("button", { name: "Edit publish directory" }),
    );
    const input = screen.getByRole("textbox", { name: "Publish Directory" });
    await user.clear(input);
    await user.type(input, value);
    return input;
  }

  it("marks a path that leaves the repository and holds Save", async () => {
    const user = userEvent.setup();
    render(
      <PublishDirectoryRow
        serviceId="srv-1"
        service={service({})}
        refetch={vi.fn(async () => [])}
      />,
    );
    const input = await editTo(user, "../../../x");
    expect(input).toHaveAttribute("aria-invalid", "true");
    expect(input).toHaveAccessibleDescription(/leaves the repository/);
    expect(screen.getByRole("button", { name: "Save changes" })).toBeDisabled();
    expect(setPublishPath).not.toHaveBeenCalled();
  });

  it("still saves a directory inside the repository", async () => {
    const user = userEvent.setup();
    render(
      <PublishDirectoryRow
        serviceId="srv-1"
        service={service({})}
        refetch={vi.fn(async () => [])}
      />,
    );
    const input = await editTo(user, "build/out");
    expect(input).not.toHaveAttribute("aria-invalid", "true");
    await user.click(screen.getByRole("button", { name: "Save changes" }));
    expect(setPublishPath).toHaveBeenCalledWith("build/out");
  });

  it("reads Render's label and help, its examples as inline code, and lands #static-site", () => {
    render(
      <PublishDirectoryRow
        serviceId="srv-1"
        service={service({})}
        refetch={vi.fn(async () => [])}
      />,
    );
    const row = document.getElementById("static-site")!;
    expect(row).toHaveTextContent("Publish Directory");
    expect(row).toHaveTextContent(
      "The relative path of the directory containing built assets to publish. Examples: ./build, dist and frontend/build.",
    );
    expect(
      Array.from(row.querySelectorAll("code"), (code) => code.textContent),
    ).toEqual(expect.arrayContaining(["./build", "dist", "frontend/build"]));
  });

  it("does not judge an image-backed site's path against a checkout", async () => {
    const user = userEvent.setup();
    render(
      <PublishDirectoryRow
        serviceId="srv-1"
        service={service({ repo: null, rootDir: null })}
        refetch={vi.fn(async () => [])}
      />,
    );
    const input = await editTo(user, "../../../x");
    expect(input).not.toHaveAttribute("aria-invalid", "true");
  });
});

// w3-routine/222: headerErrors() validates header values too (w4/402), so
// HeadersEditor must wire the Value column through RuleInput rather than a bare
// Input — otherwise Save headers is disabled with "Fix the marked rows to
// save." while nothing in the row is marked or explained.
describe("HeadersEditor value validation (w3-routine/222)", () => {
  async function addedHeaderRow() {
    const user = userEvent.setup();
    const onSave = vi.fn(async (rows: StaticHeaderView[]) => ({
      ok: true,
      saved: rows,
    }));
    render(<HeadersEditor headers={[]} onSave={onSave} busy={false} />);
    await user.click(screen.getByRole("button", { name: /Add header/ }));
    return {
      user,
      onSave,
      name: screen.getByRole("textbox", { name: "Header 1 name" }),
      value: screen.getByRole("textbox", { name: "Header 1 value" }),
    };
  }

  it("marks Set-Cookie with a Domain attribute on Header 1 value and holds Save", async () => {
    const { user, onSave, name, value } = await addedHeaderRow();
    await user.type(name, "Set-Cookie");
    await user.type(value, "a=1; Domain=onbex.co");

    expect(value).toHaveAttribute("aria-invalid", "true");
    expect(value).toHaveAttribute("aria-describedby", "header-0-value-error");
    expect(value).toHaveAccessibleDescription(
      "Set-Cookie can't set a Domain on shared hosting",
    );
    expect(screen.getByRole("alert")).toHaveTextContent(
      "Set-Cookie can't set a Domain on shared hosting",
    );
    expect(name).not.toHaveAttribute("aria-invalid");
    expect(screen.getByRole("button", { name: "Save headers" })).toBeDisabled();
    expect(
      screen.getByText("Fix the marked rows to save."),
    ).toBeInTheDocument();
    expect(onSave).not.toHaveBeenCalled();
  });

  it.each([
    ["DEL character", "hello-\u007f"],
    ["control character", "a\x07b"],
  ])(
    "marks a header value with a %s on Header 1 value",
    async (_, badValue) => {
      const { user, onSave, name, value } = await addedHeaderRow();
      await user.type(name, "X-Custom");
      fireEvent.change(value, { target: { value: badValue } });

      expect(value).toHaveAttribute("aria-invalid", "true");
      expect(value).toHaveAttribute("aria-describedby", "header-0-value-error");
      expect(value).toHaveAccessibleDescription(
        "Contains a character a header value can't hold",
      );
      expect(screen.getByRole("alert")).toHaveTextContent(
        "Contains a character a header value can't hold",
      );
      expect(
        screen.getByRole("button", { name: "Save headers" }),
      ).toBeDisabled();
      expect(
        screen.getByText("Fix the marked rows to save."),
      ).toBeInTheDocument();
      expect(onSave).not.toHaveBeenCalled();
    },
  );

  it("marks a header value over 4096 UTF-8 bytes on Header 1 value", async () => {
    const { user, onSave, name, value } = await addedHeaderRow();
    await user.type(name, "X-Custom");
    fireEvent.change(value, { target: { value: "x".repeat(4097) } });

    expect(value).toHaveAttribute("aria-invalid", "true");
    expect(value).toHaveAttribute("aria-describedby", "header-0-value-error");
    expect(value).toHaveAccessibleDescription("At most 4096 bytes");
    expect(screen.getByRole("alert")).toHaveTextContent("At most 4096 bytes");
    expect(screen.getByRole("button", { name: "Save headers" })).toBeDisabled();
    expect(onSave).not.toHaveBeenCalled();
  });

  it("marks both Name and Value simultaneously when Name is blank and Value is invalid", async () => {
    const { name, value } = await addedHeaderRow();
    fireEvent.change(value, { target: { value: "hello-\u007f" } });

    expect(name).toHaveAttribute("aria-invalid", "true");
    expect(name).toHaveAttribute("aria-describedby", "header-0-name-error");
    expect(name).toHaveAccessibleDescription("Required");
    expect(value).toHaveAttribute("aria-invalid", "true");
    expect(value).toHaveAttribute("aria-describedby", "header-0-value-error");
    expect(value).toHaveAccessibleDescription(
      "Contains a character a header value can't hold",
    );
    expect(screen.getAllByRole("alert")).toHaveLength(2);
    expect(screen.getByRole("button", { name: "Save headers" })).toBeDisabled();
  });

  it("keeps valid Set-Cookie and untrimmed values valid and saves without trimming", async () => {
    const { user, onSave, name, value } = await addedHeaderRow();
    await user.type(name, "Set-Cookie");
    await user.type(value, "a=1; Path=/");

    expect(value).not.toHaveAttribute("aria-invalid");
    expect(value).not.toHaveAttribute("aria-describedby");
    expect(screen.queryByRole("alert")).toBeNull();
    expect(screen.getByRole("button", { name: "Save headers" })).toBeEnabled();

    await user.clear(name);
    await user.type(name, "X-QA-Overlap");
    await user.clear(value);
    await user.type(value, " on ");

    expect(value).not.toHaveAttribute("aria-invalid");
    expect(value).not.toHaveAttribute("aria-describedby");
    expect(screen.queryByRole("alert")).toBeNull();
    await user.click(screen.getByRole("button", { name: "Save headers" }));
    expect(onSave).toHaveBeenCalledWith([
      { path: "/*", name: "X-QA-Overlap", value: " on " },
    ]);
  });

  it("renders the three localized value errors in non-English locales (zh)", async () => {
    await act(() => i18n.changeLanguage("zh"));
    try {
      const user = userEvent.setup();
      render(
        <HeadersEditor
          headers={[{ path: "/*", name: "Set-Cookie", value: "a=1; Path=/" }]}
          onSave={vi.fn(async () => ({ ok: true }))}
          busy={false}
        />,
      );
      const name = screen.getByRole("textbox", { name: "响应头 1 名称" });
      const value = screen.getByRole("textbox", { name: "响应头 1 值" });

      fireEvent.change(value, { target: { value: "a=1; Domain=onbex.co" } });
      expect(value).toHaveAttribute("aria-invalid", "true");
      expect(screen.getByRole("alert")).toHaveTextContent(
        "Set-Cookie 在共享托管上不能设置 Domain",
      );

      await user.clear(name);
      await user.type(name, "X-Custom");
      fireEvent.change(value, { target: { value: "hello-\u007f" } });
      expect(screen.getByRole("alert")).toHaveTextContent(
        "包含标头值不允许的字符",
      );

      fireEvent.change(value, { target: { value: "x".repeat(4097) } });
      expect(screen.getByRole("alert")).toHaveTextContent("最多 4096 字节");
    } finally {
      await act(() => i18n.changeLanguage("en"));
    }
  });
});

// w33/m1112: Render column order (Source | Destination | Action), priority
// reordering, stable row keys, unsaved-changes guard, 100-rule cap, and
// external rewrite private-host validation.
describe("RoutesEditor Render column order and priority reordering (w33/m1112)", () => {
  const initialRoutes: StaticRouteView[] = [
    {
      id: "rte-catchall",
      priority: 0,
      type: "rewrite",
      source: "/*",
      destination: "/index.html",
    },
    {
      id: "rte-docs",
      priority: 1,
      type: "redirect",
      source: "/docs/*",
      destination: "/guide/:splat",
    },
    {
      id: "rte-api",
      priority: 2,
      type: "rewrite",
      source: "/api/*",
      destination: "https://api.example.com/v1",
    },
  ];

  it("renders columns in Render's Source | Destination | Action order", () => {
    render(
      <RoutesEditor
        routes={initialRoutes}
        onSave={vi.fn(async () => ({ ok: true }))}
        busy={false}
      />,
    );

    const headers = screen
      .getAllByRole("columnheader")
      .map((th) => th.textContent?.trim() ?? "");
    // The last is for screen readers alone (w3-routine/322).
    expect(headers).toEqual([
      "Source",
      "Destination",
      "Action",
      "Move or remove",
    ]);

    const rows = screen.getAllByRole("row");
    const firstDataRowCells = within(rows[1]!).getAllByRole("cell");
    expect(
      within(firstDataRowCells[0]!).getByRole("textbox", {
        name: "Rule 1 source",
      }),
    ).toBeInTheDocument();
    expect(
      within(firstDataRowCells[1]!).getByRole("textbox", {
        name: "Rule 1 destination",
      }),
    ).toBeInTheDocument();
    expect(
      within(firstDataRowCells[2]!).getByRole("combobox", {
        name: "Rule 1 action",
      }),
    ).toBeInTheDocument();
  });

  it("reorders rules with Move up / Move down, enforces list-end bounds, and saves exact priority order", async () => {
    const user = userEvent.setup();
    const onSave = vi.fn(async (rows: StaticRouteView[]) => ({
      ok: true,
      saved: rows,
    }));
    render(
      <RoutesEditor routes={initialRoutes} onSave={onSave} busy={false} />,
    );

    expect(
      screen.getByRole("button", { name: "Move rule 1 up" }),
    ).toBeDisabled();
    expect(
      screen.getByRole("button", { name: "Move rule 1 down" }),
    ).toBeEnabled();
    expect(
      screen.getByRole("button", { name: "Move rule 2 up" }),
    ).toBeEnabled();
    expect(
      screen.getByRole("button", { name: "Move rule 2 down" }),
    ).toBeEnabled();
    expect(
      screen.getByRole("button", { name: "Move rule 3 up" }),
    ).toBeEnabled();
    expect(
      screen.getByRole("button", { name: "Move rule 3 down" }),
    ).toBeDisabled();

    // Move /api/* above /docs/*, then above /* using click + keyboard Enter.
    await user.click(screen.getByRole("button", { name: "Move rule 3 up" }));
    const moveRow2Up = screen.getByRole("button", { name: "Move rule 2 up" });
    moveRow2Up.focus();
    await user.keyboard("{Enter}");

    expect(
      screen
        .getAllByRole("textbox", { name: /^Rule \d+ source$/ })
        .map((el) => (el as HTMLInputElement).value),
    ).toEqual(["/api/*", "/*", "/docs/*"]);
    expect(screen.getByRole("button", { name: "Save routes" })).toBeEnabled();
    expect(screen.getByRole("button", { name: "Cancel" })).toBeInTheDocument();

    // Move /api/* back down twice: returns to clean state automatically.
    await user.click(screen.getByRole("button", { name: "Move rule 1 down" }));
    await user.click(screen.getByRole("button", { name: "Move rule 2 down" }));
    expect(screen.getByRole("button", { name: "Save routes" })).toBeDisabled();
    expect(screen.queryByRole("button", { name: "Cancel" })).toBeNull();

    // Move /docs/* above /* and save: onSave receives clean priority-ordered rows.
    await user.click(screen.getByRole("button", { name: "Move rule 2 up" }));
    await user.click(screen.getByRole("button", { name: "Save routes" }));
    expect(onSave).toHaveBeenCalledWith([
      { type: "redirect", source: "/docs/*", destination: "/guide/:splat" },
      { type: "rewrite", source: "/*", destination: "/index.html" },
      {
        type: "rewrite",
        source: "/api/*",
        destination: "https://api.example.com/v1",
      },
    ]);
  });

  it("goes on to a moved rule's other arrow at each end of the list (w3-routine/361)", async () => {
    const user = userEvent.setup();
    render(
      <>
        <FocusKeeper />
        <RoutesEditor
          routes={initialRoutes.slice(0, 2)}
          onSave={vi.fn(async () => ({ ok: true }))}
          busy={false}
        />
      </>,
    );
    const button = (name: string) => screen.getByRole("button", { name });

    await press(user, button("Move rule 2 up"));
    await waitFor(() => expect(button("Move rule 1 down")).toHaveFocus());
    await press(user, button("Move rule 1 down"));
    await waitFor(() => expect(button("Move rule 2 up")).toHaveFocus());
  });

  it("holds Move up and Move down disabled for read-only callers even on multi-row lists", async () => {
    vi.mocked(useCapabilities).mockReturnValue(
      mockCapabilities({ role: "CONTRIBUTOR", canCreate: false }),
    );
    const user = userEvent.setup();
    render(
      <RoutesEditor
        routes={initialRoutes}
        onSave={vi.fn(async () => ({ ok: true }))}
        busy={false}
      />,
    );

    const moveRow2Up = screen.getByRole("button", { name: "Move rule 2 up" });
    const moveRow2Down = screen.getByRole("button", {
      name: "Move rule 2 down",
    });
    expect(moveRow2Up).toBeDisabled();
    expect(moveRow2Down).toBeDisabled();
    await user.click(moveRow2Up);
    expect(screen.getByRole("textbox", { name: "Rule 1 source" })).toHaveValue(
      "/*",
    );
  });
});

describe("stable row keys preserve DOM identity and validation state (w33/m1112)", () => {
  it("preserves DOM node identity and error state when deleting a middle row or reordering in RoutesEditor", async () => {
    const user = userEvent.setup();
    render(
      <RoutesEditor
        routes={[
          {
            id: "rte-1",
            priority: 0,
            type: "redirect",
            source: "/first",
            destination: "/a",
          },
          {
            id: "rte-2",
            priority: 1,
            type: "redirect",
            source: "/middle",
            destination: "/b",
          },
          {
            id: "rte-3",
            priority: 2,
            type: "rewrite",
            source: "/third",
            destination: "http://127.0.0.1/internal",
          },
        ]}
        onSave={vi.fn(async () => ({ ok: true }))}
        busy={false}
      />,
    );

    const row3SourceBefore = screen.getByRole("textbox", {
      name: "Rule 3 source",
    });
    const row3DestBefore = screen.getByRole("textbox", {
      name: "Rule 3 destination",
    });
    expect(row3DestBefore).toHaveAttribute("aria-invalid", "true");

    // Delete middle row: row 3 becomes row 2 without remounting its inputs.
    await user.click(screen.getByRole("button", { name: "Remove rule 2" }));
    expect(screen.getByRole("textbox", { name: "Rule 2 source" })).toBe(
      row3SourceBefore,
    );
    expect(screen.getByRole("textbox", { name: "Rule 2 destination" })).toBe(
      row3DestBefore,
    );
    expect(row3DestBefore).toHaveAttribute("aria-invalid", "true");

    // Move the surviving row 2 up to row 1: the exact same DOM input moves up.
    await user.click(screen.getByRole("button", { name: "Move rule 2 up" }));
    expect(screen.getByRole("textbox", { name: "Rule 1 source" })).toBe(
      row3SourceBefore,
    );
    expect(screen.getByRole("textbox", { name: "Rule 1 destination" })).toBe(
      row3DestBefore,
    );
  });

  it("preserves DOM node identity when deleting a middle row in HeadersEditor and distinguishes duplicate new rows", async () => {
    const user = userEvent.setup();
    render(
      <HeadersEditor
        headers={[
          { id: "hdr-1", path: "/a", name: "X-One", value: "1" },
          { id: "hdr-2", path: "/b", name: "X-Two", value: "2" },
          { id: "hdr-3", path: "/c", name: "Content-Length", value: "3" },
        ]}
        onSave={vi.fn(async () => ({ ok: true }))}
        busy={false}
      />,
    );

    const row3NameBefore = screen.getByRole("textbox", {
      name: "Header 3 name",
    });
    expect(row3NameBefore).toHaveAttribute("aria-invalid", "true");

    await user.click(screen.getByRole("button", { name: "Remove header 2" }));
    expect(screen.getByRole("textbox", { name: "Header 2 name" })).toBe(
      row3NameBefore,
    );
    expect(row3NameBefore).toHaveAttribute("aria-invalid", "true");

    // Two newly added rows with identical content still hold distinct client keys.
    await user.click(screen.getByRole("button", { name: "Add header" }));
    await user.click(screen.getByRole("button", { name: "Add header" }));
    const name3 = screen.getByRole("textbox", { name: "Header 3 name" });
    const name4 = screen.getByRole("textbox", { name: "Header 4 name" });
    await user.type(name3, "X-Dup");
    await user.type(name4, "X-Dup");
    await user.click(screen.getByRole("button", { name: "Remove header 3" }));
    expect(screen.getByRole("textbox", { name: "Header 3 name" })).toBe(name4);
  });
});

describe("useUnsavedChangesWarning integration (w33/m1112)", () => {
  function createRegistry() {
    const registered = new Map<string, UnsavedField>();
    const register = vi.fn((id: string, field: UnsavedField) => {
      registered.set(id, field);
    });
    const unregister = vi.fn((id: string) => {
      registered.delete(id);
    });
    return { registered, registry: { register, unregister } };
  }

  it("registers RoutesEditor while dirty and clears on Cancel or Save", async () => {
    const user = userEvent.setup();
    const { registered, registry } = createRegistry();
    const initial: StaticRouteView[] = [
      { type: "rewrite", source: "/*", destination: "/index.html" },
    ];
    const updated: StaticRouteView[] = [
      { type: "rewrite", source: "/app/*", destination: "/index.html" },
    ];
    const onSave = vi.fn(async () => ({ ok: true, saved: updated }));

    const { rerender } = render(
      <UnsavedChangesContext.Provider value={registry}>
        <RoutesEditor routes={initial} onSave={onSave} busy={false} />
      </UnsavedChangesContext.Provider>,
    );
    expect(registered.size).toBe(0);

    const source = screen.getByRole("textbox", { name: "Rule 1 source" });
    await user.clear(source);
    await user.type(source, "/app/*");
    expect(registered.size).toBe(1);
    const entry = [...registered.values()][0]!;
    expect(entry.label).toBe("Redirects & rewrites");
    expect(entry.target()).toBe(source);

    // Cancel clears the dirty warning immediately.
    await user.click(screen.getByRole("button", { name: "Cancel" }));
    expect(registered.size).toBe(0);

    // Editing again and saving clears the warning once accepted props land.
    await user.clear(screen.getByRole("textbox", { name: "Rule 1 source" }));
    await user.type(
      screen.getByRole("textbox", { name: "Rule 1 source" }),
      "/app/*",
    );
    expect(registered.size).toBe(1);
    await user.click(screen.getByRole("button", { name: "Save routes" }));
    rerender(
      <UnsavedChangesContext.Provider value={registry}>
        <RoutesEditor routes={updated} onSave={onSave} busy={false} />
      </UnsavedChangesContext.Provider>,
    );
    expect(registered.size).toBe(0);
  });

  it("registers HeadersEditor while dirty, clears on Cancel/Save, and never registers for read-only roles", async () => {
    const user = userEvent.setup();
    const { registered, registry } = createRegistry();
    const initial: StaticHeaderView[] = [
      { path: "/*", name: "X-Frame-Options", value: "DENY" },
    ];
    const updated: StaticHeaderView[] = [
      { path: "/*", name: "X-Frame-Options", value: "SAMEORIGIN" },
    ];
    const onSave = vi.fn(async () => ({ ok: true, saved: updated }));

    const { rerender } = render(
      <UnsavedChangesContext.Provider value={registry}>
        <HeadersEditor headers={initial} onSave={onSave} busy={false} />
      </UnsavedChangesContext.Provider>,
    );
    expect(registered.size).toBe(0);

    const val = screen.getByRole("textbox", { name: "Header 1 value" });
    await user.clear(val);
    await user.type(val, "SAMEORIGIN");
    expect(registered.size).toBe(1);
    expect([...registered.values()][0]!.label).toBe("Response headers");

    await user.click(screen.getByRole("button", { name: "Save headers" }));
    rerender(
      <UnsavedChangesContext.Provider value={registry}>
        <HeadersEditor headers={updated} onSave={onSave} busy={false} />
      </UnsavedChangesContext.Provider>,
    );
    expect(registered.size).toBe(0);

    // Read-only role never registers an unsaved warning.
    vi.mocked(useCapabilities).mockReturnValue(
      mockCapabilities({ role: "VIEWER", canCreate: false, canOperate: false }),
    );
    rerender(
      <UnsavedChangesContext.Provider value={registry}>
        <HeadersEditor headers={initial} onSave={onSave} busy={false} />
      </UnsavedChangesContext.Provider>,
    );
    expect(registered.size).toBe(0);
  });
});

describe("100-rule cap and external rewrite private-host feedback (w33/m1112)", () => {
  const makeRoutes = (n: number): StaticRouteView[] =>
    Array.from({ length: n }, (_, i) => ({
      id: `rte-${i}`,
      priority: i,
      type: "redirect",
      source: `/p-${i}`,
      destination: `/t-${i}`,
    }));

  const makeHeaders = (n: number): StaticHeaderView[] =>
    Array.from({ length: n }, (_, i) => ({
      id: `hdr-${i}`,
      path: `/p-${i}`,
      name: "X-Test",
      value: String(i),
    }));

  it("disables Add rule at 100 routes, surfaces limit copy, and blocks Save above 100", async () => {
    const user = userEvent.setup();
    const onSave = vi.fn(async () => ({ ok: true }));

    const { unmount } = render(
      <RoutesEditor routes={makeRoutes(99)} onSave={onSave} busy={false} />,
    );
    const addBtn = screen.getByRole("button", { name: "Add rule" });
    expect(addBtn).toBeEnabled();
    await user.click(addBtn);
    expect(addBtn).toBeDisabled();
    expect(
      screen.getByText("Maximum of 100 rules reached."),
    ).toBeInTheDocument();
    unmount();

    // Over-cap (>100) surfaces a destructive alert and holds Save until trimmed back to 100.
    render(
      <RoutesEditor routes={makeRoutes(101)} onSave={onSave} busy={false} />,
    );
    expect(screen.getByRole("alert")).toHaveTextContent(
      "At most 100 rules are allowed. Remove extra rules to save.",
    );
    expect(screen.getByRole("button", { name: "Add rule" })).toBeDisabled();
    const firstSource = screen.getByRole("textbox", { name: "Rule 1 source" });
    fireEvent.change(firstSource, { target: { value: "/edited" } });
    expect(screen.getByRole("button", { name: "Save routes" })).toBeDisabled();
    expect(onSave).not.toHaveBeenCalled();

    // Removing one rule brings the draft to 100 and re-enables Save.
    await user.click(screen.getByRole("button", { name: "Remove rule 101" }));
    expect(
      screen.queryByText(
        "At most 100 rules are allowed. Remove extra rules to save.",
      ),
    ).toBeNull();
    expect(screen.getByRole("button", { name: "Save routes" })).toBeEnabled();
  }, 60_000);

  it("disables Add header at 100 headers, surfaces limit copy, and blocks Save above 100", async () => {
    const user = userEvent.setup();
    const onSave = vi.fn(async () => ({ ok: true }));

    const { unmount } = render(
      <HeadersEditor headers={makeHeaders(99)} onSave={onSave} busy={false} />,
    );
    const addBtn = screen.getByRole("button", { name: "Add header" });
    expect(addBtn).toBeEnabled();
    await user.click(addBtn);
    expect(addBtn).toBeDisabled();
    expect(
      screen.getByText("Maximum of 100 headers reached."),
    ).toBeInTheDocument();
    unmount();

    render(
      <HeadersEditor headers={makeHeaders(101)} onSave={onSave} busy={false} />,
    );
    expect(screen.getByRole("alert")).toHaveTextContent(
      "At most 100 headers are allowed. Remove extra headers to save.",
    );
    const firstValue = screen.getByRole("textbox", { name: "Header 1 value" });
    fireEvent.change(firstValue, { target: { value: "edited" } });
    expect(screen.getByRole("button", { name: "Save headers" })).toBeDisabled();
    expect(onSave).not.toHaveBeenCalled();

    await user.click(screen.getByRole("button", { name: "Remove header 101" }));
    expect(screen.getByRole("button", { name: "Save headers" })).toBeEnabled();
  });

  it("immediately marks a private-host destination invalid when switching a rule from Redirect to Rewrite", async () => {
    const user = userEvent.setup();
    const onSave = vi.fn(async () => ({ ok: true }));
    render(
      <RoutesEditor
        routes={[
          {
            type: "redirect",
            source: "/cb",
            destination: "http://localhost:3000/callback",
          },
        ]}
        onSave={onSave}
        busy={false}
      />,
    );

    const dest = screen.getByRole("textbox", { name: "Rule 1 destination" });
    expect(dest).not.toHaveAttribute("aria-invalid");

    // Switch Action from Redirect to Rewrite -> immediately flags localhost.
    await user.click(screen.getByRole("combobox", { name: "Rule 1 action" }));
    await user.click(screen.getByRole("option", { name: "Rewrite" }));

    expect(dest).toHaveAttribute("aria-invalid", "true");
    expect(dest).toHaveAccessibleDescription(
      "Must be a publicly accessible host, not a private, loopback, link-local, or internal address",
    );
    expect(screen.getByRole("button", { name: "Save routes" })).toBeDisabled();
    expect(onSave).not.toHaveBeenCalled();

    // Switching back to Redirect clears the error.
    await user.click(screen.getByRole("combobox", { name: "Rule 1 action" }));
    await user.click(screen.getByRole("option", { name: "Redirect" }));
    expect(dest).not.toHaveAttribute("aria-invalid");
  });
});
