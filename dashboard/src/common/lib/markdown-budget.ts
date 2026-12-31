// How much Markdown the transcript renderer formats on the main thread.
//
// micromark and mdast-util-to-hast are linear on ordinary text, but some
// shapes cost far more than their length: emphasis and link brackets are
// matched by scanning back over every earlier delimiter of the paragraph, a
// lazy continuation line re-walks its whole paragraph, every container
// marker on a line opens one more level, every line is matched against each
// container still open, to-hast recurses once per level and repeats a
// definition's address at each reference to it, a code span or raw HTML that
// never closes is looked for to the end of its paragraph, and GFM's autolink
// literals look ahead and back at every mark and word (micromark 4.0.3,
// micromark-core-commonmark 2.0.4, mdast-util-to-hast 13.2.1,
// micromark-extension-gfm-autolink-literal 2.1.0,
// mdast-util-gfm-autolink-literal 2.0.1, micromark-extension-gfm-footnote
// 2.1.0). An HTML parser opens each formatting tag left open again in every
// later block (parse5 8.1.1). A chunk this module refuses is shown as plain
// text, so formatting any chunk never overflows the stack and, for the slowest
// shapes known, takes under a second on a busy 20-core host.

/** Longest chunk the renderer formats as Markdown. */
export const MAX_MARKDOWN_CHARS = 64_000;

/** Most container markers (`>`, `-`, `1.`, `[^a]:`) one line may open. */
export const MAX_CONTAINER_MARKERS = 8;

// Linear work, in rough microseconds of parse time per unit (measured on a
// busy 20-core host, Node 22). A fenced code line is cheap whatever its
// length; a line of paragraph, list or table is not, and each delimiter,
// bracket or container marker adds a node.
const CHAR_COST = 1;
const LINE_COST = 30;
const FENCE_LINE_COST = 8;
const BLANK_LINE_COST = 8;
const MARKER_COST = 60;
const MARK_COST = 25;
// An empty cell GFM adds to a table row shorter than the table's header.
const PADDED_CELL_COST = 10;
const MAX_LINEAR_COST = 100_000;

// Work that grows with the square of what one block (the lines between two
// blank lines) holds: each emphasis delimiter and each bracket is matched
// against the block's earlier ones, and a continuation line re-walks the
// block's earlier lines. About 35 ns per unit.
const MAX_QUADRATIC_COST = 1_000_000;
// Reading one character while looking for a code span's close, or a tag's.
const CODE_SCAN_COST = 8;
const TAG_SCAN_COST = 0.5;
// Matching one line, blank or not, against one container still open, besides
// reading the line's indentation again.
const OPEN_CONTAINER_COST = 20;

// Raw HTML tags nest without limit, and rehype-raw recurses once per level.
const MAX_HTML_TAGS = 256;

const LINE_BREAK = /\r\n|\r|\n/;
const BLANK = /^[ \t]*$/;
// A footnote definition's label is captured.
const CONTAINER_MARKER =
  /^[ \t]*(?:>|(?:[-+*]|\d{1,9}[.)])(?=[ \t]|$)|(\[\^(?:\\.|[^[\]\\ \t])+\]:))/;
// Indentation, with the quote markers it may stand behind.
const INDENT = /^[ \t>]*/;
const TAB = /\t/g;
// A bullet this close to the margin starts a new paragraph, whatever is above.
const BULLET = /^ {0,3}[-+*][ \t]+[^ \t]/;
const FENCE_OPEN = /^(`{3,}|~{3,})(.*)$/;
const FENCE_CLOSE = /^ {0,3}(`{3,}|~{3,})[ \t]*$/;
const TAG_NAME_START = /[A-Za-z!?/]/;
// The row under a table's header, or a line that looks like one.
const DELIMITER_ROW = /^[ \t>]*[|:-][ \t|:-]*$/;

