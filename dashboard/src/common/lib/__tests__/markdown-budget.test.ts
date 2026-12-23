import { describe, expect, it } from "vitest";
import {
  MAX_CONTAINER_MARKERS,
  MAX_MARKDOWN_CHARS,
  MAX_TREE_DEPTH,
  MAX_TREE_NODES,
  markdownFitsBudget,
  markdownTreeFitsBudget,
} from "../markdown-budget";

const repeat = (unit: string, chars: number) =>
  unit.repeat(Math.max(1, Math.floor(chars / unit.length)));

// Shapes whose parse time grows faster than their length, or whose tree
// nests deep enough to overflow the stack: cmark's pathological suite plus
// the container and lazy-line shapes micromark re-walks.
const costly: [string, (chars: number) => string][] = [
  ["list markers nested on one line", (n) => "- ".repeat(n / 2) + "a"],
  ["blockquote markers nested on one line", (n) => ">".repeat(n) + "a"],
  [
    "emphasis runs around one word",
    (n) => "*".repeat(n / 2) + "a" + "*".repeat(n / 2),
  ],
  [
    "nested strong and emphasis",
    (n) => repeat("*a **a ", n / 2) + "b" + repeat(" a** a*", n / 2),
  ],
  ["emphasis closers with no openers", (n) => repeat("a_ ", n)],
  ["mismatched emphasis delimiters", (n) => repeat("*a_ ", n)],
  ["link closers with no openers", (n) => repeat("a]", n)],
  ["link openers with no closers", (n) => repeat("[a", n)],
  ["nested brackets", (n) => "[".repeat(n / 2) + "a" + "]".repeat(n / 2)],
  ["nested images", (n) => repeat("![a", n / 2) + repeat("](b)", n / 2)],
  ["a link and a stray bracket, repeated", (n) => repeat("[a](b) ]", n)],
  ["unclosed link destinations", (n) => repeat("[a](<b", n)],
  ["footnote calls with no definition", (n) => repeat("[^a]", n)],
  ["lazy continuation lines", (n) => "> a\n" + repeat("b\n", n)],
  ["one-line list items", (n) => repeat("- a\n", n)],
  ["nested raw HTML", (n) => repeat("<div>", n)],
];

const agentMessage = `## Changes in \`lego/backend\`

I updated **three files** and ran the suite. See [the PR](https://github.com/example/repo/pull/12) for details; the _key_ change is in \`service.go\`.

- Added \`MaxBytes\` to the **limits** table
- Renamed \`foo_bar\` to \`fooBar\` in [api.go](https://example.com/a)
  - a nested item with *emphasis*
- Fixed the test

\`\`\`go
func main() {
	if err := run(os.Args[1:]); err != nil {
		os.Exit(1)
	}
}
\`\`\`

| File | Lines | Status |
| --- | --- | --- |
| service.go | 120 | **changed** |

> Note: the migration runs on deploy.

`;

const codeLine = "\tif err := run(ctx, os.Args[1:]); err != nil {\n";
const pathological = "[".repeat(8_000) + "a" + "]".repeat(8_000);

