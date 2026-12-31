import { describe, expect, it } from "vitest";
import {
  htmlTreeFitsBudget,
  MAX_CONTAINER_MARKERS,
  MAX_HTML_NODES,
  MAX_MARKDOWN_CHARS,
  MAX_REFERENCE_CHARS,
  MAX_REOPENED_TAGS,
  MAX_TREE_DEPTH,
  MAX_TREE_NODES,
  markdownFitsBudget,
  markdownTreeFitsBudget,
  partsWithinBudget,
  rawHtmlFitsBudget,
} from "../markdown-budget";

const repeat = (unit: string, chars: number) =>
  unit.repeat(Math.max(1, Math.floor(chars / unit.length)));

// Each item is nested in the one above by its indentation.
const nestedList = (depth: number, indent = "  ", prefix = "") =>
  Array.from(
    { length: depth },
    (_, level) => `${prefix}${indent.repeat(level)}- a\n`,
  ).join("");

// Each note is nested in the one above, though all but the first are indented
// alike. The text ends inside the last one.
const nestedNotes = (depth: number) =>
  Array.from({ length: depth }, () => "[^a]: b\n").join("\n    ");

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
  ["marks inside a link's path", (n) => "https://a/" + ".".repeat(n) + "a"],
  ["marks inside a www link's path", (n) => "www.a/" + ",".repeat(n) + "a"],
  ["marks inside a link's domain", (n) => "https://a" + ".".repeat(n) + "a"],
  [
    "mixed marks inside a link",
    (n) => "https://a/" + repeat(".,:;?'\"", n) + "a",
  ],
  ["marks inside a link in brackets", (n) => "[www.a.b/" + "}".repeat(n) + "a"],
  ["dots inside a word", (n) => "a" + ".".repeat(n) + "a"],
  ["dashes inside a word", (n) => "a" + "-".repeat(n) + "a"],
  ["words after an open bracket", (n) => "[" + repeat("a ", n)],
  ["path segments after an open bracket", (n) => "[" + repeat("/h", n)],
  ["words after an open image", (n) => "a ![" + repeat("a,", n)],
  ["blank lines", (n) => "\n".repeat(n)],
  ["list items nested by indentation", (n) => nestedList(Math.sqrt(n) - 2)],
  [
    "list items nested by indentation in a quote",
    (n) => nestedList(Math.sqrt(n) - 3, "  ", "> "),
  ],
  ["list items nested by tabs", (n) => nestedList(Math.sqrt(2 * n) - 4, "\t")],
];

