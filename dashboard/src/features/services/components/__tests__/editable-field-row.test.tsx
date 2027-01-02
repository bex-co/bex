import { useState } from "react";
import { describe, expect, it, vi } from "vitest";
import {
  act,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { EditableFieldRow } from "@/features/services/components/editable-field-row";
import { press } from "@/test/press";

/** Minimal always-successful save handler. */
function ok() {
  return vi.fn(async () => true);
}

describe("EditableFieldRow", () => {
  it("renders the value in a disabled input with a pencil, no Cancel/Save", () => {
    render(
      <EditableFieldRow
        label="Service Name"
        value="docs-site"
        editLabel="Edit service name"
        onSave={ok()}
      />,
    );

    const input = screen.getByRole("textbox", { name: "Service Name" });
    expect(input).toHaveValue("docs-site");
    expect(input).toBeDisabled();
    expect(
      screen.getByRole("button", { name: "Edit service name" }),
    ).toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: "Save changes" }),
    ).not.toBeInTheDocument();
  });

  it("pencil enables + focuses the same input and swaps in Cancel/Save (disabled until dirty)", async () => {
    const user = userEvent.setup();
    render(
      <EditableFieldRow
        label="Service Name"
        value="docs-site"
        editLabel="Edit service name"
        onSave={ok()}
      />,
    );

    await user.click(screen.getByRole("button", { name: "Edit service name" }));

    const input = screen.getByRole("textbox", { name: "Service Name" });
    expect(input).toBeEnabled();
    expect(input).toHaveFocus();
    expect(
      screen.queryByRole("button", { name: "Edit service name" }),
    ).not.toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Cancel" })).toBeInTheDocument();
    // Save is disabled until the draft differs from the current value.
    expect(screen.getByRole("button", { name: "Save changes" })).toBeDisabled();

    await user.type(input, "-v2");
    expect(screen.getByRole("button", { name: "Save changes" })).toBeEnabled();
  });

  it("saves the trimmed draft, then returns to the disabled state", async () => {
    const user = userEvent.setup();
    const onSave = ok();
    render(
      <EditableFieldRow
        label="Service Name"
        value="docs-site"
        editLabel="Edit service name"
        onSave={onSave}
      />,
    );

    await user.click(screen.getByRole("button", { name: "Edit service name" }));
    const input = screen.getByRole("textbox", { name: "Service Name" });
    await user.clear(input);
    await user.type(input, "  Customer API  ");
    await user.click(screen.getByRole("button", { name: "Save changes" }));

    expect(onSave).toHaveBeenCalledWith("Customer API");
    // Back to view mode.
    expect(
      screen.getByRole("button", { name: "Edit service name" }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("textbox", { name: "Service Name" }),
    ).toBeDisabled();
  });

  it("Cancel restores the original value and disabled state without saving", async () => {
    const user = userEvent.setup();
    const onSave = ok();
    render(
      <EditableFieldRow
        label="Service Name"
        value="docs-site"
        editLabel="Edit service name"
        onSave={onSave}
      />,
    );

    await user.click(screen.getByRole("button", { name: "Edit service name" }));
    const input = screen.getByRole("textbox", { name: "Service Name" });
    await user.clear(input);
    await user.type(input, "throwaway");
    await user.click(screen.getByRole("button", { name: "Cancel" }));

    expect(onSave).not.toHaveBeenCalled();
    const restored = screen.getByRole("textbox", { name: "Service Name" });
    expect(restored).toHaveValue("docs-site");
    expect(restored).toBeDisabled();
  });

  it("Escape cancels the edit like the Cancel button", async () => {
    const user = userEvent.setup();
    const onSave = ok();
    render(
      <EditableFieldRow
        label="Service Name"
        value="docs-site"
        editLabel="Edit service name"
        onSave={onSave}
      />,
    );

    await user.click(screen.getByRole("button", { name: "Edit service name" }));
    const input = screen.getByRole("textbox", { name: "Service Name" });
    await user.type(input, "-x");
    await user.keyboard("{Escape}");

    expect(onSave).not.toHaveBeenCalled();
    expect(screen.getByRole("textbox", { name: "Service Name" })).toHaveValue(
      "docs-site",
    );
    expect(
      screen.getByRole("button", { name: "Edit service name" }),
    ).toBeInTheDocument();
  });

  it("runs the confirm dialog before onSave and aborts when it is dismissed", async () => {
    const user = userEvent.setup();
    const onSave = ok();
    render(
      <EditableFieldRow
        label="Root Directory"
        value="backend"
        editLabel="Edit Root Directory"
        confirm={{
          title: (v) => `Change Root Directory to ${v}?`,
          body: "This triggers a rebuild.",
        }}
        onSave={onSave}
      />,
    );

    await user.click(
      screen.getByRole("button", { name: "Edit Root Directory" }),
    );
    const input = screen.getByRole("textbox", { name: "Root Directory" });
    await user.clear(input);
    await user.type(input, "web");
    await user.click(screen.getByRole("button", { name: "Save changes" }));

    // Save has NOT fired yet — the confirm dialog is up.
    expect(onSave).not.toHaveBeenCalled();
    const dialog = screen.getByRole("alertdialog");
    expect(
      within(dialog).getByText("Change Root Directory to web?"),
    ).toBeInTheDocument();

    // Dismissing the dialog aborts the save entirely.
    await user.click(within(dialog).getByRole("button", { name: "Cancel" }));
    expect(onSave).not.toHaveBeenCalled();

    // Re-open and confirm this time.
    await user.click(screen.getByRole("button", { name: "Save changes" }));
    await user.click(
      within(screen.getByRole("alertdialog")).getByRole("button", {
        name: "Save changes",
      }),
    );
    expect(onSave).toHaveBeenCalledWith("web");
  });

  // w4/219: the title quotes the whole new value, so a long (valid) command
  // must scroll inside a viewport-capped dialog instead of pushing Save and
  // Cancel off a mobile screen. jsdom can't measure layout; this pins the cap
  // on the confirmation path, and the live 390x667 check covers geometry.
  it("caps the confirmation to the viewport and scrolls it internally", async () => {
    const user = userEvent.setup();
    const longCommand = `exec httpd ${"-f -p 3000 ".repeat(80)}`.trim();
    render(
      <EditableFieldRow
        label="Docker Command"
        value="old"
        editLabel="Edit Docker Command"
        confirm={{
          title: (v) => `Change Docker Command to ${v}?`,
          body: "This redeploys.",
        }}
        onSave={ok()}
      />,
    );
    await user.click(
      screen.getByRole("button", { name: "Edit Docker Command" }),
    );
    const input = screen.getByRole("textbox", { name: "Docker Command" });
    await user.clear(input);
    await user.click(input);
    await user.paste(longCommand);
    await user.click(screen.getByRole("button", { name: "Save changes" }));

    const dialog = screen.getByRole("alertdialog");
    expect(dialog).toHaveClass("max-h-[85dvh]", "overflow-y-auto");
    // The full value is still shown, not truncated.
    expect(
      within(dialog).getByText(`Change Docker Command to ${longCommand}?`),
    ).toBeInTheDocument();
  });

  it("blocks save and shows the error while validation fails", async () => {
    const user = userEvent.setup();
    const onSave = ok();
    render(
      <EditableFieldRow
        label="Schedule"
        value="0 0 * * *"
        editLabel="Edit schedule"
        validate={(d) => (d.trim() === "" ? "Schedule is required." : null)}
        onSave={onSave}
      />,
    );

    await user.click(screen.getByRole("button", { name: "Edit schedule" }));
    const input = screen.getByRole("textbox", { name: "Schedule" });
    await user.clear(input);

    expect(screen.getByText("Schedule is required.")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Save changes" })).toBeDisabled();
    expect(onSave).not.toHaveBeenCalled();
  });

  it("stays non-editable with no pencil when `disabled`", () => {
    render(
      <EditableFieldRow
        label="Custom URL"
        value="https://status.example.com"
        editLabel="Edit custom URL"
        disabled
        onSave={ok()}
      />,
    );

    expect(screen.getByRole("textbox", { name: "Custom URL" })).toBeDisabled();
    expect(
      screen.queryByRole("button", { name: "Edit custom URL" }),
    ).not.toBeInTheDocument();
  });

  it("combobox variant: disabled combobox, then edit → free-text → save (w5/m54)", async () => {
    const user = userEvent.setup();
    const onSave = ok();
    render(
      <EditableFieldRow
        label="Branch"
        value="main"
        editLabel="Edit branch"
        comboboxOptions={[
          { value: "main", label: "main" },
          { value: "dev", label: "dev" },
        ]}
        onSave={onSave}
      />,
    );

    const combo = screen.getByRole("combobox", { name: "Branch" });
    expect(combo).toBeDisabled();
    expect(combo).toHaveValue("main");

    await user.click(screen.getByRole("button", { name: "Edit branch" }));
    // allowCustom: a typed value that isn't in the option list still saves.
    await user.clear(combo);
    await user.type(combo, "feature-x");
    await user.click(screen.getByRole("button", { name: "Save changes" }));

    expect(onSave).toHaveBeenCalledWith("feature-x");
  });

  it("select variant: disabled select, then edit → pick → save", async () => {
    const user = userEvent.setup();
    const onSave = ok();
    render(
      <EditableFieldRow
        label="Notifications"
        value="default"
        editLabel="Edit notifications"
        options={[
          { value: "default", label: "Use workspace default" },
          { value: "none", label: "No notifications" },
        ]}
        onSave={onSave}
      />,
    );

    const trigger = screen.getByRole("combobox", { name: "Notifications" });
    expect(trigger).toBeDisabled();
    expect(trigger).toHaveTextContent("Use workspace default");

    await user.click(
      screen.getByRole("button", { name: "Edit notifications" }),
    );
    await user.click(screen.getByRole("combobox", { name: "Notifications" }));
    await user.click(screen.getByRole("option", { name: "No notifications" }));
    await user.click(screen.getByRole("button", { name: "Save changes" }));

    expect(onSave).toHaveBeenCalledWith("none");
  });

  describe("select variant Escape (w4/250)", () => {
    const options = [
      { value: "default", label: "Use workspace default" },
      { value: "none", label: "No notifications" },
    ];

    function renderSelect(onSave = ok()) {
      return render(
        <EditableFieldRow
          label="Notifications"
          value="default"
          editLabel="Edit notifications"
          options={options}
          onSave={onSave}
        />,
      );
    }

    it("Escape on the closed trigger discards the picked draft without saving", async () => {
      const user = userEvent.setup();
      const onSave = ok();
      renderSelect(onSave);

      await user.click(
        screen.getByRole("button", { name: "Edit notifications" }),
      );
      await user.click(screen.getByRole("combobox", { name: "Notifications" }));
      await user.click(
        screen.getByRole("option", { name: "No notifications" }),
      );
      const trigger = screen.getByRole("combobox", { name: "Notifications" });
      expect(trigger).toHaveTextContent("No notifications");
      expect(trigger).toHaveFocus();

      await user.keyboard("{Escape}");

      expect(trigger).toHaveTextContent("Use workspace default");
      expect(trigger).toBeDisabled();
      expect(
        screen.getByRole("button", { name: "Edit notifications" }),
      ).toBeInTheDocument();
      expect(
        screen.queryByRole("button", { name: "Save changes" }),
      ).not.toBeInTheDocument();
      expect(onSave).not.toHaveBeenCalled();
    });

    it("first Escape closes an open popup and keeps editing; the next cancels", async () => {
      const user = userEvent.setup();
      const onSave = ok();
      renderSelect(onSave);

      await user.click(
        screen.getByRole("button", { name: "Edit notifications" }),
      );
      const trigger = screen.getByRole("combobox", { name: "Notifications" });
      await user.click(trigger);
      expect(screen.getByRole("listbox")).toBeInTheDocument();

      await user.keyboard("{Escape}");

      expect(screen.queryByRole("listbox")).not.toBeInTheDocument();
      expect(trigger).toBeEnabled();
      expect(
        screen.getByRole("button", { name: "Save changes" }),
      ).toBeInTheDocument();

      trigger.focus();
      await user.keyboard("{Escape}");

      expect(trigger).toBeDisabled();
      expect(
        screen.getByRole("button", { name: "Edit notifications" }),
      ).toBeInTheDocument();
      expect(onSave).not.toHaveBeenCalled();
    });

    it("Escape does not cancel while a save is in flight", async () => {
      const user = userEvent.setup();
      const { rerender } = renderSelect();

      await user.click(
        screen.getByRole("button", { name: "Edit notifications" }),
      );
      rerender(
        <EditableFieldRow
          label="Notifications"
          value="default"
          editLabel="Edit notifications"
          options={options}
          busy
          onSave={ok()}
        />,
      );
      fireEvent.keyDown(
        screen.getByRole("combobox", { name: "Notifications" }),
        { key: "Escape" },
      );

      expect(
        screen.getByRole("button", { name: "Save changes" }),
      ).toBeInTheDocument();
      expect(
        screen.queryByRole("button", { name: "Edit notifications" }),
      ).not.toBeInTheDocument();
    });
  });

  // Geometry itself is verified in a real browser (jsdom has no layout); this
  // pins the classes that let a long label wrap instead of pushing the pencil
  // and Cancel/Save off a 360–390px screen (w4/251).
  it("select variant lets a long label shrink and wrap, and drops actions below it while editing on mobile", async () => {
    const user = userEvent.setup();
    render(
      <EditableFieldRow
        label="Notifications"
        value="default"
        editLabel="Edit notifications"
        options={[
          {
            value: "default",
            label: "Use workspace default (Only failure notifications)",
          },
        ]}
        onSave={ok()}
      />,
    );

    const trigger = screen.getByRole("combobox", { name: "Notifications" });
    expect(trigger).toHaveClass(
      "min-w-0",
      "whitespace-normal",
      "data-[size=sm]:h-auto",
    );
    expect(trigger).not.toHaveClass("whitespace-nowrap");
    expect(trigger.parentElement).toHaveClass("flex-wrap", "sm:flex-nowrap");
    expect(trigger).not.toHaveClass("basis-full");

    await user.click(
      screen.getByRole("button", { name: "Edit notifications" }),
    );
    expect(trigger).toHaveClass("basis-full", "sm:basis-0");
  });

  describe("cancel returns keyboard focus to the pencil (w4/293)", () => {
    it("Escape on a text field focuses Edit, and Enter reopens the saved value", async () => {
      const user = userEvent.setup();
      const onSave = ok();
      render(
        <EditableFieldRow
          label="Health Check Path"
          value="/healthz"
          editLabel="Edit health check path"
          onSave={onSave}
        />,
      );

      screen.getByRole("button", { name: "Edit health check path" }).focus();
      await user.keyboard("{Enter}");
      const input = screen.getByRole("textbox", { name: "Health Check Path" });
      expect(input).toHaveFocus();
      await user.type(input, "/draft");
      await user.keyboard("{Escape}");

      expect(input).toHaveValue("/healthz");
      expect(input).toBeDisabled();
      const pencil = screen.getByRole("button", {
        name: "Edit health check path",
      });
      expect(pencil).toHaveFocus();

      await user.keyboard("{Enter}");
      expect(input).toBeEnabled();
      expect(input).toHaveValue("/healthz");
      expect(input).toHaveFocus();
      expect(onSave).not.toHaveBeenCalled();
    });

    it("keyboard activation of Cancel focuses Edit", async () => {
      const user = userEvent.setup();
      render(
        <EditableFieldRow
          label="Health Check Path"
          value="/healthz"
          editLabel="Edit health check path"
          onSave={ok()}
        />,
      );

      await user.click(
        screen.getByRole("button", { name: "Edit health check path" }),
      );
      await user.type(
        screen.getByRole("textbox", { name: "Health Check Path" }),
        "/draft",
      );
      await user.tab();
      expect(screen.getByRole("button", { name: "Cancel" })).toHaveFocus();
      await user.keyboard("{Enter}");

      expect(
        screen.getByRole("button", { name: "Edit health check path" }),
      ).toHaveFocus();
    });

    it("select: popup Escape keeps editing; explicit Cancel focuses Edit", async () => {
      const user = userEvent.setup();
      render(
        <EditableFieldRow
          label="Notifications"
          value="default"
          editLabel="Edit notifications"
          options={[
            { value: "default", label: "Use workspace default" },
            { value: "none", label: "No notifications" },
          ]}
          onSave={ok()}
        />,
      );

      await user.click(
        screen.getByRole("button", { name: "Edit notifications" }),
      );
      const trigger = screen.getByRole("combobox", { name: "Notifications" });
      await user.click(trigger);
      await user.keyboard("{Escape}");
      expect(trigger).toBeEnabled();
      expect(
        screen.queryByRole("button", { name: "Edit notifications" }),
      ).not.toBeInTheDocument();

      screen.getByRole("button", { name: "Cancel" }).focus();
      await user.keyboard("{Enter}");
      expect(trigger).toBeDisabled();
      expect(
        screen.getByRole("button", { name: "Edit notifications" }),
      ).toHaveFocus();
    });

    it("combobox: the first Escape closes the list, and the next cancels and focuses Edit", async () => {
      const user = userEvent.setup();
      const onSave = ok();
      render(
        <EditableFieldRow
          label="Branch"
          value="main"
          editLabel="Edit branch"
          comboboxOptions={[
            { value: "main", label: "main" },
            { value: "dev", label: "dev" },
          ]}
          onSave={onSave}
        />,
      );
      await user.click(screen.getByRole("button", { name: "Edit branch" }));
      const combo = screen.getByRole("combobox", { name: "Branch" });
      await user.clear(combo);
      await user.type(combo, "de");
      expect(combo).toHaveAttribute("aria-expanded", "true");

      await user.keyboard("{Escape}");
      expect(combo).toHaveAttribute("aria-expanded", "false");
      expect(combo).toHaveValue("de");
      expect(combo).toHaveFocus();

      await user.keyboard("{Escape}");
      expect(combo).toBeDisabled();
      expect(combo).toHaveValue("main");
      expect(screen.getByRole("button", { name: "Edit branch" })).toHaveFocus();
      expect(onSave).not.toHaveBeenCalled();
    });

    it("combobox with nothing to list: one Escape cancels", async () => {
      const user = userEvent.setup();
      render(
        <EditableFieldRow
          label="Branch"
          value="main"
          editLabel="Edit branch"
          comboboxOptions={[]}
          onSave={ok()}
        />,
      );
      await user.click(screen.getByRole("button", { name: "Edit branch" }));
      const combo = screen.getByRole("combobox", { name: "Branch" });
      await user.type(combo, "2{Escape}");
      expect(combo).toBeDisabled();
      expect(combo).toHaveValue("main");
    });

    it("combobox: explicit Cancel focuses Edit", async () => {
      const user = userEvent.setup();
      render(
        <EditableFieldRow
          label="Branch"
          value="main"
          editLabel="Edit branch"
          comboboxOptions={[{ value: "main", label: "main" }]}
          onSave={ok()}
        />,
      );

      await user.click(screen.getByRole("button", { name: "Edit branch" }));
      expect(screen.getByRole("combobox", { name: "Branch" })).toHaveFocus();
      await user.click(screen.getByRole("button", { name: "Cancel" }));

      expect(screen.getByRole("combobox", { name: "Branch" })).toHaveValue(
        "main",
      );
      expect(screen.getByRole("button", { name: "Edit branch" })).toHaveFocus();
    });

    it("never moves focus on mount, away from where the person put it while the save ran, or into a row that became disabled", async () => {
      const user = userEvent.setup();
      let finishSave: (saved: boolean) => void = () => undefined;
      const props = {
        label: "Health Check Path",
        value: "/healthz",
        editLabel: "Edit health check path",
        onSave: vi.fn(
          () => new Promise<boolean>((resolve) => (finishSave = resolve)),
        ),
      };
      const { rerender } = render(
        <>
          <button type="button">Elsewhere</button>
          <EditableFieldRow {...props} />
        </>,
      );
      expect(
        screen.getByRole("button", { name: "Edit health check path" }),
      ).not.toHaveFocus();

      // The person goes elsewhere while the save runs, and stays there.
      await user.click(
        screen.getByRole("button", { name: "Edit health check path" }),
      );
      await user.type(
        screen.getByRole("textbox", { name: "Health Check Path" }),
        "/v2",
      );
      await user.click(screen.getByRole("button", { name: "Save changes" }));
      expect(props.onSave).toHaveBeenCalledWith("/healthz/v2");
      const elsewhere = screen.getByRole("button", { name: "Elsewhere" });
      act(() => elsewhere.focus());
      await act(async () => finishSave(true));
      expect(
        screen.getByRole("button", { name: "Edit health check path" }),
      ).toBeEnabled();
      expect(elsewhere).toHaveFocus();

      // Cancel on a row that lost edit rights renders no pencil, so nothing
      // is focused, and re-enabling it later does not steal focus.
      await user.click(
        screen.getByRole("button", { name: "Edit health check path" }),
      );
      rerender(
        <>
          <button type="button">Elsewhere</button>
          <EditableFieldRow {...props} disabled />
        </>,
      );
      await user.click(screen.getByRole("button", { name: "Cancel" }));
      expect(
        screen.queryByRole("button", { name: "Edit health check path" }),
      ).not.toBeInTheDocument();
      screen.getByRole("button", { name: "Elsewhere" }).focus();
      rerender(
        <>
          <button type="button">Elsewhere</button>
          <EditableFieldRow {...props} />
        </>,
      );
      expect(screen.getByRole("button", { name: "Elsewhere" })).toHaveFocus();
    });
  });

  // The control and Save turn off while the save runs, then Save leaves with
  // the edit, and the next Tab would start at the top of the page.
  describe("a save returns the keyboard to the row (w3-routine/331)", () => {
    const button = (name: string) => screen.getByRole("button", { name });
    const options = () => [
      { value: "default", label: "Use workspace default" },
      { value: "none", label: "No notifications" },
    ];

    /** A settings row over a server that answers when the test says so. */
    function SavedRow({
      onAnswer,
      ...props
    }: {
      onAnswer: (answer: (saved: boolean) => void) => void;
    } & Partial<Parameters<typeof EditableFieldRow>[0]>) {
      const [busy, setBusy] = useState(false);
      return (
        <EditableFieldRow
          label="Health Check Path"
          value="/healthz"
          editLabel="Edit"
          {...props}
          busy={busy}
          onSave={() => {
            setBusy(true);
            return new Promise<boolean>((resolve) =>
              onAnswer((saved) => {
                setBusy(false);
                resolve(saved);
              }),
            );
          }}
        />
      );
    }

    function renderRow(
      props: Partial<Parameters<typeof EditableFieldRow>[0]> = {},
    ) {
      let answer: (saved: boolean) => void = () => undefined;
      render(<SavedRow {...props} onAnswer={(next) => (answer = next)} />);
      return {
        user: userEvent.setup(),
        answer: (saved: boolean) => act(async () => answer(saved)),
      };
    }

    it("a finished one to Edit, from Save or from Enter in the field", async () => {
      const { user, answer } = renderRow();
      await press(user, button("Edit"));
      await user.keyboard("/v2");
      await press(user, button("Save changes"));
      await answer(true);
      expect(button("Edit")).toHaveFocus();

      await user.keyboard("{Enter}/v3{Enter}");
      await answer(true);
      expect(button("Edit")).toHaveFocus();
    });

    it("a refused one to the field, which keeps the draft", async () => {
      const { user, answer } = renderRow();
      await press(user, button("Edit"));
      await user.keyboard("/v2");
      await press(user, button("Save changes"));
      expect(document.body).toHaveFocus();
      await answer(false);
      const field = screen.getByRole("textbox", { name: "Health Check Path" });
      expect(field).toHaveFocus();
      expect(field).toHaveValue("/v2");
    });

    it.each([
      ["answered while the dialog is on screen", false],
      ["answered once it is gone", true],
    ])("a confirmed one to Edit, %s", async (_when, late) => {
      const { user, answer } = renderRow({
        confirm: { title: () => "Redeploy?", body: "It restarts." },
      });
      await press(user, button("Edit"));
      await user.keyboard("/v2");
      await press(user, button("Save changes"));
      const dialog = await screen.findByRole("alertdialog");
      await press(
        user,
        within(dialog).getByRole("button", { name: "Save changes" }),
      );
      const gone = () =>
        waitFor(() => expect(screen.queryByRole("alertdialog")).toBeNull());
      if (late) await gone();
      await answer(true);
      await gone();
      await waitFor(() => expect(button("Edit")).toHaveFocus());
    });

    it("a select's to Edit, and the dialog its choice opens to the select", async () => {
      const { user, answer } = renderRow({
        value: "default",
        options: options(),
        confirmDraft: {
          opens: (_from, to) => to === "none",
          title: "Turn off?",
          body: "Nothing is sent.",
          confirmLabel: "Turn off",
        },
      });
      const select = screen.getByRole("combobox", {
        name: "Health Check Path",
      });
      await press(user, button("Edit"));
      expect(select).toHaveFocus();
      await user.click(select);
      await user.click(
        await screen.findByRole("option", { name: "No notifications" }),
      );
      const dialog = await screen.findByRole("alertdialog");
      await press(
        user,
        within(dialog).getByRole("button", { name: "Turn off" }),
      );
      await waitFor(() => expect(select).toHaveFocus());

      await press(user, button("Save changes"));
      await answer(true);
      expect(button("Edit")).toHaveFocus();
    });

    it("a refresh leaves the focus on Cancel when the caller builds its options anew", async () => {
      const row = () => (
        <EditableFieldRow
          label="Notifications"
          value="default"
          editLabel="Edit"
          options={options()}
          onSave={ok()}
        />
      );
      const { rerender } = render(row());
      await press(userEvent.setup(), button("Edit"));
      act(() => button("Cancel").focus());
      rerender(row());
      expect(button("Cancel")).toHaveFocus();
    });
  });

  // w4/323: a prefixed text input being edited wraps onto its own line on a
  // narrow screen (the width guarantee itself is a real-browser measurement:
  // 26px → 316px input at 390px). Behavior must not change with it: the
  // prefix is display-only, the save carries the root-relative draft, and
  // Escape restores the read state and the pencil's focus.
  describe("a command of several lines (w3-routine/304)", () => {
    async function editCommand(onSave = ok()) {
      const user = userEvent.setup();
      render(
        <EditableFieldRow
          label="Start Command"
          value={"cd app\nnpm start"}
          editLabel="Edit start command"
          command
          confirm={{ title: (value) => `Change to ${value}?`, body: "Body" }}
          onSave={onSave}
        />,
      );
      await user.click(
        screen.getByRole("button", { name: "Edit start command" }),
      );
      const field = screen.getByRole("textbox", { name: "Start Command" });
      return { user, field, onSave };
    }

    it("saves on Enter, adding a line only for Shift+Enter", async () => {
      const { user, field, onSave } = await editCommand();
      await user.type(field, "{Shift>}{Enter}{/Shift}echo done");
      expect(field).toHaveValue("cd app\nnpm start\necho done");
      await user.keyboard("{Enter}");
      const dialog = screen.getByRole("alertdialog");
      // The title quotes the command as it will run, a line to a line.
      expect(within(dialog).getByRole("heading").textContent).toBe(
        "Change to cd app\nnpm start\necho done?",
      );
      await user.click(
        within(dialog).getByRole("button", { name: "Save changes" }),
      );
      expect(onSave).toHaveBeenCalledWith("cd app\nnpm start\necho done");
    });

    it("keeps a paste's line breaks", async () => {
      const { user, field } = await editCommand();
      await user.clear(field);
      await user.paste("set -e\n./migrate\n./serve");
      expect(field).toHaveValue("set -e\n./migrate\n./serve");
    });

    it("cancels on Escape, and leaves an input method its Enter", async () => {
      const { user, field, onSave } = await editCommand();
      await user.type(field, "x");
      fireEvent.keyDown(field, { key: "Enter", isComposing: true });
      expect(screen.queryByRole("alertdialog")).not.toBeInTheDocument();
      await user.keyboard("{Escape}");
      expect(field).toBeDisabled();
      expect(field).toHaveValue("cd app\nnpm start");
      expect(onSave).not.toHaveBeenCalled();
    });
  });

  describe("prefixed input while editing (w4/323)", () => {
    function prefixed(onSave = ok()) {
      render(
        <EditableFieldRow
          label="Publish directory"
          value="qa-dist-a"
          editLabel="Edit publish directory"
          valuePrefix="examples/static-site/"
          mono
          onSave={onSave}
        />,
      );
      return onSave;
    }

    it("saves the draft without the prefix, which stays shown beside it", async () => {
      const user = userEvent.setup();
      const onSave = prefixed();
      const row = screen.getByText("examples/static-site/").parentElement!;
      expect(row).not.toHaveClass("flex-wrap"); // read mode keeps its geometry
      await user.click(
        screen.getByRole("button", { name: "Edit publish directory" }),
      );
      expect(row).toHaveClass("flex-wrap", "sm:flex-nowrap");
      const input = screen.getByRole("textbox", { name: "Publish directory" });
      expect(
        screen.getByRole("button", { name: "Save changes" }),
      ).toBeDisabled();
      await user.clear(input);
      await user.type(input, "qa-dist-b");
      await user.click(screen.getByRole("button", { name: "Save changes" }));
      expect(onSave).toHaveBeenCalledWith("qa-dist-b");
      expect(screen.getByText("examples/static-site/")).toBeInTheDocument();
      expect(row).not.toHaveClass("flex-wrap");
    });

    it("Escape discards the draft and returns focus to the pencil", async () => {
      const user = userEvent.setup();
      const onSave = prefixed();
      await user.click(
        screen.getByRole("button", { name: "Edit publish directory" }),
      );
      await user.type(
        screen.getByRole("textbox", { name: "Publish directory" }),
        "-x",
      );
      await user.keyboard("{Escape}");
      expect(onSave).not.toHaveBeenCalled();
      expect(
        screen.getByRole("textbox", { name: "Publish directory" }),
      ).toHaveValue("qa-dist-a");
      expect(
        screen.getByRole("button", { name: "Edit publish directory" }),
      ).toHaveFocus();
    });
  });

  // w1/231: an unprefixed control being edited wraps the same way. A plain
  // input used to stay on one line, which left an English Name row 123px at
  // 390px, but German's and Russian's Cancel and "Save changes" left it about
  // 40px to type a name in; wrapped, it is 316px in every language (measured
  // in a real browser). Read mode keeps its single line.
  it.each([
    ["text input", "textbox", { value: "docs-site" }],
    [
      "combobox",
      "combobox",
      { value: "main", comboboxOptions: [{ value: "main", label: "main" }] },
    ],
  ])(
    "gives an unprefixed %s the first line while editing, and only then",
    async (_variant, role, props) => {
      const user = userEvent.setup();
      render(
        <EditableFieldRow
          label="Name"
          editLabel="Edit name"
          onSave={ok()}
          {...props}
        />,
      );
      const pencil = screen.getByRole("button", { name: "Edit name" });
      const row = pencil.parentElement!;
      const lineTaker = row.firstElementChild!;
      expect(lineTaker).toContainElement(
        screen.getByRole(role, { name: "Name" }),
      );
      expect(row).not.toHaveClass("flex-wrap");
      expect(lineTaker).not.toHaveClass("basis-full");

      await user.click(pencil);
      const cancel = screen.getByRole("button", { name: "Cancel" });
      expect(cancel.parentElement).toBe(row);
      expect(row).toHaveClass("flex-wrap", "sm:flex-nowrap");
      expect(lineTaker).toHaveClass("basis-full", "sm:basis-0");

      await user.click(cancel);
      expect(row).not.toHaveClass("flex-wrap");
      expect(lineTaker).not.toHaveClass("basis-full");
    },
  );

  // w22/170: every line the row shows about its control is that control's
  // description, so a screen reader reads the help with the field, and an
  // error or a reason after it.
  describe("the row's lines describe its control (w22/170)", () => {
    const HINT = "Where your service's code lives.";

    it("describes the input by its hint, then by a validation error", async () => {
      const user = userEvent.setup();
      render(
        <EditableFieldRow
          label="Root Directory"
          hint={HINT}
          value="app"
          editLabel="Edit root directory"
          validate={(d) => (d.includes("..") ? "No .. segment" : null)}
          onSave={ok()}
        />,
      );
      const input = screen.getByRole("textbox", { name: "Root Directory" });
      expect(input).toHaveAccessibleDescription(HINT);

      await user.click(
        screen.getByRole("button", { name: "Edit root directory" }),
      );
      await user.type(input, "/..");
      expect(input).toBeInvalid();
      expect(input).toHaveAccessibleDescription(`${HINT} No .. segment`);

      await user.type(input, "{Escape}");
      expect(input).toHaveAccessibleDescription(HINT);
    });

    it("describes the input by the value's description and a disabled row's reason", () => {
      render(
        <EditableFieldRow
          label="Schedule"
          hint={HINT}
          value="*/5 * * * *"
          editLabel="Edit schedule"
          describe={() => "Every 5 minutes"}
          disabled
          disabledReason="Only admins can change it."
          onSave={ok()}
        />,
      );
      expect(
        screen.getByRole("textbox", { name: "Schedule" }),
      ).toHaveAccessibleDescription(
        `${HINT} Every 5 minutes Only admins can change it.`,
      );
    });

    it("describes nothing when the row shows no line", () => {
      render(
        <EditableFieldRow
          label="Name"
          value="web"
          editLabel="Edit name"
          onSave={ok()}
        />,
      );
      expect(screen.getByRole("textbox", { name: "Name" })).not.toHaveAttribute(
        "aria-describedby",
      );
    });

    it("describes the select trigger by its hint", () => {
      render(
        <EditableFieldRow
          label="Notifications"
          hint={HINT}
          value="default"
          editLabel="Edit notifications"
          options={[{ value: "default", label: "Use workspace default" }]}
          onSave={ok()}
        />,
      );
      expect(
        screen.getByRole("combobox", { name: "Notifications" }),
      ).toHaveAccessibleDescription(HINT);
    });

    it("describes the combobox by its hint, then by a validation error", async () => {
      const user = userEvent.setup();
      render(
        <EditableFieldRow
          label="Branch"
          hint={HINT}
          value="main"
          editLabel="Edit branch"
          comboboxOptions={[{ value: "main", label: "main" }]}
          validate={(d) => (d.trim() === "" ? "Branch is required." : null)}
          onSave={ok()}
        />,
      );
      const combo = screen.getByRole("combobox", { name: "Branch" });
      expect(combo).toHaveAccessibleDescription(HINT);
      expect(combo).not.toBeInvalid();

      await user.click(screen.getByRole("button", { name: "Edit branch" }));
      await user.clear(combo);
      expect(combo).toBeInvalid();
      expect(combo).toHaveAccessibleDescription(`${HINT} Branch is required.`);
    });
  });

  // w22/170: the keyboard a phone opens for the field.
  it.each([
    [{ type: "email" }, "type", "email"],
    [{ inputMode: "url" as const }, "inputmode", "url"],
  ])("passes %j to the input", (props, attribute, expected) => {
    render(
      <EditableFieldRow
        label="Field"
        value=""
        editLabel="Edit field"
        onSave={ok()}
        {...props}
      />,
    );
    expect(screen.getByRole("textbox", { name: "Field" })).toHaveAttribute(
      attribute,
      expected,
    );
  });
});
