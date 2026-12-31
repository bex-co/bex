import { afterEach, describe, it, expect, vi } from "vitest";
import { act, render, screen } from "@testing-library/react";

vi.mock("@/common/components/code-block", () => ({
  CodeBlock: ({
    code,
    language,
    inline,
  }: {
    code: string;
    language?: string;
    inline?: boolean;
  }) => {
    if (code === "explode") throw new Error("code block failed");
    return (
      <span
        data-testid="code-block"
        data-language={language}
        data-inline={inline}
      >
        {code}
      </span>
    );
  },
}));

vi.mock("lucide-react", () => ({
  ExternalLink: () => <span data-testid="external-link-icon" />,
}));

import { MarkdownRenderer } from "../markdown-renderer";

const repeat = (unit: string, chars: number) =>
  unit.repeat(Math.floor(chars / unit.length));

describe("MarkdownRenderer", () => {
  it("renders plain text", () => {
    render(<MarkdownRenderer content="Hello world" />);
    expect(screen.getByText("Hello world")).toBeInTheDocument();
  });

  it("renders headings", () => {
    render(
      <MarkdownRenderer
        content={`# Heading 1\n\n## Heading 2\n\n### Heading 3`}
      />,
    );
    expect(screen.getByText("Heading 1")).toBeInTheDocument();
    expect(screen.getByText("Heading 2")).toBeInTheDocument();
    expect(screen.getByText("Heading 3")).toBeInTheDocument();
  });

  it("renders links with external icon for http links", () => {
    render(<MarkdownRenderer content="[Example](https://example.com)" />);
    const link = screen.getByText("Example");
    expect(link).toBeInTheDocument();
    expect(link.closest("a")).toHaveAttribute("href", "https://example.com/");
    expect(link.closest("a")).toHaveAttribute("target", "_blank");
    expect(screen.getByTestId("external-link-icon")).toBeInTheDocument();
  });

  it("renders tables", () => {
    const tableMarkdown = `| Col A | Col B |
| --- | --- |
| A1 | B1 |`;
    render(<MarkdownRenderer content={tableMarkdown} />);
    expect(screen.getByText("Col A")).toBeInTheDocument();
    expect(screen.getByText("A1")).toBeInTheDocument();
  });

  it("renders unordered lists", () => {
    render(<MarkdownRenderer content={`- Item 1\n- Item 2`} />);
    expect(screen.getByText("Item 1")).toBeInTheDocument();
    expect(screen.getByText("Item 2")).toBeInTheDocument();
  });

  it("renders blockquotes", () => {
    render(<MarkdownRenderer content="> This is a quote" />);
    expect(screen.getByText("This is a quote")).toBeInTheDocument();
  });

  it("renders inline code via CodeBlock", () => {
    render(<MarkdownRenderer content="Use `npm install` to install" />);
    expect(screen.getByTestId("code-block")).toHaveTextContent("npm install");
  });

  it("applies custom className", () => {
    const { container } = render(
      <MarkdownRenderer content="Test" className="custom-class" />,
    );
    expect(container.firstChild).toHaveClass("custom-class");
  });

  it("has prose classes by default", () => {
    const { container } = render(<MarkdownRenderer content="Test" />);
    expect(container.firstChild).toHaveClass("prose");
    expect(container.firstChild).toHaveClass("dark:prose-invert");
  });

  it("renders bash code block with # comments as plain text, not [object Object]", () => {
    const markdown = "```bash\n# Install dependencies\nnpm install\n```";
    render(<MarkdownRenderer content={markdown} />);
    const codeBlock = screen.getByTestId("code-block");
    expect(codeBlock).toHaveTextContent("# Install dependencies");
    expect(codeBlock.textContent).not.toContain("[object Object]");
  });

  it("sanitizes script tags in markdown content", () => {
    const markdown = '<script>alert("xss")</script>\n\nSafe content';
    const { container } = render(<MarkdownRenderer content={markdown} />);
    expect(container.querySelector("script")).toBeNull();
    expect(screen.getByText("Safe content")).toBeInTheDocument();
  });

  it("strips event handlers and SVG from raw HTML", () => {
    const markdown =
      '<img src="https://example.com/image.png" onerror="alert(1)">' +
      '<svg onload="alert(2)"><circle /></svg>';
    const { container } = render(<MarkdownRenderer content={markdown} />);

    expect(container.querySelector("a")).toHaveAttribute(
      "href",
      "https://example.com/image.png",
    );
    expect(container.querySelector("svg,[onerror]")).toBeNull();
  });

  const loadsImage = "img,picture,source,[src],[srcset]";

  it.each([
    [
      "a remote image",
      "![Chart](https://example.com/chart.png?d=1)",
      "Chart",
      "https://example.com/chart.png?d=1",
    ],
    ["a same-origin image", '<img src="/a/b.png" alt="B">', "B", "/a/b.png"],
    [
      "a protocol-relative image",
      '<img src="//example.com/p.png" alt="P">',
      "P",
      "https://example.com/p.png",
    ],
    [
      "a reference image",
      "![Ref][r]\n\n[r]: https://example.com/r.png",
      "Ref",
      "https://example.com/r.png",
    ],
    [
      "a picture with sources",
      '<picture><source srcset="/s.png 1x, data:image/png;base64,AA 2x">' +
        '<img src="/f.png" srcset="/g.png 2x" alt="F"></picture>',
      "F",
      "/f.png",
    ],
    [
      "an image with no alt text",
      "![](https://example.com/n.png)",
      "https://example.com/n.png",
      "https://example.com/n.png",
    ],
    [
      "an image in an anchor that is not a link",
      '<a id="shot"><img src="/shot.png" alt="Shot"></a>',
      "Shot",
      "/shot.png",
    ],
  ])("shows %s as a link to it", (_name, content, label, href) => {
    const { container } = render(<MarkdownRenderer content={content} />);
    expect(container.querySelector(loadsImage)).toBeNull();
    const links = container.querySelectorAll("a");
    expect(links).toHaveLength(1);
    expect(links[0].textContent).toBe(label);
    expect(links[0]).toHaveAttribute("href", href);
  });

  it("keeps a linked badge's own link, labelled with the badge's text", () => {
    const { container } = render(
      <MarkdownRenderer content="[**![CI](https://example.com/ci.svg)**](https://example.com/runs)" />,
    );
    expect(container.querySelector(loadsImage)).toBeNull();
    const links = container.querySelectorAll("a");
    expect(links).toHaveLength(1);
    expect(links[0].textContent).toBe("CI");
    expect(links[0]).toHaveAttribute("href", "https://example.com/runs");
  });

  it("keeps only the alt text of an image whose address is refused", () => {
    const { container } = render(
      <MarkdownRenderer content="![Dot](data:image/png;base64,AA)" />,
    );
    expect(container.querySelector(`a,${loadsImage}`)).toBeNull();
    expect(container.textContent).toBe("Dot");
  });

  it("treats a protocol-relative link as external, not internal", () => {
    render(<MarkdownRenderer content="[Login](//attacker.example/login)" />);
    const anchor = screen.getByText("Login").closest("a");
    expect(anchor).not.toBeNull();
    expect(anchor).toHaveAttribute("target", "_blank");
    expect(anchor).toHaveAttribute("rel", "noopener noreferrer");
    // Resolved to an absolute origin — never navigates the current tab as a
    // silent "internal" relative link.
    expect(anchor?.getAttribute("href")).toMatch(
      /^https?:\/\/attacker\.example\//,
    );
  });

  // R25-09 (w21/m394 t016): raw HTML survives the sanitiser with a colon-less
  // href the browser still resolves off-origin once it drops tab, newline,
  // carriage return and leading control characters.
  it.each([
    ["a tab", "&#9;//evil.example/x"],
    ["a leading control character", "&#1;//evil.example/x"],
    ["leading spaces", "&#32;&#32;//evil.example/x"],
    ["a newline inside the slashes", "/&#10;/evil.example/x"],
  ])("treats a raw-HTML link with %s as external", (_name, href) => {
    render(<MarkdownRenderer content={`<a href="${href}">Open</a>`} />);
    const anchor = screen.getByText("Open").closest("a");
    expect(anchor).not.toBeNull();
    expect(anchor).toHaveAttribute("target", "_blank");
    expect(anchor).toHaveAttribute("rel", "noopener noreferrer");
    expect(anchor).toHaveAttribute("href", "https://evil.example/x");
    expect(screen.getByTestId("external-link-icon")).toBeInTheDocument();
  });
});

