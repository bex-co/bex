import { useState } from "react";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import { CreateEnvVarEditor } from "../create-env-var-editor";
import { CreateSecretFileEditor } from "../create-secret-file-editor";
import type { EnvVarEntry } from "@/features/services/hooks/use-create-service";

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

  it("replaces a filled row a .env is pasted into, keeping the others", async () => {
    const onRows = vi.fn();
    const user = userEvent.setup();
    render(
      <Harness
        initial={[
          { key: "KEEP", value: "k" },
          { key: "TYPED", value: "t" },
        ]}
        onRows={onRows}
      />,
    );
    const keys = screen.getAllByRole("textbox", { name: /key/i });
    await user.click(keys[1]);
    await user.paste("KEEP=updated\nNEW=n");

    expect(onRows).toHaveBeenLastCalledWith([
      { key: "KEEP", value: "updated" },
      { key: "NEW", value: "n" },
    ]);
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
  // a secret file's alike.
  it("names a repeated key on each of its rows", () => {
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
    ).toEqual([
      'Duplicate key "TOKEN" is not allowed.',
      'Duplicate key "TOKEN" is not allowed.',
    ]);
  });

  it("names a repeated secret file name on each of its rows", () => {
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
    ).toEqual([
      'Duplicate key "cert.pem" is not allowed.',
      'Duplicate key "cert.pem" is not allowed.',
    ]);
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
