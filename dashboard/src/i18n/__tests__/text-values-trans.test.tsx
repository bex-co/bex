import { render } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import "@/i18n/init";
import { TextValuesTrans } from "@/i18n/text-values-trans";

const BOLD = { b: <strong /> };

function joined(name: string) {
  const { container } = render(
    <TextValuesTrans
      i18nKey="invites.joinedTitle"
      values={{ name }}
      components={BOLD}
    />,
  );
  return container;
}

describe("TextValuesTrans", () => {
  it.each([
    '<b className="fixed inset-0">Acme</b>',
    "<0>Acme</0>",
    "<strong>Acme</strong>",
  ])("shows a value with tags as the text it is: %s", (name) => {
    const container = joined(name);
    const marks = container.querySelectorAll("strong");
    expect(marks).toHaveLength(1);
    expect(marks[0].textContent).toBe(name);
    expect(container.querySelector(".fixed")).toBeNull();
  });

  it("shows quotes, ampersands and slashes as typed", () => {
    const name = `Tom & Jerry's "A/B" team`;
    expect(joined(name).querySelector("strong")?.textContent).toBe(name);
  });
});
