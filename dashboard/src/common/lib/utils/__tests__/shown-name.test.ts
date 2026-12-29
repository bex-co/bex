import { describe, expect, it } from "vitest";
import { quotedName, shownName } from "@/common/lib/utils/shown-name";

describe("shownName", () => {
  it.each(["web", " parity-probe ", "名前", "🚀", "<b>x</b>", "a\nb"])(
    "shows %j as typed",
    (name) => {
      expect(shownName(name, "srv-1")).toBe(name);
      expect(quotedName(name)).toBe(name);
    },
  );

  it.each([" ", "\t\n", "\u001b", "\u200b\u2060", "\u3000"])(
    "shows the id for %j, of which nothing can be seen",
    (name) => {
      expect(shownName(name, "srv-1")).toBe("srv-1");
      expect(quotedName(name)).toBe(`"${name}"`);
    },
  );

  it("shows the id while there is no name, and nothing without one", () => {
    expect(shownName(undefined, "srv-1")).toBe("srv-1");
    expect(shownName(null, null)).toBe("");
  });
});