// Autolink literals. A word shorter than LONG_WORD costs no more than its
// characters do.
const LONG_WORD = /[^ \t]{16,}/g;
// The marks that may trail a link; at each one the rest of the run is read.
const TRAIL_RUN = /[!"&'),.:;<>?\]_}~*]+/g;
// A character reference counts as marks from end to end.
const REFERENCE = /&[a-z]+;/gi;
// An email address's characters; each mark in a run may start an address.
const EMAIL_RUN = /[-+.\w@]+/g;
const EMAIL_MARK = /[-+._]/g;
// A link that may start inside the domain of another.
const INNER_LINK = /_www\./gi;
// A link, or the start of one.
const LINK = /https?:\/\/|www\.|@/gi;
const TICK_RUN = /`+/g;
const ESCAPED_TICK = /\\`/g;
// Raw HTML, other than a plain tag such as `<br>` that closes at once.
const LONG_TAG = /<(?!\/?[a-z][a-z\d-]*\/?>)[a-z!?/]/gi;
// Where an address, `http` or `www` may start: there micromark looks back for
// an unclosed bracket.
const WORD_START = /(?<![-+./\w])[-+.\w]|(?<![a-z])h|(?<=_)w/gi;
// Link text that closes on its own line, whatever surrounds it.
const CLOSED_BRACKETS = /\[(?:[^[\]\\<`]|\\[^[\]]|`[^`[\]]+`(?!`))*\]/y;

const count = (text: string, pattern: RegExp) =>
  text.match(pattern)?.length ?? 0;

/** How many columns `prefix` may take up: a tab is up to four. */
const columnsOf = (prefix: string) => prefix.length + 3 * count(prefix, TAB);

/** The quadratic work of the autolink literals one line may hold. */
function autolinkCost(line: string): number {
  let cost = 0;
  for (const [word] of line.matchAll(LONG_WORD)) {
    let domain = 0;
    const marks = word.replace(REFERENCE, (ref) => ";".repeat(ref.length));
    for (const [run] of marks.matchAll(TRAIL_RUN)) {
      domain += (run.length * run.length) / 4;
    }
    cost += domain;
    // Each inner link reads the domain again.
    cost += count(word, INNER_LINK) * (domain + 2 * word.length);
    for (const [run] of word.matchAll(EMAIL_RUN)) {
      cost += (run.length * count(run, EMAIL_MARK)) / 16;
    }
  }
  return cost;
}

interface Fence {
  marker: string;
  length: number;
}

interface MarkdownCost {
  linear: number;
  quadratic: number;
}

/**
 * What formatting `text` as Markdown costs, or undefined when that is over the
 * budget. It reads the text once, line by line, and errs toward refusing.
 */
function markdownCost(text: string): MarkdownCost | undefined {
  if (text.length > MAX_MARKDOWN_CHARS) return undefined;
  // A fenced code block's lines are cheap, but only a fence micromark is
  // sure to open counts as one: one at column 0, outside any container, with
  // no raw HTML before it (an HTML block can hold a fence line). Any other
  // fence's lines are costed as Markdown.
  let trustFences = true;
  let fence: Fence | undefined;
  let htmlTags = 0;
  let linear = 0;
  let quadratic = 0;
  let blockLines = 0;
  let blockDelimiters = 0;
  let blockBrackets = 0;
  // Words after a bracket that may stay open to the end of the paragraph.
  let bracketOpen = false;
  let openWords = 0;
  // A close may be looked for to the end of the paragraph: a code span's once
  // for each length of backtick run and each escaped backtick, a tag's once.
  let paragraphChars = 0;
  let tickRuns = new Set<number>();
  let escapedTicks = 0;
  let longTags = 0;
  // Cells in the header of the table this paragraph may be.
  let columns = 0;
  // Lists and footnote definitions that may still be open. A list takes two
  // columns of indentation or more, but one indent of four columns continues
  // every open footnote definition, so those nest without getting deeper.
  let open = 0;
  let textAbove = false;
  const endParagraph = () => {
    quadratic +=
      openWords * openWords +
      paragraphChars *
        (CODE_SCAN_COST * (tickRuns.size + escapedTicks) +
          TAG_SCAN_COST * longTags);
    openWords = paragraphChars = escapedTicks = longTags = columns = 0;
    tickRuns = new Set();
    bracketOpen = false;
  };
  const endBlock = () => {
    endParagraph();
    quadratic +=
      blockLines * blockLines +
      blockDelimiters * blockDelimiters +
      blockBrackets * blockBrackets;
    blockLines = blockDelimiters = blockBrackets = 0;
  };

  for (const line of text.split(LINE_BREAK)) {
    if (fence) {
      linear += FENCE_LINE_COST;
      const close = FENCE_CLOSE.exec(line)?.[1];
      if (close?.[0] === fence.marker && close.length >= fence.length) {
        fence = undefined;
      }
      continue;
    }
    const indentText = INDENT.exec(line)?.[0] ?? "";
    const indent = columnsOf(indentText);
    if (BLANK.test(line)) {
      linear += BLANK_LINE_COST;
      quadratic += open * (OPEN_CONTAINER_COST + indent);
      textAbove = false;
      endBlock();
      continue;
    }
    linear += LINE_COST + CHAR_COST * line.length;

    // The text after the line's markers. A footnote label may turn out to be
    // text, so `rest`, which is costed below, keeps it.
    let rest = line;
    let content = line;
    let markers = 0;
    let footnotes = 0;
    for (let m = CONTAINER_MARKER.exec(content); m;) {
      if (++markers > MAX_CONTAINER_MARKERS) return undefined;
      content = content.slice(m[0].length);
      if (m[1]) footnotes++;
      else if (!footnotes) rest = content;
      m = CONTAINER_MARKER.exec(content);
    }
    linear += MARKER_COST * markers;

    // A line this close to the margin closes what is open, unless it may
    // continue the paragraph above.
    const unindented = line.slice(indentText.length);
    if (
      indent < 4 &&
      (!textAbove ||
        BULLET.test(unindented) ||
        CONTAINER_MARKER.exec(unindented)?.[1])
    ) {
      open = 0;
    }
    if (markers > 0) {
      const listColumns = columnsOf(line.slice(0, line.length - rest.length));
      open = Math.max(open, Math.ceil(listColumns / 2)) + footnotes;
    }
    quadratic += open * (OPEN_CONTAINER_COST + indent);
    textAbove = !BLANK.test(content);

    if (rest.trimStart().startsWith("<")) trustFences = false;

    const fenceOpen = trustFences ? FENCE_OPEN.exec(line) : null;
    if (fenceOpen && !(fenceOpen[1][0] === "`" && fenceOpen[2].includes("`"))) {
      endBlock();
      open = 0;
      fence = { marker: fenceOpen[1][0], length: fenceOpen[1].length };
      continue;
    }

    if (BULLET.test(line)) endParagraph();
    blockLines++;
    paragraphChars += rest.length;
    escapedTicks += count(rest, ESCAPED_TICK);
    longTags += count(rest, LONG_TAG);
    for (const [run] of rest.matchAll(TICK_RUN)) tickRuns.add(run.length);
    linear += MARK_COST * count(rest, LINK);
    quadratic += autolinkCost(rest);
    let cells = 1;
    let openFrom = bracketOpen ? 0 : rest.length;
    for (let i = 0; i < rest.length; i++) {
      switch (rest.charCodeAt(i)) {
        case 0x2a: // *
        case 0x5f: // _
        case 0x7e: // ~
          blockDelimiters++;
          linear += MARK_COST;
          break;
        case 0x5b: // [
          if (!bracketOpen) {
            CLOSED_BRACKETS.lastIndex = i;
            const closed = CLOSED_BRACKETS.exec(rest)?.[0];
            if (closed) {
              quadratic += count(closed, WORD_START) ** 2;
            } else {
              bracketOpen = true;
              openFrom = i;
            }
          }
          blockBrackets++;
          linear += MARK_COST;
          break;
        case 0x5d: // ]
          blockBrackets++;
          linear += MARK_COST;
          break;
        case 0x21: // !
          // An image's alt text is every image nested in it, flattened: an
          // image opener weighs as three brackets.
          if (rest.charCodeAt(i + 1) === 0x5b) blockBrackets += 2;
          linear += MARK_COST;
          break;
        case 0x3c: // <
          if (TAG_NAME_START.test(rest.charAt(i + 1))) htmlTags++;
          linear += MARK_COST;
          break;
        case 0x7c: // |
          cells++;
          linear += MARK_COST;
          break;
        case 0x26: // &
        case 0x28: // (
        case 0x29: // )
        case 0x3e: // >
        case 0x5c: // \
        case 0x60: // `
          linear += MARK_COST;
          break;
      }
    }
    linear += PADDED_CELL_COST * Math.max(0, columns - cells);
    if (blockLines > 1 && DELIMITER_ROW.test(rest)) {
      columns = Math.max(columns, cells);
    }
    openWords += count(rest.slice(openFrom), WORD_START);
    if (
      linear > MAX_LINEAR_COST ||
      quadratic > MAX_QUADRATIC_COST ||
      htmlTags > MAX_HTML_TAGS
    ) {
      return undefined;
    }
  }
  endBlock();
  return linear <= MAX_LINEAR_COST && quadratic <= MAX_QUADRATIC_COST
    ? { linear, quadratic }
    : undefined;
}

/** Whether `text` can be formatted as Markdown within the budget. */
export function markdownFitsBudget(text: string): boolean {
  return markdownCost(text) !== undefined;
}

// A streaming block is formatted part by part, each part once, so its parts
// may cost more together than one chunk may: a typical answer as long as the
// transcript keeps (100,000 characters) costs about 2.3 budgets.
const STREAMING_BUDGETS = 3;
// What a part costs besides its text: a component and a parser run of its own.
const PART_COST = 60;

/**
 * How many of a streaming block's parts, from the first, to format: every part
 * up to the one that takes them past STREAMING_BUDGETS. Only the parts before
 * it decide whether a part is formatted, and those are complete, so a part
 * that is formatted stays so as it and the parts after it grow.
 */
export function partsWithinBudget(parts: readonly string[]): number {
  let linear = 0;
  let quadratic = 0;
  for (let i = 0; i < parts.length - 1; i++) {
    // A part over its own budget is plain text, which costs next to nothing.
    const cost = markdownCost(parts[i]);
    linear += PART_COST + (cost?.linear ?? 0);
    quadratic += cost?.quadratic ?? 0;
    if (
      linear > STREAMING_BUDGETS * MAX_LINEAR_COST ||
      quadratic > STREAMING_BUDGETS * MAX_QUADRATIC_COST
    ) {
      return i + 1;
    }
  }
  return parts.length;
}

/** Deepest mdast tree the renderer turns into elements (to-hast recurses). */
export const MAX_TREE_DEPTH = 100;

/** Most nodes, table cells padded out included, a chunk may produce. */
export const MAX_TREE_NODES = 10_000;

/** Most characters of address and title a chunk's references may repeat. */
export const MAX_REFERENCE_CHARS = 250_000;

interface TreeNode {
  type: string;
  value?: string;
  children?: TreeNode[];
  identifier?: string;
  url?: string;
  title?: string | null;
}

/**
 * Whether a parsed mdast tree is small and shallow enough to render. A GFM
 * table row with fewer cells than its header is padded with empty ones, so
 * a wide header over many short rows counts as every cell it will render, and
 * each reference counts its definition's whole address and title.
 */
export function markdownTreeFitsBudget(root: TreeNode): boolean {
  let nodes = 0;
  const references: string[] = [];
  const definitionChars = new Map<string, number>();
  const stack: [TreeNode, number][] = [[root, 0]];
  for (let next = stack.pop(); next; next = stack.pop()) {
    const [node, depth] = next;
    if (depth > MAX_TREE_DEPTH) return false;
    const children = node.children ?? [];
    nodes++;
    // to-hast looks a definition up by its upper-cased identifier.
    const id = node.identifier?.toUpperCase() ?? "";
    if (node.type === "linkReference" || node.type === "imageReference") {
      references.push(id);
    } else if (node.type === "definition") {
      const chars = (node.url?.length ?? 0) + (node.title?.length ?? 0);
      definitionChars.set(id, Math.max(chars, definitionChars.get(id) ?? 0));
    } else if (node.type === "table") {
      const columns = children[0]?.children?.length ?? 0;
      for (const row of children) {
        nodes += Math.max(0, columns - (row.children?.length ?? 0));
      }
    }
    if (nodes > MAX_TREE_NODES) return false;
    for (const child of children) stack.push([child, depth + 1]);
  }
  let referenceChars = 0;
  for (const id of references) referenceChars += definitionChars.get(id) ?? 0;
  return referenceChars <= MAX_REFERENCE_CHARS;
}

/** Most times the formatting tags a chunk leaves open may open again. */
export const MAX_REOPENED_TAGS = 30_000;

/** Most nodes a chunk may hold once its raw HTML is parsed. */
export const MAX_HTML_NODES = 30_000;

// The start of a comment or declaration, an end tag that is nothing but its
// name, or a start tag. An end tag written any other way closes nothing here.
const HTML_TAG = /<!|<\/([a-z]+)>|<([a-z][^\s/>]*)/gi;
// The elements an HTML parser opens again in the next block until their end
// tag comes.
const FORMATTING_TAG =
  /^(?:a|b|big|code|em|font|i|nobr|s|small|strike|strong|tt|u)$/i;
// An end tag does not reach a formatting tag opened before one of these, nor
// one with this many other tags in between.
const BARRIER_TAG =
  /^(?:applet|caption|iframe|marquee|math|noembed|noframes|object|plaintext|script|select|style|svg|table|td|template|textarea|th|title|xmp)$/i;
const BARRIER = 8;
// A `<` or `>` inside a quoted attribute, or a `</` inside another tag: what
// looks like an end tag may be part of either.
const HIDDEN_END = /=\s*(?:"[^"]*[<>]|'[^']*[<>])|<[^<>]*<\//;

