import { render } from "@testing-library/react";
import { expect, it } from "vitest";
import "@/i18n/init";
import { JoinSentence } from "../join-sentence";

it.each(["signUp", "signIn"] as const)(
  "shows the workspace's name as the text it is (%s)",
  (action) => {
    const name = "<b>Acme</b> & <0>co</0>";
    const { container } = render(<JoinSentence action={action} name={name} />);
    const marks = container.querySelectorAll("strong");
    expect(marks).toHaveLength(1);
    expect(marks[0].textContent).toBe(name);
  },
);

// w28-routine/008: `break-words` would replace the body's `overflow-wrap:
// anywhere`, and a long name then widens the page past a phone's screen.
it("lets a long name wrap anywhere", () => {
  const { container } = render(<JoinSentence action="signIn" name="Acme" />);
  expect(container.querySelector("strong")).not.toHaveClass("break-words");
});
