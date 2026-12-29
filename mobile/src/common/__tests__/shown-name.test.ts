import { shownName } from "../shown-name";

describe("shownName", () => {
  it("shows a name as typed", () => {
    for (const name of ["web", " parity-probe ", "名前", "a\nb"]) {
      expect(shownName(name, "srv-1")).toBe(name);
    }
  });

  it("shows the id where nothing of the name can be seen", () => {
    for (const name of [" ", "\t\n", "\u001b", "\u200b\u2060", "", null]) {
      expect(shownName(name, "srv-1")).toBe("srv-1");
    }
  });

  it("answers a string without an id", () => {
    expect(shownName(null, undefined)).toBe("");
  });
});
