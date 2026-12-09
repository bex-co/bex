import { beforeEach, describe, expect, it, vi } from "vitest";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { CombinedGraphQLErrors } from "@apollo/client/errors";
import { ObservabilityViewActions } from "../observability-view-actions";
import type { SavedSearch } from "@/features/projects/hooks/use-saved-searches";
import { SavedSearchType } from "@/graphql/definitions";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { mockCapabilities } from "@/test/mocks/capabilities";

// A view's header buttons (w3/m507): Edit view, Duplicate and the trash
// button, on every view, the defaults too. Duplicate opens the copy; Delete
// confirms with Render's plain "Delete view" dialog, no typed phrase (w2/093),
// and lands, replacing the history entry, on the sidebar's neighbouring view,
// or the overview; neither toasts its success (w2/098). A failed delete says
// why inside the confirmation, in Render's words when the server gave none
// (w2/086). A member who may not edit sees them disabled.

const toasts = vi.hoisted(() => ({ success: vi.fn(), error: vi.fn() }));
vi.mock("sonner", () => ({ toast: toasts }));

const mutations = {
  create: vi.fn(),
  update: vi.fn(),
  duplicate: vi.fn(),
  remove: vi.fn(),
  busy: null,
};
vi.mock("@/features/projects/hooks/use-saved-search-mutations", () => ({
  useSavedSearchMutations: () => mutations,
}));
const opened: unknown[] = [];
const openedWith: unknown[] = [];
vi.mock("../../hooks/use-open-view", () => ({
  useOpenView: () => async (view: unknown, options?: unknown) => {
    opened.push(view ?? null);
    openedWith.push(options ?? {});
  },
}));
// Edit view has its own test; here its Done hands back the view as saved.
vi.mock("../edit-view-dialog", () => ({
  EditViewDialog: ({
    target,
    onSaved,
  }: {
    target: { view: SavedSearch } | null;
    onSaved?: (view: SavedSearch) => void;
  }) =>
    target ? (
      <div role="dialog">
        editing {target.view.name}
        <button
          type="button"
          onClick={() => onSaved?.({ ...target.view, name: "Errors" })}
        >
          Done
        </button>
      </div>
    ) : null,
}));

const view = (
  id: string,
  name: string,
  type: SavedSearchType,
): SavedSearch => ({
  __typename: "SavedSearch",
  id,
  name,
  type,
  filters: { filters: [], version: 1 },
});
const APP = view(
  "svs-app",
  "Application Logs",
  SavedSearchType.ApplicationLogs,
);

function renderActions() {
  const onLeaving = vi.fn();
  const onSaved = vi.fn();
  render(
    <ObservabilityViewActions
      projectId="prj-1"
      view={APP}
      onLeaving={onLeaving}
      onSaved={onSaved}
    />,
  );
  return { onLeaving, onSaved };
}

beforeEach(() => {
  opened.length = 0;
  openedWith.length = 0;
  toasts.success.mockReset();
  toasts.error.mockReset();
  mutations.duplicate.mockReset();
  mutations.remove.mockReset();
  vi.mocked(useCapabilities).mockReturnValue(mockCapabilities());
});

