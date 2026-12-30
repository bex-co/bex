import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { KeyValuePersistenceModeSection } from "@/features/keyvalue/components/key-value-persistence-mode-section";
import { press } from "@/test/press";

const save = vi.fn();
let hookState = {
  mode: "journal-snapshot",
  loading: false,
  saving: false,
  save,
};

vi.mock("@/features/keyvalue/hooks/use-set-key-value-persistence-mode", () => ({
  useSetKeyValuePersistenceMode: () => hookState,
}));

beforeEach(() => {
  save.mockReset();
  save.mockResolvedValue(true);
  hookState = {
    mode: "journal-snapshot",
    loading: false,
    saving: false,
    save,
  };
});

describe("KeyValuePersistenceModeSection", () => {
  // w4/m726: an in-memory Free store has no disk, so persistence reads Off,
  // the editor is locked, and the hint says why; bex-api refuses any other
  // mode on it.
  it("locks an in-memory Free store's persistence at Off and says why", () => {
    hookState.mode = "off";
    render(
      <KeyValuePersistenceModeSection id="red-abc" name="cache" inMemory />,
    );
    expect(
      screen.queryByRole("button", { name: "Edit persistence mode" }),
    ).toBeNull();
    expect(
      screen.getByRole("combobox", { name: "Persistence mode" }),
    ).toHaveTextContent("Off");
    expect(
      screen.getByText(
        "Free instances aren't backed by a persistent disk, so persistence is Off.",
      ),
    ).toBeInTheDocument();
  });

  it("keeps failed writes open and refuses a confirmation after the saved mode changes", async () => {
    hookState.mode = "off";
    save.mockResolvedValue(false);
    const user = userEvent.setup({ pointerEventsCheck: 0 });
    const { rerender } = render(
      <KeyValuePersistenceModeSection id="red-abc" name="cache" />,
    );
    await user.click(
      screen.getByRole("button", { name: "Edit persistence mode" }),
    );
    await user.click(
      screen.getByRole("combobox", { name: "Persistence mode" }),
    );
    await user.click(screen.getByRole("option", { name: "Snapshot only" }));
    await user.click(screen.getByRole("button", { name: "Save changes" }));
    const dialog = screen.getByRole("alertdialog");
    await user.type(
      within(dialog).getByRole("textbox"),
      "sudo clear key value cache",
    );
    await user.click(
      within(dialog).getByRole("button", {
        name: "Delete data and change mode",
      }),
    );
    expect(screen.getByRole("alertdialog")).toBeInTheDocument();
    expect(save).toHaveBeenCalledExactlyOnceWith("snapshot");
    hookState.mode = "journal-snapshot";
    rerender(<KeyValuePersistenceModeSection id="red-abc" name="cache" />);
    expect(screen.queryByRole("alertdialog")).toBeNull();
    expect(save).toHaveBeenCalledTimes(1);
  });

  // w4/m226: a confirmation voided by a mode change must not reopen by itself
  // if the mode later returns to the one it was opened against.
  it("does not reopen a voided confirmation when the mode returns", async () => {
    hookState.mode = "off";
    const user = userEvent.setup({ pointerEventsCheck: 0 });
    const { rerender } = render(
      <KeyValuePersistenceModeSection id="red-abc" name="cache" />,
    );
    await user.click(
      screen.getByRole("button", { name: "Edit persistence mode" }),
    );
    await user.click(
      screen.getByRole("combobox", { name: "Persistence mode" }),
    );
    await user.click(screen.getByRole("option", { name: "Snapshot only" }));
    await user.click(screen.getByRole("button", { name: "Save changes" }));
    expect(screen.getByRole("alertdialog")).toBeInTheDocument();
    hookState.mode = "journal-snapshot";
    rerender(<KeyValuePersistenceModeSection id="red-abc" name="cache" />);
    expect(screen.queryByRole("alertdialog")).toBeNull();
    hookState.mode = "off";
    rerender(<KeyValuePersistenceModeSection id="red-abc" name="cache" />);
    expect(screen.queryByRole("alertdialog")).toBeNull();
    expect(save).not.toHaveBeenCalled();
  });

  it("is read-only until the pencil, then fires the mutation with the new mode", async () => {
    const user = userEvent.setup({ pointerEventsCheck: 0 });
    render(
      <KeyValuePersistenceModeSection id="red-abc" name="sessions-cache" />,
    );

    const select = screen.getByRole("combobox", { name: "Persistence mode" });
    expect(select).toBeDisabled();
    expect(screen.queryByRole("button", { name: "Save changes" })).toBeNull();

    await user.click(
      screen.getByRole("button", { name: "Edit persistence mode" }),
    );
    expect(screen.getByRole("button", { name: "Save changes" })).toBeDisabled();

    await user.click(
      screen.getByRole("combobox", { name: "Persistence mode" }),
    );
    await user.click(screen.getByRole("option", { name: "Snapshot only" }));
    await user.click(screen.getByRole("button", { name: "Save changes" }));

    expect(save).toHaveBeenCalledWith("snapshot");
  });
});

