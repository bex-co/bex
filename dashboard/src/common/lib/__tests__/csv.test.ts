import { describe, expect, it } from "vitest";
import { csvTextField, quoteCsvField } from "@/common/lib/csv";

describe("quoteCsvField", () => {
  it.each([
    ["plain", "plain"],
    ["", ""],
    ["-1.50", "-1.50"],
    ['a, "b"', '"a, ""b"""'],
    ["line1\nline2", '"line1\nline2"'],
    ["line1\rline2", '"line1\rline2"'],
  ])("writes %j as RFC 4180 does", (value, field) => {
    expect(quoteCsvField(value)).toBe(field);
  });
});

describe("csvTextField", () => {
  it.each(["=", "+", "-", "@", "\t"])(
    "keeps text led by %j as text",
    (lead) => {
      expect(csvTextField(`${lead}1`)).toBe(`'${lead}1`);
    },
  );

  it("quotes after it prefixes", () => {
    expect(csvTextField('=F("a","b")')).toBe(`"'=F(""a"",""b"")"`);
    expect(csvTextField("\r1")).toBe(`"'\r1"`);
    expect(csvTextField("\n=1")).toBe(`"'\n=1"`);
  });

  it("changes no other text", () => {
    for (const value of ["", "web", "my-api", "a=b", "me@example.com", "'x'"]) {
      expect(csvTextField(value)).toBe(value);
    }
  });
});
