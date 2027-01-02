import { useState } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { act, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { FocusKeeper } from "@/common/components/focus-keeper";
import { IPAllowListEditor } from "@/common/components/ip-allow-list-editor";
import { useViewerIPRule } from "@/common/hooks/use-viewer-ip-rule";
import {
  ipAllowListEntryKey,
  type IPAllowListEntryDraft,
} from "@/common/lib/ip-allow-list";
import type { AdminOnlyGate } from "@/features/capabilities/hooks/use-admin-only-actions";
import { CHECKING } from "@/test/mocks/admin-only";
import { leaveDisabled, press } from "@/test/press";
import { SUPPORTED_LANGUAGES } from "@/i18n/config";
import i18n, { ensureLanguage } from "@/i18n/init";

const labels = {
  hint: "Only these CIDRs may reach the endpoint.",
  empty: "Open to all source IPs.",
  descriptionPlaceholder: "Description (optional)",
  cidr: "New CIDR block",
  cidrRule: (number: number) => `CIDR block for rule ${number}`,
  description: "New rule description",
  descriptionRule: (number: number) => `Description for rule ${number}`,
  add: "Add",
  save: "Save allowlist",
  invalid: "Enter a valid CIDR.",
  remove: (cidr: string) => `Remove ${cidr}`,
  moveUp: (cidr: string) => `Move up ${cidr}`,
  moveDown: (cidr: string) => `Move down ${cidr}`,
};

const guarded = { ownType: "Web Service", phraseType: "Web Service" } as const;

describe("IPAllowListEditor", () => {
  // w8/m137: below the Scale plan existing rules stay visible and clearable, and
  // nothing can be added or edited.
  it("offers only clear-all in clearOnly mode", async () => {
    const user = userEvent.setup();
    const onSave = vi.fn(async () => true);
    render(
      <IPAllowListEditor
        {...guarded}
        entries={[{ cidrBlock: "10.0.0.0/8", description: "corp" }]}
        labels={labels}
        saving={false}
        onSave={onSave}
        clearOnly={{ hint: "Needs Scale.", clearAll: "Clear all rules" }}
      />,
    );

    expect(screen.getByText("Needs Scale.")).toBeInTheDocument();
    expect(screen.getByText("10.0.0.0/8")).toBeInTheDocument();
    expect(screen.queryByRole("textbox")).not.toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: "Add" }),
    ).not.toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Clear all rules" }));
    expect(onSave).toHaveBeenCalledWith([]);
  });

  // w8/m157: where no rule means "block everything" (a service), the
  // clear-only button writes the allow-all rule, never an empty list, and an
  // unrestricted list is described rather than listed.
  it("writes the allow-all rule from clearOnly when an empty list blocks", async () => {
    const user = userEvent.setup();
    const onSave = vi.fn(async () => true);
    const { rerender } = render(
      <IPAllowListEditor
        {...guarded}
        entries={[{ cidrBlock: "10.0.0.0/8", description: "corp" }]}
        labels={labels}
        saving={false}
        onSave={onSave}
        clearOnly={{ hint: "Needs Scale.", clearAll: "Allow all traffic" }}
        emptyBlocks={{ open: "Open to everyone." }}
      />,
    );
    await user.click(screen.getByRole("button", { name: "Allow all traffic" }));
    // Render's default rule (w8/284).
    expect(onSave).toHaveBeenCalledWith([
      { cidrBlock: "0.0.0.0/0", description: "everywhere" },
    ]);

    rerender(
      <IPAllowListEditor
        {...guarded}
        entries={[{ cidrBlock: "0.0.0.0/0", description: "everywhere" }]}
        labels={labels}
        saving={false}
        onSave={onSave}
        clearOnly={{ hint: "Needs Scale.", clearAll: "Allow all traffic" }}
        emptyBlocks={{ open: "Open to everyone." }}
      />,
    );
    expect(screen.getByText("Open to everyone.")).toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: "Allow all traffic" }),
    ).not.toBeInTheDocument();

    // A service is reached over IPv4 only, so ::/0 alone is not open: it is
    // listed, with the button that opens it (w8/284).
    rerender(
      <IPAllowListEditor
        {...guarded}
        entries={[{ cidrBlock: "::/0", description: "" }]}
        labels={labels}
        saving={false}
        onSave={onSave}
        clearOnly={{ hint: "Needs Scale.", clearAll: "Allow all traffic" }}
        emptyBlocks={{ open: "Open to everyone." }}
      />,
    );
    expect(screen.queryByText("Open to everyone.")).not.toBeInTheDocument();
    expect(screen.getByText("::/0")).toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: "Allow all traffic" }),
    ).toBeInTheDocument();
  });

  // w9/m388: a workspace list opens with Render's seeded pair, so its
  // clear-only button writes that pair rather than a service's single rule.
  it("writes the caller's allow-all entries from clearOnly when given", async () => {
    const user = userEvent.setup();
    const onSave = vi.fn(async () => true);
    const pair = [
      { cidrBlock: "0.0.0.0/0", description: "Allow all (default)" },
      { cidrBlock: "::/0", description: "Allow all (default)" },
    ];
    render(
      <IPAllowListEditor
        {...guarded}
        entries={[{ cidrBlock: "10.0.0.0/8", description: "corp" }]}
        labels={labels}
        saving={false}
        onSave={onSave}
        clearOnly={{ hint: "Needs Scale.", clearAll: "Reset to allow all" }}
        emptyBlocks={{ open: "Open to everyone.", allowAll: pair }}
      />,
    );
    await user.click(
      screen.getByRole("button", { name: "Reset to allow all" }),
    );
    expect(onSave).toHaveBeenCalledWith(pair);
  });

  // w9/m388: a caller who may not edit at all (a non-Admin) gets the list and
  // the hint, with no write offered, even where clear-only would offer one.
  it("lists the rules with no write in readOnly mode", () => {
    render(
      <IPAllowListEditor
        {...guarded}
        entries={[{ cidrBlock: "10.0.0.0/8", description: "corp" }]}
        labels={labels}
        saving={false}
        onSave={vi.fn(async () => true)}
        readOnly={{ hint: <strong>Admins only.</strong> }}
        clearOnly={{ hint: "Needs Scale.", clearAll: "Reset to allow all" }}
        emptyBlocks={{ open: "Open to everyone." }}
      />,
    );
    expect(screen.queryByText("Needs Scale.")).not.toBeInTheDocument();
    expect(screen.getByText("Admins only.")).toBeInTheDocument();
    expect(screen.getByText("10.0.0.0/8")).toBeInTheDocument();
    expect(screen.queryByRole("textbox")).not.toBeInTheDocument();
    expect(screen.queryByRole("button")).not.toBeInTheDocument();
  });

  // w9/m388: Cancel discards edited rows and the half-typed add row.
  it("restores the saved list and clears the add row on Cancel", async () => {
    const user = userEvent.setup();
    const onSave = vi.fn(async () => true);
    render(
      <IPAllowListEditor
        {...guarded}
        entries={[{ cidrBlock: "10.0.0.0/8", description: "corp" }]}
        labels={{ ...labels, cancel: "Cancel" }}
        saving={false}
        onSave={onSave}
      />,
    );
    const cancel = screen.getByRole("button", { name: "Cancel" });
    expect(cancel).toBeDisabled();

    await user.type(
      screen.getByRole("textbox", { name: "New CIDR block" }),
      "192.0.2.0/24",
    );
    expect(cancel).toBeEnabled();
    await user.click(screen.getByRole("button", { name: "Add" }));
    await user.type(
      screen.getByRole("textbox", { name: "Description for rule 1" }),
      "-hq",
    );
    await user.type(
      screen.getByRole("textbox", { name: "New CIDR block" }),
      "198.51",
    );
    await user.click(cancel);

    expect(
      screen.getByRole("textbox", { name: "Description for rule 1" }),
    ).toHaveValue("corp");
    expect(
      screen.queryByRole("textbox", { name: "CIDR block for rule 2" }),
    ).not.toBeInTheDocument();
    expect(screen.getByRole("textbox", { name: "New CIDR block" })).toHaveValue(
      "",
    );
    expect(cancel).toBeDisabled();
    expect(
      screen.getByRole("button", { name: "Save allowlist" }),
    ).toBeDisabled();
    expect(onSave).not.toHaveBeenCalled();
  });

  // At 1440 px Move up ended one line and Move down and Remove began the next.
  it("wraps a rule's three buttons as one group, after its fields have shrunk, loading or ready (w3-routine/290)", () => {
    const entry = { cidrBlock: "10.0.0.0/8", description: "corp" };
    const props = {
      ...guarded,
      labels,
      saving: false,
      onSave: vi.fn(async () => true),
    };
    render(<IPAllowListEditor {...props} entries={[entry]} />);
    const { container: loading } = render(
      <IPAllowListEditor {...props} entries={[]} pendingRows={1} />,
    );

    const group = screen.getByRole("button", {
      name: "Move up 10.0.0.0/8",
    }).parentElement!;
    expect(
      within(group)
        .getAllByRole("button")
        .map((button) => button.getAttribute("aria-label")),
    ).toEqual([
      "Move up 10.0.0.0/8",
      "Move down 10.0.0.0/8",
      "Remove 10.0.0.0/8",
    ]);

    const row = group.parentElement!;
    const loadingRow = loading.querySelector(
      '[data-preview="ip-rule-rows"]',
    )!.firstElementChild!;
    for (const { children } of [row, loadingRow]) {
      expect(children).toHaveLength(3);
      const [cidr, description, actions] = children;
      for (const field of [cidr, description]) {
        expect(field).toHaveClass("min-w-48", "flex-1", "max-w-xs");
      }
      expect(actions).toHaveClass("flex", "shrink-0");
      expect(actions).not.toHaveClass("flex-wrap");
      expect(actions.children).toHaveLength(3);
    }
  });

  it("names add-row and existing-row inputs (not by placeholder example) (m101/t010)", () => {
    render(
      <IPAllowListEditor
        {...guarded}
        entries={[{ cidrBlock: "10.0.0.0/8", description: "corp" }]}
        labels={labels}
        saving={false}
        onSave={vi.fn(async () => true)}
      />,
    );

    expect(
      screen.getByRole("textbox", { name: "New CIDR block" }),
    ).toHaveAttribute("placeholder", "203.0.113.0/24");
    expect(
      screen.getByRole("textbox", { name: "New rule description" }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("textbox", { name: "CIDR block for rule 1" }),
    ).toHaveValue("10.0.0.0/8");
    expect(
      screen.getByRole("textbox", { name: "Description for rule 1" }),
    ).toHaveValue("corp");
    // Placeholder text alone must not be the accessible name.
    expect(
      screen.queryByRole("textbox", { name: "203.0.113.0/24" }),
    ).not.toBeInTheDocument();
  });
});