// remark-parse's attacher runs once per processor it configures, and its
// parser once per document parsed. The attacher runs when the module freezes
// its processor, before any test, so it is counted where Vitest's per-test
// mock clearing does not reach.
const { configured, parse, parseHtml } = vi.hoisted(() => ({
  configured: { count: 0 },
  parse: vi.fn(),
  parseHtml: vi.fn(),
}));
vi.mock("remark-parse", async (importOriginal) => {
  const { default: remarkParse } =
    await importOriginal<typeof import("remark-parse")>();
  return {
    default: function (this: { parser: (doc: string) => unknown }) {
      configured.count++;
      remarkParse.call(this as never);
      const parser = this.parser;
      this.parser = (doc) => {
        parse(doc);
        return parser(doc);
      };
    },
  };
});

vi.mock("rehype-raw", async (importOriginal) => {
  const { default: rehypeRaw } =
    await importOriginal<typeof import("rehype-raw")>();
  return {
    default: () => {
      const transform = rehypeRaw();
      return (...args: Parameters<typeof transform>) => {
        parseHtml();
        return transform(...args);
      };
    },
  };
});

describe("the Markdown processor", () => {
  it("is configured once, not on every render", () => {
    expect(configured.count).toBeLessThanOrEqual(1);
    const { rerender } = render(<MarkdownRenderer content="one" />);
    rerender(<MarkdownRenderer content="two **bold**" />);
    expect(screen.getByText("bold").tagName).toBe("STRONG");
    rerender(<MarkdownRenderer content="| a |\n| - |\n| 1 |" />);
    render(<MarkdownRenderer streaming content={"a\n\nb\n\nc"} />);
    expect(configured.count).toBe(1);
  });

  it("puts no hast node on the rendered elements", () => {
    const { container } = render(
      <MarkdownRenderer content={"# Title\n\n[link](https://example.com)"} />,
    );
    expect(container.querySelector("[node]")).toBeNull();
  });

  it("leaves a tel: link as text, as it always rendered", () => {
    render(<MarkdownRenderer content="[call](tel:+15550100)" />);
    expect(screen.getByText("call").closest("a")).toBeNull();
  });
});

