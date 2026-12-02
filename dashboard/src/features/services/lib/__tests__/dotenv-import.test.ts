import type { ClipboardEvent } from "react";
import { describe, expect, it, vi } from "vitest";
import { parseDotenv, takeDotenvPaste } from "../dotenv-import";

const pairs = (text: string) =>
  parseDotenv(text).map(({ key, value }) => [key, value]);

// Each case is what Render's editor parser makes of the line (its chunk
// `evcommon-*.js`, read 2026-12-01; w4/m739). `env-round-trip.test.ts` checks
// the port against Render's own code on generated text.
describe("parseDotenv", () => {
  it("keeps a backslash that is not one of Render's four escapes", () => {
    expect(pairs('KEY="C:\\Users\\me"')).toEqual([["KEY", "C:\\Users\\me"]]);
    expect(pairs('PATTERN="^\\d+$"')).toEqual([["PATTERN", "^\\d+$"]]);
    expect(pairs('TAB="a\\tb"')).toEqual([["TAB", "a\\tb"]]);
  });

  it("decodes \\n, \\r, \\\" and \\\\ inside double quotes only", () => {
    expect(pairs('A="one\\ntwo\\r\\"q\\" \\\\ end"')).toEqual([
      ["A", 'one\ntwo\r"q" \\ end'],
    ]);
    expect(pairs("B='one\\ntwo'")).toEqual([["B", "one\\ntwo"]]);
    expect(pairs("C=`one\\ntwo`")).toEqual([["C", "one\\ntwo"]]);
    expect(pairs("D=one\\ntwo")).toEqual([["D", "one\\ntwo"]]);
  });

  it("reads export and set prefixes, KEY: value, and ends an unquoted value at #", () => {
    expect(pairs("export A=1\nset B=2\nC: 3\nD=x#y\nE=plain # note")).toEqual(
      [
        ["A", "1"],
        ["B", "2"],
        ["C", "3"],
        ["D", "x"],
        ["E", "plain"],
      ],
    );
  });

  it("keeps = and : inside a value, and spaces between its words", () => {
    expect(pairs("A=left=right\nURL: https://x.test:8080/a\nB = a b ")).toEqual(
      [
        ["A", "left=right"],
        ["URL", "https://x.test:8080/a"],
        ["B", "a b"],
      ],
    );
  });

  it("skips a line it cannot read and keeps the rest", () => {
    expect(
      pairs("# comment\nnot an assignment\nBAD KEY=x\nR:x\nOK=1\r\nNEXT=2"),
    ).toEqual([
      ["OK", "1"],
      ["NEXT", "2"],
    ]);
  });

  it("parses to nothing when no line is an assignment", () => {
    expect(parseDotenv("just words\n# a comment\n")).toEqual([]);
    expect(parseDotenv("")).toEqual([]);
  });

  it("returns every assignment in file order, a repeated key each time", () => {
    expect(pairs("A=first\nB=b\nA=second")).toEqual([
      ["A", "first"],
      ["B", "b"],
      ["A", "second"],
    ]);
  });

  it("returns a key Render's editor then refuses, for the row to say so", () => {
    expect(pairs("1FOO=bar\n_=x\n.=y")).toEqual([
      ["1FOO", "bar"],
      ["_", "x"],
      [".", "y"],
    ]);
  });

  it("keeps a multi-line quoted value with its line breaks", () => {
    const text = [
      'QA_PEM="-----BEGIN KEY-----',
      "MIIBOgIBAAJBAKj",
      '-----END KEY-----"',
      "QA_SINGLE='line one",
      "  line two'",
      "QA_BT=`it's \"both\"`",
      "QA_AFTER=1",
    ].join("\r\n");
    expect(pairs(text)).toEqual([
      ["QA_PEM", "-----BEGIN KEY-----\nMIIBOgIBAAJBAKj\n-----END KEY-----"],
      ["QA_SINGLE", "line one\n  line two"],
      ["QA_BT", 'it\'s "both"'],
      ["QA_AFTER", "1"],
    ]);
  });

  it("reads an empty assignment as an empty value without taking the next line", () => {
    expect(pairs("A=\nB=2\nC=''")).toEqual([
      ["A", ""],
      ["B", "2"],
      ["C", ""],
    ]);
  });

  it("parses the same text the same way twice", () => {
    const text = "A=1\nB='two'\n";
    expect(parseDotenv(text)).toEqual(parseDotenv(text));
  });
});

function pasteEvent(text: string) {
  const preventDefault = vi.fn();
  const event = {
    clipboardData: { getData: () => text },
    preventDefault,
  } as unknown as ClipboardEvent<HTMLInputElement>;
  return { event, preventDefault };
}

describe("takeDotenvPaste", () => {
  it("takes over a paste holding assignments and returns them", () => {
    const { event, preventDefault } = pasteEvent("A=1\nB=2\nC=3");
    expect(takeDotenvPaste(event)).toEqual([
      { key: "A", value: "1" },
      { key: "B", value: "2" },
      { key: "C", value: "3" },
    ]);
    expect(preventDefault).toHaveBeenCalled();
  });

  it("lets a plain key name paste as usual", () => {
    const { event, preventDefault } = pasteEvent("DATABASE_URL");
    expect(takeDotenvPaste(event)).toEqual([]);
    expect(preventDefault).not.toHaveBeenCalled();
  });
});
