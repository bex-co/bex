import {
  Component,
  memo,
  useEffect,
  useMemo,
  useState,
  type ReactNode,
} from "react";
import { Fragment, jsx, jsxs } from "react/jsx-runtime";
import { toJsxRuntime, type Components } from "hast-util-to-jsx-runtime";
import rehypeRaw from "rehype-raw";
import rehypeSanitize, {
  type Options as SanitizeOptions,
} from "rehype-sanitize";
import remarkBreaks from "remark-breaks";
import remarkGfm from "remark-gfm";
import remarkParse from "remark-parse";
import remarkRehype from "remark-rehype";
import { unified } from "unified";
import { CodeBlock } from "@/common/components/code-block";
import { classifyHref } from "@/common/lib/external-url";
import {
  htmlTreeFitsBudget,
  markdownFitsBudget,
  markdownTreeFitsBudget,
  partsWithinBudget,
  rawHtmlFitsBudget,
} from "@/common/lib/markdown-budget";
import { ExternalLink } from "lucide-react";

interface MarkdownRendererProps {
  content: string;
  streaming?: boolean;
  className?: string;
}

// The columns or rows a table cell may span, 1 to 100. A browser lays out each
// of them, so a cell that asks for more spans one.
const SPAN = /^(?:[1-9]\d?|100)$/;

// Raw HTML is retained for Markdown compatibility, but it must pass through a
// schema owned by this component. Do not rely on rehype-sanitize's package
// default: a dependency upgrade should not silently expand the transcript's
// HTML vocabulary. This is intentionally a small, presentation-only subset;
// scripting, embedding, forms, SVG, and event/style attributes are excluded.
const markdownSanitizeSchema: SanitizeOptions = {
  tagNames: [
    "a",
    "b",
    "blockquote",
    "br",
    "code",
    "dd",
    "del",
    "details",
    "div",
    "dl",
    "dt",
    "em",
    "h1",
    "h2",
    "h3",
    "h4",
    "h5",
    "h6",
    "hr",
    "i",
    "img",
    "input",
    "ins",
    "kbd",
    "li",
    "ol",
    "p",
    "pre",
    "q",
    "rp",
    "rt",
    "ruby",
    "s",
    "samp",
    "section",
    "span",
    "strike",
    "strong",
    "sub",
    "summary",
    "sup",
    "table",
    "tbody",
    "td",
    "tfoot",
    "th",
    "thead",
    "tr",
    "tt",
    "ul",
    "var",
  ],
  attributes: {
    "*": ["dir", "id", "lang", "tabIndex", "title"],
    a: [
      "href",
      "title",
      "dataFootnoteBackref",
      "dataFootnoteRef",
      ["className", "data-footnote-backref"],
    ],
    blockquote: ["cite"],
    code: [["className", /^language-[A-Za-z0-9_-]+$/]],
    h2: [["className", "sr-only"]],
    img: ["alt", "src", "title"],
    input: [
      ["disabled", true],
      ["type", "checkbox"],
    ],
    li: [["className", "task-list-item"]],
    ol: ["start", ["className", "contains-task-list"]],
    section: ["dataFootnotes", ["className", "footnotes"]],
    td: [
      ["colSpan", SPAN],
      ["rowSpan", SPAN],
    ],
    th: [
      ["colSpan", SPAN],
      ["rowSpan", SPAN],
    ],
    ul: [["className", "contains-task-list"]],
  },
  clobber: ["id", "name"],
  clobberPrefix: "user-content-",
  protocols: {
    cite: ["http", "https"],
    // No tel: react-markdown's URL filter, which rendered transcripts until
    // w36/m1150, emptied every tel: link, so none ever became a link.
    href: ["http", "https", "mailto"],
    src: ["http", "https"],
  },
  strip: [
    "base",
    "embed",
    "form",
    "iframe",
    "link",
    "meta",
    "object",
    "script",
    "style",
  ],
};