/**
 * Whether the raw HTML in a hast tree is safe to parse. Each formatting tag
 * still open opens again in every later element, so the tree can grow to the
 * product of the two. This runs before the parse, where only real HTML is a
 * `raw` node and footnotes are in their final place. An end tag counts only
 * where it is sure to close a tag opened under the same parent.
 */
export function rawHtmlFitsBudget(root: TreeNode): boolean {
  let open = 0;
  let reopened = 0;
  let barriers = 0;
  const visit = (parent: TreeNode) => {
    // For each tag name open under this parent, `barriers` as it was then.
    const opened = new Map<string, number[]>();
    for (const node of parent.children ?? []) {
      if (node.type === "element") {
        reopened += open;
        visit(node);
      }
      if (node.type !== "raw" || !node.value) continue;
      const hidden = HIDDEN_END.test(node.value);
      for (const [, end, start] of node.value.matchAll(HTML_TAG)) {
        if (end) {
          const at = hidden ? undefined : opened.get(end.toLowerCase())?.pop();
          if (at !== undefined && barriers - at < BARRIER) open--;
        } else if (start && FORMATTING_TAG.test(start)) {
          const name = start.toLowerCase();
          opened.set(name, [...(opened.get(name) ?? []), barriers]);
          open++;
        } else {
          reopened += open;
          barriers += start && !BARRIER_TAG.test(start) ? 1 : BARRIER;
        }
      }
    }
  };
  visit(root);
  return reopened <= MAX_REOPENED_TAGS;
}

/** Whether a tree whose raw HTML is parsed is small and shallow enough. */
export function htmlTreeFitsBudget(root: TreeNode): boolean {
  let nodes = 0;
  const stack: [TreeNode, number][] = [[root, 0]];
  for (let next = stack.pop(); next; next = stack.pop()) {
    const [node, depth] = next;
    if (++nodes > MAX_HTML_NODES || depth > MAX_TREE_DEPTH) return false;
    for (const child of node.children ?? []) stack.push([child, depth + 1]);
  }
  return true;
}
