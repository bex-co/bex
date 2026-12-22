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