describe("markdownFitsBudget", () => {
  it.each(costly)(
    "refuses text whose cost outgrows its length: %s",
    (_name, build) => {
      expect(markdownFitsBudget(build(16_000))).toBe(false);
      expect(markdownFitsBudget(build(60_000))).toBe(false);
    },
  );

  it("refuses text longer than the size cap", () => {
    expect(markdownFitsBudget("a".repeat(MAX_MARKDOWN_CHARS))).toBe(true);
    expect(markdownFitsBudget("a".repeat(MAX_MARKDOWN_CHARS + 1))).toBe(false);
  });

  it("allows a few container markers on a line, not many", () => {
    const quote = (depth: number) => "> ".repeat(depth) + "a";
    expect(markdownFitsBudget(quote(MAX_CONTAINER_MARKERS))).toBe(true);
    expect(markdownFitsBudget(quote(MAX_CONTAINER_MARKERS + 1))).toBe(false);
  });

  it("accepts an ordinary agent message of 20 KB", () => {
    expect(markdownFitsBudget(repeat(agentMessage, 20_000))).toBe(true);
  });

  it("accepts 60 KB of prose", () => {
    const paragraph =
      "The service restarts when its health check fails three times in a row, and the timeline shows the event.\n\n";
    expect(markdownFitsBudget(repeat(paragraph, 60_000))).toBe(true);
  });

  it("costs a fenced code block's lines as code, not as Markdown", () => {
    const code = repeat(codeLine, 48_000);
    expect(markdownFitsBudget("```go\n" + code + "```\n")).toBe(true);
    expect(markdownFitsBudget("~~~\n" + code)).toBe(true);
    expect(markdownFitsBudget(code)).toBe(false);
    expect(markdownFitsBudget("```\n" + pathological + "\n```")).toBe(true);
  });

  it("costs the text after a fence's close as Markdown", () => {
    expect(markdownFitsBudget("```\ncode\n```\n" + pathological)).toBe(false);
    expect(markdownFitsBudget("````\n```\n````\n" + pathological)).toBe(false);
    expect(markdownFitsBudget("~~~\n~~~\n" + pathological)).toBe(false);
  });

  it.each([
    ["inside raw HTML", "<!--\n\n```\n\n-->\n\n"],
    ["after a raw HTML block", "<div>\n\n</div>\n\n```\n"],
    ["indented inside a list item", "- a\n\n  ```\n"],
    ["inside a blockquote", "> ```\n"],
    ["with a backtick in its info string", "``` a`b\n"],
  ])("costs the lines after a fence %s as Markdown", (_name, head) => {
    expect(markdownFitsBudget(head + pathological)).toBe(false);
  });

  it("splits lines at every Markdown line ending", () => {
    // Read as one line, each would be a tilde fence that never closes.
    expect(markdownFitsBudget("~~~\rcode\r~~~\r" + pathological)).toBe(false);
    expect(markdownFitsBudget("~~~\r\ncode\r\n~~~\r\n" + pathological)).toBe(
      false,
    );
  });
});

interface Node {
  type: string;
  children?: Node[];
}

const cells = (count: number): Node[] =>
  Array.from({ length: count }, () => ({ type: "tableCell", children: [] }));

const table = (columns: number, rows: number, cellsPerRow: number): Node => ({
  type: "root",
  children: [
    {
      type: "table",
      children: [
        { type: "tableRow", children: cells(columns) },
        ...Array.from({ length: rows }, () => ({
          type: "tableRow",
          children: cells(cellsPerRow),
        })),
      ],
    },
  ],
});

const chain = (depth: number): Node => {
  let node: Node = { type: "text" };
  for (let level = 0; level < depth; level++) {
    node = { type: "blockquote", children: [node] };
  }
  return node;
};

describe("markdownTreeFitsBudget", () => {
  it("accepts a full table and refuses a wide header over many short rows", () => {
    expect(markdownTreeFitsBudget(table(10, 200, 10))).toBe(true);
    // Each short row renders as many cells as the header has.
    expect(markdownTreeFitsBudget(table(200, 200, 1))).toBe(false);
  });

  it("refuses a tree deeper than the cap", () => {
    expect(markdownTreeFitsBudget(chain(MAX_TREE_DEPTH))).toBe(true);
    expect(markdownTreeFitsBudget(chain(MAX_TREE_DEPTH + 1))).toBe(false);
  });

  it("refuses a tree with more nodes than the cap", () => {
    const root = (count: number): Node => ({
      type: "root",
      children: Array.from({ length: count }, () => ({ type: "text" })),
    });
    expect(markdownTreeFitsBudget(root(MAX_TREE_NODES - 1))).toBe(true);
    expect(markdownTreeFitsBudget(root(MAX_TREE_NODES))).toBe(false);
  });
});
