import { useState } from "react";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import { CreateEnvVarEditor } from "../create-env-var-editor";
import { CreateSecretFileEditor } from "../create-secret-file-editor";
import type {
  EnvVarEntry,
  SecretFileEntry,
} from "@/features/services/hooks/use-create-service";
import { press } from "@/test/press";

function Harness({
  initial,
  onRows,
}: {
  initial: EnvVarEntry[];
  onRows: (rows: EnvVarEntry[]) => void;
}) {
  const [rows, setRows] = useState(initial);
  return (
    <CreateEnvVarEditor
      rows={rows}
      onChange={(next) => {
        setRows(next);
        onRows(next);
      }}
    />
  );
}

// w4/m739: the create wizard's card reads and checks a .env as Render's does.
describe("CreateEnvVarEditor as Render's card", () => {
  it("turns a .env pasted into the empty row's Key into one row per variable", async () => {
    const onRows = vi.fn();
    const user = userEvent.setup();
    render(<Harness initial={[]} onRows={onRows} />);
    await user.click(screen.getByRole("textbox", { name: /key/i }));
    await user.paste('A=1\nB="C:\\Users\\me"\nset C=3');

    expect(onRows).toHaveBeenLastCalledWith([
      { key: "A", value: "1" },
      { key: "B", value: "C:\\Users\\me" },
      { key: "C", value: "3" },
    ]);
    expect(screen.getAllByRole("textbox", { name: /key/i })).toHaveLength(3);
  });

  // w4/772: the variables take the pasted row's place and are added after
  // the others, a key the card holds included, which then reads as a repeat.
  it("replaces a filled row a .env is pasted into, adding a held key as a repeat", async () => {
    const onRows = vi.fn();
    const user = userEvent.setup();
    render(
      <Harness
        initial={[
          { key: "KEEP", value: "k" },
          { key: "TYPED", value: "t" },
          { key: "", value: "" },
        ]}
        onRows={onRows}
      />,
    );
    const keys = screen.getAllByRole("textbox", { name: /key/i });
    await user.click(keys[1]);
    await user.paste("KEEP=updated\nNEW=n");

    expect(onRows).toHaveBeenLastCalledWith([
      { key: "KEEP", value: "k" },
      { key: "", value: "" },
      { key: "KEEP", value: "updated" },
      { key: "NEW", value: "n" },
    ]);
    expect(screen.getByRole("alert")).toHaveTextContent(
      'Duplicate key "KEEP" is not allowed.',
    );
    const after = screen.getAllByRole("textbox", { name: /key/i });
    expect(after[0]).toHaveAttribute("aria-invalid", "false");
    expect(after[2]).toHaveAttribute("aria-invalid", "true");
  });

  // w4/772: Render's import drops the rows nothing was typed into, then adds
  // every variable, a key the card holds and one the file repeats included.
  it("imports every variable as a row of its own after dropping the blank rows", async () => {
    const onRows = vi.fn();
    const user = userEvent.setup();
    render(
      <Harness
        initial={[
          { key: "A", value: "1" },
          { key: "", value: "" },
          { key: "", value: "kept" },
        ]}
        onRows={onRows}
      />,
    );
    await user.click(screen.getByRole("button", { name: "Import from .env" }));
    await user.click(screen.getByRole("textbox", { name: "Dotenv contents" }));
    await user.paste("A=2\nB=1\nB=2");
    await user.click(screen.getByRole("button", { name: "Add variables" }));

    expect(onRows).toHaveBeenLastCalledWith([
      { key: "A", value: "1" },
      { key: "", value: "kept" },
      { key: "A", value: "2" },
      { key: "B", value: "1" },
      { key: "B", value: "2" },
    ]);
    expect(
      screen.getAllByRole("alert").map((alert) => alert.textContent),
    ).toEqual([
      "Required",
      'Duplicate key "A" is not allowed.',
      'Duplicate key "B" is not allowed.',
    ]);
  });

  // w4/771 left a value typed under no key out of the create; Render's form
  // says Required (w4/772).
  it("says Required for a value with no key, and nothing for a blank row", () => {
    render(
      <CreateEnvVarEditor
        rows={[
          { key: "", value: "" },
          { key: "", value: "typed" },
        ]}
        onChange={() => {}}
      />,
    );
    expect(
      screen.getAllByRole("alert").map((alert) => alert.textContent),
    ).toEqual(["Required"]);
    const keys = screen.getAllByRole("textbox", { name: /key/i });
    expect(keys[0]).toHaveAttribute("aria-invalid", "false");
    expect(keys[1]).toHaveAttribute("aria-invalid", "true");
  });

  // w4/776: once the create was submitted, a blank key beside other rows is
  // Required too, as Render's `key-required` test says; a lone one is not.
  it("says Required for a blank key beside other rows once submitted", () => {
    const rows = [
      { key: "A", value: "1" },
      { key: "", value: "" },
    ];
    const { rerender } = render(
      <CreateEnvVarEditor rows={rows} onChange={() => {}} />,
    );
    expect(screen.queryByRole("alert")).toBeNull();

    rerender(
      <CreateEnvVarEditor rows={rows} onChange={() => {}} showRequired />,
    );
    expect(screen.getByRole("alert")).toHaveTextContent(/^Required$/);
    expect(screen.getAllByRole("textbox", { name: /key/i })[1]).toHaveAttribute(
      "aria-invalid",
      "true",
    );

    rerender(
      <CreateEnvVarEditor
        rows={[{ key: "", value: "" }]}
        onChange={() => {}}
        showRequired
      />,
    );
    expect(screen.queryByRole("alert")).toBeNull();
    rerender(<CreateEnvVarEditor rows={[]} onChange={() => {}} showRequired />);
    expect(screen.queryByRole("alert")).toBeNull();
  });

  it.each([
    ["1FOO", "x", /must not start with a digit/],
    ["_", "x", /single underscore or single period/],
    [".", "x", /single underscore or single period/],
    ["SPACES", "  ", /Value cannot be only whitespace/],
    ["NUL", "a\u0000b", /Value cannot contain null bytes/],
  ])("refuses %j = %j with Render's message", (key, value, message) => {
    render(<CreateEnvVarEditor rows={[{ key, value }]} onChange={() => {}} />);
    expect(screen.getByRole("alert")).toHaveTextContent(message);
  });

  it("accepts a dotted key", () => {
    render(
      <CreateEnvVarEditor
        rows={[{ key: "app.config.key", value: "x" }]}
        onChange={() => {}}
      />,
    );
    expect(screen.queryByRole("alert")).toBeNull();
  });

  // w4/771: a repeated key names itself, in Render's words, a variable's and
  // a secret file's alike. Render marks each repeat, not the first row with
  // the name (w4/772).
  it("names a repeated key on the repeat", () => {
    render(
      <CreateEnvVarEditor
        rows={[
          { key: "TOKEN", value: "a" },
          { key: "TOKEN", value: "b" },
        ]}
        onChange={() => {}}
      />,
    );
    expect(
      screen.getAllByRole("alert").map((alert) => alert.textContent),
    ).toEqual(['Duplicate key "TOKEN" is not allowed.']);
    const keys = screen.getAllByRole("textbox", { name: /key/i });
    expect(keys[0]).toHaveAttribute("aria-invalid", "false");
    expect(keys[1]).toHaveAttribute("aria-invalid", "true");
  });

  it("names a repeated secret file name on the repeat", () => {
    render(
      <CreateSecretFileEditor
        rows={[
          { name: "cert.pem", content: "a" },
          { name: "cert.pem", content: "b" },
        ]}
        onChange={() => {}}
        access="default"
      />,
    );
    expect(
      screen.getAllByRole("alert").map((alert) => alert.textContent),
    ).toEqual(['Duplicate key "cert.pem" is not allowed.']);
    const names = screen.getAllByRole("textbox", { name: /file name/i });
    expect(names[0]).toHaveAttribute("aria-invalid", "false");
    expect(names[1]).toHaveAttribute("aria-invalid", "true");
  });

  it("says Required for a secret file's contents with no name", () => {
    render(
      <CreateSecretFileEditor
        rows={[
          { name: "", content: "" },
          { name: "", content: "pem" },
        ]}
        onChange={() => {}}
        access="default"
      />,
    );
    expect(
      screen.getAllByRole("alert").map((alert) => alert.textContent),
    ).toEqual(["Required"]);
  });

  it("generates Render's 32-character lowercase hex value into the row", async () => {
    const onRows = vi.fn();
    const user = userEvent.setup();
    render(
      <Harness initial={[{ key: "SECRET_KEY", value: "" }]} onRows={onRows} />,
    );
    await user.click(
      screen.getByRole("button", { name: "Generate value for variable 1" }),
    );
    const value = (
      screen.getByRole("textbox", {
        name: "Variable 1 value",
      }) as HTMLTextAreaElement
    ).value;
    expect(value).toMatch(/^[0-9a-f]{32}$/);
    expect(onRows).toHaveBeenLastCalledWith([{ key: "SECRET_KEY", value }]);
  });

  it("refuses a secret file named 1.txt with Render's message", () => {
    render(
      <CreateSecretFileEditor
        rows={[{ name: "1.txt", content: "x" }]}
        onChange={() => {}}
        access="default"
      />,
    );
    expect(screen.getByRole("alert")).toHaveTextContent(
      "must start with a letter or '.'",
    );
  });
});

// Render's Key field takes the focus as its row is added, and its Secret File
// dialog opens on the Filename, whatever the press was made with
// (NewEnvVarsArray-CHYd70NG.js, read 2027-01-01).
describe("Add goes on in the row it adds (w3-routine/375)", () => {
  function FilesHarness() {
    const [rows, setRows] = useState<SecretFileEntry[]>([
      { name: "cert.pem", content: "pem" },
    ]);
    return (
      <CreateSecretFileEditor rows={rows} onChange={setRows} access="default" />
    );
  }

  it.each(["keyboard", "mouse"])("by %s", async (by) => {
    const user = userEvent.setup();
    render(
      <>
        <Harness initial={[]} onRows={() => {}} />
        <FilesHarness />
      </>,
    );
    for (const [add, field] of [
      ["Add Variable", "Variable 2 key"],
      ["Add Variable", "Variable 3 key"],
      ["Add Secret File", "File name for secret file 2"],
    ]) {
      const button = screen.getByRole("button", { name: add });
      await (by === "mouse" ? user.click(button) : press(user, button));
      expect(screen.getByRole("textbox", { name: field })).toHaveFocus();
    }
  });
});
