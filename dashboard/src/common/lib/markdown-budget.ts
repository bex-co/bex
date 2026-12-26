// How much Markdown the transcript renderer formats on the main thread.
//
// micromark and mdast-util-to-hast are linear on ordinary text, but some
// shapes cost far more than their length: emphasis and link brackets are
// matched by scanning back over every earlier delimiter of the paragraph, a
// lazy continuation line re-walks its whole paragraph, every container
// marker on a line opens one more level, to-hast recurses once per level, a
// code span or raw HTML that never closes is looked for to the end of its
// paragraph, and GFM's autolink literals look ahead and back at every mark and
// word (micromark 4.0.3, micromark-core-commonmark 2.0.4, mdast-util-to-hast
// 13.2.1, micromark-extension-gfm-autolink-literal 2.1.0,
// mdast-util-gfm-autolink-literal 2.0.1). A chunk this module refuses is shown
// as plain text, so parsing any chunk stays near 100 ms and never overflows
// the stack.

/** Longest chunk the renderer formats as Markdown. */
export const MAX_MARKDOWN_CHARS = 64_000;

/** Most container markers (`>`, `-`, `1.`) one line may open. */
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
const MAX_LINEAR_COST = 100_000;

// Work that grows with the square of what one block (the lines between two
// blank lines) holds: each emphasis delimiter and each bracket is matched
// against the block's earlier ones, and a continuation line re-walks the
// block's earlier lines. About 35 ns per unit.
const MAX_QUADRATIC_COST = 1_000_000;
// Reading one character while looking for a code span's close, or a tag's.
const CODE_SCAN_COST = 8;
const TAG_SCAN_COST = 0.5;

// Raw HTML tags nest without limit, and rehype-raw recurses once per level.
const MAX_HTML_TAGS = 256;

const LINE_BREAK = /\r\n|\r|\n/;
const BLANK = /^[ \t]*$/;
const CONTAINER_MARKER = /^[ \t]*(?:>|(?:[-+*]|\d{1,9}[.)])(?=[ \t]|$))/;
// A bullet this close to the margin starts a new paragraph, whatever is above.
const BULLET = /^ {0,3}[-+*][ \t]+[^ \t]/;
const FENCE_OPEN = /^(`{3,}|~{3,})(.*)$/;
const FENCE_CLOSE = /^ {0,3}(`{3,}|~{3,})[ \t]*$/;
const TAG_NAME_START = /[A-Za-z!?/]/;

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

/**
 * Whether `text` can be formatted as Markdown within the budget. It reads the
 * text once, line by line, and errs toward refusing.
 */
export function markdownFitsBudget(text: string): boolean {
  if (text.length > MAX_MARKDOWN_CHARS) return false;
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
  const endParagraph = () => {
    quadratic +=
      openWords * openWords +
      paragraphChars *
        (CODE_SCAN_COST * (tickRuns.size + escapedTicks) +
          TAG_SCAN_COST * longTags);
    openWords = paragraphChars = escapedTicks = longTags = 0;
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
    if (BLANK.test(line)) {
      linear += BLANK_LINE_COST;
      endBlock();
      continue;
    }
    linear += LINE_COST + CHAR_COST * line.length;

    let rest = line;
    let markers = 0;
    for (let m = CONTAINER_MARKER.exec(rest); m;) {
      if (++markers > MAX_CONTAINER_MARKERS) return false;
      rest = rest.slice(m[0].length);
      m = CONTAINER_MARKER.exec(rest);
    }
    linear += MARKER_COST * markers;
    if (rest.trimStart().startsWith("<")) trustFences = false;

    const open = trustFences ? FENCE_OPEN.exec(line) : null;
    if (open && !(open[1][0] === "`" && open[2].includes("`"))) {
      endBlock();
      fence = { marker: open[1][0], length: open[1].length };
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
        case 0x26: // &
        case 0x28: // (
        case 0x29: // )
        case 0x3e: // >
        case 0x5c: // \
        case 0x60: // `
        case 0x7c: // |
          linear += MARK_COST;
          break;
      }
    }
    openWords += count(rest.slice(openFrom), WORD_START);
    if (
      linear > MAX_LINEAR_COST ||
      quadratic > MAX_QUADRATIC_COST ||
      htmlTags > MAX_HTML_TAGS
    ) {
      return false;
    }
  }
  endBlock();
  return linear <= MAX_LINEAR_COST && quadratic <= MAX_QUADRATIC_COST;
}

/** Deepest mdast tree the renderer turns into elements (to-hast recurses). */
export const MAX_TREE_DEPTH = 100;

/** Most nodes, table cells padded out included, a chunk may produce. */
export const MAX_TREE_NODES = 10_000;

interface TreeNode {
  type: string;
  children?: TreeNode[];
}

/**
 * Whether a parsed mdast tree is small and shallow enough to render. A GFM
 * table row with fewer cells than its header is padded with empty ones, so
 * a wide header over many short rows counts as every cell it will render.
 */
export function markdownTreeFitsBudget(root: TreeNode): boolean {
  let nodes = 0;
  const stack: [TreeNode, number][] = [[root, 0]];
  for (let next = stack.pop(); next; next = stack.pop()) {
    const [node, depth] = next;
    if (depth > MAX_TREE_DEPTH) return false;
    const children = node.children ?? [];
    nodes++;
    if (node.type === "table") {
      const columns = children[0]?.children?.length ?? 0;
      for (const row of children) {
        nodes += Math.max(0, columns - (row.children?.length ?? 0));
      }
    }
    if (nodes > MAX_TREE_NODES) return false;
    for (const child of children) stack.push([child, depth + 1]);
  }
  return true;
}