const components: Components = {
  code({ className, children }) {
    const match = /language-(\w+)/.exec(className || "");
    const language = match ? match[1] : undefined;
    const code = String(children).replace(/\n$/, "");
    const inline = !className || !className.startsWith("language-");

    return <CodeBlock code={code} language={language} inline={inline} />;
  },

  a({ children, href, ...props }) {
    const { safeHref, isExternal } = classifyHref(href);
    if (!safeHref) {
      // Refused destination (e.g. javascript:/data:) — keep the text, drop the link.
      return <span {...props}>{children}</span>;
    }
    return (
      <a
        href={safeHref}
        target={isExternal ? "_blank" : undefined}
        rel={isExternal ? "noopener noreferrer" : undefined}
        className="underline hover:opacity-80 inline-flex items-center gap-1 font-medium"
        {...props}
      >
        {children}
        {isExternal && <ExternalLink className="h-3 w-3" />}
      </a>
    );
  },

  table({ children, ...props }) {
    return (
      <div className="overflow-x-auto my-4 max-w-full">
        <table className="min-w-full border-collapse" {...props}>
          {children}
        </table>
      </div>
    );
  },

  th({ children, ...props }) {
    return (
      <th
        className="border border-border px-4 py-2 bg-muted font-semibold text-left"
        {...props}
      >
        {children}
      </th>
    );
  },

  td({ children, ...props }) {
    return (
      <td className="border border-border px-4 py-2 text-left" {...props}>
        {children}
      </td>
    );
  },

  blockquote({ children, ...props }) {
    return (
      <blockquote
        className="border-l-4 border-current/20 pl-4 my-4 italic opacity-80"
        {...props}
      >
        {children}
      </blockquote>
    );
  },

  ul({ children, ...props }) {
    return (
      <ul className="list-disc ml-6 my-3 space-y-1" {...props}>
        {children}
      </ul>
    );
  },

  ol({ children, ...props }) {
    return (
      <ol className="list-decimal ml-6 my-3 space-y-1" {...props}>
        {children}
      </ol>
    );
  },

  h1({ children, ...props }) {
    return (
      <h1 className="text-2xl font-semibold mt-6 mb-3" {...props}>
        {children}
      </h1>
    );
  },

  h2({ children, ...props }) {
    return (
      <h2 className="text-xl font-semibold mt-6 mb-3" {...props}>
        {children}
      </h2>
    );
  },

  h3({ children, ...props }) {
    return (
      <h3 className="text-lg font-semibold mt-6 mb-3" {...props}>
        {children}
      </h3>
    );
  },

  p({ children, ...props }) {
    return (
      <p className="my-3 leading-relaxed" {...props}>
        {children}
      </p>
    );
  },
};

type HastNode = Parameters<typeof toJsxRuntime>[0];

// A transcript shows an image as a link to it, labelled with its alt text or,
// without one, its address. Links do not nest, so inside one the label stands
// alone.
function imagesToLinks(node: HastNode, inLink = false): void {
  if (!("children" in node)) return;
  const linked =
    inLink ||
    (node.type === "element" &&
      node.tagName === "a" &&
      node.properties.href !== undefined);
  node.children.forEach((child, index) => {
    if (child.type !== "element" || child.tagName !== "img") {
      imagesToLinks(child, linked);
      return;
    }
    const { alt, src, title } = child.properties;
    const label = {
      type: "text" as const,
      value: String(alt ?? "").trim() || String(src ?? ""),
    };
    node.children[index] = linked
      ? label
      : {
          type: "element",
          tagName: "a",
          properties: { href: src, title },
          children: [label],
        };
  });
}

// One set of processors for every parse (w36/m1150): react-markdown configured
// a fresh one, plugins and all, on each render. Frozen, so nothing can add a
// plugin to them later. Split around the HTML parser, because a chunk's budget
// is checked on both sides of it.
const markdownProcessor = unified()
  .use(remarkParse)
  .use(remarkGfm)
  .use(remarkBreaks)
  .use(remarkRehype, { allowDangerousHtml: true })
  .freeze();
const htmlProcessor = unified().use(rehypeRaw).freeze();
const outputProcessor = unified()
  .use(rehypeSanitize, markdownSanitizeSchema)
  .use(() => (tree: HastNode) => imagesToLinks(tree))
  .freeze();

// A lone UTF-16 surrogate half: one with no partner beside it.
const LONE_SURROGATE =
  /[\uD800-\uDBFF](?![\uDC00-\uDFFF])|(?<![\uD800-\uDBFF])[\uDC00-\uDFFF]/g;

// Text the renderer will not format: shown as written, line breaks kept.
function PlainText({ text }: { text: string }) {
  return <p className="my-3 whitespace-pre-wrap leading-relaxed">{text}</p>;
}

function renderMarkdown(text: string) {
  // The HTML parser takes only well-formed text, so each lone half shows as
  // U+FFFD, as a browser shows it (String.prototype.toWellFormed).
  const content = text.replace(LONE_SURROGATE, "\uFFFD");
  // Text that would take the parser too long, or a tree too large or deep to
  // render, shows as plain text instead (markdown-budget.ts).
  if (!markdownFitsBudget(content)) return <PlainText text={text} />;
  const tree = markdownProcessor.parse(content);
  if (!markdownTreeFitsBudget(tree)) return <PlainText text={text} />;
  const markup = markdownProcessor.runSync(tree, content);
  if (!rawHtmlFitsBudget(markup)) return <PlainText text={text} />;
  const html = htmlProcessor.runSync(markup, content);
  if (!htmlTreeFitsBudget(html)) return <PlainText text={text} />;
  return toJsxRuntime(outputProcessor.runSync(html), {
    Fragment,
    jsx,
    jsxs,
    components,
    ignoreInvalidStyle: true,
    passKeys: true,
  });
}

