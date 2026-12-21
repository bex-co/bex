import { beforeEach, describe, expect, it, vi } from "vitest";
import type { ComponentProps } from "react";
import { fireEvent, render, screen, within } from "@testing-library/react";
import {
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
} from "@tanstack/react-router";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { mockCapabilities } from "@/test/mocks/capabilities";

// Typing in one row of a long Environment Variables draft re-renders that row
// alone (w36/m1150): the rows are memoized and their handlers keep one
// identity, so the 99 rows a keystroke leaves alone are not drawn again.

let envKeys: Array<{ id: string; key: string }> = [];

vi.mock("sonner", () => ({
  toast: { success: vi.fn(), error: vi.fn(), warning: vi.fn() },
}));
vi.mock("@/features/services/hooks/use-env-vars", () => ({
  useEnvVarKeys: () => ({
    keys: envKeys,
    loading: false,
    error: undefined,
    refetch: vi.fn(),
  }),
  useRevealEnvVar: () => async (key: string) => `${key}-value`,
}));
vi.mock("@/features/services/hooks/use-secret-files", () => ({
  useSecretFileNames: () => ({
    names: [],
    loading: false,
    error: undefined,
    refetch: vi.fn(),
  }),
  useRevealSecretFile: () => async () => "file-value",
}));
vi.mock("@/features/services/hooks/use-environment-draft-save", () => ({
  useEnvironmentDraftSave: () => ({ save: vi.fn(), saving: false }),
}));

// Each row draws one value field, labelled with its key: counting the field's
// renders by label counts the row's.
const valueRenders = vi.hoisted(() => new Map<string, number>());
vi.mock("@/common/components/ui/auto-textarea", async (importOriginal) => {
  const real =
    await importOriginal<
      typeof import("@/common/components/ui/auto-textarea")
    >();
  return {
    ...real,
    AutoTextarea: (props: ComponentProps<typeof real.AutoTextarea>) => {
      const label = String(props["aria-label"]);
      valueRenders.set(label, (valueRenders.get(label) ?? 0) + 1);
      return <real.AutoTextarea {...props} />;
    },
  };
});

import { ServiceEnvironmentEditor } from "../service-environment-editor";

function renderEditor() {
  const root = createRootRoute();
  const route = createRoute({
    getParentRoute: () => root,
    path: "/",
    component: () => <ServiceEnvironmentEditor serviceId="web" />,
  });
  const router = createRouter({
    routeTree: root.addChildren([route]),
    history: createMemoryHistory({ initialEntries: ["/"] }),
    context: { client: {} as never, session: null },
  });
  return render(<RouterProvider router={router} />);
}

const KEYS = Array.from(
  { length: 100 },
  (_, i) => `KEY_${String(i).padStart(3, "0")}`,
);

beforeEach(() => {
  vi.mocked(useCapabilities).mockReturnValue(mockCapabilities());
  envKeys = KEYS.map((key) => ({ id: key, key }));
  valueRenders.clear();
});

describe("a 100-row Environment Variables draft", () => {
  it("re-renders only the row a keystroke changes", async () => {
    renderEditor();
    const card = await screen.findByRole("region", {
      name: "Environment Variables",
    });
    fireEvent.click(within(card).getByRole("button", { name: "Edit" }));
    const keys = within(card).getAllByRole("textbox", { name: "Key" });
    expect(keys).toHaveLength(100);

    valueRenders.clear();
    fireEvent.change(keys[42], { target: { value: "KEY_042_RENAMED" } });

    expect(
      within(card).getByRole("textbox", { name: "Value for KEY_042_RENAMED" }),
    ).toBeInTheDocument();
    expect(valueRenders.get("Value for KEY_042_RENAMED")).toBeGreaterThan(0);
    const others = KEYS.filter((key) => key !== "KEY_042").filter((key) =>
      valueRenders.has(`Value for ${key}`),
    );
    expect(others).toEqual([]);
  });

  it("re-renders no row when a value is loaded into another", async () => {
    renderEditor();
    const card = await screen.findByRole("region", {
      name: "Environment Variables",
    });
    fireEvent.click(within(card).getByRole("button", { name: "Edit" }));
    valueRenders.clear();

    fireEvent.click(
      within(card).getByRole("button", { name: "Reveal KEY_007" }),
    );
    expect(
      await within(card).findByDisplayValue("KEY_007-value"),
    ).toBeInTheDocument();
    expect(
      [...valueRenders.keys()].filter((label) => label !== "Value for KEY_007"),
    ).toEqual([]);
  });
});
