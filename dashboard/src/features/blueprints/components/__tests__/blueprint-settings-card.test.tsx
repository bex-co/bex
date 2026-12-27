import { describe, it, expect, vi, beforeEach } from "vitest";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { BlueprintNameExistsDocument } from "@/graphql/definitions";
import type { BlueprintView } from "@/features/blueprints/types";
import { BlueprintSettingsCard } from "../blueprint-settings-card";

const runNameCheck = vi.fn();
const lazy = vi.fn();
vi.mock("@apollo/client/react", () => ({
  useLazyQuery: (...args: unknown[]) => lazy(...args),
}));

const invalidate = vi.fn();
vi.mock("@tanstack/react-router", () => ({
  useRouter: () => ({ invalidate }),
}));

const update = vi.fn(async () => ({ ok: true as const }));
vi.mock("@/features/blueprints/hooks/use-update-blueprint", () => ({
  useUpdateBlueprint: () => ({ update, busy: false }),
}));

vi.mock("@/features/services/hooks/use-repo-branches", () => ({
  useRepoBranches: () => ({ branches: ["main"], loading: false }),
}));

vi.mock("@/features/capabilities/hooks/use-capability-gate", () => ({
  useCapabilityGate: () => ({ denied: false, reason: null }),
}));

const sourceAdminOnly = vi.fn(() => false);
vi.mock("@/features/blueprints/hooks/use-blueprint-source-admin-only", () => ({
  useBlueprintSourceAdminOnly: () => sourceAdminOnly(),
}));

const blueprint: BlueprintView = {
  id: "exs-abc123",
  name: "hello-go",
  ownerId: "tea-ws1",
  resourceSuffix: "",
  repo: "https://github.com/example/hello-go",
  branch: "main",
  path: "render.yaml",
  autoSync: true,
  manifest: "",
  status: "in_sync",
  lastSync: null,
  resources: [],
  createdAt: null,
  updatedAt: null,
};

beforeEach(() => {
  sourceAdminOnly.mockReset();
  sourceAdminOnly.mockReturnValue(false);
  update.mockReset();
  update.mockResolvedValue({ ok: true });
  invalidate.mockReset();
  runNameCheck.mockReset();
  lazy.mockReset();
  lazy.mockReturnValue([runNameCheck, { loading: false }]);
});

describe("BlueprintSettingsCard live Blueprint Name check (w3/140)", () => {
  it('shows "Name already in use" and holds Save as a taken name is typed, without saving', async () => {
    runNameCheck.mockImplementation(
      async ({ variables }: { variables: { name: string } }) => ({
        data: {
          blueprintNameExists: variables.name.toLowerCase() === "taken-bp",
        },
      }),
    );

    const user = userEvent.setup();
    render(<BlueprintSettingsCard blueprint={blueprint} />);

    expect(lazy).toHaveBeenCalledWith(BlueprintNameExistsDocument, {
      fetchPolicy: "no-cache",
      notifyOnNetworkStatusChange: true,
    });

    await user.click(
      screen.getByRole("button", { name: "Edit Blueprint Name" }),
    );
    const input = screen.getByRole("textbox", { name: "Blueprint Name" });
    const save = () => screen.getByRole("button", { name: "Save changes" });

    await user.clear(input);
    await user.type(input, "taken-bp");

    // Save stays disabled while checking and once confirmed taken.
    expect(save()).toBeDisabled();
    expect(await screen.findByRole("alert")).toHaveTextContent(
      /^Name already in use$/,
    );
    expect(save()).toBeDisabled();
    expect(runNameCheck).toHaveBeenCalledWith({
      variables: {
        name: "taken-bp",
        ownerId: "tea-ws1",
        blueprintId: "exs-abc123",
      },
    });
    // No save mutation was attempted.
    expect(update).not.toHaveBeenCalled();

    // Typing a free name clears the alert and enables Save.
    await user.type(input, "-free");
    await waitFor(() => {
      expect(screen.queryByRole("alert")).not.toBeInTheDocument();
      expect(save()).toBeEnabled();
    });

    // Changing only the case of its own name stays valid without a network check.
    const callsBefore = runNameCheck.mock.calls.length;
    await user.clear(input);
    await user.type(input, "HELLO-GO");
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
    expect(save()).toBeEnabled();
    expect(runNameCheck).toHaveBeenCalledTimes(callsBefore);
  });
});

// Which pushes apply to a Blueprint that manages a resource in a protected
// environment is an Admin's: a non-Admin sees the rows that choose them
// read-only with Render's reason, and keeps its name and turning Auto Sync off.
describe("BlueprintSettingsCard for a Blueprint that manages a protected resource", () => {
  const editButton = (field: string) =>
    screen.queryByRole("button", { name: `Edit ${field}` });

  it("holds Branch and Blueprint Path for a non-Admin, with the reason", () => {
    sourceAdminOnly.mockReturnValue(true);
    render(<BlueprintSettingsCard blueprint={blueprint} />);
    expect(editButton("Branch")).not.toBeInTheDocument();
    expect(editButton("Blueprint Path")).not.toBeInTheDocument();
    expect(
      screen.getAllByText("This action is limited to admins."),
    ).toHaveLength(2);
    // Auto Sync is on, so the only change left is turning it off.
    expect(editButton("Auto Sync")).toBeInTheDocument();
    expect(editButton("Blueprint Name")).toBeInTheDocument();
  });

  it("holds Auto Sync while it is off", () => {
    sourceAdminOnly.mockReturnValue(true);
    render(
      <BlueprintSettingsCard
        blueprint={{ ...blueprint, autoSync: false, status: "paused" }}
      />,
    );
    expect(editButton("Auto Sync")).not.toBeInTheDocument();
    expect(
      screen.getAllByText("This action is limited to admins."),
    ).toHaveLength(3);
    expect(editButton("Blueprint Name")).toBeInTheDocument();
  });

  it("leaves every row to an Admin", () => {
    render(
      <BlueprintSettingsCard blueprint={{ ...blueprint, autoSync: false }} />,
    );
    for (const field of [
      "Blueprint Name",
      "Auto Sync",
      "Branch",
      "Blueprint Path",
    ]) {
      expect(editButton(field)).toBeInTheDocument();
    }
    expect(
      screen.queryByText("This action is limited to admins."),
    ).not.toBeInTheDocument();
  });
});