// w4/135: the row key was `${index}-${entry.cidrBlock}` — the editable value
// itself — so the first CIDR keystroke changed the row's identity, React
// deleted the row's DOM subtree, and the focused input went with it. Live,
// Backspace left `203.0.113.0/2` with document.activeElement on BODY, and the
// following `4` never arrived. Description edits never touched the key, which
// is why they worked and made the failure look field-specific.
//
// These use SEQUENTIAL keyboard input, not a one-shot fill: a single
// change event cannot observe focus loss, which is why the existing coverage
// missed this.
describe("IPAllowListEditor row identity", () => {
  function renderEditor(
    entries: IPAllowListEntryDraft[],
    onSave = vi.fn(async (_entries: IPAllowListEntryDraft[]) => true),
  ) {
    render(
      <IPAllowListEditor
        {...guarded}
        entries={entries}
        labels={labels}
        saving={false}
        onSave={onSave}
      />,
    );
    return onSave;
  }

  it("keeps focus and accepts continuous typing in a server-seeded row's CIDR", async () => {
    const user = userEvent.setup();
    renderEditor([{ cidrBlock: "203.0.113.0/24", description: "office" }]);

    const input = screen.getByRole<HTMLInputElement>("textbox", {
      name: "CIDR block for rule 1",
    });
    await user.click(input);
    await user.keyboard("{End}{Backspace}");

    // The exact live observation: mid-edit value, and the SAME element still
    // focused — it used to be replaced, leaving activeElement on BODY.
    expect(input).toHaveValue("203.0.113.0/2");
    expect(input).toHaveFocus();
    expect(document.activeElement).toBe(input);
    expect(input.selectionStart).toBe("203.0.113.0/2".length);

    await user.keyboard("4");
    expect(input).toHaveValue("203.0.113.0/24");
    expect(input).toHaveFocus();
    expect(screen.getByRole("textbox", { name: labels.cidrRule(1) })).toBe(
      input,
    );
    expect(input.selectionStart).toBe("203.0.113.0/24".length);
  });

  it("keeps focus through a whole retyped CIDR, one keystroke at a time", async () => {
    const user = userEvent.setup();
    renderEditor([{ cidrBlock: "10.0.0.0/8", description: "corp" }]);

    const input = screen.getByRole<HTMLInputElement>("textbox", {
      name: "CIDR block for rule 1",
    });
    await user.clear(input);
    await user.type(input, "192.168.0.0/16");

    expect(input).toHaveValue("192.168.0.0/16");
    expect(input).toHaveFocus();
    // The pairing survives: the description belongs to the same row.
    expect(
      screen.getByRole("textbox", { name: "Description for rule 1" }),
    ).toHaveValue("corp");
  });

  it("keeps focus in a freshly added row, not only a seeded one", async () => {
    const user = userEvent.setup();
    renderEditor([]);

    await user.type(
      screen.getByRole("textbox", { name: "New CIDR block" }),
      "203.0.113.0/24",
    );
    await user.click(screen.getByRole("button", { name: "Add" }));

    const input = screen.getByRole<HTMLInputElement>("textbox", {
      name: "CIDR block for rule 1",
    });
    await user.click(input);
    await user.keyboard("{End}{Backspace}4");
    expect(input).toHaveValue("203.0.113.0/24");
    expect(input).toHaveFocus();
    expect(screen.getByRole("textbox", { name: labels.cidrRule(1) })).toBe(
      input,
    );
    expect(input.selectionStart).toBe("203.0.113.0/24".length);
  });

  it("stays editable and focused while an invalid or duplicate CIDR blocks Save", async () => {
    const user = userEvent.setup();
    renderEditor([
      { cidrBlock: "10.0.0.0/8", description: "a" },
      { cidrBlock: "192.168.0.0/16", description: "b" },
    ]);

    const second = screen.getByRole("textbox", {
      name: "CIDR block for rule 2",
    });
    await user.clear(second);
    await user.type(second, "10.0.0.0/8");

    // Duplicate: Save is blocked, the row keeps the caret so it can be fixed.
    expect(second).toHaveValue("10.0.0.0/8");
    expect(second).toHaveFocus();
    expect(
      screen.getByRole("button", { name: "Save allowlist" }),
    ).toBeDisabled();
    expect(screen.getByRole("alert")).toBeInTheDocument();

    await user.type(second, "0");
    expect(second).toHaveValue("10.0.0.0/80");
    expect(second).toHaveFocus();
    expect(second).toBeInvalid();
    expect(second).toHaveAccessibleDescription(labels.invalid);
    expect(
      screen.getByRole("textbox", { name: "CIDR block for rule 1" }),
    ).not.toHaveAccessibleDescription();
  });

  it("keeps each row's identity across reorder and neighbour removal", async () => {
    const user = userEvent.setup();
    const onSave = renderEditor([
      { cidrBlock: "10.0.0.0/8", description: "first" },
      { cidrBlock: "172.16.0.0/12", description: "second" },
      { cidrBlock: "192.168.0.0/16", description: "third" },
    ]);

    const firstInput = screen.getByRole("textbox", {
      name: labels.cidrRule(1),
    });
    const secondInput = screen.getByRole("textbox", {
      name: labels.cidrRule(2),
    });
    const firstDescription = screen.getByRole("textbox", {
      name: labels.descriptionRule(1),
    });
    await user.click(
      screen.getByRole("button", { name: "Move down 10.0.0.0/8" }),
    );
    expect(screen.getByRole("textbox", { name: labels.cidrRule(1) })).toBe(
      secondInput,
    );
    expect(screen.getByRole("textbox", { name: labels.cidrRule(2) })).toBe(
      firstInput,
    );
    await user.click(
      screen.getByRole("button", { name: "Remove 192.168.0.0/16" }),
    );

    // Edit the moved row after the reorder — the case a positional key breaks.
    const moved = screen.getByRole("textbox", {
      name: "CIDR block for rule 2",
    });
    expect(moved).toBe(firstInput);
    expect(
      screen.getByRole("textbox", { name: labels.descriptionRule(2) }),
    ).toBe(firstDescription);
    await user.clear(moved);
    await user.type(moved, "10.1.0.0/16");
    expect(moved).toHaveFocus();

    await user.click(screen.getByRole("button", { name: "Save allowlist" }));

    // Order preserved, pairings intact, and the payload is the plain public
    // shape — no editor-local identity leaks into the GraphQL variables.
    expect(onSave).toHaveBeenCalledWith([
      { cidrBlock: "172.16.0.0/12", description: "second" },
      { cidrBlock: "10.1.0.0/16", description: "first" },
    ]);
    const saved = onSave.mock.lastCall?.[0] ?? [];
    for (const entry of saved) {
      expect(Object.keys(entry).sort()).toEqual(["cidrBlock", "description"]);
    }
  });

  it("submits [] for an intentionally emptied list", async () => {
    const user = userEvent.setup();
    const onSave = renderEditor([
      { cidrBlock: "10.0.0.0/8", description: "x" },
    ]);

    await user.click(screen.getByRole("button", { name: "Remove 10.0.0.0/8" }));
    await user.click(screen.getByRole("button", { name: "Save allowlist" }));
    await user.type(
      screen.getByRole("textbox", { name: /^To continue, type/ }),
      "block all internet traffic to Web Service{Enter}",
    );

    expect(onSave).toHaveBeenCalledExactlyOnceWith([]);
  });

  // bex-api's ValidateCIDRs is exact (netip.ParsePrefix, no trim), so a
  // padded CIDR the editor calls valid would enable Save and then fail with
  // a 400. The draft holds the trimmed value instead, exactly what the
  // server judges — as add() already stores it.
  it("trims a row's CIDR as it is edited, so Save sends what validation judged", async () => {
    const user = userEvent.setup();
    const onSave = renderEditor([
      { cidrBlock: "10.0.0.0/8", description: "corp" },
    ]);

    const input = screen.getByRole<HTMLInputElement>("textbox", {
      name: "CIDR block for rule 1",
    });
    await user.clear(input);
    await user.type(input, " 192.168.0.0/16 ");

    expect(input).toHaveValue("192.168.0.0/16");
    expect(
      screen.getByRole("button", { name: "Save allowlist" }),
    ).toBeEnabled();
    await user.click(screen.getByRole("button", { name: "Save allowlist" }));
    expect(onSave).toHaveBeenCalledWith([
      { cidrBlock: "192.168.0.0/16", description: "corp" },
    ]);
  });

  it("is clean initially and again once an edit is reverted", async () => {
    const user = userEvent.setup();
    renderEditor([{ cidrBlock: "10.0.0.0/8", description: "corp" }]);

    const save = screen.getByRole("button", { name: "Save allowlist" });
    expect(save).toBeDisabled();

    const input = screen.getByRole<HTMLInputElement>("textbox", {
      name: "CIDR block for rule 1",
    });
    await user.click(input);
    await user.keyboard("{End}{Backspace}");
    // Mid-edit the value is "10.0.0.0/" — dirty, but not a valid CIDR, so Save
    // stays disabled by validation rather than by cleanliness. The row is still
    // editable and focused, which is the property that matters here.
    expect(save).toBeDisabled();
    expect(input).toHaveFocus();

    await user.keyboard("9");
    expect(input).toHaveValue("10.0.0.0/9");
    expect(save).toBeEnabled();

    await user.keyboard("{Backspace}8");
    expect(input).toHaveValue("10.0.0.0/8");
    expect(save).toBeDisabled();
  });

  it("retains failed-save drafts across unchanged polls and saving, then resets with the caller's authoritative key", async () => {
    const original = { cidrBlock: "203.0.113.0/24", description: "office" };
    const ruleInput = (number: number) =>
      screen.getByRole<HTMLInputElement>("textbox", {
        name: labels.cidrRule(number),
      });
    const saveButton = () => screen.getByRole("button", { name: labels.save });
    const user = userEvent.setup();
    const onSave = vi.fn(async () => false);
    const { rerender } = render(
      <IPAllowListEditor
        {...guarded}
        key="initial"
        entries={[original]}
        labels={labels}
        saving={false}
        onSave={onSave}
      />,
    );
    const input = ruleInput(1);
    await user.click(input);
    await user.keyboard("{End}{Backspace}3");
    const edited = { ...original, cidrBlock: "203.0.113.0/23" };
    await user.click(saveButton());
    expect(onSave).toHaveBeenCalledWith([edited]);
    expect(ruleInput(1)).toBe(input);
    expect(input).toHaveValue(edited.cidrBlock);
    rerender(
      <IPAllowListEditor
        {...guarded}
        key="initial"
        entries={[{ ...original }]}
        labels={labels}
        saving={true}
        onSave={onSave}
      />,
    );
    expect(ruleInput(1)).toBe(input);
    expect(input).toHaveValue(edited.cidrBlock);
    expect(saveButton()).toBeDisabled();
    rerender(
      <IPAllowListEditor
        {...guarded}
        key="initial"
        entries={[original]}
        labels={labels}
        saving={false}
        onSave={onSave}
      />,
    );
    expect(saveButton()).toBeEnabled();
    rerender(
      <IPAllowListEditor
        {...guarded}
        key="accepted"
        entries={[edited]}
        labels={labels}
        saving={false}
        onSave={onSave}
      />,
    );
    expect(ruleInput(1)).toHaveValue(edited.cidrBlock);
    expect(saveButton()).toBeDisabled();
  });

  it("does not call onSave before the Save button is pressed", async () => {
    const user = userEvent.setup();
    const onSave = renderEditor([
      { cidrBlock: "10.0.0.0/8", description: "corp" },
    ]);

    await user.type(
      screen.getByRole("textbox", { name: "Description for rule 1" }),
      " abc",
    );
    expect(onSave).not.toHaveBeenCalled();
  });

  it("keeps the description control working, the live control that passed", async () => {
    const user = userEvent.setup();
    renderEditor([{ cidrBlock: "10.0.0.0/8", description: "corp" }]);

    const description = screen.getByRole<HTMLInputElement>("textbox", {
      name: "Description for rule 1",
    });
    await user.click(description);
    await user.keyboard(" abc");
    expect(description).toHaveValue("corp abc");
    expect(description).toHaveFocus();
    expect(
      screen.getByRole("textbox", { name: labels.descriptionRule(1) }),
    ).toBe(description);
    expect(description.selectionStart).toBe("corp abc".length);
  });

  // w3-routine/285: a field turned off for a permission check loses the cursor
  // and what is typed next, so a check holds the buttons alone.
  it("takes typing while the permission is checked, and adds and saves nothing", async () => {
    const user = userEvent.setup();
    const onSave = vi.fn(async () => true);
    const editor = (gate: AdminOnlyGate) => (
      <IPAllowListEditor
        {...guarded}
        entries={[{ cidrBlock: "10.0.0.0/8", description: "corp" }]}
        labels={labels}
        saving={false}
        gate={gate}
        onSave={onSave}
      />
    );
    const { rerender } = render(editor(CHECKING));
    const rule = screen.getByRole("textbox", {
      name: "Description for rule 1",
    });
    await user.type(rule, " vpn");
    expect(rule).toHaveValue("corp vpn");
    const cidr = screen.getByRole("textbox", { name: "New CIDR block" });
    await user.type(cidr, "192.0.2.0/24{Enter}");
    expect(cidr).toHaveValue("192.0.2.0/24");
    expect(cidr).toHaveFocus();
    for (const name of ["Add", "Save allowlist", "Remove 10.0.0.0/8"])
      expect(screen.getByRole("button", { name })).toBeDisabled();
    expect(screen.queryByRole("textbox", { name: /rule 2/ })).toBeNull();

    rerender(editor({ reason: undefined, refused: false }));
    await user.type(cidr, "{Enter}");
    await user.click(screen.getByRole("button", { name: "Save allowlist" }));
    expect(onSave).toHaveBeenCalledExactlyOnceWith([
      { cidrBlock: "10.0.0.0/8", description: "corp vpn" },
      { cidrBlock: "192.0.2.0/24", description: "" },
    ]);

    rerender(editor({ reason: "Admin only", refused: true }));
    for (const field of screen.getAllByRole("textbox"))
      expect(field).toBeDisabled();
  });
});

