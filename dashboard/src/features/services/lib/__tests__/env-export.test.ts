import { describe, expect, it } from "vitest";
import { formatEnvExport } from "../env-export";

// Render's Export writes each line with its formatter (w4/m739);
// `env-round-trip.test.ts` checks the port against Render's own code.
describe("formatEnvExport", () => {
  it("writes a simple value bare and an empty one as KEY=", () => {
    expect(
      formatEnvExport([
        { key: "PORT", value: "8080" },
        { key: "EMPTY", value: "" },
        { key: "URL", value: "https://x.test/a?b=c" },
      ]),
    ).toBe('EMPTY=\nPORT=8080\nURL="https://x.test/a?b=c"');
  });

  it("quotes as Render does: double, then single, then backtick, then escaped", () => {
    expect(
      formatEnvExport([
        { key: "A", value: "two words" },
        { key: "B", value: 'say "hi"' },
        { key: "C", value: "C:\\Users\\me" },
        { key: "D", value: "it's \"both\"" },
        { key: "E", value: "it's \"all\" `three` \\" },
        { key: "F", value: "line\r\nbreak \\ \"q\"" },
        { key: "G", value: "line one\nline two" },
      ]),
    ).toBe(
      [
        'A="two words"',
        "B='say \"hi\"'",
        "C='C:\\Users\\me'",
        'D=`it\'s "both"`',
        'E="it\'s \\"all\\" `three` \\\\"',
        'F="line\\r\nbreak \\\\ \\"q\\""',
        'G="line one\nline two"',
      ].join("\n"),
    );
  });

  it("sorts keys as Render's comparator does, numbers by value", () => {
    expect(
      formatEnvExport([
        { key: "KEY_10", value: "c" },
        { key: "KEY_2", value: "b" },
        { key: "KEY_1", value: "a" },
      ]),
    ).toBe("KEY_1=a\nKEY_2=b\nKEY_10=c");
  });

  it("renders an empty environment as an empty file", () => {
    expect(formatEnvExport([])).toBe("");
  });
});