// The same, for shapes a few thousand characters of which are too many.
const costlyWhenShort: [string, string][] = [
  [
    "character references inside a link",
    "https://a/" + "&a;".repeat(3_300) + "a",
  ],
  ["links inside a link's domain", "_www.".repeat(300) + "a".repeat(9_000)],
  [
    "links and marks inside a link's domain",
    "_www.".repeat(300) + ".".repeat(1_400) + "a_b",
  ],
  ["marks before an address", ".".repeat(5_000) + "@" + "a".repeat(9_000)],
  ["strikethrough delimiters", "~-".repeat(1_900)],
  ["escaped backticks", "``\\".repeat(900) + "a ".repeat(4_000)],
  [
    "backtick runs of many lengths",
    Array.from({ length: 20 }, (_, i) => "`".repeat(i + 1) + "a").join("") +
      "a ".repeat(4_000),
  ],
  ["unclosed raw HTML", "<a ".repeat(250) + "a ".repeat(6_000)],
  ["nested footnotes", nestedNotes(440)],
  [
    "nested footnotes with a lazy line each",
    "[^a]: b\n|-- [ ] a\n\n    ".repeat(440),
  ],
  ["blank lines in nested footnotes", nestedNotes(90) + "\n".repeat(5_000)],
  ["lines in nested footnotes", nestedNotes(90) + "\n    a".repeat(700)],
  ["blank lines in a nested list", nestedList(60) + "\n".repeat(5_000)],
  [
    "indented blank lines in a nested list",
    nestedList(60) + (" ".repeat(200) + "\n").repeat(200),
  ],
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

  it.each(costlyWhenShort)(
    "refuses a short text whose cost outgrows its length: %s",
    (_name, text) => {
      expect(markdownFitsBudget(text)).toBe(false);
    },
  );

  // Each hides the bracket's own close from a plain search for `]`.
  it.each([
    ["an escape", "[a\\] "],
    ["a code span", "[a `]` "],
    ["raw HTML", '[a <b title="]"> '],
    ["a link's destination", "[a [b](c]d) "],
  ])("costs the words after a bracket left open by %s", (_name, open) => {
    const words = "a ".repeat(8_000);
    expect(markdownFitsBudget("[a] " + words)).toBe(true);
    expect(markdownFitsBudget(open + words)).toBe(false);
    expect(markdownFitsBudget(open + "\n\n" + words)).toBe(true);
  });

  it("costs a line for the containers it leaves open, not for closed ones", () => {
    const blankLines = "\n".repeat(5_000);
    for (const nested of [nestedNotes(60), nestedList(60)]) {
      expect(markdownFitsBudget(nested)).toBe(true);
      expect(markdownFitsBudget(nested + blankLines)).toBe(false);
      // Unindented, but it continues the paragraph above.
      expect(markdownFitsBudget(nested + "a\n" + blankLines)).toBe(false);
      expect(markdownFitsBudget(nested + "2. a\n" + blankLines)).toBe(false);
      for (const closing of ["\na\n", "- a\n", "[^a]: b\n", "```\n```\n"]) {
        expect(markdownFitsBudget(nested + closing + blankLines)).toBe(true);
      }
    }
  });

  it.each([
    [
      "long signed URLs",
      `https://s3.example.com/bucket/report.csv?X-Amz-Credential=a%2Fb&X-Amz-Security-Token=${"IQoJb3JpZ2luX2VjEJr-aCXVzLWVhc3QtMSJ".repeat(50)}&X-Amz-Signature=${"0f".repeat(32)}\n\n`.repeat(
        10,
      ),
    ],
    ["dot leaders", `Chapter one ${".".repeat(40)} 12\n`.repeat(500)],
    ["ellipses", "Wait... what?!\n\n".repeat(1_000)],
    [
      "a tight list of links, each item with a stray bracket",
      "- Changed `a[` in [service.go](https://github.com/example/repo/blob/main/service.go), then ran the tests again\n".repeat(
        150,
      ),
    ],
    [
      "a table with line breaks and code",
      "| File | Change |\n| --- | --- |\n" +
        "| `service.go` | first line<br>second line |\n".repeat(120),
    ],
    ["a long rule", "a\n\n" + "-".repeat(500) + "\n\nb"],
    ["struck-out items", "- ~~done already~~\n".repeat(200)],
    [
      "many footnotes, one a line",
      Array.from({ length: 300 }, (_, i) => `[^${i}]: See the log.\n`).join(""),
    ],
    ["a long list nested six deep", nestedList(6).repeat(150)],
    ["deeply indented lines", (" ".repeat(150) + "a\n\n").repeat(200)],
  ])("accepts %s", (_name, text) => {
    expect(markdownFitsBudget(text)).toBe(true);
  });

  it("refuses text longer than the size cap", () => {
    expect(markdownFitsBudget("a".repeat(MAX_MARKDOWN_CHARS))).toBe(true);
    expect(markdownFitsBudget("a".repeat(MAX_MARKDOWN_CHARS + 1))).toBe(false);
  });

  it("allows a few container markers on a line, not many", () => {
    const quote = (depth: number) => "> ".repeat(depth) + "a";
    expect(markdownFitsBudget(quote(MAX_CONTAINER_MARKERS))).toBe(true);
    expect(markdownFitsBudget(quote(MAX_CONTAINER_MARKERS + 1))).toBe(false);
  });

  it("counts a footnote label among a line's container markers", () => {
    const note = (depth: number) => "[^a\\]]: " + "- ".repeat(depth) + "a";
    expect(markdownFitsBudget(note(MAX_CONTAINER_MARKERS - 1))).toBe(true);
    expect(markdownFitsBudget(note(MAX_CONTAINER_MARKERS))).toBe(false);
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

// A table whose header has `columns` cells and whose rows have `cells`.
const tableText = (columns: number, rows: number, cells: number) =>
  "|a".repeat(columns) +
  "\n" +
  "|-".repeat(columns) +
  "\n" +
  ("|a".repeat(cells) + "\n").repeat(rows);

describe("a table's padded cells", () => {
  it.each([
    ["at the margin", ""],
    ["under a paragraph", "a\n"],
  ])("count toward the budget: a table %s", (_name, head) => {
    // The same rows, but the wide header pads each of them.
    expect(markdownFitsBudget(head + tableText(100, 200, 1))).toBe(false);
    expect(markdownFitsBudget(head + tableText(1, 200, 1))).toBe(true);
  });

  it("count in a quote and in a list item", () => {
    const [header, delimiters, ...rows] = tableText(100, 200, 1).split("\n");
    const quoted = [header, delimiters, ...rows].map((line) => `> ${line}`);
    expect(markdownFitsBudget(quoted.join("\n"))).toBe(false);
    const item = [`- ${header}`, `  ${delimiters}`];
    expect(
      markdownFitsBudget([...item, ...rows.map((r) => `  ${r}`)].join("\n")),
    ).toBe(false);
  });

  it("are none in full rows, nor in what follows the table", () => {
    const full = tableText(8, 200, 8);
    expect(markdownFitsBudget(full)).toBe(true);
    const wide = tableText(100, 1, 100);
    expect(markdownFitsBudget(wide + "\n" + "a\n".repeat(200))).toBe(true);
    expect(markdownFitsBudget(wide + "- a\n" + "- b\n".repeat(200))).toBe(true);
  });
});

describe("partsWithinBudget", () => {
  const heavy = tableText(8, 330, 8);

  it("formats a single part, whatever it costs", () => {
    expect(partsWithinBudget(["a"])).toBe(1);
    expect(partsWithinBudget([pathological])).toBe(1);
  });

  it("formats every part of a dense 60,000-character answer", () => {
    // A list or a quote keeps a block from being split at all.
    const message = agentMessage
      .split("\n\n")
      .filter((part) => !/^[->]/.test(part))
      .join("\n\n");
    const parts = repeat(message, 60_000).split(/(?<=\n)\n/);
    expect(parts.length).toBeGreaterThan(500);
    expect(partsWithinBudget(parts)).toBe(parts.length);
  });

  it("stops after the part that takes them past the budget", () => {
    const parts = Array.from({ length: 20 }, () => heavy);
    const formatted = partsWithinBudget(parts);
    expect(formatted).toBeGreaterThan(1);
    expect(formatted).toBeLessThan(6);
  });

  it("gives a part the same answer whatever it and later parts grow to", () => {
    const parts = Array.from({ length: 8 }, () => heavy);
    const formatted = partsWithinBudget(parts);
    for (let count = 1; count <= parts.length; count++) {
      for (const last of ["", "a", heavy, pathological]) {
        const seen = [...parts.slice(0, count - 1), last];
        expect(partsWithinBudget(seen)).toBe(Math.min(count, formatted));
      }
    }
  });

  it("charges little for a part that is plain text anyway", () => {
    const parts = Array.from({ length: 50 }, () => pathological);
    expect(partsWithinBudget([...parts, "a"])).toBe(51);
  });

  it("charges for the parts themselves, however short", () => {
    const parts = Array.from({ length: 30_000 }, () => "a\n");
    expect(partsWithinBudget(parts)).toBeLessThan(5_000);
  });
});

interface Node {
  type: string;
  value?: string;
  children?: Node[];
  identifier?: string;
  url?: string;
  title?: string;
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

const texts = (count: number): Node => ({
  type: "root",
  children: Array.from({ length: count }, () => ({ type: "text" })),
});

const references = (count: number, definition: Omit<Node, "type">): Node => ({
  type: "root",
  children: [
    { type: "definition", identifier: "a", ...definition },
    ...Array.from({ length: count }, () => ({
      type: "linkReference",
      identifier: "a",
    })),
  ],
});

describe("markdownTreeFitsBudget", () => {
  it("counts a definition's address and title at every reference to it", () => {
    const url = "a".repeat(20_000);
    expect(markdownTreeFitsBudget(references(1_000, { url }))).toBe(false);
    expect(markdownTreeFitsBudget(references(1, { url }))).toBe(true);
    expect(markdownTreeFitsBudget(references(1_000, { url: "a" }))).toBe(true);

    const half = "a".repeat(MAX_REFERENCE_CHARS / 20);
    const both = { url: half, title: half };
    expect(markdownTreeFitsBudget(references(10, both))).toBe(true);
    expect(markdownTreeFitsBudget(references(11, both))).toBe(false);
  });

  it("counts a reference image as a reference", () => {
    const tree = references(1_000, { url: "a".repeat(20_000) });
    for (const node of tree.children?.slice(1) ?? []) {
      node.type = "imageReference";
    }
    expect(markdownTreeFitsBudget(tree)).toBe(false);
  });

  it("finds a definition as the renderer does, whatever its case or place", () => {
    const tree = references(1_000, { url: "a".repeat(20_000) });
    const [definition, ...rest] = tree.children ?? [];
    definition.identifier = "A";
    tree.children = [...rest, { type: "blockquote", children: [definition] }];
    expect(markdownTreeFitsBudget(tree)).toBe(false);
  });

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
    expect(markdownTreeFitsBudget(texts(MAX_TREE_NODES - 1))).toBe(true);
    expect(markdownTreeFitsBudget(texts(MAX_TREE_NODES))).toBe(false);
  });
});

describe("rawHtmlFitsBudget", () => {
  const raw = (value: string): Node => ({ type: "raw", value });
  const element = (...children: Node[]): Node => ({
    type: "element",
    children,
  });
  const elements = (count: number) =>
    Array.from({ length: count }, () => element());
  /** How many formatting tags `nodes` leave open: none, one or more. */
  const leftOpen = (...nodes: Node[]) => {
    // Opens one more, over as many elements as fit when `open` others are.
    const fits = (open: number) =>
      rawHtmlFitsBudget({
        type: "root",
        children: [
          ...nodes,
          raw("<i>"),
          ...elements(MAX_REOPENED_TAGS / (open + 1) - 100),
        ],
      });
    return fits(0) ? 0 : fits(1) ? 1 : 2;
  };

  it("multiplies the tags still open by the elements that follow", () => {
    const fits = (tags: number, count: number) =>
      rawHtmlFitsBudget({
        type: "root",
        children: [raw("<b>".repeat(tags)), ...elements(count)],
      });
    expect(fits(100, MAX_REOPENED_TAGS / 100)).toBe(true);
    expect(fits(100, MAX_REOPENED_TAGS / 100 + 1)).toBe(false);
    expect(fits(0, MAX_REOPENED_TAGS + 1)).toBe(true);
  });

  it.each([
    ["in one piece of HTML", [raw('<a href="/x"><img src="/y"></a>')]],
    ["around text", [raw("<b>"), { type: "text" }, raw("</b>")]],
    ["around an element", [raw("<b>"), element(), raw("</b>")]],
    ["whatever their case", [raw("<STRONG>"), raw("</Strong>")]],
    ["inside an element", [element(raw("<b>"), raw("</b>"))]],
    ["around a few other tags", [raw(`<b>${"<br>".repeat(7)}</b>`)]],
    ["that are only named in code", [element({ type: "text", value: "<b>" })]],
    ["other than formatting ones", [raw("<div><span><details>")]],
  ])("counts no open tag for tags closed %s", (_name, nodes) => {
    expect(leftOpen(...nodes)).toBe(0);
  });

  it.each([
    ["outside its element", [element(raw("<b>")), raw("</b>")]],
    ["across a table", [raw("<b><table></b>")]],
    ["across a comment", [raw("<b><!-- </b> -->")]],
    ["across many other tags", [raw(`<b>${"<div>".repeat(8)}</b>`)]],
    ["inside a quoted attribute", [raw('<b title="</b>">')]],
    ["after a quoted `>`", [raw("<b title='>'</b>")]],
    ["inside another tag", [raw("<b </b>")]],
    ["with no `>`", [raw("<b></b")]],
    ["with a longer name", [raw("<b></b$>")]],
    ["for another tag", [raw("<b></i>")]],
    ["in letters only like its own", [raw("<strike></stri\u212Ae>")]],
  ])("keeps a tag open past an end tag %s", (_name, nodes) => {
    expect(leftOpen(...nodes)).toBe(1);
  });

  it("closes one tag for each end tag", () => {
    expect(leftOpen(raw("<b><b><b></b>"))).toBe(2);
    expect(leftOpen(raw("<b></b></b><b>"))).toBe(1);
  });
});

describe("htmlTreeFitsBudget", () => {
  it("refuses a tree deeper than the cap", () => {
    expect(htmlTreeFitsBudget(chain(MAX_TREE_DEPTH))).toBe(true);
    expect(htmlTreeFitsBudget(chain(MAX_TREE_DEPTH + 1))).toBe(false);
  });

  it("refuses a tree with more nodes than the cap", () => {
    expect(htmlTreeFitsBudget(texts(MAX_HTML_NODES - 1))).toBe(true);
    expect(htmlTreeFitsBudget(texts(MAX_HTML_NODES))).toBe(false);
  });
});