describe("streaming Markdown", () => {
  it("reparses just the trailing paragraph after complete prose and a fenced block", () => {
    const prefix =
      "First paragraph.\n\n```js\nconst a = 1;\n\nconst b = 2;\n```\n\n";
    const { rerender } = render(
      <MarkdownRenderer streaming content={prefix + "Next"} />,
    );
    expect(screen.getByTestId("code-block")).toHaveTextContent(
      "const a = 1; const b = 2;",
    );
    parse.mockClear();
    rerender(
      <MarkdownRenderer streaming content={prefix + "Next paragraph"} />,
    );
    expect(parse.mock.calls).toEqual([["Next paragraph"]]);
    rerender(<MarkdownRenderer content={prefix + "Next paragraph"} />);
    expect(parse).toHaveBeenLastCalledWith(prefix + "Next paragraph");
  });

  it.each([
    "| A | B |\n| - | - |\n| 1 | 2 |\n\nAfter",
    "Before\n\n- First\n\n  - Nested\n\n- More",
    "Paragraph[^n]\n\n[^n]: Footnote",
    "[example][ref]\n\n[ref]: https://example.com",
    "Text\n\n<details>\n\nA detail\n\n</details>",
    "Text\n\n~~~js\nconsole.log(1)\n\nconsole.log(2)\n~~~",
    "Text\n\n````ts\n```\n\ninside",
    " \tfirst\n\n \tsecond",
    'Text\n\n<script>bad()</script>\n\n<img src="/ok" onerror="bad()">',
    "Text\n\n[unsafe](javascript:bad)",
  ])("matches the settled sanitized markup for %s", (content) => {
    const { container, rerender } = render(
      <MarkdownRenderer streaming content={content} />,
    );
    const markup = () => container.innerHTML.replace(/>\n</g, "><");
    const streaming = markup();
    expect(
      container.querySelector("script,[onerror],a[href^='javascript:']"),
    ).toBeNull();
    rerender(<MarkdownRenderer content={content} />);
    expect(markup()).toBe(streaming);
  });
});