describe("ObservabilityViewActions", () => {
  it("opens Edit view on the view, and hands the page the view its Done saved (w2/102)", async () => {
    const user = userEvent.setup();
    const { onSaved } = renderActions();
    await user.click(screen.getByRole("button", { name: "Edit view" }));
    const dialog = screen.getByRole("dialog");
    expect(dialog).toHaveTextContent("editing Application Logs");
    await user.click(within(dialog).getByRole("button", { name: "Done" }));
    expect(onSaved).toHaveBeenCalledExactlyOnceWith({ ...APP, name: "Errors" });
  });

  it("duplicates the view and opens the copy, with no toast", async () => {
    const user = userEvent.setup();
    const copy = view(
      "svs-copy",
      "Application Logs copy",
      SavedSearchType.ApplicationLogs,
    );
    mutations.duplicate.mockResolvedValue(copy);
    renderActions();
    await user.click(screen.getByRole("button", { name: "Duplicate" }));
    expect(mutations.duplicate).toHaveBeenCalledWith("svs-app");
    await waitFor(() => expect(opened).toEqual([copy]));
    expect(toasts.success).not.toHaveBeenCalled();
    expect(toasts.error).not.toHaveBeenCalled();
  });

  it.each([
    [
      "in Render's words when bex-api gave no reason",
      new Error("Failed to fetch"),
      "Couldn't duplicate this view. Try again?",
    ],
    [
      "with bex-api's reason when it gave one",
      new CombinedGraphQLErrors({
        errors: [
          {
            message:
              "conflict: a project keeps at most 100 views; delete one first",
          },
        ],
      }),
      "A project keeps at most 100 views; delete one first",
    ],
  ])("toasts a failed Duplicate %s", async (_, failure, said) => {
    const user = userEvent.setup();
    mutations.duplicate.mockRejectedValue(failure);
    renderActions();
    await user.click(screen.getByRole("button", { name: "Duplicate" }));
    await waitFor(() => expect(toasts.error).toHaveBeenCalledWith(said));
    expect(opened).toEqual([]);
  });

  it("deletes the view behind Render's plain confirmation, then opens the sidebar's neighbouring view with no toast", async () => {
    const user = userEvent.setup();
    const requests = view(
      "svs-req",
      "Request Logs",
      SavedSearchType.RequestLogs,
    );
    mutations.remove.mockImplementation(
      async (_id: string, onDeleted?: () => void) => {
        onDeleted?.();
        return requests;
      },
    );
    const { onLeaving } = renderActions();

    await user.click(screen.getByRole("button", { name: "Delete view" }));
    // Render's dialog: "Delete view", its one sentence naming the view, and
    // a plain Delete beside Cancel, with no phrase to type.
    const confirm = screen.getByRole("alertdialog", { name: "Delete view" });
    expect(confirm).toHaveAccessibleDescription(
      "“Application Logs” will be removed for everyone on the project. This can’t be undone.",
    );
    expect(within(confirm).queryByRole("textbox")).not.toBeInTheDocument();
    const go = within(confirm).getByRole("button", { name: "Delete" });
    expect(go).toBeEnabled();
    await user.click(go);

    expect(mutations.remove.mock.calls[0][0]).toBe("svs-app");
    // The page steps aside once bex-api has deleted the view, then takes
    // the next view's state back.
    expect(onLeaving.mock.calls[0]).toEqual(["svs-app"]);
    // The view the sidebar listed beside it opens in place of the deleted
    // view's history entry, as Render's page does.
    await waitFor(() => expect(opened).toEqual([requests]));
    expect(openedWith).toEqual([{ replace: true }]);
    await waitFor(() => expect(onLeaving).toHaveBeenLastCalledWith(null));
    expect(toasts.success).not.toHaveBeenCalled();
  });

  it("lands on the project's overview when no view is left", async () => {
    const user = userEvent.setup();
    mutations.remove.mockResolvedValue(null);
    renderActions();
    await user.click(screen.getByRole("button", { name: "Delete view" }));
    const confirm = screen.getByRole("alertdialog");
    await user.click(within(confirm).getByRole("button", { name: "Delete" }));
    await waitFor(() => expect(opened).toEqual([null]));
    expect(openedWith).toEqual([{ replace: true }]);
  });

  it.each([
    [
      "in Render's words when bex-api gave no reason",
      new Error("Failed to fetch"),
      "Something went wrong deleting this view.",
    ],
    [
      "with bex-api's reason when it gave one",
      new CombinedGraphQLErrors({
        errors: [{ message: "conflict: the view is being edited" }],
      }),
      "The view is being edited",
    ],
  ])(
    "keeps the confirmation open when the delete fails, and says why %s",
    async (_, failure, said) => {
      const user = userEvent.setup();
      mutations.remove.mockRejectedValueOnce(failure);
      const { onLeaving } = renderActions();
      await user.click(screen.getByRole("button", { name: "Delete view" }));
      const confirm = screen.getByRole("alertdialog");
      await user.click(within(confirm).getByRole("button", { name: "Delete" }));

      expect(await within(confirm).findByRole("alert")).toHaveTextContent(said);
      expect(screen.getByRole("alertdialog")).toBeInTheDocument();
      expect(opened).toEqual([]);
      expect(onLeaving).not.toHaveBeenCalled();

      // Closing clears it: the next try starts clean.
      await user.click(within(confirm).getByRole("button", { name: "Cancel" }));
      await user.click(screen.getByRole("button", { name: "Delete view" }));
      expect(
        within(screen.getByRole("alertdialog")).queryByRole("alert"),
      ).not.toBeInTheDocument();
    },
  );

  it("disables every button with the role's reason for a member who may not edit", async () => {
    const user = userEvent.setup();
    vi.mocked(useCapabilities).mockReturnValue(
      mockCapabilities({ role: "VIEWER", canCreate: false }),
    );
    renderActions();
    for (const name of ["Edit view", "Duplicate", "Delete view"]) {
      expect(screen.getByRole("button", { name })).toBeDisabled();
    }
    // The reason is keyboard-reachable: each disabled button sits in a
    // focusable wrapper whose tooltip names it.
    await user.tab();
    expect(
      await screen.findAllByText(
        "Your role can’t make this change. Ask a workspace admin.",
      ),
    ).not.toHaveLength(0);
    await user.click(screen.getByRole("button", { name: "Duplicate" }));
    expect(mutations.duplicate).not.toHaveBeenCalled();
  });
});
