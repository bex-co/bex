import { useState } from "react";
import { describe, expect, it } from "vitest";
import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { EmailChipsInput } from "@/common/components/email-chips-input";
import { addEmails, splitEmails } from "@/common/lib/utils/email";

/** The field as a dialog holds it: the chips and the typed text in state. */
function Field({ initial = [] }: { initial?: string[] }) {
  const [emails, setEmails] = useState<string[]>(initial);
  const [draft, setDraft] = useState("");
  return (
    <>
      <label htmlFor="emails">Email address</label>
      <EmailChipsInput
        id="emails"
        emails={emails}
        onEmailsChange={setEmails}
        draft={draft}
        onDraftChange={setDraft}
        placeholder="sara@example.com, tom@example.com, …"
      />
      <output data-testid="emails">{emails.join("|")}</output>
      <button type="button">elsewhere</button>
    </>
  );
}

function setup(initial?: string[]) {
  const user = userEvent.setup();
  render(<Field initial={initial} />);
  const input = screen.getByLabelText("Email address");
  const chips = () => screen.getByTestId("emails").textContent;
  return { user, input, chips };
}

describe("splitEmails / addEmails", () => {
  it("splits on commas and any whitespace, dropping empties", () => {
    expect(splitEmails(" a@x.com,b@y.com ;\n c@z.com\t,, ")).toEqual([
      "a@x.com",
      "b@y.com",
      ";",
      "c@z.com",
    ]);
    expect(splitEmails("  ,  ")).toEqual([]);
  });

  it("appends only addresses not already there, case-insensitively", () => {
    expect(
      addEmails(["Ada@example.com"], ["ada@EXAMPLE.com", "bob@example.com"]),
    ).toEqual(["Ada@example.com", "bob@example.com"]);
    expect(addEmails([], ["a@x.com", "a@x.com"])).toEqual(["a@x.com"]);
  });
});

describe("EmailChipsInput", () => {
  it("is the field its label names, with Render's placeholder until a chip is in", async () => {
    const { user, input } = setup();
    expect(input).toHaveAttribute(
      "placeholder",
      "sara@example.com, tom@example.com, …",
    );
    await user.type(input, "ada@example.com,");
    expect(input).not.toHaveAttribute("placeholder");
  });

  it("makes a chip at a typed comma or space, keeping what follows typed", async () => {
    const { user, input, chips } = setup();
    await user.type(input, "ada@example.com, bob@example.com tom");
    expect(chips()).toBe("ada@example.com|bob@example.com");
    expect(input).toHaveValue("tom");
  });

  it("makes the typed text a chip on Enter, and on leaving the field", async () => {
    const { user, input, chips } = setup();
    await user.type(input, "ada@example.com{Enter}");
    expect(chips()).toBe("ada@example.com");
    expect(input).toHaveValue("");

    await user.type(input, "bob@example.com");
    await user.click(screen.getByRole("button", { name: "elsewhere" }));
    expect(chips()).toBe("ada@example.com|bob@example.com");
  });

  it("splits a pasted list into a chip per address, the last one too", async () => {
    const { user, input, chips } = setup();
    await user.click(input);
    await user.paste("ada@example.com, bob@example.com\ncarol@example.com");
    expect(chips()).toBe("ada@example.com|bob@example.com|carol@example.com");
    expect(input).toHaveValue("");
  });

  it("keeps a repeated address once", async () => {
    const { user, input, chips } = setup();
    await user.type(input, "ada@example.com, ADA@example.com,");
    expect(chips()).toBe("ada@example.com");
  });

  it("keeps a malformed address as a chip marked invalid", async () => {
    const { user, input } = setup();
    await user.type(input, "ada@example.com, not-an-email,");
    expect(screen.getByText("not-an-email")).toHaveTextContent(
      "not-an-email (not a valid email address)",
    );
    expect(screen.getByText("ada@example.com")).not.toHaveTextContent(
      /not a valid/,
    );
    expect(input).toHaveAttribute("aria-invalid", "true");
  });

  it("removes a chip by its labelled button, and the last one by Backspace", async () => {
    const { user, input, chips } = setup([
      "ada@example.com",
      "bob@example.com",
      "carol@example.com",
    ]);
    expect(input).toHaveAttribute("aria-invalid", "false");

    await user.click(
      screen.getByRole("button", { name: "Remove bob@example.com" }),
    );
    expect(chips()).toBe("ada@example.com|carol@example.com");
    expect(input).toHaveFocus();

    await user.keyboard("{Backspace}");
    expect(chips()).toBe("ada@example.com");
    // Backspace edits typed text before it takes a chip.
    await user.type(input, "x{Backspace}");
    expect(chips()).toBe("ada@example.com");
  });

  it("names each chip's address in full", () => {
    setup(["a-very-long-address-for-a-narrow-phone@example.com"]);
    const chip = screen.getByTitle(
      "a-very-long-address-for-a-narrow-phone@example.com",
    );
    expect(chip).toHaveClass("truncate");
    expect(
      within(chip.parentElement as HTMLElement).getByRole("button"),
    ).toHaveAccessibleName(
      "Remove a-very-long-address-for-a-narrow-phone@example.com",
    );
  });
});