// w3-routine/316: a rule typed in the add row was dropped by Save, which still
// said the list was updated, and with no rule left the service closed to
// everyone unasked. Render's form has no separate add row, so its Save checks
// and sends whatever is typed, and an empty list asks first.
describe("IPAllowListEditor Save (w3-routine/316)", () => {
  const corp = { cidrBlock: "10.0.0.0/8", description: "corp" };
  const office = { cidrBlock: "203.0.113.0/24", description: "office" };
  const field = (name: string) => screen.getByRole("textbox", { name });
  const button = (name: string) => screen.getByRole("button", { name });
  const save = () => button("Save allowlist");

  function setup(entries: IPAllowListEntryDraft[] = [corp]) {
    const onSave = vi.fn(async () => true);
    const onDraftChange = vi.fn();
    const editor = (gate?: AdminOnlyGate) => (
      <IPAllowListEditor
        {...guarded}
        entries={entries}
        labels={{ ...labels, cancel: "Discard" }}
        saving={false}
        gate={gate}
        onSave={onSave}
        onDraftChange={onDraftChange}
      />
    );
    const { rerender } = render(editor());
    return {
      user: userEvent.setup(),
      onSave,
      onDraftChange,
      withGate: (gate: AdminOnlyGate) => rerender(editor(gate)),
    };
  }

  it("sends a typed rule that was never added, as the list's last, and lists it", async () => {
    const { user, onSave, onDraftChange } = setup();
    expect(save()).toBeDisabled();
    await user.type(field("New CIDR block"), " 203.0.113.0/24 ");
    await user.type(field("New rule description"), "office");
    // The Validate IP address field judges what Save would send.
    expect(onDraftChange).toHaveBeenLastCalledWith([corp, office]);

    await user.click(save());
    expect(onSave).toHaveBeenCalledExactlyOnceWith([corp, office]);
    expect(field("CIDR block for rule 2")).toHaveValue("203.0.113.0/24");
    expect(field("New CIDR block")).toHaveValue("");
    expect(field("New rule description")).toHaveValue("");
  });

  it("sends the typed rule alone, unasked, when every other one was removed", async () => {
    const { user, onSave } = setup();
    await user.click(button("Remove 10.0.0.0/8"));
    await user.type(field("New CIDR block"), "203.0.113.0/24");
    await user.click(save());
    expect(screen.queryByRole("alertdialog")).toBeNull();
    expect(onSave).toHaveBeenCalledExactlyOnceWith([
      { cidrBlock: "203.0.113.0/24", description: "" },
    ]);
  });

  it.each([
    ["not a CIDR block", "203.0.113.0"],
    ["already listed", "10.0.0.0/8"],
  ])("marks a typed rule that is %s and saves nothing", async (_why, typed) => {
    const { user, onSave } = setup();
    // Another change is waiting, which must not be saved without the rule.
    await user.type(field("Description for rule 1"), " vpn");
    const cidr = field("New CIDR block");
    await user.type(cidr, typed);
    expect(cidr).toBeValid();
    await user.click(save());

    expect(onSave).not.toHaveBeenCalled();
    expect(screen.queryByRole("alertdialog")).toBeNull();
    expect(cidr).toHaveValue(typed);
    expect(cidr).toBeInvalid();
    expect(cidr).toHaveFocus();
    expect(screen.getByRole("alert")).toHaveTextContent(labels.invalid);
    expect(cidr).toHaveAccessibleDescription(labels.invalid);
    expect(save()).toBeDisabled();

    await user.clear(cidr);
    expect(cidr).toBeValid();
    await user.type(cidr, "203.0.113.0/24");
    await user.click(save());
    expect(onSave).toHaveBeenCalledExactlyOnceWith([
      { cidrBlock: "10.0.0.0/8", description: "corp vpn" },
      { cidrBlock: "203.0.113.0/24", description: "" },
    ]);
  });

  it("asks for the CIDR block of a typed description instead of dropping it", async () => {
    const { user, onSave } = setup();
    await user.click(button("Remove 10.0.0.0/8"));
    const description = field("New rule description");
    await user.type(description, "office");
    await user.click(save());
    expect(onSave).not.toHaveBeenCalled();
    expect(screen.queryByRole("alertdialog")).toBeNull();
    expect(field("New CIDR block")).toBeInvalid();
    expect(field("New CIDR block")).toHaveFocus();

    await user.clear(description);
    expect(field("New CIDR block")).toBeValid();
    expect(save()).toBeEnabled();
  });

  it("asks with Render's command before it saves an empty list", async () => {
    const { user, onSave } = setup();
    const openDialog = async () => {
      await user.click(save());
      return screen.getByRole("alertdialog", { name: "Block All Inbound IPs" });
    };
    await user.click(button("Remove 10.0.0.0/8"));
    const dialog = await openDialog();
    expect(dialog).toHaveAccessibleDescription(
      "This Web Service will not be reachable over the public internet.",
    );
    const confirm = within(dialog).getByRole("button", {
      name: "Block All Inbound IPs",
    });
    expect(confirm).toBeDisabled();
    await user.type(
      within(dialog).getByRole("textbox"),
      "block all internet traffic",
    );
    expect(confirm).toBeDisabled();
    await user.click(within(dialog).getByRole("button", { name: "Cancel" }));
    expect(screen.queryByRole("alertdialog")).toBeNull();
    expect(onSave).not.toHaveBeenCalled();

    // The draft is as it was, and the phrase starts over.
    const again = await openDialog();
    const phrase = within(again).getByRole("textbox", {
      name: "To continue, type block all internet traffic to Web Service",
    });
    expect(phrase).toHaveValue("");
    await user.type(phrase, "block all internet traffic to Web Service");
    await user.click(
      within(again).getByRole("button", { name: "Block All Inbound IPs" }),
    );
    expect(onSave).toHaveBeenCalledExactlyOnceWith([]);
    expect(screen.queryByRole("alertdialog")).toBeNull();
  });

  /** As the pages draw it: anew from the rules it saved (w3-routine/353). */
  function renderSaving(rules: IPAllowListEntryDraft[] = [corp]) {
    function Saving() {
      const [entries, setEntries] = useState(rules);
      return (
        <IPAllowListEditor
          {...guarded}
          key={ipAllowListEntryKey(entries)}
          entries={entries}
          labels={labels}
          saving={false}
          onSave={async (next) => {
            setEntries(next);
            return true;
          }}
        />
      );
    }
    render(
      <>
        <FocusKeeper />
        <Saving />
      </>,
    );
    return userEvent.setup();
  }

  it("puts the keyboard in the empty CIDR block field once it has saved", async () => {
    const user = renderSaving();
    await user.type(field("New CIDR block"), "192.0.2.0/24");
    await press(user, save());
    await waitFor(() => expect(field("New CIDR block")).toHaveFocus());
    expect(field("New CIDR block")).toHaveValue("");
    expect(save()).toBeDisabled();
  });

  it("does so once it has blocked all traffic", async () => {
    const user = renderSaving();
    await press(user, button("Remove 10.0.0.0/8"));
    await press(user, save());
    await user.type(
      within(screen.getByRole("alertdialog")).getByRole("textbox"),
      "block all internet traffic to Web Service{Enter}",
    );
    await waitFor(() => expect(field("New CIDR block")).toHaveFocus());
    expect(save()).toBeDisabled();
  });

  it("goes back to the empty CIDR block field after Add by keyboard (w3-routine/354)", async () => {
    const user = renderSaving();
    await user.type(field("New CIDR block"), "192.0.2.0/24");
    await press(user, button("Add"));
    await waitFor(() => expect(field("New CIDR block")).toHaveFocus());
    expect(field("New CIDR block")).toHaveValue("");
    expect(field("CIDR block for rule 2")).toHaveValue("192.0.2.0/24");

    // One it cannot add leaves Add on, and the keyboard there.
    await user.keyboard("192.0.2.0/24");
    await press(user, button("Add"));
    expect(screen.getByRole("alert")).toHaveTextContent("Enter a valid CIDR.");
    expect(button("Add")).toHaveFocus();
  });

  it("leaves the focus alone after Add by mouse", async () => {
    const user = renderSaving();
    await user.type(field("New CIDR block"), "192.0.2.0/24");
    await user.click(button("Add"));
    leaveDisabled();
    await act(() => new Promise((done) => setTimeout(done, 200)));
    expect(document.body).toHaveFocus();
  });

  const lab = { cidrBlock: "192.0.2.0/24", description: "lab" };
  const vpn = { cidrBlock: "198.51.100.0/24", description: "vpn" };

  it("goes on to a moved rule's other arrow at each end of the list (w3-routine/361)", async () => {
    const user = renderSaving([corp, lab, vpn]);
    const up = () => button("Move up 198.51.100.0/24");
    const down = () => button("Move down 198.51.100.0/24");

    // In the middle the pressed arrow is still on, and keeps the keyboard.
    await press(user, up());
    await waitFor(() => expect(up()).toHaveFocus());
    await press(user, up());
    await waitFor(() => expect(down()).toHaveFocus());
    expect(up()).toBeDisabled();
    expect(field("CIDR block for rule 1")).toHaveValue("198.51.100.0/24");

    await press(user, down());
    await waitFor(() => expect(down()).toHaveFocus());
    await press(user, down());
    await waitFor(() => expect(up()).toHaveFocus());
    expect(down()).toBeDisabled();
    expect(field("CIDR block for rule 3")).toHaveValue("198.51.100.0/24");
  });

  it("leaves the focus alone after a move by mouse", async () => {
    const user = renderSaving([corp, lab]);
    await user.click(button("Move up 192.0.2.0/24"));
    leaveDisabled();
    await act(() => new Promise((done) => setTimeout(done, 200)));
    expect(field("CIDR block for rule 1")).toHaveValue("192.0.2.0/24");
    expect(document.body).toHaveFocus();
  });

  it("holds the dialog through a permission check, and closes it for good on a refusal", async () => {
    const { user, onSave, withGate } = setup();
    await user.click(button("Remove 10.0.0.0/8"));
    await user.click(save());
    const phrase = screen.getByRole("textbox", { name: /^To continue, type/ });
    await user.type(phrase, "block all internet traffic to Web Service");

    withGate(CHECKING);
    const confirm = button("Block All Inbound IPs");
    expect(confirm).toBeDisabled();
    await user.type(phrase, "{Enter}");
    expect(onSave).not.toHaveBeenCalled();

    withGate({ reason: "Admin only", refused: true });
    expect(screen.queryByRole("alertdialog")).toBeNull();
    withGate({ reason: undefined, refused: false });
    expect(screen.queryByRole("alertdialog")).toBeNull();
    expect(onSave).not.toHaveBeenCalled();
  });
});