interface PlainOnErrorState {
  failed: boolean;
  text: string;
}

// A chunk whose formatting throws shows its text plainly; the rest of the
// conversation keeps rendering. New text gets a fresh attempt.
class PlainOnError extends Component<
  { text: string; children: ReactNode },
  PlainOnErrorState
> {
  state: PlainOnErrorState = { failed: false, text: this.props.text };

  static getDerivedStateFromError(): Partial<PlainOnErrorState> {
    return { failed: true };
  }

  static getDerivedStateFromProps(
    props: { text: string },
    state: PlainOnErrorState,
  ): Partial<PlainOnErrorState> | null {
    return props.text === state.text
      ? null
      : { failed: false, text: props.text };
  }

  render() {
    return this.state.failed ? (
      <PlainText text={this.props.text} />
    ) : (
      this.props.children
    );
  }
}

// Blank lines separate top-level paragraphs and tables, but can belong to
// a fence, list, blockquote or raw HTML. Definitions and footnotes can also
// change earlier blocks. Leave ambiguous documents to the full parser.
function streamingBlocks(content: string): string[] {
  if (!/\n[ \t\r]*\n/.test(content)) return [content];
  const parts: string[] = [];
  let start = 0;
  let offset = 0;
  let fence: string | undefined;
  for (const raw of content.split("\n")) {
    const line = raw.replace(/[ \t\r]+$/, "");
    const marker = /^ {0,3}(`{3,}|~{3,})/.exec(line)?.[1];
    if (fence) {
      if (marker?.startsWith(fence) && line.trim() === marker)
        fence = undefined;
    } else if (marker) {
      if (
        marker.startsWith("`") &&
        line.trimStart().slice(marker.length).includes("`")
      )
        return [content];
      fence = marker;
    } else if (
      /<|\]:|^\s*(?:>|(?:[-+*]|\d+[.)])(?:\s|$))|^(?: {4}| {0,3}\t)/.test(line)
    ) {
      return [content];
    } else if (!line && offset > start && offset < content.length) {
      const part = content.slice(start, offset);
      if (/[^ \t\r\n]/.test(part)) parts.push(part);
      start = offset + raw.length + 1;
    }
    offset += raw.length + 1;
  }
  parts.push(content.slice(start));
  return parts;
}

// A streaming chunk this long re-parses at most every STREAM_REPARSE_MS.
// Parsing grows with the text (about 10 ms for 4 KB of list-heavy Markdown,
// 60 ms for 20 KB), so re-parsing it on every 50 ms stream flush would leave
// the page no time for input or scrolling.
const STREAM_THROTTLE_CHARS = 4_000;
const STREAM_REPARSE_MS = 200;

/**
 * The text a chunk shows. While `throttle` holds it takes the newest content
 * at most once every STREAM_REPARSE_MS, the first change at once; otherwise
 * it is the content itself, so a settled chunk shows its final text in the
 * same render.
 */
function useThrottledContent(content: string, throttle: boolean): string {
  const [shown, setShown] = useState({ content, at: 0, throttle });
  let current = shown;
  if (shown.throttle !== throttle) {
    current = { content, at: 0, throttle };
    setShown(current);
  }
  const lagging = throttle && current.content !== content;
  const at = current.at;
  useEffect(() => {
    if (!lagging) return;
    const timer = setTimeout(
      () => setShown({ content, at: Date.now(), throttle: true }),
      Math.max(0, at + STREAM_REPARSE_MS - Date.now()),
    );
    return () => clearTimeout(timer);
  }, [lagging, content, at]);
  return throttle ? current.content : content;
}

const MarkdownChunk = memo(function MarkdownChunk({
  content,
  throttle = false,
}: {
  content: string;
  throttle?: boolean;
}) {
  const shown = useThrottledContent(content, throttle);
  return useMemo(() => renderMarkdown(shown), [shown]);
});

export const MarkdownRenderer = memo(function MarkdownRenderer({
  content,
  className,
  streaming = false,
}: MarkdownRendererProps) {
  const parts = streaming ? streamingBlocks(content) : [content];
  const last = parts.length - 1;
  const formatted = partsWithinBudget(parts);
  // Each part ends with its line break; the blank line after it is put back.
  const rest = parts.slice(formatted).join("\n");
  return (
    <div
      className={`prose prose-sm dark:prose-invert max-w-full overflow-x-auto break-words ${className ?? ""}`}
    >
      {parts.slice(0, formatted).map((part, index) => (
        <PlainOnError key={index} text={part}>
          <MarkdownChunk
            content={part}
            throttle={
              streaming && index === last && part.length > STREAM_THROTTLE_CHARS
            }
          />
        </PlainOnError>
      ))}
      {rest && <PlainText text={rest} />}
    </div>
  );
});