describe("a long streaming answer", () => {
  // GFM pads each short row to the header's 30 cells.
  const padded = repeat(
    "|a".repeat(30) + "\n" + "|-".repeat(30) + "\n" + "a\n".repeat(60) + "\n",
    60_000,
  );
  const section = `## Move the worker onto the queue

The worker reads its jobs from **Redis** today, which loses a job whenever the process restarts between the read and the write. Moving the read into \`queue.Claim\` keeps the job owned until the write commits.

| File | Change | Lines |
| --- | --- | --- |
| \`claim.go\` | new claim with a lease | 84 |
| \`worker.go\` | reads through the claim | 31 |

\`\`\`go
job, err := w.queue.Claim(ctx, w.id, leaseTTL)

return job, err
\`\`\`

The lease is thirty seconds, twice the slowest job seen in the last week. See [the design note](https://example.com/design) for the numbers behind that choice.

`;
  const stream = (content: string) => (
    <MarkdownRenderer streaming content={content} />
  );
  const tables = (container: HTMLElement) =>
    container.querySelectorAll("table").length;

  it("bounds the elements of many padded tables and shows all their text", () => {
    const { container } = render(stream(padded));
    expect(tables(container)).toBeGreaterThan(1);
    expect(container.querySelectorAll("*").length).toBeLessThan(60_000);
    const letters = (text: string | null) => text?.match(/a/g)?.length;
    expect(letters(container.textContent)).toBe(letters(padded));
  });

  it("formats all of an ordinary answer", () => {
    const answer = repeat(section, 60_000);
    const { container } = render(stream(answer));
    expect(tables(container)).toBe(answer.split("| File |").length - 1);
    expect(container.querySelector(".whitespace-pre-wrap")).toBeNull();
  });

  it("never turns a table plain once it is formatted", () => {
    const table =
      "| a | b | c | d |\n| - | - | - | - |\n" +
      "| one | two | three | four |\n".repeat(330) +
      "\n";
    const answer = table.repeat(7);
    const { container, rerender } = render(stream(""));
    let formatted = 0;
    // Uneven steps, so some end inside a table and some between two.
    for (let end = 0; end < answer.length; end += 3_701) {
      // A new table shows as text until its second line is complete.
      rerender(stream(answer.slice(0, end) + "\n"));
      expect(tables(container)).toBeGreaterThanOrEqual(formatted);
      formatted = tables(container);
    }
    expect(formatted).toBeGreaterThan(2);
    expect(formatted).toBeLessThan(7);
  });

  it("shows the text past the budget as written, in one paragraph", () => {
    const tail = "| x | y |\n| - | - |\n| 1 | 2 |\n\nAn *end*";
    const { container } = render(stream(padded + tail));
    const plain = container.querySelectorAll(".whitespace-pre-wrap");
    expect(plain).toHaveLength(1);
    expect(plain[0]).toBe(container.firstElementChild?.lastElementChild);
    expect(padded + tail).toContain(plain[0].textContent);
    expect(plain[0].textContent?.endsWith("\n\n" + tail)).toBe(true);
  });
});

describe("a long streaming chunk", () => {
  // One paragraph with no blank line: the whole text is the trailing chunk.
  const long = (n: number) => "word ".repeat(n).trim();

  afterEach(() => {
    vi.useRealTimers();
  });

  it("re-parses at most every 200 ms and settles on the exact final text", () => {
    vi.useFakeTimers();
    // 3,499 characters, then 4,999: the chunk crosses 4,000 and still
    // shows at once.
    const { container, rerender } = render(
      <MarkdownRenderer streaming content={long(700)} />,
    );
    rerender(<MarkdownRenderer streaming content={long(1_000)} />);
    expect(container.textContent).toBe(long(1_000));
    parse.mockClear();
    for (let n = 1_001; n <= 1_010; n++) {
      rerender(<MarkdownRenderer streaming content={long(n)} />);
      act(() => vi.advanceTimersByTime(50));
    }
    // 10 flushes 50 ms apart: the first at once, then one per 200 ms.
    expect(parse.mock.calls.length).toBeGreaterThanOrEqual(2);
    expect(parse.mock.calls.length).toBeLessThanOrEqual(4);
    expect(container.textContent).not.toBe(long(1_010));

    parse.mockClear();
    rerender(<MarkdownRenderer streaming content={long(1_011)} />);
    act(() => vi.advanceTimersByTime(250));
    expect(container.textContent).toBe(long(1_011));

    // Settling shows the final text in the same render, with no timer.
    parse.mockClear();
    rerender(<MarkdownRenderer streaming content={long(1_012)} />);
    rerender(<MarkdownRenderer content={long(1_012)} />);
    expect(container.textContent).toBe(long(1_012));
    expect(parse).toHaveBeenLastCalledWith(long(1_012));
  });

  it("re-parses a short streaming chunk on every change", () => {
    const { container, rerender } = render(
      <MarkdownRenderer streaming content={long(10)} />,
    );
    parse.mockClear();
    for (let n = 11; n <= 15; n++) {
      rerender(<MarkdownRenderer streaming content={long(n)} />);
      expect(container.textContent).toBe(long(n));
    }
    expect(parse).toHaveBeenCalledTimes(5);
  });

  it("re-parses only the long trailing chunk on a delay, not settled ones", () => {
    vi.useFakeTimers();
    const head = "Settled paragraph.\n\n";
    const { container, rerender } = render(
      <MarkdownRenderer streaming content={head + long(1_000)} />,
    );
    rerender(<MarkdownRenderer streaming content={head + long(1_001)} />);
    act(() => vi.advanceTimersByTime(0));
    parse.mockClear();
    rerender(<MarkdownRenderer streaming content={head + long(1_002)} />);
    expect(parse).not.toHaveBeenCalled();
    act(() => vi.advanceTimersByTime(200));
    expect(parse.mock.calls).toEqual([[long(1_002)]]);
    expect(container.textContent).toBe("Settled paragraph." + long(1_002));
  });
});