// w4/759: Render's "Use my IP address" shortcut inside the add row's CIDR
// field fills `<address>/32` and the signed-in user's `name (email)` (or
// `email` alone) whenever the viewer's IPv4 is known and not already listed.
describe("IPAllowListEditor Use my IP address (w4/759)", () => {
  const VIEWER = {
    address: "203.0.113.4",
    description: "Ada Lovelace (ada@example.com)",
  };

  afterEach(async () => {
    await i18n.changeLanguage("en");
  });

  it("shows on an empty add row (even with 0.0.0.0/0 present), fills <ip>/32 and description, hides once listed, and returns if removed", async () => {
    const user = userEvent.setup();
    vi.mocked(useViewerIPRule).mockReturnValue(VIEWER);
    render(
      <IPAllowListEditor
        {...guarded}
        entries={[{ cidrBlock: "0.0.0.0/0", description: "everywhere" }]}
        labels={{ ...labels, cancel: "Cancel" }}
        saving={false}
        onSave={vi.fn(async () => true)}
      />,
    );

    const useMyIP = screen.getByRole("button", { name: "Use my IP address" });
    expect(useMyIP).toBeEnabled();

    await user.click(useMyIP);

    const cidrInput = screen.getByRole("textbox", { name: "New CIDR block" });
    const descInput = screen.getByRole("textbox", {
      name: "New rule description",
    });
    expect(cidrInput).toHaveValue("203.0.113.4/32");
    expect(cidrInput).toHaveFocus();
    expect(descInput).toHaveValue("Ada Lovelace (ada@example.com)");
    expect(
      screen.queryByRole("button", { name: "Use my IP address" }),
    ).not.toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Add" })).toBeEnabled();
    expect(screen.getByRole("button", { name: "Cancel" })).toBeEnabled();

    // Adding the rule empties the add row again, yet the button stays hidden
    // because the draft now contains a rule starting with the viewer's IP.
    await user.click(screen.getByRole("button", { name: "Add" }));
    expect(cidrInput).toHaveValue("");
    expect(
      screen.queryByRole("button", { name: "Use my IP address" }),
    ).not.toBeInTheDocument();

    // Removing that rule makes the shortcut reappear.
    await user.click(
      screen.getByRole("button", { name: "Remove 203.0.113.4/32" }),
    );
    expect(
      screen.getByRole("button", { name: "Use my IP address" }),
    ).toBeInTheDocument();
  });

  it("fills the email alone when the viewer has no display name", async () => {
    const user = userEvent.setup();
    vi.mocked(useViewerIPRule).mockReturnValue({
      address: "198.51.100.7",
      description: "ada@example.com",
    });
    render(
      <IPAllowListEditor
        {...guarded}
        entries={[]}
        labels={labels}
        saving={false}
        onSave={vi.fn(async () => true)}
      />,
    );

    await user.click(screen.getByRole("button", { name: "Use my IP address" }));
    expect(screen.getByRole("textbox", { name: "New CIDR block" })).toHaveValue(
      "198.51.100.7/32",
    );
    expect(
      screen.getByRole("textbox", { name: "New rule description" }),
    ).toHaveValue("ada@example.com");
  });

  it("hides when a rule already starts with the viewer's IP, without confusing digit prefixes", () => {
    vi.mocked(useViewerIPRule).mockReturnValue(VIEWER);
    const { rerender } = render(
      <IPAllowListEditor
        {...guarded}
        entries={[{ cidrBlock: "203.0.113.4/24", description: "office" }]}
        labels={labels}
        saving={false}
        onSave={vi.fn(async () => true)}
      />,
    );
    expect(
      screen.queryByRole("button", { name: "Use my IP address" }),
    ).not.toBeInTheDocument();

    // 203.0.113.42/32 shares the string prefix "203.0.113.4" with 203.0.113.4,
    // but is a different address, so the shortcut must stay available.
    rerender(
      <IPAllowListEditor
        {...guarded}
        key="prefix-distinct"
        entries={[{ cidrBlock: "203.0.113.42/32", description: "other" }]}
        labels={labels}
        saving={false}
        onSave={vi.fn(async () => true)}
      />,
    );
    expect(
      screen.getByRole("button", { name: "Use my IP address" }),
    ).toBeInTheDocument();
  });

  it("hides while typing in the add row and returns when cleared", async () => {
    const user = userEvent.setup();
    vi.mocked(useViewerIPRule).mockReturnValue(VIEWER);
    render(
      <IPAllowListEditor
        {...guarded}
        entries={[]}
        labels={labels}
        saving={false}
        onSave={vi.fn(async () => true)}
      />,
    );

    const cidrInput = screen.getByRole("textbox", { name: "New CIDR block" });
    await user.type(cidrInput, "10.");
    expect(
      screen.queryByRole("button", { name: "Use my IP address" }),
    ).not.toBeInTheDocument();

    await user.clear(cidrInput);
    expect(
      screen.getByRole("button", { name: "Use my IP address" }),
    ).toBeInTheDocument();
  });

  it("stays hidden when the viewer IP is unknown, or while pending, disabled, clearOnly, or readOnly", () => {
    vi.mocked(useViewerIPRule).mockReturnValue(null);
    const { rerender } = render(
      <IPAllowListEditor
        {...guarded}
        entries={[]}
        labels={labels}
        saving={false}
        onSave={vi.fn(async () => true)}
      />,
    );
    expect(
      screen.queryByRole("button", { name: "Use my IP address" }),
    ).not.toBeInTheDocument();

    vi.mocked(useViewerIPRule).mockReturnValue(VIEWER);
    rerender(
      <IPAllowListEditor
        {...guarded}
        entries={[]}
        labels={labels}
        saving={false}
        pendingRows={2}
        onSave={vi.fn(async () => true)}
      />,
    );
    expect(
      screen.queryByRole("button", { name: "Use my IP address" }),
    ).not.toBeInTheDocument();

    rerender(
      <IPAllowListEditor
        {...guarded}
        entries={[]}
        labels={labels}
        saving={false}
        gate={{ reason: "Admin only", refused: true }}
        onSave={vi.fn(async () => true)}
      />,
    );
    expect(
      screen.queryByRole("button", { name: "Use my IP address" }),
    ).not.toBeInTheDocument();

    rerender(
      <IPAllowListEditor
        {...guarded}
        entries={[{ cidrBlock: "10.0.0.0/8", description: "corp" }]}
        labels={labels}
        saving={false}
        clearOnly={{ hint: "Needs Scale.", clearAll: "Clear all" }}
        onSave={vi.fn(async () => true)}
      />,
    );
    expect(
      screen.queryByRole("button", { name: "Use my IP address" }),
    ).not.toBeInTheDocument();

    rerender(
      <IPAllowListEditor
        {...guarded}
        entries={[{ cidrBlock: "10.0.0.0/8", description: "corp" }]}
        labels={labels}
        saving={false}
        readOnly={{ hint: "Read only" }}
        onSave={vi.fn(async () => true)}
      />,
    );
    expect(
      screen.queryByRole("button", { name: "Use my IP address" }),
    ).not.toBeInTheDocument();
  });

  it.each(SUPPORTED_LANGUAGES)(
    "renders the translated button and fills the add row in locale %s",
    async (lang) => {
      await ensureLanguage(lang);
      await i18n.changeLanguage(lang);
      const user = userEvent.setup();
      vi.mocked(useViewerIPRule).mockReturnValue(VIEWER);

      render(
        <IPAllowListEditor
          {...guarded}
          entries={[]}
          labels={labels}
          saving={false}
          onSave={vi.fn(async () => true)}
        />,
      );

      const expectedLabel = i18n.t("common.ipAllowListUseMyIp");
      const button = screen.getByRole("button", { name: expectedLabel });
      await user.click(button);

      expect(
        screen.getByRole("textbox", { name: "New CIDR block" }),
      ).toHaveValue("203.0.113.4/32");
      expect(
        screen.getByRole("textbox", { name: "New rule description" }),
      ).toHaveValue(VIEWER.description);
      expect(
        screen.queryByRole("button", { name: expectedLabel }),
      ).not.toBeInTheDocument();
    },
  );
});
