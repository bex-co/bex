import { describe, expect, it } from "vitest";
import { render } from "@testing-library/react";
import { withNodes } from "@/common/lib/i18n-placeholder";

describe("withNodes", () => {
  const nodes = { name: <a href="/web">web</a>, project: <b>shop</b> };

  it.each([
    ["Moved {name} out of {project}.", "Moved web out of shop."],
    // Another language's order, with a placeholder at each end.
    ["{project} no longer holds {name}", "shop no longer holds web"],
  ])("puts each node where %j has its placeholder", (sentence, text) => {
    const { container } = render(
      withNodes(nodes, ({ name, project }) =>
        sentence.replace("{name}", name).replace("{project}", project),
      ),
    );
    expect(container).toHaveTextContent(new RegExp(`^${text}$`));
    expect(container.querySelector("a")).toHaveTextContent("web");
    expect(container.querySelector("b")).toHaveTextContent("shop");
  });
});