describe("MarkdownRenderer reads text that is not well-formed UTF-16", () => {
  it.each([
    ['<b title="\uDC00\uDC00">a</b> b', "a b"],
    ["<!--\uDC00\uDC00--> b", "b"],
    ["<b>a\uD800</b> b", "a\uFFFD b"],
  ])("renders raw HTML holding lone surrogate halves: %j", (content, text) => {
    const { container } = render(<MarkdownRenderer content={content} />);
    expect(container.textContent?.trim()).toBe(text);
  });
});

describe("Markdown the renderer will not format", () => {
  const formatted = "ul,ol,li,blockquote,strong,em,a,img,table,h1,h2,code";
  const openTags = Array.from({ length: 250 }, (_, i) => `<b a${i}>`).join("");

  // Each takes today's parser seconds to minutes at this size, or overflows
  // the stack; all stay under the 64,000-character cap.
  it.each([
    ["list markers nested on one line", "- ".repeat(30_000) + "a"],
    ["emphasis runs", "*".repeat(30_000) + "a" + "*".repeat(30_000)],
    ["a link and a stray bracket, repeated", repeat("[a](b) ]", 60_000)],
    ["nested images", repeat("![a", 30_000) + repeat("](b)", 30_000)],
    ["lazy continuation lines", "> a\n" + repeat("b\n", 60_000)],
    ["nested raw HTML", repeat("<div>", 60_000)],
    ["marks inside a link", "https://a/" + ".".repeat(60_000) + "a"],
    ["words after an open bracket", "[" + repeat("a ", 60_000)],
    [
      "a wide table header over short rows",
      "|a".repeat(200) + "\n" + "|-".repeat(200) + "\n" + "x\n".repeat(900),
    ],
    [
      "many references to one long address",
      "[a]: https://a.b/" +
        "é".repeat(20_000) +
        "\n\n" +
        ("[a] ".repeat(100) + "\n\n").repeat(10),
    ],
    [
      "many reference images of one long address",
      "[a]: https://a.b/" +
        "é".repeat(20_000) +
        "\n\n" +
        "![][a]\n\n".repeat(300),
    ],
    [
      "formatting tags left open over many paragraphs",
      `<table>${openTags}\n\n` + "x\n\n".repeat(150),
    ],
    [
      "formatting tags left open over many code blocks",
      `<table>${openTags}\n\n` + "```\n```\n".repeat(150),
    ],
    [
      "formatting tags left open over a footnote written before them",
      "a[^1]\n\n[^1]: </section>\n\n" +
        "    # x\n".repeat(150) +
        `\n<table>${openTags}`,
    ],
    ["raw HTML nested past the depth cap", "<div>".repeat(150) + "a"],
  ])(
    "renders text over the budget as plain text, quickly: %s",
    (_name, content) => {
      const started = performance.now();
      const { container } = render(<MarkdownRenderer content={content} />);
      expect(performance.now() - started).toBeLessThan(5_000);
      expect(container.querySelector(formatted)).toBeNull();
      expect(container.textContent).toBe(content);
    },
  );

  it("renders a 3,000-deep blockquote without throwing", () => {
    const content = ">".repeat(3_000) + " deep";
    const { container } = render(<MarkdownRenderer content={content} />);
    expect(container.querySelector("blockquote")).toBeNull();
    expect(container.textContent).toBe(content);
  });

  it("does not parse raw HTML that would grow past the budget", () => {
    const { rerender } = render(<MarkdownRenderer content="<b>a</b>" />);
    expect(parseHtml).toHaveBeenCalledTimes(1);
    rerender(
      <MarkdownRenderer
        content={`<table>${openTags}\n\n` + "x\n\n".repeat(150)}
      />,
    );
    expect(parseHtml).toHaveBeenCalledTimes(1);
  });

  it("lets a table cell span up to 100 columns and rows, or just one", () => {
    const { container } = render(
      <MarkdownRenderer
        content={
          '<table><tr><td colspan="1000" rowspan="65534">a</td>' +
          '<td colspan="2" rowspan="100">b</td>' +
          '<th colspan="101" rowspan="0">c</th></tr></table>'
        }
      />,
    );
    const spans = [
      ...container.querySelectorAll<HTMLTableCellElement>("td,th"),
    ].map((cell) => [cell.colSpan, cell.rowSpan]);
    expect(spans).toEqual([
      [1, 1],
      [2, 100],
      [1, 1],
    ]);
  });

  it("formats code that reads like open tags after a <details>", () => {
    const code = Array.from(
      { length: 110 },
      (_, i) => `export const f${i} = <A>(a: Option<A>) => a.value;`,
    ).join("\n");
    const { container } = render(
      <MarkdownRenderer
        content={
          "<details>\n<summary>Types</summary>\n\n```ts\n" +
          code +
          "\n```\n\n</details>\n\n" +
          "- done, tests pass\n".repeat(250)
        }
      />,
    );
    expect(
      container.querySelector("details [data-language='ts']"),
    ).toHaveProperty("textContent", code);
    expect(container.querySelectorAll("li")).toHaveLength(250);
  });

  it("keeps the line breaks of plain text", () => {
    const content = "- ".repeat(9) + "a\nsecond line";
    const { container } = render(<MarkdownRenderer content={content} />);
    const plain = container.querySelector("p");
    expect(plain).toHaveClass("whitespace-pre-wrap");
    expect(plain?.textContent).toBe(content);
  });

  it("still formats a 15,000-character agent message", () => {
    const message =
      "## Summary\n\nI changed **three files**; see [the PR](https://example.com/pr/1).\n\n" +
      "- First item with `code`\n- Second item\n  - nested *item*\n\n" +
      "```go\nfunc main() {\n\tfmt.Println(a[1:])\n}\n```\n\n" +
      "| File | Lines |\n| --- | --- |\n| a.go | 12 |\n\n> A note.\n\n";
    const content = repeat(message, 15_000);
    const { container } = render(<MarkdownRenderer content={content} />);
    const count = (selector: string) =>
      container.querySelectorAll(selector).length;
    const copies = Math.floor(15_000 / message.length);
    expect(count("h2")).toBe(copies);
    expect(count("strong")).toBe(copies);
    expect(count("table")).toBe(copies);
    expect(count("blockquote")).toBe(copies);
    expect(count("li")).toBe(3 * copies);
    expect(count("[data-testid='code-block'][data-inline='false']")).toBe(
      copies,
    );
  });
});

describe("a chunk whose formatting throws", () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("shows that chunk's text plainly and renders the others", () => {
    vi.spyOn(console, "error").mockImplementation(() => {});
    const content = "First **bold**\n\nThen `explode` here";
    const { container, rerender } = render(
      <MarkdownRenderer streaming content={content} />,
    );
    expect(screen.getByText("bold").tagName).toBe("STRONG");
    expect(screen.getByText("Then `explode` here")).toBeInTheDocument();

    // New text gets a fresh attempt.
    rerender(
      <MarkdownRenderer streaming content={"First **bold**\n\nThen `fine`"} />,
    );
    expect(screen.getByTestId("code-block")).toHaveTextContent("fine");
    expect(container.textContent).not.toContain("explode");
  });
});
