import { useState } from "react";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { expect, it } from "vitest";
import { CreateTextField } from "@/common/components/create-text-field";

// An <input> turns a pasted line break into nothing (w3-routine/304).
it("a command field keeps a paste's line breaks, and Enter adds none", async () => {
  function Field() {
    const [value, setValue] = useState("");
    return (
      <CreateTextField
        id="command"
        label="Docker Command"
        command
        value={value}
        onChange={setValue}
      />
    );
  }
  const user = userEvent.setup();
  render(<Field />);
  const field = screen.getByRole("textbox", { name: "Docker Command" });
  await user.click(field);
  await user.paste("set -e\n./serve");
  await user.keyboard("{Enter}");
  expect(field).toHaveValue("set -e\n./serve");
  await user.keyboard("{Shift>}{Enter}{/Shift}wait");
  expect(field).toHaveValue("set -e\n./serve\nwait");
});