async function selectMode(
  user: ReturnType<typeof userEvent.setup>,
  label: string,
) {
  await user.click(
    screen.getByRole("button", { name: "Edit persistence mode" }),
  );
  await user.click(screen.getByRole("combobox", { name: "Persistence mode" }));
  await user.click(screen.getByRole("option", { name: label }));
  await user.click(screen.getByRole("button", { name: "Save changes" }));
}

it.each([
  ["journal-snapshot", "Off", "off"],
  ["snapshot", "Off", "off"],
  ["off", "Journal + Snapshot", "journal-snapshot"],
  ["off", "Snapshot only", "snapshot"],
])("requires the displayed phrase for %s → %s", async (mode, label, target) => {
  hookState.mode = mode;
  const user = userEvent.setup({ pointerEventsCheck: 0 });
  render(<KeyValuePersistenceModeSection id="red-abc" name="sessions-cache" />);
  await selectMode(user, label);
  const dialog = screen.getByRole("alertdialog");
  const confirm = within(dialog).getByRole("button", {
    name: "Delete data and change mode",
  });
  expect(confirm).toBeDisabled();
  expect(save).not.toHaveBeenCalled();
  const input = within(dialog).getByRole("textbox");
  await user.type(input, "sudo clear key value another-store");
  expect(confirm).toBeDisabled();
  await user.clear(input);
  await user.type(input, "sudo clear key value sessions-cache");
  await user.click(confirm);
  expect(save).toHaveBeenCalledExactlyOnceWith(target);
  expect(screen.queryByRole("alertdialog")).toBeNull();
});

it("cancels destructive changes without saving and reopens unarmed", async () => {
  const user = userEvent.setup({ pointerEventsCheck: 0 });
  render(<KeyValuePersistenceModeSection id="red-abc" name="sessions-cache" />);
  await selectMode(user, "Off");
  const dialog = screen.getByRole("alertdialog");
  await user.type(
    within(dialog).getByRole("textbox"),
    "sudo clear key value sessions-cache",
  );
  await user.click(within(dialog).getByRole("button", { name: "Cancel" }));
  expect(save).not.toHaveBeenCalled();
  expect(screen.queryByRole("alertdialog")).toBeNull();
  await user.click(screen.getByRole("button", { name: "Save changes" }));
  expect(
    screen.getByRole("button", { name: "Delete data and change mode" }),
  ).toBeDisabled();
});

it("keeps a rejected destructive save open for retry", async () => {
  save.mockResolvedValueOnce(false).mockResolvedValueOnce(true);
  const user = userEvent.setup({ pointerEventsCheck: 0 });
  render(<KeyValuePersistenceModeSection id="red-abc" name="sessions-cache" />);
  await selectMode(user, "Off");
  await user.type(
    within(screen.getByRole("alertdialog")).getByRole("textbox"),
    "sudo clear key value sessions-cache",
  );
  await user.click(
    screen.getByRole("button", { name: "Delete data and change mode" }),
  );
  expect(screen.getByRole("alertdialog")).toBeInTheDocument();
  await user.click(
    screen.getByRole("button", { name: "Delete data and change mode" }),
  );
  expect(save).toHaveBeenCalledTimes(2);
  expect(screen.queryByRole("alertdialog")).toBeNull();
});

// The save asks in a dialog of the card's own, which then draws the row anew.
it("puts the keyboard back on Save when the dialog is cancelled, and on Edit once it saved (w3-routine/331)", async () => {
  const user = userEvent.setup({ pointerEventsCheck: 0 });
  const section = () => (
    <KeyValuePersistenceModeSection id="red-abc" name="cache" />
  );
  const { rerender } = render(section());
  save.mockImplementation(async (next: string) => {
    hookState.mode = next;
    rerender(section());
    return true;
  });
  await selectMode(user, "Off");
  await user.keyboard("{Escape}");
  const saveButton = screen.getByRole("button", { name: "Save changes" });
  await waitFor(() => expect(saveButton).toHaveFocus());

  await press(user, saveButton);
  await user.keyboard("sudo clear key value cache{Enter}");
  expect(save).toHaveBeenCalledExactlyOnceWith("off");
  await waitFor(() =>
    expect(
      screen.getByRole("button", { name: "Edit persistence mode" }),
    ).toHaveFocus(),
  );
});
